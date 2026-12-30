package fixtures

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// A text with nothing to escape is written whole. Whatever a text has in it, it is written as it was
// character by character: control characters escaped, everything else as it is.
func TestATextIsEscapedOnlyWhereItMustBe(t *testing.T) {
	short := map[rune]string{'"': `\"`, '\\': `\\`, '\b': `\b`, '\t': `\t`, '\n': `\n`, '\f': `\f`, '\r': `\r`}
	for r := rune(0); r < 0x180; r++ {
		want := string(r)
		if s, ok := short[r]; ok {
			want = s
		} else if r < 0x20 {
			want = fmt.Sprintf(`\u%04X`, r)
		}
		for _, text := range []string{string(r), "a" + string(r), string(r) + "z", "parcel " + string(r) + " müde"} {
			var b strings.Builder
			writeJSONString(&b, text)
			if got := b.String(); got != `"`+strings.Replace(text, string(r), want, 1)+`"` {
				t.Errorf("%q is written %s", text, got)
			}
			var back string
			if err := json.Unmarshal([]byte(b.String()), &back); err != nil || back != text {
				t.Errorf("%q reads back as %q: %v", text, back, err)
			}
		}
	}
	var b strings.Builder
	writeJSONString(&b, "\xff")
	if b.String() != "\"\uFFFD\"" {
		t.Errorf("a byte that is no text is written %q", b.String())
	}
}

func TestAnExpressionIsStillFound(t *testing.T) {
	for text, want := range map[string]bool{
		"${sha256(reference)}": true, "  ${ sha256(reference, 'a b') }\n": true, "${now()}": true, "${f(\n'x')}": true,
		"": false, "PCL-1": false, "$5 (five)": false, "${name}": false, "${sys:name}": false, "at ${now()}": false, "f(x)": false,
	} {
		if isExpression(text) != want {
			t.Errorf("%q is an expression: %v", text, !want)
		}
	}
	if isExpression(42) {
		t.Error("a number is an expression")
	}
}
