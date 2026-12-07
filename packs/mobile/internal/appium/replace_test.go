package appium

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A field is given a text to hold and nothing else in one command: the UiAutomator2 server's
// send of keys, told to replace; and on an Appium server, which never tells it that in its own
// send of keys, Appium's command for it.
func TestAFieldsTextIsReplacedInOneCommand(t *testing.T) {
	type sent struct {
		method, path string
		body         map[string]any
	}
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		got = append(got, sent{r.Method, r.URL.Path, body})
		_, _ = w.Write([]byte(`{"value": null}`))
	}))
	defer srv.Close()
	s := &Session{c: &Client{URL: srv.URL}, ID: "one"}
	field := s.Element("e7")
	// A driver that types as a keyboard does has no such command, and is sent nothing.
	if done, err := field.Replace(context.Background(), "7811"); done || err != nil || len(got) != 0 {
		t.Fatalf("with a driver that has no command for it: done %v, %v, %d commands sent", done, err, len(got))
	}
	for _, how := range []Replacing{ReplaceByValue, ReplaceByCommand} {
		s.Replaces = how
		if done, err := field.Replace(context.Background(), "7811"); !done || err != nil {
			t.Fatalf("%s: done %v, %v", how, done, err)
		}
	}
	if len(got) != 2 {
		t.Fatalf("%d commands were sent, want 2: %+v", len(got), got)
	}
	own := got[0]
	if own.method != http.MethodPost || own.path != "/session/one/element/e7/value" || own.body["text"] != "7811" || own.body["replace"] != true {
		t.Errorf("to the UiAutomator2 server: %+v", own)
	}
	appium := got[1]
	args, _ := appium.body["args"].([]any)
	if appium.method != http.MethodPost || appium.path != "/session/one/execute/sync" || appium.body["script"] != "mobile: replaceElementValue" || len(args) != 1 {
		t.Fatalf("to an Appium server: %+v", appium)
	}
	if arg, _ := args[0].(map[string]any); arg["elementId"] != "e7" || arg["text"] != "7811" || len(arg) != 2 {
		t.Errorf("to an Appium server, the command is given %+v", args[0])
	}
}

// An Appium server whose driver is from before the command says it has none: the field is not
// filled that way, the caller empties it and types, and the server is not asked again.
func TestAServerWithoutTheCommandIsNotAskedAgain(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"value": {"error": "unknown command", "message": "Unknown mobile command \"replaceElementValue\""}}`))
	}))
	defer srv.Close()
	s := &Session{c: &Client{URL: srv.URL}, ID: "one", Replaces: ReplaceByCommand}
	for range 2 {
		if done, err := s.Element("e7").Replace(context.Background(), "7811"); done || err != nil {
			t.Fatalf("of a server without the command: done %v, %v", done, err)
		}
	}
	if asked != 1 {
		t.Errorf("the server was asked %d times, want once", asked)
	}
	// Any other answer is the command's own: a field that is gone, say.
	gone := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"value": {"error": "no such element", "message": "The element is not there"}}`))
	}))
	defer gone.Close()
	s = &Session{c: &Client{URL: gone.URL}, ID: "one", Replaces: ReplaceByCommand}
	if done, err := s.Element("e7").Replace(context.Background(), "7811"); !done || !IsNoSuchElement(err) {
		t.Errorf("of a field that is gone: done %v, %v", done, err)
	}
}
