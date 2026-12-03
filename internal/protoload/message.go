package protoload

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// What the kafka pack's Confluent Protobuf records and the asyncapi pack's
// Protobuf payloads need of a file: its messages by name, by Confluent's
// message indexes, and the one AsyncAPI takes for the payload.

// CompileSources compiles main, a file srcs holds by its path, with the files
// it imports: srcs's, or the standard imports. With comments, the files keep
// theirs, which RootMessage reads.
func CompileSources(srcs map[string]string, main string, comments bool) (*Set, error) {
	c := protocompile.Compiler{Resolver: resolver(&protocompile.SourceResolver{Accessor: protocompile.SourceAccessorFromMap(srcs)})}
	if comments {
		c.SourceInfoMode = protocompile.SourceInfoStandard
	}
	files, err := c.Compile(context.Background(), main)
	if err != nil {
		return nil, err
	}
	s := &Set{files: newFiles()}
	for _, f := range files {
		if err := s.register(f); err != nil {
			return nil, err
		}
		s.roots = append(s.roots, f)
	}
	return s, nil
}

// Main is the file the set was compiled for: the first it was read for.
func (s *Set) Main() protoreflect.FileDescriptor { return s.roots[0] }

// Messages are the messages a file defines, each followed by those it
// nests, as they are written; map fields' entries are left out.
func Messages(fd protoreflect.FileDescriptor) []protoreflect.MessageDescriptor {
	var out []protoreflect.MessageDescriptor
	var walk func(ms protoreflect.MessageDescriptors)
	walk = func(ms protoreflect.MessageDescriptors) {
		for i := range ms.Len() {
			m := ms.Get(i)
			if m.IsMapEntry() {
				continue
			}
			out = append(out, m)
			walk(m.Messages())
		}
	}
	walk(fd.Messages())
	return out
}

// names lists messages by their names without the file's package.
func names(fd protoreflect.FileDescriptor, ms []protoreflect.MessageDescriptor) string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = localName(fd, m)
	}
	return strings.Join(out, ", ")
}

// localName is a message's full name without its file's package:
// Scan.Location for a nested one.
func localName(fd protoreflect.FileDescriptor, m protoreflect.MessageDescriptor) string {
	return strings.TrimPrefix(string(m.FullName()), string(fd.Package())+".")
}

// MessageNamed finds a message of a file by its full name
// (parcels.scans.v1.Scan), its name without the file's package (Scan,
// Scan.Location), or its simple name when one message alone has it.
func MessageNamed(fd protoreflect.FileDescriptor, name string) (protoreflect.MessageDescriptor, error) {
	all := Messages(fd)
	var simple []protoreflect.MessageDescriptor
	for _, m := range all {
		switch name {
		case string(m.FullName()), localName(fd, m):
			return m, nil
		case string(m.Name()):
			simple = append(simple, m)
		}
	}
	if len(simple) == 1 {
		return simple[0], nil
	}
	if len(simple) > 1 {
		return nil, fmt.Errorf("%s has several messages named %s: name one as %s", fd.Path(), name, names(fd, simple))
	}
	return nil, fmt.Errorf("%s has no message %s: it has %s", fd.Path(), name, names(fd, all))
}

// TheMessage is a file's one message: the one it defines at its top level.
// A file of several names none: a step names one after a # then.
func TheMessage(fd protoreflect.FileDescriptor) (protoreflect.MessageDescriptor, error) {
	top := fd.Messages()
	switch top.Len() {
	case 0:
		return nil, fmt.Errorf("%s defines no message", fd.Path())
	case 1:
		return top.Get(0), nil
	}
	list := make([]protoreflect.MessageDescriptor, top.Len())
	for i := range top.Len() {
		list[i] = top.Get(i)
	}
	return nil, fmt.Errorf("%s defines several messages (%s): name the one to write after a #, %s#%s", fd.Path(), names(fd, list), fd.Path(), localName(fd, list[0]))
}

// Indexes are a message's message indexes in its file, as Confluent's
// Protobuf serializer writes them: the message's place among its file's
// messages, then among each message it is nested in, each counting the
// messages of its level as the descriptor has them (enums not, map fields'
// entries too, unless normalized leaves them out).
func Indexes(m protoreflect.MessageDescriptor, normalized bool) []int {
	var out []int
	for d := protoreflect.Descriptor(m); ; {
		parent := d.Parent()
		var siblings protoreflect.MessageDescriptors
		switch p := parent.(type) {
		case protoreflect.MessageDescriptor:
			siblings = p.Messages()
		case protoreflect.FileDescriptor:
			siblings = p.Messages()
		default:
			slices.Reverse(out)
			return out
		}
		n := 0
		for i := range siblings.Len() {
			s := siblings.Get(i)
			if s.FullName() == d.FullName() {
				break
			}
			if !normalized || !s.IsMapEntry() {
				n++
			}
		}
		out = append(out, n)
		if _, top := parent.(protoreflect.FileDescriptor); top {
			slices.Reverse(out)
			return out
		}
		d = parent
	}
}

// AtIndexes is the message of a file at Confluent message indexes, as
// Indexes counts them.
func AtIndexes(fd protoreflect.FileDescriptor, indexes []int, normalized bool) (protoreflect.MessageDescriptor, error) {
	if len(indexes) == 0 {
		indexes = []int{0}
	}
	level := fd.Messages()
	var m protoreflect.MessageDescriptor
	for _, want := range indexes {
		m = nil
		n := 0
		for i := range level.Len() {
			s := level.Get(i)
			if normalized && s.IsMapEntry() {
				continue
			}
			if n == want {
				m = s
				break
			}
			n++
		}
		if m == nil {
			return nil, fmt.Errorf("%s has no message at the indexes %v", fd.Path(), indexes)
		}
		level = m.Messages()
	}
	return m, nil
}

// RootMessage is the message of a file an AsyncAPI document's Protobuf
// payload is, as AsyncAPI's Protobuf schema parser finds it: the one no
// other message of the file has a field of; of several, the one whose
// comment says @RootNode. The file must be compiled with its comments.
func RootMessage(fd protoreflect.FileDescriptor) (protoreflect.MessageDescriptor, error) {
	all := Messages(fd)
	referenced := map[protoreflect.FullName]bool{}
	var refer func(ms protoreflect.MessageDescriptors)
	refer = func(ms protoreflect.MessageDescriptors) {
		for i := range ms.Len() {
			m := ms.Get(i)
			fields := m.Fields()
			for j := range fields.Len() {
				if t := fields.Get(j).Message(); t != nil && t.FullName() != m.FullName() {
					referenced[t.FullName()] = true
				}
			}
			refer(m.Messages())
		}
	}
	refer(fd.Messages())
	var roots []protoreflect.MessageDescriptor
	for _, m := range all {
		if !referenced[m.FullName()] {
			roots = append(roots, m)
		}
	}
	switch len(roots) {
	case 0:
		return nil, fmt.Errorf("%s has no root message: every message is a field of another", fd.Path())
	case 1:
		return roots[0], nil
	}
	var marked []protoreflect.MessageDescriptor
	for _, m := range roots {
		loc := fd.SourceLocations().ByDescriptor(m)
		if strings.Contains(loc.LeadingComments+loc.TrailingComments, "@RootNode") {
			marked = append(marked, m)
		}
	}
	if len(marked) == 1 {
		return marked[0], nil
	}
	return nil, fmt.Errorf("%s has more than one root message (%s): mark the payload's with a comment that says @RootNode", fd.Path(), names(fd, roots))
}

// FromJSON reads a message of md from proto JSON, which names its fields by
// their JSON names (shipmentId) or their own (shipment_id). types resolves
// the messages in its Any fields.
func FromJSON(md protoreflect.MessageDescriptor, b []byte, types *dynamicpb.Types) (*dynamicpb.Message, error) {
	m := dynamicpb.NewMessage(md)
	if err := (protojson.UnmarshalOptions{Resolver: types}).Unmarshal(b, m); err != nil {
		return nil, err
	}
	return m, nil
}
