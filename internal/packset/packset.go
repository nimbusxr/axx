// Package packset reads and writes axx-packs.yaml, the list of packs a
// project uses, and axx-packs.lock, which pins the versions of packs that
// come from Go modules.
//
// An entry is one of:
//
//	rest                            a pack axx publishes, by name (see Catalog)
//	./steps                         a pack in this repository (a Go package)
//	github.com/team/axx-grpc@v1.2.0 a pack from a Go module (version optional)
//
// Every pack gets into axx the same way: axx builds itself with the packs a
// project lists.
//
// The file has two lists: packs, which every machine has, CI's included, and
// local, the packs people use on their own machines (a demo, a tool), which CI
// leaves out (LocalLeftOut). A person's own axx-packs.local.yaml, kept out of
// version control, adds packs of theirs to local. The steps of the tests never
// come from a local pack: CI would not have them (lint's local-pack-steps).
package packset

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
)

// File names, next to axx.yaml.
const (
	FileName = "axx-packs.yaml"
	LockName = "axx-packs.lock"
	// OwnName is a person's own list of packs for their machine, kept out
	// of version control as axx.local.yaml is: local packs, every one.
	OwnName = "axx-packs.local.yaml"
)

// EnvLocalPacks says whether this machine has the local packs: false leaves
// them out (a CI server that sets no CI variable), true keeps them (a job
// that sets CI and needs them). Without it, they are left out where CI is set.
const EnvLocalPacks = "AXX_LOCAL_PACKS"

// LocalLeftOut reports whether this machine leaves out the packs listed
// under local, and why, as a reason ("CI is set"): AXX_LOCAL_PACKS says so,
// or CI is set, as GitHub Actions, GitLab CI, CircleCI, Buildkite and most
// others set it.
func LocalLeftOut() (bool, string) {
	if v, err := strconv.ParseBool(os.Getenv(EnvLocalPacks)); err == nil {
		return !v, EnvLocalPacks + "=" + os.Getenv(EnvLocalPacks)
	}
	if v := os.Getenv("CI"); v != "" {
		if b, err := strconv.ParseBool(v); err != nil || b {
			return true, "CI is set"
		}
	}
	return false, ""
}

// Kind is where a pack comes from.
type Kind int

const (
	// Published packs are the ones axx publishes, listed by name.
	Published Kind = iota
	// Local packs are Go packages in the project.
	Local
	// Module packs are Go packages fetched from a module path.
	Module
)

func (k Kind) String() string {
	switch k {
	case Local:
		return "local"
	case Module:
		return "module"
	}
	return "axx"
}

// Entry is one line of axx-packs.yaml.
type Entry struct {
	Raw     string // as written
	Kind    Kind
	Name    string // Published: the pack name
	Path    string // Local: the path as written (slash-separated, relative to the file)
	Module  string // Module: the package import path
	Version string // Module: the requested version ("" = latest)
	// LocalOnly is an entry of the local list, or of a person's own
	// axx-packs.local.yaml: for people's machines, left out in CI.
	LocalOnly bool
}

// Key identifies the entry independently of its version: the name, the
// local path or the module path.
func (e Entry) Key() string {
	switch e.Kind {
	case Local:
		return e.Path
	case Module:
		return e.Module
	}
	return e.Name
}

// Parse classifies an entry.
func Parse(raw string) (Entry, error) {
	s := strings.TrimSpace(raw)
	e := Entry{Raw: s}
	switch {
	case s == "":
		return e, errors.New("empty pack entry")
	case strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") || s == "." || filepath.IsAbs(s):
		e.Kind, e.Path = Local, filepath.ToSlash(filepath.Clean(s))
		if !strings.HasPrefix(e.Path, ".") && !filepath.IsAbs(s) {
			e.Path = "./" + e.Path
		}
	case strings.Contains(s, "/") || strings.Contains(s, "."):
		mod, ver, _ := strings.Cut(s, "@")
		if !strings.Contains(strings.SplitN(mod, "/", 2)[0], ".") {
			return e, fmt.Errorf("%q is not a pack name, a local path (./dir) or a module path (host/path[@version])", s)
		}
		e.Kind, e.Module, e.Version = Module, mod, ver
	default:
		e.Kind, e.Name = Published, s
	}
	return e, nil
}

// File is axx-packs.yaml.
type File struct {
	// Packs are on every machine, CI's included.
	Packs []string `yaml:"packs"`
	// Local are on people's machines only: CI leaves them out.
	Local []string `yaml:"local,omitempty"`
	// Own are the packs of a person's own axx-packs.local.yaml, local packs
	// too; never written into axx-packs.yaml.
	Own []string `yaml:"-"`
}

// Entries parses every entry: the packs, then the local ones, then a
// person's own. A pack listed twice in axx-packs.yaml is an error; one a
// person's own file lists again is theirs already, and counts once.
func (f *File) Entries() ([]Entry, error) {
	seen := map[string]bool{}
	out := make([]Entry, 0, len(f.Packs)+len(f.Local)+len(f.Own))
	for i, list := range [][]string{f.Packs, f.Local, f.Own} {
		file := FileName
		if i == 2 {
			file = OwnName
		}
		for _, raw := range list {
			e, err := Parse(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			if seen[e.Key()] {
				if i == 2 {
					continue
				}
				return nil, fmt.Errorf("%s: pack %s is listed twice", file, e.Key())
			}
			seen[e.Key()] = true
			e.LocalOnly = i > 0
			out = append(out, e)
		}
	}
	return out, nil
}

// Used are the entries this machine builds axx with: every one, but the
// local ones where LocalLeftOut says so. leftOut are those it leaves out.
func (f *File) Used() (used, leftOut []Entry, err error) {
	entries, err := f.Entries()
	if err != nil {
		return nil, nil, err
	}
	out, _ := LocalLeftOut()
	for _, e := range entries {
		if e.LocalOnly && out {
			leftOut = append(leftOut, e)
			continue
		}
		used = append(used, e)
	}
	return used, leftOut, nil
}

// Load reads dir/axx-packs.yaml, and a person's own axx-packs.local.yaml
// beside it. found is false when axx-packs.yaml does not exist: a person's
// own file adds to a project's list, and makes none.
func Load(dir string) (f *File, found bool, err error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return &File{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	f = &File{}
	if err := yaml.Unmarshal(b, f); err != nil {
		return nil, true, fmt.Errorf("%s: %w", FileName, err)
	}
	switch own, err := os.ReadFile(filepath.Join(dir, OwnName)); {
	case err == nil:
		var o File
		if err := yaml.Unmarshal(own, &o); err != nil {
			return nil, true, fmt.Errorf("%s: %w", OwnName, err)
		}
		f.Own = slices.Concat(o.Packs, o.Local)
	case !errors.Is(err, fs.ErrNotExist):
		return nil, true, err
	}
	if _, err := f.Entries(); err != nil {
		return nil, true, err
	}
	return f, true, nil
}

const fileHeader = "# The packs this project uses. Manage it with `axx pack add|remove`.\n" +
	"# axx's packs by name (`axx pack list`), others by path (./steps) or Go module (host/path@version).\n"

const localHeader = "# On people's machines only, left out in CI (`axx pack add --local`): the tests' steps never come from these.\n"

// String is the file's content: what a person's own file adds is not in it.
func (f *File) String() string {
	var b strings.Builder
	b.WriteString(fileHeader)
	b.WriteString("packs:\n")
	for _, p := range f.Packs {
		fmt.Fprintf(&b, "  - %s\n", p)
	}
	if len(f.Local) > 0 {
		b.WriteString(localHeader)
		b.WriteString("local:\n")
		for _, p := range f.Local {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
	}
	return b.String()
}

// Save writes dir/axx-packs.yaml.
func (f *File) Save(dir string) error {
	return os.WriteFile(filepath.Join(dir, FileName), []byte(f.String()), 0o644)
}

// Add appends entries to the packs not already present (by Key); a module
// entry with a new version replaces the old one in place, and one of the
// local list moves to the packs. It reports what changed.
func (f *File) Add(raws ...string) (added []string, err error) {
	return f.add(&f.Packs, &f.Local, raws)
}

// AddLocal is Add for the local list: an entry of the packs moves to it.
func (f *File) AddLocal(raws ...string) (added []string, err error) {
	return f.add(&f.Local, &f.Packs, raws)
}

func (f *File) add(to, other *[]string, raws []string) (added []string, err error) {
	for _, raw := range raws {
		e, err := Parse(raw)
		if err != nil {
			return added, err
		}
		if moved := remove(other, e.Key()); len(moved) > 0 {
			*to = append(*to, e.Raw)
			added = append(added, e.Raw)
			continue
		}
		replaced := false
		for i, cur := range *to {
			c, _ := Parse(cur)
			if c.Key() == e.Key() {
				if cur != e.Raw {
					(*to)[i] = e.Raw
					added = append(added, e.Raw)
				}
				replaced = true
				break
			}
		}
		if !replaced {
			*to = append(*to, e.Raw)
			added = append(added, e.Raw)
		}
	}
	return added, nil
}

// Remove deletes entries by Key (or as written), from either list. It
// reports what was removed.
func (f *File) Remove(raws ...string) (removed []string, err error) {
	for _, raw := range raws {
		e, err := Parse(raw)
		if err != nil {
			return removed, err
		}
		removed = append(removed, remove(&f.Packs, e.Key())...)
		removed = append(removed, remove(&f.Local, e.Key())...)
	}
	return removed, nil
}

// remove takes the entries of key out of a list, and returns them.
func remove(list *[]string, key string) (removed []string) {
	kept := (*list)[:0]
	for _, cur := range *list {
		if c, _ := Parse(cur); c.Key() == key {
			removed = append(removed, cur)
			continue
		}
		kept = append(kept, cur)
	}
	*list = kept
	return removed
}

// Lock pins module packs to the versions a build resolved.
type Lock struct {
	Axx     string         `yaml:"axx"`
	Modules []LockedModule `yaml:"modules,omitempty"`
}

// LockedModule is one pinned Go module.
type LockedModule struct {
	Path    string `yaml:"path"`
	Version string `yaml:"version"`
}

// LoadLock reads dir/axx-packs.lock (an empty lock when absent).
func LoadLock(dir string) (*Lock, error) {
	b, err := os.ReadFile(filepath.Join(dir, LockName))
	if errors.Is(err, fs.ErrNotExist) {
		return &Lock{}, nil
	}
	if err != nil {
		return nil, err
	}
	l := &Lock{}
	if err := yaml.Unmarshal(b, l); err != nil {
		return nil, fmt.Errorf("%s: %w", LockName, err)
	}
	return l, nil
}

// Save writes dir/axx-packs.lock.
func (l *Lock) Save(dir string) error {
	b, err := yaml.Marshal(l)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, LockName), append([]byte("# Generated by axx. Pins the versions of module packs; commit it.\n"), b...), 0o644)
}

// Version returns the pinned version of a module, if any.
func (l *Lock) Version(module string) string {
	for _, m := range l.Modules {
		if m.Path == module {
			return m.Version
		}
	}
	return ""
}
