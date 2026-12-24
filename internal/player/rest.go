package player

import "time"

// Rest pauses, fading out over d, long enough to fall asleep to rather than
// wake at. The song ending first ends it there. Anything the listener does to
// what plays meanwhile takes over.
func (p *Player) Rest(d time.Duration) {
	p.stopAfter = false
	if !p.playing {
		return
	}
	if p.out == nil {
		// Still loading: it doesn't start.
		p.playing = false
		p.sync()
		return
	}
	p.resting = true
	out := p.out
	p.fade.fade(0, d, func() {
		p.post(func() {
			if p.resting && p.out == out {
				p.resting, p.playing = false, false
				out.Pause()
				p.sync()
			}
		})
	})
}

// StopAfter sets whether playback stops once the track playing ends.
func (p *Player) StopAfter(on bool) { p.stopAfter = on }

// StopsAfter reports whether playback stops once the track playing ends.
func (p *Player) StopsAfter() bool { return p.stopAfter }

// rested stops at the end of a track, as Rest or StopAfter asked: the next is
// ready, for the listener to go on with, but for one that repeats.
func (p *Player) rested() {
	p.resting, p.stopAfter = false, false
	next := p.at + 1
	if next >= len(p.order) && p.repeat == RepeatAll {
		next = 0
	}
	if p.repeat != RepeatOne && next < len(p.order) {
		p.loadSkipping(next, 0, false, 0)
		return
	}
	p.playing = false
	p.sync()
}
