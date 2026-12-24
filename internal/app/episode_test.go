package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// An episode's controls skip in place of shuffling, and its speed, chosen
// from the menu, is kept and is for episodes alone: a song after it plays as
// it was recorded, with its own controls.
func TestEpisodeControls(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.pl.Speed = a.speedOf
	episode := music.Track{ID: "e1", ShowID: "p1", Name: "第一期", Duration: 600000}
	song := music.Track{ID: "s1", Name: "宝船", Duration: 200000}
	a.pl.Cue([]music.Track{episode, song})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	for _, label := range []string{"前进 30 秒", "前进 30 秒", "后退 15 秒"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if got := a.pl.Position(); got != 45*time.Second {
		t.Errorf("skipped to %v", got)
	}
	if err := tt.Click("播放速度"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("1.5×"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	var kept settings
	if b, err := os.ReadFile(a.settings.path); err != nil || json.Unmarshal(b, &kept) != nil {
		t.Fatal("the speed is not kept", err)
	}
	if a.pl.Rate() != 1.5 || kept.EpisodeSpeed != 1.5 {
		t.Errorf("plays at %v, kept %v", a.pl.Rate(), kept.EpisodeSpeed)
	}
	if got := a.heardIn(3 * time.Second); got != 2*time.Second {
		t.Errorf("3 s last %v at 1.5×", got)
	}

	a.pl.Cue([]music.Track{song})
	tt.Frame()
	if a.pl.Rate() != 1 {
		t.Errorf("a song plays at %v", a.pl.Rate())
	}
	if _, ok := tt.Find("播放速度"); ok {
		t.Error("a song has a speed to choose")
	}
	if err := tt.Click("随机播放"); err != nil {
		t.Error(err)
	}
}
