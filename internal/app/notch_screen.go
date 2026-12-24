package app

// A screen is a display as AppKit describes it: its frame in points, from the
// bottom left of the first screen, the one with the menu bar, up; and how much
// of its top the camera housing takes, 0 for none.
type screen struct {
	x, y, w, h float64
	housing    float64
}

// notchScreen picks the display the notch goes on: the one with a camera
// housing, which with a second display is not always the first; else the first.
// It returns which, and its top left corner from the top left of the first, as
// the pointer's position is given.
func notchScreen(screens []screen) (i int, left, top float64) {
	if len(screens) == 0 {
		return -1, 0, 0
	}
	for k, s := range screens {
		if s.housing > 0 {
			i = k
			break
		}
	}
	s := screens[i]
	return i, s.x, screens[0].h - (s.y + s.h)
}
