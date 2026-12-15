package demo

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
)

// guideCase is a take of three steps, the second with the camera off, cut
// with a card and two subtitles.
func guideCase() (*Script, []*Staged) {
	at := time.Date(2026, 12, 14, 17, 34, 0, 0, time.UTC)
	take := &Take{
		Version: TakeVersion, Feature: "features/hold.demo.feature", Scenario: "A courier holds a parcel", Line: 9, At: at, Passed: true,
		Peers: []Peer{{Name: "parcels", Kind: "service"}, {Name: "parcels-db", Kind: "database"}},
		Steps: []TakeStep{
			{Keyword: "Given ", Text: `the "PX-1" parcel is registered`, Line: 10, Status: "passed", Start: 0, End: 1},
			{Keyword: "When ", Text: `a POST request is sent to "/api/parcels/PX-1/hold"`, Line: 11, Status: "passed", Start: 1, End: 2, Exchanges: []core.Exchange{{
				Peer: "parcels", Kind: "service",
				Sent: &core.Message{Title: "POST /api/parcels/PX-1/hold", MediaType: "application/json", Body: `{"until":"2026-12-20"}`},
				Seen: &core.Message{Title: "200 OK", MediaType: "application/json", Body: `{"status":"HELD"}`},
			}}},
			{Keyword: "Then ", Text: `the "parcels.holds" table has a row`, Line: 12, Status: "passed", Start: 2, End: 3, Exchanges: []core.Exchange{{
				Peer: "parcels-db", Kind: "database",
				Sent: &core.Message{Title: "SELECT * FROM parcels.holds", MediaType: "application/sql", Body: "SELECT * FROM parcels.holds"},
				Seen: &core.Message{Title: "1 row of parcels.holds"},
			}}},
		},
	}
	tl := &Timeline{
		Duration: 12,
		Segments: []Segment{
			{Kind: "card", Start: 0, End: 2, Step: -1, Text: "Holding a parcel"},
			{Kind: "step", Step: 0, Start: 2, End: 5, From: 0, To: 1},
			{Kind: "step", Step: 2, Start: 6, End: 12, From: 2, To: 3},
		},
		Subtitles: []Subtitle{
			{Start: 2, End: 6, Text: "A parcel is registered. It waits at the depot."},
			{Start: 6, End: 12, Text: "The courier holds it, and the database says so"},
		},
	}
	script := &Script{
		Feature: "Parcel holds", Description: "Couriers hold parcels\nfor customers who are away.",
		Scenarios: []ScriptScenario{{Name: "A courier holds a parcel", Line: 9, Description: "A hold lasts until its day."}},
		Rows:      map[int]map[string]string{9: {"id": "PX-1"}},
		Arguments: map[int]StepArgument{12: {Table: [][]string{{"column", "value"}, {"parcel", "<id>"}}}},
	}
	return script, []*Staged{{Take: take, Timeline: tl}}
}

// A guide's scenes are the video's: a card, then each subtitle with the steps
// that start while it shows; a step the camera was off for goes with the step
// before it, where it ran.
func TestAGuidesScenesAreTheVideos(t *testing.T) {
	script, parts := guideCase()
	g := guideOf(script, parts, nil)
	if len(g.Parts) != 1 {
		t.Fatalf("parts: %d", len(g.Parts))
	}
	s := g.Parts[0].Sections
	if len(s) != 3 || !s[0].Card || s[0].Heading != "Holding a parcel" {
		t.Fatalf("sections: %+v", s)
	}
	if s[1].Heading != "A parcel is registered." || s[1].Prose != "It waits at the depot." {
		t.Errorf("heading and prose: %q, %q", s[1].Heading, s[1].Prose)
	}
	if got := len(s[1].Steps); got != 2 {
		t.Errorf("the first scene has %d steps, want the Given and the When the camera was off for", got)
	}
	if got := len(s[2].Steps); got != 1 || s[2].Steps[0].Keyword != "Then " {
		t.Errorf("the second scene's steps: %+v", s[2].Steps)
	}
	// The picture of a scene is of its last moment, before the next.
	if s[1].stage < 5.8 || s[1].stage >= 6 || s[1].At != s[1].stage {
		t.Errorf("the first scene's picture is at %v (%v in the video)", s[1].stage, s[1].At)
	}
	if g.Title != "Parcel holds" || g.ScenarioDescription != "A hold lasts until its day." {
		t.Errorf("title %q, the scenario's description %q", g.Title, g.ScenarioDescription)
	}
}

// A guide in Markdown says the scenario's own words and everything its steps
// sent and saw, the JSON laid out, and links its pictures and its video's
// moments.
func TestAGuideInMarkdown(t *testing.T) {
	script, parts := guideCase()
	g := guideOf(script, parts, nil)
	g.Video = "hold demo.mp4"
	g.Parts[0].Sections[1].Picture = "hold-pictures/01.png"
	md := g.Markdown(nil)
	for _, want := range []string{
		"# Parcel holds\n\nCouriers hold parcels\nfor customers who are away.\n",
		"**Scenario:** A courier holds a parcel\n\nA hold lasts until its day.\n",
		"> This guide goes with the video [hold demo.mp4](hold%20demo.mp4) (0:12). Its scenario ran on 14 December 2026, and every step passed.",
		"| parcels-db | database |",
		"## Holding a parcel\n",
		"### 1. A parcel is registered.\n\nIt waits at the depot.\n",
		"![A parcel is registered.](hold-pictures/01.png)",
		"*[At 0:05 in the video](hold%20demo.mp4#t=5.8)*",
		`**When a POST request is sent to "/api/parcels/PX-1/hold"**`,
		"- parcels (service): POST /api/parcels/PX-1/hold → 200 OK",
		"  Sent:\n\n  ```json\n  {\n    \"until\": \"2026-12-20\"\n  }\n  ```",
		"  Came back:\n\n  ```json\n  {\n    \"status\": \"HELD\"\n  }\n  ```",
		"### 2. The courier holds it, and the database says so\n",
		"**Then the \"parcels.holds\" table has a row**\n\n```\n| column | value |\n| parcel | PX-1  |\n```\n",
		"  ```sql\n  SELECT * FROM parcels.holds\n  ```",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("the guide has no\n%s\n\nit is:\n%s", want, md)
			return
		}
	}
}

// A guide's page has what its Markdown has, its text escaped, in the
// stage's look: the stage's colors, a request and its answer in a window, and
// the code as the stage colored it.
func TestAGuideAsAPage(t *testing.T) {
	script, parts := guideCase()
	script.Feature = "Parcel <holds>"
	g := guideOf(script, parts, nil)
	g.Parts[0].Sections[1].Picture = "hold-pictures/01.png"
	held := guideText{text: "{\n  \"status\": \"HELD\"\n}", media: "application/json", file: "200 OK"}
	look := &guideLook{Mode: "light", Vars: map[string]string{"--accent": "#6b4426", "--mark": "red; } body { x"}, texts: map[guideText]coloured{
		held: {Lang: "json", HTML: `{<span class="c-name">"status"</span>: <span class="c-string">"HELD"</span>}`},
	}}
	page, err := g.HTML(look, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<html lang="en" data-mode="light">`,
		"--accent: #6b4426;",
		"<h1>Parcel &lt;holds&gt;</h1>",
		`<h2 class="card">Holding a parcel</h2>`,
		`<h3><span class="n">1</span>A parcel is registered.</h3>`,
		`<img src="hold-pictures/01.png" alt="">`,
		`<span class="c-keyword">When</span> a POST request is sent to <span class="c-string">&#34;/api/parcels/PX-1/hold&#34;</span>`,
		`<span class="pane-tab">parcels</span><span class="pane-path">POST /api/parcels/PX-1/hold</span><span class="pane-note">200 OK</span>`,
		`<div class="pane-label">Came back</div><button class="copy" type="button" title="Copy to the clipboard">Copy</button><pre>{<span class="c-name">"status"</span>: <span class="c-string">"HELD"</span>}</pre>`,
		`<div class="code argument"><button class="copy" type="button" title="Copy to the clipboard">Copy</button><pre><span class="c-sign">|</span> column <span class="c-sign">|</span> value <span class="c-sign">|</span>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s", want)
		}
	}
	// A value that would end the stage's rule is none of the page's.
	if strings.Contains(page, "body { x") {
		t.Error("the page took a value that ends its rule")
	}
}

// A guide's format is its file's: Markdown, HTML or PDF, and nothing else.
func TestAGuidesFormatIsItsFiles(t *testing.T) {
	for name, want := range map[string]string{"a.md": "markdown", "a.MARKDOWN": "markdown", "a.html": "html", "a.htm": "html", "a.pdf": "pdf"} {
		if got, err := guideFormat(name); err != nil || got != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if _, err := guideFormat("a.docx"); err == nil {
		t.Error("a .docx guide was taken")
	}
}

// A guide's pictures are the video's, no larger than 1920 pixels a side.
func TestAGuidesPicturesAreAtMost1920(t *testing.T) {
	for size, want := range map[string]string{"3840x2160": "1920x1080", "2160x3840": "1080x1920", "1920x1080": "1920x1080", "1280x720": "1280x720"} {
		st := stillSettings(Settings{Size: size})
		w, h, scale := st.size()
		got := strconv.Itoa(int(float64(w)*scale+0.5)) + "x" + strconv.Itoa(int(float64(h)*scale+0.5))
		if got != want {
			t.Errorf("%s: %s, want %s", size, got, want)
		}
	}
}
