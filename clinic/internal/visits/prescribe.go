package visits

import (
	"net/http"

	"github.com/openfmr/openfmr-apps/clinic/internal/medicines"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// prescribe saves a new prescription in a step of a visit. The package medicines compares it with
// the patient's allergies.
func (v *visits) prescribe(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
	var form medicines.Form
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	encounter, err := v.read(r.Context(), s.Token, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return medicines.Prescribe(r.Context(), v.engine, s, encounter, r.PathValue("prescription"), form, v.now, func() ([]any, error) {
		if !isOpen(encounter) {
			return nil, changed // someone finished the visit
		}
		part := Part{Kind: "prescription", Step: form.Step}
		if err := v.begin(r.Context(), s, encounter, &part); err != nil || part.Step == "" {
			return nil, err
		}
		return []any{value(stepPart, "valueCode", part.Step)}, nil
	})
}
