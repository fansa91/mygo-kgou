package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

// The phone shell keeps the app's one window and its pages: the sidebar
// becomes a tab bar, the player bar a strip above it, and Now Playing
// still covers everything. Pages themselves are unchanged: only where
// they are put moves.

var phoneTabRoot = [4]route{
	{page: pageHome},
	{page: pageSearch},
	{page: pageLocal},
	{page: pageMine},
}

// phoneTabOf says which destination a page belongs to, so that a page
// opened from anywhere and a system back still light the right tab. The four
// tabs' own pages have a fixed home; every other page — an album, an artist,
// a playlist — belongs to the tab it was opened from. That matters as much
// for the bar's highlight as for the check in phoneView: an album opened
// from a search result must read as 发现, not as 首页, or the bar treats the
// page change as a tap on another tab.
func (a *app) phoneTabOf(r route) int {
	switch r.page {
	case pageHome:
		return 0
	case pageSearch:
		return 1
	case pageLocal:
		return 2
	case pageMine:
		return 3
	}
	if tab, ok := a.phoneRouteTab[r]; ok {
		return tab
	}
	return a.phoneTab
}

// isPhoneTabRoot reports whether r is the first page of one of the bottom
// tabs, which has no back button of its own.
func (a *app) isPhoneTabRoot(r route) bool {
	for _, root := range phoneTabRoot {
		if r.page != root.page {
			continue
		}
		if r.page == pageSearch {
			return r.query == ""
		}
		return true
	}
	return false
}

func (a *app) phoneTitle() string {
	switch a.route.page {
	case pageHome:
		return "为你推荐"
	case pageDaily:
		return "每日推荐"
	case pageFM:
		return "私人 FM"
	case pageCharts, pageRanking:
		return "排行榜"
	case pagePlaylist:
		if a.route.id == recentID {
			return "最近播放"
		}
		return "歌单"
	case pageSearch:
		if a.route.query == "" {
			return "发现"
		}
		return "搜索结果"
	case pageArtist:
		return "歌手"
	case pageAlbum:
		return "专辑"
	case pageUser:
		return "我的主页"
	case pagePodcast:
		return "节目"
	case pagePodcasts:
		return "听书"
	case pageDownloads:
		return "下载管理"
	case pageLocal:
		return "本地音乐"
	case pageCloud:
		return "音乐云盘"
	case pageMine:
		return "我的"
	case pageSettings:
		return "设置"
	}
	return ""
}

// phoneSelectTab opens the tab's first page. A search tab with nothing
// searched yet still needs its page's data: its own field searches as it
// is typed, and the page reads that data as it builds.
func (a *app) phoneSelectTab(i int) {
	if i < 0 || i >= len(phoneTabRoot) {
		return
	}
	r := phoneTabRoot[i]
	if r.page == pageSearch {
		if a.searches == nil {
			a.searches = map[route]*searchData{}
		}
		if a.searches[r] == nil {
			d := &searchData{}
			d.page.loaded = true
			a.searches[r] = d
		}
	}
	if r.page == pageMine && a.profile != nil {
		// The account home loads the listener's own page.
		r.id = a.profile.UserID
	}
	a.phoneTab = i
	a.open(r)
}

// phoneView builds the shell around the pages, above which Now Playing
// rises. It is built instead of the sidebar-and-window layout on phones.
func (a *app) phoneView(c *ui.Context, npOpen, npSettled bool) {
	// A view dragged down shows the page under it, so it is built while the
	// finger holds it clear of the top; otherwise, settled over the pages,
	// it leaves them unbuilt: they keep their scroll and cost nothing per
	// frame.
	if npOpen && npSettled && a.npSwipe.offset.Y <= 0 {
		return
	}
	// The bar writes the destination it was tapped into selected; following
	// it is what opens that destination's page. Compare with the tab this
	// frame started on, not with the route now: a button on the page can
	// open another tab's page while the frame is being built, and that is
	// not a tap on the bar. Comparing with the new route would send the
	// listener straight back to where they were.
	selected := a.phoneTabOf(a.route)
	startedOn := selected
	ui.Column(c).Fill().Children(func() {
		// A tab's own page needs no title bar over it: the bar at the foot
		// already says which tab shows, and the page starts with its own
		// heading (the day's greeting, 发现音乐, the songs, the account).
		// Only a page opened from one keeps the bar, for its way back.
		if !a.isPhoneTabRoot(a.route) {
			a.phoneTop(c)
		}
		a.phonePages(c)
		a.selectBarPhone(c)
		a.phonePlayer(c)
		mobile.BottomBar(c, &selected, phoneBarButtons...)
		a.phoneBackToTop(c)
	})
	if selected != startedOn {
		a.phoneSelectTab(selected)
	}
}

// phoneBackToTop is a floating button on long pages once a finger has
// scrolled well down: one tap returns to the top. It only appears on the
// pages that keep their place in a.pageScroll, which is what it scrolls
// back. Pages listing songs in a ListState keep their offset there, so they
// are left alone rather than given a button that would not move them.
func (a *app) phoneBackToTop(c *ui.Context) {
	if !a.phone || a.nowPlaying || !phoneUsesPageScroll(a.route.page) || a.pageScroll.Y < 320 {
		return
	}
	b := mobile.FloatingButton(c.Key("back-to-top"), "回到顶部", func(p *ui.Painter, r ui.Rect, color ui.Color) {
		p.Icon(iconUp, r, color)
	})
	b.Absolute().Right(16).Bottom(playerBarHeight + 76)
	if b.Clicked() {
		hapticSelection()
		a.pageScroll.ScrollTo(0, 0, ui.Smooth)
	}
}

// phoneUsesPageScroll reports whether a page keeps its scroll in the shared
// a.pageScroll, the ones a back-to-top button can actually scroll.
func phoneUsesPageScroll(p pageKind) bool {
	switch p {
	case pageHome, pageCharts, pageRanking, pageFM, pagePodcasts, pageArtist:
		return true
	}
	return false
}

// npPageTurn is how long a page takes to slide away and the next to arrive,
// and npTabFade the crossfade a tab switch makes in its place: the page
// arriving goes over the one leaving, which fades out a little slower, so
// that the two are never both half seen. A turn is short because both pages
// are drawn while it lasts: on a phone that is twice the work of one frame,
// and a long turn shows the reader every frame the phone could not keep up
// with.
const (
	npPageTurn   = 200 * time.Millisecond
	npTabFadeIn  = 140 * time.Millisecond
	npTabFadeOut = 200 * time.Millisecond
)

// npPageShift is how far a page comes from, and goes to, as the pages turn:
// far enough to be seen going, near enough that the page beside it is never
// shown empty.
const npPageShift = 56

// phonePages puts the page of the route where a phone shows pages, and
// slides it in as it changes: forward from the right, back from the left,
// with the page before going the other way. A tab switch is no step from
// the page it leaves, so the two cross-fade where they are.
func (a *app) phonePages(c *ui.Context) {
	// One parent for every page, so that a page leaving is still there for
	// the copy that fades or slides away; the page itself is keyed by what
	// it shows, so that its state comes back to it.
	box := ui.Box(c.Key("phone-pages")).Grow(1).Basis(0).FillWidth().Clip()
	dir := float32(a.navDir) * npPageShift
	turn := ui.ElementTransition{
		Duration: npPageTurn,
		Enter:    &ui.Motion{X: dir},
		Exit:     &ui.Motion{X: -dir},
	}
	if a.navDir == 0 {
		turn.Duration, turn.ExitDuration = npTabFadeIn, npTabFadeOut
		turn.Enter, turn.Exit = &ui.Motion{}, &ui.Motion{}
	}
	// The page going leaves the way the coming one does not: the parent
	// says so, in the frame it goes.
	box.ChildExit(ui.Motion{X: -dir}).Children(func() {
		ui.Column(c.Key(a.route)).Absolute().Fill().Transition(turn).Children(func() { a.content(c) })
	})
}

// phoneStackPage is the full-window page of a system-stack screen. The
// router is outside it (see view); only the system bar is omitted, while the
// app's player and tabs remain inside every screen.
func (a *app) phoneStackPage(c *ui.Context, npOpen, npSettled bool) {
	if npOpen && npSettled && a.npSwipe.offset.Y <= 0 {
		return
	}
	selected := a.phoneTabOf(a.route)
	startedOn := selected
	ui.Column(c).Fill().Children(func() {
		if !a.stack.InSystemStack(c) && !a.isPhoneTabRoot(a.route) {
			a.phoneTop(c)
		}
		ui.Box(c).Grow(1).Basis(0).FillWidth().Clip().Children(func() { a.content(c) })
		a.selectBarPhone(c)
		a.phonePlayer(c)
		mobile.BottomBar(c, &selected, phoneBarButtons...)
		a.phoneBackToTop(c)
	})
	if selected != startedOn {
		a.phoneSelectTab(selected)
	}
}

func (a *app) phoneTop(c *ui.Context) {
	mobile.TopBar(c, mobile.TopBarOptions{
		Title: a.phoneTitle(),
		Leading: func() {
			// Where the system shows a stack it draws its own back button,
			// and handles the edge swipe; drawing ours as well would put
			// two back arrows on the screen.
			if a.systemStackActive() && a.stack.InSystemStack(c) {
				return
			}
			// The root page of a tab has no back button, even when earlier
			// tab switches left entries in the history.
			if len(a.history) == 0 || a.isPhoneTabRoot(a.route) {
				return
			}
			b := ui.ButtonBase(c.Key("phone-back")).Size(40, 40).Center().
				Radius(20).FocusRing(false).Label("返回")
			b.Children(func() { ui.Icon(c, iconBack).Size(20, 20) })
			if b.Clicked() {
				// Searching is not a step away from another page: a search
				// the field made replaces the discover page rather than
				// opening one, so back returns to it with the field empty.
				if a.route.page == pageSearch {
					a.navDir = -1
					a.show(route{page: pageSearch})
					return
				}
				a.back()
			}
		},
		Trailing: func() {
			// The four tabs search from the 发现 tab of the bar below, so
			// their own pages need no search button beside the title, and
			// a page of results is a search already. A page opened from
			// one of them keeps it, a step back to searching for what it
			// shows.
			if a.route.page == pageSearch || a.isPhoneTabRoot(a.route) {
				return
			}
			b := ui.ButtonBase(c.Key("phone-search")).Size(40, 40).Center().
				Radius(20).FocusRing(false).Label("搜索")
			b.Children(func() { ui.Icon(c, iconSearch).Size(19, 19) })
			if b.Clicked() {
				a.phoneSelectTab(1)
			}
		},
	})
}

// phonePlayer is the small strip above the tab bar: what plays, and the
// two controls a finger reaches for most. Its whole row opens Now Playing.
func (a *app) phonePlayer(c *ui.Context) {
	p := a.pal
	tr := a.pl.Current()
	row := ui.ButtonBase(c.Key("phone-player")).FillWidth().Height(58).
		Padding(0, 12).Gap(10).AlignItems(ui.Center).FocusRing(false).
		Background(p.sidebar).Label("打开正在播放")
	row.Children(func() {
		if tr == nil {
			ui.Box(c).Size(38, 38).Radius(6).Background(p.hover).Center().Children(func() {
				ui.Icon(c, iconNote).Size(17, 17).TextColor(p.faint)
			})
			ui.Text(c, "未在播放").FontSize(13).TextColor(p.muted)
			return
		}
		ui.Box(c).Size(38, 38).Shrink(0).Children(func() {
			a.cover(c, tr.Album.PicURL, 80, 38, 6)
		})
		names := make([]string, len(tr.Artists))
		for i, ar := range tr.Artists {
			names[i] = ar.Name
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, tr.Name).FontSize(13).FontWeight(600).SingleLine()
			ui.Text(c, strings.Join(names, " / ")).FontSize(11).TextColor(p.muted).SingleLine()
		})
		// playButton turns its icon with the playing state, and its click
		// comes before the row's: a tap on play plays, a tap elsewhere in
		// the strip opens Now Playing.
		if playButton(c.Key("phone-play"), a.pl.Playing(), 18, p.text).Clicked() {
			a.pl.TogglePlay()
		}
		if iconButton(c.Key("phone-next"), iconNext, 18, p.muted, "下一首").Clicked() {
			a.pl.Next()
		}
		// The list is a step away: the queue opens over the player it
		// belongs to, rather than a tap through the full view first.
		if iconButton(c.Key("phone-queue"), iconQueue, 18, p.muted, "歌曲列表").Clicked() {
			a.npPane = paneQueue
			a.npQueueOpen = true
			a.nowPlaying = true
		}
	})
	if row.Clicked() {
		a.nowPlaying = true
	}
}

// stroke draws a tab icon in the color the bar gives it.
func phoneStroke(paths ...func(p *ui.Path, r ui.Rect)) func(*ui.Painter, ui.Rect, ui.Color) {
	return func(pn *ui.Painter, r ui.Rect, color ui.Color) {
		var path ui.Path
		for _, draw := range paths {
			draw(&path, r)
		}
		pn.StrokePath(&path, 1.8, color)
	}
}

var phoneBarButtons = []mobile.BarButton{
	{Label: "首页", Icon: phoneStroke(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+3, r.Y+11).LineTo(r.X+12, r.Y+3).LineTo(r.X+21, r.Y+11).
			LineTo(r.X+21, r.Y+21).LineTo(r.X+3, r.Y+21).Close()
	})},
	{Label: "发现", Icon: phoneStroke(func(p *ui.Path, r ui.Rect) {
		p.Circle(r.X+11, r.Y+11, 6)
	}, func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+16, r.Y+16).LineTo(r.X+21, r.Y+21)
	})},
	{Label: "乐库", Icon: phoneStroke(func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+9, r.Y+17).LineTo(r.X+9, r.Y+5).LineTo(r.X+20, r.Y+3).LineTo(r.X+20, r.Y+15)
	}, func(p *ui.Path, r ui.Rect) {
		p.Circle(r.X+6.5, r.Y+18, 2.5)
	}, func(p *ui.Path, r ui.Rect) {
		p.Circle(r.X+17.5, r.Y+16, 2.5)
	})},
	{Label: "我的", Icon: phoneStroke(func(p *ui.Path, r ui.Rect) {
		p.Circle(r.X+12, r.Y+8, 4)
	}, func(p *ui.Path, r ui.Rect) {
		p.MoveTo(r.X+4, r.Y+21).LineTo(r.X+5, r.Y+16).LineTo(r.X+19, r.Y+16).LineTo(r.X+20, r.Y+21)
	})},
}
