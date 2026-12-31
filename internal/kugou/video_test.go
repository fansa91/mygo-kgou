package kugou

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// An artist's videos arrive with several qualities; the list takes the 720p
// stream when there is one, and the title, still and length as the page
// shows them.
func TestArtistVideosReadsTheList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/kmr/v1/author/videos" || r.URL.Query().Get("author_id") != "7" || r.URL.Query().Get("page") != "2" {
			t.Errorf("asked %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{
				"video_id": 12, "video_name": "春日影 (Official Video)", "author_name": "MyGO!!!!!",
				"timelength": 302000,
				"cover":      "http://imge.kugou.com/mvpic/a.jpg",
				"h264":       map[string]any{"fhd_hash": "FHD", "hd_hash": "HD", "sd_hash": "SD"},
			},
			map[string]any{
				"video_id": 13, "video_name": "迷星叫", "user_name": "上传的人",
				"timelength": "188000",
				"hdpic":      "http://imge.kugou.com/mvhdpic/{size}/b.jpg",
				"h264":       map[string]any{"sd_hash": "SD2"},
			},
		}})
	}))
	defer srv.Close()
	old := videoHost
	videoHost = srv.URL
	defer func() { videoHost = old }()

	c := &Client{HTTP: srv.Client(), Base: srv.URL, Dev: device{DFID: "d", MID: "m"}}
	vs, more, err := ArtistVideos(c, 7, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if more {
		t.Error("a page shorter than its size says more follow")
	}
	if len(vs) != 2 {
		t.Fatalf("got %d videos", len(vs))
	}
	if vs[0].ID != 12 || vs[0].Name != "春日影 (Official Video)" || vs[0].Artist != "MyGO!!!!!" || vs[0].Duration != 302000 {
		t.Errorf("first video %+v", vs[0])
	}
	if vs[0].Hash != "HD" {
		t.Errorf("first video hash %q, want the 720p one", vs[0].Hash)
	}
	// The list keeps every quality it offered, clearest first, named for
	// the listener.
	wantQ := []Quality{{"1080P", "FHD"}, {"720P", "HD"}, {"480P", "SD"}}
	if len(vs[0].Qualities) != len(wantQ) {
		t.Fatalf("first video qualities %+v, want %+v", vs[0].Qualities, wantQ)
	}
	for i, q := range wantQ {
		if vs[0].Qualities[i] != q {
			t.Errorf("quality %d is %+v, want %+v", i, vs[0].Qualities[i], q)
		}
	}
	if vs[0].Cover != "https://imge.kugou.com/mvpic/a.jpg" {
		t.Errorf("first video cover %q", vs[0].Cover)
	}
	if vs[1].Hash != "SD2" || vs[1].Artist != "上传的人" {
		t.Errorf("second video %+v", vs[1])
	}
	if vs[1].Cover != "https://imge.kugou.com/mvhdpic/480/b.jpg" {
		t.Errorf("second video cover %q, want the wide still sized", vs[1].Cover)
	}
}

// The stream service names the file as the answer's only entry, whatever
// case the hash was asked in, and a hash it has no file for is unavailable.
func TestVideoURLReadsTheStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("hash") {
		case "HD":
			json.NewEncoder(w).Encode(map[string]any{"status": 1, "data": map[string]any{
				"hd": map[string]any{
					"downurl":       "https://cdn.example/video.mp4",
					"backupdownurl": []any{"https://backup.example/video.mp4"},
				},
			}})
		default:
			json.NewEncoder(w).Encode(map[string]any{"status": 1, "data": map[string]any{}})
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Base: srv.URL, Dev: device{DFID: "d", MID: "m"}}

	url, err := VideoURL(c, "HD")
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://cdn.example/video.mp4" {
		t.Errorf("url %q", url)
	}
	if _, err := VideoURL(c, "NONE"); err != ErrUnavailable {
		t.Errorf("missing video: %v, want ErrUnavailable", err)
	}
}
