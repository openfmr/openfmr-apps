package setup

import (
	"encoding/json"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/setups"
)

// kind is one thing that a clinic can set up. Each has a file of its own here, which adds it to
// kinds. The screens hold the usual setup, which counts while the clinic has none of its own.
type kind struct {
	recordType string
	// check returns the setup as Go values, and what is wrong with it. If nothing is, the app can
	// work with it. Only what it returns is kept, so leave out nothing that matters.
	check func(json.RawMessage) (any, []server.Field)
	// describe may add to the record what other programs understand, such as the questions of a
	// form. The app itself reads only the setup.
	describe func(record fhir.Record, setup json.RawMessage)
	// brief may leave large parts, such as a picture, out of what every screen and the list of
	// earlier versions get.
	brief func(json.RawMessage) json.RawMessage
	// own are the parts that belong to one clinic. A setup from elsewhere never replaces them.
	own []string
}

var kinds = map[string]kind{}

// What the kit knows about setups, by the names that this package had for it.
type (
	Words     = setups.Words
	Field     = setups.Field
	Option    = setups.Option
	Vital     = setups.Vital
	Workflow  = setups.Workflow
	VisitType = setups.VisitType
	Step      = setups.Step
)

const (
	Translation   = setups.Translation
	longestNotice = setups.LongestNotice
)

var (
	WordsIn          = setups.WordsIn
	ReadVisitType    = setups.ReadVisitType
	read             = setups.Read
	checkPatientForm = setups.CheckPatientForm
	checkVisitForm   = setups.CheckVisitForm
	checkWorkflow    = setups.CheckWorkflow
	checkDashboard   = setups.CheckDashboard
)
