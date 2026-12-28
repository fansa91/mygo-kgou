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
	// v is what a drag writes, where the slider keeps it; away from a drag
	// the bar shows the track's position instead, which moves on its own.
	v *ui.Signal[float64]
	// drag is set while the pointer pressed on the bar is down, wherever it
	// has gone since: a press may leave the bar, which is thin.
	drag  *ui.Signal[bool]
	level barState
	// woke is whether the bar's watch has run its first time: it runs as
	// the bar is made, at the value the bar was made with, and a seek to
	// that would take a track already playing back to its start.
	woke bool
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

// scrubber shows how far the track is, and seeks where it is dragged or
// clicked: the bar thickens under the pointer, and its knob shows. With a
// smoke color, the bar is a comet while music plays: what has played is a
// streak brightening to the playhead, which glows and trails smoke that
// rises and fades, thicker as the music is louder.
func (a *app) scrubber(st *scrubState, track, fill style.Color, height float32, smoke style.Color) ui.Element {
	pl := a.pl
	if st.v == nil {
		st.v, st.drag = ui.NewSignal(float64(0)), ui.NewSignal(false)
	}
	dur := func() float64 { return max(pl.Duration().Seconds(), 1) }
	s := ui.SliderBase(st.v, 0, dur).Style(style.Height(height), style.Cursor(style.CursorPointer), style.HitSlop(10, 4)).FocusRing(false).Label("播放进度")
	// There, but not right at the end, which would end the song as it
	// begins to play.
	seek := func(v float64) { pl.Seek(secs(min(v, max(0, dur()-1)))) }
	// The press and its release come to the bar wherever the pointer is,
	// and go on to the slider, which follows the pointer: the track seeks
	// where a drag is let go, and as the keys move the value, which come
	// with no press.
	s.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			st.drag.Set(ev.Button == 0)
		case ui.PointerRelease, ui.PointerCancel:
			if st.drag.Peek() {
				st.drag.Set(false)
				hapticSelection()
				seek(st.v.Peek())
			}
		}
	})
	st.woke = false
	ui.Watch(st.v.Get, func(v, _ float64) {
		if !st.woke {
			st.woke = true
			return
		}
		if !st.drag.Peek() {
			seek(v)
		}
	})
	hovered := hoveredBy(s)
	hot := func() bool { return hovered.Get() || st.drag.Peek() }
	thick := ui.AnimateTo(func() float32 {
		if hot() {
			return 6
		}
		return 4
	}, ui.Snappy)
	knob := ui.AnimateTo(func() float32 {
		if hot() {
			return 1
		}
		return 0
	}, ui.Snappy)
	// The smoke settles away as the music pauses, and while dragging.
	smoking := ui.AnimateTo(func() float32 {
		if smoke.A > 0 && a.settings.Smoke && a.playing.Get() && !pl.Loading() && !st.drag.Peek() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 600 * time.Millisecond})
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		at := st.v.Peek()
		if !st.drag.Peek() {
			at = pl.Position().Seconds()
		}
		d := dur()
		frac := float32(min(1, max(0, at/d)))
		bar, dot, smokeShown := thick.Peek(), knob.Peek(), smoking.Peek()
		y := r.Y + (r.H-bar)/2
		head, cy := r.X+r.W*frac, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: bar}, track, bar/2)
		// What has downloaded, a shade lighter.
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * float32(got), H: bar}, track, bar/2)
		}
		played := ui.Rect{X: r.X, Y: y, W: max(bar, head-r.X), H: bar}
		if smokeShown > 0.01 {
			// A streak of light, brightest at the head.
			p.FillGradient(played, ui.LinearGradient{Angle: 90, Oklab: true,
				From: fill.Mix(smoke, smokeShown).Alpha(0.3), To: fill.Mix(smoke, 0.8*smokeShown)}, bar/2)
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			bass := st.level.group(0, 6)
			drawSmoke(p, head, cy, p.Now(), bass, smoke, smokeShown)
			// The glow of the head, swelling with the bass, and its core.
			glow := 9 + 8*bass
			p.Shadow(ui.Rect{X: head, Y: cy}, 0, 0, 0, glow, 2.5+2.5*bass, smoke.Alpha(0.95*smokeShown))
			core := bar * (1 + 0.25*bass)
			p.Fill(ui.Rect{X: head - core/2, Y: cy - core/2, W: core, H: core}, white.Mix(smoke, 0.15).Alpha(smokeShown), core/2)
		} else {
			p.Fill(played, fill, bar/2)
		}
		if dot > 0.01 {
			k := 12 * dot
			p.Shadow(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, k/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.3))
			p.Fill(ui.Rect{X: head - k/2, Y: r.Y + (r.H-k)/2, W: k, H: k}, fill, k/2)
		}
		switch {
		case smokeShown > 0.01 && (pl.Playing() || smokeShown < 1):
			// The smoke drifts slowly, under a point a frame at 30 frames
			// a second, which show it smooth for a quarter of what a 120 Hz
			// display would draw.
			p.RepaintAfter(time.Second / 30)
		case pl.Playing() && !st.drag.Peek():
			// Again when the fill has moved a pixel of the screen, which
			// takes a good part of a second, rather than every frame.
			perPixel := d / float64(r.W*p.Scale())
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

// timeLabel is a time of the track that follows the clock. The 1.0 view is
// built once, so clock(pl.Position()) written straight into a text would be
// the position at build time, for good. A label made here reads a.tick too,
// which the clock advances as each second begins, so mygo paints it again
// then with the position it reads now. The position is read on every paint,
// not captured when the label is made, so a seek between seconds shows too.
func (a *app) timeLabel(at func() time.Duration) func() string {
	return func() string {
		a.tick.Get()
		return clock(at())
	}
}

// negativeTimeLabel is the time left, with the minus that tells it from the
// elapsed time beside it. While the track loads it says so instead, and a
// resume of playback repaints it as the clock moves on.
func (a *app) negativeTimeLabel(at func() time.Duration) func() string {
	return func() string {
		a.tick.Get()
		if a.pl.Loading() {
			return "正在缓冲…"
		}
		return "-" + clock(at())
	}
}

// timeAndDurationLabel is "elapsed / total" on one line, following the
// clock for the same reason as timeLabel.
func (a *app) timeAndDurationLabel(at func() time.Duration, total func() time.Duration) func() string {
	return func() string {
		a.tick.Get()
		return clock(at()) + " / " + clock(total())
	}
}

// tickTimes keeps the clock advancing while a song plays, once at each
// second of the track: the labels that read a.tick are painted again as it
// changes. It is a chain of one-shot Afters, not a frame loop — a still
// second costs nothing — and one kept waiting at a pause. Each change of
// playing, or a view built again, starts a fresh chain with a new number;
// a chain that finds its number stale stops, so none piles up.
func (a *app) tickTimes() {
	c := ui.Current()
	// step takes its generation as a value: each After captures the chain
	// it belongs to. If a resume rewrote a shared `chain` variable instead,
	// an old After still waiting would see the new number and fire as well,
	// leaving two chains advancing the clock together after a quick
	// pause/resume. Passing the number keeps each chain checking its own.
	var step func(chain int)
	step = func(chain int) {
		if chain != a.tickChain || a.pl == nil || !a.pl.Playing() {
			return
		}
		pos := a.pl.Position()
		c.After(time.Second-pos%time.Second+10*time.Millisecond, func() {
			if chain != a.tickChain || !a.pl.Playing() {
				return
			}
			a.tick.Set(a.tick.Peek() + 1)
			step(chain)
		})
	}
	// The watch runs as it is made, so a song already playing starts its
	// clock at once. Each resume retires any chain a quick pause left waiting
	// and starts one fresh; a pause lets the outstanding After lapse on its
	// own, since it stops when it finds the song no longer playing.
	ui.Watch(a.playing.Get, func(on, _ bool) {
		if !on {
			return
		}
		a.tickChain++
		step(a.tickChain)
	})
}

// volumeButton is the speaker, which opens the volume in a popover above
// it, as an AppKit popover: a native slider standing up, the volume in
// percent over it. The wheel over the speaker turns it up and down
// without opening it.
func (a *app) volumeButton(color style.Color) {
	const arrow = 7
	b := roundButton(16, color, "音量")
	b.Children(func() {
		// The speaker's waves come and go with the volume.
		ui.Dynamic(func() {
			ui.Icon(volumeIcon(a.volume.Get())).Style(style.Width(16), style.Height(16))
		})
	})
	b.OnClick(func() {
		a.volumeOpen.Set(!a.volumeOpen.Peek())
	})
	b.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(b, a.volumeOpen, func(panel ui.Element) {
		panel.Style(style.Width(52), style.Padding(11, 0, 12, 0), style.Radius(12),
			style.Margin(0, 0, arrow+3, 0), style.Background(pop.fill), style.Gap(8),
			style.BorderWidth(0.5), style.BorderColor(pop.edge),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: -4, Color: style.RGBA(0, 0, 0, 0.2)}),
			style.Align(style.Center)).Label("音量")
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
		pct := ui.NewMemo(func() int { return int(a.volume.Get()*100 + 0.5) })
		ui.Textf("%d%%", pct).Style(style.FontSize(11), style.FontWeight(500), style.FontFeatures("tnum"), style.TextColor(a.pal.muted))
		a.nativeVolumeSlider(pop)
	}, ui.Placement{Side: ui.SideTop, Align: style.Center})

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

// setVolume sets the volume, and tells the player: the sliders and the
// speaker show the signal, so it is set once here, wherever the volume
// comes from.
func (a *app) setVolume(v float64) {
	a.volume.Set(v)
	a.pl.SetVolume(v)
}

// pointerHolder follows whether the pointer is pressing el, a signal that
// stays true while the press goes on, wherever the pointer has gone.
func pointerHolder(el ui.Element) *ui.Signal[bool] {
	held := ui.NewSignal(false)
	el.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			held.Set(ev.Button == 0)
		case ui.PointerRelease, ui.PointerCancel:
			held.Set(false)
		}
	})
	return held
}

// nativeVolumeSlider is a vertical slider as AppKit draws one: a thin
// track, filled with the accent from the foot to a round knob.
func (a *app) nativeVolumeSlider(pop popover) {
	const knob, track = 20, 4
	s := ui.SliderBase(a.volume, 0, 1, ui.SliderOptions{Orientation: ui.Vertical, Step: 0.01}).Key("volume").Style(style.Width(knob+8), style.Height(124), style.Padding(knob/2, 0, knob/2, 0)).
		AutoFocus().FocusRing(false).Label("音量")
	s.OnScroll(func(ev ui.ScrollEvent) bool { return a.scrollVolume(ev) })
	pressed := pointerHolder(s)
	accent := a.pal.accent
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		v := float32(a.volume.Peek())
		top, foot := r.Y+knob/2, r.Y+r.H-knob/2
		x := r.X + (r.W-track)/2
		y := foot - (foot-top)*v
		p.Fill(ui.Rect{X: x, Y: top - track/2, W: track, H: foot - top + track}, pop.track, track/2)
		p.Fill(ui.Rect{X: x, Y: y, W: track, H: foot - y + track/2}, accent, track/2)
		k := ui.Rect{X: r.X + (r.W-knob)/2, Y: y - knob/2, W: knob, H: knob}
		p.Shadow(k, knob/2, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.3))
		p.Shadow(k, knob/2, 0, 1, 4, 0, style.RGBA(0, 0, 0, 0.12))
		fill := pop.knob
		if pressed.Peek() {
			fill = fill.Mix(style.RGB(0, 0, 0), 0.06)
		}
		p.Fill(k, fill, knob/2)
		p.Border(k, style.RGBA(0, 0, 0, 0.08), 0.5, knob/2)
	})
	// The knob follows the volume, and darkens under the pointer.
	ui.Effect(func() {
		a.volume.Get()
		pressed.Get()
		s.Repaint()
	})
	ui.Watch(a.volume.Get, func(v, _ float64) { a.pl.SetVolume(v) })
}

// scrollVolume turns the volume up as the wheel or the fingers scroll up.
func (a *app) scrollVolume(ev ui.ScrollEvent) bool {
	a.setVolume(min(1, max(0, a.volume.Peek()-float64(ev.DY)/400)))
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
	b := roundButton(16, color, "静音")
	b.Children(func() {
		ui.Dynamic(func() {
			icon := iconVolume
			if a.volume.Get() == 0 {
				icon = iconMute
			}
			ui.Icon(icon).Style(style.Width(16), style.Height(16))
		})
	})
	b.OnClick(func() {
		if v := a.volume.Peek(); v > 0 {
			a.mutedFrom = v
			a.setVolume(0)
		} else {
			a.setVolume(max(a.mutedFrom, 0.5))
		}
	})
}

// volumeSlider is a slim slider with the speaker before it, which mutes.
func (a *app) volumeSlider(color, track style.Color, width float32) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		a.muteButton(color)
		s := ui.SliderBase(a.volume, 0, 1).Key("volume").Style(style.Width(width), style.Height(16), style.HitSlop(6)).FocusRing(false).Label("音量")
		hovered, pressed := hoveredBy(s), pointerHolder(s)
		thick := ui.AnimateTo(func() float32 {
			if hovered.Get() || pressed.Get() {
				return 5
			}
			return 4
		}, ui.Snappy)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			bar := thick.Peek()
			y := r.Y + (r.H-bar)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: bar}, track, bar/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(bar, r.W*float32(a.volume.Peek())), H: bar}, color, bar/2)
		})
		ui.Effect(func() {
			a.volume.Get()
			thick.Get()
			s.Repaint()
		})
		ui.Watch(a.volume.Get, func(v, _ float64) { a.pl.SetVolume(v) })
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
		iconButton(iconShuffle, size*0.62, shuffle, "随机播放").OnClick(func() {
			pl.ToggleShuffle()
		})
		iconButton(iconPrev, size*0.85, color, "上一首").OnClick(func() {
			hapticImpact()
			pl.Prev()
		})
		playButton(a.playing, size*1.25, color).OnClick(func() {
			hapticImpact()
			pl.TogglePlay()
		})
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
		iconButton(ricon, size*0.62, repeat, "循环").OnClick(func() {
			pl.CycleRepeat()
		})
	})
}

// playerBar runs along the foot of the content: what plays, its controls
// and its progress, and the volume.
//
// What it says comes after the window is built — the first song once one is
// picked, the next as the one before ends — and the page it floats over says
// nothing of it. So it follows the window's own signal: the view runs once,
// and a bar built with the window would keep the song it opened with.
func (a *app) playerBar() {
	ui.DynamicOn(func() shellKey { return a.shellKey() }, func(shellKey) {
		a.playerBarOf()
	})
}

func (a *app) playerBarOf() {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	if a.picked.id != 0 && (tr == nil || tr.ID != a.picked.id || pl.Playing()) {
		// Played, or gone: it says what it is again.
		a.picked = pickedUp{}
	}
	// Over the foot of the page: while content is under it, its edge frosts
	// it, with a hairline along the top.
	edge := ui.Box().Key("bottom-edge").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight)).
		Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
	edge.Style(ui.LiveOpacity(edgeShown(a.edgeBottom)))
	edge.Draw(func(*ui.Painter, ui.Rect) { a.markEdges() })
	// The controls keep the middle, between sides that share what is left:
	// narrower, the middle gives up to 140 DIPs, and what plays keeps room
	// for its cover, some of its title and its heart.
	const controls = 3*32 + 2*4 // lyrics, queue and the speaker
	ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight), style.Padding(0, 20, 0, 20), style.Gap(20), style.Align(style.Center)).Children(func() {
		// What plays.
		ui.Row().Style(style.Grow(1), style.Basis(0), style.MinWidth(150)).Children(func() {
			if tr == nil {
				ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(48), style.Height(48)).Style(style.Radius(8), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(iconNote).Style(style.Width(18), style.Height(18)).Style(style.TextColor(p.faint))
					})
					ui.Text("未在播放").Style(style.FontSize(13), style.TextColor(p.muted))
				})
				return
			}
			info := ui.ButtonBase().Key("info").Style(style.Gap(12), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).FocusRing(false).Label("打开正在播放")
			hovered := hoveredBy(info)
			info.Children(func() {
				ui.Box().Style(style.Width(48), style.Height(48)).Style(style.NoShrink(true)).Children(func() {
					a.cover(tr.Album.PicURL, 120, 48, 8).Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: p.cardShade}))
					// The pointer over the bar shows the way into Now Playing.
					ui.Show(hovered, func() {
						ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
							ui.Icon(iconDown).Style(style.Width(18), style.Height(18), style.Rotate(180))
						})
					})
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
						ui.Text(sub).Style(style.FontSize(12), style.TextColor(color), style.SingleLine(true))
					}
				})
			})
			info.OnClick(func() {
				a.setNowPlaying(true)
			})
			a.likeButton(tr, 16, p.muted).Style(style.Margin(0, 0, 0, 4), style.NoShrink(true))
		})

		// Controls over the progress.
		ui.Column().Style(style.Width(440), style.Shrink(1), style.MinWidth(300), style.Gap(0), style.Align(style.Stretch)).Children(func() {
			a.transport(p.text, p.muted, p.accent, 18)
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Margin(-4, 0, 0, 0)).Children(func() {
				ui.Text(a.timeLabel(pl.Position)).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34), style.TextAlign(style.End))
				a.scrubber(&a.barScrub, p.press, p.text.Alpha(0.75), 14, p.accent).Style(style.Grow(1))
				ui.Text(a.timeLabel(pl.Duration)).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(34))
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
			if tr != nil {
				iconButton(iconLyrics, 16, lyr, label).OnClick(func() {
					a.setPane(a.lyricsPaneChosen())
					a.setNowPlaying(true)
				})
				iconButton(iconQueue, 16, p.muted, "播放队列").OnClick(func() {
					a.setPane(paneQueue)
					a.setNowPlaying(true)
				})
			} else {
				iconButton(iconLyrics, 16, lyr, label)
				iconButton(iconQueue, 16, p.muted, "播放队列")
			}
			a.volumeButton(p.text.Alpha(0.75))
		})
	})
}
