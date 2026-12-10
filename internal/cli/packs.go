package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/spf13/cobra"

	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/packbuild"
	"github.com/nimbusxr/axx/internal/packset"
	"github.com/nimbusxr/axx/internal/skills"
	"github.com/nimbusxr/axx/internal/version"
)

// envPackBuild marks a process started from a build with the project's
// packs, so it never tries to build again.
const envPackBuild = "AXX_PACK_BUILD"

// packBuilt is whether this process was started so. Main takes the variable
// out of the environment, so that what this axx starts does not inherit it: a
// service's command that runs axx prepares the packs of its own project.
var packBuilt = os.Getenv(envPackBuild) != ""

// commandsNeedingPacks load the project's steps, or start what does: up's
// supervisor is this same executable, and its packs prepare the apps.
var commandsNeedingPacks = []string{"run", "up", "env", "config", "validate", "lint", "steps", "explain", "mcp", "lsp", "doctor", "skills", "docs"}

// commandsWithoutPacks manage axx and its packs, serve the commands that run
// with them, or only lay out feature files (fmt, which reads no step): they
// run with the axx that was started, so no pack's hook runs with them. Every other command runs with the project's packs, for
// their hooks; one that needs none of its own (commandsNeedingPacks) runs
// without them when they cannot be prepared, and says that their hooks did
// not run.
var commandsWithoutPacks = []string{"pack", "init", "upgrade", "install", "version", "cache", "fmt", "supervise", "help", "completion", "__complete", "__completeNoDesc"}

// commandsFromReference only say what steps and packs there are: when the
// project's packs cannot be prepared (no network yet, say), they answer from
// axx's reference of its packs (internal/packref), with a note, as `axx pack
// show` always does.
var commandsFromReference = []string{"axx steps", "axx steps list", "axx steps search", "axx steps show", "axx steps explain", "axx explain", "axx pack list"}

// ensurePacks makes sure the running axx has the project's packs compiled
// in. If it has not, it builds (or reuses) such an axx and replaces this
// process with it.
func (a *App) ensurePacks(ctx context.Context, cmd *cobra.Command) error {
	top := cmd
	for top.HasParent() && top.Parent().HasParent() {
		top = top.Parent()
	}
	strict := slices.Contains(commandsNeedingPacks, top.Name()) || cmd.CommandPath() == "axx pack list"
	// `axx pack show` of a pack axx does not publish shows one of the
	// project's own, which only an axx built with them has.
	if args := cmd.Flags().Args(); cmd.CommandPath() == "axx pack show" && len(args) == 1 {
		if _, published := packset.Lookup(args[0]); !published {
			strict = true
		}
	}
	needs := strict || (top != cmd.Root() && !slices.Contains(commandsWithoutPacks, top.Name()))
	switch cmd.CommandPath() {
	case "axx mcp install":
		needs = false // writes agents' configuration, no steps
	case "axx docs serve":
		needs = false // serves the docs of axx's release, whatever the project's packs
	}
	if !needs || packBuilt {
		return nil
	}
	if fl := cmd.Flags().Lookup("debug-steps"); fl != nil && fl.Changed {
		return nil // --debug-steps builds its own axx, with debug information
	}
	if fl := cmd.Flags().Lookup("scope"); fl != nil && fl.Value.String() == "user" {
		return nil // a home directory's skills serve every project, whatever its packs
	}
	if cmd.CommandPath() == "axx skills update" {
		dir, err := config.ProjectDir(a.Config)
		if err != nil {
			return nil //nolint:nilerr // no project: the home directory's skills are all there are
		}
		if _, ok := skills.InstalledVersion(dir); !ok {
			return nil // the project has none to update, and needs no packs for that
		}
	}
	if fl := cmd.Flags().Lookup("project"); top.Name() == "lsp" && a.Config == "" && (fl == nil || fl.Value.String() != "true") {
		return nil // the router: the server it starts for each project prepares that project's packs
	}
	err := a.prepareProjectPacks(ctx)
	if err != nil && ctx.Err() == nil && slices.Contains(commandsFromReference, cmd.CommandPath()) {
		a.notPrepared = err
		return nil
	}
	if err != nil && ctx.Err() == nil && !strict {
		fmt.Fprintf(a.Stderr, "warning: the project's packs could not be prepared, so `%s` runs without their hooks: %s\n", cmd.CommandPath(), hookMessage(err))
		a.withoutPackHooks = true
		return nil
	}
	return err
}

// ensurePackCommand prepares the project's packs for a command line whose
// command is none of this axx's: it may be one a pack adds (`axx models
// build`), which an axx with the project's packs has. Help for axx itself
// (`axx`, `axx --help`) prepares them too, to list the commands they add.
// Any other command line, or a project whose packs this axx has, is left to
// cobra, which reports a command it does not know.
func (a *App) ensurePackCommand(ctx context.Context, root *cobra.Command, args []string) error {
	if packBuilt {
		return nil
	}
	if found, _, _ := root.Find(args); found != root {
		return nil
	}
	// Read --config, past the flags of the command a pack may add.
	root.InitDefaultHelpFlag()
	root.FParseErrWhitelist.UnknownFlags = true
	err := root.ParseFlags(args)
	root.FParseErrWhitelist.UnknownFlags = false
	if err != nil {
		return nil //nolint:nilerr // cobra reports the flags it cannot parse
	}
	if version, _ := root.Flags().GetBool("version"); version {
		return nil
	}
	err = a.prepareProjectPacks(ctx)
	if err != nil && ctx.Err() == nil && root.Flags().NArg() == 0 {
		return nil // help for axx itself: without the commands packs add
	}
	return err
}

// prepareProjectPacks builds (or reuses) an axx with the packs of the project
// a.Config finds and replaces this process with it, when this axx lacks any.
func (a *App) prepareProjectPacks(ctx context.Context) error {
	dir, err := config.ProjectDir(a.Config)
	if err != nil {
		return nil //nolint:nilerr // the command reports configuration errors itself
	}
	entries, missing := missingPacks(dir)
	if !missing {
		return nil
	}
	info := version.Get()
	source := axxSource(info)
	// A build of a commit fetches the packs at its own pseudo-version, which
	// the module proxy serves; a build of local source needs that source.
	if source == "" && info.Channel == "dev" && !version.FromModuleProxy(info.Version) {
		return axxerr.New(packbuild.CodeBuild, exitcode.Usage, "this development build of axx cannot prepare packs").
			WithHint("use a released axx, or set AXX_SOURCE_DIR to your axx checkout")
	}
	lock, err := packset.LoadLock(dir)
	if err != nil {
		return err
	}
	res, err := packbuild.Ensure(ctx, packbuild.Options{
		ProjectDir: dir, Entries: entries, Lock: lock, AxxVersion: info.Version, AxxSource: source, Log: a.report(),
	})
	if err != nil {
		return err
	}
	res.Lock.Modules = keptPins(dir, res.Lock.Modules, lock.Modules)
	if len(res.Lock.Modules) > 0 && !slices.Equal(res.Lock.Modules, lock.Modules) {
		res.Lock.Axx = info.Version
		if err := res.Lock.Save(dir); err != nil {
			return err
		}
	}
	a.tidyCache()
	return reexec(res.Binary)
}

// missingPacks returns the packs the project in dir lists that this machine
// uses (packset.File.Used), and whether this axx lacks any of them. A
// missing or broken axx-packs.yaml lacks nothing: the engine reports a
// broken one with its code.
func missingPacks(dir string) ([]packset.Entry, bool) {
	f, found, err := packset.Load(dir)
	if err != nil || !found {
		return nil, false
	}
	entries, _, _ := f.Used()
	compiled := engine.Compiled()
	for _, e := range packset.WithRequired(entries) {
		if _, ok := compiled[e.Key()]; !ok {
			return entries, true
		}
	}
	return entries, false
}

// keptPins are the modules a build pinned, and the pins of the lock it left
// alone where this machine leaves local packs out: a build in CI pins
// nothing of a pack it did not build, and unpins nothing of one either.
func keptPins(dir string, built, had []packset.LockedModule) []packset.LockedModule {
	if out, _ := packset.LocalLeftOut(); !out {
		return built
	}
	f, found, err := packset.Load(dir)
	if err != nil || !found {
		return built
	}
	if _, leftOut, _ := f.Used(); len(leftOut) == 0 {
		return built
	}
	out := slices.Clone(built)
	for _, m := range had {
		if !slices.ContainsFunc(out, func(b packset.LockedModule) bool { return b.Path == m.Path }) {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b packset.LockedModule) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// reexec replaces this process with the project's build bin.
func reexec(bin string) error {
	if testing.Testing() {
		// A test runs axx in its own process, whose packs are compiled in:
		// replacing it would end the package's tests there, the ones after it
		// never run, and the run passing.
		return fmt.Errorf("a test cannot hand over to %s, an axx with the project's packs, which would replace the test's process: register the packs this test's axx lacks with engine.Register", bin)
	}
	info := version.Get()
	launcher := info.Launcher // the installed axx, when a project's version was handed over to
	if launcher == "" {
		launcher = info.Version
	}
	env := withEnv(withEnv(os.Environ(), envPackBuild, "1"), version.EnvLauncher, launcher)
	if p := launcherPath(info); p != "" {
		env = withEnv(env, envLauncherPath, p)
	}
	return execBinary(bin, env)
}

// withEnv is env with key set to value, in place of any it has.
func withEnv(env []string, key, value string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return strings.HasPrefix(kv, key+"=") })
	return append(out, key+"="+value)
}

// execBinary replaces this process with bin, keeping the arguments. On Windows
// it runs bin as a child and exits with its code.
func execBinary(bin string, env []string) error {
	if runtime.GOOS != "windows" {
		return syscall.Exec(bin, append([]string{bin}, os.Args[1:]...), env)
	}
	cmd := exec.Command(bin, os.Args[1:]...) //nolint:noctx // the child owns the rest of the run
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.Env = os.Stdin, os.Stdout, os.Stderr, env
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		os.Exit(ee.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
