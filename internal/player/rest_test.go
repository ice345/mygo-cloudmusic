package player

import (
	"testing"
	"time"

	"netease-music-mygo/internal/music"
)

// Resting fades out, then pauses where it was, and playing again is as loud
// as ever; pausing or playing meanwhile is the listener's, and it doesn't
// pause what they went on with.
func TestRestFadesOutAndPauses(t *testing.T) {
	ch, p := posted()
	defer p.out.Close()
	p.Rest(60 * time.Millisecond)
	if !p.Playing() || !p.out.Playing() {
		t.Fatal("stopped at once")
	}
	next(t, ch)
	if p.Playing() || p.out.Playing() || !p.fade.silent() {
		t.Fatalf("after resting: wants to play %v, plays %v", p.Playing(), p.out.Playing())
	}
	p.TogglePlay()
	p.fade.mu.Lock()
	to := p.fade.to
	p.fade.mu.Unlock()
	if !p.out.Playing() || to != 1 {
		t.Errorf("playing again: %v, fading to %v", p.out.Playing(), to)
	}

	p.Rest(60 * time.Millisecond)
	p.TogglePlay()
	p.TogglePlay()
	runFor(ch, 120*time.Millisecond)
	if !p.Playing() || !p.out.Playing() {
		t.Error("paused what the listener went on with")
	}
	p.repeat = RepeatOne
	p.ended()
	if !p.Playing() {
		t.Error("stopped at the end of what the listener went on with")
	}
}

// At the end of the song asked for, playback stops with the next one ready,
// not playing, once: the song after that goes on as before.
func TestStopAfterTheSong(t *testing.T) {
	p, settle, _ := offline(t, func(string, string) (*music.Stream, error) { return nil, dialError() })
	p.load(0)
	settle()
	p.playing = true
	p.StopAfter(true)
	p.ended()
	if got := upNext(p); got != "1 [2] 3" || p.Playing() || p.StopsAfter() {
		t.Fatalf("%s, playing %v, still to stop %v", got, p.Playing(), p.StopsAfter())
	}
	settle()
	p.playing = true
	p.ended()
	if got := upNext(p); got != "1 2 [3]" || !p.Playing() {
		t.Fatalf("the one after: %s, playing %v", got, p.Playing())
	}
	settle()
	// At the queue's end there is no next: it stays, stopped.
	p.playing = true
	p.StopAfter(true)
	p.ended()
	if got := upNext(p); got != "1 2 [3]" || p.Playing() || p.Loading() {
		t.Errorf("the last: %s, playing %v", got, p.Playing())
	}
}
