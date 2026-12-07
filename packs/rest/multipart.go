package rest

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"path"
	"strings"

	"github.com/nimbusxr/axx/internal/compat/javafmt"
	"github.com/nimbusxr/axx/internal/compat/jsonx"
)

// A multipart/form-data payload is a form whose fields are parts: the
// properties of the payload, each a part of text, as a form-encoded
// payload's are its fields, and the files the part step adds, each a part
// with its file's name and the media type the step gives it. The media type
// is the step's and is never read from the file or its name: a file sent as
// what it is not is what a service that looks at the file's own bytes is
// tested with.

// mimeMultipart is the media type of a form whose fields are parts.
const mimeMultipart = "multipart/form-data"

// part is a file a multipart payload has as one of its parts.
type part struct {
	// name is the form field's, mimeType the part's Content-Type as the
	// step wrote it, and filename the file's own name.
	name, mimeType, filename string
	body                     []byte
	// after is how many properties the payload had when the part was
	// added: the parts are sent in the order the steps set them.
	after int
}

// addPart adds a file to a request's multipart payload, as a part of its
// own: after the properties the payload has so far.
func addPart(r *Request, name, mimeType, file string, body []byte) error {
	if r.Payload == nil {
		return errors.New("the request payload is not set: start a form of parts first, with " +
			"`a request payload using a multipart/form-data empty content template`")
	}
	if mediaTypeOf(r.MimeType) != mimeMultipart {
		return fmt.Errorf("a part is of a multipart/form-data payload, and the request's is %s: a file that is the whole "+
			"payload is `a request payload using a(n) {mimeType} {filepath} resource`, and a form of parts starts with "+
			"`a request payload using a multipart/form-data empty content template`", r.MimeType)
	}
	doc, err := jsonx.Parse(*r.Payload)
	obj, ok := doc.(*jsonx.Object)
	if err != nil || !ok {
		return errors.New("the request payload is a form written out in a file, which is sent as it is: a form that takes parts starts with " +
			"`a request payload using a multipart/form-data empty content template`")
	}
	if _, has := obj.Get(name); has {
		return fmt.Errorf("the request payload has the property %s already: a part and a property are both fields of the form, and a field has one name", name)
	}
	for _, p := range r.parts {
		if p.name == name {
			return fmt.Errorf("the request payload has the part %s already", name)
		}
	}
	r.parts = append(r.parts, part{name: name, mimeType: mimeType, filename: path.Base(strings.ReplaceAll(file, `\`, "/")), body: body, after: obj.Len()})
	return nil
}

// isObject reports whether a payload is a JSON object, whose properties a
// form's parts are.
func isObject(payload string) bool {
	doc, err := jsonx.Parse(payload)
	if err != nil {
		return false
	}
	_, ok := doc.(*jsonx.Object)
	return ok
}

// multipartBody is a multipart payload as it is sent: its properties and
// its files as the parts of a form, in the order the steps set them, with
// the Content-Type that names the boundary between them. header is the
// Content-Type the scenario gave the request, if it gave one, which stays:
// a multipart one is given the boundary, or the parts the boundary it
// names, and any other is sent as it is written. said is the payload for a
// person: each part in a line, a file by its name, its media type and its
// size, as a file's bytes are nothing to read.
func multipartBody(payload string, files []part, header string) (body []byte, contentType, said string, err error) {
	doc, err := jsonx.Parse(payload)
	if err != nil {
		return nil, "", "", err
	}
	obj, ok := doc.(*jsonx.Object)
	if !ok {
		return nil, "", "", errors.New("the payload is no JSON object, whose properties are the form's parts")
	}
	for _, p := range files {
		if _, has := obj.Get(p.name); has {
			return nil, "", "", fmt.Errorf("the form has %s as a property and as a file: a field has one name", p.name)
		}
	}
	var buf bytes.Buffer
	var lines []string
	w := multipart.NewWriter(&buf)
	if contentType, err = formContentType(header, w); err != nil {
		return nil, "", "", err
	}
	file := func(p part) error {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", disposition(p.name, p.filename))
		h.Set("Content-Type", p.mimeType)
		pw, err := w.CreatePart(h)
		if err != nil {
			return err
		}
		_, err = pw.Write(p.body)
		lines = append(lines, fmt.Sprintf("%s: %s (%s, %d bytes)", p.name, p.filename, p.mimeType, len(p.body)))
		return err
	}
	keys := obj.Keys()
	next := 0
	for i := 0; i <= len(keys); i++ {
		for next < len(files) && (files[next].after <= i || i == len(keys)) {
			if err := file(files[next]); err != nil {
				return nil, "", "", err
			}
			next++
		}
		if i == len(keys) {
			break
		}
		v, _ := obj.Get(keys[i])
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", disposition(keys[i], ""))
		// A scalar is its text, as a form-encoded payload has it; an object
		// or an array its JSON, said to be JSON.
		text := javafmt.ValueOf(v)
		switch v.(type) {
		case *jsonx.Object, *jsonx.Array, []any:
			text = jsonx.MarshalValue(v)
			h.Set("Content-Type", "application/json")
		}
		pw, err := w.CreatePart(h)
		if err != nil {
			return nil, "", "", err
		}
		if _, err := pw.Write([]byte(text)); err != nil {
			return nil, "", "", err
		}
		lines = append(lines, keys[i]+": "+text)
	}
	if err := w.Close(); err != nil {
		return nil, "", "", err
	}
	return buf.Bytes(), contentType, strings.Join(lines, "\n"), nil
}

// formContentType is the Content-Type a form of parts is sent with, and
// sets the boundary its parts are written with. Without a header of the
// scenario's it is multipart/form-data with the writer's boundary. A
// multipart header of the scenario's stays, with that boundary, or with its
// own, which the parts are then written with; a header of another media
// type is the scenario's to send, as it is written.
func formContentType(header string, w *multipart.Writer) (string, error) {
	if strings.TrimSpace(header) == "" {
		return w.FormDataContentType(), nil
	}
	// A header that is no media type has none, and is the scenario's too.
	mt, params, _ := mime.ParseMediaType(header)
	if !strings.HasPrefix(mt, "multipart/") {
		return header, nil
	}
	if params == nil {
		params = map[string]string{}
	}
	if boundary := params["boundary"]; boundary != "" {
		if err := w.SetBoundary(boundary); err != nil {
			return "", fmt.Errorf("the Content-Type header's boundary %q cannot stand between the parts of a form: %w", boundary, err)
		}
		return header, nil
	}
	params["boundary"] = w.Boundary()
	return mime.FormatMediaType(mt, params), nil
}

// fieldEscaper writes a field's name or a file's as a browser's form does:
// as it is, in UTF-8, but for the quote and the line ends, which would end
// it.
var fieldEscaper = strings.NewReplacer(`"`, "%22", "\r", "%0D", "\n", "%0A")

// disposition is the Content-Disposition of a part of a form: its field's
// name and, for a file, the file's.
func disposition(name, filename string) string {
	d := `form-data; name="` + fieldEscaper.Replace(name) + `"`
	if filename != "" {
		d += `; filename="` + fieldEscaper.Replace(filename) + `"`
	}
	return d
}

// partTypeKey is the finding of a part of a form sent with a media type the
// specification does not give its property.
const partTypeKey = "validation.request.body.part.contentType.notAllowed"

// partTypes holds the parts of a form to the media types the specification
// gives them, in the request body's `encoding`: a part sent with a media
// type its property's `contentType` does not list is a finding. A part the
// specification gives no media type is held to none: what OpenAPI takes one
// for by default is what a client that says nothing sends, and a service
// takes more than that.
func (s *spec) partTypes(ex *Exchange) []Issue {
	contentType := ex.RequestHeader.Get("Content-Type")
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil || mt != mimeMultipart || params["boundary"] == "" {
		return nil
	}
	media, err := s.mediaType(ex.Method, ex.validationPath, contentType)
	if err != nil || media == nil || media.Encoding == nil {
		return nil
	}
	var issues []Issue
	reader := multipart.NewReader(bytes.NewReader(ex.RequestBody), params["boundary"])
	for {
		p, err := reader.NextPart()
		if err != nil {
			break
		}
		enc, has := media.Encoding.Get(p.FormName())
		if !has || enc == nil || strings.TrimSpace(enc.ContentType) == "" {
			continue
		}
		// A part that says none is plain text.
		sent := mediaTypeOf(p.Header.Get("Content-Type"))
		if sent == "" {
			sent = "text/plain"
		}
		if !mediaTypeIn(sent, enc.ContentType) {
			issues = append(issues, Issue{Key: partTypeKey, Message: fmt.Sprintf(
				"Part '%s' of the request body has the content type '%s', and the specification gives it '%s'", p.FormName(), sent, enc.ContentType)})
		}
	}
	return issues
}

// mediaTypeIn reports whether a media type is one of a list of them, as an
// encoding's contentType lists them: with commas between, each a media type
// or a range of them (image/*).
func mediaTypeIn(mediaType, list string) bool {
	kind, _, _ := strings.Cut(mediaType, "/")
	for _, allowed := range strings.Split(list, ",") {
		switch allowed = mediaTypeOf(strings.TrimSpace(allowed)); allowed {
		case mediaType, "*/*", kind + "/*":
			return true
		}
	}
	return false
}
