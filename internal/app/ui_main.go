package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const sidebarWidth = 232

func (a *app) view() {
	// Decide the content layout once, before any page builds, so rotating
	// a phone or resizing a window reshapes every page on the same frame.
	c := ui.Current()
	a.layoutFromContext()
	a.syncRoute()
	a.initStack()
	a.followStack()
	a.npCoverState.initSlide()
	t := *c.Theme()
	a.pal = paletteFor(&t)
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	c.SetTheme(&t)

	a.shortcuts()

	if c.Vibrancy().Get() {
		c.Root().Style(s.Background(s.Transparent))
	}
	// The marks a page puts at its top and its end are read again as it
	// scrolls, or as its content is laid out under it: a page scrolled builds
	// nothing, and its edges would keep what the frame that made it found.
	ui.Watch(func() pagePlace {
		var p pagePlace
		if a.pageScroll != nil {
			p.y, p.max = a.pageScroll.Y(), a.pageScroll.MaxY()
		}
		if a.trackList != nil {
			p.listY, p.listMax = a.trackList.Y(), a.trackList.MaxY()
		}
		return p
	}, func(_, _ pagePlace) { a.markEdges() })
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	// TODO(mygo 1.0): c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself
	if !a.searchBox.Focused() {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		ui.Shortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	root.Children(func() {
		if a.systemStackActive() {
			// SystemStack must be the window's first router and fill it.
			// Nesting it inside the phone bars makes UIKit's screen and
			// the app's touch surface disagree, so cards cannot be tapped.
			a.stack.View(func(r *ui.Route) {
				a.followStackRoute()
				r.Title(a.phoneTitle())
				a.phoneStackPage()
			}).Style(s.Width(s.Fill), s.Height(s.Fill))
		} else if a.phone {
			a.phoneView()
		} else {
			a.desktopView()
		}
	})
	// In the window's Overlay, so a phone's Now Playing fills the screen
	// past the bars rather than between them (see nowPlayingLayer).
	a.nowPlayingLayer()
	// The dialogs and sheets hang off one box of their own, made at the top of
	// the view and never made again: a layer remembers where it was opened
	// from, and one opened from a page that is built anew with it would go
	// with that page.
	host := ui.Box().Style(s.Width(1), s.Height(1))
	host.Children(func() {
		a.loginDialog()
		a.playlistNameDialog()
		a.deletePlaylistDialog()
		a.descDialog()
		a.songSheetView()
		a.historySheetView()
		a.playlistSheetView()
		a.rankVolSheetView()
		a.stageMenuView()
		a.searchFilterDrawer()
	})
	// A message shows once, as it is set: the view is made once, so what it
	// said the first time would be all it ever said.
	ui.Watch(a.toastSig.Get, func(msg, _ string) {
		if msg == "" {
			return
		}
		c.Toast(msg)
		a.toast = ""
		a.toastSig.Set("")
	})
	a.syncWindows()
}

// syncRoute brings pageSig in step with the route the builders read, for a
// route set without show: before the first view, as a test sets it, or by a
// page that writes the field as it opens.
func (a *app) syncRoute() {
	if a.pageSig == nil {
		return
	}
	if a.pageSig.Peek() != a.route {
		a.pageSig.Set(a.route)
	}
}

// desktopView is the window's sidebar and page, the layout a desktop and a
// tablet keep. It is built anew as the page changes or Now Playing covers it.
func (a *app) desktopView() {
	c := ui.Current()
	p := a.pal
	ui.DynamicOn(a.npSig.Get, func(npPhase) {
		npOpen, npSettled := a.npState()
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			if npOpen && npSettled {
				// Covered by Now Playing: not built, which would cost each
				// of its frames as much again as the stage itself. Where
				// it is scrolled is the app's (pageScroll, navScroll,
				// trackList), so it shows again as it was.
				return
			}
			side := ui.Column().Style(s.Width(sidebarWidth))
			if !c.Vibrancy().Get() {
				side.Style(s.Background(p.sidebar))
			}
			side.Children(func() { a.sidebar() })
			// Keyed, so that a popover of the sidebar opening or closing
			// keeps what the page and its bars hold, their edges' fades.
			ui.Box().Key("main").Style(s.Grow(1), s.Background(p.bg), s.BorderColor(p.hairline), s.BorderWidth(0, 0, 0, 1)).Children(func() {
				a.content()
				// The bars float over the page, which scrolls under them:
				// positioned, they paint over it.
				a.pageTop()
				a.selectBar()
				a.playerBar()
			})
		})
	})
}

func (a *app) shortcuts() {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.setNowPlaying(false)
		a.searchBox.Focus()
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.nowPlaying {
		ui.Shortcut(0, ui.KeyEscape, func() { a.setNowPlaying(false) })
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	} else if a.phone {
		// Android's system back is Escape: it pops the page, as the
		// bar's back button does. Now Playing takes it while it is open.
		ui.Shortcut(0, ui.KeyEscape, a.back)
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.setNowPlaying(false)
	if r == a.route {
		return
	}
	// Remember which tab this page was opened from. Detail pages have no
	// tab of their own, so the bar keeps the tab the listener came from lit
	// rather than sending them back there on the next frame.
	if a.phone {
		if a.phoneRouteTab == nil {
			a.phoneRouteTab = map[route]int{}
		}
		a.phoneRouteTab[r] = a.phoneTabOf(a.route)
	}
	// Which way the page comes from: a step forward, unless the tab bar
	// sent the listener to another tab, which is no step at all, or back
	// to the first page of the tab they are in, which is a return.
	a.navDir = 1
	if a.isPhoneTabRoot(r) {
		a.navDir = -1
		if a.phoneTabOf(r) != a.phoneTabOf(a.route) {
			a.navDir = 0
		}
	}
	a.history, a.forward = append(a.history, a.route), nil
	// A tab switch replaces the current system screen; a real step pushes
	// a new one. Off a system-stack phone this is a no-op.
	a.stackPush(r, a.navDir == 0)
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	was := a.route
	a.route = r
	if r.page == pageSearch {
		a.query.Set(r.query)
		a.searched = r
		// A search opened from elsewhere, rather than made by the page's
		// own field, which has already put what was typed there.
		if r.query != a.live.query {
			a.live.reset(r.query)
		}
	} else if was.page == pageSearch {
		// Left before the typing paused: what was typed is given up.
		a.live.reset("")
	}
	a.stackReplaceIfMoved(r)
	// What the page shows is loaded before the view is told: it is built as
	// the route is set, and a page built before its data is there has none.
	a.load(r)
	if a.pageSig != nil && a.pageSig.Peek() != r {
		a.pageSig.Set(r)
	}
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.loadPlaylist(r.id, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.id)
	case pageAlbum:
		a.loadAlbum(r.id)
	case pageUser, pageMine:
		a.loadUser(r.id)
	case pagePodcast:
		a.loadPodcast(r.id)
	case pagePodcasts:
		a.loadPodcastTab()
	case pageLocal:
		a.loadLocal()
	case pageCloud:
		a.loadCloud()
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.setNowPlaying(false)
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.navDir = -1
	a.stackBack()
	a.show(r)
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.history = append(a.history, a.route)
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.setNowPlaying(false)
	a.navDir = 1
	a.stackForward()
	a.show(r)
}

func (a *app) sidebar() {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	c := ui.Current()
	top := float32(14)
	if c.TitleBar().Get().Left > 0 {
		top = topBar() + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 14, 14, 14), s.Gap(4)).DragWindow().Children(func() {
		a.searchField()

		ui.ScrollView().Key("nav").TrackScroll(a.navScroll).Style(s.Grow(1), s.Margin(0, -6), s.Padding(0, 6), s.Gap(4)).Children(func() {
			a.navItem(iconHome, "为你推荐", route{page: pageHome})
			a.navItem(iconDaily, "每日推荐", route{page: pageDaily})
			a.navItem(iconRadio, "私人 FM", route{page: pageFM})
			a.navItem(iconCharts, "排行榜", route{page: pageCharts})
			a.navItem(iconPodcast, "听书", route{page: pagePodcasts})
			a.navItem(iconNote, "本地音乐", route{page: pageLocal})
			a.navItem(iconClock, "最近播放", route{page: pagePlaylist, id: recentID})
			a.navItem(iconCloud, "音乐云盘", route{page: pageCloud})
			a.navItem(iconDownload, "下载管理", route{page: pageDownloads})
			if a.searched.query != "" {
				a.navItem(iconSearch, "搜索结果", a.searched)
			}
			// The lists are built again as their playlists come and go, or as
			// one is renamed: the sidebar itself is made once.
			ui.DynamicOn(func() navListKey {
				return navListKey{a.navSig.Get(), a.pageSig.Get(), a.nowPlaying}
			}, func(navListKey) {
				a.myPlaylists("我的歌单", a.mine, true, &a.mineCollapsed)
				a.myPlaylists("收藏的歌单", a.saved, false, &a.savedCollapsed)
			})
		})

		// What plays, as a card at the foot of the sidebar, over who listens.
		if tr := a.pl.Current(); tr != nil {
			a.sidebarNowPlaying(tr)
		}
		a.accountRow()
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && a.route.id == r.id && !a.nowPlaying
	b := ui.ButtonBase().Key(label).Style(
		s.Height(34), s.Padding(0, 10, 0, 10), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start),
		s.Background(func() s.Color {
			if selected {
				return p.press
			}
			return s.Transparent
		}),
		s.Hover(s.Background(p.hover)),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	).FocusRing(false)
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icon).Style(s.Width(17), s.Height(17)).Style(s.TextColor(color))
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.text))
	})
	b.OnClick(func() {
		a.open(r)
	})
}

func (a *app) sidebarNowPlaying(tr *netease.Track) {
	p := a.pal
	card := ui.ButtonBase().Key("np-card").Style(s.Gap(10), s.Padding(8), s.Radius(12), s.Align(s.Center)).FocusRing(false).Label("正在播放")
	card.Style(
		s.Background(p.hover),
		s.Hover(s.Background(p.press)),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}}),
	)
	card.Children(func() {
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		a.cover(tr.Album.PicURL, 96, 40, 6).Style(s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Color: p.cardShade}))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(tr.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(tr, p.muted, p.text).Style(s.FontSize(11.5), s.SingleLine(true))
		})
	})
	// TODO(mygo 1.0): this handler changes a.nowPlaying, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	card.OnClick(func() {
		a.setNowPlaying(true)
	})
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets() (top, bottom float32) {
	if a.phone {
		// The phone's top and bottom bars are in the column's flow, not
		// floating over the page, so pages need no room for them. Safe
		// area insets belong to the bars themselves.
		return 0, 0
	}
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar() float32 {
	c := ui.Current()
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Get().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark() {
	b := ui.Box().Key("start-mark").Style(s.Height(0)).Bounds()
	if b.W > 0 {
		top, _ := a.insets()
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark() {
	mark := ui.Box().Key("end-mark").Style(s.Height(0))
	b := mark.Bounds()
	if b.W > 0 {
		a.underBottom = a.belowBar(b)
	}
}

// belowBar reports whether b, a mark at the end of a page's content, is
// below the top of the player: content is under it then.
func (a *app) belowBar(b ui.Rect) bool {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	h := c.Size().Get().Height
	_, bottom := a.insets()
	return b.Y > h-bottom+0.5
}

// pagePlace is where a page is scrolled to, and how far it can go: the two
// edges read it, and are marked again when either changes.
type pagePlace struct {
	y, max         float32 // the page
	listY, listMax float32 // the list inside it, if it has one
}

// markEdges reads how far the page has scrolled, for the edges: content
// is under the bar at its top once it has moved, and under the player
// until its end comes into view. A page scrolled builds nothing, so the
// edges would keep what the frame that made it found.
func (a *app) markEdges() {
	sc := a.pageScroll
	if sc == nil {
		return
	}
	y, max := sc.Y(), sc.MaxY()
	a.setEdges(y > 0.5, y < max-0.5)
}

// setEdges says whether the page has content under the bars at its top and
// its foot, for the edges that frost them.
func (a *app) setEdges(top, bottom bool) {
	a.underTop, a.underBottom = top, bottom
	if a.edgeTop != nil {
		a.edgeTop.Set(top)
	}
	if a.edgeBottom != nil {
		a.edgeBottom.Set(bottom)
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(under *ui.Signal[bool]) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if under.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop() {
	top, _ := a.insets()
	// TODO(mygo 1.0): .Height(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	edge := ui.Box().Key("top-edge").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(top)).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	edge.Style(ui.LiveOpacity(edgeShown(a.edgeTop)))
	// The marks are laid out with the frame that made them, and a page
	// scrolled makes none: the edges read them here, each frame they paint.
	edge.Draw(func(*ui.Painter, ui.Rect) { a.markEdges() })
	// The buttons follow what there is to go back to, which changes as pages
	// are opened: the view itself is made once.
	ui.DynamicOn(func() navKey { return navKey{len(a.history), len(a.forward)} }, func(n navKey) {
		if n.back == 0 && n.forward == 0 {
			return
		}
		// TODO(mygo 1.0): .Height(topBar()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(20), s.Height(topBar()), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			back := iconButton(iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				back.Style(ui.LiveOpacity(0.35))
			}
			back.OnClick(func() {
				a.back()
			})
			if len(a.forward) > 0 {
				iconButton(iconForward, 18, a.pal.muted, "前进").OnClick(func() {
					a.goForward()
				})
			}
		})
	})
}

// navListKey is what the sidebar's lists are built for: the playlists as they
// change, and the page, which one of them lights.
type navListKey struct {
	v      int
	page   route
	npOpen bool
}

// navKey is how much there is to go back to, or forward to: the two buttons
// over a page follow it.
type navKey struct {
	back, forward int
}

// pageBody is what a page's body is built for: the route it shows, what has
// arrived for it, and the filters its lists are narrowed by.
type pageBody struct {
	r     route
	v     int
	local string
	cloud string
}

// content builds the page of the route, and builds it anew when another page
// is opened or what the page shows arrives: the 1.0 view runs once, so the
// switch below would otherwise keep showing the page the app started on.
func (a *app) content() {
	ui.DynamicOn(func() pageBody {
		return pageBody{a.pageSig.Get(), a.dataSig.Get(), a.localFilter.Get(), a.cloudFilter.Get()}
	}, func(b pageBody) { a.contentPage(b.r) })
}

func (a *app) contentPage(r route) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	// On a phone, where pages share one window, the state of each page is
	// kept by route: going back finds the row and the scroll it left.
	if a.scrolled != r {
		if a.pageStates == nil {
			a.pageStates = map[route]pageState{}
		}
		if a.phone {
			a.pageStates[a.scrolled] = pageState{a.trackList, a.pageScroll, a.navScroll}
			if saved, ok := a.pageStates[r]; ok {
				a.trackList, a.pageScroll, a.navScroll = saved.trackList, saved.pageScroll, saved.navScroll
			} else {
				a.trackList, a.pageScroll, a.navScroll = ui.NewScrollState(), ui.NewScrollState(), ui.NewScrollState()
			}
		} else {
			a.trackList, a.pageScroll = ui.NewScrollState(), ui.NewScrollState()
		}
		a.scrolled = r
		// Leaving a page drops its select and its list, so the next starts
		// fresh: the old list's marks would otherwise linger on a page
		// still loading its own.
		a.selecting = false
		a.selected = map[int64]*netease.Track{}
		a.selectAnchor = -1
		a.selectTracks = nil
	}
	// Pages mark where their content is, as they scroll.
	a.underTop, a.underBottom = false, false
	switch r.page {
	case pageHome:
		a.homePage()
	case pageDaily:
		a.dailyPage()
	case pageCharts:
		a.chartsPage()
	case pagePlaylist:
		a.playlistPage()
	case pageSearch:
		a.searchPage()
	case pageFM:
		a.fmPage()
	case pageArtist:
		a.artistPage()
	case pageAlbum:
		a.albumPage()
	case pageUser:
		a.userPage()
	case pageMine:
		a.minePage()
	case pagePodcast:
		a.podcastPage()
	case pagePodcasts:
		a.podcastsPage()
	case pageDownloads:
		a.downloadsPage()
	case pageLocal:
		a.localPage()
	case pageCloud:
		a.cloudPage()
	case pageRanking:
		a.rankingPage()
	case pageSettings:
		// On a phone this is a tab, not the desktop's separate window.
		a.settingsView()
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(err string, retry func()) {
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(err).Style(s.TextColor(a.pal.muted), s.FontSize(13))
		if retry != nil {
			ui.Button("重试").OnClick(retry)
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	a.homeLoading, a.homeErr = true, ""
	signedIn := a.profile != nil
	at := time.Now()
	go func() {
		featured, err1 := netease.FeaturedPlaylists(30)
		charts, err2 := netease.Charts()
		daily, _ := netease.DailySongs()
		var rec []netease.Playlist
		if signedIn {
			rec, _ = netease.RecommendedPlaylists()
		}
		a.post(func() {
			a.homeLoading = false
			a.refresh.Set(false)
			if err1 != nil && err2 != nil {
				// Loading the new day's again, what shows stays, to try
				// once more.
				if len(a.featured) == 0 && len(a.charts) == 0 {
					a.homeErr = "无法连接酷狗音乐，请检查网络"
				}
				return
			}
			a.featured, a.charts, a.daily, a.recPlaylists = featured, charts, daily, rec
			a.homeAt = at
		})
	}()
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight.
func (a *app) freshenHome() {
	if !a.homeLoading && !a.homeAt.IsZero() && dailyRenewed(a.homeAt, time.Now()) {
		a.loadHome()
	}
}

// refreshPage reloads the content of the page a finger pulled down. The
// spinner the finger set stays up until the load posts its result back and
// clears a.refresh.Refreshing. Home, charts and daily all come from loadHome;
// a ranking is read again from scratch.
func (a *app) refreshPage() {
	switch a.route.page {
	case pageRanking:
		a.ranking, a.rankingErr = nil, ""
		a.loadRanking(a.rankingTrack.ID)
	default:
		a.loadHome()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

func (a *app) loadPlaylist(id int64, thenPlay bool) {
	if id == recentID {
		// The songs played last are the app's own: nothing to ask for.
		a.recentPlaylist(thenPlay)
		return
	}
	if pl := a.playlists[id]; pl != nil {
		if thenPlay {
			a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
		}
		return
	}
	if a.loadingPl[id] {
		return
	}
	a.loadingPl[id] = true
	delete(a.plErr, id)
	go func() {
		pl, err := netease.PlaylistDetail(id)
		a.post(func() {
			delete(a.loadingPl, id)
			if err != nil {
				a.plErr[id] = "歌单加载失败"
				return
			}
			a.playlists[id] = pl
			if thenPlay {
				a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
			}
		})
	}()
}

func firstPlayable(tracks []netease.Track) int {
	for i := range tracks {
		if tracks[i].Playable() {
			return i
		}
	}
	return 0
}
