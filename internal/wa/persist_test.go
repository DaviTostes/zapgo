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
	if chat.UnreadCount != 1 || chat.DisplayName() != "~Ana Souza" {
		t.Fatalf("conversa inesperada: %+v", chat)
	}
	if msg.SenderName != "~Ana Souza" {
		t.Fatalf("remetente não salvo deveria ter prefixo ~, veio %q", msg.SenderName)
	}

	if _, _, ok := m.persistMessage(evt, false, false); ok {
		t.Fatal("duplicata não deveria ser persistida")
	}
}

func TestPersistSavedContactNeverFlipsToPushName(t *testing.T) {
	m := testManager(t)
	phoneJID := "5522988632111@s.whatsapp.net"
	lidJID := "161834434842747@lid"
	if err := m.db.UpsertContactAliases(phoneJID, lidJID, phoneJID, "Gabriel", "Toin", ""); err != nil {
		t.Fatalf("UpsertContactAliases: %v", err)
	}

	groupJID := types.JID{User: "120363000000123", Server: types.GroupServer}
	senderLID := types.JID{User: "161834434842747", Server: types.HiddenUserServer}
	evt := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{Chat: groupJID, Sender: senderLID, IsGroup: true},
			ID:            types.MessageID("msg-toin-1"),
			Timestamp:     time.UnixMilli(1_700_000_000_000),
			PushName:      "Gabriel",
		},
		Message: &waE2E.Message{Conversation: proto.String("Fala galera")},
	}

	msg, chat, ok := m.persistMessage(evt, false, false)
	if !ok {
		t.Fatal("mensagem de grupo deveria ser persistida")
	}
	if msg.SenderName != "Toin" {
		t.Fatalf("mensagem ao vivo trocou nome salvo: veio %q, quer %q", msg.SenderName, "Toin")
	}
	if chat.PreviewSender != "Toin" {
		t.Fatalf("preview_sender = %q, quer %q", chat.PreviewSender, "Toin")
	}

	// Ao recarregar do banco, continua "Toin" (nunca "Gabriel").
	loaded, err := m.db.GetMessage("msg-toin-1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if loaded.SenderName != "Toin" {
		t.Fatalf("mensagem recarregada = %q, quer %q", loaded.SenderName, "Toin")
	}
}

func TestPrivacySettingsDefaultsAndToggle(t *testing.T) {
	m := testManager(t)
	if !m.ReadReceiptsEnabled() || !m.TypingPresenceEnabled() || !m.OnlinePresenceEnabled() {
		t.Fatal("opções de privacidade deveriam iniciar habilitadas por padrão")
	}
	if err := m.SetReadReceiptsEnabled(false); err != nil {
		t.Fatalf("SetReadReceiptsEnabled(false): %v", err)
	}
	if err := m.SetTypingPresenceEnabled(false); err != nil {
		t.Fatalf("SetTypingPresenceEnabled(false): %v", err)
	}
	if err := m.SetOnlinePresenceEnabled(false); err != nil {
		t.Fatalf("SetOnlinePresenceEnabled(false): %v", err)
	}
	if m.ReadReceiptsEnabled() || m.TypingPresenceEnabled() || m.OnlinePresenceEnabled() {
		t.Fatal("opções de privacidade deveriam refletir desativação persistida")
	}
	if err := m.SetReadReceiptsEnabled(true); err != nil {
		t.Fatalf("SetReadReceiptsEnabled(true): %v", err)
	}
	if !m.ReadReceiptsEnabled() {
		t.Fatal("ReadReceiptsEnabled deveria voltar para true")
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

func TestMarkAllReadWithoutConnection(t *testing.T) {
	m := testManager(t)
	chatJID := "5511999999999@s.whatsapp.net"
	if err := m.db.UpsertChatHistory(store.Chat{JID: chatJID, Name: "Ana", Kind: "dm", LastMessageAt: 1000, UnreadCount: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.db.InsertMessage(store.Message{
		ID: "m1", ChatJID: chatJID, SenderJID: chatJID, Timestamp: 1000, Kind: "text", Text: "oi",
	}); err != nil {
		t.Fatal(err)
	}

	if err := m.MarkAllRead(); err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	chat, err := m.db.GetChat(chatJID)
	if err != nil {
		t.Fatal(err)
	}
	if chat.UnreadCount != 0 {
		t.Fatalf("unread = %d, quer 0", chat.UnreadCount)
	}
}
