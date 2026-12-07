package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

// A photo of a damaged parcel is a form's file, a JPEG or a PNG that is what it is sent as,
// with a caption of 120 characters at most: anything else is refused before the service looks
// for the parcel.
func TestADamagePhotoIsTheImageItIsSentAs(t *testing.T) {
	s := &service{}
	mux := http.NewServeMux()
	s.claimRoutes(mux)
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 16, 'J', 'F', 'I', 'F', 0}
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0, 0, 13}
	type file struct {
		field, name, contentType string
		body                     []byte
	}
	send := func(files []file, caption string) (int, string) {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for _, f := range files {
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", `form-data; name="`+f.field+`"; filename="`+f.name+`"`)
			h.Set("Content-Type", f.contentType)
			w, err := form.CreatePart(h)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write(f.body)
		}
		if caption != "" {
			_ = form.WriteField("caption", caption)
		}
		_ = form.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/parcels/PX-DMG-3101/damage-photos", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var answer struct {
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &answer)
		return rec.Code, answer.Detail
	}
	for _, c := range []struct {
		name    string
		files   []file
		caption string
		want    int
		detail  string
	}{
		{"no file", nil, "The box's corner, crushed", http.StatusBadRequest, "a photo is the form's file: one file"},
		{"a file under another name", []file{{"photo", "crushed-corner.jpg", "image/jpeg", jpeg}}, "", http.StatusBadRequest, "a photo is the form's file: one file"},
		{"two files", []file{{"file", "a.jpg", "image/jpeg", jpeg}, {"file", "b.jpg", "image/jpeg", jpeg}}, "", http.StatusBadRequest, "a photo is the form's file: one file"},
		{"a PDF", []file{{"file", "claim.pdf", "application/pdf", []byte("%PDF-1.4\n")}}, "", http.StatusUnsupportedMediaType, "a photo is a JPEG or a PNG"},
		{"a PNG sent as a JPEG", []file{{"file", "crushed-corner.png", "image/jpeg", png}}, "", http.StatusUnsupportedMediaType, "the file crushed-corner.png is not the image/jpeg it is sent as"},
		{"a JPEG sent as a PNG", []file{{"file", "crushed-corner.jpg", "image/png", jpeg}}, "", http.StatusUnsupportedMediaType, "the file crushed-corner.jpg is not the image/png it is sent as"},
		{"an empty file", []file{{"file", "crushed-corner.jpg", "image/jpeg", nil}}, "", http.StatusUnsupportedMediaType, "the file crushed-corner.jpg is not the image/jpeg it is sent as"},
		{"a caption too long", []file{{"file", "crushed-corner.jpg", "image/jpeg", jpeg}}, strings.Repeat("x", maxPhotoCaption+1), http.StatusBadRequest, "a photo's caption has 120 characters at most"},
		{"a photo too large", []file{{"file", "crushed-corner.jpg", "image/jpeg", append(bytes.Clone(jpeg), make([]byte, maxDamagePhoto+128<<10)...)}}, "", http.StatusRequestEntityTooLarge, "a photo is 10 MB at most"},
	} {
		if got, detail := send(c.files, c.caption); got != c.want || detail != c.detail {
			t.Errorf("%s: %d %q, want %d %q", c.name, got, detail, c.want, c.detail)
		}
	}

	// A photo that is no form at all.
	req := httptest.NewRequest(http.MethodPost, "/api/parcels/PX-DMG-3101/damage-photos", bytes.NewReader(jpeg))
	req.Header.Set("Content-Type", "image/jpeg")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("a photo that is no form: %d", rec.Code)
	}
}

// A claim says what is damaged and names one photo at least: one that does not is refused
// before the service looks for the parcel.
func TestADamageClaimNamesItsPhotos(t *testing.T) {
	s := &service{}
	mux := http.NewServeMux()
	s.claimRoutes(mux)
	for body, want := range map[string]string{
		`{"description": "The box's corner is crushed."}`:                                      "a claim names its photos: one at least, and ten at most",
		`{"description": "The box's corner is crushed.", "photos": []}`:                        "a claim names its photos: one at least, and ten at most",
		`{"description": " ", "photos": [17]}`:                                                 "a claim says what is damaged, in 500 characters at most",
		`{"description": "The box's corner is crushed.", "photos": "17"}`:                      "a claim says what is damaged and names its photos by their ids",
		`{"description": "The box's corner is crushed.", "photos": [1,2,3,4,5,6,7,8,9,10,11]}`: "a claim names its photos: one at least, and ten at most",
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/parcels/PX-DMG-3102/damage-claims", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var answer struct {
			Detail string `json:"detail"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &answer)
		if rec.Code != http.StatusBadRequest || answer.Detail != want {
			t.Errorf("%s: %d %q, want 400 %q", body, rec.Code, answer.Detail, want)
		}
	}
}
