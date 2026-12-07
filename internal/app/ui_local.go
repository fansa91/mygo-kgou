package app

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/localfolder"
	"netease-music-mygo/internal/netease"
)

// The local library: the songs in the listener's own folders — the ones the
// app downloaded, beside the ones it never did — played from their files,
// with the tags, the pictures and the words the files carry.

// What the local page lists: every song in a row, the artists they are by, or
// the albums they are on.
const (
	localTabSongs = iota
	localTabArtists
	localTabAlbums
)

// The cards of the page's artists and albums: how wide one may be, and the
// room between them.
const (
	localArtistWidth = 140
	localAlbumWidth  = 156
	localGap         = 20
)

// What a group of songs picked from the page's other views is: one artist's
// songs, or one album's.
const (
	localPickNone = iota
	localPickArtist
	localPickAlbum
)

// localTrack makes a song the app knows of one found in a folder: its file
// is where it plays from, and its picture, if it has one, loads from there.
func localTrack(t local.Track) netease.Track {
	tr := netease.Track{
		ID:       localID(t.Path),
		Name:     t.Name,
		Duration: t.Length.Milliseconds(),
		Path:     t.Path,
		Year:     t.Year,
		TrackNo:  t.TrackNo,
		DiscNo:   t.DiscNo,
		Format:   t.Format,
	}
	tr.Artists = []netease.Artist{{Name: t.Artist}}
	tr.Album = netease.Album{Name: t.Album}
	if t.Covered {
		tr.Album.PicURL = localCoverURL(t.Path)
	}
	return tr
}

// localID names a song of the local library by where its file is: negative,
// as the numbers KuGou gives are not, and the same from one run to the next,
// so that a session picks up where it was left.
func localID(path string) int64 {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(path)))
	return -int64(h.Sum64()&0x7fff_ffff_ffff_ffff) - 1
}

// localCoverURL names a song's picture for the covers' cache: the file it is
// in, which loads it when the cover shows.
func localCoverURL(path string) string { return "local:" + path }

// localCoverPath returns the file a cover names, when it names one of the
// local library's rather than a picture on the CDN.
func localCoverPath(url string) (string, bool) {
	path, ok := strings.CutPrefix(url, "local:")
	return path, ok
}

// localFormat returns the format of a song of the local library, as its row
// shows it, and "" for a song of KuGou's.
func localFormat(tr *netease.Track) string {
	if !tr.Local() {
		return ""
	}
	// What the file's own tags said, which tells ALAC from the AAC of the
	// same container.
	if tr.Format != "" {
		return tr.Format
	}
	switch strings.ToLower(filepath.Ext(tr.Path)) {
	case ".mp3":
		return local.FormatMP3
	case ".flac":
		return local.FormatFLAC
	case ".ogg", ".oga":
		return local.FormatOgg
	case ".opus":
		return local.FormatOpus
	case ".m4a", ".mp4", ".m4b":
		return local.FormatM4A
	case ".wav":
		return local.FormatWAV
	}
	return ""
}

// localDir is where the local library is: the folder chosen, or the one the
// downloads go to, which is where the app's own songs are. A phone whose
// folder the system took back has none until the listener picks it again.
func (a *app) localDir() string {
	if a.localLost {
		return ""
	}
	if dir := strings.TrimSpace(a.settings.LocalDir); dir != "" {
		return dir
	}
	return a.downloadDir()
}

// loadLocal shows the songs of the local library, scanning its folder the
// first time the page shows, once the folder has changed, and again when what
// is in the folder has: a download that landed in it, or a song copied in from
// a computer, is read without the listener asking for a scan.
func (a *app) loadLocal() {
	if a.localLoading {
		return
	}
	dir := a.localDir()
	if !a.localScanned.IsZero() && a.localScannedDir == dir {
		// Nothing named what the folder holds, as a phone's shared storage
		// names nothing: the scan stands until it is asked for again.
		if stamp := localStamp(dir); stamp == "" || stamp == a.localStamp {
			return
		}
	}
	a.scanLocal()
}

// scanLocal reads the folder of the local library again. A scan already
// under way is not started again.
func (a *app) scanLocal() {
	a.scanFolder(a.localDir(), false)
}

// scanFolder reads dir into the library, off the UI thread. picked says the
// listener has just chosen dir, which a scan under way does not stand in the
// way of: reading the folder of the library before it would have left the
// one just picked unread, the page empty, and nothing said of it.
func (a *app) scanFolder(dir string, picked bool) {
	if dir == "" {
		// A phone's folder is gone until the listener picks it again.
		a.localTracks, a.localSkipped, a.localErr = nil, 0, ""
		return
	}
	if a.localLoading {
		if !picked {
			return
		}
		// The scan under way is of another folder: it stops, and what it
		// has read so far is dropped.
		a.stopLocalScan()
	}
	a.localLoading, a.localErr = true, ""
	a.localProg.reset()
	a.localGen++
	gen := a.localGen
	ctx, cancel := context.WithCancel(context.Background())
	a.localScanStop = cancel
	go func() {
		tracks, skipped, unread, err := a.readLocal(ctx, dir)
		stopped := ctx.Err() != nil
		a.post(func() { a.scannedLocal(gen, dir, picked, tracks, skipped, unread, err, stopped) })
	}()
}

// scannedLocal is what a scan of dir, read off the UI thread, makes of the
// library: its songs, how many files it passed over, and what went wrong.
// picked says the listener chose dir just now, so a folder that yields
// nothing says so rather than leaving the page looking untouched. A scan
// that another has taken the place of changes nothing.
func (a *app) scannedLocal(gen int, dir string, picked bool, tracks []local.Track, skipped, unread int, err error, stopped bool) {
	if a.localGen != gen {
		return // another scan took over, as a folder picked does
	}
	a.localLoading, a.localScanStop = false, nil
	if stopped {
		a.toast = "已停止扫描"
		return
	}
	if err != nil {
		a.localErr = "无法读取这个文件夹，请重新选择"
		return
	}
	a.setLocal(tracks, skipped)
	a.localUnread = unread
	a.localScannedDir, a.localStamp = dir, localStamp(dir)
	if picked && len(tracks) == 0 {
		// Nothing read, and nothing wrong said: the folder holds no song the
		// app can play, or a provider gave it none it may read.
		if unread > 0 {
			a.toast = fmt.Sprintf("有 %d 个文件读不出来，换一个文件夹试试", unread)
		} else {
			a.toast = "这个文件夹里没有读到歌"
		}
	}
}

// invalidateLocal forgets the scan of the local library, which something
// outside the page may have changed: a download that landed in its folder, or
// a song added to it. The page reads the folder again when it shows, and at
// once when it is the page showing.
func (a *app) invalidateLocal() {
	a.localScanned, a.localStamp = time.Time{}, ""
	if a.route.page == pageLocal {
		a.scanLocal()
	}
}

// stopLocalScan stops the scan under way. What it had read is dropped: a
// library read halfway would list songs the listener did not ask to see.
func (a *app) stopLocalScan() {
	if a.localScanStop != nil {
		a.localScanStop()
	}
}

// localScanProgress says how far the scan has got, and asks the view to draw
// it now and then rather than for every file.
func (a *app) localScanProgress(done, total int) {
	a.localProg.seen(done, total)
	if a.localProg.due() {
		a.post(func() {})
	}
}

// readLocal reads the songs of a folder, off the UI thread. Android 11 and
// later hide shared folders from a Go directory walk: there the native plugin
// lists the document tree the listener picked, and Go reads the files it
// names where they are. The other platforms, and the app's own folder, are
// walked as always. It also answers how many files the platform found in a
// place it could not name, which a cloud provider's folder is, and how many
// it could not open where they are.
func (a *app) readLocal(ctx context.Context, dir string) (tracks []local.Track, skipped, unread int, err error) {
	if scansDocumentTree && a.settings.LocalPicked {
		// The list and the read of a document tree are the plugin's own
		// calls, which ctx does not stop: what the listener asked to stop is
		// dropped by its number instead, in scannedLocal.
		paths, unnamed, err := listLocalFolder(ctx)
		if err != nil {
			return nil, 0, 0, err
		}
		tracks, skipped, unreadable, err := local.ScanFilesFull(ctx, paths, a.localScanProgress)
		return tracks, skipped, unnamed + unreadable, err
	}
	tracks, skipped, unreadable, err := local.ScanDirFull(ctx, dir, a.localScanProgress)
	return tracks, skipped, unreadable, err
}

// localStamp is what a folder of songs looks like: how many things sit in it,
// how big they are, and the newest of their changes. A song downloaded into
// it, or a folder copied in from elsewhere, changes it — and so does a song
// put in one of its folders, whose own change the folder above it shows.
func localStamp(dir string) string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var newest, size int64
	for _, e := range ents {
		info, err := e.Info()
		if err != nil {
			continue
		}
		if mt := info.ModTime().UnixNano(); mt > newest {
			newest = mt
		}
		size += info.Size()
	}
	return fmt.Sprintf("%d:%d:%d", len(ents), newest, size)
}

// scanProgress is how far a scan has got: the files it has read of the files
// it found. The scan reads a few at a time, so the counts are kept apart from
// the view, which reads them as it draws, and are held by pointer so that a
// copy of the app shares the counts it was reading.
type scanProgress struct {
	done, total, told *atomic.Int64
}

func (p *scanProgress) reset() {
	if p.done == nil {
		p.done, p.total, p.told = new(atomic.Int64), new(atomic.Int64), new(atomic.Int64)
		return
	}
	p.done.Store(0)
	p.total.Store(0)
	p.told.Store(0)
}

func (p *scanProgress) seen(done, total int) {
	if p.done == nil {
		return
	}
	p.done.Store(int64(done))
	p.total.Store(int64(total))
}

func (p *scanProgress) get() (done, total int) {
	if p.done == nil {
		return 0, 0
	}
	return int(p.done.Load()), int(p.total.Load())
}

// due reports whether the view may be told how far the scan has got now: a
// few times a second rather than for every file.
func (p *scanProgress) due() bool {
	if p.told == nil {
		return false
	}
	now, last := time.Now().UnixNano(), p.told.Load()
	if now-last < int64(200*time.Millisecond) {
		return false
	}
	return p.told.CompareAndSwap(last, now)
}

// wireLocalSidecars gives the local library a way to read what sits beside a
// song on a phone, where the audio permission reaches the songs and nothing
// else: the words and the picture go through the folder the listener picked.
func (a *app) wireLocalSidecars() {
	if !scansDocumentTree || !folderInPlace() {
		return
	}
	local.SidecarStat = func(paths []string) map[string]bool {
		have, err := localfolder.Stat(context.Background(), paths)
		if err != nil {
			return nil
		}
		return have
	}
	local.SidecarRead = func(path string) ([]byte, error) {
		return localfolder.Read(context.Background(), path)
	}
}

// setLocal makes tracks the local library, as a scan of it found them.
func (a *app) setLocal(tracks []local.Track, skipped int) {
	a.localTracks = make([]netease.Track, 0, len(tracks))
	for _, t := range tracks {
		a.localTracks = append(a.localTracks, localTrack(t))
	}
	a.localSkipped, a.localScanned = skipped, time.Now()
	a.localArtistN, a.localAlbumN = localCounts(a.localTracks)
}

// localCounts returns how many artists and albums a library of songs holds.
func localCounts(tracks []netease.Track) (artists, albums int) {
	who, what := map[string]bool{}, map[string]bool{}
	for _, tr := range tracks {
		who[strings.ToLower(localArtistName(tr))] = true
		what[strings.ToLower(localAlbumName(tr))+"\x1f"+strings.ToLower(tr.ArtistNames())] = true
	}
	return len(who), len(what)
}

// localShown returns the songs the page lists: the library's, or those of
// them the filter keeps, and of a group picked, if one is.
func (a *app) localShown() []netease.Track {
	q := strings.ToLower(strings.TrimSpace(a.localFilter))
	kind, name, artist, picked := a.localPicked()
	if q == "" && !picked {
		return a.localTracks
	}
	out := make([]netease.Track, 0, 16)
	for _, tr := range a.localTracks {
		if picked && !localInGroup(tr, kind, name, artist) {
			continue
		}
		if q != "" && !localMatches(tr, q) {
			continue
		}
		out = append(out, tr)
	}
	return out
}

// localMatches reports whether a song answers a filter, as its name, its
// artist or its album name.
func localMatches(tr netease.Track, q string) bool {
	return strings.Contains(strings.ToLower(tr.Name), q) ||
		strings.Contains(strings.ToLower(tr.ArtistNames()), q) ||
		strings.Contains(strings.ToLower(tr.Album.Name), q)
}

// localPicked returns the group the page was sent to: an artist's songs, an
// album's, or none.
func (a *app) localPicked() (kind int, name, artist string, ok bool) {
	ref := a.localPickRef
	switch {
	case strings.HasPrefix(ref, "artist:"):
		return localPickArtist, strings.TrimPrefix(ref, "artist:"), "", true
	case strings.HasPrefix(ref, "album:"):
		album, who, _ := strings.Cut(strings.TrimPrefix(ref, "album:"), "\x1f")
		return localPickAlbum, album, who, true
	}
	return localPickNone, "", "", false
}

// localPick sends the page to a group of songs: an artist's, or an album's.
func (a *app) localPick(ref string) {
	a.localPickRef = ref
	a.localResetList = true
}

// localInGroup reports whether a song is of the group picked.
func localInGroup(tr netease.Track, kind int, name, artist string) bool {
	if kind == localPickAlbum {
		return strings.EqualFold(localAlbumName(tr), name) && strings.EqualFold(tr.ArtistNames(), artist)
	}
	return strings.EqualFold(localArtistName(tr), name)
}

// localArtistName is the artist a song is filed under, and localAlbumName the
// album it is on: the library's own names for the files that say nothing.
func localArtistName(tr netease.Track) string {
	if n := strings.TrimSpace(tr.ArtistNames()); n != "" {
		return n
	}
	return "未知歌手"
}

func localAlbumName(tr netease.Track) string {
	if n := strings.TrimSpace(tr.Album.Name); n != "" {
		return n
	}
	return "未知专辑"
}

// localGroup is a set of the library's songs: one artist's, or one album's.
type localGroup struct {
	name   string // the artist's, or the album's
	artist string // the artist of an album
	year   string
	cover  string // a local cover of one of its songs, "" for none
	count  int    // how many of the library's songs it holds
	lower  string // its name and artist, which it is grouped and sorted by
}

// localGroupList gathers the songs the page lists into the artists they are
// by, or the albums they are on, in the order a library keeps them: by name.
//
// A library of thousands is not gathered anew for each frame: the groups are
// kept until what they were gathered from changes, which the key says.
func (a *app) localGroupList(kind int) []localGroup {
	key := strings.Join([]string{
		strconv.Itoa(kind), strings.ToLower(a.localFilter), a.localPickRef,
		strconv.Itoa(len(a.localTracks)), strconv.FormatInt(a.localScanned.UnixNano(), 10),
	}, "\x1f")
	if key == a.localGroupKey {
		return a.localGroupCache
	}
	a.localGroupKey, a.localGroupCache = key, a.localGroupsOf(kind)
	return a.localGroupCache
}

// localGroupsOf works out the groups of the songs the page lists.
func (a *app) localGroupsOf(kind int) []localGroup {
	shown := a.localShown()
	out := make([]localGroup, 0, len(shown))
	index := make(map[string]int, len(shown))
	for _, tr := range shown {
		name, artist := localArtistName(tr), ""
		if kind == localTabAlbums {
			name, artist = localAlbumName(tr), tr.ArtistNames()
		}
		lower := strings.ToLower(name) + "\x1f" + strings.ToLower(artist)
		at, seen := index[lower]
		if !seen {
			at = len(out)
			index[lower] = at
			out = append(out, localGroup{name: name, artist: artist, year: tr.Year, lower: lower})
		}
		g := &out[at]
		g.count++
		if g.cover == "" {
			g.cover = tr.Album.PicURL
		}
		if g.year == "" {
			g.year = tr.Year
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].lower < out[j].lower })
	return out
}

// openLocalDialog picks the files or folder of the local library; tests
// replace it.
var openLocalDialog = mygo.Dialog.Open

// The folder a phone reads, which lives in the plugin's native code: tests
// replace them.
var (
	pickLocalFolder    = localfolder.Pick
	restoreLocalFolder = localfolder.Restore
	forgetLocalFolder  = localfolder.Forget
	listLocalFolder    = localfolder.List
	// scansDocumentTree says the folder is read through the system's document
	// tree rather than by walking its path, as on Android. Tests set it.
	scansDocumentTree = runtime.GOOS == "android"
	// folderInPlace reports whether a phone reads a folder where it is, its
	// subfolders and all, rather than copying the songs into the app.
	folderInPlace = localfolder.Available
)

// chooseLocalDir asks for the folder of the local library, and scans it. A
// phone reads a folder of its own storage where it is: the songs stay where
// the listener keeps them, and the folders under it come with them.
func (a *app) chooseLocalDir() {
	if a.phone {
		if folderInPlace() {
			a.pickLocalFolder()
			return
		}
		a.addLocalSongs()
		return
	}
	go func() {
		paths, err := openLocalDialog(mygo.OpenDialogOptions{
			Title:             "选择音乐文件夹",
			DefaultPath:       a.localDir(),
			ButtonLabel:       "选择",
			Directory:         true,
			CreateDirectories: false,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		dir := paths[0]
		a.post(func() { a.readLocalFolder(dir) })
	}()
}

// pickLocalFolder has the listener choose a folder of the phone, which the
// library then reads where it is: nothing is copied, and the folders under it
// are read too.
func (a *app) pickLocalFolder() {
	go func() {
		path, err := pickLocalFolder(context.Background())
		if err != nil {
			a.post(func() { a.toast = "无法读取这个文件夹，请换一个" })
			return
		}
		if path == "" {
			return // no folder picked
		}
		a.post(func() { a.readLocalFolder(path) })
	}()
}

// readLocalFolder makes path the folder of the local library, and reads it.
func (a *app) readLocalFolder(path string) {
	a.adoptLocalFolder(path)
	a.changed()
	a.scanFolder(path, true)
}

// adoptLocalFolder makes path the folder of the local library, and on a phone
// the folder the downloads go into: a phone has one folder the app may write
// into, which is the one the listener picked, so a download folder named
// before it has no place left.
func (a *app) adoptLocalFolder(path string) {
	a.settings.LocalDir = path
	a.settings.LocalPicked = a.phone
	if a.phone {
		a.settings.DownloadDir = ""
	}
	a.localLost = false
}

// chooseDownloadDir asks for the folder downloads go to. A phone writes them
// into the folder of the local library, which is the one place the system
// lets the app write into: changing where they go is picking that folder
// again, and the songs land among the ones the page already reads.
func (a *app) chooseDownloadDir() {
	if a.phone {
		if folderInPlace() {
			a.pickLocalFolder()
			return
		}
		a.toast = "手机上，下载的歌存进「本地音乐」的文件夹"
		return
	}
	go func() {
		paths, err := openLocalDialog(mygo.OpenDialogOptions{
			Title:             "选择下载文件夹",
			DefaultPath:       a.downloadDir(),
			ButtonLabel:       "选择",
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		dir := paths[0]
		a.post(func() {
			a.settings.DownloadDir = dir
			a.changed()
		})
	}()
}

// reopenLocalFolder takes back the permission to the folder a phone read in an
// earlier run, which the system keeps only for a while: without it the songs
// are there, but unreadable.
func (a *app) reopenLocalFolder() {
	if !a.phone || !folderInPlace() || !a.settings.LocalPicked {
		return
	}
	go func() {
		got, err := restoreLocalFolder(context.Background())
		if err != nil {
			return
		}
		a.post(func() { a.reopenedLocalFolder(got) })
	}()
}

// reopenedLocalFolder takes a phone's library from what the folder picked
// before is now.
func (a *app) reopenedLocalFolder(got localfolder.Restored) {
	next := localReopened(got)
	if next.forget {
		go forgetLocalFolder(context.Background())
	}
	switch {
	case next.path != "":
		a.settings.LocalDir = next.path
		a.localLost = false
		a.changed()
		a.scanLocal()
	case next.lost:
		// The folder is gone, or the system took the permission to it back:
		// the page says so, and offers picking it again.
		a.settings.LocalDir, a.settings.LocalPicked = "", false
		a.localLost = true
		a.changed()
	}
}

// localReopened is what a phone's library becomes of the folder the app took
// back: the path to read, whether the app drops what it kept of the folder,
// and whether the page has to ask for one.
type localReopen struct {
	path   string // the folder to read, "" for none
	forget bool   // the folder is gone: drop what the app kept of it
	lost   bool   // the page asks for a folder again
}

func localReopened(got localfolder.Restored) localReopen {
	switch {
	case got.Path != "":
		return localReopen{path: got.Path}
	case got.Saved:
		return localReopen{forget: true, lost: true}
	}
	return localReopen{}
}

// localMusicDir is where songs added on a phone are kept: the app's own
// folder, which outlives the copies the system's picker hands over.
func localMusicDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Music"), nil
}

// localMusicDirPath is localMusicDir; tests replace it.
var localMusicDirPath = localMusicDir

// addLocalSongs picks songs and copies them into the app's folder, which the
// local library then reads. It is the one place the app keeps a copy of a
// song: a folder chosen instead is read where it lies. A phone picks with the
// system's picker, which reaches the phone's storage; the desktop with its
// dialog, which has no backend on a phone and would answer nothing.
func (a *app) addLocalSongs() {
	go func() {
		paths, release, err := a.pickAudio("添加歌曲", "添加")
		defer release()
		if err != nil || len(paths) == 0 {
			return
		}
		dir, err := localMusicDirPath()
		if err != nil {
			a.post(func() { a.toast = "添加失败，请稍后再试" })
			return
		}
		n, err := copyLocalSongs(paths, dir)
		a.post(func() { a.localSongsAdded(dir, n, err) })
	}()
}

// localSongsAdded makes the folder the songs were copied into the local
// library's, and says how many came.
func (a *app) localSongsAdded(dir string, n int, err error) {
	if err != nil || n == 0 {
		a.toast = "添加失败，请稍后再试"
		return
	}
	a.settings.LocalDir = dir
	a.settings.LocalPicked = false // the app's own folder, which needs no permission
	a.localLost = false
	a.changed()
	a.scanLocal()
	a.toast = fmt.Sprintf("已添加 %d 首", n)
}

// copyLocalSongs copies the songs picked into dir, each under its own name.
// A song copied before is left as it is; two songs that share a name are
// kept apart by a number. Songs that cannot be copied are left out, and the
// rest still come.
func copyLocalSongs(paths []string, dir string) (int, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	n := 0
	for _, src := range paths {
		if copyLocalSongTo(src, dir) == nil {
			n++
		}
	}
	return n, nil
}

// copyLocalSongTo copies src into dir under its own name. A copy the same
// size is taken for the same song, so picking it again adds nothing; a name
// already taken by a song of another size gets a number.
func copyLocalSongTo(src, dir string) error {
	si, err := os.Stat(src)
	if err != nil {
		return err
	}
	name := filepath.Base(src)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i <= 99; i++ {
		file := name
		if i > 1 {
			file = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		dst := filepath.Join(dir, file)
		di, err := os.Stat(dst)
		if err != nil {
			return copyLocalSong(src, dst)
		}
		if os.SameFile(si, di) || di.Size() == si.Size() {
			return nil
		}
	}
	return fmt.Errorf("没有空余的文件名给 %s", name)
}

// copyLocalSong writes a copy of src at dst: through a file beside it, so a
// copy cut short leaves no half song in the library.
func copyLocalSong(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func (a *app) localPage() {
	if a.localResetList {
		// The view changed as the list built, so where it was scrolled is
		// forgotten now, before it lists other songs.
		a.localResetList = false
		a.trackList, a.pageScroll = ui.NewScrollState(), ui.NewScrollState()
	}
	if kind, name, artist, ok := a.localPicked(); ok {
		a.localGroupPage(kind, name, artist)
		return
	}
	switch a.localTab {
	case localTabArtists, localTabAlbums:
		a.localGroupsPage(a.localTab)
	default:
		songs := a.localShown()
		a.trackRows(songs, true, func() {
			a.localHeader()
			if len(songs) == 0 {
				a.localEmpty(len(a.localTracks) > 0)
			}
		})
	}
}

// localGroupPage lists the songs of the group the page was sent to.
func (a *app) localGroupPage(kind int, name, artist string) {
	songs := a.localShown()
	a.trackRows(songs, true, func() {
		a.localGroupHeader(kind, name, artist, songs)
		if len(songs) == 0 {
			a.empty("这里没有歌")
		}
	})
}

// localGroupHeader names the group, with what can be done with its songs and
// the way back to the library.
func (a *app) localGroupHeader(kind int, name, artist string, songs []netease.Track) {
	p := a.pal
	sub := "歌手"
	if kind == localPickAlbum {
		sub = "专辑"
		if artist != "" {
			sub += " · " + artist
		}
		for _, tr := range songs {
			if tr.Year != "" {
				sub += " · " + tr.Year
				break
			}
		}
	}
	sub += fmt.Sprintf(" · %d 首", len(songs))
	cover := ""
	for _, tr := range songs {
		if tr.Album.PicURL != "" {
			cover = tr.Album.PicURL
			break
		}
	}
	radius := float32(999)
	if kind == localPickAlbum {
		radius = 14
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		// A phone has no width for a 148-point sleeve beside 28-point type
		// and a row of buttons: the page's head is the same as an album's,
		// and the buttons follow under it.
		a.phoneDetailHead(cover, sub, name, "", "", kind != localPickAlbum)
		ui.Row().Style(s.Gap(10), s.Wrap(true), s.Margin(0, 0, 20, 0)).Children(func() {
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
				a.pl.PlayQueue(songs, firstPlayable(songs))
			})
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconBack, "返回", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.localPick("")
			})
		})
		return
	}
	ui.Row().Style(s.Gap(24), s.Align(s.End), s.Padding(0, 0, 24, 0)).Children(func() {
		// TODO(mygo 1.0): .Shadow(p.cardShade) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Shadow(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(148), s.Height(148)).Style(s.Radius(radius), s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 32, Spread: -10, Color: p.cardShade})).Children(func() {
			a.coverFill(cover, 400, radius)
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.accent))
			ui.Text(name).Style(s.FontSize(28), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			ui.Row().Style(s.Gap(10), s.Margin(4, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconPlay, "播放全部", p.accent, p.onAccent).OnClick(func() {
					a.pl.PlayQueue(songs, firstPlayable(songs))
				})
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconBack, "返回", p.hover.Over(p.bg), p.text).OnClick(func() {
					a.localPick("")
				})
			})
		})
	})
}

// localHeader names the page, the folder it reads and how many songs are in
// it, with what can be done with them all and a field to find one.
func (a *app) localHeader() {
	c := ui.Current()
	p := a.pal
	sub := "还没有扫描"
	switch {
	case a.localLoading:
		sub = "正在扫描…"
		if done, total := a.localProg.get(); total > 0 {
			// A library of thousands takes a while: say how far it has got,
			// so that the page is not one word that never changes.
			sub = fmt.Sprintf("正在扫描… %d/%d", done, total)
		}
	case len(a.localTracks) > 0:
		sub = fmt.Sprintf("%d 首", len(a.localTracks))
		if a.localArtistN > 0 {
			sub += fmt.Sprintf(" · %d 位歌手 · %d 张专辑", a.localArtistN, a.localAlbumN)
		}
		if a.localSkipped > 0 {
			sub += fmt.Sprintf(" · %d 首暂不支持", a.localSkipped)
		}
		if a.localUnread > 0 {
			// Files inside a folder the system will not name, as a cloud
			// provider's are: said rather than passed over in silence.
			sub += fmt.Sprintf(" · %d 首无法读取", a.localUnread)
		}
	}
	a.pageHeading("本地音乐", sub)
	pill := pillButton
	if a.phone {
		// Three full-size pills do not fit a phone's content width.
		pill = func(icon *ui.SVG, label string, bg, fg s.Color) ui.Element {
			return pillButtonSized(icon, label, bg, fg, true)
		}
	}
	pickLabel := "选择文件夹"
	addSongs := a.phone && folderInPlace()
	if a.phone && !addSongs {
		// A phone without the plugin can only be handed songs, which the app
		// copies into its own folder.
		pickLabel = "添加歌曲"
	}
	if a.localLost {
		pickLabel = "重新选择"
	}
	buttons := func() {
		if a.localLoading {
			// A scan of a large library takes minutes: it can be given up.
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(iconX, 18, p.text, "停止扫描").OnClick(func() {
				a.stopLocalScan()
			})
		}
		// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
		if pill(c.Key("local-dir"), iconFolder, pickLabel, p.hover.Over(p.bg), p.text).Clicked() {
			a.chooseLocalDir()
		}
		if addSongs {
			// Reading a folder where it is does not stop adding a song from
			// elsewhere, which the app keeps a copy of: an icon, as the row
			// has no room for another name.
			// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
			iconButton(iconPlus, 18, p.text, "添加歌曲").OnClick(func() {
				a.addLocalSongs()
			})
		}
		if len(a.localTracks) > 0 {
			if pill(c.Key("local-play"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
				songs := a.localShown()
				a.pl.PlayQueue(songs, firstPlayable(songs))
			}
			if a.phone {
				// TODO(mygo 1.0): iconButton no longer takes a context: give the key to the element it makes with .Key
				iconButton(iconReload, 18, p.text, "重新扫描").OnClick(func() {
					a.scanLocal()
				})
			} else if pill(c.Key("local-rescan"), iconReload, "重新扫描", p.hover.Over(p.bg), p.text).Clicked() {
				a.scanLocal()
			}
		}
	}
	path := func(align s.Alignment) {
		// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(a.localDir()).Style(s.FontSize(12), s.TextColor(p.faint), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.TextAlign(align))
	}
	// A phone's buttons fill its row: the folder's path would run off the
	// edge, and an empty library offers the same actions below, so the
	// header would only say it twice.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		if a.localLoading || len(a.localTracks) > 0 {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Margin(0, 0, 10, 0)).Children(buttons)
		}
	} else {
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Margin(0, 0, 10, 0)).Children(func() {
			buttons()
			ui.Box().Style(s.Grow(1))
			path(s.End)
		})
	}
	filter := func(w float32) {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.localFilter in a *ui.Signal and pass it
		in := ui.TextInput(&a.localFilter).
			Placeholder("筛选歌名、歌手或专辑").Key("local-filter").
			Style(s.FontSize(13))
		if w > 0 {
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			in.Style(s.Width(w))
		} else {
			// TODO(mygo 1.0): .FillWidth is an attribute now: put s.FillWidth(…) in the element's Style, given a signal or a function of the state
			in.FillWidth()
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.phone {
		// A 260px field beside the three tabs runs off a phone's screen.
		// Let the tabs have their row, and give the field one of its own.
		ui.Column().Style(s.Gap(10), s.Align(s.Stretch), s.Margin(0, 0, 8, 0)).Children(func() {
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			segmented(&a.localTab, func() { a.localResetList = true }, "歌曲", "歌手", "专辑")
			if len(a.localTracks) > 0 {
				filter(0)
			}
		})
	} else {
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Margin(0, 0, 8, 0)).Children(func() {
			// TODO(mygo 1.0): segmented no longer takes a context: give the key to the element it makes with .Key
			segmented(&a.localTab, func() { a.localResetList = true }, "歌曲", "歌手", "专辑")
			if len(a.localTracks) > 0 {
				ui.Box().Style(s.Grow(1))
				filter(260)
			}
		})
	}
}

// localGroupsPage lists the artists of the library, or the albums its songs
// are on, a row of cards at a time: a library of many builds only the rows
// the page shows, as its songs do.
func (a *app) localGroupsPage(kind int) {
	c := ui.Current()
	groups := a.localGroupList(kind)
	width := float32(localArtistWidth)
	if kind == localTabAlbums {
		width = localAlbumWidth
	}
	top, bottom := a.insets()
	cols := a.columns(width)
	rows := 0
	if len(groups) > 0 {
		rows = (len(groups) + cols - 1) / cols
	}
	a.underTop, a.underBottom = true, true
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	// TODO(mygo 1.0): .Padding(top + pageGap) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.List(&a.trackList, rows+1, func(i int) {
		if i == 0 {
			ui.Column().Children(func() {
				a.startMark()
				a.localHeader()
				if len(groups) == 0 {
					a.localEmpty(len(a.localTracks) > 0)
				}
			})
			return
		}
		if i == rows {
			defer a.endMark(c)
		}
		ui.Row().Style(s.Gap(localGap), s.Align(s.Start)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for k := 0; k < cols; k++ {
				at := (i-1)*cols + k
				if at >= len(groups) {
					// A row short of cards keeps the width of the others.
					ui.Box().Style(s.Grow(1))
					continue
				}
				g := groups[at]
				if kind == localTabAlbums {
					// TODO(mygo 1.0): localAlbumCard no longer takes a context: give the key to the element it makes with .Key
					a.localAlbumCard(g)
				} else {
					// TODO(mygo 1.0): localArtistCard no longer takes a context: give the key to the element it makes with .Key
					a.localArtistCard(g)
				}
			}
		})
	}).Key(a.route).
		Style(s.Grow(1), s.Padding(top+pageGap, a.listPad(), bottom+32, a.listPad())).ScrollbarInsets(s.Pad(top, 0, bottom, 0))
}

// localArtistCard is an artist's picture of one of their songs, round, over
// their name and how many of their songs the library holds.
func (a *app) localArtistCard(g localGroup) {
	p := a.pal
	ref := g
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Grow(1), s.Gap(10), s.Align(s.Stretch)).FocusRing(false).Label(g.name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box().Style(s.AspectRatio(1), s.Radius(999))
		if hovered {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.Children(func() { a.coverFill(g.cover, 400, 999) })
		ui.Text(g.name).Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.AlignSelf(s.Center))
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("%d 首", g.count).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.AlignSelf(s.Center), s.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		a.localPick("artist:" + ref.name)
	})
}

// localAlbumCard is an album's cover over its name, its artist and the year
// it came out.
func (a *app) localAlbumCard(g localGroup) {
	p := a.pal
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Grow(1), s.Gap(10), s.Align(s.Stretch)).FocusRing(false).Label(g.name)
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box().Style(s.AspectRatio(1), s.Radius(10))
		if hovered {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(…) in the element's Style, given a signal or a function of the state
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.Children(func() { a.coverFill(g.cover, 400, 10) })
		ui.Text(g.name).Style(s.FontSize(13), s.FontWeight(500), s.MaxLines(2), s.LineHeight(1.35))
		meta := g.artist
		if g.year != "" {
			if meta != "" {
				meta += " · "
			}
			meta += g.year
		}
		// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(meta).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.Margin(-6, 0, 0, 0))
	})
	card.OnClick(func() {
		a.localPick("album:" + g.name + "\x1f" + g.artist)
	})
}

// localEmpty says what the page is for before it has songs, or why the
// filter keeps them all.
func (a *app) localEmpty(filtered bool) {
	p := a.pal
	ui.Column().Style(s.Padding(0, 0, 60, 0), s.MinHeight(220), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.localLoading:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconReload).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text("正在扫描文件夹…").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(a.localDir()).Style(s.FontSize(12.5), s.TextColor(p.muted), s.SingleLine(true), s.MaxWidth(420))
		case a.localLost:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconFolder).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text("文件夹需要重新选择").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("系统收回了这个文件夹的访问权限").Style(s.FontSize(12.5), s.TextColor(p.muted))
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconFolder, "重新选择", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.chooseLocalDir()
			})
		case a.localErr != "":
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconFolder).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text(a.localErr).Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconReload, "重试", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.scanLocal()
			})
		case filtered:
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconSearch).Style(s.Width(32), s.Height(32)).Style(s.TextColor(p.faint))
			ui.Text("没有符合的歌").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): this handler changes a.localFilter, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
			pillButton(iconX, "清除筛选", p.hover.Over(p.bg), p.text).OnClick(func() {
				a.localFilter = ""
			})
		default:
			hint, pick := "把歌曲放进这个文件夹，或者选择一个装着音乐的文件夹", "选择文件夹"
			switch {
			case a.localLost:
				hint, pick = "系统收回了这个文件夹的访问权限，请重新选择一次", "重新选择"
			case a.phone && folderInPlace():
				hint = "选一个装着音乐的文件夹，子文件夹也会一起读进来"
			case a.phone:
				// A phone without the plugin can only be handed songs, which
				// the app copies into its own folder.
				hint, pick = "点「添加歌曲」，把手机里的歌加进来", "添加歌曲"
			}
			// TODO(mygo 1.0): .TextColor(p.faint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconNote).Style(s.Width(34), s.Height(34)).Style(s.TextColor(p.faint))
			ui.Text("这里还没有歌").Style(s.FontSize(14.5), s.FontWeight(600))
			// TODO(mygo 1.0): .TextColor(p.muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(hint).Style(s.FontSize(12.5), s.TextColor(p.muted), s.MaxWidth(330), s.TextAlign(s.Center))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
				pillButton(iconFolder, pick, p.hover.Over(p.bg), p.text).OnClick(func() {
					a.chooseLocalDir()
				})
				if a.phone && folderInPlace() {
					// TODO(mygo 1.0): pillButton no longer takes a context: give the key to the element it makes with .Key
					pillButton(iconPlus, "添加歌曲", p.hover.Over(p.bg), p.text).OnClick(func() {
						a.addLocalSongs()
					})
				}
			})
		}
	})
}
