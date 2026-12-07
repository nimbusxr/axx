package rest

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"os"
	"strings"
	"testing"
)

// sentPart is one part of a multipart request, as the service received it.
type sentPart struct {
	name, filename, contentType, body string
}

// partsOf reads the parts of a request the fake API received, by the
// boundary its Content-Type names.
func partsOf(t *testing.T, got seen) []sentPart {
	t.Helper()
	mt, params, err := mime.ParseMediaType(got.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		t.Fatalf("the request's Content-Type is %q, want multipart/form-data with its boundary", got.Header.Get("Content-Type"))
	}
	var out []sentPart
	r := multipart.NewReader(strings.NewReader(got.Body), params["boundary"])
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("the request's body is no form of parts: %v\n%s", err, got.Body)
		}
		body, _ := io.ReadAll(p)
		out = append(out, sentPart{p.FormName(), p.FileName(), p.Header.Get("Content-Type"), string(body)})
	}
}

// A form of parts has the payload's properties as parts of text and the
// files the part step adds as parts of their own: each file under the name
// the step gives its field, with its own filename, byte for byte, and with
// the media type the step says, which is not read from the file or its
// name. The parts are sent in the order the steps set them.
func TestAFormOfPartsIsSentWithItsFilesAndItsText(t *testing.T) {
	a, srv := newAPI(t)
	label, err := os.ReadFile("testdata/requests/label-7731.bin")
	if err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	h.service("api", srv.URL, "")
	h.ok("a POST request to /echo")
	h.ok("a request payload using a multipart/form-data empty content template")
	h.ok(`the request payload property caption is "Dented corner"`)
	// A label's bytes, sent as the JPEG they are not.
	h.ok("the request payload part file is an image/jpeg requests/label-7731.bin resource")
	h.ok("the request payload properties are:",
		[]string{"copies", "2"},
		[]string{"recipient", `{"name": "Ada Lovelace", "postcode": "10115"}`},
	)
	h.ok("the request payload part note is a text/plain requests/delivery-note.txt resource")
	h.ok("the request is executed")
	parts := partsOf(t, a.last())
	note, _ := os.ReadFile("testdata/requests/delivery-note.txt")
	want := []sentPart{
		{"caption", "", "", "Dented corner"},
		{"file", "label-7731.bin", "image/jpeg", string(label)},
		{"copies", "", "", "2"},
		{"recipient", "", "application/json", `{"name":"Ada Lovelace","postcode":"10115"}`},
		{"note", "delivery-note.txt", "text/plain", string(note)},
	}
	if len(parts) != len(want) {
		t.Fatalf("%d parts were sent, want %d: %+v", len(parts), len(want), parts)
	}
	for i := range want {
		if parts[i] != want[i] {
			t.Errorf("part %d is %+v, want %+v", i+1, parts[i], want[i])
		}
	}
	// What is attached and shown of the request is the form as a person
	// reads it: a file by its name, its media type and its size, and no
	// bytes between boundaries.
	said := "request body (text/plain): caption: Dented corner\nfile: label-7731.bin (image/jpeg, " + itoa(len(label)) + " bytes)\ncopies: 2\n" +
		`recipient: {"name":"Ada Lovelace","postcode":"10115"}` + "\nnote: delivery-note.txt (text/plain, " + itoa(len(note)) + " bytes)"
	h.sink.mu.Lock()
	attached := strings.Join(h.sink.attachments, "\n---\n")
	h.sink.mu.Unlock()
	if !strings.Contains(attached, said) {
		t.Errorf("the request body attached is not the form as a person reads it:\n%s\nwant\n%s", attached, said)
	}
	if bytes.Contains([]byte(attached), label) {
		t.Error("the request body attached has the file's bytes")
	}

	// An empty form is one with no part.
	h2 := newHarness(t)
	h2.service("api", srv.URL, "")
	h2.ok("a POST request to /echo")
	h2.ok("a request payload using a multipart/form-data empty content template")
	h2.ok("the request is executed")
	if parts := partsOf(t, a.last()); len(parts) != 0 {
		t.Errorf("an empty form was sent with parts: %+v", parts)
	}
}

// The request's Content-Type names the boundary between the parts, which
// axx gives it. A Content-Type header the scenario gives the request stays:
// a multipart one is given the boundary, or the parts are written with the
// boundary it names, and one of another media type is sent as it is
// written, for a service that is to refuse it.
func TestAFormsContentTypeNamesItsBoundary(t *testing.T) {
	a, srv := newAPI(t)
	send := func(header string) seen {
		t.Helper()
		h := newHarness(t)
		h.service("api", srv.URL, "")
		h.ok("a POST request to /echo")
		if header != "" {
			h.ok("the request header Content-Type is '" + header + "'")
		}
		h.ok("a request payload using a multipart/form-data empty content template")
		h.ok("the request payload part file is an image/png requests/label-7731.bin resource")
		h.ok("the request is executed")
		return a.last()
	}
	for _, header := range []string{"", "multipart/form-data"} {
		got := send(header)
		mt, params, err := mime.ParseMediaType(got.Header.Get("Content-Type"))
		if err != nil || mt != "multipart/form-data" || params["boundary"] == "" || !strings.Contains(got.Body, "--"+params["boundary"]+"--") {
			t.Errorf("with the header %q the form was sent as %q", header, got.Header.Get("Content-Type"))
		}
	}
	if got := send("multipart/form-data; boundary=parcel-7731"); got.Header.Get("Content-Type") != "multipart/form-data; boundary=parcel-7731" ||
		!strings.HasPrefix(got.Body, "--parcel-7731\r\n") || len(partsOf(t, got)) != 1 {
		t.Errorf("the header's own boundary is not the form's: %q, %.40q", got.Header.Get("Content-Type"), got.Body)
	}
	got := send("multipart/mixed")
	if mt, params, _ := mime.ParseMediaType(got.Header.Get("Content-Type")); mt != "multipart/mixed" || !strings.Contains(got.Body, "--"+params["boundary"]+"--") {
		t.Errorf("a multipart header of another kind: %q", got.Header.Get("Content-Type"))
	}
	if got := send("application/octet-stream"); got.Header.Get("Content-Type") != "application/octet-stream" || !strings.Contains(got.Body, `name="file"; filename="label-7731.bin"`) {
		t.Errorf("a header of another media type is not sent as it is written: %q", got.Header.Get("Content-Type"))
	}
}

// A field's name and a file's are written as a browser writes them: as they
// are, but for what would end them.
func TestAPartsNamesAreWrittenAsABrowserWritesThem(t *testing.T) {
	for _, c := range []struct{ name, filename, want string }{
		{"file", "crushed-corner.jpg", `form-data; name="file"; filename="crushed-corner.jpg"`},
		{"caption", "", `form-data; name="caption"`},
		{"größe", "Paket außen.jpg", `form-data; name="größe"; filename="Paket außen.jpg"`},
		{`a"b`, "c\r\nd.png", `form-data; name="a%22b"; filename="c%0D%0Ad.png"`},
	} {
		if got := disposition(c.name, c.filename); got != c.want {
			t.Errorf("%q, %q: %s, want %s", c.name, c.filename, got, c.want)
		}
	}
}

// A form written out in a file, with its boundaries, is sent as it is, as
// every file is: the scenario gives the request the Content-Type that names
// the file's boundary. A form whose file is a JSON object is sent as its
// parts.
func TestAFormFromAFile(t *testing.T) {
	a, srv := newAPI(t)
	h := newHarness(t)
	h.service("api", srv.URL, "")
	h.ok("a POST request to /echo")
	h.ok("the request header Content-Type is 'multipart/form-data; boundary=parcel-7731'")
	h.ok("a request payload using a multipart/form-data requests/claim-7731.form-data resource")
	h.fails("the request payload part file is an image/jpeg requests/label-7731.bin resource", "a form written out in a file, which is sent as it is")
	h.ok("the request is executed")
	written, err := os.ReadFile("testdata/requests/claim-7731.form-data")
	if err != nil {
		t.Fatal(err)
	}
	got := a.last()
	if got.Body != string(written) || got.Header.Get("Content-Type") != "multipart/form-data; boundary=parcel-7731" {
		t.Fatalf("the form was not sent as its file has it: %q as %q", got.Body, got.Header.Get("Content-Type"))
	}
	if parts := partsOf(t, got); len(parts) != 1 || parts[0] != (sentPart{"caption", "", "", "Dented corner"}) {
		t.Errorf("the form's parts: %+v", parts)
	}

	h2 := newHarness(t)
	h2.service("api", srv.URL, "")
	h2.ok("a POST request to /echo")
	h2.ok("a request payload using a multipart/form-data requests/token-request.json resource")
	h2.ok("the request payload part file is an image/jpeg requests/label-7731.bin resource")
	h2.ok("the request is executed")
	parts := partsOf(t, a.last())
	if len(parts) < 2 || parts[len(parts)-1].name != "file" || parts[0].filename != "" {
		t.Errorf("a form from a JSON file was sent as %+v, want its properties and then the file", parts)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// The part step has the forms every payload step has: for an ordered
// request, with its ordinal first, and on a named service. So one scenario
// uploads with its first request and goes on with its second.
func TestAPartIsOfTheRequestItsStepNames(t *testing.T) {
	a, srv := newAPI(t)
	h := newHarness(t)
	h.service("api", srv.URL, "")
	h.service("depot", srv.URL, "")
	h.ok("a 1st ordered POST request to /echo")
	h.ok("a 2nd ordered POST request to /echo")
	h.ok("a POST request to /echo on depot")
	for _, payload := range []string{
		"a request payload using a multipart/form-data empty content template for 1st ordered request",
		"a request payload using a multipart/form-data empty content template for 2nd ordered request",
		"a request payload using a multipart/form-data empty content template for request on depot",
	} {
		h.ok(payload)
	}
	h.ok("the request payload part first is an image/png requests/label-7731.bin resource for 1st ordered request")
	h.ok("the 2nd ordered request payload part second is an image/png requests/label-7731.bin resource")
	h.ok("the request payload part third is an image/png requests/label-7731.bin resource for request on depot")
	for step, name := range map[string]string{
		"the 1st ordered request is executed": "first",
		"the 2nd ordered request is executed": "second",
		"the request is executed on depot":    "third",
	} {
		h.ok(step)
		if parts := partsOf(t, a.last()); len(parts) != 1 || parts[0].name != name || parts[0].filename != "label-7731.bin" {
			t.Errorf("%s sent %+v, want the one part %s", step, parts, name)
		}
	}
}

// A part is of a form of parts, which a payload step starts: the step says
// what is missing, and what to write. A field of the form has one name,
// whether a property or a file has it.
func TestAPartNeedsAFormOfParts(t *testing.T) {
	_, srv := newAPI(t)
	h := newHarness(t)
	h.service("api", srv.URL, "")
	h.ok("a 1st ordered POST request to /echo")
	h.fails("the request payload part file is an image/jpeg requests/label-7731.bin resource",
		"start a form of parts first, with `a request payload using a multipart/form-data empty content template`")
	h.ok("a 2nd ordered POST request to /echo")
	h.ok("a request payload using an application/json empty content template for 2nd ordered request")
	h.fails("the request payload part file is an image/jpeg requests/label-7731.bin resource for 2nd ordered request",
		"a part is of a multipart/form-data payload, and the request's is application/json")
	h.ok("a 3rd ordered POST request to /echo")
	h.ok("a request payload using a multipart/form-data empty content template for 3rd ordered request")
	h.fails("the request payload part file is an image/jpeg requests/no-such-file.png resource for 3rd ordered request", "no-such-file.png")
	h.ok(`the request payload property caption is "Dented corner" for 3rd ordered request`)
	h.fails("the request payload part caption is an image/jpeg requests/label-7731.bin resource for 3rd ordered request",
		"the request payload has the property caption already")
	h.ok("the request payload part file is an image/jpeg requests/label-7731.bin resource for 3rd ordered request")
	h.fails("the request payload part file is an image/png requests/label-7731.bin resource for 3rd ordered request",
		"the request payload has the part file already")
	// A property a later step gives the file's name is found as the form is sent.
	h.ok(`the request payload property file is "label-7731.bin" for 3rd ordered request`)
	h.fails("the 3rd ordered request is executed", "the form has file as a property and as a file")
}

// A form of parts is held to the OpenAPI specification as a JSON payload
// is: its parts are the properties of the request body's schema, and each
// part's media type one of those the body's encoding gives its property.
func TestAFormOfPartsIsHeldToTheSpecification(t *testing.T) {
	form := []string{"a request payload using a multipart/form-data empty content template"}
	to := []string{"a POST request to /api/parcels/PX-4101/photos"}
	send := []string{"the request is executed"}
	file := func(mediaType string) []string {
		return []string{"the request payload part file is a " + mediaType + " requests/label-7731.bin resource"}
	}
	runValidationCases(t, "photos31.yaml", []validationCase{
		{"a file and its caption", [][]string{to, form, file("image/jpeg"), {`the request payload property caption is "Dented corner"`}, send}, nil},
		{"a file alone, of the other media type", [][]string{to, form, file("image/png"), send}, nil},
		{"with a number", [][]string{to, form, file("image/png"), {"the request payload property copies is 2"}, send}, nil},
		{
			"no file",
			[][]string{to, form, {`the request payload property caption is "Dented corner"`}, send},
			[]string{"validation.request.body.schema.required"},
		},
		{"a caption too long", [][]string{
			to, form, file("image/jpeg"),
			{`the request payload property caption is "A corner of the parcel was dented when it arrived"`},
			send,
		}, []string{"validation.request.body.schema.maxLength"}},
		{
			"a number that is none",
			[][]string{to, form, file("image/jpeg"), {`the request payload property copies is "two"`}, send},
			[]string{"validation.request.body.schema.type"},
		},
		{
			"a number too small",
			[][]string{to, form, file("image/jpeg"), {"the request payload property copies is 0"}, send},
			[]string{"validation.request.body.schema.minimum"},
		},
		{
			"a file of a media type the specification does not give it",
			[][]string{to, form, file("application/pdf"), send},
			[]string{"validation.request.body.part.contentType.notAllowed"},
		},
		{"a form written out in a file, without its file", [][]string{
			to,
			{"the request header Content-Type is 'multipart/form-data; boundary=parcel-7731'"},
			{"a request payload using a multipart/form-data requests/claim-7731.form-data resource"},
			send,
		}, []string{"validation.request.body.schema.required"}},
		{"a form written out in a file, sent without its boundary", [][]string{
			to, {"a request payload using a multipart/form-data requests/claim-7731.form-data resource"}, send,
		}, []string{"validation.request.body.schema.invalidJson"}},
		{"a payload of another media type", [][]string{
			to, {"a request payload using an application/json empty content template"}, send,
		}, []string{"validation.request.contentType.notAllowed"}},
	})
}

// A media type is one of an encoding's when the list names it or a range it
// is in.
func TestAPartsMediaTypeIsOneOfItsEncodings(t *testing.T) {
	for _, tc := range []struct {
		sent, list string
		want       bool
	}{
		{"image/jpeg", "image/png, image/jpeg", true},
		{"image/jpeg", "image/*", true},
		{"image/jpeg", "*/*", true},
		{"image/jpeg", "IMAGE/JPEG; q=1", true},
		{"application/pdf", "image/png, image/jpeg", false},
		{"application/pdf", "image/*", false},
		{"text/plain", "", false},
	} {
		if got := mediaTypeIn(tc.sent, tc.list); got != tc.want {
			t.Errorf("%s in %q: %v, want %v", tc.sent, tc.list, got, tc.want)
		}
	}
}
