package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark      bool
	bg        style.Color // the content's background
	sidebar   style.Color // under the sidebar where no material shows
	text      style.Color
	muted     style.Color
	faint     style.Color
	hairline  style.Color
	hover     style.Color
	press     style.Color
	accent    style.Color
	onAccent  style.Color
	cardShade style.Color
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:      true,
			bg:        style.Hex("#141416"),
			sidebar:   style.Hex("#1c1c1f"),
			text:      style.Hex("#f5f5f7"),
			muted:     style.RGBA(235, 235, 245, 0.56),
			faint:     style.RGBA(235, 235, 245, 0.3),
			hairline:  style.RGBA(255, 255, 255, 0.07),
			hover:     style.RGBA(255, 255, 255, 0.06),
			press:     style.RGBA(255, 255, 255, 0.1),
			accent:    style.Oklch(0.66, 0.2, 22),
			onAccent:  style.Hex("#ffffff"),
			cardShade: style.RGBA(0, 0, 0, 0.45),
		}
	}
	return palette{
		bg:        style.Hex("#ffffff"),
		sidebar:   style.Hex("#f4f4f6"),
		text:      style.Hex("#1d1d1f"),
		muted:     style.RGBA(60, 60, 67, 0.62),
		faint:     style.RGBA(60, 60, 67, 0.32),
		hairline:  style.RGBA(0, 0, 0, 0.07),
		hover:     style.RGBA(0, 0, 0, 0.04),
		press:     style.RGBA(0, 0, 0, 0.08),
		accent:    style.Oklch(0.6, 0.21, 24),
		onAccent:  style.Hex("#ffffff"),
		cardShade: style.RGBA(0, 0, 0, 0.16),
	}
}

// appThemes returns the app's light and the dark one: mygo's own, with the
// accent its controls, focus rings, selections and scrollbars draw with, so
// that the parts the app does not paint match the parts it does.
func appThemes() (light, dark *ui.Theme) {
	light, dark = ui.LightTheme(), ui.DarkTheme()
	for _, t := range []*ui.Theme{light, dark} {
		p := paletteFor(t)
		t.Accent, t.AccentText = p.accent, p.onAccent
		t.Selection = p.accent.Alpha(0.3)
	}
	return light, dark
}

// followAppearance has the window follow the system's light and dark with the
// app's pair, which is made once and shared by its windows. A view of 1.0 is
// built once: a window held to one theme (SetTheme) would keep it when the
// desktop turns, or when the app's own appearance setting does.
func (a *app) followAppearance() {
	if a.themes[0] == nil {
		a.themes[0], a.themes[1] = appThemes()
	}
	// The same pair each time, which the window is already showing after the
	// first: the rest are no-ops, and the settings window gets them too.
	ui.Current().SetThemes(a.themes[0], a.themes[1])
}

// refreshPalette picks the colors of the appearance showing now, and returns
// them. The views that follow the appearance (viewKey) call it as they are
// made again, which is what turns the page from the light one to the dark.
func (a *app) refreshPalette() palette {
	a.pal = paletteFor(ui.Current().Theme())
	return a.pal
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Style(style.Width(size), style.Height(size)) })
	return b
}

// hoveredBy tracks the pointer's hover of el in a signal. A look that only
// changes what paints follows the pointer with the style's Hover and needs
// none; a card that shows something as it is hovered needs a value to read.
func hoveredBy(el ui.Element) *ui.Signal[bool] {
	h := ui.NewSignal(false)
	el.OnHover(h.Set)
	return h
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other as playing changes.
func playButton(playing *ui.Signal[bool], size float32, color style.Color) ui.Element {
	b := roundButton(size, color, "播放/暂停")
	b.Children(func() { playPause(b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(b ui.Element, playing *ui.Signal[bool], size float32) {
	v := ui.AnimateTo(func() float32 {
		if playing.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Style(style.Width(size), style.Height(size)).Children(func() {
		// Both icons stay: the one going fades and shrinks away as the
		// other comes in, so neither blinks out between frames.
		for _, icon := range []struct {
			svg   *ui.SVG
			shown func() float32
		}{{iconPlay, func() float32 { return 1 - v.Get() }}, {iconPause, func() float32 { return v.Get() }}} {
			shown := icon.shown
			ui.Icon(icon.svg).Style(
				style.Position(style.Absolute), style.Top(0), style.Left(0),
				style.Width(size), style.Height(size),
				style.Opacity(func() float32 { return min(max(shown(), 0), 1) }),
				style.Scale(func() float32 { return 0.4 + 0.6*max(shown(), 0) }),
			)
		}
	})
}

// roundButton is the button of iconButton, without its icon. Its slop
// takes the pointer past the circle, so a small transport key is easy to
// hit; a neighbour in the row still wins in its own box.
func roundButton(size float32, color style.Color, label string) ui.Element {
	// The hover and the press are styles of those states, so the button
	// itself keeps nothing between frames.
	return ui.ButtonBase().Style(
		style.Width(size+16), style.Height(size+16),
		style.Align(style.Center), style.Justify(style.Center),
		style.Radius(999), style.TextColor(color),
		style.Background(style.Transparent),
		style.Hover(style.Background(style.RGBA(128, 128, 128, 0.14))),
		style.Pressed(style.Scale(0.88)),
		style.HitSlop(4),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	).Label(label)
}

// pillButton is a rounded button with an icon and a label.
// vipTag marks a row as carrying a subscription — a song sold by it, or the
// account that holds one. It is small and outlined, so it sits beside a name
// without pushing it aside.
func vipTag(ink style.Color, label string) ui.Element {
	return ui.Text(label).Style(style.FontSize(9), style.FontWeight(800), style.TextColor(ink), style.Padding(0, 5), style.Radius(3), style.BorderWidth(1), style.BorderColor(ink.Alpha(0.6)), style.SingleLine(true))
}

func pillButton(icon *ui.SVG, label string, bg, fg style.Color) ui.Element {
	return pillButtonSized(icon, label, bg, fg, false)
}

// pillButtonSized is pillButton with a compact form for the rows of buttons
// a narrow screen has to fit: three full-size pills run off a phone.
func pillButtonSized(icon *ui.SVG, label string, bg, fg style.Color, compact bool) ui.Element {
	padX, gap, font := float32(18), float32(8), float32(14)
	if compact {
		padX, gap, font = 10, 6, 13
	}
	b := ui.ButtonBase().Style(
		style.Height(36), style.Padding(0, padX, 0, padX), style.Gap(gap),
		style.Radius(999), style.Align(style.Center), style.TextColor(fg),
		style.Background(bg),
		// Under the pointer the fill lifts a little.
		style.Hover(style.Background(bg.Mix(style.RGB(255, 255, 255), 0.12))),
		style.Pressed(style.Scale(0.96)),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
	b.Children(func() {
		// icon is a parameter, so which icons show is settled as the view
		// is made.
		if icon != nil {
			size := float32(14)
			if compact {
				size = 13
			}
			ui.Icon(icon).Style(style.Width(size), style.Height(size))
		}
		ui.Text(label).Style(style.FontSize(font), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	p := a.pal
	key := netease.Sized(url, px)
	// Ask for it here: the load starts now, and what builds again as it
	// lands binds to the cache's rev.
	a.art.get(key, false)
	box := ui.Box().Style(
		style.Width(size), style.Height(size),
		style.Radius(radius), style.Align(style.Center), style.Justify(style.Center),
		// The placeholder's tint stays under a cover still on its way.
		style.Background(func() style.Color {
			a.art.rev.Get()
			if art := a.art.get(key, false); art == nil || art.bmp == nil {
				return p.hover
			}
			return style.Transparent
		}),
	)
	box.Children(func() {
		ui.Show(func() bool {
			a.art.rev.Get()
			return coverMissing(url, a.art.get(key, false))
		}, func() { coverNote(p.faint, 34) })
		ui.Show(func() bool {
			a.art.rev.Get()
			art := a.art.get(key, false)
			return art != nil && art.bmp != nil
		}, func() { artImage(bitmap(a.art.get(key, false)), radius, 1) })
	})
	return box
}

// coverMissing reports whether url has no cover to show at all: none given,
// or one that did not load. A cover still on its way is not missing: it
// shows the plain tint until it comes, rather than a note that blinks away.
func coverMissing(url string, art *artwork) bool {
	return url == "" || (art != nil && art.failed)
}

// coverNote is the note that stands on a cover nobody gave one for, a share
// of the box across: a card's and a row's thumbnail take the same note at
// their own sizes.
func coverNote(color style.Color, share float32) {
	ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Icon(iconNote).Style(style.Width(style.Percent(share)), style.Height(style.Percent(share)), style.TextColor(color))
	})
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn returns how far bmp has faded in: it comes in over the placeholder
// with its own Enter, so a cover that is there shows at once, and one that
// lands later is built then.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return 0
	}
	return 1
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	attrs := []style.Attr{
		style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
		style.Radius(radius),
		// It fades in over the placeholder rather than blinking into it.
		style.Enter(style.Opacity(0)),
		ui.Animate(&ui.Transition{Opacity: true, Animation: artFade}),
	}
	if in < 1 {
		attrs = append(attrs, style.Opacity(in))
	}
	ui.Image(bmp).Fit(ui.Cover).Style(attrs...)
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// plays formats a play count as people in China read it.
func plays(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}

// greeting returns what to say at this hour.
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color style.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, divided by hairlines, the one chosen raised
// on a capsule that slides to the next as it changes. onChange runs when
// the user chooses another.
func (a *app) segmented(selected *int, onChange func(), labels ...string) {
	c := ui.Current()
	t := c.Theme()
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		w := ui.ShapeText(l, style.FontSize(13), 0).Width
		width = max(width, w+26)
	}
	track, capsule, divider := style.RGBA(0, 0, 0, 0.06), style.RGB(255, 255, 255), style.RGBA(0, 0, 0, 0.13)
	if t.Dark {
		track, capsule, divider = style.RGBA(255, 255, 255, 0.08), style.RGBA(255, 255, 255, 0.24), style.RGBA(255, 255, 255, 0.13)
	}
	sel := ui.NewSignal(clampIndex(*selected, len(labels)))
	// Watch runs once as it is made, with the value it starts on: the page
	// is told only when the listener changes it.
	first := true
	ui.Watch(func() int { return sel.Get() }, func(v, _ int) {
		if first {
			first = false
			return
		}
		*selected = v
		if onChange != nil {
			onChange()
		}
		a.touch()
	})
	at := ui.AnimateTo(func() float32 { return float32(sel.Get()) }, ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(labels)
	dark := t.Dark
	parts := ui.SegmentedBase(sel)
	parts.Group.Style(style.Height(height), style.Padding(inset), style.Radius(radius), style.Background(track)).Draw(func(p *ui.Painter, r ui.Rect) {
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - at.Get(); d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + at.Get()*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			p.Shadow(pill, radius-1, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.2))
			p.Shadow(pill, radius-1, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.06))
		}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for _, l := range labels {
			parts.Segment().Style(
				style.Width(width), style.Height(height-2*inset),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(radius-1),
				style.Pressed(style.Background(divider)),
			).Children(func() {
				ui.Text(l).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
		}
	})
}

// clampIndex keeps a chosen index inside the labels it chooses among.
func clampIndex(i, n int) int {
	if n == 0 {
		return 0
	}
	return max(0, min(i, n-1))
}

// segmentedPhone is the same choice as segmented, drawn as separate pills
// with a finger-sized target: the small AppKit segments are hard to hit on
// a phone, where a tap has to land in one of them.
func (a *app) segmentedPhone(selected *int, onChange func(), labels ...string) {
	p := a.pal
	sel := ui.NewSignal(clampIndex(*selected, len(labels)))
	// Watch runs once as it is made, with the value it starts on: the page
	// is told only when the listener changes it.
	first := true
	ui.Watch(func() int { return sel.Get() }, func(v, _ int) {
		if first {
			first = false
			return
		}
		*selected = v
		if onChange != nil {
			onChange()
		}
	})
	ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
		for i, label := range labels {
			i := i
			on := func() bool { return sel.Get() == i }
			b := ui.ButtonBase().Style(
				style.Height(40), style.Padding(0, 12, 0, 12), style.Radius(999), style.Align(style.Center),
				style.Background(func() style.Color {
					if on() {
						return p.accent
					}
					return p.hover
				}),
				style.TextColor(func() style.Color {
					if on() {
						return p.onAccent
					}
					return p.text
				}),
				// A state's attributes are constants: the chosen chip keeps
				// its accent as the pointer passes over it.
				style.Hover(style.Background(p.press)),
			).FocusRing(false).Label(label)
			b.Children(func() {
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
			})
			b.OnClick(func() { sel.Set(i) })
		}
	})
}

// segmentedTabs is the choice between the views of one page, as mygo's
// Segmented draws it, but a phone's size: the segments share the width, and
// the capsule under the chosen one slides to the next as it changes. It is
// SegmentedBase — mygo's segmented control with its radio group, its focus
// group and its arrow keys — with the look the app gives it here, rather
// than ui.Segmented's 24pt AppKit track, which a finger cannot hit. group
// names the choice for assistive technology. It leaves 16 points under it
// for what follows.
//
//	changed := a.segmentedTabs(c, &a.mineTab, []string{"创建 12", "收藏 34"}, "我的歌单")
func (a *app) segmentedTabs(selected *int, labels []string, group string, onChange func()) {
	p := a.pal
	n := len(labels)
	if n == 0 {
		return
	}
	// The track sits a step under the page, the capsule on it: p.hover alone
	// is too near the page's own colour to read as a control.
	track, capsule := p.press, p.bg
	sel := ui.NewSignal(clampIndex(*selected, n))
	// Watch runs once as it is made, with the value it starts on: the page is
	// told, and built again, only when the listener changes it.
	first := true
	ui.Watch(func() int { return sel.Get() }, func(v, _ int) {
		if first {
			first = false
			return
		}
		*selected = v
		if onChange != nil {
			onChange()
		}
		a.touch()
	})
	parts := ui.SegmentedBase(sel)
	// The capsule follows the choice as a spring, so a switch reads as one
	// movement rather than as two states.
	at := ui.AnimateTo(func() float32 { return float32(sel.Get()) }, ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	parts.Group.Style(
		style.Height(34), style.Padding(3), style.Radius(9), style.Background(track),
		style.Margin(0, 0, 16, 0),
	).Label(group).Draw(func(pn *ui.Painter, r ui.Rect) {
		w := r.W / float32(n)
		pill := ui.Rect{X: r.X + 3 + at.Get()*w, Y: r.Y + 3, W: w - 6, H: r.H - 6}
		pn.Shadow(pill, 7, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.18))
		pn.Fill(pill, capsule, 7)
	}).Children(func() {
		for i, label := range labels {
			i := i
			parts.Segment().Style(
				style.Grow(1), style.Height(28),
				style.Align(style.Center), style.Justify(style.Center),
				style.Radius(7),
				style.Pressed(style.Background(p.press.Over(track))),
			).Children(func() {
				ui.Text(label).Style(
					style.FontSize(13), style.FontWeight(600), style.SingleLine(true),
					style.TextColor(func() style.Color {
						if sel.Get() == i {
							return p.text
						}
						return p.muted
					}),
				)
			})
		}
	})
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(pg *paged, next func()) {
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		ui.Show(func() bool { return pg.loading }, func() {
			ui.Text("正在加载…").Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
		})
		ui.Show(func() bool { return !pg.loading && pg.err != "" }, func() {
			ui.Text(pg.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			ui.Button("重试").Key("retry").OnClick(func() { next() })
		})
	})
	// The foot asks for the next page as it nears the window, rather than
	// the page measuring where it landed.
	near := foot.InView(ui.InViewOptions{Margin: style.Edges{Top: 800, Right: 0, Bottom: 800, Left: 0}})
	ui.Watch(func() bool { return near.Get() }, func(in, _ bool) {
		if in && pg.more && !pg.loading && pg.err == "" {
			next()
		}
	})
}

// dialogWidth is how wide a dialog's panel is: what it asks for, or what a
// phone's screen leaves with a margin either side. The desktop's panels are
// all narrower than its smallest window, so this only changes a phone.
func dialogWidth(want float32) float32 {
	c := ui.Current()
	w := c.Size().Get().Width
	return min(want, w-32)
}
