//go:build integration

package kafka

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sr"

	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	"github.com/nimbusxr/axx/packs/asyncapi"
)

// confluent runs a command of Confluent's in the registry's container, and
// says what it printed.
func confluent(t *testing.T, c testcontainers.Container, script string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	code, out, err := c.Exec(ctx, []string{"sh", "-c", script}, tcexec.Multiplexed())
	said, _ := io.ReadAll(out)
	if err != nil || code != 0 {
		t.Fatalf("%s: exit %d, %v\n%s", script, code, err, said)
	}
	return string(said)
}

// printed is what Confluent's console consumers print of records, past the
// JVM's warnings about its class path.
func printed(out string) string {
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "SLF4J:") && !strings.HasPrefix(l, "Processed a total") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

const consumerFlags = " --bootstrap-server kafka:9094 --from-beginning --max-messages 1 --timeout-ms 60000 --property schema.registry.url=http://localhost:8081"

// What axx writes in JSON Schema and Protobuf, Confluent's own (Java)
// consumers read, and what their producers write, axx reads: with the
// Schema Registry of Confluent Platform 7.9, its references, and the
// well-known types it knows.
func TestSchemasAgainstConfluentsTools(t *testing.T) {
	brokers, registryURL, registry := startCluster(t)
	ctx := context.Background()
	adm, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatal(err)
	}
	defer adm.Close()
	if _, err := kadm.NewClient(adm).CreateTopic(ctx, 6, 1, nil, "depot-scans"); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, `{"timeout": "60s"}`)
	h.file("schemas/scans.proto", scansProtoFile)
	h.file("schemas/parcels/common/v1/depot.proto", depotProtoFile)
	h.file("schemas/parcel-state.json", `{"$schema":"http://json-schema.org/draft-07/schema#","title":"ParcelState","type":"object",
	  "required":["state"],"properties":{"state":{"type":"string","enum":["REGISTERED","DELIVERED"]},"shipmentId":{"type":"string"}}}`)
	h.must("the events kafka service with the following properties:", []string{"brokers", brokers})
	h.must("the other kafka service with the following properties:", []string{"brokers", brokers})
	cl, _ := sr.NewClient(sr.URLs(registryURL))

	// Protobuf, axx to Java.
	{
		h.must("a depot-scans kafka topic client with the following properties:",
			[]string{"producer.value.serializer", protobufSerializer}, []string{"producer.key.serializer", protobufSerializer},
			[]string{"producer.schema.registry.url", registryURL},
			[]string{"consumer.value.deserializer", protobufDeserializer}, []string{"consumer.key.deserializer", protobufDeserializer},
			[]string{"consumer.schema.registry.url", registryURL})
		h.must("a depot-scans kafka event")
		h.must("the depot-scans kafka event key schema is schemas/scans.proto#ScanKey")
		h.must("the depot-scans kafka event key properties are:", []string{"building", "LEJ"}, []string{"shipmentId", "SHP-4101"})
		h.file("scan.json", `{"shipmentId":"SHP-4101","weightGrams":1200,"depot":{"code":"LEJ"},"scannedAt":"2027-03-14T09:30:00Z","damages":[{"note":"torn"}]}`)
		h.must("the depot-scans kafka event payload is a scan.json resource")
		h.must("the depot-scans kafka event metadata is:", []string{"partition", "4"}, []string{"timestamp", "2026-03-14T09:30:00Z"})
		h.must("the depot-scans kafka event is published using schema schemas/scans.proto#ShipmentScanned")

		subjects, err := cl.Subjects(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join(subjects, ",")
		if !strings.Contains(got, "parcels/common/v1/depot.proto") || !strings.Contains(got, "depot-scans-value") || !strings.Contains(got, "depot-scans-key") ||
			strings.Contains(got, "google/protobuf") {
			t.Errorf("subjects: %s", got)
		}
		out := printed(confluent(t, registry, "kafka-protobuf-console-consumer"+consumerFlags+" --topic depot-scans --property print.key=true "+
			"--property key.deserializer=io.confluent.kafka.serializers.protobuf.KafkaProtobufDeserializer --property key.deserializer.schema.registry.url=http://localhost:8081"))
		// The key is printed in Protobuf's text form, the value as JSON (an int64 as text, as JsonFormat writes it).
		for _, want := range []string{`building: "LEJ"`, `shipment_id: "SHP-4101"`, `"shipmentId":"SHP-4101"`, `"weightGrams":"1200"`, `"code":"LEJ"`, `"scannedAt":"2027-03-14T09:30:00Z"`, `"note":"torn"`} {
			if !strings.Contains(out, want) {
				t.Errorf("Confluent's consumer printed no %s:\n%s", want, out)
			}
		}
		h.must("the depot-scans kafka event named scanned key properties are:", []string{"building", "LEJ"}, []string{"shipmentId", "SHP-4101"})
		h.must("the depot-scans kafka event named scanned payload properties are:", []string{"$.weightGrams", "1200"}, []string{"$.damages[0].note", "torn"})
		h.must("the depot-scans kafka event named scanned metadata is:",
			[]string{"topic", "depot-scans"}, []string{"partition", "4"}, []string{"timestamp", "2026-03-14T09:30:00Z"}, []string{"timestampType", "CreateTime"})
	}

	// Protobuf, Java to axx.
	{
		confluent(t, registry, `echo '{"shipmentId":"SHP-4102","weightGrams":"950"}' | kafka-protobuf-console-producer --bootstrap-server kafka:9094 --topic java-scans `+
			`--property schema.registry.url=http://localhost:8081 `+
			`--property value.schema='syntax = "proto3"; package parcels.java.v1; message JavaScan { string shipment_id = 1; int64 weight_grams = 2; }'`)
		h.must("a java-scans kafka topic client with the following properties:",
			[]string{"consumer.value.deserializer", protobufDeserializer}, []string{"consumer.schema.registry.url", registryURL})
		h.must("the java-scans kafka event named java payload properties are:", []string{"$.shipmentId", "SHP-4102"}, []string{"$.weightGrams", "950"})

		// The schema Java registered, in a file of its own layout: a lookup finds it.
		h.file("schemas/java-scan.proto", "syntax = \"proto3\";\n\n// A scan, as the Java service registered it.\npackage parcels.java.v1;\n\nmessage JavaScan {\n  string shipment_id = 1;\n  int64 weight_grams = 2;\n}\n")
		h.must("a java-scans kafka topic client on the other kafka service with the following properties:",
			[]string{"producer.value.serializer", protobufSerializer}, []string{"producer.schema.registry.url", registryURL},
			[]string{"producer.auto.register.schemas", "false"})
		h.must("a java-scans kafka event on other kafka service")
		h.file("java-scan.json", `{"shipmentId":"SHP-4103","weightGrams":700}`)
		h.must("the java-scans kafka event payload is a java-scan.json resource on the other kafka service")
		h.must("the java-scans kafka event is published using schema schemas/java-scan.proto on the other kafka service")
	}

	// JSON Schema, both ways.
	{
		h.must("a parcel-state kafka topic client with the following properties:",
			[]string{"producer.value.serializer", jsonSchemaSerializer}, []string{"producer.key.serializer", jsonSchemaSerializer},
			[]string{"producer.schema.registry.url", registryURL}, []string{"producer.json.fail.invalid.schema", "true"},
			[]string{"consumer.value.deserializer", jsonSchemaDeserializer}, []string{"consumer.key.deserializer", jsonSchemaDeserializer},
			[]string{"consumer.schema.registry.url", registryURL})
		h.must("a parcel-state kafka event")
		h.must("the parcel-state kafka event key is LEJ|SHP-4101")
		h.file("state.json", `{"state": "DELIVERED", "shipmentId": "SHP-4101"}`)
		h.must("the parcel-state kafka event payload is a state.json resource")
		h.must("the parcel-state kafka event is published using schema schemas/parcel-state.json")
		out := printed(confluent(t, registry, "kafka-json-schema-console-consumer"+consumerFlags+" --topic parcel-state --property print.key=true "+
			"--property key.deserializer=io.confluent.kafka.serializers.json.KafkaJsonSchemaDeserializer --property key.deserializer.schema.registry.url=http://localhost:8081"))
		// The key, a JSON string, is printed as the String it is read as.
		if !strings.Contains(out, "LEJ|SHP-4101\t{") || !strings.Contains(out, `"state":"DELIVERED"`) {
			t.Errorf("Confluent's consumer printed:\n%s", out)
		}
		h.file("lost.json", `{"state": "LOST"}`)
		h.must("a 2nd ordered parcel-state kafka event")
		h.must("the 2nd ordered parcel-state kafka event payload is a lost.json resource")
		h.fails("the 2nd ordered parcel-state kafka event is published using schema schemas/parcel-state.json", "json.fail.invalid.schema")

		confluent(t, registry, `echo '{"state":"REGISTERED","shipmentId":"SHP-4105"}' | kafka-json-schema-console-producer --bootstrap-server kafka:9094 --topic java-state `+
			`--property schema.registry.url=http://localhost:8081 `+
			`--property value.schema='{"title":"ParcelState","type":"object","properties":{"state":{"type":"string"},"shipmentId":{"type":"string"}}}'`)
		h.must("a java-state kafka topic client with the following properties:",
			[]string{"consumer.value.deserializer", jsonSchemaDeserializer}, []string{"consumer.schema.registry.url", registryURL})
		h.must("the java-state kafka event named java payload properties are:", []string{"$.state", "REGISTERED"}, []string{"$.shipmentId", "SHP-4105"})
	}

	// a project's partitioner, and tombstones.
	{
		const class = "com.parcels.kafka.BuildingPartitioner"
		RegisterPartitioner(class, func(_ string, key, _ []byte, partitions int) int {
			building, _, _ := bytes.Cut(key, []byte("|"))
			return DefaultPartition(building, partitions)
		})
		// The topic is there before its client: a topic client reads its
		// topic from the moment it is there, and this broker makes a topic
		// someone asks for, with one partition, so a client that came first
		// would at times make it before the six partitions were asked for.
		if _, err := kadm.NewClient(adm).CreateTopic(ctx, 6, 1, nil, "building-scans"); err != nil {
			t.Fatal(err)
		}
		h.must("a building-scans kafka topic client with the following properties:", []string{"producer.partitioner.class", class})
		h.must("a building-scans kafka event")
		h.must("the building-scans kafka event key is HAM|SHP-4106")
		h.must("the building-scans kafka event is published")
		want := DefaultPartition([]byte("HAM"), 6)
		h.must("the building-scans kafka event named ham key is HAM|SHP-4106")
		h.must("the building-scans kafka event named ham metadata is:", []string{"partition", strconv.Itoa(want)})

		h.must("a 2nd ordered building-scans kafka event")
		h.must("the 2nd ordered building-scans kafka event key is HAM|SHP-4106")
		h.must("the 2nd ordered building-scans kafka event payload is null")
		h.must("the 2nd ordered building-scans kafka event is published")
		h.must("the building-scans kafka event named deleted key is HAM|SHP-4106")
		h.must("the building-scans kafka event named deleted metadata is:", []string{"serializedValueSize", "-1"}, []string{"partition", strconv.Itoa(want)})

		// A partitioner that refuses a record fails the publish with its reason.
		const pools = "com.parcels.kafka.PoolPartitioner"
		RegisterRefusingPartitioner(pools, func(_ string, key, _ []byte, partitions int) (int, error) {
			building, _, _ := bytes.Cut(key, []byte("|"))
			return 0, fmt.Errorf("building %s has no pool: the buildings are LEJ, MUC", building)
		})
		if _, err := kadm.NewClient(adm).CreateTopic(ctx, 6, 1, nil, "pooled-scans"); err != nil {
			t.Fatal(err)
		}
		h.must("a pooled-scans kafka topic client with the following properties:", []string{"producer.partitioner.class", pools})
		h.must("a pooled-scans kafka event")
		h.must("the pooled-scans kafka event key is HAM|SHP-4108")
		h.fails("the pooled-scans kafka event is published",
			"publishing the pooled-scans kafka event: partitioner com.parcels.kafka.PoolPartitioner gave the record no partition: building HAM has no pool: the buildings are LEJ, MUC")
	}

	t.Run("the contract", func(t *testing.T) {
		c := cloudtest.NewWith(t, map[string]any{"kafka": map[string]any{"timeout": "30s"}}, asyncapi.Pack(), Pack())
		c.Start(c.Plan())
		c.File("asyncapi.yaml", scansContract)
		c.File("scan.json", `{"shipmentId":"SHP-4107","weightGrams":800}`)
		c.File("schemas/scans.proto", scansProtoFile)
		c.File("schemas/parcels/common/v1/depot.proto", depotProtoFile)
		c.OK("the events kafka service with the following properties:", [][]string{{"brokers", brokers}, {"asyncapi", "asyncapi.yaml"}})
		c.OK("a depot-scans kafka topic client with the following properties:", [][]string{
			{"producer.value.serializer", protobufSerializer}, {"producer.schema.registry.url", registryURL},
			{"consumer.value.deserializer", protobufDeserializer}, {"consumer.schema.registry.url", registryURL},
		})
		c.OK("a depot-scans kafka event")
		c.OK("the depot-scans kafka event key is LEJ|SHP-4107")
		c.OK("the depot-scans kafka event payload is a scan.json resource")
		c.OK("the depot-scans kafka event is published using schema schemas/scans.proto#ShipmentScanned")
		c.OK("the depot-scans kafka event named contract key is LEJ|SHP-4107")
		c.OK("a 2nd ordered depot-scans kafka event")
		c.OK("the 2nd ordered depot-scans kafka event key is leipzig-4108")
		c.OK("the 2nd ordered depot-scans kafka event payload is a scan.json resource")
		_ = c.Fails("the 2nd ordered depot-scans kafka event is published using schema schemas/scans.proto#ShipmentScanned",
			"validation.message.key.schema.pattern")
	})
}

// scansContract is the depot scans' AsyncAPI document: a Protobuf payload,
// and a key of a building and a shipment.
const scansContract = `asyncapi: 3.0.0
info: {title: Depot scans, version: 1.0.0}
servers:
  events:
    host: localhost:9092
    protocol: kafka
    bindings:
      kafka: {schemaRegistryUrl: 'http://localhost:8081', schemaRegistryVendor: confluent}
channels:
  scans:
    address: depot-scans
    bindings:
      kafka: {partitions: 6}
    messages:
      scanned:
        payload:
          schemaFormat: application/vnd.google.protobuf;version=3
          schema: |
            syntax = "proto3";
            package parcels.scans.v1;
            import "google/protobuf/timestamp.proto";
            message Depot {
              string code = 1;
            }
            message ShipmentScanned {
              string shipment_id = 1;
              int64 weight_grams = 2;
              Depot depot = 3;
              google.protobuf.Timestamp scanned_at = 4;
              message Damage {
                string note = 1;
              }
              repeated Damage damages = 5;
            }
        bindings:
          kafka:
            key: {type: string, pattern: '^[A-Z]{3}\|SHP-[0-9]+$'}
            schemaIdLocation: payload
`
