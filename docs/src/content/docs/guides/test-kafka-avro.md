---
title: Test Kafka
description: Configure Kafka topic clients, publish events in Avro, JSON Schema or Protobuf through a Schema Registry, give keys schemas of their own, verify consumed events and their metadata, and address several events or clusters in one scenario.
---

The Kafka steps publish the events your service consumes and check the events it produces: as plain text, or in Avro, JSON Schema or Protobuf through a Schema Registry.

## Register the cluster and a topic client

```gherkin
Background:
  Given the events kafka service with the following properties:
    | brokers | ${sys:local.host}:9092 |
  And a depot-scans kafka topic client with the following properties:
    | producer.value.serializer    | io.confluent.kafka.serializers.KafkaAvroSerializer |
    | producer.schema.registry.url | http://${sys:local.host}:9081                      |
  And a parcel-events kafka topic client with the following properties:
    | consumer.value.deserializer  | io.confluent.kafka.serializers.KafkaAvroDeserializer |
    | consumer.schema.registry.url | http://${sys:local.host}:9081                        |
```

The service consumes depot scans, so the suite publishes to `depot-scans`; it announces registered parcels on `parcel-events`, so the suite reads that topic. A topic the suite both publishes to and reads takes both sets of properties.

An `asyncapi` row on the service names the AsyncAPI document its topics' events follow: every event a scenario publishes, and every event a check consumes, is checked against it, with its key and the document's Kafka bindings ([Validate against AsyncAPI](/guides/validate-asyncapi/)).

The topic client's properties use the Kafka client property names, prefixed with `producer.` or `consumer.`. Axx translates them to its own Go client, so you do not need a JVM; the [Kafka pack reference](/references/packs/kafka/) lists every property it understands. Consumer group settings (`group.id`, `enable.auto.commit`) have no effect, because Axx reads topics without a group.

For a TLS-secured cluster:

```gherkin
Given a secure-events kafka topic client with the following properties:
  | producer.security.protocol       | SASL_SSL                                                                                                          |
  | producer.sasl.mechanism          | SCRAM-SHA-512                                                                                                     |
  | producer.sasl.jaas.config        | org.apache.kafka.common.security.scram.ScramLoginModule required username="app" password="${env:KAFKA_PASSWORD}"; |
  | producer.ssl.truststore.location | certs/truststore.p12                                                                                              |
  | producer.ssl.truststore.password | ${env:TRUSTSTORE_PASSWORD}                                                                                        |
```

The consumer takes the same settings with the `consumer.` prefix.

For a topic on a different cluster, register that cluster and the client on it explicitly:

```gherkin
Given the depots kafka service with the following properties:
  | brokers | depots-kafka:9092 |
And a depot-scans kafka topic client on the depots kafka service with the following properties:
  | producer.value.serializer    | io.confluent.kafka.serializers.KafkaAvroSerializer |
  | producer.schema.registry.url | http://depots-registry:8081                        |
```

## Build an event

```gherkin
Given a depot-scans kafka event
And the depot-scans kafka event key is PX-TRK-3002
And the depot-scans kafka event payload is a kafka/scan-delivered.json resource
And the depot-scans kafka event payload properties are:
  | $.scanId    | SC-3002-2   |
  | $.parcelRef | PX-TRK-3002 |
And the depot-scans kafka event headers are:
  | X-Scanner-Id | leipzig-dock-4 |
```

- The payload starts from a file in Avro's JSON encoding. Union values are written as `{"string": "..."}` or `null`; set `packs.kafka.lenientUnions: true` in `axx.yaml` to accept bare values when only one branch fits.
- `the depot-scans kafka event payload properties are:` sets JSONPath properties of that topic's first event; `the kafka event payload properties are:` uses the first topic client's. [A value means what it says](/references/steps/#values): `1200` is a number, `"10115"` the string, `null` JSON null, and `undefined` removes the property. Each property must already exist in the payload.
- A key and a header are text: one that reads as a number goes in double quotes, like `the depot-scans kafka event key is "3002"`.
- `the depot-scans kafka event payload property <path> is null` sets a property to JSON null (for an Avro union with `null`).
- Keep payload files schema-valid with [fixture factories](/guides/fixture-factories/) (the `avro` family); `kafka/scan-delivered.json` is generated that way.

## Publish

```gherkin
When the depot-scans kafka event is published using schema schemas/depot-scan.avsc
```

The payload is read with the Avro schema (`.avsc`, resolved against `resources`), the schema is registered under `<topic>-value` (or looked up, with `producer.auto.register.schemas=false`), and the record is sent in the Confluent wire format with the key and headers you set. A payload that does not fit the schema fails with the path of the mismatch, such as `$.location: expected string, got number 5`.

To publish without a schema (plain text or JSON), a topic client with the default configuration is enough: its `StringSerializer` sends the payload as text. Every event needs a topic client for its topic:

```gherkin
Given the delivery-notifications kafka topic client
And a delivery-notifications kafka event
And the delivery-notifications kafka event payload is a kafka/delivery-notification.json resource
When the delivery-notifications kafka event is published
```

## Publish with JSON Schema or Protobuf

The same step publishes with any of Confluent's three kinds of schema. The schema file's extension says which kind it is:

| Schema | File | `producer.value.serializer` | The payload file holds |
| --- | --- | --- | --- |
| Avro | `.avsc` | `io.confluent.kafka.serializers.KafkaAvroSerializer` | Avro's JSON encoding |
| JSON Schema | `.json` | `io.confluent.kafka.serializers.json.KafkaJsonSchemaSerializer` | the JSON |
| Protobuf | `.proto` | `io.confluent.kafka.serializers.protobuf.KafkaProtobufSerializer` | the message as proto JSON |

To publish a Protobuf event:

1. Give the topic client the Protobuf serializer and the Schema Registry:

   ```gherkin
   Given a depot-scans kafka topic client with the following properties:
     | producer.value.serializer    | io.confluent.kafka.serializers.protobuf.KafkaProtobufSerializer |
     | producer.schema.registry.url | http://${sys:local.host}:9081                                   |
   ```

2. Publish the event with the `.proto` file. When the file defines several messages, name the one to write after a `#`:

   ```gherkin
   When the depot-scans kafka event is published using schema schemas/scans.proto#ShipmentScanned
   ```

What happens to a Protobuf event:

- **The payload** is the message in proto JSON. A field can go by its JSON name (`shipmentId`) or its own (`shipment_id`). A payload with a field the message doesn't have, or a value of the wrong type, fails the step before anything is sent.
- **The files it imports** are registered first, each under its import path, as Confluent's serializer does. The well-known types (`google/protobuf/*`, `google/type/*`) are left out, because the Schema Registry already knows them. An import is looked for next to the `.proto`, then in the project.
- **The record** is written in Confluent's wire format: magic byte 0, the schema ID, the message's place in its file, and the message.

A JSON Schema event works the same way, with a `.json` schema and the payload as plain JSON. As in Java, the payload is only checked against the schema when the topic client sets `producer.json.fail.invalid.schema` to `true`.

## Read records in a schema

The consumer checks read a topic's records with the deserializer of the topic client's `consumer.value.deserializer`, and the schema each record names in the Schema Registry:

| `consumer.value.deserializer` | The payload checks read |
| --- | --- |
| `io.confluent.kafka.serializers.KafkaAvroDeserializer` | Avro's text form of the record, as Java prints it |
| `io.confluent.kafka.serializers.json.KafkaJsonSchemaDeserializer` | the JSON |
| `io.confluent.kafka.serializers.protobuf.KafkaProtobufDeserializer` | proto JSON, as Java's `JsonFormat` prints it, with two differences |

For Protobuf, the field names are the JSON names (`shipmentId`), and a field left at its default value is shown with it (`0`, `""`, `[]`). The two differences from Java's printer: a 64-bit integer is a number (`1200`, not `"1200"`), and a whole `double` is a decimal (`6.0`), so that a check compares them as the numbers they are.

## Give a key its own schema

A key that is text needs nothing more than `the depot-scans kafka event key is LEJ|SHP-4101`. A key with a schema of its own is built from its properties:

```gherkin
Given a depot-scans kafka event
And the depot-scans kafka event key schema is schemas/scans.proto#ScanKey
And the depot-scans kafka event key properties are:
  | building   | LEJ      |
  | shipmentId | SHP-4101 |
```

- **The schema** is an `.avsc`, a `.json` or a `.proto` file, as for a payload. The topic client's `producer.key.serializer` must be the Confluent serializer of the same kind.
- **The properties** are set in the order of the rows. A JSON key's bytes follow that order, and the default partitioner hashes those bytes.
- **The subject** is `<topic>-key`, or the schema's name with `producer.key.subject.name.strategy`.

To check the key of a record your service published, read it with the matching `consumer.key.deserializer` and check its properties:

```gherkin
Then the depot-scans kafka event named scanned key properties are:
  | building   | LEJ      |
  | shipmentId | SHP-4101 |
```

## Check a record's metadata

A record's metadata says where it landed and when. Check it as Java's `ConsumerRecord` names it:

```gherkin
Then the depot-scans kafka event named scanned key is LEJ|SHP-4101
And the depot-scans kafka event named scanned metadata is:
  | partition     | 2          |
  | timestampType | CreateTime |
```

The fields are `topic`, `partition`, `offset`, `timestamp`, `timestampType`, `leaderEpoch`, `serializedKeySize` and `serializedValueSize`, and the Schema Registry IDs `keySchemaId` and `valueSchemaId`. A `timestamp` is a number of milliseconds since 1970, or a time as text (`2026-03-14T09:30:00Z`). A misspelled field fails the step and names the nearest one.

An offset depends on everything published to the partition before, so a check of one breaks easily: check it only when the scenario owns the topic.

## Choose where and when an event is published

A drafted event's metadata sets its partition and its timestamp, as Java's `ProducerRecord` takes them:

```gherkin
Given the depot-scans kafka event metadata is:
  | partition | 2                    |
  | timestamp | 2026-03-14T09:30:00Z |
```

Without them, the producer's partitioner picks the partition, and the event has the time it is published. A broker refuses a timestamp too far from its own clock: Kafka 4 refuses one more than an hour ahead (`log.message.timestamp.after.max.ms`).

A fixed time ages: a topic deletes records by their timestamps (after 7 days, by default), so a scenario's event from last month could be gone before your service reads it. Give the time as a property instead, which a [hook](/guides/run-hooks/) before `axx run` tells:

```yaml title="axx.yaml"
hooks:
  commands:
    - before: run
      command: echo "scale.weighed.at=$(date -u +%Y-%m-%dT%H:%M:%S.000Z)" >> "$AXX_PROPERTIES"
      shell: true
```

```gherkin
Given the depot-weighings kafka event metadata is:
  | timestamp | ${sys:scale.weighed.at} |
```

A value of either metadata table can be a property, `${sys:name}` or `${env:NAME}`, and it is text.

## Delete a key with a tombstone

A compacted topic deletes a key when it gets a record with that key and no value, a tombstone:

```gherkin
Given a parcel-state kafka event
And the parcel-state kafka event key is LEJ|SHP-4101
And the parcel-state kafka event payload is null
When the parcel-state kafka event is published
```

To check that your service published a tombstone, check that the record has no value:

```gherkin
Then the parcel-state kafka event named deleted key is LEJ|SHP-4101
And the parcel-state kafka event named deleted metadata is:
  | serializedValueSize | -1 |
```

## Use your own partitioner

When your services use a partitioner class of their own, a pack of your project runs a Go version of it under the same class name ([Run your own partitioner](/guides/write-custom-steps/#run-your-own-partitioner)). The topic client then names the class as your service's configuration does:

```gherkin
Given a depot-scans kafka topic client with the following properties:
  | producer.partitioner.class | com.parcels.kafka.BuildingPartitioner |
```

## Verify consumed events

Check the events your service publishes. After a scenario registers parcel `PX-EVT-4001` through the API:

```gherkin
Then the parcel-events kafka event named registered key is PX-EVT-4001
And the parcel-events kafka event named registered payload properties are:
  | $.reference   | PX-EVT-4001 |
  | $.weightGrams | 1200        |
  | $.zone        | DE-1        |
  | $.source      | api         |
And the parcel-events kafka event named registered headers are:
  | X-Event-Type | ParcelRegistered |
And the parcel-events kafka event named registered headers match:
  | X-Event-Type | ^Parcel.*$ |
```

`named registered` names an expectation. Each step adds its checks to the name and passes when one record of the topic meets all of them at once, so the four steps above check that a single record has that key, those properties and those headers. Records are read from the start of the topic (with `consumer.auto.offset.reset=latest`, only those produced after the step starts), and a step waits up to 30 seconds (`packs.kafka.timeout`). Expected payload values mean what they say and are compared with their types, so `1200` does not equal `1200.0` nor `"1200"`, and `undefined` expects no such property ([the rules](/references/packs/kafka/#kafkaconsumedproperties)). `headers are` needs each header exactly once with that value; `headers match` takes regular expressions.

When a step fails, the report lists the name's checks and the latest records of the topic with the reason each one did not match.

## Test what your service does with an event

Publishing and then consuming on the same topic only checks the wiring. An acceptance test publishes the event your service consumes and checks what the service does: a row in its database, a document, a response from its API, or an event on another topic. The parcels service keeps a tracking summary in MongoDB for every parcel the depots scan:

```gherkin
Scenario: A delivery scan marks the parcel delivered
  Given a depot-scans kafka event
  And the depot-scans kafka event key is PX-TRK-3003
  And the depot-scans kafka event payload is a kafka/scan-delivered.json resource
  And the depot-scans kafka event payload properties are:
    | $.scanId    | SC-3003-1   |
    | $.parcelRef | PX-TRK-3003 |
  When the depot-scans kafka event is published using schema schemas/depot-scan.avsc
  Then within 20s a selection of at least 1 document is retrieved from the tracking collection where:
    | _id       | PX-TRK-3003 |
    | delivered | true        |
  And the 1st document for the selection properties are:
    | status       | DELIVERED |
    | lastLocation | Leipzig   |
```

The `Background` registers the Kafka service, `the depot-scans kafka topic client` and the MongoDB database. The service handles the event in the background, so the `Then` step polls until the summary appears instead of sleeping.

## Several events in one scenario

Address events by ordinal when a scenario builds more than one. `a 2nd ordered ... kafka event` must follow the 1st; steps without an ordinal use the first event:

```gherkin
Given a 1st ordered depot-scans kafka event
And the 1st ordered depot-scans kafka event key is PX-TRK-3002
And the 1st ordered depot-scans kafka event payload is a kafka/scan-out-for-delivery.json resource
And the 1st ordered depot-scans kafka event payload properties are:
  | $.scanId    | SC-3002-1   |
  | $.parcelRef | PX-TRK-3002 |
And a 2nd ordered depot-scans kafka event
And the 2nd ordered depot-scans kafka event key is PX-TRK-3002
And the 2nd ordered depot-scans kafka event payload is a kafka/scan-delivered.json resource
And the 2nd ordered depot-scans kafka event payload properties are:
  | $.scanId    | SC-3002-2   |
  | $.parcelRef | PX-TRK-3002 |
When the 1st ordered depot-scans kafka event is published using schema schemas/depot-scan.avsc
And the 2nd ordered depot-scans kafka event is published using schema schemas/depot-scan.avsc
```

## Several clusters

Every step has a form that names the Kafka service, such as `the depot-scans kafka event key is PX-TRK-3002 on the depots kafka service`. See the [step index](/references/step-index/) for the full list.

## Keep events apart

Topics keep their events across runs, and scenarios run in parallel. Use a key and identifiers that belong to one scenario (a parcel reference, a scan id), and assert on them. For fixture files, a generated `axx lint` rule can enforce that every event file owns a unique id, such as the `scanId` of every depot scan ([Isolate test data](/guides/isolate-test-data/)).
