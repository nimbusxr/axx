package protoload

import (
	"encoding/json"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// typedNumbers follows a message's descriptors everywhere proto JSON holds a
// number: fields, nested messages, lists, maps, wrappers and Anys.
func TestProtoJSONNumbers(t *testing.T) {
	set, err := Compile("numbers.proto", []string{"testdata"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := set.FindDescriptorByName("parcels.numbers.v1.Weighing")
	if err != nil {
		t.Fatal(err)
	}
	const anyOf = `"@type":"type.googleapis.com/`
	for _, c := range []struct{ in, want string }{
		{`{"kilos":6}`, `"kilos":6.0`},
		{`{"kilos":6.5}`, `"kilos":6.5`},
		{`{"kilos":1e21}`, `"kilos":1e+21`},
		{`{"kilos":-3}`, `"kilos":-3.0`},
		{`{"kilos":"NaN"}`, `"kilos":"NaN"`},
		{`{"kilos":"Infinity"}`, `"kilos":"Infinity"`},
		{`{"kilos":"-Infinity"}`, `"kilos":"-Infinity"`},
		{`{}`, `"kilos":0.0,"pounds":0.0,"grams":0,`},
		{`{"pounds":2}`, `"pounds":2.0`},
		{`{"pounds":1.1}`, `"pounds":1.1`},
		{`{"grams":"1200"}`, `"grams":1200`},
		{`{"pieces":3}`, `"pieces":3`},
		{`{"readings":[1,2.5,"NaN"]}`, `"readings":[1.0,2.5,"NaN"]`},
		{`{"parts":[{"kilos":1,"grams":"2"}]}`, `{"kilos":1.0,"pounds":0.0,"grams":2,`},
		{`{"byDepot":{"LEJ":4}}`, `"byDepot":{"LEJ":4.0}`},
		{`{"byParcel":{"PX-1":{"kilos":2}}}`, `"byParcel":{"PX-1":{"kilos":2.0,`},
		{`{"byId":{"12":7}}`, `"byId":{"12":7.0}`},
		{`{"grams_by_depot":{"LEJ":"12"}}`, `"gramsByDepot":{"LEJ":12}`},
		{`{"tare":1}`, `"tare":1.0`},
		{`{"margin":2}`, `"margin":2.0`},
		{`{"total":"12"}`, `"total":12`},
		{`{"extra":{"kilos":6,"fields":{"kilos":7},"grams":"12"}}`, `"extra":{"fields":{"kilos":7},"grams":"12","kilos":6}`},
		{`{"detail":{` + anyOf + `parcels.numbers.v1.Weighing","kilos":3,"grams":"4"}}`, `"detail":{` + anyOf + `parcels.numbers.v1.Weighing","kilos":3.0,"pounds":0.0,"grams":4,`},
		{`{"detail":{` + anyOf + `google.protobuf.Int64Value","value":"12"}}`, `"detail":{` + anyOf + `google.protobuf.Int64Value","value":12}`},
		{`{"detail":{` + anyOf + `google.protobuf.DoubleValue","value":6}}`, `"detail":{` + anyOf + `google.protobuf.DoubleValue","value":6.0}`},
		{`{"detail":{` + anyOf + `google.protobuf.Struct","value":{"kilos":6}}}`, `"detail":{` + anyOf + `google.protobuf.Struct","value":{"kilos":6}}`},
		{
			`{"detail":{` + anyOf + `google.protobuf.Any","value":{` + anyOf + `google.protobuf.Int64Value","value":"12"}}}`,
			`"detail":{` + anyOf + `google.protobuf.Any","value":{` + anyOf + `google.protobuf.Int64Value","value":12}}`,
		},
		{`{"details":[{` + anyOf + `parcels.numbers.v1.Reading","value":6}]}`, `"details":[{` + anyOf + `parcels.numbers.v1.Reading","value":6.0}]`},
	} {
		m := dynamicpb.NewMessage(d.(protoreflect.MessageDescriptor))
		if err := (protojson.UnmarshalOptions{Resolver: set.Types()}).Unmarshal([]byte(c.in), m); err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		got, err := MarshalJSON(m, set.Types())
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if !strings.Contains(string(got), c.want) {
			t.Errorf("%s:\n got  %s\n want %s", c.in, got, c.want)
		}
		if !json.Valid(got) {
			t.Errorf("%s: not JSON: %s", c.in, got)
		}
	}
}
