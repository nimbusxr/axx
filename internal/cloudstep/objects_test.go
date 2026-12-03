package cloudstep_test

import (
	"bytes"
	"context"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/cloudstep"
	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	"github.com/nimbusxr/axx/internal/secrets"
)

// memory is an object store in memory.
type memory struct {
	mu      sync.Mutex
	objects map[string][]byte // container/name
}

func (m *memory) Put(_ context.Context, container, name string, body []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[container+"/"+name] = body
	return nil
}

func (m *memory) Get(_ context.Context, container, name string) ([]byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objects[container+"/"+name]
	return b, ok, nil
}

func (m *memory) List(_ context.Context, container string, _ int) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var names []string
	for k := range m.objects {
		if name, ok := strings.CutPrefix(k, container+"/"); ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

type storagePack struct{ objects cloudstep.Objects }

func (p storagePack) Manifest() core.Manifest {
	return core.Manifest{Name: "storage", Steps: p.objects.Steps()}
}

func TestObjectContent(t *testing.T) {
	st := &memory{objects: map[string][]byte{}}
	pdf, err := os.ReadFile("../filecontent/testdata/manifest.pdf")
	if err != nil {
		t.Fatal(err)
	}
	put := func(name string, body []byte) {
		_ = st.Put(context.Background(), "carrier-drops", name, body, "")
	}
	put("manifests/M-KESTREL-0412.pdf", pdf)
	put("disputes/kestrel-2026-09.csv", []byte("invoice line,parcel,reason\nIL-1,PX-KES-1001,weight differs\nIL-2,PX-KES-1002,\n"))
	put("disputes/kestrel-2026-09.xlsx", workbook(t, [][]any{{"invoice line", "parcel", "amount"}, {"IL-3", "PX-KES-1003", 12.5}}))
	put("photos/crushed-box.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"))

	h := cloudtest.New(t, storagePack{cloudstep.Objects{
		Pack: "storage", Container: "s3 bucket", Object: "object", Example: "carrier-drops",
		Store: func(*core.Scenario) (cloudstep.ObjectStore, error) { return st, nil },
	}})
	h.NewScenario()

	h.OK(`the manifests/M-KESTREL-0412.pdf object in the carrier-drops s3 bucket contains "PX-KES-0412-1 Anna Weber 1200 g"`)
	h.OK(`the manifests/M-KESTREL-0412.pdf object in the carrier-drops s3 bucket contains 'Page two: signed by the driver'`)
	h.OK(`the disputes/kestrel-2026-09.xlsx object in the carrier-drops s3 bucket contains "PX-KES-1003"`)
	h.OK("the disputes/kestrel-2026-09.csv object in the carrier-drops s3 bucket has a row where:", [][]string{
		{"parcel", "PX-KES-1001"}, {"reason", "weight differs"},
	})
	h.OK("the disputes/kestrel-2026-09.csv object in the carrier-drops s3 bucket has a row where:", [][]string{
		{"invoice line", "IL-2"}, {"reason", `""`},
	})
	h.OK("the disputes/kestrel-2026-09.xlsx object in the carrier-drops s3 bucket has a row where:", [][]string{
		{"parcel", "PX-KES-1003"}, {"amount", `"12.5"`},
	})
	// A cell is text (ADR 0014): a value that reads as anything else, or an
	// empty one, fails at once, saying what to write.
	start := time.Now()
	_ = h.Fails("within 5s the disputes/kestrel-2026-09.xlsx object in the carrier-drops s3 bucket has a row where:",
		`amount: 12.5 reads as a decimal, and only text fits here: write "12.5" for the text`,
		[][]string{{"parcel", "PX-KES-1003"}, {"amount", "12.5"}})
	_ = h.Fails("within 5s the disputes/kestrel-2026-09.csv object in the carrier-drops s3 bucket has a row where:",
		`reason: the cell is empty: write "" for the empty text`,
		[][]string{{"invoice line", "IL-2"}, {"reason", ""}})
	if time.Since(start) > 2*time.Second {
		t.Errorf("a value the rule cannot read should fail at once, not after %s", time.Since(start))
	}

	err = h.Fails(`within 1s the manifests/M-KESTREL-0412.pdf object in the carrier-drops s3 bucket contains "PX-KES-0412-3 Anna Weber"`,
		`The manifests/M-KESTREL-0412.pdf object in the carrier-drops s3 bucket did not meet the expectation within 1s: `+
			`its text does not contain "PX-KES-0412-3 Anna Weber". Its text nearest that:`+"\n  PX-KES-0412-1 Anna Weber 1200 g")
	if !core.IsAssertion(err) {
		t.Errorf("a missing text is a failed check: %v", err)
	}
	_ = h.Fails("within 1s the disputes/kestrel-2026-09.csv object in the carrier-drops s3 bucket has a row where:",
		"did not meet the expectation within 1s: no row has parcel=PX-KES-1002, reason=weight differs. Its 2 rows are:\n"+
			"  parcel=PX-KES-1001, reason=weight differs\n  parcel=PX-KES-1002, reason=",
		[][]string{{"parcel", "PX-KES-1002"}, {"reason", "weight differs"}})
	_ = h.Fails("within 1s the disputes/kestrel-2026-09.csv object in the carrier-drops s3 bucket has a row where:",
		`its table has no "zone" column; its columns are: invoice line, parcel, reason`, [][]string{{"zone", "DE-1"}})
	_ = h.Fails(`within 1s the disputes/kestrel-2026-10.csv object in the carrier-drops s3 bucket contains "IL-1"`,
		"The carrier-drops s3 bucket has no object named disputes/kestrel-2026-10.csv after 1s. It has disputes/kestrel-2026-09.csv, disputes/kestrel-2026-09.xlsx")

	// A step that cannot read the object's type errs at once.
	start = time.Now()
	err = h.Fails(`the photos/crushed-box.png object in the carrier-drops s3 bucket contains "IHDR"`,
		"the photos/crushed-box.png object is a binary file (16 bytes), not a file whose text axx reads")
	if core.IsAssertion(err) || time.Since(start) > 5*time.Second {
		t.Errorf("a binary object should be an error at once: %v", err)
	}
	_ = h.Fails("the manifests/M-KESTREL-0412.pdf object in the carrier-drops s3 bucket has a row where:",
		"the manifests/M-KESTREL-0412.pdf object is a PDF, not a table axx reads (CSV, TSV, Excel .xlsx)", [][]string{{"parcel", "PX-KES-1001"}})

	// The checks wait for an object that is still being written.
	put("manifests/M-KESTREL-0413.pdf", pdf[:700])
	put("disputes/kestrel-2026-10.csv", []byte("invoice line,parcel\n"))
	go func() {
		time.Sleep(500 * time.Millisecond)
		put("manifests/M-KESTREL-0413.pdf", pdf)
		put("disputes/kestrel-2026-10.csv", []byte("invoice line,parcel\nIL-9,PX-KES-1009\n"))
	}()
	h.OK(`within 5s the manifests/M-KESTREL-0413.pdf object in the carrier-drops s3 bucket contains "Daily manifest"`)
	h.OK("within 5s the disputes/kestrel-2026-10.csv object in the carrier-drops s3 bucket has a row where:", [][]string{{"parcel", "PX-KES-1009"}})

	// Expected values expand as a step's other arguments do.
	t.Setenv("AXX_TEST_CARRIER", "KESTREL")
	put("summaries/kestrel-2026-09.json", []byte(`{"carrier":"KESTREL","lines":14}`))
	h.OK("the summaries/kestrel-2026-09.json object in the carrier-drops s3 bucket has the following properties:",
		[][]string{{"carrier", "${env:AXX_TEST_CARRIER}"}, {"lines", "14"}})

	// A reference is a string, whatever it expands to: the value is read
	// first (ADR 0014). The step gets the value, and a failure shows an
	// ${env:..} one masked, as a secret.
	put("summaries/kestrel-2026-12.json", []byte(`{"ref":"4101","zip":"01067","none":"","n":4101,"auth":{"token":"s3cret-4101"}}`))
	const props = "within 1s the summaries/kestrel-2026-12.json object in the carrier-drops s3 bucket has the following properties:"
	t.Setenv("AXX_TEST_REF", "4101")
	t.Setenv("AXX_TEST_ZIP", "01067")
	t.Setenv("AXX_TEST_NONE", "")
	t.Setenv("AXX_TEST_TOKEN", "s3cret-4101")
	h.OK(props, [][]string{
		{"ref", "${env:AXX_TEST_REF}"},
		{"zip", "${env:AXX_TEST_ZIP}"},
		{"none", "${env:AXX_TEST_NONE}"},
		{"auth", `{"token":"${env:AXX_TEST_TOKEN}"}`},
	})
	_ = h.Fails(props, `JSON properties do not have the expected values: n`, [][]string{{"n", "${env:AXX_TEST_REF}"}})
	err = h.Fails(props, `JSON properties do not have the expected values: ref`, [][]string{{"ref", "${env:AXX_TEST_TOKEN}"}})
	if m := err.Error(); strings.Contains(m, "s3cret-4101") || !strings.Contains(m, `ref:"`+secrets.Masked+`"`) {
		t.Errorf("the failure should show the secret masked, not its value: %s", m)
	}

	// A property's value means what it says (ADR 0014): typed, strictly.
	put("summaries/kestrel-2026-10.json", []byte(`{"carrier":"KESTREL","lines":14,"postcode":"10115","disputed":5.0}`))
	h.OK("the summaries/kestrel-2026-10.json object in the carrier-drops s3 bucket has the following properties:",
		[][]string{{"lines", "14"}, {"postcode", `"10115"`}, {"disputed", "5.0"}, {"credit", "undefined"}})
	_ = h.Fails("within 1s the summaries/kestrel-2026-10.json object in the carrier-drops s3 bucket has the following properties:",
		`postcode is the string "10115": write "10115"`, [][]string{{"lines", "14"}, {"postcode", "10115"}})
	_ = h.Fails("within 1s the summaries/kestrel-2026-10.json object in the carrier-drops s3 bucket has the following properties:",
		"lines is the integer 14: write 14", [][]string{{"lines", `"14"`}})
	_ = h.Fails("within 1s the summaries/kestrel-2026-10.json object in the carrier-drops s3 bucket has the following properties:",
		"disputed is the decimal 5.0: write 5.0", [][]string{{"disputed", "5"}})
	start = time.Now()
	_ = h.Fails("within 5s the summaries/kestrel-2026-11.json object in the carrier-drops s3 bucket has the following properties:",
		`lines: the cell is empty: write "" for the empty string, null for null, or undefined for no such property`,
		[][]string{{"lines", ""}})
	if time.Since(start) > 2*time.Second {
		t.Errorf("an empty cell should fail at once, not after %s", time.Since(start))
	}
}

func TestObjectStepsSince(t *testing.T) {
	since := func(o cloudstep.Objects) map[string]string {
		out := map[string]string{}
		for _, s := range o.Steps() {
			out[strings.TrimPrefix(s.ID, "p.")] = s.Since
		}
		return out
	}
	o := cloudstep.Objects{Pack: "p", Container: "s3 bucket", Object: "object", Example: "carrier-drops"}
	got := since(o)
	if got["upload"] != "0.1.0" || got["properties"] != "0.1.0" || got["contains"] != "0.1.1" || got["row"] != "0.1.1" {
		t.Errorf("the storage packs' steps: %v", got)
	}
	o.Since = "0.1.1"
	for id, v := range since(o) {
		// The check that an object is gone came later than every pack, in a
		// release it does not name yet.
		if v != "0.1.1" && id != "absent" {
			t.Errorf("%s of a pack introduced in 0.1.1 is since %s", id, v)
		}
	}
	checks := o.Checks()
	if len(checks) != 6 || checks[0].ID != "p.has" {
		t.Errorf("the checks: %d, first %s", len(checks), checks[0].ID)
	}
}

func TestObjectGone(t *testing.T) {
	st := &memory{objects: map[string][]byte{}}
	put := func(name string) { _ = st.Put(context.Background(), "carrier-drops", name, []byte("x"), "") }
	del := func(name string) {
		st.mu.Lock()
		delete(st.objects, "carrier-drops/"+name)
		st.mu.Unlock()
	}
	put("incoming/kestrel-2026-09.csv")
	put("incoming/heron-2026-09.csv")
	put("incoming/heron-2026-10.csv")
	put("archive/kestrel-2026-08.csv")

	h := cloudtest.New(t, storagePack{cloudstep.Objects{
		Pack: "storage", Container: "s3 bucket", Object: "object", Example: "carrier-drops",
		Store: func(*core.Scenario) (cloudstep.ObjectStore, error) { return st, nil },
	}})
	h.NewScenario()

	// One that was never there, at once; one a service moves away, once it is gone.
	h.OK("the carrier-drops s3 bucket has no object named incoming/linden-2026-09.csv")
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(500 * time.Millisecond)
		del("incoming/kestrel-2026-09.csv")
	}()
	start := time.Now()
	h.OK("within 10s the carrier-drops s3 bucket has no object named incoming/kestrel-2026-09.csv")
	if time.Since(start) > 5*time.Second {
		t.Error("the wait should end as soon as the object is gone")
	}
	<-done

	// A name with a *: no object may match it.
	_ = h.Fails("within 1s the carrier-drops s3 bucket has no object named incoming/heron-*.csv",
		"still has 2 objects named incoming/heron-*.csv after 1s: incoming/heron-2026-09.csv, incoming/heron-2026-10.csv")
	h.OK("the carrier-drops s3 bucket has no object named incoming/kestrel-*.csv")
	_ = h.Fails("within 1s the carrier-drops s3 bucket has no object named archive/kestrel-2026-08.csv",
		"still has an object named archive/kestrel-2026-08.csv after 1s")
}

func workbook(t *testing.T, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow("Sheet1", cell, &r); err != nil {
			t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
