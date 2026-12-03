---
name: axx-acceptance-tests
description: Write and run acceptance tests with axx, black-box against services (REST and OpenAPI, WireMock, SQL, MongoDB, Kafka, logs, files, web apps in real browsers, cloud services). Use when turning acceptance criteria into .feature files, adding scenarios, or editing axx.yaml.
license: Apache-2.0
---

# Writing acceptance tests with axx

The AGENTS.md section has the workflow and the rules. This adds the shape of a feature and what the steps' tables take.

## A feature

```gherkin
Feature: Register parcels
  Shops register every parcel before they hand it to the depot.

  Background:
    Given the parcels service with the following properties:
      | url     | http://localhost:8400              |
      | openapi | http://localhost:8400/openapi.json |

  Scenario: A shop registers a parcel
    Given a POST request to /api/parcels
    And a request payload using an application/json content example
    And the request payload properties are:
      | reference      | PX-REG-0001 |
      | recipient.name | Ada Example |
    When the request is executed
    Then the response status code is 201
    And the response payload property status is 'REGISTERED'
```

- Register the services in the `Background`. The first one registered is the default; name another with `... on <service>`.
- With an `openapi` URL, a request or response that breaks the contract fails the `executed` step. A scenario that sends an invalid request on purpose relaxes that rule first: `Given the OpenAPI validation levels are:` with `| validation.request.body | IGNORE |`.
- A scenario that checks the outcome with another request adds both in the Givens and executes both in the When:

```gherkin
    Given a POST request to /api/parcels
    And a request payload using an application/json content example
    And a 2nd ordered GET request to /api/parcels/PX-REG-0002
    When the request is executed
    And the 2nd ordered request is executed
    Then the response status code is 400
    And the 2nd ordered response status code is 404
```

## Tables

- **Values mean what they say, in every pack's tables, set or checked:** `53111` is a number and `"53111"` the string, `true` a boolean, `null` null, `undefined` no such property, `{...}` JSON, other text (`REGISTERED`) a string. Checks are strict: `53111` does not match the string, and a selection's `where:` is held to its column's real type: `53111` on a text column, or `12` on a decimal one, fails at once and says what to write. An empty cell, a number like `01067`, or a number where only text fits (a header) is an error that says what to write. Single quotes are part of a table value; in a step's own text they are the step's: `is 42` and `is '42'` are the integer, `is '"42"'` the string. Where only text fits, the same holds: `the response header Retry-After is '5'` is an error asking for `'"5"'`, and `'application/json'` is plain text. Names (a button, a field's label, a file) and patterns are taken as written.
- **REST payloads.** A row sets one property: `recipient.name` sets it inside `recipient`, creating the object when the payload lacks it. A first row naming the columns is optional.
- **Other packs' tables** say what their rows hold in `axx steps show <id>`.

## Waiting

A waiting step (`within 10s a selection of at least 1 row ...`) checks again until it holds, and fails when it does not in time. Never add sleeps.

## Lay out the suite by feature

Each feature gets a folder named after it, holding every file only it uses (seeds, payloads, messages, expected files, fixture factories). A step finds a file next to its feature file first, then in `resources`, then beside `axx.yaml`: write `a seeds/shop-lark.yaml db seed`, not the path from the project root. A shared folder is for what a second feature needs; mocks' mappings and compose files stay with the services.

## Controls

Only in a project with a `controls-` pack (`axx controls list` works there). A scenario that proves a control the project is required to cover carries the control's tag, `@asvs:6.2.1`: `axx controls report` lists what is not covered yet, and `axx controls show <control>` what one requires. Tag a scenario only with a control it proves. An exception (`packs.controls-core.exceptions`, or a file it names) is a person's to record, never yours.

## More

- `references/parameter-types.md`: what `{ordinal}`, `{word}`, `{duration}` and the others match.
- `references/config.md`: a commented `axx.yaml`.
- Scenarios that must run alone (database triggers, say): tag them with a tag `run.exclusive` lists, usually `@isolated`.
