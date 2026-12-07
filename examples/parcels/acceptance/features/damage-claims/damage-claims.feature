Feature: Damage claims

  A shop claims for a parcel that arrived damaged. Its system sends the photos of the
  parcel as a form's files, as a person's browser sends an upload, and then files the
  claim, which names its photos by the ids the service gave them. The service looks at
  each file itself: a photo must be the image it is sent as.

  Background:
    Given the parcels service with the following properties:
      | url     | http://${sys:local.host}:8400              |
      | openapi | http://${sys:local.host}:8400/openapi.json |
    And a parcels-db database with the following properties:
      | url      | postgres://${sys:local.host}:5432/parcels |
      | user     | parcels                                   |
      | password | parcels                                   |

  Scenario: A shop sends a photo of a damaged parcel with its caption
    Given a seeds/damage-photo.yaml db seed
    And a POST request to /api/parcels/PX-DMG-3101/damage-photos
    And a request payload using a multipart/form-data empty content template
    And the request payload part file is an image/jpeg photos/crushed-corner.jpg resource
    And the request payload property caption is "The box's corner, crushed"
    When the request is executed
    Then the response status code is 201
    And the response payload properties are:
      | id          | $>photo                   |
      | reference   | PX-DMG-3101               |
      | name        | crushed-corner.jpg        |
      | contentType | image/jpeg                |
      | size        | 28750                     |
      | caption     | The box's corner, crushed |
    And a selection of rows is retrieved from the parcels.damage_photos table where:
      | id           | ${var:photo}              |
      | reference    | PX-DMG-3101               |
      | content_type | image/jpeg                |
      | size_bytes   | 28750                     |
      | caption      | The box's corner, crushed |
    And the selection has 1 row

  # The service gives each photo its id, so no feature can say it: the scenario keeps the
  # one the first response has ($>photo), and the claim, its second request, names it.
  Scenario: A shop files a claim with the photo it sent
    Given a seeds/damage-claim.yaml db seed
    And a POST request to /api/parcels/PX-DMG-3102/damage-photos
    And a request payload using a multipart/form-data empty content template
    And the request payload part file is an image/jpeg photos/crushed-corner.jpg resource
    And the request is executed
    And the response payload properties are:
      | id | $>photo |
    And a 2nd ordered POST request to /api/parcels/PX-DMG-3102/damage-claims
    And a request payload using an application/json content example for 2nd ordered request
    And the 2nd ordered request payload property photos[0] is '${var:photo}'
    When the 2nd ordered request is executed
    Then the 2nd ordered response status code is 201
    And the 2nd ordered response payload properties are:
      | reference   | PX-DMG-3102                                               |
      | description | The box's corner is crushed and the mug inside is broken. |
      | photos[0]   | ${var:photo}                                              |

  # The file is a PNG, and the shop's system sends it as a JPEG.
  Scenario: A photo that is not the image it is sent as is refused
    Given a seeds/damage-wrong-type.yaml db seed
    And a POST request to /api/parcels/PX-DMG-3103/damage-photos
    And a request payload using a multipart/form-data empty content template
    And the request payload part file is an image/jpeg photos/crushed-corner.png resource
    When the request is executed
    Then the response status code is 415
    And the response payload property detail is "the file crushed-corner.png is not the image/jpeg it is sent as"
    And a selection of rows is retrieved from the parcels.damage_photos table where:
      | reference | PX-DMG-3103 |
    And the selection has 0 rows
