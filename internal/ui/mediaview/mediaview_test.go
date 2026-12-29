package mediaview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	if got := sanitizeFilename("foto.jpg"); got != "foto.jpg" {
		t.Fatalf("esperava foto.jpg, veio %q", got)
	}
	if got := sanitizeFilename("/tmp/dir/relatorio.pdf"); got != "relatorio.pdf" {
		t.Fatalf("esperava relatorio.pdf, veio %q", got)
	}
	if got := sanitizeFilename(".."); got != "" {
		t.Fatalf("esperava vazio para '..', veio %q", got)
	}
}

func TestDisplayPathNameAndExtraSummary(t *testing.T) {
	if got := displayPathName("/tmp/zapgo-paste-12345.png"); got != "Imagem da área de transferência" {
		t.Fatalf("nome amigável de colagem incorreto: %q", got)
	}
	if got := displayPathName("/home/user/foto.jpg"); got != "foto.jpg" {
		t.Fatalf("nome normal incorreto: %q", got)
	}
	summary := extraFilesSummary([]string{"/a/b.jpg", "/a/c.pdf", "/a/d.png", "/a/e.zip"})
	if !strings.Contains(summary, "+ 4 outros arquivos:") || !strings.Contains(summary, "e mais 1") {
		t.Fatalf("resumo de arquivos inesperados: %q", summary)
	}
}

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "orig.bin")
	dst := filepath.Join(dir, "copy.bin")
	want := []byte("conteudo-teste-midia")
	if err := os.WriteFile(src, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatalf("copyFile: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("conteúdo divergente: %q != %q", got, want)
	}
}

func TestIsPDF(t *testing.T) {
	if !IsPDF("", "application/pdf", "") {
		t.Fatal("esperava true para MIME application/pdf")
	}
	if !IsPDF("", "", "boleto.PDF") {
		t.Fatal("esperava true para extensão .PDF")
	}
	dir := t.TempDir()
	magicFile := filepath.Join(dir, "sem-extensao")
	if err := os.WriteFile(magicFile, []byte("%PDF-1.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !IsPDF(magicFile, "application/octet-stream", "sem-extensao") {
		t.Fatal("esperava true para arquivo com cabeçalho %PDF-")
	}
	nonPDF := filepath.Join(dir, "notas.txt")
	if err := os.WriteFile(nonPDF, []byte("ola mundo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if IsPDF(nonPDF, "text/plain", "notas.txt") {
		t.Fatal("esperava false para arquivo texto")
	}
}
