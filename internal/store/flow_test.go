package store

import (
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestChatAndMessageFlow(t *testing.T) {
	db := openTestDB(t)
	chatJID := "5511999999999@s.whatsapp.net"

	incoming := Message{
		ID: "m1", ChatJID: chatJID, SenderJID: chatJID, SenderName: "Fulano",
		Timestamp: 1_000, Kind: "text", Text: "oi",
	}
	inserted, err := db.InsertMessage(incoming)
	if err != nil || !inserted {
		t.Fatalf("InsertMessage(incoming): inserted=%v err=%v", inserted, err)
	}
	if err := db.TouchChat(incoming, true, "Fulano"); err != nil {
		t.Fatalf("TouchChat(incoming): %v", err)
	}

	chat, err := db.GetChat(chatJID)
	if err != nil {
		t.Fatalf("GetChat: %v", err)
	}
	if chat.UnreadCount != 1 || chat.Preview != "oi" || chat.Name != "~Fulano" {
		t.Fatalf("conversa inesperada: %+v", chat)
	}

	// Duplicata não pode contar como mensagem nova.
	inserted, err = db.InsertMessage(incoming)
	if err != nil || inserted {
		t.Fatalf("duplicata deveria ser ignorada: inserted=%v err=%v", inserted, err)
	}

	own := Message{
		ID: "m2", ChatJID: chatJID, FromMe: true,
		Timestamp: 2_000, Kind: "text", Text: "resposta", Status: "sent",
	}
	if inserted, err = db.InsertMessage(own); err != nil || !inserted {
		t.Fatalf("InsertMessage(own): inserted=%v err=%v", inserted, err)
	}
	if err := db.TouchChat(own, false, ""); err != nil {
		t.Fatalf("TouchChat(own): %v", err)
	}

	chat, _ = db.GetChat(chatJID)
	if chat.UnreadCount != 1 {
		t.Fatalf("unread não deveria aumentar com mensagem própria: %d", chat.UnreadCount)
	}
	if chat.Preview != "resposta" {
		t.Fatalf("preview = %q, quer %q", chat.Preview, "resposta")
	}

	messages, err := db.ListMessages(chatJID, 0, "", 10)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(messages) != 2 || messages[0].ID != "m1" || messages[1].ID != "m2" {
		t.Fatalf("ordem inesperada: %+v", messages)
	}

	ids, err := db.UnreadIncomingIDs(chatJID)
	if err != nil || len(ids) != 1 || ids[0] != "m1" {
		t.Fatalf("UnreadIncomingIDs = %v, err=%v", ids, err)
	}
	if err := db.SetMessagesReadLocal(ids); err != nil {
		t.Fatalf("SetMessagesReadLocal: %v", err)
	}
	if err := db.SetChatRead(chatJID); err != nil {
		t.Fatalf("SetChatRead: %v", err)
	}
	chat, _ = db.GetChat(chatJID)
	if chat.UnreadCount != 0 {
		t.Fatalf("unread após leitura = %d", chat.UnreadCount)
	}
}

func TestReceiptPrecedence(t *testing.T) {
	db := openTestDB(t)
	chatJID := "5511999999999@s.whatsapp.net"
	m := Message{
		ID: "m1", ChatJID: chatJID, FromMe: true,
		Timestamp: 1_000, Kind: "text", Text: "oi", Status: "sent",
	}
	if _, err := db.InsertMessage(m); err != nil {
		t.Fatalf("InsertMessage: %v", err)
	}

	status := func() string {
		var s string
		if err := db.SQL().QueryRow(`SELECT status FROM messages WHERE id = 'm1'`).Scan(&s); err != nil {
			t.Fatalf("status: %v", err)
		}
		return s
	}

	if err := db.UpdateMessageStatus([]string{"m1"}, "delivered"); err != nil {
		t.Fatalf("delivered: %v", err)
	}
	if got := status(); got != "delivered" {
		t.Fatalf("status = %q, quer delivered", got)
	}
	if err := db.UpdateMessageStatus([]string{"m1"}, "read"); err != nil {
		t.Fatalf("read: %v", err)
	}
	if got := status(); got != "read" {
		t.Fatalf("status = %q, quer read", got)
	}
	// Recibo atrasado não pode regredir o estado.
	if err := db.UpdateMessageStatus([]string{"m1"}, "delivered"); err != nil {
		t.Fatalf("delivered atrasado: %v", err)
	}
	if got := status(); got != "read" {
		t.Fatalf("status regrediu para %q", got)
	}
}

func TestPaginationByCursor(t *testing.T) {
	db := openTestDB(t)
	chatJID := "5511999999999@s.whatsapp.net"

	for i := int64(1); i <= 5; i++ {
		m := Message{
			ID: "m" + string(rune('0'+i)), ChatJID: chatJID,
			Timestamp: i * 1_000, Kind: "text", Text: "msg",
		}
		if _, err := db.InsertMessage(m); err != nil {
			t.Fatalf("InsertMessage %d: %v", i, err)
		}
	}

	first, err := db.ListMessages(chatJID, 0, "", 2)
	if err != nil {
		t.Fatalf("primeira página: %v", err)
	}
	if len(first) != 2 || first[0].ID != "m4" || first[1].ID != "m5" {
		t.Fatalf("primeira página inesperada: %+v", first)
	}

	older, err := db.ListMessages(chatJID, first[0].Timestamp, first[0].ID, 2)
	if err != nil {
		t.Fatalf("página anterior: %v", err)
	}
	if len(older) != 2 || older[0].ID != "m2" || older[1].ID != "m3" {
		t.Fatalf("página anterior inesperada: %+v", older)
	}
}

func TestHistoryChatMetadata(t *testing.T) {
	db := openTestDB(t)

	chat := Chat{
		JID:           "120363000000000000@g.us",
		Name:          "Grupo de teste",
		Kind:          "group",
		LastMessageAt: 5_000,
		UnreadCount:   3,
		Pinned:        true,
	}
	if err := db.UpsertChatHistory(chat); err != nil {
		t.Fatalf("UpsertChatHistory: %v", err)
	}

	chats, err := db.ListChats(10)
	if err != nil {
		t.Fatalf("ListChats: %v", err)
	}
	if len(chats) != 1 {
		t.Fatalf("chats = %d", len(chats))
	}
	if !chats[0].Pinned || chats[0].UnreadCount != 3 || chats[0].Name != "Grupo de teste" {
		t.Fatalf("metadados inesperados: %+v", chats[0])
	}

	chat.Archived = true
	if err := db.UpsertChatHistory(chat); err != nil {
		t.Fatalf("arquivar: %v", err)
	}
	chats, _ = db.ListChats(10)
	if len(chats) != 0 {
		t.Fatalf("conversa arquivada não deveria aparecer")
	}
}

func TestDisplayNameMarksUnknownContacts(t *testing.T) {
	dm := Chat{JID: "5511999999999@s.whatsapp.net", Kind: "dm"}
	if got := dm.DisplayName(); got != "~5511999999999" {
		t.Fatalf("DM sem nome = %q", got)
	}
	group := Chat{JID: "120363000000000000@g.us", Kind: "group"}
	if got := group.DisplayName(); got != "120363000000000000" {
		t.Fatalf("grupo sem nome = %q", got)
	}
	named := Chat{JID: "5511999999999@s.whatsapp.net", Kind: "dm", Name: "Ana"}
	if got := named.DisplayName(); got != "Ana" {
		t.Fatalf("DM com nome = %q", got)
	}
}

func TestDuplicateRecentMessages(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	chatJID := "5511999999999@s.whatsapp.net"
	first := Message{ID: "d1", ChatJID: chatJID, SenderJID: chatJID, Timestamp: 10000, Kind: "text", Text: "mensagem repetida"}
	if ok, err := db.InsertMessage(first); err != nil || !ok {
		t.Fatalf("primeira: ok=%v err=%v", ok, err)
	}
	dup := Message{ID: "d2", ChatJID: chatJID, SenderJID: chatJID, Timestamp: 11000, Kind: "text", Text: "mensagem repetida"}
	if ok, err := db.InsertMessage(dup); err != nil || ok {
		t.Fatalf("duplicada deveria ser ignorada: ok=%v err=%v", ok, err)
	}

	// Álbum sem legenda: mensagens vazias não são tratadas como duplicadas.
	for i, id := range []string{"i1", "i2", "i3"} {
		m := Message{ID: id, ChatJID: chatJID, SenderJID: chatJID, Timestamp: int64(12000 + i*200), Kind: "image"}
		if ok, err := db.InsertMessage(m); err != nil || !ok {
			t.Fatalf("álbum %s: ok=%v err=%v", id, ok, err)
		}
	}

	// Mesmo texto muito depois é permitido.
	later := Message{ID: "d3", ChatJID: chatJID, SenderJID: chatJID, Timestamp: 30000, Kind: "text", Text: "mensagem repetida"}
	if ok, err := db.InsertMessage(later); err != nil || !ok {
		t.Fatalf("mensagem posterior: ok=%v err=%v", ok, err)
	}
}
