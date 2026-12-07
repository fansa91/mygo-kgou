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
	offset ui.Point
}

// npCloseAt is how far down a phone drags Now Playing before it closes: a
// third of the view, so that a short nudge springs back.
func npCloseAt(h float32) float32 { return max(h*0.34, 120) }

// npState tracks Now Playing opening and closing, and reports whether it is
// open and whether it has come to rest, open or closed. Call it once a
// build, before the window's content.
func (a *app) npState() (open, settled bool) {
	c := ui.Current()
	open = a.nowPlaying && a.pl.Current() != nil
	now := c.Now()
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
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(npSettle)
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
	settled = now.Sub(a.npChangedAt) >= npSettle
	a.npRest = settled
	a.syncPhoneNavBar(open)
	return open, settled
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
func (a *app) nowPlayingLayer(open, settled bool) {
	ui.Overlay(func() {
		layer := ui.Box().Key("now-playing-layer").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0))
		// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
		pose := mygostyle.Transform{Y: 60}
		if open {
			pose = mygostyle.Transform{}
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		layer.AnimatePose(pose, npSpring)
		if !open && settled || a.pl.Current() == nil {
			// Closed: nothing to paint or click.
			// TODO(mygo 1.0): .Invisible is an attribute now: put s.Invisible(…) in the element's Style, given a signal or a function of the state
			layer.Invisible()
			a.queueAt, a.wallState.track = -1, 0
			return
		}
		if !open {
			// On its way out, the window under it takes the clicks.
			layer.PassThrough()
		}
		layer.Children(func() { a.nowPlayingView() })
	})
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	c := ui.Current()
	pl := a.pl
	tr := pl.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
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
	// TODO(mygo 1.0): .Mix is not in 1.0: see docs/ui/migration.md
	accent := tint.Mix(white, 0.45)

	root := ui.Box().Key("now-playing").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(mygostyle.Hex("#0b0b0d")), mygostyle.TextColor(white))
	// A finger drags the view down to close it, as a sheet: far enough
	// down, or flicked, and it goes. A pane that scrolls keeps the drags
	// it can use, since a scroll is found before the view is.
	if a.phone {
		a.swipeDown(root, h)
	}
	// The pointer is over the view whenever it is in the window. A phone
	// has no pointer to hover: there, the close chevron and the pane tabs
	// stay shown, or a listener could neither leave Now Playing nor reach
	// the lyrics or the queue.
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	pointerIn := root.Hovered() || a.phone
	root.Children(func() {
		a.backdrop(shown, tint)
		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).Children(func() { a.nowPlayingBody(tr, art, accent, w, h, pointerIn) })
	})
	if a.phone {
		a.npPhoneSheets(tr)
	}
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
	mobile.Sheet(&a.npQueueOpen, mobile.SheetOptions{
		Detents:    []float32{0.92},
		Background: &dark,
		Label:      "待播清单",
	}, func() {
		// The sheet is over the view, not in it: the view's white text
		// does not reach here, so the pane says it again.
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.TextColor(white)).Children(func() {
			ui.Row().Style(mygostyle.Height(34), mygostyle.Padding(0, 12, 0, 12), mygostyle.Align(mygostyle.Center)).Children(func() {
				ui.Text("待播清单").Style(mygostyle.FontSize(16), mygostyle.FontWeight(700))
				ui.Spacer()
				// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%d 首", len(a.pl.Queue())).Style(mygostyle.FontSize(12), mygostyle.TextColor(white.Alpha(0.5)))
			})
			a.queuePane()
		})
	})
	mobile.Sheet(&a.npCommentsOpen, mobile.SheetOptions{
		Detents:    []float32{0.92},
		Background: &dark,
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
	closeAt := npCloseAt(h)
	root.Draggable(&a.npSwipe.offset, ui.DraggableOptions{
		Axis:   ui.Vertical,
		Bounds: &ui.Rect{H: closeAt},
		Snap:   ui.Nearest(ui.Point{}, ui.Point{Y: closeAt}),
	})
	if a.npSwipe.offset.Y >= closeAt && !root.Dragging() {
		a.nowPlaying = false
	}
}

func (a *app) nowPlayingBody(tr *netease.Track, art *artwork, accent mygostyle.Color, w, h float32, pointerIn bool) {
	c := ui.Current()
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
	// A phone shows the queue as a sheet over the cover rather than as a
	// pane, so whether the queue shows is not only what the pane says:
	// reading it as hidden reset its place every frame, and scrolling it
	// went back to the song playing as the finger lifted.
	if a.npPane != paneQueue && !(a.phone && a.npQueueOpen) {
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
					// TODO(mygo 1.0): this handler changes a.nowPlaying, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
					iconButton(iconDown, 22, white.Alpha(0.7), "关闭").OnClick(func() {
						a.nowPlaying = false
					})
				})
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
		// TODO(mygo 1.0): .Padding(padX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Padding(0, padX, 44, padX), mygostyle.Gap(gap), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			var coverTop float32
			// TODO(mygo 1.0): .Width(side) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
						// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
						a.likeButton(tr, 22, white.Alpha(0.7))
					}
					// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
					a.songMenu(tr, 22, white.Alpha(0.7)).Style(mygostyle.Margin(0, -8, 0, 0))
				})
				// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
				a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
				// As tall with the quality's badge as without it: the badge goes
				// while the next song loads, and the column would move with it.
				ui.Row().Style(mygostyle.Height(16), mygostyle.Align(mygostyle.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(clock(pl.Position())).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
					ui.Spacer()
					qualityBadge(pl.Stream())
					ui.Spacer()
					status := "-" + clock(pl.Duration()-pl.Position())
					if pl.Loading() {
						status = "正在缓冲…"
					}
					// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(status).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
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
					if top := max(coverTop-b.Y, npTabsHeight+8); top != a.npPaneTop {
						a.npPaneTop = top
						// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
						c.AnimationFrame()
					}
				} else {
					c.AnimationFrame() // not laid out yet: the next frame places it
				}
				// TODO(mygo 1.0): .Height(a.npPaneTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
		a.npPager.Page = 1
	}
	if a.npPager.Page < 0 || a.npPager.Page > 1 {
		a.npPager.Page = 0
	}
	a.npPhoneTabs()
	ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0)).Children(func() {
		mobile.PageView(&a.npPager, 2, func(i int) {
			if i == 0 {
				a.npPhoneCoverPage(tr, art, accent, w, h)
				return
			}
			if !a.npRest {
				// The second page is the lyrics, which costs the whole song
				// to build; while the player is still rising it would stutter
				// the slide for a page no one has swiped to yet. It builds on
				// the frame the player settles, before a thumb can reach it.
				return
			}
			a.npPhonePanePage(tr, h)
		}).Style(mygostyle.Grow(1)).Style(mygostyle.Basis(0))
		// Two pages, but nothing said a second one existed: the dots follow
		// the swipe so the lyrics page is discoverable.
		mobile.PageDots(a.npPager.Page, 2)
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
	on := a.npPane == pane
	switch pane {
	case paneQueue:
		on = a.npQueueOpen
	case paneComments:
		on = a.npCommentsOpen
	}
	bg, fg := mygostyle.Transparent, white.Alpha(0.55)
	if on {
		bg, fg = white.Alpha(0.14), white
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(mygostyle.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})))
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(paneIcon(pane)).Style(mygostyle.Width(18), mygostyle.Height(18)).Style(mygostyle.TextColor(fg))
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
			// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
			a.likeButton(tr, 22, white.Alpha(0.7))
		}
		// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
		a.songMenu(tr, 22, white.Alpha(0.7)).Style(mygostyle.Margin(0, -8, 0, 0))
	})
	// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
	a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
	ui.Row().Style(mygostyle.Height(16), mygostyle.Align(mygostyle.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(clock(pl.Position())).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
		ui.Spacer()
		qualityBadge(pl.Stream())
		ui.Spacer()
		status := "-" + clock(pl.Duration()-pl.Position())
		if pl.Loading() {
			status = "正在缓冲…"
		}
		// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(status).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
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
	c := ui.Current()
	padX := a.npSideX(w)
	// Full screen: the backdrop runs under the home indicator, and the
	// transport keeps clear of it, as the top clears the status bar.
	_, _, safeBottom, _ := safeArea()

	// A phone held sideways is short but wide: stacking the cover above the
	// controls would run them off the bottom. Put the cover beside them
	// instead, the way the desktop does, so the page fits the short height.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.inLayout(layoutTablet) {
		cover := min(h*0.66, w*0.36)
		// TODO(mygo 1.0): .Padding(padX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): .Padding(padX) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Padding(0, padX, 24+safeBottom, padX), mygostyle.Justify(mygostyle.Center), mygostyle.Gap(0)).Children(func() {
		ui.Row().Style(mygostyle.Justify(mygostyle.Center)).Children(func() {
			// Dragging the cover would fight the page swipe, so the phone's
			// cover is not draggable: tracks change with the transport below.
			// A finger can still pinch or double-tap it to look closer.
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			mobile.Zoomable(c.Key("np-zoom"), &a.npZoom, mobile.ZoomOptions{Max: 3}, func() {
				a.npCover(tr, art, cover, false)
			})
		})
		a.npCoverControls(tr, accent)
	})
}

// npPaneShortcut is one of the buttons under the transport that opens a pane
// on the phone's second page.
func (a *app) npPaneShortcut(key string, icon *ui.SVG, label string, pane int) {
	// TODO(mygo 1.0): .Background(white.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(white.Alpha(0.85)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key(key).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Gap(8), mygostyle.Padding(9, 18), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(white.Alpha(0.08)), mygostyle.TextColor(white.Alpha(0.85))).FocusRing(false).Label(label + "按钮")

	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if b.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(mygostyle.Background(white.Alpha(0.16)))
	}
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
	// TODO(mygo 1.0): .Left(a.npSideX(w)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	return ui.Row().Key("tabs").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(topBar()), mygostyle.Left(a.npSideX(w)), mygostyle.Height(npTabsHeight), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center))
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown bool) ui.Element {
	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	pose := mygostyle.Transform{}
	if shown {
		pose = mygostyle.Transform{}
	}
	return e.AnimatePose(pose, ui.Animation{Duration: 200 * time.Millisecond})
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
			a.npQueueOpen = true
			return
		case paneComments:
			a.npCommentsOpen = true
			return
		}
	}
	a.npPane = i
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
	bg, fg, cross := mygostyle.Transparent, white.Alpha(0.6), float32(0.5)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if chip.Hovered() {
		bg, fg, cross = white.Alpha(0.12), white.Alpha(0.85), 1
	}
	// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	chip.Style(mygostyle.Background(chip.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))).Style(mygostyle.TextColor(fg))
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
	// TODO(mygo 1.0): .Border(mygostyle.Hex("#f5d58a").Alpha(0.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		ui.Column().Style(mygostyle.Padding(0, x, padBottom, x), mygostyle.Gap(10)).Children(func() {
			// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
			a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
			ui.Row().Style(mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Position())).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
				ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.Justify(mygostyle.Center)).Children(func() {
					a.transport(white, white.Alpha(0.45), white, 22)
				})
				// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Duration())).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
			})
		})
		return
	}
	ui.Column().Style(mygostyle.Padding(0, x, padBottom, x), mygostyle.Gap(10)).Children(func() {
		// TODO(mygo 1.0): scrubber no longer takes a context: give the key to the element it makes with .Key
		a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 14, accent.Mix(white, 0.35))
		ui.Row().Style(mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
					// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
					a.likeButton(tr, 17, white.Alpha(0.6))
				}
				// TODO(mygo 1.0): songMenu no longer takes a context: give the key to the element it makes with .Key
				a.songMenu(tr, 17, white.Alpha(0.6)).Style(mygostyle.Margin(0, 0, 0, -10))
			})
			a.transport(white, white.Alpha(0.45), white, 22)
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End)).Children(func() {
				// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(pl.Position())+" / "+clock(pl.Duration())).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

func (a *app) paneTab(i int, label string) {
	b := ui.ButtonBase().Key(i).Style(mygostyle.Padding(6, 14), mygostyle.Radius(999)).FocusRing(false).Label(label)
	bg, fg := mygostyle.Transparent, white.Alpha(0.55)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.npPane == i {
		bg, fg = white.Alpha(0.14), white
	} else if b.Hovered() {
		bg = white.Alpha(0.06)
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	b.Style(mygostyle.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond})))
	b.Children(func() {
		if i != paneComments {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
			return
		}
		// The count rolls as it changes, from one song's to the next.
		n, text := a.commentCount(), ""
		if n > 0 {
			text = " " + count(n)
		}
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(lines) == 0 {
		col := ui.Column().Style(mygostyle.Grow(1))
		if loaded {
			// TODO(mygo 1.0): .Center is an attribute now: put s.Center(…) in the element's Style, given a signal or a function of the state
			col.Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
		}
		dim, _ := a.quietShown(col, tr, lines, loaded)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(npShimmer())
				return
			}
			// TODO(mygo 1.0): .TextColor(white.Alpha(0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("纯音乐，请欣赏").Style(mygostyle.FontSize(24), mygostyle.FontWeight(700), mygostyle.TextColor(white.Alpha(0.4)))
		})
		a.quietCard(dim, h*0.18)
		return
	}
	pos := pl.Position()
	cur := lyrics.Index(lines, pos)
	// Redraw as the next line begins.
	if pl.Playing() && cur+1 < len(lines) {
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	if a.lyricTrack != tr.ID {
		a.lyricTrack, a.lyricAt = tr.ID, -2
		// A new song starts at its first line: a fresh state, bound to the
		// list that shows the new lyrics, scrolls it to the start.
		a.lyricScroll, a.lyricGlide = ui.NewScrollState(), lyricGlide{}
	}
	lag := a.lyricGlide.step(a.lyricScroll)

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
		bg := white.Alpha(0.08)
		fg := white.Alpha(0.55)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if on {
			bg, fg = white.Alpha(0.18), white
		} else if btn.Hovered() && showable {
			bg, fg = white.Alpha(0.12), white.Alpha(0.85)
		}
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
		btn.Style(mygostyle.Background(btn.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))).Style(mygostyle.TextColor(fg))
		btn.Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(600))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if btn.Clicked() && showable {
			a.settings.LyricsTrans = !a.settings.LyricsTrans
			a.settings.save()
		}
	})

	scroll := ui.ScrollView().Key("lyrics").Style(mygostyle.Grow(1), mygostyle.Padding(0, 8, h*0.5, 0)).TrackScroll(&a.lyricScroll)
	dim, quiet := a.quietShown(scroll, tr, lines, loaded)
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		// TODO(mygo 1.0): .Invisible is an attribute now: put s.Invisible(…) in the element's Style, given a signal or a function of the state
		scroll.Invisible()
	}
	defer a.quietCard(c, dim, h*0.18)
	// The phone's lyrics have the page to themselves, the cover a swipe
	// away, so the type takes the room the page has: sized to the column it
	// would have shared with the cover, a 390 phone set them at 20 where the
	// page holds 24, and a 320 one at 17.
	size := float32(30)
	if a.phone {
		w := c.Size().Get().Width
		size = max(17, min(w/16, 24))
	}
	a.timedLines(scroll, lines, pos, cur, lag, linesStyle{size: size, weight: 800, lineHeight: 1.25, quiet: quiet}, a.settings.LyricsTrans, nil)
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size       float32
	weight     int
	lineHeight float32
	quiet      bool
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(scroll ui.Element, lines []lyrics.Line, pos time.Duration, cur int, lag float32, st linesStyle, showTranslation bool, foot func()) {
	c := ui.Current()
	pl := a.pl
	var active ui.Element
	scroll.Children(func() {
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		ui.Column().Style(mygostyle.Gap(6)).Translate(0, -lag).Children(func() {
			for i, l := range lines {
				line := ui.ButtonBase().Key(i).Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Align(mygostyle.Start), mygostyle.Padding(10, 12), mygostyle.Radius(12), mygostyle.Gap(6)).FocusRing(false).Label(l.Text)
				on := i == cur
				alpha := float32(0.28)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if on {
					alpha = 1
				} else if line.Hovered() {
					alpha = 0.55
				}
				if st.quiet {
					// Nearly gone under a hot comment.
					alpha *= quietFaded
				}
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if line.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					line.Style(mygostyle.Background(white.Alpha(0.06)))
				}
				scale := float32(0.94)
				if on {
					scale = 1
				}
				// TODO(mygo 1.0): a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)
				line.TransformOrigin(0, 0.5).AnimatePose(mygostyle.Transform{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				line.Children(func() {
					// The line fades as a pose, in frames that only paint, rather
					// than building the view at the display's rate as it does.
					text := ui.Column().Style(mygostyle.Align(mygostyle.Start), mygostyle.Gap(6))
					// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 - alpha was left out)
					text.AnimatePose(mygostyle.Transform{}, ui.Animation{Duration: 380 * time.Millisecond})
					text.Children(func() {
						if on && len(l.Words) > 0 {
							// The line sung lights up word by word as it is sung.
							// TODO(mygo 1.0): .FontSize(st.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .FontWeight(st.weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .LineHeight(st.lineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.RichText(func() {
								for wi, wd := range l.Words {
									lit := clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
									// TODO(mygo 1.0): .TextColor(white.Alpha(0.38 + 0.62*lit)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(wd.Text).Key(wi).Style(mygostyle.TextColor(white.Alpha(0.38 + 0.62*lit)))
								}
							}).Key("words").Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4))
							if pl.Playing() {
								// Words brighten smoothly enough at 25 frames a second.
								// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
								c.After(40 * time.Millisecond)
							}
						} else {
							// TODO(mygo 1.0): .FontSize(st.size) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .FontWeight(st.weight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .LineHeight(st.lineHeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.LineHeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(l.Text).Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4), mygostyle.TextColor(white))
						}
						if showTranslation {
							// The translation of the line, and how it
							// reads out, when the song has them. They follow
							// the line's size, which is smaller on a phone.
							if l.Translation != "" {
								// TODO(mygo 1.0): .FontSize(st.size * 0.567) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(white.Alpha(0.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(l.Translation).Style(mygostyle.FontSize(st.size*0.567), mygostyle.FontWeight(600), mygostyle.TextColor(white.Alpha(0.7)))
							}
							if l.Romanized != "" {
								// TODO(mygo 1.0): .FontSize(st.size * 0.5) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								// TODO(mygo 1.0): .TextColor(white.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(l.Romanized).Style(mygostyle.FontSize(st.size*0.5), mygostyle.FontWeight(500), mygostyle.TextColor(white.Alpha(0.5)))
							}
						}
					})
				})
				line.OnClick(func() {
					pl.Seek(l.At)
				})
				if on {
					active = line
				}
			}
		})
		if foot != nil {
			foot()
		}
	})
	// Bring the line sung to a third of the way down, once it changed.
	if cur != a.lyricAt {
		box := scroll.Bounds()
		target := float32(0)
		if active.Valid() {
			// Where the glide is going, without where it still is.
			if lb := active.LayoutBounds(); lb.H > 0 && box.H > 0 {
				target = lb.Y - box.Y + a.lyricScroll.Y - box.H*0.3
			} else {
				return // not laid out yet: the next frame scrolls
			}
		}
		a.lyricAt = cur
		a.lyricGlide.to(&a.lyricScroll, min(max(0, target), a.lyricScroll.MaxY))
	}
}

// lyricGlide scrolls the lyrics to the line sung, as a critically damped
// spring, as ScrollTo's would. ScrollTo moves the offset in every frame,
// and MyGo builds the view again in the frame after each that moved it,
// and its spring creeps over the last pixel for half a second: with a line
// following another every second or two, most of a song. So the offset
// goes to the line at once, in one frame, and the lines are held back by
// what the glide has still to go, its lag, which settles to nothing within
// half a pixel.
type lyricGlide struct {
	on bool
	// The lag t after start: (a + b·t)·e^(−ωt), in DIPs.
	a, b  float64
	start time.Time
	// The offset it goes to, set in the next frame (pending), with the lag
	// that holds the lines back from it: the layout of the frame that
	// chose it takes the offset too, the lines built without the lag.
	target  float32
	pending bool
	set     float32 // the offset it set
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

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// to scrolls s to target from the next frame, gliding from where it
// shows, at the speed it went if it was on its way.
func (g *lyricGlide) to(s *ui.ScrollState, target float32) {
	c := ui.Current()
	now := c.Now()
	lag, v := g.at(now)
	shown := float64(s.Y) + lag
	g.target, g.pending = target, true
	g.on = !c.Preferences().ReduceMotion
	g.start, g.a = now, shown-float64(target)
	g.b = v + lyricOmega*g.a
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// step returns the lag of the lines in this frame, and asks for the next
// while there is one. The listener scrolling stops the glide where it
// shows.
func (g *lyricGlide) step(s *ui.ScrollState) float32 {
	c := ui.Current()
	if g.pending {
		s.Y, g.set, g.pending = g.target, g.target, false
	}
	if !g.on {
		return 0
	}
	lag, v := g.at(c.Now())
	if s.Y != g.set {
		// The listener took over: the offset takes what showed.
		s.Y, g.on = max(0, min(s.Y+float32(lag), s.MaxY)), false
		return 0
	}
	if math.Abs(lag) < 0.5 && math.Abs(v) < 20 {
		g.on = false
		return 0
	}
	// TODO(mygo 1.0): c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()
	c.AnimationFrame()
	return float32(lag)
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane() {
	pl := a.pl
	order, at := pl.PlayOrder()
	// Opened, it shows the track playing at its top; after, it follows it
	// as little as keeps it in view.
	if at >= 0 && at != a.queueAt {
		if a.queueAt < 0 {
			a.queueList.ScrollTo(at, mygostyle.Start)
		} else {
			a.queueList.ScrollIntoView(at)
		}
		a.queueAt = at
	}
	a.queueList.Key = func(row int) any { return order[row] }
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	ui.List(&a.queueList, len(order), func(r int) {
		i := order[r]
		tr := &pl.Queue()[i]
		playing := r == at
		row := ui.ButtonBase().Key(i).Style(mygostyle.Height(58), mygostyle.Padding(0, 10, 0, 10), mygostyle.Gap(14), mygostyle.Radius(12), mygostyle.Align(mygostyle.Center)).FocusRing(false).Label(tr.Name)
		a.songContext(row, tr, 0)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		switch {
		case playing:
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(mygostyle.Background(white.Alpha(0.12)))
		case row.Hovered():
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(mygostyle.Background(white.Alpha(0.08)))
		}
		if !tr.Playable() {
			// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
			row.Style(ui.LiveOpacity(0.4))
		}
		row.Children(func() {
			a.cover(tr.Album.PicURL, 96, 42, 7)
			ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(3)).Children(func() {
				ui.Text(tr.Name).Style(mygostyle.FontSize(14), mygostyle.FontWeight(600), mygostyle.SingleLine(true))
				a.artistLinks(tr, white.Alpha(0.55), white).Style(mygostyle.FontSize(12.5), mygostyle.SingleLine(true))
			})
			// TODO(mygo 1.0): .TextColor(white.Alpha(0.4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(clock(tr.Length())).Style(mygostyle.FontSize(12), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.4)))
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if row.Clicked() && tr.Playable() && !playing {
			pl.Jump(i)
		}
	}).Key("queue").
		Style(mygostyle.Grow(1), mygostyle.Padding(8, 8, 40, 0), mygostyle.Gap(2))
}
