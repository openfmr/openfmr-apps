package visits

import (
	"context"
	"errors"
	"net/url"
	"slices"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// arriving returns an appointment that a visit can start from, or the visit that it has already.
func (v *visits) arriving(ctx context.Context, token, id, patient string) (appointment fhir.Record, visit string, err error) {
	if appointment, err = v.engine.Read(ctx, token, "Appointment", id); err != nil {
		return nil, "", err
	}
	participants, _ := appointment["participant"].([]any)
	if !slices.ContainsFunc(participants, func(one any) bool { return reference(object(one), "actor") == "Patient/"+patient }) {
		return nil, "", notFound // it is somebody else's
	}
	if visit, err = v.visitOf(ctx, token, id); err != nil || visit != "" {
		return nil, visit, err
	}
	if !slices.Contains([]string{"proposed", "pending", "booked", "arrived", "checked-in"}, text(appointment, "status")) {
		return nil, "", changed // it was cancelled, or the patient did not come. Someone must correct that first
	}
	return appointment, "", nil
}

func (v *visits) visitOf(ctx context.Context, token, appointment string) (string, error) {
	page, err := v.engine.Search(ctx, token, "Encounter", url.Values{"appointment": {"Appointment/" + appointment}, "_count": {"20"}}, "")
	if err != nil {
		return "", err
	}
	for _, encounter := range page.Matches {
		if shown(encounter) && refersTo(encounter, appointment) {
			return text(encounter, "id"), nil
		}
	}
	return "", nil
}

func refersTo(encounter fhir.Record, appointment string) bool {
	all, _ := encounter["appointment"].([]any)
	return slices.ContainsFunc(all, func(one any) bool { return text(object(one), "reference") == "Appointment/"+appointment })
}

// checkIn saves the new visit together with the appointment, with the version that was read. So of two
// people who check the same patient in at the same moment, only one starts a visit, and the other
// gets that one.
func (v *visits) checkIn(ctx context.Context, token string, appointment, encounter fhir.Record, id string) (string, error) {
	of := text(appointment, "id")
	encounter["id"], encounter["appointment"] = id, []any{map[string]any{"reference": "Appointment/" + of}}
	appointment["status"] = "arrived"
	_, err := v.engine.Transaction(ctx, token, appointment, encounter)
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, fhir.ErrChanged), errors.Is(err, fhir.ErrLost):
		if visit, lookErr := v.visitOf(ctx, token, of); lookErr == nil && visit != "" {
			return visit, nil
		}
	}
	return "", err
}
