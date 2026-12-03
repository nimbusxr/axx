package mobilecore

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
)

// A feature may name an app by a reference where the app differs from run to run, and outright
// elsewhere: axx expands the reference before the step runs, so every step gets the one name, and
// the app's device, its route and its recording are that one name's, whichever way a step wrote it.
func TestAnAppNamedByAReferenceIsTheAppOfThatName(t *testing.T) {
	t.Setenv("AXX_TEST_COURIER_APP", "courier")
	driver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"value": null}`))
	}))
	t.Cleanup(driver.Close)
	h := cloudtest.New(t, appcore.Pack(), Pack())
	log := &deviceLog{}
	if err := Register(h.SC, &App{Name: "courier", Platform: &testPhones{app: "courier", device: "parcels-pixel", log: log, driver: driver.URL}}); err != nil {
		t.Fatal(err)
	}

	h.OK("the ${env:AXX_TEST_COURIER_APP} app is launched")
	h.OK("the courier app is sent to the background")
	h.OK("the ${env:AXX_TEST_COURIER_APP} app's phone starts traveling at 30 km/h through:", ingersoll.Rows)
	h.OK("the courier app's phone reaches the end of its route")
	h.OK("the ${env:AXX_TEST_COURIER_APP} app is brought back")

	if got, want := log.all(), "start courier on parcels-pixel; launch; background; travel 1 legs; launch"; got != want {
		t.Errorf("the device was told: %s\nwant: %s", got, want)
	}
	r := scenarioRunning.Of(h.SC)
	r.mu.Lock()
	order := slices.Clone(r.order)
	r.mu.Unlock()
	if !slices.Equal(order, []string{"courier"}) {
		t.Errorf("the running apps are %q, want the one courier app", order)
	}
	if phones := scenarioPhones.Of(h.SC).list(); !slices.Equal(phones, []string{"courier"}) {
		t.Errorf("the phones recorded are %q, want the one courier app", phones)
	}
}
