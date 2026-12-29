package wa

import (
	"bytes"
	"compress/zlib"
	"testing"
	"time"

	"github.com/davitostes/zapgo/internal/config"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waCommon"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/proto/waGroupHistory"
	"github.com/polymorfa/hypermeow/proto/waWeb"
	wastore "github.com/polymorfa/hypermeow/store"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
)

func sharedMessage(id, participant string, fromMe bool, ts int64, msg *waE2E.Message) *waWeb.WebMessageInfo {
	wm := &waWeb.WebMessageInfo{
		Key:              &waCommon.MessageKey{ID: proto.String(id), FromMe: proto.Bool(fromMe)},
		Message:          msg,
		MessageTimestamp: proto.Uint64(uint64(ts)),
	}
	if participant != "" {
		wm.Key.Participant = proto.String(participant)
	}
	return wm
}

func sharedText(text string) *waE2E.Message {
	return &waE2E.Message{Conversation: proto.String(text)}
}

func TestSaveGroupHistory(t *testing.T) {
	m := testManager(t)
	m.cfg = &config.Config{MediaDir: t.TempDir()}

	group := types.JID{User: "120363000000000000", Server: types.GroupServer}
	sender := types.JID{User: "111", Device: 3, Server: types.HiddenUserServer}
	ownPN := types.JID{User: "5511888888888", Device: 7, Server: types.DefaultUserServer}
	ownLID := types.JID{User: "222", Device: 7, Server: types.HiddenUserServer}
	client := whatsmeow.NewClient(&wastore.Device{ID: &ownPN, LID: ownLID}, nil)
	now := time.Now().Unix()

	expired := sharedMessage("expired", "333@lid", false, now-1000, sharedText("sumiu"))
	expired.EphemeralDuration = proto.Uint32(60)

	source := &waGroupHistory.GroupHistory{
		Messages: []*waWeb.WebMessageInfo{
			sharedMessage("other", "333@lid", false, now-100, sharedText("de outro")),
			sharedMessage("sender", "", true, now-200, sharedText("de quem adicionou")),
			sharedMessage("own", "222@lid", false, now-300, sharedText("minha")),
			sharedMessage("image", "333@lid", false, now-400, &waE2E.Message{
				ImageMessage: &waE2E.ImageMessage{Caption: proto.String("foto"), DirectPath: proto.String("/v/x")},
			}),
			expired,
			sharedMessage("orphan", "", false, now-500, sharedText("sem autor")),
		},
		OutOfWindowPinnedMessages: []*waWeb.WebMessageInfo{
			sharedMessage("pinned", "333@lid", false, now-90*86400, sharedText("fixada")),
		},
	}
	raw, err := proto.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	var packed bytes.Buffer
	writer := zlib.NewWriter(&packed)
	_, _ = writer.Write(raw)
	_ = writer.Close()

	info := types.MessageInfo{
		MessageSource: types.MessageSource{Chat: group, Sender: sender, IsGroup: true},
		ID:            "bundle",
		Timestamp:     time.Now(),
	}
	self := []types.JID{ownPN, ownLID}

	for round, want := range []int{5, 0} {
		history, err := decodeGroupHistory(packed.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		inserted, err := m.saveGroupHistory(client, info, history, self)
		if err != nil || inserted != want {
			t.Fatalf("rodada %d: inseridas = %d, quer %d, err=%v", round, inserted, want, err)
		}
	}

	msgs, err := m.db.ListMessages(group.String(), 0, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	order := []string{"pinned", "image", "own", "sender", "other"}
	if len(msgs) != len(order) {
		t.Fatalf("mensagens = %d, quer %d", len(msgs), len(order))
	}
	for i, id := range order {
		if msgs[i].ID != id {
			t.Fatalf("posição %d = %s, quer %s", i, msgs[i].ID, id)
		}
		if msgs[i].FromMe != (id == "own") {
			t.Fatalf("%s: FromMe = %v", id, msgs[i].FromMe)
		}
	}
	if msgs[3].SenderJID != "111@lid" {
		t.Fatalf("autor = %s", msgs[3].SenderJID)
	}
	if media, err := m.db.GetMedia("image"); err != nil || media.DirectPath != "/v/x" {
		t.Fatalf("mídia = %+v, err=%v", media, err)
	}

	chat, err := m.db.GetChat(group.String())
	if err != nil || chat.UnreadCount != 0 || chat.LastMessageID != "other" {
		t.Fatalf("conversa = %+v, err=%v", chat, err)
	}
	if ids, err := m.db.UnreadIncomingIDs(group.String()); err != nil || len(ids) != 0 {
		t.Fatalf("não lidas = %v, err=%v", ids, err)
	}
}

func TestHistoryReceiver(t *testing.T) {
	self := []types.JID{
		{User: "5511888888888", Device: 7, Server: types.DefaultUserServer},
		{User: "222", Device: 7, Server: types.HiddenUserServer},
	}
	if !isHistoryReceiver([]string{"9@lid", "222@lid"}, self) {
		t.Fatal("LID próprio deveria ser destinatário")
	}
	if !isHistoryReceiver([]string{"5511888888888@s.whatsapp.net"}, self) {
		t.Fatal("telefone próprio deveria ser destinatário")
	}
	if isHistoryReceiver([]string{"222@s.whatsapp.net"}, self) {
		t.Fatal("servidor diferente não deveria casar")
	}
}

func TestHistoryNoticeIsNotConsumed(t *testing.T) {
	m := testManager(t)
	evt := &events.Message{Message: &waE2E.Message{MessageHistoryNotice: &waE2E.MessageHistoryNotice{}}}
	if m.handleGroupHistory(evt) {
		t.Fatal("aviso de histórico deveria seguir como mensagem de sistema")
	}
}
