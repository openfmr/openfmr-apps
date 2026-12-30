package shop

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/openfmr/openfmr-apps/kit/server"
)

// paygate imitates the payment service.
type paygate struct {
	sync.Mutex
	payments map[string]map[string]string // by our sale
	down     bool
}

func (p *paygate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.Lock()
	defer p.Unlock()
	if p.down || r.Header.Get("Authorization") != "Api-Key right" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		var sent map[string]string
		_ = json.NewDecoder(r.Body).Decode(&sent)
		ref := "ST-" + sent["source_reference"]
		p.payments[ref] = map[string]string{"reference_id": ref, "source_reference": sent["source_reference"], "amount": sent["amount"], "status": "CREATED", "currency": "NPR", "payment_url": "https://pay.example.org/" + ref}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(p.payments[ref])
		return
	}
	one, ok := p.payments[strings.TrimPrefix(r.URL.Path, "/v1/payments/")]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(one)
}

// becomes sets what became of a payment.
func (p *paygate) becomes(ref string, values ...string) {
	p.Lock()
	defer p.Unlock()
	for i := 0; i < len(values); i += 2 {
		p.payments[ref][values[i]] = values[i+1]
	}
}

type world struct {
	t    *testing.T
	shop *Shop
	app  *server.App
	pay  *paygate
	now  time.Time
}

func begin(t *testing.T, selling bool) *world {
	w := &world{t: t, pay: &paygate{payments: map[string]map[string]string{}}, now: time.Date(2030, 1, 2, 10, 0, 0, 0, time.UTC)}
	public, _ := url.Parse("http://127.0.0.1:8089")
	c := Config{File: filepath.Join(t.TempDir(), "m.db"), Currency: "NPR", Share: 25, Now: func() time.Time { return w.now },
		Public: func(path string) string { return public.JoinPath(path).String() }}
	if selling {
		s := httptest.NewServer(w.pay)
		t.Cleanup(s.Close)
		pay, err := NewPaygate(s.URL, "right")
		if err != nil {
			t.Fatal(err)
		}
		c.Pay = pay
	}
	var err error
	if w.shop, err = Open(c); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.shop.Close() })
	login, err := server.NewPractice(public, "127.0.0.1:8089", "", map[string]server.Session{
		"cora": {UserName: "Cora"}, "sol": {UserName: "Sol"}, "bao": {UserName: "Bao"}, "ada": {UserName: "Ada", Roles: []string{Admin}}})
	if err != nil {
		t.Fatal(err)
	}
	if w.app, err = server.New(server.Config{Public: public, Screens: fstest.MapFS{"index.html": {Data: []byte("x")}}, Login: login,
		Sessions: server.NewMemory(time.Hour), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}); err != nil {
		t.Fatal(err)
	}
	w.shop.Register(w.app)
	return w
}

type caller struct {
	w      *world
	cookie *http.Cookie
}

func (w *world) as(name string) *caller {
	c := &caller{w: w}
	if name == "" {
		return c
	}
	res := c.raw("POST", "/api/login/practice", `{"as":"`+name+`"}`)
	if res.Code != http.StatusNoContent {
		w.t.Fatalf("login: %d %s", res.Code, res.Body)
	}
	c.cookie = res.Result().Cookies()[0]
	return c
}

func (c *caller) raw(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1:8089"+path, strings.NewReader(body))
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	res := httptest.NewRecorder()
	c.w.app.ServeHTTP(res, r)
	return res
}

// ask fails the test unless the answer has this status, and returns it.
func (c *caller) ask(status int, method, path, body string) map[string]any {
	c.w.t.Helper()
	res := c.raw(method, path, body)
	if res.Code != status {
		c.w.t.Fatalf("%s %s: %d %s, not %d", method, path, res.Code, res.Body, status)
	}
	var answer map[string]any
	_ = json.Unmarshal(res.Body.Bytes(), &answer)
	return answer
}

const dark = `{"kind":"theme","name":"Dark evening","summary":"A dark look for late hours.","about":"","notes":"","price":PRICE,"setup":{"mode":"dark"}}`

func priced(price string) string { return strings.Replace(dark, "PRICE", price, 1) }

// offer registers Cora, sends something in, and has it approved. It returns its id.
func (w *world) offer(price string) string {
	w.t.Helper()
	cora := w.as("cora")
	cora.ask(200, "PUT", "/api/market/me", `{"name":"Cora Contributor","about":"","contact":"cora@example.org","agreed":true}`)
	cora.ask(200, "POST", "/api/market/mine", priced(price))
	id := cora.ask(200, "GET", "/api/market/mine", "")["items"].([]any)[0].(map[string]any)["id"].(string)
	w.as("ada").ask(200, "POST", "/api/market/admin/versions/"+id+"/1", `{"approve":true,"why":""}`)
	return id
}

func count(answer map[string]any, name string) int { return len(answer[name].([]any)) }

func TestNothingIsLiveWithoutAReview(t *testing.T) {
	w := begin(t, false)
	cora, ada, all := w.as("cora"), w.as("ada"), w.as("")
	cora.ask(403, "POST", "/api/market/mine", priced("0")) // not registered yet
	cora.ask(422, "PUT", "/api/market/me", `{"name":"Cora","about":"","contact":"cora@example.org","agreed":false}`)
	id := w.offer("0")
	w.as("sol").ask(422, "PUT", "/api/market/me", `{"name":"CORA contributor","about":"","contact":"sol@example.org","agreed":true}`)

	item := all.ask(200, "GET", "/api/market/items/"+id, "")
	if item["name"] != "Dark evening" || item["version"] != 1.0 {
		t.Fatal(item)
	}
	// A new version changes nothing until somebody approved it.
	cora.ask(200, "POST", "/api/market/mine/"+id, strings.Replace(priced("0"), "Dark evening", "Better evening", 1))
	if got := all.ask(200, "GET", "/api/market/items/"+id, ""); got["name"] != "Dark evening" {
		t.Error("a version that nobody reviewed is shown")
	}
	ada.ask(422, "POST", "/api/market/admin/versions/"+id+"/2", `{"approve":false,"why":""}`)
	ada.ask(200, "POST", "/api/market/admin/versions/"+id+"/2", `{"approve":false,"why":"Too dark."}`)
	ada.ask(409, "POST", "/api/market/admin/versions/"+id+"/2", `{"approve":true,"why":""}`)
	cora.ask(200, "POST", "/api/market/mine/"+id, strings.Replace(priced("0"), "Dark evening", "Better evening", 1))
	ada.ask(200, "POST", "/api/market/admin/versions/"+id+"/3", `{"approve":true,"why":""}`)
	if got := all.ask(200, "GET", "/api/market/items/"+id, ""); got["name"] != "Better evening" || got["version"] != 3.0 {
		t.Error(got)
	}
	if got := all.ask(200, "POST", "/api/market/items/"+id+"/take", `{}`); got["setup"].(map[string]any)["mode"] != "dark" {
		t.Error(got)
	}
	// Taken out by the contributor, and taken down by the marketplace.
	cora.ask(200, "POST", "/api/market/mine/"+id+"/withdraw", "")
	all.ask(404, "GET", "/api/market/items/"+id, "")
	cora.ask(200, "POST", "/api/market/mine/"+id+"/show", "")
	ada.ask(200, "POST", "/api/market/admin/items/"+id, `{"hide":true,"why":"A clinic could not read it."}`)
	cora.ask(409, "POST", "/api/market/mine/"+id+"/show", "")
	cora.ask(404, "POST", "/api/market/mine/"+id, priced("0"))
	all.ask(404, "POST", "/api/market/items/"+id+"/take", `{}`)
}

func TestOnlyWhatAClinicCanUseGetsIn(t *testing.T) {
	w := begin(t, false)
	id := w.offer("0")
	cora := w.as("cora")
	for setup, field := range map[string]string{
		`{"mode":"dark","styles":"body{}"}`:                      "file",
		`{"light":{"text":"#ffffff"}}`:                           "file", // nobody could read it
		`{"mode":"dark","name":"My clinic"}`:                     "fileOwn",
		`"<script>"`:                                             "file",
		`{"mode":"` + strings.Repeat("x", 300<<10) + `"}`:        "file",
		`{"roles":{"staff":[{"id":"find"}]},"notice":"Closed."}`: "file",
	} {
		answer := cora.ask(422, "POST", "/api/market/mine", strings.Replace(priced("0"), `{"mode":"dark"}`, setup, 1))
		if got := answer["fields"].([]any)[0].(map[string]any)["name"]; got != field {
			t.Errorf("%.60s: %v, not %s", setup, got, field)
		}
	}
	for _, price := range []string{"-1", "5", "999", "10000001"} {
		cora.ask(422, "POST", "/api/market/mine", priced(price))
	}
	cora.ask(422, "POST", "/api/market/mine", strings.Replace(priced("0"), `"theme"`, `"appointments"`, 1))
	cora.ask(422, "POST", "/api/market/mine/"+id, `{"kind":"dashboard","name":"Short start","summary":"A short start page.","about":"","notes":"","price":0,"setup":{"roles":{"staff":[{"id":"find"}]}}}`)
}

func TestWhoMayDoWhat(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50000")
	for _, path := range []string{"GET /api/market/admin", "GET /api/market/admin/versions/" + id + "/1", "POST /api/market/admin/versions/" + id + "/1",
		"POST /api/market/admin/items/" + id, "POST /api/market/admin/sales/x/refund", "POST /api/market/admin/payouts"} {
		method, address, _ := strings.Cut(path, " ")
		w.as("").ask(401, method, address, "{}")
		w.as("cora").ask(403, method, address, "{}")
	}
	sol := w.as("sol")
	sol.ask(200, "PUT", "/api/market/me", `{"name":"Sol Second","about":"","contact":"sol@example.org","agreed":true}`)
	sol.ask(404, "POST", "/api/market/mine/"+id, priced("0")) // somebody else's
	sol.ask(404, "POST", "/api/market/mine/"+id+"/withdraw", "")
	// What costs money shows no content, and asks for a code.
	if _, has := w.as("").ask(200, "GET", "/api/market/items/"+id, "")["setup"]; has {
		t.Error("the content of something that costs money can be read")
	}
	w.as("").ask(402, "POST", "/api/market/items/"+id+"/take", `{}`)
	w.as("").ask(402, "POST", "/api/market/items/"+id+"/take", `{"code":"aaaaa-aaaaa-aaaaa-aaaaa"}`)
}

// buys starts a payment and returns the reference of the payment service.
func (c *caller) buys(id string) string {
	c.w.t.Helper()
	address := c.ask(200, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":50001}`)["address"].(string)
	return strings.TrimPrefix(address, "https://pay.example.org/")
}

func TestAPurchase(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50001") // can't be split evenly
	bao, ada, cora := w.as("bao"), w.as("ada"), w.as("cora")
	bao.ask(409, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":100}`) // an older price
	bao.ask(400, "POST", "/api/market/items/"+id+"/buy", `{"method":"cash","price":50001}`)
	cora.ask(409, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":50001}`)
	ref := bao.buys(id)
	if again := bao.buys(id); again != ref {
		t.Error("pressing twice made two payments")
	}
	sale := strings.TrimPrefix(ref, "ST-")

	// The browser says that it was paid, but the payment service doesn't.
	back := bao.raw("GET", "/pay/return?status=success&amount=500.01&source_reference="+sale+"&sig=sha256=00", "")
	if back.Code != 303 || back.Header().Get("Location") != "/purchases" {
		t.Error(back.Code, back.Header())
	}
	if p := bao.ask(200, "GET", "/api/market/purchases", "")["purchases"].([]any)[0].(map[string]any); p["state"] != "started" || p["code"] != nil {
		t.Fatal("a made-up return counts as paid: ", p)
	}
	w.pay.becomes(ref, "status", "SUCCESS", "currency", "USD") // a card from abroad
	for range 3 {
		bao.raw("GET", "/pay/return?source_reference="+sale, "")
	}
	p := bao.ask(200, "GET", "/api/market/purchases", "")["purchases"].([]any)[0].(map[string]any)
	code, _ := p["code"].(string)
	if p["state"] != "paid" || len(code) != 23 || p["incentive"] != nil {
		t.Fatal(p)
	}
	if got := w.as("").ask(200, "POST", "/api/market/items/"+id+"/take", `{"code":" `+strings.ToUpper(code)+` "}`); got["kind"] != "theme" {
		t.Error(got)
	}
	bao.ask(409, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":50001}`)

	// 25 % of 500.01 is 125.0025, so 125.00 stay and 375.01 go to Cora. Nothing gets lost.
	sums := ada.ask(200, "GET", "/api/market/admin", "")["sums"].(map[string]any)
	if sums["total"] != 50001.0 || sums["share"] != 12500.0 || sums["incentive"] != 37501.0 {
		t.Error(sums)
	}
	if strings.Contains(ada.raw("GET", "/api/market/admin", "").Body.String(), code) {
		t.Error("the code of a buyer is on the dashboard")
	}
	if a := cora.ask(200, "GET", "/api/market/mine", "")["account"].(map[string]any); a["owed"] != 37501.0 {
		t.Error(a)
	}
	pay := `{"contributor":1,"amount":30000,"owed":37501,"note":"Bank transfer 1"}`
	ada.ask(422, "POST", "/api/market/admin/payouts", strings.Replace(pay, "30000", "37502", 1))
	ada.ask(200, "POST", "/api/market/admin/payouts", pay)
	ada.ask(409, "POST", "/api/market/admin/payouts", pay) // pressed twice

	ada.ask(422, "POST", "/api/market/admin/sales/"+sale+"/refund", `{"why":""}`)
	ada.ask(200, "POST", "/api/market/admin/sales/"+sale+"/refund", `{"why":"Bought by mistake."}`)
	ada.ask(409, "POST", "/api/market/admin/sales/"+sale+"/refund", `{"why":"Bought by mistake."}`)
	w.as("").ask(402, "POST", "/api/market/items/"+id+"/take", `{"code":"`+code+`"}`)
	if a := cora.ask(200, "GET", "/api/market/mine", "")["account"].(map[string]any); a["owed"] != -30000.0 {
		t.Error("the next sales must make up for it: ", a)
	}
}

func TestPaymentsThatGoWrong(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50001")
	bao, ada := w.as("bao"), w.as("ada")
	state := func() map[string]any {
		return ada.ask(200, "GET", "/api/market/admin", "")["sales"].([]any)[0].(map[string]any)
	}

	ref := bao.buys(id)
	w.pay.becomes(ref, "status", "SUCCESS", "amount", "1.00")
	w.now = w.now.Add(5 * time.Minute)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w.shop.sweep(t.Context(), log) // nobody came back
	if s := state(); s["state"] != "review" || s["detail"] != "wrong_amount" {
		t.Fatal(s)
	}
	bao.ask(409, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":50001}`) // first somebody looks at it
	ada.ask(200, "POST", "/api/market/admin/sales/"+strings.TrimPrefix(ref, "ST-")+"/refund", `{"why":"Wrong amount."}`)

	// Two payment pages open, and both are paid.
	first := bao.buys(id)
	w.now = w.now.Add(time.Hour)
	second := bao.buys(id)
	if first == second {
		t.Fatal("an old payment page was used again")
	}
	w.pay.becomes(first, "status", "SUCCESS")
	w.pay.becomes(second, "status", "SUCCESS")
	w.now = w.now.Add(time.Hour)
	w.shop.sweep(t.Context(), log)
	if s := state(); s["state"] != "review" || s["detail"] != "paid_twice" {
		t.Error(s)
	}
	if sums := ada.ask(200, "GET", "/api/market/admin", "")["sums"].(map[string]any); sums["count"] != 1.0 {
		t.Error(sums)
	}

	// The payment service is away.
	sol := w.as("sol")
	w.pay.down = true
	sol.ask(502, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":50001}`)
	w.pay.down = false
	if n := count(sol.ask(200, "GET", "/api/market/purchases", ""), "purchases"); n != 0 {
		t.Error(n)
	}
	// It says that a payment failed, and later that it was paid after all.
	ref = sol.buys(id)
	sale := strings.TrimPrefix(ref, "ST-")
	bao.ask(404, "POST", "/api/market/purchases/"+sale+"/check", "")
	w.pay.becomes(ref, "status", "EXPIRED")
	sol.ask(200, "POST", "/api/market/purchases/"+sale+"/check", "")
	w.pay.becomes(ref, "status", "SUCCESS")
	if p := sol.ask(200, "POST", "/api/market/purchases/"+sale+"/check", ""); count(p, "purchases") != 1 {
		t.Error(p)
	}
}

func TestWithoutAPaymentServiceNothingIsSold(t *testing.T) {
	w := begin(t, false)
	id := w.offer("50001")
	if got := w.as("").ask(200, "GET", "/api/market/items/"+id, ""); got["selling"] != false {
		t.Error(got)
	}
	w.as("bao").ask(503, "POST", "/api/market/items/"+id+"/buy", `{"method":"card","price":50001}`)
}

func TestAmounts(t *testing.T) {
	for text, want := range map[string]int{"500.01": 50001, "500": 50000, "0.05": 5, "500.1": -1, "-5.00": -1, "1e3": -1, "": -1, "5,00": -1} {
		if got := minor(text); got != want {
			t.Errorf("%q is %d, not %d", text, got, want)
		}
	}
	if decimal(5) != "0.05" || decimal(50001) != "500.01" {
		t.Error(decimal(5), decimal(50001))
	}
	for _, address := range []string{"http://pay.example.org", "pay.example.org", ""} {
		if _, err := NewPaygate(address, "key"); err == nil {
			t.Errorf("%q is accepted", address)
		}
	}
}
