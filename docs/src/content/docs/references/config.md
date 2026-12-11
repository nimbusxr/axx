---
title: Configuration
description: The Axx configuration files - axx.yaml (every section, the services and lint keys, how files and profiles merge, interpolation) and axx-packs.yaml.
---

An acceptance project has up to two configuration files, side by side: `axx.yaml` for the project and `axx-packs.yaml` for the packs it uses. Both are optional.

## axx.yaml

Without an `axx.yaml`, Axx runs `features/` with defaults. The complete, versioned definition is the JSON Schema:

- online: [`https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx.schema.json`](https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx.schema.json)
- offline: `axx schema` (or `axx schema --out axx.schema.json`), which has each pack's settings under `packs.<name>`, your project's own packs' too, where the online one takes any mapping; `axx schema --outline` lists the keys, a line each (compact output prints that for `axx schema`, and `--full` the schema)

The IntelliJ plugin and the VS Code extension have the schemas themselves, with no network and nothing to add ([Set up your editor](/guides/set-up-your-editor/)). Other editors that use the YAML language server, like Neovim, take this first line, which `axx init` writes:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx.schema.json
```

### A complete example

```yaml title="axx.yaml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx.schema.json
version: 1
axx: 0.5.0                       # the release this project runs on, whichever Axx is installed

run:
  paths: [features]              # feature files or directories
  tags: "not @wip"               # default tag expression
  uses: [web-core]               # only the scenarios that use one of these packs (a profile per platform)
  workers: auto                  # parallel scenarios: a number or auto (CPUs)
  exclusive: ["@isolated"]       # these run alone, after the parallel phase
  exclusiveUses: [sql.trigger]   # so do the scenarios that use these packs or steps
  order: defined                 # or random, random:<seed>
  timeouts: {step: 60s, scenario: 5m, hook: 2m}
  watch: false                   # show what scenarios do: browsers and devices on screen (axx run --watch)
  slowdown: 300ms                # in a watched run, pause after each action (axx run --slowdown)
  reporters: [pretty, {junit: build/axx/junit.xml}]

resources: ["."]                 # where seed, payload and schema paths in steps resolve, after the feature file's directory

properties:                      # ${sys:name}; override with -D name=value
  local.host: localhost

openapi:
  levels:                        # suite-wide OpenAPI validation levels
    validation.request.security.missing: IGNORE

active:
  enabled: false                 # start only the services the selected scenarios' tags need
  onNoTags: fallback

services:
  api:
    dir: .
    command: docker compose up --build
    ready:
      http:
        url: http://${sys:local.host}:8080/health
      timeout: 120s
    cleanup: docker compose down -v --remove-orphans

lint: {}                         # axx lint rules
fixtures: {}                     # axx fixtures settings

profiles:                        # overlays: --profile ci, several in order (--profile ios,watch), or AXX_PROFILE
  ci:
    properties: {local.host: docker}
```

### Sections

| Section | What it configures | Guide |
| --- | --- | --- |
| `version` | the schema version of this file; currently `1` | |
| `axx` | the release of Axx this project runs on, exactly; only in `axx.yaml` itself, not an overlay | [Keep a project on one version](/guides/install/#keep-a-project-on-one-version) |
| `run` | paths, default tags, workers, exclusive tags, order, timeouts, default reporters, and `coverage` (as `axx run --coverage`) | [Run in parallel](/guides/parallel-runs/), [Reports](/guides/reports/) |
| `resources` | directories that relative file paths in steps resolve against, in order; the directory of `axx.yaml` is searched last | [Configure services](/guides/configure-services/#resource-paths) |
| `properties` | values for `${sys:name}` | [Configure services](/guides/configure-services/#keep-values-out-of-feature-files) |
| `openapi.levels` | default OpenAPI validation levels, by rule key | [Validate against OpenAPI](/guides/validate-openapi/) |
| `active` | service startup by the selected scenarios' tags and packs | [Manage the services under test](/guides/manage-services/#start-only-what-a-run-needs) |
| `services` | the system under test ([keys](#services)) | [Manage the services under test](/guides/manage-services/) |
| `packs` | settings for packs, keyed by pack name | each pack's page under [Packs](/references/packs/) |
| `lint` | test-data isolation rules ([keys](#lint)) | [Isolate test data](/guides/isolate-test-data/) |
| `fixtures` | fixture factory settings | [Fixture factories](/guides/fixture-factories/) |
| `docs` | `axx docs serve`'s port (`port`), and the docs site Axx's links lead to (`url`) | [Read the docs offline](/guides/read-docs-offline/) |
| `profiles` | named overlays | [below](#finding-and-merging-files) |

### services

Each key under `services:` names one service: something that runs on its own, which scenarios connect to. A program a scenario runs as its user would, like a command-line tool or an MCP server over stdio, belongs in its step (`command`), not here.

| Key | Meaning |
| --- | --- |
| `command` | How to start the service: a string (split into words, no shell) or an argv list. A command that exits `0` before the service is ready is fine: Axx keeps polling `ready`. |
| `shell` | `true` runs `command` and `cleanup` through the shell, for pipes and `&&`. |
| `dir`, `env` | Working directory (relative to `axx.yaml`) and extra environment. |
| `dependsOn` | Services that must be ready first. Independent services start in parallel. |
| `enabled` | `false` skips the service. Defaults to `true`. |
| `ready` | Checks that must all pass: `http.url` (every URL returns 2xx), `tcp` (`host:port` accepts connections), `exec` (a command exits 0), `log` (a regular expression matches the service's output). `timeout` defaults to 60s, `interval` to 1s. |
| `stop` | `signal` (`SIGTERM` by default, or `SIGINT`) is sent to the service's process group; after `grace` (default 10s) it is killed. |
| `cleanup` | Runs after the service stops, even if it crashed or never became ready. |
| `active.tags` | With `active.enabled`, the service starts only when a selected scenario has one of these tags. |
| `active.uses` | With `active.enabled`, the service starts only when a selected scenario uses a step of one of these packs, like `[mobile-android]`. |
| `debug` | `command`, `debugger` (`type`, `port`, `host`, `module`, `mode`), `onUnavailable` and `retry` for `axx run --debug` and `axx up --debug`. |
| `coverage` | How the service runs when a run measures its coverage (`axx run --coverage`): `runtime`, what measures it (`jvm`, `go`, `python` or `node`, from the coverage packs, or `report` for a service that writes lcov or Cobertura itself); `command`, which replaces `command` then, as `debug.command` does; `env`; and `mount`, where a container mounts its coverage folder. On every run, `AXX_COVERAGE_DIR` names that folder. Debug mode wins: a service in debug mode is not measured. |

### lint

Rules live under `lint.rules`; `lint.config` sets `baseDir` (patterns are relative to it) and the default `mode` (`error` fails, `warn` only reports, and stops the built-in [one-behavior check](/guides/isolate-test-data/) failing too); `lint.include` merges rule files such as `axx-lint.generated.yaml`. Each rule has:

| Key | Meaning |
| --- | --- |
| `name`, `description` | Shown in the report. |
| `filePatterns` | Globs (`*`, `**`, `?`, `[abc]`, `{a,b}`), relative to `baseDir`. A leading `../` reaches outside it. The part before the first wildcard is a directory, and the rest matches the end of each path below it: `seeds/*.yaml` also finds YAML files in subdirectories of `seeds`. A pattern that ends in `/` matches folders, and all the files below each folder it matches count as one file: the folder of a scenario whose data spans several files (`seeds/*/`). |
| `excludePatterns` | Globs removed from the match, against the whole path relative to `baseDir`, for example `**.fixture.yaml`. |
| `type` | `regex` (default) or `jsonpath`. |
| `regex` | The first capture group that matched is the value. |
| `jsonPath` | A path in each file's tree: `order.id`, `payments[0].id`, `payments[*].id`, an optional `$.` prefix, or any Jayway JsonPath. Files are read by their extension: JSON, YAML (`.yaml`, `.yml`), XML and CSV. A seed's rows read alike in YAML, flat XML and CSV (`$['public.closures'][*]['id']`); in other XML, attributes are `@name` fields and an element with only text is a value. |
| `validation` | `global-unique` (default): every occurrence is unique. `file-unique`: unique within each file. `cross-file-unique`: may repeat inside a file, never across files. A folder a folder pattern matches counts as one file. |
| `mode` | Overrides the default mode for this rule. |
| `ignoreValues` | Values that are shared on purpose. |

### Finding and merging files

1. With `-c path/to/axx.yaml`, that file. Otherwise Axx looks for `axx.yaml` (or `axx.yml`) in the working directory, then in each parent directory up to the repository root.
2. With `--profile NAME` or `AXX_PROFILE=NAME`, `profiles.NAME` is merged over the file, and then `axx.NAME.yaml` next to it, if either exists. Several profiles, comma-separated (`--profile ios,watch`), are merged in that order, each over the ones before: where they set different keys you get both, and where they set the same key the later one wins. A profile that exists in neither place is an error ([`AXX-E0104`](/references/error-codes/#axx-e0104)).
3. `axx.local.yaml` next to `axx.yaml`, if present, is merged last. Keep it out of version control for personal settings.
4. `--set path.to.key=value` sets any key for one run, over all of the above: `--set run.workers=1 --set packs.web-core.watch=true`. The value is read as YAML.
5. `-D name=value` overrides `properties`.
6. A service's command can write values to the file `$AXX_PROPERTIES` names. They fill in only the properties no one set: `-D` and `properties` (a profile's included) win over them ([Run beside your own stack](/guides/run-beside-your-stack/#which-value-axx-uses)).

Paths inside the file (`services.*.dir`, `resources`) are relative to the directory of `axx.yaml`.

A file merged over `axx.yaml` (`axx.NAME.yaml`, `axx.local.yaml`) says only what differs. Mappings merge key by key, and a list replaces the list under it. Axx checks the result, not each file on its own. So a profile's file that switches a service off needs nothing but that:

```yaml
# axx.ci.yaml
services:
  kafka:
    enabled: false
```

The service's `command` stays as `axx.yaml` has it. These files have a schema of their own, which requires nothing that `axx.yaml` says already: `axx schema overlay` prints it, and the editor plugins use it for them.

### Interpolation

String values can reference the environment and properties:

| Syntax | Value |
| --- | --- |
| `${env:NAME}` | environment variable `NAME` |
| `${sys:name}` | property `name` |
| `${sys:name:-default}` | `default` when `name` is not set; defaults can nest (`${sys:a:-${env:B}}`) |
| `$${...}` | a literal `${...}` |

The same syntax works in feature files: in service tables and step arguments. A feature file also has `${var:name}`, the value a step before kept with `$>name` ([Use a value the service makes](/guides/keep-values/)).

### Errors

A syntax error or an invalid value stops every command with exit code `2` and points at the line: [`AXX-E0101`](/references/error-codes/#axx-e0101) for YAML syntax and [`AXX-E0102`](/references/error-codes/#axx-e0102) for values the schema rejects.

## axx-packs.yaml

The packs a project uses: `core`, which is always there, and the listed packs. Without the file, a project has no steps. `axx pack add`, `remove` and `new` edit it, and `axx init` creates it.

```yaml title="axx-packs.yaml"
packs:
  - rest                                # one of Axx's packs, by name
  - sql
  - ./steps                             # a pack in this repository (a Go package)
  - github.com/team/axx-grpc@v1.2.0     # a pack from a Go module; the version is optional
dev:                                  # on people's machines only, left out in CI
  - demo
```

| Key | What it lists |
| --- | --- |
| `packs` | The packs every machine has, CI's included. |
| `dev` | The packs people use on their own machines, which CI leaves out: where the `CI` environment variable is set, or `AXX_DEV_PACKS=false`. `AXX_DEV_PACKS=true` keeps them. A test's step must not come from one ([`AXX-E0842`](/references/error-codes/#axx-e0842)). `axx pack add --dev` adds to it. |

`axx-packs.local.yaml`, beside it, lists a person's own packs in the same form: dev packs, every one. Keep it out of version control.

`axx-packs.lock` pins the versions of module packs, the dev ones included; commit it with `axx-packs.yaml`. [Choose packs](/guides/use-packs/) shows the commands.
