package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// The app's own entries in a plugin's sidebar, the listener's liked songs,
// saved albums, podcasts and stations there, open pages as the plugin's own
// do: made up here, of what the plugin answers, as Browse pages whose route's
// id is the entry's name after builtinPage. So they load, fail and ask for a
// sign-in as those do.
const builtinPage = "builtin:"

// builtinIcons are the icons of the entries, where a manifest names none.
var builtinIcons = map[string]string{
	"home":        "home",
	"liked":       "heart",
	"savedAlbums": "album",
	"stations":    "radio",
	"shows":       "podcast",
}

// builtinEmpty is what each says while there is nothing in it.
var builtinEmpty = map[string]string{
	"liked":       "还没有喜欢的歌曲",
	"savedAlbums": "还没有收藏的专辑",
	"stations":    "这个音源没有电台",
	"shows":       "还没有订阅的播客",
}

// builtinOf is the entry a page is of, or "" for one of the plugin's own.
func builtinOf(k pageKey) string {
	name, ok := strings.CutPrefix(k.id, builtinPage)
	if !ok {
		return ""
	}
	return name
}

// loadBuiltin asks src for what the entry lists, from offset, and whether
// there is more after it. It is called off the main thread.
func loadBuiltin(src music.Source, name string, offset int) (page *music.Browse, more bool, err error) {
	sec := music.Section{Empty: builtinEmpty[name]}
	switch name {
	case "liked":
		var p *music.Page
		if p, err = src.Liked(offset); p != nil {
			sec.Tracks, more = p.Tracks, p.More && len(p.Tracks) > 0
		}
	case "savedAlbums":
		var l *music.AlbumList
		if l, err = src.SavedAlbums(offset); l != nil {
			sec.Albums, more = l.Albums, l.More && len(l.Albums) > 0
		}
	case "stations":
		sec.Stations, err = src.Stations()
	case "shows":
		sec.Shows, err = src.Shows()
	default:
		err = music.ErrUnsupported
	}
	if err != nil {
		return nil, false, err
	}
	return &music.Browse{Title: builtinTitles[name], Sections: []music.Section{sec}}, more, nil
}

// moreBuiltin loads what comes after what the page of an entry has.
func (a *app) moreBuiltin(k pageKey, d *browseData) {
	src := a.source(k.source)
	if d.foot.loading || d.page == nil || src == nil {
		return
	}
	d.foot.loading, d.foot.err = true, ""
	sec := &d.page.Sections[0]
	offset := len(sec.Tracks) + len(sec.Albums)
	go func() {
		page, more, err := loadBuiltin(src, builtinOf(k), offset)
		a.post(func() {
			d.foot.loading = false
			if err != nil {
				d.foot.err = "加载失败，请稍后再试"
				return
			}
			d.foot.more = more
			sec.Tracks = append(sec.Tracks, page.Sections[0].Tracks...)
			sec.Albums = append(sec.Albums, page.Sections[0].Albums...)
		})
	}()
}

// likedRows is the page of the liked songs, which may be thousands: only the
// rows in view are built.
func (a *app) likedRows(c *ui.Context, k pageKey, d *browseData) {
	tracks := d.page.Sections[0].Tracks
	a.trackRows(c, listOf(tracks), true, func(c *ui.Context) { a.heading(c, d.page.Title, a.sourceName(k.source)) }, func(c *ui.Context) {
		if len(tracks) == 0 {
			a.empty(c, builtinEmpty["liked"])
			return
		}
		a.pageFoot(c, &d.foot, func() { a.moreBuiltin(k, d) })
	})
}

// stationCard is a station of the source: its picture over its name. It plays
// wherever it is pressed: there is no page of it to open.
func (a *app) stationCard(c *ui.Context, source string, st *music.Station) {
	play := func() { a.playStation(source, st) }
	if a.coverCard(c, st.Name, st.ImageURL, 0, st.Description, play) {
		play()
	}
}
