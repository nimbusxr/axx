# 0024: A step keeps a value it finds, for the steps after it

- Status: Proposed
- Date: 2026-12-06

## Context

A feature writes its values. Some it cannot write, because the service makes them while the
scenario runs: an id, a tracking number, a barcode, a token. A scenario that had to use one in a
later step (ask for the parcel the service just numbered, check that an event carries the number
the response gave) could not.

The usual answer is variables: a step that saves a value under a name, and a reference that reads
it. That gives every pack a family of steps that set (one for a response's property, one for a
row's column, one for an event's key), and features that read like programs: values set in one
place, by hand, and injected in another. A step that set a value from a feature's own text would
add nothing a property does not do already (`${sys:name}`).

## Decision

- **`$>name` keeps the value a step finds.** It stands where a step checks a value, in the
  value's place: the step then checks that there is a value there, whatever it is, a null too,
  and the value is kept as `name`. Where a step checks a value against a pattern, a pattern may
  come first, then a space (`^PX[0-9]{11}$ $>barcode`): the value must match, and is kept.
- **`${var:name}` reads it,** in any step after: expanded with the other references, once, before
  the step runs (ADR 0023). A value that is the reference and nothing else is the kept value with
  its type, so a number is compared as a number (ADR 0014); in a longer text, in double quotes
  and where only text fits, it is its text.
- **That is the only way a value is kept.** No step sets one, no setting does, and no pack's code
  can: the scenario's kept values are the engine's (`internal/kept`), which stores what a step
  found once the step has passed.
- **A step does nothing for it.** The engine gives the step its cell with a mark after the name
  (`$>barcode#7`, `internal/keepslot`). What reads a cell by the rule (`core.ParseValue`) reads
  that as a value that is any value, and what compares by the rule (`core.Value.Is`, and the
  comparison axx's packs share) gives what it found to the mark's slot. A step that compares in a
  way of its own gives what it found with `core.KeepOf`.
- **A value is kept where a step checks one.** A `$>name` in a step whose definition is a Given
  or a When is refused before the step runs, by `axx validate` too. A step that passed and found
  nothing for one fails, and says so: a feature is never told that a value was kept when none
  was.
- **A scenario keeps a name in one place,** and a step reads only what the steps before it kept:
  every cell of a step is filled in before the step runs, and the rows of a table have no order.
  A step that failed keeps nothing.
- **A kept value is never expanded.** It is what a service said: it is set aside while the other
  references of its text expand, so a `${token:..}` in it stays text.

## Consequences

- No step is added and no step's text changes. The checks of every pack that compare by the rule
  keep, a project's own packs' too, written as the guide to them already says.
- A step that compares text against text itself, or against a pattern with code of its own, does
  not keep until its pack says what it found (`core.KeepOf`): until then a `$>name` there fails
  the step, with the reason.
- A check whose value is `$>name` checks only that there is a value. `axx lint` warns on a name
  that is kept and never read, which would be a check of nothing.
- A step sees its cell with the mark, so a pack that prints a raw cell in a message of its own
  shows it; `core.KeepWritten` gives the cell as the feature wrote it.
- An unquoted cell that is `$>name` used to be that text. It is now a value to keep, and the
  text is written in double quotes.
- A step whose pack runs it in another process (through an axx host) cannot keep yet: the mark's
  slot is the run's.
