package store

import (
	"path/filepath"
	"testing"
)

func TestSearchReactionsStarsAndSettings(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	chatJID := "5511999999999@s.whatsapp.net"
	if err := db.UpsertChatHistory(Chat{JID: chatJID, Name: "Ana", Kind: "dm", LastMessageAt: 1000}); err != nil {
		t.Fatal(err)
	}

	first := Message{ID: "m1", ChatJID: chatJID, SenderJID: chatJID, Timestamp: 1000, Kind: "text", Text: "Olá, tudo bem?"}
	if _, err := db.InsertMessage(first); err != nil {
		t.Fatal(err)
	}
	reply := Message{ID: "m2", ChatJID: chatJID, SenderJID: chatJID, Timestamp: 2000, Kind: "text", Text: "Tudo ótimo", QuotedID: "m1"}
	if _, err := db.InsertMessage(reply); err != nil {
		t.Fatal(err)
	}

	results, err := db.SearchMessages("tudo", "", 10)
	if err != nil {
		t.Fatalf("SearchMessages: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("resultados = %d, quer 2", len(results))
	}
	if results[0].QuotedText != "Olá, tudo bem?" {
		t.Fatalf("quoted_text = %q", results[0].QuotedText)
	}

	if err := db.SetReaction("m1", chatJID, "❤️"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetReaction("m1", "outro@s.whatsapp.net", "😂"); err != nil {
		t.Fatal(err)
	}
	reactions, err := db.Reactions("m1")
	if err != nil || len(reactions) != 2 {
		t.Fatalf("reactions = %v, err=%v", reactions, err)
	}
	if err := db.SetReaction("m1", chatJID, ""); err != nil {
		t.Fatal(err)
	}
	reactions, _ = db.Reactions("m1")
	if len(reactions) != 1 {
		t.Fatalf("reação não foi removida: %v", reactions)
	}

	if err := db.SetStar("m1", true); err != nil {
		t.Fatal(err)
	}
	if starred, err := db.IsStarred("m1"); err != nil || !starred {
		t.Fatalf("star = %v, err=%v", starred, err)
	}
	if err := db.SetStar("m1", false); err != nil {
		t.Fatal(err)
	}

	if err := db.SetChatPinned(chatJID, true); err != nil {
		t.Fatal(err)
	}
	if err := db.SetChatMuted(chatJID, 99_999); err != nil {
		t.Fatal(err)
	}
	chat, err := db.GetChat(chatJID)
	if err != nil {
		t.Fatal(err)
	}
	if !chat.Pinned || chat.MutedUntil != 99_999 {
		t.Fatalf("chat = %+v", chat)
	}
	if err := db.SetChatArchived(chatJID, true); err != nil {
		t.Fatal(err)
	}
	chats, _ := db.ListChats(10)
	if len(chats) != 0 {
		t.Fatalf("conversa arquivada apareceu na lista")
	}
}

func TestEditAndRevoke(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	m := Message{ID: "m1", ChatJID: "5511@s.whatsapp.net", FromMe: true, Timestamp: 1, Kind: "text", Text: "antes", Status: "sent"}
	if _, err := db.InsertMessage(m); err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateMessageContent("m1", "depois", "", 123); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetMessage("m1")
	if err != nil || got.Text != "depois" {
		t.Fatalf("edit: %+v err=%v", got, err)
	}

	if err := db.RevokeMessage("m1"); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetMessage("m1")
	if err != nil || !got.Revoked {
		t.Fatalf("revoke: %+v err=%v", got, err)
	}
}
