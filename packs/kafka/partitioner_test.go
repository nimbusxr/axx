package kafka

import (
	"bytes"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
	"weak"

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

// A refusing partitioner's reason, and a partition out of the topic's range,
// are kept for the record franz-go fails, given once, and say which class.
func TestAPartitionersRefusalSaysWhy(t *testing.T) {
	const refusing, plain = "com.parcels.kafka.PoolPartitioner", "com.parcels.kafka.SloppyPartitioner"
	RegisterRefusingPartitioner(refusing, func(_ string, key, _ []byte, partitions int) (int, error) {
		building, _, _ := bytes.Cut(key, []byte("|"))
		if string(building) != "LEJ" {
			return 0, fmt.Errorf("building %s has no pool", building)
		}
		return 1, nil
	})
	RegisterPartitioner(plain, func(string, []byte, []byte, int) int { return 9 })
	for _, tc := range []struct {
		class, key string
		want       int
		why        string
	}{
		{refusing, "LEJ|SHP-1", 1, ""},
		{refusing, "HAM|SHP-2", -1, "partitioner com.parcels.kafka.PoolPartitioner gave the record no partition: building HAM has no pool"},
		{plain, "HAM|SHP-3", -1, "partitioner com.parcels.kafka.SloppyPartitioner gave the record no partition: it gave partition 9, and the topic has 6 (0 to 5)"},
	} {
		p, err := kgoPartitioner(tc.class)
		if err != nil {
			t.Fatal(err)
		}
		r := &kgo.Record{Key: []byte(tc.key)}
		if got := p.ForTopic("depot-scans").Partition(r, 6); got != tc.want {
			t.Errorf("%s: partition %d, want %d", tc.key, got, tc.want)
		}
		why := PartitionRefusal(r)
		if (why == nil) != (tc.why == "") || (why != nil && why.Error() != tc.why) {
			t.Errorf("%s: refusal %v, want %q", tc.key, why, tc.why)
		}
		if again := PartitionRefusal(r); again != nil {
			t.Errorf("%s: refusal given twice: %v", tc.key, again)
		}
	}
}

// A reason nobody asks for goes with its record: a pack that produces with a
// client of its own and never asks keeps nothing of the records refused.
func TestARefusalNobodyAsksForGoesWithItsRecord(t *testing.T) {
	const class = "com.parcels.kafka.ClosedPartitioner"
	RegisterRefusingPartitioner(class, func(string, []byte, []byte, int) (int, error) {
		return 0, fmt.Errorf("the building is closed")
	})
	p, err := kgoPartitioner(class)
	if err != nil {
		t.Fatal(err)
	}
	key := refusedRecord(t, p)
	for deadline := time.Now().Add(30 * time.Second); ; {
		runtime.GC()
		if _, kept := refusals.Load(key); !kept {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the reason of a record that is gone is still kept")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// refusedRecord has a partitioner refuse a record nothing keeps, and returns
// what its reason is kept by.
//
//go:noinline
func refusedRecord(t *testing.T, p kgo.Partitioner) weak.Pointer[kgo.Record] {
	r := &kgo.Record{Key: []byte("HAM|SHP-5"), Value: make([]byte, 1<<16)}
	if got := p.ForTopic("depot-scans").Partition(r, 6); got != -1 {
		t.Fatalf("partition %d, want -1", got)
	}
	key := weak.Make(r)
	if _, kept := refusals.Load(key); !kept {
		t.Fatal("the reason of a refused record is not kept")
	}
	return key
}
