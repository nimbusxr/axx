//go:build darwin

package ax

import (
	"image"
	"testing"
)

// The window server says where each window on the screen is: its place has
// a size, and is near the main screen. It asks only for what windows there
// are; it captures none, and touches none.
func TestTheWindowServerSaysWhereWindowsAre(t *testing.T) {
	ids, places, err := windowsOnScreen(func(int32) bool { return true })
	if err != nil {
		t.Skip("no window server to ask: ", err)
	}
	if len(ids) == 0 {
		t.Skip("no window is on the screen")
	}
	if len(places) != len(ids) {
		t.Fatalf("%d windows and %d places", len(ids), len(places))
	}
	main := cgDisplayBounds(cgMainDisplayID())
	near := image.Rect(-20000, -20000, int(main.Width)+20000, int(main.Height)+20000)
	sized := 0
	for i, r := range places {
		if r.Empty() {
			continue
		}
		sized++
		if !r.In(near) {
			t.Errorf("window %d is at %v, far from a screen of %v by %v", ids[i], r, main.Width, main.Height)
		}
	}
	if sized == 0 {
		t.Errorf("none of %d windows has a place", len(ids))
	}
	t.Logf("%d windows on the screen, %d with a place; the front one at %v", len(ids), sized, places[0])
}
