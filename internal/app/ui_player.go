package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

// scrubState is a progress bar's own: the value dragged, while it is, and
// the levels of the music its smoke follows.
type scrubState struct {
	v float64
	// held is set while the pointer pressed on the bar is down, wherever
	// it has gone since: Pressed is false off the bar, which is thin.
	held   bool
	active bool // dragged since the last frame, to seek once let go
	level  barState
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func (a *app) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color) ui.Element {
	pl := a.pl
	dur := pl.Duration().Seconds()
	if !st.active && !st.held {
		st.v = pl.Position().Seconds()
	}
	// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep st.v in a *ui.Signal and pass it
	s := ui.SliderBase(&st.v, 0, max(dur, 1)).Style(style.Height(height), style.Cursor(style.CursorPointer)).FocusRing(false).Label("播放进度")
	// The press and its release come to the bar wherever the pointer is,
	// and go on to the slider, which follows the pointer.
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	s.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			st.held = ev.Button == 0
		case ui.InputPointerUp:
			st.held = false
		}
		return false
	})
	pressed := st.held
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	switch {
	case pressed:
		st.active = true
	case st.active:
		// Let go: there, but not right at the end, which would end the
		// song as it begins to play.
		st.active = false
		hapticSelection()
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	case s.Changed():
		pl.Seek(secs(min(st.v, max(0, dur-1))))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hot := s.Hovered() || pressed
	thick := float32(4)
	if hot {
		thick = 6
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	thick = s.AnimateTo("thick", thick, ui.Snappy)
	knob := float32(0)
	if hot {
		knob = 1
	}
	knob = s.AnimateTo("knob", knob, ui.Snappy)
	// The smoke settles away as the music pauses, and while dragging.
	smoking := float32(0)
	if smoke.A > 0 && a.settings.Smoke && pl.Playing() && !pl.Loading() && !st.active {
		smoking = 1
	}
	smoking = s.AnimateTo("smoke", smoking, ui.Animation{Duration: 600 * time.Millisecond})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := st.v
		if !st.active {
			at = pl.Position().Seconds()
		}
		frac := float32(0)
		if dur > 0 {
			frac = float32(min(1, max(0, at/dur)))
		}
		y := r.Y + (r.H-thick)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: thick}, track, thick/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(thick, head-r.X), H: thick}
		if smoking > 0.01 {
			// A streak of light, brightest at the head.
			p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
				From: fill.Mix(smoke, smoking).Alpha(0.3), To: fill.Mix(smoke, 0.8*smoking)}, thick/2)
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			bass := st.level.group(0, 6)
			drawSmoke(p, head, cy, p.Now(), bass, smoke, smoking)
			// The glow of the head, swelling with the bass, and its core.
			glow := 9 + 8*bass
			p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smoking))
			core := thick * (1 + 0.25*bass)
			p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smoking), core/2)
		} else {
			p.Fill(played, fill, thick/2)
		}
		if knob > 0.01 {
			k := 12 * knob
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case smoking > 0.01 && (pl.Playing() || smoking < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.RepaintAfter(time.Second / 30)
		case pl.Playing() && !st.active && dur > 0:
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := dur / float64(r.W*p.Scale())
			p.RepaintAfter(max(16*time.Millisecond, secs(perPixel)))
		}
	})
	return s
}

// Smoke from the playhead: wisps shed one after another, each drifting
// back along the bar and rising, growing and fading over its life. Where a
// wisp is follows from the time alone, so nothing is kept between frames.
const (
	smokeLife  = 1.4 // seconds
	smokeWisps = 36  // alive at once, at most
)

// drawSmoke draws the smoke of a playhead at (x, y) at now, thicker as
// loud (0 to 1) is higher, at opacity shown.
func drawSmoke(p *ui.Painter, x, y float32, now time.Time, loud float32, color style.Color, shown float32) {
	t := float64(now.UnixMilli()) / 1000
	interval := smokeLife / smokeWisps
	first := math.Floor(t / interval)
	for j := range smokeWisps {
		k := first - float64(j)
		age := float32(t - k*interval)
		if age < 0 || age > smokeLife {
			continue
		}
		// A wisp of its own: how fast it drifts and rises, how it curls,
		// how large it grows. Quiet music sheds fewer of them.
		r := func(o float64) float32 { return lineRandom(k, o) }
		if r(5) > 0.6+0.4*loud {
			continue
		}
		f := age / smokeLife
		wx := x - age*(12+22*r(1))
		wy := y - age*(12+18*r(2)) + float32(math.Sin(float64(age)*(2.5+2*float64(r(3)))+float64(r(4))*2*math.Pi))*6*f
		size := 3 + f*(12+10*r(4))
		alpha := 0.5 * float32(math.Pow(float64(1-f), 1.4)) * shown * (0.75 + 0.5*loud)
		p.Shadow(ui.Rect{X: wx, Y: wy}, 0, 0, 0, size, size*0.45, color.Alpha(alpha))
	}
}

// tickTimes redraws the view as the next second of the track begins, for
// the times shown.
func (a *app) tickTimes() {
	c := ui.Current()
	if a.pl.Playing() && a.pl.Ready() {
		pos := a.pl.Position()
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(time.Second - pos%time.Second + 10*time.Millisecond)
	}
}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. The wheel over the speaker turns it up and down
// without opening it.
func (a *app) volumeButton(color style.Color) {
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	b := iconButton(volumeIcon(a.volume), 16, color, "音量")
	// TODO(mygo 1.0): this handler changes a.volumeOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		a.volumeOpen = !a.volumeOpen
	})
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	b.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	pop := popoverColors(a.pal.dark)
	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.volumeOpen in a *ui.Signal and pass it
	ui.PopoverBase(b, &a.volumeOpen, func(panel ui.Element) {
		const arrow = 7
		panel.AttachTo(b, style.AnchorTop, style.AnchorBottom).Style(style.Margin(0, 0, arrow+3, 0)).Style(style.Width(52)).Style(style.Padding(11, 0, 12, 0)).
			Radius(12).Style(style.Background(pop.fill)).Border(0.5, pop.edge).Shadow(0, 8, 24, -4, style.RGBA(0, 0, 0, 0.2)).
			AlignItems(style.Center).Style(style.Gap(8)).Label("音量")
		panel.Draw(func(p *ui.Painter, r ui.Rect) {
			// The arrow pointing at the speaker, its sides edged as the
			// panel is, over the panel's border.
			cx, foot := r.X+r.W/2, r.Y+r.H
			tip := (&ui.Path{}).MoveTo(cx-arrow-1, foot-0.75).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot-0.75).Close()
			p.FillPath(tip, pop.fill)
			edge := (&ui.Path{}).MoveTo(cx-arrow-1, foot).LineTo(cx-1.2, foot+arrow-1.2).
				QuadTo(cx, foot+arrow, cx+1.2, foot+arrow-1.2).LineTo(cx+arrow+1, foot)
			p.StrokePath(edge, 0.5, pop.edge)
		})
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d%%", int(a.volume*100+0.5)).Style(style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(a.pal.muted))
		a.nativeVolumeSlider(pop)
	}).Key("volume-popover")

}

// popover holds the colors of a popover as AppKit draws them.
type popover struct {
	fill, edge, track, knob style.Color
}

func popoverColors(dark bool) popover {
	if dark {
		return popover{fill: style.Hex("#2b2b2e"), edge: style.RGBA(255, 255, 255, 0.14), track: style.RGBA(255, 255, 255, 0.16), knob: style.Hex("#ececec")}
	}
	return popover{fill: style.Hex("#f6f6f6"), edge: style.RGBA(0, 0, 0, 0.12), track: style.RGBA(0, 0, 0, 0.12), knob: style.Hex("#ffffff")}
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider(pop popover) {
	const knob, track = 20, 4
	// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep a.volume in a *ui.Signal and pass it
	s := ui.SliderBase(&a.volume, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).Key("volume").Style(style.Width(knob+8), style.Height(124)).Style(style.Padding(knob/2, 0, knob/2, 0)).
		AutoFocus().FocusRing(false).Label("音量")
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	if s.Changed() {
		a.pl.SetVolume(a.volume)
	}
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	s.HandleInput(func(ev ui.InputEvent) bool { return a.scrollVolume(ev) })
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	pressed := s.Pressed()
	v := float32(a.volume)
	accent := a.pal.accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed {
			fill = fill.Mix(style.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, style.RGBA(0, 0, 0, 0.08), 0.5, knob/2)
	})
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(ev ui.InputEvent) bool {
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if ev.Kind != ui.InputScroll {
		return false
	}
	a.volume = min(1, max(0, a.volume-float64(ev.DY)/400))
	a.pl.SetVolume(a.volume)
	return true
}

// volumeIcon is the speaker for volume v: silent, or with one or two waves.
func volumeIcon(v float64) *ui.SVG {
	switch {
	case v == 0:
		return iconMute
	case v < 0.4:
		return iconVolumeLow
	default:
		return iconVolume
	}
}

// muteButton is the speaker, which mutes and unmutes.
func (a *app) muteButton(color style.Color) {
	icon := iconVolume
	if a.volume == 0 {
		icon = iconMute
	}
	// TODO(mygo 1.0): this handler changes a.mutedFrom, a.volume, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
	iconButton(icon, 16, color, "静音").OnClick(func() {
		if a.volume > 0 {
			a.mutedFrom, a.volume = a.volume, 0
		} else {
			a.volume = max(a.mutedFrom, 0.5)
		}
		a.pl.SetVolume(a.volume)
	})
}

// volumeSlider is a slim slider with the speaker before it, which mutes.
func (a *app) volumeSlider(color, track style.Color, width float32) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		a.muteButton(color)
		// TODO(mygo 1.0): ui.SliderBase takes a signal in 1.0, not a pointer: keep a.volume in a *ui.Signal and pass it
		s := ui.SliderBase(&a.volume, 0, 1).Key("volume").Style(style.Width(width), style.Height(16)).FocusRing(false).Label("音量")
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if s.Changed() {
			a.pl.SetVolume(a.volume)
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		hot := s.Hovered() || s.Pressed()
		thick := float32(4)
		if hot {
			thick = 5
		}
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		v := float32(a.volume)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}, color, thick/2)
		})
	})
}

// transport is the row of controls: shuffle, previous, play, next, repeat.
func (a *app) transport(color, dim, on style.Color, size float32) {
	pl := a.pl
	ui.Row().Style(style.Gap(size*0.5), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		shuffle := dim
		if pl.Shuffle() {
			shuffle = on
		}
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconShuffle, size*0.62, shuffle, "随机播放").OnClick(func() {
			pl.ToggleShuffle()
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconPrev, size*0.85, color, "上一首").OnClick(func() {
			hapticImpact()
			pl.Prev()
		})
		// TODO(mygo 1.0): playButton no longer takes a context: give the key to the element it makes with .Key
		playButton(a.playing, size*1.25, color).OnClick(func() {
			hapticImpact()
			pl.TogglePlay()
		})
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(iconNext, size*0.85, color, "下一首").OnClick(func() {
			hapticImpact()
			pl.Next()
		})
		repeat, ricon := dim, iconRepeat
		switch pl.Repeat() {
		case player.RepeatAll:
			repeat = on
		case player.RepeatOne:
			repeat, ricon = on, iconRepeat1
		}
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		iconButton(ricon, size*0.62, repeat, "循环").OnClick(func() {
			pl.CycleRepeat()
		})
	})
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.
func (a *app) playerBar() {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes()
	if a.picked.id != 0 && (tr == nil || tr.ID != a.picked.id || pl.Playing()) {
		// Played, or gone: it says what it is again.
		a.picked = pickedUp{}
	}
	// Over the foot of the page: while content is under it, its edge frosts
	// it, with a hairline along the top.
	edge := ui.Box().Key("bottom-edge").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight)).
		Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	edge.Style(ui.LiveOpacity(edgeShown(edge, a.underBottom)))
	// The controls keep the middle, between sides that share what is left:
	// narrower, the middle gives up to 140 DIPs, and what plays keeps room
	// for its cover, some of its title and its heart.
	const controls = 3*32 + 2*4 // lyrics, queue and the speaker
	ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight), style.Padding(0, 20, 0, 20), style.Gap(20), style.Align(style.Center)).Children(func() {
		// What plays.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(150)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if tr == nil {
				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(48), style.Height(48)).Style(style.Radius(8), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconNote).Style(style.Width(18), style.Height(18)).Style(style.TextColor(p.faint))
					})
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("未在播放").Style(style.FontSize(13), style.TextColor(p.muted))
				})
				return
			}
			info := ui.ButtonBase().Key("info").Style(style.Gap(12), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).FocusRing(false).Label("打开正在播放")
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := info.Hovered()
			info.Children(func() {
				ui.Box().Style(style.Width(48), style.Height(48)).Style(style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					a.cover(tr.Album.PicURL, 120, 48, 8).Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.cardShade}))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if hovered {
						ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
							// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
							ui.Icon(iconDown).Style(style.Width(18), style.Height(18)).Rotate(180)
						})
					}
				})
				ui.Column().Style(style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.SingleLine(true))
					// What it is waiting on shows in place of the artists.
					var sub string
					color := p.muted
					switch {
					case a.picked.id == tr.ID:
						sub = a.picked.heard
					case pl.Loading():
						sub = "正在缓冲…"
					case pl.Err() != "":
						sub, color = pl.Err(), p.accent
					}
					if sub == "" {
						a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12), style.SingleLine(true))
					} else {
						// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sub).Style(style.FontSize(12), style.TextColor(color), style.SingleLine(true))
					}
				})
			})
			// TODO(mygo 1.0): this handler changes a.nowPlaying, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			info.OnClick(func() {
				a.nowPlaying = true
			})
			// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
			a.likeButton(tr, 16, p.muted).Style(style.Margin(0, 0, 0, 4), style.NoShrink(true))
		})

		// Controls over the progress.
		ui.Column().Style(style.Width(440), style.Shrink(1), style.MinWidth(300), style.Gap(0), style.Align(style.Stretch)).Children(func() {
			a.transport(p.text, p.muted, p.accent, 18)
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(-4, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Position())).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34), style.TextAlign(style.End))
				// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
				a.scrubber(&a.barScrub, p.press, p.text.Alpha(0.75), 14, p.accent).Style(style.Grow(1))
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Duration())).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34))
			})
		})

		// Lyrics and volume.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(controls), style.Justify(style.End), style.Align(style.Center), style.Gap(4)).Children(func() {
			lyr := p.muted
			if a.nowPlaying {
				lyr = p.accent
			}
			label := "歌词"
			if tr != nil && tr.ProgramID != 0 {
				label = "节目简介"
			}
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if iconButton(iconLyrics, 16, lyr, label).Clicked() && tr != nil {
				a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
			}
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if iconButton(iconQueue, 16, p.muted, "播放队列").Clicked() && tr != nil {
				a.nowPlaying, a.npPane = true, paneQueue
			}
			a.volumeButton(p.text.Alpha(0.75))
		})
	})
}
