package staff

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

func TestChangingAPersonKeepsWhatTheAppDoesNotKnow(t *testing.T) {
	const issuer = "https://login.example.org"
	admin := server.Session{Person: server.Person{Issuer: issuer, Subject: "admin"}}
	e := enginetest.Start(t)
	put := func(id string, m Member) (Member, error) {
		answer, err := keep(t.Context(), e.Client, admin, id, m)
		saved, _ := answer.(Member)
		return saved, err
	}
	e.Put(fhir.Record{"resourceType": "Practitioner", "id": "p", "birthDate": "1980", "name": []any{map[string]any{"text": "Asha"}},
		"identifier": []any{map[string]any{"system": "https://other.example.org", "value": "x"}, map[string]any{"system": issuer, "value": "1"}},
		"extension":  []any{map[string]any{"url": "https://other.example.org/e", "valueString": "kept"}}})
	form := Member{Version: "1", Work: "Midwife", Bookable: true, Login: "2"}
	form.Name = "Asha"
	saved, err := put("p", form)
	if err != nil || saved.Work != "Midwife" || !saved.Bookable || saved.Login != "2" || saved.Version != "2" {
		t.Fatalf("got %+v, %v", saved, err)
	}
	text, _ := json.Marshal(e.Records["Practitioner/p"])
	for _, kept := range []string{`"birthDate":"1980"`, `"value":"x"`, `"kept"`} {
		if !strings.Contains(string(text), kept) {
			t.Errorf("%s is gone from %s", kept, text)
		}
	}
	// The same again, because the answer got lost. Then a change to an old version.
	if again, err := put("p", form); err != nil || again.Version != "2" {
		t.Errorf("again: got %+v, %v", again, err)
	}
	form.Name = "Other"
	if _, err := put("p", form); !errors.Is(err, changed) {
		t.Errorf("an old version: got %v", err)
	}
	// Nobody gets a login that somebody else has, also if that one left.
	form.Version, form.Name, form.Left, form.Login = "2", "Asha", true, "2"
	if _, err := put("p", form); err != nil {
		t.Fatal(err)
	}
	second := Member{Login: "2"}
	second.Name = "Bela"
	if _, err := put("q", second); !errors.Is(err, taken) {
		t.Errorf("a login twice: got %v", err)
	}
	second.Login = ""
	if saved, err := put("q", second); err != nil || saved.ID != "q" || saved.Left {
		t.Errorf("a new one: got %+v, %v", saved, err)
	}
	second.Name = " "
	if _, err := put("r", second); err == nil {
		t.Error("somebody without a name")
	}
}

// The Keycloak for trying out must give exactly the rights of the table.
func TestTheLoginServerForTryingOutHasTheTable(t *testing.T) {
	text, err := os.ReadFile("../../../login/realm.json")
	if err != nil {
		t.Fatal(err)
	}
	var realm struct {
		ScopeMappings []struct {
			ClientScope string
			Roles       []string
		}
		Clients []struct{ DefaultClientScopes []string }
	}
	if err := json.Unmarshal(text, &realm); err != nil || len(realm.Clients) != 1 {
		t.Fatal(err)
	}
	for _, role := range Roles {
		want := strings.Fields(Rights("user", role))
		var got []string
		for _, one := range realm.ScopeMappings {
			if slices.Contains(one.Roles, role) && slices.Contains(realm.Clients[0].DefaultClientScopes, one.ClientScope) {
				got = append(got, one.ClientScope)
			}
		}
		slices.Sort(want)
		slices.Sort(got)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", role, got, want)
		}
	}
	// A scope without roles would be for everybody.
	if len(realm.ScopeMappings) != len(realm.Clients[0].DefaultClientScopes) {
		t.Error("some scopes belong to no role")
	}
}
