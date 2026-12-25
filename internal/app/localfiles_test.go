package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/netease"
)

// localApp is an app that plays files, what it posts waiting in landed, and
// what it does after a while in due.
func localApp(t *testing.T) (a *app, landed chan func(), due *[]func()) {
	t.Helper()
	a = newTestApp()
	a.settings = defaultSettings()
	a.sources[local.SourceID] = local.Source{}
	landed = make(chan func(), 8)
	a.onPost = func(fn func()) { landed <- fn }
	due = new([]func())
	was := openFilesAfter
	openFilesAfter = func(_ *app, _ time.Duration, fn func()) { *due = append(*due, fn) }
	t.Cleanup(func() { openFilesAfter = was })
	return a, landed, due
}

// sound is the path of one of the local source's test files.
func sound(t *testing.T, name string) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "local", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func queuedFiles(a *app) []string {
	var names []string
	for _, tr := range a.queued() {
		names = append(names, filepath.Base(tr.ID))
	}
	return names
}

// Files opened with the app before its window is up, each told of on its own,
// play together once it is, and what was left the last time doesn't come
// back, which it would when the listener's session does, before or after.
func TestFilesOpenedAsTheAppStarts(t *testing.T) {
	a, landed, due := localApp(t)
	a.fileOpened(sound(t, "a.ogg"))
	a.fileOpened(sound(t, "a.flac"))
	if len(*due) != 0 {
		t.Fatal("opened before the window was up")
	}
	if !a.restored {
		t.Error("the last session would come back")
	}
	a.linksReady()
	a.openWaiting()
	a.fileOpened(sound(t, "a.m4a"))
	if len(*due) != 1 {
		t.Fatalf("%d openings for files opened together", len(*due))
	}
	(*due)[0]()
	(<-landed)()
	if got, want := queuedFiles(a), []string{"a.flac", "a.m4a", "a.ogg"}; !slices.Equal(got, want) {
		t.Fatalf("queued %v, want %v", got, want)
	}
	if tr := a.current(); tr == nil || tr.Name != "晴天" || tr.Source != local.SourceID {
		t.Errorf("plays %+v", tr)
	}
}

// Files dropped anywhere on the window play, over a page or Now Playing; what
// doesn't play says so and leaves the queue as it was; and of two openings
// the last plays, whichever is read first.
func TestDroppedFilesPlay(t *testing.T) {
	a, landed, _ := localApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.DropFiles(600, 400, sound(t, "a.flac")) {
		t.Fatal("the window takes no files")
	}
	tt.Frame()
	(<-landed)()
	if got := queuedFiles(a); !slices.Equal(got, []string{"a.flac"}) {
		t.Fatalf("queued %v", got)
	}
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt.Advance(time.Second)
	tt.DropFiles(600, 400, sound(t, "local.go"))
	tt.Frame()
	(<-landed)()
	if got := queuedFiles(a); !slices.Equal(got, []string{"a.flac"}) || a.toast == "" {
		t.Errorf("a file that doesn't play: queued %v, says %q", got, a.toast)
	}
	a.playFiles([]string{sound(t, "a.ogg")})
	a.playFiles([]string{sound(t, "a.m4a")})
	first, second := <-landed, <-landed
	for _, land := range []func(){first, second, first} { // in either order
		land()
	}
	if got := queuedFiles(a); !slices.Equal(got, []string{"a.m4a"}) {
		t.Errorf("queued %v, not the last opened", got)
	}
	second()
	if got := queuedFiles(a); !slices.Equal(got, []string{"a.m4a"}) {
		t.Errorf("queued %v, not the last opened", got)
	}
}

// The menu of a song that is a file shows it in the file manager, and has no
// link to copy; NetEase's has its link, and no file.
func TestMenuOfAFile(t *testing.T) {
	shown := ""
	was := showFile
	showFile = func(path string) { shown = path }
	defer func() { showFile = was }()
	a, _, _ := localApp(t)
	path := sound(t, "a.flac")
	a.pl.Cue([]music.Track{{ID: path, Source: local.SourceID, Name: "晴天", Duration: 500}})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	items := tt.Menu()
	if slices.Contains(items, "复制链接") {
		t.Errorf("a file has a link: %v", items)
	}
	// It is named for the file manager of the system.
	showing := func(s string) bool { return strings.HasPrefix(s, "在") && strings.HasSuffix(s, "显示") }
	show := slices.IndexFunc(items, showing)
	if show < 0 {
		t.Fatalf("nothing shows the file: %v", items)
	}
	if err := tt.ChooseMenuItem(items[show]); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if shown != path {
		t.Errorf("%v shows %q", items, shown)
	}
	a.cue([]netease.Track{{ID: 7, Name: "七", Duration: 1000}})
	tt.Frame()
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Contains(got, "复制链接") || slices.ContainsFunc(got, showing) {
		t.Errorf("NetEase's menu is %v", got)
	}
}

// A file has no heart, in the player bar or in Now Playing, and ⌘D says that
// it can't be liked: the heart was there, and answered that something failed.
// NetEase's songs keep theirs.
func TestFilesHaveNoHeart(t *testing.T) {
	file := music.Track{ID: sound(t, "a.flac"), Source: local.SourceID, Name: "晴天", Duration: 500}
	song := music.Track{ID: "7", Source: netease.SourceID, Name: "七", Duration: 1000}
	for _, tr := range []music.Track{file, song} {
		// What shows the player there, by which the heart is looked for.
		for beside, open := range map[string]bool{"打开正在播放": false, "更多": true} {
			a, landed, _ := localApp(t)
			a.pl.Cue([]music.Track{tr})
			a.pl.SetLyrics(nil)
			a.nowPlaying = open
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Advance(time.Second)
			if _, ok := tt.Find(beside); !ok {
				t.Fatalf("%s: no %s", tr.Name, beside)
			}
			if _, heart := tt.Find("喜欢"); heart != (tr.Source == netease.SourceID) {
				t.Errorf("%s has a heart beside %s: %v", tr.Name, beside, heart)
			}
			if tr.Source == netease.SourceID {
				continue
			}
			a.likeCurrent()
			if len(a.liked) != 0 || a.toast != "这首歌不能添加到喜欢" {
				t.Errorf("⌘D on a file liked %v and says %q", a.liked, a.toast)
			}
			select {
			case <-landed:
				t.Error("the source was asked to like a file")
			default:
			}
		}
	}
}
