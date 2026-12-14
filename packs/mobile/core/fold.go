package mobilecore

import (
	"context"
	"fmt"

	"github.com/nimbusxr/axx/core"
)

var foldParam = core.ParamType{
	Name:    "fold",
	Regexps: []string{`half folded|folded|unfolded`},
	Doc: "how a folding phone is left: `folded` (shut, its outer screen showing), `half folded` (partly open, as it " +
		"stands on a table) or `unfolded` (open flat, its inner screen showing)",
	Values:   []string{"folded", "half folded", "unfolded"},
	Examples: []string{"folded", "half folded", "unfolded"},
}

// folds are what a device calls the ways a step leaves it (Folding.Fold's names).
var folds = map[string]string{"folded": "closed", "half folded": "half", "unfolded": "open"}

func foldSteps() []core.StepDef {
	return []core.StepDef{{
		ID: "mobile-core.phone-fold", Keyword: "When", Since: "0.8.16",
		Expr: "the {word} app's phone is {fold}",
		Doc: "Fold the app's folding phone, or open it, as the person holding it does: `folded` shuts it, and the app goes on " +
			"on its outer screen; `unfolded` opens it flat, and the app goes on on its inner screen; `half folded` leaves it " +
			"partly open, as it stands on a table. An Android phone that is shut locks: the step unlocks it, so the app is in " +
			"front again when it ends. Before the app is launched, it is the phone the app then starts on. The phone is as it " +
			"was again for the next scenario. On an iOS Simulator of a folding iPhone (the iPhone Duo's) and an Android " +
			"emulator of a folding phone (an AVD of one, the Pixel Fold's say): a phone in the hand is folded by hand.",
		Examples: []string{
			"When the courier app's phone is folded",
			"When the courier app's phone is unfolded",
			"When the courier app's phone is half folded",
		},
		Run: func(sc *core.Scenario, a core.Args) error {
			name, how := a.String(0), a.String(1)
			return onDevice(sc, name, true, func(ctx context.Context, d Device) error {
				f, ok := d.(Folder)
				if !ok {
					return fmt.Errorf("the %s app's phone cannot be %s: axx folds the phone of an iOS Simulator of a folding iPhone or an Android emulator of a folding phone", name, how)
				}
				sc.Log("the %s app's phone is %s", name, how)
				// What the video shows of the phone stays as it was while the phone switches
				// screens, and takes up the one that shows the app once it is done.
				resume := foldingScreen(sc, name)
				defer resume()
				return f.FoldTo(ctx, folds[how])
			})
		},
	}}
}
