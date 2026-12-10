package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/golden"

	"netease-music-mygo/internal/netease"
)

// These tests lock the pixels of the key phone screens, so a layout change
// that shifts a cover, a gap or a bar is caught where an overflow test (only
// text bounds) cannot. Golden images are platform-specific: text rasterizes
// differently on each OS, so a baseline must be written on the platform it
// is checked on, with:
//
//	MYGO_UPDATE_GOLDEN=1 go test ./internal/app -run TestGolden
//
// A small tolerance absorbs antialiasing between driver versions; it does
// not hide a moved element.
//
// Because the pixels depend on the fonts the machine has, a machine other
// than the one the baselines came from (CI, whose image and font packages
// change) fails these without anything being wrong. `go test -short` skips
// them; CI runs that way and leaves the baselines to the machine they were
// written on.
var goldenTol = golden.Tolerance{Channel: 12, PerMille: 3}

func TestGoldenPhoneHome(t *testing.T) {
	if testing.Short() {
		t.Skip("golden images depend on the machine's fonts")
	}
	a := richPhoneApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	golden.Match(t, tt, "testdata/golden-phone-home.png", goldenTol)
}

func TestGoldenPhoneSearch(t *testing.T) {
	if testing.Short() {
		t.Skip("golden images depend on the machine's fonts")
	}
	a := richPhoneApp(t)
	a.phoneSelectTab(1)
	a.route = route{page: pageSearch, query: "晴天", kind: netease.SearchSongs}
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	tt.Advance(time.Second)
	a.touch()
	tt.Frame()
	golden.Match(t, tt, "testdata/golden-phone-search.png", goldenTol)
}
