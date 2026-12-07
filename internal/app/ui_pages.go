package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(min float32) int {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	w, _ := size.Width, _
	inner := w - 2*pagePad
	if !a.phone {
		inner -= sidebarWidth
	}
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(title, sub string) {
	ui.Column().Style(style.Gap(4), style.Margin(0, 0, 18, 0)).Children(func() {
		if sub != "" {
			// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.4))
		}
		ui.Text(title).Style(style.FontSize(30), style.FontWeight(700), style.LetterSpacing(-0.6))
	})
}

// pageHeading is the heading of a page the bar over it already names. On a
// phone the bar says 下载管理, so the page under it says only what it holds:
// the name a second time, in 30-point type, is noise a small screen cannot
// spare. The desktop, which has no bar over the page, keeps both.
func (a *app) pageHeading(title, sub string) {
	if !a.phone {
		a.heading(title, sub)
		return
	}
	if sub == "" {
		ui.Box().Style(style.Height(6))
		return
	}
	// TODO(mygo 1.0): .TextColor(a.pal.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(sub).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(a.pal.muted), style.LetterSpacing(0.2), style.Margin(2, 0, 16, 0))
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(style.FontSize(19), style.FontWeight(700), style.LetterSpacing(-0.3), style.Margin(34, 0, 14, 0))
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

func (a *app) homePage() {
	c := ui.Current()
	loading := len(a.featured) == 0 && len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	now := c.Now()
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	homeScroll := ui.ScrollView().Key("home").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	if homeScroll.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	homeScroll.Children(func() {
		a.startMark()
		defer a.endMark(c)
		hello := greeting(now)
		if a.profile != nil {
			hello += "，" + a.profile.Nickname
		}
		a.heading(hello, fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now)))
		if loading {
			a.homeSkeleton(a.pageShimmer())
			return
		}
		a.dailyCard(now)

		recShown := a.recPlaylists[:min(len(a.recPlaylists), a.columns(168)*2)]
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(recShown) > 0 {
			a.section("今日为你推荐")
			// TODO(mygo 1.0): .Columns(a.columns(168)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range recShown {
					// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
					a.playlistCard(&recShown[i])
				}
			})
		}

		a.section("官方榜单")
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(260)))
		// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
			for i := range official {
				// TODO(mygo 1.0): chartCard no longer takes a context: give the key to the element it makes with .Key
				a.chartCard(&official[i])
			}
		})

		a.section("推荐歌单")
		featured := otherThan(a.featured, recShown)
		// TODO(mygo 1.0): .Columns(a.columns(168)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Columns(style.Repeat(a.columns(168), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
			for i := range featured {
				// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
				a.playlistCard(&featured[i])
			}
		})
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage() {
	c := ui.Current()
	loading := len(a.charts) == 0
	if loading && !a.homeLoading {
		a.centered(a.homeErr, a.loadHome)
		return
	}
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	chartsScroll := ui.ScrollView().Key("charts").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	if chartsScroll.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	chartsScroll.Children(func() {
		a.startMark()
		defer a.endMark(c)
		a.pageHeading("排行榜", "每日更新")
		if loading {
			s := a.pageShimmer()
			a.chartCardsSkeleton(s)
			a.section("全部榜单")
			a.playlistCardsSkeleton(s, a.columns(150)*2, 150, true)
			return
		}
		official := a.charts[:min(4, len(a.charts))]
		cols := min(4, max(2, a.columns(260)))
		// TODO(mygo 1.0): .Columns(cols) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Columns(style.Repeat(cols, style.Fr(1))), style.Gap(20)).Children(func() {
			for i := range official {
				// TODO(mygo 1.0): chartCard no longer takes a context: give the key to the element it makes with .Key
				a.chartCard(&official[i])
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(a.charts) > 4 {
			a.section("全部榜单")
			rest := a.charts[4:]
			// TODO(mygo 1.0): .Columns(a.columns(150)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Columns(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Columns(style.Repeat(a.columns(150), style.Fr(1))), style.GapX(20), style.GapY(28)).Children(func() {
				for i := range rest {
					// TODO(mygo 1.0): playlistCard no longer takes a context: give the key to the element it makes with .Key
					a.playlistCard(&rest[i])
				}
			})
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(pl *netease.Playlist) {
	open := func() { a.open(route{page: pagePlaylist, id: pl.ID}) }
	// A long press on a phone asks the same questions its page's "more"
	// does, where the card has no room for a button to ask them.
	hold := func() { a.openPlaylistSheet(*pl) }
	if a.coverCard(pl.Name, pl.Cover(), pl.PlayCount, pl.UpdateFreq, func() { a.loadPlaylist(pl.ID, true) }, open, hold) {
		open()
	}
}

// coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play; it reports whether the rest was clicked.
// more is the button a phone shows on the cover, and hold what a long press
// on the card does; either may be nil.
func (a *app) coverCard(name, cover string, playCount float64, sub string, play func(), more, hold func()) bool {
	p := a.pal
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase().Style(style.Direction(style.Vertical), style.Gap(10), style.Align(style.Stretch), style.Justify(style.Start)).FocusRing(false).Label(name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	// A touch screen has no hover: the cover's play button, and an extra
	// action where the caller gave one, stay visible on a phone.
	showActions := hovered || a.phone
	card.Children(func() {
		art := ui.Box().Style(style.AspectRatio(1), style.Radius(10))
		lift := style.Transform{}
		if hovered {
			lift = style.Transform{Y: -3}
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
		art.AnimatePose(lift, ui.Snappy)
		art.Children(func() {
			a.coverFill(cover, 400, 10)
			if playCount > 0 {
				ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(2, 7), style.Radius(999), style.Gap(3), style.Align(style.Center), style.Background(style.RGBA(0, 0, 0, 0.35)), style.TextColor(style.RGB(255, 255, 255))).Children(func() {
					ui.Icon(iconHeadset).Style(style.Width(10), style.Height(10))
					ui.Text(plays(playCount)).Style(style.FontSize(10.5), style.FontWeight(600))
				})
			}
			a.coverPlayButton(showActions, play)
			// On a phone, a second button on the cover opens the playlist
			// (or does whatever the caller asked), so the card offers more
			// than a single hidden play affordance.
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.phone && more != nil {
				b := ui.ButtonBase().Key("cover-more").Style(style.Position(style.Absolute), style.Bottom(10), style.Right(56), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(style.RGBA(0, 0, 0, 0.5)), style.TextColor(style.RGB(255, 255, 255))).Style(style.Width(38), style.Height(38)).
					Label("更多").FocusRing(false)
				b.Children(func() { ui.Icon(iconMore).Style(style.Width(16), style.Height(16)) })
				b.OnClick(func() {
					more()
				})
			}
		})
		ui.Text(name).Style(style.FontSize(13), style.FontWeight(500), style.MaxLines(2), style.LineHeight(1.35))
		if sub != "" {
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true), style.Margin(-6, 0, 0, 0))
		}
	})
	// A long press asks what the cover's button asks, and does not also
	// open the card when the finger lifts.
	// TODO(mygo 1.0): LongPressed() is gone: use .OnLongPress(func() { … })
	if a.phone && hold != nil && card.LongPressed() {
		hold()
		return false
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return card.Clicked()
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(url string, px int, radius float32) {
	art := a.art.get(netease.Sized(url, px), false)
	bmp := bitmap(art)
	box := ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Radius(radius))
	in := artIn(box, bmp)
	if in < 1 {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(style.Background(a.pal.hover))
	}
	box.Children(func() {
		// A song, playlist or album the service lists without artwork gets
		// a cover of its own rather than a hole in the page.
		if coverMissing(url, art) {
			coverNote(a.pal.faint, 30)
		}
		artImage(bmp, radius, in)
	})
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(shown bool, play func()) {
	// TODO(mygo 1.0): .Background(a.pal.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	b := ui.ButtonBase().Key("play").Style(style.Position(style.Absolute), style.Bottom(10), style.Right(10), style.Radius(999), style.Align(style.Center), style.Justify(style.Center), style.Background(a.pal.accent), style.TextColor(style.RGB(255, 255, 255)), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)})).Style(style.Width(38), style.Height(38)).
		Label("播放").FocusRing(false)

	// TODO(mygo 1.0): style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade 1 was left out)
	pose := style.Transform{Scale: 0.8, Y: 6}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if shown || b.Hovered() {
		pose = style.Transform{Scale: 1}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(iconPlay).Style(style.Width(15), style.Height(15)).Style(style.Margin(0, 0, 0, 2)) })
	b.OnClick(func() {
		play()
	})
}

// chartCard shows a chart with its top three songs beside its cover.
func (a *app) chartCard(pl *netease.Playlist) {
	p := a.pal
	card := ui.ButtonBase().Style(style.Gap(14), style.Padding(12), style.Radius(14), style.Align(style.Center)).FocusRing(false).Label(pl.Name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	bg := p.hover
	if hovered {
		bg = p.press
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
	card.Style(style.Background(card.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond})))
	card.Children(func() {
		cover := float32(84)
		if a.phone {
			// On a phone the chart is read by its artwork: there is no
			// room for the three song lines beside a 84px cover, so the
			// cover grows and only the name stays.
			cover = 96
		}
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(cover), style.Height(cover)).Style(style.Radius(9), style.Shadow(style.BoxShadow{X: 0, Y: 3, Blur: 10, Spread: -2, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Cover(), 200, 9)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(5)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Baseline)).Children(func() {
				ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pl.UpdateFreq).Style(style.FontSize(11), style.TextColor(p.faint), style.SingleLine(true))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !a.phone {
				for i, line := range pl.Preview {
					ui.Row().Style(style.Gap(7)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d", i+1).Style(style.FontSize(12), style.FontWeight(700), style.Width(10), style.FontFeatures("tnum"), style.TextColor(p.muted))
						ui.RichText(func() {
							ui.Text(line.First).Style(style.FontWeight(500))
							ui.Text("  " + line.Second).Style(style.TextColor(p.muted))
						}).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					})
				}
			}
		})
	})
	card.OnClick(func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	})
}

func (a *app) playlistPage() {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(a.plErr[id], func() { a.loadPlaylist(id, false) })
			return
		}
		s := a.pageShimmer()
		a.trackSkeleton(s, true, func() { a.playlistHeaderSkeleton(s) })
		return
	}
	// A chart's past numbers are offered with its page, read once.
	if pl.UpdateFreq != "" {
		a.loadRankVols(pl)
	}
	shown := a.shownPlaylist(pl)
	a.trackRows(shown.Tracks, true, func() { a.playlistHeader(shown) })
}

func (a *app) playlistHeader(pl *netease.Playlist) {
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
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		// A phone has no room for a cover beside the name and a row of
		// buttons under it: the cover is smaller, and the buttons have a
		// row of their own, which wraps as it must.
		a.phoneDetailHead(pl.Cover(), kind, pl.Name, strings.Join(meta, " · "), desc, false)
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(0, 0, 20, 0)).Children(func() {
			a.playlistActions(pl)
		})
		return
	}
	ui.Row().Style(style.Gap(28), style.Align(style.End), style.Padding(0, 0, 26, 0)).Children(func() {
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(212), style.Height(212)).Style(style.Radius(14), style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 40, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(pl.Cover(), 600, 14)
		})
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kind).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
			ui.Text(pl.Name).Style(style.FontSize(30), style.FontWeight(800), style.LetterSpacing(-0.6), style.MaxLines(2), style.LineHeight(1.2))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(meta, " · ")).Style(style.FontSize(13), style.TextColor(p.muted))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if desc != "" {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strings.ReplaceAll(desc, "\n", " ")).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45), style.Margin(2, 0, 0, 0))
			}
			ui.Row().Style(style.Gap(10), style.Margin(10, 0, 0, 0)).Children(func() {
				a.playlistActions(pl)
			})
		})
	})
}

// playlistActions are what a playlist's page offers: to play it, to play
// it in order at random, to keep it, and what a chart or a playlist of
// the listener's own has besides.
func (a *app) playlistActions(pl *netease.Playlist) {
	p := a.pal
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	pillButton(iconPlay, "播放", p.accent, p.onAccent).OnClick(func() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	})
	// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
	pillButton(iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).OnClick(func() {
		if !a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	})
	if a.savable(pl) {
		icon, label := iconPlus, "收藏"
		if a.isSaved(pl) {
			icon, label = iconCheck, "已收藏"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(icon, label, p.hover.Over(p.bg), p.text).OnClick(func() {
			a.toggleSaved(*pl)
		})
	}
	// The chart as it stood, by the number chosen.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if pl.UpdateFreq != "" || a.rankVolAt[pl.ID] != 0 {
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		vols := pillButton(iconCharts, "往期", p.hover.Over(p.bg), p.text)
		if a.phone {
			// A phone has no menu to drop from the button: the numbers come
			// up as a sheet, as a playlist's own actions do.
			vols.OnClick(func() {
				a.openRankVolSheet(*pl)
			})
		} else {
			vols.Menu(a.rankVolItems(pl))
		}
		if a.rankVolBusy[pl.ID] {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("正在读取…").Style(style.FontSize(12), style.TextColor(p.faint))
		}
		if a.rankVolAt[pl.ID] != 0 {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconReload, "回到最新", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.closeRankVol(pl)
			})
		}
	}
	if mine := a.editable(pl.ID); mine != nil {
		// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
		more := iconButton(iconMore, 18, p.muted, "更多")
		if a.phone {
			// A phone has no menu to drop from the button: the same
			// questions come up as a sheet.
			more.OnClick(func() {
				a.openPlaylistSheet(*mine)
			})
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
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconX, "退出心动模式", p.hover.Over(p.bg), p.text).OnClick(func() {
			a.exitRadio()
		})
	default:
		label := "心动模式"
		if a.radioStarting == heartRadio {
			label = "正在开启…"
		}
		// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
		pillButton(iconHeartFill, label, p.hover.Over(p.bg), p.text).OnClick(func() {
			a.startHeartMode()
		})
	}
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(tracks []netease.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	c := ui.Current()
	p := a.pal
	cur := a.pl.Current()
	// A song's menu can take it out of the playlist it is listed in.
	var pid int64
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	size := c.Size().Get()
	w, _ := size.Width, _
	// An album's page has no column of the album its songs are on, and
	// neither has one of the local library's albums.
	onAlbum := a.route.page == pageAlbum || a.route.page == pageLocal && strings.HasPrefix(a.localPickRef, "album:")
	inner := w - 2*pagePad
	if !a.phone {
		inner -= sidebarWidth
	}
	wide := inner > 820 && !onAlbum
	top, bottom := a.insets()
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	a.selectTracks = tracks
	rows := len(tracks) + 1 + len(footer)
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	songList := ui.List(&a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column().Children(func() {
				a.startMark()
				header()
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(tracks) {
			footer[i-len(tracks)-1]()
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
			row := ui.ButtonBase().Key(tr.ID).Style(style.Height(54), style.Padding(0, 12, 0, 12), style.Gap(14), style.Radius(10), style.Align(style.Center)).FocusRing(false).Label(tr.Name)
			// Material's ripple on Android rows; Apple's systems already
			// highlight a pressed row themselves, so they keep the plain one.
			if a.phone && mobile.Current() == mobile.Material {
				row = mobile.Ink(row)
			}
			a.songContext(row, tr, pid)
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			hovered := row.Hovered()
			bg := style.Transparent
			switch {
			case playing:
				bg = p.accent.Alpha(0.09)
			case checked:
				bg = p.accent.Alpha(0.05)
			case hovered:
				bg = p.hover
			}
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)
			row.Style(style.Background(row.AnimateColor("bg", bg, ui.Animation{Duration: 100 * time.Millisecond})))
			if !tr.Playable() {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				row.Style(ui.LiveOpacity(0.42))
			}
			row.Children(func() {
				ui.Box().Style(style.Width(26), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					switch {
					case selecting:
						a.selectMark(tr)
					case playing:
						a.nowPlayingBars()
					case hovered && tr.Playable():
						// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconPlay).Style(style.Width(13), style.Height(13)).Style(style.TextColor(p.text))
					default:
						// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Textf("%d", i+1).Style(style.FontSize(13), style.FontFeatures("tnum"), style.TextColor(p.faint))
					}
				})
				if covers {
					a.cover(tr.Album.PicURL, 96, 38, 6)
				}
				ui.Column().Style(style.Grow(3), style.Basis(0), style.MinWidth(0), style.Gap(3)).Children(func() {
					name := p.text
					if playing {
						name = p.accent
					}
					spans := []ui.Span{{Text: tr.Name, Style: style.Of(style.FontWeight(500), style.TextColor(name))}}
					if len(tr.Alias) > 0 {
						spans = append(spans, ui.Span{Text: "（" + tr.Alias[0] + "）", Style: style.TextColor(p.faint)})
					}
					ui.Spans(spans).Style(style.FontSize(14), style.SingleLine(true))
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						if tr.VIP || !tr.Playable() {
							vipTag(p.accent, "VIP")
						}
						// Highest quality badge
						if hq := tr.HighestQuality(); hq != "" {
							var badgeColor style.Color
							switch hq {
							case "hires":
								badgeColor = style.Hex("#f5d58a") // gold for Hi-Res
							case "lossless":
								badgeColor = style.Hex("#8ecfc9") // teal for lossless
							case "exhigh", "higher":
								badgeColor = style.Hex("#ffb86c") // orange for high
							default:
								badgeColor = p.muted
							}
							// TODO(mygo 1.0): .TextColor(badgeColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(badgeColor.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(netease.QualityLabel(hq)).Style(style.FontSize(9), style.FontWeight(800), style.LetterSpacing(0.5), style.TextColor(badgeColor), style.Padding(1, 5), style.Radius(3), style.BorderWidth(1), style.BorderColor(badgeColor.Alpha(0.5)))
						}
						a.artistLinks(tr, p.muted, p.text).Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
						// A file says its format, where a song of KuGou's says
						// its quality.
						if f := localFormat(tr); f != "" {
							// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Border(p.muted.Alpha(0.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Border(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(f).Style(style.FontSize(9), style.FontWeight(800), style.LetterSpacing(0.5), style.TextColor(p.muted), style.Padding(1, 5), style.Radius(3), style.BorderWidth(1), style.BorderColor(p.muted.Alpha(0.5)))
						}
						if tr.Reason != "" {
							// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							// TODO(mygo 1.0): .Background(p.accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(tr.Reason).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(p.accent), style.Padding(1, 6), style.Radius(999), style.Background(p.accent.Alpha(0.1)), style.SingleLine(true))
						}
					})
				})
				if wide {
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					album := ui.RichText(func() {}).Style(style.Grow(2), style.Basis(0), style.MinWidth(0), style.FontSize(12.5), style.TextColor(p.muted), style.SingleLine(true))
					album.Children(func() {
						if tr.Album.ID == 0 {
							ui.Text(tr.Album.Name)
						} else {
							// TODO(mygo 1.0): link no longer takes a context: give the key to the element it makes with .Key
							a.link(tr.Album.Name, p.muted, p.text, route{page: pageAlbum, id: tr.Album.ID})
						}
					})
				}
				// A liked song's heart shows; the others' as the pointer is on them.
				// A song of the local library has no heart: its file shows. One of
				// the cloud has none either: KuGou keeps no like of it.
				ui.Box().Style(style.Width(32), style.Height(32)).Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
					switch {
					case tr.Local():
						if hovered {
							// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
							b := iconButton(iconFolder, 15, p.muted, "在文件夹中显示")
							b.OnClick(func() {
								revealPath(tr.Path)
							})
						}
					case tr.Cloud:
						// A cloud file keeps no like of KuGou's, and no folder of
						// the listener's to reveal.
					case a.liked[tr.ID] || hovered:
						// TODO(mygo 1.0): likeButton no longer takes a context: give the key to the element it makes with .Key
						a.likeButton(tr, 15, p.muted)
					}
				})
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(clock(tr.Length())).Style(style.FontSize(12.5), style.FontFeatures("tnum"), style.TextColor(p.faint), style.Width(44), style.TextAlign(style.End))
			})
			// TODO(mygo 1.0): this handler changes a.selectAnchor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			row.OnClick(func() {
				if a.selecting {
					// TODO(mygo 1.0): ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with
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
			})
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
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		mobile.SwipeRow(c.Key(swipeRowKey{id: tr.ID}), nil, mobile.SwipeOptions{
			Trailing: []mobile.SwipeAction{
				{Label: likeLabel, Destructive: false, OnTap: func() {
					hapticSelection()
					a.toggleLike(tr)
				}},
				{Label: "分享", OnTap: func() { a.shareTrack(tr) }},
			},
		}, buildRow)
	}).Key(a.route)

	if a.route.page == pageDaily && songList.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
	songList.Style(style.Grow(1)).Style(style.Padding(top+pageGap, a.listPad(), bottom+32, a.listPad())).ScrollbarInsets(top, 0, bottom, 0)
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars() {
	color := a.pal.accent
	ui.Box().Style(style.Width(16), style.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}
