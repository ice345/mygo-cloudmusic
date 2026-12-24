package player

import (
	"time"

	"github.com/egoist/mygo"
)

// Rate is how fast the current track plays, 1 as it was recorded: Speed's
// answer.
func (p *Player) Rate() float64 {
	if p.Speed == nil || p.track == nil {
		return 1
	}
	if r := p.Speed(p.track); r > 0 {
		return r
	}
	return 1
}

// ApplySpeed plays on at the speed the settings say now.
func (p *Player) ApplySpeed() {
	p.setSpeed()
	p.sync()
}

// setSpeed gives what plays its speed, its voices at the pitch they were
// recorded at.
func (p *Player) setSpeed() {
	if p.out == nil {
		return
	}
	r := p.Rate()
	p.out.SetSpeed(r).SetPreservesPitch(r != 1)
}

// Skip moves by d from where playback is, or, before it, is going: skips
// pressed quickly add up. Past the end is the end.
func (p *Player) Skip(d time.Duration) {
	if p.track == nil {
		return
	}
	to := max(0, p.Position()+d)
	if end := p.Duration(); end > 0 {
		to = min(to, end)
	}
	p.Seek(to)
}

// resyncEvery is how often the system is told where playback is while it
// isn't at the speed it was recorded at.
const resyncEvery = 5 * time.Second

// keepSynced tells the system where playback is every while: told once, it
// goes on counting by itself, at a speed of 1.
func (p *Player) keepSynced() {
	if p.resyncing || !p.playing || p.Rate() == 1 {
		return
	}
	p.resyncing = true
	time.AfterFunc(resyncEvery, func() {
		p.post(func() {
			p.resyncing = false
			if p.playing && p.track != nil {
				mygo.NowPlaying.SetPlayback(mygo.PlaybackPlaying, p.Position())
				p.keepSynced()
			}
		})
	})
}
