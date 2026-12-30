package wa

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/davitostes/zapgo/internal/store"
)

func TestEncodeMentions(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = db.Close() }()

	const (
		chat  = "120363000000000001@g.us"
		br    = "10000000000001@lid"
		ana   = "10000000000002@lid"
		anaP  = "10000000000003@lid"
		joao1 = "10000000000004@lid"
		joao2 = "10000000000005@lid"
	)
	for i, p := range []store.Participant{
		{JID: br, Name: "Br"}, {JID: ana, Name: "Ana"}, {JID: anaP, Name: "Ana Paula"},
		{JID: joao1, Name: "João Silva"}, {JID: joao2, Name: "João Souza"},
	} {
		msg := store.Message{ID: p.JID, ChatJID: chat, SenderJID: p.JID, SenderName: p.Name, Timestamp: int64(i + 1), Kind: "text", Text: "oi"}
		if _, err := db.InsertMessage(msg); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.UpsertContactAliases(br, br, "5511999990001@s.whatsapp.net", "Br", "", ""); err != nil {
		t.Fatal(err)
	}
	m := &Manager{db: db}

	cases := []struct {
		name, in, want string
		picked         map[string]string
		jids           []string
	}{
		{"nome com til", "@~Br criei essa cob", "@10000000000001 criei essa cob", nil, []string{br}},
		{"escolhido na lista", "oi @~Br!", "oi @10000000000001!", map[string]string{"~Br": br}, []string{br}},
		{"nome mais longo vence", "@ana paula e @Ana", "@10000000000003 e @10000000000002", nil, []string{anaP, ana}},
		{"ambíguo fica como texto", "@João oi", "@João oi", nil, nil},
		{"escolha desfaz ambiguidade", "@João oi", "@10000000000005 oi", map[string]string{"João": joao2}, []string{joao2}},
		{"telefone vira LID", "@5511999990001", "@10000000000001", nil, []string{br}},
		{"já codificado", "@10000000000001 oi", "@10000000000001 oi", nil, []string{br}},
		{"prefixo de palavra", "@Brasil", "@Brasil", nil, nil},
		{"e-mail e URL", "x@br https://t.co/@br", "x@br https://t.co/@br", nil, nil},
		{"repetida", "@br @br", "@10000000000001 @10000000000001", nil, []string{br}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, jids := m.EncodeMentions(chat, tc.in, tc.picked)
			if got != tc.want || !slices.Equal(jids, tc.jids) {
				t.Fatalf("EncodeMentions(%q) = %q %v, quer %q %v", tc.in, got, jids, tc.want, tc.jids)
			}
		})
	}

	if got, jids := m.EncodeMentions(br, "@Br", nil); got != "@Br" || jids != nil {
		t.Fatalf("conversa privada não deveria mencionar: %q %v", got, jids)
	}

	// Editar mostra o nome e volta ao mesmo texto ao enviar.
	const sent = "@10000000000001 oi"
	shown, picks := m.DecodeMentions(chat, sent, nil)
	if shown != "@~Br oi" {
		t.Fatalf("DecodeMentions = %q", shown)
	}
	if back, jids := m.EncodeMentions(chat, shown, picks); back != sent || !slices.Equal(jids, []string{br}) {
		t.Fatalf("ida e volta = %q %v", back, jids)
	}

	// Uma edição preserva a menção a quem nunca falou no grupo.
	const quiet = "10000000000009@lid"
	if err := db.SetMentions(br, []string{quiet, ana}); err != nil {
		t.Fatal(err)
	}
	if _, jids := m.editMentions(chat, br, "@10000000000009 oi"); !slices.Equal(jids, []string{quiet}) {
		t.Fatalf("editMentions = %v", jids)
	}
}
