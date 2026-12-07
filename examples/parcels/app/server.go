package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/goccy/go-yaml"
)

//go:embed openapi.yaml
var openapiYAML []byte

// asyncapiYAML is the contract of the messages the service sends and hears.
//
//go:embed asyncapi.yaml
var asyncapiYAML []byte

const maxWeightGrams = 30000

var (
	referencePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{2,39}$`)
	countryPattern   = regexp.MustCompile(`^[A-Z]{2}$`)
	serviceLevels    = map[string]bool{"STANDARD": true, "EXPRESS": true}
)

type service struct {
	store    *store
	tracking *trackingStore
	address  *addressClient
	rating   *ratingClient
	courier  *courierClient
	events   *events
	printing *printing
	labels   labeler
	rec      *recorder
	cache    *cache
	mail     *mailer
	log      *slog.Logger

	assistant *assistant    // the parcel assistant, which asks a model
	mcp       *parcelsMCP   // the parcels MCP server, for AI assistants
	agent     *parcelsAgent // the parcels A2A agent, for other agents
	publicURL string        // where other agents reach the service

	// portalModels and portalVendor are the folders of the models the
	// portal's pages run themselves, and of what runs them.
	portalModels, portalVendor string

	courierKey      []byte                    // signs the courier's callbacks
	shopTokenKey    []byte                    // signs the shops' tokens
	shopClients     map[string]string         // the shops' client credentials
	courierTokenKey []byte                    // signs the tokens of the couriers' app
	couriers        map[string]courierAccount // who can sign in to the couriers' app
	vans            vans                      // where the couriers' vans are
}

// registration is a parcel to register, from the API or a manifest line.
type registration struct {
	Reference    string
	Sender       string
	WeightGrams  int
	ServiceLevel string
	Recipient    Recipient
	Source       string // api | manifest | portal
	ManifestID   string
	LineID       string
	// Extra details the registration records (the portal's delivery preferences).
	Extra map[string]any
}

type undeliverableError struct{ reason string }

func (e *undeliverableError) Error() string { return "address not deliverable: " + e.reason }

type upstreamError struct{ err error }

func (e *upstreamError) Error() string { return "address service unavailable: " + e.err.Error() }

var errNotChangeable = errors.New("not changeable")

// register runs the rules shared by the API and the manifest importer:
// duplicate check, address check, storage, the ParcelRegistered event and,
// for an express parcel, the courier's collection.
func (s *service) register(ctx context.Context, r registration) (*Parcel, error) {
	if existing, err := s.store.Get(ctx, r.Reference); err == nil {
		return existing, errDuplicate
	} else if !errors.Is(err, errNotFound) {
		return nil, err
	}
	var zone string
	err := inSpan(ctx, "check address", func(ctx context.Context) error {
		var err error
		zone, err = s.zone(ctx, r.Recipient.Country, r.Recipient.Postcode)
		return err
	})
	if err != nil {
		return nil, err
	}
	details := map[string]any{"source": r.Source, "zone": zone}
	for k, v := range r.Extra {
		details[k] = v
	}
	if r.Source == "manifest" {
		details["manifestId"] = r.ManifestID
		details["lineId"] = r.LineID
	}
	var p *Parcel
	err = inSpan(ctx, "store parcel", func(ctx context.Context) error {
		var err error
		p, err = s.store.Insert(ctx, &Parcel{
			Reference: r.Reference, Sender: r.Sender, WeightGrams: r.WeightGrams, ServiceLevel: r.ServiceLevel, Recipient: r.Recipient,
		}, details)
		return err
	})
	if err != nil {
		return nil, err
	}
	countRegistered(ctx, p)
	s.log.InfoContext(ctx, "parcel registered", "reference", p.Reference, "sender", p.Sender)
	ev := parcelRegistered{
		Reference: p.Reference, Sender: p.Sender, WeightGrams: p.WeightGrams, ServiceLevel: p.ServiceLevel,
		Zone: zone, Source: r.Source, RegisteredAt: p.CreatedAt,
	}
	if err := s.events.publishRegistered(ctx, ev); err != nil {
		s.log.Error("publishing ParcelRegistered failed", "reference", p.Reference, "err", err)
	}
	if err := s.events.publishState(ctx, p); err != nil {
		s.log.Error("publishing the parcel's state failed", "reference", p.Reference, "err", err)
	}
	if err := s.printing.printJob(ctx, p); err != nil {
		s.log.Error("sending the label to the printers failed", "reference", p.Reference, "err", err)
	}
	s.mailRegistered(ctx, p)
	// An express parcel is collected by the courier the day it is registered.
	if p.ServiceLevel == "EXPRESS" {
		if err := s.courier.book(ctx, p); err != nil {
			s.log.Error("booking the courier failed", "reference", p.Reference, "err", err)
		}
	}
	return p, nil
}

// zone asks the address service where a postcode is delivered from.
func (s *service) zone(ctx context.Context, country, postcode string) (string, error) {
	v, err := s.address.check(ctx, country, postcode)
	if err != nil {
		return "", &upstreamError{err}
	}
	if !v.Deliverable {
		reason := v.Reason
		if reason == "" {
			reason = "rejected by the address service"
		}
		return "", &undeliverableError{reason}
	}
	return v.Zone, nil
}

func (s *service) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "UP"})
	})
	openapiJSON := sync.OnceValues(func() ([]byte, error) { return yaml.YAMLToJSON(openapiYAML) })
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, r *http.Request) {
		b, err := openapiJSON()
		if err != nil {
			s.fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("GET /asyncapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(asyncapiYAML)
	})
	mux.HandleFunc("POST /rpc", s.depotRPC)
	// The parcels subgraph: POST for queries and mutations, GET to open a
	// graphql-ws subscription.
	graphQL := graphHandler(&parcelsGraph{store: s.store, tracking: s.tracking, log: s.log})
	mux.Handle("POST /graphql", graphQL)
	mux.Handle("GET /graphql", graphQL)
	mux.HandleFunc("POST /api/quotes", s.quote)
	mux.HandleFunc("POST /api/parcels", s.create)
	mux.HandleFunc("GET /api/parcels", s.list)
	mux.HandleFunc("GET /api/parcels/{reference}", s.get)
	mux.HandleFunc("PATCH /api/parcels/{reference}", s.update)
	mux.HandleFunc("DELETE /api/parcels/{reference}", s.remove)
	mux.HandleFunc("GET /api/parcels/{reference}/tracking", s.trackingView)
	mux.HandleFunc("GET /api/parcels/{reference}/events", s.trackingEvents)
	mux.HandleFunc("GET /api/parcels/{reference}/label", s.label)
	s.claimRoutes(mux)
	mux.HandleFunc("POST /api/courier/callbacks", s.courierCallback)
	mux.HandleFunc("GET /api/shops/{shop}/parcels", s.shopParcels)
	mux.HandleFunc("POST /oauth/token", s.issueToken)
	mux.HandleFunc("POST /api/assistant/address", s.assistant.address)
	mux.HandleFunc("POST /api/assistant/questions", s.assistant.question)
	mux.Handle("/mcp", s.mcp.handler())
	s.agent.routes(mux, s.publicURL)
	s.courierRoutes(mux)
	s.portalRoutes(mux)
	return s.logRequests(mux)
}

func (s *service) logRequests(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		h.ServeHTTP(rw, r)
		if r.URL.Path != "/health" {
			s.log.Info("request", "method", r.Method, "path", r.URL.RequestURI(), "status", rw.status, "ms", time.Since(start).Milliseconds())
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Unwrap lets the tracking page's websocket take over the connection.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Flush lets a stream send as it goes: the agent's streams check for it.
func (w *statusWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (s *service) quote(w http.ResponseWriter, r *http.Request) {
	body, err := decodeObject(r)
	if err != nil {
		problem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	var errs []string
	level := "STANDARD"
	weight, errs := weightOf(body, true, errs)
	if lvl, ok := body["serviceLevel"]; ok {
		level, errs = serviceLevel(lvl, errs)
	}
	var country, postcode string
	if m, ok := body["recipient"].(map[string]any); ok {
		var e []string
		postcode, e = str(m, "postcode", true, nil)
		errs = append(errs, inRecipient(e)...)
		country, e = str(m, "country", true, nil)
		errs = append(errs, inRecipient(e)...)
	} else {
		errs = append(errs, "recipient is required")
	}
	if len(errs) > 0 {
		problem(w, r, http.StatusBadRequest, strings.Join(errs, "; "))
		return
	}
	zone, err := s.zone(r.Context(), country, postcode)
	if s.addressFailed(w, r, err) {
		return
	}
	q, err := s.priceFor(r.Context(), zone, country, level, weight)
	if msg, refused := ratingMessage(err); msg != "" {
		if refused {
			problem(w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		s.log.Warn("rating failed", "country", country, "err", err)
		problem(w, r, http.StatusBadGateway, "the rating service is unavailable; try again later")
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *service) create(w http.ResponseWriter, r *http.Request) {
	body, err := decodeObject(r)
	if err != nil {
		problem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	reg := registration{Source: "api", ServiceLevel: "STANDARD"}
	var errs []string
	reg.Reference, errs = str(body, "reference", true, errs)
	if reg.Reference != "" && !referencePattern.MatchString(reg.Reference) {
		errs = append(errs, "reference must match "+referencePattern.String())
	}
	reg.Sender, errs = str(body, "sender", true, errs)
	if _, ok := body["sender"]; ok && strings.TrimSpace(reg.Sender) == "" {
		errs = append(errs, "sender must not be empty")
	}
	reg.WeightGrams, errs = weightOf(body, true, errs)
	if lvl, ok := body["serviceLevel"]; ok {
		reg.ServiceLevel, errs = serviceLevel(lvl, errs)
	}
	if rec, ok := body["recipient"]; ok {
		reg.Recipient, errs = recipient(rec, errs)
	} else {
		errs = append(errs, "recipient is required")
	}
	var note string
	if note, errs = str(body, "deliveryNote", false, errs); len([]rune(note)) > maxDeliveryNote {
		errs = append(errs, fmt.Sprintf("deliveryNote has at most %d characters", maxDeliveryNote))
	} else if note = strings.TrimSpace(note); note != "" {
		reg.Extra = map[string]any{"deliveryNote": note}
	}
	if len(errs) > 0 {
		problem(w, r, http.StatusBadRequest, strings.Join(errs, "; "))
		return
	}
	// A retry of a registration its shop already made is answered with the
	// parcel it made.
	key := r.Header.Get("Idempotency-Key")
	if key != "" {
		if ref, ok := s.cache.registered(r.Context(), reg.Sender, key); ok {
			if p, err := s.store.Get(r.Context(), ref); err == nil {
				w.Header().Set("Location", "/api/parcels/"+p.Reference)
				writeJSON(w, http.StatusOK, p)
				return
			}
		}
	}
	p, err := s.register(r.Context(), reg)
	if err == nil && key != "" {
		s.cache.keepRegistered(r.Context(), reg.Sender, key, p.Reference)
	}
	switch {
	case errors.Is(err, errDuplicate):
		s.refused(reg.Reference, "already registered")
		problem(w, r, http.StatusConflict, fmt.Sprintf("parcel %s is already registered", reg.Reference))
	case errors.Is(err, errUnavailable):
		s.refused(reg.Reference, "the database keeps failing")
		w.Header().Set("Retry-After", "5")
		problem(w, r, http.StatusServiceUnavailable, "the parcel could not be stored; try again later")
	case s.addressFailed(w, r, err):
		var und *undeliverableError
		if errors.As(err, &und) {
			s.refused(reg.Reference, und.Error())
		} else {
			s.refused(reg.Reference, "the address service is unavailable")
		}
	case err != nil:
		s.fail(w, r, err)
	default:
		w.Header().Set("Location", "/api/parcels/"+p.Reference)
		writeJSON(w, http.StatusCreated, p)
	}
}

// refused logs a registration the service turned down: it is not stored
// and not announced.
func (s *service) refused(reference, reason string) {
	s.log.Info("registration refused; not announced", "reference", reference, "reason", reason)
}

// addressFailed answers the address check's errors (422, 502) and reports
// whether it did.
func (s *service) addressFailed(w http.ResponseWriter, r *http.Request, err error) bool {
	var und *undeliverableError
	var up *upstreamError
	switch {
	case errors.As(err, &und):
		problem(w, r, http.StatusUnprocessableEntity, und.Error())
	case errors.As(err, &up):
		s.log.Warn("address check failed", "err", up.err)
		problem(w, r, http.StatusBadGateway, "the address service is unavailable; try again later")
	default:
		return false
	}
	return true
}

func (s *service) get(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.Get(r.Context(), r.PathValue("reference"))
	if s.notFound(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *service) list(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.List(r.Context(), r.URL.Query().Get("sender"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *service) update(w http.ResponseWriter, r *http.Request) {
	body, err := decodeObject(r)
	if err != nil {
		problem(w, r, http.StatusBadRequest, err.Error())
		return
	}
	var errs []string
	for k := range body {
		if k != "weightGrams" && k != "serviceLevel" && k != "recipient" {
			errs = append(errs, k+" cannot be changed")
		}
	}
	if len(errs) > 0 {
		problem(w, r, http.StatusBadRequest, strings.Join(errs, "; "))
		return
	}
	out, err := s.store.Change(r.Context(), r.PathValue("reference"), func(p *Parcel) error {
		if _, ok := body["weightGrams"]; ok {
			p.WeightGrams, errs = weightOf(body, false, errs)
		}
		if lvl, ok := body["serviceLevel"]; ok {
			p.ServiceLevel, errs = serviceLevel(lvl, errs)
		}
		if rec, ok := body["recipient"]; ok {
			p.Recipient, errs = recipient(rec, errs)
		}
		if len(errs) > 0 {
			return errInvalid
		}
		return changeable(p)
	})
	if errors.Is(err, errInvalid) {
		problem(w, r, http.StatusBadRequest, strings.Join(errs, "; "))
		return
	}
	if s.notFound(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *service) remove(w http.ResponseWriter, r *http.Request) {
	var cancelled *Parcel
	err := s.store.Cancel(r.Context(), r.PathValue("reference"), func(p *Parcel) error {
		cancelled = p
		return changeable(p)
	})
	if s.notFound(w, r, err) {
		return
	}
	s.parcelCancelled(r.Context(), cancelled)
	w.WriteHeader(http.StatusNoContent)
}

// parcelCancelled deletes a cancelled parcel's state from the parcel-state
// topic, with a tombstone, and calls off its collection.
func (s *service) parcelCancelled(ctx context.Context, p *Parcel) {
	if err := s.events.publishStateDeleted(ctx, p.Reference); err != nil {
		s.log.Error("deleting the parcel's state failed", "reference", p.Reference, "err", err)
	}
	s.callOffCollection(ctx, p)
}

// callOffCollection tells the courier that a cancelled express parcel,
// which it was booked to collect, is not coming.
func (s *service) callOffCollection(ctx context.Context, p *Parcel) {
	if p.ServiceLevel != "EXPRESS" {
		return
	}
	if err := s.courier.cancel(ctx, p.Reference); err != nil {
		s.log.Error("calling off the courier's collection failed", "reference", p.Reference, "err", err)
	}
}

var errInvalid = errors.New("invalid change")

// changeable allows changes until the parcel is picked up.
func changeable(p *Parcel) error {
	if p.Status != "REGISTERED" {
		return fmt.Errorf("%w: parcel %s is %s", errNotChangeable, p.Reference, p.Status)
	}
	return nil
}

// trackingView answers from the cache, or from the tracking database, and
// keeps the answer in the cache: each in a span of its own.
func (s *service) trackingView(w http.ResponseWriter, r *http.Request) {
	ref, ctx := r.PathValue("reference"), r.Context()
	var cached *trackingView
	_ = inSpan(ctx, "read cache", func(ctx context.Context) error {
		cached, _ = s.cache.tracking(ctx, ref)
		return nil
	})
	if cached != nil {
		writeJSON(w, http.StatusOK, cached)
		return
	}
	var t *trackingView
	err := inSpan(ctx, "read tracking", func(ctx context.Context) error {
		var err error
		t, err = s.tracking.Get(ctx, ref)
		if errors.Is(err, errNotFound) {
			return nil // not scanned yet: not the span's error
		}
		return err
	})
	if err == nil && t == nil {
		err = errNotFound
	}
	if errors.Is(err, errNotFound) {
		if _, perr := s.store.Get(ctx, ref); perr == nil {
			t, err = &trackingView{ParcelRef: ref, Status: "REGISTERED"}, nil
		} else {
			problem(w, r, http.StatusNotFound, fmt.Sprintf("no tracking for parcel %s", ref))
			return
		}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	_ = inSpan(ctx, "keep in cache", func(ctx context.Context) error {
		s.cache.keepTracking(ctx, t)
		return nil
	})
	writeJSON(w, http.StatusOK, t)
}

func (s *service) label(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.Get(r.Context(), r.PathValue("reference"))
	if s.notFound(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, s.labels.label(p))
}

// notFound answers the store's errors and reports whether it did.
func (s *service) notFound(w http.ResponseWriter, r *http.Request, err error) bool {
	ref := r.PathValue("reference")
	switch {
	case err == nil:
		return false
	case errors.Is(err, errNotFound):
		problem(w, r, http.StatusNotFound, fmt.Sprintf("parcel %s not found", ref))
	case errors.Is(err, errLocked):
		problem(w, r, http.StatusConflict, fmt.Sprintf("parcel %s is being dispatched and cannot be changed now", ref))
	case errors.Is(err, errNotChangeable):
		problem(w, r, http.StatusConflict, fmt.Sprintf("parcel %s can no longer be changed", ref))
	case errors.Is(err, errUnavailable):
		w.Header().Set("Retry-After", "5")
		problem(w, r, http.StatusServiceUnavailable, fmt.Sprintf("parcel %s could not be changed; try again later", ref))
	default:
		s.fail(w, r, err)
	}
	return true
}

func (s *service) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request failed", "path", r.URL.Path, "err", err)
	problem(w, r, http.StatusInternalServerError, "internal error")
}

func decodeObject(r *http.Request) (map[string]any, error) {
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(http.MaxBytesReader(nil, r.Body, 1<<20)); err != nil {
		return nil, fmt.Errorf("cannot read the request body: %w", err)
	}
	dec := json.NewDecoder(&buf)
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil || body == nil {
		return nil, errors.New("the request body is not a JSON object")
	}
	return body, nil
}

// maxDeliveryNote is the longest note a recipient leaves for the courier.
const maxDeliveryNote = 500

func str(body map[string]any, key string, required bool, errs []string) (string, []string) {
	v, ok := body[key]
	if !ok || v == nil {
		if required {
			errs = append(errs, key+" is required")
		}
		return "", errs
	}
	s, ok := v.(string)
	if !ok {
		return "", append(errs, key+" must be a string")
	}
	return s, errs
}

func weightOf(body map[string]any, required bool, errs []string) (int, []string) {
	v, ok := body["weightGrams"]
	if !ok || v == nil {
		if required {
			errs = append(errs, "weightGrams is required")
		}
		return 0, errs
	}
	n, ok := v.(json.Number)
	if !ok {
		return 0, append(errs, "weightGrams must be an integer")
	}
	w, err := n.Int64()
	switch {
	case err != nil:
		return 0, append(errs, "weightGrams must be an integer")
	case w < 1:
		return 0, append(errs, "weightGrams must be at least 1")
	case w > maxWeightGrams:
		return 0, append(errs, fmt.Sprintf("weightGrams must be at most %d", maxWeightGrams))
	}
	return int(w), errs
}

func serviceLevel(v any, errs []string) (string, []string) {
	lvl, ok := v.(string)
	if !ok {
		return "", append(errs, "serviceLevel must be a string")
	}
	if !serviceLevels[lvl] {
		return "", append(errs, "serviceLevel must be one of STANDARD, EXPRESS")
	}
	return lvl, errs
}

func recipient(v any, errs []string) (Recipient, []string) {
	m, ok := v.(map[string]any)
	if !ok {
		return Recipient{}, append(errs, "recipient must be an object")
	}
	var rec Recipient
	var e []string
	rec.Name, e = str(m, "name", true, nil)
	errs = append(errs, inRecipient(e)...)
	rec.Street, e = str(m, "street", false, nil)
	errs = append(errs, inRecipient(e)...)
	rec.City, e = str(m, "city", false, nil)
	errs = append(errs, inRecipient(e)...)
	rec.Postcode, e = str(m, "postcode", true, nil)
	errs = append(errs, inRecipient(e)...)
	rec.Country, e = str(m, "country", true, nil)
	errs = append(errs, inRecipient(e)...)
	if rec.Country != "" && !countryPattern.MatchString(rec.Country) {
		errs = append(errs, "recipient.country must be an ISO 3166 alpha-2 code")
	}
	return rec, errs
}

// inRecipient prefixes the recipient's field errors.
func inRecipient(errs []string) []string {
	for i := range errs {
		errs[i] = "recipient." + errs[i]
	}
	return errs
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// problem answers with RFC 9457 problem details.
func problem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "about:blank", "title": http.StatusText(status), "status": status, "detail": detail, "instance": r.URL.Path,
	})
}
