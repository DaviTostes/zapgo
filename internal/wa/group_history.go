package wa

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waCommon"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/proto/waGroupHistory"
	"github.com/polymorfa/hypermeow/proto/waWeb"
	"github.com/polymorfa/hypermeow/types"
	"github.com/polymorfa/hypermeow/types/events"
	"google.golang.org/protobuf/proto"
)

const (
	groupHistoryMedia       whatsmeow.MediaType = "Group History"
	groupHistoryMMSType                         = "group-history"
	groupHistoryMaxInflated                     = 64 << 20
	groupHistoryBundleTTL                       = 14 * 24 * time.Hour
)

func (m *Manager) handleGroupHistory(evt *events.Message) bool {
	if evt.Message.GetMessageHistoryNotice() != nil {
		return true
	}
	bundle := evt.Message.GetMessageHistoryBundle()
	if bundle == nil {
		return false
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || cs.client == nil || cs.client.Store.ID == nil {
		return true
	}
	self := []types.JID{*cs.client.Store.ID, cs.client.Store.LID}

	if evt.Info.IsFromMe || evt.Info.Chat.Server != types.GroupServer ||
		time.Since(evt.Info.Timestamp) > groupHistoryBundleTTL ||
		!isHistoryReceiver(bundle.GetMessageHistoryMetadata().GetHistoryReceivers(), self) {
		return true
	}

	go m.importGroupHistory(cs.client, evt.Info, bundle, self)
	return true
}

func (m *Manager) importGroupHistory(client *whatsmeow.Client, info types.MessageInfo, bundle *waE2E.MessageHistoryBundle, self []types.JID) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if len(bundle.GetMediaKey()) != 32 || len(bundle.GetFileEncSHA256()) != 32 {
		m.log.Warnf("histórico do grupo %s: chaves de mídia inválidas", info.Chat)
		return
	}
	data, err := client.DownloadMediaWithPath(
		ctx, bundle.GetDirectPath(), bundle.GetFileEncSHA256(), bundle.GetFileSHA256(),
		bundle.GetMediaKey(), groupHistoryMedia, groupHistoryMMSType, false,
	)
	if err != nil {
		m.log.Warnf("baixar histórico do grupo %s: %v", info.Chat, err)
		return
	}
	history, err := decodeGroupHistory(data)
	if err != nil {
		m.log.Warnf("ler histórico do grupo %s: %v", info.Chat, err)
		return
	}

	inserted, err := m.saveGroupHistory(client, info, history, self)
	if err != nil {
		m.log.Warnf("importar histórico do grupo %s: %v", info.Chat, err)
		return
	}
	if inserted == 0 {
		return
	}
	m.emit(Event{Type: EventHistory, ChatJID: m.canonicalChatJID(info.Chat)})
	m.refreshDirectory()
}

func (m *Manager) saveGroupHistory(client *whatsmeow.Client, info types.MessageInfo, history *waGroupHistory.GroupHistory, self []types.JID) (int, error) {
	shared := append([]*waWeb.WebMessageInfo{}, history.GetMessages()...)
	shared = append(shared, history.GetOutOfWindowPinnedMessages()...)

	var messages []store.Message
	var medias []store.Media
	var last store.Message
	mentions := map[string][]string{}
	now := time.Now()

	for _, wm := range shared {
		if wm.GetMessageTimestamp() == 0 || isExpiredEphemeral(wm, now) {
			continue
		}
		if !rewriteSharedKey(wm, info, self) {
			continue
		}
		parsed, err := client.ParseWebMessage(info.Chat, wm)
		if err != nil || parsed.IsViewOnce {
			continue
		}
		msg, ok := m.buildMessage(parsed, false)
		if !ok {
			continue
		}
		if _, err := m.db.GetMessage(msg.ID); err == nil {
			continue
		}
		msg.ReadLocal = true
		messages = append(messages, msg)
		if media, ok := m.prepareMedia(msg.ID, parsed.Message); ok {
			medias = append(medias, media)
		}
		if jids := mentionedJIDsFrom(parsed.Message); len(jids) > 0 {
			mentions[msg.ID] = jids
		}
		if msg.Timestamp >= last.Timestamp {
			last = msg
		}
	}
	if len(messages) == 0 {
		return 0, nil
	}

	inserted, err := m.db.ImportBatch(messages, medias)
	if err != nil {
		return 0, err
	}
	for id, jids := range mentions {
		_ = m.db.SetMentions(id, jids)
	}
	return inserted, m.db.TouchChat(last, false, "")
}

func decodeGroupHistory(data []byte) (*waGroupHistory.GroupHistory, error) {
	reader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("descompactar: %w", err)
	}
	defer reader.Close()

	raw, err := io.ReadAll(io.LimitReader(reader, groupHistoryMaxInflated+1))
	if err != nil {
		return nil, fmt.Errorf("descompactar: %w", err)
	}
	if len(raw) > groupHistoryMaxInflated {
		return nil, errors.New("pacote grande demais")
	}

	var history waGroupHistory.GroupHistory
	if err := proto.Unmarshal(raw, &history); err != nil {
		return nil, fmt.Errorf("decodificar: %w", err)
	}
	return &history, nil
}

func rewriteSharedKey(wm *waWeb.WebMessageInfo, info types.MessageInfo, self []types.JID) bool {
	key := wm.GetKey()
	if key.GetID() == "" {
		return false
	}

	author := info.Sender.ToNonAD()
	if !key.GetFromMe() {
		participant := key.GetParticipant()
		if participant == "" {
			participant = wm.GetParticipant()
		}
		parsed, err := types.ParseJID(participant)
		if err != nil || parsed.IsEmpty() {
			return false
		}
		author = parsed.ToNonAD()
	}

	wm.OriginalSelfAuthorUserJIDString = nil
	wm.Participant = proto.String(author.String())
	wm.Key = &waCommon.MessageKey{
		RemoteJID:   proto.String(info.Chat.String()),
		FromMe:      proto.Bool(isSelf(author, self)),
		ID:          proto.String(key.GetID()),
		Participant: proto.String(author.String()),
	}
	return true
}

func isExpiredEphemeral(wm *waWeb.WebMessageInfo, now time.Time) bool {
	duration := int64(wm.GetEphemeralDuration())
	if duration == 0 || wm.GetKeepInChat().GetKeepType() == waE2E.KeepType_KEEP_FOR_ALL {
		return false
	}
	start := int64(wm.GetEphemeralStartTimestamp())
	if start == 0 {
		start = int64(wm.GetMessageTimestamp())
	}
	return start+duration <= now.Unix()
}

func isHistoryReceiver(receivers []string, self []types.JID) bool {
	for _, receiver := range receivers {
		if jid, err := types.ParseJID(receiver); err == nil && isSelf(jid, self) {
			return true
		}
	}
	return false
}

func isSelf(jid types.JID, self []types.JID) bool {
	for _, own := range self {
		if !own.IsEmpty() && own.ToNonAD() == jid.ToNonAD() {
			return true
		}
	}
	return false
}
