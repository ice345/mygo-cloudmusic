package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"netease-music-mygo/internal/music"
)

const libraryManifest = `{"id":"x","name":"测试音源","navigation":[
	{"builtin":"home"},{"builtin":"liked"},{"builtin":"savedAlbums"},{"builtin":"stations"},{"builtin":"shows"}]}`

// The plugin's liked songs come in two pages, and need a sign-in; it has no
// shows, and its station gives two songs at a time.
const libraryJS = `
let signed = false, n = 0;
const song = (id) => ({ id, name: "歌" + id, duration: 200000 });
export function home() { return { title: "主页", sections: [{ title: "随便听听", stations: [{ id: "a:b", name: "夜里" }] }] }; }
export function account() { return signed ? { id: "u", name: "听众" } : null; }
export function signIn() { signed = true; return { id: "u", name: "听众" }; }
export function liked({ offset }) {
  if (!signed) { const e = new Error("请先登录"); e.code = "signIn"; throw e; }
  return offset > 0 ? { tracks: [song("3")] } : { tracks: [song("1"), song("2")], more: true };
}
export function savedAlbums() { return { albums: [{ id: "al", name: "专辑甲" }] }; }
export function stations() { return [{ id: "a:b", name: "夜里", description: "安静的歌" }]; }
export function stationNext({ id }) { return id === "a:b" ? [song("s" + n++), song("s" + n++)] : []; }
export function suggest({ query }) { return [query, query + "的歌", query + "的歌", "另一首"]; }
export function search({ query }) { return { tracks: [], total: 0 }; }
`

// landUntil lets in what the app posts until done says so.
func landUntil(t *testing.T, landed chan func(), what string, done func() bool) {
	t.Helper()
	for !done() {
		wait(t, landed, what)()
	}
}

// A plugin's sidebar has the entries its manifest names and it can fill, and
// not the others. Its liked songs, asked for before a sign-in, say to sign in,
// and come once the listener has, a page after another; its albums open too.
func TestPluginLibraryPages(t *testing.T) {
	a, tt, landed := switcherApp(t, libraryManifest, libraryJS)
	chooseInSwitcher(t, tt, "网易云音乐", "测试音源")
	page := func() *browseData { return a.browses[a.route.key()] }
	came := func() bool { return page() != nil && !page().loading }
	landUntil(t, landed, "the plugin's home", came)
	tt.Frame()
	if tt.HasText("播客") {
		t.Error("an entry for podcasts of a plugin that has none")
	}

	if err := tt.Click("喜欢的音乐"); err != nil {
		t.Fatal(err)
	}
	landUntil(t, landed, "the liked songs", came)
	if page().need != music.ErrSignIn {
		t.Fatalf("before a sign-in: %q", page().err)
	}
	src := a.source("x")
	who, err := src.SignIn()
	if err != nil {
		t.Fatal(err)
	}
	a.pluginSignedIn("x", who)
	landUntil(t, landed, "the liked songs, signed in", func() bool { return came() && page().page != nil })
	// The page's foot is in view: it asks for the rest by itself.
	tt.Advance(100 * time.Millisecond)
	landUntil(t, landed, "the second page", func() bool { tt.Frame(); return len(page().page.Sections[0].Tracks) == 3 })
	tt.Advance(100 * time.Millisecond)
	if page().foot.more || page().foot.loading {
		t.Error("there is more after the last page")
	}
	if !tt.HasText("歌3") {
		t.Errorf("the second page is not shown: %v", tt.Texts())
	}

	if err := tt.Click("收藏的专辑"); err != nil {
		t.Fatal(err)
	}
	landUntil(t, landed, "the albums", came)
	tt.Frame()
	if !tt.HasText("专辑甲") {
		t.Errorf("no album: %v", tt.Texts())
	}
}

// A station on any page of a plugin's plays on without end with what the
// plugin gives next, under its own name, also after the session comes back.
func TestPluginStationPlays(t *testing.T) {
	a, tt, landed := switcherApp(t, libraryManifest, libraryJS)
	chooseInSwitcher(t, tt, "网易云音乐", "测试音源")
	landUntil(t, landed, "the plugin's home", func() bool { d := a.browses[a.route.key()]; return d != nil && !d.loading })
	tt.Frame()
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "station.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, tt.Image())
	}
	if err := tt.Click("夜里"); err != nil {
		t.Fatal(err)
	}
	// The first two, then two more as the queue nears its end.
	landUntil(t, landed, "the station's songs", func() bool { return len(a.queued()) >= 4 })
	if cur := a.current(); cur == nil || cur.ID != "s0" || cur.Source != "x" {
		t.Fatalf("plays %+v", cur)
	}
	radio := a.pl.Radio()
	if got := radioLabel(radio); got != "夜里" {
		t.Errorf("the radio is called %q", got)
	}
	// Its name is all a session keeps of it.
	got := make(chan []music.Track, 1)
	a.radioFeed(radio)(func(more []music.Track) { got <- more })
	landUntil(t, landed, "more of the station", func() bool { return len(got) > 0 })
	if more := <-got; len(more) != 2 {
		t.Errorf("brought back, it gives %v", more)
	}
	a.exitRadio()
	if !strings.Contains(a.toast, "夜里") {
		t.Errorf("left, it says %q", a.toast)
	}
}

// Typing a search at a plugin offers the words it suggests, each once and
// without the query itself, and choosing one searches the plugin for it.
func TestPluginSuggestsSearches(t *testing.T) {
	a, tt, landed := switcherApp(t, libraryManifest, libraryJS)
	chooseInSwitcher(t, tt, "网易云音乐", "测试音源")
	a.suggest("夜")
	landUntil(t, landed, "the suggestions", func() bool { return a.suggestions.query == "夜" && !a.suggestions.loading })
	var names []string
	for _, s := range a.suggestions.items {
		names = append(names, s.name)
	}
	if got := strings.Join(names, ","); got != "夜的歌,另一首" {
		t.Fatalf("suggests %s", got)
	}
	a.choose(a.suggestions.items[0].key, "夜")
	want := route{page: pageSearch, source: "x", query: "夜的歌", kind: music.SearchTracks}
	if a.route != want {
		t.Errorf("went to %+v", a.route)
	}
}
