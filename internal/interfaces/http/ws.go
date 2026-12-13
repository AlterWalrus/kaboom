package http

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"kanban-dashboard/internal/interfaces/http/handlers"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// wsEvent is the JSON message pushed to connected board clients.
type wsEvent struct {
	Type    string `json:"type"`
	BoardID int64  `json:"board_id"`
}

type wsClient struct {
	hub     *Hub
	conn    net.Conn
	boardID int64
	send    chan []byte
}

// Hub tracks active WebSocket connections per board and fans out change
// notifications so other open tabs refresh without polling.
type Hub struct {
	mu      sync.RWMutex
	clients map[*wsClient]struct{}
}

// NewHub creates an empty WebSocket hub.
func NewHub() *Hub {
	return &Hub{clients: make(map[*wsClient]struct{})}
}

// Broadcast notifies every client watching boardID that its state changed.
// Passing boardID == 0 notifies all connected clients (used when an entity is
// deleted by its own ID without a board_id in the response).
func (h *Hub) Broadcast(boardID int64, event string) {
	payload, err := json.Marshal(wsEvent{Type: event, BoardID: boardID})
	if err != nil {
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for c := range h.clients {
		if boardID != 0 && c.boardID != boardID {
			continue
		}
		select {
		case c.send <- payload:
		default:
			// Drop slow client messages rather than blocking HTTP handlers.
		}
	}
}

func (h *Hub) add(c *wsClient) {
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) remove(c *wsClient) {
	h.mu.Lock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
	h.mu.Unlock()
}

// ServeWS upgrades GET /ws/boards/{id}?token=<jwt> to a WebSocket stream.
func (h *Hub) ServeWS(tokens TokenValidator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		boardID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || boardID <= 0 {
			handlers.RespondError(w, http.StatusBadRequest, handlers.CodeValidationError, nil)
			return
		}

		token := strings.TrimSpace(r.URL.Query().Get("token"))
		if token == "" {
			if bearer, ok := bearerToken(r); ok {
				token = bearer
			}
		}
		if token == "" {
			handlers.RespondError(w, http.StatusUnauthorized, handlers.CodeMissingToken, nil)
			return
		}
		if _, err := tokens.ValidateToken(token); err != nil {
			handlers.RespondError(w, http.StatusUnauthorized, handlers.CodeInvalidToken, nil)
			return
		}

		key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
		if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" {
			http.Error(w, "websocket upgrade required", http.StatusUpgradeRequired)
			return
		}

		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			http.Error(w, "websocket hijack unsupported", http.StatusInternalServerError)
			return
		}
		_ = conn.SetDeadline(time.Time{})

		accept := computeWebSocketAccept(key)
		response := "HTTP/1.1 101 Switching Protocols\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
		if _, err := rw.WriteString(response); err != nil {
			_ = conn.Close()
			return
		}
		if err := rw.Flush(); err != nil {
			_ = conn.Close()
			return
		}

		client := &wsClient{
			hub:     h,
			conn:    conn,
			boardID: boardID,
			send:    make(chan []byte, 16),
		}
		h.add(client)

		go client.writeLoop()
		client.readLoop(rw.Reader)
	}
}

func computeWebSocketAccept(key string) string {
	sum := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func (c *wsClient) writeLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			if !ok {
				_ = writeWSFrame(c.conn, 0x8, nil)
				return
			}
			if err := writeWSFrame(c.conn, 0x1, msg); err != nil {
				return
			}
		case <-ticker.C:
			if err := writeWSFrame(c.conn, 0x9, nil); err != nil {
				return
			}
		}
	}
}

func (c *wsClient) readLoop(r *bufio.Reader) {
	defer func() {
		c.hub.remove(c)
		_ = c.conn.Close()
	}()

	for {
		opcode, payload, err := readWSFrame(r)
		if err != nil {
			return
		}
		switch opcode {
		case 0x8: // Close
			return
		case 0x9: // Ping -> Pong
			_ = writeWSFrame(c.conn, 0xA, payload)
		}
	}
}

func writeWSFrame(w io.Writer, opcode byte, payload []byte) error {
	var header [10]byte
	header[0] = 0x80 | (opcode & 0x0F)
	n := len(payload)
	hLen := 2

	switch {
	case n <= 125:
		header[1] = byte(n)
	case n <= 65535:
		header[1] = 126
		binary.BigEndian.PutUint16(header[2:4], uint16(n))
		hLen = 4
	default:
		header[1] = 127
		binary.BigEndian.PutUint64(header[2:10], uint64(n))
		hLen = 10
	}

	if _, err := w.Write(header[:hLen]); err != nil {
		return err
	}
	if n > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}

	opcode := head[0] & 0x0F
	masked := (head[1] & 0x80) != 0
	length := uint64(head[1] & 0x7F)

	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}

	// Cap control/client frames at 64 KiB to prevent memory abuse.
	if length > 64*1024 {
		return 0, nil, io.ErrShortBuffer
	}

	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, err
		}
	}

	payload := make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= mask[i%4]
			}
		}
	}

	return opcode, payload, nil
}
