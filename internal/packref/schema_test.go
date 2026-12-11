package packref

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/config"
)

// compile compiles a schema of axx.yaml, every reference resolved.
func compile(t *testing.T, schema []byte) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(config.SchemaID, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(config.SchemaID)
	if err != nil {
		t.Fatalf("the schema does not compile: %v", err)
	}
	return s
}

// asJSON is a YAML document as the schema reads it.
func asJSON(t *testing.T, doc string) any {
	t.Helper()
	var v any
	if err := yaml.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The schema an editor reads has each pack's settings under packs.<name>,
// the project's own packs' too: an editor completes them, and checks them
// as the pack's schema says. A pack it does not know keeps any mapping.
func TestTheSchemaHasEveryPacksSettings(t *testing.T) {
	own := core.Manifest{Name: "vela", Doc: "Vela stacks.\nMore.", ConfigSchema: json.RawMessage(
		`{"type":"object","additionalProperties":false,"properties":{"stack":{"$ref":"#/$defs/name"}},"$defs":{"name":{"type":"string"}}}`)}
	b, err := WithSettings(config.SchemaJSON, []core.Manifest{own})
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		Properties struct {
			Packs struct {
				Properties map[string]struct {
					Description string `json:"description"`
				} `json:"properties"`
				AdditionalProperties bool `json:"additionalProperties"`
			} `json:"packs"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatal(err)
	}
	packs := root.Properties.Packs
	for _, p := range Packs() {
		if _, ok := packs.Properties[p.Name]; ok != (len(p.Settings) > 0) {
			t.Errorf("packs.%s: in the schema %v, has settings %v", p.Name, ok, len(p.Settings) > 0)
		}
	}
	if !packs.AdditionalProperties || packs.Properties["vela"].Description != "The vela pack's settings: Vela stacks.." &&
		packs.Properties["vela"].Description != "The vela pack's settings: Vela stacks." {
		t.Errorf("packs: %+v", packs.Properties["vela"])
	}
	s := compile(t, b)
	for doc, ok := range map[string]bool{
		"version: 1\npacks:\n  rest:\n    tls:\n      verify: false\n":      true,
		"version: 1\npacks:\n  rest:\n    nope: 1\n":                        false,
		"version: 1\npacks:\n  kafka:\n    maxRecords: many\n":              false,
		"version: 1\npacks:\n  vela:\n    stack: parcels\n":                 true,
		"version: 1\npacks:\n  vela:\n    stack: 3\n":                       false,
		"version: 1\npacks:\n  someones-own:\n    anything: [1, 2]\n":       true,
		"version: 1\npacks:\n  demo:\n    diagrams:\n      system: a.mmd\n": true,
	} {
		if err := s.Validate(asJSON(t, doc)); (err == nil) != ok {
			t.Errorf("%s: valid %v, want %v: %v", doc, err == nil, ok, err)
		}
	}
	// The overlays' schema is made from it, and holds the settings too.
	overlay, err := config.GenerateOverlay(b)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(overlay), `"stack"`) {
		t.Error("the overlays' schema lacks a pack's settings")
	}
}

// The examples' axx.yaml files hold to their packs' schemas, as an editor
// checks them: a pack's schema that is wrong would mark a right setting.
func TestTheExamplesHoldToThePacksSchemas(t *testing.T) {
	b, err := WithSettings(config.SchemaJSON, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := compile(t, b)
	files, _ := filepath.Glob("../../examples/*/*/axx.yaml")
	more, _ := filepath.Glob("../../examples/*/*/*/axx.yaml")
	files = append(files, more...)
	if len(files) < 5 {
		t.Fatalf("examples: %v", files)
	}
	for _, f := range files {
		doc, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(doc), "\npacks:") {
			continue
		}
		if err := s.Validate(asJSON(t, string(doc))); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
