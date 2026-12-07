---
title: Send REST requests
description: Payloads from files, files uploaded in a form, the redirects the REST pack follows and the ones it leaves to the scenario, cookies, and the headers custom steps give a request.
---

A scenario registers a REST service, adds requests to it, executes them and checks their responses ([rest pack](/references/packs/rest/)). This page is about what happens in between: the payload a request sends, the redirects it follows, the cookies it sends, and the headers a custom step gives it. To sign a request as a webhook is signed, or authorize it with a token, see [Test webhooks and tokens](/guides/webhooks-and-tokens/).

The REST pack tests APIs. To test a web app's pages, forms or sign-in, use the web-core pack: a real browser keeps cookies, follows redirects and submits forms, as the app's users do ([Test web apps](/guides/test-web-apps/)).

## Payloads from files

A payload starts from an example of the service's OpenAPI specification, from an empty template the payload property steps fill, or from a file of the project, sent as it is:

```gherkin
Scenario Outline: A shop's order system registers the parcels it exports
  Given a POST request to /api/parcels
  And a request payload using an application/json requests/<order>.json resource
  When the request is executed
  Then the response status code is 201
  And the response header Location is '/api/parcels/<reference>'

  Examples:
    | order      | reference   |
    | order-7731 | PX-REG-1301 |
    | order-7732 | PX-REG-1302 |
```

- **The file is found like the other files steps name:** relative to the `resources` directories, or to `axx.yaml`'s directory.
- **A JSON payload can still change.** The payload property steps edit it, like a payload from an example. A property inside an object the payload lacks creates the object: `recipient.name` and `recipient.postcode` fill an empty template's `recipient` ([ADR 0010](https://github.com/nimbusxr/axx/blob/main/docs/adr/0010-payload-properties-create-missing-objects.md)).
- **A form payload file is a JSON object.** With `application/x-www-form-urlencoded`, its properties are sent form-encoded. With `multipart/form-data`, they are sent as the form's parts ([Upload a file in a form](#upload-a-file-in-a-form)).
- **The file can have any media type.** The step names it: `a request payload using a text/plain notes/neighbour.txt resource` sends the file as it is, byte for byte, with `Content-Type: text/plain`. So do `application/xml`, `text/csv` and `application/pdf`. The payload property steps edit JSON and form payloads only.
- **No OpenAPI specification is needed,** which suits a callback or a webhook that the service has no contract for.

A [fixture factory](/guides/fixture-factories/) keeps such files in one place and checks them against a schema. The parcels example generates the two files above with `requests/registrations.factory.yaml`, from the `ParcelRequest` schema of the service's OpenAPI contract.

## Upload a file in a form

Some APIs take a file as a browser's form sends one: as `multipart/form-data`, a form whose fields are sent as parts, each under its own name. A file is one part. A text field beside it, like a caption, is another.

1. Start the payload with the empty template of `multipart/form-data`.
2. Add each file with the part step. It names the form's field, the media type the file is sent as, and the file.
3. Set each text field with a payload property step, as in a JSON payload.

```gherkin
Scenario: A shop sends a photo of a damaged parcel with its caption
  Given a POST request to /api/parcels/PX-DMG-3101/damage-photos
  And a request payload using a multipart/form-data empty content template
  And the request payload part file is an image/jpeg photos/crushed-corner.jpg resource
  And the request payload property caption is "The box's corner, crushed"
  When the request is executed
  Then the response status code is 201
```

- **The step names the form's field.** `part file` sends the file in the field `file`.
- **The media type is the one you write.** Axx never reads it from the file or from its name. So a scenario can send a PNG as a JPEG, to check that a service which looks at the file itself refuses it:

  ```gherkin
  And the request payload part file is an image/jpeg photos/crushed-corner.png resource
  ```

- **The filename is the file's own name,** without its folders: `photos/crushed-corner.jpg` is sent as `crushed-corner.jpg`.
- **The file is sent as it is,** byte for byte. It is found like the other files steps name.
- **A text field is a payload property.** A text or a number is sent as its text. An object or an array is sent as JSON, and its part says so (`Content-Type: application/json`).
- **The parts are sent in the order the steps set them.**
- **Axx gives the request its `Content-Type`,** which names the boundary between the parts, so leave the header out. A `Content-Type` header of your own stays as you wrote it: Axx only adds the boundary to a multipart one.
- **A part step works on any request,** like the other payload steps: `… for 2nd ordered request`, `the 2nd ordered request payload part …`, `… for request on parcels`.
- **With an OpenAPI specification, the form is checked as a JSON payload is** ([Validate against OpenAPI](/guides/validate-openapi/#forms-and-uploads)).

An upload often answers with an id the next request needs. Keep it where a step checks it, with `$>name`, and use it in the 2nd request ([Use a value the service makes](/guides/keep-values/)):

```gherkin
Scenario: A shop files a claim with the photo it sent
  Given a POST request to /api/parcels/PX-DMG-3102/damage-photos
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
```

The parcels example has both scenarios in `features/damage-claims`.

## Values

[A value means what it says](/references/steps/#values), in a step that sets it and in one that checks it: `1200` is an integer, `"10115"` the string inside the double quotes, `PX-REG-1401` a string, and `undefined` a property removed, or a check that it is absent.

```gherkin
And the request payload properties are:
  | reference          | PX-REG-1401 |
  | weightGrams        | 1200        |
  | recipient.postcode | "10115"     |
```

- **Nothing is inferred.** `| weightGrams | 1200 |` sets the number, whatever the example held, and `"1200"` sends the string, to check that the service refuses it.
- **Checks compare types.** `| recipient.postcode | 10115 |` fails on the string "10115", and the failure says what to write.
- **In a step's text, the quotes hold the value:** `property priceCents is '690'` checks the integer, as `is 690` does, and `is '"690"'` the string.
- **A header is text.** One that reads as a number goes in double quotes: `| Retry-After | "5" |` in a table, and `the response header Retry-After is '"5"'` in a step's own text.

## Several requests in one scenario

Requests are numbered in the order a scenario adds them. The first is the default, which steps without an ordinal use; every other request is added, executed and checked with its ordinal:

```gherkin
Scenario: A registered parcel can be looked up by its reference
  Given a POST request to /api/parcels
  And a request payload using an application/json content example
  And the request payload property reference is 'PX-REG-1401'
  And a 2nd ordered GET request to /api/parcels/PX-REG-1401
  When the request is executed
  And the 2nd ordered request is executed
  Then the response status code is 201
  And the 2nd ordered response status code is 200
  And the response payload property reference is 'PX-REG-1401' for 2nd ordered response
```

- **Add a request before using it:** a step that uses the 2nd request fails unless a 2nd was added before it. `axx validate` says so, with the step that adds it.
- **A second `a GET request to …` adds the 1st again**, and fails: write it as `a 2nd ordered GET request to …`. `axx validate` shows the line to write.
- **A check names its response:** `the 2nd ordered response status code is 200`, or `… for 2nd ordered response` at the end of the other response steps. A check without one reads the 1st response.
- **The payload property steps take the ordinal either way:** `the 2nd ordered response payload property reference is 'PX-REG-1401'` says what the last line above says, and `the 2nd ordered request payload property reference is 'PX-REG-1401'` sets it on the 2nd request.

## Find an item in a list

A property can pick items out of a list with a JSONPath filter: `parcels[?(@.reference=='PX-REG-1401')].status` is the status of that parcel. The value a check compares is the list of what matched, so one match reads `'["delivered"]'`.

```gherkin
Then the response payload property parcels[?(@.reference=='PX-REG-1401')].status is '["delivered"]'
And the response payload property parcels[?(@.service=~/Next\sday\sair/)].reference is '["PX-REG-1401"]'
```

- **A path is one word**, without spaces. To match a text with spaces, use `=~` and a regular expression, where `\s` stands for the space.
- **`=~` matches the whole text**, as Jayway's JSONPath does: `/Next\sday/` doesn't match "Next day air", while `/Next\sday.*/` does.

## Redirects

| Request | Redirects it follows | The response the steps check |
|---|---|---|
| `GET`, `HEAD` | 301, 302, 303, 307 and 308 | the one the redirects lead to |
| `POST`, `PUT`, `PATCH`, `DELETE`, ... | `303 See Other`, with a `GET` | after a 303, the one it leads to |
| `POST`, `PUT`, `PATCH`, `DELETE`, ... | none of the others: 301, 302, 307 and 308 | the redirect itself |

A redirect the pack follows is not kept: its status, its `Location` header and the cookies it sets are not the response's, and the response steps cannot check them. The scenario's log shows the request as the step sent it and the status at the end, like `GET http://localhost:8080/api/parcels/PX-REG-1010 -> 200 OK (12ms, 412 bytes)`.

The `GET` that follows a 303 has no body and no `Content-Type`. It has the request's other headers, `Authorization` and `Cookie` only when the redirect stays on the same host or goes to a subdomain of it.

### Redirects left to the scenario

A `POST`, `PUT`, `PATCH` or `DELETE` answered with 301, 302, 307 or 308 has the redirect as its response. Check its status and its `Location` header, and send the request it leads to as the next ordered request. Say a service moved its API from `/api/v1` and answers the old paths with `308 Permanent Redirect`:

```gherkin
Scenario: A cancellation sent to the old API cancels the parcel through its redirect
  Given a 1st ordered DELETE request to /api/v1/parcels/PX-REG-1010
  And a 2nd ordered DELETE request to /api/parcels/PX-REG-1010
  When the 1st ordered request is executed
  And the 2nd ordered request is executed
  Then the 1st ordered response status code is 308
  And the response header Location is '/api/parcels/PX-REG-1010' for 1st ordered response
  And the 2nd ordered response status code is 204
```

The scenario sends both requests, then checks both responses: the redirect, where it leads, and the cancellation there.

## Cookies

The REST pack keeps no cookies. A `Set-Cookie` response header is never sent back: not with the scenario's later requests, and not to where a redirect leads. A request carries the cookies its scenario gives it, in its `Cookie` header (`the request header Cookie is '...'`), and nothing else, so scenarios running side by side never share cookies.

## Headers from custom steps

A custom step changes a request the pack's steps built, before it is executed, through the request's headers: `Header()` returns the headers it is sent with, and `Set`, `Add` and `Del` change them. `SetHeader(name, value)` does what the request header steps do. [Write custom steps](/guides/write-custom-steps/#change-a-rest-request) has an example.
