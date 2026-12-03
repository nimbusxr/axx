package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/exitcode"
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

// The supervisor keeps the arguments it was started with in up.json, which
// `axx run --fresh` starts it again with; no command prints them.
func TestUpKeepsTheSupervisorsArguments(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFiles(t, dir, map[string]string{"axx.yaml": "services:\n  api:\n    command: ./never-started\n"})
	args := supervisorArgs("", configFlags{profile: "ios", defines: []string{"local.host=docker"}}, "api", true, []string{"api"})
	want := []string{"__supervise", "--profile", "ios", "-D", "local.host=docker", "--debug", "api", "--coverage", "api"}
	if !slices.Equal(args, want) {
		t.Fatalf("supervisor arguments: %q, want %q", args, want)
	}
	b, _ := json.Marshal(upRecord{upState: upState{PID: os.Getpid(), Services: []string{"api"}, Started: time.Now()}, Locked: true, Args: args})
	writeFiles(t, dir, map[string]string{".axx/run/up.json": string(b)})
	cfg, err := config.Load(config.LoadOptions{WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	st, err := readUp(cfg)
	if err != nil || !slices.Equal(st.args, args) {
		t.Fatalf("read back: %q %v", st.args, err)
	}
	if out, err := json.Marshal(st); err != nil || strings.Contains(string(out), "__supervise") {
		t.Errorf("printed with them: %s %v", out, err)
	}
}

// An agent's `axx up` in a sandbox has its services from the axx host. A run
// with --fresh stops that supervisor, which gives the services back to the
// host, which stops them and cleans up; starts another, which the host starts
// them again for; and runs. The host serves throughout: an editor that started
// it sees one run (the first `axx up`) end and another begin, and nothing else.
func TestAFreshRunStartsTheServicesAnAxxHostKeepsAgain(t *testing.T) {
	t.Setenv(helperEnv, "1")
	t.Setenv(superviseEnv, "1")
	dir, cleanups := hostProject(t)
	events := serveHost(t, dir)
	if stdout, stderr, code := run(t, "up"); code != int(exitcode.OK) {
		t.Fatalf("up: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	t.Cleanup(func() { run(t, "down") })
	cfg, err := config.Load(config.LoadOptions{WorkDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	first, ok := liveUp(cfg)
	if !ok {
		t.Fatal("axx up keeps nothing")
	}

	stdout, stderr, code := run(t, "run", "--fresh", "--compact")
	if code != int(exitcode.OK) {
		t.Fatalf("run --fresh: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	for _, want := range []string{"starting the services `axx up` keeps again: api", "running with services `axx up` started again, which stay up: api"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	second, ok := liveUp(cfg)
	if !ok || second.PID == first.PID {
		t.Fatalf("after run --fresh: up %v, supervisor %d, before %d", ok, second.PID, first.PID)
	}
	// The host cleaned up after the first supervisor's services.
	if b, _ := os.ReadFile(cleanups); strings.TrimSpace(string(b)) != "api" {
		t.Errorf("cleanups after run --fresh: %q", b)
	}

	// What an editor that started the host sees: it served throughout, the
	// first `axx up`'s run ended, and the second's started and goes on.
	served, ended, started := 0, map[int]bool{}, []int{}
	for _, e := range events() {
		switch {
		case e.Event == "serving":
			served++
		case e.Event == "run" && e.Command != "axx up":
			t.Errorf("a run of the host's is not axx up's: %+v", e)
		case e.Event == "run" && e.State == "started":
			started = append(started, e.Run)
		case e.Event == "run" && e.State == "ended":
			ended[e.Run] = true
			if e.Error != nil {
				t.Errorf("the first axx up's run ended with an error: %+v", e.Error)
			}
		}
	}
	if served != 1 || len(started) != 2 || !ended[started[0]] || ended[started[1]] {
		t.Errorf("host events: served %d, started %v, ended %v", served, started, ended)
	}

	// The services stay up after the run, until axx down.
	if stdout, stderr, code := run(t, "down"); code != int(exitcode.OK) || !strings.Contains(stdout, "stopped: api") {
		t.Fatalf("down: exit %d:\n%s\n%s", code, stdout, stderr)
	}
	if b, _ := os.ReadFile(cleanups); strings.Count(string(b), "api") != 2 {
		t.Errorf("cleanups after axx down: %q", b)
	}
}
