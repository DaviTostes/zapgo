package mediaview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/davitostes/zapgo/internal/ui/avatars"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
)

// ConfirmSend exibe um diálogo de pré-visualização para confirmar o envio de
// uma ou mais mídias com legenda opcional. Retorna (legenda, true) se o usuário
// confirmar ou ("", false) se cancelar.
func ConfirmSend(parent *qt.QWidget, paths []string, initialCaption string) (string, bool) {
	if len(paths) == 0 {
		return "", false
	}

	first := paths[0]
	title, subtitle := confirmHeader(paths)

	shell := modal.NewShell(parent, title, subtitle)
	defer shell.DeleteLater()
	shell.SetMinimumWidth(500)

	t := theme.Current()
	card := qt.NewQFrame2()
	card.SetObjectName(*qt.NewQAnyStringView3("modalCard"))
	cardLayout := qt.NewQVBoxLayout2()
	cardLayout.SetContentsMargins(14, 14, 14, 14)
	cardLayout.SetSpacing(10)

	if isPreviewImageExt(first) {
		pm := avatars.LoadCapped(first, 460, 320)
		if pm != nil && !pm.IsNull() {
			imgLabel := qt.NewQLabel3("")
			imgLabel.SetAlignment(qt.AlignCenter)
			imgLabel.SetPixmap(pm)
			cardLayout.AddWidget(imgLabel.QWidget)

			if w, h := avatars.Size(first); w > 0 && h > 0 {
				meta := fmt.Sprintf("%d × %d", w, h)
				if info, err := os.Stat(first); err == nil {
					meta += " · " + formatFileSize(info.Size())
				}
				metaLabel := modal.Hint(meta)
				metaLabel.SetAlignment(qt.AlignCenter)
				cardLayout.AddWidget(metaLabel.QWidget)
			}
		} else {
			cardLayout.AddWidget(buildFilePreviewRow(first, t))
		}
	} else if IsPDF(first, "", first) {
		if cover, pages := PDFPreview(first, 360, 220); cover != nil && !cover.IsNull() {
			imgLabel := qt.NewQLabel3("")
			imgLabel.SetAlignment(qt.AlignCenter)
			imgLabel.SetPixmap(cover)
			imgLabel.SetStyleSheet("background:#ffffff;border-radius:10px;")
			cardLayout.AddWidget(imgLabel.QWidget)

			metaParts := []string{"PDF"}
			if pages == 1 {
				metaParts = append(metaParts, "1 página")
			} else if pages > 1 {
				metaParts = append(metaParts, fmt.Sprintf("%d páginas", pages))
			}
			if info, err := os.Stat(first); err == nil {
				metaParts = append(metaParts, formatFileSize(info.Size()))
			}
			metaLabel := modal.Hint(strings.Join(metaParts, " · "))
			metaLabel.SetAlignment(qt.AlignCenter)
			cardLayout.AddWidget(metaLabel.QWidget)
		} else {
			cardLayout.AddWidget(buildFilePreviewRow(first, t))
		}
	} else {
		cardLayout.AddWidget(buildFilePreviewRow(first, t))
	}

	if len(paths) > 1 {
		extra := extraFilesSummary(paths[1:])
		extraLabel := modal.Hint(extra)
		extraLabel.SetWordWrap(true)
		extraLabel.SetAlignment(qt.AlignCenter)
		cardLayout.AddWidget(extraLabel.QWidget)
	}

	card.SetLayout(cardLayout.QLayout)
	shell.Add(card.QWidget)

	singleSticker := len(paths) == 1 && strings.EqualFold(filepath.Ext(first), ".webp")

	var captionEdit *qt.QPlainTextEdit
	if singleSticker {
		hint := modal.Hint("Figurinhas WebP são enviadas sem legenda.")
		shell.Add(hint.QWidget)
	} else {
		captionEdit = qt.NewQPlainTextEdit2()
		captionEdit.SetPlaceholderText("Adicionar legenda (opcional) · Enter envia, Shift+Enter quebra linha")
		captionEdit.SetPlainText(strings.TrimSpace(initialCaption))
		captionEdit.SetFixedHeight(74)
		captionEdit.SetTabChangesFocus(true)
		captionEdit.OnKeyPressEvent(func(super func(event *qt.QKeyEvent), event *qt.QKeyEvent) {
			key := qt.Key(event.Key())
			if key == qt.Key_Escape {
				shell.Reject()
				return
			}
			if (key == qt.Key_Return || key == qt.Key_Enter) && event.Modifiers()&qt.ShiftModifier == 0 {
				shell.Accept()
				return
			}
			super(event)
		})
		shell.Add(captionEdit.QWidget)
	}

	cancelBtn := modal.Secondary("Cancelar")
	sendLabel := "Enviar"
	if len(paths) > 1 {
		sendLabel = fmt.Sprintf("Enviar (%d)", len(paths))
	}
	sendBtn := modal.Primary(sendLabel)
	sendBtn.SetDefault(true)
	cancelBtn.OnClicked(func() { shell.Reject() })
	sendBtn.OnClicked(func() { shell.Accept() })

	shell.Footer(cancelBtn, sendBtn)
	shell.AdjustSize()

	if captionEdit != nil {
		captionEdit.SetFocus()
		cursor := captionEdit.TextCursor()
		cursor.MovePosition(qt.QTextCursor__End)
		captionEdit.SetTextCursor(cursor)
	} else {
		sendBtn.SetFocus()
	}

	if shell.Exec() != int(qt.QDialog__Accepted) {
		return "", false
	}
	if captionEdit == nil {
		return "", true
	}
	return strings.TrimSpace(captionEdit.ToPlainText()), true
}

func buildFilePreviewRow(path string, t theme.Theme) *qt.QWidget {
	row := qt.NewQWidget2()
	layout := qt.NewQHBoxLayout2()
	layout.SetContentsMargins(6, 10, 6, 10)
	layout.SetSpacing(14)

	iconName := "attach"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v", ".mov", ".mkv", ".webm":
		iconName = "play"
	case ".ogg", ".opus", ".mp3", ".m4a", ".wav":
		iconName = "mic"
	}

	badge := qt.NewQLabel3("")
	badge.SetFixedSize2(48, 48)
	badge.SetAlignment(qt.AlignCenter)
	badge.SetStyleSheet(fmt.Sprintf(
		"background-color:%s;border-radius:14px;",
		theme.RGBA(t.Accent, 0.16),
	))
	if pm := icons.ColoredPixmap(iconName, t.Accent, 24); pm != nil {
		badge.SetPixmap(pm)
	}

	name := displayPathName(path)
	nameLabel := qt.NewQLabel3(name)
	nameLabel.SetObjectName(*qt.NewQAnyStringView3("modalRowTitle"))
	nameLabel.SetWordWrap(true)

	metaParts := []string{}
	if ext := strings.TrimPrefix(strings.ToUpper(filepath.Ext(path)), "."); ext != "" {
		metaParts = append(metaParts, ext)
	}
	if info, err := os.Stat(path); err == nil {
		metaParts = append(metaParts, formatFileSize(info.Size()))
	}
	metaLabel := modal.Hint(strings.Join(metaParts, " · "))

	textCol := qt.NewQVBoxLayout2()
	textCol.SetContentsMargins(0, 0, 0, 0)
	textCol.SetSpacing(3)
	textCol.AddWidget(nameLabel.QWidget)
	textCol.AddWidget(metaLabel.QWidget)

	layout.AddWidget(badge.QWidget)
	layout.AddLayout2(textCol.QLayout, 1)
	row.SetLayout(layout.QLayout)
	return row
}

func confirmHeader(paths []string) (title, subtitle string) {
	if len(paths) > 1 {
		var total int64
		for _, p := range paths {
			if info, err := os.Stat(p); err == nil {
				total += info.Size()
			}
		}
		if total > 0 {
			return fmt.Sprintf("Enviar %d arquivos", len(paths)), "Tamanho total: " + formatFileSize(total)
		}
		return fmt.Sprintf("Enviar %d arquivos", len(paths)), "Revise os arquivos antes de enviar."
	}

	first := paths[0]
	ext := strings.ToLower(filepath.Ext(first))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp":
		title = "Enviar imagem"
	case ".webp":
		title = "Enviar figurinha"
	case ".mp4", ".m4v", ".mov", ".mkv", ".webm":
		title = "Enviar vídeo"
	case ".ogg", ".opus", ".mp3", ".m4a", ".wav":
		title = "Enviar áudio"
	default:
		title = "Enviar arquivo"
	}

	name := displayPathName(first)
	if info, err := os.Stat(first); err == nil && !isPreviewImageExt(first) {
		subtitle = name + " · " + formatFileSize(info.Size())
	} else {
		subtitle = name
	}
	return title, subtitle
}

func displayPathName(path string) string {
	base := filepath.Base(path)
	if strings.HasPrefix(base, "zapgo-paste-") && strings.HasSuffix(strings.ToLower(base), ".png") {
		return "Imagem da área de transferência"
	}
	return base
}

func extraFilesSummary(rest []string) string {
	if len(rest) == 0 {
		return ""
	}
	names := make([]string, 0, min(3, len(rest)))
	for i := 0; i < len(rest) && i < 3; i++ {
		names = append(names, displayPathName(rest[i]))
	}
	prefix := "+ 1 outro arquivo: "
	if len(rest) > 1 {
		prefix = fmt.Sprintf("+ %d outros arquivos: ", len(rest))
	}
	out := prefix + strings.Join(names, ", ")
	if len(rest) > 3 {
		out += fmt.Sprintf(" e mais %d", len(rest)-3)
	}
	return out
}

func isPreviewImageExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return true
	}
	return false
}

func formatFileSize(bytes int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case bytes >= mb:
		return fmt.Sprintf("%.1f MB", float64(bytes)/mb)
	case bytes >= kb:
		return fmt.Sprintf("%.0f KB", float64(bytes)/kb)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}
