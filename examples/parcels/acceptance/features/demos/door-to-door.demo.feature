# demo: [auto] [card 3.5s solid] [animate blur card for 0.8s] [animate scale card 1.12x at 0.4s for 3s] [animate dissolve card at 2.9s for 0.6s] One parcel, door to door
@mobile @android
Feature: One parcel, door to door, as a demo

  A demo of everything a demo can show, on one parcel's day: its recipient follows it on the
  tracking page and leaves the courier a note in German, which the browser's own language models
  translate (stubs of them, ../portal-tracking/models); the depot scans it onto a van, over
  Kafka; the courier reads the note on the couriers' Android app, walks up the garden path of a
  scene the phone's camera is given (scenes/parcel-on-porch.glb), measures the parcel,
  photographs it at the door and hands it over; the recipient's page says so as it happens; and
  the shop's own system asks the API, whose trace says where its time went. It opens on its own
  feature file, in the editor.

  Scenario: A parcel goes from the depot to the neighbour's door, and everyone who follows it knows
    # demo: [cut]
    Given the project folder with the following properties:
      | path | . |
    And the parcels web app with the following properties:
      | url | ${sys:portal.url} |
    And the parcels-models folder with the following properties:
      | owner | app:parcels |
      | path  | axx-models  |
    And the language.axxmodel file in the parcels-models folder is a copy of the features/portal-tracking/models/instructions-language.axxmodel file
    And the translation.axxmodel file in the parcels-models folder is a copy of the features/portal-tracking/models/instructions-translation.axxmodel file
    And the spelling.axxmodel file in the parcels-models folder is a copy of the features/portal-tracking/models/instructions-spelling.axxmodel file
    And the speech.axxmodel file in the parcels-models folder is a copy of the features/portal-tracking/models/instructions-speech.axxmodel file
    And a parcels-db database with the following properties:
      | url      | postgres://${sys:local.host}:5432/parcels |
      | user     | parcels                                   |
      | password | parcels                                   |
    And a tracking-db mongo database with the following properties:
      | url      | mongodb://${sys:local.host}:27017/parcels?authSource=admin |
      | user     | parcels                                                    |
      | password | parcels                                                    |
    And the events kafka service with the following properties:
      | brokers  | ${sys:local.host}:9092                      |
      | asyncapi | http://${sys:local.host}:8400/asyncapi.yaml |
    And a depot-scans kafka topic client with the following properties:
      | producer.value.serializer    | io.confluent.kafka.serializers.KafkaAvroSerializer |
      | producer.schema.registry.url | http://${sys:local.host}:9081                      |
    And the parcels log with the following properties:
      | url | udp://0.0.0.0:5140 |
    And the parcels service with the following properties:
      | url     | http://localhost:8400              |
      | openapi | http://localhost:8400/openapi.json |
    And the parcels-api telemetry with the following properties:
      | url     | file://.axx/otel/telemetry.jsonl |
      | service | parcels-api                      |
    And the courier android app with the following properties:
      | apk         | ../courier/android/app/build/outputs/apk/debug/app-debug.apk |
      | device      | ${sys:android.device}                                        |
      | permissions | POST_NOTIFICATIONS, CAMERA                                   |
      | timezone    | Europe/Berlin                                                |
      | host ports  | 8400                                                         |
    And a seeds/door-to-door.yaml db seed
    And the courier app's camera sees scenes/parcel-on-porch.glb
    And the courier app's phone moves to the scene's "by the van" camera
    And the courier app is launched
    And a depot-scans kafka event
    And the depot-scans kafka event key is PX-DEMO-9301
    And the depot-scans kafka event payload is a kafka/scan-out-for-delivery.json resource
    And the depot-scans kafka event payload properties are:
      | $.scanId    | SC-9301-1    |
      | $.parcelRef | PX-DEMO-9301 |
    And a GET request to /api/parcels/PX-DEMO-9301/tracking

    # demo: [action] [show editor] [camera zoom 1.18x for 7s] This video is a test. Everything you are about to see
    #       is in this one file: the steps, and the script, in its comments.
    Then the features/demos/door-to-door.demo.feature file in the project folder contains "Scenario:"

    # demo: [camera zoom everything for 1.2s] [voice 10s] Every step runs against the real system: a browser, a phone, Kafka, Postgres.
    #       If one fails, there is no video.
    And the features/demos/door-to-door.demo.feature file in the project folder contains "# demo:"

    # demo: [show browser] [animate morph editor into browser for 1s] [speed 3x] Jonas is waiting for a parcel.
    #       He opens its tracking page.
    And the "/track/PX-DEMO-9301" page is opened

    # demo: [show browser + diagram] [diagram door-to-door] [animate merge everything] [animate wipe window]
    #       [as depot] Half past seven, in Leipzig. The depot scans it onto a van, and the scan goes out on Kafka,
    When the depot-scans kafka event is published using schema schemas/depot-scan.avsc

    # demo: [camera focus browser for 0.6s] [pause 1s] and his page knows at once.
    And within 10s the page shows "Out for delivery from Leipzig"

    # demo: [show browser] [animate merge everything] [camera focus everything for 0.6s]
    #       He will be out, so he writes to the courier, in German.
    And the "Instructions for your courier" field is filled with "Bitte beim Nachbarn in Nummer 12 abgeben."

    # demo: [recipient --> portal] [portal --> parcels] [pause 1.5s] He saves it, and the browser's own AI
    #       puts it in English for the courier.
    # demo: [card 4s at 1s 0.34x right solid] [animate slide card reverse for 0.6s] [animate slide card at 3.4s for 0.6s]
    #       A model in the browser, stubbed by the test
    And the "Save instructions" button is clicked
    And the page shows "Saved. Your courier reads: Please leave it with the neighbour at number 12."

    # demo: [show browser + diagram] [animate merge everything] [animate wipe window]
    #       The service keeps the note with the parcel,
    And a selection of rows is retrieved from the parcels.parcels table where the details jsonb column contains:
      | deliveryNote | Please leave it with the neighbour at number 12. |

    # demo: [pause 1s] and says so in its log.
    And within 10s the parcels log has an entry matching 'msg="delivery note kept" reference=PX-DEMO-9301'

    # demo: [card 2.2s blur] [animate blur card for 0.5s] [animate blur card at 1.7s for 0.5s] Meanwhile, on the van
    # demo: [show phone] [animate spin browser into phone for 1.2s] [animate dissolve diagram for 0.6s]
    #       [camera zoom phone 1.25x at 1.2s for 1s] The courier signs in,
    And the "Courier ID" field in the courier app is filled with "CR-LEJ-99"
    And the "PIN" field in the courier app is filled with "${sys:couriers.pin}"
    And the "Sign in" button is tapped in the courier app

    # demo: [pause 1.5s] opens the parcel, and reads the note: in English.
    And the "PX-DEMO-9301" list item is tapped in the courier app
    And the courier app shows "Note: Please leave it with the neighbour at number 12."

    # demo: [camera zoom everything for 1s] At number 12, the phone in hand,
    And the "Measure parcel" button is tapped in the courier app
    And the courier app shows "Tap one end of the parcel, then the other"

    # demo: [speed 1.5x] [camera rotate phone left 28deg for 5s] they walk up the garden path,
    And the courier app's phone starts traveling the scene's "up the garden path" path at 1.4 m/s
    And the courier app's phone reaches the end of its route

    # demo: [camera rotate phone 0deg for 1.5s] and point the phone down at the parcel.
    And the courier app's phone moves 1 m forward
    And the courier app's phone turns 40 degrees down

    # demo: [camera zoom phone 1.45x snap for 0.8s] A tap on each front corner,
    And the "front left corner" in the courier app's camera view is tapped
    And the "front right corner" in the courier app's camera view is tapped

    # demo: [pause 1.5s] and the app has measured it: sixty centimetres.
    And the courier app shows "60 cm"

    # demo: [camera zoom everything for 0.8s] Then a photo at the door,
    And the "Done" button is tapped in the courier app
    And the "Photo at the door" button is tapped in the courier app
    And the "Take photo" button is tapped in the courier app
    And the courier app shows "photo-at-the-door.jpg attached"

    # demo: [show phone + diagram] [animate merge everything] [animate wipe window] [courier --> parcels]
    #       which our service keeps with the parcel.
    And within 10s a selection of at least 1 row is retrieved from the parcels.delivery_documents table where:
      | reference    | PX-DEMO-9301          |
      | name         | photo-at-the-door.jpg |
      | content_type | image/jpeg            |
      | courier      | CR-LEJ-99             |

    # demo: The neighbour signs for it,
    And the "Signed by" field in the courier app is filled with "M. Becker, no. 12"
    And the "Mark delivered" button is tapped in the courier app
    And the courier app shows "Mark PX-DEMO-9301 delivered?"

    # demo: [courier --> parcels] and the courier confirms.
    And the "Confirm" button is tapped in the courier app
    And the courier app shows "Delivered"

    # demo: [pause 1s] [mark courier ✓] The parcel is delivered.
    And within 20s a selection of at least 1 document is retrieved from the tracking collection where:
      | _id    | PX-DEMO-9301 |
      | status | DELIVERED    |

    # demo: [show browser] [animate spin phone into browser for 1.2s] [animate dissolve diagram for 0.6s]
    #       [camera zoom browser 1.9x at 1.4s for 3.5s] [camera fov 64deg at 1.4s for 3.5s] [pause 2.5s] [mark recipient ✅ told]
    #       And Jonas's page, open all this time, says so. Nobody reloaded it.
    And within 10s the page shows "Delivered from Leipzig"

    # demo: [show terminal] [animate flip everything for 1s] [camera zoom everything for 0.8s] [camera fov 37deg for 0.8s]
    #       [as shop] [hold response] The shop that sent it asks too, over the API,
    And the request is executed

    # demo: [pause 1s] and hears the same:
    And the response status code is 200

    # demo: [pause 1.5s] delivered.
    And the response payload properties are:
      | status | DELIVERED |

    # demo: [show trace] [animate iris everything for 0.9s] [pause 1.5s] And its trace shows where the time went:
    And within 10s the trace has a span where:
      | name    | GET /api/parcels/{reference}/tracking |
      | service | parcels-api                           |

    # demo: [pause 2.5s] the cache, then the tracking database.
    And the "read tracking" span is a child of the "GET /api/parcels/{reference}/tracking" span
    # demo: [card 8.5s solid] [animate iris card for 0.9s] [animate dissolve card at 7.8s for 0.7s]
    #       Every step you saw ran against the real system, and passed. Stop recording demos. Start proving them.
