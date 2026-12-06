package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A check of a response keeps the value it finds where the feature writes
// `$>name` (ADR 0024), and a later step uses it: in a request's address, in
// what it sends, and in a check of another response, with its type.
func TestAResponsesValuesAreKeptForLaterSteps(t *testing.T) {
	var asked, sent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/parcels":
			_, _ = w.Write([]byte(`{"reference": "PX-1", "trackingId": "TRK-0007", "parcels": 3, "label": {"barcode": "PX01000000016"}, "note": null}`))
		default:
			asked = r.Method + " " + r.URL.Path
			b := make([]byte, 512)
			n, _ := r.Body.Read(b)
			sent = string(b[:n])
			_, _ = w.Write([]byte(`{"trackingId": "TRK-0007", "parcels": 3, "barcode": "PX01000000016"}`))
		}
	}))
	t.Cleanup(srv.Close)
	h := newHarness(t)
	h.service("api", srv.URL, "")
	h.ok("a POST request to /parcels")
	h.ok("the request is executed")
	h.ok("the response payload properties are:",
		[]string{"reference", "PX-1"},
		[]string{"trackingId", "$>tracking"},
		[]string{"parcels", "$>parcels"},
	)
	h.ok("the response payload properties match:", []string{"label.barcode", `^PX[0-9]{11}$ $>barcode`})
	h.ok("the response payload property reference is '$>reference' for response on api")

	h.ok("a 2nd ordered PUT request to /tracking/${var:tracking}/of/${var:reference}")
	h.ok("a request payload using an application/json empty content template for 2nd ordered request")
	h.ok("the 2nd ordered request payload properties are:", []string{"barcode", "${var:barcode}"}, []string{"parcels", "${var:parcels}"})
	h.ok("the 2nd ordered request is executed")
	if asked != "PUT /tracking/TRK-0007/of/PX-1" {
		t.Errorf("the second request: %s", asked)
	}
	if sent != `{"barcode":"PX01000000016","parcels":3}` {
		t.Errorf("the second request sent %s", sent)
	}
	// What was kept is compared as what it was: the number 3, the text TRK-0007.
	h.ok("the 2nd ordered response payload properties are:",
		[]string{"trackingId", "${var:tracking}"},
		[]string{"parcels", "${var:parcels}"},
		[]string{"barcode", "${var:barcode}"},
	)
	h.fails("the 2nd ordered response payload properties are:", "parcels", []string{"parcels", `"${var:parcels}"`})
}

// There must be a value to keep, a pattern must match it, and a request
// keeps nothing.
func TestAResponseKeepsOnlyWhatItHas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"reference": "PX-1", "note": null}`))
	}))
	t.Cleanup(srv.Close)
	h := newHarness(t)
	h.service("api", srv.URL, "")
	h.ok("a GET request to /parcels/PX-1")
	h.fails("the request payload properties are:", "$>reference: this step keeps no value", []string{"reference", "$>reference"})
	h.fails("the request header X-Reference is '$>reference'", "$>reference: this step keeps no value")
	h.ok("the request is executed")

	h.fails("the response payload properties are:", "Response payload property trackingId has no value to keep as tracking", []string{"trackingId", "$>tracking"})
	h.fails("the response payload properties match:", "does not match", []string{"reference", `^TRK-\d+$ $>tracking`})
	h.fails("the response payload property trackingId is '$>tracking'", "has no value to keep as tracking")
	h.fails("a 2nd ordered GET request to /tracking/${var:tracking}", "no step before this one kept a value as tracking")

	// A null is a value, and is kept as one.
	h.ok("the response payload properties are:", []string{"note", "$>note"})
	h.ok("the response payload properties are:", []string{"note", "${var:note}"})
}
