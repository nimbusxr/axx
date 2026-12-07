---
title: Write custom steps
description: Add your own Gherkin steps as a Go pack that shares the context of Axx's packs.
---

Custom steps sit next to the steps of Axx's packs and are used the same way in feature files. They live in a **pack** of your own: Go code that builds on Axx's core, like Axx's packs, and works on the same context their steps use.

## Create a pack

Create a pack and add it to the project in one go:

```console
$ axx pack new ./steps
created the steps pack in ./steps and added it to axx-packs.yaml
its example step: Then the steps pack is loaded
```

A pack is a Go package that exports `Pack()`. Its steps receive the scenario, and from it every pack's context: the services registered in the scenario and their state. A custom step sees exactly what the steps of Axx's packs set up, and their steps see what it adds.

```go title="steps/pack.go"
package steps

import (
	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/sql"
)

func Pack() core.Pack { return pack{} }

type pack struct{}

func (pack) Manifest() core.Manifest {
	return core.Manifest{
		Name: "steps",
		Steps: []core.StepDef{{
			ID:       "steps.rows",
			Keyword:  "Then",
			Expr:     "the {word} table on {dbService} holds {int} row(s)",
			Doc:      "Counts the rows of a table on a registered database.",
			Examples: []string{"Then the parcels.manifest_lines table on parcels-db holds 3 rows"},
			Run: func(sc *core.Scenario, a core.Args) error {
				db := a.Value(1).(*sql.Service) // {dbService} resolves to the registered service
				sel, err := db.Query(sc.Context(), a.String(0), "SELECT * FROM "+a.String(0))
				if err != nil {
					return err
				}
				if got := len(sel.Rows); got != a.Int(2) {
					return core.Fail("rows in "+a.String(0), a.Int(2), got)
				}
				return nil
			},
		}},
	}
}
```

The contexts:

| Pack | Context | Holds |
|---|---|---|
| `rest` | `rest.Context(sc)` | REST services, their requests in order, and each request's response (`Exchange()`) |
| `sql` | `sql.Context(sc)` | databases with their connection pool (`DB`), selections, triggers; `Query`, `AddSelection` |
| `mongo` | `mongo.Context(sc)` | MongoDB databases (`DB()`) and their selections |
| `mock` | `mock.Context(sc)` | mocked (WireMock) services |
| `kafka` | `kafka.Context(sc)` | Kafka services, their topic clients (`Topic(name)`) and the events drafted for each topic |

Every context has `Service(name...)` (no name: the default, the first registered), `Services()` and `AddService(...)`, and `sql.Connect`, `mongo.Connect` and `mock.NewService` create services the way the packs' own steps do. Report failed expectations with `core.Fail(message, expected, actual)` so reports show both values, and keep state of your own in a `core.NewStateKey`: it is per scenario, like the packs' contexts.

A step parameter that names a file is a `{filepath}`, and a step whose `key | value` table has file properties names them in `TableTypes`: `map[string]string{"schema": "filepath"}` for a file the step reads, or `"url"` for a URL whose `file://` form names a file that may appear only during the run. Read the file with `sc.Suite().ResolvePath(a.String(0))`, which looks in the `resources` directories and next to `axx.yaml`: that is where editors look to link the value, complete its path and flag a missing file ([Set up your editor](/guides/set-up-your-editor/)).

The first `axx` command that needs the project's steps prepares Axx with the pack, like any other pack in `axx-packs.yaml` ([Choose packs](/guides/use-packs/)).

## Use the step

Once the pack is listed in `axx-packs.yaml`, its steps are used like any other step: `axx steps` lists them, `axx steps search` finds them, and `axx validate` checks feature lines against them. `axx docs export --out <dir>` writes the reference of the project's packs, yours included: a page per pack, with its steps, their documentation and examples.

## Read a table's values

A table of values follows [the rule every pack follows](/references/steps/#values): `42` is an integer, `"42"` the string, and an empty cell an error that says what to write. Say what its cells are in the step's `Table`, and `axx validate` and the editors report the cells the rule cannot read:

```go title="steps/pack.go"
Table: &core.TableDoc{
	Columns:   []string{"JSONPath", "value"},
	Values:    core.JSONValues, // core.TextValues where only text fits
	Undefined: true,            // the cells take `undefined`
},
```

In the step, read each cell with `core.ParseValue`, or `core.ParseText` where only text fits. Fail the step with the error either returns:

```go
pairs, err := a.Table.Pairs()
if err != nil {
	return err
}
for _, p := range pairs {
	v, err := core.ParseValue(p.Value, p.Null, true)
	if err != nil {
		return fmt.Errorf("%s: %w", p.Key, err)
	}
	// v.Str() gives a string, v.JSON() any value as JSON; v.Undefined() and v.IsNull() say which it is.
}
```

A check of your own compares by the same rule with `v.Is`, given what the source holds as JSON. Types must match, so `2` is no decimal `2.0`, and `"42"` no number:

```go
if !v.Is(actualJSON) {
	return core.Fail("the carrier code differs", p.Value, actualJSON)
}
```

A check written so also keeps a value for the steps after it, with nothing more to write. Where a feature has `$>name` in the value's place ([Use a value the service makes](/guides/keep-values/)), `v.Is` takes what the source holds, whatever it is, and axx keeps it once the step has passed.

A check that compares in a way of its own, text against text or against a pattern, says what it found with `core.KeepOf`:

```go
if _, keep, ok := core.KeepOf(a.String(1)); ok {
	found, _ := json.Marshal(carrier) // what the step found, as JSON
	keep.Found(string(found))
	return nil
}
```

Two more things help a feature's author:

- Give the step its `Keyword`. A step that sets something up or does something (`Given`, `When`) keeps nothing, and axx refuses a `$>name` in it before it runs.
- In a message of your own, `core.KeepWritten(p.Value)` is the cell as the feature wrote it.

A `{string}` the step sets something to or checks something against is a value too, read by the same rule. Say so, by the argument's place, and `axx validate` and the run report what the rule cannot read (`'5'` asks for `'"5"'`):

```go title="steps/pack.go"
Expr:     "the {word} carrier code is {string}",
TextArgs: []int{1}, // a.String(1) is the text; TypedArgs for any type, which the step reads with core.ParseValue
```

A name that finds something, or a pattern, is not a value: leave it out.

## Change a REST request

A custom step can change a request the rest pack's steps built, until it is executed: sign it, or give it a token the service expects. A request's headers are the ones it is sent with:

- `Header()` returns them, and `Set`, `Add` and `Del` change them, as with Go's `http.Request.Header`.
- `SetHeader(name, value)` does what the request header steps do: `Content-Type` and `Accept` replace an earlier value, and other headers get one more.
- When the request is sent, it gets `Accept: */*`, its payload's `Content-Type` and a `User-Agent` if it has none. `Exchange().RequestHeader` has the headers it was sent with, and `Exchange().Header` the response's.

This step signs a request's payload for a service that checks an `X-Signature` header, like a carrier's scan webhook:

```go title="steps/pack.go"
{
	ID:       "steps.sign",
	Keyword:  "Given",
	Expr:     "the request is signed with the key {string}",
	Doc:      "Signs the default REST service's request: an X-Signature header with the HMAC-SHA256 of its payload.",
	Examples: []string{"Given the request is signed with the key '${env:CARRIER_KEY}'"},
	Run: func(sc *core.Scenario, a core.Args) error {
		svc, err := rest.Context(sc).Service()
		if err != nil {
			return err
		}
		req, err := svc.Request(0)
		if err != nil {
			return err
		}
		if req.Payload == nil {
			return errors.New("the request has no payload to sign")
		}
		mac := hmac.New(sha256.New, []byte(a.String(0)))
		mac.Write([]byte(*req.Payload))
		req.Header().Set("X-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		return nil
	},
},
```

```gherkin nocheck
Scenario: A carrier's signed scan is accepted
  Given a POST request to /api/scans
  And a request payload using an application/json content example
  And the request is signed with the key '${env:CARRIER_KEY}'
  When the request is executed
  Then the response status code is 202
```

The step signs the payload as the steps before it left it, so it comes after the payload steps.

## Make data from fixtures

A pack that makes data of its own, a stream of records, say, can make it from the project's [fixture factories](/guides/fixture-factories/). The `fixtures` package gives it one fixture's values for an instance it names, as `axx fixtures check` resolves them, without writing a file:

```go
lib, err := fixtures.Load(fixtures.DefaultConfig("data"))
if err != nil {
	return err
}
parcel, err := lib.Fixture("parcels/parcels#standard")
if err != nil {
	return err
}
for i := range count {
	scope := fixtures.InstanceScope{Discriminator: fmt.Sprintf("%s|%d", runID, i)}
	instance, err := lib.Instance(parcel, fixtures.Input{Scope: scope})
	if err != nil {
		return err
	}
	send(instance.Data.CompactJSON(), instance.Identities["reference"])
}
```

The same fixture and scope give the same bytes. An identity the data has no value for derives one from the scope, so give each instance a discriminator of its own: `Instance` claims no identity, and keeping them unique is the pack's to do. `Input.Overrides` sets values, `Input.Documents` resolves `$ref`s to other documents, and a reference that names no fixture fails with `AXX-E0911`.

## Compute a fixture's value

A value of a fixture that is `${ name(arguments) }` is computed by a function as the fixtures are generated ([Compute a value](/guides/fixture-factories/#compute-a-value)). axx has functions for hashing and encoding; a pack adds the project's own with `FixtureFunctions` in its manifest. This one gives a parcel reference its check digit:

```go
FixtureFunctions: []core.FixtureFunction{{
	Name: "checkDigit",
	Doc:  "the check digit of a parcel's reference",
	Apply: func(call *core.FixtureCall) (string, error) {
		if len(call.Args) != 1 {
			return "", errors.New("checkDigit takes one argument: the reference")
		}
		return checkDigit(call.Args[0]), nil
	},
}},
```

```yaml title="labels/labels.prototype.yaml"
data:
  check: ${ checkDigit(reference) }
```

- **The arguments arrive as text** in `call.Args`: a literal as written, and a field's name as that field's value. `call.Instance` names the fixture the value is for: derive from it a value that must differ from one fixture to the next, so that it is the same on every run.
- **They arrive as values too,** in `call.Values`, one for each of `call.Args`: a string, a number (`int`, or `float64` for one with a fraction), a `bool`, and an object or a list whole, as a `map[string]any` or a `[]any` of such values. In `call.Args` an object or a list is its JSON. Read an object from `call.Values`:

  ```go
  Apply: func(call *core.FixtureCall) (string, error) {
  	sorting, ok := call.Values[0].(map[string]any)   // ${ sortContext($metadata.sorting, job_id) }
  	if !ok {
  		return "", errors.New("sortContext takes what the fixture's metadata says of the sorting, then the job's id")
  	}
  	return `\x` + hex.EncodeToString(encode(sorting, call.Args[1])), nil   // the bytes of a PostgreSQL bytea column
  },
  ```
- **A function is pure unless it says otherwise.** It must give the same value for the same call: `axx fixtures check` calls it again and compares.
- **A recorded function** (`Recorded: true`, with a `Version`) may ask a running service. Only `axx fixtures generate` calls it, between its `Before` and `After`, which start and stop what it needs. Its results go to `axx-fixtures.pairings.yaml`, and everything else reads them from there ([The recorded results file](/guides/fixture-factories/#the-recorded-results-file)). Change `Version` when the same arguments give another value: generate then records them again.
- **The name is the project's:** a function named like one of axx's own, or like another pack's, stops the command.

## Produce to a Kafka service

Steps that publish in a way of their own can still reach a Kafka service the scenario declared as the publish steps do, with its connection, its security and its serializers:

```go
svc, err := kafka.Context(sc).Service()
if err != nil {
	return err
}
client, err := svc.Producer(sc, "depot-scans")
if err != nil {
	return err
}
serializer, err := svc.Serializer(sc, "depot-scans")
if err != nil {
	return err
}
value, err := serializer.AvroJSON(ctx, schema, payload)
if err != nil {
	return err
}
client.Produce(ctx, &kgo.Record{Topic: "depot-scans", Value: value}, nil)
```

`Producer` is the client the publish steps use: the run closes it, so don't. To produce at a rate it isn't tuned for, make a client of your own from `ProducerOpts`, and close that one.

`Serializer` writes values as the topic's producer does, with its Schema Registry and the Confluent wire format. It has a method for each kind of schema:

| Method | Writes |
| --- | --- |
| `AvroJSON(ctx, schema, payload)` | a payload in Avro's JSON encoding, with an `.avsc`'s text |
| `AvroValue(ctx, schema, value)` | a value already in Avro's generic form |
| `JSONSchemaValue(ctx, schema, payload)` | a JSON payload, with a JSON Schema's text |
| `ProtobufJSON(ctx, protoFile, message, payload)` | a payload in proto JSON, as a message of a `.proto` file |
| `Key(ctx, key)` | a key that is text |

## Hold your records to the contract

When the Kafka service has an `asyncapi` row, the publish steps check every event against the contract before it is sent. Your own steps get the same check from `CheckContract`:

```go
svc, err := kafka.Context(sc).Service()
if err != nil {
	return err
}
key := "LEJ|SHP-4101"
payload := `{"shipmentId":"SHP-4101","weightGrams":1200}`
record := kafka.Record{Topic: "depot-scans", Partition: -1, Key: &key, Value: &payload}
if err := svc.CheckContract(sc, record, true); err != nil {
	return err
}
```

- `true` says the scenario sends the record. Pass `false` for a record your step found on a topic.
- A `Partition` of `-1` says the producer has not picked one yet.
- Without an `asyncapi` row, the check does nothing.

## Read a Kafka service's records

`Deserializer` reads records as the consumer checks do: with the topic's deserializers and the schema each record names in the Schema Registry.

```go
deserializer, err := svc.Deserializer(sc, "depot-scans")
if err != nil {
	return err
}
record, err := deserializer.Decode(ctx, rec)
```

The key and the value come back as text: an Avro value as Avro's text form of it, a JSON Schema value as its JSON, and a Protobuf value as proto JSON. `record` also has the schema IDs, the headers and the record's metadata, ready for `CheckContract`.

## Run your own partitioner

Axx can't run a Java partitioner class, so your pack registers a Go version of it under the class name your services use:

```go
func init() {
	kafka.RegisterPartitioner("com.parcels.kafka.BuildingPartitioner",
		func(topic string, key, value []byte, partitions int) int {
			building, _, _ := bytes.Cut(key, []byte("|"))
			return kafka.DefaultPartition(building, partitions)
		})
}
```

A topic client then names the class as your service's configuration does:

```gherkin
Given a depot-scans kafka topic client with the following properties:
  | producer.partitioner.class | com.parcels.kafka.BuildingPartitioner |
```

- The function gets the key and the value as the serializers wrote them, and the topic's number of partitions. It returns a partition from 0. Any other number fails the publish, with a message that names the partitioner, the partition it gave and how many the topic has.
- `kafka.DefaultPartition` is Java's default partitioner: the key's murmur2 hash, modulo the number of partitions. Use it to hash a part of the key as your Java class does.
- The Go version must give the same partition as the Java class. To check that it does, publish through it and check where your service's own records land, with `the depot-scans kafka event named scanned metadata is:` and a `partition` row.

A Java partitioner can throw when it can't place a record: a key whose building has no partitions of its own, say. For a Go version that does the same, register it with `kafka.RegisterRefusingPartitioner`. Its function also returns an error, and an error fails the publish with its reason:

```go
// The partitions each building's records go to.
var pools = map[string][]int{"LEJ": {0, 1, 2}, "MUC": {3, 4, 5}}

func init() {
	kafka.RegisterRefusingPartitioner("com.parcels.kafka.PoolPartitioner",
		func(topic string, key, value []byte, partitions int) (int, error) {
			building, _, _ := bytes.Cut(key, []byte("|"))
			pool, ok := pools[string(building)]
			if !ok {
				return 0, fmt.Errorf("building %s has no pool", building)
			}
			return pool[kafka.DefaultPartition(key, len(pool))], nil
		})
}
```

A record with the key `HAM|SHP-4108` then fails its publish step with:

```text
publishing the depot-scans kafka event: partitioner com.parcels.kafka.PoolPartitioner gave the record no partition: building HAM has no pool
```

If your pack produces records itself, with `Producer` or a client made from `ProducerOpts`, the Kafka client's own error for such a record says neither the partitioner nor the reason. Ask for the reason with `kafka.PartitionRefusal(record)` once the record has failed. It returns the reason once, and `nil` for a record no partitioner refused.

## Tell steps apart in a hook

A hook around a step can ask which step it is: `sc.Step()` gives its text and line, and once it matched, `Definition`, the `ID` of the step it matched, and `Pack`, the pack that registered it. Those stay the same however the feature words the step, so a hook can act on what a step is:

```go
Hooks: []core.Hook{{
	ID:    "steps.wait-before-publishing",
	Phase: core.BeforeStep,
	Run: func(sc *core.Scenario) error {
		if step := sc.Step(); step != nil && step.Pack == "kafka" {
			return waitForTheConsumers(sc)
		}
		return nil
	},
}},
```

## Give agents a tool

A pack can also give coding agents tools of their own, in `axx mcp`: `Tools` in its manifest. A tool looks at the scenario an agent keeps open with `steps_try`, the one its steps ran in, and returns data (and images) for the agent. The web-core pack's `web_page` shows the page the steps led to ([Set up agents](/guides/set-up-agents/#mcp-server)).

```go
Tools: []core.Tool{{
	Name:        "steps_manifest_lines",
	Description: "The manifest lines the session's steps imported, as the importer stored them.",
	ReadOnly:    true,
	Input:       json.RawMessage(`{"type": "object", "properties": {}}`),
	Run: func(call *core.ToolCall) (*core.ToolResult, error) {
		db, err := sql.Context(call.Scenario).Service()
		if err != nil {
			return nil, err
		}
		sel, err := db.Query(call.Context, "manifest_lines", "SELECT * FROM parcels.manifest_lines")
		if err != nil {
			return nil, err
		}
		return &core.ToolResult{Data: map[string]any{"rows": sel.Rows}}, nil
	},
}},
```

Name a tool after its pack, and describe what it gives and when to use it: agents choose tools by their descriptions. The input is checked against its JSON Schema before `Run`.

## Add a command

A pack can add commands to axx's own: `Commands` in its manifest. An axx built with the pack has them beside its own, as the demo pack has `axx demo`. This one writes a depot's labels for the day:

```go
Commands: []core.Command{{
	Name:  "labels",
	Args:  "<depot>",
	Short: "Write a depot's labels for the day",
	Long:  "Writes the labels of every parcel the depot ships today, one ZPL file each, into the folder --out names.",
	MinArgs: 1, MaxArgs: 1,
	Flags: []core.Flag{{Name: "out", Short: "o", Usage: "the folder the labels go to", Default: "labels"}},
	Run: func(call *core.CommandCall) error {
		labels, err := writeLabels(call.Context, call.Args[0], filepath.Join(call.ProjectDir, call.Flags["out"]))
		if err != nil {
			return err
		}
		return call.Emit(map[string]any{"labels": labels}, func(w io.Writer) error {
			_, err := fmt.Fprintf(w, "wrote %d labels\n", len(labels))
			return err
		})
	},
}},
```

- **`call.Emit`** gives the command's answer: as data with `--json`, as the text the function writes without.
- **`call.Settings`** reads the pack's section of axx.yaml, and `call.ProjectDir` is where axx.yaml is.
- **A command with `Commands` of its own** groups them, like `axx controls check`.
- **People and agents find it.** `axx pack show <pack>` lists a pack's commands, for one of the project's own too, by its name or its entry in axx-packs.yaml. The MCP server's `config_show` lists every command the project's packs add. `axx <command> --help` says what `Long` says.

## Run something before or after a command

A pack can run code before or after one of axx's commands, or a command a pack adds: `CommandHooks` in its manifest. This one writes the carriers' rate card the fixtures read, from the rates service's export, before `axx fixtures generate`:

```go
CommandHooks: []core.CommandHook{{
	Command: "fixtures generate",
	Phase:   core.BeforeCommand,
	Doc:     "Writes the carriers' rate card the fixtures read, from the rates service's export.",
	Run: func(call *core.CommandHookCall) error {
		var s struct {
			RateCard string `json:"rateCard"`
		}
		if err := call.Settings(&s); err != nil || s.RateCard == "" {
			return err
		}
		fmt.Fprintf(call.Stderr, "writing %s\n", s.RateCard)
		return exportRateCard(call.Context, filepath.Join(call.ProjectDir, s.RateCard))
	},
}},
```

- **Before or after, never inside.** A before hook that fails stops the command, and its after hooks don't run. An after hook runs whether the command succeeded or failed (`call.Err` says which); when it fails, a command that succeeded fails too.
- **The hook is told what the command was given:** `call.Args`, `call.Flags` (`dry-run`, say), and `call.Settings`, the pack's section of axx.yaml, read with the command's `--profile` and `--set`. It writes to `call.Stderr`: stdout is the command's, its `--json` answer included.
- **Several packs' hooks of one command** run before it in the order the packs load, and after it in the reverse order.
- **Hooks run in a project that uses the pack,** on every command but those that manage axx and its packs (`pack`, `init`, `upgrade`, `install` and `version`) and `fmt`, which only lays out feature files. They run around the project's own hooks, those of `axx.yaml` ([Run your commands around axx's](/guides/run-hooks/)). `axx doctor` lists a project's hooks, and any that never run.

## Check what the pack needs

`axx doctor` runs a pack's `Checks` in the projects that use it: that what its steps need is there, before a scenario finds out. The mobile packs check the Android SDK and Xcode this way.

```go
Checks: []core.Check{{
	Name: "carrier signing key",
	Run: func(ctx context.Context) core.CheckResult {
		if os.Getenv("CARRIER_KEY") == "" {
			return core.CheckResult{Status: core.CheckWarn, Detail: "CARRIER_KEY is not set", Hint: "set it to the key carriers sign their scans with"}
		}
		return core.CheckResult{Status: core.CheckOK, Detail: "CARRIER_KEY is set"}
	},
}},
```

A check says what it found (`Detail`), and, when something is wrong, what puts it right (`Hint`). `CheckWarn` is for what only some scenarios need; `CheckFail` for what none can run without.

## Say that a pack may still change

A pack whose steps or settings are not settled yet says so in its manifest:

```go
return core.Manifest{
	Name:         "carrier",
	Experimental: true,
	// ...
}
```

Axx then tells the people who use it: `axx pack add` says the pack is experimental, `axx run` and the pack's own commands say so once on standard error, and `axx pack list` marks it. Take the line out when the pack is settled. [Stability](/explanations/stability/) says what the stage means.

## Check the features

A pack that gives a meaning to something a feature says (a tag, say) can check that it says it right. What the check finds is a warning of `axx lint`, so `axx validate` and `axx run` report it too, an editor marks it in the file, and an agent's validation returns it.

```go
FeatureChecks: []core.FeatureCheck{{
	ID:          "carrier-tags",
	Name:        "Carrier tags",
	Description: "A carrier's tag names a carrier the project has.",
	Run: func(call *core.FeatureCheckCall) []core.FeatureFinding {
		var found []core.FeatureFinding
		for _, sc := range call.Scenarios {
			for _, tag := range sc.Tags {
				if name, ok := strings.CutPrefix(tag, "@carrier:"); ok && !known(name) {
					found = append(found, core.FeatureFinding{
						URI: sc.URI, Line: sc.Line, Tag: tag,
						Message: "no carrier " + name + ": the carriers are in carriers.yaml",
					})
				}
			}
		}
		return found
	},
}},
```

A finding that names a `Tag` is reported where the tag is written. `call.Settings` decodes the pack's settings.

## Look at the whole run

A pack that implements `core.RunFinisher` is handed the run once every scenario has finished: each scenario that ran, with its tags and how it ended, and whether the run was a shard or a run of part of the suite. A hook cannot know how its scenario ended.

```go
func (pack) FinishRun(ctx context.Context, s *core.Suite, run core.Run) error {
	failed := 0
	for _, sc := range run.Scenarios {
		if sc.Status == "failed" && slices.Contains(sc.Tags, "@carrier:dhl") {
			failed++
		}
	}
	if failed > 0 {
		run.Say(fmt.Sprintf("carriers: %d of DHL's scenarios failed", failed))
	}
	return nil
}
```

`run.Say` prints a line after the scenarios' report. A returned error fails the run.
