package wa

import (
	"path/filepath"
	"testing"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestMentionJIDs(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	chatJID := "120363000000000001@g.us"
	messages := []store.Message{
		{ID: "m1", ChatJID: chatJID, SenderJID: "5511888888881@s.whatsapp.net", SenderName: "Gustavo Silva", Timestamp: 1, Kind: "text", Text: "oi"},
		{ID: "m2", ChatJID: chatJID, SenderJID: "5511888888882@s.whatsapp.net", SenderName: "Keven", Timestamp: 2, Kind: "text", Text: "oi"},
	}
	for _, m := range messages {
		if _, err := db.InsertMessage(m); err != nil {
			t.Fatal(err)
		}
	}

	mgr := &Manager{db: db}
	got := mgr.MentionJIDs(chatJID, "@Gustavo e @5511888888882, olha isso")
	if len(got) != 2 {
		t.Fatalf("menções = %v", got)
	}
	if got[0] != "5511888888881@s.whatsapp.net" || got[1] != "5511888888882@s.whatsapp.net" {
		t.Fatalf("menções inesperadas: %v", got)
	}

	if got := mgr.MentionJIDs("5511888888881@s.whatsapp.net", "@Gustavo"); len(got) != 0 {
		t.Fatalf("não deveria mencionar em conversa privada: %v", got)
	}
}

func TestResolveMentionsText(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.UpsertContactAliases("5522999679064@s.whatsapp.net", "237460202246394@lid", "5522999679064@s.whatsapp.net", "Herick", "Herick Sales", ""); err != nil {
		t.Fatalf("UpsertContactAliases saved: %v", err)
	}
	if err := db.UpsertContactAliases("5522988880000@s.whatsapp.net", "998877665544@lid", "5522988880000@s.whatsapp.net", "Lucas", "", ""); err != nil {
		t.Fatalf("UpsertContactAliases unsaved: %v", err)
	}

	mgr := &Manager{db: db}
	got := mgr.ResolveMentionsText("@237460202246394 q hrs e @998877665544 tb @111111")
	want := "@Herick Sales q hrs e @~Lucas tb @111111"
	if got != want {
		t.Fatalf("ResolveMentionsText = %q, quer %q", got, want)
	}
}

func TestPollDataFrom(t *testing.T) {
	msg := &waE2E.Message{PollCreationMessage: &waE2E.PollCreationMessage{
		Name: proto.String("Qual tema?"),
		Options: []*waE2E.PollCreationMessage_Option{
			{OptionName: proto.String("Aurora")},
			{OptionName: proto.String("Midnight")},
		},
		SelectableOptionsCount: proto.Uint32(2),
	}}
	name, options, selectable := pollDataFrom(msg)
	if name != "Qual tema?" || len(options) != 2 || selectable != 2 {
		t.Fatalf("pollDataFrom = %q %v %d", name, options, selectable)
	}
}
