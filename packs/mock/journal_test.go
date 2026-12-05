package mock

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/match"
)

// inLog is a request of the stand-in's log.
type inLog struct {
	id     string
	at     time.Time // when it arrived: its date
	method string
	url    string
	body   string
	answer string
	record any
}

// wireMockLog stands in for a WireMock with a log that grows, as WireMock
// 3's own does: the requests in the order it answered them, newest first,
// those dated after since, the limit newest of them, and how many the log
// holds in all. It counts what it was asked and how much it answered.
type wireMockLog struct {
	t       *testing.T
	started time.Time

	mu     sync.Mutex
	log    []inLog // in the order answered
	nextID int
	limits []int // the limit of each reading of the log, 0 for none
	sent   []int // the bytes of each answer
	// cutAt cuts an answer off after this many bytes, where it is not 0;
	// unsized leaves out how long an answer is, which WireMock says;
	// asked, where it is set, is called as each reading arrives.
	cutAt   int
	unsized bool
	asked   func(reading, limit int)
}

func newWireMockLog(t *testing.T) (*wireMockLog, string) {
	t.Helper()
	// Its clock is a second ahead of the run's: every request it logs is
	// dated after the run's start.
	w := &wireMockLog{t: t, started: time.Now().Add(time.Second).Truncate(time.Millisecond)}
	srv := httptest.NewServer(w.handler())
	t.Cleanup(srv.Close)
	return w, srv.URL
}

// add logs a request that arrived a number of milliseconds after the
// stand-in started, and was answered now: it is the log's newest.
func (w *wireMockLog) add(afterMs int, method, url, body string, record any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.addLocked(afterMs, method, url, body, record)
}

func (w *wireMockLog) addLocked(afterMs int, method, url, body string, record any) {
	w.nextID++
	w.log = append(w.log, inLog{
		id: fmt.Sprintf("id-%d", w.nextID), at: w.started.Add(time.Duration(afterMs) * time.Millisecond),
		method: method, url: url, body: body, answer: `{"ok":true}`, record: record,
	})
}

// pad logs requests of other calls until they are about size bytes as
// WireMock gives them, each with a body of some kilobytes.
func (w *wireMockLog) pad(afterMs, size int) {
	body := strings.Repeat("x", 6000) // 8 KB once it is base64, and the rest of its entry
	for i := 0; i*8100 < size; i++ {
		w.add(afterMs, "POST", fmt.Sprintf("/v1/collections/%d", i), body, nil)
	}
}

// empty empties the log, as DELETE /__admin/requests does.
func (w *wireMockLog) empty() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log = nil
}

func (w *wireMockLog) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /__admin/requests", func(rw http.ResponseWriter, r *http.Request) {
		since, err := time.Parse(sinceLayout, r.URL.Query().Get("since"))
		if err != nil {
			w.t.Errorf("the log was asked for with since=%q: %v", r.URL.Query().Get("since"), err)
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		w.mu.Lock()
		defer w.mu.Unlock()
		w.limits = append(w.limits, limit)
		if w.asked != nil {
			w.asked(len(w.limits), limit)
		}
		reqs := []map[string]any{}
		for i := len(w.log) - 1; i >= 0; i-- { // newest first
			e := w.log[i]
			if !e.at.After(since) {
				continue
			}
			if limit > 0 && len(reqs) == limit {
				break
			}
			entry := map[string]any{
				"id": e.id,
				"request": map[string]any{
					"method": e.method, "url": e.url, "loggedDate": e.at.UnixMilli(),
					"headers":      map[string]any{"Content-Type": "application/json"},
					"bodyAsBase64": base64.StdEncoding.EncodeToString([]byte(e.body)),
				},
				"response": map[string]any{"status": 200, "bodyAsBase64": base64.StdEncoding.EncodeToString([]byte(e.answer))},
			}
			if e.record != nil {
				entry["subEvents"] = []map[string]any{{"type": "openapi-validation", "data": e.record}}
			}
			reqs = append(reqs, entry)
		}
		// The keys in WireMock's order: the requests, then the rest.
		list, _ := json.Marshal(reqs)
		raw := fmt.Appendf(nil, `{"requests":%s,"meta":{"total":%d},"requestJournalDisabled":false}`, list, len(w.log))
		if w.cutAt > 0 && len(raw) > w.cutAt {
			raw = raw[:w.cutAt]
		}
		w.sent = append(w.sent, len(raw))
		if !w.unsized {
			rw.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		}
		_, _ = rw.Write(raw)
	})
	mux.HandleFunc("/__admin/requests/count", func(rw http.ResponseWriter, r *http.Request) {
		var p struct{ Method, URL string }
		_ = json.NewDecoder(r.Body).Decode(&p)
		w.mu.Lock()
		defer w.mu.Unlock()
		n := 0
		for _, e := range w.log {
			if e.method == p.Method && e.url == p.URL {
				n++
			}
		}
		_ = json.NewEncoder(rw).Encode(map[string]int{"count": n})
	})
	mux.HandleFunc("/__admin/requests/find", func(rw http.ResponseWriter, r *http.Request) {
		var p struct{ Method, URL string }
		_ = json.NewDecoder(r.Body).Decode(&p)
		w.mu.Lock()
		defer w.mu.Unlock()
		reqs := []map[string]any{}
		for _, e := range w.log {
			if e.method == p.Method && e.url == p.URL {
				reqs = append(reqs, map[string]any{"method": e.method, "url": e.url, "bodyAsBase64": base64.StdEncoding.EncodeToString([]byte(e.body))})
			}
		}
		_ = json.NewEncoder(rw).Encode(map[string]any{"requests": reqs})
	})
	mux.HandleFunc("/__admin/near-misses/request-pattern", func(rw http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(rw).Encode(map[string]any{"nearMisses": []any{}})
	})
	return mux
}

// readings are the limit of each reading of the log so far, and the bytes
// of each answer.
func (w *wireMockLog) readings() (limits, sent []int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]int(nil), w.limits...), append([]int(nil), w.sent...)
}

func sum(ns []int) int {
	total := 0
	for _, n := range ns {
		total += n
	}
	return total
}

// runOf is a run of the pack against the stand-in: a suite with the pack's
// settings, and scenarios of it.
func runOf(t *testing.T, settings string) (*match.Registry, *core.Suite, func() *core.Scenario) {
	t.Helper()
	reg := match.NewRegistry()
	for _, p := range []struct {
		name string
		pack core.Pack
	}{{"core", core.ParamsPack()}, {"mock", Pack()}} {
		if err := reg.AddPack(p.name, p.pack.Manifest()); err != nil {
			t.Fatal(err)
		}
	}
	opts := core.SuiteOptions{}
	if settings != "" {
		opts.PackConfig = map[string]json.RawMessage{"mock": json.RawMessage(settings)}
	}
	suite := core.NewSuite(opts)
	if err := (pack{}).Init(context.Background(), suite); err != nil {
		t.Fatal(err)
	}
	return reg, suite, func() *core.Scenario {
		return core.NewScenario(context.Background(), core.ScenarioInfo{}, suite, nil)
	}
}

// wasReceived runs, in a scenario, the steps that name a mocked service and
// check that it received a call: the check reads the log for what the
// extension recorded of the call.
func wasReceived(t *testing.T, reg *match.Registry, sc *core.Scenario, url, path string) error {
	t.Helper()
	if err := step(t, reg, sc, "the mocked addresses service with the following properties:", [][]string{{"url", url}}); err != nil {
		t.Fatal(err)
	}
	return step(t, reg, sc, "the mocked GET request to "+path+" named check was received by addresses", nil)
}

// kept are the requests the run has of its one mock.
func kept(t *testing.T, suite *core.Suite) []served {
	t.Helper()
	k := runContracts(suite)
	if len(k.services) != 1 {
		t.Fatalf("the run has %d mocks", len(k.services))
	}
	for _, m := range k.services {
		return m.served.all
	}
	return nil
}

// A run reads a mock's log a part at a time: a step that looks at it asks
// WireMock for its newest requests, down to the newest one read before, so
// what a run reads of a log is the log once, however many steps look.
// Before, every such step read the whole log since the run started.
func TestTheRequestLogIsReadAPartAtATime(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, suite, scenario := runOf(t, "")
	// Five scenarios, each with its call among a megabyte of other calls.
	for i := range 5 {
		path := fmt.Sprintf("/v1/postcodes/DE/1011%d", i)
		w.pad(1000*i, 1<<20)
		w.add(1000*i+500, "GET", path, "", record())
		sc := scenario()
		if err := wasReceived(t, reg, sc, url, path); err != nil {
			t.Fatalf("scenario %d: %v", i+1, err)
		}
		// A second look in the scenario finds its newest request read: it
		// asks for that one alone.
		before, _ := w.readings()
		if err := step(t, reg, sc, "the mocked GET request to "+path+" named again was received by addresses", nil); err != nil {
			t.Fatalf("scenario %d, the second look: %v", i+1, err)
		}
		if limits, sent := w.readings(); len(limits) != len(before)+1 || limits[len(limits)-1] != 1 || sent[len(sent)-1] > 2048 {
			t.Errorf("scenario %d: the second look read the log with limits %v, answered %v bytes", i+1, limits[len(before):], sent[len(before):])
		}
	}
	limits, sent := w.readings()
	if limits[0] != 0 {
		t.Errorf("the first reading had the limit %d: it is to have all of the run's", limits[0])
	}
	// The log is five megabytes: read whole by each of the five steps, that
	// would be fifteen. Read a part at a time, it is the log once, and the
	// newest request again for each look.
	if all := sum(sent); all > 6<<20 {
		t.Errorf("the run read %d bytes of a log of 5 MB: %v", all, sent)
	}
	// The end of the run reads what came after the last step, and no more.
	w.add(5000, "GET", "/v1/postcodes/DE/99999", "", record(securityMissing("ERROR")))
	err := (pack{}).Finish(context.Background(), suite)
	if err == nil || !strings.Contains(err.Error(), "GET /v1/postcodes/DE/99999") || strings.Contains(err.Error(), "/v1/postcodes/DE/1011") {
		t.Errorf("the end of the run said: %v", err)
	}
	if _, after := w.readings(); sum(after)-sum(sent) > 4096 {
		t.Errorf("the end of the run read %d bytes of the log, where one request is new", sum(after)-sum(sent))
	}
	// What is kept is the requests the extension checked: six.
	if n := len(kept(t, suite)); n != 6 {
		t.Errorf("the run keeps %d requests of the mock, where the extension checked 6", n)
	}
}

// A request that took long to answer is in the log above requests that
// arrived after it, dated before them. It is read as any other: a reading
// goes by a request's place in the log, and never by its date.
func TestARequestAnsweredLateIsRead(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, suite, scenario := runOf(t, "")
	w.add(900, "GET", "/v1/postcodes/DE/10115", "", record())
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10115"); err != nil {
		t.Fatal(err)
	}
	// It arrived before the request read above, and was answered after it;
	// and so did one more, of the same millisecond as the one read.
	w.add(100, "GET", "/v1/postcodes/DE/10117", "", record(securityMissing("ERROR")))
	w.add(900, "GET", "/v1/postcodes/DE/10119", "", record())
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10119"); err != nil {
		t.Fatal(err)
	}
	err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10117")
	if err == nil || !strings.Contains(err.Error(), "broke the contract") {
		t.Fatalf("the call answered late, which broke the contract: %v", err)
	}
	// Each request once: its step checked the one that broke the contract,
	// so the end of the run has nothing to say.
	if err := (pack{}).Finish(context.Background(), suite); err != nil {
		t.Errorf("the end of the run said: %v", err)
	}
	if got := kept(t, suite); len(got) != 3 || got[1].URL != "/v1/postcodes/DE/10117" {
		t.Errorf("the run keeps %+v, where the mock answered three requests, the late one second", got)
	}
}

// Requests that arrive while the log is read are read too: where the log
// grew by more than a reading asked for, it asks for more, until the newest
// request read before is among them.
func TestRequestsThatArriveDuringAReadingAreRead(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, suite, scenario := runOf(t, "")
	w.add(100, "GET", "/v1/postcodes/DE/10115", "", record())
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10115"); err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		w.add(200+i, "GET", fmt.Sprintf("/v1/postcodes/DE/2000%d", i), "", record())
	}
	// The look asks for the newest request, finds it new, and asks for as
	// many as the log grew by: three more arrive before that is answered.
	first := 0
	w.asked = func(reading, limit int) {
		if first == 0 {
			first = reading
		}
		if reading == first+1 {
			for i := range 3 {
				w.addLocked(300+i, "GET", fmt.Sprintf("/v1/postcodes/DE/3000%d", i), "", record(securityMissing("ERROR")))
			}
		}
	}
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/20004"); err != nil {
		t.Fatal(err)
	}
	limits, _ := w.readings()
	if got := limits[first-1:]; len(got) != 3 || got[0] != 1 || got[1] != 6 || got[2] < 9 {
		t.Errorf("the look read the log with the limits %v: want the newest, then the 5 new and the one read last, then more", got)
	}
	if n := len(kept(t, suite)); n != 9 {
		t.Errorf("the run keeps %d requests, where the mock answered 9", n)
	}
	err := (pack{}).Finish(context.Background(), suite)
	if err == nil || strings.Count(err.Error(), "/v1/postcodes/DE/3000") != 3 {
		t.Errorf("the end of the run, of the three that broke the contract: %v", err)
	}
}

// A log emptied in the run (DELETE /__admin/requests, in a scenario's
// setup) is read on: what it has then is new, and nothing is read twice.
func TestALogEmptiedInTheRunIsReadOn(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, suite, scenario := runOf(t, "")
	w.add(100, "GET", "/v1/postcodes/DE/10115", "", record(securityMissing("ERROR")))
	w.add(110, "GET", "/v1/postcodes/DE/10117", "", record())
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10117"); err != nil {
		t.Fatal(err)
	}
	w.empty()
	// Emptied, and nothing since: a look reads nothing, and the run keeps
	// what it read.
	sc := scenario()
	if err := step(t, reg, sc, "the mocked addresses service with the following properties:", [][]string{{"url", url}}); err != nil {
		t.Fatal(err)
	}
	if err := readRequests(sc); err != nil {
		t.Fatal(err)
	}
	w.add(200, "GET", "/v1/postcodes/DE/10119", "", record())
	w.add(210, "GET", "/v1/postcodes/DE/10121", "", record())
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10121"); err != nil {
		t.Fatal(err)
	}
	if n := len(kept(t, suite)); n != 4 {
		t.Errorf("the run keeps %d requests, where the mock answered 4", n)
	}
	// The request that broke the contract before the log was emptied is
	// still the run's, and no step checked it.
	err := (pack{}).Finish(context.Background(), suite)
	if err == nil || !strings.Contains(err.Error(), "GET /v1/postcodes/DE/10115") {
		t.Errorf("the end of the run said: %v", err)
	}
}

// As a scenario ends, what its mocks received since they were last read is
// read: a reading has what came since the scenario before, and not, in a
// run whose steps seldom look, all of the run at once.
func TestAScenariosEndReadsWhatItsMocksReceived(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, suite, scenario := runOf(t, `{"maxRequestLog": 2097152}`)
	// Four scenarios of a megabyte each, none with a step that looks; then
	// one that does. Read at once, the log is twice the most axx reads.
	for i := range 4 {
		w.pad(1000*i, 1<<20)
		sc := scenario()
		if err := step(t, reg, sc, "the mocked addresses service with the following properties:", [][]string{{"url", url}}); err != nil {
			t.Fatal(err)
		}
		if err := readRequests(sc); err != nil {
			t.Fatal(err)
		}
	}
	w.add(5000, "GET", "/v1/postcodes/DE/10115", "", record())
	if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10115"); err != nil {
		t.Fatalf("a look after 4 MB of requests, with a most of 2 MB: %v", err)
	}
	if err := (pack{}).Finish(context.Background(), suite); err != nil {
		t.Errorf("the end of the run said: %v", err)
	}
	// A mock that is gone as a scenario ends fails nothing there.
	sc := scenario()
	if err := step(t, reg, sc, "the mocked addresses service with the following properties:", [][]string{{"url", "http://127.0.0.1:1"}}); err != nil {
		t.Fatal(err)
	}
	if err := readRequests(sc); err != nil {
		t.Errorf("the end of a scenario whose mock is gone: %v", err)
	}
}

// A log of any size is read. Before, an answer of WireMock's was cut off at
// 8 MB without a word, and the step failed with "unexpected end of JSON
// input".
func TestALargeRequestLogIsRead(t *testing.T) {
	for _, megabytes := range []float64{4, 8.3, 8.5, 20} {
		t.Run(fmt.Sprintf("%v MB", megabytes), func(t *testing.T) {
			w, url := newWireMockLog(t)
			reg, suite, scenario := runOf(t, "")
			w.pad(100, int(megabytes*(1<<20)))
			w.add(200, "GET", "/v1/postcodes/DE/10115", "", record())
			if err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10115"); err != nil {
				t.Fatalf("a received step with a log of %v MB: %v", megabytes, err)
			}
			if _, sent := w.readings(); len(sent) != 1 || float64(sent[0]) < megabytes*(1<<20) {
				t.Fatalf("the log the step read was %v bytes, where it was to be %v MB", sent, megabytes)
			}
			// What is kept of it is the one request the extension checked.
			if n := len(kept(t, suite)); n != 1 {
				t.Errorf("the run keeps %d requests", n)
			}
			if err := (pack{}).Finish(context.Background(), suite); err != nil {
				t.Errorf("the end of the run said: %v", err)
			}
		})
	}
}

// An answer of WireMock's larger than the most axx reads says so, with its
// code, the mock, the most and the setting that raises it: it is never cut
// short and read as broken JSON.
func TestAnAnswerOverTheMostSaysSo(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, _, scenario := runOf(t, `{"maxRequestLog": 1048576}`)
	w.pad(100, 2<<20)
	w.add(200, "GET", "/v1/postcodes/DE/10115", "", record())
	err := wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10115")
	var large *TooLargeError
	if !errors.As(err, &large) || large.Most != 1<<20 || large.Base != url {
		t.Fatalf("a log of 2 MB with a most of 1 MB: %v", err)
	}
	if large.Service != "addresses" || large.Size < 2<<20 {
		t.Errorf("the error is of the mocked %q service, and an answer of %d bytes", large.Service, large.Size)
	}
	for _, want := range []string{
		"the mocked addresses service's WireMock at " + url, "to /__admin/requests is 2.", "MB, larger than the 1 MB axx reads of one",
		"the requests it received since axx last read its log", "packs.mock.maxRequestLog in axx.yaml", "[AXX-E0311]",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the error does not say %q: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "unexpected end of JSON input") || strings.Contains(err.Error(), "since=") {
		t.Errorf("the error: %v", err)
	}
	// An answer that does not say how long it is, is read up to the most,
	// and said the same but for its size.
	w.unsized = true
	err = wasReceived(t, reg, scenario(), url, "/v1/postcodes/DE/10115")
	if !errors.As(err, &large) || large.Size != 0 || !strings.Contains(err.Error(), "to /__admin/requests is larger than the 1 MB axx reads of one") {
		t.Errorf("an answer of 2 MB that does not say its size, with a most of 1 MB: %v", err)
	}
	// Under the most, the same log is read.
	w2, url2 := newWireMockLog(t)
	reg, _, scenario = runOf(t, `{"maxRequestLog": 4194304}`)
	w2.pad(100, 2<<20)
	w2.add(200, "GET", "/v1/postcodes/DE/10115", "", record())
	if err := wasReceived(t, reg, scenario(), url2, "/v1/postcodes/DE/10115"); err != nil {
		t.Errorf("a log of 2 MB with a most of 4 MB: %v", err)
	}
	// An answer that something else cut short is no JSON, and is said as
	// that.
	w3, url3 := newWireMockLog(t)
	reg, _, scenario = runOf(t, "")
	w3.add(200, "GET", "/v1/postcodes/DE/10115", "", record())
	w3.cutAt = 40
	err = wasReceived(t, reg, scenario(), url3, "/v1/postcodes/DE/10115")
	if err == nil || errors.As(err, &large) || !strings.Contains(err.Error(), "unexpected WireMock admin API response") {
		t.Errorf("an answer cut short: %v", err)
	}
	// A setting that is no size fails the run as it starts.
	suite := core.NewSuite(core.SuiteOptions{PackConfig: map[string]json.RawMessage{"mock": json.RawMessage(`{"maxRequestLog": -1}`)}})
	if err := (pack{}).Init(context.Background(), suite); err == nil || !strings.Contains(err.Error(), "packs.mock.maxRequestLog") {
		t.Errorf("a most of -1 bytes: %v", err)
	}
}

// The steps of a mocked model read the log with its bodies, a part at a
// time too, and keep the requests that have a body.
func TestAMockedModelsRequestsAreReadAPartAtATime(t *testing.T) {
	w, url := newWireMockLog(t)
	reg, suite, scenario := runOf(t, "")
	chat := func(about string) string {
		return `{"model":"gpt-4o-mini","messages":[{"role":"user","content":"` + about + `"}]}`
	}
	asked := func(about string) error {
		sc := scenario()
		if err := step(t, reg, sc, "the mocked assistant service with the following properties:", [][]string{{"url", url}}); err != nil {
			t.Fatal(err)
		}
		return step(t, reg, sc, "the mocked assistant model was asked about '"+about+"'", nil)
	}
	w.add(100, "GET", "/v1/models", "", nil)
	w.add(200, "POST", "/v1/chat/completions", chat("Where is parcel PX-AI-8101?"), nil)
	if err := asked("PX-AI-8101"); err != nil {
		t.Fatal(err)
	}
	w.pad(300, 1<<20)
	w.add(400, "POST", "/v1/chat/completions", chat("Hold parcel PX-AI-8102 until Friday"), nil)
	if err := asked("PX-AI-8102"); err != nil {
		t.Fatal(err)
	}
	// What the first look read is still there for a later one, which reads
	// nothing new.
	_, before := w.readings()
	if err := asked("PX-AI-8101"); err != nil {
		t.Fatal(err)
	}
	if err := asked("PX-AI-8199"); err == nil || !strings.Contains(err.Error(), "PX-AI-8199") {
		t.Errorf("a parcel the model was not asked about: %v", err)
	}
	if _, sent := w.readings(); sum(sent)-sum(before) > 8192 || sum(sent) > 3<<19 {
		t.Errorf("the looks read %v bytes of a log of 1 MB, the last two %d", sent, sum(sent)-sum(before))
	}
	for _, m := range runContracts(suite).services {
		for _, c := range m.calls.all {
			if len(c.request.BodyAsBase64) == 0 {
				t.Errorf("a request with no body is kept: %+v", c.request)
			}
		}
		if len(m.calls.all) < 2 {
			t.Errorf("%d requests with a body are kept", len(m.calls.all))
		}
	}
}
