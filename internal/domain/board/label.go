package board

// Label is a colour coded tag scoped to a board. Names are unique per board
// (case insensitive, per the database collation).
type Label struct {
	ID      int64
	BoardID int64
	Name    string
	Color   string
}
