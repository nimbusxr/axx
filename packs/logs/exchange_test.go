package logs

import (
	"path/filepath"
	"strings"
	"testing"
)

// The steps say what they looked for in a log and found (core.Exchange), for
// a pack that shows the run: the pattern, the entry that matched, and the
// log's lines round it. A step that failed says nothing.
func TestTheStepsSayWhatTheyFoundInALog(t *testing.T) {
	h := newHarness(t)
	path := filepath.Join(h.dir, "app.log")
	h.ok("the parcels log with the following properties:", []string{"url", "file://" + filepath.ToSlash(path)})
	appendTo(t, path, strings.Join([]string{
		"10:00:01 INFO parcel received reference=PX-1",
		"10:00:02 INFO address checked reference=PX-1",
		"10:00:03 ERROR registration failed reference=PX-1",
		"java.lang.IllegalStateException: address service unavailable",
		"    at example.Parcels.register(Parcels.java:42)",
		"10:00:04 INFO storing parcel PX-9 failed, retrying",
		"10:00:05 INFO storing parcel PX-9 failed, retrying",
		"10:00:06 INFO " + strings.Repeat("x", 400),
		"",
	}, "\n"))
	if got := h.sc.Exchanges(); len(got) != 0 {
		t.Fatalf("registering a log says: %+v", got)
	}

	// An entry: its first line, and the lines round it.
	h.ok("within 1s the parcels log has an entry matching 'ERROR registration failed'")
	got := h.sc.Exchanges()
	if len(got) != 1 {
		t.Fatalf("%d exchanges, want 1: %+v", len(got), got)
	}
	x := got[0]
	if x.Peer != "parcels" || x.Kind != "log" || x.Sent == nil || x.Sent.Title != "entry matching ERROR registration failed" {
		t.Errorf("what was looked for: %+v, %+v", x, x.Sent)
	}
	want := "10:00:01 INFO parcel received reference=PX-1\n10:00:02 INFO address checked reference=PX-1\n10:00:03 ERROR registration failed reference=PX-1\njava.lang.IllegalStateException: address service unavailable"
	if x.Seen == nil || x.Seen.Title != "10:00:03 ERROR registration failed reference=PX-1" || x.Seen.MediaType != "text/plain" || x.Seen.Body != want {
		t.Errorf("what was found: %+v", x.Seen)
	}

	// An entry of several lines is named by its first, and has them all.
	h.ok(`within 1s the parcels log has an entry matching 'reference=PX-1\njava\.lang\.\S+: address service unavailable\n\s+at'`)
	x = h.sc.Exchanges()[1]
	if x.Seen.Title != "10:00:03 ERROR registration failed reference=PX-1" || !strings.HasSuffix(x.Seen.Body, "    at example.Parcels.register(Parcels.java:42)\n10:00:04 INFO storing parcel PX-9 failed, retrying") {
		t.Errorf("an entry of three lines: %+v", x.Seen)
	}

	// Each row of a table says its own entry, in the rows' order.
	h.ok("within 1s the parcels log has entries matching:", []string{"address checked"}, []string{"parcel received"})
	said := h.sc.Exchanges()[2:]
	if len(said) != 2 || said[0].Seen.Title != "10:00:02 INFO address checked reference=PX-1" || said[1].Seen.Title != "10:00:01 INFO parcel received reference=PX-1" {
		t.Errorf("two rows: %+v", said)
	}

	// A count says how many, and each entry's line.
	h.ok("within 1s the parcels log has 2 entries matching 'storing parcel PX-9 failed'")
	x = h.sc.Exchanges()[4]
	if x.Sent.Title != "2 entries matching storing parcel PX-9 failed" || x.Seen.Title != "2 entries" ||
		x.Seen.Body != "10:00:04 INFO storing parcel PX-9 failed, retrying\n10:00:05 INFO storing parcel PX-9 failed, retrying" {
		t.Errorf("a count: %+v, %+v", x.Sent, x.Seen)
	}

	// A long line is cut.
	h.ok("within 1s the parcels log has an entry matching 'INFO xxxx'")
	if x = h.sc.Exchanges()[5]; len([]rune(x.Seen.Title)) != exchangeLine+1 || !strings.HasSuffix(x.Seen.Title, "…") {
		t.Errorf("a long line: %d characters", len([]rune(x.Seen.Title)))
	}

	// A step that fails says nothing.
	before := len(h.sc.Exchanges())
	_ = h.fails("within 1s the parcels log has an entry matching 'no such entry'", "No entry matched")
	_ = h.fails("within 1s the parcels log has 5 entries matching 'storing parcel'", "want 5")
	if got := len(h.sc.Exchanges()); got != before {
		t.Errorf("failed steps said %d exchanges", got-before)
	}
}
