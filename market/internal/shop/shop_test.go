package shop

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/openfmr/openfmr-apps/kit/release"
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
	if r.URL.Path == "/transaction/status/" { // eSewa
		one, ok := p.payments[r.URL.Query().Get("transaction_uuid")]
		if !ok || one["amount"] != r.URL.Query().Get("total_amount") {
			one = map[string]string{"status": "NOT_FOUND"}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": one["status"], "transaction_uuid": r.URL.Query().Get("transaction_uuid"), "product_code": "EPAYTEST", "total_amount": json.RawMessage(`"` + strings.TrimSuffix(one["amount"], "0") + `"`)})
		return
	}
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
	public, _ := url.Parse("http://127.0.0.1:8095")
	c := Config{File: filepath.Join(t.TempDir(), "m.db"), Currency: "NPR", Share: 25, Releases: releases, Now: func() time.Time { return w.now },
		Public: func(path string) string { return public.JoinPath(path).String() }}
	if selling {
		s := httptest.NewServer(w.pay)
		t.Cleanup(s.Close)
		pay, err := NewPaygate(s.URL, "right")
		if err != nil {
			t.Fatal(err)
		}
		esewa, err := NewEsewa(s.URL, "EPAYTEST", "secret")
		if err != nil {
			t.Fatal(err)
		}
		c.Pay = map[string]Payments{"card": pay, "connectips": pay, "esewa": esewa}
	}
	var err error
	if w.shop, err = Open(c); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.shop.Close() })
	login, err := server.NewPractice(public, "127.0.0.1:8095", "", map[string]server.Session{
		"cora": {UserName: "Cora"}, "eve": {UserName: "Eve", Email: "eve@example.org"}, "sol": {UserName: "Sol"}, "ada": {UserName: "Ada", Roles: []string{Admin}}})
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
	key    string // of a clinic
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
	r := httptest.NewRequest(method, "http://127.0.0.1:8095"+path, strings.NewReader(body))
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	if c.key != "" {
		r.Header.Set("Authorization", "Clinic "+c.key)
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

const dark = `{"kind":"theme","name":"Dark evening","summary":"A dark look for late hours.","about":"","notes":"The first one.","label":"1.0","build":1,"from":"0.1.0","to":"0.3.0","price":PRICE,"setup":{"mode":"dark"}}`

func priced(price string) string { return strings.Replace(dark, "PRICE", price, 1) }

// offer registers Cora, sends something in, and has it approved. It returns its id.
func (w *world) offer(price string) string {
	w.t.Helper()
	cora := w.as("cora")
	cora.ask(200, "PUT", "/api/market/me", `{"name":"Cora Contributor","about":"","contact":"cora@example.org","agreed":true}`)
	cora.ask(200, "POST", "/api/market/mine", priced(price))
	w.test()
	id := cora.ask(200, "GET", "/api/market/mine", "")["items"].([]any)[0].(map[string]any)["id"].(string)
	w.test()
	w.as("ada").ask(200, "POST", "/api/market/admin/versions/"+id+"/1", `{"approve":true,"why":""}`)
	return id
}

// Three versions of OpenFMR. The oldest knows no text size.
var releases = []Release{{"0.1.0", func(_ context.Context, _ string, setup json.RawMessage) ([]string, error) {
	if strings.Contains(string(setup), "textSize") {
		return []string{"textSize"}, nil
	}
	return []string{}, nil
}}, {"0.2.0", fine}, {"0.3.0", fine}}

func fine(context.Context, string, json.RawMessage) ([]string, error) { return []string{}, nil }

// build is another build of what offer sends in.
func again(price, number, more string) string {
	return strings.Replace(strings.Replace(priced(price), `"build":1`, `"build":`+number, 1), "Dark evening", more, 1)
}

// test runs every test that waits.
func (w *world) test() {
	for w.shop.testNext(w.t.Context(), slog.New(slog.NewTextHandler(io.Discard, nil))) {
	}
}

// newest is Cora's newest build, as she sees it.
func (w *world) newest() map[string]any {
	return w.as("cora").ask(200, "GET", "/api/market/mine", "")["items"].([]any)[0].(map[string]any)["versions"].([]any)[0].(map[string]any)
}

func (w *world) clinic(letter string) *caller { return &caller{w: w, key: strings.Repeat(letter, 26)} }

// sees returns an item as this clinic sees it.
func (c *caller) sees(id string) map[string]any {
	c.w.t.Helper()
	for _, one := range c.ask(200, "POST", "/api/market/clinic/items", `{"kind":"theme","openfmr":"0.2.0"}`)["items"].([]any) {
		if one := one.(map[string]any); one["id"] == id {
			return one
		}
	}
	return nil
}

func (c *caller) install(status int, id, number string) map[string]any {
	c.w.t.Helper()
	return c.ask(status, "POST", "/api/market/clinic/install", `{"item":"`+id+`","openfmr":"0.2.0","number":`+number+`}`)
}

func (c *caller) installed(id, number string) {
	c.w.t.Helper()
	c.ask(200, "POST", "/api/market/clinic/installed", `{"item":"`+id+`","number":`+number+`}`)
}

func count(answer map[string]any, name string) int { return len(answer[name].([]any)) }

func TestNothingIsLiveWithoutAReview(t *testing.T) {
	w := begin(t, false)
	cora, ada, all := w.as("cora"), w.as("ada"), w.as("")
	cora.ask(403, "POST", "/api/market/mine", priced("0")) // not registered yet
	cora.ask(422, "PUT", "/api/market/me", `{"name":"Cora","about":"","contact":"cora@example.org","agreed":false}`)
	id := w.offer("0")
	w.as("sol").ask(422, "PUT", "/api/market/me", `{"name":"CORA contributor","about":"","contact":"sol@example.org","agreed":true}`)
	if item := all.ask(200, "GET", "/api/market/items/"+id, ""); item["name"] != "Dark evening" || item["version"] != 1.0 || item["from"] != "0.1.0" {
		t.Fatal(item)
	}
	// Every build must be higher than the last one that was sent in, whatever became of that.
	cora.ask(422, "POST", "/api/market/mine/"+id, again("0", "1", "Same build"))
	cora.ask(200, "POST", "/api/market/mine/"+id, again("0", "5", "Better evening"))
	if got := all.ask(200, "GET", "/api/market/items/"+id, ""); got["name"] != "Dark evening" {
		t.Error("a version that nobody reviewed is shown")
	}
	ada.ask(422, "POST", "/api/market/admin/versions/"+id+"/5", `{"approve":false,"why":""}`)
	w.test()
	ada.ask(200, "POST", "/api/market/admin/versions/"+id+"/5", `{"approve":false,"why":"Too dark."}`)
	ada.ask(409, "POST", "/api/market/admin/versions/"+id+"/5", `{"approve":true,"why":""}`)
	cora.ask(422, "POST", "/api/market/mine/"+id, again("0", "4", "Lower build"))
	cora.ask(422, "POST", "/api/market/mine/"+id, strings.Replace(again("0", "6", "No news"), "The first one.", " ", 1))
	cora.ask(200, "POST", "/api/market/mine/"+id, again("0", "6", "Better evening"))
	w.test()
	ada.ask(200, "POST", "/api/market/admin/versions/"+id+"/6", `{"approve":true,"why":""}`)
	if got := all.ask(200, "GET", "/api/market/items/"+id, ""); got["name"] != "Better evening" || got["version"] != 6.0 {
		t.Error(got)
	}
	// Taken out by the contributor, and taken down by the marketplace.
	has := w.clinic("a")
	has.installed(id, "6")
	cora.ask(200, "POST", "/api/market/mine/"+id+"/withdraw", "")
	all.ask(404, "GET", "/api/market/items/"+id, "")
	w.clinic("b").install(404, id, "0")
	has.install(200, id, "0") // who has it keeps it
	cora.ask(200, "POST", "/api/market/mine/"+id+"/show", "")
	ada.ask(200, "POST", "/api/market/admin/items/"+id, `{"hide":true,"why":"A clinic could not read it."}`)
	cora.ask(409, "POST", "/api/market/mine/"+id+"/show", "")
	cora.ask(404, "POST", "/api/market/mine/"+id, again("0", "7", "Once more"))
	has.install(404, id, "0")
}

func TestClaimsAboutVersionsAreTested(t *testing.T) {
	w := begin(t, false)
	id := w.offer("0")
	cora := w.as("cora")
	large := strings.Replace(again("0", "2", "Large text"), `"mode":"dark"`, `"textSize":115`, 1)
	cora.ask(200, "POST", "/api/market/mine/"+id, large)
	ada := w.as("ada")
	if v := w.newest(); v["state"] != "testing" || ada.ask(200, "GET", "/api/market/admin", "")["sums"].(map[string]any)["testing"] != 1.0 {
		t.Error(v)
	}
	ada.ask(409, "POST", "/api/market/admin/versions/"+id+"/2", `{"approve":true,"why":""}`) // not before the test
	w.test()                                                                                 // 0.1.0 can't
	v := w.newest()
	results := v["test"].(map[string]any)["results"].([]any)
	if first := results[0].(map[string]any); v["state"] != "failed" || len(results) != 3 || first["version"] != "0.1.0" || first["wrong"].([]any)[0] != "textSize" {
		t.Error(v)
	}
	ada.ask(409, "POST", "/api/market/admin/versions/"+id+"/2", `{"approve":true,"why":""}`)
	large = strings.Replace(large, `"build":2`, `"build":3`, 1)
	for _, span := range []string{`"from":"0.3.0","to":"0.2.0"`, `"from":"0.2.0","to":"0.4.0"`, `"from":"","to":""`} { // the wrong way round, not out yet, nothing
		cora.ask(422, "POST", "/api/market/mine/"+id, strings.Replace(large, `"from":"0.1.0","to":"0.3.0"`, span, 1))
	}
	cora.ask(200, "POST", "/api/market/mine/"+id, strings.Replace(large, `"from":"0.1.0","to":"0.3.0"`, `"from":"0.3.0","to":"0.3.0"`, 1))
	w.test()
	ada.ask(200, "POST", "/api/market/admin/versions/"+id+"/3", `{"approve":true,"why":""}`)

	// A clinic with 0.2.0 can't have what is made for 0.3.0, until that was tested too.
	clinic := w.clinic("a")
	if o := clinic.sees(id); o["fits"] != false {
		t.Error(o)
	}
	clinic.install(409, id, "0")
	cora.ask(422, "POST", "/api/market/mine/"+id+"/works", `{"from":"0.1.0","to":"0.4.0"}`)
	cora.ask(200, "POST", "/api/market/mine/"+id+"/works", `{"from":"0.1.0","to":"0.3.0"}`)
	w.test()
	if v := w.newest(); v["state"] != "approved" || v["from"] != "0.3.0" || v["test"].(map[string]any)["state"] != "failed" { // what is offered stays
		t.Error(v)
	}
	w.as("sol").ask(404, "POST", "/api/market/mine/"+id+"/works", `{"from":"0.2.0","to":"0.3.0"}`)
	cora.ask(200, "POST", "/api/market/mine/"+id+"/works", `{"from":"0.2.0","to":"0.3.0"}`)
	clinic.install(409, id, "0")
	w.test()
	clinic.install(200, id, "0")
	cora.ask(200, "POST", "/api/market/mine/"+id, again("0", "8", "For the next one"))
	w.test()
	w.shop.Releases = append(w.shop.Releases, Release{"0.2.5", fine}) // came out before somebody accepted it
	slices.SortFunc(w.shop.Releases, func(a, b Release) int { return release.Compare(a.Version, b.Version) })
	if got := ada.ask(409, "POST", "/api/market/admin/versions/"+id+"/8", `{"approve":true,"why":""}`); got["code"] != "tested_again" {
		t.Error(got)
	}
	w.test()
	ada.ask(200, "POST", "/api/market/admin/versions/"+id+"/8", `{"approve":true,"why":""}`)
}

func TestATestThatCanNotRunIsNobodysFault(t *testing.T) {
	w := begin(t, false)
	cora := w.as("cora")
	cora.ask(200, "PUT", "/api/market/me", `{"name":"Cora Contributor","about":"","contact":"cora@example.org","agreed":true}`)
	down := true
	w.shop.Releases = []Release{{"0.1.0", func(context.Context, string, json.RawMessage) ([]string, error) {
		if down {
			return nil, io.ErrUnexpectedEOF
		}
		return []string{}, nil
	}}}
	cora.ask(200, "POST", "/api/market/mine", strings.Replace(priced("0"), `"to":"0.3.0"`, `"to":"0.1.0"`, 1))
	w.test()
	if v := w.newest(); v["state"] != "testing" {
		t.Error(v)
	}
	down = false
	w.test()
	if v := w.newest(); v["state"] != "testing" {
		t.Error("it did not wait before it tried again", v)
	}
	w.now = w.now.Add(2 * time.Minute)
	w.test()
	if v := w.newest(); v["state"] != "waiting" {
		t.Error(v)
	}
	// Taken back while it waits for its test: nothing comes of it.
	id := cora.ask(200, "GET", "/api/market/mine", "")["items"].([]any)[0].(map[string]any)["id"].(string)
	cora.ask(200, "POST", "/api/market/mine/"+id, strings.Replace(again("0", "2", "Again"), `"to":"0.3.0"`, `"to":"0.1.0"`, 1))
	cora.ask(200, "POST", "/api/market/mine/"+id+"/withdraw", "")
	w.test()
	if v := w.newest(); v["state"] != "withdrawn" {
		t.Error(v)
	}
}

func TestEmailsAboutTests(t *testing.T) {
	// A mail server that takes everything, but is down at first.
	listen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listen.Close()
	var down atomic.Bool
	down.Store(true)
	got := make(chan string, 9)
	go func() {
		for {
			conn, err := listen.Accept()
			if err != nil {
				return
			}
			if down.Load() {
				conn.Close()
				continue
			}
			lines, all := bufio.NewReader(conn), ""
			fmt.Fprint(conn, "220 hello\r\n")
			for data := false; ; {
				line, err := lines.ReadString('\n')
				if err != nil {
					break
				}
				all += line
				switch {
				case data && line == ".\r\n":
					data = false
					fmt.Fprint(conn, "250 taken\r\n")
				case data:
				case line == "DATA\r\n":
					data = true
					fmt.Fprint(conn, "354 go on\r\n")
				case strings.HasPrefix(line, "QUIT"):
					fmt.Fprint(conn, "221 bye\r\n")
					got <- all
				default:
					fmt.Fprint(conn, "250 ok\r\n")
				}
			}
			conn.Close()
		}
	}()
	w := begin(t, false)
	if w.shop.Mail, err = NewMail(listen.Addr().String(), "market@example.org", "", ""); err != nil {
		t.Fatal(err)
	}
	log := &bytes.Buffer{}
	send := func() { w.shop.mailAll(t.Context(), slog.New(slog.NewTextHandler(log, nil))) }
	id := w.offer("0")
	send()
	if text := log.String(); !strings.Contains(text, "could not be sent") || strings.Contains(text, "cora@") {
		t.Error(text)
	}
	down.Store(false)
	send() // not at once again
	w.now = w.now.Add(2 * time.Minute)
	send()
	first := <-got
	for _, part := range []string{"RCPT TO:<cora@example.org>", "Subject: Version 1.0 passed the test", "works with OpenFMR 0.1.0 to 0.3.0", "http://127.0.0.1:8095/contribute"} {
		if !strings.Contains(first, part) {
			t.Errorf("%q is not in %s", part, first)
		}
	}
	w.as("cora").ask(200, "POST", "/api/market/mine/"+id, strings.Replace(again("0", "2", "Buy at evil.example"), `"mode":"dark"`, `"textSize":115`, 1))
	w.test()
	send()
	second := <-got
	if !strings.Contains(second, "did not pass") || !strings.Contains(second, "- OpenFMR 0.1.0 can't use: textSize") || strings.Contains(second, "evil") {
		t.Error(second)
	}
	send()
	if len(got) > 0 {
		t.Error("sent twice")
	}
	var kept int
	_ = w.shop.db.QueryRow(`SELECT count(*) FROM mails WHERE address != '' OR text != ''`).Scan(&kept)
	if kept > 0 {
		t.Error("sent emails are kept")
	}
	// Nobody gets a flood of them.
	for i := 3; i < 40; i++ {
		w.as("cora").ask(200, "POST", "/api/market/mine/"+id, again("0", strconv.Itoa(i), "Many"))
		w.test()
	}
	var count int
	if _ = w.shop.db.QueryRow(`SELECT count(*) FROM mails`).Scan(&count); count != mostMails {
		t.Error(count)
	}
	for _, contact := range []string{"no address", "Cora <cora@example.org>", "a@b.example\r\nBcc: c@d.example"} {
		text, _ := json.Marshal(contact)
		w.as("cora").ask(422, "PUT", "/api/market/me", `{"name":"Cora Contributor","about":"","contact":`+string(text)+`,"agreed":true}`)
	}
}

func TestOnlyWhatAClinicCanUseGetsIn(t *testing.T) {
	w := begin(t, false)
	id := w.offer("0")
	cora := w.as("cora")
	for setup, field := range map[string]string{
		`{"mode":"dark","styles":"body{}"}`:               "file",
		`{"light":{"text":"#ffffff"}}`:                    "file", // nobody could read it
		`{"mode":"dark","name":"My clinic"}`:              "fileOwn",
		`"<script>"`:                                      "file",
		`{"mode":"` + strings.Repeat("x", 300<<10) + `"}`: "file",
	} {
		answer := cora.ask(422, "POST", "/api/market/mine", strings.Replace(priced("0"), `{"mode":"dark"}`, setup, 1))
		if got := answer["fields"].([]any)[0].(map[string]any)["name"]; got != field {
			t.Errorf("%.60s: %v, not %s", setup, got, field)
		}
	}
	for _, price := range []string{"-1", "5", "999", "10000001"} {
		cora.ask(422, "POST", "/api/market/mine", priced(price))
	}
	for _, bad := range [][2]string{{`"theme"`, `"appointments"`}, {`"1.0"`, `"one"`}, {`"build":1`, `"build":0`}, {`"build":1`, `"build":2000000001`}} {
		cora.ask(422, "POST", "/api/market/mine", strings.Replace(priced("0"), bad[0], bad[1], 1))
	}
	other := `{"kind":"dashboard","name":"Short start","summary":"A short start page.","about":"","notes":"New kind.","label":"2","build":2,"from":"0.1.0","to":"0.1.0","price":0,"setup":{"roles":{"staff":[{"id":"find"}]}}}`
	cora.ask(422, "POST", "/api/market/mine/"+id, other)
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
	sol.ask(404, "POST", "/api/market/mine/"+id, again("0", "2", "Not mine")) // somebody else's
	sol.ask(404, "POST", "/api/market/mine/"+id+"/withdraw", "")
	if _, has := w.as("").ask(200, "GET", "/api/market/items/"+id, "")["setup"]; has {
		t.Error("the content of something that costs money can be read")
	}
	w.as("").ask(400, "POST", "/api/market/clinic/items", `{"kind":"theme","openfmr":"0.2.0"}`) // no key
	clinic := w.clinic("a")
	clinic.install(402, id, "0")
	clinic.installed(id, "1") // a clinic that lies
	clinic.install(402, id, "1")
}

// orders starts a purchase and returns the address of the order at this server.
func (c *caller) orders(id string) string {
	c.w.t.Helper()
	address := c.ask(200, "POST", "/api/market/clinic/order", `{"item":"`+id+`","openfmr":"0.2.0","price":50001,"back":"https://clinic.example.org/setup/theme"}`)["address"].(string)
	return "/api/market/orders/" + strings.TrimPrefix(address, "http://127.0.0.1:8095/checkout/")
}

// pays starts a payment by card, and returns the reference of the payment service.
func (w *world) pays(order string) string {
	w.t.Helper()
	address := w.as("").ask(200, "POST", order+"/pay", `{"method":"card","email":""}`)["address"].(string)
	return strings.TrimPrefix(address, "https://pay.example.org/")
}

func TestAPurchase(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50001") // can't be split evenly
	clinic, buyer, ada, cora := w.clinic("a"), w.as(""), w.as("ada"), w.as("cora")
	order := `{"item":"` + id + `","openfmr":"0.2.0","price":50001,"back":"https://clinic.example.org/setup/theme"}`
	for from, to := range map[string]string{"50001": "100", "0.2.0": "0.9.0"} { // an older price, a version it doesn't work with
		clinic.ask(409, "POST", "/api/market/clinic/order", strings.Replace(order, from, to, 1))
	}
	for _, back := range []string{"javascript:alert(1)", "http://clinic.example.org", "/setup", "https://a:b@example.org"} {
		clinic.ask(400, "POST", "/api/market/clinic/order", strings.Replace(order, "https://clinic.example.org/setup/theme", back, 1))
	}
	page := clinic.orders(id)
	if o := buyer.ask(200, "GET", page, ""); o["state"] != "open" || o["host"] != "clinic.example.org" || len(o["methods"].([]any)) != 3 {
		t.Error(o)
	}
	buyer.ask(400, "POST", page+"/pay", `{"method":"cash","email":""}`)
	buyer.ask(422, "POST", page+"/pay", `{"method":"card","email":"nobody"}`)
	ref := w.pays(page)
	if w.pays(page) != ref {
		t.Error("pressing twice made two payments")
	}
	sale := strings.TrimPrefix(ref, "ST-")

	// The browser says that it was paid, but the payment service doesn't.
	checkout := strings.Replace(page, "/api/market/orders/", "/checkout/", 1)
	back := buyer.raw("GET", "/pay/return?status=success&amount=500.01&source_reference="+sale+"&sig=sha256=00", "")
	if back.Code != 303 || back.Header().Get("Location") != checkout {
		t.Error(back.Code, back.Header())
	}
	if o := clinic.sees(id); o["bought"] != false || o["waits"] != true {
		t.Fatal("a made-up return counts as paid: ", o)
	}
	clinic.install(402, id, "0")
	w.pay.becomes(ref, "status", "SUCCESS", "currency", "USD") // a card from abroad
	for range 3 {
		back = buyer.raw("GET", "/pay/return?source_reference="+sale, "")
	}
	if back.Header().Get("Location") != "https://clinic.example.org/setup/theme" {
		t.Error("the buyer does not get back to the clinic: ", back.Header())
	}
	if o := clinic.sees(id); o["bought"] != true || o["ready"] != true {
		t.Fatal(o)
	}
	if got := clinic.install(200, id, "0"); got["kind"] != "theme" || got["number"] != 1.0 {
		t.Error(got)
	}
	clinic.installed(id, "1")
	if o := clinic.sees(id); o["ready"] != false || o["had"] != 1.0 || o["now"] != true {
		t.Error(o)
	}
	clinic.ask(409, "POST", "/api/market/clinic/order", order)
	w.clinic("b").install(402, id, "0") // bought for one clinic

	// 25 % of 500.01 is 125.0025, so 125.00 stay and 375.01 go to Cora. Nothing gets lost.
	sums := ada.ask(200, "GET", "/api/market/admin", "")["sums"].(map[string]any)
	if sums["total"] != 50001.0 || sums["share"] != 12500.0 || sums["incentive"] != 37501.0 {
		t.Error(sums)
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
	clinic.install(402, id, "0")
	if a := cora.ask(200, "GET", "/api/market/mine", "")["account"].(map[string]any); a["owed"] != -30000.0 {
		t.Error("the next sales must make up for it: ", a)
	}
}

func TestWhoBoughtAnOlderBuildChooses(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50001")
	had, late := w.clinic("a"), w.clinic("b")
	w.pay.becomes(w.pays(had.orders(id)), "status", "SUCCESS")
	had.sees(id)
	had.installed(id, "1")
	waits := late.orders(id)
	w.as("cora").ask(200, "POST", "/api/market/mine/"+id, again("50001", "2", "Darker evening"))
	w.test()
	w.as("ada").ask(200, "POST", "/api/market/admin/versions/"+id+"/2", `{"approve":true,"why":""}`)

	if o := had.sees(id); o["had"] != 1.0 || o["number"] != 2.0 || o["ready"] != false {
		t.Error("nothing may change by itself: ", o)
	}
	if got := had.install(200, id, "1"); got["number"] != 1.0 { // stays with the old one
		t.Error(got)
	}
	if got := had.install(200, id, "2"); got["number"] != 2.0 { // or gets the new one, without paying again
		t.Error(got)
	}
	// The old one isn't sold any more.
	w.as("").ask(409, "POST", waits+"/pay", `{"method":"card","email":""}`)
	w.pay.becomes(w.pays(late.orders(id)), "status", "SUCCESS")
	late.sees(id)
	late.install(404, id, "1")
	late.install(200, id, "2")
}

func TestEsewa(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50001")
	clinic := w.clinic("a")
	page := clinic.orders(id)
	start := w.as("").ask(200, "POST", page+"/pay", `{"method":"esewa","email":"buyer@example.org"}`)
	form := start["fields"].(map[string]any)
	ref, _ := form["transaction_uuid"].(string)
	if !strings.HasSuffix(start["address"].(string), "/main/v2/form") || !strings.HasPrefix(ref, "OpenFMR-") || form["total_amount"] != "500.01" || form["amount"] != "500.01" {
		t.Fatal(start)
	}
	data := base64.StdEncoding.EncodeToString([]byte(`{"status":"COMPLETE","transaction_uuid":"` + ref + `"}`))
	w.as("").raw("GET", "/pay/return?data="+url.QueryEscape(data), "")
	if o := clinic.sees(id); o["bought"] != false {
		t.Fatal("what the browser brings counts as paid")
	}
	w.pay.Lock()
	w.pay.payments[ref] = map[string]string{"status": "COMPLETE", "amount": "500.01"}
	w.pay.Unlock()
	if back := w.as("").raw("GET", "/pay/return?data="+url.QueryEscape(data), ""); back.Header().Get("Location") != "https://clinic.example.org/setup/theme" {
		t.Error(back.Header())
	}
	if o := clinic.sees(id); o["ready"] != true {
		t.Error(o)
	}
	// Worked out apart from this program, with openssl.
	e, _ := NewEsewa("https://pay.example.org", "EPAYTEST", "secret")
	if one, _ := e.Create(t.Context(), Asked{Sale: "x", Amount: 11000}); one.Fields["signature"] != "WAZZk/DBk6suDUl+QO0ols/jizFlVjon6429+0KIoiE=" {
		t.Error(one)
	}
	for text, want := range map[string]int{`1000`: 100000, `1000.0`: 100000, `"1,000.0"`: 100000, `"500.01"`: 50001, `null`: -1, `"x"`: -1} {
		if got := esewaAmount(json.RawMessage(text)); got != want {
			t.Errorf("%s is %d, not %d", text, got, want)
		}
	}
	if esewaSale("%%") != "" || esewaSale("") != "" {
		t.Error("rubbish names a sale")
	}
}

func TestPaymentsThatGoWrong(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50001")
	clinic, ada := w.clinic("a"), w.as("ada")
	state := func() map[string]any {
		return ada.ask(200, "GET", "/api/market/admin", "")["sales"].([]any)[0].(map[string]any)
	}
	page := clinic.orders(id)
	ref := w.pays(page)
	w.pay.becomes(ref, "status", "SUCCESS", "amount", "1.00")
	w.now = w.now.Add(5 * time.Minute)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	w.shop.sweep(t.Context(), log) // nobody came back
	if s := state(); s["state"] != "review" || s["detail"] != "wrong_amount" {
		t.Fatal(s)
	}
	w.as("").ask(409, "POST", page+"/pay", `{"method":"card","email":""}`) // first somebody looks at it
	ada.ask(200, "POST", "/api/market/admin/sales/"+strings.TrimPrefix(ref, "ST-")+"/refund", `{"why":"Wrong amount."}`)

	// Two payment pages open, and both are paid.
	first := w.pays(page)
	w.now = w.now.Add(time.Hour)
	second := w.pays(page)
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
	other := w.clinic("b")
	page = other.orders(id)
	w.pay.down = true
	w.as("").ask(502, "POST", page+"/pay", `{"method":"card","email":""}`)
	w.pay.down = false
	// It says that a payment failed, and later that it was paid after all.
	ref = w.pays(page)
	w.pay.becomes(ref, "status", "EXPIRED")
	if o := w.as("").ask(200, "GET", page, ""); o["state"] != "open" {
		t.Error(o)
	}
	w.pay.becomes(ref, "status", "SUCCESS")
	w.as("").raw("GET", "/pay/return?source_reference="+strings.TrimPrefix(ref, "ST-"), "")
	if o := other.sees(id); o["bought"] != true {
		t.Error(o)
	}
	// An order from yesterday is over.
	third := w.clinic("c").orders(id)
	w.now = w.now.Add(25 * time.Hour)
	w.as("").ask(409, "POST", third+"/pay", `{"method":"card","email":""}`)
}

func TestWithoutAPaymentServiceNothingIsSold(t *testing.T) {
	w := begin(t, false)
	id := w.offer("50001")
	if got := w.as("").ask(200, "GET", "/api/market/items/"+id, ""); got["selling"] != false {
		t.Error(got)
	}
	w.clinic("a").ask(503, "POST", "/api/market/clinic/order", `{"item":"`+id+`","openfmr":"0.2.0","price":50001,"back":"https://clinic.example.org/"}`)
}

func TestReleasesFromAFolder(t *testing.T) {
	folder := t.TempDir()
	script := "#!/bin/sh\n[ \"$1 $2\" = \"check theme\" ] || exit 1\ncat >/dev/null\necho '{\"wrong\":[\"mode\"]}'\n"
	for name, text := range map[string]string{"0.0.1": script, "0.0.2": "#!/bin/sh\necho no\n", "README": "x"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	list, err := Releases(folder)
	if err != nil || len(list) != 3 || list[0].Version != "0.0.1" || list[2].Version != release.Version {
		t.Fatal(list, err)
	}
	if wrong, err := list[0].Check(t.Context(), "theme", json.RawMessage(`{"mode":"dark"}`)); err != nil || len(wrong) != 1 || wrong[0] != "mode" {
		t.Error(wrong, err)
	}
	if _, err := list[1].Check(t.Context(), "theme", json.RawMessage(`{}`)); err == nil {
		t.Error("an answer that nobody understands counts as fine")
	}
	if wrong, err := list[2].Check(t.Context(), "theme", json.RawMessage(`{"mode":"dark"}`)); err != nil || len(wrong) != 0 {
		t.Error(wrong, err)
	}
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

func TestTheConfirmedAddressCounts(t *testing.T) {
	w := begin(t, false)
	eve := w.as("eve")
	got := eve.ask(200, "PUT", "/api/market/me", `{"name":"Eve Example","about":"","contact":"somebody.else@example.org","agreed":true}`)
	if got["email"] != "eve@example.org" || got["contributor"].(map[string]any)["contact"] != "eve@example.org" {
		t.Error(got)
	}
	if _, err := w.shop.db.Exec(`UPDATE contributors SET contact = 'old@example.org'`); err != nil {
		t.Fatal(err)
	}
	eve.ask(200, "POST", "/api/market/mine", priced("0"))
	if got := eve.ask(200, "GET", "/api/market/me", ""); got["contributor"].(map[string]any)["contact"] != "eve@example.org" {
		t.Error("the changed address does not count", got)
	}
}

func TestABackupCanTakeOver(t *testing.T) {
	w := begin(t, true)
	id := w.offer("50000")
	folder := t.TempDir()
	for range 20 {
		if err := errors.Join(w.shop.backup(t.Context(), folder), w.shop.backup(t.Context(), folder)); err != nil {
			t.Fatal(err)
		}
		w.now = w.now.Add(24 * time.Hour)
	}
	files, _ := filepath.Glob(filepath.Join(folder, "*"))
	if len(files) != keptBackups || filepath.Base(files[0]) != "market-2030-01-08.db" {
		t.Fatal(files)
	}
	c := w.shop.Config
	c.File = files[len(files)-1]
	again, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if one, err := again.one(id); err != nil || one.Name != "Dark evening" || one.Price != 50000 {
		t.Error(one, err)
	}
}

func TestNobodyJoinsWithoutAConfirmedAddress(t *testing.T) {
	w := begin(t, false)
	who := server.Session{UserName: "Mallory", Person: server.Person{Issuer: "https://login.example.org", Subject: "m"}}
	join := func() error {
		r := httptest.NewRequest("PUT", "/api/market/me", strings.NewReader(`{"name":"Mallory","about":"","contact":"somebody.else@example.org","agreed":true}`))
		_, err := w.shop.saveMe(r, who)
		return err
	}
	var p *server.Problem
	if err := join(); !errors.As(err, &p) || len(p.Fields) != 1 || p.Fields[0].Name != "contactUnconfirmed" {
		t.Error(err)
	}
	who.Email = "mallory@example.org"
	if err := join(); err != nil {
		t.Error(err)
	}
}
