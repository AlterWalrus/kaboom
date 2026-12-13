import { API_BASE, getToken } from "./api.js";

/**
 * Creates a reconnecting WebSocket client scoped to one board at a time.
 * @param {{ onEvent?: (msg: { type: string, board_id: number }) => void }} handlers
 */
export function createBoardSocket({ onEvent } = {}) {
  let socket = null;
  let activeBoardId = null;
  let reconnectTimer = null;
  let attempt = 0;
  let closedManually = false;

  function buildUrl(boardId, token) {
    const wsBase = API_BASE.replace(/^http/i, "ws").replace(/\/+$/, "");
    return `${wsBase}/ws/boards/${boardId}?token=${encodeURIComponent(token)}`;
  }

  function clearTimer() {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function scheduleReconnect() {
    if (closedManually || !activeBoardId || !getToken()) return;
    clearTimer();
    const delay = Math.min(15000, 1000 * 2 ** Math.min(attempt, 4));
    attempt += 1;
    reconnectTimer = setTimeout(() => {
      openSocket(activeBoardId);
    }, delay);
  }

  function openSocket(boardId) {
    const token = getToken();
    if (!token || !boardId) return;

    try {
      socket = new WebSocket(buildUrl(boardId, token));
    } catch {
      scheduleReconnect();
      return;
    }

    socket.addEventListener("open", () => {
      attempt = 0;
    });

    socket.addEventListener("message", (event) => {
      try {
        const msg = JSON.parse(event.data);
        if (msg && typeof msg.type === "string") {
          onEvent?.(msg);
        }
      } catch {
        // Ignore malformed frames
      }
    });

    socket.addEventListener("close", () => {
      socket = null;
      scheduleReconnect();
    });

    socket.addEventListener("error", () => {
      // Browser fires close right after error; reconnect is handled there.
    });
  }

  return {
    connect(boardId) {
      if (!boardId) {
        this.disconnect();
        return;
      }
      if (activeBoardId === boardId && socket && socket.readyState <= WebSocket.OPEN) {
        return;
      }
      this.disconnect();
      closedManually = false;
      activeBoardId = boardId;
      attempt = 0;
      openSocket(boardId);
    },

    disconnect() {
      closedManually = true;
      activeBoardId = null;
      clearTimer();
      if (socket) {
        try {
          socket.close();
        } catch {
          // Ignore close errors
        }
        socket = null;
      }
    },
  };
}
