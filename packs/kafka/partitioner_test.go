package kafka

import (
	"bytes"
	"strings"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Kafka's own cases for murmur2 (UtilsTest.testMurmur2), and every key
// partitioned as franz-go's Kafka-compatible partitioner does.
func TestDefaultPartitionIsJavas(t *testing.T) {
	for key, want := range map[string]int32{
		"21":                         -973932308,
		"foobar":                     -790332482,
		"a-little-bit-long-string":   -985981536,
		"a-little-bit-longer-string": -1486304829,
		"lkjh234lh9fiuh90y23oiuhsafujhadof229phr9h19h89h8": -58897971,
		"abc": 479470107,
	} {
		if got := int32(murmur2([]byte(key))); got != want {
			t.Errorf("murmur2(%q) = %d, want %d", key, got, want)
		}
	}
	kafkas := kgo.StickyKeyPartitioner(nil).ForTopic("depot-scans")
	for _, key := range []string{"LEJ", "LEJ|SHP-4101", "PX-4101", "", "a", "ab", "abc", "abcd", "abcde"} {
		for _, n := range []int{1, 3, 6, 12} {
			if got, want := DefaultPartition([]byte(key), n), kafkas.Partition(&kgo.Record{Key: []byte(key)}, n); got != want {
				t.Errorf("DefaultPartition(%q, %d) = %d, franz-go's %d", key, n, got, want)
			}
		}
	}
}

// A pack's partitioner runs for the Java class a topic client names; a class
// no pack registered fails the step with the ones that are.
func TestAProjectsPartitionerRunsForItsClass(t *testing.T) {
	const class = "com.parcels.kafka.BuildingPartitioner"
	RegisterPartitioner(class, func(_ string, key, _ []byte, partitions int) int {
		building, _, _ := bytes.Cut(key, []byte("|"))
		return DefaultPartition(building, partitions)
	})
	h := newHarness(t, "")
	h.offline("events")
	h.must("a depot-scans kafka topic client with the following properties:", []string{"producer.partitioner.class", class})
	tc := h.client("events", "depot-scans")
	if tc.producer.Partitioner != class {
		t.Fatalf("partitioner: %q", tc.producer.Partitioner)
	}
	p, err := kgoPartitioner(class)
	if err != nil {
		t.Fatal(err)
	}
	scans := p.ForTopic("depot-scans")
	for _, key := range []string{"LEJ|SHP-4101", "LEJ|SHP-4102", "HAM|SHP-4103"} {
		building, _, _ := strings.Cut(key, "|")
		if got, want := scans.Partition(&kgo.Record{Key: []byte(key)}, 6), DefaultPartition([]byte(building), 6); got != want {
			t.Errorf("%s: partition %d, want %d", key, got, want)
		}
	}
	h.fails("a parcel-events kafka topic client with the following properties:",
		"partitioner class com.parcels.kafka.ParcelPartitioner cannot run in axx: axx runs DefaultPartitioner, RoundRobinPartitioner, UniformStickyPartitioner and the classes the project's packs register ("+class,
		[]string{"producer.partitioner.class", "com.parcels.kafka.ParcelPartitioner"})
}
