package wa

import (
	"strings"
	"testing"

	"github.com/polymorfa/hypermeow/proto/waCommon"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/proto/waWeb"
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

func TestClassifyWhatsAppWebTypesAndControlSkips(t *testing.T) {
	// Mensagens de controle/chaves/álbum/histórico nunca devem virar "[mensagem]".
	skipped := []*waE2E.Message{
		{SenderKeyDistributionMessage: &waE2E.SenderKeyDistributionMessage{}},
		{FastRatchetKeySenderKeyDistributionMessage: &waE2E.SenderKeyDistributionMessage{}},
		{GroupRootKeyShare: &waE2E.GroupRootKeyShare{}},
		{RootSecretDistributeMessage: &waE2E.RootSecretDistributeMessage{}},
		{MessageHistoryBundle: &waE2E.MessageHistoryBundle{}},
		{AlbumMessage: &waE2E.AlbumMessage{ExpectedImageCount: proto.Uint32(3)}},
		{KeepInChatMessage: &waE2E.KeepInChatMessage{}},
		{MessageContextInfo: &waE2E.MessageContextInfo{}},
	}
	for i, msg := range skipped {
		if kind, _, _, skip := classify(msg); !skip {
			t.Fatalf("caso %d deveria ser ignorado, mas classificou como %q", i, kind)
		}
	}

	// Aviso de histórico recente vira mensagem de sistema centralizada.
	kind, text, _, skip := classify(&waE2E.Message{MessageHistoryNotice: &waE2E.MessageHistoryNotice{}})
	if skip || kind != "system" || text == "" {
		t.Fatalf("MessageHistoryNotice: got (%q, %q, skip=%v)", kind, text, skip)
	}

	// Contato extrai nome e telefone do vCard.
	kind, text, _, skip = classify(&waE2E.Message{ContactMessage: &waE2E.ContactMessage{
		DisplayName: proto.String("Maria Souza"),
		Vcard:       proto.String("BEGIN:VCARD\nFN:Maria Souza\nTEL;type=CELL:+55 11 98888-7777\nEND:VCARD"),
	}})
	if skip || kind != "contact" || !strings.Contains(text, "Maria Souza") || !strings.Contains(text, "+55 11 98888-7777") {
		t.Fatalf("ContactMessage: got (%q, %q, skip=%v)", kind, text, skip)
	}

	// Localização inclui link clicável do Google Maps.
	kind, text, _, skip = classify(&waE2E.Message{LocationMessage: &waE2E.LocationMessage{
		Name:             proto.String("Parque Ibirapuera"),
		DegreesLatitude:  proto.Float64(-23.587416),
		DegreesLongitude: proto.Float64(-46.657634),
	}})
	if skip || kind != "location" || !strings.Contains(text, "maps.google.com") || !strings.Contains(text, "Parque Ibirapuera") {
		t.Fatalf("LocationMessage: got (%q, %q, skip=%v)", kind, text, skip)
	}

	// Convite de grupo inclui link chat.whatsapp.com.
	kind, text, _, skip = classify(&waE2E.Message{GroupInviteMessage: &waE2E.GroupInviteMessage{
		GroupName:  proto.String("Time ZapGo"),
		InviteCode: proto.String("ABC123XYZ"),
	}})
	if skip || kind != "text" || !strings.Contains(text, "https://chat.whatsapp.com/ABC123XYZ") {
		t.Fatalf("GroupInviteMessage: got (%q, %q, skip=%v)", kind, text, skip)
	}

	// Álbum (AssociatedChildMessage) e temporária (EphemeralMessage) desembrulham para mídia real.
	ephemeralImg := &waE2E.Message{
		EphemeralMessage: &waE2E.FutureProofMessage{
			Message: &waE2E.Message{
				AssociatedChildMessage: &waE2E.FutureProofMessage{
					Message: &waE2E.Message{
						ImageMessage: &waE2E.ImageMessage{
							Caption:    proto.String("foto do álbum"),
							Mimetype:   proto.String("image/jpeg"),
							DirectPath: proto.String("/v/t62/img.enc"),
						},
					},
				},
			},
		},
	}
	kind, _, capText, skip := classify(ephemeralImg)
	if skip || kind != "image" || capText != "foto do álbum" {
		t.Fatalf("album/ephemeral classify: (%q, %q, skip=%v)", kind, capText, skip)
	}
	media, ok := mediaFromProto(ephemeralImg)
	if !ok || media.DirectPath != "/v/t62/img.enc" {
		t.Fatalf("mediaFromProto não desembrulhou ephemeral/album: ok=%v media=%+v", ok, media)
	}

	// Recado de vídeo (PTV) vira vídeo com mídia extraível.
	ptv := &waE2E.Message{PtvMessage: &waE2E.VideoMessage{
		Mimetype:   proto.String("video/mp4"),
		Seconds:    proto.Uint32(12),
		DirectPath: proto.String("/v/ptv.enc"),
	}}
	if k, _, _, s := classify(ptv); s || k != "video" {
		t.Fatalf("PtvMessage classify: (%q, skip=%v)", k, s)
	}
	if pm, ok := mediaFromProto(ptv); !ok || pm.DurationMs != 12000 {
		t.Fatalf("PtvMessage mediaFromProto: ok=%v media=%+v", ok, pm)
	}
}

func TestSystemMessageFromWebStub(t *testing.T) {
	mgr := &Manager{}
	wm := &waWeb.WebMessageInfo{
		Key: &waCommon.MessageKey{
			ID: proto.String("stub-1"),
		},
		MessageTimestamp:      proto.Uint64(1_700_000_000),
		Participant:           proto.String("5511999990001@s.whatsapp.net"),
		MessageStubType:       waWeb.WebMessageInfo_GROUP_PARTICIPANT_ADD.Enum(),
		MessageStubParameters: []string{"5511999990002@s.whatsapp.net"},
	}
	msg, ok := mgr.systemMessageFromWebStub("120363000@g.us", wm)
	if !ok || msg.Kind != "system" || !strings.Contains(msg.Text, "adicionou") {
		t.Fatalf("stub add: ok=%v msg=%+v", ok, msg)
	}
}
