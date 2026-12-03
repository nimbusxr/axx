package demo

import (
	"context"
	"testing"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/secrets"
)

// What a take records of an exchange masks what ${env:..} gave the step's
// values: a video shows it to people.
func TestATakeMasksTheEnvironmentsValues(t *testing.T) {
	sc := core.NewScenario(context.Background(), core.ScenarioInfo{ID: "1"}, core.NewSuite(core.SuiteOptions{}), nil)
	secrets.Keep(sc, "tok-secret")
	x := masked(sc, core.Exchange{
		Peer: "shops", Sent: &core.Message{Title: "GET /api/orders", Body: "Authorization: Bearer tok-secret"},
		Seen: &core.Message{Title: "200 OK", Body: `{"token":"tok-secret"}`},
	})
	if x.Sent.Body != "Authorization: Bearer "+secrets.Masked || x.Seen.Body != `{"token":"`+secrets.Masked+`"}` || x.Sent.Title != "GET /api/orders" {
		t.Errorf("the exchange: %+v %+v", x.Sent, x.Seen)
	}
}
