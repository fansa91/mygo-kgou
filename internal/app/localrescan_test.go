package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// copyFile puts a copy of src at dst, as a song copied into the library from
// elsewhere.
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The local page reads a folder again when what is in it changed, without the
// listener asking for a scan: a download lands there, or a song is copied in
// from a computer, and the page shows it.
func TestLocalStampNoticesAChange(t *testing.T) {
	dir := t.TempDir()
	localSongs(t, dir)
	first := localStamp(dir)
	if first == "" {
		t.Fatal("a folder of songs has no stamp")
	}
	if again := localStamp(dir); again != first {
		t.Errorf("the same folder stamped %q and then %q", first, again)
	}
	// A song added to the folder itself.
	copyFile(t, "../player/testdata/seek.mp3", filepath.Join(dir, "03 新歌.mp3"))
	second := localStamp(dir)
	if second == first {
		t.Error("a song added to the folder did not change its stamp")
	}
	// And a song added to a folder under it, whose own change the folder
	// above it shows.
	sub := filepath.Join(dir, "专辑")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	third := localStamp(dir)
	if third == second {
		t.Error("a folder added under the library did not change its stamp")
	}
	time.Sleep(10 * time.Millisecond)
	copyFile(t, "../player/testdata/seek.flac", filepath.Join(sub, "01 深处.flac"))
	if fourth := localStamp(dir); fourth == third {
		t.Error("a song added under a folder of the library did not change its stamp")
	}
}

// The page scans once for an unchanged folder, and again for one that changed.
func TestLocalPageReadsAChangedFolderAgain(t *testing.T) {
	dir := t.TempDir()
	localSongs(t, dir)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LocalDir = dir
	// As a scan of it left the page.
	a.localScanned = time.Now()
	a.localScannedDir = dir
	a.localStamp = localStamp(dir)

	a.loadLocal()
	if a.localLoading {
		t.Fatal("a folder that did not change was scanned again")
	}

	copyFile(t, "../player/testdata/seek.mp3", filepath.Join(dir, "09 后来.mp3"))
	a.loadLocal()
	if !a.localLoading {
		t.Error("a folder that changed was not scanned again")
	}
	a.stopLocalScan()
}

// A download that landed in the library's folder is read on the next visit,
// and at once when the library is the page showing.
func TestDownloadInvalidatesTheLocalLibrary(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageHome}
	a.localScanned = time.Now()
	a.localStamp = "before"
	a.invalidateLocal()
	if !a.localScanned.IsZero() || a.localStamp != "" {
		t.Error("the scan of the library outlived the download into it")
	}
}
