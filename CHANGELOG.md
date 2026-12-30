# Changelog

## [0.8.25](https://github.com/nimbusxr/axx/compare/v0.8.24...v0.8.25) (2026-12-30)


### Bug Fixes

* **kafka:** records serialized at the same time register their schema once, the others waiting for its ID ([#545](https://github.com/nimbusxr/axx/issues/545)) ([a5eef11](https://github.com/nimbusxr/axx/commit/a5eef11ef160aa53b2523819299e1ed083241738))


### Performance Improvements

* **fixtures:** an instance of a fixture is made in 40% less time ([#544](https://github.com/nimbusxr/axx/issues/544)) ([43cdf93](https://github.com/nimbusxr/axx/commit/43cdf938266d7654c50a008380447b7bafcb16a4))

## [0.8.24](https://github.com/nimbusxr/axx/compare/v0.8.23...v0.8.24) (2026-12-28)


### Bug Fixes

* **mobile-android:** an app's file is never read cut short as adb loses the emulator, and is read again once adb has it back ([#542](https://github.com/nimbusxr/axx/issues/542)) ([5725fac](https://github.com/nimbusxr/axx/commit/5725fac1f210444f96cfae645d2252777036f6a2))

## [0.8.23](https://github.com/nimbusxr/axx/compare/v0.8.22...v0.8.23) (2026-12-28)


### Bug Fixes

* **demo:** a web page is sharp in a 4K video where it stands still, and a demo ends on its last picture ([#539](https://github.com/nimbusxr/axx/issues/539)) ([1a47dbc](https://github.com/nimbusxr/axx/commit/1a47dbc87c61fa5e53da9d461d6f8f3ab99b7047))
* **deps:** update all non-major dependencies ([#540](https://github.com/nimbusxr/axx/issues/540)) ([7bed749](https://github.com/nimbusxr/axx/commit/7bed7490af9ed71cf2bf901672fc67dde78495be))

## [0.8.22](https://github.com/nimbusxr/axx/compare/v0.8.21...v0.8.22) (2026-12-24)


### Bug Fixes

* **deps:** every update on the dependency dashboard ([#534](https://github.com/nimbusxr/axx/issues/534)) ([e2738aa](https://github.com/nimbusxr/axx/commit/e2738aa9f018e6969a10683326c152c159381e77))
* **deps:** the security tab's alerts, and every update on the dependency dashboard, its majors too ([#530](https://github.com/nimbusxr/axx/issues/530)) ([f9992dc](https://github.com/nimbusxr/axx/commit/f9992dc2564aefb4907f3ffc8bfe0f9479e1ae54))
* **deps:** update all non-major dependencies ([#538](https://github.com/nimbusxr/axx/issues/538)) ([89d4aa9](https://github.com/nimbusxr/axx/commit/89d4aa94089318316612e5b694cb927189f0c455))
* **deps:** update module github.com/twmb/franz-go to v1.22.5 ([#536](https://github.com/nimbusxr/axx/issues/536)) ([f6847b2](https://github.com/nimbusxr/axx/commit/f6847b200a4110046d65986896703d8ea2c0324f))
* **mobile:** a step that scrolls up or down never drags a row that scrolls sideways, which took the drag for a tap ([#537](https://github.com/nimbusxr/axx/issues/537)) ([1390de2](https://github.com/nimbusxr/axx/commit/1390de25ee29345a18b64accd1496aab1b7aca74))

## [0.8.21](https://github.com/nimbusxr/axx/compare/v0.8.20...v0.8.21) (2026-12-15)


### Features

* **demo:** axx demo --guide writes a demo's guide, a document that goes with its video ([#528](https://github.com/nimbusxr/axx/issues/528)) ([2535a6a](https://github.com/nimbusxr/axx/commit/2535a6afc1a64d1a2b26e6b9ee8618fdf4f1ff6a))


### Bug Fixes

* **demo:** a 4K video's devices are drawn sharp and whole in every frame ([#526](https://github.com/nimbusxr/axx/issues/526)) ([198929c](https://github.com/nimbusxr/axx/commit/198929c6ea8b57e683babb3335c1cd4fa80a97ad))


### Performance Improvements

* **demo:** a browser that films loads the pictures its frames ask for, not every picture of the run ([#529](https://github.com/nimbusxr/axx/issues/529)) ([331859c](https://github.com/nimbusxr/axx/commit/331859c8e7fb2903259d795209a6b0872563b36a))

## [0.8.20](https://github.com/nimbusxr/axx/compare/v0.8.19...v0.8.20) (2026-12-15)


### Bug Fixes

* **demo:** in the flat look, the hand that works a phone is drawn on the phone, and not where the phone stood alone ([35e39f2](https://github.com/nimbusxr/axx/commit/35e39f223643c79a2adcce111e6ae0a766e988ef))


### Performance Improvements

* **demo:** a video is filmed in stretches by several browsers at once, as many as the machine's processors and memory take, and says how far it is ([35e39f2](https://github.com/nimbusxr/axx/commit/35e39f223643c79a2adcce111e6ae0a766e988ef))

## [0.8.19](https://github.com/nimbusxr/axx/compare/v0.8.18...v0.8.19) (2026-12-14)


### Features

* **mobile-ios:** the fold steps fold and open the iOS Simulator's folding iPhone ([#521](https://github.com/nimbusxr/axx/issues/521)) ([254c813](https://github.com/nimbusxr/axx/commit/254c8137d10106dc37c5abb698e9a141b71187b9))


### Bug Fixes

* **demo:** a folding phone looks like the iPhone Duo, one body, and stands still as the diagram comes beside it ([#522](https://github.com/nimbusxr/axx/issues/522)) ([d7ef945](https://github.com/nimbusxr/axx/commit/d7ef94517539a30d1875b70a568159f2dde3a094))
* **mobile-ios:** an open folding iPhone is filmed on its inner screen, and said to be open ([#520](https://github.com/nimbusxr/axx/issues/520)) ([7297b37](https://github.com/nimbusxr/axx/commit/7297b37aa6630de0861ba6cf5180113e555ef571))

## [0.8.18](https://github.com/nimbusxr/axx/compare/v0.8.17...v0.8.18) (2026-12-13)


### Features

* **demo:** a phone, a tablet and a folding phone are each a surface of their own, as the device says what it is, and turn and fold in the video as a hand does it ([#519](https://github.com/nimbusxr/axx/issues/519)) ([81b23a7](https://github.com/nimbusxr/axx/commit/81b23a792a30eeeb71719a68ba2ddb4e9d329664))


### Bug Fixes

* **mobile-core:** a fill finds its field again when the app drew it again between finding it and typing ([#518](https://github.com/nimbusxr/axx/issues/518)) ([960e5da](https://github.com/nimbusxr/axx/commit/960e5da55febeaf9405bad9c38ce50d403a95113))
* **mobile-core:** a touch in a video, and what a control looks like, are where an app shows on an iPad that boxes it ([#515](https://github.com/nimbusxr/axx/issues/515)) ([eaf5ea4](https://github.com/nimbusxr/axx/commit/eaf5ea4d1e559b4d1d6cceb8ba7dc2a68e5fab6a))
* **mobile-ios:** a step that scrolls for a control further down scrolls the page, not a row that scrolls sideways over it ([#514](https://github.com/nimbusxr/axx/issues/514)) ([1a6b000](https://github.com/nimbusxr/axx/commit/1a6b000c1611c2cdb531519406bfc3126ba268cd))
* **mobile-ios:** a tap right after a field was filled is taken: the on-screen keyboard stays up while a step types ([#516](https://github.com/nimbusxr/axx/issues/516)) ([b48d3fb](https://github.com/nimbusxr/axx/commit/b48d3fb9b4eea6887d831e5117592e564665ee35))

## [0.8.17](https://github.com/nimbusxr/axx/compare/v0.8.16...v0.8.17) (2026-12-12)


### Bug Fixes

* **depot-desk:** the Tauri desk's list of the parcels expected today is there for a step however early the page is read ([13de170](https://github.com/nimbusxr/axx/commit/13de170ed56c4c68a937520eb0166a55d70fce4c))
* **mobile-ios:** a folding iPhone's back button, which floats over the page, has the label an iPhone's back button has ([#513](https://github.com/nimbusxr/axx/issues/513)) ([cd6ea20](https://github.com/nimbusxr/axx/commit/cd6ea200cddc87a86782adbf504b0b0be8e06982))
* **mobile-ios:** a step finds a page's text, fields and buttons on a folding iPhone's outer screen, where iOS said none was visible ([13de170](https://github.com/nimbusxr/axx/commit/13de170ed56c4c68a937520eb0166a55d70fce4c))

## [0.8.16](https://github.com/nimbusxr/axx/compare/v0.8.15...v0.8.16) (2026-12-12)


### Features

* **demo:** a folding phone's app is shown in a folding phone, shut, partly open or unfolded as the run found it ([#502](https://github.com/nimbusxr/axx/issues/502)) ([a4224d3](https://github.com/nimbusxr/axx/commit/a4224d3d7ff91be51fa50fd5349eb2995e2c0a2b))
* **mobile-core:** a step folds a folding phone, or opens it ([#508](https://github.com/nimbusxr/axx/issues/508)) ([4f62837](https://github.com/nimbusxr/axx/commit/4f6283784f662bd42abbf956f729254545130436))


### Bug Fixes

* **deps:** the Scorecard alert's two vulnerabilities, and the dependency dashboard's waiting updates ([#505](https://github.com/nimbusxr/axx/issues/505)) ([0d59771](https://github.com/nimbusxr/axx/commit/0d5977143276dad73d4288b92318b5f2082ebe07))
* **mobile-android:** a scenario that names a location or moves the phone stops and says so on an emulator without a GPS ([#496](https://github.com/nimbusxr/axx/issues/496)) ([f181d11](https://github.com/nimbusxr/axx/commit/f181d115b5363d9e8648968053a348dd294d4fd9))
* **mobile-core:** a tablet's screen, and a device's on its side, has a place of its own shape in a scenario's video and in a demo ([#498](https://github.com/nimbusxr/axx/issues/498)) ([d8ffea4](https://github.com/nimbusxr/axx/commit/d8ffea43cd317b90ebee89275cb8c3433d808660))
* **mobile-ios:** a swipe reads where the status bar is again when iOS drew the bar anew as it was read ([#500](https://github.com/nimbusxr/axx/issues/500)) ([c4a16a2](https://github.com/nimbusxr/axx/commit/c4a16a22bf14105197d2338d620c602e03bfa9ef))
* **mobile-ios:** an iPad simulator shows its apps full screen, so WebDriverAgent starts on it and taps land on its controls ([#495](https://github.com/nimbusxr/axx/issues/495)) ([faf164f](https://github.com/nimbusxr/axx/commit/faf164fbaa23ad78c4923fb393dfb66bfe08399a))
* **mobile-ios:** WebDriverAgent starts on the folding iPhone's simulator: axx brings the home screen forward as it launches it ([#501](https://github.com/nimbusxr/axx/issues/501)) ([f3c1b47](https://github.com/nimbusxr/axx/commit/f3c1b474e751b85d700c1fe0cbd086ab31251221))
* **models-core:** a Gemma 3 stub in WebLLM finds a mapping's text more than 512 tokens back in the prompt ([ccd4a86](https://github.com/nimbusxr/axx/commit/ccd4a86385f3f92031c1a47fbbe3854696955482))
* **models-core:** a language model's stub answers a mapping only where the prompt has its whole text, the words in order and next to each other ([ccd4a86](https://github.com/nimbusxr/axx/commit/ccd4a86385f3f92031c1a47fbbe3854696955482))
* **models-core:** an embedder's or reranker's stub matches a long text only where the input has it whole, in order ([#504](https://github.com/nimbusxr/axx/issues/504)) ([1708ec6](https://github.com/nimbusxr/axx/commit/1708ec6dcae0f70e6d731c58c41b7508f18de0d1))
* **web-core:** a browser the axx host started reaches this machine's own ports past the SOCKS proxy a sandbox gives the run ([#493](https://github.com/nimbusxr/axx/issues/493)) ([3631c5e](https://github.com/nimbusxr/axx/commit/3631c5eb99fe471deee60644b6dca5c59697b5f6))
* **web-core:** a page in a browser the axx host started no longer waits 30 seconds when the browser has left connections quiet ([#492](https://github.com/nimbusxr/axx/issues/492)) ([884e1e1](https://github.com/nimbusxr/axx/commit/884e1e1df24087189e22f43c58d2e71a57658aa4))

## [0.8.15](https://github.com/nimbusxr/axx/compare/v0.8.14...v0.8.15) (2026-12-12)


### Features

* **demo:** a tablet's app is shown in a tablet, upright or on its side as its screenshots are ([#490](https://github.com/nimbusxr/axx/issues/490)) ([aa98092](https://github.com/nimbusxr/axx/commit/aa980924f5a31dd04e1d7eb26e47968a5088ff17))

## [0.8.14](https://github.com/nimbusxr/axx/compare/v0.8.13...v0.8.14) (2026-12-11)


### Features

* **editors:** axx.yaml's completion follows the project's packs: the plugins ask axx again when they change, and at each check ([#489](https://github.com/nimbusxr/axx/issues/489)) ([590aeb1](https://github.com/nimbusxr/axx/commit/590aeb1807d99b05a7aaacc1106565ba66b17392))
* **packs:** axx-packs.yaml's dev list, packs for people's machines that CI leaves out ([#485](https://github.com/nimbusxr/axx/issues/485)) ([10543be](https://github.com/nimbusxr/axx/commit/10543befd7efeeaaeb6adb5b076f86a4d110fe46))
* **schema:** the schema editors read has each pack's settings under packs, a project's own packs' too ([#486](https://github.com/nimbusxr/axx/issues/486)) ([f6817eb](https://github.com/nimbusxr/axx/commit/f6817eb660e54da53d9545ede926782124882c56))

## [0.8.13](https://github.com/nimbusxr/axx/compare/v0.8.12...v0.8.13) (2026-12-10)


### Features

* **demo:** the presenter's face shows on the show as soon as it is chosen, recorded or not ([#481](https://github.com/nimbusxr/axx/issues/481)) ([7b94e67](https://github.com/nimbusxr/axx/commit/7b94e67f1c8e8bd86f930850b0f22791be380363))
* **host:** auto-mode approves by itself a change that cannot reach this machine past what was approved, and asks about the rest ([41fcb2b](https://github.com/nimbusxr/axx/commit/41fcb2b17cc47c383d2c3853e9bc5190e67ec688))
* **host:** axx host --dangerously-allow-all starts every changed definition, app and restart without asking ([41fcb2b](https://github.com/nimbusxr/axx/commit/41fcb2b17cc47c383d2c3853e9bc5190e67ec688))
* **host:** the host asks in the system's dialog beside its terminal, so the terminal need not be in view ([#482](https://github.com/nimbusxr/axx/issues/482)) ([185804d](https://github.com/nimbusxr/axx/commit/185804d36eeecdb397ca2ca733ea8cd14307a786))


### Bug Fixes

* **deps:** the Scorecard alert's six vulnerabilities, and the dependency dashboard's waiting updates ([#479](https://github.com/nimbusxr/axx/issues/479)) ([295e915](https://github.com/nimbusxr/axx/commit/295e915b3797c78ac433a46701f59fda221cb93e))

## [0.8.12](https://github.com/nimbusxr/axx/compare/v0.8.11...v0.8.12) (2026-12-07)


### Features

* **fixtures:** a fixture function is given its arguments as values too (core.FixtureCall.Values), an object or a list whole, and as text an object is its JSON ([352e94e](https://github.com/nimbusxr/axx/commit/352e94ea3fa1282bc23499d140577535f227a1cf))
* **fixtures:** a fixture's expressions read its metadata ($metadata), in every family, and what its values take from one another settles in any order: only a circular reference fails ([352e94e](https://github.com/nimbusxr/axx/commit/352e94ea3fa1282bc23499d140577535f227a1cf))

## [0.8.11](https://github.com/nimbusxr/axx/compare/v0.8.10...v0.8.11) (2026-12-07)


### Features

* **demo:** in a live show a window holds everything it shows and scrolls, and a click pulls a surface forward as large as the picture ([2ccb380](https://github.com/nimbusxr/axx/commit/2ccb3805360ce804dfcc83a20a2baa39becc3ebb))


### Bug Fixes

* **demo:** in a show the diagram stays on its board in a browser window of any shape, and after the window changed size ([2ccb380](https://github.com/nimbusxr/axx/commit/2ccb3805360ce804dfcc83a20a2baa39becc3ebb))
* the REST, JSON-RPC and GraphQL packs keep their connections to a service open, where a long run of scenarios side by side ran out of ports ([#473](https://github.com/nimbusxr/axx/issues/473)) ([df2b64f](https://github.com/nimbusxr/axx/commit/df2b64f3fc21fcd424176cee053b5eabf39bbf2f))

## [0.8.10](https://github.com/nimbusxr/axx/compare/v0.8.9...v0.8.10) (2026-12-07)


### Features

* **rest:** a request uploads a file in a multipart/form-data form, sent as the media type the scenario gives it ([#471](https://github.com/nimbusxr/axx/issues/471)) ([9db633b](https://github.com/nimbusxr/axx/commit/9db633b9c20fc5ec2a2dc87b29d94f5324826285))


### Bug Fixes

* **demo-studio:** the studio reads a file again that an editor changed in the same tick of the file's clock ([#472](https://github.com/nimbusxr/axx/issues/472)) ([88ae1bf](https://github.com/nimbusxr/axx/commit/88ae1bf7efa3b53cc6f7f40c1a1b3f03ff6bd621))
* **deps:** update all non-major dependencies ([#468](https://github.com/nimbusxr/axx/issues/468)) ([ae6de5a](https://github.com/nimbusxr/axx/commit/ae6de5a7007f296c38980389dfc915f3ff19c390))
* **mobile-android:** a field that holds a text is filled with another, and holds only that ([#469](https://github.com/nimbusxr/axx/issues/469)) ([0bc6ddc](https://github.com/nimbusxr/axx/commit/0bc6ddc0d4bb50f94c07707d6365defcf0dc4fa4))

## [0.8.9](https://github.com/nimbusxr/axx/compare/v0.8.8...v0.8.9) (2026-12-06)


### Features

* a scenario keeps a value a step finds with $&gt;name, and a later step reads it with ${var:name} ([#466](https://github.com/nimbusxr/axx/issues/466)) ([7bc4f40](https://github.com/nimbusxr/axx/commit/7bc4f40bb0468a04761fb9347686289473238fa9))

## [0.8.8](https://github.com/nimbusxr/axx/compare/v0.8.7...v0.8.8) (2026-12-06)


### Features

* **web-core:** a scenario about an error names the script error it expects, and only the others fail it ([#463](https://github.com/nimbusxr/axx/issues/463)) ([e69fd4e](https://github.com/nimbusxr/axx/commit/e69fd4e4e8e85d012608a144f27c0f67b5a05833))


### Bug Fixes

* **demo-studio:** a right-click on the mark of the steps left out opens its track's menu, and the video stays ([23b0c3e](https://github.com/nimbusxr/axx/commit/23b0c3e6359430b6ab2ceba5b3db7d364506fa53))
* **demo-studio:** what is picked while the studio removes something stays picked when the removal's answer comes late ([23b0c3e](https://github.com/nimbusxr/axx/commit/23b0c3e6359430b6ab2ceba5b3db7d364506fa53))

## [0.8.7](https://github.com/nimbusxr/axx/compare/v0.8.6...v0.8.7) (2026-12-05)


### Features

* **kafka:** a project's partitioner can refuse a record, and the publish says why ([#460](https://github.com/nimbusxr/axx/issues/460)) ([1c80aac](https://github.com/nimbusxr/axx/commit/1c80aac23ff5a203ed7a1e43cc4288966052c6c3))


### Bug Fixes

* **deps:** filelock 4.3.0 under the models-core runtimes and the parcel-support example, and minimatch 11.0.10 under release-please ([#461](https://github.com/nimbusxr/axx/issues/461)) ([a9f40c3](https://github.com/nimbusxr/axx/commit/a9f40c3c81d94cf3401de319913a72bdf91b9778))

## [0.8.6](https://github.com/nimbusxr/axx/compare/v0.8.5...v0.8.6) (2026-12-05)


### Bug Fixes

* axx up ends when the axx host that started its services is gone ([5ee7cdc](https://github.com/nimbusxr/axx/commit/5ee7cdca19dfd0082e7135837304f092b59d8f1c))
* **coverage:** a run with coverage leaves the coverage of the services axx up keeps, which axx down reports ([5ee7cdc](https://github.com/nimbusxr/axx/commit/5ee7cdca19dfd0082e7135837304f092b59d8f1c))
* **deps:** update all non-major dependencies from the dependency dashboard ([#458](https://github.com/nimbusxr/axx/issues/458)) ([de40965](https://github.com/nimbusxr/axx/commit/de40965d582e55a07e9c90045fe54c647e0cb92d))
* **mock:** a mock's request log is read a part at a time and never cut short, and an answer over packs.mock.maxRequestLog (64 MB) fails with AXX-E0311 ([5ee7cdc](https://github.com/nimbusxr/axx/commit/5ee7cdca19dfd0082e7135837304f092b59d8f1c))

## [0.8.5](https://github.com/nimbusxr/axx/compare/v0.8.4...v0.8.5) (2026-12-04)


### Features

* axx pack show and the MCP server's config_show list the commands packs add, a project's own packs' too ([#454](https://github.com/nimbusxr/axx/issues/454)) ([400a2ea](https://github.com/nimbusxr/axx/commit/400a2eab7ae31b8edc0b4e01010b5a5381f95e4f))
* **demo:** pace.page shows a long file or command output a page at a time, and holds each page that long ([#453](https://github.com/nimbusxr/axx/issues/453)) ([5e6cfee](https://github.com/nimbusxr/axx/commit/5e6cfee9a149b00ca8ea8723e893d498f56b4bc0))


### Bug Fixes

* **demo-studio:** an answer to the studio's status poll asked before a change and received after it no longer shows the old state ([4250255](https://github.com/nimbusxr/axx/commit/425025548e6d56f06af0b55574c23a08088f0bdf))
* **mobile-ios:** keys typed into the field before, after a tap on the next field the system cancelled, are taken back out of it ([4250255](https://github.com/nimbusxr/axx/commit/425025548e6d56f06af0b55574c23a08088f0bdf))

## [0.8.4](https://github.com/nimbusxr/axx/compare/v0.8.3...v0.8.4) (2026-12-03)


### Features

* **asyncapi:** Protobuf payloads, and the Kafka bindings: a record's topic, partition, key and schema ID ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **cli:** axx run --fresh has the axx up that keeps the services start them again before it runs; a run with them shows in the editor through the axx host ([07370dd](https://github.com/nimbusxr/axx/commit/07370dd6476b4483f871f30ce5e08b5a0e44c171))
* **cli:** runs have the project's services in the order they asked ([07370dd](https://github.com/nimbusxr/axx/commit/07370dd6476b4483f871f30ce5e08b5a0e44c171))
* **controls:** exceptions and evidence can be files of the project, named in axx.yaml beside what is written out there ([#450](https://github.com/nimbusxr/axx/issues/450)) ([d09bef2](https://github.com/nimbusxr/axx/commit/d09bef232399b32a1bbcb21c76e91a73d1d9d5ea))
* **demo-studio:** a studio for a demo, a page to watch it from its last run and change how it is told, each change written into its feature file ([45bf4da](https://github.com/nimbusxr/axx/commit/45bf4daea0181d84b821afa09a3060c9b83a9553))
* **demo:** a demo has a camera, animations and cards, every screen in a frame of its own, and recorded presentations ([45bf4da](https://github.com/nimbusxr/axx/commit/45bf4daea0181d84b821afa09a3060c9b83a9553))
* **intellij:** a run with the services axx up keeps says it uses them, and waits for the run that has its turn with them ([07370dd](https://github.com/nimbusxr/axx/commit/07370dd6476b4483f871f30ce5e08b5a0e44c171))
* **kafka:** a project's own partitioner, which its pack registers ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **kafka:** checks of a record's metadata, and a drafted event's partition and timestamp ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **kafka:** Confluent JSON Schema and Protobuf records, published with the schema step and read by the checks, with the Schema Registry's references ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **kafka:** keys with schemas of their own, and checks of a key's properties ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **kafka:** the contract check, a Deserializer, and JSON Schema and Protobuf serializers for a project's own steps ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **kafka:** tombstones ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **logs,otel:** the steps say what they found in a log and in the scenario's trace, for a demo to show ([45bf4da](https://github.com/nimbusxr/axx/commit/45bf4daea0181d84b821afa09a3060c9b83a9553))
* **vscode:** a Run Fresh profile runs with axx run --fresh, and a run with the services axx up keeps says it uses them ([07370dd](https://github.com/nimbusxr/axx/commit/07370dd6476b4483f871f30ce5e08b5a0e44c171))


### Bug Fixes

* **amqp:** a queue is bound to the routing key its check compares, quoted or a reference ([a35d3ce](https://github.com/nimbusxr/axx/commit/a35d3cea439895a1ecfc53b0b9359e4853c0936c))
* **deps:** the security alerts' fixes, and every dependency brought up to date, the examples' too ([#447](https://github.com/nimbusxr/axx/issues/447)) ([1b5ef33](https://github.com/nimbusxr/axx/commit/1b5ef33b67cfaed28253f036c6e4d5402c2c7833))
* **deps:** update all non-major dependencies ([#444](https://github.com/nimbusxr/axx/issues/444)) ([7a7de26](https://github.com/nimbusxr/axx/commit/7a7de2645294068461b7c5cf8dbfe0fa66cc28f8))
* every value a feature writes expands its references once, before the step runs, in every pack: arguments, table cells and doc strings, names, paths and patterns included; a reference stays text (ADR 0023) ([a35d3ce](https://github.com/nimbusxr/axx/commit/a35d3cea439895a1ecfc53b0b9359e4853c0936c))
* **mail:** a check reads the mailbox it names, not the first one registered ([a35d3ce](https://github.com/nimbusxr/axx/commit/a35d3cea439895a1ecfc53b0b9359e4853c0936c))
* **mobile-core:** an app named by a reference is the same app wherever a step names it ([a35d3ce](https://github.com/nimbusxr/axx/commit/a35d3cea439895a1ecfc53b0b9359e4853c0936c))
* runs of one process that ask for the project's turn at the same moment each get their own place in the queue ([59a3371](https://github.com/nimbusxr/axx/commit/59a3371460ffed1beffb054df86f67cf30170096))
* **video:** a scenario's video is as long as its frames' times, so its picture keeps time with its sound ([45bf4da](https://github.com/nimbusxr/axx/commit/45bf4daea0181d84b821afa09a3060c9b83a9553))
* **web-core:** browsers started at the same moment no longer race in Playwright's driver ([45bf4da](https://github.com/nimbusxr/axx/commit/45bf4daea0181d84b821afa09a3060c9b83a9553))
* what ${env:..} gives is masked in every step's failure and in a demo's take, and a default written in the feature is no secret ([a35d3ce](https://github.com/nimbusxr/axx/commit/a35d3cea439895a1ecfc53b0b9359e4853c0936c))

## [0.8.3](https://github.com/nimbusxr/axx/compare/v0.8.2...v0.8.3) (2026-11-26)


### Features

* axx cache lists what axx keeps on the machine, and axx removes the binaries of itself that nothing used for 30 days ([885992c](https://github.com/nimbusxr/axx/commit/885992cc548c55383588d739e016ebb8651a2bc7))
* axx clean removes what runs left in a project ([885992c](https://github.com/nimbusxr/axx/commit/885992cc548c55383588d739e016ebb8651a2bc7))
* **mobile-android:** axx warns of an emulator without a front camera, where an app's camera stays black for 6 seconds ([#443](https://github.com/nimbusxr/axx/issues/443)) ([adb440c](https://github.com/nimbusxr/axx/commit/adb440c456f49c625bcd14cde92352337f9e53a9))

## [0.8.2](https://github.com/nimbusxr/axx/compare/v0.8.1...v0.8.2) (2026-11-25)


### Features

* **core:** a pack says what a step sent and saw, a pack's command can run scenarios, and a hook can have a failed step run once more ([9942245](https://github.com/nimbusxr/axx/commit/9942245c944b96e7c04440129ef1a80c3b896024))
* **demo:** the demo pack (experimental): a scenario becomes a demo video with subtitles, or a live presentation ([9942245](https://github.com/nimbusxr/axx/commit/9942245c944b96e7c04440129ef1a80c3b896024))
* **lint:** a demo's feature file is exempt from the one-behavior rule ([9942245](https://github.com/nimbusxr/axx/commit/9942245c944b96e7c04440129ef1a80c3b896024))
* the rest, mock, sql, mongo, kafka, cli and files packs say what their steps sent and saw ([9942245](https://github.com/nimbusxr/axx/commit/9942245c944b96e7c04440129ef1a80c3b896024))


### Bug Fixes

* **deps:** update all non-major dependencies ([#437](https://github.com/nimbusxr/axx/issues/437)) ([7bf4ea7](https://github.com/nimbusxr/axx/commit/7bf4ea7b12183af7d4e95f0e5e2a1110aedf83b0))
* **mobile-ios:** a new simulator's keyboard does not show its tip about sliding to type ([9942245](https://github.com/nimbusxr/axx/commit/9942245c944b96e7c04440129ef1a80c3b896024))

## [0.8.1](https://github.com/nimbusxr/axx/compare/v0.8.0...v0.8.1) (2026-11-23)


### Features

* **init:** the workflow axx init writes keeps what axx prepares between runs ([dba7c86](https://github.com/nimbusxr/axx/commit/dba7c865ce67cd9a4a73c4b143d7fad470240747))


### Bug Fixes

* a fresh install of the same release, and a fresh checkout, find the pack build that was kept, so a CI cache of axx's builds works ([dba7c86](https://github.com/nimbusxr/axx/commit/dba7c865ce67cd9a4a73c4b143d7fad470240747))
* **mobile:** an iOS app's background task no longer waits most of its 30 seconds on a busy Mac ([#436](https://github.com/nimbusxr/axx/issues/436)) ([fc41e4d](https://github.com/nimbusxr/axx/commit/fc41e4d462912ac252b790f99a83b0437e57373f))
* **mobile:** the step that waits for a phone's route to end no longer fails by chance when it begins late ([#433](https://github.com/nimbusxr/axx/issues/433)) ([fce8bbc](https://github.com/nimbusxr/axx/commit/fce8bbcb4bf9d8739d03f5974594e09ecd2e538e))
* the modules axx has Go download can be removed, so axx's cache can be deleted ([dba7c86](https://github.com/nimbusxr/axx/commit/dba7c865ce67cd9a4a73c4b143d7fad470240747))

## [0.8.0](https://github.com/nimbusxr/axx/compare/v0.7.9...v0.8.0) (2026-11-23)


### ⚠ BREAKING CHANGES

* **rest:** the REST pack verifies TLS certificates by default. A project that sends requests over HTTPS to a service with a certificate of its own (self-signed, or from an authority the machine does not trust) sets packs.rest.tls.verify to false in axx.yaml. Requests over HTTP, and over HTTPS to a host whose certificate verifies, are as before.

### Features

* a pack can be experimental: it may still change, and axx says so where a project meets it ([#427](https://github.com/nimbusxr/axx/issues/427)) ([6a6b092](https://github.com/nimbusxr/axx/commit/6a6b09233cf6c9b6ee00b0d69015c223a61b8920))
* a pack is handed the finished run with each scenario's outcome, and can add checks of a project's features to lint ([76f4170](https://github.com/nimbusxr/axx/commit/76f417083ec5432e648fdc34f31b9feee13826d3))
* **controls:** controls-oscal (experimental) writes the controls report as OSCAL assessment results, valid against NIST's schemas ([101fe3b](https://github.com/nimbusxr/axx/commit/101fe3b513829d1e3c36982ba722aa949daf5e54))
* **controls:** the controls packs (experimental) show which of the controls a project is required to cover its scenarios prove, with a report and a check that fails when one is not covered ([76f4170](https://github.com/nimbusxr/axx/commit/76f417083ec5432e648fdc34f31b9feee13826d3))
* **install:** the install script takes PREFIX and DESTDIR ([#408](https://github.com/nimbusxr/axx/issues/408)) ([75eea6f](https://github.com/nimbusxr/axx/commit/75eea6f2f4aa8e13ba477ce38a39ccbe2dc7457a))
* **lint:** axx warns where a feature uses a deprecated step, and the deprecation policy is written ([#391](https://github.com/nimbusxr/axx/issues/391)) ([87e30c5](https://github.com/nimbusxr/axx/commit/87e30c5324fb26a73319b57bcf4d843af0841c4b))
* **rest:** HTTPS certificates are verified unless tls.verify is false ([77960cf](https://github.com/nimbusxr/axx/commit/77960cf53c499f16af6c6c2b798183784b1d8c60))


### Bug Fixes

* a profile's file is held to a schema of its own, which requires nothing that axx.yaml says already ([#426](https://github.com/nimbusxr/axx/issues/426)) ([55a6aec](https://github.com/nimbusxr/axx/commit/55a6aec920bbc6d2013e25b24e47dfa3b270c105))
* **controls:** the check says a required control is failing when its scenario failed, not that it is not covered ([101fe3b](https://github.com/nimbusxr/axx/commit/101fe3b513829d1e3c36982ba722aa949daf5e54))
* **deps:** update all non-major dependencies ([#429](https://github.com/nimbusxr/axx/issues/429)) ([8e77a26](https://github.com/nimbusxr/axx/commit/8e77a26900b4b5de9d7db019033075e7289d7c6a))
* **desktop-linux:** a control scrolled out of a scroll area that has no role of its own is brought back into view before it is clicked ([#422](https://github.com/nimbusxr/axx/issues/422)) ([468b11c](https://github.com/nimbusxr/axx/commit/468b11c0a0684b979f6fa995627e334653ac3ae5))
* **desktop:** a text cursor an app gives no place for is no difference between a window and its screenshot ([#393](https://github.com/nimbusxr/axx/issues/393)) ([5f353c8](https://github.com/nimbusxr/axx/commit/5f353c83f53bb74203a385073854a06d1313fe64))
* **mobile-ios:** WebDriverAgent is given a port that no other program listens on, and other ports when it is launched again ([#416](https://github.com/nimbusxr/axx/issues/416)) ([44e742e](https://github.com/nimbusxr/axx/commit/44e742efbd31978f9aa4ddcd5853f6c7a5536e64))
* **mobile:** a device's server whose connection closes before the request is sent is started again, as one that drops it after ([5230890](https://github.com/nimbusxr/axx/commit/5230890d2795f2dfb437a728c8f1b18bcc148b91))
* **mobile:** a field that did not take what was typed into it on iOS is typed into again ([#420](https://github.com/nimbusxr/axx/issues/420)) ([d005038](https://github.com/nimbusxr/axx/commit/d005038313cbd9e437c4bbd19618dbf56986c31e))
* **mobile:** a screen that changes while the scroll step is at work on it is looked at again ([#424](https://github.com/nimbusxr/axx/issues/424)) ([6e4bdcc](https://github.com/nimbusxr/axx/commit/6e4bdcc7afc8e8c16326d2a507746af00e229beb))
* **mobile:** a tap whose control only lit up for a moment is tapped again, as one that showed nothing ([#419](https://github.com/nimbusxr/axx/issues/419)) ([a9b0bba](https://github.com/nimbusxr/axx/commit/a9b0bba7a4face828435782e9d2579baa8da950a))
* **mobile:** on Windows a device's server that crashed is started again, as on a Mac and on Linux ([5230890](https://github.com/nimbusxr/axx/commit/5230890d2795f2dfb437a728c8f1b18bcc148b91))
* **mobile:** the scroll step looks again for a control of a screen still loading, as a tap does ([#421](https://github.com/nimbusxr/axx/issues/421)) ([2801272](https://github.com/nimbusxr/axx/commit/2801272bdc40921259471a7de23ade52dda46eef))

## [0.7.9](https://github.com/nimbusxr/axx/compare/v0.7.8...v0.7.9) (2026-11-21)


### Features

* the WireMock extension and the editor plugins take axx's major and minor in their versions ([#388](https://github.com/nimbusxr/axx/issues/388)) ([6a76d0a](https://github.com/nimbusxr/axx/commit/6a76d0a7da6da055c26897fde7f4b51194393eb3))


### Bug Fixes

* **web-core:** the Inspector and the recorder write a backslash in a name or a value as a step reads it ([#384](https://github.com/nimbusxr/axx/issues/384)) ([d49d81d](https://github.com/nimbusxr/axx/commit/d49d81d921ee011befd1aa471535823e59be5755))

## [0.7.8](https://github.com/nimbusxr/axx/compare/v0.7.7...v0.7.8) (2026-11-21)


### Features

* **ide:** the VS Code extension has releases of its own, for the Visual Studio Marketplace and Open VSX ([#382](https://github.com/nimbusxr/axx/issues/382)) ([165fc36](https://github.com/nimbusxr/axx/commit/165fc3680604629db686a326b777e8245ebcd38c))


### Bug Fixes

* **deps:** update all non-major dependencies ([#379](https://github.com/nimbusxr/axx/issues/379)) ([52fcffe](https://github.com/nimbusxr/axx/commit/52fcffe9fea3e8cd43f6ea6c889bf4ae63779a70))
* **examples:** the couriers' emulator's snapshot is saved once the device has finished its first boot, and its emulator on Linux is the build its script names ([9ff054a](https://github.com/nimbusxr/axx/commit/9ff054a1b9b3c03e58cc3f64e31f12aaaf9f6b83))
* **mobile-android:** a control off the screen that Android says is displayed is scrolled to, and not tapped at the screen's edge ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* **mobile-android:** a toast no longer fails the steps after it on a busy device: the UiAutomator2 server is started with Android's hidden APIs allowed it ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* **mobile-android:** the UiAutomator2 server's log says whether adb lost the device when the server ended, and what adb and the device's adb daemon logged of it ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* **mobile-ios:** a WebDriverAgent that does not answer is reported with whether its process still runs and what the simulator logged of it ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* **mobile-ios:** a WebDriverAgent that ends as it starts is launched again, and not waited for ([9ff054a](https://github.com/nimbusxr/axx/commit/9ff054a1b9b3c03e58cc3f64e31f12aaaf9f6b83))
* **mobile-ios:** the simulator's camera shows the frame of a video that is due, from a copy of the video whose every frame is a key frame ([#377](https://github.com/nimbusxr/axx/issues/377)) ([c835121](https://github.com/nimbusxr/axx/commit/c8351214ed59195150c334f96d10c79ecc4d2793))
* **mobile:** a control its driver has lost is found again, and is not tapped as if it were on the screen ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* **sql:** a step waits for an SQLite file that another connection has locked, and a locked file is not taken for a table with no column types ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* the download of OpenH264 is tried again when the network fails it ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))
* **web-core:** a paused scenario says what ended its pause ([372a981](https://github.com/nimbusxr/axx/commit/372a981f50b0ffe3dd2ebb289530a2ae44c8a395))

## [0.7.7](https://github.com/nimbusxr/axx/compare/v0.7.6...v0.7.7) (2026-11-20)


### Features

* fixture factories read Db2's schema, its migrations or what db2look writes ([27f08e5](https://github.com/nimbusxr/axx/commit/27f08e58044a96f5b92ed9b01cd7195decc804a2))
* **sql:** Db2 databases, through axx's own client of DRDA: seeds, selections, locks and triggers ([27f08e5](https://github.com/nimbusxr/axx/commit/27f08e58044a96f5b92ed9b01cd7195decc804a2))


### Bug Fixes

* a service whose command ends well is not warned of ([#369](https://github.com/nimbusxr/axx/issues/369)) ([8080abb](https://github.com/nimbusxr/axx/commit/8080abb7512cecf38c3795517e37de4373b1018d))

## [0.7.6](https://github.com/nimbusxr/axx/compare/v0.7.5...v0.7.6) (2026-11-19)


### Features

* **sql:** an empty password cell is the password of a user that has none ([4491e71](https://github.com/nimbusxr/axx/commit/4491e71ffca1a4a1065ee9c1f6811338c8066944))
* **sql:** H2 databases, through axx's own client of H2's server ([4491e71](https://github.com/nimbusxr/axx/commit/4491e71ffca1a4a1065ee9c1f6811338c8066944))


### Bug Fixes

* **sql:** a table with VECTOR columns is selected and locked on Oracle 23.26.4 ([#365](https://github.com/nimbusxr/axx/issues/365)) ([ec96373](https://github.com/nimbusxr/axx/commit/ec963734fb92ecf4783bc706362ae23602d43e01))

## [0.7.5](https://github.com/nimbusxr/axx/compare/v0.7.4...v0.7.5) (2026-11-17)


### Features

* axx says what it is doing while a step takes time ([#363](https://github.com/nimbusxr/axx/issues/363)) ([57d00cf](https://github.com/nimbusxr/axx/commit/57d00cf47367e9fb5e8542af5965bba7a8d71b31))
* **host:** the axx host restarts by itself on the version of axx the project runs on ([#361](https://github.com/nimbusxr/axx/issues/361)) ([3f3a12d](https://github.com/nimbusxr/axx/commit/3f3a12d416729631ee0327a95bf423d65be26247))

## [0.7.4](https://github.com/nimbusxr/axx/compare/v0.7.3...v0.7.4) (2026-11-16)


### Features

* **rest:** a request payload can have any media type ([8ac090e](https://github.com/nimbusxr/axx/commit/8ac090e6b9641db86ee0373e817a08a446fa0d46))
* **rest:** the payload property steps edit a payload of any JSON media type ([8ac090e](https://github.com/nimbusxr/axx/commit/8ac090e6b9641db86ee0373e817a08a446fa0d46))


### Bug Fixes

* **deps:** update Gherkin to v43 and Messages to v35 ([493c5ff](https://github.com/nimbusxr/axx/commit/493c5ff8401beda383ffaa7dc65567740c4e2bb8))

## [0.7.3](https://github.com/nimbusxr/axx/compare/v0.7.2...v0.7.3) (2026-11-16)


### Bug Fixes

* **mobile-android:** a web page is asked to show the control a selector found, not another alike out of view ([#356](https://github.com/nimbusxr/axx/issues/356)) ([b19898f](https://github.com/nimbusxr/axx/commit/b19898f61bf388cbb0a440b40b27d6f0a64a8db9))

## [0.7.2](https://github.com/nimbusxr/axx/compare/v0.7.1...v0.7.2) (2026-11-16)


### Bug Fixes

* **mobile-android:** a web page's field with a placeholder is found by its label while the scroll service runs ([02b979e](https://github.com/nimbusxr/axx/commit/02b979ed1b881bbc0c9bf22ab9bc8ee59a73b4c8))
* **mobile:** a step that does not find a field lists the fields the screen has by their hints ([02b979e](https://github.com/nimbusxr/axx/commit/02b979ed1b881bbc0c9bf22ab9bc8ee59a73b4c8))

## [0.7.1](https://github.com/nimbusxr/axx/compare/v0.7.0...v0.7.1) (2026-11-16)


### Features

* **host:** a sandboxed run's simulators, emulators and desktop apps are started by the axx host, each app once its person approved it ([8bc144e](https://github.com/nimbusxr/axx/commit/8bc144ef2ae1b50a62f2a699ceea20b08f68b964))
* **host:** axx doctor says what the axx host does for a project's packs ([8bc144e](https://github.com/nimbusxr/axx/commit/8bc144ef2ae1b50a62f2a699ceea20b08f68b964))
* **host:** the files a run names are read in the project's repository only ([8bc144e](https://github.com/nimbusxr/axx/commit/8bc144ef2ae1b50a62f2a699ceea20b08f68b964))
* **ide:** the editors ask about an app the axx host would start as the host's terminal does ([8bc144e](https://github.com/nimbusxr/axx/commit/8bc144ef2ae1b50a62f2a699ceea20b08f68b964))
* **mobile-android:** axx's scroll service has a view show a control or scroll a page, built and signed by each release ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile-ios:** a step asks XCTest to scroll to its control before it swipes ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile:** a step scrolls by asking the view, and swipes only where it cannot ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))


### Bug Fixes

* a run in a sandbox reuses the services axx up keeps instead of waiting behind it, and runs of a project always take turns ([#342](https://github.com/nimbusxr/axx/issues/342)) ([791a3dc](https://github.com/nimbusxr/axx/commit/791a3dc73dc584321891d8068120b72cab6ba0c6))
* **deps:** update all non-major dependencies ([#353](https://github.com/nimbusxr/axx/issues/353)) ([0b38b9f](https://github.com/nimbusxr/axx/commit/0b38b9f05aa831899eab778b9fa4c13ff1ee27e8))
* **desktop:** axx host runs under axx's launcher on a Mac ([8bc144e](https://github.com/nimbusxr/axx/commit/8bc144ef2ae1b50a62f2a699ceea20b08f68b964))
* **mobile-android:** a device is ready once it has unlocked its user ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile-android:** a page is asked of each scrolling view on the screen in turn ([1c730b3](https://github.com/nimbusxr/axx/commit/1c730b38d7367e6a76f35cba79dab2a5fe40f90d))
* **mobile-android:** a scroll closes the keyboard and starts below the status bar ([722ecdb](https://github.com/nimbusxr/axx/commit/722ecdb5508e345e6a96eee8e2152aaaa3d32334))
* **mobile-android:** a web page's number field is found by its label and typed into ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile-android:** Back is pressed only for a keyboard that shows, so a scroll no longer leaves the app's screen ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile-android:** the run's log says when the scroll service did not answer and the step swiped ([1c730b3](https://github.com/nimbusxr/axx/commit/1c730b38d7367e6a76f35cba79dab2a5fe40f90d))
* **mobile-ios:** a control under a number pad is reached, the keyboard closed with the bar over it ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile-ios:** a tap lands on a web page's control that WebDriverAgent cannot place ([722ecdb](https://github.com/nimbusxr/axx/commit/722ecdb5508e345e6a96eee8e2152aaaa3d32334))
* **mobile-ios:** a web view scrolls its page ([722ecdb](https://github.com/nimbusxr/axx/commit/722ecdb5508e345e6a96eee8e2152aaaa3d32334))
* **mobile:** a control the step's search brings onto the screen after the step's time is up is still used ([1c730b3](https://github.com/nimbusxr/axx/commit/1c730b38d7367e6a76f35cba79dab2a5fe40f90d))
* **mobile:** a row far down a list that makes its rows as it scrolls is reached on both phones ([900f364](https://github.com/nimbusxr/axx/commit/900f364d4c2767a8ad4ef2549f104ac784377397))
* **mobile:** a tap or a fill scrolls for a control further down the screen, on Android and iOS, and the scroll step takes a selector ([722ecdb](https://github.com/nimbusxr/axx/commit/722ecdb5508e345e6a96eee8e2152aaaa3d32334))
* **models-ios:** a stub reads a camera frame's pixels from its buffer, not through Core Image ([#352](https://github.com/nimbusxr/axx/issues/352)) ([2f9d2e8](https://github.com/nimbusxr/axx/commit/2f9d2e8c19a5f6d85a28db9a006dcd7262cba817))

## [0.7.0](https://github.com/nimbusxr/axx/compare/v0.6.13...v0.7.0) (2026-11-14)


### ⚠ BREAKING CHANGES

* **fixtures:** a fixture spec's bare undefined was the string "undefined". It now leaves the field out; write it in quotes for the string.

### Features

* **fixtures:** a fixture leaves a value out with undefined ([0f18d92](https://github.com/nimbusxr/axx/commit/0f18d923cd9095070890e2aeed3a27db69433797))
* **fixtures:** a spec's expressions hash and encode with axx's own functions, and a project's pack adds its own ([0f18d92](https://github.com/nimbusxr/axx/commit/0f18d923cd9095070890e2aeed3a27db69433797))
* **fixtures:** adoption leaves out, with undefined, a field a file lacks ([0f18d92](https://github.com/nimbusxr/axx/commit/0f18d923cd9095070890e2aeed3a27db69433797))


### Bug Fixes

* **fixtures:** a dataset row's value, or a whole row, can be a $ref ([0f18d92](https://github.com/nimbusxr/axx/commit/0f18d923cd9095070890e2aeed3a27db69433797))

## [0.6.13](https://github.com/nimbusxr/axx/compare/v0.6.12...v0.6.13) (2026-11-14)


### Features

* **web-core:** a web scenario's video is the tab it acts on with its steps beside it, an MP4 file, and the run keeps run.mp4, as for desktop and mobile apps ([#340](https://github.com/nimbusxr/axx/issues/340)) ([624d229](https://github.com/nimbusxr/axx/commit/624d229ea87bae0c1c53a582ca220f998da55a95))

## [0.6.12](https://github.com/nimbusxr/axx/compare/v0.6.11...v0.6.12) (2026-11-14)


### Bug Fixes

* **web-core:** a page at a name under localhost opens in a browser the axx host started for a sandboxed run ([#338](https://github.com/nimbusxr/axx/issues/338)) ([db82515](https://github.com/nimbusxr/axx/commit/db825150867a66c8126f133b6267195092ca4d0f))

## [0.6.11](https://github.com/nimbusxr/axx/compare/v0.6.10...v0.6.11) (2026-11-14)


### Bug Fixes

* **ide:** Run with Coverage no longer uses IntelliJ's internal API, which the JetBrains Marketplace refuses a plugin for ([#335](https://github.com/nimbusxr/axx/issues/335)) ([81bcb52](https://github.com/nimbusxr/axx/commit/81bcb52c919839251a3df78da4e22b03c5b361cc))

## [0.6.10](https://github.com/nimbusxr/axx/compare/v0.6.9...v0.6.10) (2026-11-14)


### Features

* **host:** a pack can have a side in the axx host, and axx host starts for a project without services ([a04ed93](https://github.com/nimbusxr/axx/commit/a04ed936467c946b8e06076466a98ca9aa047a38))
* **web-core:** with an axx host running, a sandboxed run's browser is one the host starts, with its network going through the run and no access to the machine's files ([a04ed93](https://github.com/nimbusxr/axx/commit/a04ed936467c946b8e06076466a98ca9aa047a38))

## [0.6.9](https://github.com/nimbusxr/axx/compare/v0.6.8...v0.6.9) (2026-11-14)


### Features

* hovering over a file's path in a feature file shows the file, its first lines or a picture's thumbnail, in every editor that runs axx lsp ([8bf72c2](https://github.com/nimbusxr/axx/commit/8bf72c260b44d8dcd4501ec3c199d703628538df))
* **ide:** IntelliJ shows the files a feature names under the lines that name them, read-only, with a toggle on each line, and on hover ([8bf72c2](https://github.com/nimbusxr/axx/commit/8bf72c260b44d8dcd4501ec3c199d703628538df))
* **mock:** within {duration} a mocked request was received, or received exactly or at least that many times, for requests a service sends in the background ([4d12093](https://github.com/nimbusxr/axx/commit/4d12093c41f069877bc4350d08d8a5cd70b19f39))
* **mongo:** within {duration} a collection has no documents where a table's conditions hold ([4d12093](https://github.com/nimbusxr/axx/commit/4d12093c41f069877bc4350d08d8a5cd70b19f39))
* **sql:** within {duration} a selection by JSONB containment, a trigger's count, and a table that has no rows where a table's conditions hold ([4d12093](https://github.com/nimbusxr/axx/commit/4d12093c41f069877bc4350d08d8a5cd70b19f39))
* the S3, Cloud Storage and Blob Storage packs check that an object or a blob is gone, Firestore that no document matches, and the files pack's check takes a name with * ([4d12093](https://github.com/nimbusxr/axx/commit/4d12093c41f069877bc4350d08d8a5cd70b19f39))


### Bug Fixes

* **web-core:** in an agent's sandbox that keeps the full Chromium from starting, Playwright's headless shell runs the scenarios ([1a82b47](https://github.com/nimbusxr/axx/commit/1a82b47bca44577b66434f1d1e77ba9fa579503e))
* **web-core:** the full Chromium makes its profile's lock in axx's temp folder on macOS, which a sandbox lets it write ([1a82b47](https://github.com/nimbusxr/axx/commit/1a82b47bca44577b66434f1d1e77ba9fa579503e))

## [0.6.8](https://github.com/nimbusxr/axx/compare/v0.6.7...v0.6.8) (2026-11-13)


### Features

* axx doctor says whether the machine has the Java and Python the coverage packs read with ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* axx downloads Go as the go command does, through GOPROXY and checked against Go's checksum database, so an organization's Go proxy serves it and go.dev need not be reachable ([58e01a9](https://github.com/nimbusxr/axx/commit/58e01a98afb58be6fa952e1081a4346d2bf49641))
* axx run --coverage measures how much of the services under test the scenarios run, and writes one lcov and Istanbul report of the whole run ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* axx up --coverage keeps services measured, JVM and Node.js run by run, Go and Python until axx down ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* AXX_GITHUB_URL and AXX_NUGET_URL name mirrors of github.com and nuget.org, for what the mobile packs and models-windows download there ([58e01a9](https://github.com/nimbusxr/axx/commit/58e01a98afb58be6fa952e1081a4346d2bf49641))
* coverage minimums in axx.yaml, for the whole run and per service; a run of every scenario under one exits 6, and axx coverage check checks CI's shards together ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* **host:** the axx host measures a run's coverage, approved as a definition of its own ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* **ide:** Run with Coverage in IntelliJ and VS Code shows a run's coverage in the editor, for every language ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* the coverage-jvm, coverage-go, coverage-python and coverage-node packs measure JVM, Go, Python and Node.js services, on the machine or in containers, and coverage-core reads the lcov or Cobertura any other service writes ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))
* the install scripts download from the mirror AXX_DOWNLOAD_URL names ([58e01a9](https://github.com/nimbusxr/axx/commit/58e01a98afb58be6fa952e1081a4346d2bf49641))
* **web-coverage:** in a run with coverage, the web apps' JavaScript is part of the run's report ([b13cf26](https://github.com/nimbusxr/axx/commit/b13cf26980fb77097a1f93d4a64dd4dee6703b60))

## [0.6.7](https://github.com/nimbusxr/axx/compare/v0.6.6...v0.6.7) (2026-11-12)


### Features

* every release publishes its docs as axx_&lt;version&gt;_docs.tar.gz, and axx docs serve serves them on this machine (port 7357, --port or axx.yaml's docs.port), for a network that cannot reach axx.nimbusxr.us ([1391186](https://github.com/nimbusxr/axx/commit/13911861516ebd1d84e3886d9467c36eda70c7a1))
* the links axx prints (errors' docs lines, explain, lint's SARIF, the help) lead to the docs site AXX_DOCS_URL, or axx.yaml's docs.url, names ([1391186](https://github.com/nimbusxr/axx/commit/13911861516ebd1d84e3886d9467c36eda70c7a1))

## [0.6.6](https://github.com/nimbusxr/axx/compare/v0.6.5...v0.6.6) (2026-11-11)


### Bug Fixes

* **deps:** every pending update, the majors among them, in one ([#316](https://github.com/nimbusxr/axx/issues/316)) ([ef5f2a5](https://github.com/nimbusxr/axx/commit/ef5f2a5d190f4f0f43325c901ed9a3bc920273d1))

## [0.6.5](https://github.com/nimbusxr/axx/compare/v0.6.4...v0.6.5) (2026-11-11)


### Features

* **cli:** axx fmt lays out feature files the one way (indentation, aligned tables, blank lines) without changing what they say, and axx fmt --check lists those it would change ([affa79c](https://github.com/nimbusxr/axx/commit/affa79c967a6d5e60741e07614d477620ff4be2a))
* **config:** axx.yaml's fmt.indent, 2 (the default) or 4, sets how far axx fmt and editors indent features ([affa79c](https://github.com/nimbusxr/axx/commit/affa79c967a6d5e60741e07614d477620ff4be2a))
* **init:** the CI workflow axx init writes checks the features' layout with axx fmt --check, and agents run axx fmt on the features they write ([affa79c](https://github.com/nimbusxr/axx/commit/affa79c967a6d5e60741e07614d477620ff4be2a))
* **intellij:** Reformat Code formats feature files through axx, in place of the Gherkin plugin's formatter ([affa79c](https://github.com/nimbusxr/axx/commit/affa79c967a6d5e60741e07614d477620ff4be2a))
* **lsp:** VS Code and other editors format feature files through axx lsp, as axx fmt does ([affa79c](https://github.com/nimbusxr/axx/commit/affa79c967a6d5e60741e07614d477620ff4be2a))


### Bug Fixes

* **desktop-macos:** apps under axx's launcher may ask for the camera, the microphone, Apple Events and the rest again ([#313](https://github.com/nimbusxr/axx/issues/313)) ([28d8f6c](https://github.com/nimbusxr/axx/commit/28d8f6cff0acc87bb3abaf51df2abebaa8629020))

## [0.6.4](https://github.com/nimbusxr/axx/compare/v0.6.3...v0.6.4) (2026-11-10)


### Features

* **desktop-macos:** a launcher of axx's own, the one identity macOS asks to allow (proposed) ([#134](https://github.com/nimbusxr/axx/issues/134)) ([74a6482](https://github.com/nimbusxr/axx/commit/74a6482b9977a7e6f0e801e1c0f365cb983ee3f2))


### Bug Fixes

* **ide:** IntelliJ's run configurations keep a service's name as axx.yaml writes it ([#309](https://github.com/nimbusxr/axx/issues/309)) ([e4b0bbc](https://github.com/nimbusxr/axx/commit/e4b0bbcd71127f9da86d21909d00e3a6718065cd))
* **release:** the notarized jobs import no certificate, and check that Apple has all three submissions ([1eb68d8](https://github.com/nimbusxr/axx/commit/1eb68d8b7e411c9c4ece99093e07029378e1ab5a))

## [0.6.3](https://github.com/nimbusxr/axx/compare/v0.6.2...v0.6.3) (2026-11-08)


### Bug Fixes

* **mobile-android:** a background task whose job Android's job scheduler no longer has says so, with the job scheduler's dump of the app ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile-android:** an emulator is ready once its shared storage is mounted, and a failed scenario that picks documents says what Downloads and the media store had ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile-android:** an emulator that went down is stopped and another started, rather than leased to every scenario waiting for one ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile-android:** the app starts once Android has delivered its reset's broadcasts, so a late force-stop no longer cancels the jobs it schedules ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile-ios:** the simulator's camera logs the first frame the app gets, and an app that holds a frame ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile:** a notification that shows only after the wait is said to have come late, and iOS's notification log keeps where its pipeline stalled ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile:** a tap finds the control where it landed, not another row in its place: a control is found by what it shows as well as where, and a tap waits for it to stop moving ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **mobile:** a tap on a control that came in while the step looked for it, which showed nothing for two seconds, is tapped again once ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))
* **models:** Apple's model stubs decode every image with one Core Image context, and say a request they were slow to answer ([2e04238](https://github.com/nimbusxr/axx/commit/2e0423886c0ae1a0fa01c214ca1d2dd90f5a919e))

## [0.6.2](https://github.com/nimbusxr/axx/compare/v0.6.1...v0.6.2) (2026-11-08)


### Features

* a service's command, env and cleanup are filled in as it starts, with what the services it depends on told; one that started too early stops the run ([79f3d3b](https://github.com/nimbusxr/axx/commit/79f3d3b0a2704112109c9c5314fb853218410d42))
* services and hooks tell axx properties, like the ports Docker picked, in the file AXX_PROPERTIES names; scenarios and readiness checks read them as ${sys:name}, and a value you set (-D, axx.yaml, a profile) wins ([79f3d3b](https://github.com/nimbusxr/axx/commit/79f3d3b0a2704112109c9c5314fb853218410d42))


### Bug Fixes

* **intellij:** the IntelliJ plugin and the VS Code extension complete axx.yaml from the schemas of the axx the project runs on, so a newer axx needs no plugin release ([79f3d3b](https://github.com/nimbusxr/axx/commit/79f3d3b0a2704112109c9c5314fb853218410d42))

## [0.6.1](https://github.com/nimbusxr/axx/compare/v0.6.0...v0.6.1) (2026-11-07)


### Features

* axx.yaml's hooks.commands run a project's own commands before or after axx's commands ([28f3657](https://github.com/nimbusxr/axx/commit/28f3657c0071562fde5618dfaf40939cc54afa34))
* **intellij:** the axx host asks in a dialog in front of the IDE, says which run keeps the services, restarts from the status bar, and can keep the Run window in the back ([28f3657](https://github.com/nimbusxr/axx/commit/28f3657c0071562fde5618dfaf40939cc54afa34))
* packs can run hooks before or after axx's commands (core.CommandHook) ([28f3657](https://github.com/nimbusxr/axx/commit/28f3657c0071562fde5618dfaf40939cc54afa34))


### Bug Fixes

* **fixtures:** a dataset's SQL schema is read as the database reads it, from every database's own output and later column changes in six dialects ([28f3657](https://github.com/nimbusxr/axx/commit/28f3657c0071562fde5618dfaf40939cc54afa34))
* **host:** a run that waits for another says which run has the services ([28f3657](https://github.com/nimbusxr/axx/commit/28f3657c0071562fde5618dfaf40939cc54afa34))

## [0.6.0](https://github.com/nimbusxr/axx/compare/v0.5.0...v0.6.0) (2026-11-06)


### ⚠ BREAKING CHANGES

* a feature file named on the command line or run from an editor no longer runs the scenarios that run.tags or run.uses leave out. Run one by its line (file.feature:12), or use --tags.

### Features

* **faults:** the {connection} connection closes after {int} bytes ([3c5a91d](https://github.com/nimbusxr/axx/commit/3c5a91dd4800ac1a003e6f58d8380214348a1c63))


### Bug Fixes

* a missing feature path with no axx.yaml found says no axx.yaml was found ([3c5a91d](https://github.com/nimbusxr/axx/commit/3c5a91dd4800ac1a003e6f58d8380214348a1c63))
* axx ide's IntelliJ and VS Code configs go where the editor reads them and run axx in axx.yaml's folder ([3c5a91d](https://github.com/nimbusxr/axx/commit/3c5a91dd4800ac1a003e6f58d8380214348a1c63))
* **desktop-core:** a letter still being drawn is not hidden as a text cursor, and screenshots are taken with the window at rest ([3c5a91d](https://github.com/nimbusxr/axx/commit/3c5a91dd4800ac1a003e6f58d8380214348a1c63))
* **intellij:** the plugin bundles axx's schemas from its own folder, so a schema change releases it ([#300](https://github.com/nimbusxr/axx/issues/300)) ([5967009](https://github.com/nimbusxr/axx/commit/5967009e8ea5935c013b6cf084c09c3b5935fdd4))
* **lifecycle:** a service's ready line reaches the run before the service counts as ready ([3c5a91d](https://github.com/nimbusxr/axx/commit/3c5a91dd4800ac1a003e6f58d8380214348a1c63))
* run.tags and run.uses narrow the feature files you name, as they narrow folders; a scenario picked by its line still runs them, and the run says what they left out ([3c5a91d](https://github.com/nimbusxr/axx/commit/3c5a91dd4800ac1a003e6f58d8380214348a1c63))

## [0.5.0](https://github.com/nimbusxr/axx/compare/v0.4.0...v0.5.0) (2026-11-04)


### ⚠ BREAKING CHANGES

* `axx lint` now fails on a second When or Then in a scenario, and on a When after a Then. Use And, or split the scenario; `lint: {config: {mode: warn}}` in axx.yaml makes them warnings.

### Features

* a project names the axx version it runs on, axx upgrades itself, and a scenario has one When and one Then ([#295](https://github.com/nimbusxr/axx/issues/295)) ([b84ab6d](https://github.com/nimbusxr/axx/commit/b84ab6d78afc481f98bb87a371076f6b86d5ae66))

## [0.4.0](https://github.com/nimbusxr/axx/compare/v0.3.1...v0.4.0) (2026-11-02)


### ⚠ BREAKING CHANGES

* **sql:** the database's clock in seeds, connections under load, and every column type ([#292](https://github.com/nimbusxr/axx/issues/292))

### Features

* **sql:** triggers before updates and deletes ([#293](https://github.com/nimbusxr/axx/issues/293)) ([042359d](https://github.com/nimbusxr/axx/commit/042359d69678b140904e84a5cc4bd47ed632deed))


### Bug Fixes

* **sql:** the database's clock in seeds, connections under load, and every column type ([#292](https://github.com/nimbusxr/axx/issues/292)) ([2aef901](https://github.com/nimbusxr/axx/commit/2aef901b70678eda8527872d29bc0cde44a9f314))

## [0.3.1](https://github.com/nimbusxr/axx/compare/v0.3.0...v0.3.1) (2026-11-02)


### Features

* connections that fail, what services report, and Oracle ([#291](https://github.com/nimbusxr/axx/issues/291)) ([e898bd1](https://github.com/nimbusxr/axx/commit/e898bd1b9b8d4df5178a7d7587a9aea4c69b792a))
* packs can make data from fixtures, produce to a Kafka service and tell steps apart ([#289](https://github.com/nimbusxr/axx/issues/289)) ([4659873](https://github.com/nimbusxr/axx/commit/46598739ad49d8daf379c3871fefabc1e2c9bfe3))

## [0.3.0](https://github.com/nimbusxr/axx/compare/v0.2.26...v0.3.0) (2026-11-02)


### ⚠ BREAKING CHANGES

* a value means what it says in every pack, and agents learn axx for fewer tokens ([#287](https://github.com/nimbusxr/axx/issues/287))

### Features

* a value means what it says in every pack, and agents learn axx for fewer tokens ([#287](https://github.com/nimbusxr/axx/issues/287)) ([f58d6ce](https://github.com/nimbusxr/axx/commit/f58d6cebfb0771250592c504c2b1dc0758737198))


### Bug Fixes

* **deps:** update dependency lighthouse to v13.6.0 ([#285](https://github.com/nimbusxr/axx/issues/285)) ([fb35183](https://github.com/nimbusxr/axx/commit/fb35183911c19c00643337df392f629c83e68588))

## [0.2.26](https://github.com/nimbusxr/axx/compare/v0.2.25...v0.2.26) (2026-10-31)


### Features

* axx host starts the services for the runs of an agent in a sandbox without Docker ([#278](https://github.com/nimbusxr/axx/issues/278)) ([9041256](https://github.com/nimbusxr/axx/commit/9041256738824e91dbd97c490189db0e8b3c4d00))

## [0.2.25](https://github.com/nimbusxr/axx/compare/v0.2.24...v0.2.25) (2026-10-30)


### Features

* **mobile-android:** the camera sees an image, a video or a scene, and ARCore the scene, on emulators; axx run --shard ([#275](https://github.com/nimbusxr/axx/issues/275)) ([a5c42fb](https://github.com/nimbusxr/axx/commit/a5c42fb1aa6c94d532d1dea61ccaaa6166d25ff0))

## [0.2.24](https://github.com/nimbusxr/axx/compare/v0.2.23...v0.2.24) (2026-10-29)


### Bug Fixes

* **init:** AGENTS.md imported where Claude Code reads CLAUDE.md, and a compose stack of axx's own ([#273](https://github.com/nimbusxr/axx/issues/273)) ([dde9250](https://github.com/nimbusxr/axx/commit/dde9250c7dfc309521c04d80d5fb9ac010274c9a))

## [0.2.23](https://github.com/nimbusxr/axx/compare/v0.2.22...v0.2.23) (2026-10-28)


### Features

* axx, the behavioral verification layer for agentic software factories ([#269](https://github.com/nimbusxr/axx/issues/269)) ([6f05185](https://github.com/nimbusxr/axx/commit/6f051854954a396bd0059e8432eba5f58a61148c))

## [0.2.22](https://github.com/nimbusxr/axx/compare/v0.2.21...v0.2.22) (2026-10-27)


### Features

* **models:** stubs of embedded models and platform model APIs ([#212](https://github.com/nimbusxr/axx/issues/212)) ([8b821a4](https://github.com/nimbusxr/axx/commit/8b821a458d68753252719da4664303de81deaf1d))


### Bug Fixes

* **deps:** go-jose 4.1.6, under Cloud Storage's client ([#268](https://github.com/nimbusxr/axx/issues/268)) ([052701b](https://github.com/nimbusxr/axx/commit/052701b1d060e1897ad71cbb1dcdec2f0ea67de7))
* **deps:** hydra-core 1.3.8, under ExecuTorch ([#266](https://github.com/nimbusxr/axx/issues/266)) ([5fce816](https://github.com/nimbusxr/axx/commit/5fce816deb5d92128224ea6628758d0177e31e0c))
* the last two vulnerabilities Scorecard lists ([#265](https://github.com/nimbusxr/axx/issues/265)) ([34b906d](https://github.com/nimbusxr/axx/commit/34b906d6db9954e510aba970214212a1bb6e67c0))
* the security alerts' fixes and every pending dependency update ([#263](https://github.com/nimbusxr/axx/issues/263)) ([e57a6e0](https://github.com/nimbusxr/axx/commit/e57a6e0d0d78f9e98fc24813d20c361edf62691a))
* the vulnerabilities left after [#263](https://github.com/nimbusxr/axx/issues/263) ([#264](https://github.com/nimbusxr/axx/issues/264)) ([46387df](https://github.com/nimbusxr/axx/commit/46387dff72be201c5b6b1d848c8aa6053da969fa))

## [0.2.21](https://github.com/nimbusxr/axx/compare/v0.2.20...v0.2.21) (2026-10-15)


### Features

* **mobile:** the phone moves through the scene its camera sees ([#201](https://github.com/nimbusxr/axx/issues/201)) ([68f0b42](https://github.com/nimbusxr/axx/commit/68f0b426d4c59bd85aca9e5e343af5f5ae53d2f7))

## [0.2.20](https://github.com/nimbusxr/axx/compare/v0.2.19...v0.2.20) (2026-10-14)


### Bug Fixes

* **mobile:** a control past the end of a row that scrolls sideways is scrolled into view ([#199](https://github.com/nimbusxr/axx/issues/199)) ([a188f81](https://github.com/nimbusxr/axx/commit/a188f811381ff3d033915762dcbd39f55e84a89a))

## [0.2.19](https://github.com/nimbusxr/axx/compare/v0.2.18...v0.2.19) (2026-10-14)


### Bug Fixes

* **mobile-ios:** a swipe down pulls to refresh; a kept simulator loses a scenario's photos ([#197](https://github.com/nimbusxr/axx/issues/197)) ([fdd9b72](https://github.com/nimbusxr/axx/commit/fdd9b72a12187e4bf60b73a13bb8c07bff761709))

## [0.2.18](https://github.com/nimbusxr/axx/compare/v0.2.17...v0.2.18) (2026-10-14)


### Bug Fixes

* **mobile:** a background task the app has only just scheduled is waited for ([#195](https://github.com/nimbusxr/axx/issues/195)) ([85c5adf](https://github.com/nimbusxr/axx/commit/85c5adfc6fac1f26dabd94a708ce80ce37b0ce3e))

## [0.2.17](https://github.com/nimbusxr/axx/compare/v0.2.16...v0.2.17) (2026-10-14)


### Features

* **mobile-ios:** AR apps see a glTF scene through the camera ([#189](https://github.com/nimbusxr/axx/issues/189)) ([e661c07](https://github.com/nimbusxr/axx/commit/e661c0737842967d53bee8ca5009e2a2f9852232))
* **mobile:** documents property puts files where the phone's file picker finds them ([#190](https://github.com/nimbusxr/axx/issues/190)) ([de50936](https://github.com/nimbusxr/axx/commit/de50936d523901d4e4b6ba7b90498014a06dc6d9))
* **mobile:** run an app's background task now ([#188](https://github.com/nimbusxr/axx/issues/188)) ([e1bd67d](https://github.com/nimbusxr/axx/commit/e1bd67daefe21777115365dc43413752ad2ef5dd))


### Bug Fixes

* **mobile-android:** adb's server starts with mDNS discovery off ([#183](https://github.com/nimbusxr/axx/issues/183)) ([6009cc1](https://github.com/nimbusxr/axx/commit/6009cc1f2bbfa7aeb4a06c21ec384d6fc792641b))
* **mobile-ios:** the simulator axx clones settles first; a banner is never held for a notification; documents are taken in before the app ([#193](https://github.com/nimbusxr/axx/issues/193)) ([7a82e9e](https://github.com/nimbusxr/axx/commit/7a82e9efa67858338213a69a77b500d93b0fd4b7))
* **mobile:** a swipe waits for the screen to stop moving ([#186](https://github.com/nimbusxr/axx/issues/186)) ([d011ce0](https://github.com/nimbusxr/axx/commit/d011ce032d7b7a257d1c2803178ded728a113d4a))
* **mobile:** an Android app reaches its host ports again after adb loses the device ([#185](https://github.com/nimbusxr/axx/issues/185)) ([a10a4da](https://github.com/nimbusxr/axx/commit/a10a4da402afea064b4cd9ce46b7b046ad6f3f5b))
* **mobile:** documents on cloned simulators, simulators without notifications, the Android shade, stale dialogs ([#192](https://github.com/nimbusxr/axx/issues/192)) ([37e71af](https://github.com/nimbusxr/axx/commit/37e71aff810849cc639675d92023bf80f9ade874))


### Performance Improvements

* **mobile-ios:** fast iOS jobs on GitHub's small macOS runner ([#194](https://github.com/nimbusxr/axx/issues/194)) ([a46198c](https://github.com/nimbusxr/axx/commit/a46198c0b718d18d4623d833110e810d7fa5c971))

## [0.2.16](https://github.com/nimbusxr/axx/compare/v0.2.15...v0.2.16) (2026-10-12)


### Features

* a feature keeps its files beside it; suites are organized by feature ([#180](https://github.com/nimbusxr/axx/issues/180)) ([30866bf](https://github.com/nimbusxr/axx/commit/30866bf01224553e00736924951f53afa51e8ef8))

## [0.2.15](https://github.com/nimbusxr/axx/compare/v0.2.14...v0.2.15) (2026-10-12)


### Features

* **lint:** jsonpath rules read YAML, XML and CSV; every fixture family's identities become lint rules ([#177](https://github.com/nimbusxr/axx/issues/177)) ([10b44ef](https://github.com/nimbusxr/axx/commit/10b44efbbe028fb312f32fc98e689391ae7b3f7d))

## [0.2.14](https://github.com/nimbusxr/axx/compare/v0.2.13...v0.2.14) (2026-10-12)


### Features

* **mobile:** a phone travels a route, from waypoints or a GPX file ([#169](https://github.com/nimbusxr/axx/issues/169)) ([7731a67](https://github.com/nimbusxr/axx/commit/7731a678e1e1c5ce2792e9e0c6d1b71a9b814457))
* **mobile:** tap a notification and its actions ([#172](https://github.com/nimbusxr/axx/issues/172)) ([c911edd](https://github.com/nimbusxr/axx/commit/c911edde9c34e7c07e7dc3fd247c66a0416c6c41))


### Bug Fixes

* **deps:** update google.golang.org/genproto digest to fad4113 ([#171](https://github.com/nimbusxr/axx/issues/171)) ([cfdbc89](https://github.com/nimbusxr/axx/commit/cfdbc899acf9c65cd39752ade9495cc01748fe5e))
* **fixtures:** read PostgreSQL migrations as the database does ([#167](https://github.com/nimbusxr/axx/issues/167)) ([696cbd4](https://github.com/nimbusxr/axx/commit/696cbd4e63351ec00e1f44fadb52a04e7d12b7ce))
* **mobile:** a control drawn again before its tap lands is found again and tapped ([#168](https://github.com/nimbusxr/axx/issues/168)) ([23ba96b](https://github.com/nimbusxr/axx/commit/23ba96b2db5396ad701ebfe8f3e1c38f1b8da774))
* **sql:** a seeded time counted from now is the same moment wherever the machine runs ([#166](https://github.com/nimbusxr/axx/issues/166)) ([4cbb059](https://github.com/nimbusxr/axx/commit/4cbb05964bc769cabe4b0646a95aef54952d9e2f))

## [0.2.13](https://github.com/nimbusxr/axx/compare/v0.2.12...v0.2.13) (2026-10-11)


### Bug Fixes

* a failed "does not show" check on an app lists what the app shows ([#164](https://github.com/nimbusxr/axx/issues/164)) ([ce0b285](https://github.com/nimbusxr/axx/commit/ce0b285f17ea26297ebac8460e234aa1b0deb75d))
* **mobile:** the UiAutomator2 server starts once adb has the device back ([#162](https://github.com/nimbusxr/axx/issues/162)) ([3e16c5d](https://github.com/nimbusxr/axx/commit/3e16c5d2a5eb5d1145432765bc34c4a24e049e69))

## [0.2.12](https://github.com/nimbusxr/axx/compare/v0.2.11...v0.2.12) (2026-10-11)


### Features

* **mobile:** photos put in the device's photo library before the app starts ([#160](https://github.com/nimbusxr/axx/issues/160)) ([ecbaf74](https://github.com/nimbusxr/axx/commit/ecbaf74c5f1a2f1569ee8845eecdf925950912af))


### Bug Fixes

* **mobile:** an emulator keeps reporting its location, as a phone's GPS does ([#157](https://github.com/nimbusxr/axx/issues/157)) ([4738ff8](https://github.com/nimbusxr/axx/commit/4738ff8f519609eba4aac23742ab5b09392a4a34))
* **mobile:** an iOS app installed a moment before is launched once SpringBoard knows it ([#161](https://github.com/nimbusxr/axx/issues/161)) ([03590fb](https://github.com/nimbusxr/axx/commit/03590fb4579243034961412302808b2d6e9f419a))
* **mobile:** iOS page-at-a-time scrolls with the keyboard up drag above it ([#159](https://github.com/nimbusxr/axx/issues/159)) ([0e4c580](https://github.com/nimbusxr/axx/commit/0e4c580408d4305cdb8008fa86851232bd45eeee))
* **mobile:** iOS scrolls with the keyboard up drag above it ([#156](https://github.com/nimbusxr/axx/issues/156)) ([4a4ae2c](https://github.com/nimbusxr/axx/commit/4a4ae2c343cc576c347434aff89c5a28b0f460b7))

## [0.2.11](https://github.com/nimbusxr/axx/compare/v0.2.10...v0.2.11) (2026-10-11)


### Bug Fixes

* **mobile-ios:** a sheet's buttons are tapped where they are, whatever iOS says of them ([#153](https://github.com/nimbusxr/axx/issues/153)) ([c67eb43](https://github.com/nimbusxr/axx/commit/c67eb43e66220ff1e07847c82d56c10d8970afa2))
* **recordings:** the run's video shows its scenarios as their feature files have them ([#155](https://github.com/nimbusxr/axx/issues/155)) ([d40354d](https://github.com/nimbusxr/axx/commit/d40354d6f9e58ddf74374646c429cd3a70512579))

## [0.2.10](https://github.com/nimbusxr/axx/compare/v0.2.9...v0.2.10) (2026-10-11)


### Bug Fixes

* **mobile-android:** a UiAutomator2 server that crashes under a scenario is started again ([#150](https://github.com/nimbusxr/axx/issues/150)) ([ae99e4f](https://github.com/nimbusxr/axx/commit/ae99e4f11ee4129d302cc3b38b7e9738781d81a5))
* **mobile-android:** install APKs without incremental installs, as Appium does ([#149](https://github.com/nimbusxr/axx/issues/149)) ([65c77ed](https://github.com/nimbusxr/axx/commit/65c77ed18ac80514028f43a04b0226dad22bb590))
* **mobile-ios:** a sheet tap that did nothing is tapped again; a launch XCTest gave up on is checked ([#151](https://github.com/nimbusxr/axx/issues/151)) ([483d673](https://github.com/nimbusxr/axx/commit/483d673ac7f530ed3ff275e011be4cb5f2a617b1))
* **mobile:** a notification that moves as it is read is looked at again ([#147](https://github.com/nimbusxr/axx/issues/147)) ([b84d3f2](https://github.com/nimbusxr/axx/commit/b84d3f27596f0a5d13d569b6f807a4389e0770b6))
* **mobile:** a phone's screen stream that sent no frames says why ([#152](https://github.com/nimbusxr/axx/issues/152)) ([f0c7a90](https://github.com/nimbusxr/axx/commit/f0c7a90fbcb9b187da6ec99d6a1a89e1a86c5d3b))

## [0.2.9](https://github.com/nimbusxr/axx/compare/v0.2.8...v0.2.9) (2026-10-11)


### Features

* **mobile-android:** drive Android apps through the UiAutomator2 server, without Appium ([#142](https://github.com/nimbusxr/axx/issues/142)) ([92df097](https://github.com/nimbusxr/axx/commit/92df0976f466aacde9a077d5d82418d5dc28139d))
* **mobile-ios:** drive iOS apps through WebDriverAgent, without Appium ([#144](https://github.com/nimbusxr/axx/issues/144)) ([50736d7](https://github.com/nimbusxr/axx/commit/50736d7a986312117cc882630ac04ed543f239e2))
* **mobile:** traces and videos of the apps on phones, as desktop keeps its apps' ([#139](https://github.com/nimbusxr/axx/issues/139)) ([e4a57ad](https://github.com/nimbusxr/axx/commit/e4a57aded5edff7546ee877615e23613de376f88))


### Bug Fixes

* **mobile-ios:** action sheets' buttons, a List's scroll view and a closed app, as iOS 27 reports them ([#141](https://github.com/nimbusxr/axx/issues/141)) ([5010c04](https://github.com/nimbusxr/axx/commit/5010c04e5951b73a048ec471e2b6cd8446796fc7))
* **mobile:** an app's files can be put in place before the app is launched ([#143](https://github.com/nimbusxr/axx/issues/143)) ([51d40cd](https://github.com/nimbusxr/axx/commit/51d40cdfa5a4fbe6102217665f6a8918a5674d80))
* **mobile:** reach the end of a long text in one move on iOS, and in flings on Android ([#145](https://github.com/nimbusxr/axx/issues/145)) ([8359da0](https://github.com/nimbusxr/axx/commit/8359da07154a8ff766e0c2ac869d30b29692dd6d))

## [0.2.8](https://github.com/nimbusxr/axx/compare/v0.2.7...v0.2.8) (2026-10-10)


### Bug Fixes

* **mobile:** reach controls the keyboard covers or a scroll view holds out of view ([#137](https://github.com/nimbusxr/axx/issues/137)) ([3fb6831](https://github.com/nimbusxr/axx/commit/3fb6831b7a9951f59de7faf4ecaef7352db222b8))
* **rest:** expand references in request headers and payload properties ([#136](https://github.com/nimbusxr/axx/issues/136)) ([8f4632c](https://github.com/nimbusxr/axx/commit/8f4632ce4b75791dbad0977301aff9a8f59150ab))

## [0.2.7](https://github.com/nimbusxr/axx/compare/v0.2.6...v0.2.7) (2026-10-09)


### Features

* **desktop:** a desktop video shows the scenario's steps beside the screen, and has chapters ([#131](https://github.com/nimbusxr/axx/issues/131)) ([56fda88](https://github.com/nimbusxr/axx/commit/56fda8889951f8209e000de5d205f6d0703349b4))

## [0.2.6](https://github.com/nimbusxr/axx/compare/v0.2.5...v0.2.6) (2026-10-09)


### Bug Fixes

* **desktop-windows:** a tray app opens once its icon is in the taskbar's tray, and an event loop's window is no window of its app's ([#128](https://github.com/nimbusxr/axx/issues/128)) ([f681c50](https://github.com/nimbusxr/axx/commit/f681c50de23a10cea7d6ea67f7ce483ad9935232))

## [0.2.5](https://github.com/nimbusxr/axx/compare/v0.2.4...v0.2.5) (2026-10-09)


### Bug Fixes

* **deps:** Go 1.27.2 and golang.org/x/net v0.60.0 ([#126](https://github.com/nimbusxr/axx/issues/126)) ([a28e76e](https://github.com/nimbusxr/axx/commit/a28e76e4f93946de997e5f4c41b9df4fc3edcb08))

## [0.2.4](https://github.com/nimbusxr/axx/compare/v0.2.3...v0.2.4) (2026-10-08)


### Features

* **desktop:** desktop videos are real videos, H.264 in MP4 with the pointer, and one for the whole run ([#125](https://github.com/nimbusxr/axx/issues/125)) ([9fb3dbc](https://github.com/nimbusxr/axx/commit/9fb3dbcdae9ba844eedf186483c3e794f125cb9a))


### Bug Fixes

* **desktop-macos:** a key waits for the app's window to draw ([#119](https://github.com/nimbusxr/axx/issues/119)) ([1dad4e4](https://github.com/nimbusxr/axx/commit/1dad4e4e7ea259a7de6d5cfe4f3da037484e476b))
* **desktop-macos:** an app's bundle identifier is found as open -b finds it, not through Spotlight ([#121](https://github.com/nimbusxr/axx/issues/121)) ([4f3f905](https://github.com/nimbusxr/axx/commit/4f3f905b01945ed3103660ae31420493fade3bea))
* **desktop:** a screenshot check compares a window as soon as it settles, and shows the look it compared ([#117](https://github.com/nimbusxr/axx/issues/117)) ([891766b](https://github.com/nimbusxr/axx/commit/891766b7829ece7cd74c6c8006eac6c55a9276af))
* **desktop:** an app opens with the pointer beside it ([#120](https://github.com/nimbusxr/axx/issues/120)) ([990de6f](https://github.com/nimbusxr/axx/commit/990de6fd12f93b278fcbffdaa44d0375b7746fb4))
* **desktop:** an app opens with the pointer moved beside it only when it opened under the pointer ([#124](https://github.com/nimbusxr/axx/issues/124)) ([168d89d](https://github.com/nimbusxr/axx/commit/168d89d20bfc77fb67024d79f4391da6216b5759))
* **desktop:** an app's home is emptied once the last scenario's processes let go of its files ([#118](https://github.com/nimbusxr/axx/issues/118)) ([516839e](https://github.com/nimbusxr/axx/commit/516839e2eec2abe4447f4d236ed08d38f2645516))

## [0.2.3](https://github.com/nimbusxr/axx/compare/v0.2.2...v0.2.3) (2026-10-08)


### Features

* put files in a folder, empty it, and check that a file is gone or the folder is empty ([#112](https://github.com/nimbusxr/axx/issues/112)) ([8f21e18](https://github.com/nimbusxr/axx/commit/8f21e18835d7a4c00eb8e3f5c919be5b535ce007))


### Bug Fixes

* **depot-desk:** the expected parcels are on the page before the day loads ([#116](https://github.com/nimbusxr/axx/issues/116)) ([caf87ec](https://github.com/nimbusxr/axx/commit/caf87ec17745931d3e0dce6feb8c0668b0f271c1))
* desktop steps find a control again when the app draws it anew, and Linux gives a drag time ([#113](https://github.com/nimbusxr/axx/issues/113)) ([6f23ddf](https://github.com/nimbusxr/axx/commit/6f23ddf1277ec9527f8d20db67241ae0f2bbdd13))
* system apps read only their scenario's windows, and no panic on Linux ([#110](https://github.com/nimbusxr/axx/issues/110)) ([67b0dd7](https://github.com/nimbusxr/axx/commit/67b0dd787cbee7e01579ef0613df18a15fc75302))

## [0.2.2](https://github.com/nimbusxr/axx/compare/v0.2.1...v0.2.2) (2026-10-07)


### Features

* places from a control's middle or corners, tray apps, apps the system runs, and Snap on every desktop ([#108](https://github.com/nimbusxr/axx/issues/108)) ([7fb6dc9](https://github.com/nimbusxr/axx/commit/7fb6dc9fed30b3c94191c8e468bf18f536072041))

## [0.2.1](https://github.com/nimbusxr/axx/compare/v0.2.0...v0.2.1) (2026-10-06)


### Features

* Wayland desktops, saved images compared with screenshots, and the depot desk on every build ([#106](https://github.com/nimbusxr/axx/issues/106)) ([01fdbd9](https://github.com/nimbusxr/axx/commit/01fdbd9bfcc87d6ed4476b69979781151b3d2341))

## [0.2.0](https://github.com/nimbusxr/axx/compare/v0.1.14...v0.2.0) (2026-10-05)


### ⚠ BREAKING CHANGES

* desktop apps through the accessibility tree, and one vocabulary for every app ([#104](https://github.com/nimbusxr/axx/issues/104))

### Features

* desktop apps through the accessibility tree, and one vocabulary for every app ([#104](https://github.com/nimbusxr/axx/issues/104)) ([6169326](https://github.com/nimbusxr/axx/commit/6169326c9db4eb3f5b728ac7a03e7c40ad96eb76))


### Bug Fixes

* **deps:** update google.golang.org/genproto digest to 8a89bd6 ([#99](https://github.com/nimbusxr/axx/issues/99)) ([ce2a8ce](https://github.com/nimbusxr/axx/commit/ce2a8ce809e9ef23cdd5293317a20b5e27d630f6))

## [0.1.14](https://github.com/nimbusxr/axx/compare/v0.1.13...v0.1.14) (2026-10-04)


### Bug Fixes

* warn about scenarios that check several behaviors in turn, suggest moved ordinals, and make iOS scenarios independent of each other and of boot timing ([#97](https://github.com/nimbusxr/axx/issues/97)) ([9385e98](https://github.com/nimbusxr/axx/commit/9385e98a5a88a6dea89cdee9ac6e88b90cc76173))

## [0.1.13](https://github.com/nimbusxr/axx/compare/v0.1.12...v0.1.13) (2026-10-03)


### Bug Fixes

* leaner lookups for agents: written-out steps, several steps per call, skills and MCP tools that point to axx steps and the run ([#94](https://github.com/nimbusxr/axx/issues/94)) ([0d3c3e0](https://github.com/nimbusxr/axx/commit/0d3c3e0728972ab5c3186c2094cfaa27948ddea0))

## [0.1.12](https://github.com/nimbusxr/axx/compare/v0.1.11...v0.1.12) (2026-10-03)


### Features

* leaner for agents: a step catalog, brief searches, one check per run, and payload objects created as needed ([#92](https://github.com/nimbusxr/axx/issues/92)) ([80a4d00](https://github.com/nimbusxr/axx/commit/80a4d00c7b91c02bf734a5273ccfc5fd6a75effa))

## [0.1.11](https://github.com/nimbusxr/axx/compare/v0.1.10...v0.1.11) (2026-10-03)


### Bug Fixes

* warn about stale selections, lint rules that find nothing, and services used before they are registered ([#90](https://github.com/nimbusxr/axx/issues/90)) ([36c70bc](https://github.com/nimbusxr/axx/commit/36c70bcda6e56bd6a5000832c2640081e2d1337a))

## [0.1.10](https://github.com/nimbusxr/axx/compare/v0.1.9...v0.1.10) (2026-10-03)


### Bug Fixes

* polling selections fail when the rows never come, and what agents stumbled on ([#88](https://github.com/nimbusxr/axx/issues/88)) ([023ef05](https://github.com/nimbusxr/axx/commit/023ef057803e0da5760f3121021d57d845d0084f))

## [0.1.9](https://github.com/nimbusxr/axx/compare/v0.1.8...v0.1.9) (2026-10-03)


### Features

* a step's table may start with a row naming its columns (two columns or more); `axx steps show` and the MCP steps show the columns ([6a290f5](https://github.com/nimbusxr/axx/commit/6a290f5db0b4a0d18fa6bfe8234245a7a66b23de))
* axx env and axx config show, as the MCP tools; axx steps explain is axx explain ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))
* axx validate and axx lint hint at scenarios that check several things in turn ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))
* **mcp:** the instructions ask for one scenario per criterion and services registered first; steps_search returns 6 steps by default without variants ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))


### Bug Fixes

* `axx steps show` suggests the ids that start like a guessed id, or the steps its words find ([6a290f5](https://github.com/nimbusxr/axx/commit/6a290f5db0b4a0d18fa6bfe8234245a7a66b23de))
* **kafka:** an event check whose JSONPath is not in the payload names the payload's properties ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))
* **rest:** setting a payload property inside a missing one names what is missing and how to get it, not only PathNotFoundException ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))
* **sql:** a seed refused for an unknown column or table names the table's columns or the schema's tables ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))
* the REST request numbering findings give the exact step to write ([b4ee113](https://github.com/nimbusxr/axx/commit/b4ee113ad6aeece0083942c1870299782efdfca2))

## [0.1.8](https://github.com/nimbusxr/axx/compare/v0.1.7...v0.1.8) (2026-10-02)


### Bug Fixes

* `axx --version` prints what `axx version` prints ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))
* `axx skills install` in a project with no packs fails with AXX-E0015 and says how to get them (`axx init`, `axx pack add` or `--scope user`) ([d1b8293](https://github.com/nimbusxr/axx/commit/d1b8293647c263550a39a60c098b78e0fc6325b7))
* `axx steps list` is `axx steps` ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))
* `axx steps show` takes an id, an expression (or part of one) or a step line, and AXX-E0310 names the closest steps ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))
* a missing service's error names the step that registers one (core.Services.RegisteredBy) ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))
* **docs:** /packs/&lt;pack&gt;, /reference/... and /guides/&lt;topic&gt; lead to their pages, with Markdown twins at .md ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))
* hygiene's gitleaks scan covers what git would commit, not ignored build output ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))
* **rest:** the payload-property steps' content-type error names the response it read ([d1b8293](https://github.com/nimbusxr/axx/commit/d1b8293647c263550a39a60c098b78e0fc6325b7))
* the AGENTS.md section `axx init` writes holds without the skills installed ([1d46b1a](https://github.com/nimbusxr/axx/commit/1d46b1a1d24e5202f768255c9db5152de60b0ee5))

## [0.1.7](https://github.com/nimbusxr/axx/compare/v0.1.6...v0.1.7) (2026-10-01)


### Features

* **init:** mark the installed skills as generated in .gitattributes ([#75](https://github.com/nimbusxr/axx/issues/75)) ([04ff7c8](https://github.com/nimbusxr/axx/commit/04ff7c8550de1277142a22008cf6b604ec3f0876))
* **lsp:** the server loads a project's steps again when its axx.yaml, axx-packs.yaml or a pack of its own changes ([e0d4e75](https://github.com/nimbusxr/axx/commit/e0d4e756868def635341ebba88e8868ee37eac80))


### Bug Fixes

* **lsp:** every axx project in the editor gets the steps of its own packs ([e0d4e75](https://github.com/nimbusxr/axx/commit/e0d4e756868def635341ebba88e8868ee37eac80))

## [0.1.6](https://github.com/nimbusxr/axx/compare/v0.1.5...v0.1.6) (2026-10-01)


### Features

* --profile takes several profiles, merged in order (--profile ios,watch) ([72465a9](https://github.com/nimbusxr/axx/commit/72465a97bc3f84d4db7488b00ab061371203edff))
* active.uses starts an app for the scenarios that use one of its packs ([72465a9](https://github.com/nimbusxr/axx/commit/72465a97bc3f84d4db7488b00ab061371203edff))
* axx run --watch shows what scenarios do, browsers and devices alike, one at a time (run.watch, run.slowdown) ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **core:** Scenario.Hold stops a step's timeout while it waits on what the scenarios share ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* **core:** Suite.Watching tells packs a person watches the run ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **intellij:** the axx wordmark as the plugin's icon ([bf937f8](https://github.com/nimbusxr/axx/commit/bf937f87e3e7ff0118ba68989a56f2a703d8da98))
* **intellij:** Watch watches devices too ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **mobile-android:** emulators axx starts open Chrome without its first-run screens or prompts ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **mobile-android:** the host ports row: ports of this machine the app reaches as localhost ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **mobile-ios:** a watched run's simulators show in Device Hub ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **mobile-ios:** packs.mobile-ios.keep keeps simulators booted for the next run ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* **mobile:** a watched run pauses after each mobile action ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))
* run.uses picks the scenarios that use one of its packs: a profile per platform, no tags ([72465a9](https://github.com/nimbusxr/axx/commit/72465a97bc3f84d4db7488b00ab061371203edff))
* **vscode:** Watch watches devices too ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))


### Bug Fixes

* a feature file named on the command line or in an editor runs whatever run.tags leaves out of a whole run ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* a file:line outside every scenario is an error (AXX-E0204), not a run of nothing ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* a run cleans up what a run stopped by force left behind, as axx down does ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* axx processes preparing the same packs share one build instead of breaking each other's ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* **intellij:** a relative axx executable resolves from the project for runs too ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* **mobile-android:** other apps' error and not-responding dialogs stay off the app ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* **mobile-ios:** Appium starts before WebDriverAgent, with time for a busy machine ([#72](https://github.com/nimbusxr/axx/issues/72)) ([b45e5c0](https://github.com/nimbusxr/axx/commit/b45e5c052add33c4fbc6ceca4317e31e1b3d36ee))
* **mobile-ios:** Device Hub (or Simulator) stays open while scenarios run ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* **mobile-ios:** list items are found on iOS 27 ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))
* **mobile:** waiting for a device does not count against the step timeout ([4d4598d](https://github.com/nimbusxr/axx/commit/4d4598d5ddb00a4f6d8e8106209c9cb6be746143))


### Performance Improvements

* **mobile-ios:** WebDriverAgent starts once per simulator, not once per scenario ([bc154bf](https://github.com/nimbusxr/axx/commit/bc154bf554bde7e229b77cb21cc2803ccf2b8adc))

## [0.1.5](https://github.com/nimbusxr/axx/compare/v0.1.4...v0.1.5) (2026-09-30)


### Features

* ${token:&lt;name&gt;} stands for a scenario's token in the websocket, sse and cli packs' values ([44a0e86](https://github.com/nimbusxr/axx/commit/44a0e8693c451f3e0ea25b6b6b094d1c0f1d2ced))
* **a2a:** send messages to an A2A agent over JSON-RPC, HTTP+JSON or gRPC, and check its card, its tasks, their artifacts and its streams ([b44fcfc](https://github.com/nimbusxr/axx/commit/b44fcfc054642bd2ac8c70512fa1dab917ab3826))
* **amqp:** the amqp pack sends messages to AMQP queues, publishes them to exchanges with a routing key, and checks what services send there, over AMQP 0-9-1 (RabbitMQ) or 1.0 (Artemis) ([57f904d](https://github.com/nimbusxr/axx/commit/57f904d4e6f19ba6746fb42dc1e326e25b20c42f))
* an asyncapi row on Kafka services, AMQP, MQTT and NATS brokers, AWS accounts, Google Cloud projects, Service Bus namespaces, WebSockets and event streams ([829a021](https://github.com/nimbusxr/axx/commit/829a021d3aac5ac6d40d2256900e407e856e3dee))
* **asyncapi:** check the messages scenarios send and checks find against AsyncAPI 2.x and 3.x documents, with validation levels ([829a021](https://github.com/nimbusxr/axx/commit/829a021d3aac5ac6d40d2256900e407e856e3dee))
* **cli:** the cli pack runs commands, such as an admin command or a command-line tool, and checks their exit code, output and error output ([750258c](https://github.com/nimbusxr/axx/commit/750258c6c04ade1a2806bfd83eafab448ef20c5c))
* **core:** packs say what they need of the machine, and axx doctor checks it ([e1bbbfc](https://github.com/nimbusxr/axx/commit/e1bbbfc93e7b23589ca33cd10a5df62c1aa063d2))
* **fixtures:** factories build messages from the payload of an AsyncAPI message (asyncapi.yaml#/components/messages/Name) ([829a021](https://github.com/nimbusxr/axx/commit/829a021d3aac5ac6d40d2256900e407e856e3dee))
* **graphql:** send queries, mutations and subscriptions to GraphQL services, a federated graph's gateway or a subgraph alone, checked against their schemas, with validation levels ([754be6a](https://github.com/nimbusxr/axx/commit/754be6a211c6934f0bb8caf4c566738adeeb84a5))
* **grpc:** call gRPC services, unary and server-streaming, and check their status, answers, metadata and streamed messages, read with their protos or reflection ([4df5051](https://github.com/nimbusxr/axx/commit/4df50518702957fb26ecd837eb875beccef1efe1))
* **jsonrpc:** call JSON-RPC 2.0 services and check their results and errors, against their OpenRPC documents, with validation levels ([4df5051](https://github.com/nimbusxr/axx/commit/4df50518702957fb26ecd837eb875beccef1efe1))
* **mail:** the mail pack checks the emails services send, read from Mailpit, or over POP3 or IMAP, by recipients, subject, text, HTML, attachments and headers ([010a66e](https://github.com/nimbusxr/axx/commit/010a66e9d0ba2cb57753cc4963eee97091d6c508))
* **mcp:** call an MCP server's tools as an assistant does, over stdio or streamable HTTP, with the tools' schemas as the contract; read its resources and prompts ([b44fcfc](https://github.com/nimbusxr/axx/commit/b44fcfc054642bd2ac8c70512fa1dab917ab3826))
* **mobile-android:** Android apps on emulators axx starts, through Appium it downloads on first use: a device of its own and a clean app for each scenario ([965d2ca](https://github.com/nimbusxr/axx/commit/965d2cad2c7e94e0e4fe1708d55a6e0c0b3c54f1))
* **mobile-android:** axx doctor checks the Android SDK, its devices and KVM ([e1bbbfc](https://github.com/nimbusxr/axx/commit/e1bbbfc93e7b23589ca33cd10a5df62c1aa063d2))
* **mobile-core:** native mobile apps, used as people use them: launched or opened with a deep link, their controls tapped and filled by the names people see, what they show checked, the dialogs the system shows answered, screenshots compared ([965d2ca](https://github.com/nimbusxr/axx/commit/965d2cad2c7e94e0e4fe1708d55a6e0c0b3c54f1))
* **mobile-core:** the notification check works on iOS too (Notification Center), and dialogs are answered until they are gone ([8ee1a08](https://github.com/nimbusxr/axx/commit/8ee1a0893c112fd962296faf9a2315f2bf8a667b))
* **mobile-ios:** axx doctor checks Xcode and its iOS runtimes ([e1bbbfc](https://github.com/nimbusxr/axx/commit/e1bbbfc93e7b23589ca33cd10a5df62c1aa063d2))
* **mobile-ios:** iOS apps on simulators axx makes, through Appium and its prebuilt WebDriverAgent, downloaded on first use: a simulator of its own (a clone of one set up once) and a clean app for each scenario, the keychain reset too ([8ee1a08](https://github.com/nimbusxr/axx/commit/8ee1a0893c112fd962296faf9a2315f2bf8a667b))
* **mock:** check that the requests a service sent are signed, in a header or as Standard Webhooks ([44a0e86](https://github.com/nimbusxr/axx/commit/44a0e8693c451f3e0ea25b6b6b094d1c0f1d2ced))
* **mock:** check the tools a service called on a mocked MCP server, and the messages it sent a mocked A2A agent ([b44fcfc](https://github.com/nimbusxr/axx/commit/b44fcfc054642bd2ac8c70512fa1dab917ab3826))
* **mock:** check what a service asked a mocked model: the texts it was asked about, what a request sent and never sent, the tools offered and the schema asked for ([235dd7b](https://github.com/nimbusxr/axx/commit/235dd7b128098627dd13d6b51da407eb096eb0d1))
* **mqtt:** the mqtt pack publishes messages to MQTT topics and checks what services publish there, topic filters included, over MQTT 5 ([57f904d](https://github.com/nimbusxr/axx/commit/57f904d4e6f19ba6746fb42dc1e326e25b20c42f))
* **nats:** the nats pack publishes messages to NATS subjects and checks what services publish on subjects and into JetStream streams ([57f904d](https://github.com/nimbusxr/axx/commit/57f904d4e6f19ba6746fb42dc1e326e25b20c42f))
* **redis:** the redis pack seeds keys into Redis and its forks (Valkey, Dragonfly, KeyDB, Garnet) and checks the keys services write, by value, JSON properties or absence ([010a66e](https://github.com/nimbusxr/axx/commit/010a66e9d0ba2cb57753cc4963eee97091d6c508))
* **rest:** sign requests as webhooks are signed, in a header or as Standard Webhooks, and authorize them with JSON Web Tokens or OAuth 2.0 client credentials tokens ([44a0e86](https://github.com/nimbusxr/axx/commit/44a0e8693c451f3e0ea25b6b6b094d1c0f1d2ced))
* **sse:** the sse pack opens server-sent event streams and checks their events by type, id and JSON data ([750258c](https://github.com/nimbusxr/axx/commit/750258c6c04ade1a2806bfd83eafab448ef20c5c))
* **websocket:** the websocket pack opens WebSocket connections, sends messages on them, and checks what they receive and the code they close with ([750258c](https://github.com/nimbusxr/axx/commit/750258c6c04ade1a2806bfd83eafab448ef20c5c))
* **wiremock:** the axx-wiremock image mocks AI models in the format of each request (OpenAI's API and the servers that speak it, Anthropic, Gemini, Bedrock, Ollama), with streams, provider-shaped failures and deterministic embeddings ([235dd7b](https://github.com/nimbusxr/axx/commit/235dd7b128098627dd13d6b51da407eb096eb0d1))
* **wiremock:** the axx-wiremock image mocks an MCP server from its description and an A2A agent from its card ([b44fcfc](https://github.com/nimbusxr/axx/commit/b44fcfc054642bd2ac8c70512fa1dab917ab3826))
* **wiremock:** the axx-wiremock image mocks GraphQL services and federated subgraphs field by field from their schema, with _service and _entities ([754be6a](https://github.com/nimbusxr/axx/commit/754be6a211c6934f0bb8caf4c566738adeeb84a5))
* **wiremock:** the axx-wiremock image mocks gRPC services with WireMock's gRPC extension, when its root has a grpc folder ([4df5051](https://github.com/nimbusxr/axx/commit/4df50518702957fb26ecd837eb875beccef1efe1))


### Bug Fixes

* a message check no longer misses the last message of a stream or connection that ended at the same moment ([733a391](https://github.com/nimbusxr/axx/commit/733a391fadba232d94b2e0bb9e5c74c5f5c6e8f5))
* **cli:** on Windows, what a command left running has ended before its scenario's folder is removed ([b44fcfc](https://github.com/nimbusxr/axx/commit/b44fcfc054642bd2ac8c70512fa1dab917ab3826))
* **graphql,jsonrpc,grpc:** values built from a table keep a string's leading zeros, and build nested paths ([b44fcfc](https://github.com/nimbusxr/axx/commit/b44fcfc054642bd2ac8c70512fa1dab917ab3826))
* **mobile-android:** an emulator goes back to where it starts when a scenario names no location ([e1bbbfc](https://github.com/nimbusxr/axx/commit/e1bbbfc93e7b23589ca33cd10a5df62c1aa063d2))
* **mobile-android:** an emulator is ready once its network is up, not only booted ([8ee1a08](https://github.com/nimbusxr/axx/commit/8ee1a0893c112fd962296faf9a2315f2bf8a667b))
* **mobile-android:** emulators that start at once each get a console port, and one is ready once its network is up ([748e997](https://github.com/nimbusxr/axx/commit/748e9972827f61c4439299e4153c4fe518ead86e))
* **mobile-android:** the UiAutomator2 driver runs a brace-expansion without its denial-of-service flaws ([fea465b](https://github.com/nimbusxr/axx/commit/fea465bdd2400ecbe51f18b0ee4cbbf42e0b2233))
* **mobile-core:** a tap waits for a control that is still moving in, like a dialog's button ([8ee1a08](https://github.com/nimbusxr/axx/commit/8ee1a0893c112fd962296faf9a2315f2bf8a667b))
* **mobile-core:** a wait looks at least three times before it gives up ([748e997](https://github.com/nimbusxr/axx/commit/748e9972827f61c4439299e4153c4fe518ead86e))
* **mobile-ios:** notifications are found by asking for them, not by reading SpringBoard's screen ([748e997](https://github.com/nimbusxr/axx/commit/748e9972827f61c4439299e4153c4fe518ead86e))
* the downloads of Node.js, npm packages and WebDriverAgent are tried again when the network or the server fails ([8ee1a08](https://github.com/nimbusxr/axx/commit/8ee1a0893c112fd962296faf9a2315f2bf8a667b))
* **wiremock:** the axx-wiremock image downloads WireMock and its gRPC extension until their sha256 matches, instead of failing on one download that went wrong ([72a1e4a](https://github.com/nimbusxr/axx/commit/72a1e4a63f9d4e1e1b41895560a768809f5ddfda))

## [0.1.4](https://github.com/nimbusxr/axx/compare/v0.1.3...v0.1.4) (2026-09-28)


### Features

* **lint:** axx lint, axx validate and feature_validate hint at scenarios that check only a success status, or only that something did not happen ([3e36357](https://github.com/nimbusxr/axx/commit/3e3635784595d221f246fce7b14c2980140ee7ab))
* **mock:** check that no request went to a path, and that none of a path's requests have given query parameters, payload properties or form fields ([3e36357](https://github.com/nimbusxr/axx/commit/3e3635784595d221f246fce7b14c2980140ee7ab))


### Bug Fixes

* **deps:** update google.golang.org/genproto digest to b142276 ([#38](https://github.com/nimbusxr/axx/issues/38)) ([d90646b](https://github.com/nimbusxr/axx/commit/d90646bbfc25b01f440e447f4c69b77966026fbb))
* **install:** install the newest release whose files are up ([ea323a3](https://github.com/nimbusxr/axx/commit/ea323a35116ac81eb63b890a8b79bb22bb1d9f78))
* **rest:** a form payload that is not a JSON object says what one must be ([3e36357](https://github.com/nimbusxr/axx/commit/3e3635784595d221f246fce7b14c2980140ee7ab))

## [0.1.3](https://github.com/nimbusxr/axx/compare/v0.1.2...v0.1.3) (2026-09-27)


### Features

* **fixtures:** axx fixtures explain says where a generated value comes from ([#33](https://github.com/nimbusxr/axx/issues/33)) ([42b1d64](https://github.com/nimbusxr/axx/commit/42b1d64f185fd6ef903c83cae150ba895774e110))
* **mcp:** failure_context reads the latest run and its only failure when given no run ID or location ([dc0be8c](https://github.com/nimbusxr/axx/commit/dc0be8cd20f7dcac4086a8fb53c272d4c27a6a29))
* **mock:** check mocked requests by their path and their query parameters ([#31](https://github.com/nimbusxr/axx/issues/31)) ([26d9004](https://github.com/nimbusxr/axx/commit/26d90044f3fcbd60a55c97e222e85a02f0d215ed))


### Bug Fixes

* `axx docs export` documents the project's packs, custom packs included, and says why when there are none ([2824768](https://github.com/nimbusxr/axx/commit/2824768ebc624bbf1298916df1e677cdbdfe0c09))
* **deps:** update go.opentelemetry.io/otel to v1.46.0 ([65cdb6c](https://github.com/nimbusxr/axx/commit/65cdb6c793b5f73edfc706560b1633637dfab44e))
* **lint:** `--mode` applies to the built-in feature checks too ([2824768](https://github.com/nimbusxr/axx/commit/2824768ebc624bbf1298916df1e677cdbdfe0c09))
* **mcp:** a server started before packs were added says to restart it ([2824768](https://github.com/nimbusxr/axx/commit/2824768ebc624bbf1298916df1e677cdbdfe0c09))
* **web-core:** a click that opens a new browser tab waits for it, so the next step acts on that tab ([65cdb6c](https://github.com/nimbusxr/axx/commit/65cdb6c793b5f73edfc706560b1633637dfab44e))
* **web-core:** Chromium smooths text in grayscale, so a page's screenshots do not change from run to run (Linux screenshots with subpixel text are taken again once) ([22ff42d](https://github.com/nimbusxr/axx/commit/22ff42db8baa9e865d8f9fe88134bc3571d70b29))

## [0.1.2](https://github.com/nimbusxr/axx/compare/v0.1.1...v0.1.2) (2026-09-27)


### Features

* failed cleanups are kept, REST ordinals are linted, payloads come from files, mocks check bodies ([#23](https://github.com/nimbusxr/axx/issues/23)) ([e028593](https://github.com/nimbusxr/axx/commit/e0285934aa0b51fb3c2bc4c212c5b2625d8003bc))

## [0.1.1](https://github.com/nimbusxr/axx/compare/v0.1.0...v0.1.1) (2026-09-27)


### Features

* axx init connects the agents a repository uses, with a test-data skill ([#18](https://github.com/nimbusxr/axx/issues/18)) ([0508986](https://github.com/nimbusxr/axx/commit/0508986f05be50ae75dff03ce7f979b76a5222ae))
* factory JSON Schemas can reference local schema files ([#12](https://github.com/nimbusxr/axx/issues/12)) ([13b52c7](https://github.com/nimbusxr/axx/commit/13b52c7f60ee4f7e30785f1ee1a972b40877f886))
* **fixtures:** identity values are unique per field name, or per namespace ([#20](https://github.com/nimbusxr/axx/issues/20)) ([67617d3](https://github.com/nimbusxr/axx/commit/67617d39820137c47d2662a54b4e3a38e3e4ac53))
* web and files packs, with Playwright's tools speaking steps ([#3](https://github.com/nimbusxr/axx/issues/3)) ([89c3bb7](https://github.com/nimbusxr/axx/commit/89c3bb7c7cd50ee7badca796ac24261233130f56))


### Bug Fixes

* a fixture reference sees the document its fixture generates ([#11](https://github.com/nimbusxr/axx/issues/11)) ([9107b97](https://github.com/nimbusxr/axx/commit/9107b971319c9098742455caa0e0b96b59c318f3))
* a project's build of axx says which axx and packs it holds ([#15](https://github.com/nimbusxr/axx/issues/15)) ([7880959](https://github.com/nimbusxr/axx/commit/7880959fc506b24c34b0b3265dada27a23b97c43))
* a REST request's Header() changes the request it belongs to ([#16](https://github.com/nimbusxr/axx/issues/16)) ([fe54d43](https://github.com/nimbusxr/axx/commit/fe54d4354e4f869dd4aa63e2390e6f239bfeb64a))
* adoption shares only what every file has, and declares the identities chosen ([#17](https://github.com/nimbusxr/axx/issues/17)) ([d7de380](https://github.com/nimbusxr/axx/commit/d7de380ca3b4afd1fd1dd7674f9467db06cae021))
* axx up works in a project with packs ([#10](https://github.com/nimbusxr/axx/issues/10)) ([a6081f0](https://github.com/nimbusxr/axx/commit/a6081f02bb3ea1e9c3c05ccc20ccce4bfb0ba788))
* fixtures check passes a fresh clone and catches a stale manifest ([#13](https://github.com/nimbusxr/axx/issues/13)) ([012f839](https://github.com/nimbusxr/axx/commit/012f839963afe392bacf065665e3a4e47f451e8f))
* **gcp-firestore:** a seed's unquoted YAML dates are timestamps ([#14](https://github.com/nimbusxr/axx/issues/14)) ([b970c0e](https://github.com/nimbusxr/axx/commit/b970c0edfe33b0d77a7582579ba8cc8b657841b8))
* **skills:** the test-data skill says how identity values are compared ([#22](https://github.com/nimbusxr/axx/issues/22)) ([9182dba](https://github.com/nimbusxr/axx/commit/9182dba1c63ca33d2d34448b5e94a81e065b5bac))
* web-coverage takes a step's counts before the next step can close a tab ([#6](https://github.com/nimbusxr/axx/issues/6)) ([7b64a95](https://github.com/nimbusxr/axx/commit/7b64a95ce7c144262e1d94d89c16a2a4c43c8a42))

## 0.1.0 (2026-09-25)


### Features

* init commit ([63bf642](https://github.com/nimbusxr/axx/commit/63bf642d25367fbb7c5a0d19c3f877b54fae4ba1))
