// Package googletype registers Google's common types, the google/type/*.proto
// files (Money, Date, LatLng...), which Confluent's Protobuf serializers count
// among the well-known types: a .proto that imports one compiles without it
// on disk, and the Schema Registry resolves it without a reference. A pack
// that compiles such files imports this package; the core does not, so the
// types stay out of its binary.
package googletype

import (
	_ "google.golang.org/genproto/googleapis/type/calendarperiod" // google/type/calendar_period.proto
	_ "google.golang.org/genproto/googleapis/type/color"          // google/type/color.proto
	_ "google.golang.org/genproto/googleapis/type/date"           // google/type/date.proto
	_ "google.golang.org/genproto/googleapis/type/datetime"       // google/type/datetime.proto
	_ "google.golang.org/genproto/googleapis/type/dayofweek"      // google/type/dayofweek.proto
	_ "google.golang.org/genproto/googleapis/type/decimal"        // google/type/decimal.proto
	_ "google.golang.org/genproto/googleapis/type/expr"           // google/type/expr.proto
	_ "google.golang.org/genproto/googleapis/type/fraction"       // google/type/fraction.proto
	_ "google.golang.org/genproto/googleapis/type/interval"       // google/type/interval.proto
	_ "google.golang.org/genproto/googleapis/type/latlng"         // google/type/latlng.proto
	_ "google.golang.org/genproto/googleapis/type/localized_text" // google/type/localized_text.proto
	_ "google.golang.org/genproto/googleapis/type/money"          // google/type/money.proto
	_ "google.golang.org/genproto/googleapis/type/month"          // google/type/month.proto
	_ "google.golang.org/genproto/googleapis/type/phone_number"   // google/type/phone_number.proto
	_ "google.golang.org/genproto/googleapis/type/postaladdress"  // google/type/postal_address.proto
	_ "google.golang.org/genproto/googleapis/type/quaternion"     // google/type/quaternion.proto
	_ "google.golang.org/genproto/googleapis/type/timeofday"      // google/type/timeofday.proto
)
