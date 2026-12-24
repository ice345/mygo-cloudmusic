package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// queueApp shows the queue pane over four songs, the first playing.
func queueApp(t *testing.T) (*app, *ui.Tester, func() string) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	var tracks []netease.Track
	for i, name := range []string{"甲", "乙", "丙", "丁"} {
		tracks = append(tracks, netease.Track{ID: int64(i + 1), Name: name, Artists: []netease.Artist{{Name: "誰"}}, Duration: 200000})
	}
	a.cue(tracks)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	return a, tt, func() string {
		names := ""
		order, _ := a.pl.PlayOrder()
		for _, i := range order {
			names += a.queued()[i].Name
		}
		return names
	}
}

// A row of the queue dragged below another goes there; its cross and its
// menu take it out, or play it next; and clearing leaves what plays.
func TestEditTheQueuePane(t *testing.T) {
	a, tt, names := queueApp(t)
	row := func(name string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("no row of %s", name)
		}
		return r
	}
	from, to := row("乙"), row("丁")
	tt.Press(from.X+80, from.Y+from.H/2)
	tt.Move(from.X+80, from.Y+from.H/2+10)
	tt.Move(to.X+80, to.Y+to.H-2)
	tt.Release(to.X+80, to.Y+to.H-2)
	tt.Frame()
	if got := names(); got != "甲丙丁乙" {
		t.Fatalf("dragged to the end: %s", got)
	}
	r := row("丙")
	tt.Move(r.X+80, r.Y+r.H/2)
	tt.Frame()
	if err := tt.Click("从队列中移除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := names(); got != "甲丁乙" {
		t.Fatalf("丙 taken out: %s", got)
	}
	if a.current().Name != "甲" {
		t.Errorf("its cross played %s", a.current().Name)
	}
	if err := tt.RightClick("乙"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("下一首播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := names(); got != "甲乙丁" {
		t.Fatalf("乙 next: %s", got)
	}
	if err := tt.Click("清空待播"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := names(); got != "甲" {
		t.Errorf("cleared: %s", got)
	}
	// The only one leaves nothing to show: Now Playing goes with it.
	a.unqueue(0)
	tt.Advance(time.Second)
	if a.current() != nil || a.nowPlaying {
		t.Errorf("the last out, but %v plays, shown %v", a.current(), a.nowPlaying)
	}
}
