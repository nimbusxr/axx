# demo: [card 3s] Following one parcel through the system
Feature: Follow a registration through the system, as a demo

  A demo of what the scenario can see of one request: the call itself, the row it leaves in
  the database, the event it publishes, the line the service logs and the trace of where its
  time went. `axx demo` runs the scenario and makes a video of what it did.

  # demo: One request, and everything it leaves behind:
  #       each of these is a step that ran against the real system.
  Scenario: A shop registers a parcel, and the scenario follows it through the system
    # demo: [cut]
    Given the parcels service with the following properties:
      | url     | http://localhost:8400              |
      | openapi | http://localhost:8400/openapi.json |
    And a parcels-db database with the following properties:
      | url      | postgres://${sys:local.host}:5432/parcels |
      | user     | parcels                                   |
      | password | parcels                                   |
    And the events kafka service with the following properties:
      | brokers | ${sys:local.host}:9092 |
    And a parcel-events kafka topic client with the following properties:
      | consumer.value.deserializer  | io.confluent.kafka.serializers.KafkaAvroDeserializer |
      | consumer.schema.registry.url | http://${sys:local.host}:9081                        |
    And the mocked addresses service with the following properties:
      | url | http://${sys:local.host}:8081 |
    And the parcels log with the following properties:
      | url | udp://0.0.0.0:5140 |
    And the parcels-api telemetry with the following properties:
      | url     | file://.axx/otel/telemetry.jsonl |
      | service | parcels-api                      |
    And a POST request to /api/parcels
    And a request payload using an application/json content example
    And the request payload properties are:
      | reference          | PX-DEMO-9005 |
      | recipient.postcode | "10115"      |

    # demo: [action] [as shop] [hold response] A shop sends us a parcel's details,
    When the request is executed

    # demo: [pause 2s] and we answer that it is registered.
    Then the response status code is 201

    # demo: The depots' database has its row,
    And a selection of rows is retrieved from the parcels.parcels table where:
      | reference | PX-DEMO-9005 |

    # demo: [pause 1s] and an event tells everyone who listens.
    And the parcel-events kafka event named registered key is PX-DEMO-9005

    # demo: [pause 1s] The service wrote it in its log,
    And within 10s the parcels log has an entry matching 'msg="parcel registered" reference=PX-DEMO-9005'

    # demo: and its trace shows where the time went:
    And within 10s the trace has a span where:
      | name    | POST /api/parcels |
      | service | parcels-api       |

    # demo: [pause 3s] storing the parcel is a part of answering the request.
    And the "store parcel" span is a child of the "POST /api/parcels" span
