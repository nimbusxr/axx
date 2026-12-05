package cli

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/host"
)

// hostProject is a project of one service, the test binary, whose output
// a feature checks in the console log the run keeps; its cleanup appends to
// cleanups.
func hostProject(t *testing.T) (dir, cleanups string) {
	t.Helper()
	dir = t.TempDir()
	t.Chdir(dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cleanups = filepath.Join(dir, "cleanups")
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	writeFiles(t, dir, map[string]string{
		"axx.yaml": "services:\n  api:\n" +
			"    command: [" + q(exe) + ", parcels, api, ready]\n" +
			"    cleanup: [" + q(exe) + ", append, " + q(cleanups) + ", api]\n" +
			"    ready:\n      log: parcels api ready\n      timeout: 20s\n",
		"axx-packs.yaml": "packs: [logs]\n",
		"features/host.feature": `Feature: Services from the axx host
  Scenario: the service's output is in the run's console log
    Given the console log with the following properties:
      | url | file://.axx/logs/services.log |
    Then within 5s the console log has an entry matching "parcels api serving"
`,
	})
	return dir, cleanups
}

// serveHost serves the project in dir until the test ends, and keeps its
// events.
func serveHost(t *testing.T, dir string) func() []host.Event {
	t.Helper()
	return serveHostAs(t, dir, false)
}

// serveHostAs is serveHost, for an editor that shows the runs' reports when
// report is set.
func serveHostAs(t *testing.T, dir string, report bool) func() []host.Event {
	t.Helper()
	events, _ := startHost(t, dir, report)
	return events
}

// startHost is serveHostAs, with the way to end the host before the test
// does.
func startHost(t *testing.T, dir string, report bool) (events func() []host.Event, stop func()) {
	t.Helper()
	var mu sync.Mutex
	var seen []host.Event
	srv, err := host.New(context.Background(), host.Options{
		Load:      config.LoadOptions{WorkDir: dir},
		Approver:  host.NewTerminal(strings.NewReader(""), &strings.Builder{}, false, false),
		Events:    func(e host.Event) { mu.Lock(); seen = append(seen, e); mu.Unlock() },
		Approvals: "-",
		Env:       append(os.Environ(), helperEnv+"=1"),
		Report:    report,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ctx)
	}()
	stop = sync.OnceFunc(func() { cancel(); <-done })
	t.Cleanup(stop)
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if a, _ := host.Find(dir); a != nil {
			break
		}
		if time.Since(start) > 10*time.Second {
			t.Fatal("the host did not announce itself")
		}
	}
	return func() []host.Event {
		mu.Lock()
		defer mu.Unlock()
		return append([]host.Event(nil), seen...)
	}, stop
}

// A run in a project an axx host serves has its services from the host: they
// start there, their output comes back to the run's console log, and the host
// cleans up after the run.
func TestRunHasItsServicesFromTheHost(t *testing.T) {
	dir, cleanups := hostProject(t)
	events := serveHost(t, dir)
	stdout, stderr, code := run(t, "run", "--compact")
	if code != int(exitcode.OK) {
		t.Fatalf("exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "axx: the axx host started api") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if b, _ := os.ReadFile(cleanups); strings.TrimSpace(string(b)) != "api" {
		t.Errorf("cleanups: %q", b)
	}
	// The host says the run ended once it told the run the services stopped.
	var ended *host.Event
	for start := time.Now(); ended == nil && time.Since(start) < 10*time.Second; time.Sleep(20 * time.Millisecond) {
		for _, e := range events() {
			if e.Event == "run" && e.State == host.StateEnded {
				ended = &e
			}
		}
	}
	if ended == nil || ended.Result == nil || ended.Result.Passed != 1 || ended.Error != nil || !strings.HasPrefix(ended.Command, "axx ") {
		t.Errorf("the host's run: %+v", ended)
	}
}

// A host that left its announcement behind, and no longer answers, leaves the
// run to start its services itself.
func TestRunStartsServicesWhenTheHostIsGone(t *testing.T) {
	dir, cleanups := hostProject(t)
	t.Setenv(helperEnv, "1") // the services this run starts are the test binary too
	b, _ := json.Marshal(host.Announcement{Addr: "127.0.0.1:1", Token: "gone", PID: 1})
	writeFiles(t, dir, map[string]string{".axx/host.json": string(b)})
	stdout, stderr, code := run(t, "run", "--compact")
	if code != int(exitcode.OK) {
		t.Fatalf("exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "does not answer") || !strings.Contains(stderr, "starting the services here") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if b, _ := os.ReadFile(cleanups); strings.TrimSpace(string(b)) != "api" {
		t.Errorf("cleanups: %q", b)
	}
}

// deviceProbe is a pack with a side in the host, whose check fails where the
// test runs, as a simulator's does in an agent's sandbox.
type deviceProbe struct{}

func (deviceProbe) Manifest() core.Manifest {
	return core.Manifest{Name: "device-probe", Checks: []core.Check{{Name: "the probe's devices", Run: func(context.Context) core.CheckResult {
		return core.CheckResult{Status: core.CheckFail, Detail: "the device service cannot be reached", Hint: "install the devices"}
	}}}}
}
func (deviceProbe) HostServes() string { return "the probe's devices" }
func (deviceProbe) ServeHost(_ context.Context, _ core.HostRun, conn net.Conn) error {
	return conn.Close()
}

func init() { engine.Register("./device-probe", deviceProbe{}) }

// A pack with a side in the axx host does its machine work there: where a
// host answers, what `axx doctor` cannot reach itself (in a sandbox) does
// not stop the project's runs, and doctor says so instead of failing; with
// no host, the check fails as it did.
func TestDoctorKnowsTheHostDoesAPacksWork(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFiles(t, dir, map[string]string{"axx.yaml": "version: 1\n", "axx-packs.yaml": "packs:\n  - ./device-probe\n"})
	check := func(out, name string) (status, hint, detail string) {
		t.Helper()
		var rep struct {
			Data struct {
				Checks []DoctorCheck `json:"checks"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		for _, c := range rep.Data.Checks {
			if c.Name == name {
				return c.Status, c.Hint, c.Detail
			}
		}
		return "", "", ""
	}
	out, _, _ := run(t, "doctor", "--json")
	if status, hint, _ := check(out, "the probe's devices"); status != "fail" || hint != "install the devices" {
		t.Errorf("with no host: %s, %q", status, hint)
	}
	if status, _, _ := check(out, "axx host"); status != "" {
		t.Errorf("with no host, doctor says of one: %s", status)
	}

	serveHost(t, dir)
	out, _, _ = run(t, "doctor", "--json")
	status, hint, _ := check(out, "the probe's devices")
	if status != "warn" || !strings.Contains(hint, "install the devices; the axx host at ") || !strings.Contains(hint, "does the device-probe pack's work") {
		t.Errorf("with a host: %s, %q", status, hint)
	}
	if status, _, detail := check(out, "axx host"); status != "ok" || !strings.Contains(detail, "does the machine's work of device-probe") {
		t.Errorf("the host's line: %s, %q", status, detail)
	}
}
