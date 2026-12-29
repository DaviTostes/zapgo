// Package icons embute os ícones PNG usados pela interface.
package icons

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	qt "github.com/mappu/miqt/qt6"
)

//go:embed assets/*.png
var files embed.FS

var (
	appIconOnce sync.Once
	appIcon     *qt.QIcon

	assetMu    sync.Mutex
	assetCache = map[string]*qt.QIcon{}
)

func userCacheDir(sub string) string {
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("zapgo-%d", os.Getuid()), sub)
	_ = os.MkdirAll(dir, 0o700)
	_ = os.Chmod(filepath.Dir(dir), 0o700)
	return dir
}

// App devolve o ícone do aplicativo com múltiplos tamanhos em memória (IconPixmap).
// Não usa QIcon::fromTheme para garantir que o QSystemTrayIcon envie IconPixmap
// diretamente via D-Bus StatusNotifierItem.
func App() *qt.QIcon {
	appIconOnce.Do(func() {
		data, err := files.ReadFile("assets/zapgo.png")
		if err != nil {
			return
		}
		base := qt.NewQPixmap()
		defer base.Delete()
		if !base.LoadFromDataWithData(data) {
			return
		}

		icon := qt.NewQIcon()
		for _, sz := range []int{16, 22, 24, 32, 48, 64, 128} {
			scaled := base.Scaled3(sz, sz, qt.KeepAspectRatio, qt.SmoothTransformation)
			icon.AddPixmap(scaled)
		}
		appIcon = icon
	})
	return appIcon
}

// Asset carrega um ícone embutido pelo nome (sem extensão) usando cache.
func Asset(name string) *qt.QIcon {
	assetMu.Lock()
	if cached, ok := assetCache[name]; ok {
		assetMu.Unlock()
		return cached
	}
	assetMu.Unlock()

	data, err := files.ReadFile("assets/" + name + ".png")
	if err != nil {
		return nil
	}
	pixmap := qt.NewQPixmap()
	defer pixmap.Delete()
	if !pixmap.LoadFromDataWithData(data) {
		return nil
	}
	icon := qt.NewQIcon2(pixmap)

	assetMu.Lock()
	assetCache[name] = icon
	assetMu.Unlock()
	return icon
}

// AssetColored carrega um ícone e o recoloriza para o tema atual (em cache).
func AssetColored(name, color string, size int) *qt.QIcon {
	key := fmt.Sprintf("c|%s|%s|%d", name, color, size)
	assetMu.Lock()
	if cached, ok := assetCache[key]; ok {
		assetMu.Unlock()
		return cached
	}
	assetMu.Unlock()

	out := ColoredPixmap(name, color, size)
	if out == nil {
		return nil
	}
	icon := qt.NewQIcon2(out)

	assetMu.Lock()
	assetCache[key] = icon
	assetMu.Unlock()
	return icon
}

var (
	iconMu      sync.Mutex
	iconCache   = map[string]*qt.QPixmap{}
	iconOrder   []string
	iconMaxSize = 512
)

// ColoredPixmap devolve um QPixmap recolorizado.
func ColoredPixmap(name, color string, size int) *qt.QPixmap {
	if size <= 0 {
		return nil
	}
	key := fmt.Sprintf("%s|%s|%d", name, color, size)
	iconMu.Lock()
	if cached, ok := iconCache[key]; ok {
		iconMu.Unlock()
		return cached
	}
	iconMu.Unlock()

	data, err := files.ReadFile("assets/" + name + ".png")
	if err != nil {
		return nil
	}
	source := qt.NewQPixmap()
	if !source.LoadFromDataWithData(data) {
		source.Delete()
		return nil
	}
	scaled := source.Scaled3(size, size, qt.KeepAspectRatio, qt.SmoothTransformation)
	source.Delete()

	out := qt.NewQPixmap2(size, size)
	transparent := qt.NewQColor6("transparent")
	out.FillWithFillColor(transparent)
	transparent.Delete()

	tint := qt.NewQColor6(color)
	rect := out.Rect()
	painter := qt.NewQPainter2(out.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)
	painter.DrawPixmap9(0, 0, scaled)
	painter.SetCompositionMode(qt.QPainter__CompositionMode_SourceIn)
	painter.FillRect6(rect, tint)
	painter.End()
	painter.Delete()
	tint.Delete()

	iconMu.Lock()
	if existing, exists := iconCache[key]; exists {
		iconMu.Unlock()
		out.Delete()
		return existing
	}
	iconCache[key] = out
	iconOrder = append(iconOrder, key)
	for len(iconOrder) > iconMaxSize {
		oldest := iconOrder[0]
		iconOrder = iconOrder[1:]
		if evicted, ok := iconCache[oldest]; ok {
			delete(iconCache, oldest)
			if evicted != nil {
				evicted.Delete()
			}
		}
	}
	iconMu.Unlock()
	return out
}

// WriteQSSIndicators grava ícones QSS colorizados conforme o tema atual em diretório privado do usuário.
func WriteQSSIndicators(checkColor, chevronColor string) (checkPath, chevronDownPath, chevronRightPath string) {
	if checkColor == "" {
		checkColor = "#ffffff"
	}
	if chevronColor == "" {
		chevronColor = "#a89cc8"
	}
	dir := userCacheDir("qss")
	write := func(name, color string, size int) string {
		tag := strings.ReplaceAll(strings.ReplaceAll(color, "#", ""), "/", "-")
		target := filepath.Join(dir, fmt.Sprintf("%s-%s.png", name, tag))
		if _, err := os.Stat(target); err == nil {
			return filepath.ToSlash(target)
		}
		pix := ColoredPixmap(name, color, size)
		if pix == nil {
			return ""
		}
		if !pix.Save(target) {
			return ""
		}
		return filepath.ToSlash(target)
	}
	return write("check", checkColor, 24),
		write("chevron-down", chevronColor, 28),
		write("chevron-right", chevronColor, 24)
}

var (
	tickMu    sync.Mutex
	tickCache = map[string]string{}
)

// TickImage devolve o caminho de um PNG com os tiques (1 ou 2) na cor indicada.
func TickImage(doubled, _ bool, color string) string {
	key := fmt.Sprintf("%t-%s", doubled, color)
	tickMu.Lock()
	if path, ok := tickCache[key]; ok {
		tickMu.Unlock()
		return path
	}
	tickMu.Unlock()

	dir := userCacheDir("ticks")
	fileName := strings.ReplaceAll(strings.ReplaceAll(key, "#", ""), "/", "-")
	path := filepath.Join(dir, fileName+".png")

	const scale = 2
	width, height := 22, 13
	pixmap := qt.NewQPixmap2(width*scale, height*scale)
	defer pixmap.Delete()

	transparent := qt.NewQColor6("transparent")
	pixmap.FillWithFillColor(transparent)
	transparent.Delete()

	c := qt.NewQColor6(color)
	pen := qt.NewQPen3(c)
	pen.SetWidthF(1.6)
	pen.SetCapStyle(qt.RoundCap)
	pen.SetJoinStyle(qt.RoundJoin)

	painter := qt.NewQPainter2(pixmap.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.Scale(scale, scale)
	painter.SetPenWithPen(pen)

	check := func(offset float64) {
		painter.DrawLine2(int(offset+1), 6, int(offset+4), 10)
		painter.DrawLine2(int(offset+4), 10, int(offset+11), 2)
	}
	if doubled {
		check(0)
		check(8)
	} else {
		check(4)
	}
	painter.End()
	painter.Delete()
	pen.Delete()
	c.Delete()

	if !pixmap.Save(path) {
		return ""
	}

	tickMu.Lock()
	tickCache[key] = path
	tickMu.Unlock()
	return path
}
