package fixtures

import (
	"strings"
	"testing"
)

// A fixture's expressions read its declared metadata ($metadata), which is
// no part of what it generates, and wait for a value a $ref into their own
// fixture brings.

// jobsWorkspace is a dataset of a depot's sorting jobs and the state each
// is in: two tables named with their schema, as a database with several has
// them. A job's state has a context no fixture writes out: it is computed
// from what the fixture's metadata says of the job.
func jobsWorkspace(t *testing.T) *workspace {
	t.Helper()
	w := newWorkspace(t)
	w.write("seeds/jobs.factory.yaml", "factory:\n  family: dataset\n"+
		"identity:\n  - path: depots.jobs.id\n    prefix: JOB-\n"+
		"metadata:\n  sorting:\n    lane: A\n    belt: north\n")
	w.write("seeds/jobs.prototype.yaml", "data:\n"+
		"  depots.jobs:\n    depot: leipzig\n"+
		"  depots.job_states:\n    state: SORTING\n"+
		"    job_id:\n      $ref: \"#/depots.jobs/0/id\"\n"+
		"    context: ${ base64($metadata.sorting.lane, \"/\", $metadata.sorting.belt, \"/\", job_id) }\n")
	return w
}

// base64 of the text, as the test's expectations read.
func base64Of(text string) string { return base64Std([]byte(text)) }

// The metadata a row reads is the factory's, under its prototype's for the
// fixture's directory, under the fixture's own; and the seed has none of it.
// The context is computed from the job's id, which the state's row takes
// from the job's by a $ref, and which derives from the fixture's name: the
// fixture says neither twice.
func TestADatasetRowReadsItsFixturesMetadata(t *testing.T) {
	w := jobsWorkspace(t)
	w.write("seeds/alpha.fixture.yaml", "data:\n  depots.jobs:\n    - {}\n  depots.job_states:\n    - {}\n")
	// A directory of its own says another belt, and its fixture another lane.
	w.write("seeds/night/jobs.prototype.yaml", "metadata:\n  sorting:\n    belt: south\n")
	w.write("seeds/night/beta.fixture.yaml", "metadata:\n  sorting:\n    lane: C\ndata:\n  depots.jobs:\n    - {}\n  depots.job_states:\n    - {}\n")
	out := w.expand()
	alpha, beta := string(out["seeds/alpha.yaml"]), string(out["seeds/night/beta.yaml"])
	mustContain(t, alpha, "id: JOB-alpha", "job_id: JOB-alpha", "context: "+base64Of("A/north/JOB-alpha"))
	mustContain(t, beta, "id: JOB-beta", "job_id: JOB-beta", "context: "+base64Of("C/south/JOB-beta"))
	for name, seed := range map[string]string{"alpha": alpha, "beta": beta} {
		if strings.Contains(seed, "metadata") || strings.Contains(seed, "sorting") || strings.Contains(seed, "lane") {
			t.Errorf("the %s seed has its metadata in it:\n%s", name, seed)
		}
	}
	// check computes it again: a change of the metadata is drift.
	w.generate()
	if f := w.check(); len(f) != 0 {
		t.Fatalf("check: %v", f)
	}
	w.replace("seeds/jobs.factory.yaml", "lane: A", "lane: B")
	if f := w.check(); len(f) != 1 || !strings.Contains(f[0], "seeds/alpha.yaml") {
		t.Fatalf("check after the factory's lane changed (beta says its own): %v", f)
	}
}

// What the data reads of the metadata is what the metadata says plainly:
// the metadata is resolved after the data.
func TestAnExpressionReadsOnlyWhatTheMetadataSaysPlainly(t *testing.T) {
	for name, tc := range map[string]struct {
		metadata string
		parts    []string
	}{
		"nothing there": {"metadata:\n  sorting:\n    lane: undefined\n", []string{"'$metadata.sorting.lane' references no field in $metadata", "fixtures.alpha depots.job_states[0]"}},
		"a $ref":        {"metadata:\n  sorting:\n    lane:\n      $ref: \"#/depots.jobs/0/depot\"\n", []string{"'$metadata.sorting.lane' reads a value of the metadata that is a $ref", "says plainly"}},
		"computed":      {"metadata:\n  sorting:\n    lane: ${ sha256(\"A\") }\n", []string{"'$metadata.sorting.lane' reads a value of the metadata that is computed", "says plainly"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := jobsWorkspace(t)
			w.write("seeds/alpha.fixture.yaml", tc.metadata+"data:\n  depots.jobs:\n    - {}\n  depots.job_states:\n    - {}\n")
			mustErrContain(t, w.expandErr(), tc.parts...)
		})
	}
	// A scope it has not: the message names the two it has.
	w := jobsWorkspace(t)
	w.write("seeds/alpha.fixture.yaml", "data:\n  depots.jobs:\n    - depot: ${ sha256($seed.lane) }\n")
	mustErrContain(t, w.expandErr(), "'$seed.lane' names no scope", "[$data, $metadata]")
}

// An expression whose argument a $ref into the fixture brings is computed
// once the $ref resolved, wherever the row it names stands: before the row
// that reads it, or after it.
func TestAnExpressionWaitsForWhatARefBrings(t *testing.T) {
	for name, fixture := range map[string]string{
		"the job first":   "data:\n  depots.jobs:\n    - id: JOB-7\n  depots.job_states:\n    - {}\n",
		"the state first": "data:\n  depots.job_states:\n    - {}\n  depots.jobs:\n    - id: JOB-7\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := jobsWorkspace(t)
			w.write("seeds/alpha.fixture.yaml", fixture)
			mustContain(t, string(w.expand()["seeds/alpha.yaml"]), "job_id: JOB-7", "context: "+base64Of("A/north/JOB-7"))
		})
	}
}

// No $ref names what is computed from a $ref: it is computed after every
// $ref, whichever row comes first.
func TestNoRefNamesWhatWaitsForARef(t *testing.T) {
	for name, fixture := range map[string]string{
		"the column":         "data:\n  depots.jobs:\n    - depot:\n        $ref: \"#/depots.job_states/0/context\"\n  depots.job_states:\n    - {}\n",
		"its row, before it": "data:\n  depots.job_states:\n    - {}\n    - $ref: \"#/depots.job_states/0\"\n  depots.jobs:\n    - {}\n",
		"its row, after it":  "data:\n  depots.jobs:\n    - {}\n  depots.job_states:\n    - $ref: \"#/depots.job_states/1\"\n    - {}\n",
	} {
		t.Run(name, func(t *testing.T) {
			w := jobsWorkspace(t)
			w.write("seeds/alpha.fixture.yaml", fixture)
			mustErrContain(t, w.expandErr(), "names a value that is computed from what a $ref brings", "fixtures.alpha")
		})
	}
}

// A fixture of one document reads its metadata alike, and waits alike for a
// value of its own a $ref brings.
func TestADocumentsExpressionsReadMetadataAndWaitForRefs(t *testing.T) {
	w := tokensWorkspace(t, `${ base64($metadata.depot, ":", token) }`)
	w.write("tokens/tokens.prototype.yaml", "metadata:\n  depot: leipzig\n")
	if got := w.value(); got != base64Of("leipzig:parcel-key") {
		t.Errorf("a value computed from the metadata: %s", got)
	}
	if out := string(w.expand()["tokens/one.json"]); strings.Contains(out, "leipzig") || strings.Contains(out, "metadata") {
		t.Errorf("the fixture has its metadata in it:\n%s", out)
	}
	// The token is the fixture's id, by a $ref: the value waits for it.
	w = tokensWorkspace(t, `${ base64(token) }`)
	w.write("tokens/one.fixture.yaml", "data:\n  id: TOK-1\n  token:\n    $ref: \"#/id\"\n  value: ${ base64(token) }\n")
	if got := w.value(); got != base64Of("TOK-1") {
		t.Errorf("a value computed from what a $ref brings: %s", got)
	}
	// And no $ref names it.
	w.write("tokens/one.fixture.yaml", "data:\n  id:\n    $ref: \"#/value\"\n  token:\n    $ref: \"#/id\"\n  value: ${ base64(token) }\n")
	mustErrContain(t, w.expandErr(), "names a value that is computed from what a $ref brings", "fixtures.one")
}
