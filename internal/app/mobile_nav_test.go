package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// tapText sends finger pointer events, as a phone backend does.
func tapText(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到 %q：%v", label, tt.Texts())
	}
	tt.FingerDown(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.FingerUp(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
}

func TestMobileNativeStackSearchCardsOpen(t *testing.T) {
	old := systemStackOS
	systemStackOS = func() bool { return true }
	t.Cleanup(func() { systemStackOS = old })
	for _, tc := range []struct {
		name string
		kind netease.SearchType
		res  netease.SearchResult
		want pageKind
	}{
		{"artist", netease.SearchArtists, netease.SearchResult{Artists: []netease.ArtistProfile{{Artist: netease.Artist{ID: 11, Name: "测试歌手"}}}}, pageArtist},
		{"album", netease.SearchAlbums, netease.SearchResult{Albums: []netease.AlbumProfile{{Album: netease.Album{ID: 12, Name: "测试专辑"}}}}, pageAlbum},
		{"playlist", netease.SearchPlaylists, netease.SearchResult{Playlists: []netease.Playlist{{ID: 13, Name: "测试歌单"}}}, pagePlaylist},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := phoneApp(t)
			a.phoneTab = 1
			a.route = route{page: pageSearch, query: "测试", kind: tc.kind}
			d := &searchData{res: tc.res}
			d.page.loaded = true
			a.searches[a.route] = d
			a.live.reset("测试")
			tt := ui.NewTester(a.view, 390, 844)
			a.touch()
			tt.Frame()
			tt.Advance(0)
			var label string
			switch tc.want {
			case pageArtist:
				label = "测试歌手"
			case pageAlbum:
				label = "测试专辑"
			case pagePlaylist:
				label = "测试歌单"
			}
			tapText(t, tt, label)
			a.touch()
			tt.Frame()
			if a.route.page != tc.want {
				t.Fatalf("点击 %s 后页面 = %v，期望 %v；文本 %v", label, a.route.page, tc.want, tt.Texts())
			}
		})
	}
}

func TestMobileNativeStackSystemBackSyncsRoute(t *testing.T) {
	old := systemStackOS
	systemStackOS = func() bool { return true }
	t.Cleanup(func() { systemStackOS = old })
	a := phoneApp(t)
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	a.open(route{page: pageSearch, query: "测试", kind: netease.SearchArtists})
	d := &searchData{}
	d.page.loaded = true
	a.searches[a.route] = d
	a.live.reset("测试")
	a.touch()
	tt.Frame()
	a.stack.Go(-1)
	a.touch()
	tt.Frame()
	if a.route.page != pageHome || len(a.history) != 0 || len(a.forward) != 1 {
		t.Fatalf("系统返回后状态不同步：route=%+v history=%v forward=%v", a.route, a.history, a.forward)
	}
}

func TestMobileNativeStackMyPlaylistOpens(t *testing.T) {
	old := systemStackOS
	systemStackOS = func() bool { return true }
	t.Cleanup(func() { systemStackOS = old })
	a := phoneApp(t)
	a.phoneTab = 3
	a.route = route{page: pageMine}
	a.profile = &netease.Profile{UserID: 42, Nickname: "听歌的人"}
	a.mine, a.mineLoaded = []netease.Playlist{{ID: 13, Name: "我的测试歌单"}}, true
	tt := ui.NewTester(a.view, 390, 844)
	a.touch()
	tt.Frame()
	scrollMineToPlaylist(t, tt)
	tapText(t, tt, "我的测试歌单")
	a.touch()
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.id != 13 {
		t.Fatalf("点击我的歌单后路由 = %+v；文本 %v", a.route, tt.Texts())
	}
}
