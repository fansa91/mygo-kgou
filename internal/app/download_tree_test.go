package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/localfolder"
)

// androidTree makes the app read and write a folder through the document
// tree, as Android does, for the length of a test.
func androidTree(t *testing.T) {
	t.Helper()
	scansDocumentTree = true
	t.Cleanup(func() { scansDocumentTree = runtime.GOOS == "android" })
	folderInPlace = func() bool { return true }
	t.Cleanup(func() { folderInPlace = localfolder.Available })
}

// A phone downloads into the folder its library reads: the one the listener
// picked, which is the one place the system lets the app write into. A folder
// of its own would be one the songs could not be saved in at all.
func TestPhoneDownloadsIntoTheFolderItReads(t *testing.T) {
	androidTree(t)
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.settings.LocalDir = "/storage/emulated/0/Music"
	a.settings.LocalPicked = true

	if got := a.downloadDir(); got != a.settings.LocalDir {
		t.Errorf("downloads go to %q, not the folder the library reads %q", got, a.settings.LocalDir)
	}
	if !a.downloadThroughSystem() {
		t.Error("a phone would write into the folder by path, which shared storage does not allow")
	}

	// The system took the folder back: there is nowhere to write until the
	// listener picks one again, and the page says so rather than promising a
	// folder it cannot use.
	a.localLost = true
	if got := a.downloadDir(); got == a.settings.LocalDir {
		t.Errorf("downloads still go to the folder that was taken back: %q", got)
	}
	if a.downloadThroughSystem() {
		t.Error("a folder the system took back is still written into through the tree")
	}
}

// A phone that added its songs by copy keeps them in the app's own folder,
// which it writes by path: no permission is involved, and none is waited for.
func TestPhoneDownloadsByPathWithoutAFolderPicked(t *testing.T) {
	androidTree(t)
	a := phoneApp(t)
	a.settings = defaultSettings()

	if a.downloadThroughSystem() {
		t.Error("a folder the app owns is written into through the tree")
	}
	if got := a.downloadDir(); got == "" {
		t.Error("the phone has no folder to download into")
	}
}

// The desktop keeps its own download folder, wherever the library reads.
func TestDesktopKeepsItsDownloadFolder(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DownloadDir = "/home/me/Music"
	a.settings.LocalDir = "/home/me/records"

	if got := a.downloadDir(); got != "/home/me/Music" {
		t.Errorf("downloads go to %q, not the folder chosen %q", got, "/home/me/Music")
	}
	if a.downloadThroughSystem() {
		t.Error("a desktop writes its downloads through a document tree")
	}
}

// Picking a folder on a phone makes it both the library's and the downloads':
// the songs downloaded land among the ones already there, and the page reads
// them without the listener adding anything.
func TestPhoneReadingAFolderMakesItWhereDownloadsGo(t *testing.T) {
	androidTree(t)
	dir := t.TempDir()
	localSongs(t, dir)
	a := phoneApp(t)
	a.settings = defaultSettings()
	a.settings.DownloadDir = "/somewhere/else" // named by a build that kept one

	a.adoptLocalFolder(dir)

	if a.settings.LocalDir != dir {
		t.Errorf("the library reads %q, not the folder picked %q", a.settings.LocalDir, dir)
	}
	if !a.settings.LocalPicked {
		t.Error("the folder picked is not read through the tree it was picked with")
	}
	if a.settings.DownloadDir != "" {
		t.Errorf("a download folder of its own is still kept: %q", a.settings.DownloadDir)
	}
	if got := a.downloadDir(); got != dir {
		t.Errorf("downloads go to %q, not the folder picked %q", got, dir)
	}
	if !a.downloadThroughSystem() {
		t.Error("the songs would be written into the folder by path")
	}
}

// Changing where the downloads go on a phone is picking the folder again: the
// system's picker is the only way to a folder the app may write into.
func TestPhoneAsksForTheFolderToChangeWhereDownloadsGo(t *testing.T) {
	androidTree(t)
	asked := make(chan struct{}, 1)
	pickLocalFolder = func(context.Context) (string, error) {
		asked <- struct{}{}
		return "", nil
	}
	t.Cleanup(func() { pickLocalFolder = localfolder.Pick })
	openLocalDialog = func(mygo.OpenDialogOptions) ([]string, error) {
		t.Error("the phone opened the desktop's folder dialog")
		return nil, nil
	}
	t.Cleanup(func() { openLocalDialog = mygo.Dialog.Open })

	a := phoneApp(t)
	a.settings = defaultSettings()
	a.chooseDownloadDir()

	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("the phone did not offer a folder to download into")
	}
}

// The phone's settings say where the songs go, and changing it picks the
// folder the library reads: the one place a phone lets the app write into.
func TestPhoneSettingsChangeWhereDownloadsGo(t *testing.T) {
	androidTree(t)
	dir := t.TempDir()
	localSongs(t, dir)
	asked := make(chan struct{}, 1)
	pickLocalFolder = func(context.Context) (string, error) {
		asked <- struct{}{}
		return "", nil
	}
	t.Cleanup(func() { pickLocalFolder = localfolder.Pick })

	a := phoneApp(t)
	a.settings = defaultSettings()
	a.settings.LocalDir = dir
	a.settings.LocalPicked = true
	a.phoneSelectTab(3)
	a.open(route{page: pageSettings})
	tt := ui.NewTester(a.view, 390, 2400) // tall enough to build every group
	a.touch()
	tt.Frame()
	if !tt.HasText("下载位置") {
		t.Fatalf("the settings have no download folder: %v", tt.Texts())
	}
	if !tt.HasText("本地音乐") {
		t.Error("the settings do not say that downloads go into the local library's folder")
	}
	if err := tt.Click("更换"); err != nil {
		t.Fatalf("no button to change the download folder: %v", err)
	}
	select {
	case <-asked:
	case <-time.After(2 * time.Second):
		t.Fatal("changing the download folder did not offer a folder")
	}
}

// A song written through the folder's permission goes in whole, and the copy
// the app made beside it is left to the download that made it.
func TestSaveDownloadedThroughTheFolder(t *testing.T) {
	staged := filepath.Join(t.TempDir(), "song.mp3")
	if err := os.WriteFile(staged, []byte("a song"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotSrc, gotName string
	writeSong = func(_ context.Context, src, name string) (string, error) {
		gotSrc, gotName = src, name
		return filepath.Join("/storage/emulated/0/Music", name), nil
	}
	t.Cleanup(func() { writeSong = localfolder.WriteSong })

	d := &downloader{a: newTestApp()}
	opts := downloadOptions{through: true}
	name, err := d.saveDownloaded(staged, "", filepath.Join("周杰伦", "晴天.mp3"), opts)
	if err != nil {
		t.Fatal(err)
	}
	if gotSrc != staged || gotName != filepath.Join("周杰伦", "晴天.mp3") {
		t.Errorf("the folder was asked for %q as %q", gotSrc, gotName)
	}
	if want := filepath.Join("/storage/emulated/0/Music", "周杰伦", "晴天.mp3"); name != want {
		t.Errorf("the song landed at %q, not %q", name, want)
	}

	// A folder that will not take the song fails the download rather than
	// leaving the listener with a song that is nowhere.
	writeSong = func(context.Context, string, string) (string, error) {
		return "", errors.New("the folder would not take it")
	}
	if _, err := d.saveDownloaded(staged, "", "晴天.mp3", opts); err == nil {
		t.Error("a song the folder refused counts as saved")
	}
	writeSong = func(context.Context, string, string) (string, error) { return " ", nil }
	if _, err := d.saveDownloaded(staged, "", "晴天.mp3", opts); err == nil {
		t.Error("a folder that answered no path counts as saved")
	}
}

// A song written by path is moved into place as it always was: nothing of the
// tree is asked for.
func TestSaveDownloadedByPath(t *testing.T) {
	dir := t.TempDir()
	staged := filepath.Join(dir, ".mygo-download-1.mp3")
	if err := os.WriteFile(staged, []byte("a song"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "晴天.mp3")
	writeSong = func(context.Context, string, string) (string, error) {
		t.Error("a song written by path asked the folder for a write")
		return "", nil
	}
	t.Cleanup(func() { writeSong = localfolder.WriteSong })

	a := newTestApp()
	a.settings = defaultSettings()
	d := &downloader{a: a}
	name, err := d.saveDownloaded(staged, target, "晴天.mp3", downloadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if name != target {
		t.Errorf("the song landed at %q, not %q", name, target)
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the song was not moved into the folder: %v", err)
	}
}

// A song the app may not write into the folder by path is made beside the app
// first: the tree takes a file, not the bytes of one under way.
func TestTreeDownloadStagesBesideTheApp(t *testing.T) {
	cache := t.TempDir()
	appCacheDir = func() (string, error) { return cache, nil }
	t.Cleanup(func() {
		appCacheDir = func() (string, error) { return mygo.App.Path(mygo.PathCache) }
	})

	dir, err := downloadStagingDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir == "" || !strings.HasPrefix(dir, cache) {
		t.Errorf("the songs are staged at %q, which is not inside the app's cache %q", dir, cache)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Errorf("the staging folder was not made: %v", err)
	}
}
