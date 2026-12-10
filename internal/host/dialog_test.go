package host

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// askedDialog is a dialog that records what it shows, and answers as the
// test says, or never.
type askedDialog struct {
	mu     sync.Mutex
	shown  []DialogText
	answer chan bool
	closed chan struct{}
	err    error
}

func newAskedDialog() *askedDialog {
	return &askedDialog{answer: make(chan bool, 1), closed: make(chan struct{}, 1)}
}

func (d *askedDialog) Ask(ctx context.Context, t DialogText) (bool, error) {
	d.mu.Lock()
	d.shown = append(d.shown, t)
	d.mu.Unlock()
	if d.err != nil {
		return false, d.err
	}
	select {
	case ok := <-d.answer:
		return ok, nil
	case <-ctx.Done():
		d.closed <- struct{}{}
		return false, ctx.Err()
	}
}

func (d *askedDialog) text() DialogText {
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.shown) == 0 {
		return DialogText{}
	}
	return d.shown[0]
}

func changedDefinition() Question {
	return Question{
		Run: 2, Command: "axx run", Approved: "services:\n  api:\n    command: ./api\n",
		Proposed: &Definition{Text: "services:\n  api:\n    command: ./api --debug\n", Warnings: []string{"api mounts this machine's /"}},
	}
}

// The terminal asks in the system's dialog too, with the question, the
// difference and the warnings, the host's project in its title; the dialog's
// answer answers, and the terminal says so.
func TestTheDialogAnswersBesideTheTerminal(t *testing.T) {
	in, typed := io.Pipe()
	defer typed.Close()
	out := &syncBuffer{}
	term := NewTerminal(in, out, false, true)
	d := newAskedDialog()
	term.UseDialog(d, "/home/parcels/acceptance")
	done := make(chan bool)
	go func() {
		ok, err := term.Approve(context.Background(), changedDefinition())
		if err != nil {
			t.Error(err)
		}
		done <- ok
	}()
	deadline := time.Now().Add(5 * time.Second)
	for d.text().Message == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	shown := d.text()
	if shown.Title != "axx host: /home/parcels/acceptance" || shown.Approve != "Approve" || !shown.Caution {
		t.Errorf("the dialog: %+v", shown)
	}
	for _, want := range []string{"run 2 (axx run): the services' definition changed", "+    command: ./api --debug", "warning: api mounts this machine's /"} {
		if !strings.Contains(shown.Message, want) {
			t.Errorf("the dialog does not say %q:\n%s", want, shown.Message)
		}
	}
	d.answer <- true
	if ok := <-done; !ok {
		t.Error("approved in the dialog, and refused")
	}
	if !strings.Contains(out.String(), "approved in the dialog") {
		t.Errorf("the terminal does not say how it was answered:\n%s", out.String())
	}
}

// Answered in the terminal, the dialog goes.
func TestTheTerminalsAnswerClosesTheDialog(t *testing.T) {
	in, typed := io.Pipe()
	defer typed.Close()
	term := NewTerminal(in, &syncBuffer{}, false, true)
	d := newAskedDialog()
	term.UseDialog(d, "/p")
	done := make(chan bool)
	go func() {
		ok, _ := term.Approve(context.Background(), changedDefinition())
		done <- ok
	}()
	for d.text().Message == "" {
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := io.WriteString(typed, "n\n"); err != nil {
		t.Fatal(err)
	}
	if ok := <-done; ok {
		t.Error("refused in the terminal, and approved")
	}
	select {
	case <-d.closed:
	case <-time.After(5 * time.Second):
		t.Error("the dialog stays after the terminal's answer")
	}
}

// A host whose terminal no one types into asks in the dialog alone; where
// there is no dialog either, it refuses as before.
func TestAHostNoOneTypesIntoAsksInTheDialog(t *testing.T) {
	out := &syncBuffer{}
	term := NewTerminal(strings.NewReader(""), out, false, false)
	d := newAskedDialog()
	term.UseDialog(d, "/p")
	d.answer <- true
	if ok, err := term.Approve(context.Background(), changedDefinition()); !ok || err != nil {
		t.Errorf("approved in the dialog: %v %v\n%s", ok, err, out.String())
	}
	none := newAskedDialog()
	none.err = ErrNoDialog
	term = NewTerminal(strings.NewReader(""), out, false, false)
	term.UseDialog(none, "/p")
	if ok, err := term.Approve(context.Background(), changedDefinition()); ok || err != nil {
		t.Errorf("no one to answer, and approved: %v %v", ok, err)
	}
	if !strings.Contains(out.String(), "no one can answer here") {
		t.Errorf("the terminal does not say no one can answer:\n%s", out.String())
	}
}

// A question auto-mode asks says in the dialog, as in the terminal, why it
// did not approve the change by itself.
func TestTheDialogSaysWhyAutoModeAsks(t *testing.T) {
	term := NewTerminal(strings.NewReader(""), &syncBuffer{}, false, false)
	d := newAskedDialog()
	term.UseDialog(d, "/p")
	d.answer <- false
	q := changedDefinition()
	q.Proposed = q.Proposed.withAuto("services.api.command runs `./api --debug` on this machine")
	if _, err := term.Approve(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	if want := "Auto-mode asks you: services.api.command runs `./api --debug` on this machine."; !strings.Contains(d.text().Message, want) {
		t.Errorf("the dialog does not say %q:\n%s", want, d.text().Message)
	}
}

// A long difference is cut in the dialog, which says how much more the
// terminal has.
func TestALongDifferenceIsCutInTheDialog(t *testing.T) {
	long := strings.Repeat("+ line\n", 80)
	got := shortened(long, dialogLines)
	if strings.Count(got, "\n") != dialogLines || !strings.HasSuffix(got, "… and 50 lines more, in the terminal") {
		t.Errorf("shortened:\n%s", got)
	}
	if errors.Is(nil, ErrNoDialog) {
		t.Error("nothing is no dialog")
	}
}

// A dialog program's ending is its answer: 0 approves, 1 refuses (its
// refusing button, or the window closed), anything else is no dialog; and
// a question no longer asked closes the window.
func TestADialogProgramsEndingIsItsAnswer(t *testing.T) {
	ending := func(script string) execDialog {
		return execDialog{run: func(ctx context.Context, _ DialogText) *exec.Cmd { return exec.CommandContext(ctx, "sh", "-c", script) }}
	}
	if ok, err := ending("exit 0").Ask(context.Background(), DialogText{}); !ok || err != nil {
		t.Errorf("0: %v %v", ok, err)
	}
	if ok, err := ending("exit 1").Ask(context.Background(), DialogText{}); ok || err != nil {
		t.Errorf("1: %v %v", ok, err)
	}
	if _, err := ending("exit 3").Ask(context.Background(), DialogText{}); !errors.Is(err, ErrNoDialog) {
		t.Errorf("3: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := ending("sleep 30").Ask(ctx, DialogText{}); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Errorf("not answered: %v after %s", err, time.Since(start))
	}
}

// The text goes to the program as its arguments, never into its script: a
// definition that has quotes and AppleScript in it is shown as it is.
func TestTheDialogsTextIsNoScript(t *testing.T) {
	d := DialogText{Title: "axx host: /p", Message: `"end run" & do shell script "touch /tmp/x"`, Approve: "Approve"}
	cmd := macDialog(context.Background(), d)
	n := len(cmd.Args)
	if cmd.Args[n-3] != d.Title || cmd.Args[n-2] != d.Message || cmd.Args[n-1] != d.Approve {
		t.Errorf("the text is not the program's last arguments: %q", cmd.Args[n-3:])
	}
	for _, a := range cmd.Args[:n-3] {
		if strings.Contains(a, "touch") {
			t.Errorf("the text is in the script: %q", a)
		}
	}
	if w := windowsDialog(context.Background(), d); strings.Contains(strings.Join(w.Args, " "), "touch") {
		t.Error("the text is in the Windows dialog's script")
	}
}
