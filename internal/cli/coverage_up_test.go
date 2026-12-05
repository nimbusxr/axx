package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/filelock"
	coveragecore "github.com/nimbusxr/axx/packs/coverage/core"
	"github.com/nimbusxr/axx/packs/coverage/core/istanbul"
)

// keptRuntime is a runtime read while its services run, as JVM's and
// Node's are: a run resets it as it starts and takes it as it ends.
type keptRuntime struct{ resets, takes atomic.Int32 }

var keptTest = &keptRuntime{}

func init() { coveragecore.Register(keptTest) }

func (*keptRuntime) Name() string                { return "kept-test" }
func (*keptRuntime) Measured() istanbul.Measured { return istanbul.Measured{} }
func (*keptRuntime) Launch(context.Context, coveragecore.LaunchCall) ([]string, error) {
	return nil, nil
}

func (*keptRuntime) Convert(_ context.Context, call coveragecore.ConvertCall) ([]*istanbul.FileCoverage, istanbul.Measured, error) {
	f, err := os.Open(filepath.Join(call.End.Dir, "lcov.info"))
	if err != nil {
		return nil, istanbul.Measured{}, nil
	}
	defer f.Close()
	files, m, err := istanbul.ReadLcov(f)
	for _, fc := range files {
		fc.Path = call.Path(fc.Path)
	}
	return files, m, err
}

func (k *keptRuntime) Reset(context.Context, coveragecore.LaunchCall) error {
	k.resets.Add(1)
	return nil
}

func (k *keptRuntime) Take(_ context.Context, _ coveragecore.LaunchCall, into string) error {
	k.takes.Add(1)
	return os.WriteFile(filepath.Join(into, "lcov.info"), []byte("TN:\nSF:src/api.go\nDA:1,4\nDA:2,0\nend_of_record\n"), 0o644)
}

// keptProject is a project whose services axx up keeps, by this process:
// api, of a runtime read while it runs, and batch, which writes its
// coverage only as it exits. coverage is what up.json says it measures.
func keptProject(t *testing.T, coverage map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv(helperEnv, "1")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	writeFiles(t, dir, map[string]string{
		"axx.yaml": "services:\n" +
			"  api:\n    command: ./never-started\n    coverage:\n      runtime: kept-test\n" +
			"  batch:\n    command: ./never-started\n    coverage:\n      runtime: report\n",
		"axx-packs.yaml": "packs: [cli, coverage-core]\n",
		"features/kept.feature": "Feature: Kept\n\n  Scenario: a command\n" +
			"    Given the echo command with the following properties:\n      | command | " + q(exe) + " append " + q(filepath.Join(dir, "out")) + " x |\n" +
			"    When the echo command is run\n    Then the echo command's exit code is 0\n",
	})
	st := upState{PID: os.Getpid(), Services: []string{"api", "batch"}, Started: time.Now(), Coverage: coverage}
	b, _ := json.Marshal(st)
	writeFiles(t, dir, map[string]string{".axx/run/up.json": string(b)})
	return dir
}

// A run with coverage against the services axx up keeps reads api while it
// runs, reset as the run starts; batch writes its coverage only as axx down
// stops it, which the run says.
func TestARunWithCoverageOfKeptServices(t *testing.T) {
	dir := keptProject(t, map[string]string{"api": "kept-test", "batch": "report"})
	resets, takes := keptTest.resets.Load(), keptTest.takes.Load()
	rep, ok, stderr, code := runReport(t, "run", "--coverage")
	if code != int(exitcode.OK) || !ok {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	if keptTest.resets.Load()-resets != 1 || keptTest.takes.Load()-takes != 1 {
		t.Errorf("resets %d, takes %d", keptTest.resets.Load()-resets, keptTest.takes.Load()-takes)
	}
	parts := map[string]string{}
	for _, p := range rep.Coverage.Parts {
		lines := ""
		if p.Totals.Lines != nil {
			lines = strconv.Itoa(p.Totals.Lines.Covered) + "/" + strconv.Itoa(p.Totals.Lines.Total)
		}
		parts[p.Name] = lines + p.Missing
	}
	if parts["api"] != "1/2" || !strings.Contains(parts["batch"], "axx down writes it") {
		t.Errorf("parts: %v", parts)
	}
	lock := filepath.Join(dir, ".axx", "run", "coverage.lock")
	if held, err := filelock.Held(lock); err != nil || held {
		t.Errorf("the lock outlived the run: %v %v", held, err)
	}

	// Another run that measures them holds the lock: this one says so.
	release, ok, err := filelock.TryLock(lock)
	if err != nil || !ok {
		t.Fatalf("the other run's lock: %v %v", ok, err)
	}
	defer release()
	if _, stderr, code := run(t, "run", "--coverage"); code != int(exitcode.Environment) || !strings.Contains(stderr, "another run") {
		t.Errorf("a held lock: exit %d:\n%s", code, stderr)
	}
}

// The services axx up keeps with coverage write theirs as axx down stops
// them, whatever runs with coverage came between. A run leaves their folder
// as it is: they write into it as they stop, and what measures them is in
// it. A service started again for a run (--fresh) is one part, of all it
// wrote. Before, each run with coverage removed the folder, and axx down
// found nothing.
func TestAxxDownWritesTheCoverageOfServicesRunsMeasuredBetween(t *testing.T) {
	t.Setenv(superviseEnv, "1")
	dir := coveredProject(t, true, "")
	if stdout, stderr, code := run(t, "up", "--coverage"); code != int(exitcode.OK) {
		t.Fatalf("up --coverage: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	downed := false
	t.Cleanup(func() {
		if !downed {
			run(t, "down")
		}
	})
	// The service writes its coverage into its folder: here as it starts,
	// as the tests' service does.
	written := filepath.Join(dir, ".axx", "coverage", "raw", "up", "api", "lcov.info")
	if _, err := os.Stat(written); err != nil {
		t.Fatalf("the service axx up keeps wrote no coverage: %v", err)
	}
	for _, args := range [][]string{{"run", "--coverage"}, {"run", "--fresh", "--coverage"}} {
		stdout, stderr, code := run(t, args...)
		if code != int(exitcode.OK) {
			t.Fatalf("%v: exit %d:\n%s\n%s", args, code, stdout, stderr)
		}
		// The run says who writes the service's coverage, and how a run
		// gets its own.
		for _, want := range []string{"api (report): no coverage: axx up keeps it", "axx down writes it, of every run since axx up", "run `axx down` first"} {
			if !strings.Contains(stdout+stderr, want) {
				t.Errorf("%v does not say %q:\n%s\n%s", args, want, stdout, stderr)
			}
		}
		if _, err := os.Stat(written); err != nil {
			t.Fatalf("%v removed what the service axx up keeps wrote: %v", args, err)
		}
	}
	stdout, stderr, code := run(t, "down")
	downed = true
	said := stdout + stderr
	if code != int(exitcode.OK) || !strings.Contains(said, "api (report): lines 50%") || strings.Count(said, "api (report)") != 1 {
		t.Errorf("down: exit %d, want the service's coverage, once:\n%s", code, said)
	}
	if strings.Contains(said, "no coverage") || strings.Contains(said, "nothing measured") {
		t.Errorf("down measured nothing:\n%s", said)
	}
}

// Services axx up keeps without coverage cannot be measured by a run.
func TestARunWithCoverageOfServicesKeptWithout(t *testing.T) {
	keptProject(t, nil)
	if _, stderr, code := run(t, "run", "--coverage"); code != int(exitcode.Usage) || !strings.Contains(stderr, codeKeptUnmeasured) || !strings.Contains(stderr, "axx up --coverage") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
}

// What the supervisor wrote of the coverage as it stopped the services axx
// up kept goes to its log: axx down prints it.
func TestDownPrintsTheCoverageItWrote(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFiles(t, dir, map[string]string{
		"axx.yaml":                   "services:\n  batch:\n    command: ./never-started\n",
		".axx/run/down-coverage.txt": "coverage: lines 50%, in .axx/coverage/lcov.info\n  batch (go): lines 50%\n",
	})
	_, stderr, code := run(t, "down")
	if code != int(exitcode.OK) || !strings.Contains(stderr, "batch (go): lines 50%") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".axx", "run", "down-coverage.txt")); !os.IsNotExist(err) {
		t.Errorf("the file outlived axx down: %v", err)
	}
}
