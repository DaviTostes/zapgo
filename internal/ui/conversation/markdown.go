package conversation

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/davitostes/zapgo/internal/ui/theme"
)

var (
	codeBlockPattern  = regexp.MustCompile("(?s)```(.*?)```")
	inlineCodePattern = regexp.MustCompile("`([^`\\n]+)`")
	boldPattern       = regexp.MustCompile(`\*([^\s*](?:[^*\n]*[^\s*])?)\*`)
	italicPattern     = regexp.MustCompile(`(^|[^\pL\pN])_([^\s_](?:[^_\n]*[^\s_])?)_([^\pL\pN]|$)`)
	strikePattern     = regexp.MustCompile(`~([^\s~](?:[^~\n]*[^\s~])?)~`)
	rawURLPattern     = regexp.MustCompile(`https?://[^\s<>"']+`)
)

// MentionPair liga o usuário citado (@5511...) ao nome exibido.
type MentionPair struct {
	User string
	Name string
}

// renderMessageHTML converte o texto em HTML aplicando menções com destaque.
// Devolve o HTML e se alguma menção foi aplicada.
func renderMessageHTML(text string, pairs []MentionPair) (string, bool) {
	return renderMessageHTMLWithColor(text, pairs, theme.Current().Link)
}

func renderMessageHTMLWithColor(text string, pairs []MentionPair, linkColor string) (string, bool) {
	if len(pairs) == 0 {
		return "", false
	}

	// Ordena tokens mais longos primeiro para evitar que @5511 case dentro de @55119999.
	sorted := make([]MentionPair, 0, len(pairs))
	for _, p := range pairs {
		if p.User != "" && strings.Contains(text, "@"+p.User) {
			sorted = append(sorted, p)
		}
	}
	if len(sorted) == 0 {
		return "", false
	}
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i].User) > len(sorted[j].User)
	})

	htmlOut, applied := formatWhatsAppHTML(text, sorted, linkColor)
	return htmlOut, applied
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
	out, _ := formatWhatsAppHTML(text, nil, theme.Current().Link)
	return out
}

func whatsappHTMLWithColor(text, linkColor string) string {
	out, _ := formatWhatsAppHTML(text, nil, linkColor)
	return out
}

func formatWhatsAppHTML(text string, mentions []MentionPair, linkColor string) (string, bool) {
	if text == "" {
		return "", false
	}

	// Escolhe um sentinela único que não apareça no texto original.
	sentinel := "\uE000"
	for strings.Contains(text, sentinel) {
		sentinel += "\uE001"
	}
	ph := func(kind string, idx int) string {
		return fmt.Sprintf("%s%s%d%s", sentinel, kind, idx, sentinel)
	}

	var codes []string
	addCode := func(rawInner, open, close string) string {
		codes = append(codes, open+html.EscapeString(rawInner)+close)
		return ph("C", len(codes)-1)
	}

	// 1. Extrai blocos de código e código inline ANTES de URLs, formatação e menções.
	work := codeBlockPattern.ReplaceAllStringFunc(text, func(match string) string {
		inner := codeBlockPattern.FindStringSubmatch(match)[1]
		return addCode(strings.Trim(inner, "\n"), "<pre>", "</pre>")
	})
	work = inlineCodePattern.ReplaceAllStringFunc(work, func(match string) string {
		inner := inlineCodePattern.FindStringSubmatch(match)[1]
		return addCode(inner, "<code>", "</code>")
	})

	// 2. Extrai URLs ANTES de _itálico_ / *negrito* / ~riscado~ e do escape HTML
	//    para não corromper URLs com _ ou ~ nem engolir entidades como &gt; / &#34;.
	var links []string
	work = rawURLPattern.ReplaceAllStringFunc(work, func(raw string) string {
		trimmed, tail := trimURLTrailingPunct(raw)
		if trimmed == "" {
			return raw
		}
		esc := html.EscapeString(trimmed)
		links = append(links, `<a href="`+esc+`"><span style="color:`+linkColor+`;">`+esc+`</span></a>`)
		return ph("L", len(links)-1) + tail
	})

	// 3. Extrai menções respeitando fronteiras de palavra (fora de código/URL).
	var mentionHTML []string
	if len(mentions) > 0 {
		for _, pair := range mentions {
			token := "@" + pair.User
			if !strings.Contains(work, token) {
				continue
			}
			name := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(pair.Name), "@"))
			if name == "" {
				name = pair.User
			}
			replaced, count := replaceMentionToken(work, token, ph("N", len(mentionHTML)))
			if count > 0 {
				mentionHTML = append(mentionHTML, `<span style="color:`+linkColor+`;font-weight:600;">@`+html.EscapeString(name)+`</span>`)
				work = replaced
			}
		}
	}

	// 4. Escapa HTML e aplica formatação WhatsApp.
	escaped := html.EscapeString(work)
	escaped = boldPattern.ReplaceAllString(escaped, "<b>$1</b>")
	escaped = italicPattern.ReplaceAllString(escaped, "$1<i>$2</i>$3")
	escaped = strikePattern.ReplaceAllString(escaped, "<s>$1</s>")
	escaped = strings.ReplaceAll(escaped, "\n", "<br/>")

	// 5. Restaura placeholders na ordem inversa.
	for i, m := range mentionHTML {
		escaped = strings.ReplaceAll(escaped, ph("N", i), m)
	}
	for i, l := range links {
		escaped = strings.ReplaceAll(escaped, ph("L", i), l)
	}
	for i, c := range codes {
		escaped = strings.ReplaceAll(escaped, ph("C", i), c)
	}
	return escaped, len(mentionHTML) > 0
}

func trimURLTrailingPunct(raw string) (string, string) {
	end := len(raw)
	for end > 0 {
		ch := raw[end-1]
		switch ch {
		case '.', ',', ';', ':', '!', '?':
			end--
		case ')':
			if strings.Count(raw[:end], "(") < strings.Count(raw[:end], ")") {
				end--
			} else {
				return raw[:end], raw[end:]
			}
		case ']':
			if strings.Count(raw[:end], "[") < strings.Count(raw[:end], "]") {
				end--
			} else {
				return raw[:end], raw[end:]
			}
		default:
			return raw[:end], raw[end:]
		}
	}
	return raw[:end], raw[end:]
}

func replaceMentionToken(s, token, placeholder string) (string, int) {
	var b strings.Builder
	b.Grow(len(s))
	count := 0
	for i := 0; i < len(s); {
		idx := strings.Index(s[i:], token)
		if idx < 0 {
			b.WriteString(s[i:])
			break
		}
		pos := i + idx
		end := pos + len(token)

		// Verifica fronteira anterior (evita e-mails como foo@5511...).
		leftOK := pos == 0
		if !leftOK {
			prev, _ := utf8.DecodeLastRuneInString(s[:pos])
			leftOK = !unicode.IsLetter(prev) && !unicode.IsDigit(prev) && prev != '_'
		}
		// Verifica fronteira posterior (evita @5511 casar dentro de @55119999).
		rightOK := end == len(s)
		if !rightOK {
			next, _ := utf8.DecodeRuneInString(s[end:])
			rightOK = !unicode.IsLetter(next) && !unicode.IsDigit(next)
		}

		b.WriteString(s[i:pos])
		if leftOK && rightOK {
			b.WriteString(placeholder)
			count++
		} else {
			b.WriteString(token)
		}
		i = end
	}
	return b.String(), count
}
