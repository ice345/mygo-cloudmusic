package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The music stops when the last time chosen comes, not one chosen before it
// or called off, and choosing to stop after the song takes the time's place.
func TestSleepTimer(t *testing.T) {
	var due []func()
	var after []time.Duration
	defer func(f func(time.Duration, func())) { mainAfter = f }(mainAfter)
	mainAfter = func(d time.Duration, fn func()) { after, due = append(after, d), append(due, fn) }

	a := newTestApp()
	a.settings = defaultSettings()
	a.cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	defer out.Close()
	a.pl.Attach(out)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)

	choose := func(item string) {
		t.Helper()
		if err := tt.Click("定时停止播放"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	a.sleepIn(15)
	tt.Frame()
	choose("30 分钟后")
	if !slices.Equal(after, []time.Duration{15 * time.Minute, 30 * time.Minute}) {
		t.Fatalf("due after %v", after)
	}
	due[0]()
	if a.sleep.minutes != 30 {
		t.Error("the time chosen first came")
	}
	choose("播完这首后")
	due[1]()
	if !a.pl.StopsAfter() || !a.sleep.at.IsZero() {
		t.Errorf("after the song: %v, at %v", a.pl.StopsAfter(), a.sleep.at)
	}
	choose("不自动停止")
	if a.sleeping() != "" {
		t.Errorf("called off, but %s", a.sleeping())
	}
	if _, ok := tt.Find("定时停止播放"); ok {
		t.Error("a moon with nothing to say")
	}
	a.sleepIn(45)
	due[2]()
	if a.sleeping() != "" {
		t.Errorf("came, but still %s", a.sleeping())
	}
}
