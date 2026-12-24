package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/local"
	"netease-music-mygo/internal/music"
)

// Audio files on this machine play in the app: opened with it from the file
// manager, dropped on its Dock icon or its window, or picked in 文件 → 打开….
// They take the place of the queue and play from the first, as an album's
// songs do, and the session keeps them. Folders open too, all that is in them.

// fileOpening is the files on their way to the queue.
type fileOpening struct {
	waiting []string // told of, to open together
	due     bool     // and that is on its way
	gen     int      // the opening whose songs are to play: the last
}

// openFilesAfter runs fn on the main thread after d; tests replace it.
var openFilesAfter = func(a *app, d time.Duration, fn func()) {
	time.AfterFunc(d, func() { a.post(fn) })
}

// filesTogether is how long to wait for the rest of the files opened at once:
// the system tells of each on its own.
const filesTogether = 150 * time.Millisecond

// fileOpened takes a file the app was asked to open. Those opened together
// play together; one that comes before the window is up, as those the app was
// started with, waits for it.
func (a *app) fileOpened(path string) {
	a.opening.waiting = append(a.opening.waiting, path)
	// What they play takes the place of what was left the last time.
	a.restored = true
	if a.ready {
		a.openWaiting()
	}
}

// openWaiting opens the files told of, once the rest of them have come.
func (a *app) openWaiting() {
	o := &a.opening
	if o.due || len(o.waiting) == 0 {
		return
	}
	o.due = true
	openFilesAfter(a, filesTogether, func() {
		paths := o.waiting
		o.due, o.waiting = false, nil
		a.showMain()
		a.playFiles(paths)
	})
}

// playFiles plays the songs at paths, files or folders, reading what they are
// off the main thread. If others are opened before they are read, those play.
func (a *app) playFiles(paths []string) {
	a.opening.gen++
	gen := a.opening.gen
	go func() {
		tracks := local.Open(paths)
		a.post(func() {
			if gen != a.opening.gen {
				return
			}
			if len(tracks) == 0 {
				a.toast = "没有能播放的音频文件"
				return
			}
			a.restored = true
			a.pl.PlayQueue(tracks, 0)
		})
	}()
}

// pickFiles asks for the songs to play with the system's dialog, files or a
// folder, on a goroutine, for it blocks; tests replace it.
var pickFiles = func(a *app, folder bool, got func([]string)) {
	opts := mygo.OpenDialogOptions{Parent: a.win, Title: "打开", ButtonLabel: "播放", Directory: folder, Multiple: true}
	if !folder {
		opts.Filters = []mygo.FileFilter{{Name: "音频文件", Extensions: local.Extensions()}}
	}
	go func() {
		if paths, err := mygo.Dialog.Open(opts); err == nil && len(paths) > 0 {
			a.post(func() { got(paths) })
		}
	}()
}

// openFiles asks which files, or folder, to play, and plays them.
func (a *app) openFiles(folder bool) {
	a.showMain()
	pickFiles(a, folder, a.playFiles)
}

// takeFiles plays the files dropped on root, which covers the window, and says
// so while they are over it.
func (a *app) takeFiles(c *ui.Context, root ui.Element) {
	if paths := root.DroppedFiles(); len(paths) > 0 {
		a.playFiles(paths)
	}
	if root.FileDragOver() {
		a.dropHint(c)
	}
}

// dropHint says, over the window, what letting the files go does.
func (a *app) dropHint(c *ui.Context) {
	ui.Box(c.Key("drop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Center().
		Background(ui.RGBA(0, 0, 0, 0.45)).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(14, 22).Radius(16).Background(a.pal.accent).Children(func() {
			ui.Icon(c, iconNote).Size(18, 18).TextColor(a.pal.onAccent)
			ui.Text(c, "松开以播放").FontSize(15).FontWeight(600).TextColor(a.pal.onAccent)
		})
	})
}

// showFile shows the file at path in the file manager; tests replace it.
var showFile = func(path string) { mygo.Shell.ShowItemInFolder(path) }

// fileItem is the menu item that shows a song that is a file of the
// listener's where it is.
func fileItem(m *ui.Menu, tr music.Track) {
	if tr.Source != local.SourceID {
		return
	}
	label := "在文件夹中显示"
	if runtime.GOOS == "darwin" {
		label = "在访达中显示"
	}
	if m.Item(label).Chosen() {
		showFile(tr.ID)
	}
}

// noLyrics is what is said of a song without lyrics: a source that has them
// for its songs says by having none that there is no singing; a file may just
// not have come with them.
func (a *app) noLyrics() string {
	if tr := a.current(); tr != nil && tr.Source == local.SourceID {
		return "没有找到歌词"
	}
	return "纯音乐，请欣赏"
}
