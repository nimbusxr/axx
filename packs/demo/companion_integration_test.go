//go:build integration

package demo

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/core"
	webcore "github.com/nimbusxr/axx/packs/web/core"
)

// A demo's guide is written in each of its formats, with a picture of each
// scene at the video's size, no larger than 1920 pixels a side: beside a
// Markdown or HTML guide, in a PDF.
func TestADemosGuideIsWritten(t *testing.T) {
	footage := t.TempDir()
	take := reelTake(t, footage)
	tl := reelTimeline(LookSet)
	script := &Script{Feature: "Parcel holds", Description: "Couriers hold parcels for customers who are away."}
	st := Settings{Size: "3840x2160", footage: footage}
	staged := &Staged{Take: take, Timeline: tl}
	scenes := 0
	for _, s := range guideOf(script, []*Staged{staged}, nil).Parts[0].Sections {
		if !s.Card {
			scenes++
		}
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "hold.mp4")
	if err := os.WriteFile(video, []byte("a video"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hold.md", "hold.html", "hold.pdf"} {
		out := filepath.Join(dir, name)
		made, err := writeGuide(context.Background(), t.TempDir(), st, script, []*Staged{staged}, nil, out, video)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if made.Pictures != scenes {
			t.Errorf("%s has %d pictures, want one for each of the %d scenes", name, made.Pictures, scenes)
		}
		doc, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		switch made.Format {
		case "pdf":
			if !bytes.HasPrefix(doc, []byte("%PDF-")) || len(doc) < 100_000 {
				t.Errorf("hold.pdf is no PDF with pictures in it: %d bytes", len(doc))
			}
			continue
		case "markdown":
			if !strings.Contains(string(doc), "](hold-pictures/01.png)") || !strings.Contains(string(doc), "](hold.mp4#t=") {
				t.Errorf("hold.md does not link its pictures and its video:\n%s", doc)
			}
		case "html":
			if !strings.Contains(string(doc), `<img src="hold-pictures/01.png"`) {
				t.Errorf("hold.html does not show its pictures")
			}
		}
		f, err := os.Open(filepath.Join(dir, "hold-pictures", "01.png"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != 1920 || cfg.Height != 1080 {
			t.Errorf("%s's pictures are %dx%d, want 1920x1080", name, cfg.Width, cfg.Height)
		}
	}
}

// A code block's Copy in an HTML guide copies its text as it is, without the
// colors, and says it did.
func TestAGuidesCopyCopiesItsBlock(t *testing.T) {
	footage := t.TempDir()
	take := reelTake(t, footage)
	out := filepath.Join(t.TempDir(), "hold.html")
	if _, err := writeGuide(context.Background(), t.TempDir(), Settings{footage: footage}, &Script{Feature: "Parcel holds"}, []*Staged{{Take: take, Timeline: reelTimeline(LookSet)}}, nil, out, ""); err != nil {
		t.Fatal(err)
	}
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: t.TempDir()})
	defer func() { _ = suite.Close(context.Background()) }()
	p, err := webcore.OwnPage(suite, 1200, 800, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Goto("file://" + filepath.ToSlash(out)); err != nil {
		t.Fatal(err)
	}
	// What the page puts on the clipboard, kept where the test can read it.
	if _, err := p.Evaluate(`() => { navigator.clipboard.writeText = async (text) => { window.copied = text; }; }`); err != nil {
		t.Fatal(err)
	}
	button := p.Locator(".pane .copy").First()
	if err := button.Click(); err != nil {
		t.Fatal(err)
	}
	got, err := p.Evaluate(`() => window.copied`)
	if err != nil {
		t.Fatal(err)
	}
	want, err := p.Locator(".pane .code").First().Locator("pre").TextContent()
	if err != nil {
		t.Fatal(err)
	}
	if got != want || !strings.Contains(want, `"until"`) {
		t.Errorf("Copy copied %q, not its block's %q", got, want)
	}
	if said, _ := button.TextContent(); said != "Copied" {
		t.Errorf("after a click the button says %q", said)
	}
}
