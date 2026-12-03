// Package depots is the parcels project's own pack: the part of the depots'
// Java software that axx cannot run, in Go. axx loads it because it is
// listed in axx-packs.yaml.
package depots

import (
	"github.com/twmb/franz-go/pkg/sr"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/kafka"
)

// The depots' scales publish their weighings with the depot software's
// partitioner, com.parcels.kafka.BuildingPartitioner, which keeps each
// building's weighings on one partition, in order. A scenario that
// publishes a weighing as a scale does names that class, and this pack runs
// it: the Go counterpart of the Java class, which must partition as it does.
func init() {
	kafka.RegisterPartitioner("com.parcels.kafka.BuildingPartitioner", buildingPartition)
}

// buildingPartition is the partition of a weighing: its building's, hashed as
// Java's default partitioner hashes a key. The key is a WeighingKey message
// in the Confluent wire format, whose first field is the building.
func buildingPartition(_ string, key, _ []byte, partitions int) int {
	return kafka.DefaultPartition([]byte(building(key)), partitions)
}

// building reads the building of a WeighingKey: field 1, a string. A key it
// cannot read has none, and goes to the partition of the empty building.
func building(key []byte) string {
	var h sr.ConfluentHeader
	_, rest, err := h.DecodeID(key)
	if err != nil {
		return ""
	}
	_, body, err := h.DecodeIndex(rest, 8)
	if err != nil {
		return ""
	}
	for len(body) > 0 {
		num, typ, n := protowire.ConsumeTag(body)
		if n < 0 {
			return ""
		}
		body = body[n:]
		if num == 1 && typ == protowire.BytesType {
			v, _ := protowire.ConsumeBytes(body)
			return string(v)
		}
		if n = protowire.ConsumeFieldValue(num, typ, body); n < 0 {
			return ""
		}
		body = body[n:]
	}
	return ""
}

// Pack returns the pack. axx calls it once per run.
func Pack() core.Pack { return pack{} }

type pack struct{}

func (pack) Manifest() core.Manifest {
	return core.Manifest{
		Name: "depots",
		Doc:  "The depots' Java software that axx cannot run, in Go: the partitioner the depots' scales publish their weighings with (com.parcels.kafka.BuildingPartitioner).",
	}
}
