package app

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	pageDownloads
	pageLocal
	pageCloud
	pageRanking
	pageMine     // the phone's account home: profile, playlists, entries to settings
	pageSettings // a page on phones; a window on the desktop
	pageVideo    // an MV or a video, playing in the system's media framework
)

type pageState struct {
	trackList  *ui.ScrollState
	pageScroll *ui.ScrollState
	navScroll  *ui.ScrollState
}

type route struct {
	page pageKind
	// id is the playlist, artist, album, user or podcast the page shows.
	id int64
	// query and kind are what a search page searched for.
	query string
	kind  netease.SearchType
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	win   *mygo.Window
	notch *notch
	tray  *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art   *artCache
	pl    *player.Player
	pal   palette
	// themes are the app's light and dark themes, made once and given to
	// each window, which follows the system's appearance with them
	// (followAppearance). The palette is picked from whichever shows.
	themes [2]*ui.Theme
	dl     *downloader // the songs on their way to the download folder

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to
	// pageSig says which page shows, as a signal: the 1.0 view runs once,
	// so the page's body is built in a ui.DynamicOn that follows it, and a
	// route opened elsewhere builds its page rather than leaving the last.
	// a.route is the value the builders read; pageSig is what they follow.
	pageSig *ui.Signal[route]
	// dataSig counts what the pages show as it arrives: a page read from the
	// network, a tab switched, a filter typed. The 1.0 view runs once, so the
	// page's body follows this and is built anew when it moves.
	dataSig *ui.Signal[int]
	// shellSig counts what the window shows around the page: who is signed in,
	// and what plays. The sidebar's foot and the bar along the bottom follow
	// it, apart from the page, so that an account arriving after the window
	// opened still shows (touchShell).
	shellSig *ui.Signal[int]
	// likeSig counts the hearts as they change: the hearts follow it on their
	// own, so that a like makes them again and not the page around them.
	likeSig *ui.Signal[int]
	// navSig counts the listener's playlists as they come and go: the
	// sidebar's lists follow it, apart from what the pages show.
	navSig *ui.Signal[int]
	// suggestSig counts what the search field's popup lists: the words and
	// pages KuGou offers for the query typed, as they land.
	suggestSig *ui.Signal[int]

	// stack is the native navigation stack on phones, kept in step with
	// route/history. It is nil on desktops and in tests, where pages are
	// drawn by the app as before. See ui_systemstack.go.
	stack *ui.Router
	// stackAt is where the app last left the stack itself: a stack found
	// anywhere else was moved by the system, and the route follows it.
	stackAt string
	// stackBusy says the app is moving the stack now, in stackMoving.
	stackBusy bool

	profile      *netease.Profile
	mine, saved  []netease.Playlist // the listener's playlists: made, and saved
	savingPl     map[int64]bool     // the playlists whose saving or its end is on its way
	recPlaylists []netease.Playlist // the day's playlists picked for the listener
	login        loginState
	// npOpened says Now Playing has shown at least once, and npLeaving that
	// it was open and is on its way out: only a player that was open shows
	// while it closes, whatever the phase says (setNowPlaying).
	npOpened    bool
	npLeaving   bool
	accountOpen *ui.Signal[bool] // the dropdown of the account row shows
	naming      nameDialog       // the name of a playlist asked for
	deleting    deleteDialog     // whether to delete a playlist, asked
	desc        descSheet        // the description of a page, asked for
	navDir      int              // which way the page came: 1 forward, -1 back, 0 a tab
	liked       map[int64]bool   // the songs the listener likes
	// likedWhenReady says a page asked for the liked songs before the
	// listener's lists were read: the page opens once they arrive.
	likedWhenReady bool
	// recent is the songs played last, the last first, and recentAt the one
	// the player reports now, so that one song heard is one entry.
	recent    []netease.Track
	recentAt  int64
	recentDue bool               // a write of them is due
	toast     string             // a message to show once
	toastSig  *ui.Signal[string] // the message as the view shows it
	picked    pickedUp           // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms map[int64]bool

	daily       []netease.Track
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	featured    []netease.Playlist
	charts      []netease.Playlist
	homeErr     string
	homeLoading bool
	homeAt      time.Time // when what the home page shows was asked for

	// refresh is the pull-to-refresh state shared by the pages a finger
	// pulls for fresh content (home, charts, daily, ranking). Only one page
	// is built at a time, so one state serves them all.
	refresh *ui.Signal[bool]

	// The video open in the video page: what it is, the player showing it
	// and the URL that player was opened for. videoPaused says the page
	// paused the song that was playing, to play it again on the way out.
	videoCur      *netease.Video
	videoPlayer   *ui.VideoPlayer
	videoPlayerAt string
	videoPaused   bool
	// videoCtrl says whether the video page shows its controls and words;
	// videoNote is the note a double tap leaves over the picture for a
	// moment.
	videoCtrl    *ui.Signal[bool]
	videoNote    *ui.Signal[string]
	videoNoteSeq int
	// videoHash is the quality chosen on the video page, empty for the one
	// its list named; videoResumeAt and videoResumePlay carry the place and
	// whether it played over a change of quality.
	videoHash       string
	videoResumeAt   time.Duration
	videoResumePlay bool
	// videoRel keeps the other videos an artist's list gave, by their ID,
	// so showing or hiding the controls does not ask for them again.
	videoRelMu sync.Mutex
	videoRel   map[int64][]netease.Video
	// videoFullSig is whether a phone plays a video full screen on its page:
	// the shell's bars and the system's stand aside for the picture.
	videoFullSig *ui.Signal[bool]

	playlists map[int64]*netease.Playlist
	loadingPl map[int64]bool
	plErr     map[int64]string
	artists   map[int64]*artistData
	artistTab int // what an artist's page lists: artistHot, artistLatest, artistAlbums, artistVideos or artistEvents
	albums    map[int64]*albumData
	// albumMu guards albums: an album is fetched off the main thread and
	// kept as it lands, while the page that asked reads what is there.
	albumMu    sync.Mutex
	users      map[int64]*userData
	podcasts   map[int64]*podcastData
	podcastTab *podcastTab // the podcasts tab's lists
	trackList  *ui.ScrollState
	dlList     *ui.ScrollState // the downloads page's list
	// The local library: the songs in the listener's folders, as last
	// scanned, the folder they came from, and what the page filters them by.
	localTracks     []netease.Track
	localLoading    bool
	localErr        string
	localSkipped    int
	localScanned    time.Time
	localScannedDir string // the folder the songs came from
	// localStamp is what the folder looked like when it was scanned, so that
	// a download into it, or a song copied in from a computer, is read
	// without the listener asking for a scan.
	localStamp string
	// localUnread counts what a scan found in a place it cannot name, as a
	// cloud provider's folder is, rather than passing over it in silence.
	localUnread int
	// localProg is how far a scan has got, for the page to say while it runs.
	localProg scanProgress
	// localScanStop stops the scan under way, when the listener asks it to.
	localScanStop context.CancelFunc
	// localGen numbers the scans, so that what a scan of a folder the app
	// has left behind reads is dropped when it arrives.
	localGen     int
	localFilter  *ui.Signal[string]
	localTab     int    // what the page lists: localTabSongs, localTabArtists or localTabAlbums
	localPickRef string // the group of songs picked from those views, "" for all
	localArtistN int    // how many artists and albums the library holds
	localAlbumN  int
	// localLost says a phone's library lost the folder it read: the system
	// took its permission back, so the page asks for the folder again.
	localLost bool
	// localResetList forgets where the list of songs was scrolled to, for
	// a view that lists other songs. It is reset before the list builds,
	// not as it builds: what changes the view is a row of the list itself.
	localResetList bool
	// The page's artists or albums as last gathered, and what they were
	// gathered from: a library of thousands is worked out once, not each
	// frame.
	localGroupKey   string
	localGroupCache []localGroup
	// The music cloud: the files the listener put there themselves, how many
	// there are, and what the page filters them by. Uploading one says which
	// of how many is going.
	cloudTracks  []netease.Track
	cloudTotal   int
	cloudLoading bool
	cloudErr     string
	cloudFilter  *ui.Signal[string]
	cloudBusy    string // "" when nothing is uploading
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll *ui.ScrollState
	navScroll  *ui.ScrollState
	scrolled   route // the page trackList and pageScroll are of
	// On phones the pages stay in one window, so their list and scroll
	// states are kept for each route: going back to a playlist finds the
	// row it left, rather than starting it from the top again.
	pageStates map[route]pageState
	// Which tab of the bottom bar each page was opened from. Detail pages
	// have no tab of their own: an album reached from a search result keeps
	// 发现 lit, the same album reached from the local page keeps 乐库 lit.
	phoneRouteTab map[route]int

	// The phone shell: which tab of the bottom bar shows, and whether it
	// is laid out as a phone. The desktop keeps its sidebar and windows.
	phoneTab int
	phone    bool

	// curLayout is the content layout for this frame, refreshed from the
	// viewport at the top of view(). It refines phone: a tablet or a phone
	// held sideways keeps the phone shell but spread-out content sizes.
	curLayout layoutMode

	// The list's select mode: which of its songs the listener has marked to
	// download together, whether the page's list is selecting, the row a
	// Shift click ranges from, and the list those are drawn from.
	selecting    bool
	selectTracks []netease.Track // the list of the page currently shown
	selected     map[int64]*netease.Track
	selectAnchor int // -1 for none

	// A song's actions, on a phone: a long press opens them as a sheet
	// from the bottom, instead of the desktop's big system menu.
	songSheet struct {
		open        *ui.Signal[bool]
		askPlaylist *ui.Signal[bool] // the "添加到歌单" second sheet is showing
		// A sheet has no submenus: an action that opens more, as the ways
		// to copy a song do, shows them in a second sheet of their own.
		subOpen  *ui.Signal[bool]
		subTitle string
		subActs  []songAction
		track    netease.Track
		pid      int64
	}

	mineCollapsed, savedCollapsed bool
	// histSheet is the phone's actions for one search in the history,
	// opened by a long press on its chip on the discover page: a chip has
	// no room for a cross of its own, as the desktop's rows do.
	histSheet struct {
		open *ui.Signal[bool]
		word string
	}
	// plSheet holds the phone's actions for a playlist, opened by the
	// "more" of its page or a long press on its card.
	plSheet playlistSheet
	// rankVolSheet holds a chart's past numbers, opened by the "往期" of
	// its page: a phone has no menu to drop from that button, and the
	// desktop's menu is the same list.
	rankVolSheet playlistSheet
	// videoSheet is a phone's action sheet for a video: its card's actions,
	// and the qualities its page offers.
	videoSheet struct {
		open  *ui.Signal[bool]
		title string
		acts  []mobile.Action
	}
	// stageMenuOpen says the stage's choices are up, the style button's
	// menu on a phone.
	stageMenuOpen *ui.Signal[bool]
	// downloadFormat is the settings' naming format as it is typed, kept in
	// a signal for the field that shows it.
	downloadFormat *ui.Signal[string]
	// mineTab is which of the two lists 我的 shows: the playlists made
	// (mineTabMade) or the ones saved (mineTabSaved). mineLoaded says the
	// lists have been read once, so the page asks for them only until then.
	mineTab    int
	mineLoaded bool
	mineAsking bool // a read of them is on its way

	query     *ui.Signal[string]
	searchBox ui.Element
	// searchQuiet counts the searches a phone opened by choosing a word —
	// a hot search, one from the history, a suggestion — rather than by
	// typing. Each one gives the results page's field a new key, so the
	// focus does not follow the page and the keyboard stays down over
	// results the listener did not type.
	searchQuiet      int
	searches         map[route]*searchData // the results of each search, by its page
	searched         route                 // the search last shown, which the sidebar goes back to
	suggestions      suggestState          // what the search field's query may be after
	live             liveSearch            // the search page's own field, searched as it is typed
	hot              []string              // the day's searches, for the empty field's popup
	hotAsked         bool                  // whether they have been asked for
	searchFilterOpen *ui.Signal[bool]      // the phone's side drawer of search kinds shows

	nowPlaying     bool
	npSig          *ui.Signal[npPhase]     // Now Playing opens or closes: the layer and the pages follow it
	npOpen         bool                    // Now Playing as it last showed: open or not
	npRest         bool                    // whether its open/close animation has come to rest
	npSettling     bool                    // its coming to rest is already asked for (npState)
	navHidden      bool                    // whether a tab's own page hides the system title bar
	navRoute       route                   // the route that state was last set for
	npChangedAt    time.Time               // when it last opened or closed
	npPager        *ui.Signal[int]         // the phone's cover/lyrics pages, swiped left for lyrics
	npGotoPane     bool                    // a pane was chosen: open it on the second page next build
	npQueueOpen    *ui.Signal[bool]        // the phone's queue, as a sheet over Now Playing
	npCommentsOpen *ui.Signal[bool]        // the phone's comments, as a sheet over Now Playing
	npPane         int                     // paneLyrics, paneQueue, paneStage, paneComments, paneProgram or paneCaptions
	npPaneSig      *ui.Signal[int]         // the pane as the view follows it
	npPaneTop      *ui.Signal[float32]     // how far the cover beside the pane starts below its top
	npSwipe        npSwipe                 // the phone's Now Playing dragged down to close
	npZoom         *ui.Signal[mobile.Zoom] // the phone's cover, pinched or double-tapped to enlarge
	barStyle       mygo.BarStyle           // the phone's bars as last asked for, to ask once, not every frame
	barHidden      bool                    // whether the phone's bars were last hidden, for Now Playing's full screen
	lyricScroll    *ui.ScrollState
	lyricGlide     lyricGlide
	lyricAt        int
	lyricTrack     int64
	// pixelScale is how many device pixels a DIP is, as the lyrics pane last
	// painted: the glide holds the lines back by a lag rounded to whole
	// device pixels, which is what lets the engine move what it painted
	// rather than paint the column anew (snapLag).
	pixelScale float32
	// npTick counts the frames Now Playing shows while the song plays: the
	// stage's words move with it, and so do the words of the line the lyrics
	// light. The view is built once, so a position read as it builds would
	// stay where it was (songFrames).
	npTick *ui.Signal[int]
	// songChain numbers the view that last started the chain of frames that
	// follows the song: a chain the engine still holds stops when its number
	// is no longer this one (songFrames).
	songChain int
	// lyricCur is the line being sung: what the lyrics follow as the song
	// moves, rather than the pane being built again.
	lyricCur  *ui.Signal[int]
	queueList *ui.ListElement[int, int]
	queueAt   int // the row of the queue pane last scrolled to, -1 while it is hidden
	comments  commentState
	tabCount  rollState // the count on the comments' tab, as it rolls

	fmMode        int    // the FM mode chosen, in fmModes
	radioStarting string // the radio asked for its first songs, or ""

	// The scenes the FM offers, and how reading them went.
	scenes        []netease.Scene
	scenesLoading bool
	scenesErr     string

	// A song's record across the charts, and the song it is of.
	ranking        *netease.Ranking
	rankingTrack   netease.Track
	rankingLoading bool
	rankingErr     string

	// A chart's past numbers, the one its page shows, and the chart as that
	// number stood: read when the page offers them, kept per chart.
	rankVols    map[int64][]netease.RankVol
	rankVolAt   map[int64]int64
	rankVolPl   map[int64]*netease.Playlist
	rankVolBusy map[int64]bool

	scrub      float64
	scrubbing  bool
	volume     *ui.Signal[float64]
	volumeOpen *ui.Signal[bool] // the volume popover of the player bar shows
	mutedFrom  float64
	// tick is the count of seconds the clock has advanced while the song
	// plays: what shows the times reads it, so a label made once follows the
	// position as each second begins (tickTimes, timeLabel).
	tick *ui.Signal[int64]
	// tickChain is the generation of the clock's chain of Afters. A change
	// of playing, or a view made again, retires the chain before starting
	// another, so a song playing a long while keeps just one clock.
	tickChain int

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then. The edges follow the two
	// signals, which follow the marks as the page scrolls: a page scrolled
	// builds nothing to read them again.
	underTop, underBottom bool
	edgeTop, edgeBottom   *ui.Signal[bool]
	navFocus              string // the playlist header to keep the focus on, as the sidebar builds again
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState     // the wall of the queue's covers, as it is dragged
	quiet                 quietState    // the quiet parts of the song playing, for its hot comments
	captions              captionState  // the episode playing's captions, and the model that writes them
	sig                   playerSig
	// playing mirrors the player's state for the views that follow it: the
	// 1.0 view runs once, so an icon that turns with the player reads this,
	// and it is set wherever the player's state is read (see redraw).
	playing  *ui.Signal[bool]
	quitting bool

	settings    settings
	settingsWin *mygo.Window
	cacheUsed   int64 // the bytes the song cache takes, -1 until measured
	updates     bool  // the update plugin is used (useUpdater)

	restored     bool   // playback picked up where it was left
	savedSession string // the session as last kept
	sessionDue   bool   // a save of the session is due
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn.
func (a *app) post(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		fn()
		a.touch()
		a.redraw()
	})
}

// touch says what the pages show has changed: a page arrived, a tab was
// switched, a filter typed. The views build a page's body again to show it,
// as the 1.0 view itself runs once.
// touchNav says the listener's playlists have changed: one renamed, made,
// deleted, kept or let go. The sidebar builds its lists again to show it.
func (a *app) touchNav() {
	if a.navSig == nil {
		return
	}
	a.navSig.Set(a.navSig.Peek() + 1)
}

func (a *app) touch() {
	if a.dataSig == nil {
		return
	}
	a.dataSig.Set(a.dataSig.Peek() + 1)
}

// shellKey is what the window's own parts are built for: who is signed in, and
// what plays.
type shellKey struct{ shell int }

func (a *app) shellKey() shellKey { return shellKey{a.shellSig.Get()} }

// touchShell says what the window holds outside the page has changed: who is
// signed in, or what plays. The sidebar's foot builds again to show it. It sits
// outside the page, so touch — which builds the page again — leaves it as it
// was: the account that arrives a moment after the window opened was the one
// thing missing from a sidebar already built for nobody.
func (a *app) touchShell() {
	if a.shellSig == nil {
		return
	}
	a.shellSig.Set(a.shellSig.Peek() + 1)
}

// playingTrack is what plays, read as the window's own parts read it. A page
// is not made again when the song changes — the player says so through
// touchShell, which the page does not follow — so what a row of a list marks
// as playing has to read the signal itself, or it goes on marking the song
// the page was built with.
func (a *app) playingTrack() *netease.Track {
	if a.shellSig != nil {
		a.shellSig.Get()
	}
	return a.pl.Current()
}

func (a *app) redraw() {
	// The player tells nobody when its state changes: the app reads it
	// whenever it draws, and the views follow the copy here.
	if a.pl != nil && a.playing != nil {
		a.playing.Set(a.pl.Playing())
	}
	if a.win != nil {
		a.win.Invalidate()
	}
	if a.notch != nil && a.notch.win != nil {
		a.notch.win.Invalidate()
	}
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// initSignals makes what the view reads as it changes: the 1.0 view runs
// once, so everything it shows that moves is held by a signal or a scroll
// state the app owns, and outlives a page: a page shown again finds the row
// and the scroll it left. Tests make them too, as they build the app by hand.
func (a *app) initSignals() {
	a.trackList = ui.NewScrollState()
	a.pageScroll = ui.NewScrollState()
	a.navScroll = ui.NewScrollState()
	a.dlList = ui.NewScrollState()
	a.lyricScroll = ui.NewScrollState()
	a.refresh = ui.NewSignal(false)
	a.pageSig = ui.NewSignal(route{})
	a.dataSig = ui.NewSignal(0)
	a.shellSig = ui.NewSignal(0)
	// likeSig says a heart's state changed, for the hearts to be made again
	// rather than the page around them (likedNow, likeChanged).
	a.likeSig = ui.NewSignal(0)
	a.navSig = ui.NewSignal(0)
	a.suggestSig = ui.NewSignal(0)
	a.toastSig = ui.NewSignal("")
	a.edgeTop, a.edgeBottom = ui.NewSignal(false), ui.NewSignal(false)
	a.npSig = ui.NewSignal(npPhase{settled: true})
	a.npPaneSig = ui.NewSignal(paneLyrics)
	a.npPager = ui.NewSignal(0)
	a.npQueueOpen = ui.NewSignal(false)
	a.npCommentsOpen = ui.NewSignal(false)
	a.npPaneTop = ui.NewSignal(float32(0))
	a.localFilter = ui.NewSignal("")
	a.cloudFilter = ui.NewSignal("")
	a.searchFilterOpen = ui.NewSignal(false)
	a.live.draft = ui.NewSignal("")
	a.live.focus = ui.NewSignal(int64(0))
	a.query = ui.NewSignal("")
	a.songSheet.open = ui.NewSignal(false)
	a.songSheet.askPlaylist = ui.NewSignal(false)
	a.songSheet.subOpen = ui.NewSignal(false)
	a.histSheet.open = ui.NewSignal(false)
	a.stageMenuOpen = ui.NewSignal(false)
	a.npZoom = ui.NewSignal(mobile.Zoom{})
	a.npTick = ui.NewSignal(0)
	a.lyricCur = ui.NewSignal(-1)
	a.playing = ui.NewSignal(false)
	a.volume = ui.NewSignal(float64(0))
	a.volumeOpen = ui.NewSignal(false)
	a.videoFullSig = ui.NewSignal(false)
	a.videoCtrl = ui.NewSignal(true)
	a.videoNote = ui.NewSignal("")
	a.accountOpen = ui.NewSignal(false)
	a.tick = ui.NewSignal(int64(0))
}

// Run runs the app until it quits.
func Run() error {
	a := &app{
		playlists:   map[int64]*netease.Playlist{},
		loadingPl:   map[int64]bool{},
		plErr:       map[int64]string{},
		artists:     map[int64]*artistData{},
		albums:      map[int64]*albumData{},
		users:       map[int64]*userData{},
		podcasts:    map[int64]*podcastData{},
		podcastTab:  &podcastTab{},
		searches:    map[route]*searchData{},
		selected:    map[int64]*netease.Track{},
		rankVols:    map[int64][]netease.RankVol{},
		rankVolAt:   map[int64]int64{},
		rankVolPl:   map[int64]*netease.Playlist{},
		rankVolBusy: map[int64]bool{},
		lyricAt:     -1,
		queueAt:     -1,
		cacheUsed:   -1,
		pageStates:  map[route]pageState{},
		phone:       runtime.GOOS == "ios" || runtime.GOOS == "android",
	}
	a.initSignals()
	moveOldData()
	a.useUpdater()
	mygo.App.WhenReady(func() {
		a.settings = loadSettings()
		a.settings.applyAppearance()
		a.wireLocalSidecars()
		a.recent = loadRecent()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.pl = player.New(a.post)
		a.pl.Quality = func() string { return a.settings.Quality }
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Cache = newSongCache(a.settings.CacheMB)
		a.pl.Changed = func() {
			a.keepSession()
			a.syncCaptions()
			a.notePlay()
			// The bar along the bottom and the sidebar's card say what plays:
			// they are outside the page, so only this tells them.
			a.touchShell()
		}
		a.volume.Set(a.settings.Volume)
		a.pl.SetVolume(a.settings.Volume)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             mygo.VibrancySidebar,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
		})
		a.setMenu()
		a.boot()
		// The notch player is macOS's, over its menu bar: elsewhere it would
		// hang at the top of the screen as a black box.
		if runtime.GOOS == "darwin" {
			a.notch = newNotch(a)
		}
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.win.OnShow(a.syncDock)
		a.win.OnHide(a.syncDock)
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(a.freshenHome)
		a.applyTray()
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			if runtime.GOOS == "darwin" || a.tray != nil {
				a.win.Hide()
			} else {
				mygo.App.Quit()
			}
		})
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		a.settings.Volume = a.volume.Peek()
		a.settings.save()
		a.saveSession()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	return mygo.App.Run()
}

// showToast shows the message the app just set, once.
func (a *app) showToast() {
	if a.toastSig != nil {
		a.toastSig.Set(a.toast)
	}
}
