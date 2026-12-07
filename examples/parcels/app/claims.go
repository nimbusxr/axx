package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// A shop claims for a parcel that arrived damaged. Its system sends the photos it has of the
// parcel, as a person's browser sends a form's file, and then files the claim, which names the
// photos that show the damage by the ids the service gave them:
//
//	POST /api/parcels/{reference}/damage-photos  a photo, a form's file, with its caption
//	POST /api/parcels/{reference}/damage-claims  the claim, with the ids of its photos
//
// The photos are kept with the ones recipients send from the tracking page (portal.go).
func (s *service) claimRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/parcels/{reference}/damage-photos", s.damagePhoto)
	mux.HandleFunc("POST /api/parcels/{reference}/damage-claims", s.damageClaim)
}

// maxPhotoCaption is how many characters a photo's caption has at most.
const maxPhotoCaption = 120

// photoTypes are the images a photo of a damaged parcel can be, each with the bytes such a
// file starts with. The service looks at the file, and not at its name or at what it is sent
// as: shops' systems are known to send every photo as a JPEG.
var photoTypes = map[string][]byte{
	"image/jpeg": {0xFF, 0xD8, 0xFF},
	"image/png":  {0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'},
}

// DamagePhoto is a photo of a parcel that arrived damaged.
type DamagePhoto struct {
	ID          int64     `json:"id"`
	Reference   string    `json:"reference"`
	Name        string    `json:"name"`
	ContentType string    `json:"contentType"`
	Size        int       `json:"size"`
	Caption     string    `json:"caption,omitempty"`
	ReceivedAt  time.Time `json:"receivedAt"`
}

// DamageClaim is a shop's claim for a parcel that arrived damaged.
type DamageClaim struct {
	ID          int64     `json:"id"`
	Reference   string    `json:"reference"`
	Description string    `json:"description"`
	Photos      []int64   `json:"photos"`
	FiledAt     time.Time `json:"filedAt"`
}

// A photo is refused for what it is before the service looks for its parcel.
func (s *service) damagePhoto(w http.ResponseWriter, r *http.Request) {
	ref := r.PathValue("reference")
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "multipart/form-data" {
		problem(w, r, http.StatusUnsupportedMediaType, "a photo is sent as a form (multipart/form-data), the photo as its file")
		return
	}
	// The photo, and a little more for the form around it.
	r.Body = http.MaxBytesReader(w, r.Body, maxDamagePhoto+64<<10)
	if err := r.ParseMultipartForm(maxDamagePhoto); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			problem(w, r, http.StatusRequestEntityTooLarge, "a photo is 10 MB at most")
			return
		}
		problem(w, r, http.StatusBadRequest, "the form cannot be read: "+err.Error())
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	files := r.MultipartForm.File["file"]
	if len(files) != 1 {
		problem(w, r, http.StatusBadRequest, "a photo is the form's file: one file")
		return
	}
	contentType, _, _ := strings.Cut(files[0].Header.Get("Content-Type"), ";")
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	starts, ok := photoTypes[contentType]
	if !ok {
		problem(w, r, http.StatusUnsupportedMediaType, "a photo is a JPEG or a PNG")
		return
	}
	f, err := files[0].Open()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	content, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(content) > maxDamagePhoto {
		problem(w, r, http.StatusRequestEntityTooLarge, "a photo is 10 MB at most")
		return
	}
	if !bytes.HasPrefix(content, starts) {
		problem(w, r, http.StatusUnsupportedMediaType, fmt.Sprintf("the file %s is not the %s it is sent as", files[0].Filename, contentType))
		return
	}
	caption := strings.TrimSpace(r.FormValue("caption"))
	if utf8.RuneCountInString(caption) > maxPhotoCaption {
		problem(w, r, http.StatusBadRequest, fmt.Sprintf("a photo's caption has %d characters at most", maxPhotoCaption))
		return
	}
	if _, err := s.store.Get(r.Context(), ref); errors.Is(err, errNotFound) {
		problem(w, r, http.StatusNotFound, "no parcel "+ref)
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	photo, err := s.store.KeepDamagePhoto(r.Context(), ref, files[0].Filename, contentType, caption, content)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("damage photo received from a shop", "reference", ref, "photo", photo.ID, "bytes", photo.Size)
	writeJSON(w, http.StatusCreated, photo)
}

func (s *service) damageClaim(w http.ResponseWriter, r *http.Request) {
	ref := r.PathValue("reference")
	var in struct {
		Description string  `json:"description"`
		Photos      []int64 `json:"photos"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in); err != nil {
		problem(w, r, http.StatusBadRequest, "a claim says what is damaged and names its photos by their ids")
		return
	}
	in.Description = strings.TrimSpace(in.Description)
	if in.Description == "" || utf8.RuneCountInString(in.Description) > 500 {
		problem(w, r, http.StatusBadRequest, "a claim says what is damaged, in 500 characters at most")
		return
	}
	if len(in.Photos) == 0 || len(in.Photos) > 10 {
		problem(w, r, http.StatusBadRequest, "a claim names its photos: one at least, and ten at most")
		return
	}
	if _, err := s.store.Get(r.Context(), ref); errors.Is(err, errNotFound) {
		problem(w, r, http.StatusNotFound, "no parcel "+ref)
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	claim, err := s.store.FileDamageClaim(r.Context(), ref, in.Description, in.Photos)
	var missing *noPhotoError
	if errors.As(err, &missing) {
		problem(w, r, http.StatusBadRequest, missing.Error())
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("damage claim filed", "reference", ref, "claim", claim.ID, "photos", len(claim.Photos))
	writeJSON(w, http.StatusCreated, claim)
}

// noPhotoError is a claim that names a photo its parcel does not have.
type noPhotoError struct {
	reference string
	photo     int64
}

func (e *noPhotoError) Error() string {
	return fmt.Sprintf("parcel %s has no photo %d", e.reference, e.photo)
}

// KeepDamagePhoto keeps a photo a shop sent of a parcel that arrived damaged, and says which
// id it has.
func (s *store) KeepDamagePhoto(ctx context.Context, ref, name, contentType, caption string, content []byte) (*DamagePhoto, error) {
	p := &DamagePhoto{Reference: ref, Name: name, ContentType: contentType, Size: len(content), Caption: caption}
	err := s.pool.QueryRow(ctx, `INSERT INTO parcels.damage_photos (reference, name, content_type, size_bytes, caption, content)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, received_at`, ref, name, contentType, len(content), caption, content).Scan(&p.ID, &p.ReceivedAt)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// FileDamageClaim keeps a shop's claim for a parcel, whose photos are all that parcel's.
func (s *store) FileDamageClaim(ctx context.Context, ref, description string, photos []int64) (*DamageClaim, error) {
	for _, id := range photos {
		var found bool
		err := s.pool.QueryRow(ctx, `SELECT true FROM parcels.damage_photos WHERE id = $1 AND reference = $2`, id, ref).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &noPhotoError{reference: ref, photo: id}
		}
		if err != nil {
			return nil, err
		}
	}
	list, err := json.Marshal(photos)
	if err != nil {
		return nil, err
	}
	c := &DamageClaim{Reference: ref, Description: description, Photos: photos}
	err = s.pool.QueryRow(ctx, `INSERT INTO parcels.damage_claims (reference, description, photos)
		VALUES ($1, $2, $3) RETURNING id, filed_at`, ref, description, list).Scan(&c.ID, &c.FiledAt)
	if err != nil {
		return nil, err
	}
	return c, nil
}
