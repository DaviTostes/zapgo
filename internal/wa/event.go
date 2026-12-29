package wa

import "github.com/davitostes/zapgo/internal/store"

// EventType identifica o tipo de evento enviado para a interface.
type EventType string

const (
	EventChat           EventType = "chat"
	EventMessage        EventType = "message"
	EventReceipt        EventType = "receipt"
	EventPresence       EventType = "presence"
	EventTyping         EventType = "typing"
	EventSync           EventType = "sync"
	EventRefresh        EventType = "refresh"
	EventMedia          EventType = "media"
	EventMessageUpdated EventType = "message-updated"
	EventMessageDeleted EventType = "message-deleted"
	EventChatCleared    EventType = "chat-cleared"
	EventChatDeleted    EventType = "chat-deleted"
	EventReaction       EventType = "reaction"
	EventIncomingCall   EventType = "incoming-call"
	EventCallState      EventType = "call-state"
	EventStickers       EventType = "stickers"
	EventHistory        EventType = "history"
)

// Event é um evento normalizado. Só os campos relevantes ao Type são preenchidos.
type Event struct {
	Type       EventType
	Chat       store.Chat
	Message    store.Message
	Media      store.Media
	Reactions  []store.Reaction
	Error      string
	ChatJID    string
	MessageIDs []string
	Status     string

	JID        string
	Online     bool
	LastSeen   int64
	SenderJID  string
	SenderName string
	Typing     bool
	Recording  bool

	Progress int
	Label    string

	CallID     string
	PeerJID    string
	CallPhase  string
	CallStatus string
	CallVideo  bool
}
