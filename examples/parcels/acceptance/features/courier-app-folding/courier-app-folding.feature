@mobile @folding-phone
Feature: The couriers' app on a folding phone

  Some couriers carry a folding phone: shut in the van, where its outer screen is enough for
  the round, stood half open on the dashboard, and opened at the door, where the recipient
  signs on its large screen. The app goes on where the courier was, whichever screen shows.
  The scenarios fold and open the phone of an emulator of a folding phone
  (android.folding-device in axx.yaml: an AVD of one, like the Pixel Fold's), and each starts
  with the phone as the run found it.

  Background:
    Given the courier android app with the following properties:
      | apk         | ../courier/android/app/build/outputs/apk/debug/app-debug.apk |
      | device      | ${sys:android.folding-device}                                |
      | permissions | POST_NOTIFICATIONS                                           |
      | timezone    | Europe/Berlin                                                |
      | host ports  | 8400                                                         |
    And a parcels-db database with the following properties:
      | url      | postgres://${sys:local.host}:5432/parcels |
      | user     | parcels                                   |
      | password | parcels                                   |

  Scenario: A parcel a courier has open is still open when the phone is folded
    Given a seeds/courier-app-folded.yaml db seed
    And the courier app's phone is unfolded
    And the courier app is opened with the "parcels-courier://deliveries/PX-MOB-9521" link
    And the "Courier ID" field in the courier app is filled with "CR-LEJ-101"
    And the "PIN" field in the courier app is filled with "${sys:couriers.pin}"
    And the "Sign in" button is tapped in the courier app
    And the courier app shows "Karl-Liebknecht-Str. 12, 04107 Leipzig"
    When the courier app's phone is folded
    Then the courier app shows "Karl-Liebknecht-Str. 12, 04107 Leipzig"
    And the "Mark delivered" button is disabled in the courier app

  Scenario: A courier opens the phone at the door, and the recipient signs on its large screen
    Given a seeds/courier-app-unfolded.yaml db seed
    And the courier app's phone is folded
    And the courier app is opened with the "parcels-courier://deliveries/PX-MOB-9522" link
    And the "Courier ID" field in the courier app is filled with "CR-LEJ-102"
    And the "PIN" field in the courier app is filled with "${sys:couriers.pin}"
    And the "Sign in" button is tapped in the courier app
    And the courier app shows "Kochstr. 28, 04275 Leipzig"
    When the courier app's phone is unfolded
    And the "Signed by" field in the courier app is filled with "A. Scholz"
    And the "Mark delivered" button is tapped in the courier app
    And the "Confirm" button is tapped in the courier app
    Then the courier app shows "Delivered"

  Scenario: The round stays in view on a phone stood half open on the dashboard
    Given a seeds/courier-app-half-folded.yaml db seed
    And the courier app is launched
    And the "Courier ID" field in the courier app is filled with "CR-LEJ-103"
    And the "PIN" field in the courier app is filled with "${sys:couriers.pin}"
    And the "Sign in" button is tapped in the courier app
    And the courier app shows "Hello, Ida Brenner"
    When the courier app's phone is half folded
    Then the courier app shows "Today's deliveries"
    And the "PX-MOB-9523" list item is shown in the courier app
