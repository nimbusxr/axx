---
title: Fixture factories
description: Generate schema-valid seeds, event payloads and mock bodies from a compact factory spec with axx fixtures, and catch drift when a schema changes.
---

Suites accumulate dozens of fixture files that share one schema: Kafka payloads for one Avro record, seed datasets for one set of tables, mock bodies for one API. Most of each file is boilerplate, and the day the schema gains a required field, every file needs the same edit. A **factory** keeps the shared shape once and each fixture as only its differences. `axx fixtures` expands them into ordinary files.

## The files

Everything lives next to the fixtures it produces:

```text
kafka/
  depot-scans.factory.yaml             # family, schema, identities
  depot-scans.prototype.yaml           # the shared shape
  scan-delivered.fixture.yaml          # one fixture: only its differences
  scan-out-for-delivery.fixture.yaml
  scan-delivered.json                  # generated
  scan-out-for-delivery.json           # generated
```

```yaml title="kafka/depot-scans.factory.yaml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx-factory.schema.json
factory:
  family: avro
  schema: ../schemas/depot-scan.avsc   # relative to this file
identity:
  - path: scanId                       # unique across every fixture
```

```yaml title="kafka/depot-scans.prototype.yaml"
data:
  parcelRef: PX-EXAMPLE-1
  location: Leipzig
  scannedAt: "2026-05-06T10:15:00Z"
```

```yaml title="kafka/scan-delivered.fixture.yaml"
data:
  scanId: SC-FIXTURE-DELIVERED
  status: DELIVERED
```

The fixture's file name is its name, and `scan-delivered.json` is what features reference, exactly as if you had written it by hand:

```json title="kafka/scan-delivered.json (generated)"
{
  "scanId": "SC-FIXTURE-DELIVERED",
  "parcelRef": "PX-EXAMPLE-1",
  "status": "DELIVERED",
  "location": "Leipzig",
  "scannedAt": "2026-05-06T10:15:00Z"
}
```

## Identities

An `identity:` entry names a field that tells fixtures apart, like `scanId` above. A fixture that gives it a value keeps that value; one that leaves it out gets one derived from its name (`prefix:` goes in front, and `format: uuid-name-based` makes it a UUID). Generation fails when two fixtures, of any factories, have the same value in identity fields of the same name, and names both fixtures.

- **Fields of different names never collide.** A shop's `key` and a pickup's `id` can both be `alder-stationery`. So can two identity fields of one fixture: each identity is checked on its own.
- **A namespace groups identities by what they identify.** Give identities a `namespace:` when their field names say too little. Different namespaces keep fields of one name apart: a depot's `id` and a shop's `id` can both be `leipzig`. One namespace compares fields of different names: a SQL seed's `shops.shop_id` and a registration payload's `shopId` that both create shops.

```yaml title="depots/depots.factory.yaml"
identity:
  - path: id
    namespace: depots     # a depot's id may equal a shop's
```

Before namespaces, identity values were unique across every identity field of every factory. To keep that, give every identity the same namespace.

## Reference other fixtures

A value can be another fixture, or part of one, with `$ref`: the path of its `*.fixture.yaml` (or `*.factory.yaml`) file, relative to the file that refers to it (a leading `/` starts at the directory of `axx.yaml`, or `fixtures.baseDir`), then `#` and a JSON Pointer into it.

```yaml title="seeds/handover.fixture.yaml"
data:
  parcel:
    $ref: ../parcels/express-berlin.fixture.yaml        # the whole fixture
  parcelId:
    $ref: ../parcels/express-berlin.fixture.yaml#/id    # one value of it
```

A reference sees the fixture as it is generated: its prototype, its defaults, and the identities derived for it. Keys next to `$ref` override what it brings. References that loop fail and name the loop; a path that names no fixture says what it was resolved to, and the fixtures it most likely meant.

A reference with no path before the `#` points into the fixture it is written in. A dataset uses it to say a value once: each scan below belongs to the manifest of the same seed, whose id is derived from the fixture's name.

```yaml title="seeds/handover.fixture.yaml"
data:
  manifests:
    - shop: fjord-outdoor
  scans:
    - location: Leipzig
      manifest_id:
        $ref: "#/manifests/0/id"                          # a value of this fixture's own row
    - location: Munich
      manifest_id:
        $ref: "#/manifests/0/id"
    - $ref: ../scans/damaged.fixture.yaml#/scans/0        # a whole row of another seed
      id: SC-HANDOVER-DAMAGED                             # with an id of its own
      manifest_id:
        $ref: "#/manifests/0/id"
```

In a dataset, a column's value or a whole row can be a reference. A row taken from another seed lies over the table's row template and under the columns written next to the `$ref`. It comes with that row's identities, so give it its own: two rows with one id fail generation. The parcels example's shop email seeds name their shop once this way (`features/shop-emails/seeds`).

## Leave a value out

A fixture overrides what its prototype sets, and `null` is a value like any other: it writes `null`. To leave a field out, write `undefined`, without quotes:

```yaml title="mocks/parcels/parcel-registered.fixture.yaml"
data:
  reference: PX-MOCK-0007
  status: REGISTERED
  lastLocation: undefined    # no such field in the body, whatever the prototype says
  deliveredAt: null          # the value null
  note: "undefined"          # the string
```

- **Nothing fills a field that is left out:** not the prototype, not a `defaults:` entry and not the schema's default. A field the schema requires cannot be left out, and generation says so.
- **It works wherever a fixture's values are:** in a fixture's or a prototype's `data` and `metadata`, at any depth, and next to a `$ref`, where it leaves out a key the reference brings. A prototype in another directory can leave out what the factory's prototype sets. It cannot stand for an element of a list: leave the element out.
- **An Avro record has every field,** so a field left out takes the schema's default, never the factory's. Without a schema default, generation fails.
- **In a dataset, the row has no such column,** and the database's default fills it. `null` is SQL's NULL. Only the YAML format tells the two apart: flat XML leaves both out, and CSV writes `null` for both.

The parcels example registers an order that names no service level this way, and the service chooses one (`features/register-parcels/requests`).

This is the rule every value in axx follows ([how values are read](/references/steps/#values)): `null` is null, `undefined` is no such property, and either word in quotes is the string.

## Compute a value

A value that is `${ name(arguments) }`, and nothing else, is computed by a function when the fixtures are generated. The generated file has the result:

```yaml title="seeds/shops/shops.prototype.yaml"
data:
  shops:
    api_key_hash: ${ sha256(api_key) }        # the hash of this row's api_key column
    webhook_auth: ${ base64(shop_id, ":", "s3cret") }
```

An argument is one of these:

| Argument | What it is |
| --- | --- |
| `"text"` or `'text'` | That text. |
| `42` | That number. |
| `recipient.postcode` | A field of the same fixture, by its dotted path. In a dataset, a column of the same row. |
| `$metadata.api.key` | A value the fixture keeps beside its data, for computing only. See [Values that are only for computing](#values-that-are-only-for-computing). |

A field or a `$metadata` value that is an object or a list can be an argument too, whole. A function of your own gets it as it is, with its lists, numbers and booleans. axx's own functions work on its JSON, written without spaces and with its keys in the order the fixture has them.

The values of a fixture can take from one another in any order. An argument can be a field that is itself computed, a field whose value a `$ref` into the same fixture brings, or an identity derived for the fixture. A `$ref` can name a value that is computed. axx works each value out as soon as what it needs is there:

```yaml title="seeds/handover.fixture.yaml"
data:
  manifests:
    - shop: fjord-outdoor
  scans:
    - manifest_id:
        $ref: "#/manifests/0/id"            # the manifest's id, said once
      label: ${ sha256(manifest_id, ":1") }  # computed from the id the reference brought
      check: ${ sha1(label) }                # computed from what was computed
```

Only a circular reference fails: two values that each need the other have nothing to start from. axx stops and names them.

axx has functions for hashing and encoding. Each takes one or more arguments and works on them joined together, one after another:

| Function | Gives |
| --- | --- |
| `sha256`, `sha512`, `sha1`, `md5` | the hash, in lowercase hexadecimal |
| `base64` | Base64 |
| `base64url` | URL-safe Base64 without padding, as the parts of a JWT are |
| `hex` | lowercase hexadecimal |

Anything else is a function of your own, which a pack of the project adds: a check digit, a token in your service's format, a value only a running service can issue. [Compute a fixture's value](/guides/write-custom-steps/#compute-a-fixtures-value) shows how. There are two kinds:

- **A pure function** depends only on its arguments. axx calls it again on every `axx fixtures generate` and `axx fixtures check`. axx's own functions are pure.
- **A recorded function** may ask something that runs, such as the service of your local stack that issues label numbers. `axx fixtures generate` calls it once for each set of arguments and keeps the result in a file, which everything else reads.

### Values that are only for computing

Some values are what a computed value is made of, and are no column or field themselves: a key a table stores only the hash of, the parts of a token. A fixture keeps them under `metadata:`, beside `data:`. An expression reads them as `$metadata.` and a dotted path. A generated file never has them.

```yaml title="seeds/shops/shops.prototype.yaml"
metadata:
  api:
    key: example-test-key            # no column: the table keeps only its hash
data:
  shops:
    plan: standard
    api_key_hash: ${ sha256($metadata.api.key) }
```

```yaml title="seeds/shops/kestrel.fixture.yaml"
metadata:
  api:
    key: kestrel-test-key            # only what differs
data:
  shops:
    - shop_id: kestrel-books
```

The seed of `kestrel` has one row, whose `api_key_hash` is the hash of `kestrel-test-key`. It has nothing of `metadata`.

- **`metadata` is written where `data` is,** and merges the same way: the factory's `metadata:`, then the prototype's, then a prototype's in the fixture's own directory, then the fixture's. A fixture says only what differs.
- **It works in every family,** for a JSON document as for a dataset's rows.
- **A value of `metadata` can be computed, or a `$ref`.** A `$ref` with no path before the `#` names the fixture's data, as in `data`: `task: { $ref: "#/tasks/0/id" }` keeps a row's id for the expressions that need it.
- `axx fixtures check` computes the values again, so a change of `metadata` shows as fixtures to generate again.

A function of your own can take everything it needs as one object. This seed puts a sorting job in a state whose `context` column holds bytes only the service can read. The function builds them from what `metadata` says of the job:

```yaml title="seeds/jobs/jobs.prototype.yaml"
metadata:
  sorting:
    lane: A
    bays: [7, 9]
data:
  depots.job_states:
    state: SORTING
    job_id:
      $ref: "#/depots.jobs/0/id"
    context: ${ sortContext($metadata.sorting, job_id) }
```

`sortContext` is given the object and the job's id, and returns the column's value. For a PostgreSQL `bytea` column that is the bytes in hexadecimal after `\x` ([Seed](/guides/seed-and-query-sql/#seed)). [Compute a fixture's value](/guides/write-custom-steps/#compute-a-fixtures-value) shows how to write such a function.

### The recorded results file

A recorded function's results are kept in `axx-fixtures.pairings.yaml`, next to `axx.yaml` (in `fixtures.baseDir`). `axx fixtures generate` writes it once a fixture uses a recorded function; a project with none has no such file.

```yaml title="axx-fixtures.pairings.yaml"
# GENERATED by axx fixtures - do not edit.
issueLabel:
  version: "1"
  pairings:
  - args:
    - PX-REG-1301
    - EXPRESS
    value: PX00000413015
  - args:
    - PX-REG-1302
    - STANDARD
    value: PX00000413023
```

This one is of a pack's `issueLabel` function, which asks the labels service for a parcel's barcode: a fixture says `barcode: ${ issueLabel(reference, serviceLevel) }`. Each function has the version its results were recorded with, and one entry for each set of arguments a fixture calls it with: the arguments as text, and the value the function gave.

- **Commit it.** `axx fixtures check` and `axx fixtures explain` read the values from it and never call the function, so CI needs nothing running. It stays committed when the generated fixtures are gitignored (`output: { ignored: true }`).
- **Generate calls the function only for what the file lacks.** A new fixture, or new arguments, are recorded on the next `axx fixtures generate`, with whatever the function asks running. Until then, `axx fixtures check` fails and names the call that has no recorded result.
- **Never edit it by hand.** Its checksum is in `axx-fixtures.manifest.yaml`, and a file that no longer matches is refused ([`AXX-E0903`](/references/error-codes/#axx-e0903)): its values go into the fixtures, so an edit would make them wrong without anything noticing. Revert the edit, or delete the file and generate again to record every result anew.
- **A new version records again.** When a function's version changes, its recorded results no longer count: `axx fixtures check` fails and says both versions, and the next `axx fixtures generate` calls the function for every entry.
- **Unused entries go.** Generate drops the results no fixture asks for any more.

## Generate and check

```sh
axx fixtures generate   # write the fixture files, the manifest and lint rules
axx fixtures check      # CI: regenerate in memory and compare, without writing
```

- **Generation is a development-time step.** Nothing is generated during `axx run`; features cannot tell a generated fixture from a hand-written one.
- **Output is deterministic.** The same spec always produces the same bytes, and every output is validated against the schema (the Avro schema here, so a `status` that is not one of its symbols fails) before it is written.
- **The tool only touches files it owns.** `axx-fixtures.manifest.yaml` records them with their checksums. A managed file that was edited by hand is refused, never overwritten: move the change into the spec.
- **Identities become lint rules.** Generation refuses two fixtures that claim one identity value (`AXX-E0902`), and a fixture that omits one gets a value derived from its name, so it is unique by construction. Each `identity:` entry also produces a rule in `axx-lint.generated.yaml`, which `lint.include` pulls into [`axx lint`](/guides/isolate-test-data/), so a hand-written file beside the generated ones that reuses a value fails too. The rule reads the files in the format the factory writes: JSON, YAML, XML, or a seed's YAML, flat XML or CSV.

When the schema gains a required field, generation fails and names every fixture that lacks it. Add it once to the prototype (or a `defaults:` entry) and regenerate.

## Where a value comes from

A generated value comes from the fixture, a prototype overlay, the prototype, a `defaults:` entry or the schema's default, and it may get there through a `$ref`, an expression or an identity. `axx fixtures explain` names the source to edit, and the place in it:

```sh
axx fixtures explain kafka/scan-delivered.json location
```

```text
location = "Leipzig"
  in kafka/scan-delivered.json, fixture scan-delivered of kafka/depot-scans.factory.yaml
  set by the prototype at data.location in kafka/depot-scans.prototype.yaml
```

The path is dotted, with indices (`recipient.postcode`, `items[0].sku`); a dataset's starts with its table (`parcels.manifest_lines[0].weight_grams`). A fixture's `*.fixture.yaml` works in place of the file it generates. With `--json`, the origins come as a list, outermost first: a `$ref`, then the source of what it points at.

A payload the cloud wraps and encodes on its way to your service, such as a Pub/Sub push envelope with the message base64-encoded in it, is not a fixture to build: publish the message itself, and the emulator's push subscription delivers the envelope ([Send a service messages](/guides/test-cloud-services/#send-a-service-messages)).

## Families

| Family | Produces | Schema |
| --- | --- | --- |
| `avro` | Kafka payload JSON | an `.avsc` file |
| `json` | any JSON: mock bodies, request payloads, messages | JSON Schema, an OpenAPI component (`api.yaml#/components/schemas/Name`), or an AsyncAPI message's payload (`asyncapi.yaml#/components/messages/Name`) |
| `yaml` | record-shaped YAML | the same as `json` |
| `xml` | XML documents | an XSD |
| `protobuf` | canonical proto-JSON | a `.proto` file or a descriptor set, with the message (`<file>.proto#pkg.Message`, `<set>.desc#pkg.Message`) |
| `dataset` | SQL seeds: YAML datasets, flat XML or CSV directories | optional SQL: a file, or a folder of migrations |

A JSON Schema can reference definitions in other local files, by a path relative to the schema holding the `$ref`, with or without a fragment: `"$ref": "address.schema.json"` or `"$ref": "common/money.schema.json#/$defs/Money"`. A failure a referenced file's rule causes names that file. Remote schemas are not fetched: save them next to yours.

For `dataset`, the prototype is a row template per table, and identities are `table.column` paths enforced per row. `options: { format: xml }` or `{ format: csv }` in the factory writes flat XML or a CSV directory instead of YAML. The parcels example generates its rejected manifest lines as flat XML:

```yaml title="seeds/manifests/xml/manifests-xml.factory.yaml"
factory:
  family: dataset
  options: { format: xml }
  schema: ../../../../infra/postgres/init/01-schema.sql
```

A dataset's schema is SQL that axx reads, never a database. From it, axx learns each table's columns, which ones every row must fill, and the foreign keys that decide the order a seed's rows are inserted in:

- **A row must fill a column** that is NOT NULL, or part of the primary key, unless it has a default or the database fills it: an identity, a serial, an auto-increment, or a computed column.
- **A later statement changes a table** as the database would: an added, dropped or renamed column, a column made NOT NULL or given a default, a renamed or dropped table. axx reads the SQL of PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, Db2 and SQLite.
- **A folder is read in the order of its files' names.** When a migration tool decides the order (Flyway runs `V2` before `V10`), point the schema at one file of the tables the migrations leave, which the database writes with its own tool: `pg_dump --schema-only`, `mysqldump --no-data` or `mariadb-dump --no-data`, SqlPackage's extract to one file for SQL Server, `DBMS_METADATA.GET_DDL` for Oracle, `db2look -e` for Db2, or the `sql` of SQLite's `sqlite_master`. Db2's tool names every table with its schema, and a name without one finds it.

A [hook](/guides/run-hooks/) in `axx.yaml` can write that file before `axx fixtures generate`, with a script that runs your migrations as your service does, on a database of your own, then has the database write its schema:

```yaml title="axx.yaml"
hooks:
  commands:
    - before: fixtures generate
      command: ./scripts/write-schema.sh   # pg_dump --schema-only ... > fixtures/schemas/parcels.sql
```

```yaml title="seeds/parcels/parcels.factory.yaml"
factory:
  family: dataset
  schema: ../../fixtures/schemas/parcels.sql
```

## Project settings

```yaml title="axx.yaml"
fixtures:
  sources: ["../infra/wiremock"]      # extra roots, e.g. mock bodies served by a container
  output: { ignored: true }           # generated files are gitignored, not committed
  conformance:                        # lint hand-written files against a schema too
    - name: seeds match the database schema
      filePatterns: ["seeds/*.yaml"]
      schemaType: dataset
      schemaRef: ../infra/postgres/init/01-schema.sql
```

With `output: { ignored: true }`, generated files are derived on demand instead of committed: Axx maintains an exact `.gitignore` in each output directory, and a fresh clone runs `axx fixtures generate` once before `axx run`. The specs, the manifest and the generated lint rules stay committed; they are what reviewers read.

In CI, check before you generate:

```sh
axx fixtures check      # the sources, the committed manifest and any generated files agree
axx fixtures generate   # write the ignored outputs this checkout lacks
axx run
```

A fresh clone checks clean: the ignored outputs it lacks pass when the committed manifest records what the sources produce. Changed sources whose manifest was not generated again fail, and so does a generated file edited by hand. The other order would hide a stale manifest, because generate brings it up to date.

`conformance` rules check files that no factory owns, so hand-written seeds are held to the same schema.

## Adopt existing files

You do not need to write specs for fixtures you already have. Adoption reads existing files, puts the values they all share into the prototype, keeps each file's differences in its own `*.fixture.yaml`, and proposes identity candidates for you to review. It only writes anything if regenerating from the new spec reproduces the originals exactly.

Try it first with `--dry-run`, which does everything but write:

```sh
axx fixtures adopt --family json --schema openapi/parcels.yaml#/components/schemas/Parcel \
  --files 'mocks/parcels/*.json' --factory parcel-bodies --dry-run
```

```text
  decoded 3/3 files (family: json)
  prototype: 4 field(s) (the values every adopted file shares)
  identity candidates, not declared: id (distinct in all 3), trackingNumber (distinct in all 3); declare the ones that identify a fixture with --identity <path>
  would write mocks/parcels/parcel-bodies.factory.yaml + 3 *.fixture.yaml + parcel-bodies.prototype.yaml
  semantic round-trip: 3/3 deep-equal. 0 file(s) will be reformatted by `axx fixtures generate`, 0 semantic changes.
  next: axx fixtures generate
```

- **The prototype takes only what every file shares.** A value two files of three happen to have stays in those two files, so no fixture's customer or tenant becomes every new fixture's default. `--prototype common` takes each field's most common value instead.
- **Identities are yours to declare.** A candidate is a string field whose value is distinct in every file, which is what an identity looks like, but not proof of one: an email or a domain can be distinct in three examples by chance. Declare the ones that identify a fixture with `--identity` (repeatable); the factory file lists the others as comments.
- **A field a file lacks stays out.** When generating would fill in a field a file does not have, from the schema's default or, with `--into`, from the factory's prototype, its fixture gets `undefined` there ([Leave a value out](#leave-a-value-out)). The report says how many fields were left out.
- **A refusal says what would change.** When regenerating would not reproduce the originals, adoption lists the paths that would differ and writes nothing. Seed layouts whose maps are keyed by document ID (`orgs: {alpha: {...}}`) often do this: adopt the records as a factory of their own, then reference them from the layout with `$ref`.

```sh
axx fixtures adopt --family json --schema openapi/parcels.yaml#/components/schemas/Parcel \
  --files 'mocks/parcels/*.json' --factory parcel-bodies --identity id
axx fixtures adopt --into parcel-bodies --files 'mocks/returns/*.json'   # more files into the same factory
axx fixtures generate
```

`--into` adds files to an existing factory, with its prototype and identities.
