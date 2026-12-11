---
title: Set up your editor
description: See Axx's steps in feature files as you write them - problems flagged as you type, step completion, docs on hover and highlighted parameters - in IntelliJ IDEA, VS Code or any editor with LSP support.
---

Axx's steps are defined inside the `axx` binary, not in your project, so an editor cannot find them on its own. `axx lsp`, a language server built into the binary, tells the editor about them. The IntelliJ plugin and the VS Code extension start it for you. In feature files you get:

- undefined, ambiguous and misused steps, and Gherkin syntax errors, flagged as you type, with the closest real steps;
- table values that could be read two ways ([`01067`, an empty cell](/references/steps/#values)), flagged with the forms to write;
- completion of step text, with the step's parameters as placeholders;
- the step's documentation, and the values of its parameters, on hover;
- go to a step's definition: the Go code that defines it when that code is on your machine (your custom packs, or axx built from source), otherwise the step's entry in a reference page;
- the files that steps name: Ctrl/Cmd+click a seed, a payload, a schema, an OpenAPI document or a log's `file://` url to open the file, get its path completed as you type, and a warning when it does not exist (with a pointer to `axx fixtures generate` for a fixture that is not generated yet). These are the steps' `{filepath}` parameters and file properties, and the Examples cells that fill them in; the file is found the way the step finds it, in the `resources` directories, next to `axx.yaml` or at an absolute path. A log's file may appear only during the run, so it is never flagged;
- the files that steps name, shown without opening them: hover over a path to see the file, and in IntelliJ IDEA, show it under its line too ([Preview the files that steps name](#preview-the-files-that-steps-name));
- highlighted parameter values and Scenario Outline `<placeholders>`.

The steps are the ones your project loads, custom packs included ([Choose packs](/guides/use-packs/)). The server finds the project's `axx.yaml` itself, even when it is in a subdirectory of the folder you opened.

Each plugin's version starts with the major and minor of the axx it was released for (`0.7.…`); its third number is the day of its release.

## IntelliJ IDEA

Needs IntelliJ IDEA 2026.1.4 or later (or another JetBrains IDE of that version).

1. Install the **axx** plugin from the [JetBrains Marketplace](https://plugins.jetbrains.com/plugin/34540-axx): *Settings | Plugins | Marketplace*, search for axx.
2. Install the **Gherkin** plugin too: it highlights Gherkin keywords, and the axx plugin needs it for the run icons in the gutter, for running a feature file or directory, and for breakpoints on steps. The Gherkin plugin, and Cucumber+ if you have it, look for step definitions in code and would mark every Axx step as undefined, so the axx plugin turns those inspections off in Axx projects.
3. Open a `.feature` file. The server appears in the **Language Services** widget in the status bar, where you can restart it.

If `axx` is not on your `PATH`, set **axx executable** in *Settings | Tools | axx*.

`axx.yaml`, its `axx.<name>.yaml` overlays and the fixture spec files (`*.factory.yaml`, `*.fixture.yaml`, `*.prototype.yaml`) get completion, documentation and validation from the schemas of the axx your project runs on. The plugin asks that axx for them (`axx schema`), so they match it even when the plugin is older or newer than your axx. Each pack's settings are in them, under `packs` (`packs.rest`, `packs.web-core`), your project's own packs' too. When your `axx.yaml` names a version (`axx: 0.6.1`), they are that version's.

The plugin asks again when they may have changed: when you come back to the IDE (after upgrading axx in a terminal, or changing one of your own packs), when you save `axx.yaml`, when your packs change (`axx-packs.yaml`, `axx-packs.local.yaml` or `axx-packs.lock`), and when you change **axx executable**. Each time it asks for `axx.yaml`'s schema, and for the others only when that one changed. Until axx has answered, and if the plugin can't find it, the plugin uses the schemas it comes with. There is nothing to set up, and the address a comment at the top of the file names is never downloaded.

## VS Code

Needs VS Code 1.125 or later (or an editor built on that version).

1. Install the **axx** extension: search for `nimbusxr.axx` in the Extensions view.
   - VS Code installs it from the [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=nimbusxr.axx).
   - Editors built on VS Code, VSCodium among them, install it from [Open VSX](https://open-vsx.org/extension/nimbusxr/axx).
   - On a network that reaches neither, download the `.vsix` file of a [release of the extension](https://github.com/nimbusxr/axx/releases?q=vscode) and run *Extensions: Install from VSIX...*.
2. Disable the official Cucumber extension in Axx workspaces. It looks for step definitions in code and marks every Axx step as undefined.
3. Open a `.feature` file. The extension highlights Gherkin itself and starts the server once the workspace is trusted.

If `axx` is not on your `PATH`, set `axx.path` to its location. The **axx** output channel shows the server's log.

With Red Hat's [YAML extension](https://marketplace.visualstudio.com/items?itemName=redhat.vscode-yaml), `axx.yaml`, its `axx.<name>.yaml` overlays and the fixture spec files get completion, documentation and validation from the schemas of the axx your project runs on, as in IntelliJ: the extension asks that axx for them, and asks again when you come back to VS Code, save `axx.yaml`, change your packs or change `axx.path`. Until axx has answered, it uses the schemas it comes with. A comment at the top of a file goes first there: Red Hat's extension downloads the schema it names, so on a network that blocks that address, remove the comment.

## Preview the files that steps name

A scenario's seeds, payloads, pictures and model stubs are files next to it. You can see them without leaving the feature file. The file you see is the one the step reads, found the same way the step finds it.

- **Hover** over a file's path, in a step or in a table cell. The hover shows the file:
  - a text file's first 40 lines, highlighted. JSON written on one long line, like a model stub or a minified payload, is shown indented;
  - a picture's thumbnail (PNG, JPEG or GIF), with its size in pixels;
  - for any other file, such as a video or a PDF, its size.

  This works in IntelliJ IDEA, in VS Code and in any editor that runs `axx lsp`.
- **In IntelliJ IDEA**, each line that names a file ends with a **▸ preview** toggle. A line that names several files has a toggle for each, labeled with the file's name.
  1. Click the toggle to show the file under the line: a text file's first 20 lines, highlighted as the IDE highlights that kind of file, or a picture's thumbnail.
  2. Click the toggle again to hide it.

  The preview follows the file as it changes, saved or not.

Previews only show a file. To change the file, open it: Ctrl/Cmd+click the path, or click the preview.

## Format feature files

Both editors format a feature file through Axx's language server, so a file gets the same layout as [`axx fmt`](/guides/organize-by-feature/#format-the-feature-files) gives it.

- **IntelliJ IDEA:** choose *Code | Reformat Code*. With text selected, it formats the lines you selected. The axx plugin formats feature files in place of the Gherkin plugin's formatter, so that the layout is the one `axx fmt` gives.
- **VS Code:** run *Format Document* from the Command Palette, or *Format Selection* with text selected. To format each feature file when you save it, turn on the `editor.formatOnSave` setting. If VS Code asks which formatter to use for feature files, choose axx.

A feature file that does not parse is left as it is: its errors show in the editor.

## Other editors

Any editor with LSP support can run `axx lsp` for `*.feature` files. It talks over stdio and finds the project from its working directory. In Neovim 0.11 or later, which gives `.feature` files the `cucumber` file type:

```lua title="init.lua"
vim.lsp.config('axx', {
  cmd = { 'axx', 'lsp' },
  filetypes = { 'cucumber' },
  root_markers = { 'axx.yaml', '.git' },
})
vim.lsp.enable('axx')
```

For completion in `axx.yaml`, editors that use the YAML language server take the comment `axx init` writes at the top of the file, whose address is on GitHub:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx.schema.json
```

`axx schema` prints the schema, for an editor that cannot reach it. It has each pack's settings under `packs`, which the one on GitHub leaves open, so for completion of a pack's settings, write it to a file (`axx schema --out axx.schema.json`) and name that file in the comment instead.

A file that Axx merges over `axx.yaml` (a profile's `axx.<name>.yaml`, or `axx.local.yaml`) says only what differs, so it has a schema of its own, which requires nothing that `axx.yaml` says already. Name that one at the top of such a file:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/nimbusxr/axx/main/schemas/v0/axx-overlay.schema.json
```

`axx schema overlay` prints it. The IntelliJ plugin and the VS Code extension use it for these files without the comment.

## Run and debug scenarios

Both plugins run scenarios from the editor, with the results in the IDE's test view: features, scenarios and steps, each one linked to its line, with expected and actual values for failed assertions.

- **IntelliJ IDEA:** click the run icon in the gutter of a Feature, Rule, Scenario or Scenario Outline line, or of an Examples row, or choose *Run* on a feature file or directory. *Rerun Failed Tests* is in the test view's toolbar.
- **VS Code:** use the run buttons in the gutter or the Testing view.

### With profiles

A run from the editor can apply the project's [profiles](/references/config/#finding-and-merging-files), in order, as `axx run --profile ios,watch` does:

- **IntelliJ IDEA:** the axx run configuration has a **Profiles** list with the project's profiles: check the ones to apply, and move them up and down to set their order. To start every run from the gutter, the editor and the project view with them, check them in the axx configuration template (*Run | Edit Configurations | Edit configuration templates | axx*); those runs are named with them, like `features (ios)`. For one file or directory, *More Run/Debug | Modify Run Configuration…* in its context menu opens its configuration, with the list.
- **VS Code:** the gear next to *Run*, *Debug* and *Watch* in the Testing view picks the profiles all three apply, kept in the workspace's `axx.profiles` setting. They apply in the order the setting lists them; a project without one of them runs without it.

*Debug* instead of *Run* stops at breakpoints in the Go code of the steps ([Stop in step code](/guides/debug-failures/#stop-in-step-code)). It needs a Go debugger: GoLand or IntelliJ IDEA with the Go plugin, or the Go extension in VS Code. Without one, *Debug* runs the scenarios without stopping in step code; breakpoints on steps still pause.

## Watch a run

Scenarios can run with what they do on your screen: their browsers in windows, an iOS simulator in Device Hub, an Android emulator in its window. They run one scenario at a time, slowed down so you can follow what happens ([Watch a run](/guides/watch-runs/)).

- **IntelliJ IDEA:** choose *Watch* next to *Run* and *Debug*, in the gutter menu of a Feature, Rule, Scenario or Examples row line, or in the context menu of a feature file or directory. To watch every run of an **axx** run configuration, check **Watch the browsers** in it.
- **VS Code:** run with the **Watch** profile: from the menu next to the run button in the Testing view, or with *Execute Using Profile* on a gutter button.

Watching runs `axx run --workers 1 --watch --slowdown 300ms`. Set the slowdown in milliseconds, `0` for none: **Slowdown when watching the browsers** in *Settings | Tools | axx*, or `axx.watch.slowdown` in VS Code.

To stop before a step, click in the gutter of its line to set a breakpoint, then *Debug*. The run pauses before that step, and Playwright's Inspector opens next to the browser: resume the run, step through its actions, pick an element or record new ones. When debugging, a failed scenario also pauses there, at the step that failed. *Debug* adds `--debug-steps --workers 1 --set packs.web-core.pauseOnFailure=true` to the run, and `--pause-at` for each breakpoint, as in `axx run features/<file>.feature --pause-at features/<file>.feature:<line>`. *Watch* ignores breakpoints.

While a scenario is paused, put the cursor on a step to highlight the element it names in the page; the status bar says what the step finds, or why it would fail. To try a step in the paused scenario, run it: *Run Step in Paused Scenario* in the editor's context menu (Ctrl+Alt+Shift+R in IntelliJ IDEA), or the **Run in paused scenario** link above each step in VS Code. *Insert Recorded Steps*, in the editor's context menu, inserts the steps you recorded in the Inspector below the cursor.

## Open traces and videos

When a scenario keeps a Playwright trace (a failed one does, by default) or a video, the editor adds it to the scenario's test:

- **IntelliJ IDEA:** the scenario's output in the test view ends with an *Open trace* or *Play video* link, and the scenario's context menu has **Open Trace** and **Play Video**.
- **VS Code:** right-click the scenario in the Testing view, or its gutter button, for **Open Trace** and **Play Video**. The scenario's test output has links too.

A trace opens in an editor tab, in Playwright's trace viewer. The viewer comes with the Playwright driver Axx downloads, and the editor serves it with the trace from your machine, on `127.0.0.1`: nothing but the viewer and the files runs named. So traces open after the run too, offline. Without the driver's viewer, the editor shows the file in your file manager: drop it on [trace.playwright.dev](https://trace.playwright.dev). A video plays in an editor tab.

In IntelliJ IDEA without its built-in browser (JCEF), traces open in your default browser, and videos in your video player. In VS Code, **Open in Browser** at the top of each tab opens its page in your default browser.

## Run with coverage

**Run with Coverage** runs scenarios with `axx run --coverage`, and shows which lines of the services under test they ran, for every language the [coverage packs](/guides/measure-coverage/) measure:

- **IntelliJ IDEA:** choose *Run with Coverage* next to *Run* and *Debug*, in the gutter menu or a feature file's context menu, or on an **axx** run configuration. The coverage shows in the Coverage tool window, the project view and the editor's gutter. It needs an IDE with the platform's coverage, as IntelliJ IDEA has.
- **VS Code:** run with the **Run with Coverage** profile, from the menu next to the run button in the Testing view. The coverage shows in the Test Coverage view and the editor's gutter, with lines, branches and functions.

A run that stops before it measures anything shows no coverage, never an earlier run's.

## Run on fresh services

While `axx up` keeps the services running, a run reuses them with the data earlier runs left. A fresh run starts them again first, as [`axx run --fresh`](/guides/manage-services/#keep-services-running-to-inspect-them) does, and they stay up after it:

- **IntelliJ IDEA:** add `--fresh` to the *Arguments* of an **axx** run configuration.
- **VS Code:** run with the **Run Fresh** profile, from the menu next to the run button in the Testing view, or with *Execute Using Profile* on a gutter button.

Without `axx up`, every run starts its own services, so a fresh run is the same as any other.

## The axx host

For an agent whose sandbox keeps it from Docker, [`axx host`](/guides/run-from-a-sandbox/) starts the project's services on your machine. Both plugins can run it for you:

- **VS Code:** turn on `axx.host.start` in your user settings, and the host starts when a workspace folder whose `axx.yaml` declares services opens. A workspace's own settings can't turn it on, because an agent can write them. **axx: Start axx host** and **axx: Stop axx host** start and stop it by hand.
- **IntelliJ IDEA:** check **Start the axx host when an axx project opens** in *Settings | Tools | axx*. It's an IDE setting, kept outside the project, so an agent can't turn it on. *Tools | Start axx Host* and *Tools | Stop axx Host* start and stop it by hand, and a right click on the host in the status bar has **Restart axx Host**.

For [auto-mode](/guides/run-from-a-sandbox/#auto-mode), where the host approves by itself the changes that can't reach your machine and asks about the rest, turn on `axx.host.auto` in VS Code's user settings, or check **Auto-mode** in IntelliJ IDEA's *Settings | Tools | axx*. Each change it approves shows in a notification, with **Show Diff**.

In IntelliJ IDEA, the host and the runs the plugin starts have the project's JDK (*File | Project Structure | Project | SDK*) as `JAVA_HOME`, with its `bin` first on `PATH`, so a service that runs on Java gets the project's Java. Otherwise they would have the Java of the environment IntelliJ read from your shell when it started, which can be another one. A project without a JDK keeps that environment.

The plugin stops the host when the project closes. Stopping it stops the services of a run in progress and cleans up.

While the host runs:

- A run whose services changed, or the host as it starts, asks you, with what in the change reaches past a container: in a notification in VS Code, and in a dialog in front of IntelliJ IDEA, whose Dock icon (or taskbar button) asks for you when it's in the back. It stays until you answer, as the terminal's question does. **Show Diff** opens the approved and the proposed definition in the diff view. **Approve** lets runs start the services, and **Refuse** fails the run that waits. Only a click there answers: no command or action approves, so neither other plugins nor an agent's editor tools can. If you closed it, click the host in the status bar, or use **Show axx host approval** (*Tools* menu in IntelliJ IDEA, Command Palette in VS Code), to see it again.
- The runs the host serves that the editor didn't start, such as the agent's, show in the test results as they run, named after the run (`axx host: run 4 (axx run --compact)`): a tab of the Run tool window in IntelliJ IDEA, and a test run of their own in VS Code's Testing view. In IntelliJ IDEA the Run tool window comes forward for them without taking the focus; to keep the window you're watching in front, uncheck **Bring the Run window forward when the axx host starts a run** in *Settings | Tools | axx*.
- A run against the services an agent's `axx up` keeps shows as a run of its own too, with its scenarios, beside the `axx up`'s, which goes on after it: it uses those services, and waits, in the order it started, for the runs before it to be done with them. With `axx run --fresh`, the `axx up`'s run shows its services stop and start again, and stays.
- Your own runs from the editor go through the host too, and take their turn with the agent's. In IntelliJ IDEA, a run that has waited a while for another says which run has the services, such as an agent's `axx up` that keeps them until `axx down`, with **Restart axx Host**, which stops that run's services.
- The status bar shows what the host is doing: ready, a run's services starting or running, waiting for your approval, or already running in a terminal. A host you started in a terminal serves the editor's runs too, and asks there.
- The host [moves to the project's version of Axx by itself](/guides/run-from-a-sandbox/#the-host-follows-the-projects-version) when that changes. When it has to ask you first, it asks as it does for an approval.
- The host's log is in the **axx host** output channel in VS Code, and in IntelliJ IDEA's log (*Help | Show Log in Finder/Explorer*).

## Projects and their packs

Each Axx project in the editor (each `axx.yaml`) gets the steps of its own packs, so a repository with several projects works as one with a single project does. When a project's `axx.yaml`, its `axx-packs.yaml` or the code of a pack of its own changes, the server prepares the project again and loads its steps: a step you add to your pack is known once you save it. Until the new steps are ready, the ones before them answer, and if they cannot load, the editor says why and keeps them.

After you upgrade Axx, restart the server: from the Language Services widget in IntelliJ, with **axx: Restart language server** in VS Code, or by restarting the editor.
