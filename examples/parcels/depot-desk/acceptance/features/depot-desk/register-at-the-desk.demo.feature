# demo: [card 3s] At the depot's desk
@desktop
Feature: A clerk registers a parcel at the depot's desk, as a demo

  A demo of a desktop app: the desk at the Leipzig depot (../README.md), where a clerk
  registers a parcel that arrives. The video shows the desk's own window, as the scenario
  works it.

  Scenario: A clerk registers a fragile express parcel with a label
    # demo: [cut]
    Given the depot macos app with the following properties:
      | app         | ${sys:desk.app}         |
      | args        | ${sys:desk.args}        |
      | preferences | ${sys:desk.preferences} |
    And the depot windows app with the following properties:
      | app      | ${sys:desk.app}      |
      | args     | ${sys:desk.args}     |
      | registry | ${sys:desk.registry} |
    And the depot linux app with the following properties:
      | app  | ${sys:desk.app}  |
      | args | ${sys:desk.args} |
    And the desk folder with the following properties:
      | owner | app:depot        |
      | path  | ${sys:desk.data} |
    And the depot app is launched

    # demo: [action] A parcel arrives at the desk. The clerk types its reference,
    When the "${sys:desk.reference}" field in the depot app is filled with "PX-DSK-4201"

    # demo: marks it as fragile, and as express,
    And the "Fragile" checkbox is clicked in the depot app
    And the "Express" element is clicked in the depot app

    # demo: asks for a label,
    And the "Print label" element is clicked in the depot app

    # demo: [pause 2s] and registers it.
    And the "Register" button is clicked in the depot app
    Then the depot app shows "Registered PX-DSK-4201: Express, fragile, label printed"
