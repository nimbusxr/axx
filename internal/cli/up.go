package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/filelock"
	"github.com/nimbusxr/axx/internal/host"
	"github.com/nimbusxr/axx/internal/lifecycle"
)

// upState is written by the supervisor started by `axx up`.
type upState struct {
	PID      int       `json:"pid"`
	Services []string  `json:"services"`
	Started  time.Time `json:"started"`
	Profile  string    `json:"profile,omitempty"`
	// Coverage are the kept services axx up --coverage measures, each
	// one's runtime.
	Coverage map[string]string `json:"coverage,omitempty"`
	// locked says the supervisor holds the lock its running is told by
	// (lifecycle.UpLock): up.json's own, which no command prints.
	locked bool
	// restarts says the supervisor starts its services again when a run
	// asks it to (`axx run --fresh`): up.json's own too.
	restarts bool
}

// upRecord is upState as up.json has it.
type upRecord struct {
	upState
	Locked   bool `json:"locked,omitempty"`
	Restarts bool `json:"restarts,omitempty"`
}

// running reports whether the supervisor that wrote st runs.
func (st upState) running(cfg *config.Config) bool {
	return lifecycle.SupervisorRuns(cfg.Dir, st.PID, st.locked)
}

const (
	readyMarker = "AXX_SUPERVISOR_READY"
	errorMarker = "AXX_SUPERVISOR_ERROR "
)

// supervisorError reports a startup failure to the waiting `axx up` with its
// code, so the user sees the same error `axx run` would give.
func supervisorError(err error) error {
	b, _ := json.Marshal(failureOf(err))
	fmt.Println(errorMarker + string(b))
	return err
}

// failureOf is err as the supervisor tells it to another command.
func failureOf(err error) supervisorFailure {
	e := supervisorFailure{Message: err.Error(), Exit: int(exitcode.Environment)}
	var ae *axxerr.Error
	if errors.As(err, &ae) {
		e.Code, e.Message, e.Hint = ae.Code, ae.Error(), ae.Hint
		if ae.Exit != 0 {
			e.Exit = int(ae.Exit)
		}
	}
	return e
}

type supervisorFailure struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
	Exit    int    `json:"exit"`
}

func parseSupervisorError(line string) (*axxerr.Error, bool) {
	rest, ok := strings.CutPrefix(line, errorMarker)
	if !ok {
		return nil, false
	}
	var e supervisorFailure
	if err := json.Unmarshal([]byte(rest), &e); err != nil {
		return nil, false //nolint:nilerr // not a supervisor error line after all
	}
	return e.err(), true
}

// err is the error the supervisor told.
func (e supervisorFailure) err() *axxerr.Error {
	if e.Code == "" {
		e.Code = lifecycle.CodeExitedEarly
	}
	out := axxerr.New(e.Code, exitcode.Code(e.Exit), "%s", e.Message)
	if e.Hint != "" {
		out = out.WithHint("%s", e.Hint)
	}
	return out
}

func runDir(cfg *config.Config) string   { return filepath.Join(cfg.Dir, ".axx", "run") }
func upFile(cfg *config.Config) string   { return lifecycle.UpFile(cfg.Dir) }
func stopFile(cfg *config.Config) string { return filepath.Join(runDir(cfg), "up.stop") }

// restartFile is where a run asks the supervisor of `axx up` to start its
// services again (axx run --fresh), with an id of its own; restartedFile, the
// supervisor's answer, with that id. Files, as the supervisor may run outside
// the sandbox of the run, which refuses a signal (see stopFile).
func restartFile(cfg *config.Config) string   { return filepath.Join(runDir(cfg), "up.restart") }
func restartedFile(cfg *config.Config) string { return filepath.Join(runDir(cfg), "up.restarted") }

// restartAnswer is the supervisor's answer to a run that asked it to start
// its services again.
type restartAnswer struct {
	ID    string             `json:"id"`
	Error *supervisorFailure `json:"error,omitempty"`
}

// downCoverageFile is what the supervisor has to say of the coverage it
// wrote as it stopped the services (axx up --coverage), for axx down to
// print: the supervisor's own output goes to its log.
func downCoverageFile(cfg *config.Config) string {
	return filepath.Join(runDir(cfg), "down-coverage.txt")
}

func newUpCmd(app *App) *cobra.Command {
	var cf configFlags
	var debug string
	var coverage bool
	cmd := &cobra.Command{
		Use:   "up [services...]",
		Short: "Start the services from axx.yaml and keep them running, to inspect them",
		Long: `Start the services (all enabled ones, or the ones named) in the background and
wait until they are ready, to inspect them: ` + "`axx run`" + ` starts and stops what it needs
by itself, and reuses services kept running this way, with the data earlier runs left;
` + "`axx run --fresh`" + ` has them started again first, so that it finds none, and they stay up.
Stop them with ` + "`axx down`" + `. Service output goes to .axx/logs/services.log.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := app.loadConfig(&cf)
			if err != nil {
				return err
			}
			if len(cfg.Services) == 0 {
				return app.Emit(upState{Services: []string{}}, func(w io.Writer) error {
					_, err := fmt.Fprintln(w, "nothing to start: axx.yaml declares no services")
					return err
				})
			}
			if st, ok := liveUp(cfg); ok {
				return app.Emit(st, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "already up (pid %d): %s\n`axx run --fresh` starts them again before it runs; `axx down` stops them\n", st.PID, strings.Join(st.Services, ", "))
					return err
				})
			}
			st, err := app.startKept(cmd.Context(), cfg, supervisorArgs(app.Config, cf, debug, coverage, args))
			if err != nil {
				return err
			}
			return app.Emit(st, func(w io.Writer) error {
				_, err := fmt.Fprintf(w, "up: %s (stop with `axx down`)\n", strings.Join(st.Services, ", "))
				return err
			})
		},
	}
	cf.register(cmd)
	cmd.Flags().StringVar(&debug, "debug", "", "start services with their debug command (all, or a comma-separated list)")
	cmd.Flags().Lookup("debug").NoOptDefVal = "*"
	cmd.Flags().BoolVar(&coverage, "coverage", false, "measure the coverage of the services with a coverage section, for each axx run --coverage while they run (JVM, Node) or until axx down (Go, Python)")
	return cmd
}

// supervisorArgs are the arguments of the supervisor `axx up` starts: the
// same configuration, profile, properties, settings and debugging.
func supervisorArgs(config string, cf configFlags, debug string, coverage bool, apps []string) []string {
	out := []string{"__supervise"}
	if config != "" {
		out = append(out, "--config", config)
	}
	if cf.profile != "" {
		out = append(out, "--profile", cf.profile)
	}
	for _, d := range cf.defines {
		out = append(out, "-D", d)
	}
	for _, kv := range cf.settings {
		out = append(out, "--set", kv)
	}
	if debug != "" {
		out = append(out, "--debug", debug)
	}
	if coverage {
		out = append(out, "--coverage")
	}
	return append(out, apps...)
}

// startKept starts the supervisor of `axx up` with its arguments (sargs), in
// the background, where it outlives this command, and waits until it says
// its services are ready.
func (app *App) startKept(ctx context.Context, cfg *config.Config, sargs []string) (upState, error) {
	self, err := os.Executable()
	if err != nil {
		return upState{}, err
	}
	if err := os.MkdirAll(filepath.Join(cfg.Dir, ".axx", "logs"), 0o755); err != nil {
		return upState{}, err
	}
	logf, err := os.OpenFile(filepath.Join(cfg.Dir, ".axx", "logs", "supervisor.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return upState{}, err
	}
	defer logf.Close()
	sup := exec.Command(self, sargs...) //nolint:noctx // the supervisor must outlive this command
	sup.Dir = cfg.Dir
	sup.Stderr = logf
	detach(sup)
	out, err := sup.StdoutPipe()
	if err != nil {
		return upState{}, err
	}
	if err := sup.Start(); err != nil {
		return upState{}, err
	}
	fmt.Fprintf(app.Stderr, "axx: starting services in the background (logs: %s)\n", relPath(filepath.Join(cfg.Dir, ".axx", "logs")))
	ready := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(out)
		var last []string
		for sc.Scan() {
			line := sc.Text()
			if line == readyMarker {
				ready <- nil
				return
			}
			if e, ok := parseSupervisorError(line); ok {
				ready <- e
				return
			}
			if strings.HasPrefix(line, "axx: ") {
				// What it waits for: an axx host's other run, or its approval.
				fmt.Fprintln(app.Stderr, line)
				continue
			}
			last = append(last, line)
		}
		ready <- axxerr.New(lifecycle.CodeExitedEarly, exitcode.Environment, "axx up failed: %s", strings.TrimSpace(strings.Join(last, "\n"))).
			WithHint("see %s", relPath(logf.Name()))
	}()
	select {
	case err := <-ready:
		if err != nil {
			_ = sup.Wait()
			return upState{}, err
		}
	case <-ctx.Done():
		_ = sup.Process.Signal(os.Interrupt)
		return upState{}, ctx.Err()
	}
	_ = sup.Process.Release()
	st, _ := readUp(cfg)
	return st, nil
}

// stopKept stops the supervisor of `axx up` that keeps st's services: by the
// stop file it watches, and by a signal, which a sandbox may keep from it. It
// waits until the supervisor has let go of its lock, for 3 minutes at most.
func stopKept(ctx context.Context, cfg *config.Config, st upState) error {
	_ = os.WriteFile(stopFile(cfg), []byte("stop\n"), 0o644)
	signalTerm(st.PID)
	deadline := time.Now().Add(3 * time.Minute)
	for st.running(cfg) && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil
}

// tidyKept removes what a supervisor of `axx up` leaves once it has stopped,
// and writes to w what it wrote of the coverage as it stopped the services.
func tidyKept(cfg *config.Config, w io.Writer) {
	if said, err := os.ReadFile(downCoverageFile(cfg)); err == nil {
		_, _ = w.Write(said)
	}
	_ = os.Remove(downCoverageFile(cfg))
	_ = os.Remove(upFile(cfg))
	_ = os.Remove(stopFile(cfg))
	if held, _ := filelock.Held(lifecycle.UpLock(cfg.Dir)); !held {
		_ = os.Remove(lifecycle.UpLock(cfg.Dir))
	}
}

// restartKept asks the supervisor of `axx up` (st) to stop the services it
// keeps and start them again as it started them, and waits until it says
// they are ready, for `axx run --fresh`: the run finds none of the data
// earlier runs left, and the same supervisor keeps them after it.
func (app *App) restartKept(ctx context.Context, cfg *config.Config, st upState) error {
	if !st.restarts {
		return axxerr.New(lifecycle.CodeStateFile, exitcode.Environment, "the `axx up` that keeps the services (pid %d) cannot start them again: an earlier axx started it", st.PID).
			WithHint("`axx down`, then `axx up`, starts them afresh")
	}
	id := strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	_ = os.Remove(restartedFile(cfg))
	if err := os.WriteFile(restartFile(cfg), []byte(id+"\n"), 0o644); err != nil {
		return err
	}
	for {
		if b, err := os.ReadFile(restartedFile(cfg)); err == nil {
			var ans restartAnswer
			if json.Unmarshal(b, &ans) == nil && ans.ID == id {
				_ = os.Remove(restartedFile(cfg))
				if ans.Error != nil {
					return ans.Error.err()
				}
				return nil
			}
		}
		if !st.running(cfg) {
			return axxerr.New(lifecycle.CodeExitedEarly, exitcode.Environment, "the `axx up` that kept the services stopped before it started them again").
				WithHint("see %s", relPath(filepath.Join(cfg.Dir, ".axx", "logs", "supervisor.log")))
		}
		select {
		case <-ctx.Done():
			_ = os.Remove(restartFile(cfg))
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// restartAsked returns the id of the run that asked the supervisor to start
// its services again, once, when one did.
func restartAsked(cfg *config.Config) (string, bool) {
	b, err := os.ReadFile(restartFile(cfg))
	if err != nil {
		return "", false
	}
	_ = os.Remove(restartFile(cfg))
	return strings.TrimSpace(string(b)), true
}

// answerRestart tells the run that asked (id) how starting the services
// again went: written whole, so that it never reads half of it.
func answerRestart(cfg *config.Config, id string, err error) {
	ans := restartAnswer{ID: id}
	if err != nil {
		f := failureOf(err)
		ans.Error = &f
	}
	b, _ := json.Marshal(ans)
	tmp := restartedFile(cfg) + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, restartedFile(cfg))
	}
}

func newSuperviseCmd(app *App) *cobra.Command {
	var cf configFlags
	var debug string
	var coverage bool
	cmd := &cobra.Command{
		Use:    "__supervise [services...]",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := app.loadConfig(&cf)
			if err != nil {
				return supervisorError(err)
			}
			_ = os.Remove(stopFile(cfg))
			_ = os.Remove(restartFile(cfg))
			_ = os.Remove(restartedFile(cfg))
			// The lock that says this supervisor runs, until its process ends.
			holding, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = lifecycle.HoldUp(holding, cfg.Dir)
			cancel()
			if err != nil {
				return supervisorError(axxerr.New(lifecycle.CodeStateFile, exitcode.Environment, "another `axx up` keeps this project's services, or %s cannot be locked: %v", relPath(lifecycle.UpLock(cfg.Dir)), err).
					WithHint("`axx down` stops the services `axx up` keeps"))
			}
			logw, err := os.OpenFile(filepath.Join(cfg.Dir, ".axx", "logs", "services.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
			if err != nil {
				return supervisorError(err)
			}
			defer logw.Close()
			opts := lifecycle.Options{
				ConfigDir: cfg.Dir, Stdout: logw, Stderr: logw, Logger: app.logger(),
				StateFile: lifecycle.StateFile(cfg.Dir), Config: cfg,
			}
			switch debug {
			case "":
			case "*":
				opts.DebugAll = true
			default:
				opts.Debug = set(strings.Split(debug, ","))
			}
			names := args
			if len(names) == 0 {
				for _, a := range cfg.Services {
					if a.IsEnabled() {
						names = append(names, a.Name)
					}
				}
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			// Packs set up what the services need before they start (core.Preparer),
			// for every scenario of the configured features, and keep it until
			// `axx down`: later runs reuse it.
			e, err := engine.New(engine.Options{Config: cfg, Logger: app.logger()})
			if err != nil {
				return supervisorError(err)
			}
			defer func() { _ = e.Close(context.WithoutCancel(ctx)) }()
			if pickles, err := allScenarios(e); err != nil {
				fmt.Fprintf(os.Stderr, "axx: the features cannot be read, so no pack prepared them: %v\n", err)
			} else if err := e.Prepare(ctx, pickles); err != nil {
				return supervisorError(err)
			}
			// Their coverage, for the runs while they run (axx up --coverage).
			var measured map[string]string
			if coverage {
				var env map[string][]string
				if measured, env, err = upCoverage(ctx, e, names); err != nil {
					return supervisorError(err)
				}
				opts.Coverage, opts.CoverageDir, opts.CoverageEnv = map[string]bool{}, upCoverageDir(cfg), env
				for n := range measured {
					opts.Coverage[n] = true
				}
			}
			mgr, err := lifecycle.New(cfg.Services, opts)
			if err != nil {
				return supervisorError(err)
			}
			// An axx host serving the project starts them, and keeps them
			// for this supervisor until it stops.
			var svcs services
			var started []string
			var lease *host.Lease
			var toldFiles []string // what the host's services told, kept here
			defer func() {
				for _, f := range toldFiles {
					_ = os.Remove(f)
				}
			}()
			ann, err := host.Find(cfg.Dir)
			if err != nil {
				return supervisorError(err)
			}
			if ann != nil {
				req, err := app.hostRequest(cfg, cf, names)
				if err != nil {
					return supervisorError(err)
				}
				switch debug {
				case "":
				case "*":
					req.DebugAll = true
				default:
					req.Debug = strings.Split(debug, ",")
				}
				if coverage {
					rel, _ := filepath.Rel(cfg.Dir, upCoverageDir(cfg))
					req.Coverage, req.CoverageDir, req.CoverageKept = true, filepath.ToSlash(rel), true
				}
				ls, err := app.openHost(ctx, ann, req, logw, os.Stdout)
				if err == nil {
					lease, svcs, started = ls, ls, ls.Started()
					// What they told the host is here for later runs, as if
					// they had told it here; it goes with `axx down`.
					if toldFiles, err = keepTold(cfg, lease); err != nil {
						_ = svcs.Stop(context.Background())
						return supervisorError(err)
					}
				} else if msg, ok := notListening(err); ok {
					fmt.Printf("axx: warning: %s; starting the services here\n", msg)
				} else {
					return supervisorError(err)
				}
			}
			if svcs == nil {
				if err := mgr.Start(ctx, names); err != nil {
					return supervisorError(err)
				}
				svcs, started = mgr, mgr.Started()
			}
			st := upState{PID: os.Getpid(), Services: started, Started: time.Now(), Profile: cf.profile, Coverage: measured}
			b, _ := json.MarshalIndent(upRecord{upState: st, Locked: true, Restarts: true}, "", "  ")
			err = os.MkdirAll(runDir(cfg), 0o755)
			if err == nil {
				err = os.WriteFile(upFile(cfg), b, 0o644)
			}
			if err != nil {
				_ = svcs.Stop(context.Background())
				return supervisorError(err)
			}
			fmt.Println(readyMarker)
			_ = os.Stdout.Close() // detach from the parent's pipe

			// A run that asks (axx run --fresh) has the services started again,
			// as they were started: past is how the earlier ones ended, for
			// their coverage. Through a host, it starts them again in the same
			// run, which tells how they all ended.
			var past []lifecycle.Exit
			restart := func() error {
				if lease != nil {
					if err := lease.Restart(ctx); err != nil {
						return err
					}
					for _, f := range toldFiles {
						_ = os.Remove(f)
					}
					var err error
					toldFiles, err = keepTold(cfg, lease)
					return err
				}
				if err := mgr.Stop(context.WithoutCancel(ctx)); err != nil {
					return err
				}
				past = append(past, mgr.Exits()...)
				again, err := lifecycle.New(cfg.Services, opts)
				if err != nil {
					return err
				}
				mgr, svcs = again, again
				return mgr.Start(ctx, names)
			}

			// A host that ends, or that this loses, stops the services it
			// started: the supervisor then keeps none, and ends, so that no
			// command takes them for up. Before, it went on until `axx
			// down`, and every command until then found services that
			// were gone.
			var hostGone <-chan struct{}
			if lease != nil {
				hostGone = lease.Gone()
			}

			// Wait for `axx down` (stop file or signal) or for every service to exit.
			tick := time.NewTicker(500 * time.Millisecond)
			defer tick.Stop()
		wait:
			for {
				select {
				case <-ctx.Done():
					break wait
				case <-hostGone:
					fmt.Fprintln(logw, "axx: the axx host that started the services `axx up` keeps stopped them, or ended: `axx up` keeps them no longer")
					break wait
				case <-tick.C:
					if _, err := os.Stat(stopFile(cfg)); err == nil {
						break wait
					}
					if id, ok := restartAsked(cfg); ok {
						answerRestart(cfg, id, restart())
					}
				}
			}
			err = svcs.Stop(context.Background())
			if len(measured) > 0 {
				// What Go and Python wrote as they stopped: every run's,
				// which axx down prints.
				var said bytes.Buffer
				if cerr := concludeAtDown(context.WithoutCancel(ctx), &said, e, append(past, svcs.Exits()...)); cerr != nil {
					fmt.Fprintln(&said, "axx: the coverage of the services axx up kept:", cerr)
				}
				_ = os.WriteFile(downCoverageFile(cfg), said.Bytes(), 0o644)
			}
			_ = os.Remove(upFile(cfg))
			_ = os.Remove(stopFile(cfg))
			_ = os.Remove(restartFile(cfg))
			return err
		},
	}
	cf.register(cmd)
	cmd.Flags().StringVar(&debug, "debug", "", "")
	cmd.Flags().BoolVar(&coverage, "coverage", false, "")
	return cmd
}

func newDownCmd(app *App) *cobra.Command {
	var cf configFlags
	cmd := &cobra.Command{
		Use:   "down",
		Short: "Stop services started by `axx up` (and any left behind by an interrupted run)",
		Args:  wrapArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := app.loadConfig(&cf)
			if err != nil {
				return err
			}
			var stopped []string
			if st, ok := liveUp(cfg); ok {
				if err := stopKept(cmd.Context(), cfg, st); err != nil {
					return err
				}
				stopped = st.Services
			}
			tidyKept(cfg, app.Stderr)
			// Reap anything a killed run or supervisor left behind, and run
			// the cleanups that failed: unless an axx host serves the
			// project, which cleans up after its runs itself (the state
			// file is its, of services another run may have now).
			var reaped []string
			if ann, _ := host.Find(cfg.Dir); ann == nil {
				if reaped, err = lifecycle.Reap(lifecycle.StateFile(cfg.Dir), app.Stderr, app.Stderr); err != nil {
					return err
				}
			}
			if reaped == nil {
				reaped = []string{}
			}
			return app.Emit(map[string]any{"stopped": stopped, "cleanedUp": reaped}, func(w io.Writer) error {
				if len(stopped) == 0 && len(reaped) == 0 {
					_, err := fmt.Fprintln(w, "nothing was running")
					return err
				}
				if len(stopped) > 0 {
					if _, err := fmt.Fprintf(w, "stopped: %s\n", strings.Join(stopped, ", ")); err != nil {
						return err
					}
				}
				if len(reaped) > 0 {
					_, err := fmt.Fprintf(w, "cleaned up after an earlier run: %s\n", strings.Join(reaped, ", "))
					return err
				}
				return nil
			})
		},
	}
	cf.register(cmd)
	return cmd
}

// allScenarios returns every scenario of the configured feature paths.
func allScenarios(e *engine.Engine) ([]*feature.Pickle, error) {
	paths, _, err := e.FeaturePaths(nil)
	if err != nil {
		return nil, err
	}
	set, err := e.LoadFeatures(paths)
	if err != nil {
		return nil, err
	}
	return set.Apply(feature.Filter{})
}

func readUp(cfg *config.Config) (upState, error) {
	var r upRecord
	b, err := os.ReadFile(upFile(cfg))
	if err != nil {
		return r.upState, err
	}
	err = json.Unmarshal(b, &r)
	r.locked, r.restarts = r.Locked, r.Restarts
	return r.upState, err
}

// liveUp returns the `axx up` state when its supervisor is still running.
func liveUp(cfg *config.Config) (upState, bool) {
	st, err := readUp(cfg)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(upFile(cfg))
		}
		return st, false
	}
	if st.PID <= 0 || !st.running(cfg) {
		_ = os.Remove(upFile(cfg))
		return st, false
	}
	return st, true
}

// keepTold writes what the services a host started told it in the project's
// own files, as if they had told it here: runs read them there while `axx up`
// keeps the services. It returns the files written.
func keepTold(cfg *config.Config, lease *host.Lease) ([]string, error) {
	told, err := lease.Told()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, t := range told {
		if t.Service == "" {
			continue
		}
		file := lifecycle.PropertiesFile(lifecycle.PropertiesDir(cfg.Dir), t.Service)
		if err := lifecycle.WriteTold(file, t.Values); err != nil {
			return files, err
		}
		files = append(files, file)
	}
	return files, nil
}
