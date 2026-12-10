package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/host"
	"github.com/nimbusxr/axx/internal/packref"
	"github.com/nimbusxr/axx/internal/packset"
)

// Identity is the canonical one-liner used everywhere axx describes itself.
const Identity = `axx (github.com/nimbusxr/axx, "axxeptance") is an open-source acceptance testing framework, the behavioral verification layer for agentic software factories: it verifies running software against executable acceptance criteria, black-box.`

// Main runs the CLI with args and returns the process exit code.
func Main(args []string) int {
	_ = os.Unsetenv(envPackBuild)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app := NewApp()
	if dir := os.Getenv(envHostMoved); dir != "" {
		// This process is an axx host that restarted on another version of
		// axx: if it ends before it serves, its announcement goes with it.
		defer host.Abandon(dir, os.Getpid())
	}
	remind := app.startUpgradeReminder(ctx, args)
	code := Run(ctx, app, args)
	remind(code)
	if file := os.Getenv(envExitFile); file != "" {
		// Running under Delve for --debug-steps, which does not pass the code on.
		_ = os.WriteFile(file, []byte(strconv.Itoa(code)), 0o600)
	}
	return code
}

// Run executes the CLI with an explicit App (for tests and embedding).
func Run(ctx context.Context, app *App, args []string) int {
	root := newRootCmd(app)
	// Honor --json even when cobra fails before parsing flags (unknown command).
	// Must follow newRootCmd: flag definition resets the bound variable.
	app.JSON = slices.Contains(args, "--json")
	if err := app.useDocsURL(); err != nil {
		return int(app.reportError(err))
	}
	if err := app.useProjectVersion(ctx, args); err != nil {
		return int(app.reportError(err))
	}
	if err := app.ensurePackCommand(ctx, root, args); err != nil {
		return int(app.reportError(err))
	}
	root.SetArgs(args)
	app.args = args
	root.SetOut(app.Stdout)
	root.SetErr(app.Stderr)

	err := root.ExecuteContext(ctx)
	if app.afterCommand != nil {
		err = app.afterCommand(err)
	}
	if err == nil {
		return int(exitcode.OK)
	}
	if ctx.Err() != nil {
		return int(exitcode.Interrupted)
	}
	var se silentExit
	if errors.As(err, &se) {
		return int(se.code)
	}
	found, _, ferr := root.Find(args)
	if ferr != nil {
		found = nil
	}
	if app.command == "" {
		// argument validation fails before PersistentPreRun sets the path
		app.command = "axx"
		if found != nil {
			app.command = found.CommandPath()
		}
	}
	var ue usageError
	isUsage := errors.As(err, &ue)
	if isUsage {
		err = ue.err
	}
	var ae *axxerr.Error
	if !errors.As(err, &ae) && (isUsage || !app.started) {
		hint := usageHint(found, app.command, err)
		if left := leftOutCommand(app.Config, found, err); left != "" {
			hint = left
		}
		err = axxerr.Wrap(err, "AXX-E0001", exitcode.Usage, "invalid usage").WithHint("%s", hint)
	}
	return int(app.reportError(err))
}

// unknownCommand reads the word of cobra's "unknown command" error.
var unknownCommand = regexp.MustCompile(`^unknown command "([^"]*)" for `)

// leftOutCommand is the hint for a command of a pack axx-packs.yaml lists
// under local, where this machine leaves it out (`axx demo` in CI): what
// the command is of, and why it is not here. "" for any other error.
func leftOutCommand(configPath string, c *cobra.Command, err error) string {
	m := unknownCommand.FindStringSubmatch(err.Error())
	if c == nil || c.HasParent() || m == nil {
		return ""
	}
	dir, derr := config.ProjectDir(configPath)
	if derr != nil {
		return ""
	}
	left, why := leftOutPacks(dir)
	for _, name := range left {
		p, ok := packref.Lookup(name)
		if !ok {
			continue
		}
		for _, cmd := range p.Commands {
			if cmd.Name == m[1] {
				return leftOutWhy("axx "+m[1], name, why)
			}
		}
	}
	return ""
}

// leftOutPacks are the packs of the local list of the project in dir that
// this machine leaves out, and why (packset.LocalLeftOut).
func leftOutPacks(dir string) ([]string, string) {
	f, found, err := packset.Load(dir)
	if err != nil || !found {
		return nil, ""
	}
	_, leftOut, _ := f.Used()
	var out []string
	for _, e := range leftOut {
		out = append(out, e.Key())
	}
	_, why := packset.LocalLeftOut()
	return out, why
}

// leftOutWhy says that a command is of a pack of the local list, which this
// machine leaves out, and how to have it.
func leftOutWhy(command, pack, why string) string {
	return fmt.Sprintf("`%s` is a command of the %s pack, which %s lists under local, for people's machines: it is left out here because %s. "+
		"To have it here, list the pack under packs (`axx pack add %s`), or set %s=true", command, pack, packset.FileName, why, pack, packset.EnvLocalPacks)
}

// usageHint is the hint of a usage error: for a word that is not one of
// the command's subcommands, the closest one and what the command does
// take; always, where its help is.
func usageHint(c *cobra.Command, path string, err error) string {
	help := fmt.Sprintf("run `%s --help`", path)
	m := unknownCommand.FindStringSubmatch(err.Error())
	if c == nil || m == nil {
		return help
	}
	var subs []string
	for _, s := range c.Commands() {
		if s.IsAvailableCommand() {
			subs = append(subs, s.Name())
		}
	}
	var hint string
	if len(subs) > 0 {
		hint = fmt.Sprintf("`%s` has these commands: %s", path, strings.Join(subs, ", "))
		if sug := c.SuggestionsFor(m[1]); len(sug) > 0 {
			hint = fmt.Sprintf("did you mean `%s %s`? ", path, sug[0]) + hint
		}
	} else {
		var flags []string
		c.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
			if !f.Hidden && f.Name != "help" {
				flags = append(flags, "--"+f.Name)
			}
		})
		hint = fmt.Sprintf("`%s` takes no arguments", path)
		if c.Short != "" {
			hint += ": " + strings.ToLower(c.Short[:1]) + c.Short[1:]
		}
		if len(flags) > 0 {
			hint += " (flags: " + strings.Join(flags, ", ") + ")"
		}
	}
	return hint + "; " + help
}

// usageError marks cobra flag/argument errors so they map to exit code 2.
type usageError struct{ err error }

func (u usageError) Error() string { return u.err.Error() }

func newRootCmd(app *App) *cobra.Command {
	var showVersion bool
	root := &cobra.Command{
		Use:   "axx",
		Short: "Verify running software against executable acceptance criteria",
		Long: Identity + `

Its criteria are Gherkin scenarios people can read, and its packs give the steps (REST and
OpenAPI, WireMock, SQL, MongoDB, Kafka, logs, files, web apps in real browsers, AWS, Google
Cloud, Azure): a project lists those it uses in axx-packs.yaml, beside packs of its own
steps. All of this answers offline, for this version.

Writing tests:
  axx steps                  every step of the project's packs, one line each: read it once
  axx steps show <id>...     the documentation of steps whose line leaves you unsure, several at once
  axx fmt && axx validate && axx lint && axx run --compact
                             lay out the features, check them and the test data, then run, in
                             one command: a run starts the services and stops them
  axx up, axx down           only to keep the services running and inspect them, after
                             reading .axx/logs/services.log; while they are up, axx run --fresh
  axx explain AXX-E...       what an error code means, and what to do

A step the project's packs lack: axx steps search <words> finds it in axx's other packs,
with the pack to add; axx pack list says what each pack reaches.

A scenario is one behavior: Given the state it starts from, one When, Then what is true
afterwards; a When after a Then is another scenario, and so is each acceptance criterion,
even when one action shows several. Every scenario uses data of its own.

Docs for people: ` + axxerr.DocsBase(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			app.started = true
			app.command = cmd.CommandPath()
			if !cmd.Flags().Changed("compact") && app.detectAgent() && !stdoutIsTerminal() {
				app.Compact = true
			}
			return app.ensurePacks(cmd.Context(), cmd)
		},
		// `axx --version` is `axx version`; `axx` alone prints the help.
		RunE: func(cmd *cobra.Command, _ []string) error {
			if showVersion {
				return printVersion(app)
			}
			return cmd.Help()
		},
	}
	root.Flags().BoolVar(&showVersion, "version", false, "print the axx version (as `axx version`)")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })

	pf := root.PersistentFlags()
	pf.BoolVar(&app.JSON, "json", false, "emit machine-readable JSON (stable envelope)")
	pf.BoolVar(&app.Compact, "compact", false, "print only what matters (auto-enabled for coding agents)")
	pf.StringVarP(&app.Config, "config", "c", "", "path to axx.yaml (default: search upward from the working directory)")
	pf.CountVarP(&app.Verbose, "verbose", "v", "increase log verbosity (-v, -vv)")
	pf.BoolVar(&app.NoColor, "no-color", os.Getenv("NO_COLOR") != "", "disable colored output")

	root.AddCommand(
		newRunCmd(app),
		newFmtCmd(app),
		newValidateCmd(app),
		newLintCmd(app),
		newFixturesCmd(app),
		newStepsCmd(app),
		newExplainCmd(app),
		newSchemaCmd(app),
		newDocsCmd(app),
		newInitCmd(app),
		newMCPCmd(app),
		newLSPCmd(app),
		newPackCmd(app),
		newSkillsCmd(app),
		newIDECmd(app),
		newDoctorCmd(app),
		newUpCmd(app),
		newDownCmd(app),
		newCleanCmd(app),
		newCacheCmd(app),
		newHostCmd(app),
		newEnvCmd(app),
		newConfigCmd(app),
		newSuperviseCmd(app),
		newUpgradeCmd(app),
		newInstallCmd(app),
		newVersionCmd(app),
	)
	addPackCommands(app, root)
	addCommandHooks(app, root)
	addRelaunch(app, root)
	return root
}

// wrapArgs converts cobra positional-argument validation errors into usage errors.
func wrapArgs(fn cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := fn(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}
