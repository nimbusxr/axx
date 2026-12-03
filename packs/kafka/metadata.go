package kafka

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nimbusxr/axx/core"
)

// A record's metadata, as Java's ConsumerRecord names it, and the schema IDs
// of the Confluent wire format: what the metadata steps check, and the
// fields a drafted event's metadata can set.

// metadataField is a field of a record's metadata: what it is, and its value
// as JSON text for a record the consumer read.
type metadataField struct {
	Name  string
	Takes string
	value func(r *record, d *decoded) string
	// Draft says a drafted event can set it: the field is then the
	// ProducerRecord's.
	Draft string
}

var metadataFields = []metadataField{
	{
		Name: "topic", Takes: "the topic the record is on",
		value: func(r *record, _ *decoded) string { return strconv.Quote(r.Topic) },
	},
	{
		Name: "partition", Takes: "the partition the record is on, from 0",
		value: func(r *record, _ *decoded) string { return strconv.Itoa(int(r.Partition)) },
		Draft: "the partition the event is published to, from 0, in place of the one the producer's partitioner gives; a partition the topic has not fails the publish",
	},
	{
		Name: "offset", Takes: "the record's offset in its partition",
		value: func(r *record, _ *decoded) string { return strconv.FormatInt(r.Offset, 10) },
	},
	{
		Name: "timestamp", Takes: "the record's timestamp: a number of milliseconds since 1970, as Java's `timestamp()`, or a time as text, `2026-03-14T09:30:00Z`",
		value: func(r *record, _ *decoded) string { return strconv.FormatInt(r.Timestamp.UnixMilli(), 10) },
		Draft: "the event's timestamp, a number of milliseconds since 1970 or a time as text (`2026-03-14T09:30:00Z`), in place of the time it is published",
	},
	{
		Name: "timestampType", Takes: "`CreateTime`, the producer's timestamp, or `LogAppendTime`, the broker's",
		value: func(r *record, _ *decoded) string {
			switch r.Attrs.TimestampType() {
			case 0:
				return `"CreateTime"`
			case 1:
				return `"LogAppendTime"`
			}
			return `"NoTimestampType"`
		},
	},
	{
		Name: "leaderEpoch", Takes: "the epoch of the partition's leader that wrote the record, or null when the broker does not say",
		value: func(r *record, _ *decoded) string {
			if r.LeaderEpoch < 0 {
				return "null"
			}
			return strconv.Itoa(int(r.LeaderEpoch))
		},
	},
	{
		Name: "serializedKeySize", Takes: "the key's size in bytes, `-1` for a record without a key",
		value: func(r *record, _ *decoded) string { return sizeOf(r.Key) },
	},
	{
		Name: "serializedValueSize", Takes: "the value's size in bytes, `-1` for a record without a value (a tombstone)",
		value: func(r *record, _ *decoded) string { return sizeOf(r.Value) },
	},
	{
		Name: "keySchemaId", Takes: "the Schema Registry ID a Confluent key names, or null for a key in no schema",
		value: func(_ *record, d *decoded) string { return schemaIDText(d.KeySchemaID) },
	},
	{
		Name: "valueSchemaId", Takes: "the Schema Registry ID a Confluent value names, or null for a value in no schema",
		value: func(_ *record, d *decoded) string { return schemaIDText(d.SchemaID) },
	},
}

func sizeOf(b []byte) string {
	if b == nil {
		return "-1"
	}
	return strconv.Itoa(len(b))
}

func schemaIDText(id int) string {
	if id <= 0 {
		return "null"
	}
	return strconv.Itoa(id)
}

func metadataFieldNamed(name string) (metadataField, error) {
	for _, f := range metadataFields {
		if f.Name == name {
			return f, nil
		}
	}
	names := make([]string, len(metadataFields))
	best, cost := "", len(name)/2+1
	for i, f := range metadataFields {
		names[i] = f.Name
		if d := levenshtein(strings.ToLower(name), strings.ToLower(f.Name)); d < cost {
			best, cost = f.Name, d
		}
	}
	err := fmt.Errorf("a record's metadata has no %s: it has %s", name, strings.Join(names, ", "))
	if best != "" {
		err = fmt.Errorf("a record's metadata has no %s; did you mean %s? It has %s", name, best, strings.Join(names, ", "))
	}
	return metadataField{}, err
}

// metadataMatcher expects a field of a record's metadata to have a value.
type metadataMatcher struct {
	Field metadataField
	Raw   string
	v     core.Value
	// at is the time a timestamp given as text names.
	at *time.Time
}

// expansion expands the references of a value read from a metadata table:
// ${sys:name} and ${env:NAME}, after the value is read, so that a
// reference is text whatever it expands to (ADR 0014).
type expansion func(string) string

func readMetadataValue(name, value string, empty bool, expand expansion) (core.Value, error) {
	v, err := core.ParseValue(value, empty, false)
	if err != nil {
		return v, fmt.Errorf("%s: %w", name, err)
	}
	if expand != nil {
		if v, err = v.Expand(func(s string) (string, error) { return expand(s), nil }); err != nil {
			return v, fmt.Errorf("%s: %w", name, err)
		}
	}
	return v, nil
}

func newMetadataMatcher(name, value string, empty bool, expand expansion) (metadataMatcher, error) {
	f, err := metadataFieldNamed(name)
	if err != nil {
		return metadataMatcher{}, err
	}
	v, err := readMetadataValue(name, value, empty, expand)
	if err != nil {
		return metadataMatcher{}, err
	}
	m := metadataMatcher{Field: f, Raw: value, v: v}
	if f.Name == "timestamp" {
		if s, ok := v.Str(); ok {
			at, err := parseTime(s)
			if err != nil {
				return metadataMatcher{}, err
			}
			m.at = &at
		}
	}
	return m, nil
}

func (m metadataMatcher) String() string { return m.Field.Name + " == " + m.Raw }

// mismatch says why the record's metadata does not have the value, or "".
func (m metadataMatcher) mismatch(r *record, d *decoded) string {
	actual := m.Field.value(r, d)
	if m.at != nil {
		if r.Timestamp.UnixMilli() == m.at.UnixMilli() {
			return ""
		}
		return fmt.Sprintf("timestamp is %s (%s), expected %s", r.Timestamp.UTC().Format(time.RFC3339Nano), actual, m.Raw)
	}
	if m.v.Is(actual) {
		return ""
	}
	return fmt.Sprintf("%s is %s, expected %s", m.Field.Name, actual, m.Raw)
}

// parseTime reads a time as text: RFC 3339, with or without its fraction.
func parseTime(s string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(s))
	if err != nil && strings.Contains(s, "${") {
		return time.Time{}, fmt.Errorf("timestamp %q names a property that is not set: give it with -D, axx.yaml's properties, or a hook before axx run", s)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("timestamp %q is no time: write it as 2026-03-14T09:30:00Z, or as a number of milliseconds since 1970", s)
	}
	return at, nil
}

// setMetadata sets what a drafted event's metadata row names: its partition
// or its timestamp. The other fields are the broker's to give.
func setMetadata(ev *Event, t *core.Table, expand expansion) error {
	pairs, err := t.Pairs()
	if err != nil {
		return err
	}
	for _, p := range pairs {
		f, err := metadataFieldNamed(p.Key)
		if err != nil {
			return err
		}
		if f.Draft == "" {
			return fmt.Errorf("an event's %s is the broker's to give when it is published: a drafted event's metadata sets its partition and its timestamp", f.Name)
		}
		v, err := readMetadataValue(p.Key, p.Value, p.Null, expand)
		if err != nil {
			return err
		}
		switch f.Name {
		case "partition":
			_, text := v.Str()
			n, err := strconv.ParseInt(v.JSON(), 10, 32)
			if text || err != nil || n < 0 {
				return fmt.Errorf("partition is %s: it is a partition's number, from 0", p.Value)
			}
			part := int32(n)
			ev.Partition = &part
		case "timestamp":
			var at time.Time
			if s, ok := v.Str(); ok {
				if at, err = parseTime(s); err != nil {
					return err
				}
			} else {
				ms, err := strconv.ParseInt(v.JSON(), 10, 64)
				if err != nil {
					return fmt.Errorf("timestamp is %s: it is a number of milliseconds since 1970, or a time as text", p.Value)
				}
				at = time.UnixMilli(ms)
			}
			at = at.UTC()
			ev.Timestamp = &at
		}
	}
	return nil
}

// levenshtein is the edit distance of two words, for the nearest field.
func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// metadataTable documents the metadata steps' tables.
func metadataTable(draft bool) *core.TableDoc {
	var rows []core.TableRow
	for _, f := range metadataFields {
		switch {
		case draft && f.Draft != "":
			rows = append(rows, core.TableRow{Name: f.Name, Takes: f.Draft})
		case !draft:
			rows = append(rows, core.TableRow{Name: f.Name, Takes: f.Takes})
		}
	}
	note := "A row expects the field of the record's metadata to have the value, which means what it says: `2` is a number, `\"2\"` text."
	if draft {
		note = "A row sets the field of the event the publish step sends; the broker gives the others."
	}
	note += " A value may be a property, `${sys:name}` or `${env:NAME}`, which is text: a time, say, that a hook before `axx run` tells."
	return &core.TableDoc{Columns: []string{"field", "value"}, Rows: rows, Note: note, Values: core.JSONValues}
}
