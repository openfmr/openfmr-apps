package medicines

import (
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Sign writes into a record who saved it last. Whoever logs in for practising has no name. Then the
// name of whoever saved it before goes, because the words are not theirs any more.
func Sign(record fhir.Record, key string, s server.Session) {
	who := map[string]any{}
	if s.Practitioner != "" {
		who["reference"] = "Practitioner/" + s.Practitioner
	}
	if s.UserName != "" {
		who["display"] = s.UserName // so that everybody can see it who may see the record
	}
	if delete(record, key); len(who) > 0 {
		record[key] = who
	}
}

// By is the name of the person that a record names there, or "".
func By(record fhir.Record, key string) string { return text(object(record[key]), "display") }
