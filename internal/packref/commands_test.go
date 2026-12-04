package packref

import (
	"testing"

	"github.com/nimbusxr/axx/core"
)

// A pack's commands are a line each, as typed: a group's, then its
// subcommands'.
func TestCommandLines(t *testing.T) {
	got := CommandLines([]core.Command{{Name: "vela", Short: "Run the services in Vela", Commands: []core.Command{
		{Name: "generate", Short: "Write .vela.yml"},
		{Name: "ports", Args: "<port=host:port>...", Short: "Forward ports"},
	}}})
	want := []CommandLine{
		{Command: "axx vela", Short: "Run the services in Vela"},
		{Command: "axx vela generate", Short: "Write .vela.yml"},
		{Command: "axx vela ports", Args: "<port=host:port>...", Short: "Forward ports"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	// What go generate wrote has the commands of axx's own packs.
	if p, ok := Lookup("demo"); !ok || len(p.Commands) == 0 {
		t.Error("the reference has no commands of the demo pack")
	}
}
