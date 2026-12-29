package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func openRegressionDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestOpenHandlesSpecialPathCharacters(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dados#1?teste%20")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	db, err := Open(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatalf("Open com caracteres especiais: %v", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.SetSetting("k", "v"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
}

func TestContactEmptyLIDAndPhoneIsolation(t *testing.T) {
	db := openRegressionDB(t)
	if err := db.UpsertContactAliases("a@s.whatsapp.net", "", "", "", "Alice", ""); err != nil {
		t.Fatalf("UpsertContactAliases Alice: %v", err)
	}
	if err := db.UpsertContactAliases("b@s.whatsapp.net", "", "", "", "Bruno", ""); err != nil {
		t.Fatalf("UpsertContactAliases Bruno: %v", err)
	}

	lid, phone, err := db.ContactAliases("a@s.whatsapp.net")
	if err != nil || lid != "" || phone != "" {
		t.Fatalf("esperava aliases vazios, veio lid=%q phone=%q err=%v", lid, phone, err)
	}
	if got, err := db.ContactDisplayName("a@s.whatsapp.net"); err != nil || got != "Alice" {
		t.Fatalf("ContactDisplayName(Alice) = %q, err=%v", got, err)
	}
	if got, err := db.ContactDisplayName(""); err != nil || got != "" {
		t.Fatalf("ContactDisplayName vazio deveria retornar vazio, veio %q, err=%v", got, err)
	}

	// Contato salvo (full_name) sempre aparece como na agenda, nunca push_name.
	if err := db.UpsertContactAliases("5522988632111@s.whatsapp.net", "161834434842747@lid", "5522988632111@s.whatsapp.net", "Gabriel", "Toin", ""); err != nil {
		t.Fatalf("UpsertContactAliases Toin: %v", err)
	}
	if got, _ := db.ContactDisplayName("161834434842747@lid"); got != "Toin" {
		t.Fatalf("ContactDisplayName(LID Toin) = %q, quer Toin", got)
	}
	if got, _ := db.ContactName("5522988632111@s.whatsapp.net"); got != "Toin" {
		t.Fatalf("ContactName(Toin) = %q, quer Toin", got)
	}

	// Número não salvo (sem full_name) aparece sempre como "~Nome" usando push_name.
	if err := db.UpsertContactAliases("5511888888888@s.whatsapp.net", "9999@lid", "5511888888888@s.whatsapp.net", "Gabriel", "", ""); err != nil {
		t.Fatalf("UpsertContactAliases unsaved: %v", err)
	}
	if got, _ := db.ContactDisplayName("9999@lid"); got != "~Gabriel" {
		t.Fatalf("ContactDisplayName(unsaved) = %q, quer ~Gabriel", got)
	}
}

func TestImportBatchPreservesAllFields(t *testing.T) {
	db := openRegressionDB(t)
	now := time.Now().UnixMilli()
	msg := Message{
		ID:             "batch-1",
		ChatJID:        "5511999999999@s.whatsapp.net",
		SenderJID:      "5511999999999@s.whatsapp.net",
		Timestamp:      now,
		Kind:           "poll",
		Text:           "Qual cor?",
		Status:         "delivered",
		QuotedID:       "q1",
		QuotedSender:   "Ana",
		QuotedText:     "original",
		QuotedKind:     "text",
		Forwarded:      2,
		EphemeralExpiresAt:      now + 60_000,
		LinkURL:        "https://example.com",
		LinkTitle:      "Exemplo",
		LinkDesc:       "Descrição",
		PollName:       "Qual cor?",
		PollOptions:    []string{"Azul", "Verde"},
		PollSelectable: 2,
	}
	if _, err := db.ImportBatch([]Message{msg}, nil); err != nil {
		t.Fatalf("ImportBatch: %v", err)
	}

	got, err := db.GetMessage("batch-1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.QuotedID != "q1" || got.Forwarded != 2 || got.EphemeralExpiresAt != msg.EphemeralExpiresAt {
		t.Fatalf("campos de citação/encaminhamento/expiração perdidos: %+v", got)
	}
	if got.LinkURL != "https://example.com" || got.LinkTitle != "Exemplo" {
		t.Fatalf("campos de link perdidos: %+v", got)
	}
	if got.PollName != "Qual cor?" || len(got.PollOptions) != 2 || got.PollSelectable != 2 {
		t.Fatalf("campos de enquete perdidos: %+v", got)
	}
}

func TestStatusRankPlayedAndChatPreviewSync(t *testing.T) {
	db := openRegressionDB(t)
	chatJID := "5511999999999@s.whatsapp.net"
	ts := time.Now().UnixMilli()
	m := Message{
		ID: "m1", ChatJID: chatJID, SenderJID: "me@s.whatsapp.net",
		FromMe: true, Timestamp: ts, Kind: "text", Text: "Mensagem inicial",
		Status: "sent", ReadLocal: true,
	}
	if _, err := db.InsertMessage(m); err != nil {
		t.Fatalf("InsertMessage: %v", err)
	}
	if err := db.TouchChat(m, false, "Ana"); err != nil {
		t.Fatalf("TouchChat: %v", err)
	}

	if err := db.UpdateMessageStatus([]string{"m1"}, "read"); err != nil {
		t.Fatalf("UpdateMessageStatus read: %v", err)
	}
	if err := db.UpdateMessageStatus([]string{"m1"}, "played"); err != nil {
		t.Fatalf("UpdateMessageStatus played: %v", err)
	}
	// Regressão de status não pode sobrescrever played -> delivered.
	if err := db.UpdateMessageStatus([]string{"m1"}, "delivered"); err != nil {
		t.Fatalf("UpdateMessageStatus delivered: %v", err)
	}
	got, _ := db.GetMessage("m1")
	if got.Status != "played" {
		t.Fatalf("esperava status played, veio %q", got.Status)
	}
	chat, _ := db.GetChat(chatJID)
	if chat.PreviewStatus != "played" {
		t.Fatalf("chat.PreviewStatus = %q, quer played", chat.PreviewStatus)
	}

	// Editar última mensagem deve atualizar o preview da conversa.
	if err := db.UpdateMessageText("m1", "Mensagem editada", ts+1000); err != nil {
		t.Fatalf("UpdateMessageText: %v", err)
	}
	chat, _ = db.GetChat(chatJID)
	if chat.Preview != "Mensagem editada" {
		t.Fatalf("preview após edição = %q", chat.Preview)
	}

	// Revogar deve esconder o texto na busca e atualizar o preview.
	if err := db.RevokeMessage("m1"); err != nil {
		t.Fatalf("RevokeMessage: %v", err)
	}
	hits, err := db.SearchMessages("editada", "", 10)
	if err != nil {
		t.Fatalf("SearchMessages: %v", err)
	}
	if len(hits) != 0 {
		t.Fatalf("mensagem revogada não deveria aparecer na busca: %+v", hits)
	}
	chat, _ = db.GetChat(chatJID)
	if chat.Preview != "Mensagem apagada" {
		t.Fatalf("preview após revogação = %q", chat.Preview)
	}
}

func TestDeleteExpiredMessagesCleansSatellites(t *testing.T) {
	db := openRegressionDB(t)
	chatJID := "5511999999999@s.whatsapp.net"
	past := time.Now().Add(-time.Minute).UnixMilli()
	m := Message{
		ID: "exp1", ChatJID: chatJID, SenderJID: chatJID,
		Timestamp: past - 10_000, Kind: "text", Text: "segredo temporário",
		EphemeralExpiresAt: past,
	}
	if _, err := db.InsertMessage(m); err != nil {
		t.Fatalf("InsertMessage: %v", err)
	}
	_ = db.TouchChat(m, true, "Contato")
	_ = db.SetReaction("exp1", chatJID, "🔥")
	_ = db.SetMentions("exp1", []string{"5511888888888@s.whatsapp.net"})

	removed, err := db.DeleteExpiredMessages(time.Now().UnixMilli())
	if err != nil || removed != 1 {
		t.Fatalf("DeleteExpiredMessages: removed=%d err=%v", removed, err)
	}

	var reactions, mentions int
	_ = db.SQL().QueryRow(`SELECT COUNT(*) FROM reactions WHERE message_id = 'exp1'`).Scan(&reactions)
	_ = db.SQL().QueryRow(`SELECT COUNT(*) FROM message_mentions WHERE message_id = 'exp1'`).Scan(&mentions)
	if reactions != 0 || mentions != 0 {
		t.Fatalf("tabelas satélites não foram limpas: reactions=%d mentions=%d", reactions, mentions)
	}
}

func TestMergeChatsSafeWithSelfAndArchivePreservation(t *testing.T) {
	db := openRegressionDB(t)
	now := time.Now().UnixMilli()
	m1 := Message{ID: "a1", ChatJID: "123@lid", SenderJID: "123@lid", Timestamp: now - 1000, Kind: "text", Text: "oi lid"}
	m2 := Message{ID: "a2", ChatJID: "5511999@s.whatsapp.net", SenderJID: "5511999@s.whatsapp.net", Timestamp: now, Kind: "text", Text: "oi pn"}
	_, _ = db.InsertMessage(m1)
	_, _ = db.InsertMessage(m2)
	_ = db.TouchChat(m1, true, "Maria")
	_ = db.TouchChat(m2, false, "")
	_ = db.SetChatArchived("123@lid", true)

	// Passar o próprio target em others não pode apagar o chat alvo.
	if err := db.MergeChats("5511999@s.whatsapp.net", []string{"5511999@s.whatsapp.net", "123@lid"}); err != nil {
		t.Fatalf("MergeChats: %v", err)
	}
	chat, err := db.GetChat("5511999@s.whatsapp.net")
	if err != nil {
		t.Fatalf("GetChat após MergeChats: %v", err)
	}
	if chat.Archived {
		t.Fatal("chat ativo mesclado com arquivado não deveria ficar arquivado")
	}
	if chat.Name != "~Maria" {
		t.Fatalf("nome útil do chat mesclado deveria ser preservado, veio %q", chat.Name)
	}
}

func TestDeleteMessageLocalUpdatesPreviewAndStars(t *testing.T) {
	db := openRegressionDB(t)
	chatJID := "5511999999999@s.whatsapp.net"
	now := time.Now().UnixMilli()

	m1 := Message{ID: "m1", ChatJID: chatJID, SenderJID: chatJID, Timestamp: now - 2000, Kind: "text", Text: "primeira"}
	m2 := Message{ID: "m2", ChatJID: chatJID, SenderJID: chatJID, Timestamp: now - 1000, Kind: "text", Text: "ultima"}
	_, _ = db.InsertMessage(m1)
	_ = db.TouchChat(m1, false, "Ana")
	_, _ = db.InsertMessage(m2)
	_ = db.TouchChat(m2, false, "")
	_ = db.SetStar("m2", true)

	if err := db.DeleteMessageLocal(chatJID, "m2"); err != nil {
		t.Fatalf("DeleteMessageLocal: %v", err)
	}

	msgs, err := db.ListMessages(chatJID, 0, "", 20)
	if err != nil {
		t.Fatalf("ListMessages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != "m1" {
		t.Fatalf("esperava apenas m1 restante, veio %+v", msgs)
	}

	chat, err := db.GetChat(chatJID)
	if err != nil {
		t.Fatalf("GetChat: %v", err)
	}
	if chat.Preview != "primeira" || chat.LastMessageID != "m1" {
		t.Fatalf("preview/last_message_id não retrocedeu para m1: preview=%q last=%q", chat.Preview, chat.LastMessageID)
	}

	starred, err := db.ListStarredMessages("", 20)
	if err != nil {
		t.Fatalf("ListStarredMessages: %v", err)
	}
	if len(starred) != 0 {
		t.Fatalf("mensagem apagada localmente não deveria aparecer nas favoritas: %+v", starred)
	}
}

func TestListStarredMessagesFiltersByChatAndOrder(t *testing.T) {
	db := openRegressionDB(t)
	now := time.Now().UnixMilli()
	c1 := "5511111111111@s.whatsapp.net"
	c2 := "5511222222222@s.whatsapp.net"

	m1 := Message{ID: "s1", ChatJID: c1, SenderJID: c1, Timestamp: now - 3000, Kind: "text", Text: "nota importante"}
	m2 := Message{ID: "s2", ChatJID: c2, SenderJID: c2, Timestamp: now - 2000, Kind: "text", Text: "endereço"}
	m3 := Message{ID: "s3", ChatJID: c1, SenderJID: c1, Timestamp: now - 1000, Kind: "text", Text: "revogada"}
	for _, m := range []Message{m1, m2, m3} {
		_, _ = db.InsertMessage(m)
		_ = db.TouchChat(m, false, "")
	}
	_ = db.SetStar("s1", true)
	_ = db.SetStar("s2", true)
	_ = db.SetStar("s3", true)
	_ = db.RevokeMessage("s3")

	all, err := db.ListStarredMessages("", 50)
	if err != nil {
		t.Fatalf("ListStarredMessages global: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("esperava 2 favoritas globais (sem revogada), veio %d", len(all))
	}

	onlyC1, err := db.ListStarredMessages(c1, 50)
	if err != nil {
		t.Fatalf("ListStarredMessages chat: %v", err)
	}
	if len(onlyC1) != 1 || onlyC1[0].ID != "s1" {
		t.Fatalf("esperava apenas s1 em c1, veio %+v", onlyC1)
	}
}
