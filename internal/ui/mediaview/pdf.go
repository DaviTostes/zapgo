package mediaview

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/davitostes/zapgo/internal/ui/modal"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/pdf"
)

type pdfCoverEntry struct {
	pixmap    *qt.QPixmap
	pageCount int
}

var (
	pdfCoverMu    sync.Mutex
	pdfCoverCache = map[string]pdfCoverEntry{}
)

// IsPDF informa se o arquivo/mídia é um documento PDF (por extensão, MIME ou cabeçalho).
func IsPDF(path, mimeType, fileName string) bool {
	if strings.EqualFold(strings.TrimSpace(mimeType), "application/pdf") {
		return true
	}
	if strings.EqualFold(filepath.Ext(fileName), ".pdf") || strings.EqualFold(filepath.Ext(path), ".pdf") {
		return true
	}
	if strings.TrimSpace(path) == "" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var head [5]byte
	n, _ := f.Read(head[:])
	return n == 5 && bytes.Equal(head[:], []byte("%PDF-"))
}

// OpenDocumentOrPDF abre PDFs no leitor embutido e outros documentos no aplicativo do sistema.
func OpenDocumentOrPDF(parent *qt.QWidget, path, title, mimeType string) error {
	if IsPDF(path, mimeType, title) {
		ShowPDF(parent, path, title)
		return nil
	}
	return OpenDocument(path)
}

// PDFPreview renderiza a capa (topo da primeira página) e retorna a contagem de páginas
// com cache em memória para manter a rolagem da conversa fluida.
// Deve ser chamado na thread principal do Qt.
func PDFPreview(path string, width, maxHeight int) (*qt.QPixmap, int) {
	if strings.TrimSpace(path) == "" || width <= 0 || maxHeight <= 0 {
		return nil, 0
	}
	key := fmt.Sprintf("%s|%dx%d", path, width, maxHeight)
	pdfCoverMu.Lock()
	if entry, ok := pdfCoverCache[key]; ok {
		pdfCoverMu.Unlock()
		return entry.pixmap, entry.pageCount
	}
	pdfCoverMu.Unlock()

	doc := pdf.NewQPdfDocument()
	defer func() {
		doc.Close()
		doc.Delete()
	}()
	if doc.Load(path) != pdf.QPdfDocument__None {
		return nil, 0
	}
	pages := doc.PageCount()
	if pages <= 0 {
		return nil, 0
	}

	ptSize := doc.PagePointSize(0)
	pw, ph := 595.0, 842.0
	if ptSize != nil && ptSize.Width() > 0 && ptSize.Height() > 0 {
		pw, ph = ptSize.Width(), ptSize.Height()
	}

	renderW := width
	renderH := int(math.Round(float64(renderW) * (ph / pw)))
	if renderH < 64 {
		renderH = 64
	}
	if renderH > maxHeight*3 {
		renderH = maxHeight * 3
	}

	qsz := qt.NewQSize2(renderW, renderH)
	img := doc.Render(0, *qsz)
	qsz.Delete()
	if img == nil || img.IsNull() {
		return nil, pages
	}

	pm := qt.QPixmap_FromImage(img)
	if pm == nil || pm.IsNull() {
		return nil, pages
	}
	// Recorta o topo da página (como no WhatsApp Web) e arredonda os cantos superiores.
	if pm.Height() > maxHeight {
		pm = pm.Copy(0, 0, pm.Width(), maxHeight)
	}
	pm = roundTopCorners(pm, 11)

	pdfCoverMu.Lock()
	if len(pdfCoverCache) >= 16 {
		clear(pdfCoverCache)
	}
	pdfCoverCache[key] = pdfCoverEntry{pixmap: pm, pageCount: pages}
	pdfCoverMu.Unlock()
	return pm, pages
}

// TrimCaches libera capas de PDF em cache quando a conversa troca ou vai para a bandeja.
func TrimCaches() {
	pdfCoverMu.Lock()
	clear(pdfCoverCache)
	pdfCoverMu.Unlock()
}

func roundTopCorners(src *qt.QPixmap, radius float64) *qt.QPixmap {
	if src == nil || src.IsNull() {
		return src
	}
	w, h := src.Width(), src.Height()
	out := qt.NewQPixmap2(w, h)
	transparent := qt.NewQColor2(qt.Transparent)
	out.FillWithFillColor(transparent)
	transparent.Delete()

	painter := qt.NewQPainter2(out.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)

	path := qt.NewQPainterPath()
	r := radius
	if r > float64(h)/2 {
		r = float64(h) / 2
	}
	if r > float64(w)/2 {
		r = float64(w) / 2
	}
	fw, fh := float64(w), float64(h)
	path.MoveTo2(0, fh)
	path.LineTo2(0, r)
	path.QuadTo2(0, 0, r, 0)
	path.LineTo2(fw-r, 0)
	path.QuadTo2(fw, 0, fw, r)
	path.LineTo2(fw, fh)
	path.CloseSubpath()

	painter.SetClipPath(path)
	paper := qt.NewQColor6("#ffffff")
	painter.FillRect6(out.Rect(), paper)
	paper.Delete()
	painter.DrawPixmap9(0, 0, src)
	painter.End()
	painter.Delete()
	path.Delete()
	out.GoGC()
	return out
}

// ShowPDF abre um leitor de PDF nativo (Qt 6 PdfWidgets) em um diálogo modal.
func ShowPDF(parent *qt.QWidget, path, title string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	displayTitle := strings.TrimSpace(title)
	if displayTitle == "" {
		displayTitle = filepath.Base(path)
	}

	maxW, maxH := maxViewerBounds()
	dialog := qt.NewQDialog(parent)
	defer dialog.DeleteLater()
	dialog.SetWindowTitle(displayTitle)
	dialog.Resize(min(1040, max(760, maxW)), min(820, max(580, maxH+60)))

	doc := pdf.NewQPdfDocument2(dialog.QObject)
	defer doc.Close()

	loadErr := doc.Load(path)
	for loadErr == pdf.QPdfDocument__IncorrectPassword {
		pass, ok := modal.PromptWithPlaceholder(
			parent,
			"PDF protegido por senha",
			"Informe a senha para abrir “"+displayTitle+"”:",
			"",
			"Senha do documento",
		)
		if !ok {
			return
		}
		doc.SetPassword(pass)
		loadErr = doc.Load(path)
	}
	if loadErr != pdf.QPdfDocument__None {
		if modal.Ask(parent, modal.Confirm{
			Title:   "Abrir PDF",
			Message: "Não foi possível renderizar este PDF internamente. Deseja abrir no visualizador padrão do sistema?",
			Confirm: "Abrir externo",
		}) {
			_ = OpenDocument(path)
		}
		return
	}

	pageCount := doc.PageCount()
	if pageCount < 1 {
		modal.Warn(parent, "PDF vazio", "Este documento PDF não possui páginas exibíveis.")
		return
	}

	view := pdf.NewQPdfView(dialog.QWidget)
	view.SetDocument(doc)
	view.SetPageMode(pdf.QPdfView__MultiPage)
	view.SetZoomMode(pdf.QPdfView__FitToWidth)
	view.SetPageSpacing(14)
	margins := qt.NewQMargins2(16, 16, 16, 16)
	view.SetDocumentMargins(*margins)
	margins.Delete()
	view.SetFrameShape(qt.QFrame__NoFrame)

	nav := view.PageNavigator()

	const defaultHint = "Ctrl+C copia texto da página · Ctrl+S salva · Ctrl+Scroll zoom · Esc fecha"
	hint := modal.Hint(defaultHint)
	hintReset := qt.NewQTimer2(dialog.QObject)
	hintReset.SetSingleShot(true)
	hintReset.OnTimeout(func() { hint.SetText(defaultHint) })
	flashHint := func(msg string) {
		hint.SetText(msg)
		hintReset.Start(2400)
	}

	// Controles da barra superior
	prevBtn := modal.Secondary("◀")
	prevBtn.SetFixedWidth(40)
	prevBtn.SetToolTip("Página anterior")

	pageInput := qt.NewQLineEdit2()
	pageInput.SetFixedWidth(54)
	pageInput.SetAlignment(qt.AlignCenter)
	pageInput.SetText("1")
	pageInput.SetToolTip("Digite o número da página e pressione Enter")

	totalLabel := modal.Hint(fmt.Sprintf("de %d", pageCount))

	nextBtn := modal.Secondary("▶")
	nextBtn.SetFixedWidth(40)
	nextBtn.SetToolTip("Próxima página")

	zoomOutBtn := modal.Secondary("−")
	zoomOutBtn.SetFixedWidth(38)
	zoomOutBtn.SetToolTip("Diminuir zoom (Ctrl+-)")

	zoomLabel := modal.Hint("Largura")
	zoomLabel.SetMinimumWidth(62)
	zoomLabel.SetAlignment(qt.AlignCenter)

	zoomInBtn := modal.Secondary("+")
	zoomInBtn.SetFixedWidth(38)
	zoomInBtn.SetToolTip("Aumentar zoom (Ctrl++)")

	fitWidthBtn := modal.Secondary("Largura")
	fitWidthBtn.SetToolTip("Ajustar à largura (Ctrl+0)")

	fitPageBtn := modal.Secondary("Página")
	fitPageBtn.SetToolTip("Ajustar página inteira")

	modeBtn := modal.Secondary("Contínuo")
	modeBtn.SetToolTip("Alternar entre rolagem contínua e página única")

	updatePageUI := func(page int) {
		if page < 0 {
			page = 0
		}
		if page >= pageCount {
			page = pageCount - 1
		}
		pageInput.SetText(strconv.Itoa(page + 1))
		prevBtn.SetEnabled(page > 0)
		nextBtn.SetEnabled(page < pageCount-1)
	}

	updateZoomLabel := func() {
		switch view.ZoomMode() {
		case pdf.QPdfView__FitToWidth:
			zoomLabel.SetText("Largura")
		case pdf.QPdfView__FitInView:
			zoomLabel.SetText("Página")
		default:
			pct := int(math.Round(view.ZoomFactor() * 100))
			zoomLabel.SetText(fmt.Sprintf("%d%%", pct))
		}
	}

	jumpToPage := func(page int) {
		if page < 0 {
			page = 0
		}
		if page >= pageCount {
			page = pageCount - 1
		}
		pt := qt.NewQPointF3(0, 0)
		nav.Jump2(page, pt)
		pt.Delete()
		updatePageUI(page)
	}

	applyCustomZoom := func(factor float64) {
		if factor < 0.25 {
			factor = 0.25
		}
		if factor > 4.0 {
			factor = 4.0
		}
		view.SetZoomMode(pdf.QPdfView__Custom)
		view.SetZoomFactor(factor)
		updateZoomLabel()
	}

	stepZoom := func(mult float64) {
		cur := view.ZoomFactor()
		if cur <= 0 {
			cur = 1.0
		}
		applyCustomZoom(cur * mult)
	}

	prevBtn.OnClicked(func() { jumpToPage(nav.CurrentPage() - 1) })
	nextBtn.OnClicked(func() { jumpToPage(nav.CurrentPage() + 1) })
	pageInput.OnReturnPressed(func() {
		n, err := strconv.Atoi(strings.TrimSpace(pageInput.Text()))
		if err != nil {
			updatePageUI(nav.CurrentPage())
			return
		}
		jumpToPage(n - 1)
		view.SetFocus()
	})
	nav.OnCurrentPageChanged(func(page int) { updatePageUI(page) })

	zoomOutBtn.OnClicked(func() { stepZoom(1.0 / 1.2) })
	zoomInBtn.OnClicked(func() { stepZoom(1.2) })
	fitWidthBtn.OnClicked(func() {
		view.SetZoomMode(pdf.QPdfView__FitToWidth)
		updateZoomLabel()
	})
	fitPageBtn.OnClicked(func() {
		view.SetZoomMode(pdf.QPdfView__FitInView)
		updateZoomLabel()
	})
	modeBtn.OnClicked(func() {
		if view.PageMode() == pdf.QPdfView__MultiPage {
			view.SetPageMode(pdf.QPdfView__SinglePage)
			modeBtn.SetText("Página única")
		} else {
			view.SetPageMode(pdf.QPdfView__MultiPage)
			modeBtn.SetText("Contínuo")
		}
	})
	view.OnZoomFactorChanged(func(float64) { updateZoomLabel() })
	view.OnZoomModeChanged(func(pdf.QPdfView__ZoomMode) { updateZoomLabel() })

	view.OnWheelEvent(func(super func(event *qt.QWheelEvent), event *qt.QWheelEvent) {
		if event.Modifiers()&qt.ControlModifier != 0 {
			delta := event.AngleDelta().Y()
			if delta > 0 {
				stepZoom(1.15)
			} else if delta < 0 {
				stepZoom(1.0 / 1.15)
			}
			event.Accept()
			return
		}
		super(event)
	})

	doCopyPageText := func() {
		page := nav.CurrentPage()
		if page < 0 || page >= pageCount {
			page = 0
		}
		sel := doc.GetAllText(page)
		if sel == nil {
			flashHint("Nenhum texto selecionável nesta página")
			return
		}
		text := strings.TrimSpace(sel.Text())
		if text == "" {
			flashHint("Esta página não contém texto selecionável (imagem/scan)")
			return
		}
		qt.QGuiApplication_Clipboard().SetText(text)
		flashHint(fmt.Sprintf("Texto da página %d copiado!", page+1))
	}

	doSave := func() {
		saved, err := SaveAs(dialog.QWidget, path, displayTitle)
		if err != nil {
			flashHint("Falha ao salvar: " + err.Error())
			return
		}
		if saved {
			flashHint("PDF salvo!")
		}
	}

	doExternal := func() {
		if err := OpenDocument(path); err != nil {
			flashHint(err.Error())
		}
	}

	bindShortcut := func(seq string, fn func()) {
		ks := qt.NewQKeySequence2(seq)
		sc := qt.NewQShortcut2(ks, dialog.QObject)
		ks.Delete()
		sc.OnActivated(fn)
	}
	bindShortcut("Ctrl+C", doCopyPageText)
	bindShortcut("Ctrl+S", doSave)
	bindShortcut("Ctrl+=", func() { stepZoom(1.2) })
	bindShortcut("Ctrl++", func() { stepZoom(1.2) })
	bindShortcut("Ctrl+-", func() { stepZoom(1.0 / 1.2) })
	bindShortcut("Ctrl+0", func() {
		view.SetZoomMode(pdf.QPdfView__FitToWidth)
		updateZoomLabel()
	})
	bindShortcut("Left", func() {
		if !pageInput.HasFocus() {
			jumpToPage(nav.CurrentPage() - 1)
		}
	})
	bindShortcut("Right", func() {
		if !pageInput.HasFocus() {
			jumpToPage(nav.CurrentPage() + 1)
		}
	})

	toolbar := qt.NewQFrame2()
	toolbar.SetObjectName(*qt.NewQAnyStringView3("pdfToolbar"))
	toolbar.SetAttribute(qt.WA_StyledBackground)
	tbLayout := qt.NewQHBoxLayout2()
	tbLayout.SetContentsMargins(10, 6, 10, 6)
	tbLayout.SetSpacing(6)
	tbLayout.AddWidget(prevBtn.QWidget)
	tbLayout.AddWidget(pageInput.QWidget)
	tbLayout.AddWidget(totalLabel.QWidget)
	tbLayout.AddWidget(nextBtn.QWidget)
	tbLayout.AddStretch()
	tbLayout.AddWidget(zoomOutBtn.QWidget)
	tbLayout.AddWidget(zoomLabel.QWidget)
	tbLayout.AddWidget(zoomInBtn.QWidget)
	tbLayout.AddSpacing(4)
	tbLayout.AddWidget(fitWidthBtn.QWidget)
	tbLayout.AddWidget(fitPageBtn.QWidget)
	tbLayout.AddWidget(modeBtn.QWidget)
	toolbar.SetLayout(tbLayout.QLayout)

	stage := qt.NewQFrame2()
	stage.SetObjectName(*qt.NewQAnyStringView3("mediaStage"))
	stageLayout := qt.NewQVBoxLayout2()
	stageLayout.SetContentsMargins(0, 0, 0, 0)
	stageLayout.AddWidget(view.QWidget)
	stage.SetLayout(stageLayout.QLayout)

	copyTextBtn := modal.Secondary("Copiar texto")
	copyTextBtn.SetToolTip("Copiar todo o texto da página atual (Ctrl+C)")
	copyTextBtn.OnClicked(doCopyPageText)

	saveBtn := modal.Secondary("Salvar como…")
	saveBtn.OnClicked(doSave)

	extBtn := modal.Secondary("Abrir externo")
	extBtn.OnClicked(doExternal)

	closeBtn := modal.Secondary("Fechar")
	closeBtn.OnClicked(func() { dialog.Accept() })

	footer := qt.NewQHBoxLayout2()
	footer.SetSpacing(8)
	footer.AddWidget(hint.QWidget)
	footer.AddStretch()
	footer.AddWidget(copyTextBtn.QWidget)
	footer.AddWidget(saveBtn.QWidget)
	footer.AddWidget(extBtn.QWidget)
	footer.AddWidget(closeBtn.QWidget)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(16, 14, 16, 14)
	layout.SetSpacing(10)
	layout.AddWidget(toolbar.QWidget)
	layout.AddWidget2(stage.QWidget, 1)
	layout.AddLayout(footer.QLayout)
	dialog.SetLayout(layout.QLayout)

	updatePageUI(0)
	updateZoomLabel()
	view.SetFocus()
	dialog.Exec()
}
