package conversation

import (
	"context"
	"fmt"
	"math"
	neturl "net/url"
	"regexp"
	"strings"
	"time"

	"github.com/davitostes/zapgo/internal/store"
	"github.com/davitostes/zapgo/internal/ui/anim"
	"github.com/davitostes/zapgo/internal/ui/icons"
	"github.com/davitostes/zapgo/internal/ui/theme"
	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"
	"github.com/mappu/miqt/qt6/multimedia"
)

type bubble struct {
	root          *qt.QWidget
	inner         *qt.QFrame
	content       *qt.QVBoxLayout
	selectCheck   *qt.QLabel
	replyBadge    *qt.QLabel
	flashTimer    *qt.QTimer
	quote         *qt.QFrame
	linkCard      *qt.QFrame
	linkImage     *qt.QLabel
	linkImgW      int
	linkImgH      int
	pollCard        *qt.QFrame
	docCard         *qt.QFrame
	contactCard     *qt.QFrame
	docActionBtn    *qt.QToolButton
	videoCardW      int
	videoThumbTried bool
	quoteText     *qt.QLabel
	quoteRaw      string
	quotePairs    []MentionPair
	snapTimer     *qt.QTimer
	screen        *Screen
	message       store.Message
	media         store.Media
	group         bool
	compactSender bool
	inlineMeta    bool
	mentions      []string
	richText      bool
	rawContent    string
	contentPairs  []MentionPair

	text   *qt.QLabel
	meta   *qt.QLabel
	sender *qt.QLabel
	ticks  *tickMarks
	inline *qt.QWidget

	playBtn     *qt.QToolButton
	audioSeek   *waveSeek
	audioTime   *qt.QLabel
	audioSpeed  *qt.QToolButton
	audioDur    int64
	audioRate   float64
	reactionLbl *qt.QLabel
	reactions   []store.Reaction
	movies      []*animatedMedia

	pendingOpen   bool
	pendingPlay   bool
	downloadTried bool

	swipeTracking bool
	swipeReady    bool
	swipeStartX   int
	swipeOffset   int
	baseInnerX    int
	baseInnerY    int
}

func (s *Screen) newBubble(m store.Message, group, compact bool) *bubble {
	if m.Kind == "system" {
		return s.newSystemBubble(m)
	}
	inner := qt.NewQFrame2()
	inner.SetAttribute(qt.WA_StyledBackground)
	if m.FromMe {
		inner.SetObjectName(*qt.NewQAnyStringView3("bubbleOut"))
	} else {
		inner.SetObjectName(*qt.NewQAnyStringView3("bubbleIn"))
	}
	inner.SetMaximumWidth(560)

	content := qt.NewQVBoxLayout2()
	content.SetContentsMargins(10, 6, 10, 6)
	content.SetSpacing(2)
	inner.SetLayout(content.QLayout)

	root := qt.NewQWidget2()
	root.SetAttribute(qt.WA_StyledBackground)
	root.SetObjectName(*qt.NewQAnyStringView3("bubbleRow"))

	check := qt.NewQLabel3("")
	check.SetFixedSize2(22, 22)
	check.SetAlignment(qt.AlignCenter)
	check.SetAttribute(qt.WA_TransparentForMouseEvents)
	check.SetVisible(false)

	badge := qt.NewQLabel(root)
	badge.SetFixedSize2(28, 28)
	badge.SetAlignment(qt.AlignCenter)
	badge.SetAttribute(qt.WA_TransparentForMouseEvents)
	badge.SetVisible(false)

	b := &bubble{
		root:          root,
		inner:         inner,
		screen:        s,
		content:       content,
		selectCheck:   check,
		replyBadge:    badge,
		message:       m,
		group:         group,
		compactSender: compact,
		audioRate:     1,
	}
	b.snapTimer = qt.NewQTimer2(root.QObject)
	b.snapTimer.SetInterval(16)
	b.snapTimer.OnTimeout(func() {
		if b.swipeOffset == 0 {
			b.snapTimer.Stop()
			b.replyBadge.SetVisible(false)
			return
		}
		b.swipeOffset = b.swipeOffset * 6 / 10
		if b.swipeOffset > -3 && b.swipeOffset < 3 {
			b.swipeOffset = 0
		}
		b.inner.Move(b.baseInnerX+b.swipeOffset, b.baseInnerY)
		if b.swipeOffset == 0 {
			b.snapTimer.Stop()
			b.replyBadge.SetVisible(false)
		}
	})

	if cached, ok := s.mediaCache[m.ID]; ok {
		b.media = cached
	} else if media, err := s.mgr.Media(m.ID); err == nil {
		b.media = media
	}
	if cached, ok := s.reactionCache[m.ID]; ok {
		b.reactions = cached
	} else if reactions, err := s.mgr.Reactions(m.ID); err == nil {
		b.reactions = reactions
	}
	if cached, ok := s.mentionCache[m.ID]; ok {
		b.mentions = cached
	}
	b.build(s)

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(6, 2, 6, 2)
	row.SetSpacing(8)
	row.AddWidget3(check.QWidget, 0, qt.AlignVCenter)
	if m.FromMe {
		row.AddStretch()
		row.AddWidget(inner.QWidget)
	} else {
		row.AddWidget(inner.QWidget)
		row.AddStretch()
	}
	b.root.SetLayout(row.QLayout)
	if s.selectMode {
		b.applySelectionVisual(s.selected[m.ID], true)
	}

	b.root.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if event.Button() == qt.LeftButton {
			vx, vy := s.pointInViewport(b.root, event.Pos())
			if s.selectMode {
				s.beginDragSelection(b, !s.selected[b.message.ID], vx, vy)
				return
			}
			s.startLongPress(b, vx, vy)
			if !b.message.Revoked {
				b.snapTimer.Stop()
				b.swipeTracking = true
				b.swipeReady = false
				b.swipeStartX = vx
				b.baseInnerX = b.inner.X() - b.swipeOffset
				b.baseInnerY = b.inner.Y()
			}
		}
		super(event)
	})
	b.root.OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		vx, vy := s.pointInViewport(b.root, event.Pos())
		if s.dragSelecting {
			s.updateDragSelectionAt(vx, vy)
			return
		}
		if s.longPressBubble == b {
			s.checkLongPressDrift(vx, vy)
		}
		if !b.swipeTracking {
			super(event)
			return
		}
		raw := vx - b.swipeStartX
		sign := 1.0
		if raw < 0 {
			sign = -1.0
			raw = -raw
		}
		damped := int(sign * (78.0 * (1.0 - math.Exp(-float64(raw)/60.0))))
		b.swipeOffset = damped
		b.inner.Move(b.baseInnerX+damped, b.baseInnerY)

		abs := damped
		if abs < 0 {
			abs = -abs
		}
		ready := abs >= 42
		if ready != b.swipeReady || !b.replyBadge.IsVisible() {
			t := theme.Current()
			bg := theme.RGBA(t.PanelAlt, 0.85)
			iconColor := t.Muted
			if ready {
				bg = t.Accent
				iconColor = t.AccentText()
			}
			b.replyBadge.SetStyleSheet(fmt.Sprintf(
				"background-color:%s;border-radius:14px;border:1px solid %s;",
				bg, theme.RGBA(t.Border, 0.6),
			))
			if pm := icons.ColoredPixmap("reply", iconColor, 15); pm != nil {
				b.replyBadge.SetPixmap(pm)
			}
		}
		b.swipeReady = ready
		if abs > 10 {
			badgeY := b.baseInnerY + (b.inner.Height()-28)/2
			badgeX := b.baseInnerX - 34 + damped/2
			if damped < 0 {
				badgeX = b.baseInnerX + b.inner.Width() + 6 + damped/2
			}
			if badgeX < 4 {
				badgeX = 4
			}
			if maxX := b.root.Width() - 32; maxX > 4 && badgeX > maxX {
				badgeX = maxX
			}
			b.replyBadge.Move(badgeX, badgeY)
			b.replyBadge.SetVisible(true)
			b.replyBadge.Raise()
		} else {
			b.replyBadge.SetVisible(false)
		}
		super(event)
	})
	b.root.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		s.cancelLongPress()
		if s.dragSelecting {
			s.finishDragSelection()
			s.suppressNextClick = false
			b.swipeTracking = false
			b.swipeReady = false
			return
		}
		if b.swipeTracking {
			if b.swipeReady {
				s.setReply(b.message)
			}
			b.snapTimer.Start(16)
		}
		b.swipeTracking = false
		b.swipeReady = false
		super(event)
	})
	b.root.OnMouseDoubleClickEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
		if s.selectMode {
			return
		}
		if event.Button() == qt.LeftButton && !b.message.Revoked {
			s.setReply(b.message)
			return
		}
		super(event)
	})
	b.root.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})

	return b
}

func (s *Screen) newSystemBubble(m store.Message) *bubble {
	root := qt.NewQWidget2()

	text := m.Content()
	chip := qt.NewQLabel3(text)
	chip.SetObjectName(*qt.NewQAnyStringView3("systemChip"))
	chip.SetAlignment(qt.AlignCenter)
	chip.SetTextInteractionFlags(qt.TextSelectableByMouse)

	maxW := 460
	if needed := measureBubbleLine(s, text) + 36; needed > maxW {
		chip.SetWordWrap(true)
		chip.SetFixedWidth(maxW)
	} else {
		chip.SetWordWrap(false)
	}

	row := qt.NewQHBoxLayout2()
	row.SetContentsMargins(12, 4, 12, 4)
	row.AddStretch()
	row.AddWidget(chip.QWidget)
	row.AddStretch()
	root.SetLayout(row.QLayout)

	b := &bubble{
		root:    root,
		screen:  s,
		message: m,
		text:    chip,
	}
	chip.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})
	root.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
		s.showMessageMenu(b)
	})
	return b
}

func (b *bubble) linkColor(t theme.Theme) string {
	if b.message.FromMe && t.Light {
		return t.BubbleOutText
	}
	return t.Link
}

func (b *bubble) build(s *Screen) {
	t := theme.Current()
	plainSticker := b.message.Kind == "sticker" && !b.message.Revoked && b.message.QuotedID == ""
	b.inner.Style().Unpolish(b.inner.QWidget)
	if plainSticker {
		b.inner.SetObjectName(*qt.NewQAnyStringView3("bubbleSticker"))
		b.content.SetContentsMargins(4, 2, 4, 2)
	} else if b.message.FromMe {
		b.inner.SetObjectName(*qt.NewQAnyStringView3("bubbleOut"))
		b.content.SetContentsMargins(12, 8, 12, 7)
	} else {
		b.inner.SetObjectName(*qt.NewQAnyStringView3("bubbleIn"))
		b.content.SetContentsMargins(12, 8, 12, 7)
	}
	b.inner.Style().Polish(b.inner.QWidget)

	b.text = nil
	b.meta = nil
	b.sender = nil
	b.ticks = nil
	b.playBtn = nil
	b.audioSeek = nil
	b.audioTime = nil
	b.audioSpeed = nil
	b.reactionLbl = nil
	b.movies = nil
	b.quote = nil
	b.linkCard = nil
	b.linkImage = nil
	b.linkImgW = 0
	b.linkImgH = 0
	b.pollCard = nil
	b.docCard = nil
	b.contactCard = nil
	b.docActionBtn = nil
	b.videoCardW = 0
	b.inline = nil
	b.quoteText = nil
	b.quoteRaw = ""
	b.quotePairs = nil
	b.inlineMeta = false
	b.richText = false
	b.rawContent = ""
	b.contentPairs = nil
	clearLayout(b.content.QLayout)

	if b.group && !b.message.FromMe && !b.compactSender {
		if senderName := bubbleSender(b.message); senderName != "" {
			sender := qt.NewQLabel3(senderName)
			sender.SetObjectName(*qt.NewQAnyStringView3("bubbleSender"))
			if plainSticker {
				sender.SetStyleSheet(fmt.Sprintf(
					"color:%s;font-size:11px;font-weight:700;background-color:%s;border-radius:9px;padding:2px 8px;border:none;",
					avatarColor(t, b.message.SenderJID), theme.RGBA(t.Panel, 0.78),
				))
				sender.SetWordWrap(false)
				sender.SetAttribute(qt.WA_TransparentForMouseEvents)
				b.sender = sender
				b.content.AddWidget3(sender.QWidget, 0, qt.AlignLeft)
			} else {
				sender.SetStyleSheet(fmt.Sprintf(
					"color:%s;font-size:12px;font-weight:700;background:transparent;border:none;",
					avatarColor(t, b.message.SenderJID),
				))
				sender.SetWordWrap(false)
				sender.SetAttribute(qt.WA_TransparentForMouseEvents)
				b.sender = sender
				b.content.AddWidget(sender.QWidget)
			}
		}
	}

	if b.message.Forwarded > 0 && !b.message.Revoked {
		fwText := "↪ Encaminhada"
		if b.message.Forwarded >= 2 {
			fwText = "↪↪ Encaminhada com frequência"
		}
		fw := qt.NewQLabel3(fwText)
		fw.SetObjectName(*qt.NewQAnyStringView3("forwardedLabel"))
		fw.SetAttribute(qt.WA_TransparentForMouseEvents)
		b.content.AddWidget(fw.QWidget)
	}

	if b.message.QuotedID != "" && !b.message.Revoked {
		quotePairs := s.mentionPairs(s.mentionCache[b.message.QuotedID])
		if len(quotePairs) == 0 && b.group {
			quotePairs = s.mentionPairsFromText(b.message.QuotedText)
		}
		quotedID := b.message.QuotedID
		if quote := quoteBlock(s, b, func() {
			s.jumpToMessage(quotedID)
		}); quote != nil {
			b.quote = quote.frame
			b.quoteText = quote.text
			b.quoteRaw = quote.raw
			b.quotePairs = quotePairs
			b.content.AddWidget(quote.frame.QWidget)
		}
	}

	if area := s.buildMedia(b); area != nil {
		b.content.AddWidget(area)
	}

	if b.message.Kind == "poll" {
		if card := s.buildPollCard(b); card != nil {
			b.pollCard = card
			b.content.AddWidget(card.QWidget)
			if !s.silentLoad {
				anim.FadeIn(card.QWidget, 0, anim.Base)
			}
		}
	}

	if b.message.Kind == "contact" && !b.message.Revoked {
		if card := s.buildContactCard(b); card != nil {
			b.contactCard = card
			b.content.AddWidget(card.QWidget)
			if !s.silentLoad {
				anim.FadeIn(card.QWidget, 0, anim.Base)
			}
		}
	}

	content := ""
	switch b.message.Kind {
	case "poll":
		content = ""
	case "contact":
		if b.message.Revoked {
			content = b.message.Content()
		}
	case "image", "video", "voice", "audio", "document", "sticker":
		content = strings.TrimSpace(b.message.Caption)
		if b.message.Revoked {
			content = b.message.Content()
		}
	default:
		content = b.message.Content()
	}

	if b.message.Kind == "text" && b.message.LinkURL != "" && !b.message.Revoked {
		if card := s.buildLinkCard(b); card != nil {
			b.linkCard = card
			b.content.AddWidget(card.QWidget)
			if !s.silentLoad {
				anim.FadeIn(card.QWidget, 0, anim.Base)
			}
		}
	}

	b.meta = qt.NewQLabel3(metaText(b.message))
	b.meta.SetObjectName(*qt.NewQAnyStringView3("bubbleMeta"))
	b.meta.SetAlignment(qt.AlignRight | qt.AlignBottom)
	b.meta.SetAttribute(qt.WA_TransparentForMouseEvents)
	if b.message.FromMe && b.message.Status != "sending" {
		doubled, read := tickState(b.message.Status)
		b.ticks = newTickMarks(doubled, read)
	}
	if plainSticker {
		b.meta.SetStyleSheet(fmt.Sprintf(
			"background-color:%s;color:%s;border-radius:8px;padding:1px 6px;font-size:10px;",
			theme.RGBA(t.Panel, 0.72), t.Muted,
		))
	}

	pairs := s.mentionPairs(b.mentions)
	if b.group && !b.message.FromMe {
		pairs = append(pairs, s.mentionPairsFromText(content)...)
	}
	linkColor := b.linkColor(t)
	mentionHTML, hasMentions := renderMessageHTMLWithColor(content, pairs, linkColor)

	canInline := content != "" &&
		b.message.Kind == "text" &&
		b.message.QuotedID == "" &&
		b.message.Forwarded == 0 &&
		b.linkCard == nil &&
		!hasMentions &&
		!strings.Contains(content, "\n") &&
		len([]rune(content)) <= 24

	if content != "" {
		b.rawContent = content
		b.contentPairs = pairs
		b.text = qt.NewQLabel3("")
		b.text.SetWordWrap(!canInline)
		b.text.SetMaximumWidth(520)
		b.text.SetOpenExternalLinks(true)
		b.text.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.LinksAccessibleByMouse)
		b.text.OnContextMenuEvent(func(super func(event *qt.QContextMenuEvent), event *qt.QContextMenuEvent) {
			s.showMessageMenu(b)
		})
		b.text.OnMousePressEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			if event.Button() == qt.LeftButton {
				vx, vy := s.pointInViewport(b.text, event.Pos())
				if s.selectMode {
					s.beginDragSelection(b, !s.selected[b.message.ID], vx, vy)
					return
				}
				s.startLongPress(b, vx, vy)
			}
			super(event)
		})
		b.text.OnMouseMoveEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			vx, vy := s.pointInViewport(b.text, event.Pos())
			if s.dragSelecting {
				s.updateDragSelectionAt(vx, vy)
				return
			}
			if s.longPressBubble == b {
				s.checkLongPressDrift(vx, vy)
			}
			super(event)
		})
		b.text.OnMouseReleaseEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			s.cancelLongPress()
			if s.dragSelecting {
				s.finishDragSelection()
				s.suppressNextClick = false
				return
			}
			super(event)
		})
		b.text.OnMouseDoubleClickEvent(func(super func(event *qt.QMouseEvent), event *qt.QMouseEvent) {
			if s.selectMode {
				return
			}
			super(event)
		})

		if hasMentions {
			b.richText = true
			b.text.SetTextFormat(qt.RichText)
			b.text.SetText(mentionHTML)
		} else if needsRichText(content) {
			b.richText = true
			b.text.SetTextFormat(qt.RichText)
			b.text.SetText(whatsappHTMLWithColor(content, linkColor))
		} else {
			b.text.SetTextFormat(qt.PlainText)
			b.text.SetText(content)
		}

		if b.message.Revoked {
			b.text.SetObjectName(*qt.NewQAnyStringView3("revokedText"))
			b.text.Style().Unpolish(b.text.QWidget)
			b.text.Style().Polish(b.text.QWidget)
		}
	}

	if canInline {
		b.inlineMeta = true
		inlineRow := qt.NewQWidget2()
		inlineRow.SetAttribute(qt.WA_TransparentForMouseEvents)
		inlineLayout := qt.NewQHBoxLayout2()
		inlineLayout.SetContentsMargins(0, 1, 0, 1)
		inlineLayout.SetSpacing(10)
		inlineLayout.AddWidget2(b.text.QWidget, 1)
		inlineLayout.AddWidget3(b.meta.QWidget, 0, qt.AlignRight|qt.AlignBottom)
		if tickWidget := b.ticks.widgetOrNil(); tickWidget != nil {
			inlineLayout.AddWidget3(tickWidget, 0, qt.AlignRight|qt.AlignBottom)
		}
		inlineRow.SetLayout(inlineLayout.QLayout)
		b.inline = inlineRow
		b.content.AddWidget(inlineRow)
	} else {
		if b.text != nil {
			b.content.AddWidget(b.text.QWidget)
		}
		metaRow := qt.NewQWidget2()
		metaRow.SetAttribute(qt.WA_TransparentForMouseEvents)
		metaLayout := qt.NewQHBoxLayout2()
		metaLayout.SetContentsMargins(0, 0, 0, 0)
		metaLayout.SetSpacing(4)
		metaLayout.AddStretch()
		metaLayout.AddWidget(b.meta.QWidget)
		if tickWidget := b.ticks.widgetOrNil(); tickWidget != nil {
			metaLayout.AddWidget3(tickWidget, 0, qt.AlignVCenter)
		}
		metaRow.SetLayout(metaLayout.QLayout)
		b.content.AddWidget(metaRow)
	}

	if summary := reactionSummary(b.reactions); summary != "" {
		b.reactionLbl = qt.NewQLabel3(summary)
		b.reactionLbl.SetObjectName(*qt.NewQAnyStringView3("reactionPill"))
		b.reactionLbl.SetAttribute(qt.WA_StyledBackground)
		b.reactionLbl.SetAlignment(qt.AlignLeft | qt.AlignVCenter)
		b.reactionLbl.SetAttribute(qt.WA_TransparentForMouseEvents)
		b.content.AddWidget3(b.reactionLbl.QWidget, 0, qt.AlignLeft)
	}

	b.applyWidth()
}

// restyle atualiza cores inline e RichText quando o usuário troca de tema.
func (b *bubble) restyle(s *Screen) {
	t := theme.Current()
	if b.sender != nil {
		if b.message.Kind == "sticker" && !b.message.Revoked && b.message.QuotedID == "" {
			b.sender.SetStyleSheet(fmt.Sprintf(
				"color:%s;font-size:11px;font-weight:700;background-color:%s;border-radius:9px;padding:2px 8px;border:none;",
				avatarColor(t, b.message.SenderJID), theme.RGBA(t.Panel, 0.78),
			))
		} else {
			b.sender.SetStyleSheet(fmt.Sprintf(
				"color:%s;font-size:12px;font-weight:700;background:transparent;border:none;",
				avatarColor(t, b.message.SenderJID),
			))
		}
	}
	if b.meta != nil && b.message.Kind == "sticker" && !b.message.Revoked && b.message.QuotedID == "" {
		b.meta.SetStyleSheet(fmt.Sprintf(
			"background-color:%s;color:%s;border-radius:8px;padding:1px 6px;font-size:10px;",
			theme.RGBA(t.Panel, 0.72), t.Muted,
		))
	}
	if b.text != nil && b.richText && b.rawContent != "" {
		linkColor := b.linkColor(t)
		if htmlText, ok := renderMessageHTMLWithColor(b.rawContent, b.contentPairs, linkColor); ok {
			b.text.SetText(htmlText)
		} else {
			b.text.SetText(whatsappHTMLWithColor(b.rawContent, linkColor))
		}
	}
	if b.quoteText != nil && len(b.quotePairs) > 0 {
		b.renderQuoteText()
	}
	if b.playBtn != nil {
		color := t.BubbleInText
		if b.message.FromMe {
			color = t.BubbleOutText
		}
		name := "play"
		if s.player != nil && s.activeAudio == b && s.player.PlaybackState() == multimedia.QMediaPlayer__PlayingState {
			name = "pause"
		}
		b.playBtn.SetIcon(icons.AssetColored(name, color, 18))
	}
	if b.audioSeek != nil {
		played := t.Accent
		rest := t.Muted
		if b.message.FromMe {
			played = t.BubbleOutText
			rest = t.BubbleOutText
		}
		b.audioSeek.SetColors(played, rest, 0.45)
	}
	if b.ticks != nil {
		b.ticks.widget.Update()
	}
	if b.docActionBtn != nil {
		color := t.BubbleInText
		if b.message.FromMe {
			color = t.BubbleOutText
		}
		b.docActionBtn.SetIcon(icons.AssetColored("download", color, 16))
	}
}

func (b *bubble) renderQuoteText() {
	if b.quoteText == nil {
		return
	}
	inner := b.quoteText.Width()
	if inner < 40 {
		inner = 160
	}
	chars := inner / 7
	if chars < 8 {
		chars = 8
	}
	elided := elideText(b.quoteRaw, chars)
	if len(b.quotePairs) > 0 {
		if htmlText, ok := renderMessageHTMLWithColor(elided, b.quotePairs, b.linkColor(theme.Current())); ok && htmlText != "" {
			b.quoteText.SetTextFormat(qt.RichText)
			b.quoteText.SetText(htmlText)
			return
		}
	}
	b.quoteText.SetTextFormat(qt.PlainText)
	b.quoteText.SetText(elided)
}

// measureBubbleLine mede a largura real de uma linha usando a fonte já estilizada
// da janela (com piso de 15px para cobrir negrito, emojis e subpixel antes do polish).
func measureBubbleLine(s *Screen, text string) int {
	if text == "" {
		return 0
	}
	w := 0
	if s != nil && s.page != nil {
		if m := s.page.FontMetrics(); m != nil {
			w = m.HorizontalAdvance(text)
		}
	}
	f := qt.NewQFont()
	f.SetPixelSize(15)
	fm := qt.NewQFontMetrics(f)
	if fw := fm.HorizontalAdvance(text); fw > w {
		w = fw
	}
	fm.Delete()
	f.Delete()
	return w
}

func (b *bubble) applyWidth() {
	if b.message.Kind == "system" || b.inner == nil {
		return
	}

	maxW := 520
	if b.screen != nil && b.screen.scroll != nil {
		if available := b.screen.scroll.Viewport().Width() - 44; available > 140 && maxW > available {
			maxW = available
		}
	}

	width := 0
	fixedKind := false
	if !b.message.Revoked {
		switch b.message.Kind {
		case "image":
			fixedKind = true
			width = 300
			if b.media.Width > 0 && b.media.Height > 0 {
				scale := math.Min(320.0/float64(b.media.Width), 440.0/float64(b.media.Height))
				if scale > 1 {
					scale = 1
				}
				width = int(float64(b.media.Width)*scale) + 24
				if width < 180 {
					width = 180
				}
			}
		case "sticker":
			fixedKind = true
			width = 178
		case "video":
			fixedKind = true
			if b.videoCardW > 0 {
				width = b.videoCardW + 24
			} else {
				width = 320
			}
		case "voice", "audio":
			fixedKind = true
			width = 304
		case "document":
			fixedKind = true
			width = 320
		}
	}

	// Mede largura do texto usando a fonte já estilizada (nunca a fonte sem QSS de um QLabel órfão).
	needsWrap := false
	if b.text != nil {
		measureText := b.rawContent
		if measureText == "" {
			measureText = b.message.Content()
		}
		if len(b.contentPairs) > 0 {
			for _, p := range b.contentPairs {
				if p.User != "" && p.Name != "" {
					measureText = strings.ReplaceAll(measureText, "@"+p.User, "@"+p.Name)
				}
			}
		}
		if b.richText {
			measureText = store.PlainText(measureText)
		}
		maxLineW := 0
		for _, line := range strings.Split(measureText, "\n") {
			if lw := measureBubbleLine(b.screen, line); lw > maxLineW {
				maxLineW = lw
			}
		}
		w := maxLineW + 32
		if maxLineW <= 0 {
			w = bubbleWidth(measureText)
		}
		if b.inlineMeta {
			metaW := 0
			if b.meta != nil {
				metaW = measureBubbleLine(b.screen, b.meta.Text())
			}
			ticksW := 0
			if b.ticks != nil {
				ticksW = 24
			}
			// Margens (24px) + espaçamento inline (10px) + folga (10px) = 44px.
			w = maxLineW + metaW + ticksW + 44
		}
		if w > maxW || (fixedKind && w > width) {
			needsWrap = true
		}
		if !fixedKind && w > width {
			width = w
		}
	}

	if b.sender != nil {
		if sw := measureBubbleLine(b.screen, b.sender.Text()) + 32; sw > width {
			width = sw
		}
	}
	if b.meta != nil {
		mw := measureBubbleLine(b.screen, b.meta.Text()) + 32
		if b.ticks != nil {
			mw += 24
		}
		if mw > width {
			width = mw
		}
	}
	if b.message.Forwarded >= 2 && width < 220 {
		width = 220
	} else if b.message.Forwarded == 1 && width < 140 {
		width = 140
	}

	if b.message.QuotedID != "" && width < 190 {
		width = 190
	}
	if b.linkCard != nil && width < 280 {
		width = 280
	}
	if width < 86 {
		width = 86
	}
	if width > maxW {
		width = maxW
	}
	if b.pollCard != nil {
		width = min(300, maxW)
	}
	if b.contactCard != nil {
		width = min(304, maxW)
	}

	if b.linkCard != nil {
		cardWidth := width - 24
		if cardWidth < 150 {
			cardWidth = 150
		}
		b.linkCard.SetFixedWidth(cardWidth)
		if b.linkImage != nil {
			imageHeight := 150
			if cardWidth < 260 {
				imageHeight = int(float64(cardWidth) * 0.45)
			}
			if b.linkImgW != cardWidth || b.linkImgH != imageHeight {
				if pixmap := coverPixmap(b.message.LinkThumb, cardWidth, imageHeight); pixmap != nil {
					b.linkImage.SetPixmap(pixmap)
					b.linkImage.SetFixedSize2(cardWidth, imageHeight)
					b.linkImage.SetVisible(true)
					b.linkImgW = cardWidth
					b.linkImgH = imageHeight
				} else {
					b.linkImage.SetVisible(false)
				}
			}
		}
	}

	if b.pollCard != nil {
		cardWidth := width - 24
		if cardWidth < 180 {
			cardWidth = 180
		}
		b.pollCard.SetFixedWidth(cardWidth)
	}

	if b.docCard != nil {
		cardWidth := width - 24
		if cardWidth < 220 {
			cardWidth = 220
		}
		b.docCard.SetFixedWidth(cardWidth)
	}

	if b.contactCard != nil {
		cardWidth := width - 24
		if cardWidth < 220 {
			cardWidth = 220
		}
		b.contactCard.SetFixedWidth(cardWidth)
	}

	if b.quote != nil {
		quoteWidth := width - 24
		if quoteWidth < 120 {
			quoteWidth = 120
		}
		b.quote.SetFixedWidth(quoteWidth)
		if b.quoteText != nil {
			inner := quoteWidth - 24
			if inner < 40 {
				inner = 40
			}
			b.quoteText.SetFixedWidth(inner)
			b.renderQuoteText()
		}
	}

	b.inner.SetFixedWidth(width)
	if b.text != nil && !b.inlineMeta {
		b.text.SetWordWrap(needsWrap || fixedKind || b.linkCard != nil || b.pollCard != nil || b.quote != nil)
		b.text.SetMinimumWidth(0)
		b.text.SetMaximumWidth(width - 24)
		b.text.SetFixedWidth(width - 24)
	}
}

func (b *bubble) rebuild(s *Screen) {
	if b.message.Kind == "system" || b.inner == nil {
		if b.text != nil {
			b.text.SetText(b.message.Content())
		}
		return
	}
	b.downloadTried = true
	b.build(s)
}

func (b *bubble) flash(s *Screen) {
	if b == nil || b.inner == nil {
		return
	}
	selector := "QFrame#bubbleIn"
	if b.message.FromMe {
		selector = "QFrame#bubbleOut"
	}
	b.inner.SetStyleSheet(fmt.Sprintf(
		"%s { border: 1.5px solid %s; }", selector, theme.Current().Accent,
	))
	if b.flashTimer == nil {
		b.flashTimer = qt.NewQTimer2(b.inner.QObject)
		b.flashTimer.SetSingleShot(true)
		b.flashTimer.OnTimeout(func() {
			b.inner.SetStyleSheet("")
		})
	}
	b.flashTimer.Start(1400)
}

func (b *bubble) refreshMeta() {
	if b.meta == nil {
		return
	}
	b.meta.SetText(metaText(b.message))
	if b.message.FromMe {
		doubled, read := tickState(b.message.Status)
		b.ticks.set(doubled, read)
	}
}

func (s *Screen) buildPollCard(b *bubble) *qt.QFrame {
	frame := qt.NewQFrame2()
	frame.SetObjectName(*qt.NewQAnyStringView3("pollCard"))
	frame.SetAttribute(qt.WA_StyledBackground)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(10, 8, 10, 9)
	layout.SetSpacing(6)

	title := qt.NewQLabel3(elideText(b.message.PollName, 120))
	title.SetObjectName(*qt.NewQAnyStringView3("pollTitle"))
	title.SetWordWrap(true)
	layout.AddWidget(title.QWidget)

	total := 0
	for _, voters := range b.message.PollVotes {
		total += len(voters)
	}
	multiple := b.message.PollSelectable == 0 || b.message.PollSelectable > 1

	for index, option := range b.message.PollOptions {
		count := len(b.message.PollVotes[index])
		label := elideText(option, 34)
		if count > 0 {
			label = fmt.Sprintf("%s  ·  %d", label, count)
		}
		btn := qt.NewQPushButton3(label)
		btn.SetObjectName(*qt.NewQAnyStringView3("pollOption"))
		btn.SetFixedHeight(34)
		btn.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
		btn.SetToolTip("Votar nesta opção")
		optionName := option
		btn.OnClicked(func() {
			if s.selectMode {
				s.beginDragSelection(b, !s.selected[b.message.ID], 0, 0)
				s.finishDragSelection()
				return
			}
			s.votePoll(b, optionName)
		})
		layout.AddWidget(btn.QWidget)
	}

	hint := fmt.Sprintf("%d votos", total)
	if total == 1 {
		hint = "1 voto"
	}
	if multiple {
		hint += " · múltipla escolha"
	}
	footer := qt.NewQLabel3(hint)
	footer.SetObjectName(*qt.NewQAnyStringView3("pollMeta"))
	layout.AddWidget(footer.QWidget)

	frame.SetSizePolicy2(qt.QSizePolicy__Preferred, qt.QSizePolicy__Maximum)
	frame.SetLayout(layout.QLayout)
	return frame
}

func (s *Screen) votePoll(b *bubble, option string) {
	if b == nil || s.chat.JID == "" || !s.connected {
		return
	}
	chatJID := s.chat.JID
	messageID := b.message.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := s.mgr.VotePoll(ctx, chatJID, messageID, option); err != nil {
			mainthread.Start(func() {
				if s.chat.JID == chatJID {
					s.setNotice("Falha ao votar: " + err.Error())
				}
			})
			return
		}
		mainthread.Start(func() {
			if s.chat.JID == chatJID {
				s.setNotice("Voto registrado")
			}
		})
	}()
}

func (s *Screen) buildLinkCard(b *bubble) *qt.QFrame {
	url := b.message.LinkURL
	if url == "" {
		return nil
	}

	frame := qt.NewQFrame2()
	frame.SetObjectName(*qt.NewQAnyStringView3("linkCard"))
	frame.SetAttribute(qt.WA_StyledBackground)
	frame.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	frame.SetToolTip(url)
	s.bindBubbleClickWidget(frame, b, func() {
		qt.QDesktopServices_OpenUrl(qt.QUrl_FromUserInput(url))
	})

	title := strings.TrimSpace(b.message.LinkTitle)
	desc := strings.TrimSpace(b.message.LinkDesc)
	hasText := title != "" || desc != ""
	hasImage := b.message.LinkThumb != ""

	domain := url
	if parsed, err := neturl.Parse(url); err == nil && parsed.Host != "" {
		domain = strings.TrimPrefix(parsed.Host, "www.")
	}

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(0, 0, 0, 0)
	layout.SetSpacing(0)

	if hasImage && hasText {
		// Imagem preenchida uma única vez em applyWidth() na largura exata do cartão.
		image := qt.NewQLabel3("")
		image.SetAlignment(qt.AlignCenter)
		image.SetAttribute(qt.WA_TransparentForMouseEvents)
		image.SetStyleSheet("background:transparent;border:none;")
		b.linkImage = image
		layout.AddWidget(image.QWidget)
	}

	if hasImage && !hasText {
		row := qt.NewQWidget2()
		row.SetAttribute(qt.WA_TransparentForMouseEvents)
		rowLayout := qt.NewQHBoxLayout2()
		rowLayout.SetContentsMargins(8, 8, 10, 8)
		rowLayout.SetSpacing(8)

		image := qt.NewQLabel3("")
		image.SetAlignment(qt.AlignCenter)
		image.SetAttribute(qt.WA_TransparentForMouseEvents)
		image.SetFixedSize2(52, 52)
		image.SetStyleSheet("background:transparent;border:none;")
		if pixmap := coverPixmap(b.message.LinkThumb, 52, 52); pixmap != nil {
			image.SetPixmap(pixmap)
		}
		rowLayout.AddWidget(image.QWidget)

		site := qt.NewQLabel3(domain)
		site.SetObjectName(*qt.NewQAnyStringView3("linkHost"))
		site.SetAttribute(qt.WA_TransparentForMouseEvents)
		rowLayout.AddWidget2(site.QWidget, 1)

		row.SetLayout(rowLayout.QLayout)
		layout.AddWidget(row)
		frame.SetLayout(layout.QLayout)
		return frame
	}

	body := qt.NewQWidget2()
	body.SetAttribute(qt.WA_TransparentForMouseEvents)
	bodyLayout := qt.NewQVBoxLayout2()
	bodyLayout.SetContentsMargins(10, 8, 10, 9)
	bodyLayout.SetSpacing(3)

	if title != "" {
		titleLabel := qt.NewQLabel3(elideText(title, 90))
		titleLabel.SetObjectName(*qt.NewQAnyStringView3("linkTitle"))
		titleLabel.SetWordWrap(true)
		titleLabel.SetAttribute(qt.WA_TransparentForMouseEvents)
		bodyLayout.AddWidget(titleLabel.QWidget)
	}

	if desc != "" {
		descLabel := qt.NewQLabel3(elideText(desc, 150))
		descLabel.SetObjectName(*qt.NewQAnyStringView3("linkDesc"))
		descLabel.SetWordWrap(true)
		descLabel.SetAttribute(qt.WA_TransparentForMouseEvents)
		bodyLayout.AddWidget(descLabel.QWidget)
	}

	siteLabel := qt.NewQLabel3(domain)
	siteLabel.SetObjectName(*qt.NewQAnyStringView3("linkHost"))
	siteLabel.SetAttribute(qt.WA_TransparentForMouseEvents)
	bodyLayout.AddWidget(siteLabel.QWidget)

	body.SetLayout(bodyLayout.QLayout)
	layout.AddWidget(body)

	frame.SetLayout(layout.QLayout)
	return frame
}

type quoteWidget struct {
	frame *qt.QFrame
	text  *qt.QLabel
	raw   string
}

func quoteBlock(s *Screen, b *bubble, onJump func()) *quoteWidget {
	m := b.message
	frame := qt.NewQFrame2()
	frame.SetObjectName(*qt.NewQAnyStringView3("quoteBlock"))
	frame.SetAttribute(qt.WA_StyledBackground)
	frame.SetCursor(qt.NewQCursor2(qt.PointingHandCursor))
	frame.SetToolTip("Ir para a mensagem original")
	s.bindBubbleClickWidget(frame, b, onJump)
	frame.SetMaximumWidth(490)

	sender := strings.TrimSpace(m.QuotedSender)
	if sender == "" {
		if m.QuotedFromMe {
			sender = "Você"
		} else {
			sender = "Mensagem citada"
		}
	}
	if runes := []rune(sender); len(runes) > 26 {
		sender = string(runes[:26]) + "…"
	}
	text := store.PlainText(m.QuotedText)
	if strings.TrimSpace(text) == "" {
		switch m.QuotedKind {
		case "text":
			text = "Mensagem apagada"
		case "image":
			text = "[imagem]"
		case "video":
			text = "[vídeo]"
		case "voice":
			text = "[mensagem de voz]"
		case "audio":
			text = "[áudio]"
		case "document":
			text = "[documento]"
		case "sticker":
			text = "[figurinha]"
		case "poll":
			text = "[enquete]"
		case "location":
			text = "[localização]"
		case "contact":
			text = "[contato]"
		default:
			text = "[mídia]"
		}
	}
	text = strings.ReplaceAll(text, "\n", " ")
	if runes := []rune(text); len(runes) > 110 {
		text = string(runes[:110]) + "…"
	}

	senderLabel := qt.NewQLabel3(sender)
	senderLabel.SetObjectName(*qt.NewQAnyStringView3("quoteSender"))
	senderLabel.SetWordWrap(false)
	senderLabel.SetAttribute(qt.WA_TransparentForMouseEvents)

	textLabel := qt.NewQLabel3(text)
	textLabel.SetObjectName(*qt.NewQAnyStringView3("bubbleMeta"))
	textLabel.SetWordWrap(false)
	textLabel.SetMaximumWidth(320)
	textLabel.SetAttribute(qt.WA_TransparentForMouseEvents)

	layout := qt.NewQVBoxLayout2()
	layout.SetContentsMargins(10, 5, 10, 5)
	layout.SetSpacing(2)
	layout.AddWidget(senderLabel.QWidget)
	layout.AddWidget(textLabel.QWidget)
	frame.SetLayout(layout.QLayout)
	return &quoteWidget{frame: frame, text: textLabel, raw: text}
}

var mentionTokenPattern = regexp.MustCompile(`@(\d{5,})`)

func (s *Screen) mentionPairsFromText(text string) []MentionPair {
	if s.mgr == nil || !strings.Contains(text, "@") {
		return nil
	}
	matches := mentionTokenPattern.FindAllStringSubmatch(text, 12)
	if len(matches) == 0 {
		return nil
	}
	pairs := make([]MentionPair, 0, len(matches))
	seen := map[string]bool{}
	for _, match := range matches {
		part := match[1]
		if seen[part] {
			continue
		}
		seen[part] = true
		name := sanitizeMentionName(cleanSenderName(s.mgr.NameForUserPart(part)))
		for _, candidate := range s.mgr.MentionCandidates(part) {
			if candidate == "" || seen["u:"+candidate] {
				continue
			}
			seen["u:"+candidate] = true
			display := name
			if display == "" {
				display = "~" + part
			}
			pairs = append(pairs, MentionPair{User: candidate, Name: display})
		}
	}
	return pairs
}

func sanitizeMentionName(name string) string {
	name = strings.TrimSpace(name)
	return strings.TrimSpace(strings.TrimPrefix(name, "@"))
}

func (s *Screen) mentionPairs(jids []string) []MentionPair {
	if s.mgr == nil || len(jids) == 0 {
		return nil
	}
	pairs := make([]MentionPair, 0, len(jids))
	seen := map[string]bool{}
	for _, jid := range jids {
		name := sanitizeMentionName(cleanSenderName(s.mgr.SenderDisplayName(jid)))
		candidates := s.mgr.MentionCandidates(jid)
		if name == "" && len(candidates) > 0 {
			name = "~" + candidates[0]
		}
		for _, candidate := range candidates {
			if candidate == "" || seen[candidate] {
				continue
			}
			seen[candidate] = true
			pairs = append(pairs, MentionPair{User: candidate, Name: name})
		}
	}
	return pairs
}

func reactionSummary(reactions []store.Reaction) string {
	if len(reactions) == 0 {
		return ""
	}
	counts := map[string]int{}
	var order []string
	for _, r := range reactions {
		if r.Emoji == "" {
			continue
		}
		if counts[r.Emoji] == 0 {
			order = append(order, r.Emoji)
		}
		counts[r.Emoji]++
	}
	var parts []string
	for _, emoji := range order {
		if counts[emoji] > 1 {
			parts = append(parts, fmt.Sprintf("%s %d", emoji, counts[emoji]))
		} else {
			parts = append(parts, emoji)
		}
	}
	return strings.Join(parts, "  ")
}

func cleanSenderName(name string) string {
	if store.MeaningfulName(name) {
		return strings.TrimSpace(name)
	}
	return ""
}

func bubbleSender(m store.Message) string {
	if name := cleanSenderName(m.SenderName); name != "" {
		return name
	}
	if m.SenderJID == "" {
		return ""
	}
	user := jidUser(m.SenderJID)
	if user == "" {
		return ""
	}
	return "~" + user
}

func avatarColor(t theme.Theme, seed string) string {
	return theme.AvatarColor(t, seed)
}

func elideText(text string, max int) string {
	runes := []rune(strings.TrimSpace(text))
	if max <= 1 {
		return ""
	}
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max-1]) + "…"
}

func jidUser(jid string) string {
	if i := strings.IndexByte(jid, '@'); i > 0 {
		return jid[:i]
	}
	return jid
}

func metaText(m store.Message) string {
	base := time.UnixMilli(m.Timestamp).Format("15:04")
	if m.Starred {
		base = "★ " + base
	}
	if m.EditedAt > 0 {
		base += " · editada"
	}
	if m.Status == "sending" {
		base += " · enviando…"
	}
	return base
}

func tickState(status string) (bool, bool) {
	switch status {
	case "delivered":
		return true, false
	case "read", "played":
		return true, true
	case "sent":
		return false, false
	default:
		return false, false
	}
}

type tickMarks struct {
	widget  *qt.QWidget
	doubled bool
	read    bool
}

func newTickMarks(doubled, read bool) *tickMarks {
	widget := qt.NewQWidget2()
	widget.SetFixedSize2(20, 12)
	widget.SetAttribute(qt.WA_TransparentForMouseEvents)
	ticks := &tickMarks{widget: widget, doubled: doubled, read: read}
	widget.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		ticks.paint()
	})
	return ticks
}

func (t *tickMarks) paint() {
	tm := theme.Current()
	hex := tm.MetaOut
	if t.read {
		// Sobre o gradiente saturado da bolha enviada, ciano claro mantém
		// contraste alto tanto em temas escuros quanto claros.
		hex = "#9ae6ff"
	}

	color := qt.NewQColor6(hex)
	pen := qt.NewQPen3(color)
	pen.SetWidthF(1.5)
	pen.SetCapStyle(qt.RoundCap)
	pen.SetJoinStyle(qt.RoundJoin)

	painter := qt.NewQPainter2(t.widget.QPaintDevice)
	defer func() {
		painter.End()
		painter.Delete()
		pen.Delete()
		color.Delete()
	}()
	painter.SetRenderHint2(qt.QPainter__Antialiasing, true)
	painter.SetPenWithPen(pen)

	drawCheck := func(offsetX int) {
		painter.DrawLine2(offsetX+1, 6, offsetX+4, 10)
		painter.DrawLine2(offsetX+4, 10, offsetX+10, 2)
	}
	if t.doubled {
		drawCheck(0)
		drawCheck(7)
	} else {
		drawCheck(2)
	}
}

func (t *tickMarks) set(doubled, read bool) {
	if t == nil {
		return
	}
	if t.doubled == doubled && t.read == read {
		return
	}
	t.doubled = doubled
	t.read = read
	t.widget.Update()
}

func (t *tickMarks) widgetOrNil() *qt.QWidget {
	if t == nil {
		return nil
	}
	return t.widget
}

func lastSeenText(ms int64) string {
	t := time.UnixMilli(ms)
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return fmt.Sprintf("visto por último hoje às %s", t.Format("15:04"))
	}
	return fmt.Sprintf("visto por último em %s às %s", t.Format("02/01"), t.Format("15:04"))
}

func bubbleWidth(content string) int {
	longest := 0
	for _, line := range strings.Split(content, "\n") {
		if n := len([]rune(line)); n > longest {
			longest = n
		}
	}
	width := longest*8 + 26
	if width < 96 {
		return 96
	}
	if width > 500 {
		return 500
	}
	return width
}

func clearLayout(layout *qt.QLayout) {
	for layout.Count() > 0 {
		item := layout.TakeAt(0)
		if item == nil {
			continue
		}
		if widget := item.Widget(); widget != nil {
			widget.DeleteLater()
		}
	}
}
