package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sr"
	"google.golang.org/protobuf/encoding/protowire"
)

// Two more topics:
//
//   - parcel-state, compacted: each parcel's current state, keyed by its
//     reference, as JSON in the Confluent wire format (JSON Schema
//     ParcelState). A cancelled parcel's key gets a tombstone, which
//     deletes it from the topic.
//   - depot-weighings: the depots' scales weigh every parcel that passes
//     them, and publish a ParcelWeighed message (Protobuf) keyed by a
//     WeighingKey of the depot's building and the parcel's reference. The
//     depots' software partitions them by building, so a building's
//     weighings are read in order. The service records each as a WEIGHED
//     scan with the weighing's ID, at the time the scale weighed the
//     parcel: the record's timestamp, which the scale sets.
const parcelStateSchema = `{"$schema":"http://json-schema.org/draft-07/schema#","title":"ParcelState","type":"object",` +
	`"required":["reference","state"],"additionalProperties":false,` +
	`"properties":{"reference":{"type":"string"},"state":{"type":"string","enum":["REGISTERED"]},"serviceLevel":{"type":"string"}}}`

type parcelState struct {
	Reference    string `json:"reference"`
	State        string `json:"state"`
	ServiceLevel string `json:"serviceLevel"`
}

// stateEvents is what the admin command needs of Kafka: a producer of the
// parcel-state topic, whose tombstones delete the state of the parcels it
// cancels.
func stateEvents(cfg config) (*events, error) {
	producer, err := kgo.NewClient(
		kgo.SeedBrokers(cfg.KafkaBrokers...),
		kgo.ProducerLinger(0),
		kgo.RequiredAcks(kgo.AllISRAcks()),
	)
	if err != nil {
		return nil, err
	}
	return &events{producer: producer, brokers: cfg.KafkaBrokers, stateTopic: cfg.StateTopic}, nil
}

// publishState publishes a registered parcel's state.
func (e *events) publishState(ctx context.Context, p *Parcel) error {
	body, err := json.Marshal(parcelState{Reference: p.Reference, State: "REGISTERED", ServiceLevel: p.ServiceLevel})
	if err != nil {
		return err
	}
	var h sr.ConfluentHeader
	value, err := h.AppendEncode(nil, e.stateSchemaID, nil)
	if err != nil {
		return err
	}
	return e.produce(ctx, &kgo.Record{Topic: e.stateTopic, Key: []byte(p.Reference), Value: append(value, body...)})
}

// publishStateDeleted publishes a tombstone for a cancelled parcel: no value,
// which deletes its key from the compacted topic.
func (e *events) publishStateDeleted(ctx context.Context, reference string) error {
	return e.produce(ctx, &kgo.Record{Topic: e.stateTopic, Key: []byte(reference)})
}

func (e *events) produce(ctx context.Context, rec *kgo.Record) error {
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return e.producer.ProduceSync(pctx, rec).FirstErr()
}

// consumeWeighings records every weighing of the depots' scales until ctx
// ends. Records that cannot be read are logged and skipped.
func (e *events) consumeWeighings(ctx context.Context, rec *recorder) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(e.brokers...),
		kgo.ConsumerGroup("parcels-weighings"),
		kgo.ConsumeTopics(e.weighingsTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		e.log.Error("weighing consumer", "err", err)
		return
	}
	defer cl.Close()
	for {
		fetches := cl.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		fetches.EachError(func(topic string, _ int32, err error) {
			e.log.Warn("reading weighings failed", "topic", topic, "err", err)
		})
		fetches.EachRecord(func(r *kgo.Record) {
			err := e.recordWeighing(ctx, rec, r)
			if err != nil {
				e.log.Warn("weighing skipped", "partition", r.Partition, "offset", r.Offset, "err", err)
			}
		})
	}
}

func (e *events) recordWeighing(ctx context.Context, rec *recorder, r *kgo.Record) error {
	key, err := protoMessage(r.Key, 1) // WeighingKey, the file's second message
	if err != nil {
		return fmt.Errorf("the key: %w", err)
	}
	value, err := protoMessage(r.Value, 0) // ParcelWeighed, its first
	if err != nil {
		return fmt.Errorf("the value: %w", err)
	}
	building, reference := key.text(1), key.text(2)
	if reference == "" {
		return errors.New("the key names no parcel")
	}
	if value.text(3) == "" {
		return errors.New("the weighing has no ID")
	}
	s := scan{ScanID: value.text(3), Status: "WEIGHED", Location: building, ScannedAt: r.Timestamp.UTC()}
	return rec.record(ctx, reference, s, "depot-scale", nil)
}

// protoFields are the fields of a Protobuf message the service reads: its
// strings and its integers, by number.
type protoFields map[protowire.Number]any

func (f protoFields) text(n protowire.Number) string { s, _ := f[n].(string); return s }

// protoMessage reads a Protobuf record in the Confluent wire format, which
// must be the file's message at index.
func protoMessage(b []byte, index int) (protoFields, error) {
	var h sr.ConfluentHeader
	_, rest, err := h.DecodeID(b)
	if err != nil {
		return nil, err
	}
	indexes, body, err := h.DecodeIndex(rest, 8)
	if err != nil {
		return nil, err
	}
	if len(indexes) != 1 || indexes[0] != index {
		return nil, fmt.Errorf("it is the message at %v, not %d", indexes, index)
	}
	out := protoFields{}
	for len(body) > 0 {
		num, typ, n := protowire.ConsumeTag(body)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		body = body[n:]
		switch typ {
		case protowire.BytesType:
			v, n := protowire.ConsumeBytes(body)
			if n < 0 {
				return nil, protowire.ParseError(n)
			}
			out[num], body = string(v), body[n:]
		case protowire.VarintType:
			v, n := protowire.ConsumeVarint(body)
			if n < 0 {
				return nil, protowire.ParseError(n)
			}
			out[num], body = v, body[n:]
		default:
			n := protowire.ConsumeFieldValue(num, typ, body)
			if n < 0 {
				return nil, protowire.ParseError(n)
			}
			body = body[n:]
		}
	}
	return out, nil
}
