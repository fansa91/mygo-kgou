package kugou

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// The box's tips are the keywords it lists for what has been typed: the
// unlabeled group it puts first, in its own order.
func TestSuggestionsAreTheBoxesKeywords(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getSearchTip" || r.URL.Query().Get("keyword") != "周杰" {
			t.Errorf("asked %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		if got := r.Header.Get("x-router"); got != searchTipRouter {
			t.Errorf("router %q", got)
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{"LableName": "", "RecordDatas": []any{
				map[string]any{"HintInfo": "周杰伦"},
				map[string]any{"HintInfo": "周杰伦 晴天"},
				map[string]any{"HintInfo": "周杰伦 晴天"}, // said twice: listed once
				map[string]any{"HintInfo": "  "},
			}},
			map[string]any{"LableName": "专辑", "RecordDatas": []any{
				map[string]any{"HintInfo": "周杰伦 - 叶惠美"},
			}},
		}})
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL, Dev: device{DFID: "d", MID: "m"}}
	got, err := Suggestions(c, "周杰")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"周杰伦", "周杰伦 晴天"}; !slices.Equal(got, want) {
		t.Fatalf("tips %q, want %q", got, want)
	}
}

// A query the box has no keywords for is still offered what it found under
// the name, which are searches too.
func TestSuggestionsFallBackToWhatTheNameFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{"LableName": "MV", "RecordDatas": []any{
				map[string]any{"HintInfo": "周杰伦 - 稻香"},
			}},
			map[string]any{"LableName": "专辑", "RecordDatas": []any{
				map[string]any{"HintInfo": "周杰伦 - 魔杰座"},
			}},
		}})
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL, Dev: device{DFID: "d", MID: "m"}}
	got, err := Suggestions(c, "周杰伦")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"周杰伦 - 稻香", "周杰伦 - 魔杰座"}; !slices.Equal(got, want) {
		t.Fatalf("tips %q, want %q", got, want)
	}
}

// The box lists a handful: what a field has room for over the searches
// before it.
func TestSuggestionsStopAtAHandful(t *testing.T) {
	var records []any
	for i := range tipWords + 5 {
		records = append(records, map[string]any{"HintInfo": string(rune('a'+i)) + " 歌"})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{"LableName": "", "RecordDatas": records},
		}})
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), Base: srv.URL, Dev: device{DFID: "d", MID: "m"}}
	got, err := Suggestions(c, "歌")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != tipWords {
		t.Fatalf("%d tips, want %d: %q", len(got), tipWords, got)
	}
}
