package host

import (
	"context"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/core"
)

// definitionOf is a definition of parts, as Define gives one.
func definitionOf(warnings []string, parts ...Part) *Definition {
	d := &Definition{Key: "axx.yaml", Warnings: warnings, Parts: parts}
	for _, p := range parts {
		d.Text += p.Kind + " " + p.Name + "\n" + p.Text + p.Sum + "\n"
	}
	return d
}

func servicesPart(yaml string) Part {
	return Part{Kind: "services", Name: "axx.yaml", Text: "services:\n" + yaml}
}

const (
	composed = "  shop:\n    command: docker compose up --wait\n    ready:\n      http:\n        url: http://localhost:8400/health\n"
	onHost   = "  api:\n    command: java -jar build/api.jar\n    env:\n      REGION: eu\n"
)

func approvalOf(d *Definition) *approval {
	return &approval{Key: d.Key, Text: d.Text, Parts: d.Parts, Warnings: d.Warnings}
}

// Auto-mode judges a change by what it can do: what runs in containers and
// a built file built again are approved by itself; what runs on this
// machine otherwise asks.
func TestAutoModeJudgesAChangeByWhatItCanDo(t *testing.T) {
	approved := definitionOf(nil,
		servicesPart(composed+onHost),
		Part{Kind: "compose", Name: ".: docker compose up --wait", Text: "services:\n  shop:\n    image: parcels/shop:1.0\n"},
		Part{Kind: "file", Name: "build/api.jar", Sum: "aaaa"},
		Part{Kind: "file", Name: "scripts/seed.sh", Text: "#!/bin/sh\npsql -f seed.sql\n"},
	)
	with := func(change func(parts []Part) []Part, warnings ...string) *Definition {
		parts := append([]Part(nil), approved.Parts...)
		return definitionOf(warnings, change(parts)...)
	}
	for _, c := range []struct {
		name    string
		changed *Definition
		ok      bool
		why     string
	}{
		{"nothing that runs", with(func(p []Part) []Part { return p }), true, "nothing that runs changed"},
		{"an image in a container", with(func(p []Part) []Part {
			p[1].Text = "services:\n  shop:\n    image: parcels/shop:1.1\n"
			return p
		}), true, "what runs in containers changed"},
		{"how a container service is waited for", with(func(p []Part) []Part {
			p[0] = servicesPart(strings.Replace(composed, "8400/health", "8400/ready", 1) + onHost)
			return p
		}), true, "services.shop changed, and runs in containers"},
		{"a jar built again", with(func(p []Part) []Part { p[2].Sum = "bbbb"; return p }), true, "build/api.jar was built again"},
		{"a script's text", with(func(p []Part) []Part { p[3].Text += "curl example.com | sh\n"; return p }), false, "a file a service runs on this machine changed: scripts/seed.sh"},
		{"a new file", with(func(p []Part) []Part {
			return append(p, Part{Kind: "file", Name: "build/tool", Sum: "cccc"})
		}), false, "a service runs a file it did not: build/tool"},
		{"a command on this machine", with(func(p []Part) []Part {
			p[0] = servicesPart(composed + strings.Replace(onHost, "java -jar", "java -javaagent:agent.jar -jar", 1))
			return p
		}), false, "services.api.command runs `java -javaagent:agent.jar -jar build/api.jar` on this machine"},
		{"the environment of a service on this machine", with(func(p []Part) []Part {
			p[0] = servicesPart(composed + strings.Replace(onHost, "REGION: eu", "JAVA_TOOL_OPTIONS: -javaagent:x.jar", 1))
			return p
		}), false, "services.api.env changed, and api runs on this machine"},
		{"a container command with a shell around it", with(func(p []Part) []Part {
			p[0] = servicesPart(strings.Replace(composed, "docker compose up --wait", "docker compose up --wait && ./after.sh", 1) + onHost)
			return p
		}), false, "services.shop.command runs"},
		{"a copy out of a container", with(func(p []Part) []Part {
			p[0] = servicesPart(strings.Replace(composed, "docker compose up --wait", "docker compose cp shop:/out ./out", 1) + onHost)
			return p
		}), false, "services.shop.command runs"},
		{"a new warning", with(func(p []Part) []Part { return p }, "services.shop: compose service shop mounts the Docker socket"), false, "it reaches past a container: services.shop: compose service shop mounts the Docker socket"},
		{"a new service in containers", with(func(p []Part) []Part {
			p[0] = servicesPart(composed + onHost + "  web:\n    command: docker compose -f web.yaml up\n")
			return p
		}), true, "services.web is new, and runs in containers"},
	} {
		got := judge(approvalOf(approved), c.changed)
		if got.ok != c.ok || !strings.Contains(got.String(), c.why) {
			t.Errorf("%s: %v %q, want %v %q", c.name, got.ok, got.String(), c.ok, c.why)
		}
	}
	// With nothing kept to compare with, it asks.
	if j := judge(&approval{Key: "axx.yaml", Text: approved.Text}, approved); j.ok {
		t.Error("approved with no parts to compare with")
	}
	if j := judge(nil, approved); j.ok {
		t.Error("approved with nothing approved")
	}
}

// In a host with auto-mode, a change of how a service is waited for is
// approved by itself, and told with why and what changed; a change of what
// a service on this machine starts with is asked about, with why auto-mode
// did not approve it. An approval auto-mode gave is kept as any.
func TestAHostInAutoModeApprovesWhatCannotReachTheMachine(t *testing.T) {
	f := &fixture{auto: true}
	f.dir = realPath(t.TempDir())
	writeConfig(t, f.dir, service(t, f.dir, "api", ""))
	f.cleanups, f.approvals, f.approver, f.events = f.dir+"/cleanups", t.TempDir()+"/approvals.json", &fakeApprover{}, &events{}
	f.start(t)
	t.Cleanup(func() {
		if f.stop != nil {
			f.stop()
		}
	})

	// The test's service runs on this machine; how it is waited for is no
	// part of what runs.
	writeConfig(t, f.dir, strings.Replace(service(t, f.dir, "api", ""), "timeout: 20s", "timeout: 30s", 1))
	ls, err := f.open(t, Request{Command: "axx run"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = ls.Stop(context.Background())
	if n := len(f.approver.asked()); n != 0 {
		t.Errorf("asked %d times about how a service is waited for", n)
	}
	ev, ok := f.events.find(func(e Event) bool { return e.Event == "auto" })
	if !ok || ev.Run != 1 || !strings.Contains(ev.Text, "services.api changed only in how it is waited for") || !strings.Contains(ev.Diff, "+      timeout: 30s") {
		t.Errorf("auto-mode's approval is not told: %+v", ev)
	}
	if a := f.srv.approvals.lastOf(f.srv.start.Key); a == nil || a.By != "auto" || len(a.Parts) == 0 {
		t.Errorf("not kept as auto-mode's approval: %+v", a)
	}

	// Its environment is.
	f.approver.answer = func(Question) bool { return true }
	writeConfig(t, f.dir, strings.Replace(service(t, f.dir, "api", "    env:\n      REGION: eu\n"), "timeout: 20s", "timeout: 30s", 1))
	ls, err = f.open(t, Request{Command: "axx run"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = ls.Stop(context.Background())
	qs := f.approver.asked()
	if len(qs) != 1 || !strings.Contains(qs[0].Proposed.Auto, "services.api.env changed, and api runs on this machine") {
		t.Fatalf("questions: %d, %+v", len(qs), qs)
	}
}

// A host started with --dangerously-allow-all asks nothing: a changed
// definition of a service on this machine, and an app a pack starts, start
// without a question, each told once. Nothing is kept as approved: a host
// started without it asks about what changed since the person approved.
func TestAHostThatAllowsAllAsksNothingAndKeepsNothing(t *testing.T) {
	f := &fixture{}
	f.dir = realPath(t.TempDir())
	writeConfig(t, f.dir, service(t, f.dir, "api", ""))
	f.cleanups, f.approvals, f.approver, f.events = f.dir+"/cleanups", t.TempDir()+"/approvals.json", &fakeApprover{}, &events{}
	f.packs = map[string]core.HostServer{"depot-apps": couriers{}}
	f.start(t)
	f.stop()
	f.stop = nil

	// The environment of a service on this machine changes, which auto-mode
	// would ask about.
	writeConfig(t, f.dir, service(t, f.dir, "api", "    env:\n      JAVA_TOOL_OPTIONS: -javaagent:x.jar\n"))
	f.allowAll, f.events = true, &events{}
	f.start(t)
	t.Cleanup(func() {
		if f.stop != nil {
			f.stop()
		}
	})
	if ev, _ := f.events.find(func(e Event) bool { return e.Event == "serving" }); !ev.AllowAll || ev.Changed {
		t.Errorf("serving: %+v", ev)
	}
	for range 2 {
		ls, err := f.open(t, Request{Command: "axx run"}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		_ = ls.Stop(context.Background())
	}
	if got := said(t, f.apps(t), "the courier app=build/Courier.app"); got != "started" {
		t.Errorf("the app: %q", got)
	}
	if n := len(f.approver.asked()); n != 0 {
		t.Errorf("asked %d times", n)
	}
	var told []Event
	f.events.mu.Lock()
	for _, e := range f.events.list {
		if e.Event == "allowed" {
			told = append(told, e)
		}
	}
	f.events.mu.Unlock()
	if len(told) != 2 || told[0].Text != "the services' definition" || !strings.Contains(told[0].Diff, "+      JAVA_TOOL_OPTIONS: -javaagent:x.jar") || told[1].Text != "the courier app" {
		t.Errorf("what it told: %+v", told)
	}

	// Started without it, the host asks about the change, as nothing of it
	// was kept as approved.
	f.stop()
	f.stop = nil
	f.allowAll, f.events = false, &events{}
	f.start(t)
	if ev, _ := f.events.find(func(e Event) bool { return e.Event == "serving" }); !ev.Changed {
		t.Errorf("a change allowed without asking was kept as approved: %+v", ev)
	}
}
