package demo

import (
	"testing"
	"time"
)

// A step on a screen that has no picture yet waits for its first one: a
// browser the step opened sends its first frame a second later, and the
// steps after it would otherwise have none of their own. A screen of another
// surface with no picture yet is not waited for.
func TestASettleWaitsForTheFirstPicture(t *testing.T) {
	browser, phone := &camera{surface: "browser"}, &camera{surface: "phone"}
	go func() {
		time.Sleep(700 * time.Millisecond)
		browser.mu.Lock()
		browser.changed = time.Now()
		browser.mu.Unlock()
	}()
	start := time.Now()
	settle([]*camera{browser, phone}, "browser")
	if waited := time.Since(start); waited < 700*time.Millisecond || waited > 2*time.Second {
		t.Errorf("waited %s for the browser's first picture, which came after 700ms", waited)
	}
	start = time.Now()
	settle([]*camera{phone}, "browser")
	if waited := time.Since(start); waited > time.Second {
		t.Errorf("waited %s for a phone that has no picture, on a step in the browser", waited)
	}
}
