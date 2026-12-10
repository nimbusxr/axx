---
title: Choose packs
description: Pick the packs a project uses with axx-packs.yaml and axx pack add, remove, list, show and update.
---

A **pack** is a set of steps. Axx publishes `rest`, `mock` (mocked dependencies, and mocked AI models: [Test AI features](/guides/test-ai-features/)), `grpc` ([Call gRPC services](/guides/test-grpc/)), `jsonrpc` ([Call JSON-RPC services](/guides/test-jsonrpc/)), `graphql` ([Call GraphQL services](/guides/test-graphql/)), `mcp` ([Test MCP servers](/guides/test-mcp/)), `a2a` ([Test A2A agents](/guides/test-a2a/)), `sql`, `mongo`, `redis` ([Seed and check Redis](/guides/test-redis/)), `kafka`, `amqp`, `mqtt`, `nats` ([Test message brokers](/guides/test-message-brokers/)), `websocket` ([Test WebSockets](/guides/test-websockets/)), `sse` ([Test event streams](/guides/test-event-streams/)), `asyncapi` (their messages checked against your AsyncAPI document: [Validate against AsyncAPI](/guides/validate-asyncapi/)), `logs`, `files` (the files your services write: [Check files](/guides/check-files/)), `mail` ([Check emails](/guides/check-emails/)), `faults` (connections that go wrong: [Break connections](/guides/break-connections/)), `otel` (what services report through OpenTelemetry: [Check telemetry](/guides/check-telemetry/)), `cli` (commands: [Run commands](/guides/run-commands/)) and `web-core` (web apps in real browsers: [Test web apps](/guides/test-web-apps/)), with the packs that build on it: `web-screenshots`, `web-a11y`, `web-network`, `web-lighthouse` and `web-coverage`, `mobile-android` and `mobile-ios` (Android apps on emulators, iOS apps on simulators: [Test mobile apps](/guides/test-mobile-apps/)), which build on `mobile-core`, and `desktop-macos`, `desktop-windows` and `desktop-linux` (desktop apps, through the operating system's accessibility tree), which build on `desktop-core`. For coverage, it publishes `coverage-jvm`, `coverage-go`, `coverage-python` and `coverage-node`, which build on `coverage-core`: they measure how much of your services' code the scenarios run ([Measure coverage](/guides/measure-coverage/)). It also publishes packs for cloud services, one per service, named after its cloud ([Test cloud services](/guides/test-cloud-services/)):

- **AWS:** `aws-s3`, `aws-sqs`, `aws-sns`, `aws-eventbridge` and `aws-dynamodb`, which build on `aws-core`.
- **Google Cloud:** `gcp-storage`, `gcp-pubsub`, `gcp-bigquery` and `gcp-firestore`, which build on `gcp-core`.
- **Azure:** `azure-blob` and `azure-servicebus`.

Each pack's steps, settings and tools are on its page of the [pack reference](/references/packs/). A project can write packs of its own, or use packs other teams publish. Every pack, Axx's or anyone else's, is used the same way: the project lists it in `axx-packs.yaml`, next to `axx.yaml`.

## Choose the packs a project uses

```console
$ axx pack add rest sql
created axx-packs.yaml
added rest, sql
$ axx pack list
this project's packs (axx-packs.yaml):
  rest              32 steps   REST requests and responses, OpenAPI validation
  sql               17 steps   SQL databases (PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, Db2, H2, SQLite): seeds, selections, locks, triggers

axx's packs it does not use (`axx pack show <name>`: what one reaches, its settings and steps):
  mock              WireMock services and their OpenAPI contracts
  mongo             MongoDB: seeds and selections
  ...
```

```yaml title="axx-packs.yaml"
packs:
  - rest
  - sql
```

Axx knows every pack it publishes before a project adds it, offline and for the version installed: `axx pack show <name>` says what a pack reaches and gives its settings and steps, `axx steps --pack <name>` lists its steps, and `axx steps search <words>` finds steps in every pack, with the pack to add. Only the listed packs are loaded, so their steps are the only ones a run can use; a step of another of Axx's packs is undefined, and `axx validate` names the pack that has it. Listing a pack that builds on another (a web pack such as `web-a11y`, `mobile-android`, `desktop-macos`, or an AWS or Google Cloud pack) loads that one too: `web-core`, `mobile-core` or `desktop-core` (and `app-core`, which they build on), `aws-core` or `gcp-core`. `axx pack remove` takes packs off the list. `axx init` starts the file with `rest`, which its first feature uses, and lists the packs the repository points to, from its compose files, dependency manifests, schema files and docs, for you to add. Commit `axx-packs.yaml`.

The first `axx` command that needs the project's steps prepares Axx with its packs:

```console
$ axx validate
axx: preparing rest, sql (once; cached for later runs)
axx: ready in 31s
2 files, 6 scenarios, 41 steps: ok
```

This happens once for each list of packs and version of Axx. Later runs start immediately. The first time, Axx downloads what it needs, so it takes longer. In CI, keep Axx's cache between runs ([Run in CI](/guides/run-in-ci/#keep-axxs-cache)).

## Keep packs you use only on your machine out of CI

Some packs are for people, not for the tests: the [demo](/references/packs/demo/) pack makes videos of scenarios, and a team may have a pack of its own with tools for writing tests. CI does not need them, and building them there costs time. List them under `local`, and CI leaves them out:

1. Add the pack with `--local`:

   ```console
   $ axx pack add --local demo
   added demo under local: on people's machines, left out in CI
   ```

2. Commit `axx-packs.yaml`. It now has two lists:

   ```yaml title="axx-packs.yaml"
   packs:          # on every machine, CI's included
     - rest
     - sql
   local:          # on people's machines only
     - demo
   ```

3. Run your tests as before. On your machine, Axx has every pack of both lists. In CI, it leaves out the local ones, so it builds itself with fewer packs, and `axx pack list` marks them `left out here`.

Axx tells CI from your machine by the `CI` environment variable, which GitHub Actions, GitLab CI, CircleCI, Buildkite and most other CI services set. Where your CI service does not set it (Jenkins, Azure Pipelines), set `AXX_LOCAL_PACKS=false` in the job. To have the local packs in a CI job anyway, set `AXX_LOCAL_PACKS=true`.

The tests' steps must come from the packs every machine has: in CI, a step of a local pack is undefined, and the test fails there. Axx tells you on your machine first. `axx lint` fails on a step of a local pack ([`AXX-E0842`](/references/error-codes/#axx-e0842)), and `axx validate` and `axx run` warn about it. To use such a step in a test, move its pack to `packs` with `axx pack add <pack>`, without `--local`.

A pack only you use can go in `axx-packs.local.yaml`, beside `axx-packs.yaml`, in the same form. Its packs are local packs too. Keep it out of version control, as you would `axx.local.yaml`.

## Add your own packs

Your own packs are listed the same way, by path or by Go module:

```console
$ axx pack new ./steps                          # create a pack in this repository
$ axx pack add github.com/team/axx-grpc@v1.2.0  # use a pack published as a Go module
```

[Write custom steps](/guides/write-custom-steps/) shows what goes in a pack. When you change a pack in the repository, the next `axx` command prepares Axx with the new version.

Versions of module packs are pinned in `axx-packs.lock` (commit it). `axx pack update` moves them to the latest version, or to the version written in `axx-packs.yaml`, and prepares Axx again.
