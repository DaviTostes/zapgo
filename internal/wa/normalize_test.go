package wa

import (
	"testing"

	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name    string
		msg     *waE2E.Message
		kind    string
		text    string
		caption string
		skip    bool
	}{
		{
			name: "texto",
			msg:  &waE2E.Message{Conversation: proto.String("oi")},
			kind: "text", text: "oi",
		},
		{
			name: "texto estendido",
			msg: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String("olá"),
			}},
			kind: "text", text: "olá",
		},
		{
			name: "imagem com legenda",
			msg: &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
				Caption: proto.String("foto"),
			}},
			kind: "image", caption: "foto",
		},
		{
			name: "voz",
			msg: &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
				PTT: proto.Bool(true),
			}},
			kind: "voice",
		},
		{
			name: "reação é ignorada",
			msg:  &waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{}},
			skip: true,
		},
		{
			name: "protocolo é ignorado",
			msg:  &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{}},
			skip: true,
		},
		{
			name: "vazia é ignorada",
			msg:  nil,
			skip: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kind, text, caption, skip := classify(tc.msg)
			if skip != tc.skip {
				t.Fatalf("skip = %v, quer %v", skip, tc.skip)
			}
			if kind != tc.kind || text != tc.text || caption != tc.caption {
				t.Fatalf("got (%q,%q,%q), quer (%q,%q,%q)",
					kind, text, caption, tc.kind, tc.text, tc.caption)
			}
		})
	}
}

func TestUnixToMillis(t *testing.T) {
	if got := unixToMillis(1_700_000_000); got != 1_700_000_000_000 {
		t.Fatalf("segundos: got %d", got)
	}
	if got := unixToMillis(1_700_000_000_000); got != 1_700_000_000_000 {
		t.Fatalf("milissegundos: got %d", got)
	}
	if got := unixToMillis(0); got != 0 {
		t.Fatalf("zero: got %d", got)
	}
}

func TestPreviewText(t *testing.T) {
	if got := previewText("text", "linha 1\nlinha 2", ""); got != "linha 1 linha 2" {
		t.Fatalf("preview = %q", got)
	}
	if got := previewText("image", "", ""); got != "[imagem]" {
		t.Fatalf("preview imagem = %q", got)
	}
}
