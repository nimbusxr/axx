---
title: Prove security controls
description: Show which of the controls your project is required to cover its scenarios prove - OWASP ASVS, NIST SP 800-53, PCI DSS or your own rules - with one report for security teams and auditors, a check that fails when a required control is not covered, and how the list, the exceptions and the gate are kept out of a project's own hands.
---

A security standard is a list of controls: "passwords are at least 8 characters long", "a session ends when the user signs out". Many of them are statements about how a running system behaves, which is what a scenario checks.

With the controls packs, a scenario says which control it proves, and Axx keeps count: which of the controls your project is required to cover are proven, by which scenarios, and which are not.

```text
controls: 41 of 52 required are covered (38 proven, 3 by other evidence), 3 excepted, 8 not covered
  asvs:6.3.1  not covered    no scenario is tagged @asvs:6.3.1
  asvs:7.4.1  failing        features/sign-out/sign-out.feature:12 failed
```

:::caution[Experimental]
The controls packs are [experimental](/explanations/stability/): they may change in any release. Nothing about them affects a project that does not add them.
:::

## Set it up

1. Add the pack of the framework you work to. It brings `controls-core`, which does the counting.

   ```sh
   axx pack add controls-asvs     # OWASP ASVS 5.0
   axx pack add controls-nist     # NIST SP 800-53, revision 5
   ```

   For any other framework, add `controls-core` alone and list the controls yourself ([below](#a-framework-of-your-own)).

2. Say which controls the project is to cover, in `axx.yaml`:

   ```yaml
   packs:
     controls-core:
       require: [asvs-5.0-level-1]
   ```

   `axx controls list` shows the lists your packs carry.

3. Tag each scenario with the control it proves. The tag is the framework's key, a colon, and the control's ID:

   ```gherkin
   @asvs:6.2.1
   Scenario: A password under 8 characters is refused
     Given a POST request to /api/accounts
     And a request payload using an application/json empty content template
     And the request payload properties are:
       | email    | hanna@example.com |
       | password | "short"           |
     When the request is executed
     Then the response status code is 422
   ```

   A tag on a `Feature` or a `Rule` covers every scenario under it. A scenario can carry several tags, of several frameworks.

4. Run as usual. The run ends with the summary above, and writes what it proved to `.axx/controls/run.json`. A run never fails because of a control.

## Find the control to tag

Search by a word, then read the one you mean:

```sh
axx controls list password length
axx controls show asvs:6.2.1
```

`show` prints what the control requires, the list that requires it, and how it stands: the scenarios that claim it, and whether they passed.

A tag that names a control its framework does not have is most likely mistyped. `axx lint`, `axx validate` and `axx run` warn about it and suggest the nearest control, and your editor marks the tag.

## How a control stands

| State | Meaning |
| --- | --- |
| proven | every scenario tagged with it passed |
| covered | something other than a scenario covers it |
| excepted | the project recorded an exception |
| partly proven | its scenarios passed, and it takes more of them |
| failing | a scenario tagged with it did not pass, or another source says it fails |
| not covered | nothing covers it |

The first three count as covered. The others do not.

**Every scenario tagged with a control must pass.** One that fails makes the control failing, whatever else covers it.

## What a scenario cannot prove

Some controls are not about behaviour ("the design is documented"), and some are checked by other means. Record both, so the report is complete.

**Evidence from elsewhere.** A pen test, a scanner or a review covers controls too. Write a file that names its source and the controls it covers or fails:

```yaml
# security/pen-test-2027-03.yaml
source: Pen test, March 2027
link: https://example.com/reports/pen-test-2027-03
date: 2027-03-14
controls:
  asvs:7.1.1: covered
  asvs:8.2.2:
    state: failing
    note: Finding 12, open
```

**Exceptions.** A control that does not apply, or a risk that is accepted for a time. Keep them in a file of their own, so `axx.yaml` stays short:

```yaml
# security/exceptions.yaml
exceptions:
  - control: asvs:5.2.1
    kind: not-applicable
    reason: The service takes no files.
  - control: asvs:6.3.3
    kind: accepted
    reason: Multi-factor sign-in ships in the June release.
    until: 2027-06-30
```

An accepted exception ends with its day. From the day after, the control counts as not covered again.

**Name the files in `axx.yaml`.** Both settings take a list. Each item is a file, by its path in the project, or what such a file holds, written out. Use as many files as suit you, one per team or per area:

```yaml
packs:
  controls-core:
    require: [asvs-5.0-level-1]
    evidence:
      - security/pen-test-2027-03.yaml
      - source: Code review, April 2027
        date: 2027-04-02
        controls:
          asvs:2.1.1: covered
    exceptions:
      - security/exceptions.yaml
      - security/exceptions-payments.yaml
      - control: asvs:5.3.1
        kind: not-applicable
        reason: The service stores no uploaded files.
```

A control has one exception. If two of them name the same control, axx stops and says where each one is, because it cannot tell which one should count.

Every report shows every exception with its reason and where it is recorded: the file, or `axx.yaml`.

## The report

```sh
axx controls report                              # in the terminal
axx controls report --format markdown            # for a pull request or a wiki
axx controls report --format csv -o controls.csv # for a spreadsheet, or a tool that takes one
axx controls report --format json                # as data
```

The report lists every required control with what covers it: its scenarios by name and file, the other evidence with its link, and the exception with its reason. Controls that are covered and in no required list come after.

Other packs add formats.

### OSCAL

OSCAL is NIST's format for security assessments, which United States government programs and many compliance tools read. Add the `controls-oscal` pack, and the report is written as OSCAL assessment results:

```sh
axx pack add controls-oscal
axx controls report --format oscal --out assessment-results.json
```

- **Each framework is a result,** with the controls it reviewed.
- **Each scenario is an observation** of a test, with its feature file and line as the evidence. What another source says is an observation too, with its link.
- **Each control is a finding:** satisfied or not satisfied, with the observations it rests on.
- **A control that does not apply** is satisfied, and its implementation status says not-applicable, with the reason.
- **A risk accepted until a day** is a risk whose deviation is approved, with that day as its deadline. Its control stays not satisfied.

The document is valid against NIST's schema (OSCAL 1.1.3), and names controls as OSCAL does: `ia-5.1` for NIST's IA-5(1), `V6.2.1` for an ASVS requirement. It names no assessment plan, as the scenarios have none: a note in the document says so. A program that requires one (FedRAMP's, say) has rules of its own beyond the format, which the document does not claim to meet.

## Turn on the gate

`axx controls check` fails when a required control is not covered. Add it to CI when the project is ready:

```sh
axx run
axx controls check
```

It reads the evidence the run wrote, prints what is not covered, and exits with 1 when something is not.

**When CI splits the suite across jobs,** no single job sees every scenario. Each job keeps its evidence, and one last job checks them together:

```sh
# in each job
axx run --shard 1/3            # writes .axx/controls/run.json

# in the last job, with each job's evidence downloaded
axx controls check shard-1/ shard-2/ shard-3/
```

A control is proven when the scenarios that claim it passed, across all the runs. Runs of different commits are refused.

**For a gate a project cannot lower,** someone outside the project keeps the list and the approved exceptions, and the check goes by them ([Work with the approver](#work-with-the-approver)).

### Sign what was checked

`check` writes what it judged to `.axx/controls/checked.json` and prints the file's SHA-256. The file is the same, byte for byte, for the same evidence. Sign it with the tool your CI already has. On GitHub, an attestation says which workflow made the file, on which commit:

```yaml
permissions:
  id-token: write
  attestations: write

steps:
  - run: axx controls check shard-*/
  - uses: actions/attest-build-provenance@v4
    with:
      subject-path: .axx/controls/checked.json
```

An auditor then checks the file against it:

```sh
gh attestation verify checked.json --repo your-org/your-repo
```

On other CI systems, `cosign sign-blob` signs the same file.

## Several scenarios for one control

A control with several sides needs a scenario for each: a short password is refused, and a long one is accepted. Tag each of them. The report names every scenario behind a control, so a reviewer can judge whether they are enough.

A list of your own can say how many it takes:

```yaml
controls:
  "8.3.4":
    title: An account locks after repeated wrong passwords
    scenarios: 2
```

With fewer passing scenarios than that, the control is partly proven, which does not count as covered.

## A framework of your own

For PCI DSS, ISO 27001, SOC 2 or your own rules, list the controls in a file. Axx ships none of their text: those standards are copyrighted, and whoever holds the licence writes the titles.

```yaml
# security/pci.yaml
framework: pci
title: PCI DSS
version: "4.0.1"
controls:
  "8.3.6": Passwords are at least 12 characters long
  "8.3.4":
    title: An account locks after repeated wrong passwords
    scenarios: 2
```

```yaml
packs:
  controls-core:
    require: [security/pci.yaml]
```

Scenarios then claim its controls with `@pci:8.3.6`. The same file works for a framework a pack carries: `framework: nist` with the IDs of the NIST controls your scenarios are to prove.

To give one list to many repositories, or to add a report format or a way to read another tool's results, [write a controls pack](/guides/write-a-controls-pack/).

## Work with the approver

Someone other than the people who write the scenarios approves what must be covered. This guide calls that role the approver. Who it is differs from one organization to the next: a security team, a compliance or risk team, the owner of the system, or a customer or a regulator whose requirements the list comes from.

The approver writes no tests. A team that knows the application proves each control with a scenario in plain language, and the approver reads that scenario.

### Who does what

| | Decides | Does |
| --- | --- | --- |
| Approver | which controls are required, and which exceptions are approved | keeps the list and the exceptions, and owns the gate |
| Application team | how its application meets each control | writes the scenarios, tags them, and records what is covered elsewhere |
| Auditor | whether the evidence is enough | reads the report, samples the scenarios, and verifies where the report came from |

### Agree on the list

1. Start from the framework the organization works to. `axx controls list` shows the lists the packs carry, such as the three levels of OWASP ASVS. For NIST SP 800-53, PCI DSS, ISO 27001 or your own rules, write the list as a file ([A framework of your own](#a-framework-of-your-own)).
2. Go through it with the application team, one control at a time. `axx controls show asvs:8.2.2` prints what a control requires. Each control ends up in one of three places:
   - **A scenario will prove it.** It stays in the list.
   - **Something else covers it:** a pen test, a scanner, a review. It stays in the list, and an [evidence file](#what-a-scenario-cannot-prove) names the source.
   - **It does not apply,** or the risk is accepted for a time. It stays in the list, with an exception that says why.
3. Say how many scenarios a control takes, where one is not enough: `scenarios: 2` for a control with two sides.

A control never leaves the list because it is hard. It stays, and the report shows it as not covered until something covers it.

### Keep the list, the exceptions and the gate

A project's settings are files a developer, or a coding agent, can change. Three things must not be theirs alone to change: the list, the exceptions, and the check itself.

**The simple way: files in the project, which need the approver's review.**

1. Keep the list and the approved exceptions in a folder of the project, and name both in the check:

   ```sh
   axx controls check --require security/controls.yaml --exceptions security/exceptions.yaml
   ```

   ```yaml
   # security/exceptions.yaml
   exceptions:
     - control: asvs:5.2.1
       kind: not-applicable
       reason: The service takes no files.
     - control: asvs:6.3.3
       kind: accepted
       reason: Multi-factor sign-in ships in the June release.
       until: 2027-06-30
   ```

2. Make that folder, and the CI file that runs the check, need the approver's review. On GitHub, that is a `CODEOWNERS` file and a branch rule that requires the owners' review:

   ```text
   /security/                  @your-org/security
   /.github/workflows/ci.yml   @your-org/security
   ```

Name the approved file in `axx.yaml` too (`exceptions: [security/exceptions.yaml]`), so that every run and report goes by it, not only the check.

A team can still write an exception into its own `axx.yaml`, or into a file of its own that it names there. With `--exceptions`, that is a request: the report lists it under "Exceptions the project asks for, which are not counted", and the control stays not covered until the approver adds it to the approved file.

**The stronger way: nothing in the project.**

1. Publish the list as a [controls pack](/guides/write-a-controls-pack/), or keep it in a repository of the approver's. Its version is the baseline's version.
2. Run the check in a workflow the approver owns and every repository must pass (on GitHub, a ruleset that requires a workflow). That workflow gets the lists and the approved exceptions from that repository, and the evidence from the project's runs.

Either way, a run never fails because of a control. Only the check does, so a team is not blocked while it works toward the list, and the gate is switched on when both teams agree it is time.

### Review what stands behind a control

A tag is a claim. `@asvs:8.2.2` on a scenario says "this proves it", and Axx cannot tell whether that is true. A person can, quickly:

- **In a pull request.** `axx controls report --format markdown` lists each control with its scenarios by name. Written to the CI job's summary, it shows a reviewer what stands behind every control, and what a change took away.
- **By reading the scenario.** A scenario is a few lines of plain language: what the system starts from, what someone does, and what must be true afterwards.
- **By requiring the approver's review of the features that matter most.** A `CODEOWNERS` line for the folder of the sign-in features, say.

What Axx does check: a tag that names no control is reported, a control whose scenario fails is failing whatever else covers it, and a tag that is removed leaves its control not covered, which the gate refuses.

## For auditors

An auditor asks for these, of the commit that was released:

1. **The report,** in the format the auditor works with: Markdown to read, CSV for a spreadsheet, or OSCAL assessment results (`controls-oscal`) for a tool that reads them.
2. **The file the check wrote,** `checked.json`, and its attestation, where the project signs it ([Sign what was checked](#sign-what-was-checked)).
3. **The evidence files** of other sources, each with a link to its report.

What each entry of the report means:

| In the report | What it means | What to look at |
| --- | --- | --- |
| proven | every scenario tagged with the control passed in that run | the scenarios: each has its file and line at that commit |
| covered | another source says so | the source's own report, by its link |
| excepted | the control does not apply, or its risk is accepted until a day | the reason; who approved it is in the history of the exceptions file |
| partly proven, failing, not covered | the control is not met | |

To verify where a signed file came from, on GitHub:

```sh
gh attestation verify checked.json --repo your-org/your-repo
```

It confirms that the file was made by that repository's workflow, at the commit it names, and has not changed since.

## What Axx does not claim

- **"Proven" is the name of a state.** It means that every scenario tagged with the control passed, against the running system, in that run. It does not mean that those scenarios test everything the control asks for. Axx cannot judge that, and a person can: the report names each control's scenarios, in plain language, so a reviewer can read them and decide.
- **Axx checks behaviour.** It does not read code, so "queries are parameterized" is not something a scenario shows; "this injection attempt is refused" is.
- **A report is not a certification.** It is evidence for the people who decide.
