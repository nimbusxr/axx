---
title: Use a value the service makes
description: Keep a value a step finds, like an id, a tracking number or a barcode the service makes, with $>name, and use it in a later step with ${var:name}.
---

A scenario writes the values it uses: the reference of its parcel, the name of its shop. Some values it cannot write, because the service makes them: an id, a tracking number, a token, a barcode. A scenario keeps such a value where a step finds it, and uses it in a later step.

## Keep a value and use it

1. Where a step checks a value, write `$>` and a name in the value's place. The step then checks that there is a value there, whatever it is, and keeps it under that name.
2. In a later step, write `${var:` and the name, then `}`, where the value goes.

```gherkin
Then the response payload properties are:
  | reference  | PX-API-9301 |
  | trackingId | $>tracking  |
And the parcel-events kafka event named registered payload properties are:
  | $.reference  | PX-API-9301     |
  | $.trackingId | ${var:tracking} |
```

The first check keeps the tracking number the service made. The second one fails unless the event has that same number.

The run says what a step kept, in the step's log:

```text
$>tracking is "TRK-20260925-0007"
```

## What a kept value is

A kept value is the value the step found, with its type.

- **Alone, it is that value.** `| parcels | ${var:parcels} |` compares with the number `3` when the step found the number `3`, and with the text `3` when it found the text. A value [means what it says](/references/steps/#values), kept or written.
- **Inside a longer text, it is its text.** `/api/parcels/${var:reference}/label` and `"Barcode: ${var:barcode}"` have the value as text.
- **In double quotes, it is its text too.** `"${var:parcels}"` is the text `3`.

## Check the value's shape as well

A step that checks a value against a pattern keeps the value that matched. Write the pattern, a space, then `$>` and the name:

```gherkin
Then the response payload properties match:
  | barcode | ^PX[0-9]{11}$ $>barcode |
```

`$>barcode` alone in such a table keeps whatever is there.

## The rules

- **A value is kept where a step checks one.** A step that sets something up or does something keeps none: `$>name` in a request's payload is refused before the request is sent.
- **Nothing else sets one.** There is no step that sets a value, and no setting. For a value you know before the run, use a [property](/guides/configure-services/#keep-values-out-of-feature-files).
- **A scenario keeps a name in one place.** A second step that keeps the same name is refused, so a reader finds where a value comes from.
- **A step reads what the steps before it kept.** Every value of a step is filled in before the step runs, so a row cannot read what another row of the same table keeps. Write the step again and read the value there:

  ```gherkin
  Then the response payload properties are:
    | id | $>parcel |
  And the response payload properties are:
    | links.self | /api/parcels/${var:parcel} |
  ```

- **A step that fails keeps nothing,** and a kept value belongs to its scenario: the next scenario starts with none.
- **A kept value is never read again for references.** What a service answers stays what it answered, whatever it looks like.
- **For the text itself, use double quotes.** `"$>tracking"` is that text, and `$${var:tracking}` writes the reference itself.

## What axx says when something is wrong

`axx validate`, your editor and the run report these. `axx lint` reports the last one as a warning.

| Code | What is wrong |
| --- | --- |
| [`AXX-E0210`](/references/error-codes/#axx-e0210) | a `$>name` where the step keeps nothing, beside a value, with no space after a pattern, with something that is no name, or with a name the scenario already keeps |
| [`AXX-E0211`](/references/error-codes/#axx-e0211) | a `${var:name}` that no step before keeps, or that the same step keeps |
| [`AXX-E0841`](/references/error-codes/#axx-e0841) | a `$>name` that no later step reads: its row only checks that there is a value |

A step that checks a value in a way of its own may not be able to keep it. It fails with `AXX-E0210` and says so; nothing is kept without you knowing.

## Keep only what the service decides

A value the scenario can write is better written: `PX-API-9301` in a check says what the scenario expects, and `${var:reference}` does not. Keep a value only when the service makes it, and give each scenario [its own data](/guides/isolate-test-data/) for the rest.
