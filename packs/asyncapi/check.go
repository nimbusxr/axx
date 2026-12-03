package asyncapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"regexp"
	"slices"
	"strings"

	"github.com/iskorotkov/avro/v2"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/nimbusxr/axx/internal/avrojson"
	"github.com/nimbusxr/axx/internal/contract"
	"github.com/nimbusxr/axx/internal/protoload"
	"github.com/nimbusxr/axx/internal/schemadoc"
)

// finding is a way a message breaks its contract, keyed for levels.
type finding struct {
	key     string
	message string
}

// protocols are the AsyncAPI protocols each pack's messages travel over,
// by what the pack reports: a server of any of them serves the pack.
var protocols = map[string][]string{
	"kafka":        {"kafka", "kafka-secure"},
	"amqp":         {"amqp", "amqps"},
	"amqp1":        {"amqp1", "amqp", "amqps"},
	"mqtt":         {"mqtt", "mqtt5", "secure-mqtt", "mqtts", "ws", "wss"},
	"nats":         {"nats", "tls"},
	"sqs":          {"sqs"},
	"sns":          {"sns"},
	"googlepubsub": {"googlepubsub"},
	"servicebus":   {"amqp1", "amqp", "amqps", "servicebus", "azureservicebus"},
	"ws":           {"ws", "wss"},
	"http":         {"http", "https"},
}

// channelFor finds the channel of a message: the first of its addresses a
// channel over its protocol has.
func (s *spec) channelFor(m contract.Message) (*channel, *finding) {
	accept := protocols[m.Protocol]
	if accept == nil {
		accept = []string{m.Protocol}
	}
	var elsewhere []string
	for _, addr := range m.Addresses {
		for _, c := range s.channels {
			if !c.has(m.Protocol, addr) {
				continue
			}
			if len(c.protocols) == 0 || slices.ContainsFunc(c.protocols, func(p string) bool {
				return slices.Contains(accept, strings.ToLower(p))
			}) {
				return c, nil
			}
			elsewhere = append(elsewhere, c.id+" ("+strings.Join(c.protocols, ", ")+")")
		}
	}
	msg := fmt.Sprintf("%s has no channel with the address %s", s.source, quoteAll(m.Addresses))
	if len(elsewhere) > 0 {
		msg += fmt.Sprintf(" over %s; the channels %s are on other servers", m.Protocol, strings.Join(elsewhere, ", "))
	} else if near := s.nearest(m.Addresses[0]); near != "" {
		msg += "; the closest is " + near
	}
	return nil, &finding{key: "validation.channel.unknown", message: msg}
}

// has says a message to addr over protocol is the channel's: a Kafka record
// on the topic of the channel's Kafka binding, when it names one, or a
// message to its address.
func (c *channel) has(protocol, addr string) bool {
	if protocol == "kafka" && c.kafkaTopic != "" {
		return addr == c.kafkaTopic
	}
	return slices.ContainsFunc(c.res, func(re *regexp.Regexp) bool { return re.MatchString(addr) })
}

// nearest is the channel address closest to addr, for a hint.
func (s *spec) nearest(addr string) string {
	best, cost := "", len(addr)/2+1
	for _, c := range s.channels {
		if d := levenshtein(addr, c.address); d < cost {
			best, cost = c.address, d
		}
	}
	return best
}

func quoteAll(addrs []string) string {
	q := make([]string, len(addrs))
	for i, a := range addrs {
		q[i] = fmt.Sprintf("%q", a)
	}
	return strings.Join(q, " or ")
}

// check checks a message against the document: it must be on one of its
// channels and be one of that channel's messages. When the channel has
// several, the findings are those of the message it comes closest to.
func (s *spec) check(m contract.Message) []finding {
	c, f := s.channelFor(m)
	if f != nil {
		return []finding{*f}
	}
	var onChannel []finding
	if k := m.Kafka; k != nil && c.partitions > 0 && k.Partition >= int32(c.partitions) {
		onChannel = append(onChannel, finding{
			key:     "validation.message.partition",
			message: fmt.Sprintf("the record is on partition %d, and the %s channel's topic has %d partitions (0 to %d)", k.Partition, c.id, c.partitions, c.partitions-1),
		})
	}
	return append(onChannel, s.checkMessages(c, m)...)
}

// checkMessages checks a message against its channel's messages.
func (s *spec) checkMessages(c *channel, m contract.Message) []finding {
	msgs := c.messages
	if m.Name != "" {
		if named := slices.DeleteFunc(slices.Clone(msgs), func(msg *message) bool { return msg.name != m.Name }); len(named) > 0 {
			msgs = named
		}
	}
	if len(msgs) == 0 {
		return nil
	}
	var best []finding
	var bestMsg *message
	bestShared := -1
	keys := payloadKeys(m.Payload)
	for _, msg := range msgs {
		found := msg.check(m)
		if len(found) == 0 {
			return nil
		}
		// The closest message declares the most of the payload's
		// properties, then breaks the fewest rules.
		shared := msg.payload.declares(keys)
		if shared > bestShared || (shared == bestShared && len(found) < len(best)) {
			best, bestMsg, bestShared = found, msg, shared
		}
	}
	what := "the " + c.id + " channel's message"
	if len(msgs) > 1 {
		names := make([]string, len(msgs))
		for i, msg := range msgs {
			names[i] = msg.label()
		}
		what = fmt.Sprintf("the %s channel's messages (%s); it comes closest to %s", c.id, strings.Join(names, ", "), bestMsg.label())
	} else if bestMsg.name != "" {
		what = fmt.Sprintf("the %s message of the %s channel", bestMsg.name, c.id)
	}
	for i := range best {
		best[i].message = best[i].message + " (" + what + ")"
	}
	return best
}

// payloadKeys are the properties of a JSON object payload.
func payloadKeys(payload []byte) []string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(payload, &obj) != nil {
		return nil
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	return keys
}

// declares counts the keys the schema declares as its properties (or its
// Avro record's fields).
func (s *schema) declares(keys []string) int {
	if s == nil {
		return 0
	}
	raw, _ := s.raw.(map[string]any)
	declared := map[string]bool{}
	props, _ := raw["properties"].(map[string]any)
	for k := range props {
		declared[k] = true
	}
	fields, _ := raw["fields"].([]any)
	for _, f := range fields {
		if fm, ok := f.(map[string]any); ok {
			if name, ok := fm["name"].(string); ok {
				declared[name] = true
			}
		}
	}
	if s.md != nil {
		fs := s.md.Fields()
		for i := range fs.Len() {
			declared[fs.Get(i).JSONName()], declared[string(fs.Get(i).Name())] = true, true
		}
	}
	n := 0
	for _, k := range keys {
		if declared[k] {
			n++
		}
	}
	return n
}

func (msg *message) label() string {
	if msg.name == "" {
		return "an unnamed message"
	}
	return msg.name
}

// check checks a message against one of a channel's messages.
func (msg *message) check(m contract.Message) []finding {
	if msg.contentType != "" && m.ContentType != "" && !sameMediaType(msg.contentType, m.ContentType) {
		// A payload of another type cannot be read by the message's schema.
		return []finding{{
			key:     "validation.message.contentType",
			message: fmt.Sprintf("the content type is %q, not %q", m.ContentType, msg.contentType),
		}}
	}
	var out []finding
	if msg.payload != nil && !m.NoPayload {
		out = append(out, msg.payload.check("payload", m.Payload, firstOf(m.ContentType, msg.contentType))...)
	}
	if msg.headers != nil && msg.headers.json != nil {
		out = append(out, msg.headers.checkValue("headers", msg.headers.headerValues(m.Headers))...)
	}
	if m.Protocol == "kafka" {
		out = append(out, msg.checkKafka(m)...)
	}
	return out
}

// checkKafka checks what a message's Kafka binding says of a record: its
// key's schema, and where it names its schema.
func (msg *message) checkKafka(m contract.Message) []finding {
	var out []finding
	if msg.key != nil {
		out = append(out, msg.key.checkKey(m.Key)...)
	}
	if k := m.Kafka; k != nil && !m.NoPayload {
		switch {
		case msg.schemaIDLocation == "payload" && k.ValueSchemaID == 0:
			out = append(out, finding{
				key:     "validation.message.schemaIdLocation",
				message: "the record's value names no schema ID, and the message's Kafka binding says it names one in its payload (schemaIdLocation: payload): write it with a Schema Registry serializer",
			})
		case msg.schemaIDLocation == "header" && k.ValueSchemaID != 0:
			out = append(out, finding{
				key:     "validation.message.schemaIdLocation",
				message: fmt.Sprintf("the record's value names schema %d in its payload, and the message's Kafka binding says it names its schema in a header (schemaIdLocation: header)", k.ValueSchemaID),
			})
		}
	}
	return out
}

// checkKey checks a record's key against the key schema of a Kafka
// binding. A key is text, a string, when the schema says it is one, or says
// no type and the key is no JSON; otherwise it is JSON, as a key in a
// schema is (a null key is null).
func (s *schema) checkKey(key *string) []finding {
	var text []byte
	switch {
	case key == nil:
		text = []byte("null")
	case s.takesText(), !s.typed() && !json.Valid([]byte(*key)):
		text, _ = json.Marshal(*key)
	default:
		text = []byte(*key)
	}
	switch s.format {
	case "avro":
		return s.checkAvro("key", text)
	case "protobuf":
		return s.checkProto("key", text)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(text))
	if err != nil {
		return []finding{{key: "validation.message.key.format", message: fmt.Sprintf("the key is not JSON, and its schema is not of text: %v", err)}}
	}
	return s.checkValue("key", v)
}

// typed says a JSON schema gives a type; an Avro schema always does.
func (s *schema) typed() bool {
	raw, _ := s.raw.(map[string]any)
	return s.format == "avro" || raw["type"] != nil
}

// takesText says a key schema is of text: a JSON schema whose type is, or
// may be, string, or Avro's string.
func (s *schema) takesText() bool {
	if s.format == "avro" {
		return s.avro.Type() == avro.String
	}
	raw, _ := s.raw.(map[string]any)
	switch t := raw["type"].(type) {
	case string:
		return t == "string"
	case []any:
		return slices.Contains(t, any("string"))
	}
	return false
}

func firstOf(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func sameMediaType(a, b string) bool {
	ma, _, errA := mime.ParseMediaType(a)
	mb, _, errB := mime.ParseMediaType(b)
	if errA != nil || errB != nil {
		return strings.EqualFold(a, b)
	}
	return ma == mb
}

// check reads a payload by its content type and checks it.
func (s *schema) check(part string, payload []byte, contentType string) []finding {
	switch s.format {
	case "avro":
		return s.checkAvro(part, payload)
	case "protobuf":
		return s.checkProto(part, payload)
	}
	v, err := instance(payload, contentType)
	if err != nil {
		return []finding{{key: "validation.message." + part + ".format", message: fmt.Sprintf("the %s is not %s: %v", part, err.kind, err.err)}}
	}
	return s.checkValue(part, v)
}

type readError struct {
	kind string
	err  error
}

// instance reads a payload as JSON or YAML, when its content type says so
// or it has none; any other payload is text.
func instance(payload []byte, contentType string) (any, *readError) {
	mt, _, _ := mime.ParseMediaType(contentType)
	switch {
	case mt == "" || mt == "application/json" || strings.HasSuffix(mt, "+json"):
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
		if err != nil {
			return nil, &readError{"JSON", err}
		}
		return v, nil
	case mt == "application/yaml" || mt == "application/x-yaml" || mt == "text/yaml" || strings.HasSuffix(mt, "+yaml"):
		v, err := schemadoc.Decode(payload)
		if err != nil {
			return nil, &readError{"YAML", err}
		}
		return v, nil
	}
	return string(payload), nil
}

// checkValue validates a value against a JSON Schema.
func (s *schema) checkValue(part string, v any) []finding {
	var out []finding
	for _, f := range schemadoc.Validate(s.json, v, "validation.message."+part+".schema", part) {
		out = append(out, finding{key: f.Key, message: f.Message})
	}
	return out
}

// headerValues is the object a message's headers are checked as: a header
// the schema says is not a string is read as JSON.
func (s *schema) headerValues(headers map[string]string) map[string]any {
	props, _ := s.raw.(map[string]any)
	props, _ = props["properties"].(map[string]any)
	out := make(map[string]any, len(headers))
	for name, value := range headers {
		out[name] = value
		p, _ := props[name].(map[string]any)
		if t, ok := p["type"].(string); ok && t != "string" {
			if v, err := jsonschema.UnmarshalJSON(strings.NewReader(value)); err == nil {
				out[name] = v
			}
		}
	}
	return out
}

// checkProto checks a payload in proto JSON against the schema's message:
// its fields, by their JSON names or their own, and their values' types.
func (s *schema) checkProto(part string, payload []byte) []finding {
	if !json.Valid(payload) {
		return []finding{{key: "validation.message." + part + ".format", message: fmt.Sprintf("the %s is not JSON", part)}}
	}
	if _, err := protoload.FromJSON(s.md, payload, s.proto.Types()); err != nil {
		return []finding{{key: "validation.message." + part + ".schema.protobuf", message: fmt.Sprintf("%s is no %s: %v", part, s.md.FullName(), err)}}
	}
	return nil
}

// checkAvro checks a payload in Avro's JSON encoding against the schema.
func (s *schema) checkAvro(part string, payload []byte) []finding {
	if _, err := avrojson.Decode(s.avro, payload, avrojson.Options{LenientUnions: true}); err != nil {
		var ae *avrojson.Error
		if errors.As(err, &ae) {
			return []finding{{key: "validation.message." + part + ".schema.avro", message: fmt.Sprintf("%s %s: %s", part, ae.Path, ae.Msg)}}
		}
		return []finding{{key: "validation.message." + part + ".format", message: fmt.Sprintf("the %s is not JSON: %v", part, err)}}
	}
	return nil
}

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
