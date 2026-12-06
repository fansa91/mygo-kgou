package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

const sidebarWidth = 232

func (a *app) view(c *ui.Context) {
	// Decide the content layout once, before any page builds, so rotating
	// a phone or resizing a window reshapes every page on the same frame.
	a.layoutFromContext(c)
	a.initStack()
	t := *c.Theme()
	a.pal = paletteFor(&t)
	p := a.pal
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.Selection = p.accent.Alpha(0.3)
	c.SetTheme(&t)

	a.shortcuts(c)

	if c.Vibrancy() {
		c.Root().Background(ui.Transparent)
	}
	root := ui.Box(c).Fill()
	if !c.Focused(a.searchBox) {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		c.OnShortcut(0, ui.KeySpace, a.pl.TogglePlay)
	}
	npOpen, npSettled := a.npState(c)
	root.Children(func() {
		if a.systemStackActive() {
			// SystemStack must be the window's first router and fill it.
			// Nesting it inside the phone bars makes UIKit's screen and
			// the app's touch surface disagree, so cards cannot be tapped.
			a.stack.View(c, func(r *ui.Route) {
				a.followStackRoute()
				r.Title(a.phoneTitle())
				a.phoneStackPage(c, npOpen, npSettled)
			}).Fill()
		} else if a.phone {
			a.phoneView(c, npOpen, npSettled)
		} else {
			page := ui.Row(c).Fill().AlignItems(ui.Stretch)
			page.Children(func() {
				if npOpen && npSettled {
					// Covered by Now Playing: not built, which would cost each
					// of its frames as much again as the stage itself. Where
					// it is scrolled is the app's (pageScroll, navScroll,
					// trackList), so it shows again as it was.
					return
				}
				side := ui.Column(c).Width(sidebarWidth)
				if !c.Vibrancy() {
					side.Background(p.sidebar)
				}
				side.Children(func() { a.sidebar(c) })
				// Keyed, so that a popover of the sidebar opening or closing
				// keeps what the page and its bars hold, their edges' fades.
				ui.Box(c.Key("main")).Grow(1).Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.hairline).Children(func() {
					a.content(c)
					// The bars float over the page, which scrolls under them:
					// positioned, they paint over it.
					a.pageTop(c)
					a.selectBar(c)
					a.playerBar(c)
				})
			})
		}
	})
	// In the window's Overlay, so a phone's Now Playing fills the screen
	// past the bars rather than between them (see nowPlayingLayer).
	a.nowPlayingLayer(c, npOpen, npSettled)
	a.loginDialog(c)
	a.playlistNameDialog(c)
	a.deletePlaylistDialog(c)
	a.descDialog(c)
	a.songSheetView(c)
	a.historySheetView(c)
	a.playlistSheetView(c)
	a.rankVolSheetView(c)
	a.stageMenuView(c)
	a.searchFilterDrawer(c)
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	a.syncWindows()
}

func (a *app) shortcuts(c *ui.Context) {
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	c.OnShortcut(0, ui.KeyBack, a.back)
	c.OnShortcut(0, ui.KeyForward, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	c.OnShortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	c.OnShortcut(ui.Cmd, ui.KeyF, func() {
		a.nowPlaying = false
		a.searchBox.Focus(c)
	})
	if a.nowPlaying {
		c.OnShortcut(0, ui.KeyEscape, func() { a.nowPlaying = false })
		// ⌘ and a number choose Now Playing's tab of that place.
		if a.pl.Current() != nil {
			for i, t := range a.npTabs() {
				c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.choosePane(t.pane) })
			}
		}
	} else if a.phone {
		// Android's system back is Escape: it pops the page, as the
		// bar's back button does. Now Playing takes it while it is open.
		c.OnShortcut(0, ui.KeyEscape, a.back)
	}
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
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
		a.query, a.searched = r.query, r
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
	a.load(r)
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
		a.nowPlaying = false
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
	a.nowPlaying = false
	a.navDir = 1
	a.stackForward()
	a.show(r)
}

func (a *app) sidebar(c *ui.Context) {
	// Under the window buttons where they sit over the sidebar, as the
	// traffic lights do; elsewhere, as close to the top as to the sides.
	top := float32(14)
	if c.TitleBar().Left > 0 {
		top = topBar(c) + 4
	}
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column(c).Fill().Padding(top, 14, 14, 14).Gap(4).DragWindow().Children(func() {
		a.searchField(c)

		ui.Scroll(c.Key("nav")).TrackScroll(&a.navScroll).Grow(1).Margin(0, -6).Padding(0, 6).Gap(4).Children(func() {
			a.navItem(c, iconHome, "为你推荐", route{page: pageHome})
			a.navItem(c, iconDaily, "每日推荐", route{page: pageDaily})
			a.navItem(c, iconRadio, "私人 FM", route{page: pageFM})
			a.navItem(c, iconCharts, "排行榜", route{page: pageCharts})
			a.navItem(c, iconPodcast, "听书", route{page: pagePodcasts})
			a.navItem(c, iconNote, "本地音乐", route{page: pageLocal})
			a.navItem(c, iconClock, "最近播放", route{page: pagePlaylist, id: recentID})
			a.navItem(c, iconCloud, "音乐云盘", route{page: pageCloud})
			a.navItem(c, iconDownload, "下载管理", route{page: pageDownloads})
			if a.searched.query != "" {
				a.navItem(c, iconSearch, "搜索结果", a.searched)
			}
			a.myPlaylists(c, "我的歌单", a.mine, true, &a.mineCollapsed)
			a.myPlaylists(c, "收藏的歌单", a.saved, false, &a.savedCollapsed)
		})

		// What plays, as a card at the foot of the sidebar, over who listens.
		if tr := a.pl.Current(); tr != nil {
			a.sidebarNowPlaying(c, tr)
		}
		a.accountRow(c)
	})
}

func (a *app) navItem(c *ui.Context, icon *ui.SVG, label string, r route) {
	p := a.pal
	selected := a.route.page == r.page && a.route.id == r.id && !a.nowPlaying
	b := ui.ButtonBase(c.Key(label)).Height(34).PaddingX(10).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	bg := ui.Transparent
	switch {
	case selected:
		bg = p.press
	case b.Hovered():
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	color := p.text
	if selected {
		color = p.accent
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(17, 17).TextColor(color)
		ui.Text(c, label).FontSize(13.5).FontWeight(500).TextColor(p.text)
	})
	if b.Clicked() {
		a.open(r)
	}
}

func (a *app) sidebarNowPlaying(c *ui.Context, tr *netease.Track) {
	p := a.pal
	card := ui.ButtonBase(c.Key("np-card")).Gap(10).Padding(8).Radius(12).AlignItems(ui.Center).FocusRing(false).Label("正在播放")
	bg := p.hover
	if card.Hovered() {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	card.Children(func() {
		a.cover(c, tr.Album.PicURL, 96, 40, 6).Shadow(0, 2, 6, 0, p.cardShade)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(12.5).FontWeight(600).SingleLine()
			a.artistLinks(c, tr, p.muted, p.text).FontSize(11.5).SingleLine()
		})
	})
	if card.Clicked() {
		a.nowPlaying = true
	}
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets(c *ui.Context) (top, bottom float32) {
	if a.phone {
		// The phone's top and bottom bars are in the column's flow, not
		// floating over the page, so pages need no room for them. Safe
		// area insets belong to the bars themselves.
		return 0, 0
	}
	top = topBar(c)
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
func topBar(c *ui.Context) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(c.TitleBar().Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// startMark marks where a page's content starts, first in what scrolls:
// once it has moved up, content is under the bar at the top.
func (a *app) startMark(c *ui.Context) {
	b := ui.Box(c.Key("start-mark")).Height(0).Bounds()
	if b.W > 0 {
		top, _ := a.insets(c)
		a.underTop = b.Y < top+pageGap-0.5
	}
}

// endMark marks where a page's content ends, last in what scrolls: while it
// is below the top of the player, content is under the player.
func (a *app) endMark(c *ui.Context) {
	b := ui.Box(c.Key("end-mark")).Height(0).Bounds()
	if b.W > 0 {
		_, h := c.Size()
		_, bottom := a.insets(c)
		a.underBottom = b.Y > h-bottom+0.5
	}
}

// edgeShown returns how much of a scroll edge shows over el: fully while
// content is under its bar, and none at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under bool) float32 {
	target := float32(0)
	if under {
		target = 1
	}
	return el.AnimateTo("shown", target, ui.Animation{Duration: 180 * time.Millisecond})
}

// pageTop is the strip over the top of a page, frosting what scrolls under
// it as macOS 26's hard scroll edge does: it drags the window, and holds
// the back button once there is a page to go back to.
func (a *app) pageTop(c *ui.Context) {
	top, _ := a.insets(c)
	edge := ui.Box(c.Key("top-edge")).Absolute().Top(0).Left(0).Right(0).Height(top).DragWindow().
		Material(glass.ScrollEdge{Hard: true, Background: a.pal.bg})
	edge.Opacity(edgeShown(edge, a.underTop))
	if len(a.history) > 0 || len(a.forward) > 0 {
		ui.Row(c).Absolute().Top(0).Left(20).Height(topBar(c)).AlignItems(ui.Center).Children(func() {
			back := iconButton(c.Key("back"), iconBack, 18, a.pal.muted, "返回").Disabled(len(a.history) == 0)
			if len(a.history) == 0 {
				back.Opacity(0.35)
			}
			if back.Clicked() {
				a.back()
			}
			if len(a.forward) > 0 && iconButton(c.Key("forward"), iconForward, 18, a.pal.muted, "前进").Clicked() {
				a.goForward()
			}
		})
	}
}

func (a *app) content(c *ui.Context) {
	// A new page starts at its top. Not as it is opened: a control in a
	// list, as a page's tabs in its header, opens it as the list builds.
	// On a phone, where pages share one window, the state of each page is
	// kept by route: going back finds the row and the scroll it left.
	if a.scrolled != a.route {
		if a.pageStates == nil {
			a.pageStates = map[route]pageState{}
		}
		if a.phone {
			a.pageStates[a.scrolled] = pageState{a.trackList, a.pageScroll, a.navScroll}
			if saved, ok := a.pageStates[a.route]; ok {
				a.trackList, a.pageScroll, a.navScroll = saved.trackList, saved.pageScroll, saved.navScroll
			} else {
				a.trackList, a.pageScroll, a.navScroll = ui.ListState{}, ui.ScrollState{}, ui.ScrollState{}
			}
		} else {
			a.trackList, a.pageScroll = ui.ListState{}, ui.ScrollState{}
		}
		a.scrolled = a.route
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
	switch a.route.page {
	case pageHome:
		a.homePage(c)
	case pageDaily:
		a.dailyPage(c)
	case pageCharts:
		a.chartsPage(c)
	case pagePlaylist:
		a.playlistPage(c)
	case pageSearch:
		a.searchPage(c)
	case pageFM:
		a.fmPage(c)
	case pageArtist:
		a.artistPage(c)
	case pageAlbum:
		a.albumPage(c)
	case pageUser:
		a.userPage(c)
	case pageMine:
		a.minePage(c)
	case pagePodcast:
		a.podcastPage(c)
	case pagePodcasts:
		a.podcastsPage(c)
	case pageDownloads:
		a.downloadsPage(c)
	case pageLocal:
		a.localPage(c)
	case pageCloud:
		a.cloudPage(c)
	case pageRanking:
		a.rankingPage(c)
	case pageSettings:
		// On a phone this is a tab, not the desktop's separate window.
		a.settingsView(c)
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(c *ui.Context, err string, retry func()) {
	top, bottom := a.insets(c)
	ui.Column(c).Grow(1).Padding(top, 0, bottom, 0).Center().Gap(12).Children(func() {
		ui.Text(c, err).TextColor(a.pal.muted).FontSize(13)
		if retry != nil && ui.Button(c, "重试").Clicked() {
			retry()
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
			a.refresh.Refreshing = false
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
