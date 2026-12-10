package app

import (
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
	"github.com/egoist/mygo/ui/shader"

	"netease-music-mygo/internal/netease"
)

// The cover of Now Playing is a thing to touch. It tilts toward the
// pointer in depth, a glare following the pointer over it as light over a
// card held up. Dragged or swiped across, it swings as it goes, and flung
// far enough it flies off: to the left for the next song, to the right
// for the one before, and the new cover comes in from the other side. A
// fling too weak springs back. Another song played by the buttons, the
// keys or the queue slides in the same way, the cover before sliding off.
// Asked for less motion, it neither tilts nor swings, and a song coming
// fades in over the one going.

// coverState is the cover as the pointer and the trackpad move it.
type coverState struct {
	off *ui.Signal[ui.Point] // where Draggable rests it, from its place
	gen int                  // counts the flings, each cover after one a new element
	// flung is 1 flying off for the next song, -1 for the one before, and
	// enter where the next cover comes in from, 0 for none.
	flung int
	enter float32
	// A trackpad's swipe: how far it has gone, when it last moved, and
	// whether it was decided, the momentum after it swallowed.
	swipe    float32
	swipeAt  time.Time
	decided  bool
	swipeGen int // counts the scrolls of a swipe, to find its end
	// The song the cover shows, where it is in the play order, and where
	// the cover of the song before goes as another comes (exit).
	track int64
	at    int
	exit  bool
	exitX float32

	// pos is where the pointer is over the cover, over whether it is, and
	// drag whether it is dragged: the cover leans toward the pointer, and
	// its glare follows it.
	pos  *ui.Signal[ui.Point]
	over *ui.Signal[bool]
	drag *ui.Signal[bool]
	// The lean, the glare and how the cover breathes, each made once so
	// that it goes on from where it was as the pointer moves.
	rx, ry, shine, gx, gy, scale *ui.Animated
	// slide is how far the cover of a song coming in still is from its
	// place, from the side the play order went. Made with the window's
	// first view, never made again, so that it outlives the pages that
	// move it.
	slide *ui.Animated
}

// initSlide makes the cover's slide, once: a value made by a page would stop
// with it, as the pages of 1.0 are made and dropped.
func (cs *coverState) initSlide() {
	if cs.slide == nil {
		cs.slide = ui.NewAnimated(0, coverSlide)
	}
}

// zoom is how much smaller the cover is while it is still on its way in,
// as one coming from further off.
func (cs *coverState) zoom(size float32) float32 {
	if cs.slide == nil {
		return 1
	}
	return 1 - 0.08*min(1, float32(math.Abs(float64(cs.slide.Get())))/(size*0.5))
}

type coverKey struct {
	id  int64
	gen int
}

// glareSource paints the glare as the shadow of a point, grown by Core
// and blurred by Sigma, would be: the blur of a square Core from Center
// each way. It rounds the cover's corners itself, where a clip would be
// rasterized anew each frame the cover tilts in depth.
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

// erf approximates the error function, within 0.0002.
func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

// spread is how much of a line of length 2*Core around 0, blurred, is at d.
func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

// coverSwing is how the cover goes to rest, or off.
var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

// coverSlide is how a cover slides in, or off, as the song changes.
var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest is how long a swipe is still before it is let go, for a
// trackpad that sends no momentum after it.
const swipeRest = 140 * time.Millisecond

// npCover shows the cover of tr, size across, which the pointer tilts,
// drags and flings.
func (a *app) npCover(tr *netease.Track, art *artwork, size float32, draggable bool) {
	c := ui.Current()
	cs, pl := &a.npCoverState, a.pl
	if cs.off == nil {
		cs.off = ui.NewSignal(ui.Point{})
		cs.pos = ui.NewSignal(ui.Point{})
		cs.over = ui.NewSignal(false)
		cs.drag = ui.NewSignal(false)
	}
	far := size * 1.5 // where a cover flies off to
	fling := func(dir int) {
		cs.flung = dir
		cs.off.Set(ui.Point{X: -float32(dir) * far})
	}
	wrap := ui.Box().Key(coverKey{tr.ID, cs.gen}).Style(s.Width(size), s.Height(size), s.AlignSelf(s.Start)).Label("专辑封面")
	entering := cs.enter != 0
	if entering {
		// A new cover's first frame: it shows where it comes in from.
		cs.off.Set(ui.Point{X: cs.enter})
		cs.enter = 0
	}
	// Another song, not flung to, comes in from the side it is on in the
	// play order, and the cover before goes off the other way.
	var enterX float32
	if order, at := pl.PlayOrder(); cs.track != tr.ID {
		if cs.exit && !entering {
			dir := float32(stepDir(cs.at, at, len(order)))
			// Its copy leaves from this frame on, which first knows the way.
			cs.exitX = -dir * size * 0.5
			enterX = dir * size * 0.5
		}
		cs.track, cs.at, cs.exit = tr.ID, at, true
		// A zoom from the previous song should not carry over to this one.
		a.npZoom.Set(mobile.Zoom{})
	}
	if cs.flung != 0 {
		// Flown off already.
		cs.exit = false
	}
	// It slides off as the song changes, and the next comes in from the
	// side the play order went: put there in the frame it changes, with no
	// transition to carry it there from its place.
	wrap.Style(ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: coverSlide}))
	if cs.exit {
		wrap.Style(s.Exit(s.X(cs.exitX), s.Scale(0.92), s.Opacity(0)))
	}
	// The cover comes in from the side the play order went: it is put there
	// as the song changes, and slides to its place on the frames after. An
	// Enter would not play it: the element is made anew in a page the view
	// builds as a whole, not inserted into one already laid out.
	if enterX != 0 {
		cs.initSlide()
		cs.slide.Jump(enterX)
		cs.slide.Set(0)
	}
	// Its coming in moves the cover itself, which is what is clicked, dragged
	// and found.
	wrap.Style(ui.LivePose(func() s.Transform {
		if cs.slide == nil {
			return s.Transform{}
		}
		return s.Transform{X: cs.slide.Get()}
	}))
	if draggable {
		wrap.Draggable(cs.off, ui.DraggableOptions{
			Axis: s.Horizontal,
			Snap: func(p ui.Point) ui.Point {
				switch {
				case p.X < -size*0.4:
					fling(1)
				case p.X > size*0.4:
					fling(-1)
				default:
					return ui.Point{}
				}
				return cs.off.Peek()
			},
			Animation: coverSwing,
			Dragging:  cs.drag,
		})
		if entering {
			cs.off.Set(ui.Point{})
		}
		// Two fingers swiping across the trackpad move it as a drag does.
		wrap.OnScroll(func(ev ui.ScrollEvent) bool {
			if !ev.Precise || cs.flung != 0 {
				return false
			}
			if ev.Momentum {
				if cs.swipe != 0 {
					a.letSwipeGo(size, fling)
				}
				return cs.decided
			}
			if cs.swipe == 0 && math.Abs(float64(ev.DX)) <= math.Abs(float64(ev.DY)) {
				return false
			}
			cs.decided = false
			cs.swipe -= ev.DX
			cs.swipeAt = c.Now()
			cs.off.Set(ui.Point{X: rubber(cs.swipe, size)})
			// A swipe is a run of scrolls: it is let go once they stop.
			a.letSwipeGoSoon(c, size, fling)
			return true
		})
		if cs.swipe != 0 {
			a.letSwipeGoSoon(c, size, fling)
		}
	}

	at := cs.off.Peek()
	// Gone: the next cover comes in from the other side, and the song
	// changes with it. The view is made once, so the cover watches where
	// it was flung to rather than being built again to see it.
	ui.Watch(cs.off.Get, func(p, _ ui.Point) {
		if cs.flung == 0 || math.Abs(float64(p.X)) < float64(far)*0.97 {
			return
		}
		dir := cs.flung
		cs.flung, cs.gen, cs.enter = 0, cs.gen+1, float32(dir)*far
		if dir > 0 {
			pl.Next()
		} else {
			pl.Prev()
		}
		a.touch()
	})

	// It tilts toward the pointer, and swings as it is dragged.
	wrap.OnPointerMove(func(x, y float32) { cs.pos.Set(ui.Point{X: x, Y: y}) })
	wrap.OnHover(cs.over.Set)
	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	lean := func() (tx, ty float32) {
		if c.Preferences().ReduceMotion {
			return 0, 0
		}
		pos := cs.pos.Get()
		if cs.over.Get() && !cs.drag.Get() {
			return clamp1(pos.X/size*2 - 1), clamp1(pos.Y/size*2 - 1)
		}
		return 0, 0
	}
	if cs.ry == nil {
		cs.ry = ui.AnimateTo(func() float32 {
			tx, _ := lean()
			return tx*7 + clamp1(cs.off.Peek().X/size)*16
		}, tilt)
		cs.rx = ui.AnimateTo(func() float32 {
			_, ty := lean()
			return -ty * 7
		}, tilt)
		cs.shine = ui.AnimateTo(func() float32 {
			if cs.over.Get() && !c.Preferences().ReduceMotion {
				return 1
			}
			return 0
		}, ui.Animation{Duration: 300 * time.Millisecond})
		cs.gx = ui.AnimateTo(func() float32 {
			pos := cs.pos.Get()
			return pos.X
		}, tilt)
		cs.gy = ui.AnimateTo(func() float32 {
			pos := cs.pos.Get()
			return pos.Y
		}, tilt)
		// The cover breathes: smaller while paused, a little nearer under
		// the pointer.
		cs.scale = ui.AnimateTo(func() float32 {
			v := float32(1)
			if !a.playing.Get() {
				v = 0.88
			}
			if cs.over.Get() {
				v *= 1.02
			}
			return v
		}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
	}
	over := cs.over.Get()
	if over || cs.drag.Get() {
		wrap.Style(s.Cursor(s.CursorGrab))
	}
	// Flying off, it fades.
	if f := float32(math.Abs(float64(at.X))) / far; f > 0.01 {
		wrap.Style(s.Opacity(1 - 0.85*min(f, 1)))
	}

	wrap.Children(func() {
		box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(16),
			s.Shadow(s.BoxShadow{X: 0, Y: 30, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}),
			// In depth only while tilted: flat, it draws as an image does.
			ui.LivePose(func() s.Transform {
				return s.Transform{Scale: cs.scale.Get() * cs.zoom(size), RotateX: cs.rx.Get(), RotateY: cs.ry.Get(), Perspective: 900}
			}),
		)
		in := artIn(box, bitmap(art))
		if in < 1 {
			box.Style(s.Background(white.Alpha(0.08)))
		}
		box.Children(func() {
			if tr.Album.PicURL == "" || (art != nil && art.failed) {
				// Nothing to show: a note in the middle, so the space still
				// reads as the song's cover.
				coverNote(white.Alpha(0.20), 20)
			}
			artImage(bitmap(art), 16, in)
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
				shine := cs.shine.Peek()
				if shine <= 0.01 {
					return
				}
				glareShader().Draw(p, r, shader.Options{Radius: 16, Uniforms: map[string]any{
					"Center": [2]float32{cs.gx.Peek(), cs.gy.Peek()}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * shine,
				}})
				p.RepaintNext()
			})
		})
	})
}

// letSwipeGoSoon lets a trackpad's swipe go once no more of it comes, a
// swipe being a run of scrolls whose end is their silence. Later scrolls
// push it back, by counting: only the last one's wait is the end.
func (a *app) letSwipeGoSoon(c *ui.Context, size float32, fling func(int)) {
	cs := &a.npCoverState
	cs.swipeGen++
	gen := cs.swipeGen
	c.After(swipeRest, func() {
		if cs.swipeGen != gen || cs.swipe == 0 {
			return
		}
		a.letSwipeGo(size, fling)
	})
}

// letSwipeGo ends a trackpad's swipe: flung if it went far enough,
// springing back if not.
func (a *app) letSwipeGo(size float32, fling func(int)) {
	cs := &a.npCoverState
	switch {
	case cs.swipe < -size*0.3:
		fling(1)
	case cs.swipe > size*0.3:
		fling(-1)
	default:
		cs.off.Set(ui.Point{})
	}
	cs.swipe, cs.decided = 0, true
}

// stepDir tells which way the play order went from from to to, of n
// songs: 1 on, -1 back, around its end as Next and Prev go.
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber holds a swipe's travel back past where it would fling, as a
// drag past an edge.
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
