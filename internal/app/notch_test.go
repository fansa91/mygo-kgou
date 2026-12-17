package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The notch, turned off, shows itself as the first song plays, and only
// then; its button keeps it on.
func TestNotchGreetsOnce(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the notch is macOS's; it does not greet elsewhere")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, w0: 200, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	a.syncWindows()
	if n.hello {
		t.Fatal("greeted before the song played")
	}
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	a.syncWindows()
	if !n.hello || !a.settings.NotchGreeted {
		t.Fatal("did not greet as the song played")
	}

	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("开启刘海播放器"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}

	// Turned off again, it does not greet the next song.
	a.settings.Notch = false
	a.pl.Cue([]netease.Track{{ID: 8, Name: "下一首", Duration: 200000}})
	a.pl.Attach(out)
	a.syncWindows()
	if n.hello {
		t.Error("greeted twice")
	}
}

// The pointer resting on the greeting leaves it as it is, so its button can
// be clicked. It used to open the player, which hid the button, and leaving
// brought it back only to open again as the pointer came back to it.
func TestNotchGreetingKeptUnderPointer(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the notch is macOS's")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	n.greet()
	if !n.hello {
		t.Fatal("did not greet")
	}

	defer func(f func() mygo.Point) { cursorPoint = f }(cursorPoint)
	cursorPoint = func() mygo.Point {
		return mygo.Point{X: int(n.screenX + n.winW/2 + 120), Y: int(n.screenY + n.h0 + 28)}
	}
	n.poll()
	n.enteredAt = n.lastInside.Add(-time.Second) // as if it had rested there
	n.poll()
	if n.open {
		t.Fatal("opened the player over the greeting")
	}

	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("开启刘海播放器"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}
}

// With NM_FRAMES set, saves the notch as it greets, growing and grown, and
// the player bar holding a song a login picked up.
func TestFirstUseFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(name string, tt *ui.Tester) {
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]netease.Track{{ID: 7, Name: "NAINAINAI", Artists: []netease.Artist{{Name: "ATARASHII GAKKO!"}}, Duration: 193877}})
	main := ui.NewTester(a.view, 1200, 800) // for the app's colors
	main.Frame()
	tt := ui.NewTester(n.view, n.winW, n.winH)
	a.touch()
	tt.Frame()
	n.greet()
	for _, ms := range []int{120, 600} {
		tt.Advance(time.Duration(ms) * time.Millisecond)
		tt.Frame()
		save(fmt.Sprintf("notch-hello-%d", ms), tt)
	}

	a.picked = pickedUp{id: 7, heard: "3分钟前在手机上听过"}
	main.Advance(time.Second)
	main.Frame()
	save("pickup-bar", main)
}

// Going away, the black shape must fade as it shrinks, not stay solid to
// the last frame and blink straight to clear. Sampling the housing through
// the shrink, alpha steps down 255 -> mid -> 0 instead of 255 -> 0.
func TestNotchFadesAsItShrinksAway(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch = true
	a.settings.NotchVirtual = false
	n := &notch{a: a, real: false, w0: 200, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	a.pl.Hold(0)
	a.redraw()
	n.open = true
	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()

	cx := int(n.winW / 2)
	alphaAt := func() uint8 { return tt.Image().RGBAAt(cx, 4).A }
	if got := alphaAt(); got != 255 {
		t.Fatalf("expanded housing alpha = %d, want 255", got)
	}

	// Collapse to nothing, as over a menu bar with no notch and virtual off.
	n.open = false
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}
	n.anOpen.Animate(0, spring)
	n.anW.Animate(0, spring)
	n.anH.Animate(0, spring)

	sawMid := false // an alpha strictly between clear and solid
	for i := 1; i <= 8; i++ {
		tt.Advance(65 * time.Millisecond)
		tt.Frame()
		if al := alphaAt(); al > 0 && al < 255 {
			sawMid = true
		}
	}
	if !sawMid {
		t.Error("the housing blinked from solid to clear: it never faded through a partial alpha")
	}
	if got := alphaAt(); got != 0 {
		t.Errorf("gone housing alpha = %d, want 0", got)
	}
}

// Collapsing the open player back to the housing (a real notch, a song
// playing) is not going away: the little black notch stays solid. Only the
// shrink past the housing to nothing fades.
func TestNotchKeepsBlackWhenItOnlyCollapses(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Notch = true
	n := &notch{a: a, real: true, w0: 200, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	a.pl.Hold(0)
	a.redraw()
	n.open = true
	tt := ui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()

	n.open = false
	spring := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}
	n.anOpen.Animate(0, spring)
	tw, th := n.target()
	n.anW.Animate(tw, spring)
	n.anH.Animate(th, spring)
	tt.Advance(700 * time.Millisecond)
	tt.Frame()

	cx := int(n.winW / 2)
	if got := tt.Image().RGBAAt(cx, 4).A; got != 255 {
		t.Errorf("collapsed housing alpha = %d, want 255 (the notch stays black)", got)
	}
}
