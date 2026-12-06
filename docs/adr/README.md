# Architecture Decision Records

Decisions that shape axx's public contracts, in [MADR](https://adr.github.io/madr/) format.
Add one (next number, `NNNN-kebab-title.md`) for any change to step text,
CLI JSON output or exit codes, the `axx.yaml` schema, or release/versioning policy.

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-build-in-go.md) | Build axx in Go with its own Cucumber executor | Accepted |
| [0002](0002-step-protocol.md) | Language-agnostic step protocol: JSON-RPC 2.0 over stdio | Superseded by 0009 |
| [0003](0003-cli-contract.md) | CLI contract: JSON envelope, exit codes, error codes | Accepted |
| [0004](0004-versioning-and-release.md) | Versioning and release: v0.x pre-releases via release-please + GoReleaser | Accepted |
| [0005](0005-docs-platform.md) | Docs platform: Starlight, generated reference, agent-first outputs | Accepted |
| [0006](0006-license.md) | License Apache-2.0 with DCO | Accepted |
| [0007](0007-java-compatibility-layer.md) | Value semantics of the established Java libraries, verified by recorded oracles | Accepted; amended by 0014 |
| [0008](0008-publish-from-release-workflow.md) | Publish every component from release.yml, gated on release-please outputs | Accepted |
| [0009](0009-go-packs.md) | Custom steps are Go packs; the axx executable loads the packs a project uses | Accepted |
| [0010](0010-payload-properties-create-missing-objects.md) | Setting a payload property creates the objects its path lacks | Accepted |
| [0011](0011-desktop-apps-through-the-accessibility-tree.md) | Desktop apps are tested through the operating system's accessibility tree | Accepted; amended by 0012 |
| [0012](0012-one-vocabulary-for-apps-and-a-file-context-for-everything-under-test.md) | Every app is driven with the same steps, and everything under test has a file context | Accepted |
| [0013](0013-phones-through-their-drivers-served-by-device-hosts.md) | Phones are driven through their own drivers by axx, and served by device hosts | Proposed |
| [0014](0014-a-value-means-what-it-says.md) | A value means what it says, in every pack | Accepted |
| [0015](0015-a-project-names-the-axx-version-it-runs-on.md) | A project names the axx version it runs on; the installed axx hands over to it | Accepted |
| [0016](0016-a-macos-launcher-is-the-one-identity-a-person-allows.md) | On macOS, axx runs desktop scenarios under a launcher of its own, the one identity a person allows | Proposed |
| [0017](0017-a-run-measures-the-coverage-of-the-system-under-test.md) | A run measures the coverage of the system under test, through one pack per runtime | Accepted |
| [0018](0018-a-pack-has-a-side-in-the-axx-host.md) | A pack has a side in the axx host, and web-core's starts the browser a sandbox keeps from starting | Accepted |
| [0019](0019-devices-and-apps-start-in-the-axx-host-once-approved.md) | Devices and desktop apps start in the axx host, each app once its person approved it | Accepted |
| [0020](0020-a-scroll-is-asked-of-the-view-a-swipe-is-a-finger.md) | A scroll is asked of the view; a swipe is a finger | Proposed |
| [0021](0021-a-pack-can-be-experimental.md) | A pack can be experimental: it may still change, and adding it is the opt-in | Accepted |
| [0022](0022-scenarios-claim-controls-and-a-report-shows-what-covers-each.md) | Scenarios claim controls with tags, and a report shows what covers each required control | Accepted |
| [0023](0023-references-expand-once-before-a-step-runs.md) | References expand once, before a step runs | Accepted |
| [0024](0024-a-step-keeps-a-value-it-finds-for-the-steps-after.md) | A step keeps a value it finds, for the steps after it | Proposed |
