package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Selecting songs of a list, to download them together: on a page that
// shows a list, a song's menu offers the select; then the list's rows
// become checkboxes, Shift ranges between two taps, and the bar over the
// player takes the marked songs off to the downloads.

// selectModePages are the pages whose lists offer the select.
func (a *app) selectModePages() map[pageKind]bool {
	return map[pageKind]bool{
		pageAlbum: true, pageArtist: true, pageDaily: true,
		pagePlaylist: true, pageSearch: true,
	}
}

// selectPage says the page's list may be selected: one of selectModePages
// that has songs to mark.
func (a *app) selectPage() bool {
	return a.selectModePages()[a.route.page] && len(a.selectTracks) > 0
}

// toggleSelectMode moves the page's list between playing and selecting.
func (a *app) toggleSelectMode() {
	a.selecting = !a.selecting
	a.touch()
	a.selected = map[int64]*netease.Track{}
	a.selectAnchor = -1
	a.redraw()
}

// toggleSelect marks or unmarks tr.
func (a *app) toggleSelect(tr *netease.Track) {
	if a.selected[tr.ID] != nil {
		delete(a.selected, tr.ID)
	} else {
		a.selected[tr.ID] = tr
	}
	a.touch()
}

// rangeSelect marks the list's songs between the anchored row and this one,
// inclusive, so a Shift click selects a stretch of the list at once.
func (a *app) rangeSelect(from, to int) {
	if from > to {
		from, to = to, from
	}
	for i := from; i <= to && i < len(a.selectTracks); i++ {
		a.selected[a.selectTracks[i].ID] = &a.selectTracks[i]
	}
	a.touch()
}

// selectAll marks the list's songs, or none, whichever it does not hold.
func (a *app) selectAll() {
	// Marked all already: clear them.
	all := len(a.selectTracks) > 0
	for _, tr := range a.selectTracks {
		if a.selected[tr.ID] == nil {
			all = false
			break
		}
	}
	if all {
		a.selected = map[int64]*netease.Track{}
		a.touch()
		return
	}
	// Else mark them all, by the list's pointers, as the rows hold them.
	for i := range a.selectTracks {
		a.selected[a.selectTracks[i].ID] = &a.selectTracks[i]
	}
	a.touch()
}

// downloadSelected takes the marked songs to the downloads.
func (a *app) downloadSelected() {
	if len(a.selected) == 0 {
		return
	}
	tracks := make([]netease.Track, 0, len(a.selected))
	for _, tr := range a.selected {
		tracks = append(tracks, *tr)
	}
	a.downloads().add(tracks)
	a.selecting = false
	a.touch()
	a.selected = map[int64]*netease.Track{}
	a.selectAnchor = -1
}

// selectBar is the bar over the player that shows, and takes, the select:
// how many are marked, select all or none, and download them at once. It
// comes with the select, which a song's menu offers, and goes with it.
func (a *app) selectBar() {
	ui.DynamicOn(func() selectKey { return a.selectKey() }, func(selectKey) {
		if !a.selectPage() || !a.selecting {
			return
		}
		p := a.pal
	// TODO(mygo 1.0): .Background(p.sidebar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("select-bar").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(playerBarHeight), s.Height(48), s.Padding(0, 20, 0, 20), s.Gap(14), s.Align(s.Center), s.Background(p.sidebar), s.BorderColor(p.hairline), s.BorderWidth(0, 1, 0, 0)).Children(func() {
			a.selectActions(false)
		})
	})
}

// selectBarPhone is the same bar on a phone, where it takes its place in the
// column over the player strip rather than floating at the height of the
// desktop's player bar: a phone has no such bar, and the select had no bar
// at all there — a page could be put into selecting with no way to mark all
// of it, to download, or to leave.
func (a *app) selectBarPhone() {
	ui.DynamicOn(func() selectKey { return a.selectKey() }, func(selectKey) {
		if !a.selectPage() || !a.selecting {
			return
		}
		p := a.pal
	// TODO(mygo 1.0): .Background(p.sidebar) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.hairline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("select-bar").Style(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center), s.Background(p.sidebar), s.BorderColor(p.hairline), s.BorderWidth(0, 1, 0, 0)).Children(func() {
			a.selectActions(true)
		})
	})
}

// selectKey is what the select's bar is built for: whether the list is
// selecting, the page, and which of its songs are marked.
type selectKey struct {
	on    bool
	page  route
	marks int
}

func (a *app) selectKey() selectKey {
	// The marks are not a signal of their own: what the bar says of them
	// moves as a page is built again, which touch() counts.
	return selectKey{a.selecting, a.pageSig.Get(), len(a.selected) + a.dataSig.Get()}
}

// selectActions is what both bars hold: what is marked, the two ways to mark
// more or none, where the marked songs go, and the way out. compact is the
// phone's, where three full-size pills and a count run off the screen.
func (a *app) selectActions(compact bool) {
	p := a.pal
	// Selecting: what is marked, how to mark it all, and where it goes.
	n := len(a.selected)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if n > 0 {
		ui.Textf("已选 %d 首", n).Style(s.FontSize(13), s.FontWeight(600))
	} else {
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("点歌曲勾选，或全选").Style(s.FontSize(13), s.TextColor(p.muted))
	}
	if compact {
		ui.Spacer()
	}
	// All or none of the list's songs.
	markedAll := false
	if len(a.selectTracks) > 0 {
		markedAll = true
		for _, tr := range a.selectTracks {
			if a.selected[tr.ID] == nil {
				markedAll = false
				break
			}
		}
	}
	allLabel := "取消全选"
	if !markedAll {
		allLabel = "全选"
	}
	// TODO(mygo 1.0): pillButtonSized no longer takes a context: give the key to the element it makes with .Key
	pillButtonSized(iconCheck, allLabel, p.hover.Over(p.bg), p.text, compact).OnClick(func() {
		a.selectAll()
	})
	// The marked songs to the downloads. A phone has no room for the
	// words and the count both.
	dlLabel := "下载所选"
	if compact {
		dlLabel = "下载"
	}
	// TODO(mygo 1.0): pillButtonSized no longer takes a context: give the key to the element it makes with .Key
	dl := pillButtonSized(iconDown, dlLabel, p.accent, p.onAccent, compact)
	if n == 0 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		dl.Disabled(true).Style(ui.LiveOpacity(0.5))
	}
	dl.OnClick(func() {
		a.downloadSelected()
	})
	// Back to the list playing.
	// TODO(mygo 1.0): pillButtonSized no longer takes a context: give the key to the element it makes with .Key
	pillButtonSized(iconX, "取消", p.hover.Over(p.bg), p.text, compact).OnClick(func() {
		a.toggleSelectMode()
	})
}

// selectMark draws a row's check while the list selects: a filled ring when
// the song is marked, an empty one to mark it.
func (a *app) selectMark(tr *netease.Track) ui.Element {
	p := a.pal
	checked := a.selected[tr.ID] != nil
	box := ui.Box().Style(s.Width(20), s.Height(20)).Style(s.Radius(999), s.Align(s.Center), s.Justify(s.Center))
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if checked {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		box.Style(s.Background(p.accent)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.onAccent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconCheck).Style(s.Width(13), s.Height(13)).Style(s.TextColor(p.onAccent))
		})
	} else {
		box.Style(s.BorderWidth(1.5), s.BorderColor(p.faint))
	}
	return box
}
