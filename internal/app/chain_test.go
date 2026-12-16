package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The chain that follows the song is started by a view that is made again
// whenever the pane, the data or the appearance changes. Each making must
// leave one chain running, not one more: a chain left behind runs until the
// song stops, so a listener switching panes a dozen times would be spending
// a dozen times the frames.
func TestChainsDoNotPileUp(t *testing.T) {
	a := timedPlayingApp(t)
	a.setPane(paneStage)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	advanceFrames(tt, 500*time.Millisecond)

	count := func() int {
		before := a.npTick.Peek()
		advanceFrames(tt, 500*time.Millisecond)
		return a.npTick.Peek() - before
	}
	first := count()
	if first == 0 {
		t.Fatal("no chain follows the song")
	}

	for range 10 {
		a.setPane(paneLyrics)
		tt.Frame()
		a.setPane(paneStage)
		tt.Frame()
	}
	advanceFrames(tt, 200*time.Millisecond)
	later := count()
	if later > first*3 {
		t.Errorf("the chains piled up: %d ticks in half a second where one chain gave %d", later, first)
	}
}
