package mock

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What a mocked service's WireMock received since the run started is read
// as the run goes. WireMock keeps every request it received in a log, the
// journal, and gives it whole: a run that read it whole for every step that
// looks at it would read more with each scenario, until the answer is too
// large to read at all. So each reading asks WireMock for the newest
// requests only, down to the newest one of the reading before, and adds
// them to what the run has: a step reads what is new, however many requests
// the run has made.
//
// The log is in the order WireMock answered the requests, newest first
// (WireMock 3's InMemoryRequestJournalStore), and a request is dated by
// when it arrived: one that took long to answer stands above requests dated
// after it. So a reading goes by an entry's place in the log, never by its
// date: asking for what is dated after the newest request read would miss
// the one answered late.

// CodeTooLarge is the error code of an answer of WireMock's admin API that
// is larger than the most axx reads.
const CodeTooLarge = "AXX-E0311"

// defaultMost is the most of an answer of WireMock's admin API that axx
// reads where packs.mock.maxRequestLog does not say: 64 MB.
const defaultMost = 64 << 20

// TooLargeError is an answer of WireMock's admin API that is larger than
// the most axx reads. It says so, with the code: an answer cut short would
// read as no JSON, and say nothing of why.
type TooLargeError struct {
	// Service is the mocked service's name, where the client has one, and
	// Base its WireMock; Path is what was asked of it.
	Service, Base, Path string
	// Size is how many bytes the answer is, 0 where WireMock did not say,
	// and Most the most of one that axx reads.
	Size, Most int64
}

func (e *TooLargeError) Error() string {
	path, _, _ := strings.Cut(e.Path, "?")
	whose := "the WireMock at " + e.Base
	if e.Service != "" {
		whose = "the mocked " + e.Service + " service's WireMock at " + e.Base
	}
	size := "is"
	if e.Size > e.Most {
		size = "is " + megabytes(e.Size) + ","
	}
	// The log is read a part at a time, so its answer is what came since
	// the last look; a search's is all it found, of earlier runs too.
	what := "the requests a step's search found in its log, with their bodies. A WireMock that outlives a run keeps the requests of earlier " +
		"runs, and a search finds those too: empty its log as the run starts (DELETE /__admin/requests), or start it with the run"
	if path == "/__admin/requests" {
		what = "the requests it received since axx last read its log, with their bodies and the bodies of its answers"
	}
	return fmt.Sprintf("the answer of %s to %s %s larger than the %s axx reads of one. It has %s. "+
		"packs.mock.maxRequestLog in axx.yaml sets how much axx reads, in bytes [%s]", whose, path, size, megabytes(e.Most), what, CodeTooLarge)
}

// megabytes writes a number of bytes in megabytes: whole where it is.
func megabytes(n int64) string {
	if n%(1<<20) == 0 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// answered counts the bytes read of an answer.
type answered struct {
	r io.Reader
	n int64
}

func (c *answered) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// read asks WireMock's admin API and has decode read the answer as it
// comes, never holding it whole. An answer larger than the most axx reads
// is a TooLargeError.
func (c *client) read(ctx context.Context, method, path string, body io.Reader, decode func(*json.Decoder) error) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach WireMock admin API at %s: %w", c.base, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return fmt.Errorf("WireMock admin API %s returned %d: %s", path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if decode == nil {
		return nil
	}
	most := c.most
	if most <= 0 {
		most = defaultMost
	}
	large := &TooLargeError{Service: c.name, Base: c.base, Path: path, Size: max(resp.ContentLength, 0), Most: most}
	if large.Size > most {
		return large
	}
	// One byte past the most: an answer that has it is too large.
	answer := &answered{r: io.LimitReader(resp.Body, most+1)}
	err = decode(json.NewDecoder(answer))
	if answer.n > most {
		return large
	}
	if err != nil {
		return fmt.Errorf("unexpected WireMock admin API response from %s: %w", path, err)
	}
	return nil
}

// sinceLayout is WireMock's own way to write a moment, for its log's since.
const sinceLayout = "2006-01-02T15:04:05.000Z"

// events asks WireMock for the requests it logged that are dated after the
// run's start (GET /__admin/requests), the limit newest of them where limit
// is not 0, and gives them newest first, as WireMock lists them, read one
// at a time. total is how many requests its log holds in all.
func events[E any](ctx context.Context, c *client, start time.Time, limit int) (page []E, total int, err error) {
	q := url.Values{"since": {start.UTC().Format(sinceLayout)}}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	err = c.read(ctx, http.MethodGet, "/__admin/requests?"+q.Encode(), nil, func(dec *json.Decoder) error {
		if err := expect(dec, json.Delim('{')); err != nil {
			return err
		}
		for dec.More() {
			name, err := dec.Token()
			if err != nil {
				return err
			}
			switch name {
			case "requests":
				if err := expect(dec, json.Delim('[')); err != nil {
					return err
				}
				for dec.More() {
					var e E
					if err := dec.Decode(&e); err != nil {
						return err
					}
					page = append(page, e)
				}
				if err := expect(dec, json.Delim(']')); err != nil {
					return err
				}
			case "meta":
				var meta struct {
					Total int `json:"total"`
				}
				if err := dec.Decode(&meta); err != nil {
					return err
				}
				total = meta.Total
			default:
				var skipped json.RawMessage
				if err := dec.Decode(&skipped); err != nil {
					return err
				}
			}
		}
		return expect(dec, json.Delim('}'))
	})
	return page, total, err
}

func expect(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != want {
		return fmt.Errorf("%v where %v is expected", tok, want)
	}
	return nil
}

// place is how far a log was read.
type place struct {
	// start is the run's start: nothing dated before it is the run's.
	start time.Time
	// top is the newest request read, by its ID: the log lists it first
	// until WireMock answers another. It is "" before the first reading.
	top string
	// total is how many requests the log held at the last reading.
	total int
	// seen are the requests read, by their IDs.
	seen map[string]struct{}
}

// newer reads the requests a WireMock logged since the last reading, and
// gives them oldest first. The first reading has all of the run's. Any
// other asks for the newest request alone, which most times is the one read
// last: nothing is new. Where it is another, it asks for as many as the log
// has grown by, and for more until the one read last is among them: what
// stands above it is new.
func newer[E any](ctx context.Context, c *client, p *place, id func(*E) string) ([]E, error) {
	limit := 0
	if p.top != "" {
		limit = 1
	}
	for {
		page, total, err := events[E](ctx, c, p.start, limit)
		if err != nil {
			return nil, err
		}
		above := len(page)
		for i := range page {
			if p.top != "" && id(&page[i]) == p.top {
				above = i
				break
			}
		}
		if above == len(page) && limit > 0 && len(page) >= limit {
			// The one read last is further down: the log grew by more than
			// was asked for. As many as it grew by, and the one read last;
			// or, where that was asked for already (a log that drops its
			// oldest requests holds no more than before), four times as many.
			grown := total - p.total + 1
			if grown <= limit {
				grown = limit * 4
			}
			limit = grown
			continue
		}
		// What stands above the one read last; or, where it is not in the
		// log (the first reading, or a log emptied since), all of the log
		// that was not read.
		if p.seen == nil {
			p.seen = map[string]struct{}{}
		}
		out := make([]E, 0, above)
		for i := above - 1; i >= 0; i-- {
			k := id(&page[i])
			if _, was := p.seen[k]; was {
				continue
			}
			p.seen[k] = struct{}{}
			out = append(out, page[i])
		}
		p.top, p.total = "", total
		if len(page) > 0 {
			p.top = id(&page[0])
		}
		return out, nil
	}
}

// servedLog is the requests of the run that a WireMock's extension checked
// against the mocked service's contract, with its record of each, read as
// the run goes.
type servedLog struct {
	mu sync.Mutex
	at place
	// all are the requests with a record, in the order WireMock answered
	// them, and by their places in it by method and URL.
	all []served
	by  map[string][]int
}

// servedEvent is a request of WireMock's log as the contract checks read
// it: without its body, which they do not look at.
type servedEvent struct {
	ID      string `json:"id"`
	Request struct {
		Method string `json:"method"`
		URL    string `json:"url"`
	} `json:"request"`
	SubEvents []struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	} `json:"subEvents"`
}

// read reads what the WireMock received since the last reading, and gives
// every request of the run so far that has a record, oldest first: a slice
// the log only adds to, so safe to read.
func (l *servedLog) read(ctx context.Context, c *client) ([]served, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.more(ctx, c); err != nil {
		return nil, err
	}
	return l.all[:len(l.all):len(l.all)], nil
}

func (l *servedLog) more(ctx context.Context, c *client) error {
	fresh, err := newer(ctx, c, &l.at, func(e *servedEvent) string { return e.ID })
	if err != nil {
		return err
	}
	for _, e := range fresh {
		s := served{ID: e.ID, Method: e.Request.Method, URL: e.Request.URL}
		for _, sub := range e.SubEvents {
			if sub.Type != findingsEvent {
				continue
			}
			var rec findingsRecord
			if err := json.Unmarshal(sub.Data, &rec); err != nil {
				return fmt.Errorf("cannot read the OpenAPI findings WireMock at %s recorded: %w", c.base, err)
			}
			if rec.Format != findingsFormat {
				return fmt.Errorf("WireMock at %s records OpenAPI findings in format %d (axx-wiremock %s), and this axx reads format %d; "+
					"use an axx-wiremock image that matches this axx version (see the extension's README)", c.base, rec.Format, rec.Extension, findingsFormat)
			}
			s.Record = &rec
		}
		if s.Record == nil {
			// A request the extension did not check: nothing reads it.
			continue
		}
		if l.by == nil {
			l.by = map[string][]int{}
		}
		k := s.Method + " " + s.URL
		l.by[k] = append(l.by[k], len(l.all))
		l.all = append(l.all, s)
	}
	return nil
}

// of reads what is new and gives the run's requests of a method and URL
// that have a record, oldest first.
func (l *servedLog) of(ctx context.Context, c *client, method, rawURL string) ([]served, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.more(ctx, c); err != nil {
		return nil, err
	}
	var out []served
	for _, i := range l.by[method+" "+rawURL] {
		out = append(out, l.all[i])
	}
	return out, nil
}

// callLog is the requests a WireMock received in the run with their
// bodies and the bodies of its answers, read as the run goes: what the
// steps of a mocked model or agent look at. It is read only for a mocked
// service such a step is used on, from the first such step on.
type callLog struct {
	mu   sync.Mutex
	at   place
	used bool
	all  []servedCall
}

// callEvent is a request of WireMock's log with its body and its answer's.
type callEvent struct {
	ID       string `json:"id"`
	Request  logged `json:"request"`
	Response struct {
		BodyAsBase64 string `json:"bodyAsBase64"`
	} `json:"response"`
}

// read reads what the WireMock received since the last reading, and gives
// every request of the run so far that has a body, oldest first. A request
// without one is none a model or an agent was sent, and is not kept.
func (l *callLog) read(ctx context.Context, c *client) ([]servedCall, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.used = true
	fresh, err := newer(ctx, c, &l.at, func(e *callEvent) string { return e.ID })
	if err != nil {
		return nil, err
	}
	for _, e := range fresh {
		if e.Request.BodyAsBase64 == "" {
			continue
		}
		answer, _ := base64.StdEncoding.DecodeString(e.Response.BodyAsBase64)
		l.all = append(l.all, servedCall{request: e.Request, response: answer})
	}
	return l.all[:len(l.all):len(l.all)], nil
}

// keepUp reads what a WireMock received since the last reading, as a
// scenario that talked to it ends: so that a reading has what came since
// the scenario before, and not, in a run whose steps seldom look, all of
// the run at once. A reading that fails says nothing here: the step that
// looks next says it.
func (m *mockedURL) keepUp(ctx context.Context) {
	_, _ = m.served.read(ctx, m.c)
	m.calls.mu.Lock()
	used := m.calls.used
	m.calls.mu.Unlock()
	if used {
		_, _ = m.calls.read(ctx, m.c)
	}
}
