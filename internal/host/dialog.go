package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// A Dialog asks the person in a window of the system's own (macOS's dialog,
// zenity's or kdialog's on Linux, a message box on Windows), beside the
// host's terminal: they need not have the terminal in view. Only the person
// at this machine can answer it: nothing a run sends reaches it, as the
// rule for approvals has it.
type Dialog interface {
	// Ask shows the question and waits for an answer: true to approve.
	// Cancelled, it closes the window and gives ctx's error. A window that
	// could not be shown gives ErrNoDialog.
	Ask(ctx context.Context, d DialogText) (bool, error)
}

// ErrNoDialog says that the system has no dialog to ask with here: no
// program for it, or no display (a session over SSH).
var ErrNoDialog = errors.New("no dialog to ask with")

// DialogText is what a dialog shows.
type DialogText struct {
	// Title names the host and its project; Message is the question and
	// what it asks about; Caution is whether something in it reaches past
	// a container, which the window marks.
	Title, Message string
	Caution        bool
	// Approve is the label of the button that approves ("Approve",
	// "Restart").
	Approve string
}

// dialogLines is the most lines of what a question is about that a dialog
// shows: the terminal has them all.
const dialogLines = 30

// SystemDialog is the system's dialog, or nil where it has none.
func SystemDialog() Dialog {
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("osascript"); err == nil {
			return execDialog{run: macDialog}
		}
	case "windows":
		if _, err := exec.LookPath("powershell"); err == nil {
			return execDialog{run: windowsDialog}
		}
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return nil
		}
		for _, prog := range []string{"zenity", "kdialog"} {
			if _, err := exec.LookPath(prog); err == nil {
				return execDialog{run: linuxDialog(prog)}
			}
		}
	}
	return nil
}

// execDialog asks with a program: the text goes to it as arguments or in its
// environment, never into a script it runs, so that nothing in it (a
// definition a run changed) is read as one.
type execDialog struct {
	run func(ctx context.Context, d DialogText) *exec.Cmd
}

func (e execDialog) Ask(ctx context.Context, d DialogText) (bool, error) {
	cmd := e.run(ctx, d)
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		// No longer asked: the window closed with its program.
		return false, ctx.Err()
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil
	}
	return false, fmt.Errorf("%w: %w", ErrNoDialog, err)
}

// macDialog is AppleScript's dialog. It has no default button, so that a
// Return typed elsewhere answers nothing; the refusing button is also the
// one Escape presses.
func macDialog(ctx context.Context, d DialogText) *exec.Cmd {
	icon := "note"
	if d.Caution {
		icon = "caution"
	}
	script := []string{
		"on run argv",
		"activate",
		`set answer to button returned of (display dialog (item 2 of argv) with title (item 1 of argv) buttons {"Refuse", (item 3 of argv)} cancel button "Refuse" with icon ` + icon + `)`,
		`if answer is (item 3 of argv) then return "approved"`,
		"end run",
	}
	args := []string{}
	for _, l := range script {
		args = append(args, "-e", l)
	}
	// Refuse is the cancel button: osascript then ends with 1 (-128,
	// "User canceled").
	return exec.CommandContext(ctx, "osascript", append(args, d.Title, d.Message, d.Approve)...)
}

// linuxDialog is zenity's question, or kdialog's: each ends with 0 for the
// approving button and 1 for the other, or the window closed.
func linuxDialog(prog string) func(context.Context, DialogText) *exec.Cmd {
	return func(ctx context.Context, d DialogText) *exec.Cmd {
		if prog == "kdialog" {
			return exec.CommandContext(ctx, "kdialog", "--title", d.Title, "--yes-label", d.Approve, "--no-label", "Refuse", "--warningyesno", d.Message)
		}
		icon := "dialog-question"
		if d.Caution {
			icon = "dialog-warning"
		}
		return exec.CommandContext(ctx, "zenity", "--question", "--no-markup", "--title", d.Title, "--text", d.Message,
			"--ok-label", d.Approve, "--cancel-label", "Refuse", "--icon-name", icon, "--default-cancel")
	}
}

// windowsDialog is a message box, its text in the environment.
func windowsDialog(ctx context.Context, d DialogText) *exec.Cmd {
	icon := "Question"
	if d.Caution {
		icon = "Warning"
	}
	script := `Add-Type -AssemblyName PresentationFramework; ` +
		`$r = [System.Windows.MessageBox]::Show($env:AXX_DIALOG_MESSAGE + "` + "`n`n" + `Yes: " + $env:AXX_DIALOG_APPROVE + ". No: refuse.", $env:AXX_DIALOG_TITLE, 'YesNo', '` + icon + `', 'No'); ` +
		`if ($r -eq 'Yes') { exit 0 } else { exit 1 }`
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "AXX_DIALOG_TITLE="+d.Title, "AXX_DIALOG_MESSAGE="+d.Message, "AXX_DIALOG_APPROVE="+d.Approve)
	return cmd
}

// shortened is text of at most n lines, and how many more it had.
func shortened(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[:n], "\n") + fmt.Sprintf("\n… and %d lines more, in the terminal", len(lines)-n)
}
