package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The wall lays the queue out as a wall of its covers, under the song
// playing: dragged, it moves every way and, thrown, glides on; swiped
// across the trackpad, it follows the fingers; a click on a cover plays
// it. Where the wall meets the song above, its covers fade into a frost
// as they go under it.

// The wall's covers, the gaps between them, and how far one is from the
// next.
const (
	wallTile  = 112
	wallGap   = 14
	wallPitch = wallTile + wallGap
)

// wallGlide is how the wall glides on once thrown, and to the song
// playing.
var wallGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 800 * time.Millisecond}}

// wallState is the wall as the pointer and the trackpad move it.
type wallState struct {
	off   *ui.Signal[ui.Point] // where Draggable rests it
	pan   *ui.Signal[ui.Point] // where the trackpad moved it, besides
	shown ui.Point             // where Draggable rests it, as the rows are laid out
	// pos is where the pointer is over the plane, and over whether it is,
	// which say what cover it is on; drag whether a drag is on.
	pos   *ui.Signal[ui.Point]
	over  *ui.Signal[bool]
	drag  *ui.Signal[bool]
	hover *ui.Signal[int] // the cover under the pointer, -1 for none
	// sway counts the rows turning for the other side, and turnAt is when
	// the next turn is due, zero for none asked for.
	sway   *ui.Signal[int]
	turnAt time.Time
	// The song the wall last brought into view, 0 until it shows.
	track int64
}

// wallLayout is how the wall lays out its covers in an area: as many
// columns as rows, and the offsets it rests at, within bounds.
type wallLayout struct {
	cols, rows int
	bounds     ui.Rect
}

// layWall lays n covers out in an area w×h, keeping the first row top
// down from the area's top, out of the frost, and the last foot up from
// its foot, above the controls. A long queue makes a wall wider than tall,
// and wider than the area, which the pointer then moves along both axes;
// a short one is centered, as wide as it needs.
func layWall(n int, w, h, top, foot float32) wallLayout {
	const pad = 48
	fit := max(1, int((w-2*pad+wallGap)/wallPitch))
	cols := max(min(n, fit), int(math.Ceil(math.Sqrt(float64(n)*2.5))))
	cols = max(1, min(cols, n))
	rows := (n + cols - 1) / cols
	cw, ch := float32(cols)*wallPitch-wallGap, float32(rows)*wallPitch-wallGap
	b := ui.Rect{X: w - pad - cw, W: cw + 2*pad - w, Y: h - foot - ch, H: ch + top + foot - h}
	if b.W < 0 {
		b.X, b.W = (w-cw)/2, 0
	}
	if b.H < 0 {
		b.Y, b.H = top, 0
	}
	return wallLayout{cols, rows, b}
}

// clamp returns p held within the offsets the wall rests at.
func (l wallLayout) clamp(p ui.Point) ui.Point {
	b := l.bounds
	return ui.Point{X: max(b.X, min(p.X, b.X+b.W)), Y: max(b.Y, min(p.Y, b.Y+b.H))}
}

// cell returns where the cover of the i-th song is on the wall.
func (l wallLayout) cell(i int) ui.Point {
	return ui.Point{X: float32(i%l.cols) * wallPitch, Y: float32(i/l.cols) * wallPitch}
}

// centre returns the offset that brings the i-th song's cover to the
// middle of the area w×h between top and foot, as near as the wall goes.
func (l wallLayout) centre(i int, w, h, top, foot float32) ui.Point {
	at := l.cell(i)
	return l.clamp(ui.Point{X: w/2 - at.X - wallTile/2, Y: (top+h-foot)/2 - at.Y - wallTile/2})
}

// shows reports whether the i-th song's cover is wholly in the area w×h
// between top and foot, with the wall at off.
func (l wallLayout) shows(i int, off ui.Point, w, h, top, foot float32) bool {
	at := l.cell(i)
	x, y := off.X+at.X, off.Y+at.Y
	return x >= 0 && x+wallTile <= w && y >= top && y+wallTile <= h-foot
}

// wallPane fills Now Playing with the wall, the song playing over it and
// the controls along its foot.
func (a *app) wallPane(tr *netease.Track, art *artwork, accent s.Color, w, h float32, pointerIn *ui.Signal[bool]) {
	// The song starts under the tabs, which are over its left. A phone's
	// row of icons is taller, and in the flow above what it chooses.
	top := topBar() + npTabsHeight
	if a.phone {
		top = topBar() + npTabsHeight + 20
	}
	songH := min(max(h*0.36, 200), 320)
	// The wall goes on under the foot of the song, into the frost; at
	// rest, its first row is clear of the frost and its last of the
	// controls' blur, which only covers going by pass under.
	const frost, foot = 72, 112
	wallY := top + songH - frost/2
	a.wall(wallY, w, h-wallY, frost, foot, frost)
	// Up into the frost, covers blur more and more and fade into the
	// backdrop, painted again over them, opaque by the frost's top: there
	// it shows what shows above it, so that no edge does.
	// TODO(mygo 1.0): .Top(wallY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Key("wall-frost").Style(s.Position(s.Absolute), s.Top(wallY), s.Left(0), s.Right(0), s.Height(frost)).PassThrough(true).
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 180}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 {
				return 1 - smoothstep(0.1, 0.85, t)
			})
		})
	// Down under the controls, they blur and fade most of the way, for
	// the controls to read over them.
	ui.Box().Key("wall-foot").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(foot)).PassThrough(true).
		Material(glass.Blur{Radius: 14, Mask: &ui.LinearGradient{From: s.RGB(0, 0, 0), To: s.Transparent, Angle: 0}}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.backdropOver(p, ui.Rect{W: w, H: h}, r, func(t float32) float32 { return 0.7 * smoothstep(0, 0.9, t) })
		})
	a.wallSong(tr, art, top, songH)
	a.wallBar(accent)
	if a.phone {
		a.npPhoneTabs()
	} else {
		reveal(a.npTabsRow(w), pointerIn).Children(func() { a.paneTabs() })
	}
}

// wallSong is the song playing, over the wall: its cover, which breathes
// as Now Playing's does, its name, and the line of its lyrics sung, with
// the next.
func (a *app) wallSong(tr *netease.Track, art *artwork, top, h float32) {
	c := ui.Current()
	pl := a.pl
	ui.Row().Key("wall-song").Style(s.Position(s.Absolute), s.Top(top), s.Left(0), s.Right(0), s.Height(h), s.Padding(0, 72), s.Gap(36), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
		// Not Now Playing's cover, which the pointer tilts and flings: here
		// the wall is what the pointer moves.
		size := h - 48
		cov := ui.Box().Key(coverKey{tr.ID, 0}).Style(s.Width(size), s.Height(size)).Style(s.Radius(16), s.Shadow(s.BoxShadow{X: 0, Y: 24, Blur: 50, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}))
		scale := float32(1)
		if !pl.Playing() {
			scale = 0.92
		}
		cov.Style(s.Scale(scale), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}}}))
		in := artIn(cov, bitmap(art))
		if in < 1 {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			cov.Style(s.Background(white.Alpha(0.08)))
		}
		cov.Children(func() { artImage(bitmap(art), 16, in) })
		ui.Column().Style(s.Width(440), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			if r := pl.Radio(); r != "" {
				a.radioChip(r)
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(tr.Name).Style(s.FontSize(26), s.FontWeight(800), s.LetterSpacing(-0.4), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
				a.likeButton(tr, 20, white.Alpha(0.7))
				// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
				a.songMenu(tr, 20, white.Alpha(0.7)).Style(s.Margin(0, -8, 0, 0))
			})
			a.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(14), s.SingleLine(true))
			lines, _ := pl.Lyrics()
			if len(lines) == 0 {
				return
			}
			pos := pl.Position()
			cur := lyrics.Index(lines, pos)
			// Redraw as the next line begins.
			if pl.Playing() && cur+1 < len(lines) {
				c.After(lines[cur+1].At-pos+20*time.Millisecond, func() { a.redraw() })
			}
			sung := ""
			if cur >= 0 {
				sung = lines[cur].Text
			}
			ui.Text(sung).Style(s.FontSize(17), s.FontWeight(700), s.TextColor(white.Alpha(0.85)), s.MaxLines(2), s.Margin(14, 0, 0, 0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if cur+1 < len(lines) {
				ui.Text(lines[cur+1].Text).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(white.Alpha(0.38)), s.SingleLine(true))
			}
		})
	})
}

// wall lays the queue's covers out in an area from y down to the
// window's foot, w×h, its first row top down from the area's top and its
// last foot above its foot, frost the height of the frost over its top.
func (a *app) wall(y, w, h, top, foot, frost float32) {
	c := ui.Current()
	pl, ws := a.pl, &a.wallState
	if ws.off == nil {
		ws.off = ui.NewSignal(ui.Point{})
		ws.pan = ui.NewSignal(ui.Point{})
		ws.pos = ui.NewSignal(ui.Point{})
		ws.over = ui.NewSignal(false)
		ws.drag = ui.NewSignal(false)
		ws.hover = ui.NewSignal(-1)
		ws.sway = ui.NewSignal(0)
	}
	// Where the wall rests is moved by a drag and by a glide, neither of
	// which builds anything: it is kept here as it moves, for the covers
	// the pointer finds and the way the trackpad carries it on.
	ui.Watch(func() ui.Point { return ws.off.Get() }, func(p, _ ui.Point) { ws.shown = p })
	queue := pl.Queue()
	l := layWall(len(queue), w, h, top, foot)
	playing := -1
	if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
		playing = order[at]
	}
	// Shown, the wall brings the song playing to its middle; after, it
	// glides to the next as little as shows it, unless held.
	if tr := pl.Current(); tr != nil && tr.ID != ws.track && playing >= 0 {
		if ws.track == 0 {
			ws.pan.Set(ui.Point{})
			ws.off.Set(l.centre(playing, w, h, top, foot))
		} else if !l.shows(playing, addPoint(ws.shown, ws.pan.Peek()), w, h, top, foot) {
			ws.off.Set(subPoint(l.centre(playing, w, h, top, foot), ws.pan.Peek()))
		}
		ws.track = tr.ID
	}

	// Covers go only into the frost, never past it over the song: the area
	// clips them, standing still as they move in it.
	area := ui.Box().Key("wall").Style(s.Position(s.Absolute), s.Top(y), s.Left(0), s.Right(0), s.Bottom(0), s.Overflow(s.Clip))
	// The trackpad and the wheel move it at once: the fingers carry it,
	// and their momentum, as far as it goes.
	// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		ws.off.Set(ws.shown) // a glide stops where it shows
		at := addPoint(ws.shown, ws.pan.Peek())
		// The plane follows this as a binding follows a signal: the view is
		// made once, and asked for no frame to move it.
		ws.pan.Set(subPoint(l.clamp(ui.Point{X: at.X - ev.DX, Y: at.Y - ev.DY}), ws.shown))
		return true
	})
	area.Children(func() {
		// The plane and its covers are made again as the pointer moves over
		// them, and as the rows sway: both decide what they show, down to
		// the cover under the pointer and the ring around it.
		ui.Dynamic(func() {
			// Only what moves the plane or the cover under the pointer makes
			// it again: made again as the pointer moves, it would drop a drag
			// of the wall at every move, the drag living in the element.
			pan := ws.pan.Get()
			ws.sway.Get()
			hover := ws.hover.Peek()
			bounds := l.bounds
			bounds.X -= pan.X
			bounds.Y -= pan.Y
			plane := ui.Box().Key("wall-plane").Style(s.Position(s.Absolute), s.Top(0), s.Left(0),
				s.Width(float32(l.cols)*wallPitch), s.Height(float32(l.rows)*wallPitch),
				s.X(pan.X), s.Y(pan.Y))
			ws.shown = ws.off.Peek()
			at := addPoint(ws.shown, pan)
			// The covers take no press of their own, which would keep it from
			// dragging the wall: the wall finds the one under the pointer as
			// it moves, in the row under it, where the pointer is in the
			// window rather than in a plane the drag moves under it.
			plane.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind != ui.PointerMove && ev.Kind != ui.PointerPress {
					return
				}
				ws.pos.Set(ui.Point{X: ev.X, Y: ev.Y})
				if ws.drag.Peek() {
					ws.hover.Set(-1)
					return
				}
				ws.shown = ws.off.Peek()
				// Where the pointer is on the wall: the window's, less
				// where the wall rests and what the trackpad moved it by.
				at := addPoint(ws.shown, pan)
				ws.hover.Set(wallHoverAt(ev.Window.X-at.X, ev.Window.Y-y-at.Y, l, w, h, frost, foot, func(r int) float32 {
					if !pl.Playing() || c.Preferences().ReduceMotion {
						return 0
					}
					to, _ := rowSwayTarget(r, c.Now())
					return to
				}))
			})
			plane.OnHover(func(in bool) {
				ws.over.Set(in)
				if !in {
					ws.hover.Set(-1)
				}
			})
			// The drag is given last, so that its own pointer handling
			// comes with the moves' rather than in place of them.
			plane.Draggable(ws.off, ui.DraggableOptions{Bounds: &bounds, Snap: func(p ui.Point) ui.Point { return p }, Animation: wallGlide, Dragging: ws.drag})
			// The rows sway while the song plays, and settle while it is
			// paused: each turn makes them again.
			swaying := pl.Playing() && !c.Preferences().ReduceMotion
			now := c.Now()
			// The rows turn as the clock does: the turn makes them again,
			// the view being made once.
			if swaying && ws.turnAt.IsZero() {
				_, turn := rowSwayTarget(0, now)
				ws.turnAt = now.Add(turn)
				c.After(turn, func() {
					ws.turnAt = time.Time{}
					ws.sway.Set(ws.sway.Peek() + 1)
				})
			}

			// Only the covers in view, or nearly, as far as the rows sway.
			c0 := max(0, int(math.Floor(float64((-at.X-wallSway)/wallPitch))))
			c1 := min(l.cols-1, int(math.Floor(float64((w-at.X+wallSway)/wallPitch))))
			r0 := max(0, int(math.Floor(float64(-at.Y/wallPitch))))
			r1 := min(l.rows-1, int(math.Floor(float64((h-at.Y)/wallPitch))))
			plane.Children(func() {
				for r := r0; r <= r1; r++ {
					// Under the frost's opaque top, a row is not built.
					if at.Y+float32(r)*wallPitch+wallTile < frost*0.1 {
						continue
					}
					// A row sways as a pose, in frames that only paint.
					row := ui.Box().Key(wallRow(r)).Style(s.Position(s.Absolute), s.Top(float32(r)*wallPitch), s.Left(0),
						s.Width(float32(l.cols)*wallPitch), s.Height(wallTile))
					if swaying {
						to, _ := rowSwayTarget(r, now)
						row.Style(s.Pose(s.Transform{X: to}))
					}
					row.Children(func() {
						for col := c0; col <= c1; col++ {
							i := r*l.cols + col
							if i >= len(queue) {
								break
							}
							lift := float32(1)
							if i == playing {
								lift = 1.08
							}
							at := i
							a.wallTile(&queue[at], at, float32(col)*wallPitch, at == playing, func() bool { return ws.hover.Get() == at }, lift)
						}
					})
				}
			})
			if hover >= 0 {
				plane.Style(s.Cursor(s.CursorPointer))
			}
			plane.OnClick(func() {
				// Read as the click lands: where the pointer was when the
				// wall was built is not where it clicked.
				at := ws.hover.Peek()
				if at >= 0 && at < len(queue) && at != playing && queue[at].Playable() {
					pl.Jump(at)
				}
			})
		})
	})
}

// wallHoverAt returns the cover under the pointer at x, y in the wall's
// area, or -1 for none: not one under the controls, nor deep in the frost,
// nor between two covers.
func wallHoverAt(x, y float32, l wallLayout, w, h, frost, foot float32, sway func(int) float32) int {
	if x < 0 || y < 0 || y <= frost/2 || y >= h-foot {
		return -1
	}
	row := int(y / wallPitch)
	if row >= l.rows || y-float32(row)*wallPitch >= wallTile {
		return -1
	}
	// A row swayed carries its covers with it: the pointer is over them
	// where it is, less the way the row leans.
	if sway != nil {
		x -= sway(row)
	}
	col := int(x / wallPitch)
	if col >= l.cols || x-float32(col)*wallPitch >= wallTile {
		return -1
	}
	return row*l.cols + col
}

// wallRow keys a row of the wall.
type wallRow int

// How far the rows sway across, either way, and how long one takes to
// sway from one side to the other.
const (
	wallSway     = 36
	wallSwayHalf = 7 * time.Second
)

// rowSwayTarget returns the side row r sways to at now, rows next to each
// other going opposite ways, and when it turns for the other.
func rowSwayTarget(r int, now time.Time) (float32, time.Duration) {
	half := int64(wallSwayHalf)
	k := now.UnixNano() / half
	to := float32(wallSway)
	if (k+int64(r))%2 != 0 {
		to = -to
	}
	return to, time.Duration(half - now.UnixNano()%half)
}

// wallTile is the cover of the i-th song of the queue, tr, x along its
// row, scaled to lift: the song playing stands out,
// ringed, and the one under the pointer says what it is.
func (a *app) wallTile(tr *netease.Track, i int, x float32, playing bool, hovered func() bool, lift float32) {
	tile := ui.Box().Key(i).Style(s.Position(s.Absolute), s.Left(x), s.Top(0), s.Radius(12)).Style(s.Width(wallTile), s.Height(wallTile)).Label(tr.Name)
	a.songContext(tile, tr, 0)
	// The wall takes the presses, and finds the cover under the pointer
	// itself: a cover taking them would stop the wall it is on from being
	// dragged by a finger that starts on it.
	tile.PassThrough(true)
	// Under the pointer it lifts, and presses down as it is dragged: read
	// as it paints, so that the pointer moving over the wall rebuilds
	// nothing of it, a drag with it.
	tile.Style(s.Scale(func() float32 {
		if hovered() {
			if a.wallState.drag.Get() {
				return 0.96
			}
			return 1.04
		}
		return lift
	}), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}}}))
	if !tr.Playable() {
		tile.Style(s.Opacity(0.4))
	}
	if playing {
		tile.Style(s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 30, Spread: -8, Color: s.RGBA(0, 0, 0, 0.6)}))
	}
	tile.Children(func() {
		a.cover(tr.Album.PicURL, 240, wallTile, 12)
		ui.Show(hovered, func() {
			// Its name and artists over a shade along its foot, on the
			// cover, so that they move with it.
			ui.Column().Key("caption").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.Padding(8), s.Gap(1), s.Justify(s.End), s.TextColor(white), ui.GradientFill(ui.LinearGradient{From: s.RGBA(0, 0, 0, 0.78), To: s.Transparent, Angle: 0})).PassThrough(true).
				Children(func() {
					ui.Text(tr.Name).Style(s.FontSize(12), s.FontWeight(700), s.SingleLine(true))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if names := tr.ArtistNames(); names != "" {
						ui.Text(names).Style(s.FontSize(10.5), s.TextColor(white.Alpha(0.7)), s.SingleLine(true))
					}
				})
		})
		if playing {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.BorderWidth(2), s.BorderColor(white.Alpha(0.9))).PassThrough(true)
		}
	})
}

// wallBar is the controls along the foot of the wall: where the song is,
// and the transport between how far it has gone and how far it has left.
func (a *app) wallBar(accent s.Color) {
	pl := a.pl
	// A phone's foot holds the home indicator, and its sides are narrower
	// than the desktop's margins.
	x, bottom := float32(48), float32(24)
	if a.phone {
		_, _, safeBottom, _ := safeArea()
		x, bottom = 20, 16+safeBottom
	}
	ui.Column().Key("wall-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, x, bottom, x), s.Gap(10)).Children(func() {
		// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(clock(pl.Position())).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text("-"+clock(pl.Duration()-pl.Position())).Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

// npPhoneWall is the wall on a phone: the song playing in a line at the
// top, and the queue's covers in a grid under it, which a finger scrolls
// and a tap plays. The desktop's wall is dragged both ways and played with
// a click that a pointer hovers over first — a finger has no hover to
// choose with, and its covers of 112 do not go three across a phone.
func (a *app) npPhoneWall(tr *netease.Track, art *artwork, accent s.Color, w, h float32) {
	pl := a.pl
	_, _, safeBottom, _ := safeArea()
	padX := a.npSideX(w)
	a.npPhoneTabs()
	// A phone held sideways is short: the line would leave the grid less
	// than a row of covers and their names, so it goes and the song it names
	// is a tap on the cover page away.
	if h >= npWallSongMin {
		a.npPhoneWallSong(tr, art)
	}
	// TODO(mygo 1.0): .Padding(padX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.ScrollView().Key("np-wall").Style(s.Grow(1), s.Basis(0), s.Padding(8, padX, 8, padX)).Children(func() {
		queue := pl.Queue()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(queue) == 0 {
			ui.Text("队列是空的").Style(s.FontSize(13), s.TextColor(white.Alpha(0.5)), s.Padding(40, 0), s.AlignSelf(s.Center))
			return
		}
		playing := -1
		if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
			playing = order[at]
		}
		const gap = 12
		cols, size := phoneWallTile(w, padX, gap)
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for start := 0; start < len(queue); start += cols {
			ui.Row().Style(s.Gap(gap), s.Align(s.Start)).Children(func() {
				for i := start; i < start+cols && i < len(queue); i++ {
					a.npPhoneWallTile(&queue[i], i, size, gap, i == playing)
				}
			})
		}
	})
	// The transport is over the page, not in the flow: the grid ends above
	// it, rather than scrolling on under it, where its covers would show
	// through between the buttons.
	// TODO(mygo 1.0): .Height(npWallBarHeight + safeBottom) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Height(npWallBarHeight + safeBottom))
	a.wallBar(accent)
}

// npPhoneWallSong is the song playing over the phone's wall, in a line:
// its cover small, its name and artists beside it, and how many songs are
// in the queue. A phone has no room for the desktop's cover beside the
// lyrics, which pushed the name off the right of the screen.
func (a *app) npPhoneWallSong(tr *netease.Track, art *artwork) {
	ui.Row().Key("np-wall-song").Style(s.Padding(4, 16, 10, 16), s.Gap(12), s.Align(s.Center)).Children(func() {
		a.cover(tr.Album.PicURL, 132, 46, 10)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(15), s.FontWeight(700), s.SingleLine(true))
			a.artistLinks(tr, white.Alpha(0.6), white, true).Style(s.FontSize(12), s.SingleLine(true))
		})
		ui.Textf("%d 首", len(a.pl.Queue())).Style(s.FontSize(12), s.TextColor(white.Alpha(0.5)))
	})
}

// npPhoneWallTile is the i-th song of the phone's wall: its cover, ringed
// while it plays, and its name under it — a cover alone says nothing to
// the finger that does not know the artwork, and a phone has no hover to
// ask. A tap plays it; a long press is the song's sheet, as everywhere else.
func (a *app) npPhoneWallTile(tr *netease.Track, i int, size, gap float32, playing bool) {
	cell := ui.ButtonBase().Key(i).Style(s.Direction(s.Vertical), s.Width(size), s.Gap(5), s.Padding(0, 0, 0, 0)).
		FocusRing(false).Label(tr.Name)
	if !tr.Playable() {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		cell.Style(ui.LiveOpacity(0.4))
	}
	a.songContext(cell, tr, 0)
	cell.Children(func() {
		box := ui.Box().Style(s.Width(size), s.Height(size)).Style(s.Radius(12))
		box.Children(func() {
			a.cover(tr.Album.PicURL, 320, size, 12)
			if playing {
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(12), s.BorderWidth(2), s.BorderColor(white.Alpha(0.9))).PassThrough(true)
			}
		})
		name := white.Alpha(0.55)
		if playing {
			name = white
		}
		ui.Text(tr.Name).Style(s.FontSize(11.5), s.SingleLine(true), s.TextColor(name))
	})
	if !playing && tr.Playable() {
		cell.OnClick(func() {
			a.pl.Jump(i)
		})
	}
}

// phoneWallTile is how many covers the phone's wall puts across an area w
// wide, and how wide one goes: three at least, more on a phone held
// sideways, where three would be as wide as the page is tall.
func phoneWallTile(w, padX, gap float32) (cols int, size float32) {
	const widest = 130
	cols = max(3, int(math.Ceil(float64((w-2*padX+gap)/(widest+gap)))))
	return cols, float32(int((w - 2*padX - gap*float32(cols-1)) / float32(cols)))
}

// npWallBarHeight is how tall the transport along the phone wall's foot
// is, for the grid to end above it rather than scroll under it, and
// npWallSongMin how tall the page has to be to spare a line for the song
// playing above the grid.
const (
	npWallBarHeight = 96
	npWallSongMin   = 520
)

func addPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X + q.X, Y: p.Y + q.Y} }
func subPoint(p, q ui.Point) ui.Point { return ui.Point{X: p.X - q.X, Y: p.Y - q.Y} }

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}
