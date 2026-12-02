package demo

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The guide "Make a demo" lists every motion the pack has, with its options
// and their defaults, in a table for each of the three that move: the
// tables between its <!-- motions:camera --> marks and the like. They are
// made from the motions themselves, so that the guide says what the pack
// does. AXX_UPDATE_GUIDE=1 writes them anew.
func TestTheGuideListsEveryMotion(t *testing.T) {
	file := filepath.Join("..", "..", "docs", "src", "content", "docs", "guides", "make-a-demo.md")
	src, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	guide := string(src)
	for _, who := range []string{WhoCamera, WhoAnimate} {
		mark := regexp.MustCompile(`(?s)(<!-- motions:` + who + ` -->\n).*?(<!-- /motions -->)`)
		if !mark.MatchString(guide) {
			t.Fatalf("the guide has no table of the %s's motions between <!-- motions:%s --> and <!-- /motions -->", who, who)
		}
		table := motionTable(who)
		if got := mark.FindStringSubmatch(guide); strings.TrimSpace(got[0][len(got[1]):len(got[0])-len(got[2])]) != strings.TrimSpace(table) {
			if os.Getenv("AXX_UPDATE_GUIDE") == "" {
				t.Errorf("the guide's table of the %s's motions is not what the pack has: AXX_UPDATE_GUIDE=1 go test ./packs/demo -run TestTheGuideListsEveryMotion writes it\n%s", who, table)
				continue
			}
			guide = mark.ReplaceAllLiteralString(guide, got[1]+table+"\n"+got[2])
		}
	}
	if os.Getenv("AXX_UPDATE_GUIDE") != "" && guide != string(src) {
		if err := os.WriteFile(file, []byte(guide), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// motionTable is a table of the motions of who, as the guide has it.
func motionTable(who string) string {
	var b strings.Builder
	if who == WhoAnimate {
		b.WriteString("| Animation | What it does | It goes | Its options, and their defaults |\n| --- | --- | --- | --- |\n")
	} else {
		b.WriteString("| Move | What it does | Its options, and their defaults |\n| --- | --- | --- |\n")
	}
	for _, m := range motions[who] {
		var opts []string
		for _, o := range m.Takes {
			opts = append(opts, "`"+strings.TrimSpace(o.Name+" "+o.Default)+"`")
		}
		takes := strings.Join(opts, " ")
		if takes == "" {
			takes = "none"
		}
		doc := strings.ToUpper(m.Doc[:1]) + m.Doc[1:] + "."
		if who == WhoAnimate {
			ways := waysOf(m)
			b.WriteString("| `" + m.Name + "` | " + doc + " | " + ways + " | " + takes + " |\n")
		} else {
			b.WriteString("| `" + m.Name + "` | " + doc + " | " + takes + " |\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}
