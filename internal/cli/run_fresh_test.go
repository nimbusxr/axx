package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/host"
)

// --fresh starts the services `axx up` keeps again: a run that leaves them
// alone (--no-start) or starts none (--dry-run) cannot.
func TestFreshWithARunThatLeavesTheServicesAloneIsUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, other := range []string{"--no-start", "--dry-run"} {
		_, stderr, code := run(t, "run", "--fresh", other)
		if code != int(exitcode.Usage) || !strings.Contains(stderr, "AXX-E0001") || !strings.Contains(stderr, other) {
			t.Errorf("--fresh %s: exit %d:\n%s", other, code, stderr)
		}
	}
}

// Without `axx up`, a run with --fresh starts its services and stops them as
// any run does: nothing stays up after it.
func TestAFreshRunWithNothingUpLeavesNothingUp(t *testing.T) {
	t.Setenv(helperEnv, "1")
	dir := t.TempDir()
	t.Chdir(dir)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	writeFiles(t, dir, map[string]string{
		"axx.yaml":       "services:\n  api:\n    command: [" + q(exe) + ", parcels, api, ready]\n    ready: {log: api ready, timeout: 30s}\n",
		"axx-packs.yaml": "packs: [cli]\n",
		"features/fresh.feature": "Feature: Fresh\n\n  Scenario: a command\n" +
			"    Given the echo command with the following properties:\n      | command | " + q(exe) + " append " + q(filepath.Join(dir, "out")) + " x |\n" +
			"    When the echo command is run\n    Then the echo command's exit code is 0\n",
	})
	stdout, stderr, code := run(t, "run", "--fresh", "--compact")
	if code != int(exitcode.OK) {
		t.Fatalf("exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if strings.Contains(stderr, "axx up") {
		t.Errorf("a run with nothing up speaks of axx up:\n%s", stderr)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, ".axx", "logs", "services.log")); !strings.Contains(string(log), "parcels api ready") {
		t.Errorf("the run did not start api:\n%s", log)
	}
	cfg, err := config.Load(config.LoadOptions{WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if st, ok := liveUp(cfg); ok {
		t.Errorf("the run left its services up: %+v", st)
	}
	if out, _, _ := run(t, "env", "--json"); strings.Contains(out, `"running"`) {
		t.Errorf("a service still runs after the run:\n%s", out)
	}
}

// keptHere is a project whose service, api, writes to cleanups each time its
// cleanup runs, with `axx up` keeping it: started by a real supervisor, the
// tests' binary in that role.
func keptHere(t *testing.T) (dir, cleanups string, cfg *config.Config) {
	t.Helper()
	t.Setenv(helperEnv, "1")
	t.Setenv(superviseEnv, "1")
	dir, cleanups = hostProject(t)
	cfg, err := config.Load(config.LoadOptions{WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return dir, cleanups, cfg
}

func up(t *testing.T, cfg *config.Config) upState {
	t.Helper()
	if stdout, stderr, code := run(t, "up"); code != int(exitcode.OK) {
		t.Fatalf("up: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	t.Cleanup(func() { run(t, "down") })
	st, ok := liveUp(cfg)
	if !ok {
		t.Fatal("axx up keeps nothing")
	}
	return st
}

// freshRun runs with --fresh, and checks that the same `axx up` keeps the
// services after it, started again: their cleanup ran once.
func freshRun(t *testing.T, cfg *config.Config, first upState, cleanups string) {
	t.Helper()
	stdout, stderr, code := run(t, "run", "--fresh", "--compact")
	if code != int(exitcode.OK) {
		t.Fatalf("run --fresh: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	for _, want := range []string{"starting the services `axx up` keeps again: api", "running with services `axx up` started again, which stay up: api"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	after, ok := liveUp(cfg)
	if !ok || after.PID != first.PID {
		t.Fatalf("after run --fresh: up %v, supervisor %d, before %d", ok, after.PID, first.PID)
	}
	if b, _ := os.ReadFile(cleanups); strings.TrimSpace(string(b)) != "api" {
		t.Errorf("cleanups after run --fresh: %q", b)
	}
}

// Without an axx host, the supervisor of `axx up` stops its services and
// starts them again for a run with --fresh, and keeps them after it.
func TestAFreshRunStartsTheServicesAxxUpKeepsAgain(t *testing.T) {
	_, cleanups, cfg := keptHere(t)
	first := up(t, cfg)
	freshRun(t, cfg, first, cleanups)
	if stdout, stderr, code := run(t, "down"); code != int(exitcode.OK) || !strings.Contains(stdout, "stopped: api") {
		t.Fatalf("down: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if b, _ := os.ReadFile(cleanups); strings.Count(string(b), "api") != 2 {
		t.Errorf("cleanups after axx down: %q", b)
	}
}

// An agent's `axx up` in a sandbox has its services from the axx host. A run
// with --fresh has it start them again, which the host does in the same run
// of its own; the host shows the fresh run beside it, with its scenarios. An
// editor that started the host sees run 1, `axx up`, go on throughout, and
// run 2, the fresh run, start and end.
func TestAFreshRunStartsTheServicesAnAxxHostKeepsAgain(t *testing.T) {
	dir, cleanups, cfg := keptHere(t)
	events := serveHostAs(t, dir, true)
	first := up(t, cfg)
	freshRun(t, cfg, first, cleanups)

	runs := map[int][]string{}
	commands := map[int]string{}
	reports := map[int]int{}
	served := 0
	for _, e := range events() {
		switch e.Event {
		case "serving":
			served++
		case "run":
			runs[e.Run] = append(runs[e.Run], e.State)
			commands[e.Run] = e.Command
			if e.State == "ended" && e.Error != nil {
				t.Errorf("run %d ended with an error: %+v", e.Run, e.Error)
			}
			if e.Kept != (e.Run == 2) {
				t.Errorf("run %d: kept %v", e.Run, e.Kept)
			}
		case "report":
			reports[e.Run]++
		}
	}
	want := map[int][]string{
		1: {"queued", "starting", "started", "stopping", "starting", "started"},
		2: {"queued", "started", "ended"},
	}
	if served != 1 || !slices.Equal(runs[1], want[1]) || !slices.Equal(runs[2], want[2]) || len(runs) != 2 {
		t.Errorf("host events: served %d, runs %v", served, runs)
	}
	if commands[1] != "axx up" || !strings.HasPrefix(commands[2], "axx run --fresh") || reports[2] == 0 {
		t.Errorf("commands %v, report lines %v", commands, reports)
	}

	// The services stay up after the run, until axx down: run 1 ends then.
	if stdout, stderr, code := run(t, "down"); code != int(exitcode.OK) || !strings.Contains(stdout, "stopped: api") {
		t.Fatalf("down: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if b, _ := os.ReadFile(cleanups); strings.Count(string(b), "api") != 2 {
		t.Errorf("cleanups after axx down: %q", b)
	}
}

// A run waits for another's turn with the services `axx up` keeps, in the
// order they asked: in a project an axx host serves, the host shows it
// waiting for that run, then its turn.
func TestAFreshRunWaitsForTheOneThatHasItsTurn(t *testing.T) {
	dir, _, cfg := keptHere(t)
	events := serveHostAs(t, dir, true)
	up(t, cfg)
	// Another run of the project has its turn (run 2 of the host's).
	ann, err := host.Find(dir)
	if err != nil || ann == nil {
		t.Fatalf("the host's announcement: %v %v", ann, err)
	}
	other, err := host.Open(context.Background(), ann, host.Request{Command: "axx run (another)", Kept: true}, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	endTurn, err := takeTurn(context.Background(), cfg, io.Discard, nil)
	if err != nil {
		t.Fatal(err)
	}
	other.Turn()

	type result struct {
		stderr string
		code   int
	}
	done := make(chan result, 1)
	go func() {
		_, stderr, code := run(t, "run", "--fresh", "--compact")
		done <- result{stderr, code}
	}()
	waiting := func() (host.Event, bool) {
		for _, e := range events() {
			if e.Event == "run" && e.Run == 3 && e.State == "waiting" {
				return e, true
			}
		}
		return host.Event{}, false
	}
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if _, ok := waiting(); ok {
			break
		}
		if time.Since(start) > 20*time.Second {
			t.Fatalf("the fresh run does not wait: %+v", events())
		}
	}
	if e, _ := waiting(); e.Holder != 2 || e.HolderCommand != "axx run (another)" || !e.Kept {
		t.Errorf("the waiting event: %+v", e)
	}
	endTurn()
	if err := other.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.code != int(exitcode.OK) || !strings.Contains(r.stderr, "waiting for another run of this project") {
		t.Fatalf("run --fresh: exit %d:\n%s", r.code, r.stderr)
	}
	var states []string
	for _, e := range events() {
		if e.Event == "run" && e.Run == 3 {
			states = append(states, e.State)
		}
	}
	if !slices.Equal(states, []string{"queued", "waiting", "started", "ended"}) {
		t.Errorf("the fresh run's states: %q", states)
	}
}

// `axx up` in a project an axx host serves ends with that host. The host
// stops the services it started as it ends, so `axx up` keeps none, and no
// command after it takes them for up: a run starts its own, and `axx up`
// starts them again. Before, `axx up` went on until `axx down`: a run found
// services that were gone, and a run with --fresh a host that no longer
// answered (AXX-E0502).
func TestAxxUpEndsWithTheHostThatStartedItsServices(t *testing.T) {
	dir, _, cfg := keptHere(t)
	_, stopHost := startHost(t, dir, false)
	up(t, cfg)
	stopHost()
	for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		if _, ok := liveUp(cfg); !ok {
			break
		}
		if time.Since(start) > 15*time.Second {
			t.Fatal("axx up still keeps the services of a host that ended")
		}
	}
	stdout, stderr, code := run(t, "run", "--fresh", "--compact")
	if code != int(exitcode.OK) || strings.Contains(stderr, "`axx up`") || strings.Contains(stdout+stderr, "AXX-E0502") {
		t.Fatalf("a run after the host ended: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if stdout, stderr, code := run(t, "up"); code != int(exitcode.OK) || strings.Contains(stdout+stderr, "already up") {
		t.Fatalf("axx up after the host ended: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if _, ok := liveUp(cfg); !ok {
		t.Error("axx up keeps nothing")
	}
}
