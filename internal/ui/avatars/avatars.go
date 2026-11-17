// Package avatars desenha fotos de perfil arredondadas.
package avatars

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"

	qt "github.com/mappu/miqt/qt6"
)

var (
	cacheMu    sync.Mutex
	cache      = map[string]*qt.QPixmap{}
	cacheBytes int64
	cacheOrder []string
)

// Limite de memória do cache de miniaturas (avatares usam pouco; fotos/figurinhas
// podem ocupar centenas de KB cada).
const cacheBudget = 24 << 20

func cacheKey(path string, suffix string) string {
	key := path + "|" + suffix
	if info, err := os.Stat(path); err == nil {
		key = fmt.Sprintf("%s|%s|%d", path, suffix, info.ModTime().UnixNano())
	}
	return key
}

func pixmapBytes(pixmap *qt.QPixmap) int64 {
	if pixmap == nil {
		return 0
	}
	return int64(pixmap.Width()) * int64(pixmap.Height()) * 4
}

// storeCache guarda uma miniatura respeitando o orçamento de memória.
func storeCache(key string, pixmap *qt.QPixmap) {
	size := pixmapBytes(pixmap)
	cacheMu.Lock()
	defer cacheMu.Unlock()

	if existing, ok := cache[key]; ok {
		cacheBytes -= pixmapBytes(existing)
	} else {
		cacheOrder = append(cacheOrder, key)
	}
	cache[key] = pixmap
	cacheBytes += size

	for cacheBytes > cacheBudget && len(cacheOrder) > 0 {
		oldest := cacheOrder[0]
		cacheOrder = cacheOrder[1:]
		if evicted, ok := cache[oldest]; ok {
			cacheBytes -= pixmapBytes(evicted)
			delete(cache, oldest)
		}
	}
}

// Trim libera todo o cache de miniaturas (usado em desconexão).
func Trim() {
	cacheMu.Lock()
	cache = map[string]*qt.QPixmap{}
	cacheBytes = 0
	cacheOrder = nil
	cacheMu.Unlock()
}

// TrimPreviews descarta apenas as prévias de mídia (mantém avatares).
func TrimPreviews() {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	kept := make([]string, 0, len(cacheOrder))
	for _, key := range cacheOrder {
		pixmap, ok := cache[key]
		if !ok {
			continue
		}
		if strings.Contains(key, "|round|") {
			kept = append(kept, key)
			continue
		}
		cacheBytes -= pixmapBytes(pixmap)
		delete(cache, key)
	}
	cacheOrder = kept
}

// Scaled carrega e reduz uma imagem para caber em maxW×maxH, decodificando já no
// tamanho final (evita decodificar imagens grandes para miniaturas).
func Scaled(path string, maxW, maxH int) *qt.QPixmap {
	if path == "" || maxW <= 0 || maxH <= 0 {
		return nil
	}
	key := cacheKey(path, fmt.Sprintf("scale|%d|%d", maxW, maxH))
	cacheMu.Lock()
	if cached, ok := cache[key]; ok {
		cacheMu.Unlock()
		return cached
	}
	cacheMu.Unlock()

	pixmap := loadScaled(path, maxW, maxH)
	if pixmap == nil {
		return nil
	}

	storeCache(key, pixmap)
	return pixmap
}

func loadScaled(path string, maxW, maxH int) *qt.QPixmap {
	reader := qt.NewQImageReader3(path)
	if reader.CanRead() {
		if size := reader.Size(); size != nil && size.Width() > 0 && size.Height() > 0 {
			width, height := size.Width(), size.Height()
			scale := 1.0
			if width > maxW {
				scale = float64(maxW) / float64(width)
			}
			if s := float64(maxH) / float64(height); s < scale {
				scale = s
			}
			if scale < 1 {
				reader.SetScaledSize(qt.NewQSize2(
					int(float64(width)*scale), int(float64(height)*scale),
				))
			}
		}
		if pixmap := qt.QPixmap_FromImageReader(reader); pixmap != nil && !pixmap.IsNull() {
			return pixmap
		}
	}

	pixmap := qt.NewQPixmap4(path)
	if pixmap.IsNull() {
		return nil
	}
	return pixmap
}

// Size devolve as dimensões da imagem sem decodificá-la.
func Size(path string) (int, int) {
	reader := qt.NewQImageReader3(path)
	if !reader.CanRead() {
		return 0, 0
	}
	if size := reader.Size(); size != nil && size.Width() > 0 && size.Height() > 0 {
		return size.Width(), size.Height()
	}
	return 0, 0
}

// LoadCapped carrega uma imagem reduzida até maxW×maxH sem guardar no cache.
func LoadCapped(path string, maxW, maxH int) *qt.QPixmap {
	if path == "" {
		return nil
	}
	reader := qt.NewQImageReader3(path)
	if reader.CanRead() {
		if size := reader.Size(); size != nil && size.Width() > 0 && size.Height() > 0 {
			width, height := size.Width(), size.Height()
			if width > maxW || height > maxH {
				scale := math.Min(float64(maxW)/float64(width), float64(maxH)/float64(height))
				reader.SetScaledSize(qt.NewQSize2(
					int(float64(width)*scale), int(float64(height)*scale),
				))
			}
		}
		if pixmap := qt.QPixmap_FromImageReader(reader); pixmap != nil && !pixmap.IsNull() {
			return pixmap
		}
	}
	pixmap := qt.NewQPixmap4(path)
	if pixmap.IsNull() {
		return nil
	}
	return pixmap
}

// Rounded carrega e recorta a foto em um círculo de tamanho size.
func Rounded(path string, size int) *qt.QPixmap {
	if path == "" || size <= 0 {
		return nil
	}

	key := cacheKey(path, fmt.Sprintf("round|%d", size))
	cacheMu.Lock()
	if cached, ok := cache[key]; ok {
		cacheMu.Unlock()
		return cached
	}
	cacheMu.Unlock()

	source := loadScaled(path, size, size)
	if source == nil {
		return nil
	}

	scaled := source.Scaled3(size, size, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
	offsetX := (scaled.Width() - size) / 2
	offsetY := (scaled.Height() - size) / 2

	out := qt.NewQPixmap2(size, size)
	out.FillWithFillColor(qt.NewQColor6("transparent"))

	painter := qt.NewQPainter2(out.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)

	clip := qt.NewQPainterPath()
	clip.AddRoundedRect2(0, 0, float64(size), float64(size), float64(size)/2, float64(size)/2)
	painter.SetClipPath(clip)
	painter.DrawPixmap9(-offsetX, -offsetY, scaled)
	painter.End()

	storeCache(key, out)
	return out
}
