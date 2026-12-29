package wa

import (
	"crypto/sha256"
	"encoding/base64"
	"net"
	"path/filepath"
	"testing"

	"github.com/davitostes/zapgo/internal/config"
	"github.com/polymorfa/hypermeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestDecodeStickerSHA256(t *testing.T) {
	sum := sha256.Sum256([]byte("figurinha-de-teste"))
	for _, encoded := range []string{
		base64.StdEncoding.EncodeToString(sum[:]),
		base64.RawStdEncoding.EncodeToString(sum[:]),
		base64.URLEncoding.EncodeToString(sum[:]),
		base64.RawURLEncoding.EncodeToString(sum[:]),
	} {
		got := decodeStickerSHA256(encoded)
		if len(got) != 32 || string(got) != string(sum[:]) {
			t.Fatalf("decodeStickerSHA256(%q) falhou: len=%d", encoded, len(got))
		}
	}
	if got := decodeStickerSHA256("nao-e-sha256"); got != nil {
		t.Fatalf("esperava nil para hash inválido, veio %x", got)
	}
}

func TestIsPublicIPBlocksPrivateAndSpecialRanges(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"224.0.0.1",
		"0.0.0.0",
		"::1",
		"fc00::1",
		"fe80::1",
		"64:ff9b::192.0.2.1",
	}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if isPublicIP(ip) {
			t.Errorf("IP privado/reservado %s não deveria ser público", s)
		}
	}
	allowed := []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"}
	for _, s := range allowed {
		ip := net.ParseIP(s)
		if !isPublicIP(ip) {
			t.Errorf("IP público %s deveria ser permitido", s)
		}
	}
}

func TestUnwrapMessageNestedEnvelopes(t *testing.T) {
	inner := &waE2E.Message{Conversation: proto.String("segredo")}
	wrapped := &waE2E.Message{
		EphemeralMessage: &waE2E.FutureProofMessage{
			Message: &waE2E.Message{
				ViewOnceMessageV2: &waE2E.FutureProofMessage{
					Message: inner,
				},
			},
		},
	}
	kind, text, _, skip := classify(wrapped)
	if skip || kind != "text" || text != "segredo" {
		t.Fatalf("classify(wrapped) = (%q, %q, skip=%v)", kind, text, skip)
	}
}

func TestBackupRejectsActiveDBOverwrite(t *testing.T) {
	m := testManager(t)
	dir := t.TempDir()
	m.cfg = &config.Config{
		AppDB: filepath.Join(dir, "app.db"),
		WADB:  filepath.Join(dir, "wa.db"),
	}
	if err := m.Backup(m.cfg.AppDB); err == nil {
		t.Fatal("Backup não deveria permitir sobrescrever o próprio app.db")
	}
	if err := m.Backup(m.cfg.WADB); err == nil {
		t.Fatal("Backup não deveria permitir sobrescrever o próprio wa.db")
	}
}
