package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// dailyArt is the cover of the day's songs: their first cover, blurred,
// with the date set large over it.
func (a *app) dailyArt(now time.Time, size float32) {
	var art *artwork
	if len(a.daily) > 0 {
		art = a.art.get(netease.Sized(a.daily[0].Album.PicURL, 600), true)
	}
	radius := size * 0.07
	// TODO(mygo 1.0): .Shadow(a.pal.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(radius), style.Background(style.Hex("#3a3a40")), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: a.pal.cardShade}))
	in := artIn(box, backdrop(art))
	box.Children(func() {
		artImage(backdrop(art), radius, in)
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius), ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: style.RGBA(0, 0, 0, 0), At: 0.35},
			{Color: style.RGBA(0, 0, 0, 0.4), At: 1},
		}}))
		ui.Column().Style(style.Position(style.Absolute), style.Left(size*0.09), style.Bottom(size*0.08), style.TextColor(white)).Children(func() {
			ui.Textf("%d", now.Day()).Style(style.FontSize(size*0.44), style.FontWeight(300), style.LetterSpacing(-size*0.02), style.FontFeatures("tnum"), style.LineHeight(1))
			ui.Textf("%d月 · %s", now.Month(), weekday(now)).Style(style.FontSize(max(11, size*0.075)), style.FontWeight(600), style.TextColor(white.Alpha(0.85)))
		})
	})
}

// dailyCard leads the home page: the day's songs, in the colors of their
// first cover, the day's date set huge and faint behind them. The first
// cover is a sleeve with its record peeking out, the next two behind it;
// on wide pages the first picks are listed between. Under the pointer the
// covers fan and the record slides out, turning; while the day's songs
// play it turns on, and grooves ripple out from it across the card.
func (a *app) dailyCard(now time.Time) {
	c := ui.Current()
	songs := a.daily
	if len(songs) == 0 {
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	w, _ := size.Width, _
	inner := w - 2*pagePad
	if !a.phone {
		inner -= sidebarWidth
	}
	still := c.Preferences().ReduceMotion
	art := a.art.get(netease.Sized(songs[0].Album.PicURL, 600), true)
	card := ui.ButtonBase().Key("daily").Style(style.Height(dailyHeight), style.Radius(dailyRadius), style.TextColor(white)).FocusRing(false).Label("每日推荐")
	hovered := hoveredBy(card)
	ours, playing := a.dailyPlaying()

	// The cover's colors, eased in as it loads: they follow the cover, so
	// they change as it lands rather than only as the page is made.
	key := netease.Sized(songs[0].Album.PicURL, 600)
	colors := func() (deep, rich, glow style.Color) {
		a.art.rev.Get()
		return dailyColors(a.art.get(key, false))
	}
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	deepA := ui.AnimateColorTo(func() style.Color { d, _, _ := colors(); return d }, fade)
	richA := ui.AnimateColorTo(func() style.Color { _, r, _ := colors(); return r }, fade)
	glowA := ui.AnimateColorTo(func() style.Color { _, _, g := colors(); return g }, fade)
	card.Style(style.Background(deepA.Get))
	// The card rises a little under the pointer, its shade deepening.
	lift := ui.AnimateTo(func() float32 { return b2f(hovered.Get()) }, ui.Snappy)
	card.Style(style.Shadow(func() style.BoxShadow {
		l := lift.Get()
		return style.BoxShadow{X: 0, Y: 14 + 8*l, Blur: 34 + 12*l, Spread: -14, Color: a.pal.cardShade}
	}))
	// A sheen sweeps across once as the pointer comes in.
	sweep := ui.NewAnimated(0, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	ui.Watch(hovered.Get, func(on, was bool) {
		if on && !still {
			sweep.Animate(1, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
			return
		}
		sweep.Jump(0)
	})

	// The record: tucked in, out a little under the pointer, out while it
	// plays.
	out := ui.Spring(func() float32 {
		switch {
		case ours:
			return 1
		case hovered.Get():
			return 0.6
		}
		return 0
	}, ui.SpringOptions{Duration: 700 * time.Millisecond, Bounce: 0.25})
	turn := func() float64 {
		switch {
		case still:
			return 0
		case playing && a.phone:
			// A phone draws the card again for the grooves as the record
			// turns, and drawing it again is the whole page: the card, its
			// colours, the blurred cover and its shadows, sixty times a
			// second. On a phone the record holds still, and the button says
			// it plays.
			return 0
		case playing:
			return 1
		case hovered.Get():
			return 0.12
		}
		return 0
	}
	showStack, showPicks, showDay := inner >= 620, inner >= 1040, inner >= 900
	backdrop := backdrop(art)
	// Where the record turns: it slides out with out.
	cx := func() float32 {
		if showStack {
			return inner - dailyPadX - stackWidth + sleeveLeft + sleeveSize/2 + recordOut(out.Peek())
		}
		return inner - dailyPadX - 120
	}

	card.Children(func() {
		// The card is painted in layers, because most of it holds still
		// while the record turns: the cover's colours, the blurred cover in
		// them and the light over it are drawn once and kept, and only the
		// grooves traveling out from the record are drawn again as it
		// turns. Redrawn as one, the card cost the whole page a frame: a
		// gradient, a blurred cover and two wide blurs, sixty times a
		// second, on a phone as well.
		ground := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true)
		ground.Draw(func(p *ui.Painter, r ui.Rect) {
			drawDailyBackdrop(p, r, backdrop, deepA.Peek(), richA.Peek(), glowA.Peek(), r.X+cx(), sweep.Peek())
			// The day, set huge and faint after the words, cut off by the
			// foot, where the covers leave it room.
			if showDay {
				day := ui.Span{Text: fmt.Sprint(now.Day()), Style: style.Of(style.FontSize(240), style.FontWeight(800), style.LetterSpacing(-12), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.055)))}
				p.Clip(r, dailyRadius, func() { p.RichText(r.X+dailyPadX+300, r.Y+r.H*0.22, 0, day) })
			}
		})
		// Painted again as the colours ease in, the sheen passes, and the
		// record slides out from under the sleeve.
		ui.Effect(func() {
			deepA.Get()
			richA.Get()
			glowA.Get()
			sweep.Get()
			out.Get()
			ground.Repaint()
		})
		grooves := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true)
		grooves.Draw(func(p *ui.Painter, r ui.Rect) {
			spin := &a.dailySpin
			if spin.step(p.Now(), turn()) {
				p.AnimationFrameRate(dailyRate)
			}
			drawDailyGrooves(p, r, r.X+cx(), float32(spin.angle))
		})
		ui.Effect(func() {
			hovered.Get()
			out.Get()
			grooves.Repaint()
		})
		ui.Row().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Padding(0, dailyPadX), style.Gap(28), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Textf("%d月%d日 %s · %s", now.Month(), now.Day(), weekday(now), a.dailyNote()).Style(style.FontSize(12), style.FontWeight(600), style.LetterSpacing(0.3), style.TextColor(white.Alpha(0.66)), style.MaxLines(1))
				ui.Text("每日推荐").Style(style.FontSize(32), style.FontWeight(800), style.LetterSpacing(-0.8), style.LineHeight(1.15))
				ui.Text(dailyArtists(songs)).Style(style.FontSize(13), style.TextColor(white.Alpha(0.8)), style.MaxLines(1))
				ui.Row().Style(style.Gap(10), style.Margin(12, 0, 0, 0)).Children(func() {
					a.dailyPlayButton(songs, ours, playing)
					if a.profile == nil {
						pillButton(iconUser, "登录", white.Alpha(0.16), white).OnClick(func() {
							a.openLogin()
						})
					}
				})
			})
			if showPicks {
				a.dailyPicks(songs, ours)
			}
			if showStack {
				a.dailyStack(songs, func() bool { return hovered.Get() && !still }, out)
			}
		})
	})
	card.OnClick(func() {
		a.open(route{page: pageDaily})
	})
}

// The daily card's measures; the stack of covers is laid out by hand.
const (
	dailyHeight = 212
	dailyRadius = 24
	dailyPadX   = 32
	stackWidth  = 300
	sleeveLeft  = 64 // where the first cover's sleeve is in the stack
	sleeveSize  = 156
	recordSize  = 146
)

// dailyRate is how many frames a second the daily card draws what moves
// on it, its record turning and the bars on its play button: every frame
// of a 120 Hz display, it redrew the whole card 120 times a second, for
// motion that looks as smooth at half of that; at a quarter, the record's
// label steps.
const dailyRate = 60

// recordOut is how far right of its sleeve's middle the record's is, as
// far out as out.
func recordOut(out float32) float32 { return 30 + 46*out }

// dailyPlaying reports whether the day's songs are what plays, and whether
// they play now rather than paused.
func (a *app) dailyPlaying() (ours, playing bool) {
	q, cur := a.pl.Queue(), a.pl.Current()
	if cur == nil || len(q) != len(a.daily) || len(q) == 0 || q[0].ID != a.daily[0].ID || q[len(q)-1].ID != a.daily[len(q)-1].ID {
		return false, false
	}
	return true, a.pl.Playing()
}

// dailyColors returns the card's colors for the day's first cover: a deep
// and a rich shade of its hue, a little turned, and a bright one to glow,
// at depths that white reads over whatever the cover. A gray cover, or one
// still loading, takes NetEase's red.
func dailyColors(art *artwork) (deep, rich, glow style.Color) {
	h, s := 356.0, 0.74
	if art != nil && !art.failed {
		th, ts, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
		if ts > 0.15 {
			h, s = th, min(max(ts*1.2, 0.5), 0.78)
		}
	}
	return hsvColor(h, s, 0.24), hsvColor(math.Mod(h+16, 360), s*0.9, 0.5), hsvColor(math.Mod(h+32, 360), s*0.55, 1)
}

// drawDailyBackdrop paints what holds still on the daily card in r: a
// gradient of the cover's colors, the cover itself blurred faintly through
// it, a glow where the record turns at cx, and light from above; and, as
// sweep goes from 0 to 1, a sheen crossing it. Its grooves are the layer
// above it (drawDailyGrooves), which is the only part redrawn as the record
// turns.
func drawDailyBackdrop(p *ui.Painter, r ui.Rect, blurred *ui.Bitmap, deep, rich, glow style.Color, cx, sweep float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		p.FillGradient(r, ui.LinearGradient{Angle: 100, Oklab: true, Stops: []ui.GradientStop{
			{Color: deep, At: 0.1}, {Color: rich, At: 0.85}, {Color: rich.Mix(deep, 0.3), At: 1},
		}}, 0)
		if blurred != nil {
			p.ImageRegion(blurred, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(0.28)})
		}
		// Deeper behind the words, at the left.
		p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: deep.Alpha(0.85), At: 0}, {Color: deep.Alpha(0), At: 0.6},
		}}, 0)
		// The glow behind the record, and light from above.
		p.Shadow(ui.Rect{X: cx - 60, Y: cy - 60, W: 120, H: 120}, 60, 0, 0, 140, 30, glow.Alpha(0.32))
		p.Shadow(ui.Rect{X: r.X + r.W*0.3, Y: r.Y - 80, W: r.W * 0.4, H: 40}, 20, 0, 0, 120, 0, white.Alpha(0.08))
		if sweep > 0 && sweep < 1 {
			at := -0.25 + 1.5*sweep
			p.FillGradient(r, ui.LinearGradient{Angle: 110, Stops: []ui.GradientStop{
				{Color: white.Alpha(0), At: clamp01(at - 0.12)},
				{Color: white.Alpha(0.13 * (1 - sweep*0.5)), At: clamp01(at)},
				{Color: white.Alpha(0), At: clamp01(at + 0.12)},
			}}, 0)
		}
	})
	// A hairline of light around its edge, as on glass.
	p.Border(r, white.Alpha(0.1), 1, dailyRadius)
}

// drawDailyGrooves paints the grooves rippling out from the record at cx,
// fainter as they go, which travel as the record turns to angle: a groove a
// turn, and each ring drawn at whole pixels of the screen, so that the card
// is drawn again as the rings move one, not for every frame the record
// turns in between.
func drawDailyGrooves(p *ui.Painter, r ui.Rect, cx, angle float32) {
	cy := r.Y + r.H/2
	p.Clip(r, dailyRadius, func() {
		const gap = 18
		off := float32(math.Round(float64(angle/360*gap*p.Scale()))) / p.Scale()
		for rr := float32(recordSize/2+6) + off; rr < r.W; rr += gap {
			a := 0.05 * (1 - (rr-recordSize/2)/(r.H*1.6))
			if a <= 0.004 {
				break
			}
			// Faded in as each leaves the record.
			a *= min(1, (rr-recordSize/2-6)/gap)
			p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 1, rr)
		}
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// spinState turns the daily card's record: its angle, in degrees, and how
// fast it turns, as a part of a turntable's speed, which eases up and
// glides to a stop.
type spinState struct {
	angle, speed float64
	last         time.Time
}

// step turns the record on to now, its speed easing to to, and reports
// whether it still turns.
func (s *spinState) step(now time.Time, to float64) bool {
	dt := now.Sub(s.last).Seconds()
	if s.last.IsZero() || dt > 0.2 {
		dt = 1.0 / 60
	}
	s.last = now
	s.speed += (to - s.speed) * min(1, 2.2*dt)
	if math.Abs(to-s.speed) < 0.002 {
		s.speed = to
	}
	// 33⅓ turns a minute.
	s.angle = math.Mod(s.angle+s.speed*dt*200, 360)
	return s.speed > 0
}

// dailyArtists names the first few singers of songs, and how many songs.
func dailyArtists(songs []netease.Track) string {
	var names []string
	seen := map[string]bool{}
	for i := range songs {
		if len(songs[i].Artists) == 0 {
			continue
		}
		n := songs[i].Artists[0].Name
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
		if len(names) == 3 {
			break
		}
	}
	if len(names) == 0 {
		return fmt.Sprintf("今日 %d 首", len(songs))
	}
	return fmt.Sprintf("%s 等 %d 首", strings.Join(names, "、"), len(songs))
}

// dailyPlayButton plays the day's songs; while they play it says so, its
// bars dancing, and pauses them; paused, it goes on.
func (a *app) dailyPlayButton(songs []netease.Track, ours, playing bool) {
	ink := style.Hex("#1d1d1f")
	b := ui.ButtonBase().Style(
		style.Height(38), style.Padding(0, 20, 0, 20), style.Gap(8), style.Radius(999),
		style.Align(style.Center), style.TextColor(ink),
		style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: -6, Color: style.RGBA(0, 0, 0, 0.35)}),
		style.Background(white),
		style.Hover(style.Background(style.Hex("#f2f2f4"))),
		style.Pressed(style.Scale(0.95)),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
	hovered := hoveredBy(b)
	// As wide hovered as not, its icon and its four characters: narrower,
	// it would leave the pointer, and flicker between the two.
	label := func() string {
		switch {
		case playing && hovered.Get():
			return "暂停播放"
		case playing:
			return "正在播放"
		case ours:
			return "继续播放"
		}
		return "播放"
	}
	b.Label(label)
	b.Children(func() {
		// The bars dance while the day's songs play, on a desktop whose
		// card is not the page; a phone shows the pause icon instead, the
		// bars redrawing the card every frame with it.
		ui.Show(func() bool { return playing && !hovered.Get() && !a.phone }, func() {
			accent := a.pal.accent
			ui.Box().Style(style.Width(14), style.Height(13)).Draw(func(p *ui.Painter, r ui.Rect) {
				lv, live := a.pl.Levels()
				a.dailyBars.step(p.Now(), lv, live)
				drawBars(p, r, &a.dailyBars, 4, accent, 2.5)
				if live || a.dailyBars.group(0, player.Bands) > 0.01 {
					p.AnimationFrameRate(dailyRate)
				}
			})
		}, func() {
			icon := iconPlay
			if playing {
				icon = iconPause
			}
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		})
		ui.Text(label).Style(style.FontSize(14), style.FontWeight(650), style.SingleLine(true))
	})
	b.OnClick(func() {
		if ours {
			a.pl.TogglePlay()
		} else {
			a.pl.PlayQueue(songs, firstPlayable(songs))
		}
	})
}

// dailyPicks lists the day's first songs, numbered, the one playing with
// its bars; each plays the day's songs from it.
func (a *app) dailyPicks(songs []netease.Track, ours bool) {
	cur := a.pl.Current()
	ui.Column().Key("picks").Style(style.Width(236), style.NoShrink(true), style.Gap(2)).Children(func() {
		for i := range min(3, len(songs)) {
			tr := &songs[i]
			row := ui.ButtonBase().Key(tr.ID).Style(style.Direction(style.Horizontal), style.Gap(12), style.Padding(7, 12), style.Radius(12), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
			a.songContext(row, tr, 0)
			row.Style(
				style.Background(white.Alpha(0)),
				style.Hover(style.Background(white.Alpha(0.1))),
				ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
			)
			current := ours && cur != nil && cur.ID == tr.ID
			row.Children(func() {
				ui.Box().Style(style.Width(18), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if current {
						ui.Icon(iconPlay).Style(style.Width(11), style.Height(11)).Style(style.TextColor(white))
					} else {
						ui.Textf("%02d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.FontFeatures("tnum"), style.TextColor(white.Alpha(0.45)))
					}
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(1)).Children(func() {
					ui.Text(tr.Name).Style(style.FontSize(13), style.FontWeight(600), style.MaxLines(1))
					a.artistLinks(tr, white.Alpha(0.6), white).Style(style.FontSize(11.5), style.MaxLines(1))
				})
			})
			row.OnClick(func() {
				a.pl.PlayQueue(songs, i)
			})
		}
	})
}

// dailyStack is the day's first cover, as a sleeve with its record out as
// far as out, the two covers after it behind; fanned, they spread.
func (a *app) dailyStack(songs []netease.Track, fanned func() bool, out *ui.Animated) {
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}}
	fan := func() float32 { return b2f(fanned()) }
	ui.Box().Key("stack").Style(style.Width(stackWidth), style.Height(sleeveSize)).Style(style.NoShrink(true)).Children(func() {
		// The covers behind, the farthest first.
		for i := min(2, len(songs)-1); i >= 1; i-- {
			size := float32(sleeveSize - 18*i)
			i := float32(i)
			cov := ui.Box().Key(int(i)).Style(
				style.Position(style.Absolute),
				style.Left(sleeveLeft-30*i), style.Top((sleeveSize-size)/2),
				style.Width(size), style.Height(size), style.Radius(10),
				style.Opacity(1-0.12*i),
				style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 22, Spread: -6, Color: style.RGBA(0, 0, 0, 0.45)}),
				// Fanned, they spread from behind the first.
				style.Rotate(func() float32 { return -5*i - 4*i*fan() }),
				style.X(func() float32 { return -10 * i * fan() }),
				style.Y(func() float32 { return 2 - 4*fan() }),
				ui.Animate(&ui.Transition{Pose: true, Animation: spring}),
			)
			cov.Children(func() { a.coverFill(songs[int(i)].Album.PicURL, 240, 10) })
		}
		// The record, behind its sleeve, sliding out from under it.
		mid := float32(sleeveLeft + sleeveSize/2)
		ui.Box().Key("record").Style(
			style.Position(style.Absolute),
			style.Left(mid+recordOut(0)-recordSize/2), style.Top((sleeveSize-recordSize)/2),
			style.Width(recordSize), style.Height(recordSize), style.Radius(recordSize/2),
			style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 20, Spread: -4, Color: style.RGBA(0, 0, 0, 0.5)}),
			style.X(func() float32 { return recordOut(out.Get()) - recordOut(0) }),
			ui.Animate(&ui.Transition{Pose: true, Animation: spring}),
		).Draw(func(p *ui.Painter, r ui.Rect) {
			drawRecord(p, r, bitmap(a.art.get(netease.Sized(songs[0].Album.PicURL, 240), false)), float32(a.dailySpin.angle))
		})
		// The sleeve.
		sleeve := ui.Box().Key("sleeve").Style(
			style.Position(style.Absolute), style.Left(sleeveLeft), style.Top(0),
			style.Width(sleeveSize), style.Height(sleeveSize), style.Radius(12),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 30, Spread: -8, Color: style.RGBA(0, 0, 0, 0.5)}),
			style.Rotate(func() float32 { return -2 * fan() }),
			style.Y(func() float32 { return -3 * fan() }),
			ui.Animate(&ui.Transition{Pose: true, Animation: spring}),
		)
		sleeve.Children(func() {
			a.coverFill(songs[0].Album.PicURL, 400, 12)
			// Light on its gloss, and its edge.
			ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(12), style.BorderWidth(1), style.BorderColor(white.Alpha(0.14)), ui.GradientFill(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.22), At: 0}, {Color: white.Alpha(0), At: 0.42},
				{Color: style.RGBA(0, 0, 0, 0), At: 0.7}, {Color: style.RGBA(0, 0, 0, 0.18), At: 1},
			}})).PassThrough(true)

		})
	})
}

// drawRecord paints a vinyl record in r, its label the cover bmp, turned
// to angle: grooves catching the light, which stays where it is as the
// record turns, round a label that turns with it.
func drawRecord(p *ui.Painter, r ui.Rect, bmp *ui.Bitmap, angle float32) {
	d := r.W
	cx, cy := r.X+d/2, r.Y+d/2
	p.Fill(r, style.Hex("#0e0e10"), d/2)
	for i, rr := 0, d*0.21; rr < d*0.48; i, rr = i+1, rr+2.2 {
		a := float32(0.035)
		if i%3 == 0 {
			a = 0.07
		}
		p.Border(ui.Rect{X: cx - rr, Y: cy - rr, W: 2 * rr, H: 2 * rr}, white.Alpha(a), 0.7, rr)
	}
	// The light on it, in two opposite fans.
	p.FillConicGradient(r, ui.ConicGradient{Angle: 20, Stops: []ui.GradientStop{
		{Color: white.Alpha(0), At: 0}, {Color: white.Alpha(0.13), At: 0.08}, {Color: white.Alpha(0), At: 0.2},
		{Color: white.Alpha(0), At: 0.5}, {Color: white.Alpha(0.13), At: 0.58}, {Color: white.Alpha(0), At: 0.7},
		{Color: white.Alpha(0), At: 1},
	}}, d/2)
	p.Border(r, white.Alpha(0.1), 1, d/2)
	// The label, turning: clipped still, its cover turning inside.
	lr := d * 0.18
	label := ui.Rect{X: cx - lr, Y: cy - lr, W: 2 * lr, H: 2 * lr}
	p.Fill(label, style.Hex("#d8262d"), lr)
	if bmp != nil {
		p.Clip(label, lr, func() {
			p.Transform(ui.Rotation(angle).Around(cx, cy), func() { p.Image(bmp, label, ui.Cover) })
		})
	}
	p.Border(label, style.RGBA(0, 0, 0, 0.35), 1.5, lr)
	// The spindle hole.
	p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, style.Hex("#0e0e10"), 2.5)
}

// dailyNote says, shortly, how the day's songs are picked.
func (a *app) dailyNote() string {
	if a.profile == nil {
		return "登录后为你专属生成"
	}
	return "每天 6:00 更新"
}

// dailyBlurb says whose taste the day's songs follow.
func (a *app) dailyBlurb() string {
	if a.profile == nil {
		return "大家都在听的好歌，登录后为你专属生成"
	}
	return "根据你的音乐口味生成，每天 6:00 更新"
}

func (a *app) dailyPage() {
	c := ui.Current()
	loading := len(a.daily) == 0
	if loading && !a.homeLoading {
		a.centered("暂时没有推荐", a.loadHome)
		return
	}
	now := c.Now()
	songs := a.daily
	s := a.pageShimmer()
	header := func() {
		p := a.pal
		// The desktop sets a large sleeve beside the title. On a phone that
		// leaves the title a narrow strip, and the two buttons run off the
		// edge, so the sleeve keeps the detail pages' size and the buttons
		// get a row of their own.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.phone {
			cover := a.detailCoverSize()
			// TODO(mygo 1.0): .Gap(a.detailGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(a.detailGap()), style.Align(style.Center), style.Padding(0, 0, 14, 0)).Children(func() {
				a.dailyArt(now, cover)
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("每日推荐").Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.accent))
					// TODO(mygo 1.0): .FontSize(a.detailNameSize()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("每日歌曲推荐").Style(style.FontSize(a.detailNameSize()), style.FontWeight(800), style.LetterSpacing(-0.4), style.MaxLines(2), style.LineHeight(1.25))
					if loading {
						s.text(13, 1.3).Style(style.Width(style.Fill))
					} else {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d 首 · %s", len(songs), a.dailyBlurb()).
							Style(style.FontSize(12), style.TextColor(p.muted), style.LineHeight(1.4))
					}
				})
			})
			buttons := func() {
				if loading {
					s.bone(18).Style(style.Width(112), style.Height(36))
					s.bone(18).Style(style.Width(112), style.Height(36))
					return
				}
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
					if a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(songs, firstPlayable(songs))
				})
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
					if !a.pl.Shuffle() {
						a.pl.ToggleShuffle()
					}
					a.pl.PlayQueue(songs, firstPlayable(songs))
				})
			}
			ui.Row().Style(style.Gap(10), style.Margin(0, 0, 12, 0)).Children(buttons)
			return
		}
		ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
			a.dailyArt(now, 212)
			ui.Column().Style(style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("每日推荐").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text("每日歌曲推荐").Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if loading {
					s.text(13, 1.3).Style(style.Width(240))
					ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
						s.bone(18).Style(style.Width(112), style.Height(36))
						s.bone(18).Style(style.Width(112), style.Height(36))
					})
					return
				}
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d 首 · %s", len(songs), a.dailyBlurb()).Style(style.FontSize(13), style.TextColor(p.muted))
				ui.Row().Style(style.Gap(10), style.Margin(8, 0, 0, 0)).Children(func() {
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
						if a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(songs, firstPlayable(songs))
					})
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
						if !a.pl.Shuffle() {
							a.pl.ToggleShuffle()
						}
						a.pl.PlayQueue(songs, firstPlayable(songs))
					})
				})
			})
		})
	}
	if loading {
		a.trackSkeleton(s, true, header)
		return
	}
	a.trackRows(songs, true, header)
}
