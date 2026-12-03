package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	messages "github.com/cucumber/messages/go/v35"
	"github.com/spf13/cobra"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/filelock"
	"github.com/nimbusxr/axx/internal/host"
	"github.com/nimbusxr/axx/internal/lifecycle"
	"github.com/nimbusxr/axx/internal/lint"
	"github.com/nimbusxr/axx/internal/report"
	"github.com/nimbusxr/axx/internal/runner"
	"github.com/nimbusxr/axx/internal/version"
)

type runFlags struct {
	cf       configFlags
	tags     string
	names    []string
	shard    string
	workers  int
	failFast bool
	dryRun   bool
	formats  []string
	noStart  bool
	attach   []string
	debug    string
	// debugSteps is the port for --debug-steps ("" when not debugging steps).
	debugSteps string
	order      string
	rerunFile  string
	// pauseAt are the steps (file:line) the run pauses before.
	pauseAt []string
	// watch shows what the scenarios do on screen, slowdown slows it down.
	watch    bool
	slowdown string
	// coverage measures the coverage of the services with a coverage
	// section.
	coverage bool
	// fresh starts the services `axx up` keeps again before the run.
	fresh bool
}

func newRunCmd(app *App) *cobra.Command {
	var f runFlags
	cmd := &cobra.Command{
		Use:   "run [paths[:line]...]",
		Short: "Start the services, run feature files, and report",
		Long: `Run Gherkin scenarios against your services.

axx starts the applications declared in axx.yaml (only those needed by the
selected scenarios when active.enabled is set), waits until they are ready,
runs scenarios in parallel, stops the services and runs their cleanups.

Select scenarios with paths (features/x.feature:14 selects the scenario on
line 14, or the scenario containing that step line), --tags and --name.
--shard 1/3 runs a third of what they select, for CI's runners to share a run:
every third scenario, in their files' and lines' order, from the first; 2/3
and 3/3 run the rest.

Exit codes: 0 passed, 1 failures, 2 usage/config, 3 undefined/ambiguous steps,
4 a service failed to start, 6 every scenario passed but the coverage is under
a minimum (--coverage), 130 interrupted.`,
		Example: `  axx run
  axx run features/register-parcels.feature:17
  axx run --tags "@smoke and not @wip" --format junit:build/axx/junit.xml
  axx run --shard 2/3         # one of three runners: a third of the scenarios
  axx run --attach api        # you run the api from your IDE; axx waits for it
  axx run --fresh             # services axx up keeps: started again first, up after
  axx run --debug=api         # start api with its debug command
  axx run --debug-steps features/register-parcels.feature:17   # stop at breakpoints in step code
  axx run features/shop-portal.feature --pause-at features/shop-portal.feature:24   # pause before that step, where packs can show it`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.run(cmd.Context(), &f, args)
		},
	}
	f.cf.register(cmd)
	fl := cmd.Flags()
	fl.StringVarP(&f.tags, "tags", "t", "", `tag expression, e.g. "@smoke and not @wip"`)
	fl.StringArrayVarP(&f.names, "name", "n", nil, "only scenarios whose name matches this regular expression (repeatable)")
	fl.StringVar(&f.shard, "shard", "", `run shard i of n ("i/n", from 1) of the selected scenarios: every nth, in their files' and lines' order`)
	fl.IntVarP(&f.workers, "workers", "w", 0, "parallel scenarios (default: run.workers, or number of CPUs)")
	fl.BoolVar(&f.failFast, "fail-fast", false, "stop scheduling scenarios after the first failure")
	fl.BoolVar(&f.dryRun, "dry-run", false, "match steps without executing them or starting services")
	fl.StringArrayVarP(&f.formats, "format", "f", nil, "reporter NAME or NAME:FILE (repeatable): "+strings.Join(report.Names(), ", "))
	fl.BoolVar(&f.noStart, "no-start", false, "do not start, stop or clean up any service")
	fl.StringSliceVar(&f.attach, "attach", nil, "services you run yourself; axx waits for their readiness instead of starting them")
	fl.StringVar(&f.debug, "debug", "", "start services with their debug command (all, or a comma-separated list)")
	fl.Lookup("debug").NoOptDefVal = "*"
	fl.StringVar(&f.debugSteps, "debug-steps", "", "run under Delve so a Go debugger can stop at breakpoints in step code (port, default "+defaultStepsPort+")")
	fl.Lookup("debug-steps").NoOptDefVal = defaultStepsPort
	fl.StringVar(&f.order, "order", "", `scenario order: "defined" or "random[:seed]"`)
	fl.BoolVar(&f.watch, "watch", false, "show what the scenarios do as they do it: browsers and devices in their windows, one scenario at a time unless --workers says otherwise (run.watch)")
	fl.StringVar(&f.slowdown, "slowdown", "", `pause after each action of a watched run, e.g. "500ms" (run.slowdown)`)
	fl.StringVar(&f.rerunFile, "rerun-file", "", "write failed scenario locations (file:line) to this file")
	fl.BoolVar(&f.coverage, "coverage", false, "measure the coverage of the services with a coverage section, with their runtimes' packs (run.coverage); a run of every scenario under a minimum exits 6")
	fl.BoolVar(&f.fresh, "fresh", false, "start the services `axx up` keeps again before the run, so it finds none of the data earlier runs left; they stay up after it. Without `axx up`, a run's services are its own anyway")
	fl.StringArrayVar(&f.pauseAt, "pause-at", nil, "pause before the step at this file:line, with no timeouts, for the packs that can show a person what the scenario does (repeatable)")
	return cmd
}

func (a *App) run(ctx context.Context, f *runFlags, args []string) error {
	if f.fresh && (f.noStart || f.dryRun) {
		other := "--no-start"
		if f.dryRun {
			other = "--dry-run"
		}
		return axxerr.New("AXX-E0001", exitcode.Usage, "invalid usage: --fresh starts the services `axx up` keeps again, which %s leaves alone", other).
			WithHint("leave one of them out")
	}
	if f.debugSteps != "" && os.Getenv(envDebuggee) == "" {
		return a.debugSteps(ctx, f)
	}
	if f.watch {
		f.cf.settings = append(f.cf.settings, "run.watch=true")
	}
	if f.slowdown != "" {
		f.cf.settings = append(f.cf.settings, "run.slowdown="+f.slowdown)
	}
	if f.coverage {
		f.cf.settings = append(f.cf.settings, "run.coverage=true")
	}
	e, err := a.loadEngine(&f.cf)
	if err != nil {
		return err
	}
	a.noteExperimental(e.Experimental())
	cfg := e.Config
	pauses, err := a.pauseAt(e, f.pauseAt)
	if err != nil {
		return err
	}
	paths, lines, err := e.FeaturePaths(args)
	if err != nil {
		return err
	}
	set, err := e.LoadFeatures(paths)
	if err != nil {
		return err
	}
	// run.tags narrows every run, the paths named included; a scenario picked
	// by its line (from the command line, or clicked in an editor) runs
	// whatever it leaves out.
	filter := feature.Filter{Tags: f.tags, DefaultTags: cfg.Run.Tags, Names: f.names, Lines: lines}
	pickles, err := set.Apply(filter)
	if err != nil {
		return err
	}
	// What the project's settings leave out of the paths someone named, which
	// the run says: they meant to run those paths.
	var leftOut []string
	if len(args) > 0 && strings.TrimSpace(f.tags) == "" && strings.TrimSpace(cfg.Run.Tags) != "" {
		untagged := filter
		untagged.DefaultTags = ""
		all, err := set.Apply(untagged)
		if err != nil {
			return err
		}
		leftOut = append(leftOut, leftOutNote(fmt.Sprintf("run.tags %q", cfg.Run.Tags), feature.LeftOut(all, pickles),
			"change run.tags, replace it for a run with --tags, or run one by its line"))
	}
	if len(cfg.Run.Uses) > 0 {
		// The scenarios that use the packs run.uses lists: a profile per
		// platform, with no tags.
		if err := knownPacks(e, "run.uses", cfg.Run.Uses); err != nil {
			return err
		}
		packs := packsOf(e, pickles)
		all := pickles
		pickles = feature.ByUses(pickles, cfg.Run.Uses, filter.Picked, func(p *feature.Pickle) []string { return packs[p] })
		if len(args) > 0 {
			leftOut = append(leftOut, leftOutNote("run.uses ["+strings.Join(cfg.Run.Uses, ", ")+"]", feature.LeftOut(all, pickles),
				"change run.uses, or run one by its line"))
		}
	}
	if err := knownUses(e, "run.exclusiveUses", cfg.Run.ExclusiveUses); err != nil {
		return err
	}
	// What the run measures of the system under test: the minimums need to
	// know what it selects, before a shard of it.
	cov, err := a.newRunCoverage(e, f, args, pickles)
	if err != nil {
		return err
	}
	// A shard of what the run selects, for one of the runners that share it.
	if pickles, err = feature.Shard(pickles, f.shard); err != nil {
		return err
	}
	e.RunIs(f.shard, partialRun(f, args))
	e.Suite.PauseAt(a.pausesOnSteps(pauses, pickles))
	if len(pickles) == 0 {
		a.printNotes(leftOut)
		fmt.Fprintln(a.Stderr, "axx: no scenarios matched the given paths and filters")
		return a.EmitResult(map[string]any{"scenarios": 0}, true, nil)
	}

	// An axx host serving the project starts the services for this run, and
	// does for its packs what they cannot in a sandbox (web-core: a browser).
	// With the services `axx up` keeps, the host only shows the run (keptAnn).
	var hostAnn, keptAnn *host.Announcement
	if !f.dryRun {
		ann, err := host.Find(cfg.Dir)
		if err != nil {
			return err
		}
		a.useHost(e, ann, f.cf)
		_, up := liveUp(cfg)
		switch {
		case !up && !f.noStart && len(cfg.Services) > 0:
			hostAnn = ann
		case up && !f.noStart:
			keptAnn = ann
		}
	}
	reporters, agentBuf, needsMsgs, closeReporters, err := a.reporters(cfg, f, cov != nil)
	if err != nil {
		return err
	}
	defer closeReporters()
	// An editor that started the host shows the run's scenarios as they run.
	hostReports := &host.Reporter{}
	if hostAnn != nil || keptAnn != nil {
		tc, err := report.New("teamcity", hostReports, report.Options{BaseDir: cfg.Dir})
		if err != nil {
			return err
		}
		reporters, needsMsgs = append(reporters, tc), true
	}

	// Packs set up what the services need before they start (core.Preparer);
	// what they open is released when the engine closes, after the services stop.
	defer func() { _ = e.Close(context.WithoutCancel(ctx)) }()
	if !f.dryRun {
		if err := e.Prepare(ctx, pickles); err != nil {
			return err
		}
	}

	// Applications.
	var lease *host.Lease
	var svcs services
	// The services stop once: when the run ends, or before a run with
	// coverage concludes, since what they measured is complete only then.
	stopServices := sync.OnceFunc(func() {
		if svcs == nil {
			return
		}
		if serr := svcs.Stop(context.WithoutCancel(ctx)); serr != nil {
			fmt.Fprintln(a.Stderr, "axx: while stopping services:", serr)
		}
	})
	if !f.dryRun && len(cfg.Services) > 0 {
		svcs, lease, err = a.startApps(ctx, e, f, pickles, hostAnn, keptAnn, cov)
		if svcs != nil {
			defer stopServices()
		}
		if err != nil {
			return err
		}
		hostReports.Use(lease)
	}

	if !f.dryRun {
		if err := a.useTold(e, svcs); err != nil {
			return err
		}
		if err := e.Init(ctx); err != nil {
			return err
		}
	}

	workers := f.workers
	if workers == 0 && cfg.Run.Watch && cfg.Run.Workers == 0 {
		workers = 1 // a person follows one scenario at a time
	}
	if workers == 0 {
		workers = int(cfg.Run.Workers)
	}
	order := f.order
	if order == "" {
		order = cfg.Run.Order
	}
	stepTimeout, scenarioTimeout, hookTimeout := cfg.Run.Timeouts.Step.D(), cfg.Run.Timeouts.Scenario.D(), cfg.Run.Timeouts.Hook.D()
	if os.Getenv(envDebuggee) != "" || e.Suite.Pausing() {
		// Stopped at a breakpoint, or paused, a step can take as long as it takes.
		stepTimeout, scenarioTimeout, hookTimeout = noTimeout, 0, noTimeout
	}
	r, err := runner.New(runner.Options{
		Registry:           e.Registry,
		Hooks:              e.Hooks,
		Suite:              e.Suite,
		Workers:            workers,
		Exclusive:          cfg.Run.Exclusive,
		ExclusiveScenarios: exclusiveByUses(e, pickles, cfg.Run.ExclusiveUses),
		FailFast:           f.failFast,
		DryRun:             f.dryRun,
		Order:              order,
		StepTimeout:        stepTimeout,
		ScenarioTimeout:    scenarioTimeout,
		HookTimeout:        hookTimeout,
		AfterRun:           e.AfterRun,
		Reporters:          reporters,
		Messages:           needsMsgs,
		Meta:               &messages.Meta{Implementation: &messages.Product{Name: "axx", Version: version.Get().Version}},
		Docs:               set.Docs,
	})
	if err != nil {
		return axxerr.Wrap(err, "AXX-E0004", exitcode.Usage, "cannot start the run")
	}
	res := r.Run(ctx, pickles)
	if lease != nil {
		lease.Result(hostResult(res))
	}
	// What the packs say of the run as a whole (core.Run.Say).
	for _, line := range e.Said() {
		fmt.Fprintln(a.Stderr, line)
	}
	if cov != nil {
		stopServices()
		var exits []lifecycle.Exit
		if svcs != nil {
			exits = svcs.Exits()
		}
		if cov.kept != nil {
			taken, err := cov.kept.take(ctx, cov.dir)
			if err != nil {
				return err
			}
			exits = append(exits, taken...)
		}
		c, cerr := cov.conclude(ctx, e, exits, res.Interrupted)
		res.Coverage = c
		printCoverage(a.Stderr, c)
		if rerr := report.Conclude(reporters, res); rerr != nil {
			fmt.Fprintln(a.Stderr, "axx: cannot write the run's report:", rerr)
		}
		if cerr != nil {
			return cerr
		}
	}

	if f.rerunFile != "" {
		if err := writeRerun(f.rerunFile, res); err != nil {
			fmt.Fprintln(a.Stderr, "axx: cannot write rerun file:", err)
		}
	}
	code := runExitCode(res)
	if code == exitcode.Undefined {
		a.hintNoPacks(e)
	}
	// What validate and lint would add, so that a run is the one check a
	// change needs: the findings of the project's test-data rules and of the
	// feature checks over the scenarios that ran.
	for _, w := range runWarnings(e, pickles) {
		fmt.Fprintln(a.Stderr, "warning: "+w)
	}
	a.printNotes(leftOut)
	if code == exitcode.OK {
		// A passing suite is where an agent stops: what it could read
		// better is said here too, not only by validate and lint.
		for _, h := range lint.ScenarioHints(e.Registry, pickles, lint.Options{WorkDir: cfg.Dir}) {
			fmt.Fprintln(a.Stderr, "hint: "+h)
		}
	}
	if a.JSON && agentBuf != nil {
		closeReporters()
		if err := a.EmitResult(json.RawMessage(bytes.TrimSpace(agentBuf.Bytes())), code == exitcode.OK, nil); err != nil {
			return err
		}
	}
	if code != exitcode.OK {
		return silentExit{code: code}
	}
	return nil
}

func runExitCode(res *runner.RunResult) exitcode.Code {
	if res.Interrupted {
		return exitcode.Interrupted
	}
	switch res.Worst() {
	case runner.Failed, runner.Pending:
		return exitcode.Failed
	case runner.Undefined, runner.Ambiguous:
		return exitcode.Undefined
	}
	// Every scenario passed: the system under test's coverage is all that
	// can fail the run.
	if res.Coverage != nil && res.Coverage.Check == core.CoverageUnder {
		return exitcode.Coverage
	}
	return exitcode.OK
}

// services is what a run stops when it ends: the services it started, or
// those an axx host started for it.
type services interface {
	Stop(ctx context.Context) error
	// Told are the properties the services told axx (lifecycle.PropertiesEnv).
	Told() ([]lifecycle.ToldValues, error)
	// Exits are how the services ended, once stopped: for the coverage of
	// those the run measured.
	Exits() []lifecycle.Exit
}

// useTold gives the steps the properties the services told axx, and the
// hooks before the run, as ${sys:name}: an error when two told one.
func (a *App) useTold(e *engine.Engine, svcs services) error {
	var told []lifecycle.ToldValues
	if svcs != nil {
		own, err := svcs.Told()
		if err != nil {
			return err
		}
		told = append(told, own...)
	}
	hooks, err := lifecycle.ReadTold(a.hookTold)
	if err != nil {
		return err
	}
	told = append(told, hooks...)
	values, err := lifecycle.MergeTold(told)
	if err != nil {
		return err
	}
	for _, line := range lifecycle.Unused(e.Config, told) {
		fmt.Fprintf(a.Stderr, "axx: %s\n", line)
	}
	e.SetProperties(values)
	return nil
}

// hostResult counts a run's scenarios for the axx host.
func hostResult(res *runner.RunResult) host.Result {
	var r host.Result
	for _, sc := range res.Scenarios {
		switch sc.Status {
		case runner.Passed:
			r.Passed++
		case runner.Failed:
			r.Failed++
		default:
			r.Other++
		}
	}
	return r
}

// startApps starts the services the scenarios need: through the axx host
// serving the project, when there is one (ann; then the lease too), or
// here.
func (a *App) startApps(ctx context.Context, e *engine.Engine, f *runFlags, pickles []*feature.Pickle, ann, keptAnn *host.Announcement, cov *runCoverage) (services, *host.Lease, error) {
	cfg := e.Config
	var names []string
	if !f.noStart {
		tags := make([][]string, len(pickles))
		for i, p := range pickles {
			tags[i] = p.TagNames
		}
		var err error
		var used []string
		for _, packs := range packsOf(e, pickles) {
			for _, p := range packs {
				if !slices.Contains(used, p) {
					used = append(used, p)
				}
			}
		}
		names, err = lifecycle.SelectActive(cfg.Services, cfg.Active, tags, used)
		if err != nil {
			return nil, nil, err
		}
	}
	logDir := filepath.Join(cfg.Dir, ".axx", "logs")
	_ = os.MkdirAll(logDir, 0o755)
	logFile, err := os.Create(filepath.Join(logDir, "services.log"))
	if err != nil {
		return nil, nil, err
	}
	var out io.Writer = logFile
	if a.Verbose > 0 || f.debug != "" {
		out = io.MultiWriter(logFile, a.Stderr)
	}
	if ann != nil {
		req, err := a.hostRequest(cfg, f.cf, names)
		if err != nil {
			return nil, nil, err
		}
		req.Attach = f.attach
		if cov != nil {
			// The host measures them into the run's folder, in the project.
			rel, err := filepath.Rel(cfg.Dir, cov.dir)
			if err != nil {
				return nil, nil, err
			}
			req.Coverage, req.CoverageDir = true, filepath.ToSlash(rel)
		}
		switch f.debug {
		case "":
		case "*":
			req.DebugAll = true
		default:
			req.Debug = strings.Split(f.debug, ",")
		}
		lease, err := a.openHost(ctx, ann, req, out, a.Stderr)
		if err == nil {
			fmt.Fprintf(a.Stderr, "axx: the axx host started %s (logs: %s)\n", strings.Join(lease.Started(), ", "), relPath(logFile.Name()))
			return logged{lease, logFile, nil}, lease, nil
		}
		msg, ok := notListening(err)
		if !ok {
			_ = logFile.Close()
			return nil, nil, err
		}
		fmt.Fprintf(a.Stderr, "warning: %s; starting the services here\n", msg)
	}
	// The run an axx host shows beside the `axx up` it keeps the services for
	// (keptAnn): from before the run waits for its turn with them, which the
	// host shows too.
	var kept *host.Lease
	if keptAnn != nil {
		req, err := a.hostRequest(cfg, f.cf, nil)
		if err != nil {
			_ = logFile.Close()
			return nil, nil, err
		}
		req.Kept = true
		if kept, err = host.Open(ctx, keptAnn, req, out, a.Stderr); err != nil {
			msg, ok := notListening(err)
			if !ok {
				_ = logFile.Close()
				return nil, nil, err
			}
			fmt.Fprintf(a.Stderr, "warning: %s; the run goes on, and the host does not show it\n", msg)
			kept = nil
		}
	}
	// Here the run has the services to itself by the project's lock, as it has
	// them from the host by its turn there: the ones `axx up` keeps too, which
	// stay with their supervisor between the runs.
	endTurn, err := takeTurn(ctx, cfg, a.Stderr, func() {
		if kept != nil {
			kept.Wait()
		}
	})
	if err != nil {
		if kept != nil {
			_ = kept.Stop(context.WithoutCancel(ctx))
		}
		_ = logFile.Close()
		return nil, nil, err
	}
	if kept != nil {
		kept.Turn()
	}
	fail := func(err error) error {
		endTurn()
		_ = logFile.Close()
		return err
	}
	failKept := func(err error) error {
		if kept != nil {
			_ = kept.Stop(context.WithoutCancel(ctx))
		}
		return fail(err)
	}
	attach := set(f.attach)
	if st, ok := liveUp(cfg); ok {
		if f.fresh {
			// Started again by the supervisor that keeps them, in the run's
			// turn: no other run has them now, and it keeps them after.
			fmt.Fprintf(a.Stderr, "axx: starting the services `axx up` keeps again: %s\n", strings.Join(st.Services, ", "))
			if err := a.restartKept(ctx, cfg, st); err != nil {
				return nil, nil, failKept(err)
			}
		}
		// Services kept running by `axx up` are reused: axx only waits for them.
		for _, n := range st.Services {
			attach[n] = true
		}
		if cov != nil {
			if cov.kept, err = cov.keepCoverage(ctx, e, st); err != nil {
				return nil, nil, failKept(err)
			}
		}
		if f.fresh {
			fmt.Fprintf(a.Stderr, "axx: running with services `axx up` started again, which stay up: %s\n", strings.Join(st.Services, ", "))
		} else {
			fmt.Fprintf(a.Stderr, "axx: reusing services started by `axx up`: %s\n", strings.Join(st.Services, ", "))
			// Their data is an earlier run's: a scenario that creates what it
			// created then finds it there.
			fmt.Fprintln(a.Stderr, "warning: services started by `axx up` keep the data of earlier runs; `axx run --fresh` starts them again first")
		}
	}
	opts := lifecycle.Options{
		ConfigDir: cfg.Dir,
		Stdout:    out,
		Stderr:    out,
		Logger:    a.logger(),
		NoStart:   f.noStart,
		Attach:    attach,
		StateFile: lifecycle.StateFile(cfg.Dir),
		Config:    cfg,
	}
	switch f.debug {
	case "":
	case "*":
		opts.DebugAll = true
	default:
		opts.Debug = set(strings.Split(f.debug, ","))
	}
	if cov != nil {
		var started []string // those the run starts: kept ones are axx up's
		for _, n := range names {
			if !attach[n] {
				started = append(started, n)
			}
		}
		if opts.Coverage, opts.CoverageEnv, err = cov.launch(ctx, e, started); err != nil {
			return nil, nil, failKept(err)
		}
		opts.CoverageDir = cov.dir
	}
	mgr, err := lifecycle.New(cfg.Services, opts)
	if err != nil {
		return nil, nil, failKept(err)
	}
	if len(names) > len(attach) {
		fmt.Fprintf(a.Stderr, "axx: starting %s (logs: %s)\n", strings.Join(names, ", "), relPath(logFile.Name()))
	}
	svcs := logged{keptRun{mgr, kept}, logFile, endTurn}
	if err := mgr.Start(ctx, names); err != nil {
		return svcs, kept, err
	}
	return svcs, kept, nil
}

// keptRun is a run's services when `axx up` keeps them in a project an axx
// host serves: the host shows the run (lease, if it answered), which ends
// with them.
type keptRun struct {
	services
	lease *host.Lease
}

func (k keptRun) Stop(ctx context.Context) error {
	err := k.services.Stop(ctx)
	if k.lease != nil {
		if lerr := k.lease.Stop(ctx); err == nil {
			err = lerr
		}
	}
	return err
}

// turnLock is the lock a run holds while it has the project's services, when
// no axx host gives it its turn.
func turnLock(cfg *config.Config) string { return filepath.Join(runDir(cfg), "turn.lock") }

// takeTurn waits until no other run of the project has its services, and
// returns what ends this run's turn with them. Runs take turns always: two
// at once would share the services' data, and start or stop them under each
// other. They have them in the order they asked (filelock.LockInOrder). The
// lock goes with the run's process, so a run that was killed keeps no turn,
// and is passed over while it waits. waiting is called once, when the run
// waits.
func takeTurn(ctx context.Context, cfg *config.Config, status io.Writer, waiting func()) (func(), error) {
	end, err := filelock.LockInOrder(ctx, turnLock(cfg), func() {
		fmt.Fprintln(status, "axx: waiting for another run of this project to finish with the services")
		if waiting != nil {
			waiting()
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, axxerr.Wrap(err, lifecycle.CodeInterrupted, exitcode.Interrupted, "the run stopped waiting for its turn with the services")
		}
		return nil, axxerr.Wrap(err, lifecycle.CodeStateFile, exitcode.Environment, "the run cannot take its turn with the services: %s cannot be locked", relPath(turnLock(cfg)))
	}
	return end, nil
}

// logged is services whose output goes to log, which is closed once they
// are stopped; then the run's turn with them ends (endTurn, when it took
// one here).
type logged struct {
	services
	log     *os.File
	endTurn func()
}

func (l logged) Stop(ctx context.Context) error {
	err := l.services.Stop(ctx)
	_ = l.log.Close()
	if l.endTurn != nil {
		l.endTurn()
	}
	return err
}

func (a *App) reporters(cfg *config.Config, f *runFlags, concluding bool) ([]runner.Reporter, *bytes.Buffer, bool, func(), error) {
	specs := cfg.Run.Reporters
	if len(f.formats) > 0 {
		specs = nil
		for _, s := range f.formats {
			name, path, _ := strings.Cut(s, ":")
			specs = append(specs, config.Reporter{Name: name, Path: path})
		}
	}
	hasStdout := false
	for _, s := range specs {
		if s.Path == "" {
			hasStdout = true
		}
	}
	if !hasStdout && !a.JSON {
		name := "pretty"
		if a.Compact {
			name = "compact"
		}
		specs = append([]config.Reporter{{Name: name}}, specs...)
	}
	opts := report.Options{
		Color:        a.color(),
		Version:      version.Get().Version,
		BaseDir:      cfg.Dir,
		RerunCommand: func(r *runner.ScenarioResult) string { return "axx run " + scenarioLocation(cfg, r) },
		Concluding:   concluding,
	}
	var reps []runner.Reporter
	var files []*os.File
	closeAll := func() {
		for _, f := range files {
			_ = f.Close()
		}
		files = nil
	}
	var agentBuf *bytes.Buffer
	needsMsgs := false
	for _, s := range specs {
		var w io.Writer
		switch {
		case s.Path != "":
			p := s.Path
			if !filepath.IsAbs(p) {
				p = filepath.Join(cfg.Dir, p)
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				closeAll()
				return nil, nil, false, nil, err
			}
			file, err := os.Create(p)
			if err != nil {
				closeAll()
				return nil, nil, false, nil, err
			}
			files = append(files, file)
			w = file
		case a.JSON:
			continue // stdout carries the JSON envelope
		default:
			w = a.Stdout
		}
		rep, err := report.New(s.Name, w, opts)
		if err != nil {
			closeAll()
			return nil, nil, false, nil, err
		}
		needsMsgs = needsMsgs || report.NeedsMessages(s.Name)
		reps = append(reps, rep)
	}
	if a.JSON {
		agentBuf = &bytes.Buffer{}
		rep, err := report.New("agent", agentBuf, opts)
		if err != nil {
			closeAll()
			return nil, nil, false, nil, err
		}
		reps = append(reps, rep)
	}
	return reps, agentBuf, needsMsgs, closeAll, nil
}

// scenarioLocation renders "path:line" relative to the working directory.
func scenarioLocation(cfg *config.Config, r *runner.ScenarioResult) string {
	// A file outside the configuration's directory has an absolute URI.
	p := filepath.FromSlash(r.Pickle.Doc.URI)
	if !filepath.IsAbs(p) {
		p = filepath.Join(cfg.Dir, p)
	}
	return fmt.Sprintf("%s:%d", relPath(p), r.Pickle.Line)
}

func writeRerun(path string, res *runner.RunResult) error {
	var b strings.Builder
	for _, s := range res.Scenarios {
		if s.Status > runner.Skipped {
			fmt.Fprintf(&b, "%s:%d\n", s.Pickle.Doc.URI, s.Pickle.Line)
		}
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// pauseAt reads where the run is to pause, from --pause-at file:line
// values: the lines of each file, by URI.
func (a *App) pauseAt(e *engine.Engine, specs []string) (map[string][]int, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	for _, spec := range specs {
		_, line, ok := strings.Cut(spec[max(0, strings.LastIndexByte(spec, ':')):], ":")
		if n, err := strconv.Atoi(line); !ok || err != nil || n < 1 {
			return nil, axxerr.New("AXX-E0001", exitcode.Usage, "invalid usage: --pause-at takes the file:line of a step, got %q", spec).
				WithHint("use --pause-at features/<file>.feature:<line>, the line of the step to pause before")
		}
	}
	_, lines, err := e.FeaturePaths(specs)
	if err != nil {
		return nil, err
	}
	return lines, nil
}

// pausesOnSteps are the pauses on a step of the run, the ones the run
// pauses at. It tells of the others: a line of a scenario that is not a
// step, or a file the run leaves out.
func (a *App) pausesOnSteps(pauses map[string][]int, pickles []*feature.Pickle) map[string][]int {
	if len(pauses) == 0 {
		return nil
	}
	steps := map[string]map[int]bool{}
	for _, p := range pickles {
		if steps[p.Doc.URI] == nil {
			steps[p.Doc.URI] = map[int]bool{}
		}
		for _, ps := range p.Steps {
			steps[p.Doc.URI][p.StepSource(ps).Line] = true
		}
	}
	out := map[string][]int{}
	for _, uri := range slices.Sorted(maps.Keys(pauses)) {
		for _, line := range slices.Compact(slices.Sorted(slices.Values(pauses[uri]))) {
			if !steps[uri][line] {
				fmt.Fprintf(a.Stderr, "axx: not pausing at %s:%d: no step of this run is on that line\n", uri, line)
				continue
			}
			out[uri] = append(out[uri], line)
		}
	}
	return out
}

// packsOf is the packs whose steps each scenario uses, Backgrounds included.
func packsOf(e *engine.Engine, pickles []*feature.Pickle) map[*feature.Pickle][]string {
	out := make(map[*feature.Pickle][]string, len(pickles))
	for i, sc := range e.Plan(pickles).Scenarios {
		for _, st := range sc.Steps {
			if st.Pack != "" && !slices.Contains(out[pickles[i]], st.Pack) {
				out[pickles[i]] = append(out[pickles[i]], st.Pack)
			}
		}
	}
	return out
}

// usesStep says whether a step is what an entry of run.exclusiveUses names: the
// pack it comes from, its ID, or the start of its ID.
func usesStep(want, pack, id string) bool {
	return want == pack || want == id || strings.HasPrefix(id, want+".")
}

// exclusiveByUses is the scenarios with a step run.exclusiveUses names, which
// run alone.
func exclusiveByUses(e *engine.Engine, pickles []*feature.Pickle, uses []string) map[*feature.Pickle]bool {
	if len(uses) == 0 {
		return nil
	}
	out := map[*feature.Pickle]bool{}
	for i, sc := range e.Plan(pickles).Scenarios {
		for _, st := range sc.Steps {
			if slices.ContainsFunc(uses, func(want string) bool { return usesStep(want, st.Pack, st.Definition) }) {
				out[pickles[i]] = true
			}
		}
	}
	return out
}

// knownUses reports an entry of a list of packs and steps that names neither.
func knownUses(e *engine.Engine, key string, uses []string) error {
	for _, want := range uses {
		known := slices.ContainsFunc(e.Packs, func(p engine.NamedPack) bool {
			m := p.Pack.Manifest()
			return p.Name == want || slices.ContainsFunc(m.Steps, func(s core.StepDef) bool { return usesStep(want, p.Name, s.ID) })
		})
		if !known {
			return axxerr.New(feature.CodeUses, exitcode.Usage, "%s lists %s, which is no pack of this project and no step of its packs", key, want).
				WithHint("list a pack of axx-packs.yaml or a step's ID (`axx steps` shows them), like faults or sql.trigger")
		}
	}
	return nil
}

// knownPacks reports a pack the project does not load in a list of packs.
func knownPacks(e *engine.Engine, key string, packs []string) error {
	for _, want := range packs {
		if !slices.ContainsFunc(e.Packs, func(p engine.NamedPack) bool { return p.Name == want }) {
			var names []string
			for _, p := range e.Packs {
				names = append(names, p.Name)
			}
			return axxerr.New(feature.CodeUses, exitcode.Usage, "%s lists %s, which is not one of this project's packs", key, want).
				WithHint("list packs of axx-packs.yaml (%s), or add it with `axx pack add %s`", strings.Join(names, ", "), want)
		}
	}
	return nil
}

// runWarnings are the findings `axx lint` would report for a run: the
// project's test-data rules (a reused seed id) and the builtin feature
// checks over the run's scenarios (an ordinal no request has), one line
// each, with the file and line.
func runWarnings(e *engine.Engine, pickles []*feature.Pickle) []string {
	var results []lint.RuleResult
	if set, err := lint.Load(e.Config); err == nil {
		results = set.Run(lint.Options{WorkDir: e.Config.Dir}).Rules
	}
	results = append(results, lint.FeatureChecks(e.Registry, pickles, e.Config.Dir)...)
	var out []string
	for _, rr := range results {
		for _, f := range rr.Findings {
			var at []string
			for _, l := range f.Locations {
				if l.File != "" {
					at = append(at, fmt.Sprintf("%s:%d", l.File, l.Line))
				}
			}
			line := f.Message + " [" + f.Code + "]"
			if len(at) > 0 {
				line = strings.Join(at, ", ") + ": " + line
			}
			out = append(out, line)
		}
	}
	return out
}

// leftOutNote says which scenarios of the paths named on the command line a
// setting (run.tags, run.uses) left out, and how to run them: the person named
// those paths to run them. Nothing left out says nothing ("").
func leftOutNote(setting string, left []*feature.Pickle, runThem string) string {
	if len(left) == 0 {
		return ""
	}
	const shown = 5
	n := "scenarios"
	if len(left) == 1 {
		n = "scenario"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s left out %d %s of the paths you named:", setting, len(left), n)
	for i, p := range left {
		if i == shown {
			fmt.Fprintf(&b, "\n      and %d more", len(left)-shown)
			break
		}
		fmt.Fprintf(&b, "\n      %s:%d  %s", p.Doc.URI, p.Line, p.Name)
	}
	fmt.Fprintf(&b, "\n      to run them: %s", runThem)
	return b.String()
}

// printNotes writes the run's notes to stderr.
func (a *App) printNotes(notes []string) {
	for _, n := range notes {
		if n != "" {
			fmt.Fprintln(a.Stderr, "note: "+n)
		}
	}
}
