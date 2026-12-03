package protoload

import (
	"slices"
	"strings"
	"testing"
)

const scansProto = `syntax = "proto3";
package parcels.scans.v1;

import "google/protobuf/timestamp.proto";

// A depot's scan of a parcel.
message Scan {
  string shipment_id = 1;
  int64 weight_grams = 2;
  Location location = 3;
  message Location {
    string depot = 1;
  }
  map<string, string> tags = 4;
  message Detail {
    string note = 1;
  }
  Detail detail = 5;
  google.protobuf.Timestamp scanned_at = 6;
}

// The source of a scan. @RootNode
message ScanSource {
  string building = 1;
  string shipment_id = 2;
}
`

func compileScans(t *testing.T) *Set {
	t.Helper()
	s, err := CompileSources(map[string]string{"scans.proto": scansProto}, "scans.proto", true)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A message is found by its full name, its name in its package, or its
// simple name; a file of several messages names none.
func TestMessagesByName(t *testing.T) {
	fd := compileScans(t).Main()
	for _, c := range [][2]string{
		{"parcels.scans.v1.Scan", "parcels.scans.v1.Scan"},
		{"Scan", "parcels.scans.v1.Scan"},
		{"Scan.Location", "parcels.scans.v1.Scan.Location"},
		{"Location", "parcels.scans.v1.Scan.Location"},
		{"ScanSource", "parcels.scans.v1.ScanSource"},
	} {
		m, err := MessageNamed(fd, c[0])
		if err != nil || string(m.FullName()) != c[1] {
			t.Errorf("%s: %v %v", c[0], m, err)
		}
	}
	if _, err := MessageNamed(fd, "Scans"); err == nil || err.Error() != "scans.proto has no message Scans: it has Scan, Scan.Location, Scan.Detail, ScanSource" {
		t.Errorf("a message it has not: %v", err)
	}
	if _, err := TheMessage(fd); err == nil || !strings.Contains(err.Error(), "scans.proto defines several messages (Scan, ScanSource): name the one to write after a #, scans.proto#Scan") {
		t.Errorf("a file of several: %v", err)
	}
}

// Confluent's message indexes count the messages of each level, the map
// field's entry among them unless the schema is normalized.
func TestConfluentMessageIndexes(t *testing.T) {
	fd := compileScans(t).Main()
	for _, c := range []struct {
		name       string
		normalized bool
		want       []int
	}{
		{"Scan", false, []int{0}},
		{"ScanSource", false, []int{1}},
		{"Scan.Location", false, []int{0, 0}},
		{"Scan.Detail", false, []int{0, 2}},
		{"Scan.Detail", true, []int{0, 1}},
	} {
		m, err := MessageNamed(fd, c.name)
		if err != nil {
			t.Fatal(err)
		}
		got := Indexes(m, c.normalized)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s (normalized %v): %v, want %v", c.name, c.normalized, got, c.want)
		}
		back, err := AtIndexes(fd, got, c.normalized)
		if err != nil || back.FullName() != m.FullName() {
			t.Errorf("%s at %v: %v %v", c.name, got, back, err)
		}
	}
	if m, err := AtIndexes(fd, nil, false); err != nil || m.Name() != "Scan" {
		t.Errorf("no indexes are the first message: %v %v", m, err)
	}
	if _, err := AtIndexes(fd, []int{3}, false); err == nil {
		t.Error("indexes past the file's messages")
	}
}

// AsyncAPI's payload is the message no other message has a field of; of
// several, the one marked @RootNode.
func TestTheRootMessage(t *testing.T) {
	m, err := RootMessage(compileScans(t).Main())
	if err != nil || m.Name() != "ScanSource" {
		t.Errorf("marked: %v %v", m, err)
	}
	one := strings.Replace(scansProto, "@RootNode", "", 1)
	s, err := CompileSources(map[string]string{"scans.proto": one}, "scans.proto", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RootMessage(s.Main()); err == nil || !strings.Contains(err.Error(), "more than one root message (Scan, ScanSource)") {
		t.Errorf("two roots, none marked: %v", err)
	}
	single := `syntax = "proto3"; package p; message Scan { Location location = 1; } message Location { string depot = 1; }`
	s, err = CompileSources(map[string]string{"s.proto": single}, "s.proto", true)
	if err != nil {
		t.Fatal(err)
	}
	if m, err := RootMessage(s.Main()); err != nil || m.Name() != "Scan" {
		t.Errorf("the one no message has a field of: %v %v", m, err)
	}
}

// A message read from proto JSON is written back in the form the checks
// read: JSON names, default values, 64-bit integers as numbers.
func TestFromJSONAndBack(t *testing.T) {
	s := compileScans(t)
	md, err := MessageNamed(s.Main(), "Scan")
	if err != nil {
		t.Fatal(err)
	}
	m, err := FromJSON(md, []byte(`{"shipment_id":"SHP-4101","weightGrams":1200,"location":{"depot":"LEJ"},"scannedAt":"2027-03-14T09:30:00Z"}`), s.Types())
	if err != nil {
		t.Fatal(err)
	}
	b, err := MarshalJSON(m, s.Types())
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"shipmentId":"SHP-4101","weightGrams":1200,"location":{"depot":"LEJ"},"tags":{},"scannedAt":"2027-03-14T09:30:00Z"}`
	if string(b) != want {
		t.Errorf("got  %s\nwant %s", b, want)
	}
	if _, err := FromJSON(md, []byte(`{"shipmentId":"SHP-4101","weight":3}`), s.Types()); err == nil || !strings.Contains(err.Error(), "weight") {
		t.Errorf("a field it has not: %v", err)
	}
}
