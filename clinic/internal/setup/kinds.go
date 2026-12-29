package setup

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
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
}

var kinds = map[string]kind{}

// read refuses parts that this version of the app doesn't know, because they could matter.
func read(raw json.RawMessage, into any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(into) == nil && d.Decode(new(json.RawMessage)) == io.EOF
}
