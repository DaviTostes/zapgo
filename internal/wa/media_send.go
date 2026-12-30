package wa

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"github.com/polymorfa/hypermeow/types"
	"google.golang.org/protobuf/proto"
)

const maxUploadSize = 100 << 20

type mediaPlan struct {
	kind      string
	mime      string
	mediaType whatsmeow.MediaType
	ext       string
}

func planFor(path string, voice bool) mediaPlan {
	if voice {
		return mediaPlan{kind: "voice", mime: "audio/ogg", mediaType: whatsmeow.MediaAudio, ext: "ogg"}
	}

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg":
		return mediaPlan{kind: "image", mime: "image/jpeg", mediaType: whatsmeow.MediaImage, ext: "jpg"}
	case ".png":
		return mediaPlan{kind: "image", mime: "image/png", mediaType: whatsmeow.MediaImage, ext: "png"}
	case ".webp":
		return mediaPlan{kind: "sticker", mime: "image/webp", mediaType: whatsmeow.MediaImage, ext: "webp"}
	case ".gif":
		return mediaPlan{kind: "image", mime: "image/gif", mediaType: whatsmeow.MediaImage, ext: "gif"}
	case ".mp4", ".m4v":
		return mediaPlan{kind: "video", mime: "video/mp4", mediaType: whatsmeow.MediaVideo, ext: "mp4"}
	case ".mov":
		return mediaPlan{kind: "video", mime: "video/mp4", mediaType: whatsmeow.MediaVideo, ext: "mp4"}
	case ".ogg", ".opus":
		return mediaPlan{kind: "audio", mime: "audio/ogg", mediaType: whatsmeow.MediaAudio, ext: "ogg"}
	case ".mp3":
		return mediaPlan{kind: "audio", mime: "audio/mpeg", mediaType: whatsmeow.MediaAudio, ext: "mp3"}
	case ".m4a":
		return mediaPlan{kind: "audio", mime: "audio/mp4", mediaType: whatsmeow.MediaAudio, ext: "m4a"}
	case ".wav":
		return mediaPlan{kind: "audio", mime: "audio/ogg", mediaType: whatsmeow.MediaAudio, ext: "ogg"}
	}

	docMime := mime.TypeByExtension(ext)
	if docMime == "" {
		docMime = "application/octet-stream"
	}
	docExt := strings.TrimPrefix(ext, ".")
	if docExt == "" {
		docExt = "bin"
	}
	return mediaPlan{kind: "document", mime: docMime, mediaType: whatsmeow.MediaDocument, ext: docExt}
}

// SendMedia envia um arquivo (imagem, vídeo, áudio, voz ou documento).
func (m *Manager) SendMedia(ctx context.Context, chatJID, filePath, caption string, voice bool) (store.Message, error) {
	return m.SendMediaQuoted(ctx, chatJID, filePath, caption, "", voice)
}

// SendMediaQuoted envia um arquivo podendo citar (responder) outra mensagem.
func (m *Manager) SendMediaQuoted(ctx context.Context, chatJID, filePath, caption, quotedID string, voice bool) (store.Message, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return store.Message{}, fmt.Errorf("abrir arquivo: %w", err)
	}
	if info.IsDir() {
		return store.Message{}, errors.New("selecione um arquivo, não uma pasta")
	}
	if info.Size() > maxUploadSize {
		return store.Message{}, errors.New("arquivo maior que 100 MB")
	}

	plan := planFor(filePath, voice)
	sendPath := filePath
	var cleanup []string
	defer func() {
		for _, path := range cleanup {
			_ = os.Remove(path)
		}
	}()

	// Converte formatos que o WhatsApp não aceita bem.
	ext := strings.ToLower(filepath.Ext(sendPath))
	switch {
	case plan.kind == "video" && ext != ".mp4" && ext != ".m4v":
		converted, err := convertVideo(ctx, sendPath)
		if err != nil {
			return store.Message{}, err
		}
		cleanup = append(cleanup, converted)
		sendPath = converted
		plan.mime = "video/mp4"
		plan.ext = "mp4"
	case plan.kind == "audio" && ext == ".wav" && !voice:
		converted, err := convertAudio(ctx, sendPath)
		if err != nil {
			return store.Message{}, err
		}
		cleanup = append(cleanup, converted)
		sendPath = converted
		plan.mime = "audio/ogg"
		plan.ext = "ogg"
	}

	if sendInfo, statErr := os.Stat(sendPath); statErr == nil && sendInfo.Size() > maxUploadSize {
		return store.Message{}, errors.New("arquivo convertido excede 100 MB")
	}

	data, err := os.ReadFile(sendPath)
	if err != nil {
		return store.Message{}, fmt.Errorf("ler arquivo: %w", err)
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return store.Message{}, errors.New("WhatsApp desconectado")
	}

	jid, err := types.ParseJID(chatJID)
	if err != nil {
		return store.Message{}, fmt.Errorf("conversa inválida: %w", err)
	}

	up, err := cs.client.Upload(ctx, data, plan.mediaType)
	if err != nil {
		return store.Message{}, fmt.Errorf("enviar arquivo: %w", err)
	}

	width, height := 0, 0
	seconds := 0
	if plan.kind == "image" || plan.kind == "video" {
		width, height = probeDimensions(ctx, sendPath)
	}
	if plan.kind == "video" || plan.kind == "audio" || plan.kind == "voice" {
		seconds = int(probeDuration(ctx, sendPath).Seconds())
		if seconds <= 0 {
			seconds = 1
		}
	}

	fileName := filepath.Base(filePath)
	caption = strings.TrimSpace(caption)
	if len([]rune(caption)) > 1024 {
		caption = string([]rune(caption)[:1024])
	}

	var thumb []byte
	var thumbPath string
	if plan.kind == "image" || plan.kind == "video" {
		if tmpDir, err := os.MkdirTemp("", "zapgo-thumb-*"); err == nil {
			candidatePath := filepath.Join(tmpDir, "thumb.jpg")
			if err := makeThumb(sendPath, candidatePath); err == nil {
				thumb, _ = os.ReadFile(candidatePath)
			}
			_ = os.RemoveAll(tmpDir)
		}
	}

	animated := false
	if plan.kind == "sticker" {
		animated = isAnimatedStickerData(data)
		width, height = probeDimensions(ctx, sendPath)
		if width <= 0 || height <= 0 {
			width, height = 512, 512
		}
	}

	var quotedMessage store.Message
	var ctxInfo *waE2E.ContextInfo
	if quotedID != "" {
		if quoted, qErr := m.db.GetMessage(quotedID); qErr == nil {
			quotedMessage = quoted
			ctxInfo = &waE2E.ContextInfo{StanzaID: proto.String(quotedID)}
			if strings.HasSuffix(chatJID, "@g.us") && quoted.SenderJID != "" {
				ctxInfo.Participant = proto.String(quoted.SenderJID)
			}
		}
	}

	caption, mentions := m.EncodeMentions(chatJID, caption, nil)
	if len(mentions) > 0 {
		if ctxInfo == nil {
			ctxInfo = &waE2E.ContextInfo{}
		}
		ctxInfo.MentionedJID = mentions
	}

	outgoing := buildOutgoingMessage(plan, up, caption, fileName, len(data), width, height, seconds, thumb, animated, ctxInfo)

	resp, err := cs.client.SendMessage(ctx, jid, outgoing)
	if err != nil {
		return store.Message{}, fmt.Errorf("enviar mensagem: %w", err)
	}

	ts := resp.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	messageID := string(resp.ID)
	if messageID == "" {
		return store.Message{}, errors.New("o servidor não devolveu o ID da mensagem")
	}

	localPath := m.mediaFilePath(messageID, plan.ext)
	if err := writeFileAtomic(localPath, data, 0o600); err != nil {
		return store.Message{}, err
	}
	if len(thumb) > 0 {
		thumbPath = m.thumbPath(messageID, "jpg")
		_ = writeFileAtomic(thumbPath, thumb, 0o600)
	}

	senderJID := ""
	if cs.client.Store.ID != nil {
		senderJID = cs.client.Store.ID.ToNonAD().String()
	}

	msg := store.Message{
		ID:           messageID,
		ChatJID:      chatJID,
		SenderJID:    senderJID,
		FromMe:       true,
		Timestamp:    ts.UnixMilli(),
		Kind:         plan.kind,
		Caption:      caption,
		QuotedID:     quotedID,
		QuotedText:   quotedMessage.Content(),
		QuotedKind:   quotedMessage.Kind,
		QuotedSender: quotedSenderName(quotedMessage),
		QuotedFromMe: quotedMessage.FromMe,
		Status:       "sent",
		ReadLocal:    true,
	}

	media := store.Media{
		MessageID:     messageID,
		Mime:          plan.mime,
		FileName:      fileName,
		Title:         strings.TrimSuffix(fileName, filepath.Ext(fileName)),
		Size:          int64(len(data)),
		Width:         width,
		Height:        height,
		DurationMs:    int64(seconds) * 1000,
		Path:          localPath,
		ThumbPath:     thumbPath,
		Downloaded:    true,
		MediaKey:      up.MediaKey,
		DirectPath:    up.DirectPath,
		FileSHA256:    up.FileSHA256,
		FileEncSHA256: up.FileEncSHA256,
		MediaType:     string(plan.mediaType),
		IsAnimated:    animated,
	}

	inserted, err := m.db.InsertMessage(msg)
	if err != nil {
		_ = os.Remove(localPath)
		if thumbPath != "" {
			_ = os.Remove(thumbPath)
		}
		return store.Message{}, err
	}
	if !inserted {
		_ = os.Remove(localPath)
		if thumbPath != "" {
			_ = os.Remove(thumbPath)
		}
		return msg, nil
	}
	_ = m.db.SetMentions(msg.ID, mentions)
	if err := m.db.UpsertMedia(media); err != nil {
		return store.Message{}, err
	}
	if err := m.db.TouchChat(msg, false, ""); err != nil {
		return store.Message{}, err
	}

	chat, _ := m.db.GetChat(chatJID)
	m.emit(Event{Type: EventMessage, Message: msg, Chat: chat, ChatJID: chatJID})
	return msg, nil
}

func buildOutgoingMessage(
	plan mediaPlan,
	up whatsmeow.UploadResponse,
	caption, fileName string,
	length, width, height, seconds int,
	thumb []byte,
	animated bool,
	ctxInfo *waE2E.ContextInfo,
) *waE2E.Message {
	fileLength := proto.Uint64(uint64(length))
	url := proto.String(up.URL)
	directPath := proto.String(up.DirectPath)
	mimeType := proto.String(plan.mime)
	captionPtr := proto.String(caption)

	switch plan.kind {
	case "image":
		return &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			URL: url, DirectPath: directPath, MediaKey: up.MediaKey,
			FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256,
			FileLength: fileLength, Mimetype: mimeType, Caption: captionPtr,
			Width: proto.Uint32(uint32(width)), Height: proto.Uint32(uint32(height)),
			JPEGThumbnail: thumb, ContextInfo: ctxInfo,
		}}

	case "video":
		return &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
			URL: url, DirectPath: directPath, MediaKey: up.MediaKey,
			FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256,
			FileLength: fileLength, Mimetype: mimeType, Caption: captionPtr,
			Width: proto.Uint32(uint32(width)), Height: proto.Uint32(uint32(height)),
			Seconds: proto.Uint32(uint32(seconds)), JPEGThumbnail: thumb,
			ContextInfo: ctxInfo,
		}}

	case "sticker":
		return &waE2E.Message{StickerMessage: &waE2E.StickerMessage{
			URL: url, DirectPath: directPath, MediaKey: up.MediaKey,
			FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256,
			FileLength: fileLength, Mimetype: mimeType,
			Width:       proto.Uint32(uint32(width)),
			Height:      proto.Uint32(uint32(height)),
			IsAnimated:  proto.Bool(animated),
			ContextInfo: ctxInfo,
		}}

	case "voice", "audio":
		return &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
			URL: url, DirectPath: directPath, MediaKey: up.MediaKey,
			FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256,
			FileLength: fileLength, Mimetype: mimeType,
			Seconds:     proto.Uint32(uint32(seconds)),
			PTT:         proto.Bool(plan.kind == "voice"),
			ContextInfo: ctxInfo,
		}}

	default:
		return &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			URL: url, DirectPath: directPath, MediaKey: up.MediaKey,
			FileSHA256: up.FileSHA256, FileEncSHA256: up.FileEncSHA256,
			FileLength: fileLength, Mimetype: mimeType, Caption: captionPtr,
			FileName:    proto.String(fileName),
			Title:       proto.String(strings.TrimSuffix(fileName, filepath.Ext(fileName))),
			ContextInfo: ctxInfo,
		}}
	}
}

func probeDuration(parentCtx context.Context, path string) time.Duration {
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(
		ctx, "ffprobe", "-v", "error", "-show_entries", "format=duration",
		"-of", "default=nw=1:nk=1", path,
	).Output()
	if err != nil {
		return 0
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func probeDimensions(parentCtx context.Context, path string) (int, int) {
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(
		ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height", "-of", "default=nw=1:nk=1", path,
	).Output()
	if err != nil {
		return 0, 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0, 0
	}
	width, _ := strconv.Atoi(strings.TrimSpace(lines[0]))
	height, _ := strconv.Atoi(strings.TrimSpace(lines[1]))
	return width, height
}

func convertVideo(parentCtx context.Context, input string) (string, error) {
	out, err := os.CreateTemp("", "zapgo-video-*.mp4")
	if err != nil {
		return "", err
	}
	path := out.Name()
	_ = out.Close()

	ctx, cancel := context.WithTimeout(parentCtx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(
		ctx, "ffmpeg", "-y", "-i", input,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "28",
		"-c:a", "aac", "-b:a", "96k", "-movflags", "+faststart", path,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("converter vídeo: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	return path, nil
}

func convertAudio(parentCtx context.Context, input string) (string, error) {
	out, err := os.CreateTemp("", "zapgo-audio-*.ogg")
	if err != nil {
		return "", err
	}
	path := out.Name()
	_ = out.Close()

	ctx, cancel := context.WithTimeout(parentCtx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(
		ctx, "ffmpeg", "-y", "-i", input,
		"-ac", "1", "-ar", "48000", "-c:a", "libopus", "-b:a", "32k", path,
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("converter áudio: %w (%s)", err, strings.TrimSpace(string(output)))
	}
	return path, nil
}
