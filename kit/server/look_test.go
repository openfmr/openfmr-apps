package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/openfmr/openfmr-apps/kit/theme"
)

func appWithLook(t *testing.T, cache string) (*App, *bytes.Buffer) {
	t.Helper()
	folder, err := theme.Load(fstest.MapFS{"theme.json": {Data: []byte(`{"name":"Folder","corner":7}`)}})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(home)
	log := &bytes.Buffer{}
	a, err := New(Config{Public: u, Login: testLogin{}, Sessions: NewMemory(time.Hour), Log: slog.New(slog.NewTextHandler(log, nil)),
		Look: folder, LookCache: cache, Screens: fstest.MapFS{"index.html": {}}})
	if err != nil {
		t.Fatal(err)
	}
	return a, log
}

// public is what somebody gets who never logged in.
func public(a *App) string {
	return ask(a, "GET", home+"/api/look", nil).Body.String() + ask(a, "GET", home+"/theme.css", nil).Body.String()
}

func TestEverybodySeesTheLookThatTheClinicChose(t *testing.T) {
	var logo bytes.Buffer
	_ = png.Encode(&logo, image.NewGray(image.Rect(0, 0, 4, 4)))
	a, _ := appWithLook(t, "")
	if got := public(a); !strings.Contains(got, `"name":"Folder"`) {
		t.Errorf("before: %s", got)
	}
	a.ShowLook([]byte(`{"name":"Screen","light":{"bar":"#123456"},"logo":"` + base64.StdEncoding.EncodeToString(logo.Bytes()) + `"}`))
	got := public(a)
	for _, want := range []string{`"name":"Screen"`, "--bar: #123456", "--corner: 7px"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	w := ask(a, "GET", home+"/theme/"+a.looks.current().Logo, nil)
	if w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(w.Body.Bytes(), logo.Bytes()) {
		t.Errorf("logo: %d %v", w.Code, w.Header())
	}
	a.ShowLook(nil)
	if got := public(a); !strings.Contains(got, `"name":"Folder"`) || strings.Contains(got, "#123456") {
		t.Errorf("back to the usual look: %s", got)
	}
}

func TestTheLookStaysAfterARestart(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "look.json")
	a, _ := appWithLook(t, cache)
	ask(a, "GET", home+"/api/session", login(t, a))
	a.ShowLook([]byte(`{"name":"Screen"}`))
	if kept, _ := os.ReadFile(cache); string(kept) != `{"name":"Screen"}` {
		t.Errorf("kept %s", kept) // and so no token
	}
	again, _ := appWithLook(t, cache)
	if got := public(again); !strings.Contains(got, `"name":"Screen"`) {
		t.Errorf("after a restart: %s", got)
	}
	again.ShowLook(nil)
	if last, _ := appWithLook(t, cache); !strings.Contains(public(last), `"name":"Folder"`) {
		t.Error("the old look came back")
	}
}

func TestADamagedLookStopsNothing(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "look.json")
	for _, content := range []string{"", "{oops", `{"light":{"accent":"#ffee00"}}`, `{"styles":"x.css"}`, strings.Repeat(" ", largestSetup) + "{}"} {
		if err := os.WriteFile(cache, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if a, _ := appWithLook(t, cache); !strings.Contains(public(a), `"name":"Folder"`) {
			t.Errorf("%.40q in the file: %s", content, public(a))
		}
	}
	a, log := appWithLook(t, filepath.Join(t.TempDir(), "no such folder", "look.json"))
	a.ShowLook([]byte(`{"name":"Screen"}`))
	if !strings.Contains(public(a), "Screen") || !strings.Contains(log.String(), "CLINIC_LOOK_CACHE") || strings.Contains(log.String(), "Screen") {
		t.Errorf("a file that can't be written: %s", log)
	}
	a.ShowLook([]byte(`{oops`))
	if !strings.Contains(public(a), `"name":"Folder"`) {
		t.Error("a damaged setup is shown")
	}
}

func TestOnlySomebodyLoggedInAsksForAdvice(t *testing.T) {
	a, _ := appWithLook(t, "")
	check := func(body string, in bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", home+"/api/look/check", strings.NewReader(body))
		if in {
			r.AddCookie(login(t, a))
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w
	}
	if w := check(`{}`, false); w.Code != 401 {
		t.Errorf("without a login: %d", w.Code)
	}
	if w := check(`{"light":{"accent":"#ffee00"}}`, true); w.Code != 200 || !strings.Contains(w.Body.String(), `"better":{"light":{"accent":"#`) || !strings.Contains(w.Body.String(), `"name":"Folder"`) {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
	if w := check(`{"styles":"x"}`, true); w.Code != 400 {
		t.Errorf("got %d", w.Code)
	}
	if w := check(`{"name":"City","font":"a"`+strings.Repeat(" ", largestSetup)+`}`, true); w.Code != 400 {
		t.Errorf("a huge one: %d", w.Code)
	}
	if strings.Contains(public(a), "ffee00") {
		t.Error("what was only checked is shown")
	}
}

func TestManyAtOnce(t *testing.T) {
	a, _ := appWithLook(t, filepath.Join(t.TempDir(), "look.json"))
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			a.ShowLook([]byte([]string{`{"name":"One"}`, `{"name":"Two"}`}[i%2]))
			public(a)
		})
	}
	all.Wait()
	kept, _ := os.ReadFile(a.LookCache)
	if !strings.Contains(string(kept), a.looks.current().Name) {
		t.Errorf("shows %s but keeps %s", a.looks.current().Name, kept)
	}
}
