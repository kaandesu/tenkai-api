package chat

import "time"

// Client → Server message types
const (
	MsgTypeInit    = "init"
	MsgTypeMessage = "message"
)

// Server → Client message types
const (
	MsgTypeHistory     = "history"
	MsgTypeStreamStart = "stream_start"
	MsgTypeStreamDelta = "stream_delta"
	MsgTypeStreamEnd   = "stream_end"
	MsgTypeError       = "error"
)

// ClientMessage is a message sent from the client to the server.
type ClientMessage struct {
	Type      string `json:"type"`
	CompanyID int64  `json:"company_id,omitempty"`
	// ProjectSlug scopes a Tenkai agent thread to a project ("" = General thread).
	ProjectSlug string `json:"project_slug,omitempty"`
	Content     string `json:"content,omitempty"`
}

// ServerMessage is a message sent from the server to the client.
type ServerMessage struct {
	Type     string           `json:"type"`
	Content  string           `json:"content,omitempty"`
	Messages []HistoryMessage `json:"messages,omitempty"`
}

// HistoryMessage is a chat message returned in the history payload.
type HistoryMessage struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}
