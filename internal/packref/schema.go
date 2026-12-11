package packref

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/packset"
)

// WithSettings is the JSON Schema of axx.yaml with each pack's settings
// under packs.<name>, as the pack's own schema says them
// (core.Manifest.ConfigSchema): axx's packs from this reference, and the
// packs of own (a project's, which the axx that runs is built with), which
// win over a reference of the same name. An editor completes and checks a
// pack's section by it. A pack neither has keeps any mapping, as axx.yaml's
// own schema has it for every pack: axx reads a pack's section as the pack
// does, and the schema axx checks axx.yaml by stays as it is.
func WithSettings(schema []byte, own []core.Manifest) ([]byte, error) {
	var root map[string]any
	if err := json.Unmarshal(schema, &root); err != nil {
		return nil, err
	}
	props, _ := root["properties"].(map[string]any)
	packs, _ := props["packs"].(map[string]any)
	if packs == nil {
		return schema, nil
	}
	settings := map[string]json.RawMessage{}
	about := map[string]string{}
	for _, p := range Packs() {
		if len(p.Settings) > 0 {
			settings[p.Name] = p.Settings
			if c, ok := packset.Lookup(p.Name); ok {
				about[p.Name] = c.Summary
			}
		}
	}
	for _, m := range own {
		if len(m.ConfigSchema) > 0 && m.Name != "" {
			settings[m.Name] = m.ConfigSchema
			if _, ok := about[m.Name]; !ok {
				about[m.Name], _, _ = strings.Cut(m.Doc, "\n")
			}
		}
	}
	if len(settings) == 0 {
		return schema, nil
	}
	defs, _ := root["$defs"].(map[string]any)
	if defs == nil {
		defs = map[string]any{}
		root["$defs"] = defs
	}
	named, _ := packs["properties"].(map[string]any)
	if named == nil {
		named = map[string]any{}
	}
	for name, raw := range settings {
		var s map[string]any
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("packs.%s: the pack's settings schema: %w", name, err)
		}
		// The pack's definitions join axx.yaml's, by names of its own, and
		// its references follow them there.
		prefix := "pack-" + name + "-"
		for _, key := range []string{"$defs", "definitions"} {
			if d, ok := s[key].(map[string]any); ok {
				for k, v := range d {
					defs[prefix+k] = rebase(v, prefix)
				}
			}
			delete(s, key)
		}
		delete(s, "$schema")
		delete(s, "$id")
		rebase(s, prefix)
		if _, ok := s["description"]; !ok && about[name] != "" {
			s["description"] = "The " + name + " pack's settings: " + about[name] + "."
		}
		named[name] = s
	}
	packs["properties"] = named
	b, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// rebase points a pack's schema's references to its definitions at the
// names they have in axx.yaml's (prefix and the name).
func rebase(v any, prefix string) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			if s, ok := e.(string); ok && k == "$ref" {
				for _, at := range []string{"#/$defs/", "#/definitions/"} {
					if name, ok := strings.CutPrefix(s, at); ok {
						t[k] = "#/$defs/" + prefix + name
					}
				}
				continue
			}
			t[k] = rebase(e, prefix)
		}
	case []any:
		for i, e := range t {
			t[i] = rebase(e, prefix)
		}
	}
	return v
}
