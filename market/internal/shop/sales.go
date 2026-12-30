package shop

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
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
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	By        string `json:"by"`
	Price     int    `json:"price"`
	Share     int    `json:"share"`
	Incentive int    `json:"incentive"`
	Method    string `json:"method"`
	Email     string `json:"email"`
	State     string `json:"state"`
	Detail    string `json:"detail,omitempty"`
	Reference string `json:"reference"`
	Started   string `json:"started"`
	Settled   string `json:"settled,omitempty"`
	Delivered bool   `json:"delivered"` // the clinic installed it
}

const saleColumns = `SELECT s.id, v.name, v.label, c.name, s.price, s.share, s.incentive, s.method, s.email, s.state, s.detail, s.reference, s.started, s.settled, s.delivered != ''
  FROM sales s JOIN items i ON i.id = s.item JOIN versions v ON v.item = s.item AND v.number = s.version JOIN contributors c ON c.id = i.contributor `

func scanSale(rows *sql.Rows, s *sale) error {
	return rows.Scan(&s.ID, &s.Name, &s.Label, &s.By, &s.Price, &s.Share, &s.Incentive, &s.Method, &s.Email, &s.State, &s.Detail, &s.Reference, &s.Started, &s.Settled, &s.Delivered)
}

// settle asks what became of a payment, and writes it down. It can be repeated.
func (s *Shop) settle(ctx context.Context, id string) error {
	var reference, state, method string
	var price int
	err := s.db.QueryRowContext(ctx, `SELECT reference, state, method, price FROM sales WHERE id = ?`, id).Scan(&reference, &state, &method, &price)
	if errors.Is(err, sql.ErrNoRows) || reference == "" || state != "started" && state != "failed" {
		return nil
	}
	if err != nil {
		return err
	}
	service := s.Pay[method]
	if service == nil {
		return nil // it was switched off meanwhile
	}
	now, err := service.Status(ctx, reference, price)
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
		var twice bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM sales o WHERE o.item = s.item AND o.clinic = s.clinic AND o.state = 'paid') FROM sales s WHERE id = ?`, id).Scan(&twice); err != nil {
			return err
		}
		switch {
		case now.Sale != id || now.Amount != price:
			_, err = tx.Exec(`UPDATE sales SET state = 'review', detail = 'wrong_amount', settled = ?`+open, s.now(), id)
		case twice:
			_, err = tx.Exec(`UPDATE sales SET state = 'review', detail = 'paid_twice', settled = ?`+open, s.now(), id)
		default:
			_, err = tx.Exec(`UPDATE sales SET state = 'paid', settled = ?`+open, s.now(), id)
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
		done, err := changed(tx.Exec(`UPDATE sales SET state = 'refunded', refunded = ? WHERE id = ? AND state IN ('paid', 'review')`, s.now(), id))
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
