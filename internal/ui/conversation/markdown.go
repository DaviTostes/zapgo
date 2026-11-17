package conversation

import (
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/davitostes/zapgo/internal/ui/theme"
)

var (
	codeBlockPattern  = regexp.MustCompile("(?s)```(.*?)```")
	inlineCodePattern = regexp.MustCompile("`([^`\\n]+)`")
	boldPattern       = regexp.MustCompile(`\*([^\s*](?:[^*\n]*[^\s*])?)\*`)
	italicPattern     = regexp.MustCompile(`(^|[^\pL\pN])_([^\s_](?:[^_\n]*[^\s_])?)_([^\pL\pN]|$)`)
	strikePattern     = regexp.MustCompile(`~([^\s~](?:[^~\n]*[^\s~])?)~`)
	linkPattern       = regexp.MustCompile(`https?://[^\s<>"]+`)
)

// MentionPair liga o usuário citado (@5511...) ao nome exibido.
type MentionPair struct {
	User string
	Name string
}

// renderMessageHTML converte o texto em HTML aplicando menções com destaque.
// Devolve o HTML e se alguma menção foi aplicada.
func renderMessageHTML(text string, pairs []MentionPair) (string, bool) {
	if len(pairs) == 0 {
		return "", false
	}

	work := text
	spans := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		if pair.User == "" {
			continue
		}
		token := "@" + pair.User
		if !strings.Contains(work, token) {
			continue
		}
		name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(pair.Name), "@"))
		if name == "" {
			name = pair.User
		}
		index := len(spans)
		spans = append(spans, html.EscapeString(name))
		work = strings.ReplaceAll(work, token, fmt.Sprintf("\x00N%d\x00", index))
	}
	if len(spans) == 0 {
		return "", false
	}

	converted := whatsappHTML(work)
	link := theme.Current().Link
	for i, name := range spans {
		converted = strings.ReplaceAll(
			converted,
			fmt.Sprintf("\x00N%d\x00", i),
			`<span style="color:`+link+`;font-weight:600;">@`+name+`</span>`,
		)
	}

	// Remove destaque de links gerados dentro da menção (não há link aqui).
	return converted, true
}

// needsRichText informa se o texto exige conversão para HTML/formatação.
func needsRichText(text string) bool {
	if strings.ContainsAny(text, "*_`~") || strings.Contains(text, "\n") {
		return true
	}
	return strings.Contains(text, "http://") || strings.Contains(text, "https://")
}

// whatsappHTML converte a formatação do WhatsApp em HTML seguro para o QLabel.
func whatsappHTML(text string) string {
	if text == "" {
		return ""
	}

	escaped := html.EscapeString(text)

	var codes []string
	addCode := func(inner, open, close string) string {
		codes = append(codes, open+inner+close)
		return fmt.Sprintf("\x00C%d\x00", len(codes)-1)
	}

	escaped = codeBlockPattern.ReplaceAllStringFunc(escaped, func(match string) string {
		inner := codeBlockPattern.FindStringSubmatch(match)[1]
		return addCode(strings.Trim(inner, "\n"), "<pre>", "</pre>")
	})
	escaped = inlineCodePattern.ReplaceAllStringFunc(escaped, func(match string) string {
		inner := inlineCodePattern.FindStringSubmatch(match)[1]
		return addCode(inner, "<code>", "</code>")
	})

	escaped = boldPattern.ReplaceAllString(escaped, "<b>$1</b>")
	escaped = italicPattern.ReplaceAllString(escaped, "$1<i>$2</i>$3")
	escaped = strikePattern.ReplaceAllString(escaped, "<s>$1</s>")
	linkColor := theme.Current().Link
	escaped = linkPattern.ReplaceAllStringFunc(escaped, func(url string) string {
		return `<a href="` + url + `"><span style="color:` + linkColor + `;">` + url + `</span></a>`
	})

	escaped = strings.ReplaceAll(escaped, "\n", "<br/>")

	for i, code := range codes {
		escaped = strings.ReplaceAll(escaped, fmt.Sprintf("\x00C%d\x00", i), code)
	}
	return escaped
}
