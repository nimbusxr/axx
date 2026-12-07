package rest

import "strings"

// packDoc is the pack's Markdown documentation.
var packDoc = buildDoc()

func buildDoc() string {
	var b strings.Builder
	b.WriteString(`Send HTTP requests to REST services, validate them against the services' OpenAPI specifications, and assert on the responses.

**Services.** Register services with ` + "`the <name> service with the following properties:`" + ` (` + "`url`" + `, optional ` + "`openapi`" + `). The first service registered in a scenario is the default one; the other steps name a service with ` + "`on <name>`" + `.

**Requests.** Each service keeps its requests in the order they are added: ` + "`a GET request to /path`" + ` adds the first (default) request and ` + "`a 2nd ordered POST request to /path`" + ` the second. Header, payload, execution and response steps address a request with ` + "`for 2nd ordered request`" + ` / ` + "`for 2nd ordered response`" + ` (default: the first); the payload property steps also take the ordinal first, as in ` + "`the 2nd ordered response payload property status is 'REGISTERED'`" + `. A request is executed once; its response stays available to every later step.

**Payloads.** A payload starts from an OpenAPI content example (the named one, or the first in document order; ` + "`externalValue`" + ` examples are read relative to the specification) or from an empty template ` + "`{}`" + `, and is edited with the payload property steps (JSONPath, typed values, ` + "`null`" + `/` + "`undefined`" + `). ` + "`application/x-www-form-urlencoded`" + ` payloads are sent form-encoded. A payload can also start from a file of the project, which is sent as it is with any media type: ` + "`text/plain`" + `, ` + "`application/xml`" + `, ` + "`text/csv`" + `. The payload property steps edit JSON and form payloads only.

**Uploads.** A ` + "`multipart/form-data`" + ` payload is a form whose fields are sent as parts. It starts from the empty template; ` + "`the request payload part file is an image/jpeg photos/crushed-corner.jpg resource`" + ` adds a file of the project as the part ` + "`file`" + `, with the media type the step says, whatever the file is, and the file's own name; the payload property steps set the form's text fields, each a part of its own. The parts are sent in the order the steps set them, and the request's ` + "`Content-Type`" + ` names the boundary between them.

**Execution.** Requests go through one HTTP client shared by the run (connections are reused and closed at the end), honor the step timeout, and verify TLS certificates: a request to a host whose certificate does not verify fails. A service under test often has a certificate of its own: ` + "`packs.rest.tls.verify: false`" + ` in axx.yaml accepts a certificate whatever it is. Without a Content-Type header a payload is sent with its payload step's media type.

**Redirects.** A GET or HEAD request follows redirects (301, 302, 303, 307 and 308); a request with another method follows only ` + "`303 See Other`" + `, with a GET, as a browser does after a form. A request that follows a redirect has the response it leads to: the response steps check that one, and the redirect responses, with their ` + "`Location`" + ` and ` + "`Set-Cookie`" + ` headers, are not kept. The other redirects of a POST, PUT, PATCH or DELETE (301, 302, 307 and 308) are its response: check the status and the ` + "`Location`" + ` header, and send the request it leads to as the next ordered request.

**Cookies.** The pack keeps no cookies: a ` + "`Set-Cookie`" + ` response header is never sent back, not even to where a redirect leads, so no request carries a cookie from another scenario. Send a cookie with the ` + "`Cookie`" + ` request header: it goes along when the request follows a redirect on the same host or to a subdomain of it.

**OpenAPI validation.** When a service has an ` + "`openapi`" + ` specification (OpenAPI 3.0 or 3.1, a URL or a file; parsed once per run), each executed request and its response are validated after sending. A ` + "`multipart/form-data`" + ` request body is validated as a JSON one is: its parts are the properties of the body's schema, and each part's media type one of those the body's ` + "`encoding`" + ` gives its property, where it gives one. Every finding has a key in the style of the swagger request validator (the one the WireMock extension uses), and a level:

- ` + "`ERROR`" + ` (alias ` + "`FAIL`" + `, the default for every key) fails the execute step, listing every error with its key;
- ` + "`WARN`" + ` and ` + "`INFO`" + ` are logged on the step;
- ` + "`IGNORE`" + ` drops the finding.

Levels come from ` + "`openapi.levels`" + ` in axx.yaml and are overridden per scenario with ` + "`the OpenAPI validation levels are:`" + `. A key also sets every more specific key (` + "`validation.request.body`" + ` covers ` + "`validation.request.body.schema.required`" + `); the most specific configured key wins. A key must be one of the keys below, or a prefix of them: any other, in the step or in axx.yaml, is an error that names the closest keys.

| Key | Reported when |
| --- | --- |
`)
	for _, k := range knownKeys {
		b.WriteString("| `" + k.key + "` | " + k.when + " |\n")
	}
	b.WriteString(`
Schema keywords use the draft-4 names: ` + "`const`" + ` is reported as ` + "`enum`" + `, ` + "`exclusiveMinimum`" + `/` + "`exclusiveMaximum`" + ` as ` + "`minimum`" + `/` + "`maximum`" + `, ` + "`unevaluatedProperties`" + ` as ` + "`additionalProperties`" + `. A schema failure that names no keyword is keyed ` + "`unknownError`" + ` (` + "`validation.request.body.schema.unknownError`" + `).

When a scenario fails, its failure context (` + "`rest`" + `) shows the last request and response (headers, bodies truncated to 2 KB) and the OpenAPI findings.
`)
	return b.String()
}
