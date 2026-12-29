package icons

import (
	"fmt"
	"math"
	"sync"

	qt "github.com/mappu/miqt/qt6"
)

// TrayOption descreve um ícone disponível para a bandeja do sistema.
type TrayOption struct {
	ID   string
	Name string
}

// TrayOptions lista as opções de ícone da bandeja.
func TrayOptions() []TrayOption {
	return []TrayOption{
		{ID: "padrao", Name: "ZapGo"},
		{ID: "bolha", Name: "Bolha"},
		{ID: "raio", Name: "Raio"},
		{ID: "coracao", Name: "Coração"},
		{ID: "estrela", Name: "Estrela"},
		{ID: "lua", Name: "Lua"},
		{ID: "sol", Name: "Sol"},
		{ID: "folha", Name: "Folha"},
		{ID: "sinal", Name: "Sinal"},
		{ID: "monograma", Name: "Z"},
		{ID: "ponto", Name: "Ponto"},
		{ID: "anel", Name: "Anel"},
	}
}

func isTrayOption(id string) bool {
	for _, opt := range TrayOptions() {
		if opt.ID == id {
			return true
		}
	}
	return false
}

var (
	trayMu    sync.Mutex
	trayCache = map[string]*qt.QIcon{}
)

func trayKey(prefix, id, accent, accent2 string) string {
	if id == "bolha" {
		return fmt.Sprintf("%s|%s|%s|%s", prefix, id, accent, accent2)
	}
	return fmt.Sprintf("%s|%s", prefix, id)
}

// TrayIcon devolve o ícone de bandeja escolhido (em cache), com tamanhos de 16 a 128 px.
// accent e accent2 são usados pela opção "Bolha", que acompanha o tema.
func TrayIcon(id, accent, accent2 string) *qt.QIcon {
	if id == "" || id == "padrao" || !isTrayOption(id) {
		return App()
	}

	key := trayKey("full", id, accent, accent2)
	trayMu.Lock()
	if cached, ok := trayCache[key]; ok {
		trayMu.Unlock()
		return cached
	}
	trayMu.Unlock()

	icon := qt.NewQIcon()
	for _, size := range []int{16, 22, 24, 32, 48, 64, 128} {
		if pixmap := trayPixmap(id, accent, accent2, size); pixmap != nil {
			icon.AddPixmap(pixmap)
			pixmap.Delete()
		}
	}
	if icon.IsNull() {
		icon.Delete()
		return App()
	}

	trayMu.Lock()
	trayCache[key] = icon
	trayMu.Unlock()
	return icon
}

// TrayPreview devolve uma prévia leve em tamanho único para a tela de Configurações.
func TrayPreview(id, accent, accent2 string, size int) *qt.QIcon {
	if id == "" || id == "padrao" || !isTrayOption(id) {
		return App()
	}
	if size <= 0 {
		size = 36
	}
	key := trayKey(fmt.Sprintf("prev%d", size), id, accent, accent2)
	trayMu.Lock()
	if cached, ok := trayCache[key]; ok {
		trayMu.Unlock()
		return cached
	}
	trayMu.Unlock()

	pix := trayPixmap(id, accent, accent2, size)
	if pix == nil {
		return App()
	}
	icon := qt.NewQIcon2(pix)
	pix.Delete()

	trayMu.Lock()
	trayCache[key] = icon
	trayMu.Unlock()
	return icon
}

// IconFromFile carrega uma imagem do usuário (redimensionada na leitura) e a centraliza em quadrados.
func IconFromFile(path string) *qt.QIcon {
	reader := qt.NewQImageReader3(path)
	defer reader.Delete()
	reader.SetAutoTransform(true)
	if reader.CanRead() {
		if sz := reader.Size(); sz != nil {
			w, h := sz.Width(), sz.Height()
			sz.Delete()
			if w > 128 || h > 128 {
				scale := math.Min(128.0/float64(w), 128.0/float64(h))
				qsz := qt.NewQSize2(max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale))))
				reader.SetScaledSize(qsz)
				qsz.Delete()
			}
		}
	}
	base := qt.QPixmap_FromImageReader(reader)
	if base == nil || base.IsNull() {
		if base != nil {
			base.Delete()
		}
		base = qt.NewQPixmap4(path)
		if base.IsNull() {
			base.Delete()
			return nil
		}
	}
	defer base.Delete()

	icon := qt.NewQIcon()
	transparent := qt.NewQColor6("transparent")
	defer transparent.Delete()
	for _, size := range []int{16, 22, 24, 32, 48, 64, 128} {
		scaled := base.Scaled3(size, size, qt.KeepAspectRatio, qt.SmoothTransformation)
		if scaled.IsNull() {
			continue
		}
		canvas := qt.NewQPixmap2(size, size)
		canvas.FillWithFillColor(transparent)
		painter := qt.NewQPainter2(canvas.QPaintDevice)
		painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)
		painter.DrawPixmap9((size-scaled.Width())/2, (size-scaled.Height())/2, scaled)
		painter.End()
		painter.Delete()
		icon.AddPixmap(canvas)
		canvas.Delete()
	}
	if icon.IsNull() {
		icon.Delete()
		return nil
	}
	return icon
}

func trayPixmap(id, accent, accent2 string, size int) *qt.QPixmap {
	pixmap := qt.NewQPixmap2(size, size)
	transparent := qt.NewQColor6("transparent")
	pixmap.FillWithFillColor(transparent)
	transparent.Delete()

	painter := qt.NewQPainter2(pixmap.QPaintDevice)
	defer painter.Delete()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)
	painter.Scale(float64(size)/128, float64(size)/128)

	from, to := trayPalette(id, accent, accent2)
	drawTrayTile(painter, from, to)

	white := qt.NewQColor6("#ffffff")
	defer white.Delete()
	brush := qt.NewQBrush3(white)
	defer brush.Delete()

	switch id {
	case "bolha":
		drawTrayBubble(painter, brush)
	case "raio":
		drawTrayBolt(painter, brush)
	case "coracao":
		drawTrayHeart(painter, brush)
	case "estrela":
		drawTrayStar(painter, brush)
	case "lua":
		drawTrayMoon(painter, brush)
	case "sol":
		drawTraySun(painter, brush, white)
	case "folha":
		drawTrayLeaf(painter, brush)
	case "sinal":
		drawTraySignal(painter, brush, white)
	case "monograma":
		drawTrayMonogram(painter, white)
	case "ponto":
		painter.SetPenWithStyle(qt.NoPen)
		painter.SetBrush(brush)
		painter.DrawEllipse2(38, 38, 52, 52)
	case "anel":
		pen := qt.NewQPen3(white)
		pen.SetWidthF(14)
		painter.SetPenWithPen(pen)
		painter.SetBrushWithStyle(qt.NoBrush)
		painter.DrawEllipse2(35, 35, 58, 58)
		pen.Delete()
	}

	painter.End()
	return pixmap
}

func trayPalette(id, accent, accent2 string) (string, string) {
	switch id {
	case "bolha":
		return accent2, accent
	case "raio":
		return "#fbbf24", "#d97706"
	case "coracao":
		return "#fb7185", "#be123c"
	case "estrela":
		return "#facc15", "#ca8a04"
	case "lua":
		return "#818cf8", "#4338ca"
	case "sol":
		return "#fb923c", "#ea580c"
	case "folha":
		return "#4ade80", "#15803d"
	case "sinal":
		return "#22d3ee", "#0e7490"
	case "monograma":
		return "#38bdf8", "#0369a1"
	case "ponto":
		return "#94a3b8", "#475569"
	case "anel":
		return "#c084fc", "#7e22ce"
	}
	return accent2, accent
}

func drawTrayTile(painter *qt.QPainter, from, to string) {
	gradient := qt.NewQLinearGradient3(16, 12, 112, 116)
	cFrom := qt.NewQColor6(from)
	cTo := qt.NewQColor6(to)
	gradient.SetColorAt(0, cFrom)
	gradient.SetColorAt(1, cTo)
	cFrom.Delete()
	cTo.Delete()

	gradBrush := qt.NewQBrush10(gradient.QGradient)
	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(gradBrush)
	painter.DrawRoundedRect2(8, 8, 112, 112, 30, 30)
	gradBrush.Delete()
	gradient.Delete()

	edgeColor := qt.NewQColor11(255, 255, 255, 40)
	pen := qt.NewQPen3(edgeColor)
	pen.SetWidthF(1.5)
	painter.SetPenWithPen(pen)
	painter.SetBrushWithStyle(qt.NoBrush)
	painter.DrawRoundedRect2(9, 9, 110, 110, 29, 29)
	pen.Delete()
	edgeColor.Delete()
}

func drawTrayBubble(painter *qt.QPainter, brush *qt.QBrush) {
	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.DrawRoundedRect2(24, 30, 80, 52, 16, 16)

	tail := qt.NewQPainterPath()
	tail.MoveTo2(40, 76)
	tail.LineTo2(30, 100)
	tail.LineTo2(62, 83)
	tail.CloseSubpath()
	painter.FillPath(tail, brush)
	tail.Delete()

	dotColor := qt.NewQColor11(0, 0, 0, 80)
	dotBrush := qt.NewQBrush3(dotColor)
	painter.SetBrush(dotBrush)
	for _, x := range []int{44, 64, 84} {
		painter.DrawEllipse2(x-6, 51, 12, 12)
	}
	dotBrush.Delete()
	dotColor.Delete()
}

func drawTrayBolt(painter *qt.QPainter, brush *qt.QBrush) {
	path := qt.NewQPainterPath()
	path.MoveTo2(74, 18)
	path.LineTo2(40, 70)
	path.LineTo2(60, 70)
	path.LineTo2(52, 110)
	path.LineTo2(90, 56)
	path.LineTo2(68, 56)
	path.CloseSubpath()

	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.FillPath(path, brush)
	path.Delete()
}

func drawTrayHeart(painter *qt.QPainter, brush *qt.QBrush) {
	path := qt.NewQPainterPath()
	path.MoveTo2(64, 104)
	path.CubicTo2(34, 84, 20, 66, 20, 48)
	path.CubicTo2(20, 32, 32, 24, 45, 24)
	path.CubicTo2(55, 24, 61, 30, 64, 37)
	path.CubicTo2(67, 30, 73, 24, 83, 24)
	path.CubicTo2(96, 24, 108, 32, 108, 48)
	path.CubicTo2(108, 66, 94, 84, 64, 104)
	path.CloseSubpath()

	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.FillPath(path, brush)
	path.Delete()
}

func drawTrayStar(painter *qt.QPainter, brush *qt.QBrush) {
	path := qt.NewQPainterPath()
	const cx, cy = 64.0, 63.0
	for i := 0; i < 10; i++ {
		angle := -math.Pi/2 + float64(i)*math.Pi/5
		radius := 40.0
		if i%2 == 1 {
			radius = 17
		}
		x := cx + math.Cos(angle)*radius
		y := cy + math.Sin(angle)*radius
		if i == 0 {
			path.MoveTo2(x, y)
		} else {
			path.LineTo2(x, y)
		}
	}
	path.CloseSubpath()

	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.FillPath(path, brush)
	path.Delete()
}

func drawTrayMoon(painter *qt.QPainter, brush *qt.QBrush) {
	// Subtração booleana de caminhos produz um crescente limpo dentro da área do ícone.
	outer := qt.NewQPainterPath()
	outer.AddEllipse2(24, 22, 80, 80)
	cut := qt.NewQPainterPath()
	cut.AddEllipse2(50, 12, 76, 76)
	crescent := outer.Subtracted(cut)

	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.FillPath(crescent, brush)
	cut.Delete()
	outer.Delete()
}

func drawTraySun(painter *qt.QPainter, brush *qt.QBrush, white *qt.QColor) {
	pen := qt.NewQPen3(white)
	pen.SetWidthF(8)
	pen.SetCapStyle(qt.RoundCap)
	painter.SetPenWithPen(pen)
	painter.SetBrush(brush)

	painter.DrawEllipse2(45, 45, 38, 38)
	for i := 0; i < 8; i++ {
		angle := float64(i) * math.Pi / 4
		inner, outer := 30.0, 44.0
		painter.DrawLine2(
			int(64+math.Cos(angle)*inner), int(64+math.Sin(angle)*inner),
			int(64+math.Cos(angle)*outer), int(64+math.Sin(angle)*outer),
		)
	}
	pen.Delete()
}

func drawTrayLeaf(painter *qt.QPainter, brush *qt.QBrush) {
	path := qt.NewQPainterPath()
	path.MoveTo2(62, 104)
	path.CubicTo2(26, 88, 18, 48, 34, 24)
	path.CubicTo2(68, 28, 104, 52, 106, 84)
	path.CubicTo2(92, 98, 76, 105, 62, 104)
	path.CloseSubpath()

	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.FillPath(path, brush)
	path.Delete()

	veinColor := qt.NewQColor11(0, 0, 0, 55)
	pen := qt.NewQPen3(veinColor)
	pen.SetWidthF(4)
	pen.SetCapStyle(qt.RoundCap)
	painter.SetPenWithPen(pen)
	painter.DrawLine2(62, 100, 52, 38)
	painter.DrawLine2(53, 47, 38, 42)
	painter.DrawLine2(50, 62, 34, 60)
	pen.Delete()
	veinColor.Delete()
}

func drawTraySignal(painter *qt.QPainter, brush *qt.QBrush, white *qt.QColor) {
	pen := qt.NewQPen3(white)
	pen.SetWidthF(10)
	pen.SetCapStyle(qt.RoundCap)
	painter.SetPenWithPen(pen)
	painter.SetBrushWithStyle(qt.NoBrush)

	for _, radius := range []int{24, 38, 52} {
		painter.DrawArc3(64-radius, 88-radius, radius*2, radius*2, 45*16, 90*16)
	}
	pen.Delete()

	painter.SetPenWithStyle(qt.NoPen)
	painter.SetBrush(brush)
	painter.DrawEllipse2(56, 80, 16, 16)
}

func drawTrayMonogram(painter *qt.QPainter, white *qt.QColor) {
	font := qt.NewQFont()
	font.SetFamily("Inter")
	font.SetPixelSize(88)
	font.SetBold(true)

	painter.SetFont(font)
	painter.SetPen(white)
	painter.DrawText7(0, 3, 128, 118, int(qt.AlignCenter), "Z")
	font.Delete()
}
