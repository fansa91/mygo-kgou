package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func newTestApp() *app {
	a := &app{
		playlists: map[int64]*netease.Playlist{}, loadingPl: map[int64]bool{}, plErr: map[int64]string{},
		artists: map[int64]*artistData{}, albums: map[int64]*albumData{}, users: map[int64]*userData{},
		podcasts: map[int64]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		selected: map[int64]*netease.Track{},
		lyricAt:  -1, queueAt: -1,
	}
	a.initSignals()
	a.art = newArtCache(func(func()) {})
	a.pl = player.New(func(func()) {})
	a.pl.Changed = func() {
		// The bar and the sidebar's card follow what plays, as they do in the
		// app: the views are built once, so nothing else would tell them.
		if a.shellSig != nil {
			a.touchShell()
		}
	}
	a.pl.SetVolume(0.5)
	return a
}

// settle frames until cond holds, for what something off the main thread —
// a fetch of an album, say — posts back to the window, or until a second has
// gone by without it.
func settle(tt *ui.Tester, cond func() bool) bool {
	deadline := time.Now().Add(time.Second)
	for {
		tt.Frame()
		if cond() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}
