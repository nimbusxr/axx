package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	messages "github.com/cucumber/messages/go/v35"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/interp"
	"github.com/nimbusxr/axx/internal/match"
)

type recorder struct {
	mu        sync.Mutex
	envelopes []*messages.Envelope
	finished  []*ScenarioResult
	run       *RunResult
}

func (r *recorder) Envelope(e *messages.Envelope) {
	r.mu.Lock()
	r.envelopes = append(r.envelopes, e)
	r.mu.Unlock()
}
func (r *recorder) ScenarioFinished(s *ScenarioResult) { r.finished = append(r.finished, s) }
func (r *recorder) Finish(res *RunResult) error        { r.run = res; return nil }

var counter = core.NewStateKey("test.counter", func(*core.Scenario) *int { n := 0; return &n }, nil)

type fixture struct {
	closed   atomic.Int32
	inflight atomic.Int32
	peak     atomic.Int32
	hookLog  []string
	hookMu   sync.Mutex
}

func (f *fixture) pack() core.Manifest {
	closing := core.NewStateKey("test.closing", func(*core.Scenario) *int { n := 1; return &n },
		func(*core.Scenario, *int) error { f.closed.Add(1); return nil })
	log := func(s string) {
		f.hookMu.Lock()
		f.hookLog = append(f.hookLog, s)
		f.hookMu.Unlock()
	}
	return core.Manifest{
		Name: "test",
		Params: []core.ParamType{{Name: "ordinal", Regexps: []string{`(\d+)(?:st|nd|rd|th)`}, Transform: func(_ *core.Scenario, _ string, g []*string) (any, error) {
			return len(*g[0]), nil
		}}},
		Steps: []core.StepDef{
			{ID: "pass", Expr: "a passing step", Run: func(sc *core.Scenario, _ core.Args) error { *counter.Of(sc)++; _ = closing.Of(sc); return nil }},
			{ID: "fail", Expr: "a failing step", Run: func(*core.Scenario, core.Args) error { return core.Fail("status mismatch", 200, 500) }},
			{ID: "pending", Expr: "a pending step", Run: func(*core.Scenario, core.Args) error { return core.ErrPending }},
			{ID: "panic", Expr: "a panicking step", Run: func(*core.Scenario, core.Args) error { panic("boom") }},
			{ID: "slow", Expr: "a slow step", Timeout: 50 * time.Millisecond, Run: func(sc *core.Scenario, _ core.Args) error {
				<-sc.Context().Done()
				return sc.Context().Err()
			}},
			{ID: "hang", Expr: "a hanging step", Timeout: 20 * time.Millisecond, Run: func(*core.Scenario, core.Args) error {
				time.Sleep(2 * time.Second)
				return nil
			}},
			// It waits four times its timeout for a device other scenarios share,
			// with the clock held, then works well within its time.
			{ID: "held", Expr: "a step waiting for a shared device", Timeout: 50 * time.Millisecond, Run: func(sc *core.Scenario, _ core.Args) error {
				ctx := sc.Context()
				release := sc.Hold()
				select {
				case <-ctx.Done():
					release()
					return ctx.Err()
				case <-time.After(200 * time.Millisecond):
				}
				release()
				time.Sleep(10 * time.Millisecond)
				return ctx.Err()
			}},
			// It waits with the clock held, then outlasts what is left of its time.
			{ID: "held-slow", Expr: "a slow step after waiting for a shared device", Timeout: 50 * time.Millisecond, Run: func(sc *core.Scenario, _ core.Args) error {
				release := sc.Hold()
				time.Sleep(100 * time.Millisecond)
				release()
				<-sc.Context().Done()
				return sc.Context().Err()
			}},
			{ID: "count", Expr: "the counter is {int}", Run: func(sc *core.Scenario, a core.Args) error {
				if got := *counter.Of(sc); got != a.Int(0) {
					return core.Fail("counter", a.Int(0), got)
				}
				return nil
			}},
			{ID: "table", Expr: "a table step:", Arg: core.ArgTable, Table: &core.TableDoc{Columns: []string{"key", "value"}}, Run: func(_ *core.Scenario, a core.Args) error {
				pairs, err := a.Table.Pairs()
				if err != nil {
					return err
				}
				if pairs[0].Value != "v" {
					return core.Fail("table value", "v", pairs[0].Value)
				}
				return nil
			}},
			{ID: "file", Expr: "the {string} file reads {string}", Run: func(sc *core.Scenario, a core.Args) error {
				path, err := sc.ResolvePath(a.String(0))
				if err != nil {
					return err
				}
				b, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if string(b) != a.String(1) {
					return core.Fail("file content", a.String(1), string(b))
				}
				return nil
			}},
			{ID: "busy", Expr: "a busy step", Run: func(*core.Scenario, core.Args) error {
				n := f.inflight.Add(1)
				for {
					p := f.peak.Load()
					if n <= p || f.peak.CompareAndSwap(p, n) {
						break
					}
				}
				time.Sleep(30 * time.Millisecond)
				f.inflight.Add(-1)
				return nil
			}},
			{ID: "ord", Expr: "the[[ {ordinal}]] thing", Run: func(_ *core.Scenario, a core.Args) error {
				if a.IntOr(0, 1) < 1 {
					return errors.New("bad")
				}
				return nil
			}},
			{ID: "dup1", Expr: "an ambiguous step"},
			{ID: "dup2", Expr: "an {word} step"},
		},
		Hooks: []core.Hook{
			{ID: "before", Phase: core.BeforeScenario, Run: func(sc *core.Scenario) error { log("before:" + sc.Name); return nil }},
			{ID: "after", Phase: core.AfterScenario, Run: func(sc *core.Scenario) error { log("after:" + sc.Name); return nil }},
			{ID: "tagged", Phase: core.BeforeScenario, Tags: "@broken", Run: func(*core.Scenario) error { return errors.New("hook exploded") }},
		},
	}
}

func load(t *testing.T, src string) (*feature.Set, []*feature.Pickle) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.feature"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := feature.Load([]string{"."}, dir, (&messages.Incrementing{}).NewId)
	if err != nil {
		t.Fatal(err)
	}
	return set, set.Pickles
}

func newRunner(t *testing.T, f *fixture, set *feature.Set, mod func(*Options)) (*Runner, *recorder) {
	t.Helper()
	reg := match.NewRegistry()
	m := f.pack()
	if err := reg.AddPack("test", m); err != nil {
		t.Fatal(err)
	}
	var hooks []PackHook
	for _, h := range m.Hooks {
		hooks = append(hooks, PackHook{Pack: "test", Hook: h})
	}
	rec := &recorder{}
	opts := Options{
		Registry: reg, Hooks: hooks, Workers: 4, Reporters: []Reporter{rec}, Messages: true, Docs: set.Docs,
		TimeoutGrace: 100 * time.Millisecond,
	}
	if mod != nil {
		mod(&opts)
	}
	r, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return r, rec
}

const suite = `Feature: runner

  Background:
    Given a passing step

  Scenario: happy
    When a passing step
    Then the counter is 2
    And the 3rd thing
    And the thing
    And a table step:
      | k | v |

  Scenario: sad
    When a failing step
    Then a passing step
    And an undefined step here

  Scenario: pending
    Then a pending step

  Scenario: panicky
    Then a panicking step

  Scenario: slow
    Then a slow step

  Scenario: hang
    Then a hanging step

  Scenario: ambiguous
    Then an ambiguous step

  @broken
  Scenario: broken hook
    Then a passing step
`

func byName(res *RunResult) map[string]*ScenarioResult {
	out := map[string]*ScenarioResult{}
	for _, s := range res.Scenarios {
		out[s.Pickle.Name] = s
	}
	return out
}

func TestStatuses(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, suite)
	r, rec := newRunner(t, f, set, nil)
	res := r.Run(context.Background(), pickles)
	got := byName(res)
	want := map[string]Status{
		"happy": Passed, "sad": Failed, "pending": Pending, "panicky": Failed,
		"slow": Failed, "hang": Failed, "ambiguous": Ambiguous, "broken hook": Failed,
	}
	for name, st := range want {
		if got[name] == nil || got[name].Status != st {
			t.Errorf("%s: status %v, want %v", name, got[name].Status, st)
		}
	}
	sad := got["sad"]
	if sad.Steps[1].Status != Failed || !core.IsAssertion(sad.Steps[1].Err) {
		t.Errorf("assertion failure not recorded: %+v", sad.Steps[1])
	}
	if sad.Steps[2].Status != Skipped || sad.Steps[3].Status != Undefined {
		t.Errorf("after failure: %v %v", sad.Steps[2].Status, sad.Steps[3].Status)
	}
	var pe *PanicError
	if !errors.As(got["panicky"].Steps[1].Err, &pe) || pe.Stack == "" {
		t.Errorf("panic not captured: %v", got["panicky"].Steps[1].Err)
	}
	var te *TimeoutError
	if !errors.As(got["slow"].Steps[1].Err, &te) || te.Ignored {
		t.Errorf("slow: %v", got["slow"].Steps[1].Err)
	}
	if !errors.As(got["hang"].Steps[1].Err, &te) || !te.Ignored {
		t.Errorf("hang should be abandoned: %v", got["hang"].Steps[1].Err)
	}
	if len(got["ambiguous"].Steps[1].Candidates) != 2 {
		t.Errorf("candidates: %v", got["ambiguous"].Steps[1].Candidates)
	}
	if bh := got["broken hook"]; bh.Steps[1].Status != Skipped {
		t.Errorf("steps after failing Before hook must be skipped: %v", bh.Steps[1].Status)
	}
	if int(f.closed.Load()) != countPassingScenariosTouching(res) {
		t.Errorf("closers ran %d times", f.closed.Load())
	}
	if len(rec.finished) != len(pickles) || rec.run != res {
		t.Errorf("reporter calls: %d finished", len(rec.finished))
	}
	// After hooks run for every scenario, even failed ones.
	afters := 0
	for _, l := range f.hookLog {
		if strings.HasPrefix(l, "after:") {
			afters++
		}
	}
	if afters != len(pickles) {
		t.Errorf("after hooks ran %d times, want %d", afters, len(pickles))
	}
}

// every scenario whose background ran a passing step touched the closing state
func countPassingScenariosTouching(res *RunResult) int {
	n := 0
	for _, s := range res.Scenarios {
		if len(s.Steps) > 0 && s.Steps[0].Status == Passed {
			n++
		}
	}
	return n
}

// TestHeldTimeWaitsOutsideTheStepsTimeout: a step's timeout is for its own
// work; time it spends held (waiting on what scenarios share) does not count.
func TestHeldTimeWaitsOutsideTheStepsTimeout(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, `Feature: held
  Scenario: waits for a device
    Given a step waiting for a shared device

  Scenario: slow after waiting
    Given a slow step after waiting for a shared device
`)
	r, _ := newRunner(t, f, set, nil)
	got := byName(r.Run(context.Background(), pickles))
	if s := got["waits for a device"]; s == nil || s.Status != Passed {
		t.Errorf("waits for a device: %v (%v)", s.Status, s.Steps[0].Err)
	}
	var te *TimeoutError
	if s := got["slow after waiting"]; s == nil || s.Status != Failed || !errors.As(s.Steps[0].Err, &te) {
		t.Errorf("slow after waiting: %v (%v)", s.Status, s.Steps[0].Err)
	}
}

// A scenario run.exclusiveUses picks runs alone, with no tag.
func TestExclusiveScenariosRunAlone(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, "Feature: p\n  Scenario: solo\n    Given a busy step\n  Scenario: a\n    Given a busy step\n  Scenario: b\n    Given a busy step\n")
	r, _ := newRunner(t, f, set, func(o *Options) {
		o.ExclusiveScenarios = map[*feature.Pickle]bool{pickles[0]: true}
	})
	res := r.Run(context.Background(), pickles)
	if res.Worst() != Passed {
		t.Fatalf("worst = %v", res.Worst())
	}
	for _, sc := range res.Scenarios {
		// Worker 0 is the serial phase's.
		if serial := sc.Worker == 0; serial != (sc.Pickle.Name == "solo") {
			t.Errorf("scenario %s ran on worker %d", sc.Pickle.Name, sc.Worker)
		}
	}
}

func TestParallelismAndExclusive(t *testing.T) {
	var b strings.Builder
	b.WriteString("Feature: p\n")
	for i := 0; i < 8; i++ {
		b.WriteString("  Scenario: s" + string(rune('a'+i)) + "\n    Given a busy step\n")
	}
	b.WriteString("  @isolated\n  Scenario: solo\n    Given a busy step\n")
	f := &fixture{}
	set, pickles := load(t, b.String())
	r, _ := newRunner(t, f, set, func(o *Options) { o.Exclusive = []string{"isolated"} })
	res := r.Run(context.Background(), pickles)
	if res.Worst() != Passed {
		t.Fatalf("worst = %v", res.Worst())
	}
	if p := f.peak.Load(); p < 2 || p > 4 {
		t.Errorf("peak concurrency %d, want 2..4", p)
	}
	if res.Scenarios[len(res.Scenarios)-1].Pickle.Name != "solo" || res.Scenarios[len(res.Scenarios)-1].Worker != 0 {
		t.Errorf("exclusive scenario must run in the serial phase")
	}
}

// A table may start with a row naming its columns, as the step reference
// shows them; the step gets its rows without it, and reports keep the table
// as written.
func TestTableNamesRowIsOptional(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, `Feature: names
  Scenario: with the names row
    Given a table step:
      | Key   | Value |
      | k     | v     |

  Scenario: without it
    Given a table step:
      | k | v |
`)
	r, _ := newRunner(t, f, set, nil)
	got := byName(r.Run(context.Background(), pickles))
	for _, name := range []string{"with the names row", "without it"} {
		if s := got[name]; s == nil || s.Status != Passed {
			t.Errorf("%s: %v (%v)", name, s.Status, s.Steps[0].Err)
		}
	}
	if rows := got["with the names row"].Steps[0].Table.Rows; len(rows) != 2 {
		t.Errorf("the reported table lost its names row: %v", rows)
	}
}

// A step's file is found next to the scenario's feature file, wherever the
// run starts: a feature keeps its files beside it.
func TestStepsFindFilesNextToTheFeature(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"features/home/home-ios.feature": `Feature: home
  Scenario: its own seed
    Given the "seeds/wen.yaml" file reads "Ingersoll Ave"
`,
		"features/home/seeds/wen.yaml": "Ingersoll Ave",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set, err := feature.Load([]string{"features"}, dir, (&messages.Incrementing{}).NewId)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := newRunner(t, &fixture{}, set, nil)
	got := byName(r.Run(context.Background(), set.Pickles))
	if s := got["its own seed"]; s == nil || s.Status != Passed {
		t.Fatalf("the file next to the feature: %v (%v)", s.Status, s.Steps[0].Err)
	}
}

func TestFailFast(t *testing.T) {
	var b strings.Builder
	b.WriteString("Feature: ff\n  Scenario: first\n    Given a failing step\n")
	for i := 0; i < 20; i++ {
		b.WriteString("  Scenario: later\n    Given a busy step\n")
	}
	f := &fixture{}
	set, pickles := load(t, b.String())
	r, _ := newRunner(t, f, set, func(o *Options) { o.Workers = 1; o.FailFast = true })
	res := r.Run(context.Background(), pickles)
	if res.NotRun == 0 || len(res.Scenarios)+res.NotRun != len(pickles) {
		t.Fatalf("fail-fast: ran %d, notRun %d of %d", len(res.Scenarios), res.NotRun, len(pickles))
	}
}

func TestDryRun(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, suite)
	r, _ := newRunner(t, f, set, func(o *Options) { o.DryRun = true })
	res := r.Run(context.Background(), pickles)
	got := byName(res)
	if got["happy"].Status != Skipped || got["sad"].Status != Undefined || got["ambiguous"].Status != Ambiguous {
		t.Errorf("dry run statuses: %v %v %v", got["happy"].Status, got["sad"].Status, got["ambiguous"].Status)
	}
	if f.closed.Load() != 0 || len(f.hookLog) != 0 {
		t.Error("dry run must not execute steps or hooks")
	}
}

func TestMessagesAreConsistent(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, suite)
	r, rec := newRunner(t, f, set, nil)
	r.Run(context.Background(), pickles)
	counts := map[string]int{}
	started := map[string]bool{}
	for _, e := range rec.envelopes {
		switch {
		case e.TestCaseStarted != nil:
			counts["tcs"]++
		case e.TestCaseFinished != nil:
			counts["tcf"]++
		case e.TestStepStarted != nil:
			started[e.TestStepStarted.TestCaseStartedId+"/"+e.TestStepStarted.TestStepId] = true
			counts["tss"]++
		case e.TestStepFinished != nil:
			if !started[e.TestStepFinished.TestCaseStartedId+"/"+e.TestStepFinished.TestStepId] {
				t.Errorf("step finished before started: %+v", e.TestStepFinished)
			}
			counts["tsf"]++
		case e.TestRunStarted != nil:
			counts["trs"]++
		case e.TestRunFinished != nil:
			counts["trf"]++
			if e.TestRunFinished.Success {
				t.Error("run with failures must not be successful")
			}
		}
	}
	if counts["tcs"] != len(pickles) || counts["tcf"] != len(pickles) || counts["tss"] != counts["tsf"] || counts["trs"] != 1 || counts["trf"] != 1 {
		t.Errorf("envelope counts: %v", counts)
	}
	if rec.envelopes[0].Meta == nil {
		t.Error("first envelope must be meta")
	}
}

func TestInterruptStopsRun(t *testing.T) {
	var b strings.Builder
	b.WriteString("Feature: i\n")
	for i := 0; i < 10; i++ {
		b.WriteString("  Scenario: s\n    Given a busy step\n")
	}
	f := &fixture{}
	set, pickles := load(t, b.String())
	r, _ := newRunner(t, f, set, func(o *Options) { o.Workers = 1 })
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	res := r.Run(ctx, pickles)
	if !res.Interrupted || res.NotRun == 0 {
		t.Fatalf("interrupted=%v notRun=%d", res.Interrupted, res.NotRun)
	}
}

func TestAfterRunErrorsFailTheRun(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, "Feature: ok\n  Scenario: fine\n    Given a passing step\n")
	calls := 0
	r, rec := newRunner(t, f, set, func(o *Options) {
		o.AfterRun = func(context.Context, *RunResult) []RunError {
			calls++
			return []RunError{{Source: "mock", Message: "a call broke its contract"}}
		}
	})
	res := r.Run(context.Background(), pickles)
	if calls != 1 || len(res.RunErrors) != 1 || res.Worst() != Failed {
		t.Fatalf("calls %d, run errors %v, worst %v", calls, res.RunErrors, res.Worst())
	}
	var finished *messages.TestRunFinished
	for _, e := range rec.envelopes {
		if e.TestRunFinished != nil {
			finished = e.TestRunFinished
		}
	}
	if finished == nil || finished.Success || finished.Exception == nil ||
		finished.Exception.Message != "mock: a call broke its contract" {
		t.Errorf("TestRunFinished: %+v", finished)
	}

	// Not for dry runs.
	calls = 0
	r, _ = newRunner(t, f, set, func(o *Options) {
		o.DryRun = true
		o.AfterRun = func(context.Context, *RunResult) []RunError { calls++; return nil }
	})
	r.Run(context.Background(), pickles)
	if calls != 0 {
		t.Error("AfterRun must not run for a dry run")
	}
}

// What packs log and attach while a scenario is cleaned up (the trace of a
// failed step, say) belongs to its last step that ran.
func TestCleanupOutputGoesToTheLastStep(t *testing.T) {
	traced := core.NewStateKey("test.traced", func(*core.Scenario) *int { n := 0; return &n },
		func(sc *core.Scenario, _ *int) error {
			sc.Log("trace kept for a %s scenario", sc.Status())
			sc.Attach("application/zip", []byte("PK"), "trace")
			return nil
		})
	m := core.Manifest{Name: "test", Steps: []core.StepDef{
		{ID: "open", Expr: "a page is opened", Run: func(sc *core.Scenario, _ core.Args) error { _ = traced.Of(sc); return nil }},
		{ID: "fail", Expr: "a failing step", Run: func(*core.Scenario, core.Args) error { return core.Failf("no price") }},
		{ID: "pass", Expr: "a passing step", Run: func(*core.Scenario, core.Args) error { return nil }},
	}}
	reg := match.NewRegistry()
	if err := reg.AddPack("test", m); err != nil {
		t.Fatal(err)
	}
	set, pickles := load(t, `Feature: cleanup

  Scenario: failed
    Given a page is opened
    When a failing step
    Then a passing step
`)
	rec := &recorder{}
	r, err := New(Options{Registry: reg, Workers: 1, Reporters: []Reporter{rec}, Messages: true, Docs: set.Docs})
	if err != nil {
		t.Fatal(err)
	}
	res := r.Run(context.Background(), pickles)
	failed := res.Scenarios[0].Steps[1]
	if len(failed.Logs) != 1 || failed.Logs[0] != "trace kept for a failed scenario" || len(failed.Attachments) != 1 || failed.Attachments[0].Name != "trace" {
		t.Fatalf("the failed step: logs %q, attachments %v", failed.Logs, failed.Attachments)
	}
	if skipped := res.Scenarios[0].Steps[2]; len(skipped.Logs)+len(skipped.Attachments) != 0 {
		t.Errorf("the skipped step got output: %+v", skipped)
	}
	attached := 0
	for _, e := range rec.envelopes {
		if a := e.Attachment; a != nil && a.MediaType == "application/zip" {
			if a.TestStepId == "" {
				t.Errorf("the attachment has no step: %+v", a)
			}
			attached++
		}
	}
	if attached != 1 {
		t.Errorf("%d trace attachments in the messages", attached)
	}
}

// Steps and their step hooks know the step the scenario runs; its scenario
// hooks and cleanup run outside any step.
func TestScenariosKnowTheirStep(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	see := func(who string, sc *core.Scenario) {
		mu.Lock()
		defer mu.Unlock()
		if st := sc.Step(); st != nil {
			seen = append(seen, fmt.Sprintf("%s %s %s:%d", who, st.Keyword, st.Text, st.Line))
		} else {
			seen = append(seen, who+" -")
		}
	}
	cleanup := core.NewStateKey("test.cleanup", func(*core.Scenario) *int { n := 0; return &n },
		func(sc *core.Scenario, _ *int) error { see("cleanup", sc); return nil })
	m := core.Manifest{
		Name: "test",
		Steps: []core.StepDef{
			{ID: "open", Expr: "a page is opened", Run: func(sc *core.Scenario, _ core.Args) error { _ = cleanup.Of(sc); see("step", sc); return nil }},
			{ID: "click", Expr: "a button is clicked", Run: func(sc *core.Scenario, _ core.Args) error { see("step", sc); return nil }},
		},
		Hooks: []core.Hook{
			{ID: "before", Phase: core.BeforeScenario, Run: func(sc *core.Scenario) error { see("before", sc); return nil }},
			{ID: "beforeStep", Phase: core.BeforeStep, Run: func(sc *core.Scenario) error { see("beforeStep", sc); return nil }},
			{ID: "afterStep", Phase: core.AfterStep, Run: func(sc *core.Scenario) error { see("afterStep", sc); return nil }},
		},
	}
	reg := match.NewRegistry()
	if err := reg.AddPack("test", m); err != nil {
		t.Fatal(err)
	}
	var hooks []PackHook
	for _, h := range m.Hooks {
		hooks = append(hooks, PackHook{Pack: "test", Hook: h})
	}
	set, pickles := load(t, `Feature: steps

  Scenario: a click
    Given a page is opened
    When a button is clicked
`)
	r, err := New(Options{Registry: reg, Hooks: hooks, Workers: 1, Docs: set.Docs})
	if err != nil {
		t.Fatal(err)
	}
	r.Run(context.Background(), pickles)
	want := []string{
		"before -",
		"beforeStep Given a page is opened:4", "step Given a page is opened:4", "afterStep Given a page is opened:4",
		"beforeStep When a button is clicked:5", "step When a button is clicked:5", "afterStep When a button is clicked:5",
		"cleanup -",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("seen:\n%s\nwant:\n%s", strings.Join(seen, "\n"), strings.Join(want, "\n"))
	}
}

// A step hook of one pack knows which pack's definition the step matched,
// and which one, so it can tell the steps that send traffic: in a run and
// in a session's steps alike.
func TestStepHooksKnowTheDefinitionTheStepMatched(t *testing.T) {
	var seen []string
	see := func(who string, sc *core.Scenario) {
		st := sc.Step()
		seen = append(seen, fmt.Sprintf("%s %s:%d %s %s", who, st.Text, st.Line, st.Pack, st.Definition))
	}
	packs := []struct {
		key string
		m   core.Manifest
	}{
		{"rest", core.Manifest{Name: "rest", Steps: []core.StepDef{
			{ID: "rest.send", Expr: "the request is sent", Run: func(sc *core.Scenario, _ core.Args) error { see("step", sc); return nil }},
		}}},
		{"example.com/traffic", core.Manifest{
			Name:  "traffic",
			Steps: []core.StepDef{{ID: "traffic.rate", Expr: "the rate is {int} per second", Run: func(*core.Scenario, core.Args) error { return nil }}},
			Hooks: []core.Hook{{ID: "traffic.beforeStep", Phase: core.BeforeStep, Run: func(sc *core.Scenario) error { see("beforeStep", sc); return nil }}},
		}},
	}
	reg := match.NewRegistry()
	var hooks []PackHook
	for _, p := range packs {
		if err := reg.AddPack(p.key, p.m); err != nil {
			t.Fatal(err)
		}
		for _, h := range p.m.Hooks {
			hooks = append(hooks, PackHook{Pack: p.key, Hook: h})
		}
	}
	set, pickles := load(t, `Feature: traffic

  Scenario: a burst
    Given the rate is 100 per second
    When the request is sent
`)
	r, err := New(Options{Registry: reg, Hooks: hooks, Workers: 1, Docs: set.Docs})
	if err != nil {
		t.Fatal(err)
	}
	r.Run(context.Background(), pickles)
	want := []string{
		"beforeStep the rate is 100 per second:4 example.com/traffic traffic.rate",
		"beforeStep the request is sent:5 rest rest.send", "step the request is sent:5 rest rest.send",
	}
	if !slices.Equal(seen, want) {
		t.Errorf("seen:\n%s\nwant:\n%s", strings.Join(seen, "\n"), strings.Join(want, "\n"))
	}

	seen = nil
	s, _ := r.NewSession(context.Background(), core.ScenarioInfo{ID: "session", Name: "session"})
	_, tried := load(t, "Feature: f\n  Scenario: s\n    When the request is sent\n")
	if got := s.Run(tried[0]); len(got) != 1 || got[0].Status != Passed {
		t.Fatalf("session: %+v", got)
	}
	if err := s.Close(Passed); err != nil {
		t.Fatal(err)
	}
	if want := []string{"beforeStep the request is sent:3 rest rest.send", "step the request is sent:3 rest rest.send"}; !slices.Equal(seen, want) {
		t.Errorf("session saw %q, want %q", seen, want)
	}
}

// A scenario knows all its steps from the start, and each one's outcome
// and log lines as it runs.
func TestScenariosKnowTheirProgress(t *testing.T) {
	type state struct{ status, err, logs string }
	var mid, end []state
	snapshot := func(sc *core.Scenario) []state {
		var out []state
		for _, p := range sc.Progress() {
			out = append(out, state{p.Status, p.Error, strings.Join(p.Logs, ";")})
		}
		return out
	}
	cleanup := core.NewStateKey("test.progress", func(*core.Scenario) *int { n := 0; return &n },
		func(sc *core.Scenario, _ *int) error { end = snapshot(sc); return nil })
	m := core.Manifest{
		Name: "test",
		Steps: []core.StepDef{
			{ID: "open", Expr: "a page is opened", Arg: core.ArgTable, Run: func(sc *core.Scenario, _ core.Args) error {
				_ = cleanup.Of(sc)
				sc.Log("opened")
				return nil
			}},
			{ID: "look", Expr: "the steps are looked at", Run: func(sc *core.Scenario, _ core.Args) error { mid = snapshot(sc); return nil }},
			{ID: "fail", Expr: "a button is missing", Run: func(*core.Scenario, core.Args) error { return errors.New("no button") }},
			{ID: "click", Expr: "a button is clicked", Run: func(*core.Scenario, core.Args) error { return nil }},
		},
	}
	reg := match.NewRegistry()
	if err := reg.AddPack("test", m); err != nil {
		t.Fatal(err)
	}
	set, pickles := load(t, `Feature: steps

  Background:
    Given a page is opened
      | page | home |

  Scenario: a missing button
    When the steps are looked at
    And a button is missing
    Then a button is clicked
`)
	r, err := New(Options{Registry: reg, Workers: 1, Docs: set.Docs})
	if err != nil {
		t.Fatal(err)
	}
	r.Run(context.Background(), pickles)
	wantMid := []state{{"passed", "", "opened"}, {"running", "", ""}, {"", "", ""}, {"", "", ""}}
	if !slices.Equal(mid, wantMid) {
		t.Errorf("as the second step runs: %+v, want %+v", mid, wantMid)
	}
	wantEnd := []state{{"passed", "", "opened"}, {"passed", "", ""}, {"failed", "no button", ""}, {"skipped", "", ""}}
	if !slices.Equal(end, wantEnd) {
		t.Errorf("at the end: %+v, want %+v", end, wantEnd)
	}
	// What a step is, from the start.
	sc := core.NewScenario(context.Background(), core.ScenarioInfo{}, nil, nil)
	sc.SetProgress(progressOf(pickles[0]))
	p := sc.Progress()
	if len(p) != 4 || !p[0].Background || p[0].Argument != "table" || p[1].Background || p[1].Keyword != "When" || p[1].Line != 8 {
		t.Errorf("progress of the pickle: %+v", p)
	}
}

// What looks at the run once it has finished is given every scenario's final result: a hook
// cannot have it, as a scenario's outcome is set after its hooks ran.
func TestAfterRunIsGivenTheScenariosResults(t *testing.T) {
	f := &fixture{}
	set, pickles := load(t, "Feature: sorting\n  Scenario: sorted\n    Given a passing step\n\n  Scenario: lost\n    Given a failing step\n\n  Scenario: later\n    Given a pending step\n")
	var got []string
	r, _ := newRunner(t, f, set, func(o *Options) {
		o.AfterRun = func(_ context.Context, res *RunResult) []RunError {
			for _, s := range res.Scenarios {
				got = append(got, s.Pickle.Name+" "+s.Status.String())
			}
			return nil
		}
	})
	r.Run(context.Background(), pickles)
	if want := "sorted passed, lost failed, later pending"; strings.Join(got, ", ") != want {
		t.Errorf("the results: %s, want %s", strings.Join(got, ", "), want)
	}
}

// A hook after a step finds the step ended, with its own outcome, when it began and when it
// was done, and what it said it exchanged: what a pack that shows a run to people needs.
func TestAfterStepHooksKnowHowTheStepEnded(t *testing.T) {
	type seen struct {
		status, err string
		timed       bool
		exchanges   int
	}
	var got []seen
	m := core.Manifest{
		Name: "test",
		Steps: []core.StepDef{
			{ID: "ask", Expr: "the service is asked", Run: func(sc *core.Scenario, _ core.Args) error {
				sc.Exchanged(core.Exchange{Peer: "parcels", Kind: "service", Sent: &core.Message{Title: "GET /health"}, Seen: &core.Message{Title: "200 OK"}})
				return nil
			}},
			{ID: "fail", Expr: "a button is missing", Run: func(*core.Scenario, core.Args) error { return errors.New("no button") }},
		},
		Hooks: []core.Hook{{ID: "after", Phase: core.AfterStep, Run: func(sc *core.Scenario) error {
			for _, p := range sc.Progress() {
				if p.Line == sc.Step().Line {
					got = append(got, seen{p.Status, p.Error, !p.Started.IsZero() && !p.Ended.Before(p.Started), len(sc.Exchanges())})
				}
			}
			return nil
		}}},
	}
	reg := match.NewRegistry()
	if err := reg.AddPack("test", m); err != nil {
		t.Fatal(err)
	}
	set, pickles := load(t, `Feature: steps

  Scenario: a missing button
    When the service is asked
    Then a button is missing
`)
	hooks := []PackHook{{Pack: "test", Hook: m.Hooks[0]}}
	r, err := New(Options{Registry: reg, Hooks: hooks, Workers: 1, Docs: set.Docs})
	if err != nil {
		t.Fatal(err)
	}
	r.Run(context.Background(), pickles)
	want := []seen{{"passed", "", true, 1}, {"failed", "no button", true, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("after each step: %+v, want %+v", got, want)
	}
	// The exchange knows the step it happened in.
	sc := core.NewScenario(context.Background(), core.ScenarioInfo{}, nil, nil)
	sc.SetStep(&core.StepInfo{Line: 4, Pack: "rest"})
	sc.Exchanged(core.Exchange{Peer: "parcels", Kind: "service"})
	if x := sc.Exchanges(); len(x) != 1 || x[0].Line != 4 || x[0].Pack != "rest" || x[0].At.IsZero() {
		t.Errorf("the exchange: %+v", x)
	}
}

// Where a person follows the run, a hook may have a step that failed run once more: the step
// then ends as its last run did.
func TestAStepThatFailedRunsOnceMoreWhenAHookSaysSo(t *testing.T) {
	runs, asked := 0, 0
	m := core.Manifest{
		Name: "test",
		Steps: []core.StepDef{
			{ID: "flaky", Expr: "the service answers the second time", Run: func(*core.Scenario, core.Args) error {
				if runs++; runs < 2 {
					return errors.New("no answer")
				}
				return nil
			}},
			{ID: "fail", Expr: "a button is missing", Run: func(*core.Scenario, core.Args) error { return errors.New("no button") }},
		},
		Hooks: []core.Hook{{ID: "failed", Phase: core.StepFailed, Run: func(sc *core.Scenario) error {
			for _, p := range sc.Progress() {
				if p.Line == sc.Step().Line && (p.Status != "failed" || p.Error == "") {
					t.Errorf("the hook finds the step %+v, want it failed", p)
				}
			}
			if asked++; asked == 1 {
				return core.ErrRetryStep
			}
			return nil
		}}},
	}
	reg := match.NewRegistry()
	if err := reg.AddPack("test", m); err != nil {
		t.Fatal(err)
	}
	set, pickles := load(t, `Feature: steps

  Scenario: a second try
    When the service answers the second time
    Then a button is missing
`)
	r, err := New(Options{Registry: reg, Hooks: []PackHook{{Pack: "test", Hook: m.Hooks[0]}}, Workers: 1, Docs: set.Docs})
	if err != nil {
		t.Fatal(err)
	}
	res := r.Run(context.Background(), pickles)
	steps := res.Scenarios[0].Steps
	if runs != 2 || steps[0].Status != Passed || steps[0].Err != nil {
		t.Errorf("the first step ran %d times and ended %v (%v), want twice and passed", runs, steps[0].Status, steps[0].Err)
	}
	if asked != 2 || steps[1].Status != Failed {
		t.Errorf("the hook was asked %d times and the second step ended %v, want twice and failed", asked, steps[1].Status)
	}
}

// A step's failure masks what ${env:..} gave its values, whatever the step
// (ADR 0023): the engine expanded the reference, and the step only said what
// it was given.
func TestAStepsFailureMasksTheEnvironmentsValues(t *testing.T) {
	set, pickles := load(t, `Feature: secrets
  Scenario: a password in a failure
    Given the password "${env:SHOP_PASSWORD}" is refused
`)
	env := interp.MapLookup(map[string]string{"SHOP_PASSWORD": "fjord-north-2026"})
	res := &interp.Resolver{Lookups: map[string]interp.Lookup{"env": env}}
	reg := match.NewRegistry()
	if err := reg.AddPack("test", core.Manifest{Steps: []core.StepDef{{
		ID: "refused", Expr: "the password {string} is refused", TextArgs: []int{0},
		Run: func(_ *core.Scenario, a core.Args) error {
			return core.Fail("the shop refused the password "+a.String(0), "accepted", "refused "+a.String(0))
		},
	}}}); err != nil {
		t.Fatal(err)
	}
	r, err := New(Options{Registry: reg, Workers: 1, Docs: set.Docs, Suite: core.NewSuite(core.SuiteOptions{Interpolate: res.MustExpand})})
	if err != nil {
		t.Fatal(err)
	}
	got := r.Run(context.Background(), pickles).Scenarios[0].Steps[0].Err
	if got == nil || strings.Contains(got.Error(), "fjord-north-2026") || !strings.Contains(got.Error(), "********") {
		t.Errorf("the failure: %v", got)
	}
	var ae *core.AssertionError
	if !errors.As(got, &ae) || strings.Contains(ae.Actual.(string), "fjord-north-2026") {
		t.Errorf("an assertion stays one, masked: %#v", got)
	}
}
