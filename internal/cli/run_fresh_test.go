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
