package wa

import (
	"bytes"
	"context"
	"errors"
	"html"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"

	whatsmeow "github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// LinkPreview é o cartão de prévia de um link.
type LinkPreview struct {
	URL         string
	Title       string
	Description string
	Image       []byte
	ImageWidth  int
	ImageHeight int
}

var (
	urlPattern    = regexp.MustCompile(`https?://[^\s<>"']+`)
	titlePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']*)`),
		regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]+property=["']og:title["']`),
		regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`),
	}
	descPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<meta[^>]+property=["']og:description["'][^>]+content=["']([^"']*)`),
		regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]+property=["']og:description["']`),
		regexp.MustCompile(`(?is)<meta[^>]+name=["']description["'][^>]+content=["']([^"']*)`),
		regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]+name=["']description["']`),
	}
	imagePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<meta[^>]+property=["']og:image["'][^>]+content=["']([^"']*)`),
		regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]+property=["']og:image["']`),
		regexp.MustCompile(`(?is)<meta[^>]+name=["']twitter:image["'][^>]+content=["']([^"']*)`),
	}

	blockedPrefixes = mustParsePrefixes(
		"0.0.0.0/8",
		"10.0.0.0/8",
		"100.64.0.0/10",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"172.16.0.0/12",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.168.0.0/16",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::/128",
		"::1/128",
		"64:ff9b::/96",
		"100::/64",
		"fc00::/7",
		"fe80::/10",
		"ff00::/8",
	)
)

func mustParsePrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, s := range cidrs {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

func isPublicIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsMulticast() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(addr) {
			return false
		}
	}
	return true
}

func safeLinkHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy:               nil,
		TLSHandshakeTimeout: 5 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
				return nil, errors.New("host não permitido")
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, errors.New("falha ao resolver host")
			}
			var safeIP net.IP
			for _, entry := range ips {
				if !isPublicIP(entry.IP) {
					return nil, errors.New("host não permitido")
				}
				if safeIP == nil {
					safeIP = entry.IP
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(safeIP.String(), port))
		},
	}
	return &http.Client{
		Timeout:   6 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return errors.New("redirecionamentos demais")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errors.New("esquema não permitido")
			}
			return nil
		},
	}
}

// FirstURL devolve o primeiro link http(s) do texto.
func FirstURL(text string) string {
	return urlPattern.FindString(text)
}

// PreviewEnabled informa se as prévias de link estão habilitadas.
func (m *Manager) PreviewEnabled() bool {
	value, err := m.db.GetSetting("links.preview")
	if err != nil || value == "" {
		return true
	}
	return value != "0"
}

// FetchLinkPreview baixa metadados OpenGraph do link (com proteção contra SSRF e DNS rebinding).
func FetchLinkPreview(ctx context.Context, rawURL string) (*LinkPreview, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("link inválido")
	}

	client := safeLinkHTTPClient()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) ZapGo/1.0")
	request.Header.Set("Accept-Language", "pt-BR,pt;q=0.9,en;q=0.8")

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, errors.New("site indisponível")
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, 512<<10))
	if err != nil {
		return nil, err
	}
	doc := string(body)

	preview := &LinkPreview{URL: parsed.String()}
	preview.Title = firstMatch(doc, titlePatterns)
	preview.Description = firstMatch(doc, descPatterns)

	if imageURL := firstMatch(doc, imagePatterns); imageURL != "" {
		if resolved, err := parsed.Parse(imageURL); err == nil && (resolved.Scheme == "http" || resolved.Scheme == "https") {
			if data, width, height, err := downloadImage(ctx, client, resolved.String()); err == nil {
				preview.Image = data
				preview.ImageWidth = width
				preview.ImageHeight = height
			}
		}
	}

	if preview.Title == "" && preview.Description == "" && len(preview.Image) == 0 {
		return nil, errors.New("sem prévia")
	}
	return preview, nil
}

func firstMatch(doc string, patterns []*regexp.Regexp) string {
	for _, pattern := range patterns {
		if match := pattern.FindStringSubmatch(doc); len(match) > 1 {
			value := strings.TrimSpace(html.UnescapeString(match[1]))
			if value != "" {
				return value
			}
		}
	}
	return ""
}

const maxLinkImagePixels = 16_000_000

func downloadImage(ctx context.Context, client *http.Client, imageURL string) ([]byte, int, int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, 0, 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, 0, 0, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, 0, 0, errors.New("imagem indisponível")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil || len(data) == 0 {
		return nil, 0, 0, errors.New("imagem vazia")
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxLinkImagePixels {
		return nil, 0, 0, errors.New("imagem inválida ou grande demais")
	}

	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, err
	}
	decoded = downscaleImage(decoded, 480, 480)
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	// Reencoda em JPEG pequeno (thumbnail de link).
	for _, quality := range []int{80, 65, 50, 35} {
		var buffer bytes.Buffer
		if err := jpeg.Encode(&buffer, decoded, &jpeg.Options{Quality: quality}); err != nil {
			return nil, 0, 0, err
		}
		if buffer.Len() <= 96<<10 {
			return buffer.Bytes(), width, height, nil
		}
	}
	return nil, 0, 0, errors.New("imagem grande demais")
}

func downscaleImage(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW && h <= maxH {
		return src
	}
	dstW, dstH := w, h
	if dstW > maxW {
		dstH = dstH * maxW / dstW
		dstW = maxW
	}
	if dstH > maxH {
		dstW = dstW * maxH / dstH
		dstH = maxH
	}
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := b.Min.Y + y*h/dstH
		for x := 0; x < dstW; x++ {
			sx := b.Min.X + x*w/dstW
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// persistLink guarda a prévia de link que veio na mensagem.
func (m *Manager) persistLink(messageID string, msg *waE2E.Message, fromHistory bool) {
	msg = unwrapMessage(msg)
	if msg == nil {
		return
	}
	ext := msg.GetExtendedTextMessage()
	if ext == nil {
		return
	}
	rawURL := ext.GetMatchedText()
	title := ext.GetTitle()
	desc := ext.GetDescription()
	if rawURL == "" && title == "" && desc == "" && len(ext.GetJPEGThumbnail()) == 0 {
		return
	}

	thumbPath := ""
	if data := ext.GetJPEGThumbnail(); len(data) > 0 && m.cfg != nil {
		path := m.linkThumbPath(messageID)
		if err := writeFileAtomic(path, data, 0o600); err == nil {
			thumbPath = path
		}
	}
	_ = m.db.UpdateMessageLink(messageID, rawURL, title, desc, thumbPath)

	if thumbPath == "" && !fromHistory && ext.GetThumbnailDirectPath() != "" && len(ext.GetMediaKey()) > 0 {
		go m.downloadLinkThumbnail(messageID, ext)
	}
}

// downloadLinkThumbnail baixa a miniatura da prévia de link.
func (m *Manager) downloadLinkThumbnail(messageID string, ext *waE2E.ExtendedTextMessage) {
	if m.cfg == nil {
		return
	}
	if m.linkSem != nil {
		select {
		case m.linkSem <- struct{}{}:
			defer func() { <-m.linkSem }()
		case <-m.rootDone():
			return
		}
	}

	m.mu.RLock()
	cs := m.cs
	m.mu.RUnlock()
	if cs == nil || !cs.client.IsConnected() {
		return
	}
	baseCtx := m.root
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 30*time.Second)
	defer cancel()

	data, err := cs.client.DownloadThumbnail(ctx, ext)
	if err != nil || len(data) == 0 {
		return
	}
	path := m.linkThumbPath(messageID)
	if err := writeFileAtomic(path, data, 0o600); err != nil {
		return
	}
	if err := m.db.SetMessageLinkThumb(messageID, path); err == nil {
		if msg, err := m.db.GetMessage(messageID); err == nil {
			m.emitUpdated(msg.ChatJID, messageID)
		}
	}
}

// buildLinkContext monta o ExtendedTextMessage com prévia (com timeout curto para não travar o envio).
func (m *Manager) buildLinkContext(ctx context.Context, text string, info *waE2E.ContextInfo) (*waE2E.Message, []byte) {
	if !m.PreviewEnabled() {
		return nil, nil
	}
	rawURL := FirstURL(text)
	if rawURL == "" {
		return nil, nil
	}

	previewCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	preview, err := FetchLinkPreview(previewCtx, rawURL)
	if err != nil {
		return nil, nil
	}

	ext := &waE2E.ExtendedTextMessage{
		Text:        proto.String(text),
		ContextInfo: info,
	}
	if preview.URL != "" {
		ext.MatchedText = proto.String(preview.URL)
	}
	if preview.Title != "" {
		ext.Title = proto.String(preview.Title)
	}
	if preview.Description != "" {
		ext.Description = proto.String(preview.Description)
	}
	ext.PreviewType = waE2E.ExtendedTextMessage_NONE.Enum()

	var thumbData []byte
	if len(preview.Image) > 0 {
		thumbData = preview.Image
		ext.JPEGThumbnail = preview.Image
		m.mu.RLock()
		cs := m.cs
		m.mu.RUnlock()
		if cs != nil && cs.client.IsConnected() {
			upCtx, upCancel := context.WithTimeout(ctx, 2500*time.Millisecond)
			up, err := cs.client.Upload(upCtx, preview.Image, whatsmeow.MediaLinkThumbnail)
			upCancel()
			if err == nil {
				ext.ThumbnailDirectPath = proto.String(up.DirectPath)
				ext.ThumbnailSHA256 = up.FileSHA256
				ext.ThumbnailEncSHA256 = up.FileEncSHA256
				ext.MediaKey = up.MediaKey
				ext.ThumbnailWidth = proto.Uint32(uint32(preview.ImageWidth))
				ext.ThumbnailHeight = proto.Uint32(uint32(preview.ImageHeight))
				ext.MediaKeyTimestamp = proto.Int64(time.Now().Unix())
			}
		}
	}

	return &waE2E.Message{ExtendedTextMessage: ext}, thumbData
}
