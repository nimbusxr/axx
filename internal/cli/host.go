package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/host"
	"github.com/nimbusxr/axx/internal/progress"
	"github.com/nimbusxr/axx/internal/version"
)

func newHostCmd(app *App) *cobra.Command {
	var cf configFlags
	var ide, noDialog, auto, allowAll bool
	var addr string
	cmd := &cobra.Command{
		Use:   "host",
		Short: "Start the services and the browsers for runs that cannot start them, like an agent's in a sandbox",
		Long: `Serve the project's runs that cannot start its services themselves: an agent's,
in a sandbox that keeps it from Docker. Start it in the project, on your own
machine, and leave it running. It listens on a loopback port and writes
.axx/host.json, which axx finds there in the sandbox: each ` + "`axx run`" + `, ` + "`axx up`" + `
and MCP session asks the host for its services. The host cleans up, starts them as
axx.yaml says, and stops them and runs their cleanup when the run ends, or when its
connection does. The scenarios run where axx runs: the sandbox's rules apply to them.
Runs take turns with the services.

Only a definition you approved starts: axx.yaml's services, what each compose
project they run resolves to, and the files their commands run. Starting the host
approves it as it is, unless it changed since you last approved one: then it asks
you as it starts. When the definition changes, the host asks you here, with the
difference and what in it reaches past a container (privileged containers, this
machine's files, the Docker socket, its network). A run waits a minute for your y
or n; the question stays open after, and the next run has your answer. A change you
refuse is refused again until the host restarts. Approvals are kept in your
configuration directory, outside the project.

Each question is asked in the system's dialog too (macOS's, a message box on
Windows, zenity's or kdialog's on Linux), so the terminal need not be in view:
answer in either, and the other goes. --no-dialog asks here only.

With --auto, the host judges a change by what it can do, and approves by itself
one that cannot reach this machine past what you approved: what runs in containers
(unless it brings a warning the approved definition did not have), and a built
file a service runs (a jar, an app) built again at the same path. It still asks
about a command that runs on this machine, a service's environment, folder or shell
where it runs outside a container, a file a service runs that it did not, a script
whose text changed, an app, and a restart. It tells you each change it approved,
and why; a question it asks says why it did not approve.

With --dangerously-allow-all, the host asks nothing: it starts every changed
definition, every app and every restart, and tells you each one. An agent that
edits axx.yaml, a compose file or a file a service runs can then run anything on
this machine, as you, outside its sandbox: use it only where that is so already,
such as a machine of its own. Nothing it starts is kept as approved, so once you
start the host without it, it asks about what changed since you last approved.

The host also starts the browsers of web scenarios for those runs, where a
sandbox keeps a browser from starting: Playwright's own, or the Chrome or Edge
installed here, with the host's options. A run drives its browser and gets nothing
else of this machine: the browser's network goes through the run, so the sandbox's
rules apply to it, it opens no file of this machine, and the host passes it only the
commands of the web steps. A project needs no services for that.

The host starts the devices and the apps of mobile and desktop scenarios for those
runs too, where a sandbox keeps a simulator, an emulator or a desktop app from
starting: the simulators and emulators of phone scenarios, and the Mac, Windows
and Linux apps of desktop scenarios, with the packs' own code. A run asks for what
a step does with a device or an app, by name, and names no program; the files it
hands over are the project's. An app is the agent's code, and it starts outside
the agent's sandbox, on this machine and as you: the host asks you about each app
first, with everything of its registration, and starts it once you said y. The
approval is for what it shows you, not for one build of the app.

The host stays on the version of axx the project runs on: the one axx.yaml names,
else the installed axx. When that changes (axx upgrade, or an edit of the axx: line),
the host restarts on it by itself once no run is connected, in the same terminal. A
restart builds the project's packs again and runs the commands axx.yaml has around
` + "`axx host`" + `, on this machine and as you: when any of that changed since you
started the host, or the version is an older one, it asks you first. On Windows it
tells you, and you restart it.

With --ide, an editor that started the host asks instead: the host writes its
events as lines of JSON and reads the editor's answers on its standard input.`,
		Args: wrapArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := app.loadConfig(&cf)
			if err != nil {
				return err
			}
			packs, serves := hostPacks()
			if len(cfg.Services) == 0 && len(packs) == 0 {
				return axxerr.New("AXX-E0001", exitcode.Usage, "axx.yaml declares no services, and the project has no pack that an axx host does something for (web-core: browsers; the mobile and desktop packs: devices and apps): an axx host has nothing to do").
					WithHint("declare the services runs start under services: in %s", relPath(filepath.Join(cfg.Dir, "axx.yaml")))
			}
			props, err := cf.properties()
			if err != nil {
				return err
			}
			// The host stops and cleans up when its terminal closes (SIGHUP),
			// as on Ctrl-C. When what reads its output is gone (an editor
			// that quit), a write fails instead of killing it (SIGPIPE): it
			// stops when its input ends, and cleans up.
			ctx, stopOnHangup := signal.NotifyContext(cmd.Context(), syscall.SIGHUP)
			defer stopOnHangup()
			signal.Ignore(syscall.SIGPIPE)
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			var events func(host.Event)
			var approver host.Approver
			var terminal *host.Terminal
			if ide {
				var mu sync.Mutex
				enc := json.NewEncoder(app.Stdout)
				events = func(e host.Event) {
					mu.Lock()
					defer mu.Unlock()
					_ = enc.Encode(e)
				}
				// The editor that started the host answers; when it is gone,
				// so is the host.
				approver = host.NewIDE(os.Stdin, events, cancel)
			} else {
				terminal = host.NewTerminal(os.Stdin, app.Stdout, app.color(), stdinIsTerminal())
				events, approver = terminal.Event, terminal
			}
			// While it serves, the host writes what its runs do, and asks its
			// questions, in this terminal: a release it downloads to restart on
			// says so in plain lines, never in one it rewrites.
			app.reporter = progress.New(app.Stderr, progress.Options{})
			follower := app.newHostFollower(&cf)
			// What the host starts does not take itself for a restarting host.
			_ = os.Unsetenv(envHostMoved)
			_ = os.Unsetenv(envHostMovedTo)
			srv, err := host.New(ctx, host.Options{
				Follow:   follower,
				Load:     config.LoadOptions{Path: app.Config, Profile: cf.profile, Properties: props, Settings: cf.settings},
				Addr:     addr,
				Approver: approver,
				Events:   events,
				Report:   ide,
				Auto:     auto,
				AllowAll: allowAll,
				Version:  version.Get().Version,
				Logger:   app.logger(),
				Launch:   hostLaunch(),
				Packs:    packs,
				Serves:   serves,
				Suite:    app.hostSuite,
			})
			if err != nil {
				return err
			}
			if terminal != nil && !noDialog {
				// The terminal's questions in the system's dialog too.
				terminal.UseDialog(host.SystemDialog(), srv.Dir())
			}
			if err := srv.Serve(ctx); err != nil {
				return err
			}
			if n := srv.Moved(); n != nil {
				// The project runs on another axx now: this process becomes
				// the host on it, in the same terminal or editor, once the
				// commands after `axx host` have run (the new host runs
				// those before it again).
				app.afterCommand = func(err error) error {
					if err == nil {
						err = follower.restart(srv.Dir(), n)
						err = axxerr.Wrap(err, host.CodeNotListening, exitcode.Environment, "the axx host could not restart on axx %s", n.Version).
							WithHint("start `axx host` again")
					}
					host.Abandon(srv.Dir(), os.Getpid())
					return err
				}
			}
			return nil
		},
	}
	cf.register(cmd)
	cmd.Flags().BoolVar(&ide, "ide", false, "talk to the editor that started the host: events as JSON lines on stdout, its answers on stdin")
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:0", "the address to listen on (port 0: one the system picks)")
	cmd.Flags().BoolVar(&noDialog, "no-dialog", false, "ask in this terminal only, not in the system's dialog as well")
	cmd.Flags().BoolVar(&auto, "auto", false, "auto-mode: approve by itself a change of the services' definition that cannot reach this machine past what you approved, and ask about the rest")
	cmd.Flags().BoolVar(&allowAll, "dangerously-allow-all", false, "start every changed definition, app and restart without asking: an agent can then run anything on this machine; nothing is kept as approved")
	return cmd
}

// hostPacks are the packs of this axx with a side in the host
// (core.HostServer), by name, and what each does there, a line each.
func hostPacks() (map[string]core.HostServer, []string) {
	packs := map[string]core.HostServer{}
	var serves []string
	for _, p := range engine.CompiledPacks() {
		if hs, ok := p.Pack.(core.HostServer); ok {
			packs[p.Name] = hs
			serves = append(serves, p.Name+": "+hs.HostServes())
		}
	}
	return packs, serves
}

// useHost gives the run's packs the axx host that serves the project
// (core.Suite.HostDial), for what they cannot do in a sandbox. The host is
// told the run's configuration with each connection: a pack's side there
// that works with a suite has the run's settings.
func (a *App) useHost(e *engine.Engine, ann *host.Announcement, cf configFlags) {
	if ann == nil {
		return
	}
	e.Suite.UseHost(func(ctx context.Context, pack string) (net.Conn, error) {
		req, err := a.hostRequest(e.Config, cf, nil)
		if err != nil {
			return nil, err
		}
		req.Pack, req.Dir = pack, ""
		return host.DialAs(ctx, ann, req)
	})
}

// hostSuite is a suite of this axx's packs for a pack's side in the host
// (host.Options.Suite): the project's packs with cfg, as a run has them.
func (a *App) hostSuite(cfg *config.Config) (*core.Suite, func(context.Context) error, error) {
	e, err := engine.New(engine.Options{Config: cfg, Logger: a.logger()})
	if err != nil {
		return nil, nil, err
	}
	return e.Suite, e.Close, nil
}

// stdinIsTerminal reports whether a person types into standard input
// (/dev/null is a character device too).
func stdinIsTerminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// hostRequest is what a run asks a host for: the services it needs, from
// the configuration it loaded.
func (a *App) hostRequest(cfg *config.Config, cf configFlags, services []string) (host.Request, error) {
	props, err := cf.properties()
	if err != nil {
		return host.Request{}, err
	}
	profile := cf.profile
	if profile == "" {
		profile = os.Getenv("AXX_PROFILE")
	}
	req := host.Request{
		Command:    a.commandLine(),
		IDE:        os.Getenv("AXX_IDE"),
		Dir:        cfg.Dir,
		Profile:    profile,
		Properties: props,
		Settings:   cf.settings,
		Services:   services,
	}
	if cfg.File != "" {
		if rel, err := filepath.Rel(cfg.Dir, cfg.File); err == nil {
			req.Config = filepath.ToSlash(rel)
		}
	}
	return req, nil
}

// commandLine is how this axx was started, for the host's person to read.
func (a *App) commandLine() string {
	args := a.args // what Run was given: the process's own, but for an embedding
	if args == nil {
		args = os.Args[1:]
	}
	if len(args) > 0 && args[0] == "__supervise" {
		args = append([]string{"up"}, args[1:]...)
	}
	return strings.Join(append([]string{"axx"}, args...), " ")
}

// openHost asks the host for the services: their output goes to out, and
// what the run waits for to status.
func (a *App) openHost(ctx context.Context, ann *host.Announcement, req host.Request, out, status io.Writer) (*host.Lease, error) {
	fmt.Fprintf(status, "axx: asking the axx host (%s) for %s\n", ann.Addr, servicesText(req.Services))
	return host.Open(ctx, ann, req, out, status)
}

// notListening reports whether err is a host's that does not answer: its
// runs start the services themselves, with a warning.
func notListening(err error) (string, bool) {
	var ae *axxerr.Error
	if errors.As(err, &ae) && ae.Code == host.CodeNotListening {
		return ae.Message, true
	}
	return "", false
}

func servicesText(names []string) string {
	if names == nil {
		return "the services"
	}
	return strings.Join(names, ", ")
}
