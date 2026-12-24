package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/music"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songMenu is three dots that open the menu of tr, what plays, and of when
// to stop.
func (a *app) songMenu(c *ui.Context, tr music.Track, size float32, color ui.Color) ui.Element {
	b := iconButton(c, iconMore, size, color, "更多")
	b.Menu(func(m *ui.Menu) {
		a.songItems(tr, "")(m)
		m.Separator()
		m.Submenu("定时停止播放", a.sleepItems)
	})
	return b
}

// songItems builds the menu of what can be done with tr, behind its dots
// or a right click on its row: playing it next or later, and what
// aboutItems has.
func (a *app) songItems(tr music.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if a.currentKey() != keyOf(&tr) && !tr.Unavailable {
			if m.Item("下一首播放").Chosen() {
				a.enqueue(tr, true)
			}
			if m.Item("添加到队列").Chosen() {
				a.enqueue(tr, false)
			}
			m.Separator()
		}
		a.aboutItems(tr, pid)(m)
	}
}

// enqueue adds tr to the queue, to play next or at its end, and says so: the
// queue is seldom in view.
func (a *app) enqueue(tr music.Track, next bool) {
	idle := a.current() == nil
	switch added := a.pl.Enqueue([]music.Track{tr}, next); {
	case added == 0:
		a.toast = "《" + tr.Name + "》已在队列中"
	case next && !idle:
		a.toast = "下一首播放《" + tr.Name + "》"
	case !next:
		a.toast = "已将《" + tr.Name + "》添加到队列"
	}
}

// queueItems builds the menu of the queue's track tr, at place at in its
// order: taking it out, or playing it next, and what aboutItems has.
func (a *app) queueItems(tr music.Track, at int) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if _, playing := a.pl.PlayOrder(); at != playing && !tr.Unavailable && m.Item("下一首播放").Chosen() {
			a.pl.Enqueue([]music.Track{tr}, true)
		}
		if m.Item("从队列中移除").Chosen() {
			a.unqueue(at)
		}
		m.Separator()
		a.aboutItems(tr, "")(m)
	}
}

// unqueue takes the track at place at in play order out of the queue, once
// the frame that asked is drawn: the rest of it shows what plays, and with the
// last song nothing does. That one takes Now Playing with it.
func (a *app) unqueue(at int) {
	a.afterView = func() {
		a.pl.Remove(at)
		if a.current() == nil {
			a.nowPlaying = false
		}
	}
}

// aboutItems builds the menu of what can be done with tr but playing it:
// copying its title, its title with its artists, or the link to its page,
// opening its artists' or album's, and, signed in, adding it to a playlist
// or taking it out of pid, the playlist it is listed in, if set.
func (a *app) aboutItems(tr music.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if tr.ShowID != "" {
			a.programItems(m, tr)
			return
		}
		if m.Item("复制歌名").Chosen() {
			copyText(tr.Name)
		}
		if m.Item("复制歌名和歌手").Chosen() {
			copyText(tr.Name + " - " + tr.ArtistNames())
		}
		fileItem(m, tr)
		// A file of the listener's has no page to link to.
		if tr.URL != "" {
			m.Separator()
			if m.Item("复制链接").Chosen() {
				copyText(tr.URL)
			}
		}
		// Its artists' and album's pages, those its source has.
		linked := tr.Album.ID != ""
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != ""
		}
		if linked {
			m.Separator()
		}
		for _, ar := range tr.Artists {
			if ar.ID != "" && m.Item("查看歌手："+ar.Name).Chosen() {
				a.openArtist(tr.Source, ar.ID)
			}
		}
		if tr.Album.ID != "" && m.Item("查看专辑："+tr.Album.Name).Chosen() {
			a.openPage(route{page: pageAlbum, source: tr.Source, id: tr.Album.ID})
		}
		a.playlistItems(m, tr, pid)
	}
}

// programItems builds the menu of an episode: copying its title or the
// link to its page, or opening its podcast's.
func (a *app) programItems(m *ui.Menu, tr music.Track) {
	if m.Item("复制节目名").Chosen() {
		copyText(tr.Name)
	}
	if m.Item("复制链接").Chosen() {
		copyText(tr.URL)
	}
	m.Separator()
	if m.Item("查看播客").Chosen() {
		a.openPage(route{page: pagePodcast, source: tr.Source, id: tr.ShowID})
	}
}
