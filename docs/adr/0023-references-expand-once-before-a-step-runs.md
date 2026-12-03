# 0023: References expand once, before a step runs

- Status: Accepted
- Date: 2026-12-03

## Context

A feature names values it does not know when it is written with references: `${sys:name}` (a
property: axx.yaml's, `-D`, or one a service or a hook told the run), `${env:NAME}` and
`${token:name}`. Each step expanded them itself, if it did: an assessment of every step of every
pack found that about 60% of the values a feature writes never expanded, mostly checks (REST's
response checks, the property tables of gRPC, MCP and the databases, every queue's `received`),
file paths, names and patterns. Of those that did, a third expanded without marking an
`${env:..}` value as a secret, so a database password or a cloud key could show in a failure,
and some expanded twice, which undid a `$${` escape. Whether a reference worked depended on the
step: a scenario that compared a value a hook told the run with a service's answer could not.

## Decision

- **The engine expands every value a feature writes,** once, as it resolves a step's arguments
  (`internal/match`): every argument, every cell of the step's table, its doc string, and so the
  names, paths and patterns among them. A pack's parameter type gets its text expanded before it
  finds what the text names (a service, an element).
- **A step never expands a value of its own.** What it reads that a feature did not write (a
  file's contents, axx.yaml's settings, a step's raw text read at plan time) it expands as before.
- **A reference is text,** whatever it expands to (ADR 0014): a value is read by the rule first,
  and a value cell or argument that held a string expands into the quoted form of its text, which
  the step's own reading reads back as that text. `${sys:couriers.pin}` is the text 4711, never
  the number, as a PIN or a postcode must be.
- **What `${env:..}` gives is a secret,** masked in failures, reports and traces, wherever it is
  written. A default written in the feature (`${env:REGION:-local}`) is not: it is the feature's
  own text, and masking it would mask every word it is part of.

## Consequences

- A reference works the same in every step of every pack, a project's own included, and a new
  pack cannot get it wrong: its steps receive their values expanded.
- A told number cannot be checked as a number: a reference is text. No example needed one, and
  the rule keeps PINs and postcodes what they are.
- A step that used to see a reference as written now sees its value. A literal `${` is written
  `$${`, as in axx.yaml.
- An exported function that expands (web-core's `Expand`) keeps working for text that is not a
  step's value; on a step's value it would expand a second time.
