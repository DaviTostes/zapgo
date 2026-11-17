package wa

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"github.com/purpshell/meowcaller"
	"google.golang.org/protobuf/proto"
)

func testManager(t *testing.T) *Manager {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &Manager{db: db}
}

func incomingEvent(id, text string) *events.Message {
	jid := types.JID{User: "5511999999999", Server: types.DefaultUserServer}
	return &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: jid, Sender: jid},
			ID:            types.MessageID(id),
			Timestamp:     time.UnixMilli(1_700_000_000_000),
			PushName:      "Ana Souza",
		},
		Message: &waE2E.Message{Conversation: proto.String(text)},
	}
}

func TestPersistIncomingMessage(t *testing.T) {
	m := testManager(t)
	evt := incomingEvent("m1", "oi")

	msg, chat, ok := m.persistMessage(evt, false, false)
	if !ok {
		t.Fatal("mensagem deveria ter sido persistida")
	}
	if msg.Kind != "text" || msg.Text != "oi" || msg.FromMe {
		t.Fatalf("mensagem inesperada: %+v", msg)
	}
	if chat.UnreadCount != 1 || chat.DisplayName() != "Ana Souza" {
		t.Fatalf("conversa inesperada: %+v", chat)
	}

	if _, _, ok := m.persistMessage(evt, false, false); ok {
		t.Fatal("duplicata não deveria ser persistida")
	}
}

func TestPersistInActiveChatMarksRead(t *testing.T) {
	m := testManager(t)
	evt := incomingEvent("m2", "mensagem aberta")

	msg, _, ok := m.persistMessage(evt, true, false)
	if !ok {
		t.Fatal("mensagem deveria ter sido persistida")
	}
	if !msg.ReadLocal {
		t.Fatal("mensagem em conversa ativa deveria nascer lida localmente")
	}

	chat, err := m.db.GetChat(msg.ChatJID)
	if err != nil {
		t.Fatalf("GetChat: %v", err)
	}
	if chat.UnreadCount != 0 {
		t.Fatalf("unread = %d, quer 0", chat.UnreadCount)
	}
}

func TestPersistOwnMessage(t *testing.T) {
	m := testManager(t)
	evt := incomingEvent("m3", "enviada")
	evt.Info.IsFromMe = true
	evt.Info.PushName = ""

	msg, _, ok := m.persistMessage(evt, false, false)
	if !ok {
		t.Fatal("mensagem própria deveria ser persistida")
	}
	if !msg.FromMe || msg.Status != "sent" {
		t.Fatalf("mensagem própria inesperada: %+v", msg)
	}
}

func TestBackup(t *testing.T) {
	m := testManager(t)
	calls, err := m.CallLog(10)
	if err != nil {
		t.Fatalf("CallLog: %v", err)
	}
	_ = calls

	if err := m.db.SaveCall(store.Call{
		ID: "call1", PeerJID: "5511999999999@s.whatsapp.net",
		Direction: "in", Media: "audio", Status: "ended", DurationMs: 1000,
	}); err != nil {
		t.Fatalf("SaveCall: %v", err)
	}

	dest := filepath.Join(t.TempDir(), "backup.db")
	if err := m.Backup(dest); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	backup, err := store.Open(dest)
	if err != nil {
		t.Fatalf("abrir backup: %v", err)
	}
	defer func() { _ = backup.Close() }()

	log, err := backup.ListCalls(10)
	if err != nil || len(log) != 1 {
		t.Fatalf("backup sem chamada: %v, err=%v", log, err)
	}
}

func TestCallPhaseName(t *testing.T) {
	if got := callPhaseName(meowcaller.CallPhaseActive); got != "active" {
		t.Fatalf("fase ativa = %q", got)
	}
	if got := callPhaseName(meowcaller.CallPhaseEnded); got != "ended" {
		t.Fatalf("fase final = %q", got)
	}
}
