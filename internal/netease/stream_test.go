package netease

import (
	"strings"
	"testing"
)

// The app asks the CDN for thumbnails at the size a row will draw, instead
// of decoding a full-resolution cover and shrinking it locally. These tests
// pin that contract: distinct sizes are distinct requests, so the cache
// holds small row bitmaps apart from the large Now Playing cover.
func TestSizedRequestsThumbnail(t *testing.T) {
	const url = "https://p1.music.126.net/abc/def.jpg"
	small := Sized(url, 80)
	if !strings.Contains(small, "?param=80y80") {
		t.Fatalf("80px thumbnail request = %q, want ?param=80y80", small)
	}
	large := Sized(url, 600)
	if !strings.Contains(large, "?param=600y600") {
		t.Fatalf("600px cover request = %q, want ?param=600y600", large)
	}
	if small == large {
		t.Fatal("different sizes must be different cache keys")
	}
}

func TestSizedLeavesNonCDNUnchanged(t *testing.T) {
	// KuGou pictures carry their size in the path already; appending a
	// NetEase param would break them.
	const kugou = "https://example.com/cover-{size}.jpg"
	if got := Sized(kugou, 120); got != "https://example.com/cover-120.jpg" {
		t.Fatalf("Sized(%q,120) = %q", kugou, got)
	}
	if got := Sized("", 120); got != "" {
		t.Fatalf("Sized empty = %q, want empty", got)
	}
}
