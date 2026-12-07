package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A song's record across the charts: the platforms it reached, the best
// place it took on each, and how long it stayed. The phone's song page shows
// it as 歌曲成绩单; it has a page of its own here.

// songRanking is what the page asks for; tests replace it.
var songRanking = netease.SongRanking

// openRanking opens the record of tr, reading it as the page shows.
func (a *app) openRanking(tr *netease.Track) {
	a.rankingTrack = *tr
	a.ranking, a.rankingErr = nil, ""
	a.open(route{page: pageRanking, id: tr.ID})
}

// loadRanking reads the record of the song id, once.
func (a *app) loadRanking(id int64) {
	if a.rankingLoading || id == 0 {
		return
	}
	if a.ranking != nil && a.ranking.Song.ID == id {
		return
	}
	a.rankingLoading, a.rankingErr = true, ""
	go func() {
		rec, err := songRanking(id)
		a.post(func() {
			a.rankingLoading = false
			a.refresh.Refreshing = false
			if err != nil {
				a.rankingErr = "成绩单暂时无法读取"
				return
			}
			a.ranking = rec
		})
	}()
}

// rankingPage shows the song, its record's headline, and each platform's.
func (a *app) rankingPage() {
	c := ui.Current()
	p := a.pal
	tr := a.rankingTrack
	a.loadRanking(tr.ID)
	top, bottom := a.insets()
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	rankScroll := ui.ScrollView().Key("ranking").TrackScroll(&a.pageScroll).Style(style.Grow(1), style.Padding(top+pageGap, pagePad, bottom+48, pagePad)).ScrollbarInsets(style.Pad(top, 0, bottom, 0))
	if rankScroll.PullToRefresh(&a.refresh) {
		a.refreshPage()
	}
	rankScroll.Children(func() {
		a.startMark()
		defer a.endMark(c)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.phone {
			// A phone sets the cover beside the name as every other detail
			// page does, rather than the desktop's larger sleeve.
			a.phoneDetailHead(tr.Album.PicURL, "歌曲成绩单", tr.Name, tr.ArtistNames(), "", false)
			if r := a.ranking; r != nil && (r.Title != "" || r.Note != "") {
				ui.Column().Style(style.Gap(4), style.Padding(0, 0, 24, 0)).Children(func() {
					if r.Title != "" {
						ui.Text(r.Title).Style(style.FontSize(17), style.FontWeight(700))
					}
					if r.Note != "" {
						// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(r.Note).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(3), style.LineHeight(1.45))
					}
				})
			} else {
				ui.Box().Style(style.Height(20))
			}
		} else {
			ui.Row().Style(style.Gap(26), style.Align(style.End), style.Padding(0, 0, 28, 0)).Children(func() {
				// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(172), style.Height(172)).Style(style.Radius(12), style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 36, Spread: -10, Color: p.cardShade})).Children(func() {
					a.coverFill(tr.Album.PicURL, 500, 12)
				})
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(7)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("歌曲成绩单").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(p.accent))
					ui.Text(tr.Name).Style(style.FontSize(28), style.FontWeight(800), style.LetterSpacing(-0.5), style.MaxLines(2), style.LineHeight(1.2))
					// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(tr.ArtistNames()).Style(style.FontSize(14), style.TextColor(p.muted), style.SingleLine(true))
					if r := a.ranking; r != nil {
						if r.Title != "" {
							ui.Text(r.Title).Style(style.FontSize(20), style.FontWeight(700), style.Margin(6, 0, 0, 0))
						}
						if r.Note != "" {
							// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(r.Note).Style(style.FontSize(12.5), style.TextColor(p.muted), style.MaxLines(2), style.LineHeight(1.45))
						}
					}
				})
			})
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.rankingErr != "":
			ui.Column().Style(style.Padding(0, 0, 40, 0), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(a.rankingErr).Style(style.FontSize(13), style.TextColor(p.muted))
				// TODO(mygo 1.0): this handler changes a.ranking, a.rankingErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconReload, "重试", p.hover.Over(p.bg), p.text).OnClick(func() {
					a.ranking, a.rankingErr = nil, ""
					a.loadRanking(tr.ID)
				})
			})
		case a.ranking == nil || a.rankingLoading && a.ranking.Song.ID != tr.ID:
			s := a.pageShimmer()
			for i := 0; i < 4; i++ {
				// TODO(mygo 1.0): bone no longer takes a context: give the key to the element it makes with .Key
				s.bone(12).Style(style.Height(56), style.Width(style.Percent(100)), style.Margin(0, 0, 10, 0))
			}
		case len(a.ranking.Platforms) == 0:
			ui.Column().Style(style.Padding(0, 0, 60, 0), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(iconCharts).Style(style.Width(32), style.Height(32)).Style(style.TextColor(p.faint))
				ui.Text("这首还没有上榜记录").Style(style.FontSize(14), style.FontWeight(600))
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("上榜之后，这里会列出它到过的地方").Style(style.FontSize(12.5), style.TextColor(p.muted))
			})
		default:
			a.section("上榜明细")
			ui.Column().Style(style.Gap(5)).Children(func() {
				for i := range a.ranking.Platforms {
					// TODO(mygo 1.0): rankingRow no longer takes a context: give the key to the element it makes with .Key
					a.rankingRow(&a.ranking.Platforms[i])
				}
			})
		}
	})
}

// rankingRow is one platform's record: which platform, the best place the
// song took there, how long it stayed, and when it was last seen.
func (a *app) rankingRow(pl *netease.RankingPlatform) {
	p := a.pal
	rank := "—"
	if pl.Rank > 0 {
		rank = fmt.Sprintf("最高第 %d 名", pl.Rank)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		// Four columns of fixed widths do not fit across a phone: the
		// platform and its best place share a line, and the rest follows
		// under them.
		// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Padding(10, 12), style.Gap(12), style.Radius(12), style.Align(style.Center), style.Background(p.hover)).Children(func() {
			a.avatar(pl.Logo, 26, p.press)
			ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(600), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					ui.Spacer()
					// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(rank).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.accent), style.SingleLine(true))
				})
				meta := fmt.Sprintf("在榜 %s 次", count(pl.Times))
				if pl.Last != "" {
					meta += " · " + strings.ReplaceAll(pl.Last, "-", "/")
				}
				// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(meta).Style(style.FontSize(12), style.TextColor(p.muted), style.SingleLine(true))
			})
		})
		return
	}
	// TODO(mygo 1.0): .Background(p.hover) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Padding(12, 14), style.Gap(14), style.Radius(12), style.Align(style.Center), style.Background(p.hover)).Children(func() {
		a.avatar(pl.Logo, 26, p.press)
		ui.Text(pl.Name).Style(style.FontSize(14), style.FontWeight(600), style.Width(110), style.SingleLine(true))
		// TODO(mygo 1.0): .TextColor(p.text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(rank).Style(style.FontSize(13), style.Width(110), style.TextColor(p.text))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("在榜 %s 次", count(pl.Times)).Style(style.FontSize(12.5), style.TextColor(p.muted), style.Width(110))
		ui.Box().Style(style.Grow(1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pl.Last != "" {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.ReplaceAll(pl.Last, "-", "/")).Style(style.FontSize(12), style.TextColor(p.faint), style.SingleLine(true))
		}
	})
}
