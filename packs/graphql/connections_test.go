package graphql

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
)

// Scenarios that run side by side against one service keep their connections
// to it: a run opens about as many as it has scenarios at once. Go keeps two
// to a host unless it is told otherwise, and a run then opened a new one for
// nearly every request beyond those, until a long run had no port left to
// open a connection from.
func TestScenariosSideBySideKeepTheirConnections(t *testing.T) {
	var opened atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "{}")
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	st, err := settingsFor(cloudtest.New(t, Pack()).Suite)
	if err != nil {
		t.Fatal(err)
	}
	const atOnce, each = 16, 25
	var wg sync.WaitGroup
	for range atOnce {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				resp, err := st.client.Get(srv.URL)
				if err != nil {
					t.Error(err)
					return
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		}()
	}
	wg.Wait()
	if n := opened.Load(); n > 2*atOnce {
		t.Errorf("%d connections were opened for the %d requests of %d scenarios at once: want about %d", n, atOnce*each, atOnce, atOnce)
	}
}
