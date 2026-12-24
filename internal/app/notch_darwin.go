//go:build darwin

package app

import (
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}
type nsEdgeInsets struct{ Top, Left, Bottom, Right float64 }

// notchSize returns the size of the camera housing in points, or false if no
// display has one.
func notchSize() (w, h float64, ok bool) {
	s, _, _ := notchDisplay()
	top := housingOf(s)
	if top <= 0 {
		return 0, 0, false
	}
	frame := objc.Send[nsRect](s, objc.RegisterName("frame"))
	left := objc.Send[nsRect](s, objc.RegisterName("auxiliaryTopLeftArea"))
	right := objc.Send[nsRect](s, objc.RegisterName("auxiliaryTopRightArea"))
	return frame.Size.W - left.Size.W - right.Size.W, top, true
}

// housingOf returns how much of the top of a screen its camera housing takes.
func housingOf(s objc.ID) float64 {
	if s == 0 || !objc.Send[bool](s, objc.RegisterName("respondsToSelector:"), objc.RegisterName("safeAreaInsets")) {
		return 0
	}
	return objc.Send[nsEdgeInsets](s, objc.RegisterName("safeAreaInsets")).Top
}

// menuBarHeight returns the height of the menu bar over the notch's display.
func menuBarHeight() float64 {
	s, _, _ := notchDisplay()
	if s == 0 {
		return 0
	}
	f := objc.Send[nsRect](s, objc.RegisterName("frame"))
	v := objc.Send[nsRect](s, objc.RegisterName("visibleFrame"))
	return f.Origin.Y + f.Size.H - (v.Origin.Y + v.Size.H)
}

// raiseAboveMenuBar puts a window above the menu bar, where the notch is,
// on every Space and over apps in full screen.
func raiseAboveMenuBar(handle uintptr) {
	win := objc.ID(handle)
	// MyGo makes every window titled, its title bar hidden, and AppKit
	// keeps titled windows below the menu bar: make this one borderless,
	// keeping its panel's style, which never activates the app.
	const nonactivatingPanel, fullSizeContentView = 1 << 7, 1 << 15
	win.Send(objc.RegisterName("setStyleMask:"), uint(nonactivatingPanel|fullSizeContentView))
	const mainMenuLevel = 24 // NSMainMenuWindowLevel
	win.Send(objc.RegisterName("setLevel:"), mainMenuLevel+3)
	// Joins all Spaces, stays as Spaces switch, full-screen auxiliary,
	// out of the window cycle.
	win.Send(objc.RegisterName("setCollectionBehavior:"), uint(1|1<<4|1<<8|1<<6))
	// Hover while another app is active: MyGo tracks the pointer only in
	// the active app, and the notch is always over another one.
	if view := surfaceView(win.Send(objc.RegisterName("contentView"))); view != 0 {
		const options = 0x01 | 0x02 | 0x04 | 0x80 | 0x200 // entered/exited, moved, cursor, always, visible rect
		area := objc.ID(objc.GetClass("NSTrackingArea")).Send(objc.RegisterName("alloc"))
		area = area.Send(objc.RegisterName("initWithRect:options:owner:userInfo:"), nsRect{}, uint(options), view, objc.ID(0))
		view.Send(objc.RegisterName("addTrackingArea:"), area)
	}
}

// surfaceView finds the view MyGo draws native UI in.
func surfaceView(v objc.ID) objc.ID {
	if v == 0 {
		return 0
	}
	if objc.Send[bool](v, objc.RegisterName("isKindOfClass:"), objc.GetClass("MyGoSurfaceView")) {
		return v
	}
	subs := v.Send(objc.RegisterName("subviews"))
	for i := range objc.Send[uint](subs, objc.RegisterName("count")) {
		if found := surfaceView(subs.Send(objc.RegisterName("objectAtIndex:"), i)); found != 0 {
			return found
		}
	}
	return 0
}

// pinToTop moves a window of w×h points to the top middle of the notch's
// display, over the menu bar, where AppKit would not otherwise let a window
// go.
func pinToTop(handle uintptr, w, h float64) {
	screen, _, _ := notchDisplay()
	if screen == 0 {
		return
	}
	f := objc.Send[nsRect](screen, objc.RegisterName("frame"))
	r := nsRect{nsPoint{f.Origin.X + (f.Size.W-w)/2, f.Origin.Y + f.Size.H - h}, nsSize{w, h}}
	objc.ID(handle).Send(objc.RegisterName("setFrame:display:"), r, true)
}

// notchDisplay returns the screen the notch goes on (notchScreen), 0 for none,
// and its top left corner.
func notchDisplay() (id objc.ID, left, top float64) {
	list := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	var ids []objc.ID
	var screens []screen
	for i := range objc.Send[uint](list, objc.RegisterName("count")) {
		s := list.Send(objc.RegisterName("objectAtIndex:"), i)
		f := objc.Send[nsRect](s, objc.RegisterName("frame"))
		ids = append(ids, s)
		screens = append(screens, screen{f.Origin.X, f.Origin.Y, f.Size.W, f.Size.H, housingOf(s)})
	}
	i, left, top := notchScreen(screens)
	if i < 0 {
		return 0, 0, 0
	}
	return ids[i], left, top
}

// notchPlace returns where the notch's display is: its top left corner, from
// that of the first, and its width.
func notchPlace() (left, top, w float64, ok bool) {
	s, left, top := notchDisplay()
	if s == 0 {
		return 0, 0, 0, false
	}
	return left, top, objc.Send[nsRect](s, objc.RegisterName("frame")).Size.W, true
}

// windowFrame returns a window's frame, for checking where it went.
func windowFrame(handle uintptr) (x, y, w, h float64) {
	f := objc.Send[nsRect](objc.ID(handle), objc.RegisterName("frame"))
	return f.Origin.X, f.Origin.Y, f.Size.W, f.Size.H
}

// notchApps are apps that draw at the notch as this one does, by the
// start of their bundle identifiers: a panel at the main menu's level and
// above it, opening as the pointer rests there. With one running, both
// opened on the same spot, one over the other.
var notchApps = []string{
	"com.Ebullioscopic.Atoll", // and its .dev builds
	"theboringteam.boringnotch",
	"wiki.qaq.NotchDrop",
	"iordv.Droppy",
}

// otherNotchApp returns the name of a running app that draws at the
// notch, or "" if none does.
func otherNotchApp() string {
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	if ws == 0 {
		return ""
	}
	apps := ws.Send(objc.RegisterName("runningApplications"))
	n := objc.Send[uint](apps, objc.RegisterName("count"))
	for i := range n {
		app := apps.Send(objc.RegisterName("objectAtIndex:"), i)
		// The quit notification arrives while the app is still listed,
		// marked terminated: counted, the notch stayed away for good.
		if objc.Send[bool](app, objc.RegisterName("isTerminated")) {
			continue
		}
		id := nsUTF8(app.Send(objc.RegisterName("bundleIdentifier")))
		if !notchBundle(id) {
			continue
		}
		if name := nsUTF8(app.Send(objc.RegisterName("localizedName"))); name != "" {
			return name
		}
		return id
	}
	return ""
}

// notchBundle reports whether id is one of notchApps, or a build of one.
func notchBundle(id string) bool {
	for _, prefix := range notchApps {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

// nsUTF8 reads an NSString as Go text. A nil string is "".
func nsUTF8(s objc.ID) string {
	if s == 0 {
		return ""
	}
	p := s.Send(objc.RegisterName("UTF8String"))
	if p == 0 {
		return ""
	}
	// The pointer is the C string. Reading it through the address of p
	// is how a uintptr becomes a pointer without tripping vet.
	ptr := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	n := 0
	for *(*byte)(unsafe.Add(ptr, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(ptr), n))
}

// The observers and the block stay for the life of the process: the
// notification center calls back on the main queue as apps launch and quit.
var (
	appWatchBlock objc.Block
	appWatchObs   [2]objc.ID
)

// watchApps calls fn on the main thread as apps launch and quit.
func watchApps(fn func()) {
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	if ws == 0 || fn == nil {
		return
	}
	center := ws.Send(objc.RegisterName("notificationCenter"))
	queue := objc.ID(objc.GetClass("NSOperationQueue")).Send(objc.RegisterName("mainQueue"))
	block := objc.NewBlock(func(_ objc.Block, _ objc.ID) { fn() })
	block = block.Copy()
	appWatchBlock = block
	// An app that has no Dock icon, as Atoll has none, launches without a
	// notification: the notch stayed open under it until some other app
	// came or went. So look again every few seconds; a look at the
	// running apps is cheap and does nothing while they are the same.
	go func() {
		for range time.Tick(2 * time.Second) {
			mygo.RunOnMain(fn)
		}
	}()
	for i, name := range []string{
		"NSWorkspaceDidLaunchApplicationNotification",
		"NSWorkspaceDidTerminateApplicationNotification",
	} {
		nsName := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), name)
		obs := center.Send(objc.RegisterName("addObserverForName:object:queue:usingBlock:"), nsName, objc.ID(0), queue, block)
		if obs != 0 {
			obs.Send(objc.RegisterName("retain"))
		}
		appWatchObs[i] = obs
	}
}

// watchPointer calls fn on the main thread as the pointer moves, over this
// app's windows or another's, until stop is called.
func watchPointer(fn func()) (stop func(), ok bool) {
	// mouse moved, and left, right and other mouse dragged
	const mask = uint64(1<<5 | 1<<6 | 1<<7 | 1<<27)
	events := objc.ID(objc.GetClass("NSEvent"))
	global := objc.NewBlock(func(_ objc.Block, _ objc.ID) { fn() })
	local := objc.NewBlock(func(_ objc.Block, ev objc.ID) objc.ID { fn(); return ev })
	g := events.Send(objc.RegisterName("addGlobalMonitorForEventsMatchingMask:handler:"), mask, global)
	l := events.Send(objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:"), mask, local)
	g.Send(objc.RegisterName("retain"))
	l.Send(objc.RegisterName("retain"))
	return func() {
		for _, m := range []objc.ID{g, l} {
			if m != 0 {
				events.Send(objc.RegisterName("removeMonitor:"), m)
				m.Send(objc.RegisterName("release"))
			}
		}
		global.Release()
		local.Release()
	}, g != 0 && l != 0
}
