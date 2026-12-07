package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// userDetail and userPlaylists load a user and their playlists from
// NetEase, and followedArtists and subscribedPodcasts what the listener
// follows; tests replace them.
var (
	userDetail         = netease.UserDetail
	userPlaylists      = netease.UserPlaylists
	followedArtists    = netease.FollowedArtists
	subscribedPodcasts = netease.SubscribedPodcasts
)

// userData is what the app has of a user: who they are, and the playlists
// they made that anyone may see. Of the listener's own page, it has the
// artists they follow and the podcasts they subscribe to too, which
// NetEase shows no one else.
type userData struct {
	user      *netease.User
	playlists []netease.Playlist
	loading   int // how many of the two are on their way
	err       string

	artists       []netease.ArtistProfile
	podcasts      []netease.Podcast
	artistsShown  bool // whether artists has loaded once
	podcastsShown bool
	subsLoading   int
}

func (a *app) loadUser(id int64) {
	d := a.users[id]
	if d == nil {
		d = &userData{}
		a.users[id] = d
	}
	if a.profile != nil && a.profile.UserID == id {
		a.loadSubscriptions(d)
	}
	if d.user != nil || d.loading > 0 {
		return
	}
	d.loading, d.err = 2, ""
	go func() {
		u, err := userDetail(id)
		a.post(func() {
			d.loading--
			if err != nil {
				d.err = "用户加载失败"
				return
			}
			d.user = u
		})
	}()
	go func() {
		made, _, err := userPlaylists(id)
		a.post(func() {
			d.loading--
			if err == nil {
				d.playlists = publicPlaylists(made, id)
			}
		})
	}()
}

// loadSubscriptions loads the artists the listener follows and the
// podcasts they subscribe to, each time their page shows: they follow and
// subscribe on other pages, and these keep up. What they had shows while
// the lists are on their way.
//
// KuGou hands this client neither list — followedArtists and
// subscribedPodcasts answer ErrUnsupported — so the page shows these blocks
// only for a service that does, and the 我的 page has no entries of its own
// for them.
func (a *app) loadSubscriptions(d *userData) {
	if d.subsLoading > 0 {
		return
	}
	d.subsLoading = 2
	go func() {
		ars, err := followedArtists()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.artists, d.artistsShown = ars, true
			}
		})
	}()
	go func() {
		pods, err := subscribedPodcasts()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.podcasts, d.podcastsShown = pods, true
			}
		})
	}()
}

// publicPlaylists are the playlists of lists a user made that anyone may
// see: their own, as made lists those they saved too, but not their
// private ones.
func publicPlaylists(lists []netease.Playlist, uid int64) []netease.Playlist {
	var out []netease.Playlist
	for _, pl := range lists {
		if pl.Creator.UserID == uid && pl.Privacy != 10 {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) userPage() {
	p := a.pal
	id := a.route.id
	d := a.users[id]
	if d.user == nil {
		if d.loading == 0 {
			a.centered(d.err, func() { a.loadUser(id) })
			return
		}
		s := a.pageShimmer()
		a.scrollPage(func() {
			a.playlistHeaderSkeleton(s)
			a.playlistCardsSkeleton(s, a.columns(168), 168, false)
		})
		return
	}
	u := d.user
	own := a.profile != nil && a.profile.UserID == id
	size := a.profilePhotoSize()
	a.scrollPage(func() {
		// TODO(mygo 1.0): .Gap(a.profileGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Gap(a.profileGap()), style.Align(style.End)).Children(func() {
			// TODO(mygo 1.0): .Radius(size / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(size/2), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
				a.coverFill(u.AvatarURL, 600, size/2)
			})
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("用户").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
				ui.Text(u.Nickname).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%s 关注 · %s 粉丝", count(u.Follows), count(u.Followeds)).Style(style.FontSize(13), style.TextColor(p.muted))
				if own {
					a.memberRow()
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if u.Signature != "" {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(u.Signature).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
				}
			})
		})
		a.section("创建的歌单")
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case d.loading > 0:
			a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168), 168, false)
		case len(d.playlists) == 0:
			a.empty("暂无公开歌单")
		default:
			// TODO(mygo 1.0): .Columns(a.columns(168)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range d.playlists {
					// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
					a.playlistCard(&d.playlists[i])
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if own && d.podcastsShown {
			a.section("订阅的听书")
			if len(d.podcasts) == 0 {
				a.empty("还没有订阅听书")
			}
			// TODO(mygo 1.0): .Columns(a.columns(340)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(340), style.Fr(1))), style.GapX(8), style.GapY(4), style.Margin(0, -12)).Children(func() {
				for i := range d.podcasts {
					// TODO(mygo 1.0): podcastRow no longer takes a context: give the key to the element it makes with .Key
					a.podcastRow(&d.podcasts[i])
				}
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if own && d.artistsShown {
			a.section("关注的歌手")
			if len(d.artists) == 0 {
				a.empty("还没有关注歌手")
			}
			// TODO(mygo 1.0): .Columns(a.columns(132)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(132), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range d.artists {
					// TODO(mygo 1.0): artistCard no longer takes a context: give the key to the element it makes with .Key
					a.artistCard(&d.artists[i])
				}
			})
		}
	})
}

// memberRow is what the listener's own account pays for, and the day each
// subscription runs out. The 概念版 sells two of them — 超级会员 and
// 豪华会员 — and an account may hold both at once, each ending on its own
// day, so each is said apart rather than as one date.
func (a *app) memberRow() {
	prof := a.profile
	if prof == nil {
		return
	}
	p := a.pal
	var parts []netease.VIPProduct
	for _, prod := range prof.Products {
		if prod.Name != "" {
			parts = append(parts, prod)
		}
	}
	if len(parts) == 0 {
		if prof.Label == "" {
			return
		}
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			vipTag(p.accent, prof.Label)
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("暂无到期时间").Style(style.FontSize(12.5), style.TextColor(p.faint))
		})
		return
	}
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true), style.Margin(2, 0, 0, 0)).Children(func() {
		for _, prod := range parts {
			label := prod.Name
			if day := vipDay(prod.End); day != "" {
				label += " · " + day + " 到期"
			}
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.accent), style.Padding(3, 9), style.Radius(999), style.Background(p.accent.Alpha(0.1)), style.SingleLine(true))
		}
	})
}

// openLiked shows the playlist the listener's liked songs are in. The lists
// of their own are read when they sign in, so the id is usually there to open;
// a page asking for it before they arrived waits for them, rather than saying
// there is nothing to show.
func (a *app) openLiked() {
	if pid := a.likedPlaylist(); pid != 0 {
		a.open(route{page: pagePlaylist, id: pid})
		return
	}
	if a.profile == nil {
		a.toast = "登录后查看你喜欢的音乐"
		return
	}
	a.likedWhenReady = true
	a.loadMine(a.profile.UserID)
	a.toast = "正在读取你喜欢的音乐…"
}

// minePage is the phone's account home: the listener's profile, entries to
// the parts of their library, and the way into settings. It is the root of
// the 我的 tab; settings is one page pushed on top of it.
func (a *app) minePage() {
	p := a.pal
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.profile == nil {
		a.scrollPage(func() {
			ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(18), style.Padding(0, 32)).Children(func() {
				// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(84), style.Height(84)).Style(style.Radius(42), style.Background(p.hover), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(iconUser).Style(style.Width(38), style.Height(38)).Style(style.TextColor(p.faint))
				})
				ui.Text("登录后查看你的音乐").Style(style.FontSize(16), style.FontWeight(600))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("同步歌单、收藏与评论").Style(style.FontSize(13), style.TextColor(p.muted))
				pillButton(nil, "登录", p.accent, p.onAccent).OnClick(func() {
					a.openLogin()
				})
			})
		})
		return
	}

	id := a.profile.UserID
	d := a.users[id]
	size := a.profilePhotoSize()
	pad := a.listPad()
	// The page scrolls without insets at its sides, so that the heading of
	// 歌单 can hold the page's full width while it stays at the top: what
	// scrolls under it would show at its sides otherwise. Each block
	// carries the insets itself.
	a.scrollPageFlush(func() {
		// Profile card: avatar, name and the account's standing.
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(0, pad)).Children(func() {
			// TODO(mygo 1.0): .Gap(a.profileGap()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Gap(a.profileGap()), style.Align(style.Center), style.Margin(0, 0, 8, 0)).Children(func() {
				// TODO(mygo 1.0): .Radius(size / 2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Radius(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(size), style.Height(size)).Style(style.Radius(size/2), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
					a.coverFill(a.profile.AvatarURL, 600, size/2)
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
					ui.Text(a.profile.Nickname).Style(style.FontSize(24), style.FontWeight(800), style.LetterSpacing(-0.5), style.MaxLines(2), style.LineHeight(1.2))
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if d != nil && d.user != nil {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%s 关注 · %s 粉丝", count(d.user.Follows), count(d.user.Followeds)).Style(style.FontSize(13), style.TextColor(p.muted))
					} else if a.profile.Label != "" {
						// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.profile.Label).Style(style.FontSize(12.5), style.TextColor(p.accent))
					}
					if a.profile.VIP || a.profile.Lite {
						a.memberRow()
					}
				})
			})
		})

		// Entries to the library and to settings, as a grid of tiles.
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(0, pad)).Children(func() {
			entry := func(key string, icon *ui.SVG, label string, act func()) {
				// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				tile := ui.ButtonBase().Key(key).Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Center), style.Justify(style.Center), style.Padding(16, 4), style.Radius(14), style.Background(p.hover)).FocusRing(false).Label(label)
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if tile.Hovered() {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					tile.Style(style.Background(p.press))
				}
				tile.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Icon(icon).Style(style.Width(24), style.Height(24)).Style(style.TextColor(p.accent))
					ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(600), style.SingleLine(true))
				})
				tile.OnClick(func() {
					act()
				})
			}
			a.section("我的音乐")
			ui.Box().Style(style.Columns(style.Repeat(4, style.Fr(1))), style.Gap(10)).Children(func() {
				entry("mine-daily", iconDaily, "每日推荐", func() { a.open(route{page: pageDaily}) })
				entry("mine-charts", iconCharts, "排行榜", func() { a.open(route{page: pageCharts}) })
				entry("mine-liked", iconHeart, "我喜欢的", func() { a.openLiked() })
				entry("mine-download", iconDownload, "下载", func() { a.open(route{page: pageDownloads}) })
				entry("mine-recent", iconClock, "最近播放", func() { a.open(route{page: pagePlaylist, id: recentID}) })
				entry("mine-local", iconFolder, "本地音乐", func() { a.open(route{page: pageLocal}) })
				entry("mine-cloud", iconCloud, "音乐云盘", func() { a.open(route{page: pageCloud}) })
				entry("mine-podcast", iconPodcast, "听书", func() { a.open(route{page: pagePodcasts}) })
				entry("mine-home", iconUser, "我的主页", func() { a.open(route{page: pageUser, id: id}) })
				entry("mine-fm", iconRadio, "私人 FM", func() { a.open(route{page: pageFM}) })
				entry("mine-settings", iconSettings, "设置", func() { a.open(route{page: pageSettings}) })
			})
		})

		// 歌单: what they made and what they saved, behind one control, with
		// the way to make one beside it, as the sidebar has. A phone holds
		// them at the top of the page while the covers scroll under them:
		// switching between the two lists, or making one, then never means
		// scrolling back up for the control.
		ui.Box().Style(style.Height(34))
		// TODO(mygo 1.0): .Background(p.bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		head := ui.Column().Style(style.Width(style.Fill), style.Background(p.bg), style.Padding(0, pad, 14, pad))
		// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Sticky is an attribute now: put s.Sticky(…) in the element's Style, given a signal or a function of the state
		head.Sticky().Style(style.Top(0))
		head.Children(func() { a.minePlaylistHead() })
		// TODO(mygo 1.0): .Padding(pad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(style.Padding(0, pad)).Children(func() { a.minePlaylistGrid() })
	})
}

// mineTabMade and mineTabSaved are the two lists 我的 switches between: the
// playlists the listener made, and the ones they saved from others.
const (
	mineTabMade = iota
	mineTabSaved
)

// minePlaylistHead is 我的 歌单's heading, the control choosing between the
// playlists made and the ones saved, and the way to make one: it holds at
// the top of the page as the covers below scroll under it.
func (a *app) minePlaylistHead() {
	p := a.pal
	ui.Row().Style(style.Align(style.Center), style.Margin(0, 0, 14, 0)).Children(func() {
		ui.Text("歌单").Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Grow(1))
		// TODO(mygo 1.0): pillButtonSized no longer takes a context: give the key to the element it makes with .Key
		pillButtonSized(iconPlus, "新建", p.hover.Over(p.bg), p.text, true).OnClick(func() {
			a.newPlaylist(nil)
		})
	})
	if !a.mineLoaded {
		return
	}
	a.segmentedTabs(&a.mineTab,
		[]string{fmt.Sprintf("创建 %d", len(a.mine)), fmt.Sprintf("收藏 %d", len(a.saved))}, "歌单：创建与收藏", nil)
}

// minePlaylistGrid is the playlists the control chose: the ones made, or the
// ones saved from others, one list at a time behind mygo's segmented
// control, as the system's own libraries are. Stacked, the second grid began
// a screen and a half down and the page read as one long list of the same
// covers.
func (a *app) minePlaylistGrid() {
	if !a.mineLoaded {
		// Read once they sign in, and again when a list changes: the page
		// asks for them itself, in case it opened before they arrived.
		if a.profile != nil && !a.mineAsking {
			a.loadMine(a.profile.UserID)
		}
		a.playlistCardsSkeleton(a.pageShimmer(), a.columns(168), 168, false)
		return
	}
	lists, none := a.mine, "还没有创建歌单"
	if a.mineTab == mineTabSaved {
		lists, none = a.saved, "还没有收藏的歌单"
	}
	if len(lists) == 0 {
		a.empty(none)
		return
	}
	// TODO(mygo 1.0): .Columns(a.columns(168)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
		for i := range lists {
			// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
			a.playlistCard(&lists[i])
		}
	})
}

// vipDay is the day a subscription ends, as its page says it: the services
// write "2006-01-02 15:04:05", and the hour is no use there.
func vipDay(stamp string) string {
	if stamp == "" {
		return ""
	}
	if len(stamp) > 10 {
		return stamp[:10]
	}
	return stamp
}

// userRow is a user in a list, opening their page.
func (a *app) userRow(u *netease.User) {
	p := a.pal
	row := ui.ButtonBase().Style(style.Padding(10, 12), style.Gap(14), style.Radius(10), style.Align(style.Center)).FocusRing(false).Label(u.Nickname)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(p.hover))
	}
	row.Children(func() {
		a.cover(u.AvatarURL, 120, 48, 24)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(u.Nickname).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if u.Signature != "" {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(u.Signature).Style(style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
			}
		})
	})
	row.OnClick(func() {
		a.open(route{page: pageUser, id: u.UserID})
	})
}
