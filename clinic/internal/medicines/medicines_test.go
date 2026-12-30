package medicines

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	one   = "11111111-1111-4111-8111-111111111111"
	two   = "22222222-2222-4222-8222-222222222222"
	three = "33333333-3333-4333-8333-333333333333"
)

type clinic struct {
	*testing.T
	*enginetest.Engine
	*medicines
	clock time.Time
	who   server.Session
}

func open(t *testing.T) *clinic {
	c := &clinic{T: t, Engine: enginetest.Start(t), clock: time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC), who: server.Session{Token: "t"}}
	c.medicines = &medicines{c.Client, func() time.Time { c.clock = c.clock.Add(time.Second); return c.clock }}
	c.Put(fhir.Record{"resourceType": "Patient", "id": "p1"})
	return c
}

func (c *clinic) do(f func(*http.Request, server.Session) (any, error), patient, id, body string) (any, error) {
	r := httptest.NewRequestWithContext(c.Context(), "PUT", "/", strings.NewReader(body))
	r.SetPathValue("id", patient)
	for _, name := range []string{"allergy", "record", "prescription"} {
		r.SetPathValue(name, id)
	}
	return f(r, c.who)
}

func (c *clinic) known(answer any, err error) *Allergies {
	c.Helper()
	if err != nil {
		c.Fatal(err)
	}
	return answer.(*Allergies)
}

func (c *clinic) refused(want string, err error) {
	c.Helper()
	got := "nothing"
	var problem *server.Problem
	if errors.As(err, &problem) {
		got = problem.Code
		for _, f := range problem.Fields {
			got += " " + f.Name
		}
	} else if errors.Is(err, fhir.ErrChanged) {
		got = "changed_by_someone_else"
	} else if err != nil {
		got = err.Error()
	}
	if got != want {
		c.Errorf("got %q, want %q", got, want)
	}
}

var visit = fhir.Record{"id": "v1", "subject": map[string]any{"reference": "Patient/p1"}}

func (c *clinic) prescribe(id string, form Form) (*Prescription, error) {
	return Prescribe(c.Context(), c.Client, c.who, visit, id, form, c.now, func() ([]any, error) { return nil, nil })
}

func none(id, at string) fhir.Record {
	return fhir.Record{"resourceType": "AllergyIntolerance", "id": id, "patient": refer("Patient/p1"), "recordedDate": at,
		"clinicalStatus": coded("allergyintolerance-clinical", "active"),
		"code":           map[string]any{"coding": []any{map[string]any{"system": snomed, "code": noneCode}}}}
}

func allergy(id, at string, more fhir.Record) fhir.Record {
	record := fhir.Record{"resourceType": "AllergyIntolerance", "id": id, "patient": refer("Patient/p1"), "recordedDate": at, "code": map[string]any{"text": "Penicillin"}}
	for k, v := range more {
		record[k] = v
	}
	return record
}

func TestThreeStatesNeverLookAlike(t *testing.T) {
	over := fhir.Record{"clinicalStatus": coded("allergyintolerance-clinical", "resolved")}
	mistake := fhir.Record{"verificationStatus": coded("allergyintolerance-verification", "entered-in-error")}
	for name, test := range map[string]struct {
		records []fhir.Record
		state   string
		count   int
	}{
		"nothing":                              {nil, "not_asked", 0},
		"asked":                                {[]fhir.Record{none("n", "2026-01-01")}, "none", 0},
		"another program saved both":           {[]fhir.Record{none("n", "2026-02-01"), allergy("a", "2026-01-01", nil)}, "recorded", 1},
		"both, and the allergy has no date":    {[]fhir.Record{none("n", "2026-02-01"), allergy("a", "", nil)}, "recorded", 1},
		"over, and asked after it":             {[]fhir.Record{none("n", "2026-02-01"), allergy("a", "2026-01-01", over)}, "none", 1},
		"asked, then one that is over":         {[]fhir.Record{none("n", "2026-01-01"), allergy("a", "2026-02-01", over)}, "recorded", 1},
		"only one that is over":                {[]fhir.Record{allergy("a", "2026-02-01", over)}, "recorded", 1},
		"only a mistake":                       {[]fhir.Record{allergy("a", "2026-02-01", mistake)}, "not_asked", 0},
		"asked, and a mistake after it":        {[]fhir.Record{none("n", "2026-01-01"), allergy("a", "2026-02-01", mistake)}, "none", 0},
		"an allergy that has no words or code": {[]fhir.Record{allergy("a", "2026-02-01", fhir.Record{"code": nil})}, "recorded", 1},
	} {
		got := understand(test.records)
		if got.State != test.state || len(got.Allergies) != test.count || (got.Asked != nil) != (test.state == "none") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAllergyThatCannotBeReadIsNoEmptyList(t *testing.T) {
	c := open(t)
	for _, status := range []int{500, 403, 502} {
		c.Before = func(method, key string) int {
			if strings.HasPrefix(key, "AllergyIntolerance") {
				return status
			}
			return 0
		}
		if answer, err := c.do(c.showAllergies, "p1", "", ""); err == nil {
			t.Errorf("%d: %+v", status, answer)
		}
	}
}

func TestRecordingAllergies(t *testing.T) {
	c := open(t)
	c.who.Practitioner, c.who.UserName = "dr", "Doctor Example"
	got := c.known(c.do(c.saveNone, "p1", one, `{}`))
	if got.State != "none" || got.Asked.By != "Doctor Example" || !got.MaySave {
		t.Errorf("%+v", got)
	}
	got = c.known(c.do(c.saveAllergy, "p1", two, `{"to":" Penicillin ","reaction":"Rash","severity":"high","certain":false}`))
	if got.State != "recorded" || got.Asked != nil || got.Allergies[0].To != "Penicillin" || *got.Allergies[0].Certain || got.Allergies[0].By != "Doctor Example" {
		t.Errorf("%+v", got)
	}
	record := c.Records["AllergyIntolerance/"+two]
	if record["criticality"] != "high" || !has(record["clinicalStatus"], "active") || !has(record["verificationStatus"], "unconfirmed") || text(object(record["recorder"]), "reference") != "Practitioner/dr" {
		t.Errorf("%v", record)
	}
	saves := len(c.Saves)
	c.known(c.do(c.saveAllergy, "p1", two, `{"to":"Penicillin","reaction":"Rash","severity":"high","certain":false}`)) // the last answer was lost
	if len(c.Saves) != saves {
		t.Error("saved twice")
	}
	_, err := c.do(c.saveNone, "p1", three, `{}`)
	c.refused("changed_by_someone_else", err)
	_, err = c.do(c.saveAllergy, "p1", two, `{"to":"Nuts","version":"7"}`)
	c.refused("changed_by_someone_else", err)
	_, err = c.do(c.saveAllergy, "p2", two, `{"to":"Nuts","version":"1"}`)
	c.refused("not_found", err)
	_, err = c.do(c.saveAllergy, "p1", one, `{"to":"Nuts","version":"1"}`)
	c.refused("not_found", err) // it says that there are none
	_, err = c.do(c.saveAllergy, "p1", three, `{"to":" ","severity":"bad"}`)
	c.refused("invalid to severity", err)

	got = c.known(c.do(c.saveAllergy, "p1", two, `{"to":"Penicillin","reaction":"Rash","severity":"high","certain":true,"state":"over","version":"1"}`))
	if got.State != "recorded" || got.Allergies[0].State != "over" {
		t.Errorf("%+v", got)
	}
	got = c.known(c.do(c.saveNone, "p1", three, `{}`))
	if got.State != "none" || got.Asked.ID != three || len(got.Allergies) != 1 {
		t.Errorf("%+v", got)
	}
	got = c.known(c.do(c.saveNone, "p1", three, `{"mistake":true,"version":"1"}`))
	if got.State != "recorded" {
		t.Errorf("%+v", got)
	}
	got = c.known(c.do(c.saveAllergy, "p1", two, `{"to":"","state":"mistake","version":"2"}`))
	if got.State != "none" || got.Asked.ID != one || c.Records["AllergyIntolerance/"+two]["clinicalStatus"] != nil {
		t.Errorf("%+v", got)
	}
	c.who = server.Session{Token: "t", Person: server.Person{Issuer: "https://login.example", Subject: "x"}}
	_, err = c.do(c.saveNone, "p1", three, `{}`)
	c.refused("no_name", err)
}

func TestChangeKeepsWhatAnotherProgramRecorded(t *testing.T) {
	c := open(t)
	code := map[string]any{"coding": []any{map[string]any{"system": snomed, "code": "91936005", "display": "Allergy to penicillin"}}}
	c.Put(allergy("a", "2026-01-01", fhir.Record{"code": code, "category": []any{"medication"},
		"reaction": []any{map[string]any{"severity": "severe", "manifestation": []any{map[string]any{"text": "Rash"}}}}}))
	got := c.known(c.do(c.saveAllergy, "p1", "a", `{"to":"Allergy to penicillin","reaction":"Rash, fever","version":"1"}`))
	record := c.Records["AllergyIntolerance/a"]
	first := object(list(record["reaction"])[0])
	if got.Allergies[0].Code != "91936005" || list(record["category"])[0] != "medication" || first["severity"] != "severe" || got.Allergies[0].Reaction != "Rash, fever" {
		t.Errorf("%v", record)
	}
	c.known(c.do(c.saveAllergy, "p1", "a", `{"to":"Penicillin V","reaction":"Rash, fever","version":"2"}`))
	if object(c.Records["AllergyIntolerance/a"]["code"])["coding"] != nil {
		t.Error("the code still says what the words said before")
	}
}

func TestWordsThatAreAlike(t *testing.T) {
	for _, pair := range [][2]string{
		{"Penicillin", "penicillin V 500 mg"}, {"Allergy to penicillins", "Penicillin V"}, {"Penicillin", "Phenoxymethylpenicillin"},
		{"penicilin", "Penicillin"}, {"Amoxycillin", "Amoxicillin 250"}, {"Ibuprofène", "IBUPROFENE"}, {"البنسلين", "بنسلين"}, {"青霉素", "青霉素V钾片"},
		{"ASA", "asa 100"}, {"Co-trimoxazole", "co trimoxazole"}, {"Aspirin (rash)", "Aspirin"},
	} {
		if !alike(pair[0], pair[1]) || !alike(pair[1], pair[0]) {
			t.Errorf("%q and %q should be alike", pair[0], pair[1])
		}
	}
	for _, pair := range [][2]string{
		{"Penicillin", "Amoxicillin"}, {"Nuts", "Paracetamol"}, {"500", "Paracetamol 500"}, {"", "Aspirin"}, {"–", "Aspirin"}, {"Vitamin B", "Aspirin B"}, {"Latex", "Ibuprofen"}, {"Egg", "Eggplant"},
	} {
		if alike(pair[0], pair[1]) {
			t.Errorf("%q and %q should not be alike", pair[0], pair[1])
		}
	}
}

func TestPrescribing(t *testing.T) {
	c := open(t)
	c.who.Practitioner, c.who.UserName = "dr", "Doctor Example"
	c.Put(allergy("a", "2026-01-01", nil))
	paracetamol := Form{Medicine: "Paracetamol", Amount: "500 mg", Often: "twice a day", Long: "7 days", LongValue: "7", LongUnit: "d", Note: "With water"}
	p, err := c.prescribe(one, paracetamol)
	if err != nil || p.How != "500 mg, twice a day, 7 days" || p.Note != "With water" || p.State != "active" || p.By != "Doctor Example" || p.VisitID != "v1" || len(p.Matches) > 0 {
		t.Fatalf("%+v %v", p, err)
	}
	dosage := object(list(c.Records["MedicationRequest/"+one]["dosageInstruction"])[0])
	dose := object(object(list(dosage["doseAndRate"])[0])["doseQuantity"])
	long := object(object(object(dosage["timing"])["repeat"])["boundsDuration"])
	if dose["unit"] != "mg" || dose["value"].(interface{ String() string }).String() != "500" || long["code"] != "d" {
		t.Errorf("%v", dosage)
	}
	saves := len(c.Saves)
	if _, err := c.prescribe(one, paracetamol); err != nil || len(c.Saves) != saves {
		t.Error("a lost answer can't be asked for again:", err)
	}
	_, err = c.prescribe(one, Form{Medicine: "Ibuprofen"})
	c.refused("changed_by_someone_else", err)

	v := Form{Medicine: "Penicillin V"}
	_, err = c.prescribe(two, v)
	c.refused("allergy_matches a", err)
	v.Despite = []string{"a"}
	_, err = c.prescribe(two, v)
	c.refused("allergy_matches a", err) // without a reason
	v.Despite, v.DespiteReason = []string{"b"}, "Tested, and it is none"
	_, err = c.prescribe(two, v)
	c.refused("allergy_matches a", err) // not the one that was seen
	if len(c.Saves) != saves {
		t.Error("saved although it was refused")
	}
	v.Despite = []string{"a"}
	p, err = c.prescribe(two, v)
	if err != nil || p.DespiteReason != "Tested, and it is none" || !slices.Equal(p.Despite, []string{"Penicillin"}) || len(p.Matches) > 0 {
		t.Errorf("%+v %v", p, err)
	}
	for _, wrong := range []Form{{}, {Medicine: "A", Long: "7 days"}, {Medicine: "A", Long: "7", LongValue: "0", LongUnit: "d"}, {Medicine: "A", Code: "x"}} {
		if _, err := c.prescribe(three, wrong); err == nil {
			t.Errorf("%+v went through", wrong)
		}
	}
	c.who.Rights = "system/MedicationRequest.rs system/AllergyIntolerance.crus"
	_, err = c.prescribe(three, Form{Medicine: "Penicillin"})
	c.refused("not_allowed", err)
}

func TestAllergyByCodeFromAnotherProgram(t *testing.T) {
	c := open(t)
	c.Put(allergy("a", "2026-01-01", fhir.Record{"code": map[string]any{"text": "PCN", "coding": []any{map[string]any{"system": "http://rx.example", "code": "70618"}}}}))
	_, err := c.prescribe(one, Form{Medicine: "Phenoxymethyl", Code: "http://rx.example|70618"})
	c.refused("allergy_matches a", err)
	if _, err := c.prescribe(one, Form{Medicine: "Phenoxymethyl", Code: "http://other.example|70618"}); err != nil {
		t.Error(err)
	}
	c.Put(allergy("b", "2026-01-01", fhir.Record{"code": nil}))
	_, err = c.prescribe(two, Form{Medicine: "Anything"})
	c.refused("allergy_matches b", err) // nobody could compare it
}

func TestAllergyRecordedMeanwhile(t *testing.T) {
	c := open(t)
	looks := 0
	c.Before = func(method, key string) int {
		if key == "AllergyIntolerance/_search" {
			if looks++; looks == 2 { // between the check and the look after saving
				c.Put(allergy("a", "2026-01-01", nil))
			}
		}
		return 0
	}
	p, err := c.prescribe(one, Form{Medicine: "Penicillin V"})
	if err != nil || !slices.Equal(p.Matches, []string{"Penicillin"}) {
		t.Fatalf("%+v %v", p, err)
	}
	// It stays marked for everybody, until it is stopped.
	list := func() prescriptions {
		answer, err := c.do(c.showPrescriptions, "p1", "", "")
		if err != nil {
			t.Fatal(err)
		}
		return answer.(prescriptions)
	}
	if got := list().Prescriptions[0]; len(got.Matches) != 1 {
		t.Errorf("%+v", got)
	}
	answer, err := c.do(c.stop, "p1", one, `{"reason":"Allergic","version":"1"}`)
	if err != nil || answer.(Prescription).State != "stopped" {
		t.Errorf("%+v %v", answer, err)
	}
	if got := list().Prescriptions[0]; len(got.Matches) != 0 || got.StopReason != "Allergic" || got.Stopped == "" {
		t.Errorf("%+v", got)
	}
	if _, err = c.do(c.stop, "p1", one, `{"reason":"Allergic","version":"1"}`); err != nil {
		t.Error("a lost answer can't be asked for again:", err)
	}
	_, err = c.do(c.stop, "p1", one, `{"reason":"Other","version":"2"}`)
	c.refused("changed_by_someone_else", err)
	_, err = c.do(c.stop, "p2", one, `{"reason":"Allergic","version":"2"}`)
	c.refused("not_found", err)
}

func TestAllergiesThatCannotBeRead(t *testing.T) {
	c := open(t)
	status := 500
	c.Before = func(method, key string) int {
		if strings.HasPrefix(key, "AllergyIntolerance") {
			return status
		}
		return 0
	}
	_, err := c.prescribe(one, Form{Medicine: "Paracetamol"})
	c.refused("allergy_matches unread", err)
	p, err := c.prescribe(one, Form{Medicine: "Paracetamol", Despite: []string{"unread"}, DespiteReason: "Asked the patient"})
	if err != nil || !p.DespiteUnread || !p.Unchecked || p.DespiteReason != "Asked the patient" {
		t.Errorf("%+v %v", p, err)
	}
	status = 401 // the login ended, which is no reason to go on without looking
	var refused *fhir.Refused
	if _, err := c.prescribe(two, Form{Medicine: "Paracetamol", Despite: []string{"unread"}, DespiteReason: "x"}); !errors.As(err, &refused) || refused.Status != 401 {
		t.Error(err)
	}
}

func TestPrescriptionsOfOtherPrograms(t *testing.T) {
	c := open(t)
	request := func(more fhir.Record) fhir.Record {
		record := fhir.Record{"resourceType": "MedicationRequest", "id": "m", "status": "active", "intent": "order", "medicationCodeableConcept": map[string]any{"text": "Aspirin"}}
		for k, v := range more {
			record[k] = v
		}
		c.Put(record)
		return c.Records["MedicationRequest/m"]
	}
	forDays := func(n int) []any {
		return []any{map[string]any{"timing": map[string]any{"repeat": map[string]any{"boundsDuration": map[string]any{"value": n, "code": "d"}}}}}
	}
	for want, more := range map[string]fhir.Record{
		"active":    {"authoredOn": "2026-02-25", "dosageInstruction": forDays(5)}, // its last day is today
		"finished":  {"authoredOn": "2026-02-20", "dosageInstruction": forDays(5)},
		"stopped":   {"status": "cancelled"},
		"unclear":   {"status": "on-hold"},
		"forbidden": {"doNotPerform": true},
	} {
		if p, ok := c.read(request(more)); !ok || p.State != want {
			t.Errorf("%s: %+v", want, p)
		}
	}
	if p, _ := c.read(request(fhir.Record{"intent": "plan"})); p.State != "unclear" {
		t.Errorf("%+v", p)
	}
	if p, _ := c.read(request(fhir.Record{"dosageInstruction": forDays(100)})); p.How != "" || !p.HowUnread {
		t.Errorf("%+v", p)
	}
	for _, status := range []string{"draft", "entered-in-error"} {
		if _, ok := c.read(request(fhir.Record{"status": status})); ok {
			t.Error(status, "counts")
		}
	}
	p, _ := c.read(request(fhir.Record{"medicationCodeableConcept": nil, "medicationReference": refer("#x"),
		"contained": []any{map[string]any{"resourceType": "Medication", "id": "x", "code": map[string]any{"text": "Ibuprofen"}}}}))
	if p.Medicine != "Ibuprofen" {
		t.Errorf("%+v", p)
	}
}
