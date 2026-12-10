package host

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

// Auto-mode (`axx host --auto`): the host approves by itself a change of the
// services' definition that cannot reach this machine past what the person
// approved already, and asks about the rest as it always does. It judges
// the change by what it can do, not by whether anything changed:
//
//   - what runs in containers, as compose resolves it or a docker command
//     starts it, changes by itself, unless the change brings a warning the
//     approved definition did not have (a privileged container, a mount of
//     this machine's files, the Docker socket, its network);
//   - a file a service runs on this machine that is built (one the
//     definition has by its hash: a jar, an app, a binary) is rebuilt at
//     the same path by itself;
//   - everything else that runs on this machine asks: a command that is not
//     a container's alone, a service's environment, folder or shell where it
//     runs outside a container, a file it runs that is new, and a script it
//     runs whose text changed, as its text is what it does.
//
// A pack's question (an app) and a restart on another axx always ask. Each
// change approved so is told, with why, where the host tells what it does,
// and is kept as any approval.

// Part is a part of a definition, as auto-mode compares it with the part
// of the same name in the approved one.
type Part struct {
	// Kind is "services" (axx.yaml's services), "compose" (a compose
	// project, as compose resolves it) or "file" (a file a command runs).
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Text is the part as the definition has it; a file that is not text,
	// or too large, has its Sum instead.
	Text string `json:"text,omitempty"`
	Sum  string `json:"sum,omitempty"`
}

// judged is auto-mode's judgement of a change: whether it approves it by
// itself, and why, or why not.
type judged struct {
	ok  bool
	why []string
}

func (j judged) String() string { return strings.Join(j.why, "; ") }

// judge compares proposed with the last definition of its configuration the
// person approved. With nothing to compare to (none approved, or one kept
// before auto-mode kept its parts), it asks.
func judge(approved *approval, proposed *Definition) judged {
	if approved == nil || approved.Parts == nil || proposed.Parts == nil {
		return judged{why: []string{"there is no approved definition auto-mode can compare it with"}}
	}
	for _, w := range proposed.Warnings {
		if !slices.Contains(approved.Warnings, w) {
			return judged{why: []string{"it reaches past a container: " + w}}
		}
	}
	was := map[string]Part{}
	for _, p := range approved.Parts {
		was[p.Kind+"\x00"+p.Name] = p
	}
	var why []string
	for _, p := range proposed.Parts {
		old, had := was[p.Kind+"\x00"+p.Name]
		if had && old == p {
			continue
		}
		switch p.Kind {
		case "compose":
			why = append(why, "what runs in containers changed ("+p.Name+")")
		case "file":
			switch {
			case !had:
				return judged{why: []string{"a service runs a file it did not: " + p.Name}}
			case p.Sum == "" || old.Sum == "":
				return judged{why: []string{"a file a service runs on this machine changed: " + p.Name}}
			}
			why = append(why, p.Name+" was built again")
		case "services":
			reasons, ok := judgeServices(old.Text, p.Text, had)
			if !ok {
				return judged{why: reasons}
			}
			why = append(why, reasons...)
		default:
			return judged{why: []string{"auto-mode does not know what " + p.Kind + " is"}}
		}
	}
	if len(why) == 0 {
		why = []string{"nothing that runs changed"}
	}
	return judged{ok: true, why: why}
}

// serviceCommands are where a service has commands that run on this machine.
var serviceCommands = [][]string{{"command"}, {"cleanup"}, {"ready", "exec"}, {"debug", "command"}, {"coverage", "command"}}

// reachesFields are what of a service steers what runs on this machine, when
// it runs outside a container: its environment, folder and shell, and its
// debug and coverage settings.
var reachesFields = []string{"env", "dir", "shell", "debug", "coverage"}

// judgeServices judges a change of axx.yaml's services: approved and
// proposed are the services' YAML.
func judgeServices(approved, proposed string, had bool) ([]string, bool) {
	var was, is map[string]map[string]map[string]any
	if !had {
		approved = "services: {}"
	}
	if yaml.Unmarshal([]byte(approved), &was) != nil || yaml.Unmarshal([]byte(proposed), &is) != nil {
		return []string{"auto-mode could not read axx.yaml's services"}, false
	}
	var why []string
	for _, name := range sortedNames(is["services"]) {
		now, before := is["services"][name], was["services"][name]
		contained := true
		for _, at := range serviceCommands {
			if c := commandText(field(now, at...)); c != "" && !containerOnly(c) {
				contained = false
				if c != commandText(field(before, at...)) {
					return []string{fmt.Sprintf("services.%s.%s runs `%s` on this machine", name, strings.Join(at, "."), c)}, false
				}
			}
		}
		changed := false
		for _, f := range reachesFields {
			if !sameValue(field(now, f), field(before, f)) {
				if !contained {
					return []string{fmt.Sprintf("services.%s.%s changed, and %s runs on this machine", name, f, name)}, false
				}
				changed = true
			}
		}
		switch {
		case before == nil:
			why = append(why, "services."+name+" is new, and runs in containers")
		case (changed || !sameValue(now, before)) && contained:
			why = append(why, "services."+name+" changed, and runs in containers")
		case !sameValue(now, before):
			why = append(why, "services."+name+" changed only in how it is waited for, stopped or ordered")
		}
	}
	return why, true
}

// containerOnly reports whether a command only starts or stops containers:
// one docker, podman or nerdctl command, or one compose command, with
// nothing of a shell's around it (no &&, pipe, redirection or substitution)
// and no copy of files between a container and this machine. What it
// starts reaches this machine only as the definition's warnings say.
func containerOnly(cmd string) bool {
	if strings.ContainsAny(cmd, "&;|<>`$\n\\") {
		return false
	}
	argv := words(cmd)
	if len(argv) < 2 || slices.Contains(argv, "cp") {
		return false
	}
	switch strings.TrimSuffix(filepath.Base(argv[0]), ".exe") {
	case "docker-compose", "podman-compose":
		return true
	case "docker", "podman", "nerdctl":
		switch argv[1] {
		case "compose", "run", "start", "stop", "rm", "kill", "wait", "pull":
			return true
		}
	}
	return false
}

// commandText is a command as a definition has it: a line, or its words.
func commandText(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case []any:
		parts := make([]string, len(c))
		for i, w := range c {
			parts[i] = fmt.Sprint(w)
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// field is the value at a path of a service's settings.
func field(m map[string]any, path ...string) any {
	var v any = m
	for _, k := range path {
		mm, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = mm[k]
	}
	return v
}

func sameValue(a, b any) bool {
	x, _ := yaml.Marshal(a)
	y, _ := yaml.Marshal(b)
	return string(x) == string(y)
}

func sortedNames(m map[string]map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// autoApproval is a change auto-mode approved by itself: why, and the
// definition approved before and the one approved now.
type autoApproval struct {
	why, was, is string
}

// withAuto is the definition as a question shows it when auto-mode asks:
// why it did not approve it by itself (Definition.Auto).
func (d *Definition) withAuto(why string) *Definition {
	c := *d
	c.Auto = why
	return &c
}
