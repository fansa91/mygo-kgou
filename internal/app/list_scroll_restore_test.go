package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// A list page keeps where it was scrolled when Now Playing covers it and is
// then closed. The view is built once, so the list is made anew when the page
// comes back: its row and offset must be kept in the app's trackList, which
// TrackScroll binds to the list, or the page starts again at the first row.
func TestListPageKeepsItsScrollThroughNowPlaying(t *testing.T) {
	for _, phone := range []bool{false, true} {
		t.Run(fmt.Sprintf("phone=%v", phone), func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.phone = phone
			a.pageStates = map[route]pageState{}
			a.searches = map[route]*searchData{}
			songs := make([]netease.Track, 200)
			for i := range songs {
				songs[i] = netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("曲目%d", i+1), Duration: 200000}
			}
			a.playlists[42] = &netease.Playlist{ID: 42, Name: "飙升榜", Tracks: songs}
			a.pl.Cue([]netease.Track{{ID: 9999, Name: "一张相片"}})
			a.open(route{page: pagePlaylist, id: 42})
			a.touch()

			w, h := float32(1200), float32(800)
			if phone {
				w, h = 390, 844
			}
			tt := ui.NewTester(a.view, w, h)
			if phone {
				tt.SetInsets(44, 0, 34, 0)
			}
			tt.Frame()

			// firstRow is the first row on screen. A virtual list may
			// still hold rows that have scrolled out above the view;
			// those are not what a reader sees.
			firstRow := func() string {
				for _, text := range tt.Texts() {
					if !strings.HasPrefix(text, "曲目") {
						continue
					}
					r, ok := tt.Find(text)
					if !ok || r.Y+r.H <= 0 || r.Y >= h {
						continue
					}
					return text
				}
				return ""
			}

			// Scroll the list well down, far past the first rows.
			if phone {
				for range 3 {
					tt.FingerDown(ui.Point{X: 195, Y: 600})
					for j := 1; j <= 12; j++ {
						tt.FingerMove(ui.Point{X: 195, Y: 600 - float32(j)*40})
						tt.Advance(16 * time.Millisecond)
						if tt.FrameRequested() {
							tt.Frame()
						}
					}
					tt.FingerUp(ui.Point{X: 195, Y: 120})
					advanceFrames(tt, 500*time.Millisecond)
					tt.Frame()
				}
			} else {
				tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 2400)
				tt.Frame()
			}
			scrolled := tt.Stats()
			_ = scrolled
			before := firstRow()
			if before == "曲目1" || before == "" {
				t.Fatalf("list did not scroll: first row %q", before)
			}

			// Cover the page with Now Playing, then close it.
			a.setNowPlaying(true)
			advanceFrames(tt, 700*time.Millisecond)
			tt.Frame()
			a.setNowPlaying(false)
			advanceFrames(tt, 700*time.Millisecond)
			tt.Frame()

			if after := firstRow(); after != before {
				t.Errorf("list lost its place through Now Playing: was %q, now %q", before, after)
			}
		})
	}
}
