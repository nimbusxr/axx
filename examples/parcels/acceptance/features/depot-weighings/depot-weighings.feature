Feature: Depot weighings

  The depots' scales weigh every parcel that passes them. A scale publishes a ParcelWeighed
  message (Protobuf), keyed by a WeighingKey of the depot's building and the parcel, with
  the depot software's partitioner, which keeps a building's weighings on one partition so
  they are read in order. The service records each weighing as a WEIGHED scan, at the time
  the scale weighed the parcel: the record's own timestamp, not the time it arrived. The
  scales' time is the run's (scale.weighed.at, which a hook in axx.yaml tells).

  Background:
    Given a tracking-db mongo database with the following properties:
      | url      | mongodb://localhost:27017/parcels?authSource=admin |
      | user     | parcels                                            |
      | password | parcels                                            |
    And the events kafka service with the following properties:
      | brokers  | ${sys:local.host}:9092                      |
      | asyncapi | http://${sys:local.host}:8400/asyncapi.yaml |
    And a depot-weighings kafka topic client with the following properties:
      | producer.key.serializer      | io.confluent.kafka.serializers.protobuf.KafkaProtobufSerializer   |
      | producer.value.serializer    | io.confluent.kafka.serializers.protobuf.KafkaProtobufSerializer   |
      | producer.schema.registry.url | http://${sys:local.host}:9081                                     |
      | producer.partitioner.class   | com.parcels.kafka.BuildingPartitioner                             |
      | consumer.key.deserializer    | io.confluent.kafka.serializers.protobuf.KafkaProtobufDeserializer |
      | consumer.value.deserializer  | io.confluent.kafka.serializers.protobuf.KafkaProtobufDeserializer |
      | consumer.schema.registry.url | http://${sys:local.host}:9081                                     |

  Scenario: A weighing is recorded at the time the scale weighed the parcel
    Given a depot-weighings kafka event
    And the depot-weighings kafka event key schema is schemas/weighings.proto#WeighingKey
    And the depot-weighings kafka event key properties are:
      | building  | LEJ         |
      | reference | PX-WGH-5101 |
    And the depot-weighings kafka event payload is a kafka/weighing-lej.json resource
    And the depot-weighings kafka event metadata is:
      | timestamp | ${sys:scale.weighed.at} |
    When the depot-weighings kafka event is published using schema schemas/weighings.proto#ParcelWeighed
    Then within 20s a selection of at least 1 document is retrieved from the scans collection where:
      | parcelRef | PX-WGH-5101                          |
      | status    | WEIGHED                              |
      | scannedAt | {"$date": "${sys:scale.weighed.at}"} |
    And the 1st document for the selection properties are:
      | scanId   | WGH-5101-1 |
      | location | LEJ        |
    # Leipzig's weighings are on partition 2, where the depot software puts them: the
    # scenario published as a scale does.
    And the depot-weighings kafka event named weighed key properties are:
      | building  | LEJ         |
      | reference | PX-WGH-5101 |
    And the depot-weighings kafka event named weighed metadata is:
      | partition | 2 |
