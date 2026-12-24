package app

import (
	"net/url"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/plugin"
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
	// pageBrowse is a page a plugin makes up: its Home where the route's id
	// is empty, or the Browse page the id names.
	pageBrowse
)

type route struct {
	page pageKind
	// source and id are the source, and the ID at it, of the playlist,
	// artist, album, user or podcast the page shows: IDs mean something only
	// at their own source.
	source, id string
	// query and kind are what a search page searched for.
	query string
	kind  music.SearchKind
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

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	account      *music.Account     // who is signed in to NetEase, or nil
	mine, saved  []music.Playlist   // the listener's playlists: made, and saved
	savingPl     map[string]bool    // the playlists whose saving or its end is on its way
	recPlaylists []netease.Playlist // the day's playlists picked for the listener
	login        loginState
	accountOpen  bool              // the dropdown of the account row shows
	naming       nameDialog        // the name of a playlist asked for
	deleting     deleteDialog      // whether to delete a playlist, asked
	liked        map[trackKey]bool // the songs and episodes the listener likes, once known
	toast        string            // a message to show once
	sleep        sleepTimer        // when the music stops by itself
	afterView    func()            // what waits for the frame to be drawn
	picked       pickedUp          // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	// likeAsked holds the tracks whose likes were asked of their source.
	likeAsked map[trackKey]bool

	daily       []netease.Track
	dailySpin   spinState // the record on the daily card
	dailyBars   barState  // the bars on its play button
	featured    []netease.Playlist
	charts      []netease.Playlist
	homeErr     string
	homeLoading bool
	homeAt      time.Time // when what the home page shows was asked for

	playlists  map[pageKey]*music.Playlist
	loadingPl  map[pageKey]bool
	plErr      map[pageKey]string
	artists    map[pageKey]*artistData
	artistTab  int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums     map[pageKey]*albumData
	users      map[int64]*userData
	podcasts   map[pageKey]*podcastData
	podcastTab *podcastTab // the podcasts tab's lists
	trackList  ui.ListState
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	navScroll  ui.ScrollState
	scrolled   route // the page trackList and pageScroll are of

	mineCollapsed, savedCollapsed bool

	query       string
	searchBox   ui.Handle
	searches    map[route]*searchData // the results of each search, by its page
	searched    route                 // the search last shown, which the sidebar goes back to
	suggestions suggestState          // what the search field's query may be after

	nowPlaying  bool
	npOpen      bool      // Now Playing as it last showed: open or not
	npChangedAt time.Time // when it last opened or closed
	npPane      int       // paneLyrics, paneQueue, paneStage, paneComments, paneProgram or paneCaptions
	npPaneTop   float32   // how far the cover beside the pane starts below its top
	npPaneW     float32   // how wide the pane is
	lyricScroll ui.ScrollState
	lyricGlide  lyricGlide
	lyricAt     int
	lyricTrack  trackKey
	// lyricRows are the rows last laid out under the lines. When they
	// change, lyricPin is where the line sung sat, and lyricReaim counts
	// the frames waited until the new layout can be told from that.
	lyricRows   lyricRows
	lyricPin    float32
	lyricPinOn  bool
	lyricReaim  int
	lyricBreaks listBreaks
	queueList   ui.ListState
	queueAt     int // the row of the queue pane last scrolled to, -1 while it is hidden
	comments    commentState
	tabCount    rollState // the count on the comments' tab, as it rolls

	fmMode        int    // the FM mode chosen, in fmModes
	radioStarting string // the radio asked for its first songs, or ""

	scrub      float64
	scrubbing  bool
	volume     float64
	volumeOpen bool // the volume popover of the player bar shows
	mutedFrom  float64

	rowBars barState
	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	backdropCache         backdropCache // the backdrop of Now Playing, as last painted
	npArt                 *artwork      // the cover whose colors Now Playing shows
	npCoverState          coverState    // the cover of Now Playing, as it is tilted and flicked
	wallState             wallState     // the wall of the queue's covers, as it is dragged
	quiet                 quietState    // the quiet parts of the song playing, for its hot comments
	captions              captionState  // the episode playing's captions, and the model that writes them
	sig                   playerSig
	quitting              bool

	settings    settings
	settingsWin *mygo.Window
	cacheUsed   int64 // the bytes the song cache takes, -1 until measured
	updates     bool  // the update plugin is used (useUpdater)

	restored     bool   // playback picked up where it was left
	savedSession string // the session as last kept
	sessionDue   bool   // a save of the session is due

	// onPost, set by tests, hears what is posted where there is no window.
	onPost func(func())

	// sources are the sources of music there are, by ID.
	sources map[string]music.Source
	// plugins are those of the sources that are plugins, as found, and
	// headers answers what their requestHeaders say for a picture.
	plugins []*plugin.Plugin
	headers *headerPlugins
	// settingEdits are the listener's edits of sources' settings, by source
	// and key; granting asks whether a plugin may start programs; sourceErr
	// says what went wrong with a plugin's own choices, by source.
	installer pluginInstaller
	// ready says the window is up for links, and links are those that came before.
	ready bool
	links []string
	// opening is the files the app was asked to play: see localfiles.go.
	opening fileOpening
	states  map[string]*sourceState
	// active is the ID of the plugin whose music the app shows, or empty for
	// NetEase's; sourcesOpen is the switcher's list showing; browses are the
	// pages plugins make up, by source and page.
	active       string
	sourcesOpen  bool
	browses      map[pageKey]*browseData
	settingEdits map[string]*settingEdit
	granting     grantDialog
	sourceErr    map[string]string
}

// post runs fn on the main thread and redraws both windows. Without a
// window, as in tests, it drops fn, unless a test says where it goes.
func (a *app) post(fn func()) {
	if a.win == nil {
		if a.onPost != nil {
			a.onPost(fn)
		}
		return
	}
	a.win.Update(func() {
		fn()
		a.redraw()
	})
}

func (a *app) redraw() {
	if a.win != nil {
		a.win.Invalidate()
	}
	// What lands off the main thread may be what the settings show.
	if a.settingsWin != nil {
		a.settingsWin.Invalidate()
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

// Run runs the app until it quits.
func Run() error {
	// Opening the app again shows the running one's window: Linux and
	// Windows would start another, with a second tray icon. Asked before
	// anything else, so the second one touches no data on its way out.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	a := &app{
		playlists:  map[pageKey]*music.Playlist{},
		loadingPl:  map[pageKey]bool{},
		plErr:      map[pageKey]string{},
		artists:    map[pageKey]*artistData{},
		albums:     map[pageKey]*albumData{},
		users:      map[int64]*userData{},
		podcasts:   map[pageKey]*podcastData{},
		podcastTab: &podcastTab{},
		searches:   map[route]*searchData{},
		sources:    map[string]music.Source{netease.SourceID: netease.Source{}, local.SourceID: local.Source{}},
		lyricAt:    -1,
		queueAt:    -1,
		cacheUsed:  -1,
	}
	moveOldData()
	a.useUpdater()
	mygo.App.WhenReady(func() {
		// Before the player, which asks the sources for what it plays.
		plugin.SetAppVersion(mygo.App.Version())
		plugin.SetOpenURL(mygo.Shell.OpenExternal)
		plugin.SetWebSignIn(a.showWebSignIn)
		music.ImageHeaders = func(u *url.URL) map[string]string { return a.headers.image(u) }
		music.Embedded = local.Cover
		if code, data, ok := pluginDirs(); ok {
			a.usePlugins(code, data)
		}
		a.settings = loadSettings()
		a.settings.applyAppearance()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.pl = player.New(a.post)
		a.pl.Source = a.source
		a.pl.Quality = func() string { return a.settings.Quality }
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Speed = a.speedOf
		a.pl.Cache = newSongCache(a.settings.CacheMB)
		a.pl.Changed = func() {
			a.keepSession()
			a.syncCaptions()
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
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
		a.windowUp()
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
		a.settings.Volume = a.volume
		a.settings.save()
		a.saveSession()
		if write := a.transcriptWrite(); write != nil {
			write()
		}
		// The programs a plugin started end with the app.
		a.closePlugins()
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	// Before Run, so that they get the link or the files the app was started
	// with.
	mygo.App.OnOpenURL(a.linkOpened)
	mygo.App.OnOpenFile(a.fileOpened)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	mygo.App.OnSecondInstance(func([]string, string) { a.showMain() })
	return mygo.App.Run()
}
