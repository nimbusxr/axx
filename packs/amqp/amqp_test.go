package amqp

import (
	"slices"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/cloudstep"
	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	"github.com/nimbusxr/axx/internal/match"
)

func TestBrokerProperties(t *testing.T) {
	h := cloudtest.New(t, Pack())
	for _, tc := range []struct {
		rows [][]string
		want string
	}{
		{[][]string{{"protocol", "1.0"}}, `the amqp broker property "url" is required`},
		{[][]string{{"url", "amqp://localhost"}, {"protocol", "0-10"}}, `the amqp protocol is 0-9-1 or 1.0, not "0-10"`},
		{[][]string{{"url", "http://localhost:5672"}}, "the amqp broker's url is amqp://user:password@host:port/vhost"},
		{[][]string{{"url", "amqp://localhost"}, {"vhost", "/"}}, `unknown amqp broker property "vhost" (supported: url, protocol, asyncapi)`},
	} {
		_ = h.Fails("the depot amqp broker with the following properties:", tc.want, tc.rows)
	}
}

// A password in the URL never shows, even in a URL the step refuses.
func TestTheURLsPasswordIsHidden(t *testing.T) {
	h := cloudtest.New(t, Pack())
	err := h.Fails("the depot amqp broker with the following properties:", "the amqp broker's url is",
		[][]string{{"url", "ampq://parcels:depot-password-depot@localhost:5672/"}})
	if strings.Contains(err.Error(), "depot-password-depot") {
		t.Errorf("the password shows: %v", err)
	}
}

func TestOutgoingProperties(t *testing.T) {
	m, err := outgoingFrom("exchange", []byte(`{"reference": "PX-8101"}`), map[string]string{
		"routing key": "print.express", "header sender": "maple-crafts", "correlation id": "C-8101", "reply to": "label-replies",
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.routingKey != "print.express" || m.headers["sender"] != "maple-crafts" || m.correlationID != "C-8101" ||
		m.replyTo != "label-replies" || m.contentType != "application/json" {
		t.Errorf("%+v", m)
	}
	if m, _ := outgoingFrom("queue", []byte("PX-8101 printed"), nil); m.contentType != "text/plain" {
		t.Errorf("content type %q", m.contentType)
	}
	if m, _ := outgoingFrom("queue", []byte(`{}`), map[string]string{"content type": "application/vnd.parcels+json"}); m.contentType != "application/vnd.parcels+json" {
		t.Errorf("content type %q", m.contentType)
	}
	if _, err := outgoingFrom("queue", nil, map[string]string{"routing key": "printed.LEJ"}); err == nil ||
		!strings.Contains(err.Error(), "a message sent to a queue takes no routing key") {
		t.Errorf("err: %v", err)
	}
	if _, err := outgoingFrom("exchange", nil, map[string]string{"priority": "9"}); err == nil ||
		!strings.Contains(err.Error(), `unknown amqp message property "priority" (supported: routing key, header <name>`) {
		t.Errorf("err: %v", err)
	}
}

// An exchange's queue is bound with the routing keys its checks want, as
// the checks read them: a quoted key without its quotes, a reference
// expanded, and `undefined` no key. Each check takes a message of the key
// bound for it.
func TestARoutingKeyBindsAsItsCheckReadsIt(t *testing.T) {
	t.Setenv("AXX_TEST_NIGHT_ROUTE", "print.night")
	h := cloudtest.New(t, Pack())
	check := "the label-routes amqp exchange has a message where:"
	cases := []struct{ cell, key string }{
		{`"print.express"`, "print.express"},
		{"${env:AXX_TEST_NIGHT_ROUTE}", "print.night"},
		{`"${env:AXX_TEST_NIGHT_ROUTE}"`, "print.night"},
		{"print.standard", "print.standard"},
		{"undefined", ""},
	}
	steps := []cloudtest.PlannedStep{{Text: "the depot amqp broker with the following properties:", Table: [][]string{{"url", "amqp://localhost:5672/"}}}}
	for _, c := range cases {
		steps = append(steps, cloudtest.PlannedStep{Text: check, Table: [][]string{{"routing key", c.cell}}})
	}
	planned := plannedListening(h.Suite, h.Plan(steps...))
	if len(planned) != 1 || planned[0].kind != "exchange" || planned[0].target != "label-routes" {
		t.Fatalf("planned %+v", planned)
	}
	if got, want := planned[0].keys, []string{"print.express", "print.night", "print.standard"}; !slices.Equal(got, want) {
		t.Errorf("bound with %q, want %q", got, want)
	}

	reg := match.NewRegistry()
	for _, p := range []core.Pack{core.ParamsPack(), Pack()} {
		if err := reg.AddPack(p.Manifest().Name, p.Manifest()); err != nil {
			t.Fatal(err)
		}
	}
	ms := reg.Match(check)
	if len(ms) != 1 {
		t.Fatalf("%q matched %d steps", check, len(ms))
	}
	for _, c := range cases {
		// The cell as the step gets it.
		a, err := reg.Resolve(h.SC, ms[0], check, &core.Table{Rows: [][]string{{"routing key", c.cell}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		rs, err := cloudstep.MessageConditions(a.Table, "header", meta)
		if err != nil {
			t.Fatal(err)
		}
		msg := cloudstep.Message{Meta: map[string]string{}}
		if c.key != "" {
			msg.Meta["routing key"] = c.key
		}
		if ok, err := rs.MatchMessageIn(msg, "header", meta); err != nil || !ok {
			t.Errorf("%s: the check refuses a message of the routing key %q bound for it (%v)", c.cell, c.key, err)
		}
	}
}

func TestAStepNeedsABroker(t *testing.T) {
	h := cloudtest.New(t, Pack())
	_ = h.Fails("a message is sent to the parcels.label-printed amqp queue:", "No AMQP broker is registered in this scenario", `{}`)
}
