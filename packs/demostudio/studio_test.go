package demostudio

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/demo"
)

const holdFeature = `# demo: [card 3s] Holding a parcel at the depot
Feature: Hold a parcel

  Scenario: A shop holds a parcel
    # demo: [cut]
    Given the parcels service with the following properties:
      | url | http://localhost:8080 |

    # demo: [action] Ms Okafor is away until Friday.
    #       Her shop asks us to hold her parcel.
    When a PUT request to /api/parcels/PX-1/hold
    # demo: [2s] The depot's database has the hold at once.
    Then a selection of rows is retrieved from the parcels.holds table where:
      | parcel_ref | PX-1 |
`

func holdTake() *demo.Take {
	return &demo.Take{
		Version: demo.TakeVersion, Feature: "features/hold.demo.feature", Scenario: "A shop holds a parcel", Line: 4, Passed: true,
		Peers: []demo.Peer{{Name: "parcels", Kind: "service"}, {Name: "parcels-db", Kind: "database"}},
		Steps: []demo.TakeStep{
			{Keyword: "Given", Text: "the parcels service with the following properties:", Line: 6, Pack: "rest", Status: "passed", End: 0.001, Exchanges: []core.Exchange{{Peer: "parcels", Kind: "service"}}},
			{
				Keyword: "When", Text: "a PUT request to /api/parcels/PX-1/hold", Line: 11, Pack: "rest", Status: "passed", Start: 0.01, End: 0.05,
				Exchanges: []core.Exchange{{
					Peer: "parcels", Kind: "service", Address: "http://localhost:8080",
					Sent: &core.Message{Title: "PUT /api/parcels/PX-1/hold", MediaType: "application/json", Body: `{"reason":"Recipient is away"}`},
					Seen: &core.Message{Title: "200 OK", MediaType: "application/json", Body: `{"reference":"PX-1"}`},
				}},
			},
			{
				Keyword: "Then", Text: "a selection of rows is retrieved from the parcels.holds table where:", Line: 13, Pack: "sql", Status: "passed", Start: 0.05, End: 0.06,
				Exchanges: []core.Exchange{{
					Peer: "parcels-db", Kind: "database",
					Sent: &core.Message{Title: "select parcels.holds where parcel_ref = PX-1"},
					Seen: &core.Message{Title: "1 row", MediaType: "application/json", Body: `[{"parcel_ref":"PX-1"}]`},
				}},
			},
		},
	}
}

// open is a demo open in the studio, its file in a folder of the test's.
func open(t *testing.T) *workshop {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "features", "hold.demo.feature")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(holdFeature), 0o644); err != nil {
		t.Fatal(err)
	}
	o := &demo.Opened{ProjectDir: dir, File: file, URI: "features/hold.demo.feature", Dir: filepath.Join(dir, ".axx", "demo", "hold")}
	if err := o.Reread(); err != nil {
		t.Fatal(err)
	}
	return &workshop{demo: o, takes: []*demo.Take{holdTake()}}
}

func (w *workshop) file(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(w.demo.File)
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func TestACueIsWrittenAnew(t *testing.T) {
	for _, c := range []struct {
		name string
		edit edit
		was  string
		is   string
	}{
		{
			"what it says",
			edit{Line: 12, Directions: "[2s]", Text: "The depot's database holds it at once."},
			"    # demo: [2s] The depot's database has the hold at once.\n",
			"    # demo: [2s] The depot's database holds it at once.\n",
		},
		{
			"what it directs",
			edit{Line: 12, Directions: "[show table]  [window right] [2.5s] [pause 1s]", Text: "The depot's database has the hold at once."},
			"    # demo: [2s] The depot's database has the hold at once.\n",
			"    # demo: [show table] [window right] [2.5s] [pause 1s] The depot's database has the hold at once.\n",
		},
		{
			"a cue of two lines, as one",
			edit{Line: 9, Directions: "[action]", Text: "Her shop asks us to hold her parcel."},
			"    # demo: [action] Ms Okafor is away until Friday.\n    #       Her shop asks us to hold her parcel.\n",
			"    # demo: [action] Her shop asks us to hold her parcel.\n",
		},
		{
			"more than a line holds",
			edit{Line: 12, Text: "The depot's database has the hold at once, and the parcel stays on its shelf until Friday evening, when the hold ends."},
			"    # demo: [2s] The depot's database has the hold at once.\n",
			"    # demo: The depot's database has the hold at once, and the parcel stays on its shelf until\n    #       Friday evening, when the hold ends.\n",
		},
		{
			"many directions, and words that do not fit beside them",
			edit{Line: 12, Directions: "[2s] [window right] [camera rotate] [show terminal] [animate slide everything right] [pause 5.8s]", Text: "The depot's database has the hold at once."},
			"    # demo: [2s] The depot's database has the hold at once.\n",
			"    # demo: [2s] [window right] [camera rotate] [show terminal] [animate slide everything right] [pause 5.8s]\n    #       The depot's database has the hold at once.\n",
		},
		{
			"taken out",
			edit{Line: 12},
			"    # demo: [2s] The depot's database has the hold at once.\n",
			"",
		},
		{
			"a new one",
			edit{Above: 13, Directions: "[pause 2s]", Text: "And there it stays."},
			"    Then a selection of rows",
			"    # demo: [pause 2s] And there it stays.\n    Then a selection of rows",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := open(t)
			if err := w.edit(c.edit); err != nil {
				t.Fatal(err)
			}
			if got, want := w.file(t), strings.Replace(holdFeature, c.was, c.is, 1); got != want {
				t.Fatalf("the file:\n%s\nwant:\n%s", got, want)
			}
			if len(w.demo.Script.Problems) > 0 {
				t.Fatalf("the cues have mistakes: %+v", w.demo.Script.Problems)
			}
			// It is taken back: the file is what it was.
			if err := w.undo(); err != nil {
				t.Fatal(err)
			}
			if got := w.file(t); got != holdFeature {
				t.Fatalf("the file, with the change taken back:\n%s", got)
			}
		})
	}
}

// What a cue says is the same however many lines it is written on.
func TestALongCueSaysTheSame(t *testing.T) {
	w := open(t)
	said := "The depot's database has the hold at once, and the parcel stays on its shelf until Friday evening, when the hold ends."
	if err := w.edit(edit{Line: 12, Directions: "[2s]", Text: said}); err != nil {
		t.Fatal(err)
	}
	st := w.state()
	var cue *cue
	for i := range st.Cues {
		if st.Cues[i].Line == 12 {
			cue = &st.Cues[i]
		}
	}
	if cue == nil || cue.Text != said || cue.Last != 13 || cue.Step != 2 {
		t.Fatalf("the cue: %+v, want it on lines 12 to 13, at the selection, saying %q", cue, said)
	}
	// The video says it, and says which cue it is.
	found := false
	for _, s := range st.Timeline.Subtitles {
		if s.Text == said && len(s.Lines) == 1 && s.Lines[0] == 12 {
			found = true
		}
	}
	if !found {
		t.Fatalf("the video's subtitles: %+v", st.Timeline.Subtitles)
	}
}

// The run lays out every step as the video would show it if it left out
// none: the step a [cut] leaves out has its place and length there, before
// the step its [action] shows again, and the card is there too.
func TestTheRunHasTheStepsTheVideoLeavesOut(t *testing.T) {
	st := open(t).state()
	if len(st.Run.Steps) != 3 {
		t.Fatalf("the run's steps: %+v", st.Run.Steps)
	}
	if st.Timeline.Starts[0] >= 0 && st.Timeline.Starts[0] < st.Timeline.Starts[1]-0.01 {
		t.Fatalf("the video shows the step it leaves out: %v", st.Timeline.Starts)
	}
	given, when := st.Run.Steps[0], st.Run.Steps[1]
	if given.End-given.Start < 0.5 || given.End > when.Start+0.01 || when.End <= when.Start {
		t.Fatalf("the run's steps: %+v, want the left-out Given before the When, with a length of its own", st.Run.Steps)
	}
	if len(st.Run.Cards) != 1 || st.Run.Cards[0].Line != 1 || st.Run.Cards[0].End > given.Start+0.01 {
		t.Fatalf("the run's cards: %+v", st.Run.Cards)
	}
	if st.Run.Duration <= st.Timeline.Duration {
		t.Fatalf("the run is %.2fs and the video %.2fs: the run has the step the video leaves out too", st.Run.Duration, st.Timeline.Duration)
	}
}

// A change that would leave a mistake in a cue is refused, with what the
// mistake is, and the file stays as it is.
func TestAChangeThatLeavesAMistakeIsRefused(t *testing.T) {
	w := open(t)
	err := w.edit(edit{Line: 12, Directions: "[show nowhere]", Text: "The depot's database has the hold at once."})
	if err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Fatalf("a cue that shows a surface there is none of: %v", err)
	}
	if got := w.file(t); got != holdFeature {
		t.Fatalf("the file changed:\n%s", got)
	}
	if st := w.state(); st.Undo != 0 || len(st.Problems) != 0 {
		t.Fatalf("the studio after a change it refused: %d to take back, %+v", st.Undo, st.Problems)
	}
	// A line that is no cue of the file as it is now.
	if err := w.edit(edit{Line: 14, Text: "No cue is here."}); err == nil || !strings.Contains(err.Error(), "line 14") {
		t.Fatalf("a change to a line that is no cue: %v", err)
	}
}

// The file is read again when it changed in an editor: the studio shows
// what it says now.
func TestTheFileChangedInAnEditor(t *testing.T) {
	w := open(t)
	before := w.state().Version
	changed := strings.Replace(holdFeature, "has the hold at once", "has it", 1)
	if err := os.WriteFile(w.demo.File, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	st := w.state()
	if st.Version == before {
		t.Fatal("the studio did not read the file again")
	}
	said := ""
	for _, s := range st.Timeline.Subtitles {
		said += s.Text + "|"
	}
	if !strings.Contains(said, "The depot's database has it.") {
		t.Fatalf("the video says: %s", said)
	}
}

// A file that changed is read again whatever its time says: a file system's
// clock moves in ticks (some of Windows's of 15 ms), and an editor's change
// in the tick of the studio's last read leaves the file's time as it was.
func TestTheFileChangedWithinATickOfItsClock(t *testing.T) {
	w := open(t)
	before := w.state().Version
	info, err := os.Stat(w.demo.File)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(holdFeature, "has the hold at once", "has it", 1)
	if err := os.WriteFile(w.demo.File, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(w.demo.File, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	st := w.state()
	if st.Version == before {
		t.Fatal("the studio did not read the file again")
	}
	said := ""
	for _, s := range st.Timeline.Subtitles {
		said += s.Text + "|"
	}
	if !strings.Contains(said, "The depot's database has it.") {
		t.Fatalf("the video says: %s", said)
	}
	// And a file that is as it was is not read again, whatever its time says.
	later := info.ModTime().Add(time.Minute)
	if err := os.Chtimes(w.demo.File, later, later); err != nil {
		t.Fatal(err)
	}
	if again := w.state(); again.Version != st.Version {
		t.Fatalf("the studio read a file again that holds what it held: version %d after %d", again.Version, st.Version)
	}
}

// The studio is a tool of the demo pack's: `axx demo --studio`.
func TestTheStudioIsATool(t *testing.T) {
	for _, tool := range demo.Tools() {
		if tool.Name == "studio" {
			return
		}
	}
	t.Fatal("the demo pack has no studio among its tools")
}

// The answer to a change is the demo as it is after the change: the page
// shows it, and says whether the video changed, from that answer alone.
func TestAChangeIsAnsweredWithTheDemoAfterIt(t *testing.T) {
	w := open(t)
	srv := httptest.NewServer(w.handler(func() {}))
	defer srv.Close()
	res, err := http.Post(srv.URL+"/edit", "application/json", strings.NewReader(`{"line": 12, "directions": "[2s] [window right]", "text": "The depot's database holds it at once."}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var got struct {
		State state  `json:"state"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || got.Error != "" {
		t.Fatal(err, got.Error)
	}
	said, right := false, false
	for _, s := range got.State.Said {
		said = said || s.Text == "The depot's database holds it at once."
	}
	for _, seg := range got.State.Timeline.Segments {
		right = right || seg.Window == "right"
	}
	if !said || !right || got.State.Undo != 1 {
		t.Fatalf("the answer to the change: said %v, the window at the right %v, %d to take back", said, right, got.State.Undo)
	}
}
