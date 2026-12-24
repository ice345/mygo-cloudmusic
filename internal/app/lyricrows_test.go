package app

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/linebreak"
	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// A line too wide for the 歌词 list breaks between phrases, at the same
// places before and while it is sung, for its rows not to jump as it lights;
// and again as the window gets wider. It broke wherever it ran out of room.
func TestListLinesBreakBetweenPhrases(t *testing.T) {
	const text = "あの頃のわたしたちは終わらない放課後を歩いていた"
	line := func(at time.Duration) lyrics.Line {
		l := lyrics.Line{At: at, End: at + 8*time.Second, Text: text, Lang: "ja", Timed: true}
		for i, r := range []rune(text) {
			start := at + time.Duration(i)*300*time.Millisecond
			l.Words = append(l.Words, lyrics.Word{Text: string(r), Start: start, End: start + 300*time.Millisecond})
		}
		return l
	}
	lines := []lyrics.Line{line(10 * time.Second), line(20 * time.Second)}
	lines[1].Text = strings.Replace(text, "あの", "その", 1)
	lines[1].Words[0].Text = "そ"
	a := newTestApp()
	a.settings = defaultSettings()
	a.cue([]netease.Track{{ID: 3, Name: "歌", Artists: []netease.Artist{{Name: "誰"}}, Duration: 60000}})
	a.pl.SetLyrics(lines)
	a.nowPlaying, a.npPane = true, paneLyrics
	a.pl.Hold(12 * time.Second)
	tt := ui.NewTester(a.view, 900, 700)
	tt.Advance(2 * time.Second)

	starts := a.lyricBreaks.starts[0]
	if len(starts) == 0 {
		t.Fatal("the line fits: the test's window is too wide")
	}
	phrase, at := map[int]bool{}, 0
	for _, p := range linebreak.Phrases(text, "ja") {
		phrase[at] = true
		at += len(p)
	}
	for _, s := range starts {
		if !phrase[s] {
			t.Errorf("a row starts inside a phrase, at %q", text[s:])
		}
	}
	sung, ok := tt.Find(lines[0].Text)
	waiting, ok2 := tt.Find(lines[1].Text)
	if !ok || !ok2 {
		t.Fatal("a line is not shown")
	}
	// The one waiting is drawn a little smaller, not in fewer rows.
	if ratio := waiting.H / sung.H; ratio < 0.92 || ratio > 1.01 {
		t.Errorf("sung, it is %.0f high; waiting, %.0f", sung.H, waiting.H)
	}
	for _, l := range lines {
		if rows := brokenAt(l.Text, starts); !tt.HasText(rows) {
			t.Errorf("not in the rows %q", rows)
		}
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "lyric-rows.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, tt.Image())
	}
	wide := ui.NewTester(a.view, 1900, 900)
	wide.Advance(2 * time.Second)
	if starts := a.lyricBreaks.starts[0]; len(starts) != 0 {
		t.Errorf("with room for it, it still breaks at %v", starts)
	}
}
