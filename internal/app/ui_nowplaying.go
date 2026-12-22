package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

var white = mygostyle.RGB(255, 255, 255)

var npSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.08}}

// npSettle is how long Now Playing takes to come or go, its spring at rest.
const npSettle = 600 * time.Millisecond

// npSwipe is how far down a phone's Now Playing shows, dragged: far enough
// down, or flicked, and it goes, as a sheet does.
type npSwipe struct {
	offset *ui.Signal[ui.Point]
	drag   *ui.Signal[bool]
}

// npCloseAt is how far down a phone drags Now Playing before it closes: a
// third of the view, so that a short nudge springs back.
func npCloseAt(h float32) float32 { return max(h*0.34, 120) }

// npPhase is Now Playing as the views follow it: whether it was opened, and
// whether its spring has come to rest since.
type npPhase struct {
	open    bool
	settled bool
}

// setNowPlaying opens or closes Now Playing. The 1.0 view runs once, so the
// field alone would leave the layer over the pages showing as it was: the
// layer follows npSig in a ui.DynamicOn, the pages a ui.Show, and the phase
// work runs through followNowPlaying.
//
// Closing one that is already closed takes settled back to false, which on its
// own reads as "on its way out": the layer builds and shows the whole of Now
// Playing until a spring says otherwise. Every page opened closes it first, so
// that was a player rising over each page — and once the listener had opened
// the player for real, over every page after that too. npLeaving is what the
// layer goes by instead: only a player that was open is on its way out, so
// closing one that is already closed shows nothing.
//
// The phase still changes, though: a page opened is built as it is shown, and
// the player bar under it with what plays by then.
//
// followNowPlaying runs the phase work once for the window and whenever the
// phase changes. It is a Watch rather than part of a view that is built anew:
// the pages under Now Playing and the shell around them stay built across
// the phase, so nothing else would read the change.
func (a *app) followNowPlaying() {
	if a.npSig == nil {
		return
	}
	ui.Watch(a.npSig.Get, func(_, _ npPhase) { a.npState() })
}

// pagesCovered reports whether Now Playing is open and at rest over the
// pages, so that what is under it can be left unbuilt. On a phone a view
// held clear of the top by a finger still shows the page beneath.
func (a *app) pagesCovered() bool {
	ph := a.npSig.Get()
	if !ph.open || !ph.settled || a.pl.Current() == nil || !a.nowPlaying {
		return false
	}
	if a.phone && a.npSwipe.offset != nil && a.npSwipe.offset.Get().Y > 0 {
		return false
	}
	return true
}

func (a *app) setNowPlaying(on bool) {
	a.nowPlaying = on
	if a.npSig == nil {
		return
	}
	if on {
		a.npOpened, a.npLeaving = true, false
	} else {
		a.npLeaving = a.npSig.Peek().open
	}
	phase := npPhase{open: on}
	if a.npSig.Peek() == phase {
		return
	}
	a.npSig.Set(phase)
}

// syncNowPlaying brings npSig in step with the field, for a change made
// without setNowPlaying: once a page has been shown, the signal is what the
// views follow, and a handler that only wrote the field would show nothing.
func (a *app) syncNowPlaying() {
	if a.npSig == nil {
		return
	}
	if a.npSig.Peek().open != a.nowPlaying {
		a.setNowPlaying(a.nowPlaying)
	}
}

// setPane chooses the pane Now Playing shows, and has the view build it: the
// 1.0 view runs once, so the panes are made in a ui.DynamicOn that follows
// npPaneSig, and the field alone would leave the last pane showing.
func (a *app) setPane(i int) {
	a.npPane = i
	if a.npPaneSig == nil {
		return
	}
	if a.npPaneSig.Peek() == i {
		return
	}
	a.npPaneSig.Set(i)
}

// syncPane brings npPaneSig in step with the field, for a pane chosen without
// setPane: a page that set it as it opened, or a test.
func (a *app) syncPane() {
	if a.npPaneSig == nil {
		return
	}
	if a.npPaneSig.Peek() != a.npPane {
		a.npPaneSig.Set(a.npPane)
	}
}

// npKey is what Now Playing's layer is built for: whether it is open, and
// which pane it shows.
type npKey struct {
	open bool // whether it is open, not whether it has come to rest: a
	// build at rest would take a drag of the cover out of the finger
	pane int
	v    int // what the panes show, as it arrives
	// dark is the appearance it is drawn in, which makes it anew: the colors
	// it reads while building would otherwise be the ones it opened in.
	dark bool
	// shell is what plays, as the player's Changed tells it: the layer reads
	// the song as it builds, so without this it goes on showing the one it
	// was opened with — through the next song, and the one after that — until
	// something else makes it anew.
	shell int
}

// npState reports whether Now Playing is open and whether it has come to
// rest, open or closed, and does what a change of that asks once. It is called
// as the views that follow it build, which is once per change of npSig.
func (a *app) npState() (open, settled bool) {
	c := ui.Current()
	a.syncNowPlaying()
	a.syncPane()
	open = a.nowPlaying && a.pl.Current() != nil
	now := c.Now()
	phase := a.npSig.Peek()
	if open != a.npOpen {
		a.npOpen, a.npChangedAt = open, now
		if open {
			// Each time Now Playing opens it starts on the cover; the
			// listener swipes left if they want the lyrics, or drags it
			// down to close it.
			a.npPager.Set(0)
			a.npSwipe = npSwipe{}
		}
		// A build once it is at rest: to stop painting what it covers, or
		// itself once gone.
		c.After(npSettle, func() { a.redraw() })
		// The window buttons light over its dark backdrop, and as the
		// theme over the pages (Windows).
		if a.win != nil {
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
		// Now Playing is the one place the phone gives the whole screen to
		// the music: the system bars go away, so the artwork reaches the
		// physical edges and nothing sits over it. They come back the moment
		// the view closes, with the icons following the page below — a light
		// page needs dark icons, or they vanish into it. On a desktop these
		// calls are no-ops.
		if a.phone {
			style := mygo.BarStyleAuto
			if open {
				style = mygo.BarStyleLight
			}
			// Asked once per change: the system bar is another process's
			// view, and setting it every frame of the animation is waste.
			if style != a.barStyle || open != a.barHidden {
				a.barStyle, a.barHidden = style, open
				setSystemBars(style, open)
				// The system stack draws its own title bar over the app's
				// window (Android's toolbar, iOS's navigation bar). Hiding
				// the status bar alone leaves that strip of white above the
				// player, so take it out of the native layout too.
				setImmersive(open)
			}
		}
	}
	settled = phase.settled
	if !settled {
		// The call that follows settled=false is the one that says it: what
		// the views hold once the spring is at rest is built then, and what
		// it covered stops being built at all.
		c.After(npSettle, func() { a.settleNowPlaying() })
	}
	a.npRest = settled
	a.syncPhoneNavBar(open)
	return open, settled
}

// settleNowPlaying says Now Playing has come to rest, open or closed, after
// the spring that took it there.
func (a *app) settleNowPlaying() {
	if a.npSig == nil {
		return
	}
	a.npLeaving = false
	phase := a.npSig.Peek()
	if phase.settled {
		return
	}
	a.npSig.Set(npPhase{open: phase.open, settled: true})
}

// nowPlayingLayer holds Now Playing over the whole window, rising into
// view as it opens and sinking away as it closes. The layer moves itself,
// staying on top all the way, rather than leaving as an exit transition
// would, under the rest of the window: that would show it going over the
// sidebar's material while the page above it hid it at once. Its pose
// moves it in frames that only paint, building nothing.
//
// It is built in the window's Overlay, not in its root: the root keeps its
// content inside the phone's bars and cutout, which left Now Playing
// starting below the status bar and stopping above the home indicator,
// with the window's own colour showing above and below as two stripes. In
// the Overlay it fills the screen — what a player looks like — while the
// chevron and the transport keep clear of the bars by reading SafeArea.
func (a *app) nowPlayingLayer() {
	c := ui.Current()
	ui.Overlay(func() {
		ui.DynamicOn(func() npKey {
			return npKey{open: a.npSig.Get().open, pane: a.npPaneSig.Get(), v: a.dataSig.Get(), dark: c.Theme().Dark, shell: a.shellSig.Get()}
		}, func(npKey) {
			layer := ui.Box().Key("now-playing-layer").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
				// Closed and at rest, or not on its way out: nothing to
				// paint, the window under it showing through.
				mygostyle.Dynamic(func() mygostyle.Attr {
					ph := a.npSig.Get()
					if !ph.open && (ph.settled || !a.npLeaving) {
						return mygostyle.Of(mygostyle.Invisible(true))
					}
					return mygostyle.Of()
				}))
			// It rises from below as it opens, and sinks back as it closes: the
			// pose it starts and leaves at, so that a layer made again plays it.
			away := mygostyle.Pose(mygostyle.Transform{Y: 60})
			layer.Style(mygostyle.Enter(away), mygostyle.Exit(away), ui.Animate(&ui.Transition{Pose: true, Animation: npSpring}))
			// Open, or on its way out: the window under it takes the clicks.
			layer.PassThrough(func() bool { return !a.npSig.Get().open })
			// Its view is built while it shows or moves, and not once it has
			// gone: it would cost each frame of the pages under it as much
			// again as they do.
			ui.Show(func() bool {
				ph := a.npSig.Get()
				return (ph.open || (!ph.settled && a.npLeaving)) && a.pl.Current() != nil
			}, func() { a.nowPlayingView() })
			ui.Watch(func() bool {
				ph := a.npSig.Get()
				return !ph.open && ph.settled
			}, func(closed, _ bool) {
				if closed {
					a.queueAt, a.wallState.track = -1, 0
				}
			})
		})
	})
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	c := ui.Current()
	a.refreshPalette()
	pl := a.pl
	tr := pl.Current()
	size := c.Size().Get()
	w, h := size.Width, size.Height
	art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	// The colors stay the last song's while its cover loads, rather than
	// going gray between the two.
	shown := art
	if art == nil && tr.Album.PicURL != "" {
		shown = a.npArt
	}
	a.npArt = shown
	tint := mygostyle.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)

	root := ui.Box().Key("now-playing").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(mygostyle.Hex("#0b0b0d")), mygostyle.TextColor(white))
	// The pointer is over the view whenever it is in the window. A phone
	// has no pointer to hover: there, the close chevron and the pane tabs
	// stay shown, or a listener could neither leave Now Playing nor reach
	// the lyrics or the queue.
	pointerIn := hoveredBy(root)
	if a.phone {
		pointerIn.Set(true)
	}
	root.Children(func() {
		a.backdrop(shown, tint)
		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		col := ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0))
		col.Children(func() { a.nowPlayingBody(tr, art, accent, w, h, pointerIn) })
		// The finger finds the drag here, inside the pages: a press on a
		// button hands the drag to what holds it, and the drag across the
		// pages is the pager's, along the other way.
		if a.phone {
			a.swipeDown(col, h)
		}
	})
	// A finger drags the view down to close it, as a sheet: far enough down,
	// or flicked, and it goes. Given after what it holds, so that a drag it
	// does not use — one going across the pages — is still theirs.
	if a.phone {
		a.npPhoneSheets(tr)
	}
	a.songFrames()
}

// songFrames moves what the position moves: the stage's words, the line the
// lyrics light, and the glide that brings it to a third of the way down. The
// 1.0 view is built once, so a position read as it builds would stay where it
// was; these are read again as the song plays, and the pane rebuilt.
//
// It is a chain of unhurried steps, not a loop that runs every frame: a word
// springs in over half a second and the lyrics brighten a word at a time,
// which read the same at a low frame rate, while the long spaces between
// words ask for nothing at all. A paused song asks for nothing either. This
// keeps a player left open, or a still stage between lines, from spending
// sixty frames a second on a picture that does not move.
//
// The view that starts a chain is made again whenever the pane, the data or
// the appearance changes, and the timers a chain sets are the engine's, which
// a view made again does not take back. So each chain carries the number of
// the view that started it, and stops when that is no longer the current one:
// otherwise every pane switched to would leave a chain of its own running
// until the song stopped, as many times over as the panes were switched.
func (a *app) songFrames() {
	if a.npTick == nil {
		return
	}
	c := ui.Current()
	a.songChain++
	chain := a.songChain
	var tick func()
	tick = func() {
		if chain != a.songChain {
			return
		}
		if !a.nowPlaying || a.pl == nil || a.pl.Current() == nil || !a.pl.Playing() {
			return
		}
		a.npTick.Set(a.npTick.Peek() + 1)
		a.stepLyrics()
		// How soon the picture changes again: a word coming in wants the
		// next frame, a drifting line a few a second, a gap none until the
		// next word is due.
		wait := a.stageFrameWait()
		c.After(wait, tick)
	}
	// The watch runs as it is made, so a view made while the song plays
	// starts its chain at once, and one made while it is paused starts none.
	// The watch belongs to the view and goes with it; the chain it starts
	// outlives neither the view nor the song.
	ui.Watch(a.playing.Get, func(on, _ bool) {
		if chain != a.songChain {
			return
		}
		if on {
			tick()
		}
	})
}

// stageFrameWait is the soonest the frame chain needs to run again: the
// lyrics still gliding to their line, or the stage's next word. Between the
// two, the longer wait wins, so neither is kept waiting.
//
// A wait of no time is a wait of a frame: a timer due at once is run by the
// frame it was set in, so a chain asking for none would run itself without
// end, and the window would never be drawn again.
func (a *app) stageFrameWait() time.Duration {
	wait := time.Hour
	if a.lyricGlide.on {
		wait = songFrame
	}
	if a.npPane == paneStage || a.npPane == paneWall {
		lines, _ := a.pl.Lyrics()
		lead := 80 * time.Millisecond
		if a.settings.StageStyle == "tilt" {
			lead = tiltLead
		}
		if w := stageWait(lines, lyrics.Index(lines, a.pl.Position()), a.pl.Position(), lead); w < wait {
			wait = w
		}
	}
	if wait == time.Hour {
		return 250 * time.Millisecond
	}
	return max(wait, songFrame)
}

// songFrame is the soonest the chain that follows the song asks for a frame
// again: a word springing in, or the lyrics gliding, move a frame at a time.
const songFrame = 16 * time.Millisecond

// stepLyrics brings the line lit, and the glide of the lines to it, in step
// with the position.
func (a *app) stepLyrics() {
	lines, _ := a.pl.Lyrics()
	if len(lines) > 0 {
		if cur := lyrics.Index(lines, a.pl.Position()); cur != a.lyricCur.Peek() {
			a.lyricCur.Set(cur)
		}
	}
	a.lyricGlide.step(a.lyricScroll, a.pixelScale)
}

// npSheet is what the phone's sheets over Now Playing are painted in, the
// bar a comment is written in among them, which has to match the sheet it
// lies on rather than the backdrop behind it.
var npSheet = mygostyle.Hex("#0b0b0d")

// npPhoneSheets are the queue and the comments as sheets over the cover,
// rather than a page of their own: a finger keeps the song in sight while
// it reads what comes next, and the sheet brings its grabber, its drag down
// and Android's back key, which a page of the pager none of.
//
// Each rests at one detent, high: a sheet lays what it holds out at its
// tallest detent and shows the top of it at a lower one, so a list in a
// sheet of two left its last rows below the window however far it was
// scrolled, and the composer of the comments out of sight with them.
func (a *app) npPhoneSheets(tr *netease.Track) {
	dark := npSheet
	mobile.Sheet(a.npQueueOpen, mobile.SheetOptions{
		Detents:    []float32{0.92},
		Background: dark,
		Label:      "待播清单",
	}, func() {
		// The sheet is over the view, not in it: the view's white text
		// does not reach here, so the pane says it again.
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.TextColor(white)).Children(func() {
			ui.Row().Style(mygostyle.Height(34), mygostyle.Padding(0, 12, 0, 12), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Text("待播清单").Style(mygostyle.FontSize(16), mygostyle.FontWeight(700))
				ui.Spacer()
				ui.Textf("%d 首", len(a.pl.Queue())).Style(mygostyle.FontSize(12), mygostyle.TextColor(white.Alpha(0.5)))
			})
			a.queuePane()
		})
	})
	mobile.Sheet(a.npCommentsOpen, mobile.SheetOptions{
		Detents:    []float32{0.92},
		Background: dark,
		Label:      "评论",
	}, func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.TextColor(white)).Children(func() { a.commentsPane(tr) })
	})
}

// swipeDown lets a finger drag the phone's Now Playing down to close it, as
// a sheet: released past halfway to npCloseAt, or flicked down, and it goes.
// The panes that scroll keep their scrolls, since the finger finds a scroll
// that moves the way it does before it finds the view.
func (a *app) swipeDown(root ui.Element, h float32) {
	sw := &a.npSwipe
	if sw.offset == nil {
		sw.offset, sw.drag = ui.NewSignal(ui.Point{}), ui.NewSignal(false)
	}
	closeAt := npCloseAt(h)
	root.Draggable(sw.offset, ui.DraggableOptions{
		Axis:     mygostyle.Vertical,
		Bounds:   &ui.Rect{H: closeAt},
		Snap:     ui.Nearest(ui.Point{}, ui.Point{Y: closeAt}),
		Dragging: sw.drag,
	})
	// Released past closeAt it snaps the rest of the way, over frames: the
	// offset is followed rather than read here, since the view is built once
	// and the drag that ends it comes after.
	ui.Watch(sw.offset.Get, func(off ui.Point, _ ui.Point) {
		if off.Y >= closeAt && !sw.drag.Peek() {
			a.setNowPlaying(false)
		}
	})
}
func (a *app) nowPlayingBody(tr *netease.Track, art *artwork, accent mygostyle.Color, w, h float32, pointerIn *ui.Signal[bool]) {
	pl := a.pl
	a.commentsFor(tr)
	// An episode has what it is about and its captions in place of lyrics;
	// a song, lyrics in place of those.
	switch program := tr.ProgramID != 0; {
	case program && a.npPane == paneWall:
		a.npPane = paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage):
		a.npPane = paneProgram
		if a.captionsOn() {
			a.npPane = paneCaptions
		}
	case program && a.npPane == paneCaptions && !a.captionsShown():
		a.npPane = paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions):
		a.npPane = a.lyricsPaneChosen()
	case (tr.Local() || tr.Cloud) && a.npPane == paneComments:
		// A file of the listener's own has no comments to read.
		a.npPane = a.lyricsPaneChosen()
	}
	// The panes are followed as a signal, and what plays may have narrowed
	// the one asked for: the view builds the pane this says.
	a.syncPane()
	// A phone shows the queue as a sheet over the cover rather than as a
	// pane, so whether the queue shows is not only what the pane says:
	// reading it as hidden reset its place every frame, and scrolling it
	// went back to the song playing as the finger lifted.
	if a.npPane != paneQueue && !(a.phone && a.npQueueOpen.Get()) {
		a.queueAt = -1
	}
	if a.npPane != paneWall {
		a.wallState.track = 0
	}
	{
		// The top strip drags the window; the chevron closes the view,
		// showing only while the pointer is in the window, as the pane tabs do.
		// On a phone it also fills the safe area above the content, so the
		// chevron clears the status bar and any cutout.
		safeTop := float32(0)
		if a.phone {
			top, _, _, _ := safeArea()
			safeTop = top
		}
		ui.Row().Style(mygostyle.Height(topBar()+safeTop), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center)).DragWindow().Children(func() {
			ui.Box().Style(mygostyle.Padding(safeTop, 0, 0, 0)).Children(func() {
				reveal(ui.Box().Key("close-reveal"), pointerIn).Children(func() {
					iconButton(iconDown, 22, white.Alpha(0.7), "关闭").OnClick(func() {
						a.setNowPlaying(false)
					})
				})
			})
		})
		if a.npPane == paneStage {
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot. A phone has the row of icons
			// over it, the style button in its corner.
			if a.phone {
				a.npPhoneTabs()
				ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(topBar()+safeTop), mygostyle.Right(6), mygostyle.Height(npTabsHeight+20), mygostyle.Direction(mygostyle.Horizontal), mygostyle.Align(mygostyle.Center)).Children(func() {
					a.stageStyleButton()
				})
			} else {
				reveal(a.npTabsRow(w), pointerIn).Children(func() {
					a.paneTabs()
					a.stageStyleButton()
				})
			}
			a.stage(tr, accent)
			a.stageBar(tr, art, accent)
			return
		}
		if a.npPane == paneWall {
			// The wall takes the whole view too, under the song playing: a
			// grid the finger scrolls on a phone, a wall the pointer drags
			// on the desktop.
			if a.phone {
				a.npPhoneWall(tr, art, accent, w, h)
			} else {
				a.wallPane(tr, art, accent, w, h, pointerIn)
			}
			return
		}

		if a.phone {
			// A phone shows the cover first and the lyrics a swipe away:
			// two pages the finger turns, rather than two cramped columns.
			a.npPhonePages(tr, art, accent, w, h)
			return
		}

		// The desktop shows two columns: the cover beside the pane, with
		// a gutter between them. A phone left above, so there is no phone
		// case to handle here any more — its pages are turned, not placed.
		gap := float32(72)
		side := float32(math.Min(float64(w)*0.36, 440))
		// The cover leaves room above it for the tabs, starting as far
		// under them as the wall's song does.
		coverSize := min(side, h-436)
		// The column is as wide as the cover, for the cover, what plays
		// and the tabs over it to start at one edge, but wide enough for
		// the controls.
		side = max(coverSize, 280)
		padX := a.npSideX(w)
		reveal(a.npTabsRow(w), pointerIn).Children(func() { a.paneTabs() })
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Padding(0, padX, 44, padX), mygostyle.Gap(gap), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			var coverTop float32
			ui.Column().Style(mygostyle.Width(side), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(0)).Children(func() {
				coverTop = ui.Box().Key("cover-top").Style(mygostyle.Height(0)).LayoutBounds().Y
				a.npCover(tr, art, coverSize, true)

				ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Margin(36, 0, 18, 0)).Children(func() {
					ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(4)).Children(func() {
						if r := pl.Radio(); r != "" {
							a.radioChip(r)
						}
						ui.Text(tr.Name).Style(mygostyle.FontSize(22), mygostyle.FontWeight(700), mygostyle.LetterSpacing(-0.3), mygostyle.SingleLine(true))
						a.artistLinks(tr, white.Alpha(0.6), white, true).Style(mygostyle.FontSize(15), mygostyle.SingleLine(true))
					})
					// A file of the listener's own has no heart: KuGou, which
					// keeps the likes, knows nothing of it.
					if !tr.Local() && !tr.Cloud {
						a.likeButton(tr, 22, white.Alpha(0.7))
					}
					a.songMenu(tr, 22, white.Alpha(0.7)).Style(mygostyle.Margin(0, -8, 0, 0))
				})
				a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
				// As tall with the quality's badge as without it: the badge goes
				// while the next song loads, and the column would move with it.
				ui.Row().Style(mygostyle.Height(16), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Text(a.timeLabel(pl.Position)).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
					ui.Spacer()
					qualityBadge(pl.Stream())
					ui.Spacer()
					ui.Text(a.negativeTimeLabel(func() time.Duration { return pl.Duration() - pl.Position() })).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
				})
				ui.Box().Style(mygostyle.Margin(14, 0, 18, 0)).Children(func() {
					a.transport(white, white.Alpha(0.45), accent, 28)
				})
				ui.Row().Style(mygostyle.Justify(mygostyle.Center)).Children(func() {
					a.volumeSlider(white.Alpha(0.7), white.Alpha(0.18), 180)
				})
			})

			pane := ui.Column().Key("pane").Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0))
			pane.Children(func() {
				// The pane starts level with the cover beside it, but below the
				// tabs, which start level with the pane's top: they come and go
				// with the pointer, so they sit out of the flow, never over it.
				b := pane.LayoutBounds()
				if b.H > 0 && coverTop > 0 {
					// Set once laid out: the box below reads it, and the pane
					// moves on the frame after, until it settles.
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop.Peek() {
						a.npPaneTop.Set(top)
					}
				}
				ui.Box().Style(mygostyle.Height(a.npPaneTop))
				switch a.npPane {
				case paneLyrics:
					a.lyricsPane(tr, h)
				case paneComments:
					a.commentsPane(tr)
				case paneProgram:
					a.programPane(tr)
				case paneCaptions:
					a.captionsPane(tr, h)
				default:
					a.queuePane()
				}
			})
		})
	}
}

// npPhonePages is the phone's Now Playing: the cover fills the first page,
// and the pane (lyrics by default) the second. A finger swipes left for the
// lyrics and right back to the cover; the icons above and the two buttons
// under the controls open a pane on the second page directly.
func (a *app) npPhonePages(tr *netease.Track, art *artwork, accent mygostyle.Color, w, h float32) {
	// A pane chosen by a tab or a shortcut opens on the second page. Apply
	// it here, before PageView builds: setting the page from inside a tap,
	// while PageView is mid-build, gets undone when its offset settles.
	if a.npGotoPane {
		a.npGotoPane = false
		a.npPager.Set(1)
	}
	if p := a.npPager.Peek(); p < 0 || p > 1 {
		a.npPager.Set(0)
	}
	a.npPhoneTabs()
	ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0)).Children(func() {
		mobile.PageView(a.npPager, 2, func(i int) {
			if i == 0 {
				a.npPhoneCoverPage(tr, art, accent, w, h)
				return
			}
			// The second page is the lyrics, which costs the whole song to
			// build; while the player is still rising it would stutter the
			// slide for a page no one has swiped to yet. It builds on the
			// frame the player settles, before a thumb can reach it — a Show
			// follows that, where a plain field read would have been read
			// once, as the page was first built empty.
			ui.Show(func() bool { return a.npSig.Get().settled }, func() { a.npPhonePanePage(tr, h) })
		}).Style(mygostyle.Grow(1)).Style(mygostyle.Basis(0))
		// Two pages, but nothing said a second one existed: the dots follow
		// the swipe so the lyrics page is discoverable.
		mobile.PageDots(a.npPager, 2)
	})
}

// npPhoneTabs is the row of icons that chooses what the phone's Now Playing
// shows: the panes' names do not fit across a phone, so their icons stand
// for them, the chosen one lit. The row is above the pages, in the flow, so
// that it holds still while a finger turns from the cover to the lyrics.
func (a *app) npPhoneTabs() {
	ui.Row().Key("np-phone-tabs").Style(mygostyle.Height(npTabsHeight+20), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
		for _, t := range a.npTabs() {
			a.npPhoneTab(t.pane, t.label)
		}
	})
}

func (a *app) npPhoneTab(pane int, label string) {
	b := ui.ButtonBase().Key(pane).Style(mygostyle.Width(38), mygostyle.Height(38)).Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Radius(19)).FocusRing(false).Label(label)
	// The queue and the comments are sheets rather than pages, so a tab
	// lights for the sheet it opened, not for a page that is shown.
	lit := func() bool {
		switch pane {
		case paneQueue:
			return a.npQueueOpen.Get()
		case paneComments:
			return a.npCommentsOpen.Get()
		}
		return a.npPane == pane
	}
	bg := func() mygostyle.Color {
		if lit() {
			return white.Alpha(0.14)
		}
		return mygostyle.Transparent
	}
	fg := func() mygostyle.Color {
		if lit() {
			return white
		}
		return white.Alpha(0.55)
	}
	b.Style(mygostyle.Background(bg), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}))
	b.Children(func() {
		ui.Icon(paneIcon(pane)).Style(mygostyle.Width(18), mygostyle.Height(18)).Style(mygostyle.TextColor(fg), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}))
	})
	b.OnClick(func() {
		a.choosePane(pane)
	})
}

// paneIcon is the icon that stands for a pane on a phone.
func paneIcon(pane int) *ui.SVG {
	switch pane {
	case paneLyrics:
		return iconLyrics
	case paneStage:
		return iconWave
	case paneComments:
		return iconComment
	case paneProgram:
		return iconNote
	case paneCaptions:
		return iconCaptions
	case paneWall:
		return iconGrid
	}
	return iconQueue
}

// npPhoneCoverPage is the first page: the artwork, what plays, and all the
// controls, including the two buttons that open the comments and the queue.
// npCoverControls is the song's name, progress, transport and shortcuts —
// everything on a phone's cover page but the cover itself. It is shared by
// the upright (stacked) and landscape (beside the cover) layouts so the two
// keep the same controls.
func (a *app) npCoverControls(tr *netease.Track, accent mygostyle.Color) {
	pl := a.pl
	ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Margin(24, 0, 14, 0)).Children(func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(4)).Children(func() {
			if r := pl.Radio(); r != "" {
				a.radioChip(r)
			}
			ui.Text(tr.Name).Style(mygostyle.FontSize(22), mygostyle.FontWeight(700), mygostyle.LetterSpacing(-0.3), mygostyle.SingleLine(true))
			a.artistLinks(tr, white.Alpha(0.6), white, true).Style(mygostyle.FontSize(15), mygostyle.SingleLine(true))
		})
		if !tr.Local() && !tr.Cloud {
			a.likeButton(tr, 22, white.Alpha(0.7))
		}
		a.songMenu(tr, 22, white.Alpha(0.7)).Style(mygostyle.Margin(0, -8, 0, 0))
	})
	a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
	ui.Row().Style(mygostyle.Height(16), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Text(a.timeLabel(pl.Position)).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
		ui.Spacer()
		qualityBadge(pl.Stream())
		ui.Spacer()
		ui.Text(a.negativeTimeLabel(func() time.Duration { return pl.Duration() - pl.Position() })).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
	})
	ui.Box().Style(mygostyle.Margin(14, 0, 10, 0)).Children(func() {
		a.transport(white, white.Alpha(0.45), accent, 28)
	})
	// Under the controls: the shortcuts a listener reaches for. A
	// file of the listener's own has no comments to read, so it gets
	// only the queue here (matching the tabs at the top). They keep their
	// height even where the page is a little short of what it holds: a
	// squeezed button is one no thumb can find.
	ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.NoShrink(true), mygostyle.Margin(8, 0, 0, 0)).Children(func() {
		if !tr.Local() && !tr.Cloud {
			a.npPaneShortcut("np-comments", iconComment, "评论", paneComments)
		}
		a.npPaneShortcut("np-queue", iconQueue, "歌曲列表", paneQueue)
	})
}

func (a *app) npPhoneCoverPage(tr *netease.Track, art *artwork, accent mygostyle.Color, w, h float32) {
	safeLayout(func() { a.npPhoneCoverPageBody(tr, art, accent, w, h) })
}

func (a *app) npPhoneCoverPageBody(tr *netease.Track, art *artwork, accent mygostyle.Color, w, h float32) {
	padX := a.npSideX(w)
	// Full screen: the backdrop runs under the home indicator, and the
	// transport keeps clear of it, as the top clears the status bar.
	_, _, safeBottom, _ := safeArea()

	// A phone held sideways is short but wide: stacking the cover above the
	// controls would run them off the bottom. Put the cover beside them
	// instead, the way the desktop does, so the page fits the short height.
	if a.inLayout(layoutTablet) {
		cover := min(h*0.66, w*0.36)
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Padding(0, padX, 16+safeBottom, padX), mygostyle.Gap(20), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Box().Style(mygostyle.Width(cover), mygostyle.NoShrink(true)).Children(func() {
				a.npCover(tr, art, cover, false)
			})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0)).Children(func() {
				a.npCoverControls(tr, accent)
			})
		})
		return
	}

	// The page under the strip of icons: the view, less the safe areas it
	// keeps clear of, that strip, and the dots under the pages. Counting
	// from the view's own height instead left a phone with a status bar and
	// a home indicator — a 360×640 one, say — with the two shortcuts under
	// the transport squeezed to a sliver, and on 320×568 to nothing at all.
	top, _, safeBottom, _ := safeArea()
	pageH := h - (topBar() + top) - (npTabsHeight + 20) - npDotsHeight
	// The controls under the cover keep their height; the cover takes what
	// the page has over.
	room := pageH - npCoverFoot - safeBottom - npControlsHeight
	cover := max(min(w-2*padX, h*0.42, room), npCoverMin)
	ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Padding(0, padX, 24+safeBottom, padX), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(0)).Children(func() {
		ui.Row().Style(mygostyle.Justify(mygostyle.Center)).Children(func() {
			// Dragging the cover would fight the page swipe, so the phone's
			// cover is not draggable: tracks change with the transport below.
			// A finger can still pinch or double-tap it to look closer.
			mobile.Zoomable(a.npZoom, mobile.ZoomOptions{Max: 3}, func() {
				a.npCover(tr, art, cover, false)
			}).Key("np-zoom")
		})
		a.npCoverControls(tr, accent)
	})
}

// npPaneShortcut is one of the buttons under the transport that opens a pane
// on the phone's second page.
func (a *app) npPaneShortcut(key string, icon *ui.SVG, label string, pane int) {
	b := ui.ButtonBase().Key(key).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Gap(8), mygostyle.Padding(9, 18), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(white.Alpha(0.08)), mygostyle.TextColor(white.Alpha(0.85))).FocusRing(false).Label(label + "按钮")

	b.Style(mygostyle.Hover(mygostyle.Background(white.Alpha(0.16))), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}))
	b.Children(func() {
		ui.Icon(icon).Style(mygostyle.Width(16), mygostyle.Height(16))
		ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.SingleLine(true))
	})
	b.OnClick(func() {
		a.choosePane(pane)
	})
}

// npPhonePanePage is the second page: whatever pane is selected, drawn under
// the row of icons above the pages. The queue and the comments never rest
// here: they are sheets, so a state left by the desktop shows the lyrics.
func (a *app) npPhonePanePage(tr *netease.Track, h float32) {
	pane := a.npPane
	if pane == paneQueue || pane == paneComments {
		pane = paneLyrics
		if tr.ProgramID != 0 {
			pane = paneProgram
		}
	}
	ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0)).Children(func() {
		ui.Box().Style(mygostyle.Height(8))
		switch pane {
		case paneLyrics:
			a.lyricsPane(tr, h)
		case paneProgram:
			a.programPane(tr)
		case paneCaptions:
			a.captionsPane(tr, h)
		default:
			a.lyricsPane(tr, h)
		}
	})
}

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle,
// rather than the pane taking all the width the cover leaves; a phone
// needs only a small margin.
func (a *app) npSideX(w float32) float32 {
	if a.phone {
		return 16
	}
	return max(72, (w-npMaxWidth)/2)
}

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

// npControlsHeight is how tall what sits under the phone's cover is: the
// song's name and artist, the progress, the transport and the two shortcuts
// below it. The cover takes what a page has left over, so that on a short
// phone it gives way rather than pushing them off the screen.
const npControlsHeight = 252

// npDotsHeight is how tall the dots under the phone's pages are,
// npCoverFoot the room kept under the cover's controls, and npCoverMin the
// smallest the cover goes: under that, a cover says nothing anyway, and a
// phone that short has to give somewhere.
const (
	npDotsHeight = 23
	npCoverFoot  = 24
	npCoverMin   = 90
)

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left. They start from the left, so that only the last,
// the comments, moves as its count changes.
func (a *app) npTabsRow(w float32) ui.Element {
	return ui.Row().Key("tabs").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(topBar()), mygostyle.Left(a.npSideX(w)), mygostyle.Height(npTabsHeight), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center))
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown *ui.Signal[bool]) ui.Element {
	fade := func() float32 {
		if shown.Get() {
			return 1
		}
		return 0
	}
	return e.Style(mygostyle.Opacity(fade), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond}}))
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); tr != nil && tr.ProgramID != 0 {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "待播清单"}, npTab{paneComments, "评论"})
	}
	if tr := a.pl.Current(); tr != nil && (tr.Local() || tr.Cloud) {
		// A file has no comments to read, and no artist or album page of
		// KuGou's to go to.
		return []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}}
	}
	return []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}, {paneComments, "评论"}}
}

func (a *app) paneTabs() {
	for _, t := range a.npTabs() {
		label := t.label
		if t.pane == paneComments {
			label = a.commentsTab()
		}
		a.paneTab(t.pane, label)
	}
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song. On a phone the queue and the
// comments come up as sheets over the cover instead of a page of their own.
func (a *app) choosePane(i int) {
	if a.phone {
		switch i {
		case paneQueue:
			a.npQueueOpen.Set(true)
			return
		case paneComments:
			a.npCommentsOpen.Set(true)
			return
		}
	}
	a.setPane(i)
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
	// On a phone, choosing a pane shows it on the second page. The stage
	// and the wall fill the whole view instead, so they need no page turn.
	// The page is set at the top of the next build, before PageView lays
	// itself out: setting it from inside a tap, as PageView builds, would
	// be undone by its own offset settling back to the cover.
	if a.phone && i != paneStage && i != paneWall {
		a.npGotoPane = true
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(name string) {
	icon, exit := iconRadio, "退出私人 FM"
	if name == heartRadio {
		icon, exit = iconHeartFill, "退出心动模式"
	}
	chip := ui.ButtonBase().Key("radio-chip").Style(mygostyle.Gap(5), mygostyle.Padding(3, 6, 3, 8), mygostyle.Margin(0, 0, 4, -8), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.AlignSelf(mygostyle.Start)).FocusRing(false).Label(exit).Tooltip(exit)
	hovered := hoveredBy(chip)
	fg := func() mygostyle.Color {
		if hovered.Get() {
			return white.Alpha(0.85)
		}
		return white.Alpha(0.6)
	}
	cross := func() float32 {
		if hovered.Get() {
			return 1
		}
		return 0.5
	}
	chip.Style(
		mygostyle.Background(func() mygostyle.Color {
			if hovered.Get() {
				return white.Alpha(0.12)
			}
			return mygostyle.Transparent
		}),
		mygostyle.TextColor(fg),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
	chip.Children(func() {
		ui.Icon(icon).Style(mygostyle.Width(12), mygostyle.Height(12))
		ui.Text(radioLabel(name)).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(700), mygostyle.LetterSpacing(0.3))
		ui.Icon(iconX).Style(mygostyle.Width(11), mygostyle.Height(11)).Style(mygostyle.Opacity(cross))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

// qualityBadge marks a lossless stream, as it plays.
func qualityBadge(st *netease.Stream) {
	if st == nil || !netease.Lossless(st.Level) {
		return
	}
	label := "无损"
	if st.Level == "hires" {
		label = "Hi-Res"
	}
	ui.Text(label).Style(mygostyle.FontSize(9.5), mygostyle.FontWeight(800), mygostyle.LetterSpacing(0.6), mygostyle.TextColor(mygostyle.Hex("#f5d58a")), mygostyle.Padding(1, 6), mygostyle.Radius(4), mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Hex("#f5d58a").Alpha(0.55)))
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(tr *netease.Track, art *artwork, accent mygostyle.Color) {
	pl := a.pl
	padBottom := float32(28)
	x := float32(48)
	if a.phone {
		// The stage fills the screen; its transport keeps clear of the
		// home indicator, as the rest of the view does.
		_, _, safeBottom, _ := safeArea()
		padBottom += safeBottom
		x = 20
	}
	// A phone's foot is one line: the times either side of the transport.
	// The cover, the name, the like and the menu crowded next to it left the
	// transport and the time no room — on a 390 phone "0:01 / 3:00" folded
	// onto two lines, and on a 320 one it ran off the edge — and all four
	// are a tap away on the cover page.
	if a.phone {
		ui.Column().Style(mygostyle.Padding(0, x, padBottom, x), mygostyle.Gap(10)).Children(func() {
			a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
			ui.Row().Style(mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Text(a.timeLabel(pl.Position)).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
				ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Justify(mygostyle.Center)).Children(func() {
					a.transport(white, white.Alpha(0.45), white, 22)
				})
				ui.Text(a.timeLabel(pl.Duration)).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
			})
		})
		return
	}
	ui.Column().Style(mygostyle.Padding(0, x, padBottom, x), mygostyle.Gap(10)).Children(func() {
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row().Style(mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				if bmp := bitmap(art); bmp != nil {
					cov := ui.Box().Key(tr.ID).Style(mygostyle.Width(44), mygostyle.Height(44))
					in := artIn(cov, bmp)
					cov.Children(func() { artImage(bmp, 8, in) })
				}
				ui.Column().Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
					ui.Text(tr.Name).Style(mygostyle.FontSize(14), mygostyle.FontWeight(700), mygostyle.SingleLine(true))
					a.artistLinks(tr, white.Alpha(0.55), white).Style(mygostyle.FontSize(12), mygostyle.SingleLine(true))
				})
				if !tr.Local() && !tr.Cloud {
					a.likeButton(tr, 17, white.Alpha(0.6))
				}
				a.songMenu(tr, 17, white.Alpha(0.6)).Style(mygostyle.Margin(0, 0, 0, -10))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End)).Children(func() {
				ui.Text(a.timeAndDurationLabel(pl.Position, pl.Duration)).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	b := ui.ButtonBase().Key(i).Style(mygostyle.Padding(6, 14), mygostyle.Radius(999)).FocusRing(false).Label(label)
	chosen := a.npPane == i
	fg := white.Alpha(0.55)
	if chosen {
		fg = white
	}
	b.Style(
		mygostyle.Background(func() mygostyle.Color {
			if chosen {
				return white.Alpha(0.14)
			}
			return mygostyle.Transparent
		}),
		mygostyle.Hover(mygostyle.Background(white.Alpha(0.06))),
		mygostyle.TextColor(fg),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
	b.Children(func() {
		if i != paneComments {
			ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
			return
		}
		// The count rolls as it changes, from one song's to the next.
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		ui.Text("评论").Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
		rollCount(&a.tabCount, n, text, fg)
	})
	b.OnClick(func() {
		a.choosePane(i)
	})
}

func (a *app) lyricsPane(tr *netease.Track, h float32) {
	c := ui.Current()
	pl := a.pl
	lines, loaded := pl.Lyrics()
	if len(lines) == 0 {
		col := ui.Column().Style(mygostyle.Grow(1))
		if loaded {
			col.Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
		}
		dim, _ := a.quietShown(col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(npShimmer())
				return
			}
			ui.Text("纯音乐，请欣赏").Style(mygostyle.FontSize(24), mygostyle.FontWeight(700), mygostyle.TextColor(white.Alpha(0.4)))
		})
		a.quietCard(dim, h*0.18)
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		// once: keep the position in one and bind the rows to it, rather than
		// repainting a view that no longer names the line.
		c.After(lines[cur+1].At-pos+20*time.Millisecond, func() { a.redraw() })
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		// A new song starts at its first line: a fresh state, bound to the
		// list that shows the new lyrics, scrolls it to the start.
		a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
	}

	// Whether any line of this song carries a translation or a reading of
	// itself, which is what the toggle beside them turns on.
	hasTranslation, hasReading := false, false
	for _, l := range lines {
		if l.Translation != "" {
			hasTranslation = true
		}
		if l.Romanized != "" {
			hasReading = true
		}
	}
	// The setting is the listener's own choice and is kept as it is: a song
	// that has nothing to show by the toggle does not turn it off for the
	// songs that do.
	showable := hasTranslation || hasReading
	on := a.settings.LyricsTrans && showable

	// Header with translation toggle
	ui.Row().Style(mygostyle.Height(36), mygostyle.Padding(0, 8, 0, 8), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Spacer()
		label := "翻译"
		btn := ui.ButtonBase().Key("trans-toggle").Style(mygostyle.Padding(4, 10), mygostyle.Radius(999)).FocusRing(false).Label(label)
		if !showable {
			btn.Disabled(true)
		}
		fg := white.Alpha(0.55)
		if on {
			fg = white
		}
		btn.Style(
			mygostyle.Background(func() mygostyle.Color {
				if on {
					return white.Alpha(0.18)
				}
				return white.Alpha(0.08)
			}),
			mygostyle.TextColor(fg),
			mygostyle.Hover(mygostyle.Background(white.Alpha(0.12)), mygostyle.TextColor(white.Alpha(0.85))),
			ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
		)
		btn.Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(600))
		})
		if showable {
			btn.OnClick(func() {
				a.settings.LyricsTrans = !a.settings.LyricsTrans
				a.settings.save()
			})
		}
	})

	scroll := ui.ScrollView().Key("lyrics").Style(mygostyle.Grow(1), mygostyle.Padding(0, 8, h*0.5, 0)).TrackScroll(a.lyricScroll)
	// How many device pixels a DIP is here, which the glide rounds its lag
	// to: read as the pane paints, which is the one place the painter knows.
	scroll.Draw(func(p *ui.Painter, _ ui.Rect) { a.pixelScale = p.Scale() })
	dim, quiet := a.quietShown(scroll, tr, lines, loaded)
	// Under the hot comment it is gone, not drawn faint.
	scroll = quietUnder(scroll, dim)
	defer a.quietCard(dim, h*0.18)
	// The phone's lyrics have the page to themselves, the cover a swipe
	// away, so the type takes the room the page has: sized to the column it
	// would have shared with the cover, a 390 phone set them at 20 where the
	// page holds 24, and a 320 one at 17.
	size := float32(30)
	if a.phone {
		w := c.Size().Get().Width
		size = max(17, min(w/16, 24))
	}
	a.timedLines(scroll, lines, cur, linesStyle{size: size, weight: 800, lineHeight: 1.25, quiet: quiet}, a.settings.LyricsTrans, nil)
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
}

// timedLines fills scroll with lines that follow the track playing: the line
// at cur lit, and brought to a third of the way down once it changes, but none
// with cur -1 before the first; a click on one seeks to it. The glide to the
// line lit steps the scroll offset (lyricGlide), and the line lit follows
// lyricCur: both move as the song does, so neither is read once as the pane is
// built. foot, if set, follows the lines.
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, cur int, st linesStyle, showTranslation bool, foot func()) {
	c := ui.Current()
	pl := a.pl
	var rows []ui.Element
	scroll.Children(func() {
		// No pose on the column: the glide moves the scroll offset itself,
		// which is what lets the engine move what it painted rather than
		// paint every line again (lyricGlide).
		ui.Column().Style(mygostyle.Gap(6)).Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase().Key(i).Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Align(mygostyle.Start), mygostyle.Padding(10, 12), mygostyle.Radius(12), mygostyle.Gap(6)).FocusRing(false).Label(l.Text)
				// The line sung stands out; the pointer marks the one under
				// it, as it may be clicked to seek there.
				line.Style(
					mygostyle.Origin(0, 0.5),
					mygostyle.Scale(func() float32 {
						if a.lyricCur.Get() == i {
							return 1
						}
						return 0.94
					}),
					mygostyle.Hover(mygostyle.Background(white.Alpha(0.06))),
					ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}}}),
				)
				line.Children(func() {
					// The line lit lights word by word, the others are plain
					// text: which is which changes as the song moves, so the
					// row is built again then — the two either side of the
					// change, not the list.
					ui.DynamicOn(func() bool { return a.lyricCur.Get() == i }, func(on bool) {
						text := ui.Column().Style(mygostyle.Align(mygostyle.Start), mygostyle.Gap(6), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 380 * time.Millisecond}}))
						text.Children(func() {
							if on && len(l.Words) > 0 {
								// The line sung lights up word by word as it is
								// sung: the words are read again every frame of
								// the song, as a repaint would show them as they
								// were (songFrames).
								ui.DynamicOn(func() int { return a.npTick.Get() }, func(int) {
									pos := pl.Position()
									ui.RichText(func() {
										for wi, wd := range l.Words {
											lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
											ui.Text(wd.Text).Key(wi).Style(mygostyle.TextColor(white.Alpha(0.38 + 0.62*lit)))
										}
									}).Key("words").Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4))
								})
							} else {
								ui.Text(l.Text).Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4), mygostyle.TextColor(white))
							}
							if showTranslation {
								// The translation of the line, and how it
								// reads out, when the song has them. They follow
								// the line's size, which is smaller on a phone.
								if l.Translation != "" {
									ui.Text(l.Translation).Style(mygostyle.FontSize(st.size*0.567), mygostyle.FontWeight(600), mygostyle.TextColor(white.Alpha(0.7)))
								}
								if l.Romanized != "" {
									ui.Text(l.Romanized).Style(mygostyle.FontSize(st.size*0.5), mygostyle.FontWeight(500), mygostyle.TextColor(white.Alpha(0.5)))
								}
							}
						})
					})
				})
				line.OnClick(func() {
					pl.Seek(l.At)
				})
				rows = append(rows, line)
			}
		})
		if foot != nil {
			foot()
		}
	})
	// Bring the line sung to a third of the way down as it changes, and now
	// for the line the pane is built with: the watch runs after the row has
	// been built again, its box known a frame later.
	a.glideToLine(scroll, rows, cur, 8)
	ui.Watch(a.lyricCur.Get, func(cur, _ int) {
		a.glideToLine(scroll, rows, cur, 8)
	})
	// A pane built for a line other than the one followed says so: a seek
	// while the song is paused builds it here, and no frame is running to
	// tell the rows.
	if a.lyricCur.Peek() != cur {
		want := cur
		c.After(0, func() { a.lyricCur.Set(want) })
	}
}

// glideToLine sends the lyrics to the line at cur, a third of the way down.
// A pane not laid out yet asks again next frame; one that never is — hidden,
// or gone — is left alone after tries.
func (a *app) glideToLine(scroll ui.Element, rows []ui.Element, cur int, tries int) {
	c := ui.Current()
	box := scroll.Bounds()
	target := float32(0)
	if cur >= 0 && cur < len(rows) && rows[cur].Valid() {
		lb := rows[cur].LayoutBounds()
		if lb.H <= 0 || box.H <= 0 {
			if tries > 0 {
				c.After(16*time.Millisecond, func() { a.glideToLine(scroll, rows, cur, tries-1) })
			}
			return
		}
		// Where the glide is going, without where it still is.
		target = lb.Y - box.Y + a.lyricScroll.Y() - box.H*0.3
	}
	a.lyricAt = cur
	a.lyricGlide.to(a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY()))
}

// lyricGlide scrolls the lyrics to the line sung, as a critically damped
// spring, as ScrollTo's own animation would — but stepping the offset itself
// rather than holding the lines back with a pose.
//
// The offset is where the engine knows to move what it painted last frame
// instead of painting it again, and only when it moves by whole device
// pixels. Held back by a pose instead, every frame of the glide carried a
// transform, which rules that out for the whole column: sixty times a second
// it painted every line of the lyrics again, which is what made them stutter
// as they scrolled. So the glide steps the offset, rounded to the pixel.
type lyricGlide struct {
	on bool
	// The lag t after start: (a + b·t)·e^(−ωt), in DIPs.
	a, b  float64
	start time.Time
	// The offset it goes to, and the one it last set: an offset that is no
	// longer the one it set is the listener's, who took over.
	target float32
	set    float32
	// stepping says step is setting the offset itself, which write reports
	// back: without it the glide would take its own move for the listener's.
	stepping bool
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// at returns the lag at now, and how fast it changes, in DIPs a second.
func (g *lyricGlide) at(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	t := now.Sub(g.start).Seconds()
	e := math.Exp(-lyricOmega * t)
	return (g.a + g.b*t) * e, (g.b - lyricOmega*(g.a+g.b*t)) * e
}

// to glides s to target from where it shows, at the speed it went if it was
// on its way.
func (g *lyricGlide) to(s *ui.ScrollState, target float32) {
	c := ui.Current()
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y()) + lag
	g.target, g.set = target, target
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
	s.ScrollTo(0, target)
}

// step moves s along the glide and says whether it still has far to go. The
// offset is rounded to whole device pixels, which is what lets the engine
// move what it painted rather than paint the column anew.
func (g *lyricGlide) step(s *ui.ScrollState, scale float32) bool {
	c := ui.Current()
	if !g.on {
		return false
	}
	if y := s.Y(); y != g.set && !g.stepping {
		// The listener took over: the glide stops where they put it.
		g.on = false
		return false
	}
	lag, v := g.at(c.Now())
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return false
	}
	shown := g.target + float32(lag)
	if scale > 0 {
		shown = float32(math.Round(float64(shown*scale))) / scale
	}
	shown = max(0, min(shown, s.MaxY()))
	g.stepping = true
	s.ScrollTo(0, shown)
	g.set = shown
	g.stepping = false
	return true
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane() {
	pl := a.pl
	order, at := pl.PlayOrder()
	// once: the mark is read as the rows are made.
	list := ui.List(order, func(i int) int { return i }, func(i int, r ui.ListRow) {
		tr := &pl.Queue()[i]
		playing := r.Index() == at
		row := ui.ButtonBase().Key(i).Style(mygostyle.Height(58), mygostyle.Padding(0, 10, 0, 10), mygostyle.Gap(14), mygostyle.Radius(12), mygostyle.Align(mygostyle.Center)).FocusRing(false).Label(tr.Name)
		a.songContext(row, tr, 0)
		if playing {
			row.Style(mygostyle.Background(white.Alpha(0.12)))
		} else {
			row.Style(mygostyle.Hover(mygostyle.Background(white.Alpha(0.08))))
		}
		if !tr.Playable() {
			row.Style(mygostyle.Opacity(0.4))
		}
		row.Children(func() {
			a.cover(tr.Album.PicURL, 96, 42, 7)
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(3)).Children(func() {
				ui.Text(tr.Name).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.SingleLine(true))
				a.artistLinks(tr, white.Alpha(0.55), white).Style(mygostyle.FontSize(12.5), mygostyle.SingleLine(true))
			})
			ui.Text(clock(tr.Length())).Style(mygostyle.FontSize(12), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.4)))
		})
		if tr.Playable() && !playing {
			row.OnClick(func() {
				pl.Jump(i)
			})
		}
	}).RowHeight(58)
	a.queueList = list
	// Opened, it shows the track playing at its top; after, it follows it
	// as little as keeps it in view.
	if at >= 0 && at != a.queueAt {
		if a.queueAt < 0 {
			list.ScrollTo(at, mygostyle.Start)
		} else {
			list.Reveal(at, 0, 58)
		}
		a.queueAt = at
	}
	list.Key("queue").Style(mygostyle.Grow(1), mygostyle.Padding(8, 8, 40, 0), mygostyle.Gap(2))
}
