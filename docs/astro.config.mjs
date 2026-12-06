// @ts-check
import { fileURLToPath } from 'node:url';
import { satteri } from '@astrojs/markdown-satteri';
import starlight from '@astrojs/starlight';
import { ExpressiveCodeTheme } from '@astrojs/starlight/expressive-code';
import { defineConfig } from 'astro/config';
import starlightLinksValidator from 'starlight-links-validator';
import starlightLlmsTxt from 'starlight-llms-txt';
import { axxConsole } from './src/lib/axx-console.mjs';
import { axxGherkinSteps } from './src/lib/axx-gherkin.mjs';
import { aliases, pageSlugs } from './src/lib/aliases.mjs';
import { docsBuild, siteBase } from './src/lib/site-base.mjs';
import { stepParams } from './src/lib/step-params.mjs';
import { stepTokensPlugin } from './src/lib/step-tokens-plugin.mjs';
import { poseEditor } from './scripts/pose-editor.mjs';

const site = 'https://axx.nimbusxr.us';

/** Chrome's WebMCP origin trial (feature WebMCP, https://nimbusxr.us and subdomains, until 2027-03-30). */
const webmcpTrialToken =
	'Au6+vW+zV403Rr8nG3rt7t4kt0d4TKhCO//DVEhDvH2tcoxBvC/HCQ7Bk5aJRg6KMMKAdc82K1Eux4vwRQl1SQ0AAABeeyJvcmlnaW4iOiJodHRwczovL25pbWJ1c3hyLnVzOjQ0MyIsImZlYXR1cmUiOiJXZWJNQ1AiLCJleHBpcnkiOjE4MDYzNjQ4MDAsImlzU3ViZG9tYWluIjp0cnVlfQ==';

// The latest release's docs, at the root, or main's, at /next/ (src/lib/site-base.mjs).
const build = docsBuild();
/** A site-absolute path below the base. */
const at = (path) => build.base.replace(/\/$/, '') + path;

/** Where the parameter values of the docs' steps are (scripts/step-tokens.mjs). */
const stepTokens = fileURLToPath(new URL('./src/lib/_gen/step-tokens.json', import.meta.url));

/** The sidebar entries of the reference pages of packs. */
const packsOf = (names) => names.map((name) => `references/packs/${name}`);

// The packs' pages were the steps' until the packs had settings and tools of
// their own: the addresses published then lead to the packs' (web is web-core now).
const movedPacks = [
	'rest', 'mock', 'sql', 'mongo', 'kafka', 'logs', 'files', 'web',
	'aws-core', 'aws-s3', 'aws-sqs', 'aws-sns', 'aws-eventbridge', 'aws-dynamodb',
	'gcp-core', 'gcp-storage', 'gcp-pubsub', 'gcp-bigquery', 'gcp-firestore',
	'azure-blob', 'azure-servicebus',
];

export default defineConfig({
	site,
	base: build.base,
	trailingSlash: 'ignore',
	// Astro puts a redirect below the base, but not where it leads. The aliases are
	// where agents look for pages (/packs/rest, /reference/..., /guides/mongodb).
	redirects: {
		...Object.fromEntries(movedPacks.map((name) => [`/references/steps/${name}`, at(`/references/packs/${name === 'web' ? 'web-core' : name}`)])),
		...Object.fromEntries([...aliases(pageSlugs(fileURLToPath(new URL('./src/content/docs/', import.meta.url))))].map(([alias, slug]) => [`/${alias}`, at(slug === 'index' ? '/' : `/${slug}/`)])),
	},
	vite: { plugins: [poseEditor()], define: { __AXX_DOCS__: JSON.stringify(build) } },
	markdown: { processor: satteri({ mdastPlugins: [stepParams(stepTokens), siteBase(build.base)] }) },
	integrations: [
		starlight({
			title: 'axx',
			description:
				'Axx is an open-source black-box acceptance testing framework for agentic software factories. Verify running systems across APIs, events, data, native apps, and AI.',
			favicon: '/favicon.svg',
			social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/nimbusxr/axx' }],
			editLink: { baseUrl: 'https://github.com/nimbusxr/axx/edit/main/docs/' },
			customCss: ['./src/styles/custom.css'],
			components: {
				Header: './src/components/Header.astro',
				Hero: './src/components/Hero.astro',
				Footer: './src/components/Footer.astro',
				PageTitle: './src/components/PageTitle.astro',
				ThemeProvider: './src/components/ThemeProvider.astro',
				ThemeSelect: './src/components/ThemeSelect.astro',
			},
			expressiveCode: {
				useDarkModeMediaQuery: false,
				// The data of steps: parameter values in each theme's variable.parameter color, the names of a
				// table in its property-name color, and a table's pipes in its punctuation color.
				plugins: [
					stepTokensPlugin(stepTokens, [
						{ value: '#dba071', name: '#78b7ed', punctuation: '#85858d' },
						{ value: '#893506', name: '#004ca4', punctuation: '#62626c' },
					]),
				],
				shiki: {
					langs: [axxConsole, axxGherkinSteps],
					langAlias: { console: 'axx-console' },
				},
				themes: [new ExpressiveCodeTheme({
					name: 'axx-obsidian',
					type: 'dark',
					colors: {
						'editor.background': '#0b0b0c',
						'editor.foreground': '#a7a7ae',
						'editor.selectionBackground': '#29292f',
						'editorError.foreground': '#e48a8a',
						'editorWarning.foreground': '#e0b267',
						'editorInfo.foreground': '#78b7ed',
						'terminal.ansiRed': '#e48a8a',
						'terminal.ansiGreen': '#7bc792',
						'terminal.ansiYellow': '#e0b267',
						'terminal.ansiBlue': '#78b7ed',
						'terminal.ansiMagenta': '#bc9aeb',
						'terminal.ansiCyan': '#67c5ba',
						'terminal.ansiBlack': '#29292c',
						'terminal.ansiWhite': '#a7a7ae',
						'terminal.ansiBrightBlack': '#75757e',
						'terminal.ansiBrightRed': '#eba2a2',
						'terminal.ansiBrightGreen': '#98d4a9',
						'terminal.ansiBrightYellow': '#edc385',
						'terminal.ansiBrightBlue': '#96c5ee',
						'terminal.ansiBrightMagenta': '#cbb0f2',
						'terminal.ansiBrightCyan': '#8ed8ce',
						'terminal.ansiBrightWhite': '#b8b8bd',
					},
					tokenColors: [
						{ scope: ['comment'], settings: { foreground: '#75757e' } },
						{ scope: ['keyword', 'storage'], settings: { foreground: '#bc9aeb' } },
						{ scope: ['string'], settings: { foreground: '#a4c879' } },
						{ scope: ['constant'], settings: { foreground: '#e0b267' } },
						{ scope: ['entity', 'support.function'], settings: { foreground: '#78b7ed' } },
						{ scope: ['entity.name.type', 'support.type', 'support.class'], settings: { foreground: '#67c5ba' } },
						{ scope: ['variable.parameter', 'variable.other.constant'], settings: { foreground: '#dba071' } },
						{ scope: ['support.type.property-name', 'entity.name.tag', 'string.unquoted.plain.out.yaml'], settings: { foreground: '#78b7ed' } },
						{ scope: ['punctuation'], settings: { foreground: '#85858d' } },
						{ scope: ['markup.inserted'], settings: { foreground: '#7bc792' } },
						{ scope: ['markup.deleted', 'invalid'], settings: { foreground: '#e48a8a' } },
						{ scope: ['markup.warning'], settings: { foreground: '#e0b267' } },
					],
				}), new ExpressiveCodeTheme({
					name: 'axx-graphite',
					type: 'light',
					colors: {
						'editor.background': '#d4d4d8',
						'editor.foreground': '#34343b',
						'editor.selectionBackground': '#bdbdc6',
						'editorError.foreground': '#981c34',
						'editorWarning.foreground': '#774100',
						'editorInfo.foreground': '#004ca4',
						'terminal.ansiRed': '#981c34',
						'terminal.ansiGreen': '#005b29',
						'terminal.ansiYellow': '#774100',
						'terminal.ansiBlue': '#004ca4',
						'terminal.ansiMagenta': '#6f23b0',
						'terminal.ansiCyan': '#005955',
						'terminal.ansiBlack': '#b9b9c0',
						'terminal.ansiWhite': '#34343b',
						'terminal.ansiBrightBlack': '#5c5c66',
						'terminal.ansiBrightRed': '#88162d',
						'terminal.ansiBrightGreen': '#005125',
						'terminal.ansiBrightYellow': '#693900',
						'terminal.ansiBrightBlue': '#004294',
						'terminal.ansiBrightMagenta': '#641ba1',
						'terminal.ansiBrightCyan': '#004e4b',
						'terminal.ansiBrightWhite': '#29292f',
					},
					tokenColors: [
						{ scope: ['comment'], settings: { foreground: '#5c5c66' } },
						{ scope: ['keyword', 'storage'], settings: { foreground: '#6f23b0' } },
						{ scope: ['string'], settings: { foreground: '#2d580b' } },
						{ scope: ['constant'], settings: { foreground: '#774100' } },
						{ scope: ['entity', 'support.function'], settings: { foreground: '#004ca4' } },
						{ scope: ['entity.name.type', 'support.type', 'support.class'], settings: { foreground: '#005955' } },
						{ scope: ['variable.parameter', 'variable.other.constant'], settings: { foreground: '#893506' } },
						{ scope: ['support.type.property-name', 'entity.name.tag', 'string.unquoted.plain.out.yaml'], settings: { foreground: '#004ca4' } },
						{ scope: ['punctuation'], settings: { foreground: '#62626c' } },
						{ scope: ['markup.inserted'], settings: { foreground: '#005b29' } },
						{ scope: ['markup.deleted', 'invalid'], settings: { foreground: '#981c34' } },
						{ scope: ['markup.warning'], settings: { foreground: '#774100' } },
					],
				})],
				styleOverrides: {
					codeBackground: ['#0b0b0c', '#d4d4d8'],
					borderColor: ['#262628', '#b9b9c0'],
					borderRadius: '0.75rem',
					codeFontSize: '0.8125rem',
					textMarkers: {
						markBackground: ['#78b7ed14', '#004ca422'],
						markBorderColor: ['#78b7ed55', '#004ca477'],
						insBackground: ['#7bc79214', '#005b2922'],
						insBorderColor: ['#7bc79255', '#005b2977'],
						insDiffIndicatorColor: ['#7bc792', '#005b29'],
						delBackground: ['#e48a8a14', '#981c3422'],
						delBorderColor: ['#e48a8a55', '#981c3477'],
						delDiffIndicatorColor: ['#e48a8a', '#981c34'],
					},
					frames: {
						editorActiveTabBackground: ['#141415', '#ceced3'],
						editorActiveTabForeground: ['#aaaab1', '#424249'],
						editorTabBarBackground: ['#101011', '#c9c9cf'],
						terminalBackground: ['#0b0b0c', '#d4d4d8'],
						terminalTitlebarBackground: ['#141415', '#ceced3'],
						terminalTitlebarForeground: ['#aaaab1', '#424249'],
						tooltipSuccessBackground: ['#131c17', '#c3dec9'],
						tooltipSuccessForeground: ['#98d4a9', '#005125'],
					},
				},
			},
			routeMiddleware: './src/route-data.ts',
			head: [
				{ tag: 'meta', attrs: { name: 'theme-color', content: '#080808' } },
				{ tag: 'meta', attrs: { name: 'color-scheme', content: 'dark light' } },
				{ tag: 'link', attrs: { rel: 'preload', href: at('/fonts/inter-latin.woff'), as: 'font', type: 'font/woff', crossorigin: 'anonymous' } },
				{
					tag: 'link',
					attrs: { rel: 'alternate', type: 'text/plain', title: 'llms.txt', href: at('/llms.txt') },
				},
				// The docs' tools for agents that browse them, through WebMCP (public/webmcp.js),
				// which Chrome offers in an origin trial: its token, for https://nimbusxr.us and
				// its subdomains, expires on 2027-03-30 (renew it at
				// https://developer.chrome.com/origintrials before then).
				{ tag: 'meta', attrs: { 'http-equiv': 'origin-trial', content: webmcpTrialToken } },
				{ tag: 'script', attrs: { type: 'module', src: at('/webmcp.js') } },
				// Main's docs are a preview: search engines keep to the release's.
				...(build.channel === 'next' ? [{ tag: 'meta', attrs: { name: 'robots', content: 'noindex' } }] : []),
			],
			sidebar: [
				{
					label: 'Tutorials',
					items: ['tutorials/quickstart', 'tutorials/first-suite', 'tutorials/with-an-agent'],
				},
				{
					label: 'Guides',
					items: [
						{ label: 'Set up', items: ['guides/install', 'guides/use-mirrors', 'guides/read-docs-offline', 'guides/set-up-your-editor', 'guides/configure-services', 'guides/run-hooks', 'guides/organize-by-feature', 'guides/manage-services', 'guides/run-beside-your-stack', 'guides/run-in-ci', 'guides/set-up-agents', 'guides/run-from-a-sandbox'] },
						{ label: 'Test', items: ['guides/send-rest-requests', 'guides/validate-openapi', 'guides/mock-dependencies', 'guides/webhooks-and-tokens', 'guides/test-grpc', 'guides/test-jsonrpc', 'guides/test-graphql', 'guides/test-ai-features', 'guides/stub-embedded-models', 'guides/test-mcp', 'guides/test-a2a', 'guides/seed-and-query-sql', 'guides/seed-mongodb', 'guides/test-redis', 'guides/test-kafka-avro', 'guides/test-message-brokers', 'guides/test-websockets', 'guides/test-event-streams', 'guides/validate-asyncapi', 'guides/check-logs', 'guides/check-files', 'guides/check-emails', 'guides/break-connections', 'guides/check-telemetry', 'guides/run-commands', 'guides/test-cloud-services', 'guides/use-packs', 'guides/write-custom-steps', 'guides/write-a-controls-pack'] },
						{ label: 'Web apps', items: ['guides/test-web-apps', 'guides/web-pages', 'guides/web-checks', 'guides/web-sign-in', 'guides/web-screenshots', 'guides/web-accessibility', 'guides/web-network', 'guides/web-lighthouse', 'guides/web-coverage', 'guides/watch-web-browsers'] },
						{ label: 'Mobile apps', items: ['guides/test-mobile-apps'] },
						{ label: 'Desktop apps', items: ['guides/test-desktop-apps'] },
						{ label: 'Test data', items: ['guides/fixture-factories', 'guides/isolate-test-data', 'guides/keep-values'] },
						{ label: 'Run and diagnose', items: ['guides/parallel-runs', 'guides/tags-and-filtering', 'guides/watch-runs', 'guides/make-a-demo', 'guides/build-demo-scenes', 'guides/reports', 'guides/measure-coverage', 'guides/prove-controls', 'guides/debug-failures', 'guides/clean-up'] },
					],
				},
				{
					label: 'References',
					items: [
						// Packs, steps, the command line and the codes are generated (scripts/gen.mjs).
						// Each command's page is linked from the command line overview.
						{
							label: 'Packs',
							items: [
								'references/packs/core',
								'references/packs/rest',
								'references/packs/mock',
								'references/packs/grpc',
								'references/packs/jsonrpc',
								'references/packs/graphql',
								'references/packs/mcp',
								'references/packs/a2a',
								'references/packs/sql',
								'references/packs/mongo',
								'references/packs/redis',
								'references/packs/kafka',
								'references/packs/amqp',
								'references/packs/mqtt',
								'references/packs/nats',
								'references/packs/logs',
								'references/packs/files',
								'references/packs/mail',
								'references/packs/faults',
								'references/packs/otel',
								'references/packs/cli',
								'references/packs/websocket',
								'references/packs/sse',
								'references/packs/asyncapi',
								// A group's packs, its core first: the pack the others build on, as the
								// core is the one every pack builds on.
								{
									label: 'Web',
									collapsed: true,
									items: packsOf(['web-core', 'web-screenshots', 'web-a11y', 'web-network', 'web-lighthouse', 'web-coverage']),
								},
								{
									label: 'Apps',
									collapsed: true,
									items: [
										...packsOf(['app-core']),
										{ label: 'Mobile', collapsed: true, items: packsOf(['mobile-core', 'mobile-android', 'mobile-ios']) },
										{ label: 'Desktop', collapsed: true, items: packsOf(['desktop-core', 'desktop-macos', 'desktop-windows', 'desktop-linux']) },
									],
								},
								{
									label: 'Coverage',
									collapsed: true,
									items: packsOf(['coverage-core', 'coverage-jvm', 'coverage-go', 'coverage-python', 'coverage-node']),
								},
								{
									label: 'Controls',
									collapsed: true,
									items: packsOf(['controls-core', 'controls-asvs', 'controls-nist', 'controls-oscal']),
								},
								{
									label: 'Demos',
									collapsed: true,
									items: packsOf(['demo', 'demo-studio']),
								},
								{
									label: 'Models',
									collapsed: true,
									items: packsOf(['models-core', 'models-ios', 'models-macos', 'models-linux', 'models-windows', 'models-android', 'models-web']),
								},
								{
									label: 'AWS',
									collapsed: true,
									items: packsOf(['aws-core', 'aws-s3', 'aws-sqs', 'aws-sns', 'aws-eventbridge', 'aws-dynamodb']),
								},
								{
									label: 'Google Cloud',
									collapsed: true,
									items: packsOf(['gcp-core', 'gcp-storage', 'gcp-pubsub', 'gcp-bigquery', 'gcp-firestore']),
								},
								{
									label: 'Azure',
									collapsed: true,
									items: packsOf(['azure-blob', 'azure-servicebus']),
								},
							],
						},
						{
							label: 'Steps',
							items: ['references/steps', 'references/step-index'],
						},
						'references/config',
						{ label: 'Command line', slug: 'references/cli' },
						'references/json-output',
						'references/error-codes',
					],
				},
				{
					label: 'Explanations',
					items: [
						'explanations/why-axx',
						'explanations/how-axx-works',
						'explanations/black-box-testing',
						'explanations/scenario-isolation',
						'explanations/step-design',
						'explanations/web-browsers',
						'explanations/openapi-contract',
						'explanations/axx-for-agents',
						'explanations/agent-evals',
						'explanations/faq',
						'explanations/stability',
						'explanations/deprecation-policy',
						'explanations/security',
						'explanations/roadmap',
						'explanations/adrs',
					],
				},
			],
			plugins: [
				starlightLinksValidator({
					// Files served from public/ (schemas, skills, llms.txt) are not pages. And the
					// home page's hero links, which are relative to it to be right in the release's
					// docs and in main's (/next/): front matter is not rebased.
					exclude: [
						'/schemas/**', '/skills/**', '/.well-known/**', '/webmcp.js', '/llms.txt', '/llms-full.txt', '/llms-small.txt', '/**/*.md', '/index.md',
						'tutorials/quickstart/', 'explanations/why-axx/', 'references/step-index/',
					],
				}),
				starlightLlmsTxt({
					projectName: 'Axx',
					description:
						'Axx (github.com/nimbusxr/axx, "axxeptance") is an open-source acceptance testing framework, the behavioral verification layer for agentic software factories: it verifies running systems black-box, against executable acceptance criteria written in Gherkin, across APIs, events, data, native apps and AI.',
					details: [
						'- With axx installed, axx answers for itself, offline and for its version, in less than these pages take: `axx --help` (the workflow), `axx pack list` and `axx pack show <name>` (the packs and what each reaches), `axx steps` (every step of the project\'s packs), `axx steps show <id>` and `axx steps search "<words>"` (a step\'s documentation, and the steps that fit), `axx explain <code>` (an error). Prefer them to this site.',
						'- Every page is also available as Markdown: append `.md` to its path (for example `https://axx.nimbusxr.us/tutorials/quickstart.md`); a pack page\'s is its short form, `<page>.full.md` all of it.',
						'- Never invent step text. Search the step index (`/references/step-index/`) or run `axx steps search "<intent>"`, then validate with `axx validate`.',
						'- Agent skills: `/.well-known/agent-skills/index.json`. JSON Schema for axx.yaml: `/schemas/v0/axx.schema.json`.',
						'- Axx is pre-release (v0.x): interfaces may change before v1.0.0.',
					].join('\n'),
					customSets: [
						{ label: 'Tutorials', paths: ['tutorials/**'], description: 'quickstart, a first suite, and testing with a coding agent' },
						{ label: 'Guides', paths: ['guides/**'], description: 'task guides: services, CI, REST requests (redirects, cookies), webhooks and tokens (signatures, JWT, OAuth 2.0), OpenAPI, mocks, AI features (mocked models), MCP servers, A2A agents, SQL, MongoDB, Redis, Kafka, AMQP, MQTT, NATS, WebSockets, server-sent events, logs, files, emails, connections that fail, OpenTelemetry traces and metrics, commands, web apps in real browsers (pages, checks, sign-in, screenshots, accessibility, network, Lighthouse, coverage, watching and traces), coverage of the services under test (JVM, Go, Python, Node.js, lcov and Cobertura; minimums), Android apps on emulators (Appium, deep links, a device and a clean app per scenario), cloud services (AWS, Google Cloud, Azure), test data, packs, custom steps, debugging, agents' },
						{ label: 'References', paths: ['references/**'], description: 'generated reference of the packs (settings, steps, agent tools), the steps\' grammar, the CLI and error codes, axx.yaml, JSON output and exit codes' },
						{ label: 'Explanations', paths: ['explanations/**'], description: 'why Axx, how it works: black-box testing, isolation, step design, web browsers, OpenAPI, agents' },
					],
					promote: ['index*', 'explanations/why-axx', 'tutorials/**'],
					demote: ['explanations/{faq,roadmap,adrs}'],
					exclude: ['references/cli/**', 'references/error-codes', 'explanations/{roadmap,adrs}'],
				}),
			],
		}),
	],
});
