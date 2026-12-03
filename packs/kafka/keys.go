package kafka

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/compat/jsonx"
)

// A key with a schema of its own: its fields, set from a table, and the
// schema file it is written with.

// keyField is a property of a key being built, in the order it was set.
type keyField struct {
	name  string
	value json.RawMessage // nil for an object of fields
	sub   *keyObject
}

// keyObject is an object of a key, its properties in the order they were
// set: a JSON key's bytes, which Java's default partitioner hashes, follow
// that order.
type keyObject struct{ fields []*keyField }

func (o *keyObject) field(name string) *keyField {
	for _, f := range o.fields {
		if f.name == name {
			return f
		}
	}
	f := &keyField{name: name}
	o.fields = append(o.fields, f)
	return f
}

func (o *keyObject) remove(name string) {
	for i, f := range o.fields {
		if f.name == name {
			o.fields = append(o.fields[:i], o.fields[i+1:]...)
			return
		}
	}
}

func (o *keyObject) write(b *bytes.Buffer) {
	b.WriteByte('{')
	for i, f := range o.fields {
		if i > 0 {
			b.WriteByte(',')
		}
		name, _ := json.Marshal(f.name)
		b.Write(name)
		b.WriteByte(':')
		if f.sub != nil {
			f.sub.write(b)
		} else {
			b.Write(f.value)
		}
	}
	b.WriteByte('}')
}

// readKeyObject reads a key that is a JSON object, keeping its order.
func readKeyObject(text string) (*keyObject, error) {
	doc, err := jsonx.Parse(text)
	if err != nil {
		return nil, err
	}
	return objectOf(doc)
}

func objectOf(doc any) (*keyObject, error) {
	o, ok := doc.(*jsonx.Object)
	if !ok {
		return nil, fmt.Errorf("it is not a JSON object")
	}
	out := &keyObject{}
	for _, k := range o.Keys() {
		v, _ := o.Get(k)
		f := out.field(k)
		if _, nested := v.(*jsonx.Object); nested {
			sub, err := objectOf(v)
			if err != nil {
				return nil, err
			}
			f.sub = sub
			continue
		}
		f.value = json.RawMessage(jsonx.MarshalValue(v))
	}
	return out, nil
}

// setKeyProperties sets the properties of a drafted event's key, as a key
// with a schema of its own has them: each row a property (`building`, or
// `$.building`; `location.depot` in an object of the key) and its value,
// which means what it says; `undefined` removes it. A key that is a JSON
// object keeps its other properties; any other key starts again from none.
func setKeyProperties(ev *Event, t *core.Table) error {
	pairs, err := t.Pairs()
	if err != nil {
		return err
	}
	root := &keyObject{}
	if ev.Key != nil {
		if o, err := readKeyObject(*ev.Key); err == nil {
			root = o
		}
	}
	for _, p := range pairs {
		path := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(p.Key), "$"), ".")
		names := strings.Split(path, ".")
		for _, n := range names {
			if n == "" || strings.ContainsAny(n, "[]*'\" ") {
				return fmt.Errorf("%s: a key's property is a name, or names joined by dots (location.depot)", p.Key)
			}
		}
		v, err := core.ParseValue(p.Value, p.Null, true)
		if err != nil {
			return fmt.Errorf("%s: %w", p.Key, err)
		}
		obj := root
		for _, n := range names[:len(names)-1] {
			f := obj.field(n)
			if f.sub == nil {
				f.sub, f.value = &keyObject{}, nil
			}
			obj = f.sub
		}
		last := names[len(names)-1]
		if v.Undefined() {
			obj.remove(last)
			continue
		}
		f := obj.field(last)
		f.sub, f.value = nil, json.RawMessage(v.JSON())
	}
	var b bytes.Buffer
	root.write(&b)
	key := b.String()
	ev.Key = &key
	return nil
}

// keyDoc reads a record's key as JSON, for the key properties step.
func (d *decoded) keyDoc() (any, error) {
	switch {
	case d.KeyErr != "":
		return nil, fmt.Errorf("%s", d.KeyErr)
	case d.Key == nil:
		return nil, fmt.Errorf("the record has no key")
	}
	doc, err := jsonx.Parse(*d.Key)
	if err != nil {
		return nil, fmt.Errorf("the key is not JSON: %w", err)
	}
	return doc, nil
}
