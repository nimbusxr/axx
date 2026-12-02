package demostudio

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

// The video is made from the studio as it is made from a terminal: by
// `axx demo --recut`, from the run the studio shows, with the file as it is
// now. The studio runs this axx again for it, and says how that went.

// made is the video the studio is making, or made last.
type made struct {
	Making bool `json:"making,omitempty"`
	// File is the video made, and Seconds how long it is.
	File    string  `json:"file,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	// Error is what went wrong with the last one, as axx said it.
	Error string `json:"error,omitempty"`
}

// make makes the video, unless one is being made: it returns at once, and
// the studio's state says when the video is there.
func (w *workshop) make(ctx context.Context) {
	w.mu.Lock()
	if w.video.Making {
		w.mu.Unlock()
		return
	}
	w.video = made{Making: true}
	file := w.demo.File
	w.mu.Unlock()
	go func() {
		got := made{}
		exe, err := os.Executable()
		if err == nil {
			var out, said bytes.Buffer
			// The run goes on when the page that asked for it is gone.
			cmd := exec.CommandContext(context.WithoutCancel(ctx), exe, "demo", "--recut", "--json", file)
			cmd.Dir = w.demo.ProjectDir
			cmd.Stdout, cmd.Stderr = &out, &said
			err = cmd.Run()
			var result struct {
				Data struct {
					Videos []struct {
						Video   string  `json:"video"`
						Seconds float64 `json:"seconds"`
					} `json:"videos"`
				} `json:"data"`
				Errors []struct {
					Message string `json:"message"`
				} `json:"errors"`
			}
			_ = json.Unmarshal(out.Bytes(), &result)
			switch {
			case err == nil && len(result.Data.Videos) > 0:
				got.File, got.Seconds = result.Data.Videos[0].Video, result.Data.Videos[0].Seconds
			case len(result.Errors) > 0:
				got.Error = result.Errors[0].Message
			default:
				lines := strings.Split(strings.TrimSpace(said.String()), "\n")
				got.Error = lines[len(lines)-1]
			}
		}
		if err != nil && got.Error == "" {
			got.Error = err.Error()
		}
		w.mu.Lock()
		w.video = got
		w.mu.Unlock()
	}()
}
