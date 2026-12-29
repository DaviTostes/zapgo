package conversation

import (
	"strings"
	"testing"
	"time"

	"github.com/davitostes/zapgo/internal/store"
)

func TestMarkdownURLsWithFormattingCharactersAndPunctuation(t *testing.T) {
	got := whatsappHTMLWithColor("Veja https://example.com/foo_bar_baz_(ok). Legal!", "#7aa2f7")
	if !strings.Contains(got, `href="https://example.com/foo_bar_baz_(ok)"`) {
		t.Fatalf("URL corrompida ou pontuação incluída no href: %q", got)
	}
	if strings.Contains(got, "<i>bar</i>") {
		t.Fatalf("sublinhados dentro da URL viraram itálico: %q", got)
	}
	if !strings.HasSuffix(got, ". Legal!") {
		t.Fatalf("pontuação final fora da URL deveria permanecer: %q", got)
	}
}

func TestMarkdownMentionsRespectBoundariesAndCode(t *testing.T) {
	pairs := []MentionPair{
		{User: "5511", Name: "Curto"},
		{User: "55119999", Name: "Longo"},
	}
	input := "oi @55119999, e-mail foo@5511.com e `@55119999` e á@5511"
	got, ok := renderMessageHTMLWithColor(input, pairs, "#7aa2f7")
	if !ok {
		t.Fatal("esperava menção aplicada")
	}
	if !strings.Contains(got, ">@Longo</span>") {
		t.Fatalf("menção mais longa não foi aplicada: %q", got)
	}
	if strings.Contains(got, "@Curto") {
		t.Fatalf("menção curta não deveria casar em e-mail ou prefixo: %q", got)
	}
	if !strings.Contains(got, "<code>@55119999</code>") {
		t.Fatalf("menção dentro de código inline não deveria ser substituída: %q", got)
	}
}

func TestFoldDiacriticsAndEmojiMatches(t *testing.T) {
	if got := foldDiacritics("Coração Café Ação"); got != "coracao cafe acao" {
		t.Fatalf("foldDiacritics = %q", got)
	}
	heart := emojiEntry{char: "❤️", name: "coração", keywords: "amor"}
	if !emojiMatches(heart, "coracao") || !emojiMatches(heart, "CORAÇÃO") {
		t.Fatal("busca por coração com/sem acento deveria casar")
	}
	if emojiMatches(heart, "pizza") {
		t.Fatal("pizza não deveria casar com coração")
	}
}

func TestUTF16Prefix(t *testing.T) {
	// "😀" ocupa 2 code units em UTF-16.
	s := "😀 @ana teste"
	if got := utf16Prefix(s, 7); got != "😀 @ana" {
		t.Fatalf("utf16Prefix = %q, quer %q", got, "😀 @ana")
	}
}

func TestComputeDragRange(t *testing.T) {
	ids := []string{"m1", "m2", "m3", "m4", "m5"}
	base := map[string]bool{"m1": true}

	// Arraste para baixo a partir de m2 até m4 seleciona m2..m4 preservando m1.
	got := computeDragRange(ids, base, "m2", "m4", true)
	for _, id := range []string{"m1", "m2", "m3", "m4"} {
		if !got[id] {
			t.Fatalf("esperava %s selecionado em %v", id, got)
		}
	}
	if got["m5"] {
		t.Fatalf("m5 não deveria estar selecionado: %v", got)
	}

	// Recuar o mouse de volta para m3 desmarca m4.
	back := computeDragRange(ids, base, "m2", "m3", true)
	if back["m4"] {
		t.Fatalf("recuo deveria desmarcar m4: %v", back)
	}
	if !back["m1"] || !back["m2"] || !back["m3"] {
		t.Fatalf("recuo perdeu seleção esperada: %v", back)
	}

	// Arraste para cima (anchor > current) também funciona.
	up := computeDragRange(ids, nil, "m4", "m2", true)
	if len(up) != 3 || !up["m2"] || !up["m3"] || !up["m4"] {
		t.Fatalf("arraste para cima falhou: %v", up)
	}

	// Arraste de desmarcação remove apenas a faixa arrastada.
	desel := computeDragRange(ids, map[string]bool{"m1": true, "m2": true, "m3": true, "m5": true}, "m2", "m3", false)
	if !desel["m1"] || !desel["m5"] || desel["m2"] || desel["m3"] {
		t.Fatalf("arraste de desmarcação falhou: %v", desel)
	}
}

func TestFormatCopiedMessages(t *testing.T) {
	ts := time.Date(2026, 5, 10, 14, 35, 0, 0, time.Local).UnixMilli()
	one := formatCopiedMessages([]store.Message{{Kind: "text", Text: "Oi!", FromMe: true, Timestamp: ts}})
	if one != "Oi!" {
		t.Fatalf("mensagem única = %q, quer %q", one, "Oi!")
	}

	multi := formatCopiedMessages([]store.Message{
		{Kind: "text", Text: "Tudo bem?", SenderName: "Maria", Timestamp: ts},
		{Kind: "text", Text: "Tudo ótimo!", FromMe: true, Timestamp: ts + 60_000},
	})
	want := "[14:35] Maria: Tudo bem?\n[14:36] Você: Tudo ótimo!"
	if multi != want {
		t.Fatalf("múltiplas mensagens =\n%q\nquer:\n%q", multi, want)
	}
}

func TestVideoCardSize(t *testing.T) {
	// 16:9 horizontal
	w, h := videoCardSize(1920, 1080, 72, 72)
	if w != 296 || h != 167 {
		t.Fatalf("16:9 = %dx%d, quer 296x167", w, h)
	}
	// 9:16 vertical (Reels/celular)
	w, h = videoCardSize(720, 1280, 72, 72)
	if w != 236 || h != 340 {
		t.Fatalf("9:16 = %dx%d, quer 236x340", w, h)
	}
	// 1:1 quadrado
	w, h = videoCardSize(720, 720, 0, 0)
	if w != 296 || h != 296 {
		t.Fatalf("1:1 = %dx%d, quer 296x296", w, h)
	}
	// Fallback sem dimensões conhecidas
	w, h = videoCardSize(0, 0, 0, 0)
	if w != 296 || h != 174 {
		t.Fatalf("default = %dx%d, quer 296x174", w, h)
	}
}
