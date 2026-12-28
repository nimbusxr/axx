# AGENTS.md: working on the axx codebase

axx (github.com/nimbusxr/axx, "axxeptance") is an open-source acceptance testing framework, the
behavioral verification layer for agentic software factories: it verifies running software against
executable acceptance criteria, black-box.

This file is for agents *contributing to axx*. If you are *using* axx in another repo, install
the skills instead: `axx skills install`.

## Layout

- `cmd/axx`: CLI entry point; it calls `app.Main`, as the builds with a project's packs do.
  `internal/cli`: cobra commands.
- `internal/{config,interp,feature,match,engine,runner,report,lifecycle}`: the core runner.
  `internal/check`: which steps of a feature cannot run (undefined, ambiguous, the wrong argument, a
  value the rule cannot read), reported through it by `axx validate`, `axx doctor`, the MCP server
  and the language server. `internal/lint`: `axx lint`, whose feature checks `axx validate` and
  `axx run` report as warnings. `internal/featurefmt`: the one layout of feature files, for
  `axx fmt` and the language server's formatting; it changes only where things sit, and refuses a
  layout that Cucumber's parser reads differently from the file. A test keeps the repository's
  features formatted: after editing one, run `go run ./cmd/axx fmt <file>`.
- `core`: the public core every pack builds on (scenario, steps, service registry, state,
  errors, interpolation, shared parameter types, and the rule every pack reads a feature's values
  by: `core/value.go`, ADR 0014, with `TableDoc.Values` saying what a step's table holds). A step's
  other wordings (`StepDef.Also`) run it and stay out of the lists, as do REST's payload property
  steps' forms with the ordinal first (`<id>.leading`).
- `fixtures`: the public package a pack makes data with: one fixture's values for an instance the pack
  names, deterministically, as `axx fixtures check` resolves them (`internal/fixtures/instance.go`).
  A spec's `${ name(args) }` calls an expression function: axx's own are for hashing and encoding only
  (`internal/fixtures/functions.go`; keep it so), and a project's come from its packs
  (`core.FixtureFunction`, `Manifest.FixtureFunctions`). An expression of a fixture's data reads the data's own
  values and its metadata (`$metadata.<path>`, no part of a generated file), in every family and for an instance
  alike. What a fixture's values take from one another (a `$ref` into its own document, an expression's arguments,
  the metadata and the data, an identity derived for it) settles in whatever order that takes, round after round
  until nothing more does (`internal/fixtures/settle.go`): keep it so, with no order of passes a fixture's author
  must know. Only a circular reference fails, and names its values. When fixtures are generated the metadata is worked out only as
  far as the data asks for it (`asking`): nothing else reads it there, and an instance settles it whole. A function is given
  each argument as text and as the value it is (`core.FixtureCall.Args`, `Values`; `ValuesFunction`): an object or a
  list whole, whose text is its JSON, which is what a recorded result is kept by. A spec's bare `undefined` leaves a field out
  (ADR 0014): it stays in the tree until the fixture's values resolve, then `takeUndefined` takes it
  out and the families fill none of what it names (`removals`).
- `packs/*`: the step packs (rest, mock, sql, mongo, kafka, logs, files, faults, otel; `web/*`, `aws/*` and
  `gcp/*`: a core pack and the packs that build on it; `azure/*`), each with its public context. `internal/packset/catalog.go` lists them.
  Packs that build on another (`aws-s3` on `aws-core`, `web-screenshots` on `web-core`) declare it in
  `Requires` and use its public context (`packs/web/core/public.go`); the core stays free of any
  pack's specifics: packs get what they need through extension points in `core`. A pack's
  manifest gives its steps, parameter types, hooks, settings and `axx mcp` tools (`Tools`, which
  look at the scenario an agent keeps open with `steps_try`; `internal/runner/session.go`), and its
  command hooks (`CommandHooks`). A project's axx.yaml has its own (`hooks.commands`: a command of
  the project's). Both run before or after one of axx's commands, never inside it, on every command
  but those of `commandsWithoutPacks` (`internal/cli/commandhooks.go`). Keep it so: before and
  after, nothing more; another kind of hook gets its own group beside `hooks.commands`.
- `packs/mock/journal.go`: a mock's log (WireMock's journal) is read a part at a time, as the run goes: a reading asks for
  the newest requests, down to the newest one read before (`limit`), and each scenario's end reads what its mocks received.
  It goes by a request's place in the log, never by its date: WireMock lists requests in the order it answered them and dates
  them by when they arrived. An answer is read as it comes, up to `packs.mock.maxRequestLog`, and one over it is AXX-E0311,
  never one cut short. Keep it so: no step reads a whole log again. The integration test holds it to WireMock itself.
- `packs/sql/internal/h2`: axx's own client of H2's server, for database/sql, as H2 has no Go driver: H2's protocol from its source
  (`org.h2.value.Transfer`, `SessionRemote`, `TcpServerThread`), versions 17 to 21 (H2 1.4.197 to 2.5). The integration tests hold it
  to real servers of three releases (`h2Releases`): a new H2 release joins them, and a new version of the protocol means reading
  what H2's `Transfer` changed for it.
- `packs/sql/internal/db2`: axx's own client of Db2, for database/sql, as Db2's Go driver needs cgo: DRDA, the protocol Db2's
  servers speak, from the standard The Open Group publishes, for Db2 for Linux, UNIX and Windows with a user and a password
  (as they are, over TLS, or encrypted as the standard's mechanisms 7 and 9 do, with AES, for a server that asks for it:
  DRDA, Version 5, Volume 3, DHENC has the numbers, and Db2 refuses a request that names the key's length). It names itself to the server as its own product (`productID`), never as one of IBM's: Db2 answers
  IBM's products in layouts of their own, and any other in the standard's. Its tests replay sessions recorded from a real Db2
  (`testdata/*.drda.gz`; `AXX_DB2_RECORD` records them again), and the integration tests run the pack against IBM's Db2 Community
  Edition image (`db2Image`), whose license its `LICENSE=accept` accepts: read it before using the image for anything else.
- `packs/web/core` (`web-core`): drives Playwright through playwright-go, with the browsers on the machine that runs
  axx. It pins the Playwright version and its hash in `packs/web/internal/driver`, and runs it
  with the Node.js `internal/npm` pins; upgrading playwright-go means updating them
  (`TestPinnedPlaywrightVersion` fails until they agree). The driver it prepares is patched
  (`packs/web/internal/driver/patch.go`, `patches/*.js`) so that Playwright's Inspector, recorder
  and trace viewer speak the pack's steps: each patch has an anchor in the pinned playwright-core,
  so upgrading Playwright means checking every anchor; bump `patchRevision` whenever a patch changes.
  A scenario's video (`videos`) is the tab it acts on, from Playwright's screencast of each tab,
  with its steps beside it, made in the run as the desktop and mobile packs make theirs
  (`packs/web/core/video.go`, `packs/internal/recording`): Playwright's own video recording is
  not used, and the axx host's rules refuse it.
  A screencast has a pixel for each of the page's own at any scale, so for a demo a tab is also photographed finer
  (`packs/web/core/sharp.go`; `recording.Refinable`, which the demo's camera asks for after each step), and what moves
  after that is drawn over the picture from the frames. Chromium's engines only. Keep it so: between steps and never
  while one acts, and the page must not know (no event, no other size or pixel ratio), which its tests check; a browser
  started at a finer scale, or a page kept finer, changes what the steps see and do. A page with a frame that another
  process draws (another site's, a sandboxed one) is never photographed: of some 770 clicks in such a frame that came
  after a photograph, on a phone's page and a busy Linux machine, 3 were lost.
  For a run in a sandbox that keeps a browser from starting, the pack's side in the axx host
  (`hosted.go`, ADR 0018) starts the browser with the host's own options, and the run drives it:
  its network goes through the run (`packs/web/internal/relay`), and Playwright's server gets only
  the commands in `packs/web/internal/guard/rules.json`, with every parameter named. The rules are
  recorded from the web packs' integration tests run through a host (`AXX_TEST_HOSTED=1
  AXX_WEB_GUARD_RECORD=<file>`, a line per command): after upgrading Playwright, or when a step
  sends a new command, look at each command the rules lack before adding it, and never add one
  that names a path, a program or a network of the run's choosing (`guard_test.go` lists them).
  The host starts no WebKit on a Mac (`notHosted`): macOS sends its requests to loopback past any proxy.
- `internal/npm`: a pinned Node.js (`EnsureNode`, `WriteNode`) and the npm packages a
  package-lock.json pins (`Install`: integrity-checked, each platform's builds on that platform
  only, no lifecycle scripts), for the packs that run Node.js tools (web-core, web-lighthouse).
  `internal/imagediff`: Playwright's (pixelmatch's) pixel comparison of screenshots.
- `internal/launcher` (ADR 0016): axx's launcher on macOS, the one app macOS asks for the
  permissions to drive Mac apps (`internal/tools/axx-launcher`, built into `axx.app` and signed
  with NimbusXR's Developer ID by `scripts/macos-launcher-app.sh`). desktop-macos runs `axx run`,
  `axx mcp` and `axx doctor` again under it (`core.Relauncher`), and a pack's command that runs
  scenarios, which says so (`core.Command.Scenarios`: `axx demo`), from `AXX_MACOS_LAUNCHER` or axx's
  cache, where it downloads the launcher of its release, and under it starts apps as its
  children, so macOS asks it for the permissions those apps ask for: its entitlements
  (`entitlements.plist`) and Info.plist's messages must cover each, or macOS refuses without
  asking (its test builds the app and checks). Only packs import it, so the core binary stays
  without purego. A release signs and
  notarizes the launcher and the macOS binaries (`release.yml`: `macos-launcher`, GoReleaser's
  `notarize`, `notarized`); the `macOS signing` workflow, run by hand from main, checks that.
- `packs/models/core` (`models-core`): stubs of embedded models, `axx models contract|build`
  (a pack's commands: `core.Command`). A stub is a model of the real one's format and contract
  whose graph matches an input to its mappings' nearest key (`match`, the reference every
  format writer is held to) and gives that mapping's answer (`task`). Formats, tasks and input
  kinds are registries (`format.Register`, `task.Register`, `stub.RegisterInput`) that a pack
  adds to as models-core does: keep them so, and models-core's own entries no different from a
  pack's. The formats (`format/*`: ONNX and Core ML with `protowire`, TFLite with flatbuffers,
  no generated code; OpenVINO's IR, TensorFlow's SavedModel (`format/tensorflow`) and TensorFlow.js's
  graph model (`format/tfjs`, the SavedModel's graph in JSON), TorchScript's module's code
  (`format/torchscript`, and PyTorch Mobile's `.ptl`: that module and its forward's bytecode,
  compiled from its code) and MNN's Net (`format/mnn`) the ONNX stub's graph translated, ExecuTorch's program it lowered to
  portable kernels, all read with `onnx.ReadGraph`; ncnn's layers, `format/ncnn`, and Keras's,
  `format/keras`, its weights HDF5 of `internal/hdf5`, of their own) are held to one set of cases (`modelstest`, public, for packs' formats
  too) in their runtimes by the integration tests: ONNX Runtime (`internal/ort`,
  onnxruntime-node), LiteRT.js (`internal/litert`), llama.cpp (`internal/llamacpp`,
  node-llama-cpp), transformers.js (`internal/transformersjs`) and TensorFlow.js
  (`internal/tfjsrun`), by the Node.js axx pins;
  LiteRT's interpreter (`internal/litertpy`, which has int8 tensors, as apps' has), MediaPipe's
  tasks (`internal/mediapipe`), LiteRT-LM (`internal/litertlmrun`), ONNX Runtime GenAI
  (`internal/genai`), OpenVINO (`internal/openvinorun`), ExecuTorch (`internal/executorchrun`,
  with PyTorch's CPU build), TensorFlow, Keras 3 and tf_keras (`internal/tfrun`), PyTorch's TorchScript loader
  and lite interpreter (`internal/torchrun`), transformers and sentence-transformers (`internal/transformersrun`),
  MNN (`internal/mnnrun`), ncnn (`internal/ncnnrun`), faster-whisper (`internal/ct2run`),
  whisper.cpp (`internal/whispercpprun`, pywhispercpp) and openai-whisper
  (`internal/openaiwhisperrun`), whose Python packages are
  pinned by hashes in virtual environments uv makes (`internal/uvenv`, uv in `.mise.toml`);
  parakeet.cpp's CLI (`format/parakeet`: a Parakeet GGUF of one FastConformer layer, a CTC
  head and a frontend of its own; `internal/parakeetrun`, its release in a container);
  Tesseract's CLI (`format/tesseract`: a float LSTM traineddata, its unicharset and raw-line
  config written in Go); Piper's `PiperVoice` (`format/piper`, `internal/piperrun` in a
  hash-pinned Linux container); and, on a Mac, Core ML (`internal/coremlrun`, CI's coreml job) and Foundation Models (`internal/fmrun`, macOS 27 and
  Xcode 27: a stub of `format/foundationmodels` is a Swift type of its `LanguageModel` protocol, which an app's test
  build gives its sessions; its contract, of no tensors, is an API's, `format.Format.API`). Language models' stubs share
  their tokenizers and plans (`internal/lm`) and the cases they are held to
  (`modelstest/language.go`): GGUF's is a transformer of llama's architecture whose weights are
  its mappings (`format/gguf/llama.go`), every value exact in half precision (GPUs multiply
  halves), which `format/safetensors` writes as a LlamaForCausalLM (held to transformers,
  `internal/transformersrun`); LiteRT-LM's a TFLite model of prefill and decode signatures
  (`format/tflite/generator.go`) in a .litertlm (`format/litertlm`); MNN-LLM's the GGUF stub's
  transformer as MNN's ops around its Attention op (`format/mnn/llm.go`), held to MNN's LLM engine
  (`internal/mnnrun`), its tokenizers read from MNN's own files (`internal/lm/mnn.go`, `mtok.go`);
  MLC's (WebLLM's) the GGUF stub's transformer laid out in the real model's architecture
  (`gguf.CompileFor`: its sizes, its heads' groups, its rotary angles; a stub's matrices sparse,
  `format/gguf/matrix.go`) and written in its records and quantization (`format/mlc`), for the
  real model's library, held to WebLLM on a GPU (`internal/webllmrun`, Chromium's WebGPU; CI's
  webllm job). Its heads are of the angles the library turns them by, which is not always what the
  model's config says: WebLLM runs several models in one library (`sharedLibraries` in
  `format/mlc/mlc.go`), and Gemma 3's library has local layers of a window and a base of their
  own (`gguf.Target.Local`). Upgrading WebLLM means checking every model of its list against its
  library again (`AXX_WEBLLM_LIST=1`, `TestWebLLMsModelsLibraries`); ONNX's a decoder of the
  real one's cache (`format/onnx/decoder.go`); ExecuTorch's a forward of portable kernels whose
  planned memory keeps the conversation (`format/executorch/llm.go`, held to ExecuTorch's text
  LLM runner), and a speech recognizer's an encode that computes Whisper's log-mel features
  in its kernels (`format/executorch/speech.go`) and that forward as its decode; and a speech recognizer's (Whisper's) an encoder
  that matches a sound's log-mel features (`match/logmel.go`, held to transformers.js's) and a
  decoder that writes the mapping's transcript (`format/onnx/speech.go`, held to
  `modelstest/speech.go`'s cases); Whisper's own weights are compiled (`internal/whisper`) into
  Whisper's architecture of the real model's sizes, every value of half precision and every
  choice of a margin over its rounding (whisper.cpp's weights are halves, and its flash
  attention pads its keys with zeros: every head scores real positions over them), which
  `format/safetensors` writes as a WhisperForConditionalGeneration, `format/ctranslate2` as
  faster-whisper's `model.bin`, `format/whispercpp` as a ggml model file (its vocabulary
  tiktoken's ranks, `lm.Ranked`) and `format/openaiwhisper` as OpenAI's checkpoint (torch.save's
  pickle, `internal/pickle`, which TorchScript's archives share), held to transformers (float32,
  float16, bfloat16), faster-whisper (float32 and int8), whisper.cpp (its CPU and Metal) and openai-whisper. `internal/lm` tokenizes as llama.cpp does
  (`vocab.go`, its pre-tokenizers taken from llama.cpp's source, `pretokenizers.go`, which
  names the commit; SentencePiece's unigram models, `ugm.go`) and as Hugging Face's tokenizers do (`hf.go`, `tokenizer.json`), held to
  llama.cpp's and transformers.js's tokens of real models' tokenizers (pinned). A stub's
  build is the same bit for bit on every machine: no fused multiply-adds in what builds it
  (`scripts/no-fma.sh`, in CI), `internal/detmath`'s functions instead of `math`'s (Sin, Cos,
  Exp, Log, Pow: compiled with fused multiply-adds on arm64), and no sum in a map's own order
  (`slices.Sorted(maps.Keys(m))`): keep it so, so the examples' apps keep theirs, built by `go generate`
  (`internal/tools/examplestubs`).
- `packs/models/{ios,macos,android,web}` (`models-ios`, `models-macos`, `models-android`, `models-web`): stubs of
  platform model APIs (Vision, Speech and Foundation Models, the system's and Apple's server
  model, in iOS Simulator apps and Mac apps; ML Kit, Gemini Nano and `SpeechRecognizer`; a browser's Prompt API, `Summarizer`,
  `Writer`, `Rewriter` and `SpeechRecognition`). A stub is a `.axxmodel` (`format/platform`) the scenario copies into the
  app's `axx-models` folder; the pack answers the app's calls from it in test runs, through a library
  the iOS Simulator loads into a Debug app, or macOS into a Mac app's test build as desktop-macos starts it
  (`desktopcore.OnLaunch`; `internal/apple`, its source built for each Apple platform), an agent ART attaches to a debuggable
  app (`android/runtime`), or a Playwright init script (`web/runtime.js`). Each pack's `apis.go`
  registers its APIs and their contracts (`platform.RegisterAPI`, which `axx models contract <api>`
  writes), and the reasons a device gives for a model it lacks (`API.Unavailable`: a stub's
  `format.details.availability`, an iPhone without Apple Intelligence). The microphone step
  (models-core) queues recordings with the reference's match (`Recording.Matches`), which
  adapters answer. Their integration tests probe the vendors' own APIs
  (`AXX_IOS_MODELS_SIMULATOR`, a Mac's own for models-macos, `AXX_MODELS_ANDROID_SERIAL`, the three
  Playwright engines).
- `packs/models/linux` (`models-linux`): the models Linux apps take from the system, in the desktops
  desktop-linux runs: Tesseract's language data (a `tesseract` stub, through `TESSDATA_PREFIX`) and
  speech-dispatcher's voice (a Piper voice stub, through its user configuration in the app's home,
  speaking with Piper into `axx-models/.speaker`), which models-core's speaker step hears.
- `packs/models/windows` (`models-windows`): the models Windows apps take from Windows, in the
  desktops desktop-windows runs: SAPI's voice (a Piper voice stub that axx's voice engine, `engine`,
  a .NET COM server built into axx's cache, speaks, added to SAPI's voices and made the user's
  default for the scenario), and the Windows AI APIs (`ai`, a C++/WinRT library axx builds with
  MSVC against a self-contained Windows App SDK app's own .winmd files, in place of its
  Microsoft.Windows.AI.*.dll for the scenario, answering as Windows does: only an app with package
  identity and the systemAIModels capability).
- `packs/mobile/core` (`mobile-core`), `packs/mobile/android` (`mobile-android`) and
  `packs/mobile/ios` (`mobile-ios`): native apps through the drivers on the devices, the
  UiAutomator2 server and WebDriverAgent, which axx installs, starts and talks to itself
  (`packs/mobile/internal/appium`, a W3C WebDriver client; ADR 0013), with a device leased per
  scenario and the app reset before it. A device a farm's Appium server runs (`appium`) goes
  through that server. Their unit tests run the steps
  against a fake Appium server (`appiumtest`) serving real page sources (each pack's
  `testdata`); their integration tests run the parcels example's couriers' apps
  (`examples/parcels/courier/{android,ios}`) against a stand-in of its API (`courierapi`): on an
  emulator in CI's mobile job, and on simulators in its ios job (macOS). mobile-ios installs
  Appium's prebuilt WebDriverAgent (pinned, with its SHA-256 sums, in `install.go`) instead of
  building it with Xcode; mobile-android, Appium's UiAutomator2 server APKs (pinned in `uia2.go`).
  The drivers stay Appium's, as they are: what iOS answers wrongly about an app on a simulator is
  corrected in the app, by the library mobile-ios loads into its simulators' processes
  (`packs/mobile/ios/library`), for every device alike and never by a rule for one device in a
  step. `visible.m` is one: UIKit's accessibility answers Apple's test framework that a view of no
  size in a bar that floats over a page is what is at every point of the screen, so nothing of the
  page is visible, as on an iPhone that folds, shut (iOS 27.2); `backbutton.m` another: that
  iPhone's back button floats outside its navigation bar, which stands in for the back button
  it holds with an element labelled with the title of the page it goes back to, and UIKit's
  accessibility gives the floating one no label. A correction changes only the answer that is
  wrong, has a test that fails without it, and comes out when iOS has it right. The library
  also keeps the on-screen keyboard up while a step types (`keyboard.m`): XCTest types as a
  keyboard plugged in does, and the app's keyboard put the on-screen one away for it and brought
  it back a second later, sliding a sheet over it as a tap on the sheet came.
  A field is filled by one command of the driver's that replaces what it holds, where the driver
  has one (`appium.Element.Replace`): UiAutomator2's send of keys reads what a field holds and sets
  that and the text unless it is told to replace, so a field that was emptied first and then typed
  into held both texts whenever the server read it before the app had emptied it (a Compose field
  empties on its next recomposition). A run's session on a host's driver takes how from the host's
  (`sessionInfo.Replaces`). Keep it so: on Android nothing is emptied and then typed into.
  A step scrolls by asking the view, and swipes only where it cannot (ADR 0020): on Android
  through axx's scroll service (`packs/mobile/android/scroll`, an accessibility service of
  axx's own, switched on for the run beside the UiAutomator2 server, which is started so that
  it leaves it running; `scrolls.go`, `scroll.go`), with what the screen has out of view listed
  too; on iOS through XCTest's scroll to an element. A release builds and signs the service
  (`release.yml`'s `android-scroll` job, `internal/tools/androidscroll`) and publishes it in its
  checksums, where that release's axx downloads it; an axx that is no release builds it with
  the SDK's build-tools and a JDK. One build for both (`BuildScrollService`): keep it so.
  Keep the two words apart, in code and docs: a swipe is a finger on the glass, a scroll is not.
  A step folds a folding phone and opens it (`mobilecore.Folder`, `packs/mobile/core/fold.go`): an
  Android emulator's, by its hinge's sensor (`FoldTo` in `packs/mobile/android/device.go`), with
  the lock screen a shut phone shows dismissed, and each scenario's reset puts the phone back as
  the run found it. The iOS Simulator's folding iPhone too (`FoldTo` in `packs/mobile/ios/hinge.go`):
  Apple gives no command that moves its hinge (Device Hub sends a sensor's angle into the
  simulator), so the library moves it in SpringBoard with SpringBoard's own tool for its tests
  (`library/hinge.m`), which SpringBoard acts on as on the sensor's angle. How the phone is folded,
  iOS tells an app that asks (`UIHingeInteraction`, iOS 27.1): the library asks in SpringBoard and
  says it in a file, with the screen SpringBoard has on once it is done switching them, and the
  pack has WebDriverAgent film, screenshot and measure that screen (its `currentDisplayId`), as
  XCTest lists both screens as on and the outer one as its main screen whichever shows. While the
  step folds a phone, the video leaves its frames out (`foldingScreen` in
  `packs/mobile/core/recordings.go`): neither screen shows the app as the phone switches them.
  What an app's camera sees, and its AR, are played from a picture, a video or a glTF scene: on
  a simulator, by a library mobile-ios builds with Xcode (`packs/mobile/ios/ar`); on an emulator,
  by the emulator's own camera, which renders its AVD's environment as axx sets it
  (`packs/mobile/android/camera.go`, a video re-encoded with `packs/internal/video`), and, for
  ARCore, by an ART TI agent mobile-android attaches to a debuggable app (`ar/agent.cc`,
  `ar/Bridge.java`), built as models-android's is (`BuildAgent`), which it attaches after its own.
- `packs/coverage/*` (ADR 0017): the coverage of the services a run starts, per run, never per
  scenario. The core knows two interfaces (`core/coverage.go`): `CoverageLauncher`, which gives a
  measured service its variables before it starts (the axx host calls it too, so an approval covers
  them), and `Concluder`, which reads the run's coverage once the services stop. `coverage-core`
  implements both, and the runtimes register with it (`coverage.Register`, `packs/coverage/core/runtime.go`):
  `jvm` (JaCoCo), `go` (`go build -cover`), `python` (coverage.py), `node` (V8's own coverage, through
  a preload, never the inspector) and `report` (a service's own lcov or Cobertura); a runtime that can
  be read while it runs (`Keeper`) is measured per run under `axx up --coverage`. The report is
  Istanbul's model (`packs/coverage/core/istanbul`), which web-coverage shares, with V8's conversion
  in `packs/internal/v8cov`. A service that wrote nothing is never 0%: the run says why. Minimums
  are checked only on whole runs (exit 6, ADR 0003); `axx coverage check` merges CI's shards. Each
  runtime's container test (`packs/coverage/internal/coveragetest`) runs a service as a user of its
  own and as the container's main process, as Compose would. The folder of the services `axx up
  --coverage` keeps (`.axx/coverage/raw/up`) is theirs until `axx down`: they write into it as they
  stop, and what measures them (an agent, a preload, its settings) is in it, so concluding a run
  leaves it (`core.CoverageRun.Kept`). Keep it so: a run removes its own raw folders and no other.
- `packs/controls/*` (ADR 0022, experimental): which of the controls a project is required to cover its scenarios
  prove. A scenario claims a control with a tag (`@asvs:6.2.1`); `controls-core` (`packs/controls/core`) turns a
  finished run into evidence (`core.RunFinisher`: `.axx/controls/run.json`, the scenarios that claim a control and how
  each ended), says how the required controls stand, and has the commands: `axx controls list|show|report|check`. A
  run never fails because of a control: `check` is the gate, and judges one run's evidence or several runs' together
  (`merge`), with the project's lists and exceptions or the ones it is given. It knows no framework: a list in a
  project is a file, and packs register frameworks (`controls-asvs`, `controls-nist`), report formats (`controls-oscal`:
  OSCAL assessment results, held to NIST's schemas in its testdata) and sources of evidence with it (`RegisterFramework`, `RegisterList`, `RegisterFormat`, `RegisterSource`): keep it so, and
  controls-core's own formats no different from a pack's. The frameworks' data is embedded, fetched by hand from its
  publishers at pinned commits and hashes (`internal/tools/controlsdata`): go generate downloads nothing. Evidence
  names controls by ID and has none of a framework's text, which has its own terms (ASVS: CC BY-SA 4.0,
  `THIRD_PARTY_NOTICES.md`). Its check of control tags is one of lint's (`Manifest.FeatureChecks`).
- `packs/demo` (`demo`, experimental): a demo of a scenario. A demo is a feature file named `*.demo.feature`, whose comments
  that start with `demo:` are its cues: subtitles, and directions in square brackets (`script.go`; the directions are a
  registry, `directions.go`, which a project adds to in `packs.demo.directions`). `axx demo` runs the scenario through
  `core.CommandCall.Run`, with the pack's hooks keeping what the run did as a take (`take.go`: each step's times and what it
  sent and saw, `core.Exchange`, which a pack says with `Scenario.Exchanged`; and the pictures of its screens, which the
  packs with a screen show to what watches them, `packs/internal/recording/screens.go`). The cut (`cut.go`) is the video's
  timeline, whose time is its own; the stage (`stage/`, a page: `axxStage.seek(t)` draws any moment, so draw from the state
  and never from a clock) is recorded frame by frame in browsers of web-core's (`film.go`, `webcore.OwnPage`): the video's
  stretches of ten seconds at once, each a browser's with an encoder of its own (`stretch`, as many as the machine's processors and
  memory take, `filmers`), and one clip each, so that where they start is the video's and never the machine's. A stage that
  films loads the take's pictures as its frames ask for them (`Staged.Sizes`, `pictureOf` in `stage/footage.js`), and seek
  waits for one it lacked: a screen is laid out by its picture's size, never by whether the picture has come, and what the
  camera draws only to measure asks for none (`measuring`). The diagram of
  what has no screen (`stage/diagram.js`) is a map drawn in characters, by an engine of its own: the project's diagrams
  (`packs.demo.diagrams`, Mermaid flowcharts and sequence diagrams) or, without any, what the scenario talked to. Mermaid's library only reads a
  diagram's text (`mermaid.go` pins it and its hash; downloaded from npm, never distributed with axx): nothing of its
  drawing is used, keep it so. The hand that works a phone is a model of a hand, which three.js draws
  (`stage/hand.js`; `hand.go` pins both and their hashes, downloaded once and never distributed with axx): a
  machine that cannot get them has a pointer instead, the small hand a browser shows over a link, which the phone's scene draws itself. What the run sent and saw plays on the map's lines, and what a cue tells (`[a --> b]`) is
  drawn apart from what was seen: keep that so too. `--present` is the same stage
  before an audience (`present.go`), which the presenter's page records (`presentrec.go`: the voice and the face from
  that page, where the show was and what was drawn on it from the show's pages, on one clock; its video is the show at
  the presenter's pace, drawn frame by frame, with the face, the pen and the pointer drawn over each frame in Go): the run waits at each beat for the presenter, back shows again and undoes nothing, and a
  step that failed is asked about (`core.StepFailed`) before the audience sees anything of it. There the presenter looks into
  the picture: a window has everything of what it shows (`axxStage.whole`), in parts that scroll where it stands, as high
  as a video has them (`axxStage.scrolls`), and a click pulls a surface forward, its scene drawn once more in a room as
  large as the picture (`stage.js`, `forward`; the camera knows nothing of it). Keep it so: a show's picture is the video's
  until someone scrolls it (a test holds every window to that), a video shows what its room has as ever, and where a part
  is scrolled to is the stage's to keep and put back for every picture (`settle`: the camera lays a surface out at more
  than one size, and a browser moves what is scrolled as its size changes), never a scene's. A show's page is in a window
  of any shape, which its presenter changes as they go: the camera measures every room again when it does, and what the
  stylesheet sizes by the picture's height for a video's 16 by 9 (the diagram) is bound by its width too, or, pulled
  forward, by its room (a test holds the diagram to its board in several windows). The rows of a Scenario Outline
  play one after another, each with its own beats (`show.arrive`, `show.beats`), as a video has them as chapters. A video's sound is made after its picture, from
  its subtitles with their times (the `.srt` beside it), by a command of the project's (`soundtrack.go`): the pack makes no
  sound and ships no voice, keep it so. The sound is one FLAC track, which `packs/internal/video` encodes itself
  (`sound.go`). A demo's guide (`companion.go`, `axx demo --guide`) is a document of the same take, in Markdown,
  HTML or PDF: a section for each subtitle, with the video's picture of its end and its steps with what they sent and saw.
  Its words are the subtitles and the text under the file's Feature and Scenario lines, and nothing else: keep it so. It
  looks as the stage does, and colors its code with the stage's languages, both read from a stage's page (`lookOf`):
  never a look or a coloring of its own. The pack's scenes are
  registered as a project's are (`axxStage.scene`): keep them no different. What is happening at a moment (which exchange
  plays, what of it shows, a held response) is worked out once, in the stage (`happening`, `state.now`), for every scene:
  a rule of the video goes there, never into one scene. A surface is a scene a cue shows (`[show ...]`): the pack's, a
  project's (`packs.demo.surfaces`) or a module's, which is how another pack adds scenes, styles and directions
  (`modules.go`, `demo.RegisterModule`). The steps of apps are one pack's on a phone and
  on a desktop (app-core): a step is on the screen that is recorded (`surfaceOf`), and what a step did with the camera off
  stays out of the picture (`state.recorded`). The cli pack says what each command ran and printed
  (`packs/cli/exchange.go`), which the terminal types out: the parcels example's `showcase` project is a demo of axx made
  that way, its scenario running `axx demo` in the acceptance project beside it (another project, as two runs of one
  take turns). The editor (`modules/editor`) shows a file a step read, which the steps that check a file's or an object's
  text say (`internal/cloudstep/exchange.go`). A project sets how fast its videos go (`packs.demo.pace`); a voice never
  does. A video that ends on a card ends on it. The terminal (`modules/terminal`) is a module registered as another pack's is,
  and the docs' example of one: keep it built on what the guide "Build a demo's scenes" lists and nothing else. Its
  browser tests run in CI's web job.
- `packs/demostudio` (`demo-studio`, experimental): the studio, a page where a demo is watched from its last run and its
  telling changed (`axx demo --studio`). It builds on the demo pack as any pack can: a tool it registers (`demo.RegisterTool`,
  `packs/demo/tool.go`: a flag of `axx demo`, given the demo opened) and the stage in a frame of its page
  (`demo.Opened.Stage`, `?embed` in `stage/play.js`): keep it so, with nothing of the demo pack's that another pack could
  not use. A change is a cue written anew in the feature file (`edit.go`), and written only when the file then has no
  mistake in its cues; several changes are one (`/edits`), which one undo takes back. Its page (`page/`) is laid out as a
  video editor is: the picture, the video's time under it as tracks of blocks (steps, narration, the picture with a
  row for each surface, the card's among them with its animations, and how the scene changes across all the rows,
  the camera, the recordings), a library of every motion with a picture of each at the left (camera, animations), and
  at the right the one thing that is picked and nothing else. The timeline's other view is the run (`Video | Run`):
  every step as the video would show it if its calls left none out (`demo.Opened.Uncut`), the calls where they act,
  to drag from step to step, and what of the run the video shows. What a motion does, its options and their
  defaults come from the demo pack (`demo.Names().Motions`), never written again in the page, and the side says where
  each option's value comes from (the cue, the project, the default), with a way back to the default. It reads and
  writes a cue as Go does (`parseMotion`, `motionText`): only the options the cue sets. Keep it so: a click on a block
  is that thing, with the few things there are to change of it; whatever can be added is added from the timeline (a
  right click or a long press, with what can be done there), and the library acts only on what is picked, saying what to click
  otherwise; a time is an edge that is dragged, a move's two ends standing just outside it; a move and a transition
  play when they are clicked; and after every change the line plays again, so that a change is seen and not guessed.
  Where a change is what the video did by itself, the studio says the video looks the same.
  An answer to a change
  carries the demo as it is after it (`replyAfter`). Keep it so: nothing there changes the video without showing it. The feature file is the one thing it writes that is the project's: what is recorded over a demo is
  kept in `.axx`, beside the takes. It never changes a step. Its browser test runs in CI's web job. A voice over a demo
  is a recording for each thing the video says (`voice.go`), a WAV file named after the words it says, with how long they
  take to say written into the cue (`[voice 4.2s]`, a direction of the demo pack's that any soundtrack can use). The
  studio gives a video that sound through `demo.RegisterVoice`, which a video takes before the project's soundtrack
  command: the demo pack still makes no sound of its own. The person's face and what they drew or pointed at
  are recorded with the voice, on its clock, and kept the same way (`over.go`); a module of the stage draws them over the
  picture (`stage/over.js`), given them as any module is given data of its own (`demo.Module.Data`, served from the demo's
  folder under `kept/`): any moment from the video's time, as every scene. A video has a look (`packs.demo.look`, `[look ...]`): in `set` (the default) and
  `layers` every surface stands on the stage all the time and a camera moves between them (`stage/camera.js`: where
  everything is at a moment is worked out from that moment), each in from the picture's edges, and behind them the
  wind of the landing page in characters (`stage/behind.js`: the site's own wind, by the numbers of
  `docs/src/lib/axe-scene.ts` and `axe-ascii.ts`, keep the two alike; drawn from the moment, fifteen times a second
  and no oftener, as every picture that differs is a frame of the video); `flat` has none. A surface that stands
  still is laid out at the size the camera shows it at (`zoom`), never scaled: a scaled surface is a picture of
  itself, and its letters go soft. Every window has one design (`.pane`, `.pane-bar`, `.pane-tab`, `.pane-path`,
  `.pane-note` in `stage.css`, which the guide gives a project's scenes too): a new window takes those classes and
  styles only what is its own, and the browser's window (`.window`) is held to the same look. The stage is dark or
  light (`packs.demo.theme.mode`, `:root[data-mode]`): both sets of colors are the site's, a color is a variable and
  never written into a rule, and what is right only on a dark ground (darkening what stands aside, a black shadow)
  has its light counterpart. A video is scenes (a stretch whose picture is of the
  same things, and a card), and two things move in it, apart (`motion.go`): the camera, one camera over the whole stage, whose
  moves (zoom, move, rotate, fov, focus) change where it stands and how it sees, each round or toward an anchor, and
  never turn a surface (`[camera ...]`); and animations, what a surface, several (`browser + diagram`), a card or the
  whole stage (`everything`) does, at any moment its cue puts it: forward, or reverse, the same motion the other way (a
  slide to the other side), taking a surface away where it shows and bringing it in where it does not, or into another
  surface; on everything with no way where the scene changes, how it changes (`[animate ...]`). A card is a surface,
  with every animation any has, and stays over what comes after it until its last one ends. It shows at any moment
  (`at`): as large as the picture, the video waits for it (the cut splits its step there); smaller (`0.4x`), it is a
  surface of the picture, `card`, beside the others (`Segment.Card`, `layCards`), and the video goes on. Nothing moves that no cue
  says, unless the file has `[auto]` (gentle ones: a glide where the scene changes, a card's blur, which the studio shows
  dashed, to adopt as cues) or the project `auto`: keep it so, so that the file and the studio show everything that moves. Keep
  the two apart, in the words, in the cut and in the studio. Every cue that moves something has one
  shape, `[<camera|animate> <motion> <what it is of> <way> <options> at <t> for <t>]`, its first word always one of
  the two and each word looked up in its own list; degrees are written `25deg`. Every option has a default, the
  motion's own or the project's (`packs.demo.defaults`), and the cut gives the stage every value worked out
  (`Defaults.move`). A value is where a motion leaves what it moved (`rotate 0deg` is home); what a move or an
  animation leaves stays until the next or the next scene, and adds no time; how a scene changes is time a step waits
  for; before an audience a move plays within its beat (`fitBeats`). Effects are combinations of these, never words
  of their own. The camera is a real one: the stage sees each surface through one matrix (`camera.js`, `view`), laid
  out sharp where it faces the camera square. The guide's tables of motions are made from the motions
  (`guide_test.go`). The cut decides what the cues leave out (`direct.go`). Motions, looks and the languages text is
  colored by (`stage/colour.js`) are registries, on the stage (`axxStage.cameraMove`, `.animation`, `.look`,
  `.language`) and in Go (`RegisterMotion`, `Module`, `packs.demo.own`): keep the pack's own entries no different from a pack's. What a step found is a window under the diagram, each a module
  that goes by an exchange's kind (`modules/table`: database; `queue`: topic and the like; `logs`: log; `trace`:
  trace; a scene's `standsWith`, `there`, `alone`), and `modules/api` has every other, a request as an API client
  shows it: one window for what a step sent and what came back, never two. A cue says where the window stands with the
  diagram (`[window top|bottom|left|right]`, a segment's `Window`): at its bottom otherwise. A pack
  says what its steps found with `Scenario.Exchanged`, as logs and otel do (`packs/logs/exchange.go`,
  `packs/otel/exchange.go`): a new kind of thing to show is a kind of exchange and a module, never a special case in
  the stage. A screen is shown as what it is: a page in a browser's window with its title and address, a phone, a
  tablet and a folding phone each a surface of its own (`phone`, `tablet`, `foldable`), as the device says what it is
  (`mobilecore.Kinded`: never from the shape of its screenshots), each step on the device it acted on
  (`recording.Acted`, a take step's `surface`), a solid one, upright or on its side as its screenshots are (a device
  on its side is the device upright, turned a quarter, `--side`, as large as upright), a folding phone as it is folded
  (shut, partly open or unfolded, which its pack says with each picture: `mobilecore.Folding`,
  `recording.About.Folds`, a shot's `folds`; one body whose left half swings about the hinge, with the outer screen
  on its back), and every change of those a motion played around the moment the run's screen showed it
  (`motionOf` in `stage/footage.js`): a device's pose is worked out from the moment, never from a clock, as all of
  the stage is. A desktop app is shown as its own windows (the platform packs say where they are,
  `desktopcore.Screen.Windows`).
  The packs with a screen give a demo the picture without the pointer and say where it is
  (`recording.About`), and the stage draws it: a pointer that glides, and on a phone a hand. A video is wide or
  upright (a phone's), by its `size` alone: the page's short side is always 720 CSS pixels, so the stage's sizes are
  in `vmin`, never `vh`; an upright page stacks what a wide one has side by side (`@media (orientation: portrait)`),
  and a map is laid out from top to bottom there where its letters come out larger (`layoutDown`, `laid` in
  `stage/diagram.js`, by the same rooms the stylesheet gives it: change the two together).
- `packs/internal/memcheck`: axx's C, C++ and Objective-C under a memory checker, for axx's own
  tests: with `AXX_MEMCHECK` naming a folder, the libraries the packs load into apps (the
  simulators' library, the AR library, the Apple model adapter) are built with AddressSanitizer
  and write a report there for each process it found a fault in. Nothing changes in how an app is
  started, and it is no setting of axx. The Android agents are built under it too
  (`BuildAgent`: HWAddressSanitizer on arm64, AddressSanitizer on an x86-64 emulator), and there
  the app must start under the checker, which a process has only from its start: the example's
  couriers' app has a build for it (`-Pmemcheck=true`, its `app/src/memcheck` scripts), and a
  fault ends the app with the checker's report in the device's log, which a failed test prints. A new library of such code is built through it too
  (`memcheck.Clang`, `memcheck.Source`, `memcheck.Key` in what its place in the cache is made
  from, and `memcheck.Record` around its builder, which lists it in the folder: a job that was
  to check memory and lists no library fails, as it checked nothing). A report has the fault and
  where axx's code was, not where the memory was allocated: a simulator's every process loads
  the iOS pack's library, and that record took gigabytes over them (`options`, which says how
  to see it for one run).
- `internal/filecontent`: reads files by their type (text, CSV, TSV, JSON, XML, HTML, PDF, Word,
  Excel) for the steps that check a file's text or table: files, storage objects, downloads.
- `schemas/v0`: the JSON Schemas of axx.yaml and the fixture spec files, at public paths: GitHub serves them from
  main, and axx.yaml files name those addresses (`schemas.Base`). The files axx lays over axx.yaml (a profile's
  axx.<name>.yaml, axx.local.yaml) have one of their own, `axx-overlay.schema.json`, which `go generate` makes from
  axx.yaml's (`config.GenerateOverlay`): the same keys, with nothing required in a mapping, as an overlay says only
  what differs and axx checks the result. The editors hold those files to it, never to axx.yaml's. The editor plugins take them from the axx the project runs on
  (`axx schema --out`, again when `axx --version` answers otherwise or axx.yaml's, which has the packs' settings, changed: IntelliJ's `AxxProjectSchemas`, VS Code's `schemas.ts`), so they
  match it whatever the plugin's release; until then, and when axx can't give them, they use copies they bundle: IntelliJ's from
  the copy `go generate` keeps in its folder, VS Code's copied at its build. Keep `axx schema --kind <k> --out`
  working in every release: an editor asks every axx a project may run on.
- `internal/progress`: what axx says while a step takes time. A step starts with one line on standard error
  (`App.step`, or `progress.On(log).Start` where code is handed a writer), which a person at a terminal sees live
  (how long, how far a download is) and everything else as plain lines, with `axx: still ...` each half minute
  (an agent, CI, a pipe, `--json`: `App.report` decides). What is quick most times says nothing unless it takes
  a second (`IfSlow`). Keep it so: whatever can take more than a second starts a step, nothing else rewrites a
  line, and no step wraps a child that writes to the terminal itself.
- `internal/selfupdate` (`axx upgrade`): axx's releases on GitHub, what changed between two, and replacing the running axx
  with a release's, checked against its checksums, as `scripts/install.sh` and `install.ps1` do.
- `internal/mirror`: where axx and its packs download other projects' files, from their sites or an organization's mirrors
  (`AXX_GITHUB_URL`, `AXX_NUGET_URL`), and credentials kept out of messages. Every download has a mirror setting
  (`guides/use-mirrors.md` lists them): a new download gets one, and is checked against a pinned hash.
- `internal/docsite` (`axx docs serve`): the docs site on this machine, for a network that cannot reach it: the archive each
  release publishes beside its binaries (`axx_<version>_docs.tar.gz`, in its checksums.txt; release.yml's `docs-archive`
  job builds it with `AXX_DOCS_CHANNEL=archive`), unpacked into axx's cache, served as the site's router answers
  (`docs/cloudfront/router.js`: keep the two alike). Nothing on a page may load from another host (`npm run check:offline`).
  The links axx prints go through `axxerr.Docs`, which `AXX_DOCS_URL` or axx.yaml's `docs.url` points at a copy: never
  write the site's address into a message.
- `internal/cli/pin.go`: the version a project names (`axx: 0.5.0`, read as a line by `config.ReadPin`; ADR 0015). Before anything parses the
  command line, the installed axx gets that release into its cache and hands over to it, and that release does the rest, its pack build included.
  `internal/cli/reminder.go`: the one line, at most weekly, that says a newer release is out. An old axx must always be able to hand over to a
  later one: keep the line's reading, the archives' names and the versions directory compatible.
- `internal/lifecycle/properties.go`: what services tell axx. Each service's command (and a hook before a
  command) gets `AXX_PROPERTIES`, a file of its own in `.axx/properties`, whose `name=value` lines become
  `${sys:name}` for the names the person did not set (`-D` and axx.yaml's `properties`, a profile's included, win:
  `config.Config.Resolver`; `axx run` says which told values it does not use, `lifecycle.Unused`); two that tell one name stop
  the run. What a service runs (`command`, `env`, `cleanup`, `debug.command`) and its readiness checks
  (`ready.http`, `ready.tcp`, `ready.exec`) are left unfilled as axx.yaml loads (`config.Config.Filled`): the first
  as it starts, with what the services it starts after told (a service told later stops the run, AXX-E0418), the
  checks each time they are tried. The axx host's services tell it in a folder of its own, never the project's,
  which the agent can write: it sends what they told with `started`. Its approval fills them in with the run's
  -D's and axx.yaml's properties (`host.Define`), so that a run changes what runs only with an approval.
- `internal/host` (`axx host`): starts a project's services, on the person's machine, for the runs of an agent
  whose sandbox keeps it from Docker. Runs find it in `.axx/host.json` and ask it for their services over a
  loopback port (`axx run`, `axx up`'s supervisor, the MCP session's `steps_try`); it starts only a definition
  the person approved (`Define`: axx.yaml's services, what their compose projects resolve to, the files their
  commands run), asking in its terminal or the editor that started it (`--ide`), never over the port. It
  stays on the axx the project runs on (`follow.go`, `internal/cli/hostfollow.go`): it restarts on the version
  axx.yaml names, or on an upgraded installed axx, once no run is connected, and asks first when what a start
  runs of the project's own changed since it started (`Starts`: its packs and the hooks of `axx host`) or the
  version is older. Keep it so: whatever a start of the host reads from the project and runs joins `Starts`.
  `axx up`'s supervisor ends when the host that started its services is gone (`Lease.Gone`): the host
  stopped them, and a supervisor that went on would have every command take them for up.
  A command tells that `axx up`'s supervisor runs by the lock it holds (`lifecycle.UpLock`, `filelock.Held`),
  never by signalling its process: a sandbox refuses the signal (macOS) or hides the process (Linux). Keep
  it so for anything one command must tell of another across a sandbox.
  Runs take turns with a project's services always: the host gives a run its turn, and where a run does
  not ask it (services `axx up` keeps, or no host) the run holds `.axx/run/turn.lock` (`takeTurn`).
  The project's turn goes in the order runs asked (`filelock.LockInOrder`: a ticket each, in
  `turn.lock.queue`, held while it waits). A run with the services `axx up` keeps still joins the host
  that serves the project (`Request.Kept`), which shows it and its report and gives it no turn of its
  own: the run says when it waits for the project's (`MsgWait`) and has it (`MsgTurn`), and the host
  names the kept run that has it. `axx run --fresh` has the supervisor start them
  again (`up.restart`, a file, as `axx down`'s `up.stop`), which through a host is the same host run
  (`MsgRestart`): the supervisor stays, and so does its run.
  A pack can have a side in the host (`core.HostServer`, ADR 0018): its side in a run opens a connection
  with `Suite.HostDial`, which the host hands to the pack once the run gave the host's token, and the two
  speak the pack's own protocol (web-core: a browser). What a pack's host side does for a run must give the
  run nothing its sandbox would not: nothing it sends is run, names a file of the machine, or reaches an
  address past the sandbox. `cloudtest` runs a pack's tests through an in-process host when
  `AXX_TEST_HOSTED` is set.
  A pack with a side in the host (`core.HostServer`, ADR 0018) does there what a sandbox keeps a run from:
  web-core its browsers, the mobile and desktop packs their devices and apps (ADR 0019). The run's side asks
  for what a step does, by name (`packs/internal/hostwire`), in a scenario of the host's own for each of the
  run's (`packs/internal/hostscenario`), in a suite confined to the project's repository (`Suite.Confine`).
  An app is the agent's code outside its sandbox: the pack's side asks the person first (`HostRun.Approve`),
  with everything of the registration. A pack that builds on a platform pack sets up its launch hook in the
  host's scenario too (a hook of phase `core.HostScenario`), and what its two sides must know of each other is
  a note of the scenario (`Scenario.Note`). A new platform pack gets a host side with its first version, and a
  new operation never names a program or a file outside the project. The platform packs' tests run again
  through a host in the tests' process (`AXX_TEST_HOSTED`, `cloudtest.AgainHosted`).
- `internal/packbuild`, `internal/gotool`: axx builds itself with the packs a project lists in
  `axx-packs.yaml` (but those of its `dev` list where CI is set, `packset.DevLeftOut`: a test's step never comes from one, lint's
  `dev-pack-steps`), using a Go toolchain it downloads itself, as the go command downloads one (`golang.org/toolchain`
  through GOPROXY, checked against Go's checksum database, which GOSUMDB=off does not skip), so an organization's Go proxy serves it.
  A build is found by a key made of what it is built from (`buildKey`: the release, the packs and their versions, what a
  custom pack's Go files hold), and of nothing of the machine: no time of a file, no place of a folder, nothing of the copy of axx
  that runs. Keep it so: a CI runner installs axx and checks the project out afresh for each run, and must find the build its
  cache kept (the docs' "Keep Axx's cache", whose step `axx init`'s workflow has).
- `internal/cachedir`: axx's cache on a machine (`axx cache`, `axx cache clean`). The binaries of axx in it (a
  build with a project's packs, a release a project names) are marked each time they are used (`cachedir.Use`,
  under the binary's lock), and the ones nothing used for 30 days are removed: by axx itself, at most once a day,
  before it hands over to one (`tidyCache`), judged as of its last look so that a cache a CI job restored loses
  nothing. Keep it so: axx removes by itself only what it makes again in seconds, and everything else in the cache
  only when a person asks. `axx clean` (`internal/cli/clean.go`) is the project's side: what runs left in `.axx`
  and the reporters' files, but for what says what is running (`keptByClean`), and never in a project in use.
- `internal/packref`: what axx knows of every pack it publishes, whether a project uses it or not
  (what it reaches, its settings, parameter types and steps): data `go generate` writes from the
  packs (`packs.json`), built into the core, so `axx pack list|show`, `axx steps` and the MCP
  server answer for packs not added yet, offline, and an undefined step names its pack.
  `internal/stepsearch`: one ranking and one list of steps for `axx steps` and the MCP server: a line
  each, a step's `.on` and `.leading` forms folded into it. `internal/cli/initpacks.go`: what in a
  repository points `axx init` to a pack; a new pack that files can point to gets its signals there.
- What agents read: `agentsBlock` (`internal/cli/initcmd.go`), the `AGENTS.md` section `axx init`
  writes, with the workflow and the rules, which `guides/set-up-agents.md` copies word for word;
  `Instructions` (`internal/mcp/server.go`) and the root command's help say the same workflow; the
  skills (`internal/skills/assets`) add only the specialized parts. Change them together.
- `packs/all` and `internal/tools/axxall`: axx with every pack, for generated docs, skills and
  tests.
- `internal/compat`: the value semantics steps follow (Jayway JSONPath, Java regex, Java number
  formatting; ADR 0007). The oracle tests depend on these; don't "simplify" them. `jvalue` gives and
  compares the values `core.ParseValue` reads; `internal/jsonassert` checks them at a document's
  JSONPaths, and `internal/tablevalue` builds the object a table's paths and values make, for the
  steps that send one they make from scratch.
- `extensions/axx-wiremock`, `ide/intellij`: JVM parts (the WireMock extension and the IntelliJ plugin).
- `ide/vscode`: the VS Code extension (TypeScript). Both editor clients run `axx lsp` (`internal/lsp`).
- `scripts/release-please`: release-please as `release.yml` runs it (`release.mjs`), with the plugin
  (`stamp.mjs`) that versions what ships beside axx, `extensions/axx-wiremock` and the two editor
  plugins: axx's major and minor, then a stamp of the day (`0.7.2026112101`; ADR 0004). Keep the
  three in its `components`, and a new component that ships beside axx too.
- `testdata/steps.json`: the frozen catalog of the step text of axx's packs. `testdata/oracles`:
  recorded behavior oracles. **Never edit either by hand**: they define correct behavior. A new
  step joins the catalog with `go test ./internal/engine -run TestStepCatalog -update`, which
  only adds entries.
- `testdata/cli-contract.json`: the frozen exit codes and `AXX-E` error codes, with the exit code
  each error ends its command with (ADR 0003). **Never edit it by hand.** A new code joins with
  `go test ./internal/axxerr -run TestCLIContract -update`; a code the owner decides to remove is
  retired with `-retire`, and is never given another meaning.
- `testdata/schemas`: the frozen copies of the schemas of axx.yaml and the fixture spec files.
  **Never edit them by hand.** A schema may grow and may not take back what a file could say
  (`internal/schemacompat`, ADR 0004): after `go generate`, `go test ./schemas -run
  TestSchemaContract -update` freezes what it gained, and refuses a change that breaks; one the
  owner decided on is frozen with `-break`.
- `testdata/openapi-agreement`: exchanges that both OpenAPI validators (the REST pack's and the
  WireMock extension's) must report with the same keys; both test suites read it.

## Rules

- Step expression text is public API. Never change existing step text by accident; add new steps instead. axx
  is in beta: when the owner decides to remove or change a step, take its old text out of the catalog with
  `go test ./internal/engine -run TestStepCatalog -prune`.
- A feature whose shape is not settled arrives as an experimental pack (`core.Manifest.Experimental`, ADR 0021, the
  docs' "Stability" page): adding the pack is the opt-in, axx says what it is where a project meets it (`axx pack add`,
  a run, the pack's commands, the lists of packs), and it may change in any release. Such a pack adds no exit code and
  no field of the `--json` envelope, and as things are no step: a step of axx's is frozen the day it lands. It becomes
  stable by dropping the mark.
- The deprecation policy (ADR 0004, the docs' "Deprecation policy" page): nothing is removed within a
  major version; what is replaced is deprecated first, keeps working and warns where it is used; the
  next major drops everything deprecated. A step: `StepDef.DeprecatedBy` says what to use
  (`axx lint` warns, AXX-E0839). A flag: cobra's `MarkDeprecated`. A setting: keep reading it,
  mark it `deprecated` in the schema, and warn when axx.yaml has it. Until `v1.0.0` the owner may
  still decide to remove something outright.
- A step's `{string}` that it sets something to or checks something against is a value: declare it
  (`StepDef.TextArgs`, `TypedArgs`; ADR 0014). A name or a pattern is not: list it in `packs/all/values_test.go`.
- A step never expands a value of its own: the engine expands every argument, table cell and doc
  string (`${sys:..}`, `${env:..}` as a secret, `${token:..}`) once, before Run (`internal/match/expand.go`,
  ADR 0023), and a reference is text. Expand only what a feature did not write: a file's contents, a
  setting, a step's raw text at plan time.
- A value a step finds is kept by `$>name` in a feature, where a step checks a value, and read by
  `${var:name}` in a later step (ADR 0024). That is the only way one is kept: never add a step, a
  setting or a function of `core` that sets one. A step does nothing to keep: the engine gives it
  the cell with a mark (`internal/keepslot`), and what reads by the rule and compares by it
  (`core.ParseValue`, `core.Value.Is`, `jvalue.Equal`, `internal/jsonassert`) gives what it found;
  the engine stores it once the step has passed (`internal/match`'s `Registry.Run`,
  `internal/kept`). So compare a value through those, and where a step compares in a way of its
  own (text against text, a pattern), have it say what it found with `core.KeepOf`. Whatever runs
  a step runs it with `Registry.Run`. Give a step its `Keyword`: a `$>name` in a Given or a When
  is refused before the step runs.
- Exit codes (`internal/exitcode`), error codes (`internal/axxerr`) and the `--json` envelope are
  frozen contracts (ADR 0003): a test holds the codes to `testdata/cli-contract.json`.
- Every user-facing error is an `*axxerr.Error` with a stable `AXX-Exxxx` code and a hint.
- Never hand-edit generated files: `go generate ./...` writes the `axx.yaml` schema
  (`schemas/v0/axx.schema.json`) and the IntelliJ plugin's copy of every schema
  (`ide/intellij/src/main/resources/schemas`: in its own folder, a schema's change is a change of the
  plugin, which release-please releases), the skills (`plugins/axx/skills`) and the packs' reference
  (`internal/packref/packs.json`), and the docs site's
  build writes the reference (`docs/scripts/gen.mjs`, from `axx docs export`).
- The docs site's root is the latest release's docs, built from its tag (or from `docs-<tag>`,
  the release with changes to `docs/` only, when there is one); main's are at `/next/`.
  Link pages site-absolute (`/guides/install/`): the build puts `/next/` in front of them.
- `cmd/axx` is the core only. Never import a pack from it: every pack, ours included, gets into
  axx through `axx-packs.yaml`, and pack dependencies stay out of the core binary.
- The examples are a Go module of their own (`examples/go.mod`; their apps' too), so that axx's
  module, which a project's axx downloads to build its packs, leaves them out. Keep it so: nothing
  under `examples/` belongs in axx's module.
- The examples' model files and tokenizers are in Git LFS (`examples/.gitattributes`, by type):
  a new kind of model file gets a line there. Nothing outside `examples/` goes in LFS: a file of
  axx's module would be an LFS pointer in the module a project's axx downloads. CI's jobs that
  read the model files pull them (`.github/actions/lfs`).
- Keep `CGO_ENABLED=0` builds working: pure-Go dependencies only.
- One commit gives the same release files, bit for bit: the binaries and their archives carry
  nothing of the machine or the clock (`-trimpath`, the commit's time and one owner on every file,
  `.goreleaser.yaml`). CI's `build-twice` job builds them twice and compares
  (`scripts/build-twice.sh`): keep it so.
- CI runs the jobs a pull request needs, from the files it changes (`scripts/ci-changes.sh`).
  A new kind of input to a job (a folder its tests read, say) goes there too.
- Every night CI runs every job on main (`ci.yml`'s schedule; `AXX_NIGHTLY`), with what a pull
  request's run leaves out for its time: `scripts/gotest.sh` has the tests say which statements
  they ran, of every package of axx, and the `coverage` job adds them up over all the jobs
  (`internal/tools/covermerge`: a statement counts when any job ran it, and the whole must be
  80%); and in the jobs that set `AXX_MEMCHECK` (the model adapters'), the packs build their C,
  C++ and Objective-C under a memory checker (`packs/internal/memcheck`), whose reports fail the
  job that has one. `.github/actions/nightly` is the last step of every job that runs tests: a
  new such job gets it too, and joins the `coverage` job's `needs`. On GitHub's macOS runners the
  iOS pack's tests take up to two and a half times as long checked, so they are not checked there.
- No CI job runs past 10 minutes, its setting up included, and each test step's timeout says so
  (`-timeout 10m`): a job whose tests grow past it runs in parts (a matrix, by its tests' times
  on CI's runners, which `gotestsum`'s slowest list gives; `axx run --shard i/n` for a feature),
  never with a longer timeout; and what every part makes the same way, for minutes (the couriers'
  Android app, the emulator's device), is a cache keyed by what makes it
  (`.github/actions/courier-android`).
- The `hygiene` check (`scripts/hygiene.sh`) must pass; it blocks references to unrelated
  organizations and internal infrastructure.

## Commands

```sh
mise run test          # go test -race ./...
mise run lint          # golangci-lint run
mise run generate      # go generate ./...: the axx.yaml schema and the skills
mise run hygiene       # denylist + gitleaks
mise run intellij      # a sandbox IntelliJ with the plugin, the Go plugin and axx from this tree
go build -o bin/axx ./cmd/axx                     # the core; prepares a project's packs on first use
go build -o bin/axx-all ./internal/tools/axxall   # every pack built in
```
