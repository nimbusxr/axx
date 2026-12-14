package mobilecore

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
)

// rigidPhones are test phones that do not fold: their devices have no way to.
type rigidPhones struct{ *testPhones }

type rigid struct{ Device }

func (p rigidPhones) Start(sc *core.Scenario) (Device, error) {
	d, err := p.testPhones.Start(sc)
	return rigid{d}, err
}

// A step folds the app's phone, or opens it: the device is told the way it is left by its own
// name for it. Before the app is launched, the step starts the device, and the app is launched
// on the phone as it was left. A device that cannot be folded says which can.
func TestAStepFoldsThePhone(t *testing.T) {
	driver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"value": null}`))
	}))
	t.Cleanup(driver.Close)
	h := cloudtest.New(t, appcore.Pack(), Pack())
	log := &deviceLog{}
	if err := Register(h.SC, &App{Name: "courier", Platform: &testPhones{app: "courier", device: "parcels-fold", log: log, driver: driver.URL}}); err != nil {
		t.Fatal(err)
	}
	h.OK("the courier app's phone is folded")
	h.OK("the courier app is launched")
	h.OK("the courier app's phone is half folded")
	h.OK("the courier app's phone is unfolded")
	if got, want := log.all(), "start courier on parcels-fold; fold closed; launch; fold half; fold open"; got != want {
		t.Errorf("the device was told: %s\nwant: %s", got, want)
	}

	h.NewScenario()
	if err := Register(h.SC, &App{Name: "courier", Platform: rigidPhones{&testPhones{app: "courier", device: "parcels-pixel", log: &deviceLog{}, driver: driver.URL}}}); err != nil {
		t.Fatal(err)
	}
	h.OK("the courier app is launched")
	_ = h.Fails("the courier app's phone is folded", "the courier app's phone cannot be folded: axx folds the phone of an iOS Simulator of a folding iPhone or an Android emulator of a folding phone")
}
