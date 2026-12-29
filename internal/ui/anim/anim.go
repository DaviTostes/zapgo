// Package anim concentra animações curtas e opcionais da interface.
//
// O objetivo é dar vida às transições sem custo alto: efeitos de opacidade e
// posição são removidos ao terminar, sobreposições no mesmo widget são
// canceladas com segurança e o modo "reduzidas/desligadas" desativa tudo.
package anim

import (
	"sync/atomic"

	qt "github.com/mappu/miqt/qt6"
)

// Mode controla a intensidade global das animações.
type Mode int32

const (
	// Full usa todas as animações.
	Full Mode = iota
	// Reduced mantém apenas transições rápidas e evita movimentos grandes.
	Reduced
	// Off desliga todas as animações.
	Off
)

const (
	Fast = 120
	Base = 180
	Slow = 280
)

var current atomic.Int32

// SetMode define o modo global.
func SetMode(m Mode) { current.Store(int32(m)) }

// CurrentMode devolve o modo global.
func CurrentMode() Mode { return Mode(current.Load()) }

// Enabled informa se alguma animação deve rodar.
func Enabled() bool { return CurrentMode() != Off }

// Duration ajusta a duração conforme o modo.
func Duration(ms int) int {
	switch CurrentMode() {
	case Off:
		return 0
	case Reduced:
		if ms > 160 {
			return 140
		}
		return ms
	default:
		return ms
	}
}

type opacityRun struct {
	anim *qt.QAbstractAnimation
	gen  uint64
}

type posRun struct {
	anim   *qt.QAbstractAnimation
	finalX int
	finalY int
	gen    uint64
}

type crossfadeRun struct {
	overlay *qt.QLabel
	anim    *qt.QPropertyAnimation
	done    bool
}

var (
	animSeq         uint64
	activeOpacity   = map[*qt.QWidget]*opacityRun{}
	activePos       = map[*qt.QWidget]*posRun{}
	activeScroll    = map[*qt.QScrollBar]*qt.QPropertyAnimation{}
	activeCrossfade = map[*qt.QWidget]*crossfadeRun{}
)

func nextGen() uint64 {
	animSeq++
	return animSeq
}

func stopOpacity(widget *qt.QWidget) {
	if run, ok := activeOpacity[widget]; ok {
		delete(activeOpacity, widget)
		if run.anim != nil {
			run.anim.Stop()
			run.anim.DeleteLater()
		}
	}
}

func stopPos(widget *qt.QWidget) (int, int, bool) {
	if run, ok := activePos[widget]; ok {
		delete(activePos, widget)
		if run.anim != nil {
			run.anim.Stop()
			run.anim.DeleteLater()
		}
		return run.finalX, run.finalY, true
	}
	return 0, 0, false
}

// CancelScroll interrompe qualquer rolagem suave ativa na barra.
func CancelScroll(bar *qt.QScrollBar) {
	if bar == nil {
		return
	}
	if prev, ok := activeScroll[bar]; ok {
		delete(activeScroll, bar)
		if prev != nil {
			prev.Stop()
			prev.DeleteLater()
		}
	}
}

func easeOut() *qt.QEasingCurve {
	return qt.NewQEasingCurve3(qt.QEasingCurve__OutCubic)
}

func easeInCubic() *qt.QEasingCurve {
	return qt.NewQEasingCurve3(qt.QEasingCurve__InCubic)
}

func easeInOut() *qt.QEasingCurve {
	return qt.NewQEasingCurve3(qt.QEasingCurve__InOutCubic)
}

// After executa fn depois de ms, mantendo o timer vivo pelo widget pai.
func After(parent *qt.QWidget, ms int, fn func()) {
	if parent == nil || fn == nil {
		return
	}
	timer := qt.NewQTimer2(parent.QObject)
	timer.SetSingleShot(true)
	timer.OnTimeout(func() {
		fn()
		timer.DeleteLater()
	})
	timer.Start(ms)
}

// FadeIn anima a opacidade de from até 1 e remove o efeito ao terminar.
func FadeIn(widget *qt.QWidget, from float64, ms int) {
	if widget == nil {
		return
	}
	stopOpacity(widget)
	ms = Duration(ms)
	if ms <= 0 {
		widget.SetGraphicsEffect(nil)
		widget.SetVisible(true)
		return
	}
	effect := qt.NewQGraphicsOpacityEffect2(widget.QObject)
	effect.SetOpacity(from)
	widget.SetGraphicsEffect(effect.QGraphicsEffect)
	widget.SetVisible(true)

	gen := nextGen()
	animation := qt.NewQPropertyAnimation4(effect.QObject, []byte("opacity"), widget.QObject)
	animation.SetDuration(ms)
	vStart := qt.NewQVariant9(from)
	vEnd := qt.NewQVariant9(1)
	curve := easeOut()
	animation.SetStartValue(vStart)
	animation.SetEndValue(vEnd)
	animation.SetEasingCurve(curve)
	vStart.Delete()
	vEnd.Delete()
	curve.Delete()

	run := &opacityRun{anim: animation.QAbstractAnimation, gen: gen}
	activeOpacity[widget] = run
	widget.OnDestroyed(func() { delete(activeOpacity, widget) })

	animation.OnFinished(func() {
		if cur, ok := activeOpacity[widget]; !ok || cur.gen != gen {
			return
		}
		delete(activeOpacity, widget)
		widget.SetGraphicsEffect(nil)
		animation.DeleteLater()
	})
	animation.Start()
}

// FadeOut anima a opacidade até 0 e, opcionalmente, esconde o widget.
func FadeOut(widget *qt.QWidget, ms int, hide bool, after func()) {
	if widget == nil {
		return
	}
	stopOpacity(widget)
	ms = Duration(ms)
	if ms <= 0 {
		widget.SetGraphicsEffect(nil)
		if hide {
			widget.SetVisible(false)
		}
		if after != nil {
			after()
		}
		return
	}
	effect := qt.NewQGraphicsOpacityEffect2(widget.QObject)
	effect.SetOpacity(1)
	widget.SetGraphicsEffect(effect.QGraphicsEffect)
	widget.SetVisible(true)

	gen := nextGen()
	animation := qt.NewQPropertyAnimation4(effect.QObject, []byte("opacity"), widget.QObject)
	animation.SetDuration(ms)
	vStart := qt.NewQVariant9(1)
	vEnd := qt.NewQVariant9(0)
	curve := easeInCubic()
	animation.SetStartValue(vStart)
	animation.SetEndValue(vEnd)
	animation.SetEasingCurve(curve)
	vStart.Delete()
	vEnd.Delete()
	curve.Delete()

	run := &opacityRun{anim: animation.QAbstractAnimation, gen: gen}
	activeOpacity[widget] = run
	widget.OnDestroyed(func() { delete(activeOpacity, widget) })

	animation.OnFinished(func() {
		if cur, ok := activeOpacity[widget]; !ok || cur.gen != gen {
			return
		}
		delete(activeOpacity, widget)
		widget.SetGraphicsEffect(nil)
		if hide {
			widget.SetVisible(false)
		}
		if after != nil {
			after()
		}
		animation.DeleteLater()
	})
	animation.Start()
}

// Pulse faz um pulso rápido de opacidade (útil para badges e linhas novas).
func Pulse(widget *qt.QWidget, ms int) {
	if widget == nil || !Enabled() {
		return
	}
	stopOpacity(widget)
	ms = Duration(ms)
	if ms <= 0 {
		return
	}
	effect := qt.NewQGraphicsOpacityEffect2(widget.QObject)
	effect.SetOpacity(1)
	widget.SetGraphicsEffect(effect.QGraphicsEffect)

	gen := nextGen()
	animation := qt.NewQPropertyAnimation4(effect.QObject, []byte("opacity"), widget.QObject)
	animation.SetDuration(ms)
	v1 := qt.NewQVariant9(1)
	vMid := qt.NewQVariant9(0.72)
	curve := easeInOut()
	animation.SetKeyValueAt(0, v1)
	animation.SetKeyValueAt(0.45, vMid)
	animation.SetKeyValueAt(1, v1)
	animation.SetEasingCurve(curve)
	v1.Delete()
	vMid.Delete()
	curve.Delete()

	run := &opacityRun{anim: animation.QAbstractAnimation, gen: gen}
	activeOpacity[widget] = run
	widget.OnDestroyed(func() { delete(activeOpacity, widget) })

	animation.OnFinished(func() {
		if cur, ok := activeOpacity[widget]; !ok || cur.gen != gen {
			return
		}
		delete(activeOpacity, widget)
		widget.SetGraphicsEffect(nil)
		animation.DeleteLater()
	})
	animation.Start()
}

// SlideFadeIn move o widget de um deslocamento até a posição atual, com fade.
// Use apenas em widgets posicionados manualmente (overlays, cards flutuantes).
func SlideFadeIn(widget *qt.QWidget, dx, dy, ms int) {
	if widget == nil {
		return
	}
	stopOpacity(widget)
	finalX, finalY, hadPos := stopPos(widget)
	if !hadPos {
		pos := widget.Pos()
		finalX, finalY = pos.X(), pos.Y()
	}

	ms = Duration(ms)
	if ms <= 0 {
		widget.SetGraphicsEffect(nil)
		widget.Move(finalX, finalY)
		widget.SetVisible(true)
		return
	}
	startPt := qt.NewQPoint2(finalX+dx, finalY+dy)
	finalPt := qt.NewQPoint2(finalX, finalY)
	widget.Move(startPt.X(), startPt.Y())

	effect := qt.NewQGraphicsOpacityEffect2(widget.QObject)
	effect.SetOpacity(0)
	widget.SetGraphicsEffect(effect.QGraphicsEffect)
	widget.SetVisible(true)

	gen := nextGen()
	group := qt.NewQParallelAnimationGroup2(widget.QObject)

	move := qt.NewQPropertyAnimation4(widget.QObject, []byte("pos"), group.QObject)
	move.SetDuration(ms)
	vStartPt := qt.NewQVariant24(startPt)
	vEndPt := qt.NewQVariant24(finalPt)
	c1 := easeOut()
	move.SetStartValue(vStartPt)
	move.SetEndValue(vEndPt)
	move.SetEasingCurve(c1)
	vStartPt.Delete()
	vEndPt.Delete()
	c1.Delete()
	startPt.Delete()
	finalPt.Delete()
	group.AddAnimation(move.QAbstractAnimation)

	fade := qt.NewQPropertyAnimation4(effect.QObject, []byte("opacity"), group.QObject)
	fade.SetDuration(ms)
	v0 := qt.NewQVariant9(0)
	v1 := qt.NewQVariant9(1)
	c2 := easeOut()
	fade.SetStartValue(v0)
	fade.SetEndValue(v1)
	fade.SetEasingCurve(c2)
	v0.Delete()
	v1.Delete()
	c2.Delete()
	group.AddAnimation(fade.QAbstractAnimation)

	activeOpacity[widget] = &opacityRun{anim: group.QAbstractAnimation, gen: gen}
	activePos[widget] = &posRun{anim: group.QAbstractAnimation, finalX: finalX, finalY: finalY, gen: gen}
	widget.OnDestroyed(func() {
		delete(activeOpacity, widget)
		delete(activePos, widget)
	})

	group.OnFinished(func() {
		if cur, ok := activeOpacity[widget]; !ok || cur.gen != gen {
			return
		}
		delete(activeOpacity, widget)
		delete(activePos, widget)
		widget.Move(finalX, finalY)
		widget.SetGraphicsEffect(nil)
		group.DeleteLater()
	})
	group.Start()
}

// AnimateScroll anima a barra de rolagem até o valor alvo.
func AnimateScroll(bar *qt.QScrollBar, target, ms int) {
	if bar == nil {
		return
	}
	CancelScroll(bar)
	maximum := bar.Maximum()
	if target < 0 {
		target = 0
	}
	if target > maximum {
		target = maximum
	}
	if bar.Value() == target {
		return
	}
	ms = Duration(ms)
	if ms <= 0 {
		bar.SetValue(target)
		return
	}
	animation := qt.NewQPropertyAnimation4(bar.QObject, []byte("value"), bar.QObject)
	animation.SetDuration(ms)
	vStart := qt.NewQVariant4(bar.Value())
	vEnd := qt.NewQVariant4(target)
	curve := easeOut()
	animation.SetStartValue(vStart)
	animation.SetEndValue(vEnd)
	animation.SetEasingCurve(curve)
	vStart.Delete()
	vEnd.Delete()
	curve.Delete()

	activeScroll[bar] = animation
	bar.OnDestroyed(func() { delete(activeScroll, bar) })
	animation.OnFinished(func() {
		if activeScroll[bar] == animation {
			delete(activeScroll, bar)
		}
		animation.DeleteLater()
	})
	animation.Start()
}

// Crossfade tira uma foto do widget, aplica a mudança e desvanece a foto por
// cima. Isolado por widget pai para permitir transições simultâneas independentes.
func Crossfade(parent *qt.QWidget, ms int, apply func()) {
	if parent == nil || apply == nil {
		if apply != nil {
			apply()
		}
		return
	}
	ms = Duration(ms)
	if ms <= 0 || parent.Width() <= 0 || parent.Height() <= 0 || activeCrossfade[parent] != nil {
		apply()
		return
	}
	snapshot := parent.Grab()
	if snapshot == nil || snapshot.IsNull() {
		apply()
		return
	}
	overlay := qt.NewQLabel(parent)
	overlay.SetPixmap(snapshot)
	rect := parent.Rect()
	overlay.SetGeometryWithGeometry(rect)
	overlay.SetAttribute(qt.WA_TransparentForMouseEvents)
	overlay.Show()
	overlay.Raise()

	run := &crossfadeRun{overlay: overlay}
	activeCrossfade[parent] = run
	parent.OnDestroyed(func() { delete(activeCrossfade, parent) })

	apply()

	effect := qt.NewQGraphicsOpacityEffect2(overlay.QObject)
	effect.SetOpacity(1)
	overlay.SetGraphicsEffect(effect.QGraphicsEffect)
	animation := qt.NewQPropertyAnimation4(effect.QObject, []byte("opacity"), overlay.QObject)
	animation.SetDuration(ms)
	v1 := qt.NewQVariant9(1)
	v0 := qt.NewQVariant9(0)
	curve := easeInOut()
	animation.SetStartValue(v1)
	animation.SetEndValue(v0)
	animation.SetEasingCurve(curve)
	v1.Delete()
	v0.Delete()
	curve.Delete()
	run.anim = animation

	cleanup := func() {
		if run.done {
			return
		}
		run.done = true
		if activeCrossfade[parent] == run {
			delete(activeCrossfade, parent)
		}
		animation.Stop()
		overlay.Hide()
		overlay.DeleteLater()
		animation.DeleteLater()
	}
	animation.OnFinished(cleanup)
	animation.Start()
	// Segurança: se a janela for escondida e a animação não terminar, remove o overlay.
	After(parent, ms+250, cleanup)
}

// SmoothScrollToBottom anima a barra até o fim.
func SmoothScrollToBottom(bar *qt.QScrollBar, ms int) {
	if bar == nil {
		return
	}
	AnimateScroll(bar, bar.Maximum(), ms)
}

// SlideIn move o widget até a posição atual, sem alterar a opacidade. Ideal
// para painéis com fundo próprio, que não devem ficar translúcidos.
func SlideIn(widget *qt.QWidget, dx, dy, ms int) {
	if widget == nil {
		return
	}
	finalX, finalY, hadPos := stopPos(widget)
	if !hadPos {
		pos := widget.Pos()
		finalX, finalY = pos.X(), pos.Y()
	}

	ms = Duration(ms)
	if ms <= 0 {
		widget.Move(finalX, finalY)
		widget.SetVisible(true)
		return
	}
	startPt := qt.NewQPoint2(finalX+dx, finalY+dy)
	finalPt := qt.NewQPoint2(finalX, finalY)
	widget.Move(startPt.X(), startPt.Y())
	widget.SetVisible(true)

	gen := nextGen()
	animation := qt.NewQPropertyAnimation4(widget.QObject, []byte("pos"), widget.QObject)
	animation.SetDuration(ms)
	vStart := qt.NewQVariant24(startPt)
	vEnd := qt.NewQVariant24(finalPt)
	curve := easeOut()
	animation.SetStartValue(vStart)
	animation.SetEndValue(vEnd)
	animation.SetEasingCurve(curve)
	vStart.Delete()
	vEnd.Delete()
	curve.Delete()
	startPt.Delete()
	finalPt.Delete()

	activePos[widget] = &posRun{anim: animation.QAbstractAnimation, finalX: finalX, finalY: finalY, gen: gen}
	widget.OnDestroyed(func() { delete(activePos, widget) })
	animation.OnFinished(func() {
		if cur, ok := activePos[widget]; !ok || cur.gen != gen {
			return
		}
		delete(activePos, widget)
		widget.Move(finalX, finalY)
		animation.DeleteLater()
	})
	animation.Start()
}

// SlideOut move o widget para fora e chama after ao terminar.
func SlideOut(widget *qt.QWidget, dx, dy, ms int, after func()) {
	if widget == nil {
		if after != nil {
			after()
		}
		return
	}
	stopPos(widget)
	ms = Duration(ms)
	if ms <= 0 {
		if after != nil {
			after()
		}
		return
	}
	startPt := widget.Pos()
	endPt := qt.NewQPoint2(startPt.X()+dx, startPt.Y()+dy)
	gen := nextGen()
	animation := qt.NewQPropertyAnimation4(widget.QObject, []byte("pos"), widget.QObject)
	animation.SetDuration(ms)
	vStart := qt.NewQVariant24(startPt)
	vEnd := qt.NewQVariant24(endPt)
	curve := easeInCubic()
	animation.SetStartValue(vStart)
	animation.SetEndValue(vEnd)
	animation.SetEasingCurve(curve)
	vStart.Delete()
	vEnd.Delete()
	curve.Delete()
	startPt.Delete()
	endPt.Delete()

	activePos[widget] = &posRun{anim: animation.QAbstractAnimation, finalX: endPt.X(), finalY: endPt.Y(), gen: gen}
	widget.OnDestroyed(func() { delete(activePos, widget) })
	animation.OnFinished(func() {
		if cur, ok := activePos[widget]; !ok || cur.gen != gen {
			return
		}
		delete(activePos, widget)
		animation.DeleteLater()
		if after != nil {
			after()
		}
	})
	animation.Start()
}
