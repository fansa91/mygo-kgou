// Package localfolder reads a folder of music on a phone where it is: the
// system hands the app a folder, and the app keeps the system's permission
// to it for the next run, so the songs play from the folder itself instead of
// being copied into the app.
//
// The folder comes from the plugin's native code, listed beside this package
// in mygo-plugin.json: Swift on iOS, which keeps the permission in a
// bookmark, and Kotlin on Android, which keeps the path and reads it with the
// audio permission. A desktop has no such code — a folder there is picked with
// the system's dialog, and read by path as it always was — and Available
// reports false.
package localfolder

import (
	"context"
	"encoding/base64"
	"errors"
	"os"

	"github.com/egoist/mygo"
)

// plugin is the id the native code is registered under, as mygo-plugin.json
// says.
const plugin = "localfolder"

// ErrOutside reports a file the app may not read where it is: a phone's shared
// storage lets it read the songs, and nothing beside them, but through the
// folder the listener picked.
var ErrOutside = errors.New("localfolder: the file is not in the folder picked")

// Available reports whether the app has the plugin's native code: on iOS and
// Android, in a build that imports this package.
func Available() bool { return mygo.Native(plugin).Available() }

// Restored is the folder picked in an earlier run, as this run finds it.
type Restored struct {
	// Path is the folder to read, or "" when there is none to go back to.
	Path string
	// Saved says whether a folder was picked before: with no Path, the system
	// no longer lets the app read it, and the user has to pick it again.
	Saved bool
}

// answer is what the native code replies with.
type answer struct {
	Path  string   `json:"path"`
	Saved bool     `json:"saved"`
	Paths []string `json:"paths"`
	// Files is what "read" answered, a file's bytes as base64 by its path.
	Files map[string]string `json:"files"`
	// Unread is how many files "list" found in a place it cannot name, which
	// a cloud provider's folder is.
	Unread int `json:"unread"`
}

// Pick asks the user for a folder, and returns its path, or "" when they
// chose none. What they chose is kept: Restore takes it back in the next run.
func Pick(ctx context.Context) (string, error) {
	var a answer
	if err := mygo.Native(plugin).Call(ctx, "pick", nil, &a); err != nil {
		return "", err
	}
	return a.Path, nil
}

// Restore takes back the permission to the folder picked before, and says
// whether it is still there to read.
func Restore(ctx context.Context) (Restored, error) {
	var a answer
	if err := mygo.Native(plugin).Call(ctx, "restore", nil, &a); err != nil {
		return Restored{}, err
	}
	return Restored{Path: a.Path, Saved: a.Saved}, nil
}

// List names the files under the folder picked, in the folders under it too,
// and counts those it found in a place it cannot name.
// Android's shared storage cannot be walked by path: the app has a permission
// to the document tree instead, which only the native side can read.
func List(ctx context.Context) (paths []string, unread int, err error) {
	var a answer
	if err := mygo.Native(plugin).Call(ctx, "list", nil, &a); err != nil {
		return nil, 0, err
	}
	return a.Paths, a.Unread, nil
}

// Stat names which of paths can be read where they are, for the files beside
// a song: a phone's shared storage lets the app read the songs only, and these
// go through the tree the listener picked.
func Stat(ctx context.Context, paths []string) (map[string]bool, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	var a answer
	if err := mygo.Native(plugin).Call(ctx, "stat", map[string]any{"paths": paths}, &a); err != nil {
		return nil, err
	}
	have := make(map[string]bool, len(a.Paths))
	for _, p := range a.Paths {
		if p != "" {
			have[p] = true
		}
	}
	return have, nil
}

// Read reads a file beside a song, through the folder the listener picked.
func Read(ctx context.Context, path string) ([]byte, error) {
	var a answer
	if err := mygo.Native(plugin).Call(ctx, "read", map[string]any{"paths": []string{path}}, &a); err != nil {
		return nil, err
	}
	encoded, ok := a.Files[path]
	if !ok {
		return nil, ErrOutside
	}
	b, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, os.ErrNotExist
	}
	return b, nil
}

// Open asks the user for audio files, and returns their paths: the files to
// put in the cloud, which a phone's dialog cannot offer and the system
// picker can. Release gives back the access it kept to them.
func Open(ctx context.Context) ([]string, error) {
	var a answer
	if err := mygo.Native(plugin).Call(ctx, "open", nil, &a); err != nil {
		return nil, err
	}
	return a.Paths, nil
}

// Release stops the access Open kept to the files it handed over, once they
// have been read.
func Release(ctx context.Context) error {
	return mygo.Native(plugin).Call(ctx, "release", nil, nil)
}

// Forget drops the folder the app kept, and the system's permission to it.
func Forget(ctx context.Context) error {
	return mygo.Native(plugin).Call(ctx, "forget", nil, nil)
}

// WriteSong puts the file at src, which the app holds on its own storage,
// into the folder picked under name, and answers the path it landed at. A
// name that holds folders makes them; a file already under the name is
// replaced, as a download asked for twice is the same song.
//
// A phone writes into its folder this way rather than by path: shared storage
// stops an app writing to it directly, and the permission the picker gave is
// the one way in.
func WriteSong(ctx context.Context, src, name string) (string, error) {
	var a answer
	args := map[string]any{"src": src, "name": name}
	if err := mygo.Native(plugin).Call(ctx, "write", args, &a); err != nil {
		return "", err
	}
	return a.Path, nil
}

// SetImmersive takes the phone's own navigation bar out of the layout while
// a view such as Now Playing fills the screen, and puts it back after. The
// bars MyGo can hide through SystemBars are not the whole story: the system
// stack draws a title bar of its own above the app's surface — Android a
// MaterialToolbar, iOS a UINavigationBar — which is a native view outside
// the app's window and so cannot be covered by an Overlay. It stays until
// the native side is asked to take it away.
func SetImmersive(ctx context.Context, on bool) error {
	return mygo.Native(plugin).Call(ctx, "immersive", map[string]any{"on": on}, nil)
}

// SetNavBarHidden takes the system stack's title bar away while a tab's own
// page shows, where the page's own heading (the day's greeting, 发现音乐, the
// songs, the account) already says what it is, and puts it back on a page
// opened from one, which needs its way back. Unlike SetImmersive it leaves
// the status bar in place: the time and the battery stay readable.
func SetNavBarHidden(ctx context.Context, on bool) error {
	return mygo.Native(plugin).Call(ctx, "navbar", map[string]any{"on": on}, nil)
}
