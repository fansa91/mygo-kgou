package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Downloads: the page that lists every song asked for, newest first, with
// how far it has got, where it was saved, and a second try for the ones
// that failed.

func (a *app) downloadsPage() {
	c := ui.Current()
	entries := a.downloads().entries()
	n := len(entries)
	top, bottom := a.insets()
	rows := 1 + max(n, 1)
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.List(&a.dlList, rows, func(i int) {
		if i == 0 {
			ui.Column().Children(func() {
				a.startMark()
				a.downloadsHeader(n)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if n == 0 {
			a.downloadsEmpty()
			return
		}
		// The newest first, as a list of what was asked for last reads.
		a.downloadRow(&entries[n-i])
	}).Key("downloads").
		Style(s.Grow(1), s.Padding(top+pageGap, a.listPad(), bottom+32, a.listPad())).ScrollbarInsets(s.Pad(top, 0, bottom, 0))
}

// downloadsHeader names the page, how many downloads it holds, and what can
// be done with them all: opening the folder, and clearing what ended.
func (a *app) downloadsHeader(n int) {
	p := a.pal
	sub := "还没有下载"
	if n > 0 {
		sub = fmt.Sprintf("%d 项", n)
	}
	a.pageHeading("下载管理", sub)
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Margin(0, 0, 8, 0)).Children(func() {
		// A phone has no file manager to open the folder in: the songs are
		// the app's, and shared one at a time from their rows.
		if !a.phone {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconFolder, "打开文件夹", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.downloads().openFolder()
			})
		}
		if n > 0 {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconTrash, "清空已完成", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.downloads().clearFinished()
			})
		}
		ui.Box().Style(s.Grow(1))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.phone {
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.downloadDir()).Style(s.FontSize(12), s.TextColor(p.faint), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextAlign(s.End))
		}
	})
}

// downloadRow is one download: what it is, how it is coming along, and what
// can be done with it now.
func (a *app) downloadRow(t *downloadTask) {
	p := a.pal
	ui.Row().Key(t.id).Style(s.Padding(11, 12), s.Gap(14), s.Align(s.Center), s.MinHeight(64), s.Radius(10)).Children(func() {
		a.cover(t.track.Album.PicURL, 96, 42, 6)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(t.track.Name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.track.ArtistNames()).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true))
			a.downloadStatus(t)
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch t.state {
		case dlDone:
			// Off a phone the file is shown in its folder; on one there is
			// no folder to show, and the file is shared instead.
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.phone {
				ui.Button("分享").Key("share").OnClick(func() {
					a.shareFile(t.name)
				})
			} else if iconButton(iconFolder, 15, p.muted, "在文件夹中显示").Clicked() {
				a.downloads().reveal(t.name)
			}
		case dlFailed:
			ui.Button("重试").Key("retry").OnClick(func() {
				a.downloads().retry(t.id)
			})
		}
	})
}

// downloadStatus says how a download is coming along: waiting, how far it
// has got, where it was saved, or why it failed.
func (a *app) downloadStatus(t *downloadTask) {
	p := a.pal
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch t.state {
	case dlWaiting:
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("等待中").Style(s.FontSize(11.5), s.TextColor(p.faint))
	case dlRunning:
		pct := 0
		if t.total > 0 {
			pct = int(float64(t.got) / float64(t.total) * 100)
		}
		// A bar of the row's own, not of the whole width under the title.
		// A phone has no 280 points to spare beside the cover, so the bar
		// takes what the row leaves.
		bar := ui.Row().Style(s.Gap(8), s.Align(s.Center))
		if !a.phone {
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			bar.Style(s.Width(280))
		}
		bar.Children(func() {
			// TODO(mygo 1.0): .Background(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Grow(1), s.Height(3), s.Radius(2), s.Background(p.hairline)).Draw(func(pt *ui.Painter, r ui.Rect) {
				f := float32(0)
				if t.total > 0 {
					f = min(1, float32(float64(t.got)/float64(t.total)))
				}
				if f > 0 {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, p.accent, 2)
				}
			})
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d%%", pct).Style(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(p.muted), s.Width(36), s.TextAlign(s.End))
		})
	case dlDone:
		status := "已保存"
		if q := qualityLabel(t.level); q != "" {
			status += " · " + q
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(status).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true))
	case dlFailed:
		// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(t.err).Style(s.FontSize(11.5), s.TextColor(p.accent), s.SingleLine(true))
	}
}

// downloadsEmpty says what the page is for before anything is asked for.
func (a *app) downloadsEmpty() {
	p := a.pal
	how := "在歌曲上右键选「下载」，或在右键菜单里选「多选」后一起下载"
	if a.phone {
		// A phone opens the same asks from a song's sheet, not a right
		// click that does not exist there.
		how = "在歌曲右侧的「⋯」里选「下载」，或进入多选后一起下载"
	}
	ui.Column().Style(s.Padding(0, 0, 80, 0), s.MinHeight(240), s.Align(s.Center), s.Justify(s.Center), s.Gap(9)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(iconDownload).Style(s.Width(36), s.Height(36)).Style(s.TextColor(p.faint))
		ui.Text("还没有下载").Style(s.FontSize(14.5), s.FontWeight(600))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(how).Style(s.FontSize(12.5), s.TextColor(p.muted), s.MaxLines(2), s.TextAlign(s.Center))
	})
}
