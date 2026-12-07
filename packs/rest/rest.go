// Package rest provides the REST steps: service registration, requests
// (method and path, headers, payloads from OpenAPI examples or an empty
// template, payload properties, form encoding), execution with OpenAPI
// validation of the request and the response, and response assertions.
//
// The value handling (JSONPath, type coercion, regular expressions) comes
// from internal/compat.
package rest

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
)

// Config is the packs.rest section of axx.yaml.
type Config struct {
	TLS TLSConfig `json:"tls,omitzero"`
	// OpenAPI holds the default validation levels. The engine merges the
	// top-level openapi section of axx.yaml in here; keys set under
	// packs.rest.openapi take precedence.
	OpenAPI OpenAPIConfig `json:"openapi,omitzero"`
}

// TLSConfig configures HTTPS.
type TLSConfig struct {
	// Verify is whether a host's TLS certificate is verified: it is unless
	// this is false, and a request to a host whose certificate does not verify
	// fails. false accepts a certificate whatever it is, as a service under
	// test with a certificate of its own needs.
	Verify *bool `json:"verify,omitempty"`
}

// OpenAPIConfig holds OpenAPI validation defaults.
type OpenAPIConfig struct {
	// Levels maps validation keys (e.g. validation.request.body) to ERROR
	// (or FAIL), WARN, INFO or IGNORE.
	Levels map[string]string `json:"levels,omitempty"`
}

const configSchema = `{
  "type": "object",
  "additionalProperties": false,
  "properties": {
    "tls": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "verify": {"type": "boolean", "description": "Verify TLS certificates (default true): a request to a host whose certificate does not verify fails. false accepts a certificate whatever it is, for a service under test with a certificate of its own."}
      }
    },
    "openapi": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "levels": {
          "type": "object",
          "description": "Validation key -> ERROR (or FAIL), WARN, INFO or IGNORE. Merged over the top-level openapi.levels.",
          "additionalProperties": {"type": "string", "enum": ["ERROR", "FAIL", "WARN", "INFO", "IGNORE"]}
        }
      }
    }
  }
}`

// settings are the run-wide REST resources: configuration, the shared HTTP
// client and the parsed OpenAPI specifications.
type settings struct {
	levels Levels
	client *http.Client
	specs  *specCache
}

// load returns the suite's REST settings, creating them on first use.
func load(s *core.Suite) (*settings, error) {
	return core.Cached(s, "rest.settings", func() (*settings, error) {
		var c Config
		if err := s.PackConfig("rest", &c); err != nil {
			return nil, err
		}
		levels, err := ParseLevels(c.OpenAPI.Levels)
		if err != nil {
			return nil, fmt.Errorf("openapi.levels: %w", err)
		}
		tr := http.DefaultTransport.(*http.Transport).Clone()
		// As many connections stay open to one service as to all: Go keeps
		// two for a host otherwise, and scenarios that run side by side
		// against one service then open a new one for nearly every request,
		// until the machine has no port left to open one from.
		tr.MaxIdleConnsPerHost = tr.MaxIdleConns
		// Certificates are verified unless packs.rest.tls.verify is false.
		verify := c.TLS.Verify == nil || *c.TLS.Verify
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: !verify} //nolint:gosec // only when axx.yaml says so, for a service under test with a certificate of its own
		s.OnClose(func(context.Context) error {
			tr.CloseIdleConnections()
			return nil
		})
		return &settings{
			levels: levels,
			client: &http.Client{Transport: tr, CheckRedirect: checkRedirect},
			specs:  &specCache{m: map[string]*specEntry{}},
		}, nil
	})
}

// checkRedirect follows redirects:
// GET and HEAD requests follow 301/302/303/307/308, other methods follow
// only 303 (as a GET); anything else returns the redirect response itself.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 100 {
		return fmt.Errorf("stopped after %d redirects", len(via))
	}
	switch via[0].Method {
	case http.MethodGet, http.MethodHead:
		return nil
	}
	if req.Response != nil && req.Response.StatusCode == http.StatusSeeOther {
		return nil
	}
	return http.ErrUseLastResponse
}

// Pack returns the REST pack.
func Pack() core.Pack { return pack{} }

type pack struct{}

var _ core.Initializer = pack{}

// Init validates the pack configuration before any scenario runs.
func (pack) Init(_ context.Context, s *core.Suite) error {
	_, err := load(s)
	return err
}

func (pack) Manifest() core.Manifest {
	return core.Manifest{
		Name:         "rest",
		Namespace:    "rest",
		Doc:          packDoc,
		ConfigSchema: json.RawMessage(configSchema),
		Params: []core.ParamType{{
			Name:     "service",
			Regexps:  []string{`([^\s]+)`},
			Doc:      "the name of a REST service the scenario registered",
			Examples: []string{"parcels"},
			Transform: func(sc *core.Scenario, name string, _ []*string) (any, error) {
				return stateKey.Of(sc).services.Get(name)
			},
		}, {
			Name:     "integer",
			Regexps:  []string{`-?(?:0|[1-9][0-9]*)`},
			Doc:      "an integer, in a step's text without quotes: `is 2500` says what `is '2500'` says",
			Examples: []string{"2500"},
		}},
		Steps: steps(),
	}
}

// Service is a REST service registered in a scenario.
type Service struct {
	Name string
	URL  string
	// OpenAPI is the specification's URL or file path ("" = no validation).
	OpenAPI string

	mu       sync.Mutex
	requests []*Request
	levels   Levels // scenario overrides of the configured levels
}

// Request is one request of a service, in the order the scenario added it.
type Request struct {
	Method   string
	Path     string
	MimeType string      // set by a payload step
	Payload  *string     // nil until a payload step runs
	parts    []part      // the files a multipart payload has as parts of its own
	header   http.Header // the headers it is sent with (Header)
	exchange *Exchange   // nil until executed
	token    string      // the token it is authorized with, by name
	signers  []signer    // how it is signed, when it is sent
}

// Exchange is an executed request and its response.
type Exchange struct {
	Method         string
	URL            string
	RequestHeader  http.Header
	RequestBody    []byte
	Status         int
	Header         http.Header
	Body           []byte
	Duration       time.Duration
	Issues         []Issue // OpenAPI findings that were not ignored
	validationPath string
	// requestParts is a multipart request's body for a person: each part in
	// a line, a file by its name, its media type and its size.
	requestParts string
}

type ScenarioContext struct {
	services *core.Services[*Service]

	mu   sync.Mutex
	last *lastExchange
}

type lastExchange struct {
	service string
	ex      *Exchange
}

var stateKey = core.NewStateKey("rest", func(sc *core.Scenario) *ScenarioContext {
	st := &ScenarioContext{services: core.NewServices[*Service]("Service", "").RegisteredBy("the {word} service with the following properties:")}
	sc.Describe("rest", func() any { return masked(sc, st.describe()) })
	return st
}, nil)

// request returns the request at index i (0-based).
func (svc *Service) request(i int) (*Request, error) {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	return svc.requestLocked(i)
}

func (svc *Service) requestLocked(i int) (*Request, error) {
	n := len(svc.requests)
	if n == 0 {
		return nil, fmt.Errorf("No request set for service %s", svc.Name) //nolint:staticcheck // user-facing message
	}
	if i < 0 || i >= n {
		return nil, fmt.Errorf("request %d is not set for service %s; the scenario added %d request(s)", i+1, svc.Name, n)
	}
	return svc.requests[i], nil
}

// requestOrAdd returns the request at index i, adding it when i is the next
// free index. Requests are append-only: the Nth ordered request can only be
// added after the (N-1)th.
func (svc *Service) requestOrAdd(i int) (*Request, error) {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	n := len(svc.requests)
	switch {
	case i >= 0 && i < n:
		return svc.requests[i], nil
	case i < 0:
		return nil, fmt.Errorf("Cannot add request at index %d for service %s because index cannot be negative", i, svc.Name) //nolint:staticcheck // user-facing message
	case i > n:
		return nil, fmt.Errorf("Cannot add request at index %d for service %s because the current number of requests is %d", i, svc.Name, n) //nolint:staticcheck // user-facing message
	}
	r := &Request{header: http.Header{}}
	svc.requests = append(svc.requests, r)
	return r, nil
}

// addHeader adds a request header. Content-Type and Accept replace an
// earlier value; other headers may repeat (RFC 9110 field lines).
func (r *Request) addHeader(name, value string) {
	switch h := r.Header(); http.CanonicalHeaderKey(name) {
	case "Content-Type", "Accept":
		h.Set(name, value)
	default:
		h.Add(name, value)
	}
}
