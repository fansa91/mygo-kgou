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

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(icon *ui.SVG, size float32, color style.Color, label string) ui.Element {
	b := roundButton(size, color, label)
	b.Children(func() { ui.Icon(icon).Size(size, size) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(playing bool, size float32, color style.Color) ui.Element {
	b := roundButton(size, color, "播放/暂停")
	b.Children(func() { playPause(b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := b.AnimateTo("playing", to, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box().Size(size, size).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			// TODO(mygo 1.0): .Opacity(min(icon.shown, 1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
			ui.Icon(icon.svg).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Opacity(min(icon.shown, 1))).Size(size, size).Scale(s, s)
		}
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(size float32, color style.Color, label string) ui.Element {
	b := ui.ButtonBase().Size(size+16, size+16).Style(style.Align(style.Center), style.Justify(style.Center), style.Radius(999), style.TextColor(color)).Label(label)
	bg := style.Transparent
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		bg = style.RGBA(128, 128, 128, 0.14)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := style.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		pose.Scale = 0.88
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	return b
}

// pillButton is a rounded button with an icon and a label.
// vipTag marks a row as carrying a subscription — a song sold by it, or the
// account that holds one. It is small and outlined, so it sits beside a name
// without pushing it aside.
func vipTag(ink style.Color, label string) ui.Element {
	// TODO(mygo 1.0): .Border(ink.Alpha(0.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	b := ui.ButtonBase().Style(style.Height(36), style.Padding(0, padX, 0, padX), style.Gap(gap), style.Radius(999), style.Align(style.Center), style.TextColor(fg))
	fill := bg
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		fill = bg.Mix(style.RGB(255, 255, 255), 0.12)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := style.Transform{}
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	if b.Pressed() {
		pose.Scale = 0.96
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if icon != nil {
			size := float32(14)
			if compact {
				size = 13
			}
			ui.Icon(icon).Size(size, size)
		}
		ui.Text(label).Style(style.FontSize(font), style.FontWeight(600), style.SingleLine(true))
	})
	return b
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(url string, px int, size, radius float32) ui.Element {
	p := a.pal
	box := ui.Box().Size(size, size).Style(style.Radius(radius), style.Align(style.Center), style.Justify(style.Center))
	art := a.art.get(netease.Sized(url, px), false)
	bmp := bitmap(art)
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Background(p.hover)
	}
	box.Children(func() {
		if coverMissing(url, art) {
			coverNote(p.faint, 34)
		}
		artImage(bmp, radius, in)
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

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return el.Jump("art", 0)
	}
	return el.AnimateTo("art", 1, artFade)
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(bmp).Fit(ui.Cover).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	if in < 1 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		img.Style(ui.LiveOpacity(in))
	}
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
// on a capsule that slides to the next as it changes. It reports whether
// the user chose another.
func segmented(selected *int, labels ...string) bool {
	c := ui.Current()
	t := c.Theme()
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		// TODO(mygo 1.0): c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height
		w, _ := c.MeasureText(0, ui.Span{Text: l, Style: style.FontSize(13)})
		width = max(width, w+26)
	}
	track, capsule, divider := style.RGBA(0, 0, 0, 0.06), style.RGB(255, 255, 255), style.RGBA(0, 0, 0, 0.13)
	if t.Dark {
		track, capsule, divider = style.RGBA(255, 255, 255, 0.08), style.RGBA(255, 255, 255, 0.24), style.RGBA(255, 255, 255, 0.13)
	}
	before := *selected
	parts := ui.SegmentedBase(selected)
	at := parts.Track.AnimateTo("at", float32(*selected), ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(labels)
	dark := t.Dark
	parts.Track.Height(height).Padding(inset).Radius(radius).Background(track).Draw(func(p *ui.Painter, r ui.Rect) {
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - at; d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			p.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, divider, 0)
		}
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			p.Shadow(pill, radius-1, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.2))
			p.Shadow(pill, radius-1, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.06))
		}
		p.Fill(pill, capsule, radius-1)
	}).Children(func() {
		for i, l := range labels {
			// TODO(mygo 1.0): .Segment() takes no index in 1.0: the first call makes segment 0, the next segment 1, so call it in their order (it was i)
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Center is an attribute now: put s.Center(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			seg := parts.Segment().Width(width).Height(height - 2*inset).Center().Radius(radius - 1)
			if seg.Pressed() && i != *selected {
				seg.Background(divider)
			}
			seg.Children(func() {
				ui.Text(l).Style(style.FontSize(13), style.TextColor(style.Palette.Text), style.SingleLine(true))
			})
		}
	})
	return *selected != before
}

// segmentedPhone is the same choice as segmented, drawn as separate pills
// with a finger-sized target: the small AppKit segments are hard to hit on
// a phone, where a tap has to land in one of them.
func (a *app) segmentedPhone(selected *int, labels ...string) bool {
	p := a.pal
	before := *selected
	ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
		for i, label := range labels {
			b := ui.ButtonBase().Key("segment-"+label).Style(style.Height(40), style.Padding(0, 12, 0, 12), style.Radius(999), style.Align(style.Center)).FocusRing(false).Label(label)
			bg, fg := p.hover, p.text
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if i == *selected {
				bg, fg = p.accent, p.onAccent
			} else if b.Hovered() {
				bg = p.press
			}
			// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			b.Background(bg).TextColor(fg)
			b.Children(func() {
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
			})
			// TODO(mygo 1.0): this handler changes *selected, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				*selected = i
			})
		}
	})
	return *selected != before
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
func (a *app) segmentedTabs(selected *int, labels []string, group string) bool {
	p := a.pal
	n := len(labels)
	if n == 0 {
		return false
	}
	*selected = max(0, min(*selected, n-1))
	before := *selected
	// The track sits a step under the page, the capsule on it: p.hover alone
	// is too near the page's own colour to read as a control.
	track, capsule := p.press, p.bg
	parts := ui.SegmentedBase(selected)
	// The capsule follows the choice as a spring, so a switch reads as one
	// movement rather than as two states.
	at := parts.Track.AnimateTo("at", float32(*selected), ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	parts.Track.Height(34).Padding(3).Radius(9).Background(track).
		Margin(0, 0, 16, 0).Label(group).Draw(func(pn *ui.Painter, r ui.Rect) {
		w := r.W / float32(n)
		pill := ui.Rect{X: r.X + 3 + at*w, Y: r.Y + 3, W: w - 6, H: r.H - 6}
		pn.Shadow(pill, 7, 0, 0.5, 1, 0, style.RGBA(0, 0, 0, 0.18))
		pn.Fill(pill, capsule, 7)
	}).Children(func() {
		for i, label := range labels {
			// TODO(mygo 1.0): .Segment() takes no index in 1.0: the first call makes segment 0, the next segment 1, so call it in their order (it was i)
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Center is an attribute now: put s.Center(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			seg := parts.Segment().Grow(1).Height(28).Center().Radius(7)
			if seg.Pressed() && i != *selected {
				seg.Background(p.press.Over(track))
			}
			seg.Children(func() {
				color := p.muted
				if i == *selected {
					color = p.text
				}
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(color), style.SingleLine(true))
			})
		}
	})
	return *selected != before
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
	c := ui.Current()
	foot := ui.Row().Key("foot").Style(style.Height(56), style.Gap(12), style.Align(style.Center), style.Justify(style.Center))
	foot.Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case pg.loading:
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("正在加载…").Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
		case pg.err != "":
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(pg.err).Style(style.FontSize(12.5), style.TextColor(a.pal.muted))
			ui.Button("重试").Key("retry").OnClick(func() {
				next()
			})
		}
	})
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	_, h := c.Size()
	if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}

// dialogWidth is how wide a dialog's panel is: what it asks for, or what a
// phone's screen leaves with a margin either side. The desktop's panels are
// all narrower than its smallest window, so this only changes a phone.
func dialogWidth(want float32) float32 {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w, _ := c.Size()
	return min(want, w-32)
}
