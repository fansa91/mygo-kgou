package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A cover is all there as its place is made, the fade being the element's
// own Enter: artImage comes in over the placeholder rather than blinking
// into it, so a cover that lands later is built then and fades in. While
// it loads, there is nothing to show.
func TestArtFadesIn(t *testing.T) {
	var in float32
	loading := ui.NewTester(func() { in = artIn(ui.Box().Style(style.Width(40), style.Height(40)), nil) }, 100, 100)
	loading.Frame()
	if in != 0 {
		t.Fatalf("shown %v while loading", in)
	}

	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	in = 0
	ready := ui.NewTester(func() { in = artIn(ui.Box().Style(style.Width(40), style.Height(40)), bmp) }, 100, 100)
	ready.Frame()
	if in != 1 {
		t.Errorf("a cover that landed shown %v, want 1", in)
	}
}
