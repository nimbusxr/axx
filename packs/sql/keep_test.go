package sql

import "testing"

// A check of a selection keeps the value it finds where the feature writes
// `$>name` (ADR 0024): a column's, as JSON of the column's type, and a
// property of the JSON a column holds. A later step selects by them.
func TestASelectionsValuesAreKeptForLaterSteps(t *testing.T) {
	h := sqliteDB(t)
	h.OK(selectRows, [][]string{{"postcode", `"10115"`}})
	h.OK("the 1st row reference column of the selection is '$>reference'")
	h.OK("the 1st row grams column of the selection is '$>grams'")
	h.OK("the 1st row signed column of the selection is '$>signed'")
	h.OK("the 1st row details property for the selection json properties are:", [][]string{{"zone", "$>zone"}})
	h.OK("the 1st row details property for the selection json properties match:", [][]string{{"zone", `[A-Z]{2}-\d $>again`}})

	// The text PX-1, the number 850 and the boolean, as they were.
	h.OK("a 2nd selection of rows is retrieved from the pickups table where:", [][]string{
		{"reference", "${var:reference}"}, {"grams", "${var:grams}"}, {"signed", "${var:signed}"},
	})
	h.OK("the 2nd selection has 1 row")
	h.OK("the 1st row details property for the 2nd selection json properties are:", [][]string{{"zone", "${var:zone}"}})
	h.OK("the 1st row details property for the 2nd selection json properties are:", [][]string{{"zone", "${var:again}"}})
	h.OK("the 1st row grams column of the 2nd selection is '${var:grams}'")
	_ = h.Fails(`the 1st row grams column of the 2nd selection is '"${var:grams}"'`, "differs")

	// A row's null is a value, and is kept as one. What a selection is
	// asked for keeps nothing: the step says what it takes there.
	h.OK("a 3rd selection of rows is retrieved from the pickups table where:", [][]string{{"reference", "PX-4"}})
	h.OK("the 1st row postcode column of the 3rd selection is '$>none'")
	h.OK("a 4th selection of rows is retrieved from the pickups table where:", [][]string{{"postcode", "${var:none}"}})
	h.OK("the 4th selection has 1 row")
	_ = h.Fails("a 5th selection of rows is retrieved from the pickups table where:", `write "$>reference"`, [][]string{{"reference", "$>reference"}})
}
