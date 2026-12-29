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

func TestClearChatAndUnread(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	chatJID := "5511999999999@s.whatsapp.net"
	if err := db.UpsertChatHistory(Chat{JID: chatJID, Name: "Ana", Kind: "dm", LastMessageAt: 1000, UnreadCount: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.InsertMessage(Message{ID: "m1", ChatJID: chatJID, Timestamp: 1000, Kind: "text", Text: "oi"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetChatUnread(chatJID, 1); err != nil {
		t.Fatal(err)
	}
	chat, err := db.GetChat(chatJID)
	if err != nil {
		t.Fatal(err)
	}
	if chat.UnreadCount != 1 {
		t.Fatalf("unread = %d", chat.UnreadCount)
	}

	if err := db.ClearChat(chatJID); err != nil {
		t.Fatal(err)
	}
	if n, err := db.CountMessages(chatJID); err != nil || n != 0 {
		t.Fatalf("mensagens restantes = %d, err=%v", n, err)
	}
	chat, _ = db.GetChat(chatJID)
	if chat.UnreadCount != 0 || chat.Preview != "" || chat.LastMessageID != "" {
		t.Fatalf("conversa não foi limpa: %+v", chat)
	}
}

func TestPollFieldsRoundTrip(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	chatJID := "120363000000000001@g.us"
	if _, err := db.InsertMessage(Message{
		ID: "p1", ChatJID: chatJID, Timestamp: 10, Kind: "poll",
		PollName: "Qual?", PollOptions: []string{"A", "B"}, PollSelectable: 1,
		PollVotes: map[int][]string{0: {"x"}},
	}); err != nil {
		t.Fatal(err)
	}
	msg, err := db.GetMessage("p1")
	if err != nil {
		t.Fatal(err)
	}
	if msg.PollName != "Qual?" || len(msg.PollOptions) != 2 || msg.PollVotes[0][0] != "x" {
		t.Fatalf("enquete perdida: %+v", msg)
	}
	if msg.Content() != "Qual?" {
		t.Fatalf("content = %q", msg.Content())
	}
}

func TestMarkAllRead(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	dm := "5511999999999@s.whatsapp.net"
	group := "120363000000000001@g.us"
	sender := "5511888888888@s.whatsapp.net"
	if err := db.UpsertChatHistory(Chat{JID: dm, Name: "Ana", Kind: "dm", LastMessageAt: 2000, UnreadCount: 2}); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertChatHistory(Chat{JID: group, Name: "Grupo", Kind: "group", LastMessageAt: 3000, UnreadCount: 1}); err != nil {
		t.Fatal(err)
	}

	for _, m := range []Message{
		{ID: "a1", ChatJID: dm, SenderJID: dm, Timestamp: 1000, Kind: "text", Text: "oi"},
		{ID: "a2", ChatJID: dm, SenderJID: dm, Timestamp: 2000, Kind: "text", Text: "tudo bem?"},
		{ID: "a3", ChatJID: dm, FromMe: true, Timestamp: 2100, Kind: "text", Text: "eu"},
		{ID: "g1", ChatJID: group, SenderJID: sender, Timestamp: 3000, Kind: "text", Text: "grupo"},
	} {
		if _, err := db.InsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}

	targets, err := db.MarkAllRead()
	if err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	if len(targets[dm]) != 2 {
		t.Fatalf("alvos da DM = %d, quer 2", len(targets[dm]))
	}
	if len(targets[group]) != 1 || targets[group][0].SenderJID != sender {
		t.Fatalf("alvos do grupo = %+v", targets[group])
	}

	for _, jid := range []string{dm, group} {
		chat, err := db.GetChat(jid)
		if err != nil {
			t.Fatal(err)
		}
		if chat.UnreadCount != 0 {
			t.Fatalf("unread de %s = %d", jid, chat.UnreadCount)
		}
	}
	for _, id := range []string{"a1", "a2", "g1"} {
		var read int
		if err := db.sql.QueryRow(`SELECT read_local FROM messages WHERE id = ?`, id).Scan(&read); err != nil {
			t.Fatal(err)
		}
		if read == 0 {
			t.Fatalf("%s não foi marcada como lida", id)
		}
	}
	var ownRead int
	if err := db.sql.QueryRow(`SELECT read_local FROM messages WHERE id = 'a3'`).Scan(&ownRead); err != nil {
		t.Fatal(err)
	}
	if ownRead != 0 {
		t.Fatal("mensagem enviada foi marcada como lida")
	}

	again, err := db.MarkAllRead()
	if err != nil {
		t.Fatalf("MarkAllRead repetido: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("segunda chamada devolveu alvos: %+v", again)
	}
}
