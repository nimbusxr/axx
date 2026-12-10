package axxerr

import (
	"sort"

	"github.com/nimbusxr/axx/internal/exitcode"
)

// Entry documents one error code. The catalog is the single source for the
// error-code reference page and `axx explain AXX-Exxxx`; a test keeps it in
// sync with the codes used in the source.
type Entry struct {
	Code    string        `json:"code"`
	Title   string        `json:"title"`
	Exit    exitcode.Code `json:"exit"`
	Meaning string        `json:"meaning"`
	Fix     string        `json:"fix"`
}

// Ranges groups codes by area; new codes go in their area's range.
var Ranges = []struct{ From, To, Area string }{
	{"AXX-E0001", "AXX-E0099", "Command line"},
	{"AXX-E0100", "AXX-E0199", "Configuration (axx.yaml)"},
	{"AXX-E0200", "AXX-E0299", "Feature files and filters"},
	{"AXX-E0300", "AXX-E0399", "Packs, steps and resources"},
	{"AXX-E0400", "AXX-E0499", "Service lifecycle"},
	{"AXX-E0500", "AXX-E0599", "axx host"},
	{"AXX-E0600", "AXX-E0699", "Reporters"},
	{"AXX-E0700", "AXX-E0799", "Model stubs"},
	{"AXX-E0800", "AXX-E0899", "Lint"},
	{"AXX-E0900", "AXX-E0999", "Fixtures"},
	{"AXX-E1000", "AXX-E1099", "Coverage"},
	{"AXX-E1100", "AXX-E1199", "Controls"},
}

var catalog = map[string]Entry{}

func add(code string, exit exitcode.Code, title, meaning, fix string) {
	catalog[code] = Entry{Code: code, Title: title, Exit: exit, Meaning: meaning, Fix: fix}
}

// Lookup returns the catalog entry for code.
func Lookup(code string) (Entry, bool) {
	e, ok := catalog[code]
	return e, ok
}

// Catalog returns every entry, ordered by code.
func Catalog() []Entry {
	out := make([]Entry, 0, len(catalog))
	for _, e := range catalog {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

func init() {
	u, env := exitcode.Usage, exitcode.Environment

	add("AXX-E0001", u, "Invalid usage",
		"The command line could not be parsed: an unknown command or flag, a missing flag value, or the wrong number of arguments.",
		"Run the command with `--help` to see its flags and arguments.")
	add("AXX-E0002", u, "Invalid -D property",
		"A `-D` flag is not in `name=value` form.",
		"Pass properties as `-D name=value` (repeat the flag for several properties).")
	add("AXX-E0004", u, "Cannot start the run",
		"The run options are inconsistent, for example an unknown `--order` value or a reporter whose output cannot be created.",
		"Check the message for the offending option; `axx run --help` lists the valid values.")
	add("AXX-E0005", u, "Missing output directory",
		"`axx docs export` needs to know where to write.",
		"Pass `--out <dir>`.")
	add("AXX-E0007", u, "Invalid skills scope",
		"`axx skills install --scope` accepts `project` (the repository) or `user` (your home directory).",
		"Use `--scope project` or `--scope user`.")
	add("AXX-E0010", u, "Unknown schema kind",
		"`axx schema --kind` accepts config (axx.yaml) or one of the fixture spec kinds: factory, fixture, prototype.",
		"Use `--kind config`, `--kind factory`, `--kind fixture` or `--kind prototype`.")
	add("AXX-E0009", u, "Unknown error code",
		"`axx explain` was given a code that is not in the catalog.",
		"Check the code; every code is listed on the error-codes reference page.")

	add("AXX-E0011", u, "Invalid pack argument",
		"`axx pack` was given a pack that is not the name of one of axx's packs, an existing local directory or a Go module path, or one that is not listed.",
		"`axx pack list` lists axx's packs; other packs are added by path (`./steps`, created with `axx pack new`) or Go module path (`github.com/team/axx-grpc@v1.2.0`).")
	add("AXX-E0012", u, "Unknown agent or scope",
		"`axx mcp install` connects one coding agent (`--agent claude`, `codex`, `cursor`, `vscode` or `gemini`) in one scope: `project` (the repository's own files) or `user` (your home directory).",
		"Pass `--agent` with one of the listed agents, and `--scope project` (the default) or `--scope user`.")
	add("AXX-E0013", u, "Agent configuration cannot be merged",
		"axx adds its MCP server to an agent's configuration file only when it can read the file back exactly and keep everything else in it. The file has comments, is not valid JSON, or (Codex) lists its MCP servers in a form a new `[mcp_servers.axx]` table cannot join. axx left it alone.",
		"Add the server yourself: the hint shows the lines to add. Or fix the file and run the command again.")
	add("AXX-E0014", u, "No packs to document",
		"`axx docs export` found no packs to document: it was run outside an axx project with an axx that has no packs built in, or in a project that lists no packs.",
		"Run it in your project's directory (where axx.yaml is); `axx pack list` lists axx's own packs and `axx pack show <name>` gives one. A project adds its packs with `axx pack add`.")
	add("AXX-E0015", u, "No packs for the skills",
		"`axx skills install` writes the skills with the steps of the project's packs, and the project lists none: it has no `axx-packs.yaml` yet, or the file lists no packs.",
		"Run `axx init` to set the project up: it installs the skills too. A project that is set up adds the packs its steps come from with `axx pack add`. `axx skills install --scope user` installs the skills for every project, with every pack axx publishes.")
	add("AXX-E0017", u, "No skills to update",
		"`axx skills update` updates the skills where they are installed, and neither this project nor your home directory has any.",
		"`axx skills install` adds them to this project; `axx skills install --scope user` adds them for every repository.")
	add("AXX-E0018", env, "The upgrade failed",
		"`axx upgrade` could not read axx's releases on GitHub, download one, check it against the release's checksums, or put it in place. axx is left as it was.",
		"The message says which. axx talks to api.github.com and github.com: a version you know goes without the list of releases (`axx upgrade --version 0.4.0`), and GITHUB_TOKEN avoids GitHub's rate limit. When it cannot write where axx is, run it as the user who can, or install axx in a directory of yours with the install script's AXX_INSTALL_DIR.")
	add("AXX-E0019", u, "This axx cannot go there",
		"`axx upgrade` cannot do what was asked with this axx: one built from source upgrades with its checkout, a nightly has no newer release without saying which, Homebrew has only its newest version, and a version that does not exist has nothing to install.",
		"Follow the hint, which says what fits this axx.")
	add("AXX-E0020", u, "This project's axx version cannot be used",
		"The `axx:` line of axx.yaml, or AXX_USE_VERSION, names the version of axx to run on, and that one cannot be: it is not one release's version (like 0.5.0), axx has no such release for this platform, or it is from before projects could name a version, so it would refuse the line that asks for it.",
		"Follow the hint. To run on a version from before that, take the line out of axx.yaml and install that version.")
	add("AXX-E0021", env, "Cannot get the axx version this project uses",
		"This project names a version of axx that this machine has not got, and axx could not download it, check it against its release's checksums, or run it, or AXX_AUTO_DOWNLOAD=0 keeps it from downloading.",
		"axx gets a release from github.com, once. Check that this machine reaches it, name a mirror with AXX_DOWNLOAD_URL, or run `axx install` where it can. A version already downloaded needs no network.")
	add("AXX-E0016", u, "A pack's command failed",
		"A command a pack adds to axx (one `axx --help` lists in a project that uses the pack) failed, with an error of the pack's own: the message is the pack's.",
		"The hint names the pack. Run the command with `--help` for what it takes, and see the pack's reference.")
	add("AXX-E0022", env, "A pack's hook failed",
		"A pack runs a hook before or after one of axx's commands (`axx doctor` lists the project's hooks), and it failed with an error of the pack's own: the message is the pack's. A hook that fails before its command stops it; one that fails after a command that succeeded fails it.",
		"The message names the pack and the command. Fix what it says, or see the pack's reference for what its hook needs.")
	add("AXX-E0024", env, "A pack could not run a command again",
		"A pack runs some of axx's commands again in another process, and could not: desktop-macos runs `axx run`, `axx mcp` and `axx doctor` under axx's launcher, the app macOS asks for the permissions to drive Mac apps (ADR 0016). The message is the pack's.",
		"The message names the pack. For desktop-macos, AXX_MACOS_LAUNCHER names an app that is not axx's launcher signed by NimbusXR: point it at axx.app, or set AXX_MACOS_LAUNCHER=off to run without the launcher, with the permissions of the terminal or the IDE that runs axx.")
	add("AXX-E0023", env, "A hook in axx.yaml failed",
		"A command of axx.yaml's `hooks.commands`, which runs before or after one of axx's commands, exited with a code other than 0, or could not start. A hook that fails before its command stops it; one that fails after a command that succeeded fails it.",
		"Its output is above the error. Fix what it says, or the hook's `command` in axx.yaml: it runs from the directory of axx.yaml, without a shell unless `shell: true`.")
	add("AXX-E0025", u, "Invalid AXX_DOCS_URL",
		"`AXX_DOCS_URL` names the docs site the links axx prints lead to (the docs line of an error), and it is not the address of one: an `http` or `https` address of a host, with a path or none, and no query or fragment.",
		"Set it to the site's address, like `https://axx-docs.example.com` for an organization's copy or `http://127.0.0.1:7357` for `axx docs serve`, or unset it for https://axx.nimbusxr.us.")
	add("AXX-E0026", env, "Cannot serve the docs on the port",
		"`axx docs serve` serves on 127.0.0.1, on port 7357 unless `--port` or axx.yaml's `docs.port` names another, and it could not listen there: another program has the port, most likely. axx never picks another port by itself.",
		"Pick another port with `--port`, or `docs.port` in axx.yaml for everyone on the project; `--port 0` takes any free one and prints it.")
	add("AXX-E0027", env, "No docs to serve",
		"`axx docs serve` serves the docs of the axx that runs, which its release publishes (`axx_<version>_docs.tar.gz`), and could not have them: the axx is a development build, its release is from before releases had their docs, or the download failed or was not what the release published.",
		"Serve a copy with `--from`: a release's docs archive, or a built site's folder. axx downloads from github.com, or the mirror `AXX_DOWNLOAD_URL` names; a release from before the docs were published is upgraded with `axx upgrade`.")
	add("AXX-E0028", u, "Not a docs site",
		"`axx docs serve --from` was given something that is not a docs site: it serves a release's docs archive (`axx_<version>_docs.tar.gz`) or the folder of a built site, with `index.html` at its top.",
		"Give the archive from the release's assets, or the folder the docs' build writes (`npm run build` in axx's `docs/` writes `docs/dist`).")

	add("AXX-E0100", u, "Config file not found",
		"The file given with `--config` does not exist or cannot be read.",
		"Fix the path, or omit `--config` to let axx search upward for `axx.yaml` (the file is optional).")
	add("AXX-E0101", u, "Config is not valid YAML",
		"`axx.yaml` (or a profile/local override) has a YAML syntax error; the message quotes the line.",
		"Fix the indentation or quoting at the reported line. Values containing `: ` or starting with `{`, `[`, `*` or `&` need quotes.")
	add("AXX-E0102", u, "Invalid configuration",
		"`axx.yaml` does not match the schema: an unknown key, a wrong type or an invalid value. Each problem is reported with its line.",
		"Add `# yaml-language-server: $schema=https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx.schema.json` to get completion in your editor, or run `axx schema` to read the schema.")
	add("AXX-E0104", u, "Unknown profile",
		"`--profile` (or `AXX_PROFILE`) names a profile that is not defined under `profiles:` in `axx.yaml`.",
		"Define the profile or pick one of the listed names.")
	add("AXX-E0105", u, "Invalid --set",
		"A `--set` is not a dotted path to a key of `axx.yaml` and a value.",
		"Write `--set path.to.key=value`, like `--set run.workers=1` or `--set packs.<pack>.<key>=value`. The value is read as YAML, so `true` and `1` are a boolean and a number.")

	add("AXX-E0106", u, "A hook in axx.yaml names no command",
		"A hook of axx.yaml's `hooks.commands` names, in `before` or `after`, a command axx does not have, one that only groups others (`fixtures`), or one that has no hooks because it manages axx and its packs (`pack`, `init`, `upgrade`, `install`, `version`, `cache`) or only lays out feature files (`fmt`); or its `command` runs nothing. Every command but `axx doctor`, which lists it, stops.",
		"Name the command by its words after axx, as `axx --help` lists them: `before: fixtures generate`.")
	add("AXX-E0200", u, "Feature file does not parse",
		"A `.feature` file has a Gherkin syntax error.",
		"Fix the reported line. `axx validate` checks every feature without running anything.")
	add("AXX-E0201", u, "Feature path not found",
		"A path given on the command line or in `run.paths` does not exist.",
		"Check the path. Paths on the command line resolve from the working directory; `run.paths` resolve from the directory of `axx.yaml`.")
	add("AXX-E0202", u, "Invalid tag expression",
		"`--tags` (or `run.tags`) is not a valid Cucumber tag expression.",
		"Use tags with `and`, `or`, `not` and parentheses, e.g. `--tags '@smoke and not @slow'`.")
	add("AXX-E0203", u, "Invalid name filter",
		"A `--name` pattern is not a valid regular expression.",
		"Escape special characters, or pass a plain substring.")
	add("AXX-E0204", u, "Line is not in a scenario",
		"A `file:line` names a line that no scenario of the file contains, like the feature's description or its Background, so it would select nothing.",
		"Give the line of a scenario, of one of its steps or of an Examples row, or the file alone to run all of its scenarios.")
	add("AXX-E0205", u, "Unknown pack in run.uses",
		"`run.uses` lists a pack the project does not load, so no scenario could use it.",
		"List packs of `axx-packs.yaml` (`axx pack list`), like `[mobile-ios]`, or add the pack with `axx pack add`.")
	add("AXX-E0206", u, "Invalid shard",
		"`--shard` is not a shard of a number of them, like `1/3`.",
		"Give the shard and how many there are, from `1/n` to `n/n`: each runs every nth of the scenarios the run selects, so that together they run each one once.")
	add("AXX-E0208", u, "Formatting would change a feature",
		"`axx fmt`, or an editor formatting a feature through `axx lsp`, reads what it would write before writing it, and found that it would not say the same as the feature: other steps, names, tags, table cells, doc strings or comments. Formatting changes only where things sit, so this is a bug in axx. The file is left as it was.",
		"Report it at https://github.com/nimbusxr/axx/issues with the feature file (or the part the message names). Until it is fixed, format that file by hand; `axx fmt` formats the others.")
	add("AXX-E0209", u, "Cannot write a formatted feature",
		"`axx fmt` formatted a feature file, but could not write it: the file or its folder is not yours to write, say.",
		"Check that you can write the file. It is left as it was; the message says why it could not be written.")
	add("AXX-E0207", exitcode.Undefined, "Value that could be read two ways",
		"A value means what it says, in every pack (ADR 0014): `42` is an integer, `1.5` a decimal, `true` and `false` booleans, `null` null, `undefined` no such property, `{...}` and `[...]` JSON, a value in double quotes the string inside them, and other text a string. A table cell or a value in a step's own text that the rule cannot read is an error: an empty cell, a number in a form JSON does not have (`01067`, `+5`, `1.5f`, `NaN`), `undefined` where the step takes no such thing, or, where only text fits (a header, a query parameter, text on a screen), a value that reads as anything else. `axx validate` reports each at its row, without running anything, and exits 3. `axx run` does not check first: the steps before it run, then the step fails with the same message and this code, and the run exits 1. A `where:` value of another type than its column's is held to the same code, when the step runs, as only the database knows the column's type.",
		"Write the value the way the message says: `\"\"` for the empty string, `null` for null or `undefined` for no such property; `1067` for the number or `\"01067\"` for the text; and, where only text fits, the value in double quotes (`\"3\"`). In a step's own text the quotes are the step's, so the string is `'\"01067\"'`, and text is `'\"3\"'`. A column's message says what its type takes: `\"10115\"` for text, `12.0` for a decimal.")

	add("AXX-E0210", exitcode.Undefined, "Value kept where no step finds one",
		"`$>name` keeps the value a step finds, for `${var:name}` in the steps after it (ADR 0024). It stands where a step checks a value: alone in the value's place, or after a pattern in a step that matches one. This one stands where the step keeps nothing (the step sets the value, or does not keep there), is followed by something that is no name, is written beside a value, or keeps a name another step of the scenario already keeps.",
		"Write `$>name` in place of a value a step checks: `| trackingId | $>tracking |`. A name is letters, digits, dots, hyphens and underscores, starts with a letter, and is kept in one place of a scenario. For the text itself, write it in double quotes (`\"$>tracking\"`).")
	add("AXX-E0211", exitcode.Undefined, "Kept value read before a step keeps it",
		"`${var:name}` is the value a step before kept with `$>name` (ADR 0024). No step before this one keeps that name, or the step that keeps it is this one: every value of a step is filled in before the step runs.",
		"Keep the value in a step before this one: `| trackingId | $>tracking |` in the table of a check. To use a value in the step that finds it, write the step again after it and read the value there. `$${var:name}` writes the reference itself.")

	add("AXX-E0300", u, "Pack cannot be loaded",
		"A step pack failed to load or initialize: a step expression that does not compile, a duplicate parameter type, or pack configuration under `packs:` that is invalid.",
		"Read the wrapped message. For a pack of your own, fix its step definitions; for axx's packs, check `packs.<name>` in `axx.yaml`.")
	add("AXX-E0301", u, "Resource not found",
		"A file referenced by a step (seed, payload, schema, OpenAPI spec) was not found next to the feature file, in the configured `resources` roots, or next to `axx.yaml`.",
		"Check the path in the step. Keep a file only one feature uses next to that feature file; for a file several features share, add its directory to `resources:` in `axx.yaml`.")
	add("AXX-E0302", u, "Unknown pack",
		"`axx-packs.yaml` lists a pack that axx does not publish, or one this axx was not prepared with, or the file cannot be read. axx prepares itself with a project's packs when it runs in the project.",
		"Use the name of one of axx's packs (see `axx pack list`), a path to a pack in the project (`./steps`) or a Go module path; `axx pack add` checks entries for you. Run axx from the project so it can prepare the packs.")
	add("AXX-E0303", env, "Packs cannot be prepared",
		"The first time axx runs with a list of packs, it prepares itself with them, downloading what it needs once. The download failed.",
		"Check the network: axx downloads Go and the packs' modules from the Go module proxy (`GOPROXY`), checked against Go's checksum database (`GOSUMDB`), as the go command does. Behind an organization's mirrors, set those two to them, or `AXX_GO` to an installed go. Then run again; later runs start immediately.")
	add("AXX-E0304", u, "Packs do not build",
		"Preparing axx with the project's packs failed. The compiler output is in the message.",
		"A pack is a Go package that exports `func Pack() core.Pack`. Fix the reported errors; `axx pack new <dir>` scaffolds a working pack.")
	add("AXX-E0305", env, "Delve is needed to debug step code",
		"`axx run --debug-steps` runs axx under Delve, Go's debugger, so an IDE can stop at breakpoints in step code. Axx builds Delve itself the first time, from the Go module proxy, with the Go it downloads; it could not, and no `dlv` is installed.",
		"Check the network and run again, or install Delve with `go install github.com/go-delve/delve/cmd/dlv@latest`, or set `AXX_DLV` to the path of a `dlv`.")
	add("AXX-E0306", env, "Delve did not start",
		"`axx run --debug-steps` started Delve, but it exited or never began listening for a debugger. Its output is in the message.",
		"Check that the port is free (`--debug-steps=<port>` picks another) and that Delve works on this machine (`dlv version`).")
	add("AXX-E0310", u, "Unknown step",
		"`axx steps show` was given text that is no loaded step's id or expression and matches no step as a step line, or a line that matches several steps.",
		"The hint names the closest steps. Show one by its id (`axx steps show rest.response.status`), list the ids with `axx steps`, or search by words with `axx steps search <words>`.")

	add("AXX-E0311", exitcode.Failed, "A mock's answer is too large to read",
		"A step of the mock pack asked a WireMock's admin API something, and the answer is larger than the most axx reads of one (packs.mock.maxRequestLog, 64 MB unless set). Axx reads a mock's log a part at a time, as the run goes, so an answer has the requests the mock received since a step last looked, or those a step's search found, with their bodies. This much means very large requests or answers, or a WireMock that outlives a run: its log keeps the requests of earlier runs, and a search finds those too. Axx stops and says so: an answer cut short would read as broken JSON.",
		"Raise packs.mock.maxRequestLog in axx.yaml, in bytes. For a WireMock that outlives a run, empty its log as the run starts (`DELETE /__admin/requests`), or start it with the run.")
	add("AXX-E0400", u, "Invalid service configuration",
		"A `services.<name>` setting cannot be used: a bad readiness URL, address or regex, an unknown signal, or an invalid debug setting.",
		"Fix the reported key; `axx schema` documents every service setting.")
	add("AXX-E0401", u, "Unknown service dependency",
		"`services.<name>.dependsOn` names a service that is not declared.",
		"Declare the service or remove it from `dependsOn`.")
	add("AXX-E0402", u, "Dependency cycle",
		"Services depend on each other in a cycle, so no start order exists.",
		"Remove one of the `dependsOn` edges in the reported cycle.")
	add("AXX-E0403", u, "Unknown service",
		"A service named with `--attach`, `--debug`, `axx up <service>` or similar is not declared in `axx.yaml`.",
		"Use one of the service names listed in the message.")
	add("AXX-E0404", u, "Service has no command",
		"axx must start a service that has no `command`.",
		"Add `command:`, or run the service yourself and pass `--attach <service>`.")
	add("AXX-E0405", u, "Service directory not found",
		"`services.<name>.dir` does not exist or is not a directory.",
		"Fix `dir`; it resolves from the directory of `axx.yaml`.")
	add("AXX-E0406", env, "Service failed to launch",
		"The service's process could not be started, typically because the executable is not on PATH.",
		"Check `command` (arguments are not run through a shell unless `shell: true`).")
	add("AXX-E0407", env, "Service exited before ready",
		"The service's process exited before its readiness checks passed. The tail of its log is included.",
		"Read the log excerpt (full log under `.axx/logs/`) and run the command by hand to reproduce.")
	add("AXX-E0408", env, "Service not ready in time",
		"The service kept running but did not pass its readiness checks within `ready.timeout`.",
		"Check the readiness URL/port/log pattern, or raise `ready.timeout`. The last check result is in the message.")
	add("AXX-E0409", env, "Debugger unavailable",
		"Debug mode was requested but no debugger was listening, and `debug.onUnavailable` is `fail`.",
		"Start the IDE debugger first (`axx ide intellij|vscode` writes the configurations), or set `onUnavailable: fallback`.")
	add("AXX-E0410", env, "Service could not be stopped",
		"The service's process group did not exit after SIGTERM, the grace period and SIGKILL.",
		"Look for processes that detach from their group; `axx down` retries using the state file.")
	add("AXX-E0411", env, "Service cleanup failed",
		"The service's `cleanup` command exited non-zero. The run still completed; this is reported so leaks are visible. The state file keeps the cleanup, and runs refuse to start services until it succeeds (AXX-E0415).",
		"Fix what made it fail (its output is above), then run `axx down`: it runs the cleanup again.")
	add("AXX-E0412", u, "No active tags",
		"Active startup is on with `onNoTags: error`, and the selected scenarios carry no tags, so axx cannot tell which services to start.",
		"Tag the scenarios, set `active.onNoTags: fallback` (start everything), or disable active startup.")
	add("AXX-E0413", env, "Run state file error",
		"`.axx/run/state.json` (used by `axx up`/`axx down` to find running services) could not be read or written, or a lock beside it could not be taken: `up.lock`, which `axx up` holds for as long as it keeps services, or `turn.lock`, which a run holds while it has the services.",
		"Check permissions on `.axx/`; deleting the stale file is safe when no services are running. When another `axx up` keeps the services, `axx down` stops them.")
	add("AXX-E0414", exitcode.Interrupted, "Startup interrupted",
		"Starting services was interrupted (Ctrl-C). Every service that had started was stopped and cleaned up.",
		"Nothing to fix; re-run when ready.")
	add("AXX-E0415", env, "Earlier run not cleaned up",
		"The state file records services an earlier run left behind, and they could not be cleaned up before this run: a cleanup failed again, or what is left sits beside services a run still going (or `axx up`) owns. Their data (containers, volumes, recorded requests) would be what this run starts from, so no service is started. A killed run's leftovers alone are cleaned up by the next run.",
		"Run `axx down`: it stops what is left and runs the cleanup again. `axx doctor` and the MCP `env` status list what is left.")

	add("AXX-E0416", env, "Properties axx cannot read",
		"A service's command, or a hook before a command, wrote a line to the file `AXX_PROPERTIES` names that is not `name=value`: a name of no spaces, braces or dollar signs, then `=`, then the value. Its properties are what features read as `${sys:name}`, like the ports a stack's containers got.",
		"The message names the file and the line. Write a line `name=value` for each, like `db.port=55432`; blank lines are fine.")
	add("AXX-E0417", u, "Two told axx one property",
		"Two services, or a service and a hook, wrote the same property to their `AXX_PROPERTIES` files. axx does not pick one: a scenario would read the other's value without a word.",
		"Name each one after what it is, like `api.port` and `db.port`, so that no two tell one. A value you set yourself, with `-D` or in axx.yaml's `properties` (a profile's included), wins over what services tell.")
	add("AXX-E0418", u, "A service started before it was told",
		"A service's `command`, `env` or `cleanup` names a property `${sys:name}` that another service told axx, but it started before that one had, so it started without the value. A service's `command`, `env` and `cleanup` are filled in as it starts, with what the services it depends on told.",
		"Add the service that tells it to the service's `dependsOn`, as the message says. A service's own command cannot read what it tells: its readiness check, the services that depend on it and the scenarios can.")
	add("AXX-E0419", env, "The project is in use",
		"`axx clean` removes what runs left in a project's `.axx` folder, and the project is in use: `axx up` keeps its services running, or a run of it is going on. Both write there, so nothing was removed.",
		"Stop the services with `axx down`, or wait for the run to end, then run `axx clean` again. `axx clean --dry-run` says what it would remove, whatever is running.")
	add("AXX-E0500", env, "The axx host refused the run",
		"The axx host serving the project (`.axx/host.json`) did not take the run: it did not give the host's token, it speaks another version of the host's protocol, or it loaded a configuration outside the project the host serves. Or `.axx/host.json` cannot be read.",
		"Run the same version of axx as the host, in the project it serves, as the user it runs as. To start the services without the host, stop it.")
	add("AXX-E0501", env, "Changed services not approved",
		"The services' definition (axx.yaml's services, what their compose projects resolve to, the files their commands run) changed since the person running the axx host approved one, and they refused the change. The host refuses that definition again, without asking, until it restarts. A host that does not run in a terminal or an editor cannot ask, and refuses every change.",
		"Ask the person running the host: their terminal or editor shows what changed, and what in it reaches past a container. Or change the services and compose files back.")
	add("AXX-E0502", env, "Lost the axx host",
		"The connection to the axx host ended while it kept the run's services: the host stopped, or was killed. A host stops and cleans up the services of every run it loses.",
		"Start `axx host` again and run again; its terminal says what happened.")
	add("AXX-E0503", env, "An axx host already serves the project",
		"`axx host` was started in a project another axx host already serves: runs take turns with one host's services.",
		"Use the host that runs (its terminal, or the editor that started it), or stop it first.")
	add("AXX-E0504", env, "Cannot read the services' definition",
		"The axx host could not read the services' definition: it could not load axx.yaml with the run's configuration, profile and settings on its machine, or a service's command runs compose and `docker compose config` (with the command's files and flags) failed. The host approves services by what compose resolves, so it starts none. Why is shown where the host runs, in its terminal or editor, and not to the run: it can quote the host machine's environment and files.",
		"Where the host runs, read why; then fix axx.yaml or the compose file, or run the command it shows in the service's directory.")
	add("AXX-E0505", exitcode.Interrupted, "Waiting for the axx host interrupted",
		"The run stopped while it waited for the axx host: for another run to finish with the services, for an approval, or for the services to be ready. The host stops and cleans up whatever it had started for it.",
		"Nothing to fix; run again when ready.")
	add("AXX-E0506", env, "The axx host does not answer",
		"`.axx/host.json` names an axx host that does not answer (it was killed, and left the file), so a run starts its services itself, with a warning. Or `axx host` cannot listen on the address `--addr` gives.",
		"Start `axx host` again, or delete `.axx/host.json`; for `--addr`, pick a free loopback address.")

	add("AXX-E0507", env, "Changed services not answered yet",
		"The services' definition changed since the person running the axx host approved one, and they did not answer within a minute whether runs may start it. The question stays open where the host runs: the next run with the same definition has their answer.",
		"Tell the person running the host; run again once they answered.")

	add("AXX-E0508", env, "The axx host is restarting",
		"The axx host is restarting on the version of axx the project now runs on (axx.yaml's `axx:` line changed, or the installed axx was upgraded). A run waits for the host to serve again; an axx from before hosts restarted by themselves reports this instead.",
		"Run again in a moment.")

	add("AXX-E0600", u, "Unknown reporter",
		"`--format` or `run.reporters` names a reporter that does not exist.",
		"Use one of: pretty, progress, compact, junit, messages, cucumber-json, html, agent, teamcity.")

	lint := exitcode.Undefined
	add("AXX-E0700", u, "Invalid model contract",
		"A stub's model contract (`contract.json`, what an app relies on from the model) cannot be read or used: it is not valid JSON, has an unknown key, or a value a contract does not take (a type, a shape, an image layout, a task). The message names what.",
		"Fix the contract, or write it again from the real model with `axx models contract <model> -o <stub>/contract.json`.")
	add("AXX-E0701", u, "Invalid model stub mapping",
		"A mapping of a stub (a file of its `mappings` folder) cannot be used: an unknown key, an input that is neither a picture nor a tensor of the input's size, an answer the model's outputs cannot give (an unknown label, the wrong number of values), a second default or none. The message names the mapping.",
		"Fix the mapping. The stubs guide shows what a mapping's input and output take.")
	add("AXX-E0702", u, "Cannot read the model",
		"`axx models contract` reads a model's contract from its file, and could not: the file is not a model of a format axx stubs (by its extension), or not a model it can read (an output that is not a tensor, like a classifier's ZipMap).",
		"Give it the model file the app loads, in a format the message lists; export a classifier without its ZipMap.")
	add("AXX-E0703", u, "Cannot write the stub",
		"`axx models build` resolved the stub, but cannot write it as a model of its contract's format: an ONNX operator set too old for a stub, or an answer that does not fit an output.",
		"The message says what; export the model with a later operator set, or fix the contract.")
	add("AXX-E0704", u, "Cannot use the platform model stub",
		"A prebuilt platform API artifact is invalid, names an unsupported API or contract, or its debug test adapter cannot start. A configured API is never allowed to fall back silently to the real model.",
		"Rebuild the artifact from its contract and mappings, copy it into the app's axx-models folder before launch, and use a supported debug simulator, emulator or browser test environment. The message identifies the unsupported input or missing tool.")

	add("AXX-E0800", u, "No lint rules",
		"`axx.yaml` has a `lint` section, but it (with its includes) defines no rules, so `axx lint` would check nothing.",
		"Add rules under `lint.rules`, or include a rules file with `lint.include`. Remove the `lint` section if the project has no isolation rules, or leave only `config: {mode: warn}` to have the built-in checks only report.")
	add("AXX-E0801", u, "Lint include not found",
		"A file named in `lint.include` (or in an included file's `include`) does not exist. Includes resolve relative to the file that lists them.",
		"Fix the path. If the file is generated (`axx-lint.generated.yaml`), run `axx fixtures generate` first.")
	add("AXX-E0802", u, "Lint include cycle",
		"A lint rules file is included more than once, for example two files that include each other. Every file may be loaded once.",
		"Remove the repeated include.")
	add("AXX-E0803", u, "Invalid lint include",
		"An included lint rules file is not valid YAML, has keys the lint section does not allow, or has a `config:` block (only the including file configures lint).",
		"Keep only `rules:` and `include:` in included files, in the same format as the `lint` section of `axx.yaml`. The message lists each problem with its line.")
	add("AXX-E0804", u, "Invalid lint configuration",
		"A lint rule cannot be used: a missing `regex` (or `jsonPath` for `type: jsonpath`), a regex that is not valid Java syntax or has no capture group, an invalid glob or JSONPath, no `filePatterns`, or a `config.baseDir` that is not a directory.",
		"Fix the reported key. Regexes use Java syntax and extract their first participating capture group, e.g. `id:\\s*\"([^\"]+)\"`.")
	add("AXX-E0805", u, "Invalid lint option",
		"`axx lint --format` names an unknown format, `--mode` is not `error` or `warn`, or an output file cannot be written.",
		"Use `--format human|json|junit|sarif|github` (optionally `NAME:FILE`) and `--mode error|warn`.")
	add("AXX-E0810", lint, "File cannot be evaluated",
		"A file selected by a `type: jsonpath` rule is not valid JSON, YAML, XML or CSV (whichever its extension says), or the JSONPath cannot be evaluated over it, so its values cannot be checked. This fails the rule even in warn mode.",
		"Fix the file at the reported line, or narrow the rule's `filePatterns`/`excludePatterns` so it only selects the files that hold the values.")
	add("AXX-E0811", lint, "File cannot be read",
		"A file selected by a lint rule could not be read (permissions, or it disappeared during the run).",
		"Check the file's permissions, or exclude it with `excludePatterns`.")
	add("AXX-E0812", exitcode.OK, "File skipped: too large",
		"A file selected by a lint rule is larger than `lint.config.maxFileSize` (default 5 MB) and was not checked. This is a warning.",
		"Narrow the rule's `filePatterns`, or raise `lint.config.maxFileSize`.")
	add("AXX-E0820", lint, "Duplicate test data",
		"A value that a lint rule requires to be unique occurs more than once: anywhere (`global-unique`), within one file (`file-unique`), or in more than one file (`cross-file-unique`). Scenarios running in parallel against shared infrastructure collide on such values.",
		"Give each occurrence its own value (for example prefix ids with the scenario or file name). If the value is intentionally shared, add it to the rule's `ignoreValues`; if the rule is too strict, change its `validation`. `mode: warn` reports without failing.")
	add("AXX-E0821", exitcode.OK, "Lint rule finds no values",
		"A lint rule scanned files but its regex (or jsonPath) extracted no value from any of them, so it checks nothing and reports ok. Most often the pattern misses the files' format, like a regex anchored at the start of the line (`^\\s*reference:`) for YAML list items, whose lines start with `- `. This is a warning.",
		"Test the pattern against a line of one of the files and fix it (`^\\s*-?\\s*reference:\\s*\"?([^\"\\s]+)` allows the dash), or narrow `filePatterns` to the files that hold the values.")
	add("AXX-E0830", exitcode.OK, "SQL ordinal addresses a missing entry",
		"A step addresses the Nth selection (or trigger) of the scenario, but fewer than N were retrieved (or created) before it, counting every database service. The step always fails at runtime. This is a warning.",
		"Retrieve the selection before asserting on it, or use the ordinal of an earlier retrieval. Selections and triggers are numbered in the order the scenario creates them.")
	add("AXX-E0831", exitcode.OK, "SQL ordinal label does not match",
		"A retrieval (or trigger) step is labelled with an ordinal it cannot have: selections and triggers are appended in the order they are created, and the ordinal in a creating step is only a label. Later steps that use the label address another entry. This is a warning.",
		"Number retrievals in the order they happen (1st, 2nd, 3rd ...), per database service, and address them by that number.")
	add("AXX-E0832", exitcode.OK, "REST ordinal addresses a missing request",
		"A step adds the Nth request of a REST service before the (N-1)th was added, or addresses a request (or its response) that no step added before it: a service's requests are numbered in the order they are added. The step always fails at runtime. This is a warning.",
		"Add requests in order (`a GET request to ...`, then `a 2nd ordered POST request to ...`), per service, and address them by that number.")
	add("AXX-E0833", exitcode.OK, "REST request added twice",
		"A step adds a request of a REST service that an earlier step added: without an ordinal, `a GET request to ...` is the service's 1st request. The step fails at runtime (Method already set). This is a warning.",
		"Add the next request with the ordered form, like `a 2nd ordered GET request to ...`.")
	add("AXX-E0836", exitcode.OK, "Service used before it is registered",
		"A REST, SQL, MongoDB or Kafka step comes before the scenario registers any service of its pack: the step finds no service and fails at runtime (\"No database services set\"). This is a warning; it is not checked in a project that loads packs of its own, which may register services out of sight.",
		"Register the service first, in the Background for every scenario: `the <name> service with the following properties:` (REST), `a(n) <name> database with the following properties:` (SQL), `a(n) <name> mongo database with the following properties:` (MongoDB) or `the <name> kafka service with the following properties:` (Kafka).")
	add("AXX-E0837", lint, "Scenario checks several behaviors in turn",
		"A scenario does something and checks it, then does something else and checks that: a When step after a Then (When … Then …, then When … Then … again). Each round is a behavior of its own, so the scenario is several in one: a failure in one round hides whether the others hold, and its name can say what only one of them proves. `axx lint` fails on this, unless `lint.config.mode` or `--mode` says warn; `axx validate` and `axx run` report it as a warning.",
		"Write a scenario per behavior: Given steps for the state it starts from (what an earlier round did, like a request executed in a Given), When for the one thing someone does, Then for what is true afterwards.")
	add("AXX-E0838", lint, "Scenario says When or Then twice",
		"A scenario has a second When, or a second Then, with no round between them. A scenario is one behavior, and And adds to the When or the Then it follows. `axx lint` fails on this, unless `lint.config.mode` or `--mode` says warn; `axx validate` and `axx run` report it as a warning.",
		"Write And if the step is part of the same action, or also true afterwards. If it is another behavior, give it a scenario of its own, with what this one did as Given steps. To only report it while you clean up a suite, set `lint.config.mode: warn` in axx.yaml.")
	add("AXX-E0839", exitcode.OK, "Deprecated step",
		"A feature uses a step that is deprecated. The step works as it did: a deprecated step, flag or setting keeps working until the next major version, which drops it. This is a warning.",
		"Use what the message names instead, before the next major version. `axx steps show <id>` shows the step and what replaces it.")
	add("AXX-E0840", exitcode.OK, "A pack's check of a feature",
		"One of the project's packs found something wrong in a feature: a pack that gives a meaning to something a feature says (a tag, say) checks that it says it right. The message says what is wrong, and which pack's check it is. This is a warning: the scenario runs.",
		"Put right what the message names. `axx lint` lists every check and the pack it is of.")
	add("AXX-E0841", exitcode.OK, "Value kept and never read",
		"A `$>name` keeps the value a step finds, for `${var:name}` in the steps after it (ADR 0024), and the row it stands in then checks only that there is a value. No step after this one reads the name, so the value is kept for nothing, and what looks like a check of it is none. This is a warning: the scenario runs.",
		"Read the value in a later step with `${var:name}`, or write the value the step must find in the row.")
	add("AXX-E0842", lint, "Step of a pack CI leaves out",
		"A test uses a step of a pack that axx-packs.yaml lists under local: the packs people use on their own machines, which CI leaves out (where CI is set, or AXX_LOCAL_PACKS=false). The test passes on the machine that has the pack and fails in CI, where the step is undefined. `axx lint` fails on this, unless `lint.config.mode` or `--mode` says warn; `axx validate` and `axx run` report it as a warning.",
		"List the pack under packs in axx-packs.yaml, for every machine: `axx pack add <pack>` moves it there. Or write the step with a pack every machine has.")
	add("AXX-E0835", exitcode.OK, "Stale selection",
		"A step without an ordinal (`the selection has 1 row`, `the 1st document for the selection …`) checks a scenario's first selection, but a later selection was retrieved before it and no step checks that one. The step reads as if it checked the latest, while it asserts on what came back before; the later retrieval checks nothing (or only that its rows came, for a polling one). This is a warning.",
		"Name the selection the step means, like `the 2nd selection has 1 row`: selections are numbered in the order the scenario retrieves them.")
	add("AXX-E0834", exitcode.OK, "REST payload value in single quotes",
		"A row of `the request payload properties are:` has a value in single quotes, like `'{\"name\":\"Ada\"}'`. In a table, single quotes are part of the value, so the property is set to that text, quotes and all, not to the JSON or the string inside (single quotes do quote a value in a step's own text). The request then usually fails for a reason the scenario did not mean to test. This is a warning.",
		"Write JSON without quotes (`{\"name\":\"Ada\"}`), and a string in double quotes (`\"10115\"`) or, when it cannot read as anything else, bare (`PX-4101`).")

	f := exitcode.Failed
	add("AXX-E0900", u, "Invalid fixtures configuration",
		"The fixtures section of axx.yaml cannot be used: a `sources` root does not exist, lies inside `baseDir` or contains it, a glob is malformed, a conformance rule names an unknown family, or two families or expression functions claim one name.",
		"Fix the fixtures section of axx.yaml; sources roots are relative to `fixtures.baseDir` and must be disjoint from it.")
	add("AXX-E0901", u, "Invalid fixture spec",
		"A `*.factory.yaml`, `*.fixture.yaml` or `*.prototype.yaml` file is malformed (unknown field, wrong type, empty factory), cannot be bound to a factory, claims a fixture key twice, names an unsupported family, or declares an identity without a path.",
		"The message names the file. `axx schema --kind factory|fixture|prototype` prints the formats; bind a fixture explicitly with `factory: <root-relative-path>`.")
	add("AXX-E0902", f, "Fixture generation failed",
		"Expanding the specs failed: a required field no layer resolves, a value of the wrong type, an unknown field, a schema oracle rejecting the output, an identity collision, a `$ref` that resolves to nothing, or an expression that cannot be evaluated.",
		"Fix the factory sources (defaults:, prototype, fixture data) as the message says, then run `axx fixtures generate`.")
	add("AXX-E0903", f, "Hand-edited managed file",
		"`axx fixtures generate` refused to overwrite managed files whose content no longer matches the sha256 in axx-fixtures.manifest.yaml (or the pairings lock was edited).",
		"Lift the change into the factory spec (or re-adopt the file), or revert the file. There is no force option that discards edits.")
	add("AXX-E0904", f, "Fixture check failed",
		"`axx fixtures check` found a managed file that differs from what its factory generates (drift), a missing ignored output, or a manifest that does not list exactly what the factories produce.",
		"Edit the factory sources, not the generated files, and run `axx fixtures generate`; commit the result.")
	add("AXX-E0905", f, "Adoption refused",
		"`axx fixtures adopt` refused: the files are already managed, the factory exists, fixture keys collide, the glob matches nothing, the family cannot adopt, or regenerating from the adopted spec would change a file's data. Nothing was written.",
		"Fix the cause the message names and run adopt again; `--dry-run` verifies without writing.")
	add("AXX-E0906", env, "Version control command failed",
		"`axx fixtures untrack` could not run `git ls-files` or `git rm --cached` (the tool is missing, the directory is not a work tree, or it timed out).",
		"Run it inside the repository that holds the fixtures, with git on PATH.")
	add("AXX-E0907", u, "Fixture schema unusable",
		"A governing schema (Avro .avsc, JSON Schema, OpenAPI component, XSD, .proto or descriptor set, SQL DDL) cannot be read or compiled, or the reference form is not supported (classpath: and class: refs need a JVM).",
		"Check the path: factory.schema is relative to the factory file, a conformance rule's schemaRef to fixtures.baseDir.")
	add("AXX-E0908", f, "Fixture file I/O error",
		"A fixture, spec, manifest or output file could not be read or written.",
		"Check that the path exists and that its permissions allow reading and writing.")
	add("AXX-E0909", u, "Invalid adopt options",
		"`axx fixtures adopt` needs either --schema, --files and --factory, or --into and --files.",
		"Run `axx fixtures adopt --help`.")
	add("AXX-E0910", u, "Nothing to explain",
		"`axx fixtures explain` was given a file the fixture factory does not generate (and no fixture's `*.fixture.yaml`), or a path that holds no single value in it: a path it has no value at, an object rather than one of its fields, or a dataset path that is not `<table>[<row>].<column>`.",
		"Give a file listed in axx-fixtures.manifest.yaml (or its `*.fixture.yaml`) and the dotted path of one value in it, like `recipient.postcode` or `items[0].sku`.")
	add("AXX-E0911", u, "Unknown fixture",
		"A fixture reference (`<factory>#<fixture>`), by which a pack names a fixture it produces instances of, names no factory, a base name several factories share, or no fixture of the factory.",
		"Name the factory by its path from the fixtures resource root without `.factory.yaml` (`orders/orders`), or by its file's base name (`orders`) when no other factory has it, and a fixture key it binds; the message lists the ones there are.")

	add("AXX-E1000", u, "Coverage without its packs",
		"A run with coverage (`axx run --coverage`, `run.coverage`) measures the services with a coverage section, with coverage-core and the pack of each service's runtime, and the project lists none of them. Also: a measured service could not be readied for its runtime as it started.",
		"Add the pack of each service's runtime, which brings coverage-core: `axx pack add coverage-jvm` (or coverage-go, coverage-python, coverage-node).")
	add("AXX-E1002", env, "No coverage from a measured part",
		"The minimums apply to the run (a run of every scenario, with minimums in packs.coverage-core), and a part they apply to has no coverage: a service killed after its stop grace before it wrote it, one that exited on its own, one whose command runs no coverage (a Go build without -cover), or a part with minimums the run did not measure. The message says why for each. A run never takes a missing coverage for 0%.",
		"Give the service the grace to write its coverage as it exits (`stop.grace`), make it exit on its stop signal, and check its coverage section's command; `.axx/logs/services.log` has its output.")
	add("AXX-E1003", env, "Cannot read a service's coverage",
		"What a measured service wrote into its coverage folder cannot be read by its runtime's pack: a report that is not lcov or Cobertura, or a runtime's data its tools cannot convert. The message has the tool's words.",
		"Look at the files in the folder the message names; for a service of the `report` runtime, write lcov (`*.info`) or Cobertura (`*.xml`).")
	add("AXX-E1004", u, "Invalid coverage minimums",
		"packs.coverage-core sets a minimum of a metric a part's runtime does not measure (Go measures no branches or functions, coverage.py no functions), or of a metric no part measures.",
		"Set minimums of what the parts' runtimes measure: lines, for every runtime.")
	add("AXX-E1005", u, "Coverage of runs that are not the shards of one run",
		"`axx coverage check` merges the shards of one run with coverage: each shard of the same scenarios (`--shard i/n`, for every i of one n) once, written by the same axx, or one whole run. These are not: a shard is missing or twice, the runs are of other scenarios or another axx, or one ran part of its share (`--tags`, a path).",
		"Check the shards of one run together, each once: name the folders each shard's run wrote its reports to.")
	add("AXX-E1006", exitcode.Coverage, "Coverage under a minimum",
		"`axx coverage check` merged the shards' coverage, and it is under a minimum packs.coverage-core sets. (`axx run --coverage` says so with exit code 6 as well, in its report, not with this error.)",
		"Write scenarios for the code the report shows no run reached, or lower the minimums.")
	add("AXX-E1007", u, "Kept services without coverage",
		"A run with coverage reuses services `axx up` keeps, which it started without coverage, so the run cannot measure them. Also: another run is measuring the services `axx up --coverage` keeps, whose coverage two runs would reset for each other.",
		"`axx down`, then `axx up --coverage`, or let the run start the services itself; or wait for the other run to end.")
	add("AXX-E1100", u, "Invalid controls settings",
		"packs.controls-core cannot be read, or names something the pack does not know: a list that none of the project's packs carries, a file of controls that cannot be read or names no framework, a control its framework has not, or an exception without a reason or, for an accepted one, without its last day. The message says which.",
		"Put right what the message names. `axx controls list` shows the frameworks and the lists the project has.")
	add("AXX-E1101", u, "Not evidence of controls",
		"A file given as evidence cannot be read, or is none: evidence is what a run wrote (run.json, in packs.controls-core.folder), or a file that names its source and the controls it covers or fails. Also: no run has written its evidence yet.",
		"Run the scenarios (`axx run`), or name the files or folders of the runs to judge.")
	add("AXX-E1102", u, "Evidence that cannot be judged together",
		"The evidence is of different commits, of different versions of axx, or of another version of a framework than the project has now. A control proven on another commit is not proven on this one, and a control's ID can mean another control in another version of its framework.",
		"Give `axx controls check` the evidence of the runs of one commit, by one axx, with the lists the project requires now.")
	add("AXX-E1103", exitcode.Failed, "A required control is not covered",
		"`axx controls check` judged the evidence, and a control the project is required to cover is not covered: a scenario that claims it did not pass, no scenario claims it, it takes more scenarios than passed, or its exception has ended. Also: a tag names a control its framework has not.",
		"Write the scenario that proves the control and give it the control's tag, or record what covers it elsewhere (packs.controls-core.evidence) or why it does not apply (exceptions). `axx controls show <control>` shows what one requires.")
	add("AXX-E1104", u, "Unknown control, list or format",
		"A command names a control of no framework the project has, or a control its framework has not, or a report format none of the project's packs writes.",
		"`axx controls list` shows the project's frameworks and finds controls by a word; the message lists the formats.")
	add("AXX-E1001", u, "Unknown coverage runtime",
		"A service's `coverage.runtime` names a runtime that none of the project's coverage packs measures. The message lists those they do.",
		"Add the pack of its runtime (`axx pack add coverage-<runtime>`), or name one of the runtimes listed; `report` is a service that writes lcov or Cobertura itself.")
}
