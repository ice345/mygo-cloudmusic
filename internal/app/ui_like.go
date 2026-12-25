package app

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
	"netease-music-mygo/internal/netease"
)

// likes are the songs and episodes the listener likes, which hearts show
// filled, kept by their source and their ID there: an episode's is
// "<audio>@<program>". A track is in the map once it is known whether it is
// liked, an episode's so, true or false, as NetEase lists no episodes they
// like and each is asked after.

// likeKey names a track in the likes.
func likeKey(tr music.Track) trackKey { return trackKey{tr.Source, tr.ID} }

// A likedLister is a source that lists the songs the listener likes all at
// once, as NetEase does: the hearts of a source that cannot are asked after
// the songs a page shows.
type likedLister interface {
	LikedSongIDs() ([]string, error)
}

// loadLiked loads the listener's liked songs, which NetEase lists at once,
// where asking after each would not do. What is known of episodes stays.
func (a *app) loadLiked(uid int64) {
	src, ok := a.accountSource().(likedLister)
	if !ok {
		return
	}
	go func() {
		ids, err := src.LikedSongIDs()
		a.post(func() {
			if err != nil || a.account == nil || a.uid() != uid {
				return
			}
			liked := make(map[trackKey]bool, len(ids))
			for k, v := range a.liked {
				if strings.Contains(k.id, "@") {
					liked[k] = v
				}
			}
			for _, id := range ids {
				liked[trackKey{netease.SourceID, id}] = true
			}
			a.liked = liked
		})
	}()
}

// canLike reports whether tr's source keeps what the listener likes: files on
// this machine and some plugins don't.
func (a *app) canLike(tr music.Track) bool {
	src := a.source(tr.Source)
	if src == nil {
		return false
	}
	if tr.ShowID != "" {
		return src.Can("likeEpisode")
	}
	return src.Can("like")
}

// toggleLike likes a song or an episode, or unlikes it, at once in the app
// and then with its source, which may refuse: the heart goes back then.
// Signed out, it asks the listener to sign in.
func (a *app) toggleLike(tr music.Track) {
	if !a.signedInTo(tr.Source) {
		a.signInTo(tr.Source)
		return
	}
	key := likeKey(tr)
	like := !a.liked[key]
	episode := tr.ShowID != ""
	a.setLiked(key, like)
	src := a.source(key.source)
	go func() {
		var err error
		switch {
		case src == nil:
			err = music.ErrUnsupported
		case episode:
			err = src.LikeEpisode(key.id, like)
		default:
			err = src.Like(key.id, like)
		}
		a.post(func() {
			if err != nil {
				a.setLiked(key, !like)
				if !a.signInNeeded(key.source, err) {
					a.toast = "操作失败，请稍后再试"
				}
				return
			}
			if episode {
				return
			}
			// The liked songs' playlist changed: load it anew when shown.
			mine, _ := a.listsOf(key.source)
			for _, pl := range *mine {
				if k := (pageKey{pl.Source, pl.ID}); pl.Fixed {
					delete(a.playlists, k)
					if a.route.page == pagePlaylist && a.route.key() == k {
						a.loadPlaylist(k, false)
					}
				}
			}
		})
	}()
}

// isLiked reports whether the listener likes tr, a song or an episode.
func (a *app) isLiked(tr music.Track) bool {
	return a.liked[likeKey(tr)]
}

// likeCurrent likes the song or episode playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	cur := a.pl.Current()
	if cur == nil {
		return
	}
	tr := *cur
	if !a.canLike(tr) {
		a.toast = "这首歌不能添加到喜欢"
		return
	}
	a.toggleLike(tr)
	switch {
	case !a.signedInTo(tr.Source):
		return // asked to sign in
	case !a.isLiked(tr):
		a.toast = "已取消喜欢"
	case tr.ShowID != "":
		a.toast = "已喜欢这期节目"
	default:
		a.toast = "已添加到我喜欢的音乐"
	}
}

// setLiked says the listener likes a track, or doesn't, over what its source
// may still answer of it.
func (a *app) setLiked(key trackKey, like bool) {
	if a.liked == nil {
		a.liked = map[trackKey]bool{}
	}
	a.liked[key] = like
	delete(a.likeAsked, key)
}

// askLikes asks the source whether the listener likes the episodes among
// tracks, those not asked about yet: NetEase lists no episodes they like. An
// episode it doesn't answer of shows not liked, and isn't asked again.
func (a *app) askLikes(tracks []music.Track) {
	if a.account == nil {
		return
	}
	asks := map[string][]string{} // by source
	for _, tr := range tracks {
		if tr.ShowID == "" {
			continue
		}
		key := likeKey(tr)
		if _, known := a.liked[key]; !known && !a.likeAsked[key] {
			asks[tr.Source] = append(asks[tr.Source], tr.ID)
		}
	}
	for source, ask := range asks {
		src := a.source(source)
		if src == nil {
			continue
		}
		if a.likeAsked == nil {
			a.likeAsked = map[trackKey]bool{}
		}
		for _, id := range ask {
			a.likeAsked[trackKey{source, id}] = true
		}
		uid := a.uid()
		go func() {
			liked, _ := src.IsLiked(ask)
			a.post(func() { a.likesAnswered(uid, source, ask, liked) })
		}()
	}
}

// likesAnswered takes the source's answer of whether uid likes the tracks
// asked about.
func (a *app) likesAnswered(uid int64, source string, asked []string, liked map[string]bool) {
	if a.account == nil || a.uid() != uid {
		return
	}
	for _, id := range asked {
		key := trackKey{source, id}
		// A heart clicked meanwhile knows better.
		if a.likeAsked[key] {
			a.setLiked(key, liked[id])
		}
	}
}

// likeButton is a heart that likes tr: filled in red once liked. Liking
// pops it in on a spring while a ring swells around it and confetti flies
// out; unliking lets it give a little. A track that can't be liked has none:
// an empty box is in its place.
func (a *app) likeButton(c *ui.Context, tr music.Track, size float32, color ui.Color) ui.Element {
	if !a.canLike(tr) {
		return ui.Box(c)
	}
	if tr.ShowID != "" {
		a.askLikes([]music.Track{tr})
	}
	liked := a.isLiked(tr)
	icon, label := iconHeart, "喜欢"
	if liked {
		icon, color, label = iconHeartFill, a.pal.accent, "取消喜欢"
	}
	// The burst goes on a wrapper, which the heart's pop does not scale.
	wrap := ui.Box(c).Center()
	var b ui.Element
	wrap.Children(func() { b = iconButton(c, icon, size, color, label) })
	scale := b.AnimateTo("pop", 1, ui.Animation{Spring: ui.SpringOptions{Duration: 550 * time.Millisecond, Bounce: 0.55}})
	b.Scale(scale, scale)
	burst := ui.Local(wrap, "burst", func() time.Time { return time.Time{} })
	if b.Clicked() {
		switch {
		case !a.signedInTo(tr.Source):
		case liked:
			b.Jump("pop", 0.8)
		default:
			b.Jump("pop", 0.2)
			*burst = c.Now()
		}
		a.toggleLike(tr)
	}
	if !burst.IsZero() {
		start, accent := *burst, a.pal.accent
		wrap.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if drawBurst(p, r, size, p.Now().Sub(start), accent) {
				p.AnimationFrame()
			}
		})
	}
	return wrap
}

// burstColors are the confetti's colors, around the heart's red.
var burstColors = []ui.Color{
	ui.Hex("#ff4d6d"), ui.Hex("#ff9f1c"), ui.Hex("#ffd166"),
	ui.Hex("#c77dff"), ui.Hex("#4cc9f0"), ui.Hex("#ff70a6"),
}

const burstTime = 750 * time.Millisecond

// drawBurst draws the burst of a heart of size in r, at elapsed since the
// like, and reports whether it goes on.
func drawBurst(p *ui.Painter, r ui.Rect, size float32, elapsed time.Duration, accent ui.Color) bool {
	t := float32(elapsed) / float32(burstTime)
	if t >= 1 || t < 0 {
		return false
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	out := func(x float32) float32 { return 1 - (1-x)*(1-x)*(1-x) } // ease out

	// The ring swells from the heart and thins away, in the first half.
	if rt := t * 2; rt < 1 {
		radius := size * (0.35 + 0.65*out(rt))
		width := size * 0.22 * (1 - rt)
		ring := (&ui.Path{}).Circle(cx, cy, radius)
		p.StrokePath(ring, width, accent.Alpha(0.9*(1-rt)))
	}

	// Two rings of confetti fly out, slowing, shrinking and fading; the
	// inner one a little behind and turned, as if thrown at once.
	for ring := range 2 {
		lag := float32(ring) * 0.08
		pt := (t - 0.12 - lag) / (0.88 - lag)
		if pt <= 0 {
			continue
		}
		pt = min(pt, 1)
		const n = 7
		dist := size * (0.55 + (1.15-0.25*float32(ring))*out(pt))
		dot := size * (0.16 - 0.04*float32(ring)) * (1 - pt*pt)
		alpha := 1 - pt*pt
		for i := range n {
			angle := (float64(i)/n + float64(ring)*0.5/n - 0.25) * 2 * math.Pi
			x := cx + dist*float32(math.Cos(angle))
			y := cy + dist*float32(math.Sin(angle))
			color := burstColors[(i+ring*3)%len(burstColors)].Alpha(alpha)
			p.Fill(ui.Rect{X: x - dot, Y: y - dot, W: 2 * dot, H: 2 * dot}, color, dot)
		}
	}
	return true
}
