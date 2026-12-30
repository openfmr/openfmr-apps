package shop

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/openfmr/openfmr-apps/kit/release"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// A clinic is known by a key that its own app made up, and by nothing else: no name, no person. We keep
// only a sum of the key, so our database opens nothing.
var keyShape = regexp.MustCompile(`^Clinic ([a-z2-7]{26,64})$`)

func (s *Shop) clinic(r *http.Request) (id int64, err error) {
	key := keyShape.FindStringSubmatch(r.Header.Get("Authorization"))
	if key == nil {
		return 0, problem(http.StatusBadRequest, "bad_request")
	}
	sum := sha256.Sum256([]byte(key[1]))
	if _, err := s.db.ExecContext(r.Context(), `INSERT INTO clinics (key, made) VALUES (?, ?) ON CONFLICT DO NOTHING`, hex.EncodeToString(sum[:]), s.now()); err != nil {
		return 0, err
	}
	err = s.db.QueryRowContext(r.Context(), `SELECT id FROM clinics WHERE key = ?`, hex.EncodeToString(sum[:])).Scan(&id)
	return id, err
}

// offer is an item as one clinic sees it.
type offer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	By      string `json:"by"`
	Price   int    `json:"price"`
	Number  int    `json:"number"` // of the newest build
	Label   string `json:"label"`
	Notes   string `json:"notes"`
	From    string `json:"from"`
	To      string `json:"to"`
	Fits    bool   `json:"fits"`   // this clinic's version of OpenFMR
	Bought  bool   `json:"bought"` // or free
	Ready   bool   `json:"ready"`  // paid, and not installed yet
	Waits   bool   `json:"waits"`  // a payment has no result yet
	Review  bool   `json:"review"` // somebody must look at a payment
	Had     int    `json:"had"`    // the build that this clinic installed last, or 0
	HadName string `json:"hadLabel"`
	Now     bool   `json:"now"` // the last of its kind that this clinic installed
	Hidden  bool   `json:"hidden"`
}

// forClinic answers with what a clinic can install, and what became of what it bought.
func (s *Shop) forClinic(r *http.Request, _ server.Session) (any, error) {
	id, err := s.clinic(r)
	if err != nil {
		return nil, err
	}
	var sent struct{ Kind, Openfmr string }
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	s.settleAll(r.Context(), `clinic = ?`, id)
	list, err := all(s.db, func(rows *sql.Rows, o *offer) error {
		return rows.Scan(&o.ID, &o.Name, &o.Summary, &o.By, &o.Price, &o.Number, &o.Label, &o.Notes, &o.From, &o.To, &o.Hidden, &o.Bought, &o.Ready, &o.Waits, &o.Review, &o.Had, &o.HadName, &o.Now)
	}, `SELECT i.id, v.name, v.summary, c.name, v.price, v.number, v.label, v.notes, v.works_from, v.works_to, i.hidden != '',
		EXISTS (SELECT 1 FROM sales WHERE item = i.id AND clinic = ?1 AND state = 'paid'),
		EXISTS (SELECT 1 FROM sales WHERE item = i.id AND clinic = ?1 AND state = 'paid' AND delivered = ''),
		EXISTS (SELECT 1 FROM sales WHERE item = i.id AND clinic = ?1 AND state = 'started' AND started > ?3),
		EXISTS (SELECT 1 FROM sales WHERE item = i.id AND clinic = ?1 AND state = 'review'),
		coalesce(h.number, 0), coalesce((SELECT label FROM versions WHERE item = i.id AND number = h.number), ''),
		coalesce(h.at = (SELECT max(x.at) FROM installs x JOIN items y ON y.id = x.item WHERE x.clinic = ?1 AND y.kind = i.kind), 0)
	  FROM items i JOIN contributors c ON c.id = i.contributor
	  JOIN versions v ON v.item = i.id AND v.number = (SELECT max(number) FROM versions WHERE item = i.id AND state = 'approved')
	  LEFT JOIN installs h ON h.item = i.id AND h.clinic = ?1
	  WHERE i.kind = ?2 AND (i.hidden = '' OR i.hidden = 'contributor' AND (h.number IS NOT NULL OR EXISTS (SELECT 1 FROM sales WHERE item = i.id AND clinic = ?1 AND state = 'paid')))
	  ORDER BY h.at IS NULL, h.at DESC, v.decided DESC, i.id LIMIT 1000`, id, sent.Kind, s.Now().Add(-payTime).UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	for i := range list {
		o := &list[i]
		o.Fits = release.Within(sent.Openfmr, o.From, o.To)
		o.Bought = o.Bought || o.Price == 0
	}
	return map[string]any{"items": list, "currency": s.Currency, "selling": len(s.Pay) > 0}, nil
}

// goesBack says whether a buyer may be sent there after paying.
func goesBack(address string) bool {
	u, err := url.Parse(address)
	return err == nil && len(address) < 500 && u.User == nil && safeAddress(address)
}

// order starts a purchase for a clinic, and answers with the page where somebody pays.
func (s *Shop) order(r *http.Request, _ server.Session) (any, error) {
	clinic, err := s.clinic(r)
	if err != nil {
		return nil, err
	}
	var sent struct {
		Item, Openfmr, Back string
		Price               int // that the person saw
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	if !goesBack(sent.Back) {
		return nil, problem(http.StatusBadRequest, "bad_request")
	}
	if len(s.Pay) == 0 {
		return nil, problem(http.StatusServiceUnavailable, "payments_off")
	}
	w, err := s.one(sent.Item)
	if err != nil {
		return nil, err
	}
	if w.Price != sent.Price || w.Price == 0 {
		return nil, errChanged
	}
	if !release.Within(sent.Openfmr, w.From, w.To) {
		return nil, problem(http.StatusConflict, "not_compatible")
	}
	id := random()
	return map[string]string{"address": s.Public("/checkout/" + id)}, s.change(r, func(tx *sql.Tx) error {
		if err := s.notBought(tx, clinic, w.ID); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO orders (id, clinic, item, version, price, back, made) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, clinic, w.ID, w.Version, w.Price, sent.Back, s.now())
		return err
	})
}

func (s *Shop) notBought(db runner, clinic int64, item string) error {
	var bought bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM sales WHERE item = ? AND clinic = ? AND state IN ('paid', 'review'))`, item, clinic).Scan(&bought); err != nil {
		return err
	}
	if bought {
		return problem(http.StatusConflict, "bought_already")
	}
	return nil
}

type build struct {
	number, price          int
	label, from, to, setup string
}

// install gives a clinic the setup of an item. Without a number it is the newest build. An older one is
// only for a clinic that has it: it can stay with it, but nobody gets it anew.
func (s *Shop) install(r *http.Request, _ server.Session) (any, error) {
	clinic, err := s.clinic(r)
	if err != nil {
		return nil, err
	}
	var sent struct {
		Item, Openfmr string
		Number        int
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	var kind, hidden string
	var had, paid int
	err = s.db.QueryRow(`SELECT kind, hidden, coalesce((SELECT number FROM installs WHERE item = i.id AND clinic = ?2), 0),
		coalesce((SELECT version FROM sales WHERE item = i.id AND clinic = ?2 AND state = 'paid'), 0) FROM items i WHERE id = ?1 AND hidden != 'admin'`, sent.Item, clinic).Scan(&kind, &hidden, &had, &paid)
	if errors.Is(err, sql.ErrNoRows) || err == nil && hidden != "" && had == 0 && paid == 0 {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	builds, err := all(s.db, func(rows *sql.Rows, b *build) error {
		return rows.Scan(&b.number, &b.price, &b.label, &b.from, &b.to, &b.setup)
	}, `SELECT number, price, label, works_from, works_to, setup FROM versions WHERE item = ? AND state = 'approved' ORDER BY number DESC`, sent.Item)
	if err != nil {
		return nil, err
	}
	refused := errNotFound
	for i, b := range builds {
		if sent.Number != 0 && b.number != sent.Number || i > 0 && b.number != had && b.number != paid {
			continue
		}
		if b.price > 0 && paid == 0 {
			refused = problem(http.StatusPaymentRequired, "not_bought")
			continue
		}
		if !release.Within(sent.Openfmr, b.from, b.to) {
			refused = problem(http.StatusConflict, "not_compatible")
			continue
		}
		return map[string]any{"kind": kind, "number": b.number, "label": b.label, "setup": json.RawMessage(b.setup)}, nil
	}
	return nil, refused
}

// installed is told by a clinic once it works with a build. Repeating it changes nothing.
func (s *Shop) installed(r *http.Request, _ server.Session) (any, error) {
	clinic, err := s.clinic(r)
	if err != nil {
		return nil, err
	}
	var sent struct {
		Item   string
		Number int
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	return map[string]any{}, s.change(r, func(tx *sql.Tx) error {
		done, err := changed(tx.Exec(`INSERT INTO installs (clinic, item, number, at) SELECT ?, item, number, ? FROM versions WHERE item = ? AND number = ? AND state = 'approved'
			ON CONFLICT (clinic, item) DO UPDATE SET number = excluded.number, at = excluded.at`, clinic, s.Now().UTC().Format("2006-01-02T15:04:05.000Z"), sent.Item, sent.Number))
		if err == nil && !done {
			err = errNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(`UPDATE sales SET delivered = ? WHERE clinic = ? AND item = ? AND state = 'paid' AND delivered = ''`, s.now(), clinic, sent.Item)
		return err
	})
}

// settleAll asks about payments that have no result yet, for a few seconds at most. What stays open is
// asked about again later.
func (s *Shop) settleAll(ctx context.Context, which string, value any) {
	ids, err := all(s.db, func(rows *sql.Rows, id *string) error { return rows.Scan(id) }, `SELECT id FROM sales WHERE state = 'started' AND `+which+` ORDER BY started DESC LIMIT 3`, value)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, id := range ids {
		_ = s.settle(ctx, id)
	}
}

func (s *Shop) methods() []string {
	list := []string{}
	for _, m := range []string{"esewa", "connectips", "card"} {
		if s.Pay[m] != nil {
			list = append(list, m)
		}
	}
	return list
}

type ordered struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	By       string   `json:"by"`
	Label    string   `json:"label"`
	Price    int      `json:"price"`
	Currency string   `json:"currency"`
	Methods  []string `json:"methods"`
	State    string   `json:"state"` // open, started, review or paid
	Host     string   `json:"host"`  // of the clinic
	Back     string   `json:"back"`
	clinic   int64
	item     string
	version  int
	made     string
}

func (s *Shop) findOrder(id string) (*ordered, error) {
	o := ordered{Currency: s.Currency, Methods: s.methods()}
	err := s.db.QueryRow(`SELECT v.name, i.kind, c.name, v.label, o.price, o.back, o.clinic, o.item, o.version, o.made,
		CASE WHEN EXISTS (SELECT 1 FROM sales WHERE clinic = o.clinic AND item = o.item AND state = 'paid') THEN 'paid'
		  WHEN EXISTS (SELECT 1 FROM sales WHERE clinic = o.clinic AND item = o.item AND state = 'review') THEN 'review'
		  WHEN EXISTS (SELECT 1 FROM sales WHERE buying = o.id AND state = 'started') THEN 'started' ELSE 'open' END
		FROM orders o JOIN items i ON i.id = o.item JOIN contributors c ON c.id = i.contributor JOIN versions v ON v.item = o.item AND v.number = o.version WHERE o.id = ?`, id).
		Scan(&o.Name, &o.Kind, &o.By, &o.Label, &o.Price, &o.Back, &o.clinic, &o.item, &o.version, &o.made, &o.State)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	if u, err := url.Parse(o.Back); err == nil {
		o.Host = u.Host
	}
	return &o, nil
}

func (s *Shop) showOrder(r *http.Request, _ server.Session) (any, error) {
	s.settleAll(r.Context(), `buying = ?`, r.PathValue("id"))
	return s.findOrder(r.PathValue("id"))
}

// pay starts one payment for an order, and answers with where the browser goes.
func (s *Shop) pay(r *http.Request, _ server.Session) (any, error) {
	var sent struct{ Method, Email string }
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	if !slices.Contains(s.methods(), sent.Method) {
		return nil, problem(http.StatusBadRequest, "bad_request")
	}
	if sent.Email = strings.TrimSpace(sent.Email); sent.Email != "" && (len(sent.Email) > 200 || !strings.Contains(sent.Email, "@")) {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", "contact")
	}
	o, err := s.findOrder(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	w, err := s.one(o.item)
	if err != nil {
		return nil, err
	}
	// Only the newest build is sold.
	if w.Version != o.version || w.Price != o.Price || o.made < s.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339) {
		return nil, problem(http.StatusConflict, "order_over")
	}
	id := random()
	err = s.change(r, func(tx *sql.Tx) error {
		if err := s.notBought(tx, o.clinic, o.item); err != nil {
			return err
		}
		// Somebody who went back and presses again gets the same payment, not a second one.
		err := tx.QueryRow(`SELECT id FROM sales WHERE buying = ? AND state = 'started' AND method = ? AND started > ?`, r.PathValue("id"), sent.Method, s.Now().Add(-payTime).UTC().Format(time.RFC3339)).Scan(&id)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		share := o.Price * s.Share / 100
		_, err = tx.Exec(`INSERT INTO sales (id, buying, item, version, clinic, price, share, incentive, method, email, started) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, r.PathValue("id"), o.item, o.version, o.clinic, o.Price, share, o.Price-share, sent.Method, sent.Email, s.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	// The browser may leave now, but the payment must not get lost.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)
	defer cancel()
	start, err := s.Pay[sent.Method].Create(ctx, Asked{Sale: id, Amount: o.Price, Method: sent.Method, Back: s.Public("/pay/return"), Words: "OpenFMR marketplace"})
	if err != nil {
		_, _ = s.db.ExecContext(ctx, `UPDATE sales SET state = 'failed', settled = ? WHERE id = ? AND reference = ''`, s.now(), id)
		return nil, problem(http.StatusBadGateway, "payments_unreachable")
	}
	_, err = s.db.ExecContext(ctx, `UPDATE sales SET reference = ? WHERE id = ?`, start.Reference, id)
	return start, err
}

// comeBack is where the buyer lands after paying. What the address says about the payment could be made
// up, so it only is a reason to ask the payment service. Who paid goes on to their clinic, which
// installs what they bought. Everybody else sees the order again.
func (s *Shop) comeBack(r *http.Request) string {
	q := r.URL.Query()
	id := q.Get("source_reference")
	if id == "" {
		id = esewaSale(q.Get("data"))
	}
	_ = s.settle(r.Context(), id)
	var buying string
	if s.db.QueryRow(`SELECT buying FROM sales WHERE id = ?`, id).Scan(&buying) != nil {
		return "/"
	}
	if o, err := s.findOrder(buying); err == nil && o.State == "paid" {
		return o.Back
	}
	return "/checkout/" + buying
}
