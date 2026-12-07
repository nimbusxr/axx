package fixtures

import (
	"encoding/base64"

	"github.com/nimbusxr/axx/internal/compat/jsonx"
)

func base64Std(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// where names a fixture in messages.
func where(spec *Spec, fixtureKey string) string {
	return spec.SourceName + " -> fixtures." + fixtureKey
}

// resolveValues is a fixture's values, settled: the prototype deep-merged
// under the fixture's data, its $refs to other documents resolved, and then
// what its values take from one another, in whatever order that takes
// (settling): same-document $refs, expressions evaluated for this fixture's
// instance, which read its values and its declared metadata ($metadata),
// and the identities derived for it, which a $ref or an expression may
// name. Identities are not claimed, so resolving a fixture because
// something references it never claims them twice.
func resolveValues(spec *Spec, fixtureKey string, ctx *ExpansionContext) (*jsonx.Object, error) {
	fx := spec.Fixtures.Get(fixtureKey)
	tree := deepMerge(spec.PrototypeFor(fx.Dir), fx.Data)
	w := where(spec, fixtureKey)
	if ctx.eval.references != nil {
		if err := resolveExternalRefs(tree, fx.Dir, ctx.eval.references); err != nil {
			return nil, err
		}
	}
	previous := ctx.eval.scope
	ctx.eval.scope = &InstanceScope{Discriminator: w, Attributes: map[string]string{}}
	defer func() { ctx.eval.scope = previous }()
	s := &settling{
		e: ctx.eval, where: w, dir: fx.Dir, data: tree, meta: declaredMetadata(spec, fx),
		identities: spec.Identity, derive: func(id Identity) string { return ctx.identities.derive(id, fixtureKey) },
	}
	if err := s.run(); err != nil {
		return nil, err
	}
	return tree, nil
}

// resolveFixture is FixtureTree.resolve: resolveValues, then each identity
// pinned by presence (a value at the path is the fixture's authored identity)
// or derived from the fixture key, and claimed module-wide in its group.
// What the fixture leaves out (undefined) is taken out of the tree, and
// kept in ctx for the family, which fills none of it.
func resolveFixture(spec *Spec, fixtureKey string, ctx *ExpansionContext) (*jsonx.Object, error) {
	tree, err := resolveValues(spec, fixtureKey, ctx)
	if err != nil {
		return nil, err
	}
	if ctx.removed == nil {
		ctx.removed = removals{}
	}
	takeUndefined(tree, ctx.removed)
	for _, id := range spec.Identity {
		present, err := pathGet(tree, id.Path)
		if err != nil {
			return nil, err
		}
		var value string
		switch {
		case present != nil:
			value = valueOf(present)
		case id.Derive == "authored":
			return nil, genError("identity %s is derive: authored but fixtures.%s does not provide a value (%s)", id.Path, fixtureKey, spec.SourceName)
		default:
			value = ctx.identities.derive(id, fixtureKey)
		}
		if err := ctx.identities.claim(id, value, spec.SourceName, fixtureKey); err != nil {
			return nil, err
		}
		if err := pathSet(tree, id.Path, value); err != nil {
			return nil, err
		}
	}
	return tree, nil
}
