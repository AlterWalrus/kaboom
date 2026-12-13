package handlers

// BoardNotifier broadcasts real-time board change events to connected clients.
type BoardNotifier interface {
	Broadcast(boardID int64, event string)
}

func notifyBoard(n BoardNotifier, boardID int64, event string) {
	if n != nil {
		n.Broadcast(boardID, event)
	}
}
