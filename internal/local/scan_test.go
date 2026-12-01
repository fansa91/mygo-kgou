package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
)

// A library kept on another disk is reached through a link, and a link that
// points at a folder above it must not send the scan round for ever.
func TestScanFollowsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link on Windows needs a privilege the test does not ask for")
	}
	root := t.TempDir()
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, "../player/testdata/seek.mp3", filepath.Join(other, "deep", "linked.mp3"))
	copyFile(t, "../player/testdata/seek.flac", filepath.Join(root, "plain.flac"))
	// A link to a folder of another disk, holding songs the walk cannot
	// otherwise see.
	if err := os.Symlink(other, filepath.Join(root, "another")); err != nil {
		t.Fatal(err)
	}
	tracks, _, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 2 {
		t.Fatalf("scan read %d songs, want the one through the link too: %v", len(tracks), tracks)
	}
	// A link back to the folder above it: walked once, not for ever.
	if err := os.Symlink(root, filepath.Join(other, "deep", "back")); err != nil {
		t.Fatal(err)
	}
	tracks, _, err = Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 2 {
		t.Errorf("a link back read %d songs, want 2", len(tracks))
	}
}

// The scan counts the songs it has read, and stops when it is told to.
func TestScanReportsAndStops(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.mp3", "b.mp3", "c.mp3", "d.mp3"} {
		copyFile(t, "../player/testdata/seek.mp3", filepath.Join(dir, name))
	}
	// The songs are read a few at a time, so the reports come from more than
	// one goroutine: the counts are kept as a whole.
	var calls, last, total atomic.Int64
	if _, _, err := ScanDir(context.Background(), dir, func(done, all int) {
		calls.Add(1)
		total.Store(int64(all))
		raiseMax(&last, int64(done))
	}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 4 || total.Load() != 4 || last.Load() != 4 {
		t.Errorf("progress ended at %d of %d, in %d calls, want 4 of 4 in 4",
			last.Load(), total.Load(), calls.Load())
	}

	// Given up before it starts, it reads nothing and says why.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	tracks, _, err := ScanDir(ctx, dir, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("scan of a cancelled context = %v, want context.Canceled", err)
	}
	if len(tracks) != 0 {
		t.Errorf("a cancelled scan kept %d songs", len(tracks))
	}
}

// raiseMax leaves n in p when it is larger than what p holds.
func raiseMax(p *atomic.Int64, n int64) {
	for {
		old := p.Load()
		if n <= old || p.CompareAndSwap(old, n) {
			return
		}
	}
}

// A platform that stops Go reading the files beside the songs is asked for
// them: once for the folders of a scan, and again for the words of one song.
func TestScanAsksThePlatformForSidecars(t *testing.T) {
	dir := t.TempDir()
	copyFile(t, "../player/testdata/seek.mp3", filepath.Join(dir, "song.mp3"))
	pic := coverPNG(t)

	// Go sees none of these: the platform answers for the picture only.
	var asked [][]string
	SidecarStat = func(paths []string) map[string]bool {
		asked = append(asked, paths)
		want := filepath.Join(dir, "folder.jpg")
		have := map[string]bool{}
		for _, p := range paths {
			if p == want {
				have[p] = true
			}
		}
		return have
	}
	SidecarRead = func(path string) ([]byte, error) {
		switch path {
		case filepath.Join(dir, "folder.jpg"):
			return pic, nil
		case filepath.Join(dir, "song.lrc"):
			return []byte("[00:00.00]海阔天空\n"), nil
		}
		return nil, os.ErrPermission
	}
	defer func() { SidecarStat, SidecarRead = nil, nil }()

	tracks, _, err := Scan(dir)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("scan = %d (%v)", len(tracks), err)
	}
	if !tracks[0].Covered {
		t.Error("a picture the platform can read left the song uncovered")
	}
	if len(asked) != 1 {
		t.Errorf("the platform was asked %d times for pictures, want once for the scan", len(asked))
	}
	got, err := Cover(filepath.Join(dir, "song.mp3"))
	if err != nil || len(got) != len(pic) {
		t.Errorf("cover through the platform = %d bytes, %v", len(got), err)
	}
	if lrc := Lyrics(filepath.Join(dir, "song.mp3")); lrc == "" {
		t.Error("the words the platform can read were not read")
	}
}

// Two links to one folder, or a link to a folder already walked, do not read
// the same songs twice.
func TestScanReadsAFolderOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link on Windows needs a privilege the test does not ask for")
	}
	dir := t.TempDir()
	album := filepath.Join(dir, "album")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	copyFile(t, "../player/testdata/seek.mp3", filepath.Join(album, "a.mp3"))
	for _, name := range []string{"again", "twice"} {
		if err := os.Symlink(album, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	tracks, _, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 {
		t.Fatalf("read %d songs from one folder reached three ways: %v", len(tracks), tracks)
	}
}
