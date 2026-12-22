package app

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// The drift eases in as the music plays and glides to a stop as it
// pauses; the bass swells and settles.
func TestBackdropDrifts(t *testing.T) {
	var bd backdropCache
	now := time.Unix(0, 0)
	var quiet [player.Bands]float32
	for range 120 {
		now = now.Add(backdropFrame)
		bd.step(now, true, quiet, true)
	}
	if bd.speed != 1 || bd.drift <= 0 {
		t.Fatalf("playing: speed %v, drift %v", bd.speed, bd.drift)
	}
	var loud [player.Bands]float32
	for i := range loud {
		loud[i] = 1
	}
	now = now.Add(backdropFrame)
	bd.step(now, true, loud, true)
	if bd.level.group(0, 6) <= 0.2 {
		t.Errorf("bass %v on a beat", bd.level.group(0, 6))
	}
	moving := true
	for range 120 {
		now = now.Add(backdropFrame)
		moving = bd.step(now, false, quiet, false)
	}
	if moving || bd.speed != 0 {
		t.Errorf("paused: still moving, speed %v", bd.speed)
	}
	at := bd.drift
	now = now.Add(time.Second)
	bd.step(now, false, quiet, false)
	if bd.drift != at {
		t.Error("drifted while paused")
	}
}

// With NM_FRAMES set, saves the fog of a few covers as it drifts,
// and on a beat, one row a cover.
func TestBackdropDriftFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	const w, h = 300, 420
	var rows []*image.RGBA
	for _, q := range []string{"春日影 MyGO", "晴天 周杰伦", "夜に駆ける"} {
		hits, err := netease.Search(q, 1)
		if err != nil || len(hits) == 0 {
			t.Fatal(q, err)
		}
		img, err := fetchImage(netease.Sized(hits[0].Album.PicURL, 600))
		if err != nil {
			t.Fatal(err)
		}
		art := &artwork{tint: dominantColor(img)}
		shots := []struct{ drift, bass float32 }{{0, 0}, {2, 0}, {4, 0}, {4, 0.9}}
		row := image.NewRGBA(image.Rect(0, 0, w*len(shots), h))
		for i, s := range shots {
			tt := ui.NewTester(func() {
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { drawFog(p, r, art.tint, s.drift, s.bass) })
			}, float32(w), float32(h))
			tt.Frame()
			shot := tt.Image()
			draw.Draw(row, image.Rect(i*w, 0, (i+1)*w, h), shot, shot.Bounds().Min, draw.Src)
		}
		rows = append(rows, row)
	}
	out := image.NewRGBA(image.Rect(0, 0, rows[0].Bounds().Dx(), h*len(rows)))
	for i, r := range rows {
		draw.Draw(out, image.Rect(0, i*h, r.Bounds().Dx(), (i+1)*h), r, image.Point{}, draw.Src)
	}
	f, _ := os.Create(filepath.Join(dir, "drift.png"))
	defer f.Close()
	png.Encode(f, out)
}

// The fog's canvas follows the window but is capped, so a large window does
// not ask for more pixels than the soft clouds show; without a GPU it is
// smaller and painted less often, and a still backdrop is painted once into a
// small canvas.
func TestBackdropCanvasSizes(t *testing.T) {
	cw, ch, frame := backdropCanvas(1920, 1080, true, true)
	if max(cw, ch) > backdropGPUSpan+1 {
		t.Errorf("GPU fog canvas %dx%d exceeds its span", cw, ch)
	}
	if frame != backdropFrame {
		t.Errorf("GPU fog frame %v, want %v", frame, backdropFrame)
	}
	cw, ch, frame = backdropCanvas(1920, 1080, true, false)
	if max(cw, ch) > backdropCPUSpan+1 {
		t.Errorf("CPU fog canvas %dx%d exceeds its span", cw, ch)
	}
	if frame != backdropCPUFrame || frame <= backdropFrame {
		t.Errorf("CPU fog frame %v: it should be slower than a GPU's", frame)
	}
	cw, ch, frame = backdropCanvas(1920, 1080, false, true)
	if cw != 241 || ch != 136 {
		t.Errorf("still backdrop canvas %dx%d, want 241x136 (an eighth)", cw, ch)
	}
	if frame != 0 {
		t.Errorf("still backdrop frame %v is never waited on", frame)
	}
}

// fogImage renders the fog alone at a size small enough to compare pixels.
func fogImage(t *testing.T, w, h float32, tint style.Color, drift, bass float32) *image.RGBA {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			drawFog(p, r, tint, drift, bass)
		})
	}, w, h)
	tt.Frame()
	return tt.Image()
}

// The fog actually changes as it drifts and as the bass swells, and paints
// the same picture for the same moment.
func TestFogMovesWithDriftAndBass(t *testing.T) {
	tint := style.RGB(210, 80, 90)
	const w, h = 96, 128
	a := fogImage(t, w, h, tint, 0, 0)
	b := fogImage(t, w, h, tint, 0, 0)
	c := fogImage(t, w, h, tint, 3, 0)
	d := fogImage(t, w, h, tint, 3, 0.9)
	diff := func(x, y *image.RGBA) int {
		n := 0
		for py := range h {
			for px := range w {
				if x.RGBAAt(px, py) != y.RGBAAt(px, py) {
					n++
				}
			}
		}
		return n
	}
	if diff(a, b) != 0 {
		t.Errorf("the same moment painted %d different pixels", diff(a, b))
	}
	if diff(a, c) < 200 {
		t.Errorf("drifting changed only %d pixels: the fog does not move", diff(a, c))
	}
	if diff(c, d) < 200 {
		t.Errorf("bass changed only %d pixels: the fog does not swell", diff(c, d))
	}
}

// With fog on, the backdrop of Now Playing moves while the music plays even
// on a CPU canvas, and it paints at the canvas's capped size.
func TestFogBackdropMovesOnCPU(t *testing.T) {
	a := timedPlayingApp(t)
	a.settings.Fog = true
	tt := ui.NewTester(a.view, 390, 844)
	tt.Frame()
	a.setNowPlaying(true)
	// The clock's first tick repaints what plays, which is the frame that
	// lets the settled backdrop start moving.
	tt.Advance(1200 * time.Millisecond)
	// The window's own redraw after settling repaints the backdrop; a Tester
	// has no window to invalidate, so a touch makes it again.
	a.touch()
	tt.Frame()
	bd := &a.backdropCache
	if bd.canvas == nil {
		t.Fatal("no backdrop canvas")
	}
	if w, h := bd.canvas.Size(); max(w, h) > backdropCPUSpan+1 {
		t.Errorf("CPU fog canvas %dx%d exceeds its span", w, h)
	}
	first := bd.drift
	if first <= 0 {
		t.Fatalf("fog drift %v after playing: it did not rise", first)
	}
	tt.Advance(600 * time.Millisecond)
	if bd.drift <= first {
		t.Errorf("fog drift stayed at %v: it stopped rising on the CPU", bd.drift)
	}
}

// Reduce Motion keeps the fog still: the canvas is painted, but its drift
// never starts.
func TestFogBackdropStaysStillWithReduceMotion(t *testing.T) {
	a := timedPlayingApp(t)
	a.settings.Fog = true
	tt := ui.NewTester(a.view, 390, 844)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	a.setNowPlaying(true)
	advanceFrames(tt, 700*time.Millisecond)
	tt.Frame()
	bd := &a.backdropCache
	if bd.canvas == nil {
		t.Fatal("no backdrop canvas")
	}
	if bd.drift != 0 {
		t.Errorf("fog drifted %v with Reduce Motion on", bd.drift)
	}
}
