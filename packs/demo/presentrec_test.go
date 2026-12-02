package demo

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// What was recorded of the presenter is drawn over the show's picture: a pen
// stroke while the show is at the beat it was drawn at, a place pointed at
// while it is pointed at, and the face in a circle at the bottom right.
func TestThePresenterIsDrawnOverTheShow(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "face"), 0o755); err != nil {
		t.Fatal(err)
	}
	red := image.NewRGBA(image.Rect(0, 0, 48, 48))
	draw.Draw(red, red.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	f, err := os.Create(filepath.Join(dir, "face", "00000.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, red, nil); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	rec := &showRec{
		dir:     dir,
		Seconds: 4,
		Samples: []showSample{{At: 0, Beat: 0}, {At: 2, Beat: 1}},
		Strokes: []penStroke{
			{Tool: recPen, Points: [][3]float64{{0.2, 0.1, 0.5}, {0.6, 0.9, 0.5}}},
			{Tool: recPointer, Points: [][3]float64{{0.5, 0.5, 0.2}, {0.6, 0.5, 0.2}}},
		},
		Face: []faceFrame{{At: 3, File: "00000.jpg"}},
	}
	base := image.NewRGBA(image.Rect(0, 0, 400, 200))
	draw.Draw(base, base.Bounds(), image.NewUniform(color.RGBA{R: 40, G: 40, B: 40, A: 255}), image.Point{}, draw.Src)
	p := newPresenter(rec, 400, 200)
	inked := func(img image.Image, x, y int) bool {
		r, g, _, _ := img.At(x, y).RGBA()
		return int(r>>8) > int(g>>8)+40
	}
	// Drawn, and still there while the show is at its beat.
	if img := p.draw(base, 1, rec.at(1)); !inked(img, 200, 100) {
		t.Error("the pen's line is not drawn while the show is at its beat")
	}
	// The pointer: there while it points, gone a moment after.
	if img := p.draw(base, 0.55, rec.at(0.55)); !inked(img, 200, 40) {
		t.Error("the pointer is not where it points")
	}
	if img := p.draw(base, 1.5, rec.at(1.5)); inked(img, 200, 40) {
		t.Error("the pointer is still there after it pointed")
	}
	// On the next beat, the line is gone, and the face is in its corner.
	img := p.draw(base, 3, rec.at(3))
	if inked(img, 200, 100) {
		t.Error("the pen's line is still there on the next beat")
	}
	d, margin := int(200*0.22), int(200*0.035)
	if !inked(img, 400-margin-d/2, 200-margin-d/2) || inked(img, 5, 5) {
		t.Error("the face is not in a circle at the bottom right")
	}
	// Where the show was: the last sample, with the time around it gone on.
	if s := rec.at(2.5); s.Beat != 1 || s.Around != 0.5 {
		t.Errorf("the show at 2.5s: %+v", s)
	}
}
