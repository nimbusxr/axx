package cli

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/fixtures"
	"github.com/nimbusxr/axx/internal/packref"
)

func newSchemaCmd(app *App) *cobra.Command {
	var out, kind string
	var outline, full bool
	cmd := &cobra.Command{
		Use:   "schema [config|overlay|factory|fixture|prototype]",
		Short: "Print the JSON Schema for axx.yaml or a fixture spec file",
		Long: `Print a JSON Schema, for editors and agents: axx.yaml by default (config, or
axx); overlay for the files axx lays over it, a profile's axx.<name>.yaml and
axx.local.yaml, which say only what differs and so require nothing that
axx.yaml says already; or factory, fixture or prototype for the *.factory.yaml,
*.fixture.yaml and *.prototype.yaml files of ` + "`axx fixtures`" + `, as an argument or
with --kind. Reference them from the files with:

  # yaml-language-server: $schema=` + config.SchemaID + `
  # yaml-language-server: $schema=` + config.OverlaySchemaID + `
  # yaml-language-server: $schema=` + fixtures.SchemaID("factory"),
		Args: wrapArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				if cmd.Flags().Changed("kind") && args[0] != kind {
					return axxerr.New("AXX-E0001", exitcode.Usage, "invalid usage: the schema kind is %q and --kind %q", args[0], kind).
						WithHint("name the kind once: `axx schema %s`", args[0])
				}
				kind = args[0]
			}
			switch kind {
			case "axx", "axx.yaml":
				kind = "config" // what agents call it
			}
			schema := config.SchemaJSON
			if kind == "overlay" {
				schema = config.OverlaySchemaJSON
			} else if kind != "" && kind != "config" {
				b, ok := fixtures.SchemaJSON(kind)
				if !ok {
					return axxerr.New("AXX-E0010", exitcode.Usage, "unknown schema kind %q", kind).
						WithHint("use one of: config, overlay, %s; a section of axx.yaml, like lint or services, is in `axx schema --outline`", strings.Join(fixtures.SchemaKinds, ", "))
				}
				schema = b
			}
			// An agent reads the outline: the JSON Schema says the same in five
			// times the tokens. (Saying so in the output sent agents for it.)
			if outline || (app.Compact && !full && out == "" && !app.JSON) {
				return schemaOutline(app.Stdout, schema)
			}
			// The schema an editor reads has each pack's settings, for it to
			// complete and check packs.<name>.
			if kind == "" || kind == "config" || kind == "overlay" {
				var err error
				if schema, err = schemaWithPacks(kind == "overlay"); err != nil {
					return err
				}
			}
			if out != "" {
				return os.WriteFile(out, schema, 0o644)
			}
			if app.JSON {
				return app.Emit(json.RawMessage(schema), nil)
			}
			_, err := app.Stdout.Write(schema)
			return err
		},
	}
	cmd.Flags().StringVarP(&out, "out", "o", "", "write to a file instead of stdout")
	cmd.Flags().StringVar(&kind, "kind", "config", "which schema: config (axx.yaml), overlay (axx.<profile>.yaml, axx.local.yaml), factory, fixture or prototype")
	cmd.Flags().BoolVar(&outline, "outline", false, "print the keys the file may have, nested, each with one line of description (a fraction of the schema's size)")
	cmd.Flags().BoolVar(&full, "full", false, "print the JSON Schema even in compact output, where the outline is the default")
	return cmd
}

// schemaWithPacks is axx.yaml's schema, or its overlays' (overlay), with each
// pack's settings under packs.<name>: axx's packs, and the project's own this
// axx is built with (packref.WithSettings).
func schemaWithPacks(overlay bool) ([]byte, error) {
	var own []core.Manifest
	for _, np := range engine.CompiledPacks() {
		own = append(own, np.Pack.Manifest())
	}
	b, err := packref.WithSettings(config.SchemaJSON, own)
	if err != nil || !overlay {
		return b, err
	}
	return config.GenerateOverlay(b)
}
