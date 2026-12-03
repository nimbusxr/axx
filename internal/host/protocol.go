package host

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nimbusxr/axx/internal/lifecycle"
)

// Protocol is the version of what a run and the host send each other: one
// JSON object per line, over one TCP connection per run. It is 5 since a run
// may use the services another run keeps (Kept, the services of `axx up`),
// and the run that keeps them may have them started again (MsgRestart): a
// host of an earlier axx would take such a run for one that asks for every
// service, and says the two must be the same axx instead.
const Protocol = 5

// Announcement is what a host writes to .axx/host.json for the runs of its
// project to find it.
type Announcement struct {
	Addr    string    `json:"addr"`
	Token   string    `json:"token"`
	PID     int       `json:"pid"`
	Version string    `json:"version"`
	Started time.Time `json:"started"`
	// Moving is set while the host restarts on another version of axx: it
	// no longer answers at Addr, and announces itself again once it serves.
	// Runs that find it so wait for that.
	Moving *Moving `json:"moving,omitempty"`

	// dir is the project it was found in: a run reads the announcement
	// there again each time it connects, since a host that restarted has
	// another address and token.
	dir string
}

// Moving says that a host is restarting on another version of axx.
type Moving struct {
	Version string    `json:"version"`
	Since   time.Time `json:"since"`
}

// moveWait is how long a host may take to announce itself again: its axx
// may be downloaded and its packs built first. After that, it is gone.
var moveWait = 3 * time.Minute

// restarting is the restart a waits for, if it still does.
func (a *Announcement) restarting() *Moving {
	if a.Moving == nil || time.Since(a.Moving.Since) > moveWait {
		return nil
	}
	return a.Moving
}

// AnnouncementFile is where the host serving the project in dir announces
// itself.
func AnnouncementFile(dir string) string { return filepath.Join(dir, ".axx", "host.json") }

// Find returns the host the project in dir has announced, or nil when it
// has none. Whether it still answers is for [Open] to find out.
func Find(dir string) (*Announcement, error) {
	b, err := os.ReadFile(AnnouncementFile(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, hostErr(CodeRefused, "cannot read %s: %v", AnnouncementFile(dir), err).
			WithHint("the axx host writes it for runs as the same user; run axx as that user, or stop the host to start services here")
	}
	var a Announcement
	if err := json.Unmarshal(b, &a); err != nil || a.Addr == "" || a.Token == "" {
		return nil, nil //nolint:nilerr // half written, or not a host's: no host
	}
	a.dir = dir
	return &a, nil
}

// Request is the first line a run sends: the services it needs, and the
// configuration it loaded them from.
type Request struct {
	Protocol int    `json:"protocol"`
	Token    string `json:"token"`
	// Command is what the run is, for the person: "axx run --compact features/orders".
	Command string `json:"command"`
	// Pack makes the connection a pack's: once the host accepted it, its
	// side in the run and its side in the host (core.HostServer) speak
	// their own protocol over it. Of the rest of the request, the host
	// reads the configuration (Config, Profile, Properties, Settings): a
	// pack's side that works with a suite has the run's.
	Pack string `json:"pack,omitempty"`
	// IDE is the editor that started the run (AXX_IDE): an editor shows its
	// own runs, and the host's others.
	IDE string `json:"ide,omitempty"`
	// Dir is the run's project directory as it sees it: its report's
	// locations are there.
	Dir string `json:"dir,omitempty"`
	// Config is the configuration file the run loaded, relative to the
	// project ("" when it found axx.yaml there itself).
	Config     string            `json:"config,omitempty"`
	Profile    string            `json:"profile,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
	Settings   []string          `json:"settings,omitempty"`
	// Services are the services to start, with those they depend on; nil
	// starts every enabled one.
	Services []string `json:"services"`
	Attach   []string `json:"attach,omitempty"`
	Debug    []string `json:"debug,omitempty"`
	DebugAll bool     `json:"debugAll,omitempty"`
	// Coverage asks the host to measure the coverage of the services with a
	// coverage section (axx run --coverage), into CoverageDir: the run's
	// coverage folder, under the project's .axx/coverage/raw.
	Coverage    bool   `json:"coverage,omitempty"`
	CoverageDir string `json:"coverageDir,omitempty"`
	// CoverageKept is axx up's, whose services each run reads while they
	// run (core.CoverageService.Kept).
	CoverageKept bool `json:"coverageKept,omitempty"`
	// Kept is a run that uses the services another run keeps (`axx up`'s):
	// it asks for none, and waits for no turn. The host shows it, and its
	// report, as it shows its other runs.
	Kept bool `json:"kept,omitempty"`
}

// Message types the host sends a run.
const (
	// MsgHello accepts the run; Report says whether to send its reports.
	MsgHello = "hello"
	// MsgWaiting says what the run waits for: another run, or an approval.
	MsgWaiting = "waiting"
	// MsgOutput is a line of the services' output.
	MsgOutput = "output"
	// MsgStarted says the services are ready.
	MsgStarted = "started"
	// MsgError says the run gets no services: Error says why.
	MsgError = "error"
	// MsgStopped says the services are stopped and cleaned up; Error is set
	// when that failed.
	MsgStopped = "stopped"
	// MsgRestarted answers MsgRestart: the services are ready again
	// (Services, Told), or Error says why not.
	MsgRestarted = "restarted"
)

// Message types a run sends the host after its request.
const (
	// MsgReport is a line of the run's TeamCity report, for an editor.
	MsgReport = "report"
	// MsgResult is how the scenarios ended.
	MsgResult = "result"
	// MsgStop asks the host to stop the services.
	MsgStop = "stop"
	// MsgWait says a Kept run waits for its turn with the services `axx up`
	// keeps; MsgTurn, that it has it.
	MsgWait = "wait"
	MsgTurn = "turn"
	// MsgRestart asks the host to stop the services and clean up after them,
	// then start them again as the run's request said, for the same run:
	// `axx run --fresh`, through the `axx up` that keeps them.
	MsgRestart = "restart"
)

// Message is one line either way after the request.
type Message struct {
	Type     string   `json:"type"`
	Run      int      `json:"run,omitempty"`
	Report   bool     `json:"report,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Text     string   `json:"text,omitempty"`
	Services []string `json:"services,omitempty"`
	// Told is, once the services are ready, the properties they told the
	// host (lifecycle.PropertiesEnv), for the run's ${sys:} references.
	Told   []lifecycle.ToldValues `json:"told,omitempty"`
	Error  *Failure               `json:"error,omitempty"`
	Result *Result                `json:"result,omitempty"`
	// Exits are, once the services stopped, how they ended, their coverage
	// folders relative to the project: what the run reads their coverage
	// with.
	Exits []lifecycle.Exit `json:"exits,omitempty"`
}

// Failure is an error the host reports, with its code, hint and exit code.
type Failure struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
	Exit    int    `json:"exit,omitempty"`
}

// Result counts a run's scenarios by how they ended.
type Result struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
	Other  int `json:"other"`
}

// lines reads and writes a connection's messages, one JSON object per line.
type lines struct {
	r  *bufio.Reader
	mu sync.Mutex
	w  io.Writer
}

func newLines(rw io.ReadWriter) *lines {
	return &lines{r: bufio.NewReaderSize(rw, 64<<10), w: rw}
}

// maxLine bounds a message: a report line with a long doc string fits.
const maxLine = 16 << 20

func (l *lines) read(v any) error {
	var buf []byte
	for {
		chunk, err := l.r.ReadSlice('\n')
		buf = append(buf, chunk...)
		if errors.Is(err, bufio.ErrBufferFull) {
			if len(buf) > maxLine {
				return errors.New("message too long")
			}
			continue
		}
		if err != nil && (len(buf) == 0 || !errors.Is(err, io.EOF)) {
			return err
		}
		return json.Unmarshal(buf, v)
	}
}

func (l *lines) write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.w.Write(append(b, '\n'))
	return err
}
