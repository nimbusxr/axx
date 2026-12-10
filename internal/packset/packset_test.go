package packset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		raw  string
		kind Kind
		key  string
		ver  string
	}{
		{"rest", Published, "rest", ""},
		{"./steps", Local, "./steps", ""},
		{"steps/../lib", Local, "", ""}, // not a valid entry: no ./ and no dot in the host
		{"../shared/steps", Local, "../shared/steps", ""},
		{"github.com/team/axx-grpc@v1.2.0", Module, "github.com/team/axx-grpc", "v1.2.0"},
		{"example.com/steps", Module, "example.com/steps", ""},
	}
	for _, c := range cases {
		e, err := Parse(c.raw)
		if c.key == "" {
			if err == nil {
				t.Errorf("%s: want an error", c.raw)
			}
			continue
		}
		if err != nil || e.Kind != c.kind || e.Key() != c.key || e.Version != c.ver {
			t.Errorf("%s: %+v %v", c.raw, e, err)
		}
	}
}

func TestFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if _, found, err := Load(dir); found || err != nil {
		t.Fatalf("missing file: %v %v", found, err)
	}
	f := &File{}
	added, _ := f.Add("rest", "sql", "./steps", "github.com/x/y@v1.0.0")
	if len(added) != 4 {
		t.Fatalf("added %v", added)
	}
	if added, _ := f.Add("rest", "github.com/x/y@v1.1.0"); len(added) != 1 || f.Packs[3] != "github.com/x/y@v1.1.0" {
		t.Fatalf("re-add: %v %v", added, f.Packs)
	}
	if removed, _ := f.Remove("sql", "github.com/x/y"); len(removed) != 2 {
		t.Fatalf("removed %v", removed)
	}
	if err := f.Save(dir); err != nil {
		t.Fatal(err)
	}
	g, found, err := Load(dir)
	if err != nil || !found || strings.Join(g.Packs, ",") != "rest,./steps" {
		t.Fatalf("loaded %v %v %v", g, found, err)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("packs: [rest, rest]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Fatalf("duplicate: %v", err)
	}
	l := &Lock{Axx: "v0.1.0", Modules: []LockedModule{{Path: "github.com/x/y", Version: "v1.1.0"}}}
	if err := l.Save(dir); err != nil {
		t.Fatal(err)
	}
	m, err := LoadLock(dir)
	if err != nil || m.Version("github.com/x/y") != "v1.1.0" || m.Version("other") != "" {
		t.Fatalf("lock %+v %v", m, err)
	}
}

// The local list is on people's machines and left out where CI is set, or
// where AXX_LOCAL_PACKS says false; a person's own axx-packs.local.yaml adds
// local packs; adding a pack to the other list moves it.
func TestLocalPacksAreLeftOutInCI(t *testing.T) {
	dir := t.TempDir()
	f := &File{}
	if _, err := f.Add("rest", "demo"); err != nil {
		t.Fatal(err)
	}
	if added, _ := f.AddLocal("demo", "./tools"); strings.Join(added, ",") != "demo,./tools" ||
		strings.Join(f.Packs, ",") != "rest" || strings.Join(f.Local, ",") != "demo,./tools" {
		t.Fatalf("added %v: packs %v, local %v", added, f.Packs, f.Local)
	}
	if err := f.Save(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, FileName)); !strings.Contains(string(b), "local:\n  - demo\n  - ./tools\n") {
		t.Fatalf("the file:\n%s", b)
	}
	if err := os.WriteFile(filepath.Join(dir, OwnName), []byte("packs: [demo-studio, rest]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	keys := func(es []Entry) string {
		var out []string
		for _, e := range es {
			k := e.Key()
			if e.LocalOnly {
				k += "*"
			}
			out = append(out, k)
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct{ ci, local, used, out string }{
		{"", "", "rest,demo*,./tools*,demo-studio*", ""},
		{"true", "", "rest", "demo*,./tools*,demo-studio*"},
		{"false", "", "rest,demo*,./tools*,demo-studio*", ""},
		{"true", "true", "rest,demo*,./tools*,demo-studio*", ""},
		{"", "false", "rest", "demo*,./tools*,demo-studio*"},
	} {
		t.Setenv("CI", c.ci)
		t.Setenv(EnvLocalPacks, c.local)
		used, out, err := g.Used()
		if err != nil || keys(used) != c.used || keys(out) != c.out {
			t.Errorf("CI=%q %s=%q: used %s, left out %s, %v", c.ci, EnvLocalPacks, c.local, keys(used), keys(out), err)
		}
	}
	// What a person's own file lists is never written into axx-packs.yaml.
	if err := g.Save(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, FileName)); strings.Contains(string(b), "demo-studio") {
		t.Fatalf("a person's own pack in the project's file:\n%s", b)
	}
	if removed, _ := g.Remove("demo", "rest"); strings.Join(removed, ",") != "demo,rest" {
		t.Fatalf("removed %v", removed)
	}
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("packs: [rest]\nlocal: [rest]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Fatalf("a pack in both lists: %v", err)
	}
}

// A pack only a local one builds on is local too; one a pack of the packs
// builds on is everywhere.
func TestWhatALocalPackBuildsOnIsLocal(t *testing.T) {
	f := &File{Packs: []string{"web-screenshots"}, Local: []string{"demo-studio"}}
	entries, err := f.Entries()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range WithRequired(entries) {
		want := e.Key() == "demo-studio" || e.Key() == "demo"
		if e.LocalOnly != want {
			t.Errorf("%s: local %v", e.Key(), e.LocalOnly)
		}
	}
}
