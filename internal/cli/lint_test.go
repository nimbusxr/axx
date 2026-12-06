package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/lint"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// lintProject creates a suite whose seeds collide on "mission-1".
func lintProject(t *testing.T, mode string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"axx.yaml": `version: 1
lint:
  include: [axx-lint.generated.yaml]
  config: {mode: ` + mode + `}
  rules:
    - name: Seed IDs
      filePatterns: ["seeds/*.yaml"]
      regex: '^\s+-?\s*id:\s*"([^"]+)"'
      validation: cross-file-unique
`,
		"axx-packs.yaml":          "packs: [sql]\n",
		"axx-lint.generated.yaml": "rules:\n  - {name: event ids, filePatterns: [\"kafka/*.json\"], type: jsonpath, jsonPath: id, validation: cross-file-unique}\n",
		"seeds/a.yaml":            "t:\n  - id: \"mission-1\"\n  - id: \"mission-2\"\n",
		"seeds/b.yaml":            "t:\n  - id: \"mission-1\"\n",
		"kafka/e.json":            `{"id": "e-1"}`,
		"features/f.feature":      "Feature: f\n  Background:\n    Given a parcels-db database with the following properties:\n      | url | x |\n  Scenario: s\n    Then the 2nd selection has 1 row\n",
	})
	t.Chdir(dir)
	return dir
}

func TestLintCommand(t *testing.T) {
	dir := lintProject(t, "error")

	out, stderr, code := run(t, "lint", "--compact=false")
	if code != int(exitcode.Undefined) {
		t.Fatalf("violations in error mode exit 3, got %d\n%s%s", code, out, stderr)
	}
	for _, want := range []string{
		"FAIL Seed IDs (cross-file-unique, 2 files): 1 duplicate value",
		`seeds/a.yaml:2:10  - id: "mission-1"`,
		"ok   event ids (cross-file-unique, 1 file)",
		"warn SQL selection and trigger ordinals",
		"features/f.feature:6",
		"axx lint: 10 rules, 4 files: 1 error, 1 warning",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("human output lacks %q:\n%s", want, out)
		}
	}

	out, _, code = run(t, "lint", "--json")
	var env struct {
		Envelope
		Data lint.Report `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	if code != 3 || env.OK || env.Command != "axx lint" || env.Data.Summary.Errors != 1 || env.Data.Rules[0].Findings[0].Value != "mission-1" {
		t.Fatalf("json envelope: exit %d %+v", code, env)
	}

	// --mode warn reports but passes; paths limit the report.
	if _, _, code := run(t, "lint", "--mode", "warn"); code != 0 {
		t.Errorf("--mode warn: exit %d", code)
	}
	if out, _, code := run(t, "lint", "kafka"); code != 0 || !strings.HasSuffix(out, ": ok\n") {
		t.Errorf("lint kafka reports only findings touching kafka/: exit %d\n%s", code, out)
	}
	if out, _, code := run(t, "lint", "seeds/b.yaml"); code != 3 || !strings.Contains(out, "1 error, 0 warnings") {
		t.Errorf("lint seeds/b.yaml: exit %d\n%s", code, out)
	}

	// Machine formats: to stdout, or to a file relative to axx.yaml (then
	// the human report still goes to stdout).
	out, _, code = run(t, "lint", "-f", "github", "-f", "sarif:build/lint.sarif", "-f", "junit:build/lint.xml", "-f", "json:build/lint.json")
	if code != 3 || !strings.Contains(out, "::error file=seeds/a.yaml,line=2,col=10,title=axx lint%3A Seed IDs::") {
		t.Errorf("github output (exit %d):\n%s", code, out)
	}
	if strings.Contains(out, "FAIL Seed IDs") {
		t.Errorf("stdout carries only the github format:\n%s", out)
	}
	for _, f := range []string{"build/lint.sarif", "build/lint.xml", "build/lint.json"} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil || len(b) == 0 {
			t.Errorf("%s not written: %v", f, err)
		}
	}
	out, _, _ = run(t, "lint", "-f", "sarif:build/only.sarif")
	if !strings.Contains(out, "axx lint: 10 rules") {
		t.Errorf("with only file outputs, the human report goes to stdout:\n%s", out)
	}
}

func TestLintCommandWarnMode(t *testing.T) {
	lintProject(t, "warn")
	out, _, code := run(t, "lint", "--compact=false")
	if code != 0 || !strings.Contains(out, "warn Seed IDs (cross-file-unique, warn mode, 2 files)") {
		t.Fatalf("warn mode passes (exit %d):\n%s", code, out)
	}
	if _, _, code := run(t, "lint", "--mode", "error"); code != 3 {
		t.Errorf("--mode error overrides the configured warn mode: exit %d", code)
	}
}

func TestLintCommandErrors(t *testing.T) {
	dir := lintProject(t, "error")
	for _, tt := range []struct {
		args []string
		code string
	}{
		{[]string{"lint", "--format", "bogus"}, "AXX-E0805"},
		{[]string{"lint", "--mode", "strict"}, "AXX-E0805"},
	} {
		_, stderr, code := run(t, tt.args...)
		if code != int(exitcode.Usage) || !strings.Contains(stderr, tt.code) {
			t.Errorf("%v: exit %d, stderr %q", tt.args, code, stderr)
		}
	}

	writeFiles(t, dir, map[string]string{"axx-lint.generated.yaml": "rules:\n  - {name: bad, filePatterns: [x], regex: '(x'}\n"})
	_, stderr, code := run(t, "lint")
	if code != int(exitcode.Usage) || !strings.Contains(stderr, "error[AXX-E0804]: axx-lint.generated.yaml:2:") || !strings.Contains(stderr, "hint:") {
		t.Errorf("config errors exit 2 with a code, location and hint: exit %d\n%s", code, stderr)
	}
	out, _, _ := run(t, "lint", "--json")
	var env Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil || env.OK || len(env.Errors) != 1 || env.Errors[0].Code != "AXX-E0804" || env.Errors[0].Location == nil {
		t.Errorf("json error envelope: %v %s", err, out)
	}

	writeFiles(t, dir, map[string]string{"axx.yaml": "version: 1\nlint:\n  rules:\n    - {name: r, filePatterns: [x], regex: '(x)', validation: unique}\n"})
	if _, stderr, code := run(t, "lint"); code != int(exitcode.Usage) || !strings.Contains(stderr, "AXX-E0102") || !strings.Contains(stderr, "axx.yaml:4:") {
		t.Errorf("schema errors in the lint section: exit %d\n%s", code, stderr)
	}
}

func TestValidateAndDoctorShowLint(t *testing.T) {
	dir := lintProject(t, "error")
	out, _, code := run(t, "validate", "--json")
	var env struct {
		Data ValidationReport `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != 0 {
		t.Fatalf("validate: exit %d %v\n%s", code, err, out)
	}
	if w := env.Data.Warnings; len(w) != 1 || w[0].Location != "features/f.feature:6" || w[0].Text != "the 2nd selection has 1 row" || !strings.Contains(w[0].Message, "AXX-E0830") {
		t.Errorf("validate warnings: %+v", env.Data.Warnings)
	}
	out, _, _ = run(t, "validate")
	if !strings.Contains(out, "features/f.feature:6: warning: the 2nd selection has 1 row") || !strings.Contains(out, ": ok, 1 warning") {
		t.Errorf("validate human output:\n%s", out)
	}

	doctorCheck := func() DoctorCheck {
		t.Helper()
		out, _, _ := run(t, "doctor", "--json")
		var env struct {
			Data DoctorReport `json:"data"`
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatalf("doctor: %v\n%s", err, out)
		}
		for _, c := range env.Data.Checks {
			if c.Name == "lint rules" {
				return c
			}
		}
		t.Fatalf("doctor has no lint check:\n%s", out)
		return DoctorCheck{}
	}
	if c := doctorCheck(); c.Status != "ok" || c.Detail != "2 rules" {
		t.Errorf("doctor lint check: %+v", c)
	}
	writeFiles(t, dir, map[string]string{"axx-lint.generated.yaml": "rules: [\n"})
	if c := doctorCheck(); c.Status != "warn" || !strings.Contains(c.Detail, "axx-lint.generated.yaml") || c.Hint == "" {
		t.Errorf("doctor notes an invalid lint config: %+v", c)
	}
}

func TestLintWithoutLintSection(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	writeFiles(t, dir, map[string]string{"axx.yaml": "version: 1\n"})
	t.Chdir(dir)
	out, _, code := run(t, "lint")
	if code != 0 || !strings.Contains(out, "no test-data isolation rules configured") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// The example suite must lint cleanly (generated fixture outputs such as
// kafka/*.json may be absent: a pattern that matches nothing is fine).
func TestLintExampleSuite(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "examples", "parcels", "acceptance"))
	if err != nil {
		t.Fatal(err)
	}
	// The example's own pack (./depots) is a module of the examples, which
	// this test's binary cannot hold: a pack of the same name stands in for
	// it. It registers a partitioner and has no steps nor checks, so lint
	// sees the same as with it.
	engine.Register("./depots", depotsStandIn{})
	t.Chdir(dir)
	out, stderr, code := run(t, "lint", "--compact=false")
	if code != 0 {
		t.Fatalf("axx lint on the example: exit %d\n%s%s", code, out, stderr)
	}
	if !strings.Contains(out, "ok   Parcel references in seeds") || strings.Contains(out, "warn ") {
		t.Errorf("unexpected report:\n%s", out)
	}
}

// Hand-written seeds of one shape get a hint toward fixture factories, which
// changes neither the findings nor the exit code.
func TestLintHintsAtFixtureFactories(t *testing.T) {
	dir, _ := filepath.EvalSymlinks(t.TempDir())
	seed := func(ref string) string {
		return "parcels.parcels:\n  - reference: \"" + ref + "\"\n    sender: \"kestrel-books\"\n"
	}
	writeFiles(t, dir, map[string]string{
		"axx.yaml":                "version: 1\n",
		"axx-packs.yaml":          "packs: [sql]\n",
		"seeds/portal-find.yaml":  seed("PX-WEB-5151"),
		"seeds/portal-open.yaml":  seed("PX-WEB-5141"),
		"seeds/portal-track.yaml": seed("PX-WEB-5161"),
		"features/portal.feature": "Feature: portal\n  Background:\n    Given a portal-db database with the following properties:\n      | url | x |\n" +
			"  Scenario: find\n    Given a seeds/portal-find.yaml db seed\n" +
			"  Scenario: open\n    Given a seeds/portal-open.yaml db seed\n  Scenario: track\n    Given a seeds/portal-track.yaml db seed\n",
	})
	t.Chdir(dir)
	out, stderr, code := run(t, "lint", "--compact")
	if code != 0 {
		t.Fatalf("exit %d: %s%s", code, out, stderr)
	}
	if !strings.Contains(out, "hint: seeds/ has 3 hand-written .yaml files of one shape (parcels.parcels) that no fixture factory generates") {
		t.Errorf("output:\n%s", out)
	}
	out, _, code = run(t, "lint", "--json")
	var env struct {
		OK   bool        `json:"ok"`
		Data lint.Report `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != 0 || !env.OK {
		t.Fatalf("exit %d %v\n%s", code, err, out)
	}
	if len(env.Data.Hints) != 1 || env.Data.Summary.Warnings != 0 {
		t.Errorf("hints %q, summary %+v", env.Data.Hints, env.Data.Summary)
	}
}

// --mode error makes the builtin feature checks errors too: CI can fail on
// an ordinal every run would fail on, before any app starts.
func TestLintModeErrorAppliesToTheFeatureChecks(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFiles(t, dir, map[string]string{
		"axx.yaml":           "version: 1\n",
		"axx-packs.yaml":     "packs: [sql]\n",
		"features/f.feature": "Feature: f\n  Background:\n    Given a parcels-db database with the following properties:\n      | url | x |\n  Scenario: s\n    Then the 2nd selection has 1 row\n",
	})
	if out, stderr, code := run(t, "lint"); code != int(exitcode.OK) || !strings.Contains(out, "1 warning") {
		t.Fatalf("by default a warning: exit %d\n%s%s", code, out, stderr)
	}
	out, stderr, code := run(t, "lint", "--mode", "error")
	if code != int(exitcode.Undefined) || !strings.Contains(out, "1 error") || !strings.Contains(out, "AXX-E0830") {
		t.Fatalf("--mode error: exit %d\n%s%s", code, out, stderr)
	}
}

// Every fixture family's identities become lint rules in the format it
// writes: a hand-written file beside the generated ones that reuses an
// identity value fails `axx lint`, naming both files.
func TestGeneratedRulesCatchAHandWrittenDuplicate(t *testing.T) {
	cases := []struct {
		name, corpus string
		edit         [2]string // factory text replaced, to pick a dataset format
		file, body   string    // the hand-written neighbor
		generated    string    // the generated file holding the value
	}{
		{
			name: "YAML seeds", corpus: "dataset-corpus",
			file: "seeds/missions/legacy.yaml", body: "space.missions:\n  - id: msn-mission-alpha\n    name: Legacy\n",
			generated: "seeds/missions/mission-alpha.yaml:2",
		},
		{
			name: "flat XML seeds", corpus: "dataset-corpus", edit: [2]string{"family: dataset", "family: dataset\n  options: { format: xml }"},
			file: "seeds/missions/legacy.xml", body: "<?xml version=\"1.0\"?>\n<dataset>\n  <space.missions id=\"msn-mission-alpha\" name=\"Legacy\"/>\n</dataset>\n",
			generated: "seeds/missions/mission-alpha.xml:3",
		},
		{
			name: "CSV seeds", corpus: "dataset-corpus", edit: [2]string{"family: dataset", "family: dataset\n  options: { format: csv }"},
			file: "seeds/missions/legacy/space.missions.csv", body: "id,name\nmsn-mission-alpha,Legacy\n",
			generated: "seeds/missions/mission-alpha/space.missions.csv:2",
		},
		{
			name: "YAML documents", corpus: "yaml-corpus",
			file: "configs/legacy.yaml", body: "service: svc-checkout-config\nport: 8081\n",
			generated: "configs/checkout-config.yaml:1",
		},
		{
			name: "XML documents", corpus: "xml-corpus",
			file: "orders/legacy.xml", body: "<order id=\"ord-order-single\" channel=\"WEB\"/>\n",
			generated: "orders/order-single.xml:2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := filepath.EvalSymlinks(t.TempDir())
			src := filepath.Join("..", "fixtures", "testdata", "corpus", tc.corpus)
			err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				rel, _ := filepath.Rel(src, p)
				b, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if tc.edit[0] != "" && strings.HasSuffix(p, ".factory.yaml") {
					b = []byte(strings.Replace(string(b), tc.edit[0], tc.edit[1], 1))
				}
				writeFile(t, filepath.Join(dir, rel), string(b))
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, "axx.yaml"), "version: 1\nlint:\n  include: [axx-lint.generated.yaml]\n")
			t.Chdir(dir)
			if _, stderr, code := run(t, "fixtures", "generate"); code != 0 {
				t.Fatalf("generate exit %d: %s", code, stderr)
			}
			if out, stderr, code := run(t, "lint", "--compact=false"); code != 0 {
				t.Fatalf("the generated files alone lint clean: exit %d\n%s%s", code, out, stderr)
			}
			writeFile(t, filepath.Join(dir, filepath.FromSlash(tc.file)), tc.body)
			out, stderr, code := run(t, "lint", "--compact=false")
			if code != int(exitcode.Undefined) || !strings.Contains(out, lint.CodeDuplicate) ||
				!strings.Contains(out, tc.file) || !strings.Contains(out, tc.generated) {
				t.Errorf("a hand-written duplicate fails lint at both files: exit %d\n%s%s", code, out, stderr)
			}
		})
	}
}

// A scenario is one behavior: `axx lint` fails on a second When or Then, unless the
// project says warn, for the suite it is still cleaning up.
func TestLintFailsOnASecondWhenUnlessTheConfigSaysWarn(t *testing.T) {
	const feature = "Feature: f\n  Scenario: s\n    When the request is executed\n    When the request is executed\n    Then the response status code is 200\n"
	for _, tc := range []struct {
		name, yaml string
		args       []string
		want       exitcode.Code
		says       string
	}{
		{"by default", "version: 1\n", nil, exitcode.Undefined, "1 error"},
		{"the config says warn", "version: 1\nlint:\n  config:\n    mode: warn\n", nil, exitcode.OK, "1 warning"},
		{"the flag says warn", "version: 1\n", []string{"--mode", "warn"}, exitcode.OK, "1 warning"},
		{"the flag beats the config", "version: 1\nlint:\n  config:\n    mode: warn\n", []string{"--mode", "error"}, exitcode.Undefined, "1 error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agentProject(t, map[string]string{"axx.yaml": tc.yaml, "features/a.feature": feature})
			out, stderr, code := run(t, append([]string{"lint"}, tc.args...)...)
			if code != int(tc.want) {
				t.Fatalf("exit %d, want %d: %s %s", code, tc.want, out, stderr)
			}
			if !strings.Contains(out+stderr, tc.says) || !strings.Contains(out+stderr, "a second When") {
				t.Errorf("no %q in:\n%s\n%s", tc.says, out, stderr)
			}
		})
	}
}

// The scenario can still run, so the others report it as a warning.
func TestValidateOnlyWarnsAboutASecondWhen(t *testing.T) {
	agentProject(t, map[string]string{
		"axx.yaml":           "version: 1\n",
		"features/a.feature": "Feature: f\n  Scenario: s\n    When the request is executed\n    When the request is executed\n",
	})
	out, stderr, _ := run(t, "validate")
	if !strings.Contains(out+stderr, "a second When") {
		t.Errorf("no warning in:\n%s\n%s", out, stderr)
	}
}

// depotsStandIn stands in for the parcels example's own pack.
type depotsStandIn struct{}

func (depotsStandIn) Manifest() core.Manifest { return core.Manifest{Name: "depots"} }
