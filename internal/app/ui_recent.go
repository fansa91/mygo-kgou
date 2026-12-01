package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

// The songs the listener has played are kept in recent.json in the user data
// directory, the last played first. KuGou does not hand this client the plays
// of an account, so the app keeps its own — and they are a playlist of its
// own, named by recentID, so that the page that shows a playlist shows them:
// playing them all, choosing some to download, and adding them to a list of
// the listener's all come with it.

// recentID names the playlist of the songs played last. It is negative, as
// the numbers KuGou gives are not, and the same from one run to the next.
const recentID = -1

// recentMax is how many songs are kept: enough to find one heard a while ago,
// and not so many that the file is worth reading at every start.
const recentMax = 100

// recentPath is where the songs played last are kept; tests replace it.
var recentPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "recent.json"), nil
}

// loadRecent reads the songs played last, the last played first.
func loadRecent() []netease.Track {
	path, err := recentPath()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var songs []netease.Track
	if json.Unmarshal(b, &songs) != nil {
		return nil
	}
	if len(songs) > recentMax {
		songs = songs[:recentMax]
	}
	return songs
}

// writeRecent keeps the songs played last, all of them: a hundred songs are
// small, and the file is written whole rather than appended to.
func writeRecent(songs []netease.Track) {
	path, err := recentPath()
	if err != nil {
		return
	}
	b, err := json.Marshal(songs)
	if err != nil {
		return
	}
	if os.WriteFile(path+".part", b, 0o600) == nil {
		_ = os.Rename(path+".part", path)
	}
}

// notePlay keeps the song that plays in the songs played last, once it is
// another than the one before: the player reports where playback is again and
// again, and one song heard is one entry.
func (a *app) notePlay() {
	tr := a.pl.Current()
	if tr == nil || tr.ID == a.recentAt {
		return
	}
	a.recentAt = tr.ID
	a.addRecent(*tr)
}

// addRecent puts a song first among the songs played last, taking it from
// where it was: a song heard twice is one entry, at the place it was heard
// last.
func (a *app) addRecent(tr netease.Track) {
	songs := make([]netease.Track, 0, len(a.recent)+1)
	songs = append(songs, tr)
	for _, old := range a.recent {
		if old.ID == tr.ID {
			continue
		}
		songs = append(songs, old)
	}
	if len(songs) > recentMax {
		songs = songs[:recentMax]
	}
	a.recent = songs
	// A page of them built before holds the songs from before.
	if a.route.page == pagePlaylist && a.route.id == recentID {
		a.loadPlaylist(recentID, false)
	}
	a.saveRecentSoon()
}

// saveRecentSoon keeps the songs played last a moment after one was added,
// rather than for every one: a listener going through songs writes once.
func (a *app) saveRecentSoon() {
	if a.recentDue {
		return
	}
	a.recentDue = true
	recentAfter(3*time.Second, func() {
		a.recentDue = false
		writeRecent(a.recent)
	})
}

// recentAfter runs fn on the main thread after d, as sessionAfter does; tests
// replace it.
var recentAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// recentPlaylist makes the songs played last a playlist the page shows. It is
// the app's own, so it is made here rather than asked for.
func (a *app) recentPlaylist(thenPlay bool) {
	pl := &netease.Playlist{ID: recentID, Name: "最近播放", Tracks: a.recent}
	pl.TrackCount = len(pl.Tracks)
	a.playlists[recentID] = pl
	if thenPlay {
		a.pl.PlayQueue(pl.Tracks, firstPlayable(pl.Tracks))
	}
}
