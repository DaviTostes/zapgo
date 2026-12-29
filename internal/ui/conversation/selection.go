package conversation

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/mediaview"
	"github.com/davitostes/zapgo/internal/ui/modal"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
)

const longPressDelayMS = 460

func (s *Screen) buildSelectionBar() *qt.QWidget {
	wrap := qt.NewQWidget2()
	wrapLayout := qt.NewQHBoxLayout2()
	wrapLayout.SetContentsMargins(14, 8, 14, 14)
	wrapLayout.SetSpacing(0)

	bar := qt.NewQFrame2()
	bar.SetObjectName(*qt.NewQAnyStringView3("selectionBar"))
	bar.SetAttribute(qt.WA_StyledBackground)

	closeBtn := qt.NewQToolButton2()
	closeBtn.SetObjectName(*qt.NewQAnyStringView3("iconBtn"))
	closeBtn.SetFixedSize2(34, 34)
	sz := qt.NewQSize2(18, 18)
	closeBtn.SetIconSize(sz)
	sz.Delete()
	cur := qt.NewQCursor2(qt.PointingHandCursor)
	closeBtn.SetCursor(cur)
	cur.Delete()
	closeBtn.SetToolTip("Cancelar seleção (Esc)")
	closeBtn.OnClicked(func() { s.exitSelectMode() })
	s.selectCloseBtn = closeBtn

	countLbl := qt.NewQLabel3("0 selecionadas")
	countLbl.SetObjectName(*qt.NewQAnyStringView3("selectCount"))
	s.selectCountLbl = countLbl

	copyBtn := modal.Secondary("Copiar")
	copyBtn.SetToolTip("Copiar mensagens selecionadas (Ctrl+C)")
	copyBtn.OnClicked(func() { s.copySelected() })
	s.selectCopyBtn = copyBtn

	forwardBtn := modal.Primary("Encaminhar…")
	forwardBtn.SetToolTip("Encaminhar selecionadas para outra conversa")
	forwardBtn.OnClicked(func() { s.forwardSelected() })
	s.selectForwardBtn = forwardBtn

	starBtn := modal.Secondary("Favoritar")
	starBtn.SetToolTip("Favoritar/desfavoritar selecionadas")
	starBtn.OnClicked(func() { s.starSelected() })
	s.selectStarBtn = starBtn

	delBtn := modal.Danger("Apagar")
	delBtn.SetToolTip("Apagar mensagens selecionadas (Delete)")
	delBtn.OnClicked(func() { s.deleteSelected() })
	s.selectDeleteBtn = delBtn

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(12, 8, 12, 8)
	row.SetSpacing(8)
	row.AddWidget(closeBtn.QWidget)
	row.AddWidget(countLbl.QWidget)
	row.AddStretch()
	row.AddWidget(copyBtn.QWidget)
	row.AddWidget(starBtn.QWidget)
	row.AddWidget(delBtn.QWidget)
	row.AddWidget(forwardBtn.QWidget)
	bar.SetLayout(row.QLayout)

	wrapLayout.AddWidget(bar.QWidget)
	wrap.SetLayout(wrapLayout.QLayout)
	wrap.SetVisible(false)
	s.selectionWrap = wrap
	return wrap
}

func (s *Screen) initSelectionTimers() {
	s.longPressTimer = qt.NewQTimer2(s.root.QObject)
	s.longPressTimer.SetSingleShot(true)
	s.longPressTimer.SetInterval(longPressDelayMS)
	s.longPressTimer.OnTimeout(func() {
		b := s.longPressBubble
		s.longPressBubble = nil
		if b == nil || b.message.Kind == "system" || s.bubbles[b.message.ID] != b {
			return
		}
		// Cancela swipe-to-reply ou seleção de texto parcial na bolha pressionada.
		b.swipeTracking = false
		b.swipeReady = false
		if b.swipeOffset != 0 {
			b.swipeOffset = 0
			if b.inner != nil {
				b.inner.Move(b.baseInnerX, b.baseInnerY)
			}
		}
		if b.replyBadge != nil {
			b.replyBadge.SetVisible(false)
		}
		if b.text != nil {
			b.text.SetSelection(0, 0)
		}

		s.suppressNextClick = true
		s.enterSelectMode(b)
		s.beginDragSelection(b, true, s.longPressStartX, s.longPressStartY)
	})

	s.dragScrollTimer = qt.NewQTimer2(s.root.QObject)
	s.dragScrollTimer.SetInterval(32)
	s.dragScrollTimer.OnTimeout(func() {
		if !s.dragSelecting || !s.dragMoved || s.scroll == nil || s.scrollBar == nil {
			s.dragScrollTimer.Stop()
			return
		}
		vp := s.scroll.Viewport()
		if vp == nil {
			return
		}
		vpH := vp.Height()
		localY := s.dragViewportY
		const edge = 34
		delta := 0
		if localY < edge {
			step := (edge - localY) / 5
			if step < 3 {
				step = 3
			}
			if step > 12 {
				step = 12
			}
			delta = -step
		} else if localY > vpH-edge {
			step := (localY - (vpH - edge)) / 5
			if step < 3 {
				step = 3
			}
			if step > 12 {
				step = 12
			}
			delta = step
		}
		if delta == 0 {
			s.dragScrollTimer.Stop()
			return
		}
		cur := s.scrollBar.Value()
		next := cur + delta
		if next < 0 {
			next = 0
		}
		if maxVal := s.scrollBar.Maximum(); next > maxVal {
			next = maxVal
		}
		if next != cur {
			s.scrollBar.SetValue(next)
			s.updateDragSelectionAt(s.dragViewportX, s.dragViewportY)
		}
	})
}

type viewportMapper interface {
	MapTo2(param1 *qt.QWidget, param2 *qt.QPoint) *qt.QPoint
}

// pointInViewport converte uma coordenada local de qualquer widget dentro da conversa
// para coordenadas relativas ao viewport de mensagens (independente de Wayland/X11).
func (s *Screen) pointInViewport(src viewportMapper, local *qt.QPoint) (int, int) {
	if src == nil || local == nil || s.page == nil || s.scroll == nil {
		return 0, 0
	}
	vp := s.scroll.Viewport()
	if vp == nil {
		return 0, 0
	}
	origin := qt.NewQPoint2(0, 0)
	vpPos := vp.MapTo2(s.page.QWidget, origin)
	origin.Delete()
	pPos := src.MapTo2(s.page.QWidget, local)
	return pPos.X() - vpPos.X(), pPos.Y() - vpPos.Y()
}

func (s *Screen) startLongPress(b *bubble, vpX, vpY int) {
	if b == nil || b.message.Kind == "system" || s.selectMode {
		return
	}
	s.longPressBubble = b
	s.longPressStartX = vpX
	s.longPressStartY = vpY
	if s.longPressTimer != nil {
		s.longPressTimer.Start(longPressDelayMS)
	}
}

func (s *Screen) checkLongPressDrift(vpX, vpY int) {
	if s.longPressBubble == nil {
		return
	}
	dx := vpX - s.longPressStartX
	if dx < 0 {
		dx = -dx
	}
	dy := vpY - s.longPressStartY
	if dy < 0 {
		dy = -dy
	}
	if dx > 8 || dy > 8 {
		s.cancelLongPress()
	}
}

func (s *Screen) cancelLongPress() {
	s.longPressBubble = nil
	if s.longPressTimer != nil && s.longPressTimer.IsActive() {
		s.longPressTimer.Stop()
	}
}

// mouseEventTarget representa qualquer widget MIQT construído diretamente (*QWidget,
// *QFrame, *QLabel) que aceita override dos eventos virtuais de mouse no tipo concreto.
type mouseEventTarget interface {
	viewportMapper
	OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent))
	OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent))
	OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent))
}

// bindBubbleClickWidget conecta clique curto + pressão longa + arraste de seleção
// em widgets clicáveis dentro de uma bolha (cartão de documento, citação, vídeo, GIF/figurinha).
func (s *Screen) bindBubbleClickWidget(w mouseEventTarget, b *bubble, onClick func()) {
	if w == nil || b == nil {
		return
	}
	pressed := false
	pressX, pressY := 0, 0
	w.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			vx, vy := s.pointInViewport(w, event.Pos())
			if s.selectMode {
				s.beginDragSelection(b, !s.selected[b.message.ID], vx, vy)
				return
			}
			pressed = true
			pressX, pressY = vx, vy
			s.startLongPress(b, vx, vy)
			return
		}
		super(event)
	})
	w.OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		vx, vy := s.pointInViewport(w, event.Pos())
		if s.dragSelecting {
			pressed = false
			s.updateDragSelectionAt(vx, vy)
			return
		}
		if pressed {
			dx, dy := vx-pressX, vy-pressY
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			if dx > 8 || dy > 8 {
				pressed = false
			}
			s.checkLongPressDrift(vx, vy)
			return
		}
		super(event)
	})
	w.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		s.cancelLongPress()
		if s.dragSelecting {
			pressed = false
			s.finishDragSelection()
			s.suppressNextClick = false
			return
		}
		wasPressed := pressed
		pressed = false
		if wasPressed && event.Button() == qt.LeftButton && !s.selectMode && !s.suppressNextClick {
			if onClick != nil {
				onClick()
			}
			return
		}
		s.suppressNextClick = false
		super(event)
	})
}

// bindBubbleToolButton conecta pressão longa + arraste de seleção em botões de mídia
// (imagens, figurinhas estáticas, miniatura de vídeo) sem disparar abertura ao soltar.
func (s *Screen) bindBubbleToolButton(btn *qt.QToolButton, b *bubble, onClick func()) {
	if btn == nil || b == nil {
		return
	}
	btn.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			vx, vy := s.pointInViewport(btn, event.Pos())
			if s.selectMode {
				s.beginDragSelection(b, !s.selected[b.message.ID], vx, vy)
				return
			}
			s.startLongPress(b, vx, vy)
		}
		super(event)
	})
	btn.OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		vx, vy := s.pointInViewport(btn, event.Pos())
		if s.dragSelecting {
			btn.SetDown(false)
			s.updateDragSelectionAt(vx, vy)
			return
		}
		if s.longPressBubble == b {
			s.checkLongPressDrift(vx, vy)
		}
		super(event)
	})
	btn.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		s.cancelLongPress()
		if s.dragSelecting {
			btn.SetDown(false)
			s.finishDragSelection()
			s.suppressNextClick = false
			return
		}
		super(event)
	})
	btn.OnClicked(func() {
		if s.selectMode || s.suppressNextClick {
			s.suppressNextClick = false
			return
		}
		if onClick != nil {
			onClick()
		}
	})
}

func (s *Screen) enterSelectMode(initial *bubble) {
	if s.selected == nil {
		s.selected = map[string]bool{}
	}
	wasActive := s.selectMode
	s.selectMode = true
	if initial != nil && initial.message.Kind != "system" {
		s.selected[initial.message.ID] = true
	}

	if !wasActive {
		s.closeSharePanel()
		s.closeMentionPopup()
		if s.composerWrap != nil {
			s.composerWrap.SetVisible(false)
		}
		if s.banner != nil {
			s.banner.SetVisible(false)
		}
		if s.selectionWrap != nil {
			s.selectionWrap.SetVisible(true)
			anim.FadeIn(s.selectionWrap, 0, anim.Fast)
		}
		for _, sc := range []*qt.QShortcut{s.selectEscSC, s.selectCopySC, s.selectDelSC} {
			if sc != nil {
				sc.SetEnabled(true)
			}
		}
		for _, b := range s.bubbles {
			b.applySelectionVisual(s.selected[b.message.ID], true)
		}
	} else if initial != nil {
		initial.applySelectionVisual(s.selected[initial.message.ID], true)
	}
	s.refreshSelectionBar()
	s.schedulePlace()
}

func (s *Screen) toggleBubbleSelection(b *bubble) {
	if b == nil || b.message.Kind == "system" {
		return
	}
	if s.selected == nil {
		s.selected = map[string]bool{}
	}
	next := !s.selected[b.message.ID]
	if next {
		s.selected[b.message.ID] = true
	} else {
		delete(s.selected, b.message.ID)
	}
	b.applySelectionVisual(next, s.selectMode)
	s.refreshSelectionBar()
}

func (s *Screen) exitSelectMode() {
	s.cancelLongPress()
	s.finishDragSelection()
	s.suppressNextClick = false
	if !s.selectMode && len(s.selected) == 0 {
		return
	}
	s.selectMode = false
	clear(s.selected)
	for _, sc := range []*qt.QShortcut{s.selectEscSC, s.selectCopySC, s.selectDelSC} {
		if sc != nil {
			sc.SetEnabled(false)
		}
	}
	for _, b := range s.bubbles {
		b.applySelectionVisual(false, false)
	}
	if s.selectionWrap != nil {
		s.selectionWrap.SetVisible(false)
	}
	if s.composerWrap != nil {
		s.composerWrap.SetVisible(true)
	}
	if s.banner != nil && (s.replyTo != nil || s.editTo != nil) {
		s.banner.SetVisible(true)
	}
	s.schedulePlace()
}

func (s *Screen) beginDragSelection(anchor *bubble, value bool, vpX, vpY int) {
	if anchor == nil || anchor.message.Kind == "system" {
		return
	}
	s.dragSelecting = true
	s.dragSelectValue = value
	s.dragMoved = false
	s.dragStartX = vpX
	s.dragStartY = vpY
	s.dragViewportX = vpX
	s.dragViewportY = vpY
	s.dragAnchorID = anchor.message.ID
	s.dragBaseSelected = make(map[string]bool, len(s.selected))
	for id, sel := range s.selected {
		if sel {
			s.dragBaseSelected[id] = true
		}
	}
	if value {
		s.selected[anchor.message.ID] = true
	} else {
		delete(s.selected, anchor.message.ID)
	}
	anchor.applySelectionVisual(value, true)
	s.refreshSelectionBar()
}

func (s *Screen) updateDragSelectionAt(vpX, vpY int) {
	if !s.dragSelecting {
		return
	}
	s.dragViewportX = vpX
	s.dragViewportY = vpY

	if !s.dragMoved {
		dx := vpX - s.dragStartX
		if dx < 0 {
			dx = -dx
		}
		dy := vpY - s.dragStartY
		if dy < 0 {
			dy = -dy
		}
		if dx < 6 && dy < 6 {
			return
		}
		s.dragMoved = true
	}

	if s.scroll != nil && s.dragScrollTimer != nil {
		if vp := s.scroll.Viewport(); vp != nil {
			const edge = 34
			inEdge := vpY < edge || vpY > vp.Height()-edge
			if inEdge && !s.dragScrollTimer.IsActive() {
				s.dragScrollTimer.Start(32)
			} else if !inEdge && s.dragScrollTimer.IsActive() {
				s.dragScrollTimer.Stop()
			}
		}
	}

	hovered := s.bubbleAtViewportY(vpY)
	if hovered == nil {
		return
	}
	ordered := s.orderedSelectableBubbles()
	ids := make([]string, len(ordered))
	for i, b := range ordered {
		ids[i] = b.message.ID
	}
	next := computeDragRange(ids, s.dragBaseSelected, s.dragAnchorID, hovered.message.ID, s.dragSelectValue)

	changed := false
	for _, b := range ordered {
		id := b.message.ID
		was := s.selected[id]
		now := next[id]
		if was != now {
			changed = true
			if now {
				s.selected[id] = true
			} else {
				delete(s.selected, id)
			}
			b.applySelectionVisual(now, true)
		}
	}
	if changed {
		s.refreshSelectionBar()
	}
}

func (s *Screen) finishDragSelection() {
	s.dragSelecting = false
	s.dragMoved = false
	s.dragAnchorID = ""
	s.dragBaseSelected = nil
	if s.dragScrollTimer != nil && s.dragScrollTimer.IsActive() {
		s.dragScrollTimer.Stop()
	}
	if s.selectMode && len(s.selected) == 0 {
		s.exitSelectMode()
	}
}

func (s *Screen) bubbleAtViewportY(vpY int) *bubble {
	if s.page == nil || s.scroll == nil {
		return nil
	}
	vp := s.scroll.Viewport()
	if vp == nil {
		return nil
	}
	origin := qt.NewQPoint2(0, 0)
	defer origin.Delete()
	vpTopInPage := vp.MapTo2(s.page.QWidget, origin).Y()

	var closest *bubble
	bestDist := 12
	for _, b := range s.bubbles {
		if b == nil || b.root == nil || b.message.Kind == "system" || !b.root.IsVisible() {
			continue
		}
		top := b.root.MapTo2(s.page.QWidget, origin).Y() - vpTopInPage
		bottom := top + b.root.Height()
		if vpY >= top && vpY <= bottom {
			return b
		}
		dist := 0
		if vpY < top {
			dist = top - vpY
		} else {
			dist = vpY - bottom
		}
		if dist < bestDist {
			bestDist = dist
			closest = b
		}
	}
	return closest
}

func (s *Screen) orderedSelectableBubbles() []*bubble {
	out := make([]*bubble, 0, len(s.bubbles))
	for _, b := range s.bubbles {
		if b == nil || b.message.Kind == "system" {
			continue
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].message.Timestamp != out[j].message.Timestamp {
			return out[i].message.Timestamp < out[j].message.Timestamp
		}
		return out[i].message.ID < out[j].message.ID
	})
	return out
}

func (s *Screen) selectedBubblesOrdered() []*bubble {
	var out []*bubble
	for _, b := range s.orderedSelectableBubbles() {
		if s.selected[b.message.ID] {
			out = append(out, b)
		}
	}
	return out
}

func (s *Screen) refreshSelectionBar() {
	if s.selectCountLbl == nil {
		return
	}
	items := s.selectedBubblesOrdered()
	n := len(items)
	if n == 1 {
		s.selectCountLbl.SetText("1 selecionada")
	} else {
		s.selectCountLbl.SetText(fmt.Sprintf("%d selecionadas", n))
	}

	hasAny := n > 0
	allStarred := hasAny
	canForward := false
	for _, b := range items {
		if !b.message.Starred {
			allStarred = false
		}
		if !b.message.Revoked && (b.message.Content() != "" || (b.media.Downloaded && b.media.Path != "")) {
			canForward = true
		}
	}
	if s.selectCopyBtn != nil {
		s.selectCopyBtn.SetEnabled(hasAny)
	}
	if s.selectForwardBtn != nil {
		s.selectForwardBtn.SetEnabled(canForward && s.connected)
	}
	if s.selectStarBtn != nil {
		s.selectStarBtn.SetEnabled(hasAny)
		if allStarred {
			s.selectStarBtn.SetText("Desfavoritar")
		} else {
			s.selectStarBtn.SetText("Favoritar")
		}
	}
	if s.selectDeleteBtn != nil {
		s.selectDeleteBtn.SetEnabled(hasAny)
	}
}

func (s *Screen) copySelected() {
	items := s.selectedBubblesOrdered()
	if len(items) == 0 {
		return
	}
	if len(items) == 1 {
		b := items[0]
		if !b.message.Revoked && (b.message.Kind == "image" || b.message.Kind == "sticker") &&
			b.media.Downloaded && b.media.Path != "" && strings.TrimSpace(b.message.Caption) == "" {
			if err := mediaview.CopyImage(b.media.Path); err != nil {
				s.setNotice("Falha ao copiar imagem: " + err.Error())
				return
			}
			s.exitSelectMode()
			s.showToast("Imagem copiada")
			return
		}
	}

	msgs := make([]store.Message, 0, len(items))
	for _, b := range items {
		msgs = append(msgs, b.message)
	}
	text := formatCopiedMessages(msgs)
	if s.mgr != nil {
		text = s.mgr.ResolveMentionsText(text)
	}
	if strings.TrimSpace(text) == "" {
		s.showToast("Nada para copiar")
		return
	}
	qt.QGuiApplication_Clipboard().SetText(text)
	n := len(msgs)
	s.exitSelectMode()
	if n == 1 {
		s.showToast("Mensagem copiada")
	} else {
		s.showToast(fmt.Sprintf("%d mensagens copiadas", n))
	}
}

func (s *Screen) forwardSelected() {
	items := s.selectedBubblesOrdered()
	if len(items) == 0 || !s.connected {
		return
	}
	type fwdItem struct {
		msg   store.Message
		media store.Media
	}
	var toSend []fwdItem
	for _, b := range items {
		if b.message.Revoked {
			continue
		}
		if b.message.Content() != "" || (b.media.Downloaded && b.media.Path != "") {
			toSend = append(toSend, fwdItem{msg: b.message, media: b.media})
		}
	}
	if len(toSend) == 0 {
		s.showToast("Nenhuma mensagem válida para encaminhar")
		return
	}

	title := "Encaminhar mensagens"
	subtitle := fmt.Sprintf("Escolha a conversa que vai receber %d mensagens.", len(toSend))
	if len(toSend) == 1 {
		title = "Encaminhar mensagem"
		subtitle = "Escolha a conversa que vai receber a mensagem."
	}
	targetJID, ok := s.pickForwardTarget(title, subtitle)
	if !ok || targetJID == "" {
		return
	}

	originJID := s.chat.JID
	total := len(toSend)
	s.exitSelectMode()
	if total == 1 {
		s.setNotice("Encaminhando mensagem…")
	} else {
		s.setNotice(fmt.Sprintf("Encaminhando 1 de %d…", total))
	}

	go func() {
		var lastErr error
		sent := 0
		for i, item := range toSend {
			if total > 1 && i > 0 {
				idx := i + 1
				mainthread.Start(func() {
					if s.chat.JID == originJID {
						s.setNotice(fmt.Sprintf("Encaminhando %d de %d…", idx, total))
					}
				})
			}
			isMedia := false
			switch item.msg.Kind {
			case "image", "video", "audio", "voice", "document", "sticker":
				isMedia = item.media.Downloaded && item.media.Path != ""
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			var err error
			if isMedia {
				_, err = s.mgr.SendMedia(ctx, targetJID, item.media.Path, item.msg.Caption, item.msg.Kind == "voice")
			} else {
				_, err = s.mgr.SendTextQuoted(ctx, targetJID, item.msg.Content(), "")
			}
			cancel()
			if err != nil {
				lastErr = err
				break
			}
			sent++
		}
		mainthread.Start(func() {
			if s.chat.JID == originJID {
				if lastErr != nil {
					s.setNotice("Falha ao encaminhar: " + lastErr.Error())
					return
				}
				s.setNotice("")
			}
			if lastErr == nil {
				if sent == 1 {
					s.showToast("Mensagem encaminhada")
				} else {
					s.showToast(fmt.Sprintf("%d mensagens encaminhadas", sent))
				}
			}
		})
	}()
}

func (s *Screen) starSelected() {
	items := s.selectedBubblesOrdered()
	if len(items) == 0 {
		return
	}
	allStarred := true
	for _, b := range items {
		if !b.message.Starred {
			allStarred = false
			break
		}
	}
	targetStar := !allStarred
	for _, b := range items {
		if err := s.mgr.StarMessage(b.message.ID, targetStar); err == nil {
			b.message.Starred = targetStar
			b.refreshMeta()
		}
	}
	n := len(items)
	s.exitSelectMode()
	if targetStar {
		if n == 1 {
			s.showToast("Mensagem favoritada")
		} else {
			s.showToast(fmt.Sprintf("%d mensagens favoritadas", n))
		}
	} else {
		if n == 1 {
			s.showToast("Mensagem desfavoritada")
		} else {
			s.showToast(fmt.Sprintf("%d mensagens desfavoritadas", n))
		}
	}
}

func (s *Screen) deleteSelected() {
	items := s.selectedBubblesOrdered()
	if len(items) == 0 {
		return
	}
	chatJID := s.chat.JID
	ids := make([]string, 0, len(items))
	allMine := s.connected
	for _, b := range items {
		ids = append(ids, b.message.ID)
		if !b.message.FromMe || b.message.Revoked {
			allMine = false
		}
	}

	mode := "local"
	if allMine {
		shell := modal.NewShell(
			s.root,
			fmt.Sprintf("Apagar %d mensagens", len(ids)),
			"Deseja apagar apenas neste dispositivo ou para todos na conversa?",
		)
		defer shell.DeleteLater()
		if len(ids) == 1 {
			shell.SetWindowTitle("Apagar mensagem")
		}
		choice := ""
		cancelBtn := modal.Secondary("Cancelar")
		localBtn := modal.Secondary("Apagar para mim")
		allBtn := modal.Danger("Apagar para todos")
		cancelBtn.OnClicked(func() { shell.Reject() })
		localBtn.OnClicked(func() { choice = "local"; shell.Accept() })
		allBtn.OnClicked(func() { choice = "everyone"; shell.Accept() })
		shell.Footer(cancelBtn, localBtn, allBtn)
		if shell.Exec() != int(qt.QDialog__Accepted) || choice == "" {
			return
		}
		mode = choice
	} else {
		msg := fmt.Sprintf("Remover %d mensagens do histórico local neste dispositivo?", len(ids))
		if len(ids) == 1 {
			msg = "Remover esta mensagem do histórico local neste dispositivo?"
		}
		if !modal.Ask(s.root, modal.Confirm{
			Title:   "Apagar para mim",
			Message: msg,
			Confirm: "Apagar",
			Danger:  true,
		}) {
			return
		}
	}

	s.exitSelectMode()

	if mode == "everyone" {
		s.setNotice("Apagando mensagens…")
		go func() {
			var lastErr error
			for _, id := range ids {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				err := s.mgr.RevokeMessage(ctx, chatJID, id)
				cancel()
				if err != nil {
					lastErr = err
				}
			}
			mainthread.Start(func() {
				if s.chat.JID != chatJID {
					return
				}
				if lastErr != nil {
					s.setNotice("Falha ao apagar: " + lastErr.Error())
					return
				}
				s.setNotice("")
				s.showToast("Mensagens apagadas para todos")
			})
		}()
		return
	}

	go func() {
		var removed []string
		for _, id := range ids {
			if err := s.mgr.DeleteMessageLocal(chatJID, id); err == nil {
				removed = append(removed, id)
			}
		}
		mainthread.Start(func() {
			if s.chat.JID != chatJID {
				return
			}
			for _, id := range removed {
				s.removeBubble(id)
			}
			if len(removed) == 1 {
				s.showToast("Mensagem apagada")
			} else if len(removed) > 1 {
				s.showToast(fmt.Sprintf("%d mensagens apagadas", len(removed)))
			}
		})
	}()
}

// applySelectionVisual atualiza o destaque de linha e o círculo de marcação da bolha.
func (b *bubble) applySelectionVisual(selected, selectMode bool) {
	if b == nil || b.root == nil || b.message.Kind == "system" {
		return
	}
	targetObj := "bubbleRow"
	if selected && selectMode {
		targetObj = "bubbleRowSelected"
	}
	if b.root.ObjectName() != targetObj {
		b.root.SetObjectName(*qt.NewQAnyStringView3(targetObj))
		if style := b.root.Style(); style != nil {
			style.Unpolish(b.root)
			style.Polish(b.root)
		}
	}
	if b.selectCheck == nil {
		return
	}
	b.selectCheck.SetVisible(selectMode)
	if !selectMode {
		return
	}
	t := theme.Current()
	if selected {
		b.selectCheck.SetStyleSheet(fmt.Sprintf(
			"background-color:%s;border:none;border-radius:11px;",
			t.Accent,
		))
		if pm := icons.ColoredPixmap("check", t.AccentText(), 13); pm != nil {
			b.selectCheck.SetPixmap(pm)
		}
	} else {
		b.selectCheck.Clear()
		b.selectCheck.SetStyleSheet(fmt.Sprintf(
			"background-color:transparent;border:1.5px solid %s;border-radius:11px;",
			theme.RGBA(t.Muted, 0.55),
		))
	}
}

// computeDragRange calcula o conjunto de IDs selecionados durante um arraste contínuo
// entre anchorID e currentID a partir do estado base anterior ao arraste.
func computeDragRange(orderedIDs []string, base map[string]bool, anchorID, currentID string, value bool) map[string]bool {
	out := make(map[string]bool, len(base)+4)
	for id, sel := range base {
		if sel {
			out[id] = true
		}
	}
	aIdx, cIdx := -1, -1
	for i, id := range orderedIDs {
		if id == anchorID {
			aIdx = i
		}
		if id == currentID {
			cIdx = i
		}
	}
	if aIdx < 0 || cIdx < 0 {
		return out
	}
	if aIdx > cIdx {
		aIdx, cIdx = cIdx, aIdx
	}
	for i := aIdx; i <= cIdx; i++ {
		if value {
			out[orderedIDs[i]] = true
		} else {
			delete(out, orderedIDs[i])
		}
	}
	return out
}

// formatCopiedMessages formata 1 ou mais mensagens selecionadas para a área de transferência.
func formatCopiedMessages(msgs []store.Message) string {
	if len(msgs) == 0 {
		return ""
	}
	if len(msgs) == 1 {
		return msgs[0].Content()
	}
	lines := make([]string, 0, len(msgs))
	for _, m := range msgs {
		who := "Você"
		if !m.FromMe {
			who = bubbleSender(m)
			if who == "" {
				who = "Contato"
			}
		}
		ts := time.UnixMilli(m.Timestamp).Format("15:04")
		lines = append(lines, fmt.Sprintf("[%s] %s: %s", ts, who, m.Content()))
	}
	return strings.Join(lines, "\n")
}
