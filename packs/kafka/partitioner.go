package kafka

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"weak"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Partitioner picks the partition of a record the publish steps send: from
// its topic, its key and its value as their serializers wrote them (nil for
// none), and the number of partitions the topic has. It returns a partition
// from 0 to partitions-1: any other number fails the publish. It is the Go
// counterpart of a Java partitioner's partition(topic, key, keyBytes, value,
// valueBytes, cluster), and must give the same partition for the same record
// as the Java class it stands for.
type Partitioner func(topic string, key, value []byte, partitions int) int

// RefusingPartitioner is a Partitioner that can refuse a record, as a Java
// partitioner throws: a key of a building that has no partitions, say. The
// publish then fails with its error, which says why, where a Partitioner
// can only give a partition the topic has not.
type RefusingPartitioner func(topic string, key, value []byte, partitions int) (int, error)

var partitionerRegistry = struct {
	sync.Mutex
	byClass map[string]RefusingPartitioner
}{byClass: map[string]RefusingPartitioner{}}

// RegisterPartitioner makes p the partitioner a topic client runs for the
// Java class a `producer.partitioner.class` row names, which axx cannot run
// itself: a project's pack registers its Go counterpart of the class its
// services use (com.parcels.kafka.BuildingPartitioner). A class registered
// again replaces the partitioner it had.
func RegisterPartitioner(class string, p Partitioner) {
	if p == nil {
		panic("kafka.RegisterPartitioner needs a class name and a partitioner")
	}
	register("kafka.RegisterPartitioner", class, func(topic string, key, value []byte, partitions int) (int, error) {
		return p(topic, key, value, partitions), nil
	})
}

// RegisterRefusingPartitioner is RegisterPartitioner for a partitioner that
// can refuse a record: the publish fails with the error it returns.
func RegisterRefusingPartitioner(class string, p RefusingPartitioner) {
	if p == nil {
		panic("kafka.RegisterRefusingPartitioner needs a class name and a partitioner")
	}
	register("kafka.RegisterRefusingPartitioner", class, p)
}

func register(fn, class string, p RefusingPartitioner) {
	class = strings.TrimSpace(class)
	if class == "" {
		panic(fn + " needs a class name and a partitioner")
	}
	partitionerRegistry.Lock()
	defer partitionerRegistry.Unlock()
	partitionerRegistry.byClass[class] = p
}

// registeredPartitioner returns the partitioner registered for a class.
func registeredPartitioner(class string) (RefusingPartitioner, bool) {
	partitionerRegistry.Lock()
	defer partitionerRegistry.Unlock()
	p, ok := partitionerRegistry.byClass[class]
	return p, ok
}

// registeredClasses are the classes packs registered partitioners for, sorted.
func registeredClasses() []string {
	partitionerRegistry.Lock()
	defer partitionerRegistry.Unlock()
	out := make([]string, 0, len(partitionerRegistry.byClass))
	for c := range partitionerRegistry.byClass {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// DefaultPartition is the partition Java's DefaultPartitioner gives a record
// with this key: the key's murmur2 hash, made positive, modulo the number of
// partitions (Utils.toPositive(Utils.murmur2(keyBytes)) % numPartitions). A
// partitioner that partitions by a part of the key hashes that part with it.
func DefaultPartition(key []byte, partitions int) int {
	if partitions <= 0 {
		return 0
	}
	return int(murmur2(key)&0x7fffffff) % partitions
}

// murmur2 is Kafka's murmur2 hash of a key (Utils.murmur2).
func murmur2(b []byte) uint32 {
	const (
		seed uint32 = 0x9747b28c
		m    uint32 = 0x5bd1e995
		r           = 24
	)
	h := seed ^ uint32(len(b))
	for len(b) >= 4 {
		k := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
		b = b[4:]
		k *= m
		k ^= k >> r
		k *= m
		h *= m
		h ^= k
	}
	switch len(b) {
	case 3:
		h ^= uint32(b[2]) << 16
		fallthrough
	case 2:
		h ^= uint32(b[1]) << 8
		fallthrough
	case 1:
		h ^= uint32(b[0])
		h *= m
	}
	h ^= h >> 13
	h *= m
	h ^= h >> 15
	return h
}

// refusals are the reasons registered partitioners gave for the records they
// gave no partition, each until the publish that produced its record asks for
// it or the record is gone: a reason nobody asks for keeps nothing of its
// record.
var refusals sync.Map // weak.Pointer[kgo.Record] → error

// refuse keeps why a partitioner gave a record no partition.
func refuse(r *kgo.Record, why error) {
	key := weak.Make(r)
	refusals.Store(key, why)
	runtime.AddCleanup(r, func(key weak.Pointer[kgo.Record]) { refusals.Delete(key) }, key)
}

// PartitionRefusal is why the registered partitioner of a record's producer
// gave it no partition, or nil: its RefusingPartitioner's error, or the
// partition out of the topic's range a Partitioner gave. franz-go fails such
// a record with an error of its own that says neither; a pack that produces
// with Service.Producer asks for the reason once the record has failed, as
// the publish steps do. It is given once.
func PartitionRefusal(r *kgo.Record) error {
	if r == nil {
		return nil
	}
	if why, ok := refusals.LoadAndDelete(weak.Make(r)); ok {
		return why.(error)
	}
	return nil
}

// kgoPartitioner runs a registered partitioner for a class as franz-go's.
func kgoPartitioner(class string) (kgo.Partitioner, error) {
	p, ok := registeredPartitioner(class)
	if !ok {
		return nil, unknownPartitioner(class)
	}
	return kgo.BasicConsistentPartitioner(func(topic string) func(*kgo.Record, int) int {
		return func(r *kgo.Record, n int) int {
			got, err := p(topic, r.Key, r.Value, n)
			if err == nil && (got < 0 || got >= n) {
				err = fmt.Errorf("it gave partition %d, and the topic has %d (0 to %d)", got, n, n-1)
			}
			if err != nil {
				refuse(r, fmt.Errorf("partitioner %s gave the record no partition: %w", class, err))
				return -1
			}
			return got
		}
	}), nil
}

// unknownPartitioner says a class has no partitioner axx can run, and which
// it has.
func unknownPartitioner(class string) error {
	msg := fmt.Sprintf("partitioner class %s cannot run in axx: axx runs DefaultPartitioner, RoundRobinPartitioner, UniformStickyPartitioner", class)
	if own := registeredClasses(); len(own) > 0 {
		msg += " and the classes the project's packs register (" + strings.Join(own, ", ") + ")"
	} else {
		msg += "; a project's pack runs another with kafka.RegisterPartitioner, its Go counterpart"
	}
	return fmt.Errorf("%s", msg)
}
