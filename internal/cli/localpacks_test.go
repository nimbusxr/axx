package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/packset"
)

// A project lists under local the packs people use on their own machines:
// `axx pack add --local` puts them there, `axx pack list` marks them, and a
// test's step of one is told on the machine that has it. Where CI is set the
// pack is left out: its step is undefined, saying why, and its command says
// why it is not here.
func TestLocalPacksAreForPeoplesMachines(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("AXX_LOCAL_PACKS", "")
	project(t, "rest")
	dir, _ := os.Getwd()
	writeFiles(t, dir, map[string]string{
		"features/parcels/held.feature": "Feature: Held parcels\n\n  Scenario: a held parcel is listed\n    Then the selection has 1 row\n",
	})

	out, _, code := run(t, "pack", "add", "--local", "sql", "demo")
	if code != int(exitcode.OK) || !strings.Contains(out, "added sql, demo under local") {
		t.Fatalf("pack add --local: exit %d, %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "axx-packs.yaml")); !strings.Contains(string(b), "packs:\n  - rest\n") ||
		!strings.Contains(string(b), "local:\n  - sql\n  - demo\n") {
		t.Fatalf("axx-packs.yaml:\n%s", b)
	}

	out, _, _ = run(t, "pack", "list")
	for _, want := range []string{"sql", "demo"} {
		if !lineWith(out, "  "+want+" ", "(local: left out in CI)") {
			t.Errorf("pack list does not mark %s as local:\n%s", want, out)
		}
	}
	if lineWith(out, "  rest ", "(local") {
		t.Errorf("pack list marks rest as local:\n%s", out)
	}

	out, _, _ = run(t, "validate")
	if !strings.Contains(out, "AXX-E0842") || !strings.Contains(out, "sql.") || !strings.Contains(out, "lists under local") {
		t.Errorf("validate does not say the test uses a local pack's step:\n%s", out)
	}

	t.Setenv("CI", "true")
	out, _, _ = run(t, "pack", "list")
	if !lineWith(out, "  sql ", "(local: left out here because CI is set)") {
		t.Errorf("pack list in CI:\n%s", out)
	}
	out, errOut, code := run(t, "validate")
	if code == int(exitcode.OK) || !strings.Contains(out+errOut, "which axx-packs.yaml lists under local, for people's machines: it is left out here because CI is set") {
		t.Errorf("validate in CI: exit %d\n%s%s", code, out, errOut)
	}
	_, errOut, code = run(t, "demo", "features/parcels/held.feature")
	if code != int(exitcode.Usage) || !strings.Contains(errOut, "`axx demo` is a command of the demo pack, which axx-packs.yaml lists under local") ||
		!strings.Contains(errOut, "AXX_LOCAL_PACKS=true") || strings.Contains(errOut, "experimental") {
		t.Errorf("axx demo in CI: exit %d\n%s", code, errOut)
	}

	t.Setenv("AXX_LOCAL_PACKS", "true")
	if out, _, _ = run(t, "pack", "list"); !lineWith(out, "  sql ", "(local: left out in CI)") {
		t.Errorf("AXX_LOCAL_PACKS=true in CI keeps them:\n%s", out)
	}

	// Added without --local, a local pack moves to the packs.
	t.Setenv("CI", "")
	t.Setenv("AXX_LOCAL_PACKS", "")
	if out, _, code = run(t, "pack", "add", "sql"); code != int(exitcode.OK) || !strings.Contains(out, "added sql\n") {
		t.Fatalf("pack add sql: exit %d, %q", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "axx-packs.yaml")); !strings.Contains(string(b), "packs:\n  - rest\n  - sql\n") ||
		!strings.Contains(string(b), "local:\n  - demo\n") {
		t.Fatalf("axx-packs.yaml after moving sql:\n%s", b)
	}
	if out, _, _ = run(t, "validate"); strings.Contains(out, "AXX-E0842") {
		t.Errorf("a step of a pack of every machine is told as local:\n%s", out)
	}
}

// lineWith reports whether a line of out starts with start and has want.
func lineWith(out, start, want string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, start) && strings.Contains(line, want) {
			return true
		}
	}
	return false
}

// In CI, the project's axx is built without the local packs, so their
// commands are unknown words: the error says whose command it is, and why
// it is not here.
func TestALeftOutPacksCommandSaysWhyItIsNotHere(t *testing.T) {
	project(t, "rest")
	dir, _ := os.Getwd()
	writeFiles(t, dir, map[string]string{"axx-packs.yaml": "packs: [rest]\nlocal: [demo]\n"})
	root := &cobra.Command{Use: "axx"}
	unknown := errors.New(`unknown command "demo" for "axx"`)
	t.Setenv("CI", "")
	t.Setenv("AXX_LOCAL_PACKS", "")
	if got := leftOutCommand("", root, unknown); got != "" {
		t.Errorf("on a person's machine: %q", got)
	}
	t.Setenv("CI", "1")
	got := leftOutCommand("", root, unknown)
	if !strings.Contains(got, "`axx demo` is a command of the demo pack") || !strings.Contains(got, "left out here because CI is set") {
		t.Errorf("in CI: %q", got)
	}
	if got := leftOutCommand("", root, errors.New(`unknown command "nope" for "axx"`)); got != "" {
		t.Errorf("a word that is no pack's command: %q", got)
	}
}

// A build in CI pins the modules it built, and keeps the pins of the local
// packs it left out; on a person's machine, the build's pins are the lock.
func TestABuildInCIKeepsTheLocalPacksPins(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"axx-packs.yaml": "packs: [example.com/team/a]\nlocal: [example.com/team/b]\n"})
	built := []packset.LockedModule{{Path: "example.com/team/a", Version: "v1.1.0"}}
	had := []packset.LockedModule{{Path: "example.com/team/a", Version: "v1.0.0"}, {Path: "example.com/team/b", Version: "v0.2.0"}}
	t.Setenv("AXX_LOCAL_PACKS", "")
	t.Setenv("CI", "true")
	if got := keptPins(dir, built, had); len(got) != 2 || got[0] != built[0] || got[1] != had[1] {
		t.Errorf("in CI: %v", got)
	}
	t.Setenv("CI", "")
	if got := keptPins(dir, built, had); len(got) != 1 || got[0] != built[0] {
		t.Errorf("on a person's machine: %v", got)
	}
}
