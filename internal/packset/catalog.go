package packset

import "sort"

// Pack is a pack axx publishes: its name in axx-packs.yaml, the Go package
// that provides it, and the packs it builds on (loaded with it).
type Pack struct {
	Name     string
	Import   string
	Requires []string
	Summary  string
}

const packs = "github.com/nimbusxr/axx/packs/"

// Catalog lists the packs axx publishes. It names them only: a project's
// axx is built with the ones its axx-packs.yaml lists.
var Catalog = []Pack{
	{Name: "rest", Import: packs + "rest", Summary: "REST requests and responses, OpenAPI validation"},
	{Name: "mock", Import: packs + "mock", Summary: "WireMock services and their OpenAPI contracts"},
	{Name: "grpc", Import: packs + "grpc", Summary: "gRPC calls and server streams: status, answers, metadata, read with the services' protos or reflection"},
	{Name: "jsonrpc", Import: packs + "jsonrpc", Summary: "JSON-RPC 2.0 calls over HTTP: results and errors, checked against OpenRPC documents"},
	{Name: "graphql", Import: packs + "graphql", Summary: "GraphQL queries, mutations and subscriptions, of a federated graph or a subgraph, checked against the schema"},
	{Name: "mcp", Import: packs + "mcp", Summary: "MCP servers, over stdio or HTTP: their tools, checked against the tools' schemas, their resources and prompts"},
	{Name: "a2a", Import: packs + "a2a", Summary: "A2A agents: the messages sent and streamed to them, and the tasks they run, with their states and artifacts"},
	{Name: "sql", Import: packs + "sql", Summary: "SQL databases (PostgreSQL, MySQL, MariaDB, SQL Server, Oracle, Db2, H2, SQLite): seeds, selections, locks, triggers"},
	{Name: "mongo", Import: packs + "mongo", Summary: "MongoDB: seeds and selections"},
	{Name: "redis", Import: packs + "redis", Summary: "Redis and its forks (Valkey, Dragonfly, KeyDB, Garnet): seeds and keys"},
	{Name: "kafka", Import: packs + "kafka", Summary: "Kafka events, Avro and the Schema Registry"},
	{Name: "amqp", Import: packs + "amqp", Summary: "AMQP queues and exchanges: RabbitMQ, and AMQP 1.0 brokers such as Artemis"},
	{Name: "mqtt", Import: packs + "mqtt", Summary: "MQTT topics: the messages devices and services publish"},
	{Name: "nats", Import: packs + "nats", Summary: "NATS subjects and JetStream streams"},
	{Name: "logs", Import: packs + "logs", Summary: "the entries services log"},
	{Name: "files", Import: packs + "files", Summary: "the files services write to a folder"},
	{Name: "mail", Import: packs + "mail", Summary: "the emails services send, read from Mailpit, or over POP3 or IMAP"},
	{Name: "faults", Import: packs + "faults", Summary: "connections that go wrong, through Toxiproxy: cut off, slow, hanging, reset or closing early, for what services do then"},
	{Name: "otel", Import: packs + "otel", Summary: "what services report through OpenTelemetry, read from a real Collector: each scenario's own trace and logs, counters, histograms and gauges"},
	{Name: "cli", Import: packs + "cli", Summary: "commands: their exit codes and what they print"},
	{Name: "websocket", Import: packs + "websocket", Summary: "WebSocket connections: the messages sent and received, and how they close"},
	{Name: "sse", Import: packs + "sse", Summary: "server-sent event streams and the events they send"},
	{Name: "asyncapi", Import: packs + "asyncapi", Summary: "AsyncAPI contracts: the messages scenarios send and checks find, checked against them"},
	{Name: "coverage-core", Import: packs + "coverage/core", Summary: "the coverage of the system under test as the scenarios exercise it (axx run --coverage): one report of every measured service and web app, checked against minimums"},
	{Name: "coverage-go", Import: packs + "coverage/go", Requires: []string{"coverage-core"}, Summary: "the coverage of Go services, from their go build -cover builds, in a run with coverage"},
	{Name: "coverage-jvm", Import: packs + "coverage/jvm", Requires: []string{"coverage-core"}, Summary: "the coverage of JVM services (Kotlin, Java, Scala, Groovy), with JaCoCo, in a run with coverage"},
	{Name: "coverage-python", Import: packs + "coverage/python", Requires: []string{"coverage-core"}, Summary: "the coverage of Python services, with coverage.py, in a run with coverage"},
	{Name: "coverage-node", Import: packs + "coverage/node", Requires: []string{"coverage-core"}, Summary: "the coverage of Node.js services, from V8's own coverage through their source maps, in a run with coverage"},
	{Name: "demo", Import: packs + "demo", Requires: []string{"web-core"}, Summary: "a demo of a scenario: a film of what it did, with subtitles, of browsers and phones and, for what has no screen, a diagram of what was sent and seen"},
	{Name: "demo-studio", Import: packs + "demostudio", Requires: []string{"demo"}, Summary: "a studio for a demo: a page to watch a demo from its last run and change how it is told, each change written into its feature file"},
	{Name: "controls-core", Import: packs + "controls/core", Summary: "which of the controls a project is required to cover its scenarios prove: scenarios claim controls with tags, a report shows what covers each, and a check fails when a required one is not covered"},
	{Name: "controls-asvs", Import: packs + "controls/asvs", Requires: []string{"controls-core"}, Summary: "OWASP's Application Security Verification Standard 5.0 for controls-core: its requirements, claimed with @asvs:6.2.1, and its three levels as lists to require"},
	{Name: "controls-nist", Import: packs + "controls/nist", Requires: []string{"controls-core"}, Summary: "the controls of NIST SP 800-53, revision 5, for controls-core: claimed with @nist:IA-5, and @nist:IA-5.1 for an enhancement"},
	{Name: "controls-oscal", Import: packs + "controls/oscal", Requires: []string{"controls-core"}, Summary: "the report of controls-core as OSCAL assessment results, the format government programs and compliance tools read: axx controls report --format oscal"},
	{Name: "web-core", Import: packs + "web/core", Summary: "web apps in real browsers, driven by Playwright"},
	{Name: "web-screenshots", Import: packs + "web/screenshots", Requires: []string{"web-core"}, Summary: "pages that look as designed, compared with screenshots per platform"},
	{Name: "web-a11y", Import: packs + "web/a11y", Requires: []string{"web-core"}, Summary: "pages people can use whatever their abilities: axe-core audits and accessible structure"},
	{Name: "web-network", Import: packs + "web/network", Requires: []string{"web-core"}, Summary: "what pages fetch: failing, answered or slow requests, recordings, websocket messages"},
	{Name: "web-lighthouse", Import: packs + "web/lighthouse", Requires: []string{"web-core"}, Summary: "Lighthouse audits of pages: performance, accessibility, best practices and SEO scores, Core Web Vitals"},
	{Name: "web-coverage", Import: packs + "web/coverage", Requires: []string{"web-core", "coverage-core"}, Summary: "how much of the web apps' JavaScript the scenarios run: lcov and Istanbul reports, from Chromium"},
	{Name: "app-core", Import: packs + "app/core", Summary: "apps, used as people use them, whatever they run on: launched, their controls tapped or clicked and filled, what they show checked"},
	{Name: "mobile-core", Import: packs + "mobile/core", Requires: []string{"app-core"}, Summary: "native mobile apps, used as people use them: launched or opened with a deep link, their controls tapped and filled, what they show checked"},
	{Name: "mobile-android", Import: packs + "mobile/android", Requires: []string{"mobile-core"}, Summary: "Android apps on emulators and devices, through the UiAutomator2 server: a device of its own and a clean app for each scenario"},
	{Name: "mobile-ios", Import: packs + "mobile/ios", Requires: []string{"mobile-core"}, Summary: "iOS apps on simulators, through WebDriverAgent: a simulator of its own and a clean app for each scenario"},
	{Name: "desktop-core", Import: packs + "desktop/core", Requires: []string{"app-core"}, Summary: "desktop apps, used as people use them: launched, their controls clicked and filled, what they show checked"},
	{Name: "desktop-macos", Import: packs + "desktop/macos", Requires: []string{"desktop-core"}, Summary: "macOS apps, through AX: a clean app for each scenario"},
	{Name: "desktop-windows", Import: packs + "desktop/windows", Requires: []string{"desktop-core"}, Summary: "Windows apps, through UI Automation and the Java Access Bridge: a clean app for each scenario"},
	{Name: "desktop-linux", Import: packs + "desktop/linux", Requires: []string{"desktop-core"}, Summary: "Linux apps, through AT-SPI, in desktops of axx's own: a clean app for each scenario"},
	{Name: "models-core", Import: packs + "models/core", Summary: "stubs of the models apps and services run themselves: models of the real ones' contracts whose answers are their mappings"},
	{Name: "models-ios", Import: packs + "models/ios", Requires: []string{"models-core", "mobile-ios", "app-core"}, Summary: "prebuilt stubs for platform model calls in debug iOS Simulator apps"},
	{Name: "models-macos", Import: packs + "models/macos", Requires: []string{"models-core", "desktop-macos", "app-core"}, Summary: "prebuilt stubs for Apple's model calls in Mac apps' test builds"},
	{Name: "models-linux", Import: packs + "models/linux", Requires: []string{"models-core", "desktop-linux", "app-core"}, Summary: "stubs of the models Linux apps take from the system: Tesseract's language data and speech-dispatcher's voice"},
	{Name: "models-windows", Import: packs + "models/windows", Requires: []string{"models-core", "desktop-windows", "app-core"}, Summary: "stubs of the models Windows apps take from the system: SAPI's voice and the Windows AI APIs"},
	{Name: "models-android", Import: packs + "models/android", Requires: []string{"models-core", "mobile-android", "app-core"}, Summary: "prebuilt stubs for platform model calls in debuggable Android emulator apps"},
	{Name: "models-web", Import: packs + "models/web", Requires: []string{"models-core", "web-core", "app-core"}, Summary: "prebuilt stubs for browser model APIs, installed before application scripts"},
	{Name: "aws-core", Import: packs + "aws/core", Summary: "the AWS account the aws-* packs use"},
	{Name: "aws-s3", Import: packs + "aws/s3", Requires: []string{"aws-core"}, Summary: "S3 buckets and objects"},
	{Name: "aws-sqs", Import: packs + "aws/sqs", Requires: []string{"aws-core"}, Summary: "SQS queues"},
	{Name: "aws-sns", Import: packs + "aws/sns", Requires: []string{"aws-core"}, Summary: "SNS topics"},
	{Name: "aws-eventbridge", Import: packs + "aws/eventbridge", Requires: []string{"aws-core"}, Summary: "EventBridge buses"},
	{Name: "aws-dynamodb", Import: packs + "aws/dynamodb", Requires: []string{"aws-core"}, Summary: "DynamoDB tables"},
	{Name: "gcp-core", Import: packs + "gcp/core", Summary: "the Google Cloud project the gcp-* packs use"},
	{Name: "gcp-storage", Import: packs + "gcp/storage", Requires: []string{"gcp-core"}, Summary: "Cloud Storage buckets and objects"},
	{Name: "gcp-pubsub", Import: packs + "gcp/pubsub", Requires: []string{"gcp-core"}, Summary: "Pub/Sub topics"},
	{Name: "gcp-bigquery", Import: packs + "gcp/bigquery", Requires: []string{"gcp-core"}, Summary: "BigQuery tables"},
	{Name: "gcp-firestore", Import: packs + "gcp/firestore", Requires: []string{"gcp-core"}, Summary: "Firestore documents"},
	{Name: "azure-blob", Import: packs + "azure/blob", Summary: "Blob Storage containers and blobs"},
	{Name: "azure-servicebus", Import: packs + "azure/servicebus", Summary: "Service Bus queues and topics"},
}

// Lookup returns a published pack by name.
func Lookup(name string) (Pack, bool) {
	for _, p := range Catalog {
		if p.Name == name {
			return p, true
		}
	}
	return Pack{}, false
}

// Names lists the published packs' names, sorted.
func Names() []string {
	out := make([]string, 0, len(Catalog))
	for _, p := range Catalog {
		out = append(out, p.Name)
	}
	sort.Strings(out)
	return out
}

// WithRequired returns the entries with the published packs they require
// added before them, once each.
func WithRequired(entries []Entry) []Entry {
	seen := map[string]bool{}
	var out []Entry
	var add func(e Entry)
	add = func(e Entry) {
		if seen[e.Key()] {
			return
		}
		seen[e.Key()] = true
		if e.Kind == Published {
			if p, ok := Lookup(e.Name); ok {
				for _, r := range p.Requires {
					// A pack only a local one builds on is local too: the
					// packs come before the local ones, so a pack both need
					// is first seen as a pack's.
					add(Entry{Raw: r, Kind: Published, Name: r, LocalOnly: e.LocalOnly})
				}
			}
		}
		out = append(out, e)
	}
	for _, e := range entries {
		add(e)
	}
	return out
}
