package kafka

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/sr"
)

// oneAtATime is a memRegistry that takes its time over a registration and
// refuses a subject's second one meanwhile, as Apicurio 2.6 does. While
// broken it answers none; asked counts the registrations it was sent.
type oneAtATime struct {
	*memRegistry
	url string

	mu     sync.Mutex
	busy   map[string]bool
	asked  int
	broken bool
}

func newOneAtATime(t *testing.T) *oneAtATime {
	t.Helper()
	o := &oneAtATime{memRegistry: newMemRegistry(t), busy: map[string]bool{}}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/versions") {
			o.serve(w, r)
			return
		}
		o.mu.Lock()
		o.asked++
		refused, broken := o.busy[r.URL.Path], o.broken
		if !refused {
			o.busy[r.URL.Path] = true
		}
		o.mu.Unlock()
		if refused {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error_code":409,"message":"An artifact with that ID already exists."}`))
			return
		}
		time.Sleep(100 * time.Millisecond)
		if broken {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error_code":50001,"message":"the registry's store is down"}`))
		} else {
			o.serve(w, r)
		}
		o.mu.Lock()
		o.busy[r.URL.Path] = false
		o.mu.Unlock()
	}))
	t.Cleanup(ts.Close)
	o.url = ts.URL
	return o
}

func (o *oneAtATime) set(broken bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.broken = broken
}

func (o *oneAtATime) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.asked
}

// scansOn is the serializer of the depot's scans, with serializer, on the
// registry at url.
func scansOn(t *testing.T, url, serializer string) (*Serializer, *harness) {
	t.Helper()
	h := newHarness(t, "")
	h.offline("space-kafka")
	h.must("a depot-scans kafka topic client with the following properties:",
		[]string{"producer.value.serializer", serializer}, []string{"producer.schema.registry.url", url})
	svc, err := Context(h.sc).Service("space-kafka")
	if err != nil {
		t.Fatal(err)
	}
	z, err := svc.Serializer(h.sc, "depot-scans")
	if err != nil {
		t.Fatal(err)
	}
	return z, h
}

// atOnce does n things at the same time and gives their errors.
func atOnce(n int, do func(i int) error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { errs[i] = do(i) })
	}
	wg.Wait()
	return errs
}

func scanSchema(fields ...string) string {
	all := []string{`{"name":"shipmentId","type":"string"}`}
	for _, f := range fields {
		all = append(all, fmt.Sprintf(`{"name":%q,"type":"string","default":""}`, f))
	}
	return `{"type":"record","name":"Scan","fields":[` + strings.Join(all, ",") + `]}`
}

// The first records of a schema, serialized at the same time, register it
// once: the others wait for its ID.
func TestRecordsSerializedAtOnceRegisterTheirSchemaOnce(t *testing.T) {
	reg := newOneAtATime(t)
	z, _ := scansOn(t, reg.url, avroSerializer)
	got := make([][]byte, 8)
	for _, err := range atOnce(8, func(i int) (err error) {
		got[i], err = z.AvroValue(t.Context(), scanSchema(), map[string]any{"shipmentId": "SHP-4101"})
		return err
	}) {
		if err != nil {
			t.Error(err)
		}
	}
	for _, b := range got {
		if !slices.Equal(b, got[0]) {
			t.Errorf("two records of one scan: %v and %v", b, got[0])
		}
	}
	if sent := reg.registrations(); !slices.Equal(sent, []string{"depot-scans-value AVRO"}) || reg.count() != 1 {
		t.Errorf("registered %q, asked %d times", sent, reg.count())
	}
}

// Schemas of one subject are registered one after another.
func TestTwoSchemasOfASubjectAreNotRegisteredAtOnce(t *testing.T) {
	reg := newOneAtATime(t)
	z, _ := scansOn(t, reg.url, avroSerializer)
	schemas := []string{scanSchema(), scanSchema("depot"), scanSchema("depot", "lane")}
	for _, err := range atOnce(9, func(i int) error {
		_, err := z.AvroValue(t.Context(), schemas[i%3], map[string]any{"shipmentId": "SHP-4101", "depot": "leipzig", "lane": "A"})
		return err
	}) {
		if err != nil {
			t.Error(err)
		}
	}
	if reg.count() != 3 {
		t.Errorf("three schemas were registered %d times", reg.count())
	}
}

// The files a Protobuf schema imports are registered once too.
func TestImportedFilesAreRegisteredOnce(t *testing.T) {
	reg := newOneAtATime(t)
	z, h := scansOn(t, reg.url, protobufSerializer)
	h.file("schemas/scans.proto", scansProtoFile)
	h.file("schemas/parcels/common/v1/depot.proto", depotProtoFile)
	for _, err := range atOnce(8, func(int) error {
		_, err := z.ProtobufJSON(t.Context(), h.dir+"/schemas/scans.proto", "ShipmentScanned", []byte(`{"shipmentId":"SHP-4101"}`))
		return err
	}) {
		if err != nil {
			t.Error(err)
		}
	}
	if sent := reg.registrations(); !slices.Equal(sent, []string{"parcels/common/v1/depot.proto PROTOBUF", "depot-scans-value PROTOBUF"}) || reg.count() != 2 {
		t.Errorf("registered %q, asked %d times", sent, reg.count())
	}
}

// A registration the registry fails fails the records that waited for it,
// without each asking again, and the next record's is a new one.
func TestARegistrationThatFailsIsTriedAgainByTheNextRecord(t *testing.T) {
	reg := newOneAtATime(t)
	z, _ := scansOn(t, reg.url, avroSerializer)
	scan := func(int) error {
		_, err := z.AvroValue(t.Context(), scanSchema(), map[string]any{"shipmentId": "SHP-4101"})
		return err
	}
	// The registry's client asks a failing registry more than once itself.
	reg.set(true)
	if err := scan(0); err == nil {
		t.Fatal("a registry that is down registered a schema")
	}
	alone := reg.count()
	for _, err := range atOnce(8, scan) {
		if err == nil || !strings.Contains(err.Error(), "registering the schema under subject depot-scans-value: ") || !strings.Contains(err.Error(), "store is down") {
			t.Errorf("a record of a registry that is down: %v", err)
		}
	}
	if n := reg.count() - alone; n != alone {
		t.Errorf("8 records at once asked %d times, and one alone %d", n, alone)
	}
	reg.set(false)
	if err := scan(0); err != nil {
		t.Errorf("once the registry is back: %v", err)
	}
}

// A record that is given up while it registers a schema takes no other with
// it: one that waited registers the schema itself. And a record that waits
// can be given up.
func TestARecordGivenUpWhileItRegistersFailsNoOther(t *testing.T) {
	// The registry never answers the first registration.
	mem := newMemRegistry(t)
	came, over := make(chan struct{}, 10), make(chan struct{})
	var once sync.Once
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		held := false
		once.Do(func() { held = true })
		came <- struct{}{}
		if held {
			<-over
			return
		}
		mem.serve(w, r)
	}))
	t.Cleanup(ts.Close)
	t.Cleanup(func() { close(over) })
	z, _ := scansOn(t, ts.URL, avroSerializer)
	register := func(ctx context.Context) error {
		_, err := z.reg.register(ctx, "depot-scans-value", sr.Schema{Schema: scanSchema(), Type: sr.TypeAvro})
		return err
	}
	first, stopFirst := context.WithCancel(t.Context())
	errs := make(chan error, 1)
	go func() { errs <- register(first) }()
	<-came

	waiting, stopWaiting := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer stopWaiting()
	if err := register(waiting); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a record given up while it waited: %v", err)
	}
	if len(came) > 0 {
		t.Error("a record that waited asked the registry itself")
	}

	other := make(chan error, 1)
	go func() { other <- register(t.Context()) }()
	time.Sleep(50 * time.Millisecond) // it waits by now, and is right either way
	stopFirst()
	if err := <-errs; !errors.Is(err, context.Canceled) {
		t.Errorf("the record given up: %v", err)
	}
	if err := <-other; err != nil {
		t.Errorf("the record that waited for it: %v", err)
	}
}
