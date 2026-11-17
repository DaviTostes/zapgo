package conversation

import (
	"strings"
	"testing"
)

func TestWhatsAppHTML(t *testing.T) {
	got := whatsappHTML("*negrito* _itálico_ ~riscado~ `código`\nhttps://example.com")
	for _, want := range []string{"<b>negrito</b>", "<i>itálico</i>", "<s>riscado</s>", "<code>código</code>", `href="https://example.com"`, "<br/>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("faltou %q em %q", want, got)
		}
	}
	if !strings.Contains(got, "<a href=") {
		t.Fatalf("link não gerado: %q", got)
	}
}

func TestWhatsAppHTMLEscapesHTML(t *testing.T) {
	got := whatsappHTML("<script>alert(1)</script>")
	if strings.Contains(got, "<script>") {
		t.Fatalf("HTML não foi escapado: %q", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Fatalf("escape inesperado: %q", got)
	}
}
