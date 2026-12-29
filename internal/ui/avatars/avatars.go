// Package avatars desenha fotos de perfil arredondadas e miniaturas com cache LRU.
package avatars

import (
	"container/list"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	qt "github.com/mappu/miqt/qt6"
)

type cacheEntry struct {
	key    string
	pixmap *qt.QPixmap
	bytes  int64
}

type statEntry struct {
	mtime int64
	at    time.Time
}

var (
	cacheMu    sync.Mutex
	cacheMap   = map[string]*list.Element{}
	cacheLRU   = list.New()
	cacheBytes int64
	statCache  = map[string]statEntry{}
)

// Limite de memória do cache de miniaturas (8 MiB — cobre centenas de avatares + prévias ativas).
const cacheBudget = 8 << 20

func cacheKey(path string, suffix string) string {
	now := time.Now()
	cacheMu.Lock()
	if st, ok := statCache[path]; ok && now.Sub(st.at) < 2*time.Second {
		cacheMu.Unlock()
		return fmt.Sprintf("%s|%s|%d", path, suffix, st.mtime)
	}
	cacheMu.Unlock()

	var mtime int64
	if info, err := os.Stat(path); err == nil {
		mtime = info.ModTime().UnixNano()
	}
	cacheMu.Lock()
	if len(statCache) > 2000 {
		clear(statCache)
	}
	statCache[path] = statEntry{mtime: mtime, at: now}
	cacheMu.Unlock()
	return fmt.Sprintf("%s|%s|%d", path, suffix, mtime)
}

func pixmapBytes(pixmap *qt.QPixmap) int64 {
	if pixmap == nil {
		return 0
	}
	return int64(pixmap.Width()) * int64(pixmap.Height()) * 4
}

func getCache(key string) *qt.QPixmap {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if elem, ok := cacheMap[key]; ok {
		cacheLRU.MoveToBack(elem)
		return elem.Value.(*cacheEntry).pixmap
	}
	return nil
}

func freePixmap(p *qt.QPixmap) {
	if p == nil {
		return
	}
	runtime.SetFinalizer(p, nil)
	p.Delete()
}

// storeCache guarda uma miniatura respeitando o orçamento de memória (evicção LRU com Delete).
func storeCache(key string, pixmap *qt.QPixmap) {
	size := pixmapBytes(pixmap)
	cacheMu.Lock()
	defer cacheMu.Unlock()

	if elem, ok := cacheMap[key]; ok {
		entry := elem.Value.(*cacheEntry)
		cacheBytes -= entry.bytes
		if entry.pixmap != nil && entry.pixmap != pixmap {
			freePixmap(entry.pixmap)
		}
		entry.pixmap = pixmap
		entry.bytes = size
		cacheBytes += size
		cacheLRU.MoveToBack(elem)
	} else {
		elem := cacheLRU.PushBack(&cacheEntry{key: key, pixmap: pixmap, bytes: size})
		cacheMap[key] = elem
		cacheBytes += size
	}

	for cacheBytes > cacheBudget && cacheLRU.Len() > 1 {
		oldest := cacheLRU.Front()
		entry := oldest.Value.(*cacheEntry)
		if entry.key == key {
			break
		}
		cacheLRU.Remove(oldest)
		delete(cacheMap, entry.key)
		cacheBytes -= entry.bytes
		freePixmap(entry.pixmap)
	}
}

// Trim libera todo o cache de miniaturas (usado em desconexão).
func Trim() {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	for elem := cacheLRU.Front(); elem != nil; elem = elem.Next() {
		freePixmap(elem.Value.(*cacheEntry).pixmap)
	}
	cacheLRU.Init()
	clear(cacheMap)
	clear(statCache)
	cacheBytes = 0
}

// TrimPreviews descarta apenas as prévias de mídia (mantém avatares).
func TrimPreviews() {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	for elem := cacheLRU.Front(); elem != nil; {
		next := elem.Next()
		entry := elem.Value.(*cacheEntry)
		if !strings.Contains(entry.key, "|round|") {
			cacheLRU.Remove(elem)
			delete(cacheMap, entry.key)
			cacheBytes -= entry.bytes
			freePixmap(entry.pixmap)
		}
		elem = next
	}
}

// Scaled carrega e reduz uma imagem para caber em maxW×maxH, decodificando já no
// tamanho final (evita decodificar imagens grandes para miniaturas).
func Scaled(path string, maxW, maxH int) *qt.QPixmap {
	if path == "" || maxW <= 0 || maxH <= 0 {
		return nil
	}
	key := cacheKey(path, fmt.Sprintf("scale|%d|%d", maxW, maxH))
	if cached := getCache(key); cached != nil {
		return cached
	}

	pixmap := loadScaled(path, maxW, maxH, false)
	if pixmap == nil {
		return nil
	}
	storeCache(key, pixmap)
	return pixmap
}

func loadScaled(path string, maxW, maxH int, cover bool) *qt.QPixmap {
	reader := qt.NewQImageReader3(path)
	defer reader.Delete()
	reader.SetAutoTransform(true)
	if reader.CanRead() {
		if size := reader.Size(); size != nil {
			width, height := size.Width(), size.Height()
			if width > 0 && height > 0 {
				var scale float64
				if cover {
					scale = math.Max(float64(maxW)/float64(width), float64(maxH)/float64(height))
				} else {
					scale = math.Min(float64(maxW)/float64(width), float64(maxH)/float64(height))
				}
				if scale < 1 {
					tw := max(1, int(math.Round(float64(width)*scale)))
					th := max(1, int(math.Round(float64(height)*scale)))
					qsz := qt.NewQSize2(tw, th)
					reader.SetScaledSize(qsz)
					qsz.Delete()
				}
			}
		}
		if pixmap := qt.QPixmap_FromImageReader(reader); pixmap != nil && !pixmap.IsNull() {
			return pixmap
		} else if pixmap != nil {
			freePixmap(pixmap)
		}
	}

	pixmap := qt.NewQPixmap4(path)
	if pixmap.IsNull() {
		pixmap.Delete()
		return nil
	}
	return pixmap
}

// Size devolve as dimensões da imagem (já respeitando orientação EXIF) sem decodificá-la.
func Size(path string) (int, int) {
	reader := qt.NewQImageReader3(path)
	defer reader.Delete()
	reader.SetAutoTransform(true)
	if !reader.CanRead() {
		return 0, 0
	}
	size := reader.Size()
	if size == nil {
		return 0, 0
	}
	w, h := size.Width(), size.Height()
	if w > 0 && h > 0 {
		return w, h
	}
	return 0, 0
}

// LoadCapped carrega uma imagem reduzida até maxW×maxH sem guardar no cache.
func LoadCapped(path string, maxW, maxH int) *qt.QPixmap {
	if path == "" || maxW <= 0 || maxH <= 0 {
		return nil
	}
	return loadScaled(path, maxW, maxH, false)
}

// Rounded carrega e recorta a foto em um círculo de tamanho size.
func Rounded(path string, size int) *qt.QPixmap {
	if path == "" || size <= 0 {
		return nil
	}

	key := cacheKey(path, fmt.Sprintf("round|%d", size))
	if cached := getCache(key); cached != nil {
		return cached
	}

	source := loadScaled(path, size, size, true)
	if source == nil {
		return nil
	}
	scaled := source.Scaled3(size, size, qt.KeepAspectRatioByExpanding, qt.SmoothTransformation)
	freePixmap(source)
	defer freePixmap(scaled)

	offsetX := (scaled.Width() - size) / 2
	offsetY := (scaled.Height() - size) / 2

	out := qt.NewQPixmap2(size, size)
	transparent := qt.NewQColor6("transparent")
	out.FillWithFillColor(transparent)
	transparent.Delete()

	painter := qt.NewQPainter2(out.QPaintDevice)
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetRenderHint2(qt.QPainter__SmoothPixmapTransform, true)

	clip := qt.NewQPainterPath()
	clip.AddRoundedRect2(0, 0, float64(size), float64(size), float64(size)/2, float64(size)/2)
	painter.SetClipPath(clip)
	painter.DrawPixmap9(-offsetX, -offsetY, scaled)
	painter.End()
	clip.Delete()
	painter.Delete()

	storeCache(key, out)
	return out
}
