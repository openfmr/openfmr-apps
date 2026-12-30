package shop

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/words"
)

const (
	payTime   = 25 * time.Minute // the page of the payment service works for 30
	giveUp    = 48 * time.Hour   // the payment service knows after a day
	sweepTime = time.Minute
)

type sale struct {
	ID       string `json:"id"`
	Item     string `json:"item"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Price    int    `json:"price"`
	State    string `json:"state"`
	Detail   string `json:"detail,omitempty"`
	Code     string `json:"code,omitempty"`
	Used     int    `json:"used"`
	Started  string `json:"started"`
	Settled  string `json:"settled,omitempty"`
	Refunded string `json:"refunded,omitempty"`
	// Only for the marketplace.
	By        string `json:"by,omitempty"`
	Share     int    `json:"share,omitempty"`
	Incentive int    `json:"incentive,omitempty"`
	Reference string `json:"reference,omitempty"`
}

const saleColumns = `SELECT s.id, s.item, v.name, i.kind, s.price, s.state, s.detail, coalesce(s.code, ''), s.used, s.started, s.settled, s.refunded, c.name, s.share, s.incentive, s.reference
  FROM sales s JOIN items i ON i.id = s.item JOIN versions v ON v.item = s.item AND v.number = s.version JOIN contributors c ON c.id = i.contributor `

func scanSale(rows *sql.Rows, s *sale) error {
	return rows.Scan(&s.ID, &s.Item, &s.Name, &s.Kind, &s.Price, &s.State, &s.Detail, &s.Code, &s.Used, &s.Started, &s.Settled, &s.Refunded, &s.By, &s.Share, &s.Incentive, &s.Reference)
}

// newCode is what a buyer types in at the clinic, such as "k4zt-9qpa-…".
func newCode() string {
	text := random()[:20]
	return strings.Join([]string{text[:5], text[5:10], text[10:15], text[15:]}, "-")
}

func tidyCode(text string) string { return strings.ToLower(strings.TrimSpace(text)) }

// buy starts a payment and answers with the page of the payment service.
func (s *Shop) buy(r *http.Request, who server.Session) (any, error) {
	var sent struct {
		Method string
		Price  int // that the buyer saw
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"card", "connectips"}, sent.Method) {
		return nil, problem(http.StatusBadRequest, "bad_request")
	}
	if s.Pay == nil {
		return nil, problem(http.StatusServiceUnavailable, "payments_off")
	}
	w, err := s.one(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if w.Price != sent.Price || w.Price == 0 {
		return nil, errChanged
	}
	id, address := random(), ""
	err = s.change(r, func(tx *sql.Tx) error {
		var bought, own bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sales WHERE item = ?1 AND issuer = ?2 AND subject = ?3 AND state IN ('paid', 'review')),
			EXISTS (SELECT 1 FROM items i JOIN contributors c ON c.id = i.contributor WHERE i.id = ?1 AND c.issuer = ?2 AND c.subject = ?3)`,
			w.ID, who.Person.Issuer, who.Person.Subject).Scan(&bought, &own); err != nil {
			return err
		}
		if bought {
			return problem(http.StatusConflict, "bought_already")
		}
		if own {
			return problem(http.StatusConflict, "own_item")
		}
		// Somebody who went back and presses again gets the same payment, not a second one.
		err := tx.QueryRow(`SELECT address FROM sales WHERE item = ? AND issuer = ? AND subject = ? AND state = 'started' AND detail = ? AND price = ? AND address != '' AND started > ?`,
			w.ID, who.Person.Issuer, who.Person.Subject, sent.Method, w.Price, s.Now().Add(-payTime).UTC().Format(time.RFC3339)).Scan(&address)
		if err == nil || !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		share := w.Price * s.Share / 100
		_, err = tx.Exec(`INSERT INTO sales (id, item, version, issuer, subject, price, share, incentive, detail, started) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, w.ID, w.Version, who.Person.Issuer, who.Person.Subject, w.Price, share, w.Price-share, sent.Method, s.now())
		return err
	})
	if err != nil || address != "" {
		return map[string]string{"address": address}, err
	}
	// The browser may leave now, but the payment must not get lost.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)
	defer cancel()
	reference, address, err := s.Pay.Create(ctx, id, w.Price, sent.Method, s.Public("/pay/return"), "OpenFMR marketplace")
	if err != nil {
		_, _ = s.db.ExecContext(ctx, `UPDATE sales SET state = 'failed', settled = ? WHERE id = ?`, s.now(), id)
		return nil, problem(http.StatusBadGateway, "payments_unreachable")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE sales SET reference = ?, address = ? WHERE id = ?`, reference, address, id); err != nil {
		return nil, err
	}
	return map[string]string{"address": address}, nil
}

// comeBack is where the buyer lands after paying. What the address says about the payment could be made
// up, so it only is a reason to ask the payment service.
func (s *Shop) comeBack(r *http.Request) string {
	_ = s.settle(r.Context(), r.URL.Query().Get("source_reference"))
	return "/purchases"
}

// settle asks what became of a payment, and writes it down. It can be repeated.
func (s *Shop) settle(ctx context.Context, id string) error {
	if s.Pay == nil {
		return nil
	}
	var reference, state string
	err := s.db.QueryRowContext(ctx, `SELECT reference, state FROM sales WHERE id = ?`, id).Scan(&reference, &state)
	if errors.Is(err, sql.ErrNoRows) || reference == "" || state != "started" && state != "failed" {
		return nil
	}
	if err != nil {
		return err
	}
	now, err := s.Pay.Status(ctx, reference)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const open = ` WHERE id = ? AND state IN ('started', 'failed')`
	switch now.State {
	case "failed":
		_, err = tx.Exec(`UPDATE sales SET state = 'failed', settled = ?`+open, s.now(), id)
	case "paid":
		var price int
		var twice bool
		if err := tx.QueryRow(`SELECT price, EXISTS (SELECT 1 FROM sales o WHERE o.item = s.item AND o.issuer = s.issuer AND o.subject = s.subject AND o.state = 'paid') FROM sales s WHERE id = ?`, id).Scan(&price, &twice); err != nil {
			return err
		}
		switch {
		case now.Sale != id || now.Amount != price:
			_, err = tx.Exec(`UPDATE sales SET state = 'review', detail = 'wrong_amount', settled = ?`+open, s.now(), id)
		case twice:
			_, err = tx.Exec(`UPDATE sales SET state = 'review', detail = 'paid_twice', settled = ?`+open, s.now(), id)
		default:
			_, err = tx.Exec(`UPDATE sales SET state = 'paid', code = ?, settled = ?`+open, newCode(), s.now(), id)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Sweep settles the payments of people who never came back, until ctx ends.
func (s *Shop) Sweep(ctx context.Context, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(sweepTime):
			s.sweep(ctx, log)
		}
	}
}

func (s *Shop) sweep(ctx context.Context, log *slog.Logger) {
	ago := func(d time.Duration) string { return s.Now().Add(-d).UTC().Format(time.RFC3339) }
	ids, err := all(s.db, func(rows *sql.Rows, id *string) error { return rows.Scan(id) },
		`SELECT id FROM sales WHERE state = 'started' AND started < ? ORDER BY started LIMIT 100`, ago(2*time.Minute))
	if err != nil {
		log.Error("open payments could not be read")
		return
	}
	for _, id := range ids {
		if s.settle(ctx, id) != nil {
			log.Error("a payment could not be checked") // the next round tries again
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE sales SET state = 'failed', settled = ? WHERE state = 'started' AND started < ?`, s.now(), ago(giveUp)); err != nil {
		log.Error("old payments could not be closed")
	}
}

func (s *Shop) purchases(r *http.Request, who server.Session) (any, error) {
	list, err := all(s.db, scanSale, saleColumns+`WHERE s.issuer = ? AND s.subject = ? AND s.state != 'failed' ORDER BY s.started DESC, s.id`, who.Person.Issuer, who.Person.Subject)
	for i := range list {
		list[i].By, list[i].Share, list[i].Incentive, list[i].Reference = "", 0, 0, ""
	}
	return map[string]any{"purchases": list, "currency": s.Currency}, err
}

func (s *Shop) checkPurchase(r *http.Request, who server.Session) (any, error) {
	var mine bool
	if err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM sales WHERE id = ? AND issuer = ? AND subject = ?)`, r.PathValue("id"), who.Person.Issuer, who.Person.Subject).Scan(&mine); err != nil {
		return nil, err
	}
	if !mine {
		return nil, errNotFound
	}
	if err := s.settle(r.Context(), r.PathValue("id")); err != nil {
		return nil, problem(http.StatusBadGateway, "payments_unreachable")
	}
	return s.purchases(r, who)
}

// account is what a contributor earned, got and is owed. After a refund it can be less than nothing;
// the next sales make up for it.
type account struct {
	Earned int `json:"earned"`
	Paid   int `json:"paid"`
	Owed   int `json:"owed"`
}

func (s *Shop) account(db runner, contributor int64) (a account, err error) {
	err = db.QueryRow(`SELECT (SELECT coalesce(sum(s.incentive), 0) FROM sales s JOIN items i ON i.id = s.item WHERE i.contributor = ?1 AND s.state = 'paid'),
		(SELECT coalesce(sum(amount), 0) FROM payouts WHERE contributor = ?1)`, contributor).Scan(&a.Earned, &a.Paid)
	a.Owed = a.Earned - a.Paid
	return a, err
}

// refund writes down that the money of a sale went back. This program can't send it.
func (s *Shop) refund(r *http.Request, who server.Session) (any, error) {
	var sent struct{ Why string }
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	why := words.Tidy(sent.Why)
	if !between(why, 3, 300) {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", "why")
	}
	id := r.PathValue("id")
	err := s.change(r, func(tx *sql.Tx) error {
		done, err := changed(tx.Exec(`UPDATE sales SET state = 'refunded', code = NULL, refunded = ? WHERE id = ? AND state IN ('paid', 'review')`, s.now(), id))
		if err == nil && !done {
			err = errChanged
		}
		if err != nil {
			return err
		}
		var item string
		if err := tx.QueryRow(`SELECT item FROM sales WHERE id = ?`, id).Scan(&item); err != nil {
			return err
		}
		return s.note(tx, who, "refunded", item, why)
	})
	if err != nil {
		return nil, err
	}
	return s.dashboard(r, who)
}

// payOut writes down that a contributor got money. This program can't send it.
func (s *Shop) payOut(r *http.Request, who server.Session) (any, error) {
	var sent struct {
		Contributor  int64
		Amount, Owed int // Owed is what the person saw, so that pressing twice doesn't count twice
		Note         string
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	note := words.Tidy(sent.Note)
	if !between(note, 3, 300) {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", "payoutNote")
	}
	err := s.change(r, func(tx *sql.Tx) error {
		now, err := s.account(tx, sent.Contributor)
		if err != nil {
			return err
		}
		if now.Owed != sent.Owed {
			return errChanged
		}
		if sent.Amount <= 0 || sent.Amount > now.Owed {
			return problem(http.StatusUnprocessableEntity, "invalid", "payoutAmount")
		}
		if _, err := tx.Exec(`INSERT INTO payouts (contributor, amount, note, made) VALUES (?, ?, ?, ?)`, sent.Contributor, sent.Amount, note, s.now()); err != nil {
			return err
		}
		return s.note(tx, who, "paidOut", "", decimal(sent.Amount)+" "+s.Currency+": "+note)
	})
	if err != nil {
		return nil, err
	}
	return s.dashboard(r, who)
}
