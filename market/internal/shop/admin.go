package shop

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/words"
)

type waiting struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Number int    `json:"number"`
	Name   string `json:"name"`
	Price  int    `json:"price"`
	By     string `json:"by"`
	Sent   string `json:"sent"`
}

type offered struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Price  int    `json:"price"`
	By     string `json:"by"`
	Taken  int    `json:"taken"`
	Sold   int    `json:"sold"`
	Hidden string `json:"hidden,omitempty"`
	Why    string `json:"why,omitempty"`
}

type person struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Items   int    `json:"items"`
	account
}

type entry struct {
	At    string `json:"at"`
	Who   string `json:"who"`
	Did   string `json:"did"`
	Item  string `json:"item,omitempty"`
	Words string `json:"words,omitempty"`
}

// dashboard is everything that the people behind the marketplace see on one page.
func (s *Shop) dashboard(*http.Request, server.Session) (any, error) {
	list, err := all(s.db, func(rows *sql.Rows, w *waiting) error {
		return rows.Scan(&w.ID, &w.Kind, &w.Number, &w.Name, &w.Price, &w.By, &w.Sent)
	}, `SELECT i.id, i.kind, v.number, v.name, v.price, c.name, v.sent FROM versions v JOIN items i ON i.id = v.item JOIN contributors c ON c.id = i.contributor WHERE v.state = 'waiting' ORDER BY v.sent, i.id`)
	if err != nil {
		return nil, err
	}
	items, err := all(s.db, func(rows *sql.Rows, o *offered) error {
		return rows.Scan(&o.ID, &o.Kind, &o.Name, &o.Price, &o.By, &o.Taken, &o.Sold, &o.Hidden, &o.Why)
	}, `SELECT i.id, i.kind, v.name, v.price, c.name, (SELECT count(*) FROM installs WHERE item = i.id), (SELECT count(*) FROM sales WHERE item = i.id AND state = 'paid'), i.hidden, i.why
		FROM items i JOIN contributors c ON c.id = i.contributor JOIN versions v ON v.item = i.id AND v.number = (SELECT max(number) FROM versions WHERE item = i.id AND state = 'approved') ORDER BY v.decided DESC, i.id LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	people, err := all(s.db, func(rows *sql.Rows, p *person) error {
		return rows.Scan(&p.ID, &p.Name, &p.Contact, &p.Items)
	}, `SELECT id, name, contact, (SELECT count(*) FROM items WHERE contributor = contributors.id) FROM contributors ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	for i := range people {
		if people[i].account, err = s.account(s.db, people[i].ID); err != nil {
			return nil, err
		}
	}
	sales, err := all(s.db, scanSale, saleColumns+`WHERE s.state IN ('paid', 'review', 'refunded') ORDER BY s.state = 'review' DESC, s.settled DESC, s.id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	entries, err := all(s.db, func(rows *sql.Rows, e *entry) error {
		return rows.Scan(&e.At, &e.Who, &e.Did, &e.Item, &e.Words)
	}, `SELECT at, who, did, item, words FROM log ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	var sums struct {
		Count     int `json:"count"`
		Total     int `json:"total"`
		Share     int `json:"share"`
		Incentive int `json:"incentive"`
		Paid      int `json:"paid"`
		Review    int `json:"review"`
		Testing   int `json:"testing"`
	}
	if err := s.db.QueryRow(`SELECT count(*), coalesce(sum(price), 0), coalesce(sum(share), 0), coalesce(sum(incentive), 0), (SELECT coalesce(sum(amount), 0) FROM payouts), (SELECT count(*) FROM sales WHERE state = 'review'), (SELECT count(*) FROM tests t JOIN versions v ON v.item = t.item AND v.number = t.number WHERE t.state = 'queued' AND v.state IN ('testing', 'approved')) FROM sales WHERE state = 'paid'`).
		Scan(&sums.Count, &sums.Total, &sums.Share, &sums.Incentive, &sums.Paid, &sums.Review, &sums.Testing); err != nil {
		return nil, err
	}
	return map[string]any{"waiting": list, "items": items, "contributors": people, "sales": sales, "log": entries, "sums": sums, "currency": s.Currency, "sharePercent": s.Share, "selling": len(s.Pay) > 0}, nil
}

func (s *Shop) review(r *http.Request, _ server.Session) (any, error) {
	number, _ := strconv.Atoi(r.PathValue("number"))
	var answer struct {
		version
		Kind    string   `json:"kind"`
		By      string   `json:"by"`
		Contact string   `json:"contact"`
		Now     *version `json:"now,omitempty"` // what is offered until this one is approved
	}
	read := func(where string, v *version, more ...any) error {
		into := append([]any{&v.Number, &v.Name, &v.Summary, &v.About, &v.Notes, &v.Price, &v.State, &v.Why, &v.Sent, &v.Decided, (*[]byte)(&v.Setup), &v.Label, &v.From, &v.To}, more...)
		return s.db.QueryRow(`SELECT v.number, v.name, v.summary, v.about, v.notes, v.price, v.state, v.why, v.sent, v.decided, v.setup, v.label, v.works_from, v.works_to, i.kind, c.name, c.contact
			FROM versions v JOIN items i ON i.id = v.item JOIN contributors c ON c.id = i.contributor WHERE v.item = ? AND `+where, r.PathValue("id"), number).Scan(into...)
	}
	err := read(`v.number = ?`, &answer.version, &answer.Kind, &answer.By, &answer.Contact)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	var now version
	var skip string
	err = read(`v.state = 'approved' AND v.number < ? ORDER BY v.number DESC LIMIT 1`, &now, &skip, &skip, &skip)
	if err == nil {
		answer.Now = &now
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	answer.Test, err = s.lastTest(r.PathValue("id"), number)
	return map[string]any{"version": answer, "currency": s.Currency}, err
}

func (s *Shop) decide(r *http.Request, who server.Session) (any, error) {
	var sent struct {
		Approve bool
		Why     string
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	why, id := words.Lines(sent.Why), r.PathValue("id")
	number, _ := strconv.Atoi(r.PathValue("number"))
	if !between(why, 0, 1000) || !sent.Approve && !between(why, 3, 1000) {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", "why")
	}
	state := "refused"
	if sent.Approve {
		state = "approved"
		var from, to, now string
		err := s.db.QueryRow(`SELECT works_from, works_to, state FROM versions WHERE item = ? AND number = ?`, id, number).Scan(&from, &to, &now)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errNotFound
		}
		if err != nil {
			return nil, err
		}
		last, err := s.lastTest(id, number)
		if err != nil {
			return nil, err
		}
		if now == "waiting" && !s.covers(last, from, to) { // a version of OpenFMR came or went since the test
			err := s.change(r, func(tx *sql.Tx) error {
				done, err := changed(tx.Exec(`UPDATE versions SET state = 'testing' WHERE item = ? AND number = ? AND state = 'waiting'`, id, number))
				if err != nil || !done {
					return errors.Join(err, errChanged)
				}
				return s.queue(tx, id, number, from, to)
			})
			if err != nil {
				return nil, err
			}
			s.wake()
			return nil, problem(http.StatusConflict, "tested_again")
		}
	}
	return map[string]any{}, s.change(r, func(tx *sql.Tx) error {
		done, err := changed(tx.Exec(`UPDATE versions SET state = ?, why = ?, decided = ? WHERE item = ? AND number = ? AND state = 'waiting'`, state, why, s.now(), id, number))
		if err == nil && !done {
			err = errChanged // decided by a colleague, or withdrawn
		}
		if err != nil {
			return err
		}
		return s.note(tx, who, state, id, why)
	})
}

// takeDown takes an item away from everybody, also from who bought it, or gives it back.
func (s *Shop) takeDown(r *http.Request, who server.Session) (any, error) {
	var sent struct {
		Hide bool
		Why  string
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	why := words.Tidy(sent.Why)
	if sent.Hide && !between(why, 3, 300) {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", "why")
	}
	err := s.change(r, func(tx *sql.Tx) error {
		query, did := `UPDATE items SET hidden = 'admin', why = ? WHERE id = ? AND hidden != 'admin'`, "takenDown"
		if !sent.Hide {
			query, did, why = `UPDATE items SET hidden = '', why = ? WHERE id = ? AND hidden = 'admin'`, "givenBack", ""
		}
		done, err := changed(tx.Exec(query, why, r.PathValue("id")))
		if err == nil && !done {
			err = errChanged
		}
		if err != nil {
			return err
		}
		return s.note(tx, who, did, r.PathValue("id"), why)
	})
	if err != nil {
		return nil, err
	}
	return s.dashboard(r, who)
}
