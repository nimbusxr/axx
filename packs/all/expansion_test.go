package all

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// expandsOnPurpose are the functions of axx's packs that expand references
// themselves, each with why: what they expand is not a value a step was
// given, which the engine expanded before the step ran (ADR 0023). A new
// one is a step expanding its own value a second time, unless it is one of
// these kinds too.
var expandsOnPurpose = map[string]string{
	// A project's file a step reads: the engine expands a feature's values, not
	// the files they name.
	"packs/a2a/task.go message":                "a message file's contents",
	"packs/graphql/operation.go readOperation": "an operation file's contents",
	"packs/grpc/call.go request":               "a request file's contents",
	"packs/mcp/call.go arguments":              "an arguments file's contents",
	// Plan time, before any step runs: the raw text of a step, read as the
	// engine will give it to the step.
	"packs/amqp/amqp.go plannedListening":          "the queues and exchanges a run listens on",
	"packs/amqp/amqp.go routingKey":                "a routing key a run binds",
	"packs/aws/eventbridge/eventbridge.go Prepare": "the buses a run listens on",
	"packs/aws/sns/sns.go Prepare":                 "the topics a run listens on",
	"packs/aws/sqs/sqs.go Prepare":                 "the queues a run listens on",
	"packs/azure/servicebus/servicebus.go Prepare": "the entities a run listens on",
	"packs/gcp/pubsub/pubsub.go Prepare":           "the topics a run listens on",
	"packs/logs/logs.go Prepare":                   "the logs a run listens to",
	"packs/mail/mail.go Prepare":                   "the mailboxes a run reads",
	"packs/mqtt/mqtt.go Prepare":                   "the topics a run subscribes to",
	"packs/nats/nats.go Prepare":                   "the subjects a run subscribes to",
	// Exported helpers, for a project's own packs to expand text that is not
	// a step's value; axx's steps no longer call them on theirs.
	"packs/app/core/app.go Named":          "appcore.Named",
	"packs/desktop/core/app.go Properties": "desktopcore.Properties",
	"packs/web/core/secrets.go expand":     "webcore.Expand and webcore.Text",
}

// No step of axx's packs expands a value of its own: the engine did, once,
// and a second expansion undoes a $${ escape and expands what a property's
// value holds (ADR 0023). This finds every call that expands references in
// the packs' code, and holds it to expandsOnPurpose.
func TestNoStepExpandsItsOwnValues(t *testing.T) {
	found := map[string]bool{}
	repo := absolute(filepath.Join("..", ".."))
	for _, root := range []string{"..", filepath.Join("..", "..", "internal", "cloudstep")} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(repo, absolute(p))
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && expands(call) {
						site := rel + " " + fn.Name.Name
						found[site] = true
						if _, ok := expandsOnPurpose[site]; !ok {
							t.Errorf("%s expands references: a step's values arrive expanded (ADR 0023), and a second expansion undoes a $${ escape. "+
								"Expand only what a feature did not write (a file's contents, plan-time text) and list it in expandsOnPurpose with why", site)
						}
					}
					return true
				})
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for site := range expandsOnPurpose {
		if !found[site] {
			t.Errorf("%s is listed in expandsOnPurpose, and expands nothing now: take it out", site)
		}
	}
}

// expands says a call expands references: Interpolate on a suite, the
// secrets package's Expand and Resolve, jsonassert's ExpandedProperties, and
// the packs' exported helpers that wrap them.
func expands(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg := ""
	if id, ok := sel.X.(*ast.Ident); ok {
		pkg = id.Name
	}
	switch name := sel.Sel.Name; {
	case name == "Interpolate", name == "ExpandedProperties":
		return true
	case pkg == "secrets":
		return name == "Expand" || name == "Resolve"
	case pkg == "webcore":
		return name == "Expand" || name == "Text"
	case pkg == "appcore":
		return name == "Named"
	}
	return false
}

func absolute(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}
