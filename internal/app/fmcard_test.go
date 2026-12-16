package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The FM card says it is tuning while the radio is asked for its songs, and
// shows the song once they come. The page is not made again when the player
// starts, so the card has to follow it: it was left saying it was tuning
// after the song had arrived, until the page was opened again.
func TestTheFMCardShowsTheSongOnceItPlays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.route = route{page: pageFM}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("开始收听") {
		t.Fatalf("the card does not offer to start: %v", tt.Texts())
	}

	a.radioStarting = fmRadio(netease.FMDefault)
	a.touch()
	tt.Frame()
	if !tt.HasText("正在调频") {
		t.Fatalf("the card does not say it is tuning: %v", tt.Texts())
	}

	a.radioStarting = ""
	a.pl.PlayRadio(fmRadio(netease.FMDefault), []netease.Track{aSong(1, "调频第一首")}, func(got func([]netease.Track)) {})
	a.touchShell() // what the player's Changed does when the radio starts
	tt.Frame()
	if tt.HasText("正在调频") {
		t.Error("the card still says it is tuning once the song plays")
	}
	if !tt.HasText("调频第一首") {
		t.Errorf("the card does not show the song the radio plays: %v", tt.Texts())
	}
}
