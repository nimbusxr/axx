package demo

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/core"
)

const holdFeature = `# demo: [card 3s] Holding a parcel at the depot
Feature: Hold a parcel

  # a note of the author's own
  Scenario: A shop holds a parcel
    # demo: [cut]
    Given the parcels service with the following properties:
      | property | value                 |
      | url      | http://localhost:8080 |
    And a parcels database with the following properties:
      | property | value                             |
      | url      | postgres://localhost:5432/parcels |

    # demo: [action] Ms Okafor is away until Friday.
    #       Her shop asks us to hold her parcel.
    #  not a part of it
    When a PUT request to /api/parcels/PX-1/hold
    # demo: [2s] The depot's database has the hold at once.
    Then a selection of rows is retrieved from the parcels.holds table where:
      | column     | value |
      | parcel_ref | PX-1  |
    # demo: [speed 4x] [pause 2s] And nothing else changed.
    And the response status is 200
    # demo: That is the whole of it.
`

func TestScript(t *testing.T) {
	s, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Problems) != 0 {
		t.Fatalf("problems: %+v", s.Problems)
	}
	type want struct {
		anchor int
		dirs   string
		text   string
	}
	wants := []want{
		{2, "card 3s", "Holding a parcel at the depot"},
		{7, "cut", ""},
		{17, "action", "Ms Okafor is away until Friday. Her shop asks us to hold her parcel."},
		{19, "lasts 2s", "The depot's database has the hold at once."},
		{23, "speed 4x|pause 2s", "And nothing else changed."},
		{0, "", "That is the whole of it."},
	}
	if len(s.Cues) != len(wants) {
		t.Fatalf("%d cues, want %d: %+v", len(s.Cues), len(wants), s.Cues)
	}
	for i, w := range wants {
		c := s.Cues[i]
		var dirs []string
		for _, d := range c.Directions {
			dirs = append(dirs, strings.TrimSpace(d.Name+" "+strings.Join(d.Args, " ")))
		}
		if c.Anchor != w.anchor || strings.Join(dirs, "|") != w.dirs || c.Text != w.text {
			t.Errorf("cue %d: anchor %d, directions %q, text %q; want %d, %q, %q", i, c.Anchor, strings.Join(dirs, "|"), c.Text, w.anchor, w.dirs, w.text)
		}
	}
}

func TestScriptProblems(t *testing.T) {
	src := `Feature: F
  Scenario: S
    # demo: [sped 2x] Faster.
    # demo: [speed fast] Faster.
    # demo: [show tv] A screen.
    # demo: [confetti] Ours.
    # demo: [pause 2s
    Given something
`
	s, err := ParseScript("f.demo.feature", []byte(src), Known{Directions: []string{"confetti"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range s.Problems {
		got = append(got, p.Message)
	}
	if len(got) != 4 {
		t.Fatalf("%d problems, want 4:\n%s", len(got), strings.Join(got, "\n"))
	}
	for i, part := range []string{`did you mean [speed]?`, `"fast" is no speed`, `show does not know "tv"`, "not closed"} {
		if !strings.Contains(got[i], part) {
			t.Errorf("problem %d is %q, want it to say %q", i, got[i], part)
		}
	}
	if len(s.Cues) != 5 || len(s.Cues[3].Directions) != 1 || s.Cues[3].Directions[0].Name != "confetti" {
		t.Errorf("the project's own direction was not kept: %+v", s.Cues)
	}
}

// holdTake is the take of the scenario of holdFeature, as a run would leave it.
func holdTake() *Take {
	sent := func(title, body string) *core.Message {
		return &core.Message{Title: title, MediaType: "application/json", Body: body}
	}
	return &Take{
		Version: TakeVersion, Feature: "features/hold.demo.feature", Scenario: "A shop holds a parcel", Line: 5, Passed: true,
		Peers: []Peer{{"parcels", "service"}, {"parcels-db", "database"}, {"address", "mock"}},
		Steps: []TakeStep{
			{
				Keyword: "Given", Text: "the parcels service with the following properties:", Line: 7, Pack: "rest", Status: "passed", End: 0.001,
				Exchanges: []core.Exchange{{Peer: "parcels", Kind: "service"}},
			},
			{
				Keyword: "And", Text: "a parcels database with the following properties:", Line: 10, Pack: "sql", Status: "passed", Start: 0.001, End: 0.01,
				Exchanges: []core.Exchange{{Peer: "parcels-db", Kind: "database"}, {Peer: "address", Kind: "mock"}},
			},
			{
				Keyword: "When", Text: "a PUT request to /api/parcels/PX-1/hold", Line: 17, Pack: "rest", Status: "passed", Start: 0.01, End: 0.05,
				Exchanges: []core.Exchange{
					{
						Peer: "parcels", Kind: "service", Address: "http://localhost:8080",
						Sent: sent("PUT /api/parcels/PX-1/hold", `{"until":"2026-11-27T18:00:00Z","reason":"Recipient is away"}`),
						Seen: sent("200 OK", `{"reference":"PX-1","status":"AT_DEPOT","hold":{"until":"2026-11-27T18:00:00Z","reason":"Recipient is away","placedAt":"2026-11-24T10:15:00Z"}}`),
					},
					{Peer: "address", Kind: "mock", From: core.FromSystem, Sent: &core.Message{Title: "GET /v1/postcodes/DE/10115"}},
				},
			},
			{
				Keyword: "Then", Text: "a selection of rows is retrieved from the parcels.holds table where:", Line: 19, Pack: "sql", Status: "passed", Start: 0.05, End: 0.06,
				Exchanges: []core.Exchange{{
					Peer: "parcels-db", Kind: "database",
					Sent: &core.Message{Title: "select parcels.holds where parcel_ref = PX-1"},
					Seen: sent("1 row", `[{"parcel_ref":"PX-1","until":"2026-11-27T18:00:00Z","reason":"Recipient is away"}]`),
				}},
			},
			{Keyword: "And", Text: "the response status is 200", Line: 23, Pack: "rest", Status: "passed", Start: 0.06, End: 0.061},
		},
	}
}

func TestCut(t *testing.T) {
	s, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil {
		t.Fatal(err)
	}
	pace := DefaultPace
	tl := Cut(holdTake(), s, pace)
	var got []string
	for _, seg := range tl.Segments {
		got = append(got, seg.Kind)
	}
	// The card; the two steps under [cut] show nothing; the request, which
	// sent two things; a hold for its subtitle to be read; the selection, for
	// the 2 seconds its cue says; the check, four times as fast, with its
	// pause; the rest of its subtitle's time; the last subtitle; the end.
	want := "card step hold step hold step hold hold hold hold"
	if strings.Join(got, " ") != want {
		t.Fatalf("segments %q, want %q\n%+v", strings.Join(got, " "), want, tl.Segments)
	}
	seg := tl.Segments
	if seg[0].End != 3 || seg[0].Text != "Holding a parcel at the depot" {
		t.Errorf("the card: %+v", seg[0])
	}
	if d := seg[1].End - seg[1].Start; seg[1].Step != 2 || d < 2*pace.Exchange-0.001 || d > 2*pace.Exchange+0.001 {
		t.Errorf("the request: %+v", seg[1])
	}
	if d := seg[3].End - seg[3].Start; seg[3].Step != 3 || d < 1.999 || d > 2.001 {
		t.Errorf("the selection lasts %v, want the 2 seconds of its cue: %+v", d, seg[3])
	}
	if d := seg[5].End - seg[5].Start; d < pace.Check/4-0.001 || d > pace.Check/4+0.001 {
		t.Errorf("the check lasts %v, want a quarter of %v", d, pace.Check)
	}
	if d := seg[6].End - seg[6].Start; d < 1.999 || d > 2.001 {
		t.Errorf("the pause lasts %v, want 2 seconds", d)
	}
	if len(tl.Subtitles) != 4 {
		t.Fatalf("%d subtitles, want 4: %+v", len(tl.Subtitles), tl.Subtitles)
	}
	for i, sub := range tl.Subtitles {
		if least := readingTime(sub.Text, pace); sub.End-sub.Start < least-0.001 {
			t.Errorf("subtitle %d shows for %v, and takes %v to read", i, sub.End-sub.Start, least)
		}
		if i > 0 && sub.Start < tl.Subtitles[i-1].End {
			t.Errorf("subtitle %d starts before the one before it ends", i)
		}
	}
	if tl.Subtitles[0].Start != 3 {
		t.Errorf("the first subtitle starts at %v, want after the card", tl.Subtitles[0].Start)
	}
	if len(tl.Beats) != 5 {
		t.Errorf("%d beats, want the card and four subtitles: %v", len(tl.Beats), tl.Beats)
	}
	if last := seg[len(seg)-1]; tl.Duration != last.End {
		t.Errorf("the film is %v long and its last segment ends at %v", tl.Duration, last.End)
	}
}

func TestCutWithoutCues(t *testing.T) {
	tl := Cut(holdTake(), nil, DefaultPace)
	steps := 0
	for _, seg := range tl.Segments {
		if seg.Kind == "step" {
			steps++
		}
	}
	if steps != 5 || len(tl.Subtitles) != 0 || tl.Duration <= 0 {
		t.Errorf("a take with no cues plays every step: %d steps, %d subtitles, %v long", steps, len(tl.Subtitles), tl.Duration)
	}
}

// A step on a screen shows the screen, for at least the time a person needs
// to see what it did, up to where the screen last changed before the next
// step began; a step with no screen after it shows the diagram.
func TestCutOfScreens(t *testing.T) {
	take := &Take{
		Version: TakeVersion, Passed: true,
		Steps: []TakeStep{
			{Keyword: "When", Text: "the field is filled", Line: 3, Pack: "web-core", Status: "passed", Start: 1, End: 1.04},
			{Keyword: "And", Text: "the page is opened", Line: 4, Pack: "web-core", Status: "passed", Start: 1.5, End: 4},
			{Keyword: "Then", Text: "the rows are selected", Line: 5, Pack: "sql", Status: "passed", Start: 4.2, End: 4.3},
		},
		Footage: []Shot{
			{Surface: "browser", File: "a.jpg", At: 1.02},
			{Surface: "browser", File: "b.jpg", At: 1.3},
			{Surface: "browser", File: "c.jpg", At: 2},
			{Surface: "browser", File: "d.jpg", At: 3.6},
		},
	}
	pace := DefaultPace
	tl := Cut(take, nil, pace)
	seg := tl.Segments
	if len(seg) != 4 {
		t.Fatalf("%d segments: %+v", len(seg), seg)
	}
	if got := seg[0]; got.Show[0] != "browser" || got.From != 1 || got.To != 1.3 || got.End-got.Start != pace.Screen {
		t.Errorf("a quick step on a screen lasts %v, to the picture taken before the next step: %+v", pace.Screen, got)
	}
	if got := seg[1]; got.From != 1.5 || got.To != 3.6 || got.End-got.Start < 2.099 || got.End-got.Start > 2.101 {
		t.Errorf("a slow step on a screen lasts as it took, to its screen's last change: %+v", got)
	}
	if got := seg[2]; got.Show[0] != "diagram" {
		t.Errorf("a step with no screen shows the diagram: %+v", got)
	}
}

// The rows of a Scenario Outline are one film: a cue's <name> is its row's
// value, and what belongs to the Feature plays once, with the first row.
func TestCutOfAnOutlinesRows(t *testing.T) {
	src := `# demo: [card 3s] Prices
Feature: Prices

  Scenario Outline: A parcel of <grams> grams
    # demo: A parcel of <grams> grams costs <price> cents.
    When the price is asked

    Examples:
      | grams | price |
      | 500   | 490   |
      | 7500  | 890   |
`
	script, err := ParseScript("prices.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	for row, want := range []struct {
		line  int
		cards int
		text  string
	}{{10, 1, "A parcel of 500 grams costs 490 cents."}, {11, 0, "A parcel of 7500 grams costs 890 cents."}} {
		take := &Take{Version: TakeVersion, Line: want.line, Passed: true, Steps: []TakeStep{{Keyword: "When", Text: "the price is asked", Line: 6, Status: "passed"}}}
		pace := DefaultPace
		pace.Row = row
		tl := Cut(take, script, pace)
		cards := 0
		for _, seg := range tl.Segments {
			if seg.Kind == "card" {
				cards++
			}
		}
		if cards != want.cards || len(tl.Subtitles) != 1 || tl.Subtitles[0].Text != want.text {
			t.Errorf("row %d: %d cards, subtitles %+v; want %d and %q", row, cards, tl.Subtitles, want.cards, want.text)
		}
	}
}

// A mistake in a cue is reported where it is, for lint, validate and editors.
func TestCuesCheck(t *testing.T) {
	dir := t.TempDir()
	src := "Feature: F\n\n  Scenario: S\n    # demo: [sped 2x] Faster.\n    Given something\n"
	if err := os.WriteFile(filepath.Join(dir, "f.demo.feature"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain.feature"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	found := cuesCheck().Run(&core.FeatureCheckCall{
		Scenarios:  []core.ScenarioInfo{{URI: "f.demo.feature", Line: 3}, {URI: "plain.feature", Line: 3}},
		Settings:   func(any) error { return nil },
		ProjectDir: dir,
	})
	if len(found) != 1 || found[0].URI != "f.demo.feature" || found[0].At != 4 || found[0].Column != 13 || !strings.Contains(found[0].Message, "did you mean [speed]?") {
		t.Errorf("findings: %+v", found)
	}
}

// A cue goes to another of the project's diagrams, says who the scenario is
// on it, and lights its lines; the timeline carries all three to the stage.
func TestCuesOfTheDiagram(t *testing.T) {
	src := `Feature: F

  Scenario: S
    # demo: [as shop] [shop --> portal --> parcels] The shop registers a parcel.
    When the request is executed
    # demo: [diagram billing] [parcel-events -> billing] Billing hears of it.
    Then the event is consumed
    # demo: [diagram payments] There is none of that name.
    And nothing else
    # demo: [diagram system + aaa] [hold response] Two of them, side by side.
    And both are shown
`
	var st Settings
	if err := json.Unmarshal([]byte(`{"diagrams": {"system": "docs/system.mmd", "billing": "docs/billing.mmd", "aaa": "docs/a.mmd"}}`), &st); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(st.Diagrams.Names, ","); got != "system,billing,aaa" || st.Diagrams.Files["billing"] != "docs/billing.mmd" {
		t.Fatalf("the diagrams, in the order they are listed: %s, %v", got, st.Diagrams.Files)
	}
	script, err := ParseScript("f.demo.feature", []byte(src), st.known())
	if err != nil {
		t.Fatal(err)
	}
	if len(script.Problems) != 1 || !strings.Contains(script.Problems[0].Message, `no diagram "payments": packs.demo.diagrams has system, billing, aaa`) {
		t.Fatalf("problems: %+v", script.Problems)
	}
	take := &Take{Version: TakeVersion, Passed: true, Steps: []TakeStep{
		{Keyword: "When", Text: "the request is executed", Line: 5, Status: "passed"},
		{Keyword: "Then", Text: "the event is consumed", Line: 7, Status: "passed"},
		{Keyword: "And", Text: "nothing else", Line: 9, Status: "passed"},
		{Keyword: "And", Text: "both are shown", Line: 11, Status: "passed"},
	}}
	tl := Cut(take, script, DefaultPace)
	var steps []Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" {
			steps = append(steps, seg)
		}
	}
	if len(steps) != 4 {
		t.Fatalf("segments: %+v", tl.Segments)
	}
	if s := steps[3]; strings.Join(s.Diagrams, "+") != "system+aaa" || !s.HoldResponse || steps[2].HoldResponse {
		t.Errorf("two diagrams side by side: %+v", s)
	}
	if s := steps[0]; s.As != "shop" || len(s.Diagrams) != 0 || len(s.Flows) != 2 || s.Flows[0] != [2]string{"shop", "portal"} || s.Flows[1] != [2]string{"portal", "parcels"} {
		t.Errorf("the first step: %+v", s)
	}
	// Who the scenario is on one diagram, it is not on the next.
	if s := steps[1]; s.As != "" || strings.Join(s.Diagrams, "+") != "billing" || len(s.Flows) != 1 || s.Flows[0] != [2]string{"parcel-events", "billing"} {
		t.Errorf("the second step: %+v", s)
	}
	if s := steps[2]; strings.Join(s.Diagrams, "+") != "billing" || len(s.Flows) != 0 {
		t.Errorf("the third step keeps the diagram and lights nothing: %+v", s)
	}
}

// A film is cut again after its file was edited: a take has the lines its
// steps had when it ran, and a cue still belongs to the step it is written
// above, though lines were added over it. A file whose scenario has other
// steps than the take is not the take's any more.
func TestCutAfterTheFilesLinesMoved(t *testing.T) {
	take := &Take{Version: TakeVersion, Scenario: "S", Line: 3, Passed: true, Steps: []TakeStep{
		{Keyword: "Given", Text: "the service", Line: 4, Status: "passed"},
		{Keyword: "When", Text: "the request is executed", Line: 5, Status: "passed"},
		{Keyword: "Then", Text: "the answer is checked", Line: 6, Status: "passed"},
	}}
	// The file as it is now: an introduction and a cue were added above.
	src := `Feature: F

  # demo: An introduction, two lines long,
  #       which moved everything below it.
  Scenario: S
    # demo: [cut]
    Given the service
    # demo: [action] The request.
    When the request is executed
    # demo: The check.
    Then the answer is checked
`
	script, err := ParseScript("f.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	lines, _, ok := script.Placed(take, 0)
	if !ok || len(lines) != 3 || lines[0] != 7 || lines[2] != 11 {
		t.Fatalf("the take's steps in the file as it is: %v, %v", lines, ok)
	}
	tl := Cut(take, script, DefaultPace)
	var steps []int
	for _, seg := range tl.Segments {
		if seg.Kind == "step" {
			steps = append(steps, seg.Step)
		}
	}
	if len(steps) != 2 || steps[0] != 1 || steps[1] != 2 {
		t.Errorf("the steps on camera: %v, want the request and the check: %+v", steps, tl.Segments)
	}
	if len(tl.Subtitles) != 3 || tl.Subtitles[1].Text != "The request." || tl.Subtitles[1].Start != tl.Segments[1].Start {
		t.Errorf("the request's subtitle starts with its step: %+v\n%+v", tl.Subtitles, tl.Segments)
	}
	// The introduction shows before anything happens: the picture holds.
	if first := tl.Segments[0]; first.Kind != "hold" || first.Step != 0 || tl.Subtitles[0].End != first.End {
		t.Errorf("the introduction: %+v, %+v", first, tl.Subtitles[0])
	}
	// A scenario of other steps is not the take's.
	other, _ := ParseScript("f.demo.feature", []byte("Feature: F\n\n  Scenario: S\n    Given the service\n"), Known{})
	if _, _, ok := other.Placed(take, 0); ok {
		t.Error("a scenario of one step was taken for the take's, of three")
	}
}

// What a cue shows is a surface the pack has, one of a module's (the pack's
// terminal is one) or one of the project's own.
func TestShowNamesASurface(t *testing.T) {
	for src, want := range map[string]string{
		"[show terminal]":           "",
		"[show terminal + diagram]": "",
		"[show ledger]":             "",
		"[show ledger + browser]":   "",
		"[show nothing]":            `show does not know "nothing": it shows diagram, browser, phone, tablet, foldable, desktop, sent, seen, ledger, api, editor, logs, queue, table, terminal, trace, or auto; a project adds its own in packs.demo.surfaces`,
		"[show a + b + c]":          "show takes what to show",
	} {
		feature := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: "+src+" The depot's", 1)
		s, err := ParseScript("features/hold.demo.feature", []byte(feature), Settings{Surfaces: []string{"ledger"}}.known())
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if len(s.Problems) > 0 {
			got = s.Problems[0].Message
		}
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
}

// The steps of apps are the same on a phone and on a desktop (app-core): they
// happen on the screen that is filmed, so a film shows the phone at them with
// nothing said, and they last as long as they took on it.
func TestAnAppsStepsAreOnTheScreenThatIsFilmed(t *testing.T) {
	for _, c := range []struct {
		pack, acted string
		filmed      []string
		want        string
	}{
		{"app-core", "", []string{"phone"}, "phone"},
		{"app-core", "", []string{"desktop"}, "desktop"},
		{"app-core", "", []string{"browser", "desktop", "phone"}, "phone"},
		{"app-core", "", nil, ""},
		{"mobile-ios", "", nil, "phone"},
		{"web-core", "", []string{"phone"}, "browser"},
		{"rest", "", []string{"phone"}, ""},
		// A tablet and a folding phone are surfaces of their own: a step is on
		// the device the run filmed, or the one it said it acted on.
		{"app-core", "", []string{"tablet"}, "tablet"},
		{"mobile-android", "", []string{"foldable"}, "foldable"},
		{"app-core", "tablet", []string{"phone", "tablet"}, "tablet"},
		{"mobile-ios", "foldable", []string{"phone", "foldable"}, "foldable"},
		{"app-core", "tablet", []string{"phone"}, "phone"},
	} {
		if got := surfaceOf(c.pack, c.acted, c.filmed); got != c.want {
			t.Errorf("surfaceOf(%q, %q, %v) = %q, want %q", c.pack, c.acted, c.filmed, got, c.want)
		}
	}
	take := &Take{
		Version: TakeVersion, Line: 3, Passed: true,
		Steps: []TakeStep{
			{Keyword: "When", Text: `the "Sign in" button is tapped in the courier app`, Line: 4, Pack: "app-core", Status: "passed", Start: 1, End: 1.2},
			{Keyword: "Then", Text: `the courier app shows "Hello"`, Line: 5, Pack: "app-core", Status: "passed", Start: 6, End: 6.1},
		},
		Footage: []Shot{{Surface: "phone", File: "a.jpg", At: 0.5}, {Surface: "phone", File: "b.jpg", At: 4.5}},
	}
	tl := Cut(take, nil, DefaultPace)
	first := tl.Segments[0]
	if len(first.Show) != 1 || first.Show[0] != "phone" {
		t.Errorf("the step shows %v, want the phone", first.Show)
	}
	// The tap's doing showed until the next step began: the film plays it.
	if first.From != 1 || first.To != 4.5 || first.End-first.Start != 3.5 {
		t.Errorf("the tap plays from %v to %v, in %v seconds; want 1 to 4.5, in 3.5", first.From, first.To, first.End-first.Start)
	}
}

// What a screen showed until the camera had a step's picture is the step's
// doing. In a film that goes on to where the next step began; before an
// audience the next step begins when the presenter says, and what the screen
// did while it waited is no part of the step.
func TestAScreenStepLastsUntilItsPicture(t *testing.T) {
	take := &Take{
		Version: TakeVersion, Line: 3, Passed: true,
		Steps: []TakeStep{
			{Keyword: "When", Text: `the "Sign in" button is tapped in the courier app`, Line: 4, Pack: "app-core", Status: "passed", Start: 1, End: 1.2, Settled: 2.4},
			{Keyword: "Then", Text: `the courier app shows "Hello"`, Line: 5, Pack: "app-core", Status: "passed", Start: 90, End: 90.1, Settled: 90.4},
		},
		// The tap's doing, and a clock that ticked while the presenter waited.
		Footage: []Shot{{Surface: "phone", File: "a.jpg", At: 0.5}, {Surface: "phone", File: "b.jpg", At: 2.2}, {Surface: "phone", File: "c.jpg", At: 60}},
	}
	live := DefaultPace
	live.Live, live.Entered = true, 1<<30
	if tap := Cut(take, nil, live).Segments[0]; tap.From != 1 || tap.To != 2.2 {
		t.Errorf("before an audience the tap plays from %v to %v, want 1 to 2.2", tap.From, tap.To)
	}
	if tap := Cut(take, nil, DefaultPace).Segments[0]; tap.From != 1 || tap.To != 60 {
		t.Errorf("in a film the tap plays from %v to %v, want 1 to 60", tap.From, tap.To)
	}
}

// What a screen shows of a step can come once the step is over (a check passes
// as the page's text changes, and the camera has the picture a moment later).
// The picture that stays after the last step is of then, and so is the one
// under a card: never one of before what the step waited for was there.
func TestTheLastPictureStaysAsTheLastStepLeftIt(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    When the "Start" button is clicked
    Then within 6s the page shows "All parcels are in"
    # demo: [card 2s] All in.
    # demo: It is done.
`
	take := &Take{
		Version: TakeVersion, Line: 2, Passed: true,
		Steps: []TakeStep{
			{Keyword: "When", Text: `the "Start" button is clicked`, Line: 3, Pack: "web-core", Status: "passed", Start: 1, End: 1.1, Settled: 3.6},
			{Keyword: "Then", Text: `within 6s the page shows "All parcels are in"`, Line: 4, Pack: "web-core", Status: "passed", Start: 3.6, End: 4.78, Settled: 5.16},
		},
		Footage: []Shot{{Surface: "browser", File: "start.jpg", At: 0.5}, {Surface: "browser", File: "29-of-30.jpg", At: 4.75}, {Surface: "browser", File: "all.jpg", At: 4.85}},
	}
	script, err := ParseScript("features/f.demo.feature", []byte(feature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	live := DefaultPace
	live.Live, live.Entered = true, 1<<30
	for name, tl := range map[string]*Timeline{
		"with no cues":              Cut(take, nil, DefaultPace),
		"with a card and a cue":     Cut(take, script, DefaultPace),
		"before an audience, cards": Cut(take, script, live),
	} {
		at := 0.0
		for i, seg := range tl.Segments {
			if seg.From < at {
				t.Errorf("%s: segment %d, a %s, shows the run at %v, after %v was shown", name, i, seg.Kind, seg.From, at)
			}
			at = seg.To
		}
		if at < 4.85 {
			t.Errorf("%s: it ends on the run at %v, before the last picture, of 4.85", name, at)
		}
	}
}

// A demo that ends on a card ends on it: the picture before the card does
// not come back for the moment a demo's last picture stays.
func TestADemoEndsOnItsLastCard(t *testing.T) {
	src := strings.Replace(holdFeature, "    # demo: That is the whole of it.\n", "    # demo: That is the whole of it.\n    # demo: [card 4s] Hold it at the depot.\n", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	tl := Cut(holdTake(), script, DefaultPace)
	last := tl.Segments[len(tl.Segments)-1]
	if last.Kind != "card" || last.Text != "Hold it at the depot." || last.End-last.Start != 4 || tl.Duration != last.End {
		t.Errorf("the demo ends with %+v, at %v of %v: want its card, for its 4 seconds, to the end", last, last.End, tl.Duration)
	}
	// Without one, the last picture stays a moment, as before.
	script, _ = ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	tl = Cut(holdTake(), script, DefaultPace)
	if last := tl.Segments[len(tl.Segments)-1]; last.Kind != "hold" || tl.Duration != last.End {
		t.Errorf("a demo with no card at its end ends with %+v", last)
	}
}

// The camera goes from one picture to the next by a move it picks itself,
// where the cues say nothing, and a step it comes to waits for it.
func TestTheCameraPicksItsMoves(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: [show terminal] One.
    When a
    # demo: [show terminal + editor] Two.
    And b
    # demo: [show editor] Three.
    And c
    # demo: [show phone] Four.
    And d
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{Surfaces: []string{"terminal", "editor"}})
	if err != nil {
		t.Fatal(err)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 6, 8, 10} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	flat := Cut(take, s, DefaultPace)
	if flat.Look != "" {
		t.Errorf("the flat look has a look: %q", flat.Look)
	}
	for _, seg := range flat.Segments {
		if seg.Camera != nil || seg.Lead != 0 {
			t.Fatalf("the flat look has a camera: %+v", seg)
		}
	}
	// The project has the camera take a second to go from scene to scene.
	tl := CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur", Defaults: secondToGo})
	// The moves, in the order the camera makes them; a step it comes to
	// waits for it, and a picture that only holds lasts until it is there.
	var moves []string
	for _, seg := range tl.Segments[:len(tl.Segments)-1] {
		if seg.Camera == nil {
			continue
		}
		moves = append(moves, seg.Camera.Move)
		if seg.Camera.Over != 1 || (seg.Kind == "step" && seg.Lead != 1) || seg.End-seg.Start < 1 {
			t.Errorf("a %s of %.2f s with a move of %v s, and a lead of %v", seg.Kind, seg.End-seg.Start, seg.Camera.Over, seg.Lead)
		}
	}
	if want := []string{"glide", "glide", "swing"}; !slices.Equal(moves, want) {
		t.Errorf("moves: %v, want %v", moves, want)
	}
	// Each move made the video that much longer, and what came after later.
	if got, want := tl.Duration-flat.Duration, 3.0; math.Abs(got-want) > 1.5 {
		t.Errorf("the video is %.2f s longer than the flat one, want about %v (three moves, and the end)", got, want)
	}
	for i, sub := range tl.Subtitles {
		if sub.Start < flat.Subtitles[i].Start || sub.End <= sub.Start {
			t.Errorf("subtitle %d: %+v, flat %+v", i, sub, flat.Subtitles[i])
		}
	}
	// The video ends on the whole set.
	if last := tl.Segments[len(tl.Segments)-1]; last.Camera == nil || last.Camera.Framing != "set" || last.Camera.Move != "out" {
		t.Errorf("the last picture: %+v", last.Camera)
	}
	// A video whose last picture is of every surface already ends on it as
	// it is.
	whole, err := ParseScript("f.demo.feature", []byte(strings.Replace(feature, "[show phone] Four.", "[show terminal + editor] Four.", 1)), Known{Surfaces: []string{"terminal", "editor"}})
	if err != nil {
		t.Fatal(err)
	}
	stays := CutWith(take, whole, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur"})
	if last := stays.Segments[len(stays.Segments)-1]; last.Kind != "hold" || last.Camera != nil {
		t.Errorf("the last picture, of every surface already: a %s with %+v", last.Kind, last.Camera)
	}
	// In the layers a camera pans where the set's sweeps.
	layers := CutWith(take, s, DefaultPace, Style{Look: LookLayers, Move: 1})
	var panned bool
	for _, seg := range layers.Segments {
		panned = panned || seg.Camera != nil && seg.Camera.Move == "glide"
		if seg.Camera != nil && seg.Camera.Move == "swing" {
			t.Errorf("the layers sweep: %+v", seg)
		}
	}
	if !panned {
		t.Error("the layers never pan")
	}
}

// A cue says where the window of what a step sent and found stands with the
// diagram, from its step on: at a side of it, over it, or under it again.
func TestACueSaysWhereTheWindowStands(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: One.
    When a
    # demo: [window right] Two.
    And b
    # demo: Three.
    And c
    # demo: [window bottom] Four.
    And d
    # demo: [window left] Five.
    And e
    # demo: [window top] Six.
    And f
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 6, 8, 10, 12, 14} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	want := map[int]string{0: "", 1: "right", 2: "right", 3: "", 4: "left", 5: "top"}
	for _, seg := range CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1}).Segments {
		if seg.Kind == "step" && seg.Window != want[seg.Step] {
			t.Errorf("step %d: the window stands %q, want %q", seg.Step, seg.Window, want[seg.Step])
		}
	}
	bad, err := ParseScript("f.demo.feature", []byte(strings.Replace(feature, "[window right]", "[window above]", 1)), Known{})
	if err != nil || len(bad.Problems) != 1 || !strings.Contains(bad.Problems[0].Message, "bottom, top, left, right") {
		t.Errorf("[window above]: %v, %+v", err, bad.Problems)
	}
}

// The page a video is taken of has a short side of 720, whichever way the
// video is: a wide one's and an upright one's letters are the same size.
func TestThePageOfAVideo(t *testing.T) {
	for size, want := range map[string][3]float64{
		"":          {1280, 720, 1.5},
		"1920x1080": {1280, 720, 1.5},
		"3840x2160": {1280, 720, 3},
		"1080x1920": {720, 1280, 1.5},
		"1080x1080": {720, 720, 1.5},
		"2160x3840": {720, 1280, 3},
	} {
		w, h, scale := Settings{Size: size}.size()
		if float64(w) != want[0] || float64(h) != want[1] || scale != want[2] {
			t.Errorf("size %q: a page of %d by %d at %v, want %v", size, w, h, scale, want)
		}
	}
}

// A video whose first step shows a window of what a step said (the API
// call's, the table's) has nothing to open on there: its introduction is read
// over the project's diagram, and the camera comes to the window with its
// step. A surface that has a picture from the start (the terminal) opens the
// video, and so does the window in a project with no diagram of its own, whose
// map has nothing before a step either.
func TestAnIntroductionBeforeAWindowHasAnything(t *testing.T) {
	mapped := true
	cut := func(surface string) *Timeline {
		t.Helper()
		feature := `Feature: f
  # demo: This is what we are about to see.
  Scenario: s
    # demo: [cut]
    Given a
    # demo: [action] [show ` + surface + `] The request goes out.
    When b
    # demo: It came back.
    Then c
`
		s, err := ParseScript("f.demo.feature", []byte(feature), Known{Surfaces: []string{"terminal", "api"}})
		if err != nil {
			t.Fatal(err)
		}
		take := &Take{Version: TakeVersion, Scenario: "s", Line: 3, Passed: true}
		for i, line := range []int{5, 7, 9} {
			take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
		}
		return CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur", Mapped: mapped, Defaults: secondToGo})
	}
	tl := cut("api")
	if first := tl.Segments[0]; first.Kind != "hold" || !slices.Equal(first.Show, []string{"diagram"}) {
		t.Fatalf("the introduction: a %s of %v, want a hold of the diagram", first.Kind, first.Show)
	}
	step := tl.Segments[1]
	if step.Kind != "step" || !slices.Equal(step.Show, []string{"api"}) || step.Camera == nil || step.Camera.Move != "swing" || step.Lead != 1 {
		t.Errorf("the first step: a %s of %v with %+v and a lead of %v, want the camera to sweep to the api", step.Kind, step.Show, step.Camera, step.Lead)
	}
	// Once a step has played the window has something, and stays.
	for _, seg := range tl.Segments[2:] {
		if !slices.Equal(seg.Show, []string{"api"}) {
			t.Errorf("after the first step: a %s of %v", seg.Kind, seg.Show)
		}
	}
	if first := cut("terminal").Segments[0]; !slices.Equal(first.Show, []string{"terminal"}) {
		t.Errorf("the introduction before a terminal: %v", first.Show)
	}
	if first := cut("terminal + seen").Segments[0]; !slices.Equal(first.Show, []string{"terminal", "seen"}) {
		t.Errorf("the introduction before a terminal and a window: %v", first.Show)
	}
	mapped = false
	if first := cut("api").Segments[0]; !slices.Equal(first.Show, []string{"api"}) {
		t.Errorf("the introduction before a window, in a project with no diagram: %v", first.Show)
	}
	// An introduction that says what it is read over is read over that, and
	// the camera comes to the first step's picture with the step.
	said, err := ParseScript("f.demo.feature", []byte(`Feature: f
  # demo: [show terminal] This is what we are about to see.
  Scenario: s
    # demo: [cut]
    Given a
    # demo: [action] [show api] The request goes out.
    When b
`), Known{Surfaces: []string{"terminal", "api"}})
	if err != nil || len(said.Problems) > 0 {
		t.Fatal(err, said.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 3, Passed: true}
	for i, line := range []int{5, 7} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	own := CutWith(take, said, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur"})
	if first, step := own.Segments[0], own.Segments[1]; first.Kind != "hold" || !slices.Equal(first.Show, []string{"terminal"}) || !slices.Equal(step.Show, []string{"api"}) || step.Camera == nil || step.Camera.Move != "swing" {
		t.Errorf("an introduction that says what it is read over: a %s of %v, then a %s of %v with %+v", first.Kind, first.Show, step.Kind, step.Show, step.Camera)
	}
}

// A cue says how the video gets from one scene to the next (a transition),
// what the camera does in a scene (a move of its own), what it frames, the
// video's look and how a card comes; and a move, a look or a transition
// nobody has is said so, as is one that is the other's.
func TestCuesDirectTheCamera(t *testing.T) {
	const feature = `# demo: [look layers]
Feature: f
  Scenario: s
    # demo: [show terminal] One.
    When a
    # demo: [animate slide card reverse up 0.3s] [card 2s] Later
    # demo: [animate slide everything left 2s] [camera rotate] [show terminal + editor] Two.
    And b
    # demo: [show phone] Three.
    And c
    # demo: [animate dissolve everything] [camera zoom 1.5s] Four.
    And d
    # demo: [camera move right 25% at 0.5s] [camera zoom 40% 30% 2x for 2s snap] Five.
    And e
`
	known := Known{Surfaces: []string{"terminal", "editor"}}
	s, err := ParseScript("f.demo.feature", []byte(feature), known)
	if err != nil {
		t.Fatal(err)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 3, Passed: true}
	for i, line := range []int{5, 8, 10, 12, 14} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	tl := CutWith(take, s, DefaultPace, Style{Look: LookSet, Cues: true, Move: 1, Transition: 0.5})
	if tl.Look != LookLayers {
		t.Errorf("look %q, want the cue's", tl.Look)
	}
	var card, two, three, four *Segment
	for i := range tl.Segments {
		seg := &tl.Segments[i]
		switch {
		case seg.Kind == "card":
			card = seg
		case seg.Kind == "step" && seg.Step == 1:
			two = seg
		case seg.Kind == "step" && seg.Step == 2:
			three = seg
		case seg.Kind == "step" && seg.Step == 3:
			four = seg
		}
	}
	if card == nil || !slices.ContainsFunc(tl.Animations, func(m Move) bool {
		return m.Surface == "card" && m.Kind == "slide" && m.Way == WayReverse && m.Side == "up" && m.Over == 0.3 && m.Start == card.Start
	}) {
		t.Errorf("the card: %+v, its animations %+v", card, tl.Animations)
	}
	// To another scene by the animation its cue says, the way it says; and
	// there the camera goes round the scene, as the step begins.
	if two == nil || two.Camera == nil || two.Camera.Move != "slide" || two.Camera.Side != "left" || two.Camera.Over != 2 || !slices.Equal(two.Show, []string{"terminal", "editor"}) || two.Camera.Cue == nil || two.Camera.Cue.Line != 7 || two.Camera.Cue.Index != 0 {
		t.Errorf("step two: %+v, its camera %+v", two, two.Camera)
	}
	// With no cue of how, the scene changes at once.
	if three == nil || three.Lead != 0 || (three.Camera != nil && three.Camera.Move != "cut") {
		t.Errorf("step three cuts: %+v", three)
	}
	// In the same scene there is no transition of the whole picture: what a
	// cue says of one is of the window, which is what changes there. It adds
	// no time.
	if four == nil || four.Lead != 0 || (four.Camera != nil && four.Camera.Move != "") || four.Things["window"] == nil || four.Things["window"].Kind != "dissolve" {
		t.Errorf("step four: %+v, its camera %+v, its things %+v", four, four.Camera, four.Things)
	}
	// The camera's moves are the timeline's, each at its moment from when
	// its step begins, with what it does and where it comes from in the file.
	if len(tl.Starts) != 6 {
		t.Fatalf("when the steps begin: %v", tl.Starts)
	}
	// Every option has its value: the cue's, or the move's own default.
	want := []Move{
		{Start: tl.Starts[1], Over: 2.5, Kind: "rotate", Angle: 30, Side: "right", Ease: "smooth", Cue: Ref{7, 1}},
		{Start: tl.Starts[3], Over: 1.5, Kind: "zoom", Ease: "smooth", Cue: Ref{11, 1}},
		{Start: tl.Starts[4] + 0.5, Over: 1.5, Kind: "move", By: 0.25, Side: "right", Ease: "smooth", At: 0.5, Cue: Ref{13, 0}},
		{Start: tl.Starts[4], Over: 2, Kind: "zoom", Point: &[2]float64{0.4, 0.3}, Near: 2, Ease: "snap", Cue: Ref{13, 1}},
	}
	if len(tl.Camera) != len(want) {
		t.Fatalf("the camera's moves: %+v", tl.Camera)
	}
	for i, m := range tl.Camera {
		w := want[i]
		if m.Start != round(w.Start) || m.Over != w.Over || m.Kind != w.Kind || m.Side != w.Side || m.At != w.At || m.Near != w.Near || m.Angle != w.Angle || m.By != w.By || m.Ease != w.Ease || m.Cue != w.Cue || (w.Point == nil) != (m.Point == nil) || (w.Point != nil && *w.Point != *m.Point) {
			t.Errorf("move %d: %+v, want %+v", i, m, w)
		}
	}
	// The moves start where their steps do: the step two came to by a slide
	// waits for it, and its rotation starts as it plays, once the slide is
	// over, as everything its cues say counts from then.
	if two != nil && tl.Camera[0].Start != round(two.Start+two.Lead) {
		t.Errorf("the rotation starts at %v, its step at %v, playing from %v", tl.Camera[0].Start, two.Start, two.Start+two.Lead)
	}
	for cue, want := range map[string]string{
		"[camera dolly]":                          `camera has no "dolly"`,
		"[camera zoom 45deg]":                     `camera zoom does not take an angle (45deg)`,
		"[camera rotate 45deg editor]":            `names what it is of right after its name, like [camera rotate editor]`,
		"[camera rotate phone 30°]":               `write degrees as 30deg, not 30°`,
		"[camera fov phone]":                      `camera fov has no anchor`,
		"[camera zoom 9x]":                        "from 0.2x to 8x",
		"[animate dissolve on window]":            `names what it is of right after its name`,
		"[animate dissolve phon in]":              `animate dissolve does not know "phon": did you mean phone?`,
		"[animate spin]":                          `names what it animates right after it`,
		"[animate spin phone 2x]":                 `animate spin does not take how near (2x)`,
		"[animate glide phone]":                   `animate glide does not go as the scene changes, on everything`,
		"[animate morph phone]":                   `animate morph does not go as the scene changes, on everything`,
		"[animate spin phone into]":               `into names the surface it turns into`,
		"[animate swirl phone]":                   `animate has no "swirl"`,
		"[animate slide card up]":                 `a card is animated on its own cue`,
		"[animate glide card] [card]":             `animate glide does not go as the scene changes, on everything`,
		"[animate morph card] [card]":             `animate morph does not go`,
		"[animate spin card into browser] [card]": `a card turns into no surface`,
		"[animate dissolve phone] [card]":         `on a card's cue, animate the card`,
		"[animate slide phone over]":              `animate slide does not know "over"`,
		"[at soon]":                               `time`,
		"[look glossy]":                           `look does not know the look "glossy"`,
	} {
		s, err := ParseScript("f.demo.feature", []byte("Feature: f\n  Scenario: s\n    # demo: "+cue+" x\n    When a\n"), known)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(s.Problems) > 0 {
			got = s.Problems[0].Message
		}
		if got == "" || !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", cue, got, want)
		}
	}
	// What a project adds is known.
	own := Known{Looks: []string{"glossy"}, CameraMoves: []string{"lift"}, Animations: []string{"wobble"}}
	s, err = ParseScript("f.demo.feature", []byte("# demo: [look glossy]\nFeature: f\n  Scenario: s\n    # demo: [animate wobble card reverse] [card] x\n    # demo: [animate wobble phone] [camera lift at 1s] [animate wobble everything forward 3%] y\n    When a\n"), own)
	if err != nil || len(s.Problems) > 0 {
		t.Errorf("a project's own move, look and transition: %v %+v", err, s.Problems)
	}
}

// A pack's tool is a flag of `axx demo`.
func TestAPacksToolIsAFlag(t *testing.T) {
	RegisterTool(Tool{Name: "review", Usage: "open the demo for a review"})
	defer func() {
		toolsMu.Lock()
		delete(tools, "review")
		toolsMu.Unlock()
	}()
	for _, f := range demoCommand().Flags {
		if f.Name == "review" && f.Bool && f.Usage == "open the demo for a review" {
			return
		}
	}
	t.Fatalf("the command's flags: %+v", demoCommand().Flags)
}

// A cue says how long its words take to say: its subtitle stays that long,
// where that is longer than it takes to read, and what comes after waits
// for it.
func TestACueSaysHowLongItsWordsTake(t *testing.T) {
	stays := func(src string) (float64, float64) {
		t.Helper()
		script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{})
		if err != nil || len(script.Problems) > 0 {
			t.Fatal(err, script.Problems)
		}
		tl := Cut(holdTake(), script, DefaultPace)
		for _, s := range tl.Subtitles {
			if strings.HasPrefix(s.Text, "The depot's database") {
				return s.End - s.Start, tl.Duration
			}
		}
		t.Fatalf("the subtitles: %+v", tl.Subtitles)
		return 0, 0
	}
	read, whole := stays(holdFeature)
	said, longer := stays(strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [2s] [voice 7.5s] The depot's", 1))
	if math.Abs(said-7.5) > 0.001 || read >= 7.5 || math.Abs((longer-whole)-(said-read)) > 0.001 {
		t.Fatalf("the subtitle stays %.2fs with [voice 7.5s] and %.2fs without; the video is %.2fs and %.2fs", said, read, longer, whole)
	}
	if _, err := ParseScript("features/hold.demo.feature", []byte(strings.Replace(holdFeature, "[2s] The depot's", "[voice] The depot's", 1)), Known{}); err != nil {
		t.Fatal(err)
	}
	script, _ := ParseScript("features/hold.demo.feature", []byte(strings.Replace(holdFeature, "[2s] The depot's", "[voice] The depot's", 1)), Known{})
	if len(script.Problems) != 1 || !strings.Contains(script.Problems[0].Message, "[voice 4.2s]") {
		t.Fatalf("a voice with no time: %+v", script.Problems)
	}
}

// What a cue asks of the picture starts with its step: while the line before
// it is still being read, the picture stays as that line had it.
func TestTheLineBeforeKeepsItsPicture(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: A line long enough to be read for a while after its step has played, and then some.
    When a
    # demo: [window right] [show diagram] Two.
    And b
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 6} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	held := false
	for _, seg := range CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1}).Segments {
		switch {
		case seg.Kind == "hold" && seg.Step == 0:
			held = true
			if seg.Window != "" {
				t.Errorf("what waits for the first line, at %.1f s: the window stands %q, before the step that moves it", seg.Start, seg.Window)
			}
		case seg.Step == 1 && seg.Window != "right":
			t.Errorf("the second step's %s: the window stands %q", seg.Kind, seg.Window)
		}
	}
	if !held {
		t.Fatal("nothing waits for the first line to be read")
	}
}

// What a cue says can show a while after its step begins, over the step as
// it plays ([at]), and stay as long as the cue says ([for]).
func TestWhatIsSaidAtItsMoment(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: One.
    When a
    # demo: [at 1.5s] [for 4s] Two, over its step.
    And b
    # demo: Three.
    And c
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 6, 8} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	tl := Cut(take, s, DefaultPace)
	if len(tl.Subtitles) != 3 {
		t.Fatalf("the subtitles: %+v", tl.Subtitles)
	}
	one, two, three := tl.Subtitles[0], tl.Subtitles[1], tl.Subtitles[2]
	if two.Start != round(tl.Starts[1]+1.5) || two.At != 1.5 || two.For != 4 {
		t.Errorf("two: %+v, its step begins at %v", two, tl.Starts[1])
	}
	if one.End != two.Start {
		t.Errorf("one ends at %v, two begins at %v", one.End, two.Start)
	}
	if two.End != round(two.Start+4) || three.Start < two.End {
		t.Errorf("two stays from %v to %v, three begins at %v", two.Start, two.End, three.Start)
	}
	if !slices.Contains(tl.Beats, two.Start) || !slices.IsSorted(tl.Beats) {
		t.Errorf("the beats: %v", tl.Beats)
	}
}

// A transition can be of one thing in the picture: the window that changes
// under the diagram, or a surface that comes as the scene changes.
func TestATransitionOfOneThing(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: One.
    When a
    # demo: [animate slide window up for 0.6s] Two.
    And b
    # demo: [show browser + diagram] [animate iris browser] Three.
    And c
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 6, 8} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	tl := CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur"})
	var two, three *Segment
	for i := range tl.Segments {
		if seg := &tl.Segments[i]; seg.Kind == "step" && seg.Step == 1 {
			two = seg
		} else if seg.Kind == "step" && seg.Step == 2 {
			three = seg
		}
	}
	if w := two.Things["window"]; w == nil || w.Kind != "slide" || w.Side != "up" || w.Over != 0.6 || w.Cue == nil || *w.Cue != (Ref{5, 0}) || two.Lead != 0 {
		t.Errorf("step two's window: %+v, its lead %v", w, two.Lead)
	}
	if b := three.Things["browser"]; b == nil || b.Kind != "iris" || b.Over != 0.6 || three.Camera == nil || three.Camera.Move != "glide" {
		t.Errorf("step three's browser: %+v, its camera %+v", b, three.Camera)
	}
}

// Before an audience the show waits at each beat's end: a move plays within
// the beat it starts in, sooner where it would go past it, and no longer than
// the beat.
func TestALiveMoveFitsItsBeat(t *testing.T) {
	moves := []Move{
		{Kind: "push", Start: 1, Over: 1},     // within its beat: as it is
		{Kind: "rotate", Start: 4.5, Over: 2}, // past the beat's end at 5: sooner
		{Kind: "spin", Start: 5.5, Over: 3},   // longer than its beat, from 5 to 7
		{Kind: "drift", Start: 7.5, Over: 6},  // in the last beat, which has no end
	}
	fitBeats(moves, []float64{0, 5, 7})
	want := [][2]float64{{1, 1}, {3, 2}, {5, 2}, {7.5, 6}}
	for i, m := range moves {
		if m.Start != want[i][0] || m.Over != want[i][1] {
			t.Errorf("%s: from %v for %v, want from %v for %v", m.Kind, m.Start, m.Over, want[i][0], want[i][1])
		}
	}
}

// A project's settings say how its videos go where cues say nothing: whether
// the video picks how its scenes change, how a card comes, the motions its
// scripts add, and its defaults, which every motion's options come from.
func TestTheProjectsSettings(t *testing.T) {
	var st Settings
	if err := json.Unmarshal([]byte(`{
		"auto": false, "card": "slide",
		"own": {"camera": ["lift"], "animate": ["wobble"], "look": ["studio"]},
		"defaults": {"animate": {"slide": {"for": 0.8}}, "camera": {"rotate": {"angle": 45}}},
		"backs": "hidden"
	}`), &st); err != nil {
		t.Fatal(err)
	}
	style := st.style()
	if !style.Cues || style.Card != "slide" || style.Backs != "hidden" {
		t.Errorf("the style: %+v", style)
	}
	if got := style.forOf("slide"); got != 0.8 {
		t.Errorf("a slide takes %v, want the project's 0.8", got)
	}
	if got := style.forOf("dissolve"); got != 0.5 {
		t.Errorf("a dissolve takes %v, want its own 0.5", got)
	}
	if got := style.forOf("out"); got != style.Move {
		t.Errorf("drawing back takes %v, want a glide's %v", got, style.Move)
	}
	k := st.known()
	if !slices.Equal(k.CameraMoves, []string{"lift"}) || !slices.Contains(k.Animations, "wobble") || !slices.Contains(k.Looks, "studio") {
		t.Errorf("what the project adds: %+v", k)
	}
	said, m, problem := readMotion(WhoCamera, []string{"rotate"}, nil, nil)
	if problem != "" {
		t.Fatal(problem)
	}
	if mv := st.Defaults.move(WhoCamera, said, m); mv.Angle != 45 || mv.Over != 2.5 {
		t.Errorf("a rotation with the project's angle: %+v", mv)
	}
	if problem := st.Defaults.check(k.own()); problem != "" {
		t.Errorf("the defaults: %s", problem)
	}
	bad := Defaults{"camera": {"rotate": {"near": "2x"}}}
	if problem := bad.check(k.own()); !strings.Contains(problem, "does not take near") {
		t.Errorf("a default a rotation does not take: %q", problem)
	}
}

// secondToGo are a project's defaults that have the camera take a second to
// go from one scene to the next.
var secondToGo = Defaults{WhoAnimate: {"glide": {"for": 1.0}, "swing": {"for": 1.0}}}

// An animation is at any moment, of a surface, several or everything, and
// goes forward, from how they are to its end, or reverse, played back. On
// everything where the scene changes, with no way, it is how the scene
// changes.
func TestAnimationsGoForwardOrReverseAtAnyMoment(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: [animate dissolve everything reverse] One.
    When a
    # demo: [show browser + diagram] [animate iris everything forward at 0.5s] [animate slide browser + diagram reverse up] Two.
    And b
    # demo: [animate turn browser reverse 60deg at 1s] [animate dissolve everything] Three.
    And c
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 6, 8} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	tl := CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur"})
	var got []string
	for _, m := range tl.Animations {
		got = append(got, fmt.Sprintf("%s %s %s %s at %.2f", m.Kind, m.Surface, m.Way, m.Side, m.Start))
	}
	st := tl.Starts
	want := []string{
		fmt.Sprintf("dissolve everything reverse  at %.2f", st[0]),
		fmt.Sprintf("iris everything forward  at %.2f", st[1]+0.5),
		fmt.Sprintf("slide browser + diagram reverse up at %.2f", st[1]),
		fmt.Sprintf("turn browser reverse right at %.2f", st[2]+1),
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the animations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// In the same scene, everything with no way is what changes there.
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 2 && (seg.Camera != nil && seg.Camera.Move == "dissolve") {
			t.Errorf("step three, in the scene before's surfaces, changes the scene: %+v", seg.Camera)
		}
	}
	// What a cue says that is not an animation's way.
	for cue, want := range map[string]string{
		"[animate dissolve browser in]":           "forward or reverse, not in",
		"[animate dissolve everything + browser]": "+ joins two surfaces",
		"[animate glide browser]":                 "does not go as the scene changes, on everything",
		"[animate none everything]":               "there is no animation none",
		"[animate merge browser at 1s]":           "it takes no at",
		"[animate cut browser]":                   "cut is a call",
	} {
		s, _ := ParseScript("f.demo.feature", []byte("Feature: f\n  Scenario: s\n    # demo: "+cue+"\n    When a\n"), Known{})
		if len(s.Problems) != 1 || !strings.Contains(s.Problems[0].Message, want) {
			t.Errorf("%s: %v, want %q", cue, s.Problems, want)
		}
	}
}

// The video moves only where a cue says: where the scene changes, a card
// comes and goes, a step fails or the video ends, nothing moves of itself,
// unless the project has auto, which has it glide, blur its cards in and
// out, come in on a failed step and draw back at the end.
func TestTheVideoAddsNothingByItself(t *testing.T) {
	const feature = `# demo: [card 2s] A card
Feature: f
  Scenario: s
    # demo: [show terminal] One.
    When a
    # demo: [show terminal + editor] Two.
    And b
    # demo: [show phone] Three.
    And c
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{Surfaces: []string{"terminal", "editor"}})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 3, Passed: false}
	for i, line := range []int{5, 7, 9} {
		status := "passed"
		if i == 2 {
			status = "failed"
		}
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: status, Start: float64(i), End: float64(i) + 0.5})
	}
	moved := func(tl *Timeline) (moves []string) {
		for _, seg := range tl.Segments {
			if seg.Camera != nil && (seg.Camera.Move != "cut" || seg.Camera.Framing != "") {
				moves = append(moves, seg.Kind+" "+seg.Camera.Move+" "+seg.Camera.Framing)
			}
		}
		for _, m := range tl.Animations {
			moves = append(moves, m.Surface+" "+m.Kind)
		}
		return moves
	}
	tl := CutWith(take, s, DefaultPace, Settings{}.style())
	if got := moved(tl); len(got) > 0 || tl.Auto {
		t.Errorf("with no cue, the video moves by itself: %v (auto %v)", got, tl.Auto)
	}
	on := true
	tl = CutWith(take, s, DefaultPace, Settings{Auto: &on}.style())
	got := strings.Join(moved(tl), ", ")
	for _, want := range []string{"card blur", "step swing", "close"} {
		if !strings.Contains(got, want) {
			t.Errorf("with auto, the video's own moves: %s, want %q among them", got, want)
		}
	}
	if !tl.Auto || tl.AutoBy != "project" {
		t.Error("with auto, the timeline does not say so: the stage dissolves the window only then")
	}
	// [auto] in the file: gentle ones only, a glide where the scene changes
	// and the card's blur, and no close look at the step that failed.
	gentle, err := ParseScript("f.demo.feature", []byte(strings.Replace(feature, "# demo: [card 2s] A card", "# demo: [auto] [card 2s] A card", 1)), Known{Surfaces: []string{"terminal", "editor"}})
	if err != nil || len(gentle.Problems) > 0 {
		t.Fatal(err, gentle.Problems)
	}
	tl = CutWith(take, gentle, DefaultPace, Settings{}.style())
	got = strings.Join(moved(tl), ", ")
	if !strings.Contains(got, "card blur") || !strings.Contains(got, "step glide") || strings.Contains(got, "swing") || strings.Contains(got, "close") || tl.AutoBy != "file" || tl.Auto {
		t.Errorf("with [auto], the video's own moves: %s (by %q, the window's fade %v), want glides and the card's blur only", got, tl.AutoBy, tl.Auto)
	}
}

// A card goes where its cue puts it: as large as the picture, partway
// through a step, which waits for it, with what is later in the step later
// by it; smaller, beside what the picture shows, the step playing on, and
// what the picture shows making room as the card comes and giving it back
// as it goes.
func TestACardAnywhere(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: [show terminal] One.
    When a
    # demo: [card 2s at 1s solid] Meanwhile
    # demo: [camera zoom 2x at 1.5s]
    And b
    # demo: [card 3s at 0.5s 0.4x left] [animate dissolve card for 0.5s] [animate dissolve card at 2.5s for 0.5s] Beside it
    And c
    And d
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{Surfaces: []string{"terminal"}})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
	for i, line := range []int{4, 7, 9, 10} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i * 2), End: float64(i*2) + 1.5})
	}
	tl := CutWith(take, s, DefaultPace, Settings{}.style())
	var b []Segment
	var card *Segment
	for i, seg := range tl.Segments {
		if seg.Step == 1 && seg.Kind == "step" {
			b = append(b, seg)
		}
		if seg.Kind == "card" {
			card = &tl.Segments[i]
		}
	}
	// The step plays to 1s, the card has its 2s, and the step goes on from
	// where it was; the zoom at 1.5s of the step is after the card.
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-3 }
	if card == nil || len(b) != 2 || !near(card.Start, b[0].End) || !near(b[1].Start, card.End) || !near(b[0].End-b[0].Start, 1) || !near(b[1].From, b[0].To) || !near(card.From, b[0].To) || card.Step != 1 {
		t.Fatalf("step two and its card: %+v, %+v", b, card)
	}
	if len(tl.Camera) != 1 || !near(tl.Camera[0].Start, b[0].Start+1.5+2) {
		t.Errorf("the zoom at 1.5s of a step with a 2s card at 1s: %+v, want it at %.2f", tl.Camera, b[0].Start+3.5)
	}
	// The smaller card: beside the terminal, at its left, from 0.5s into
	// step three for 3s, over steps three and four, and no time of its own.
	var laid []Segment
	for _, seg := range tl.Segments {
		if seg.Card != nil {
			laid = append(laid, seg)
		}
	}
	if len(laid) < 2 {
		t.Fatalf("the segments with the smaller card: %+v", laid)
	}
	first, last := laid[0], laid[len(laid)-1]
	if !near(first.Start, tl.Starts[2]+0.5) || !near(last.End, first.Start+3) || first.Card.Scale != 0.4 || first.Card.Place != "left" || first.Card.Text != "Beside it" || !slices.Contains(first.Show, "card") {
		t.Errorf("the smaller card: from %.2f to %.2f, %+v, showing %v; want from %.2f for 3s, 0.4 of the picture at the left", first.Start, last.End, first.Card, first.Show, tl.Starts[2]+0.5)
	}
	// The terminal makes room as the card comes, and takes it back as it
	// goes, over the card's own dissolves.
	var back *Segment
	for i := range tl.Segments {
		if near(tl.Segments[i].Start, last.End) {
			back = &tl.Segments[i]
		}
	}
	if first.Camera == nil || first.Camera.Move != "merge" || first.Camera.Over != 0.5 || back == nil || back.Camera == nil || back.Camera.Move != "merge" || slices.Contains(back.Show, "card") {
		t.Errorf("the terminal making room: as the card comes %+v, as it goes %+v", first.Camera, back)
	}
	// What a card's cue may say.
	for cue, want := range map[string]string{
		"[card 3s 2x]":         "as large as the picture (1x) or smaller",
		"[card 3s right]":      "stands beside nothing",
		"[card 3s at]":         "at takes a time",
		"[card 3s 4s]":         "one time",
		"[card 3s sideways]":   "card takes how long it stays",
		"[card 3s blur solid]": "one background",
	} {
		s, _ := ParseScript("f.demo.feature", []byte("Feature: f\n  Scenario: s\n    # demo: "+cue+" A card\n    When a\n"), Known{})
		if len(s.Problems) != 1 || !strings.Contains(s.Problems[0].Message, want) {
			t.Errorf("%s: %v, want %q", cue, s.Problems, want)
		}
	}
}

// merge goes as the scene changes: on everything, it is how the whole scene
// changes; on the surfaces it names, it is how each of them goes to the next
// scene, even one in both, which the cut keeps for the stage.
func TestMergeGoesAsTheSceneChanges(t *testing.T) {
	for _, tc := range []struct {
		cue, scene string
		things     []string
	}{
		{"[animate merge everything]", "merge", nil},
		{"[animate merge terminal + editor]", "", []string{"editor", "terminal"}},
	} {
		feature := `Feature: f
  Scenario: s
    # demo: [show terminal] One.
    When a
    # demo: [show terminal + editor] ` + tc.cue + ` Two.
    And b
`
		s, err := ParseScript("f.demo.feature", []byte(feature), Known{Surfaces: []string{"terminal", "editor"}})
		if err != nil || len(s.Problems) > 0 {
			t.Fatal(tc.cue, err, s.Problems)
		}
		take := &Take{Version: TakeVersion, Scenario: "s", Line: 2, Passed: true}
		for i, line := range []int{4, 6} {
			take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
		}
		tl := CutWith(take, s, DefaultPace, Settings{}.style())
		var two *Segment
		for i := range tl.Segments {
			if tl.Segments[i].Kind == "step" && tl.Segments[i].Step == 1 {
				two = &tl.Segments[i]
			}
		}
		if two == nil {
			t.Fatal(tc.cue, "no step two")
		}
		move := ""
		if two.Camera != nil && two.Camera.Move != "cut" {
			move = two.Camera.Move
		}
		things := slices.Sorted(maps.Keys(two.Things))
		if move != tc.scene || !slices.Equal(things, tc.things) || len(tl.Animations) > 0 {
			t.Errorf("%s: the scene changes by %q, its things %v, its animations %+v; want %q and %v", tc.cue, move, things, tl.Animations, tc.scene, tc.things)
		}
	}
}

// Where the video leaves out the steps that set a demo up, what a cue on them
// has happen is where they would begin: the picture the demo opens on, read
// over as it begins.
func TestTheFirstPictureComesInAfterTheStepsLeftOut(t *testing.T) {
	const feature = `Feature: f
  # demo: [animate dissolve everything reverse] An introduction, read over the first picture.
  Scenario: s
    # demo: [cut]
    Given a
    # demo: [action] One.
    When b
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 3, Passed: true}
	for i, line := range []int{5, 7} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	tl := CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur"})
	if len(tl.Segments) == 0 || len(tl.Animations) != 1 {
		t.Fatalf("segments %+v, animations %+v", tl.Segments, tl.Animations)
	}
	m, first := tl.Animations[0], tl.Segments[0]
	if m.Kind != "dissolve" || m.Surface != Everything || m.Way != WayReverse || m.Start != first.Start || m.Over != 0.5 || m.Cue != (Ref{2, 0}) {
		t.Errorf("the first picture comes in by %+v, want a dissolve in reverse at %v, its start", m, first.Start)
	}
}

// A card's animations are at their moments from its start, on its cue, as
// any surface's, with what is behind its words. Where its cue says nothing
// of them, it comes in reverse by the project's cards' animation, but where
// the video opens on it, and goes forward by it to its end.
func TestACardsAnimations(t *testing.T) {
	const feature = `# demo: [card 2s] A title
Feature: f
  Scenario: s
    When a
    # demo: [card 3s solid] [animate scale card reverse 0.5x] [animate slide card forward up at 2.5s] [animate spin card at 1s] One hour later
    And b
    # demo: [card clear] Later still
    And c
`
	s, err := ParseScript("f.demo.feature", []byte(feature), Known{})
	if err != nil || len(s.Problems) > 0 {
		t.Fatal(err, s.Problems)
	}
	take := &Take{Version: TakeVersion, Scenario: "s", Line: 3, Passed: true}
	for i, line := range []int{4, 6, 8} {
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: string(rune('a' + i)), Line: line, Status: "passed", Start: float64(i), End: float64(i) + 0.5})
	}
	tl := CutWith(take, s, DefaultPace, Style{Look: LookSet, Move: 1, Transition: 0.5, Card: "blur"})
	cards := map[string]Segment{}
	for _, seg := range tl.Segments {
		if seg.Kind == "card" {
			cards[seg.Text] = seg
		}
	}
	var got []string
	for _, m := range tl.Animations {
		for text, c := range cards {
			if m.Surface == "card" && m.Start >= c.Start-1e-6 && m.Start < c.End {
				got = append(got, fmt.Sprintf("%s: %s %s %s at %.1f, own %v", text, m.Kind, m.Way, m.Side, m.Start-c.Start, m.Cue.Line > 0))
			}
		}
	}
	slices.Sort(got)
	want := []string{
		"A title: blur forward  at 1.5, own false",
		"Later still: blur forward  at 2.5, own false",
		"Later still: blur reverse  at 0.0, own false",
		"One hour later: scale reverse  at 0.0, own true",
		"One hour later: slide forward up at 2.5, own true",
		"One hour later: spin  right at 1.0, own true",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the cards' animations:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if cards["One hour later"].Background != "solid" || cards["Later still"].Background != "clear" || cards["A title"].Background != "blur" {
		t.Errorf("what is behind the cards' words: %+v", cards)
	}
	s, _ = ParseScript("f.demo.feature", []byte("Feature: f\n  Scenario: s\n    # demo: [card 3s purple] A title\n    When a\n"), Known{})
	if len(s.Problems) != 1 || !strings.Contains(s.Problems[0].Message, "blur, solid, clear") {
		t.Errorf("a card of a background there is not: %v", s.Problems)
	}
}

// With a page time, a file or a command's output longer than a page shows for
// that long a page: the picture holds past the step, as long as its pages need.
func TestCutHoldsEachPage(t *testing.T) {
	lines := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "line %d\n", i+1)
		}
		return b.String()
	}
	take := &Take{Steps: []TakeStep{
		{
			Keyword: "When", Text: "the axx command is run", Line: 3, Pack: "cli", Status: "passed", Start: 0, End: 1,
			Exchanges: []core.Exchange{{
				Peer: "axx", Kind: "command", Sent: &core.Message{Title: "axx vela generate"},
				Seen: &core.Message{Title: "exit code 0", MediaType: "text/plain", Body: lines(60)},
			}},
		},
		{
			Keyword: "Then", Text: "the compose.yaml file contains \"db\"", Line: 4, Pack: "files", Status: "passed", Start: 1, End: 1.1,
			Exchanges: []core.Exchange{{Peer: "example", Kind: "folder", Seen: &core.Message{Title: "compose.yaml", Body: lines(91)}}},
		},
		{Keyword: "And", Text: "the axx command's exit code is 0", Line: 5, Pack: "cli", Status: "passed", Start: 1.1, End: 1.2},
	}}
	pace := DefaultPace
	pace.Page = 3
	tl := Cut(take, nil, pace)
	if tl.Page != 3 {
		t.Errorf("the timeline's page: %v", tl.Page)
	}
	// From when each text shows to when the next step begins.
	shown := func(step int, from float64) float64 {
		end := 0.0
		for _, seg := range tl.Segments {
			if seg.Step == step || (seg.Kind == "hold" && end > 0 && seg.Start == end) {
				end = seg.End
			}
		}
		return end - from
	}
	var cmd, file Segment
	for _, seg := range tl.Segments {
		switch {
		case seg.Kind == "step" && seg.Step == 0:
			cmd = seg
		case seg.Kind == "step" && seg.Step == 1:
			file = seg
		}
	}
	// 61 lines of a terminal are 2 pages, shown once the command answered;
	// 91 of a file 3, from the step's start.
	if got := shown(0, cmd.Start+0.62*(cmd.End-cmd.Start)); got < 2*3-0.001 {
		t.Errorf("the command's output shows for %v, want 6 seconds: %+v", got, tl.Segments)
	}
	if got := shown(1, file.Start); got < 3*3-0.001 {
		t.Errorf("the file shows for %v, want 9 seconds: %+v", got, tl.Segments)
	}
	// Without a page time, nothing is held for them.
	if Cut(take, nil, DefaultPace).Duration >= tl.Duration {
		t.Error("the pages held nothing")
	}
}
