// Package local reads the music in the listener's own folders: what each
// file says it is, how long it plays, the picture it holds and the words
// that sit beside it. It is where the app plays a song from when the song
// is a file rather than a stream.
package local

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The formats the app plays from a file, as a page shows them.
const (
	FormatMP3  = "MP3"
	FormatFLAC = "FLAC"
	FormatOgg  = "OGG"
	FormatWAV  = "WAV"
	FormatM4A  = "M4A"
	FormatALAC = "ALAC"
	FormatOpus = "OPUS"
)

// ErrFormat reports a file of a format the app does not read.
var ErrFormat = errors.New("local: a file of a format the app does not play")

// ErrUnreadable reports a file the app could not open where it is: a
// permission the system took back, a file that has moved, or one the
// platform will not let Go open by path, as a phone's shared storage keeps
// everything but the songs from it. It is told apart from ErrFormat, which
// is a file the app can read and does not play, so that a page can say
// which of the two it met.
var ErrUnreadable = errors.New("local: the file could not be opened")

// SidecarStat names which of paths the platform can read beside a song, for
// a platform whose shared storage stops Go opening anything but the songs
// themselves, as Android's does. The app sets it on a phone; it is nil
// elsewhere, where os.Stat sees every file.
var SidecarStat func(paths []string) map[string]bool

// SidecarRead reads a file beside a song that Go cannot open by path. The
// app sets it on a phone, as it sets SidecarStat; a tree it has no
// permission to reads back as an error.
var SidecarRead func(path string) ([]byte, error)

// maxScanDepth bounds how deep a scan goes: a folder that links to a folder
// above it is stopped by the folders already walked, but a tree of links
// deeper than any library is not worth the walk.
const maxScanDepth = 48

// A Track is a song found in a folder of the listener's.
type Track struct {
	// Path is where the song's file is.
	Path string
	// Name is the song's title, or its file's name when it is tagged with
	// none, as the files of a library that was never tagged are.
	Name        string
	Artist      string
	Album       string
	AlbumArtist string
	// Year is when the song came out, "2006" or "2006-11-23" as the file
	// says it; TrackNo its number on the album, DiscNo the disc it is on.
	Year            string
	TrackNo, DiscNo int
	// Length is how long it plays, as its file says.
	Length time.Duration
	// Format is the file's format: FormatMP3, FormatFLAC, FormatOgg,
	// FormatWAV, FormatM4A, FormatALAC or FormatOpus.
	Format string
	// Cover is the album's picture, when the file holds one. Scan leaves
	// it out: a library of thousands would keep a hundred pictures each.
	Cover []byte
	// Covered says the song has a picture to show, in its file or beside
	// it.
	Covered bool
	// Lyrics is the song's words as its file keeps them, if it does.
	Lyrics string
}

// Read reads the song at path. It fails with ErrFormat for a file of a
// format the app does not play, and with ErrUnreadable for one it cannot
// open where it is.
func Read(path string) (Track, error) {
	f, err := os.Open(path)
	if err != nil {
		return Track{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Track{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	var m meta
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		m, err = readMP3(f, st.Size())
	case ".flac":
		m, err = readFLAC(f, st.Size())
	case ".ogg", ".oga", ".opus":
		m, err = readOgg(f, st.Size())
	case ".m4a", ".mp4", ".m4b":
		m, err = readM4A(f, st.Size())
	case ".wav":
		m, err = readWAV(f, st.Size())
	default:
		return Track{}, ErrFormat
	}
	if err != nil {
		return Track{}, err
	}
	t := Track{
		Path:        path,
		Name:        strings.TrimSpace(m.title),
		Artist:      strings.TrimSpace(m.artist),
		Album:       strings.TrimSpace(m.album),
		AlbumArtist: strings.TrimSpace(m.albumArtist),
		Year:        yearOf(m.year),
		Length:      m.length,
		Format:      m.format,
		Cover:       m.cover,
		Covered:     len(m.cover) > 0,
		Lyrics:      m.lyrics,
	}
	t.TrackNo = number(m.track)
	t.DiscNo = number(m.disc)
	if t.Name == "" {
		t.Name, t.Artist = nameOfFile(path, t.Artist)
	}
	if t.Artist == "" && t.AlbumArtist != "" {
		t.Artist = t.AlbumArtist
	}
	return t, nil
}

// Scan reads every song in dir and the folders under it, in the order a
// library lists them: by artist, then album, then the album's order. It
// skips the folders and the files that start with a dot, and counts the
// songs it cannot play, which are returned as skipped; a folder it cannot
// read is passed over rather than failing the scan. A folder that is a link
// is followed, so that a library kept on another disk is read too, and one
// linked to twice is read once.
func Scan(dir string) (tracks []Track, skipped int, err error) {
	return ScanDir(context.Background(), dir, nil)
}

// ScanDir is Scan with a way out: progress is told how many of how many files
// have been read as the scan goes, and the scan gives up when ctx is done,
// returning what it had read and ctx's error.
func ScanDir(ctx context.Context, dir string, progress func(done, total int)) (tracks []Track, skipped int, err error) {
	tracks, skipped, _, err = ScanDirFull(ctx, dir, progress)
	return tracks, skipped, err
}

// ScanDirFull is ScanDir that also answers how many of the files it found it
// could not open where they are: a permission the system took back, or a
// platform that will not let Go open them by path. A page tells the two
// apart, as "this format is not supported" and "this file cannot be read"
// ask for different things of the listener.
func ScanDirFull(ctx context.Context, dir string, progress func(done, total int)) (tracks []Track, skipped, unreadable int, err error) {
	st, err := os.Stat(dir)
	if err != nil {
		return nil, 0, 0, err
	}
	if !st.IsDir() {
		return nil, 0, 0, fmt.Errorf("local: %s is not a folder", dir)
	}
	paths, skipped, err := songPaths(ctx, dir)
	if err != nil {
		return nil, skipped, 0, err
	}
	tracks, failed, unreadable, err := scanPaths(ctx, paths, progress)
	return tracks, skipped + failed, unreadable, err
}

// songPaths names the songs of dir and of the folders under it, in no order
// yet: the scan sorts them. A folder it cannot read is passed over, as a
// library with a folder the listener may not look into is read anyway.
func songPaths(ctx context.Context, dir string) (paths []string, skipped int, err error) {
	seen := map[string]bool{}
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > maxScanDepth {
			return nil
		}
		// The folder's real place, so that a link back to a folder above it
		// — and a library linked to from two places — is walked once.
		key := realPath(dir)
		if seen[key] {
			return nil
		}
		seen[key] = true
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		for _, e := range ents {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			path := filepath.Join(dir, name)
			if isFolder(path, e) {
				if err := walk(path, depth+1); err != nil {
					return err
				}
				continue
			}
			if playable(name) {
				paths = append(paths, path)
				continue
			}
			if audioName(name) {
				skipped++
			}
		}
		return nil
	}
	err = walk(dir, 0)
	return paths, skipped, err
}

// isFolder reports whether an entry is a folder, following a link that
// points at one.
func isFolder(path string, e fs.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&fs.ModeSymlink == 0 {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// realPath is where a folder really is, so that two links to one folder count
// as the one folder.
func realPath(dir string) string {
	if p, err := filepath.EvalSymlinks(dir); err == nil {
		return p
	}
	if p, err := filepath.Abs(dir); err == nil {
		return p
	}
	return dir
}

// ScanFiles reads the songs in paths, for a caller that cannot list a folder
// itself: on Android the app gets the files of a folder it was given through
// the system's document tree, which a Go directory walk cannot see. The files
// are still read where they are — nothing is copied.
func ScanFiles(paths []string) (tracks []Track, skipped int, err error) {
	tracks, skipped, _, err = ScanFilesFull(context.Background(), paths, nil)
	return tracks, skipped, err
}

// ScanFilesFull is ScanFiles with a way out and a say of how far it has got,
// as ScanDir is for a folder: the scan gives up when ctx is done, and it
// answers how many of the files it could not open where they are.
func ScanFilesFull(ctx context.Context, paths []string, progress func(done, total int)) (tracks []Track, skipped, unreadable int, err error) {
	files := make([]string, 0, len(paths))
	for _, path := range paths {
		name := filepath.Base(path)
		if strings.HasPrefix(name, ".") {
			continue
		}
		if playable(name) {
			files = append(files, path)
		} else if audioName(name) {
			skipped++
		}
	}
	tracks, failed, unreadable, err := scanPaths(ctx, files, progress)
	return tracks, skipped + failed, unreadable, err
}

// scanPaths reads the tags of a list of songs and puts them in the library's
// order. Pictures beside the songs are looked for by name, which is all a
// desktop needs; the folders that answer nothing are asked of the platform
// once for all of them, as Android's shared storage stops Go reading a
// picture beside a song. It answers how many of the files it could not open,
// which a page says rather than counting them as formats it does not play.
func scanPaths(ctx context.Context, paths []string, progress func(done, total int)) (tracks []Track, skipped, unreadable int, err error) {
	tracks, skipped, unreadable = readAll(ctx, paths, progress)
	if err := ctx.Err(); err != nil {
		return nil, skipped, unreadable, err
	}
	covers := make(map[string]bool, len(paths))
	var unknown []string
	for i := range tracks {
		if tracks[i].Covered {
			continue
		}
		dir := filepath.Dir(tracks[i].Path)
		if _, seen := covers[dir]; seen {
			continue
		}
		if folderCoverName(dir) != "" {
			covers[dir] = true
			continue
		}
		covers[dir] = false
		for _, name := range coverNames {
			unknown = append(unknown, filepath.Join(dir, name))
		}
	}
	if len(unknown) > 0 && SidecarStat != nil {
		have := SidecarStat(unknown)
		for _, path := range unknown {
			if have[path] {
				covers[filepath.Dir(path)] = true
			}
		}
	}
	for i := range tracks {
		if !tracks[i].Covered {
			tracks[i].Covered = covers[filepath.Dir(tracks[i].Path)]
		}
	}
	sortLib(tracks)
	return tracks, skipped, unreadable, nil
}

// readAll reads the tags of every path, a few at a time, and returns the
// songs it read, how many it could not play and how many it could not open
// where they are. It stops early when ctx is done.
func readAll(ctx context.Context, paths []string, progress func(done, total int)) ([]Track, int, int) {
	if len(paths) == 0 {
		return nil, 0, 0
	}
	out := make([]Track, len(paths))
	bad := make([]bool, len(paths))
	unread := make([]bool, len(paths))
	total := len(paths)
	var next, done atomic.Int64
	var wg sync.WaitGroup
	workers := min(runtime.NumCPU(), 6)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				i := int(next.Add(1) - 1)
				if i >= len(paths) {
					return
				}
				t, err := Read(paths[i])
				if err != nil {
					if errors.Is(err, ErrUnreadable) {
						unread[i] = true
					} else {
						bad[i] = true
					}
				} else {
					// The picture stays out of the library: it loads again
					// when the row or the song shows it.
					t.Cover = nil
					out[i] = t
				}
				if progress != nil {
					progress(int(done.Add(1)), total)
				}
			}
		}()
	}
	wg.Wait()
	tracks := make([]Track, 0, len(paths))
	failed, unreadable := 0, 0
	for i, t := range out {
		if unread[i] {
			unreadable++
			continue
		}
		if bad[i] {
			failed++
			continue
		}
		if t.Path == "" {
			// A file the walk had not reached when the scan was given up.
			continue
		}
		tracks = append(tracks, t)
	}
	return tracks, failed, unreadable
}

// sortLib puts the songs in a library's order: by artist, then album,
// then the album's own order, then title.
func sortLib(tracks []Track) {
	sort.SliceStable(tracks, func(i, j int) bool {
		a, b := &tracks[i], &tracks[j]
		if c := strings.Compare(fold(a.Artist), fold(b.Artist)); c != 0 {
			return c < 0
		}
		if c := strings.Compare(fold(a.Album), fold(b.Album)); c != 0 {
			return c < 0
		}
		if a.DiscNo != b.DiscNo {
			return a.DiscNo < b.DiscNo
		}
		if a.TrackNo != b.TrackNo {
			return a.TrackNo < b.TrackNo
		}
		return strings.Compare(fold(a.Name), fold(b.Name)) < 0
	})
}

func fold(s string) string { return strings.ToLower(s) }

// Cover returns the song's picture: the one in its file, or else the one
// beside it.
func Cover(path string) ([]byte, error) {
	t, err := Read(path)
	if err == nil && len(t.Cover) > 0 {
		return t.Cover, nil
	}
	if b := folderCover(filepath.Dir(path)); b != nil {
		return b, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, errors.New("local: the song has no picture")
}

// Lyrics returns the song's words: as its file keeps them, or else from
// the .lrc file beside it, which a library of lyrics downloads has.
func Lyrics(path string) string {
	if t, err := Read(path); err == nil && strings.TrimSpace(t.Lyrics) != "" {
		return t.Lyrics
	}
	b, err := readSidecar(strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc")
	if err != nil {
		return ""
	}
	return decodeFile(b)
}

// readSidecar reads a file beside a song: by path where the platform lets Go
// open it, and through the platform where it does not, as a phone's shared
// storage stops Go reading anything but the songs themselves.
func readSidecar(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil {
		return b, nil
	}
	if SidecarRead != nil {
		if b, serr := SidecarRead(path); serr == nil && len(b) > 0 {
			return b, nil
		}
	}
	return nil, err
}

// coverNames are the names a folder's picture goes by.
var coverNames = []string{"cover.jpg", "folder.jpg", "front.jpg", "cover.png", "folder.png", "albumartsmall.jpg"}

// folderCover returns the picture stored beside the songs of dir, or nil.
func folderCover(dir string) []byte {
	for _, name := range coverNames {
		b, err := readSidecar(filepath.Join(dir, name))
		if err == nil && len(b) > 0 {
			return b
		}
	}
	return nil
}

// folderCoverName is the name of the picture stored beside the songs of dir,
// as Go itself sees it, or "" when it sees none: a scan asks only for what it
// can see, leaving the rest to the platform in one ask.
func folderCoverName(dir string) string {
	for _, name := range coverNames {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
			return name
		}
	}
	return ""
}

// playable reports whether the file of this name is one the app plays.
func playable(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3", ".flac", ".ogg", ".oga", ".wav", ".opus", ".m4a", ".mp4", ".m4b":
		return true
	}
	return false
}

// audioName reports whether the file of this name is a song, of a format
// the app plays or of one it does not, as a skip counts.
func audioName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3", ".flac", ".ogg", ".oga", ".wav", ".m4a", ".mp4", ".m4b", ".aac", ".wma", ".ape", ".opus", ".aiff", ".dsf":
		return true
	}
	return false
}

// nameOfFile returns the song's name and artist as its file's name has
// them, for a file that is tagged with neither: "01 - 歌手 - 歌名" and
// "歌名" are what a library of them holds.
func nameOfFile(path, artist string) (name, who string) {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	base = stripNumber(base)
	if artist == "" {
		if a, n, ok := strings.Cut(base, " - "); ok && strings.TrimSpace(a) != "" && strings.TrimSpace(n) != "" {
			return strings.TrimSpace(n), strings.TrimSpace(a)
		}
	}
	return strings.TrimSpace(base), artist
}

// stripNumber takes a leading track number off a file's name, as a ripper
// writes it: "01 - ", "02. " and "03_".
func stripNumber(base string) string {
	i := 0
	for i < len(base) && base[i] >= '0' && base[i] <= '9' {
		i++
	}
	if i == 0 || i == len(base) {
		return base
	}
	j := i
	for j < len(base) {
		switch base[j] {
		case '.', '-', '_', ' ':
			j++
		default:
			if j > i && j < len(base) {
				return strings.TrimSpace(base[j:])
			}
			return base
		}
	}
	return base
}

// number reads the first number of s, as "3" and "3/12" both are, and 0
// for none.
func number(s string) int {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// yearOf returns the year of s as a page shows it: "2006" for "2006" and
// for "2006-11-23", and "" for anything else, as a tag that holds a
// timestamp, or a date written the other way round, is no year.
func yearOf(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 4 {
		return ""
	}
	for _, c := range s[:4] {
		if c < '0' || c > '9' {
			return ""
		}
	}
	n, err := strconv.Atoi(s[:4])
	if err != nil || n < 1900 || n > 2100 {
		return ""
	}
	return s[:4]
}
