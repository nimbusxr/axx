package fixtures

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkInstance is what a pack pays for each record it makes of a fixture: its values, then its JSON.
func BenchmarkInstance(b *testing.B) {
	dir := b.TempDir()
	for name, text := range map[string]string{
		"parcel.factory.yaml":   "factory:\n  family: json\nidentity:\n  - path: reference\n    format: uuid-name-based\n",
		"parcel.prototype.yaml": "data:\n  country: DE\n  serviceLevel: STANDARD\nmetadata:\n  key:\n    $ref: \"#/reference\"\n",
		"standard.fixture.yaml": "factory: parcel\ndata:\n  sender: kestrel-books\n  pieces: 2\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	lib, err := Load(Config{BaseDir: dir})
	if err != nil {
		b.Fatal(err)
	}
	f, err := lib.Fixture("parcel#standard")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		x, err := lib.Instance(f, Input{Scope: InstanceScope{Discriminator: fmt.Sprint(i)}})
		if err != nil {
			b.Fatal(err)
		}
		_ = x.Data.CompactJSON()
	}
}
