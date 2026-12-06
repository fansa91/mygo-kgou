package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	w, _ := c.Size()
	inner := w - 2*pagePad
	if !a.phone {
		inner -= sidebarWidth
	}
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(12).FontWeight(600).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(30).FontWeight(700).LetterSpacing(-0.6)
	})
}

// pageHeading is the heading of a page the bar over it already names. On a
// phone the bar says 下载管理, so the page under it says only what it holds:
// the name a second time, in 30-point type, is noise a small screen cannot
// spare. The desktop, which has no bar over the page, keeps both.
func (a *app) pageHeading(c *ui.Context, title, sub string) {
	if !a.phone {
		a.heading(c, title, sub)
		return
	}
	if sub == "" {
		ui.Box(c).Height(6)
		return
	}
	ui.Text(c, sub).FontSize(12.5).FontWeight(600).TextColor(a.pal.muted).
		LetterSpacing(0.2).Margin(2, 0, 16, 0)
}

func (a *app) section(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

// otherThan returns ls without the playlists already shown above it. The
// day's picks and the featured lists come from two services and can name
// the same playlist, which would put one card twice on the same page.
func otherThan(ls, shown []netease.Playlist) []netease.Playlist {
	if len(shown) == 0 {
		return ls
	}
	ids := make(map[int64]bool, len(shown))
	for i := range shown {
		ids[shown[i].ID] = true
	}
	out := make([]netease.Playlist, 0, len(ls))
	for i := range ls {
		if !ids[ls[i].ID] {
			out = append(out, ls[i])
		}
	}
	return out
}

func (a *app) homePage(c *ui.Context) {
	loading := len(a.featured) == 0 && len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets(c)
	homeScroll := ui.Scroll(c.Key("home")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0)
	if homeScroll.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	homeScroll.Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		a.heading(c, hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)))
		if loading {
			a.homeSkeleton(c, a.pageShimmer(c))
			return
		}
		a.dailyCard(c, now)

		recShown := a.recPlaylists[:min(len(a.recPlaylists), a.columns(c, 168)*2)]
		if len(recShown) > 0 {
			a.section(c, "今日为你推荐")
			ui.Grid(c).Columns(a.columns(c, 168)).GapX(20).GapY(28).Children(func() {
				for i := range recShown {
					a.playlistCard(c.Key(recShown[i].ID), &recShown[i])
				}
			})
		}

		a.section(c, "官方榜单")
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(c, 260)))
		ui.Grid(c).Columns(cols).Gap(20).Children(func() {
			for i := range official {
				a.chartCard(c.Key(official[i].ID), &official[i])
			}
		})

		a.section(c, "推荐歌单")
		featured := otherThan(a.featured, recShown)
		ui.Grid(c).Columns(a.columns(c, 168)).GapX(20).GapY(28).Children(func() {
			for i := range featured {
				a.playlistCard(c.Key(featured[i].ID), &featured[i])
			}
		})
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage(c *ui.Context) {
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(c, a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets(c)
	chartsScroll := ui.Scroll(c.Key("charts")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad, bottom+48, pagePad).ScrollbarInsets(top, 0, bottom, 0)
	if chartsScroll.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	chartsScroll.Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		a.pageHeading(c, "排行榜", "每日更新")
		if loading {
			s := a.pageShimmer(c)
			a.chartCardsSkeleton(c, s)
			a.section(c, "全部榜单")
			a.playlistCardsSkeleton(c, s, a.columns(c, 150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(c, 260)))
		ui.Grid(c).Columns(cols).Gap(20).Children(func() {
			for i := range official {
				a.chartCard(c.Key(official[i].ID), &official[i])
			}
		})
		if len(a.charts) > 4 {
			a.section(c, "全部榜单")
			rest := a.charts[4:]
			ui.Grid(c).Columns(a.columns(c, 150)).GapX(20).GapY(28).Children(func() {
				for i := range rest {
					a.playlistCard(c.Key(rest[i].ID), &rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(c *ui.Context, pl *netease.Playlist) {
	open := func() { a.open(route{page: pagePlaylist, id: pl.ID}) }
	// A long press on a phone asks the same questions its page's "more"
	// does, where the card has no room for a button to ask them.
	hold := func() { a.openPlaylistSheet(*pl) }
	if a.coverCard(c, pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }, open, hold) {
		open()
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
// more is the button a phone shows on the cover, and hold what a long press
// on the card does; either may be nil.
func (a *app) coverCard(c *ui.Context, name, cover string, playCount float64, sub string, play func(), more, hold func()) bool {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(name)
	hovered := card.Hovered()
	// A touch screen has no hover: the cover's play button, and an extra
	// action where the caller gave one, stay visible on a phone.
	showActions := hovered || a.phone
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(10)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			a.coverFill(c, cover, 400, 10)
			if playCount > 0 {
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).AlignItems(ui.Center).
					Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(ui.RGB(255, 255, 255)).Children(func() {
					ui.Icon(c, iconHeadset).Size(10, 10)
					ui.Text(c, plays(playCount)).FontSize(10.5).FontWeight(600)
				})
			}
			a.coverPlayButton(c, showActions, play)
			// On a phone, a second button on the cover opens the playlist
			// (or does whatever the caller asked), so the card offers more
			// than a single hidden play affordance.
			if a.phone && more != nil {
				b := ui.ButtonBase(c.Key("cover-more")).Absolute().Bottom(10).Right(56).Size(38, 38).Radius(999).Center().
					Background(ui.RGBA(0, 0, 0, 0.5)).TextColor(ui.RGB(255, 255, 255)).Label("更多").FocusRing(false)
				b.Children(func() { ui.Icon(c, iconMore).Size(16, 16) })
				if b.Clicked() {
					more()
				}
			}
		})
		ui.Text(c, name).FontSize(13).FontWeight(500).MaxLines(2).LineHeight(1.35)
		if sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(p.muted).SingleLine().Margin(-6, 0, 0, 0)
		}
	})
	// A long press asks what the cover's button asks, and does not also
	// open the card when the finger lifts.
	if a.phone && hold != nil && card.LongPressed() {
		hold()
		return false
	}
	return card.Clicked()
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	art := a.art.get(netease.Sized(url, px), false)
	bmp := bitmap(art)
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() {
		// A song, playlist or album the service lists without artwork gets
		// a cover of its own rather than a hole in the page.
		if coverMissing(url, art) {
			coverNote(c, a.pal.faint, 30)
		}
		artImage(c, bmp, radius, in)
	})
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := ui.ButtonBase(c.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(999).Center().
		Background(a.pal.accent).TextColor(ui.RGB(255, 255, 255)).Label("播放").FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	if shown || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconPlay).Size(15, 15).Margin(0, 0, 0, 2) })
	if b.Clicked() {
		play()
	}
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase(c).Gap(14).Padding(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(pl.Name)
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	card.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond}))
	card.Children(func() {
		cover := float32(84)
		if a.phone {
			// On a phone the chart is read by its artwork: there is no
			// room for the three song lines beside a 84px cover, so the
			// cover grows and only the name stays.
			cover = 96
		}
		ui.Box(c).Size(cover, cover).Radius(9).Shadow(0, 3, 10, -2, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 200, 9)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, pl.Name).FontSize(14).FontWeight(700).SingleLine()
				ui.Text(c, pl.UpdateFreq).FontSize(11).TextColor(p.faint).SingleLine()
			})
			if !a.phone {
				for i, line := range pl.Preview {
					ui.Row(c).Gap(7).Children(func() {
						ui.Textf(c, "%d", i+1).FontSize(12).FontWeight(700).Width(10).FontFeatures("tnum").TextColor(p.muted)
						ui.RichText(c,
							ui.Span{Text: line.First, Weight: 500},
							ui.Span{Text: "  " + line.Second, Color: p.muted},
						).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
					})
				}
			}
		})
	})
	if card.Clicked() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	// A chart's past numbers are offered with its page, read once.
	if pl.UpdateFreq != "" {
		a.loadRankVols(pl)
	}
	shown := a.shownPlaylist(pl)
	a.trackRows(c, shown.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, shown) })
}

func (a *app) playlistHeader(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	kind := "歌单"
	switch {
	case pl.ID == recentID:
		kind = "本机记录"
	case a.rankVolAt[pl.ID] != 0 && pl.Description != "":
		kind = "榜单 · " + pl.Description
	case pl.UpdateFreq != "":
		kind = "榜单 · " + pl.UpdateFreq
	}
	var meta []string
	if pl.Creator.Nickname != "" {
		meta = append(meta, pl.Creator.Nickname)
	}
	meta = append(meta, fmt.Sprintf("%d 首", len(pl.Tracks)))
	if pl.PlayCount > 0 {
		meta = append(meta, plays(pl.PlayCount)+" 次播放")
	}
	desc := strings.TrimSpace(pl.Description)
	if a.phone {
		// A phone has no room for a cover beside the name and a row of
		// buttons under it: the cover is smaller, and the buttons have a
		// row of their own, which wraps as it must.
		a.phoneDetailHead(c, pl.Cover(), kind, pl.Name, strings.Join(meta, " · "), desc, false)
		ui.Row(c).Gap(8).Wrap().Margin(0, 0, 20, 0).Children(func() {
			a.playlistActions(c, pl)
		})
		return
	}
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, pl.Cover(), 600, 14)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, kind).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			if desc != "" {
				ui.Text(c, strings.ReplaceAll(desc, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				a.playlistActions(c, pl)
			})
		})
	})
}

// playlistActions are what a playlist's page offers: to play it, to play
// it in order at random, to keep it, and what a chart or a playlist of
// the listener's own has besides.
func (a *app) playlistActions(c *ui.Context, pl *netease.Playlist) {
	p := a.pal
	if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	}
	if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Clicked() {
		if !a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	}
	if a.savable(pl) {
		icon, label := iconPlus, "收藏"
		if a.isSaved(pl) {
			icon, label = iconCheck, "已收藏"
		}
		if pillButton(c.Key("save"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
			a.toggleSaved(*pl)
		}
	}
	// The chart as it stood, by the number chosen.
	if pl.UpdateFreq != "" || a.rankVolAt[pl.ID] != 0 {
		vols := pillButton(c.Key("vols"), iconCharts, "往期", p.hover.Over(p.bg), p.text)
		if a.phone {
			// A phone has no menu to drop from the button: the numbers come
			// up as a sheet, as a playlist's own actions do.
			if vols.Clicked() {
				a.openRankVolSheet(*pl)
			}
		} else {
			vols.Menu(a.rankVolItems(pl))
		}
		if a.rankVolBusy[pl.ID] {
			ui.Text(c, "正在读取…").FontSize(12).TextColor(p.faint)
		}
		if a.rankVolAt[pl.ID] != 0 {
			if pillButton(c.Key("vol-latest"), iconReload, "回到最新", p.hover.Over(p.bg), p.text).Clicked() {
				a.closeRankVol(pl)
			}
		}
	}
	if mine := a.editable(pl.ID); mine != nil {
		more := iconButton(c.Key("more"), iconMore, 18, p.muted, "更多")
		if a.phone {
			// A phone has no menu to drop from the button: the same
			// questions come up as a sheet.
			if more.Clicked() {
				a.openPlaylistSheet(*mine)
			}
		} else {
			more.Menu(func(m *ui.Menu) {
				if m.Item("重命名…").Chosen() {
					a.startRename(mine)
				}
				m.Separator()
				if m.Item("删除歌单…").Chosen() {
					a.confirmDelete(mine)
				}
			})
		}
	}
	switch {
	case pl.SpecialType != 5:
	case a.pl.Radio() == heartRadio:
		if pillButton(c.Key("heart"), iconX, "退出心动模式", p.hover.Over(p.bg), p.text).Clicked() {
			a.exitRadio()
		}
	default:
		label := "心动模式"
		if a.radioStarting == heartRadio {
			label = "正在开启…"
		}
		if pillButton(c.Key("heart"), iconHeartFill, label, p.hover.Over(p.bg), p.text).Clicked() {
			a.startHeartMode()
		}
	}
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []netease.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	p := a.pal
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	w, _ := c.Size()
	// An album's page has no column of the album its songs are on, and
	// neither has one of the local library's albums.
	onAlbum := a.route.page == pageAlbum || a.route.page == pageLocal && strings.HasPrefix(a.localPickRef, "album:")
	inner := w - 2*pagePad
	if !a.phone {
		inner -= sidebarWidth
	}
	wide := inner > 820 && !onAlbum
	top, bottom := a.insets(c)
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	a.selectTracks = tracks
	rows := len(tracks) + 1 + len(footer)
	songList := ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(tracks) {
			footer[i-len(tracks)-1](c)
			return
		}
		i--
		tr := &tracks[i]
		playing := cur != nil && cur.ID == tr.ID
		selecting := a.selecting
		checked := selecting && a.selected[tr.ID] != nil

		// buildRow draws the song as a normal, tappable row. On a phone an
		// online song is also swipable: the row is wrapped in mobile.SwipeRow
		// so a finger can reveal like and share. A local or cloud file has
		// neither, and a row in multi-select must not steal the drag, so
		// those keep the plain row.
		buildRow := func() {
			row := ui.ButtonBase(c.Key(tr.ID)).Height(54).PaddingX(12).Gap(14).Radius(10).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
			// Material's ripple on Android rows; Apple's systems already
			// highlight a pressed row themselves, so they keep the plain one.
			if a.phone && mobile.Current() == mobile.Material {
				row = mobile.Ink(row)
			}
			a.songContext(row, tr, pid)
			hovered := row.Hovered()
			bg := ui.Transparent
			switch {
			case playing:
				bg = p.accent.Alpha(0.09)
			case checked:
				bg = p.accent.Alpha(0.05)
			case hovered:
				bg = p.hover
			}
			row.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond}))
			if !tr.Playable() {
				row.Opacity(0.42)
			}
			row.Children(func() {
				ui.Box(c).Width(26).Center().Children(func() {
					switch {
					case selecting:
						a.selectMark(c, tr)
					case playing:
						a.nowPlayingBars(c)
					case hovered && tr.Playable():
						ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
					default:
						ui.Textf(c, "%d", i+1).FontSize(13).FontFeatures("tnum").TextColor(p.faint)
					}
				})
				if covers {
					a.cover(c, tr.Album.PicURL, 96, 38, 6)
				}
				ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
					name := p.text
					if playing {
						name = p.accent
					}
					spans := []ui.Span{{Text: tr.Name, Weight: 500, Color: name}}
					if len(tr.Alias) > 0 {
						spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Color: p.faint})
					}
					ui.RichText(c, spans...).FontSize(14).SingleLine()
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						if tr.VIP || !tr.Playable() {
							vipTag(c, p.accent, "VIP")
						}
						// Highest quality badge
						if hq := tr.HighestQuality(); hq != "" {
							var badgeColor ui.Color
							switch hq {
							case "hires":
								badgeColor = ui.Hex("#f5d58a") // gold for Hi-Res
							case "lossless":
								badgeColor = ui.Hex("#8ecfc9") // teal for lossless
							case "exhigh", "higher":
								badgeColor = ui.Hex("#ffb86c") // orange for high
							default:
								badgeColor = p.muted
							}
							ui.Text(c, netease.QualityLabel(hq)).FontSize(9).FontWeight(800).LetterSpacing(0.5).TextColor(badgeColor).
								Padding(1, 5).Radius(3).Border(1, badgeColor.Alpha(0.5))
						}
						a.artistLinks(c, tr, p.muted, p.text).FontSize(12.5).SingleLine().Shrink(1).MinWidth(0)
						// A file says its format, where a song of KuGou's says
						// its quality.
						if f := localFormat(tr); f != "" {
							ui.Text(c, f).FontSize(9).FontWeight(800).LetterSpacing(0.5).TextColor(p.muted).
								Padding(1, 5).Radius(3).Border(1, p.muted.Alpha(0.5))
						}
						if tr.Reason != "" {
							ui.Text(c, tr.Reason).FontSize(10.5).FontWeight(600).TextColor(p.accent).Padding(1, 6).Radius(999).Background(p.accent.Alpha(0.1)).SingleLine()
						}
					})
				})
				if wide {
					album := ui.RichText(c).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).TextColor(p.muted).SingleLine()
					album.Children(func() {
						if tr.Album.ID == 0 {
							ui.Text(c, tr.Album.Name)
						} else {
							a.link(c.Key("album"), tr.Album.Name, p.muted, p.text, route{page: pageAlbum, id: tr.Album.ID})
						}
					})
				}
				// A liked song's heart shows; the others' as the pointer is on them.
				// A song of the local library has no heart: its file shows. One of
				// the cloud has none either: KuGou keeps no like of it.
				ui.Box(c).Size(32, 32).Center().Children(func() {
					switch {
					case tr.Local():
						if hovered {
							b := iconButton(c.Key("reveal"), iconFolder, 15, p.muted, "在文件夹中显示")
							if b.Clicked() {
								revealPath(tr.Path)
							}
						}
					case tr.Cloud:
						// A cloud file keeps no like of KuGou's, and no folder of
						// the listener's to reveal.
					case a.liked[tr.ID] || hovered:
						a.likeButton(c.Key("like"), tr, 15, p.muted)
					}
				})
				ui.Text(c, clock(tr.Length())).FontSize(12.5).FontFeatures("tnum").TextColor(p.faint).Width(44).TextAlign(ui.End)
			})
			if row.Clicked() {
				if a.selecting {
					if row.ClickModifiers()&ui.Shift != 0 && a.selectAnchor >= 0 {
						a.rangeSelect(a.selectAnchor, i)
					} else {
						a.toggleSelect(tr)
					}
					a.selectAnchor = i
					a.redraw()
				} else if tr.Playable() {
					a.pl.PlayQueue(tracks, i)
				}
			}
		}

		swipable := a.phone && !selecting && !tr.Local() && !tr.Cloud && tr.ProgramID == 0
		if !swipable {
			buildRow()
			return
		}
		likeLabel := "喜欢"
		if a.liked[tr.ID] {
			likeLabel = "取消喜欢"
		}
		mobile.SwipeRow(c.Key(swipeRowKey{id: tr.ID}), nil, mobile.SwipeOptions{
			Trailing: []mobile.SwipeAction{
				{Label: likeLabel, Destructive: false, OnTap: func() {
					hapticSelection()
					a.toggleLike(tr)
				}},
				{Label: "分享", OnTap: func() { a.shareTrack(tr) }},
			},
		}, buildRow)
	})
	if a.route.page == pageDaily && songList.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	songList.Grow(1).Padding(top+pageGap, a.listPad(), bottom+32, a.listPad()).ScrollbarInsets(top, 0, bottom, 0)
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
