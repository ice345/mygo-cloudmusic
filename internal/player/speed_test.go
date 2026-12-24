package player

import (
	"testing"
	"time"

	"netease-music-mygo/internal/music"
)

// What plays changes speed at once, keeping its pitch, and goes back to
// playing as recorded, unstretched; Rate is what is timed by it.
func TestSpeedAppliesToWhatPlays(t *testing.T) {
	_, p := posted()
	defer p.out.Close()
	speed := 1.5
	p.Speed = func(*music.Track) float64 { return speed }
	p.ApplySpeed()
	if p.out.Speed() != 1.5 || !p.out.PreservesPitch() || p.Rate() != 1.5 {
		t.Errorf("plays at %v, its pitch kept %v", p.out.Speed(), p.out.PreservesPitch())
	}
	speed = 1
	p.ApplySpeed()
	if p.out.Speed() != 1 || p.out.PreservesPitch() {
		t.Errorf("back at %v, stretched %v", p.out.Speed(), p.out.PreservesPitch())
	}
}

// Skips pressed one after another add up, though the first has not landed,
// and stop at either end.
func TestSkipsAddUp(t *testing.T) {
	_, p := posted()
	defer p.out.Close()
	p.Seek(100 * time.Second)
	p.Skip(30 * time.Second)
	p.Skip(30 * time.Second)
	if got := p.Position(); got != 160*time.Second {
		t.Errorf("two skips went to %v", got)
	}
	p.Skip(-10 * time.Minute)
	if got := p.Position(); got != 0 {
		t.Errorf("back past the start: %v", got)
	}
	p.Skip(time.Hour)
	if got := p.Position(); got != 10*time.Minute {
		t.Errorf("forward past the end: %v", got)
	}
}
