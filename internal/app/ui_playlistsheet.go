package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/netease"
)

// playlistSheet is the phone's actions for a playlist: what the "more"
// button of its page opens, and what a long press on its card opens. The
// desktop keeps the menu itself; a phone has no menu to drop from a card,
// and a card has no room for another button beside play and open.
type playlistSheet struct {
	open *ui.Signal[bool]
	pl   netease.Playlist
}

// openPlaylistSheet asks for the actions of playlist pl.
func (a *app) openPlaylistSheet(pl netease.Playlist) {
	// The sheet the view holds is opened, not replaced: the 1.0 view runs
	// once, and a signal it does not follow shows nothing.
	if a.plSheet.open == nil {
		a.plSheet.open = ui.NewSignal(false)
	}
	a.plSheet.pl = pl
	a.plSheet.open.Set(true)
	hapticImpact()
}

// playlistSheetActions are what the sheet offers for playlist pl: to open
// it, to keep it or let it go, and, for the listener's own, to rename it or
// delete it. What cannot be done to it is left out, rather than grayed.
func (a *app) playlistSheetActions(pl netease.Playlist) []mobile.Action {
	acts := []mobile.Action{{Label: "打开歌单", OnTap: func() {
		a.open(route{page: pagePlaylist, id: pl.ID})
	}}}
	if a.savable(&pl) {
		label := "收藏"
		if a.isSaved(&pl) {
			label = "取消收藏"
		}
		acts = append(acts, mobile.Action{Label: label, OnTap: func() { a.toggleSaved(pl) }})
	}
	if mine := a.editable(pl.ID); mine != nil {
		acts = append(acts,
			mobile.Action{Label: "重命名…", OnTap: func() { a.startRename(mine) }},
			mobile.Action{Label: "删除歌单", Destructive: true, OnTap: func() { a.confirmDelete(mine) }},
		)
	}
	return acts
}

// playlistSheetView shows the actions of the playlist the listener asked
// about, in the phone's sheet.
func (a *app) playlistSheetView() {
	s := &a.plSheet
	if s.open == nil {
		s.open = ui.NewSignal(false)
	}
	// The view is made once: whether the sheet shows, and whose actions it
	// lists, are followed as they change.
	ui.Dynamic(func() {
		if !a.phone || !s.open.Get() {
			return
		}
		a.sheetActions(s.open, s.pl.Name, false, a.playlistSheetActions(s.pl))
	})
}
