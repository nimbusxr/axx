//go:build integration

package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// TestAgainstRealWireMock verifies the admin-API client against WireMock 3.
func TestAgainstRealWireMock(t *testing.T) {
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "wiremock/wiremock:3.13.2",
			ExposedPorts: []string{"8080/tcp"},
			WaitingFor:   wait.ForHTTP("/__admin/health").WithPort("8080/tcp").WithStartupTimeout(90 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Skipf("wiremock container unavailable: %v", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	host, _ := c.Host(ctx)
	port, _ := c.MappedPort(ctx, "8080/tcp")
	base := fmt.Sprintf("http://%s:%s", host, port.Port())

	// Stub + traffic.
	stub := `{"request":{"method":"ANY","urlPattern":"/.*"},"response":{"status":200,"body":"ok"}}`
	resp, err := http.Post(base+"/__admin/mappings", "application/json", strings.NewReader(stub))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	for i := 0; i < 2; i++ {
		req, _ := http.NewRequest(http.MethodGet, base+"/launches?limit=1", nil)
		req.Header.Set("Accept", "application/json")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}

	// A JSON body and a form, for the payload and form checks.
	for _, r := range []struct{ path, contentType, body string }{
		{"/v1/collections", "application/json", `{"reference": "PX-REG-1401", "weightGrams": 800, "deliverTo": {"postcode": "10115", "country": "DE"}}`},
		{"/v1/collections", "application/json", `{"reference": "PX-REG-1402", "weightGrams": 650, "recipient": {"name": "Ada Lovelace"}}`},
		{"/v1/pickups", "application/x-www-form-urlencoded", "reference=PX-WEB-5401&day=Friday"},
		{"/v1/orders", "application/json", `{"lines": [{"reference": "PX-ORD-1", "sku": "A", "qty": 5}, {"reference": "PX-ORD-2", "sku": "B", "qty": 7}]}`},
		{"/v1/bookings?requestId=a1f3&slot=same-day", "application/json", `{"reference": "PX-REG-1501"}`},
		{"/v1/bookings?requestId=b7c9&slot=next-day", "application/json", `{"reference": "PX-REG-1502"}`},
	} {
		r, err := http.Post(base+r.path, r.contentType, strings.NewReader(r.body))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}

	reg, sc, _, _ := setup(t)
	run := func(text string, table ...[]string) error {
		t.Helper()
		return step(t, reg, sc, text, table)
	}
	if err := run("the mocked spacex service with the following properties:", []string{"url", base}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"the mocked GET request to /launches?limit=1 named launches was received by spacex",
		"the mocked request named launches was received exactly 2 times",
		"the header Accept for mocked request named launches on spacex matches ^application/.*$",
		"the header X-Missing for mocked request named launches on spacex is missing",
		"the mocked POST request to /launches named post-launches was not received",
	} {
		if err := run(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if err := run("the mocked POST request to /v1/collections named collection was received by spacex"); err != nil {
		t.Fatal(err)
	}
	if err := run("the mocked request named collection was received exactly 2 times"); err != nil {
		t.Fatal(err)
	}
	// The body's properties narrow what the named request counts.
	if err := run("the payload properties for mocked request named collection on spacex are:",
		[]string{"reference", "PX-REG-1401"}, []string{"weightGrams", "800"},
		[]string{"deliverTo.postcode", `"10115"`}, []string{"recipient", "undefined"}); err != nil {
		t.Fatal(err)
	}
	if err := run("the mocked request named collection was received exactly 1 time"); err != nil {
		t.Fatal(err)
	}
	if err := run("the payload properties for mocked request named collection are:", []string{"weightGrams", "900"}); err == nil {
		t.Error("a payload property with another value passed")
	}
	// A value means what it says, with its type (ADR 0014): the postcode is
	// a string, and the weight a number.
	for i, c := range []struct{ path, value, want string }{
		{"deliverTo.postcode", "10115", `$.deliverTo.postcode is the string "10115": write "10115"`},
		{"weightGrams", `"800"`, `$.weightGrams is the integer 800: write 800`},
	} {
		if err := run(fmt.Sprintf("the mocked POST request to /v1/collections named typed-%d was received by spacex", i)); err != nil {
			t.Fatal(err)
		}
		if err := run(fmt.Sprintf("the payload properties for mocked request named typed-%d are:", i), []string{"reference", "PX-REG-1401"},
			[]string{c.path, c.value}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s: %v, want %q", c.path, c.value, err, c.want)
		}
	}
	if err := run("the mocked POST request to /v1/pickups named pickup-notice was received by spacex"); err != nil {
		t.Fatal(err)
	}
	if err := run("the form fields for mocked request named pickup-notice are:",
		[]string{"reference", "PX-WEB-5401"}, []string{"day", "Friday"}, []string{"shop", "undefined"}); err != nil {
		t.Fatal(err)
	}
	if err := run("the form fields for mocked request named pickup-notice on spacex are:", []string{"day", "Tomorrow"}); err == nil {
		t.Error("a form field with another value passed")
	}

	// A request named by its path matches whatever its query; the query's
	// parameters narrow it.
	if err := run("the mocked POST request to path /v1/bookings named booking was received by spacex"); err != nil {
		t.Fatal(err)
	}
	if err := run("the mocked request named booking was received exactly 2 times"); err != nil {
		t.Fatal(err)
	}
	if err := run("the query parameters for mocked request named booking on spacex are:",
		[]string{"slot", "same-day"}, []string{"reference", "undefined"}); err != nil {
		t.Fatal(err)
	}
	if err := run("the mocked request named booking was received exactly 1 time"); err != nil {
		t.Fatal(err)
	}
	if err := run("the query parameters for mocked request named booking are:", []string{"slot", "tomorrow"}); err == nil {
		t.Error("a query parameter with another value passed")
	}
	if err := run("the mocked POST request to path /v1/bookings?slot=same-day named wrong was received by spacex"); err == nil {
		t.Error("a path with a query string passed")
	}

	// None of the requests to a path have the table's values, all of them
	// together: the scenario's own data next to what must not be there. A
	// failure lists the requests that have them.
	for _, c := range []struct {
		text string
		rows [][]string
		want string // "" when the step passes
	}{
		{
			"none of the mocked POST requests to path /v1/collections on spacex have the payload properties:",
			[][]string{{"reference", "PX-REG-1403"}},
			"",
		},
		{
			"none of the mocked POST requests to path /v1/collections have the payload properties:",
			[][]string{{"reference", "PX-REG-1402"}, {"weightGrams", "800"}},
			"",
		},
		{
			"none of the mocked POST requests to path /v1/collections have the payload properties:",
			[][]string{{"reference", "PX-REG-1402"}, {"recipient.name", "Ada Lovelace"}},
			"1 POST request(s) to path /v1/collections on spacex have the payload properties of the table:\n  POST /v1/collections\n",
		},
		{
			"none of the mocked POST requests to path /v1/bookings on spacex have the query parameters:",
			[][]string{{"slot", "same-day"}, {"requestId", "b7c9"}},
			"",
		},
		{
			"none of the mocked POST requests to path /v1/bookings have the query parameters:",
			[][]string{{"slot", "next-day"}},
			"POST /v1/bookings?requestId=b7c9&slot=next-day",
		},
		{
			"none of the mocked POST requests to path /v1/pickups on spacex have the form fields:",
			[][]string{{"reference", "PX-WEB-5402"}},
			"",
		},
		{
			"none of the mocked POST requests to path /v1/pickups have the form fields:",
			[][]string{{"reference", "PX-WEB-5401"}, {"shop", "undefined"}},
			"POST /v1/pickups",
		},
	} {
		err := run(c.text, c.rows...)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %v: %v", c.text, c.rows, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s %v: want a failure with %q, got %v", c.text, c.rows, c.want, err)
		}
	}
	// A path that can give several values means what WireMock's own JSONPath
	// matching means by it: axx's count of the requests that have a value is
	// WireMock's.
	admin, err := newClient(base, http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, cell, text string }{
		{"$.lines[*].reference", "PX-ORD-1", "PX-ORD-1"},
		{"$.lines[*].reference", "PX-ORD-2", "PX-ORD-2"},
		{"$.lines[*].reference", "PX-ORD-9", "PX-ORD-9"},
		{"$..reference", "PX-ORD-2", "PX-ORD-2"},
		{"$.lines[?(@.sku=='A')].qty", "5", "5"},
		{"$.lines[?(@.sku=='A')].qty", "7", "7"},
		{"$.lines[0:1].reference", "PX-ORD-1", "PX-ORD-1"},
		{"$.lines[0,1].reference", "PX-ORD-2", "PX-ORD-2"},
	} {
		var theirs countResponse
		err := admin.post(ctx, "/__admin/requests/count", map[string]any{
			"method": "POST", "urlPath": "/v1/orders",
			"bodyPatterns": []any{map[string]any{"matchesJsonPath": map[string]any{"expression": c.path, "equalTo": c.text}}},
		}, &theirs)
		if err != nil {
			t.Fatal(err)
		}
		p := &pattern{Method: "POST", URL: "/v1/orders", PathOnly: true}
		rows(t, p, addProperty, []string{c.path, c.cell})
		ours, err := admin.count(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		if ours != theirs.Count {
			t.Errorf("%s | %s: axx counts %d, WireMock %d", c.path, c.cell, ours, theirs.Count)
		}
	}
	for _, row := range [][]string{{"lines[*].reference", "PX-ORD-1"}, {"lines[?(@.sku=='A')].qty", "5"}} {
		err := run("none of the mocked POST requests to path /v1/orders on spacex have the payload properties:", row)
		if err == nil || !strings.Contains(err.Error(), "1 POST request(s) to path /v1/orders") {
			t.Errorf("none has %v: %v", row, err)
		}
	}
	// A path no request went to, named for the steps that follow.
	if err := run("the mocked DELETE request to path /v1/collections named cancellation on spacex was not received"); err != nil {
		t.Fatal(err)
	}
	if err := run("the mocked request named cancellation was received exactly 0 times"); err != nil {
		t.Fatal(err)
	}
	if err := run("the mocked POST request to path /v1/bookings named rebooking was not received"); err == nil || !strings.Contains(err.Error(), "received 2") {
		t.Errorf("a path requests went to passed: %v", err)
	}

	err = run("the mocked request named launches was received exactly 5 times")
	if err == nil || !strings.Contains(err.Error(), "received 2") {
		t.Fatalf("expected count failure with near misses, got %v", err)
	}

	// A request the service sends in the background, after the step that made
	// it act: the wait counts again until it is there.
	sent := make(chan error, 1)
	go func() {
		time.Sleep(700 * time.Millisecond)
		r, err := http.Post(base+"/v1/handovers?depot=leipzig", "application/json", strings.NewReader(`{"reference":"PX-1"}`))
		if err == nil {
			_ = r.Body.Close()
		}
		sent <- err
	}()
	start := time.Now()
	if err := run("within 10s the mocked POST request to path /v1/handovers named handover was received by spacex"); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("the wait should end as soon as the request is there")
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if err := run("within 1s the mocked request named handover on spacex was received exactly 1 time"); err != nil {
		t.Fatal(err)
	}
}

// counting counts what a client read of a WireMock's log: the limit of
// each reading, and the bytes of its answer.
type counting struct {
	base   http.RoundTripper
	limits []string
	bytes  []int
}

func (c *counting) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := c.base.RoundTrip(r)
	if err != nil || r.Method != http.MethodGet || r.URL.Path != "/__admin/requests" {
		return resp, err
	}
	data, rerr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if rerr != nil {
		return nil, rerr
	}
	c.limits, c.bytes = append(c.limits, r.URL.Query().Get("limit")), append(c.bytes, len(data))
	resp.Body = io.NopCloser(strings.NewReader(string(data)))
	return resp, nil
}

// TestTheLogOfARealWireMockIsReadAPartAtATime holds the reading of a
// mock's log to WireMock 3 itself: its log's order, its since and its
// limit, and how many requests it says it holds.
func TestTheLogOfARealWireMockIsReadAPartAtATime(t *testing.T) {
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "wiremock/wiremock:3.13.2",
			ExposedPorts: []string{"8080/tcp"},
			WaitingFor:   wait.ForHTTP("/__admin/health").WithPort("8080/tcp").WithStartupTimeout(90 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Skipf("wiremock container unavailable: %v", err)
	}
	t.Cleanup(func() { _ = c.Terminate(ctx) })
	host, _ := c.Host(ctx)
	port, _ := c.MappedPort(ctx, "8080/tcp")
	base := fmt.Sprintf("http://%s:%s", host, port.Port())

	stub := `{"request":{"method":"ANY","urlPattern":"/.*"},"response":{"status":200,"body":"ok"}}`
	resp, err := http.Post(base+"/__admin/mappings", "application/json", strings.NewReader(stub))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	send := func(reference string) {
		t.Helper()
		r, err := http.Post(base+"/v1/collections", "application/json", strings.NewReader(`{"reference": "`+reference+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		r.Body.Close()
	}

	seen := &counting{base: http.DefaultTransport}
	wm, err := newClient(base, &http.Client{Transport: seen, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	// Requests of before the run, which are not its own. The run starts by
	// WireMock's clock, at the date of the last of them: a container's
	// clock is not always this machine's.
	send("PX-OLD-1")
	send("PX-OLD-2")
	old, _, err := events[struct {
		Request struct {
			LoggedDate int64 `json:"loggedDate"`
		} `json:"request"`
	}](ctx, wm, time.Unix(0, 0), 1)
	if err != nil || len(old) != 1 {
		t.Fatalf("the newest request of before the run: %v, %v", old, err)
	}
	time.Sleep(20 * time.Millisecond)
	at := &place{start: time.UnixMilli(old[0].Request.LoggedDate)}
	id := func(e *callEvent) string { return e.ID }
	references := func(page []callEvent) string {
		var out []string
		for _, e := range page {
			var body struct{ Reference string }
			_ = json.Unmarshal(e.Request.body(), &body)
			out = append(out, body.Reference)
		}
		return strings.Join(out, " ")
	}
	read := func(want string) {
		t.Helper()
		page, err := newer(ctx, wm, at, id)
		if err != nil {
			t.Fatal(err)
		}
		if got := references(page); got != want {
			t.Fatalf("a reading gave %q, want %q (limits %v)", got, want, seen.limits)
		}
	}

	// The first reading has the run's requests, oldest first, and none of
	// before it.
	read("")
	for i := range 5 {
		send(fmt.Sprintf("PX-RUN-%d", i))
	}
	read("PX-RUN-0 PX-RUN-1 PX-RUN-2 PX-RUN-3 PX-RUN-4")
	// Nothing new: the newest request alone is asked for, and it is the one
	// read last.
	seen.limits, seen.bytes = nil, nil
	read("")
	if len(seen.limits) != 1 || seen.limits[0] != "1" || seen.bytes[0] > 4096 {
		t.Errorf("a reading with nothing new asked with the limits %v, answered %v bytes", seen.limits, seen.bytes)
	}
	// Three new: the newest, then the three and the one read last.
	seen.limits, seen.bytes = nil, nil
	for i := range 3 {
		send(fmt.Sprintf("PX-RUN-%d", 5+i))
	}
	read("PX-RUN-5 PX-RUN-6 PX-RUN-7")
	if len(seen.limits) != 2 || seen.limits[0] != "1" || seen.limits[1] != "4" {
		t.Errorf("a reading with three new asked with the limits %v", seen.limits)
	}
	// Many new: still two readings, of what is new.
	seen.limits, seen.bytes = nil, nil
	var many []string
	for i := range 60 {
		send(fmt.Sprintf("PX-MANY-%d", i))
		many = append(many, fmt.Sprintf("PX-MANY-%d", i))
	}
	read(strings.Join(many, " "))
	if len(seen.limits) != 2 || seen.limits[1] != "61" {
		t.Errorf("a reading with sixty new asked with the limits %v", seen.limits)
	}
	// The log emptied, and two requests since: they are new.
	del, _ := http.NewRequest(http.MethodDelete, base+"/__admin/requests", nil)
	r, err := http.DefaultClient.Do(del)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	read("")
	send("PX-AFTER-1")
	send("PX-AFTER-2")
	read("PX-AFTER-1 PX-AFTER-2")
	send("PX-AFTER-3")
	read("PX-AFTER-3")
	read("")
}
