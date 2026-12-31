package shop

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/setups"
	"github.com/openfmr/openfmr-apps/kit/words"
)

// Admin is the role of the people who review and see every sale.
const Admin = "marketplace"

const (
	mostItems  = 100 // of one contributor
	mostPrice  = 100_000_00
	leastPrice = 10_00
	mostBuild  = 2_000_000_000
)

// label is what people call a version, such as "1.2".
var label = regexp.MustCompile(`^\d{1,6}(\.\d{1,6}){0,3}$`)

// Register adds the addresses of the marketplace.
func (s *Shop) Register(app *server.App) {
	app.HandleOpen("GET /api/market/items", s.list)
	app.HandleOpen("GET /api/market/items/{id}", s.show)
	app.HandleOpen("POST /api/market/clinic/items", s.forClinic)
	app.HandleOpen("POST /api/market/clinic/order", s.order)
	app.HandleOpen("POST /api/market/clinic/install", s.install)
	app.HandleOpen("POST /api/market/clinic/installed", s.installed)
	app.HandleOpen("GET /api/market/orders/{id}", s.showOrder)
	app.HandleOpen("POST /api/market/orders/{id}/pay", s.pay)
	app.Handle("GET /api/market/me", s.me)
	app.Handle("PUT /api/market/me", s.saveMe)
	app.Handle("GET /api/market/mine", s.mine)
	app.Handle("POST /api/market/mine", s.send)
	app.Handle("POST /api/market/mine/{id}", s.send)
	app.Handle("POST /api/market/mine/{id}/withdraw", s.withdraw)
	app.Handle("POST /api/market/mine/{id}/show", s.offer)
	app.Handle("POST /api/market/mine/{id}/works", s.works)
	app.HandlePage("GET /pay/return", s.comeBack)
	app.Handle("GET /api/market/admin", admin(s.dashboard))
	app.Handle("GET /api/market/admin/versions/{id}/{number}", admin(s.review))
	app.Handle("POST /api/market/admin/versions/{id}/{number}", admin(s.decide))
	app.Handle("POST /api/market/admin/items/{id}", admin(s.takeDown))
	app.Handle("POST /api/market/admin/sales/{id}/refund", admin(s.refund))
	app.Handle("POST /api/market/admin/payouts", admin(s.payOut))
}

func admin(f func(*http.Request, server.Session) (any, error)) func(*http.Request, server.Session) (any, error) {
	return func(r *http.Request, who server.Session) (any, error) {
		if !slices.Contains(who.Roles, Admin) {
			return nil, errNotAllowed
		}
		return f(r, who)
	}
}

// Item is one thing in the marketplace, as everybody sees it.
type Item struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Price    int    `json:"price"` // 0 is free
	By       string `json:"by"`
	Version  int    `json:"version"` // the build
	Label    string `json:"label"`
	From     string `json:"from"`
	To       string `json:"to"`
	Approved string `json:"approved"`
	Taken    int    `json:"taken"` // how many clinics installed it
}

// What is live is the newest approved version. A newer one that waits changes nothing.
const live = `SELECT i.id, i.kind, v.name, v.summary, v.price, c.name, v.number, v.decided, (SELECT count(*) FROM installs WHERE item = i.id), v.about, v.notes, v.setup, c.about, v.label, v.works_from, v.works_to
  FROM items i JOIN contributors c ON c.id = i.contributor JOIN versions v ON v.item = i.id
  WHERE i.hidden = '' AND v.number = (SELECT max(number) FROM versions WHERE item = i.id AND state = 'approved')`

type whole struct {
	Item
	About   string          `json:"about"`
	Notes   string          `json:"notes"`
	Setup   json.RawMessage `json:"setup,omitempty"`
	ByAbout string          `json:"byAbout"`
}

func scanWhole(rows *sql.Rows, w *whole) error {
	return rows.Scan(&w.ID, &w.Kind, &w.Name, &w.Summary, &w.Price, &w.By, &w.Version, &w.Approved, &w.Taken, &w.About, &w.Notes, (*[]byte)(&w.Setup), &w.ByAbout, &w.Label, &w.From, &w.To)
}

func (s *Shop) list(r *http.Request, _ server.Session) (any, error) {
	found, err := all(s.db, scanWhole, live+` ORDER BY v.decided DESC, i.id LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	items := []Item{}
	for _, w := range found {
		items = append(items, w.Item)
	}
	return map[string]any{"items": items, "currency": s.Currency}, nil
}

func (s *Shop) one(id string) (whole, error) {
	found, err := all(s.db, scanWhole, live+` AND i.id = ?`, id)
	if err == nil && len(found) == 0 {
		err = errNotFound
	}
	if err != nil {
		return whole{}, err
	}
	return found[0], nil
}

func (s *Shop) show(r *http.Request, _ server.Session) (any, error) {
	w, err := s.one(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if w.Price > 0 {
		w.Setup = nil // only who bought it gets it
	}
	answer := struct {
		whole
		Currency string `json:"currency"`
		Selling  bool   `json:"selling"`
	}{whole: w, Currency: s.Currency, Selling: len(s.Pay) > 0}
	return answer, nil
}

type contributor struct {
	id      int64
	Name    string `json:"name"`
	About   string `json:"about"`
	Contact string `json:"contact"`
}

func (s *Shop) contributor(db runner, who server.Session) (*contributor, error) {
	var c contributor
	err := db.QueryRow(`SELECT id, name, about, contact FROM contributors WHERE issuer = ? AND subject = ?`, who.Person.Issuer, who.Person.Subject).Scan(&c.id, &c.Name, &c.About, &c.Contact)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

func (s *Shop) me(r *http.Request, who server.Session) (any, error) {
	c, err := s.contributor(s.db, who)
	return map[string]any{"contributor": c, "admin": slices.Contains(who.Roles, Admin), "share": s.Share, "currency": s.Currency, "releases": s.versionsOffered(), "mails": s.Mail != nil, "email": who.Email}, err
}

func between(text string, least, most int) bool {
	n := utf8.RuneCountInString(text)
	return n >= least && n <= most
}

// saveMe registers a contributor, or changes what others see about them.
func (s *Shop) saveMe(r *http.Request, who server.Session) (any, error) {
	var sent struct {
		contributor
		Agreed bool
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	sent.Name, sent.About, sent.Contact = words.Tidy(sent.Name), words.Lines(sent.About), words.Tidy(sent.Contact)
	if who.Email != "" {
		sent.Contact = who.Email // the one that is known to be theirs
	}
	var wrong []string
	if !between(sent.Name, 2, 80) {
		wrong = append(wrong, "contributorName")
	}
	if !between(sent.About, 0, 1000) {
		wrong = append(wrong, "contributorAbout")
	}
	if !between(sent.Contact, 5, 200) || !isAddress(sent.Contact) {
		wrong = append(wrong, "contact")
	}
	// Results of tests and questions about money go there, so a login server must have checked it.
	if who.Email == "" && who.Person.Issuer != server.PracticeIssuer {
		wrong = append(wrong, "contactUnconfirmed")
	}
	if !sent.Agreed {
		wrong = append(wrong, "agreed")
	}
	if len(wrong) > 0 {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", wrong...)
	}
	err := s.change(r, func(tx *sql.Tx) error {
		var taken bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM contributors WHERE lower(name) = lower(?) AND NOT (issuer = ? AND subject = ?))`, sent.Name, who.Person.Issuer, who.Person.Subject).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return problem(http.StatusUnprocessableEntity, "invalid", "nameTaken")
		}
		if _, err := tx.Exec(`INSERT INTO contributors (issuer, subject, name, about, contact, agreed) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (issuer, subject) DO UPDATE SET name = excluded.name, about = excluded.about, contact = excluded.contact`,
			who.Person.Issuer, who.Person.Subject, sent.Name, sent.About, sent.Contact, s.now()); err != nil {
			return err
		}
		return s.note(tx, who, "contributor", "", sent.Name)
	})
	if err != nil {
		return nil, err
	}
	return s.me(r, who)
}

type version struct {
	Number  int             `json:"number"` // the build
	Label   string          `json:"label"`
	From    string          `json:"from"`
	To      string          `json:"to"`
	Name    string          `json:"name"`
	Summary string          `json:"summary"`
	About   string          `json:"about"`
	Notes   string          `json:"notes"`
	Price   int             `json:"price"`
	State   string          `json:"state"`
	Why     string          `json:"why,omitempty"`
	Sent    string          `json:"sent"`
	Decided string          `json:"decided,omitempty"`
	Setup   json.RawMessage `json:"setup,omitempty"`
	Test    *test           `json:"test,omitempty"` // the newest one
}

type own struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Hidden   string    `json:"hidden,omitempty"`
	Why      string    `json:"why,omitempty"`
	Taken    int       `json:"taken"`
	Sold     int       `json:"sold"`
	Earned   int       `json:"earned"`
	Versions []version `json:"versions"`
}

// mine answers with everything that this contributor sent in, and what it earned.
func (s *Shop) mine(r *http.Request, who server.Session) (any, error) {
	c, err := s.contributor(s.db, who)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return map[string]any{"items": []own{}, "currency": s.Currency}, nil
	}
	items, err := all(s.db, func(rows *sql.Rows, o *own) error {
		return rows.Scan(&o.ID, &o.Kind, &o.Hidden, &o.Why, &o.Taken, &o.Sold, &o.Earned)
	}, `SELECT id, kind, hidden, why, (SELECT count(*) FROM installs WHERE item = items.id), (SELECT count(*) FROM sales WHERE item = items.id AND state = 'paid'),
		(SELECT coalesce(sum(incentive), 0) FROM sales WHERE item = items.id AND state = 'paid') FROM items WHERE contributor = ? ORDER BY made DESC, id`, c.id)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].Versions, err = all(s.db, func(rows *sql.Rows, v *version) error {
			return rows.Scan(&v.Number, &v.Name, &v.Summary, &v.About, &v.Notes, &v.Price, &v.State, &v.Why, &v.Sent, &v.Decided, &v.Label, &v.From, &v.To)
		}, `SELECT number, name, summary, about, notes, price, state, why, sent, decided, label, works_from, works_to FROM versions WHERE item = ? ORDER BY number DESC`, items[i].ID); err != nil {
			return nil, err
		}
		for j := range items[i].Versions {
			v := &items[i].Versions[j]
			if v.Test, err = s.lastTest(items[i].ID, v.Number); err != nil {
				return nil, err
			}
		}
	}
	account, err := s.account(s.db, c.id)
	return map[string]any{"items": items, "currency": s.Currency, "account": account}, err
}

// send sends in something new, or a new version of it. First it is tested, and then it waits for a review.
func (s *Shop) send(r *http.Request, who server.Session) (any, error) {
	var sent struct {
		Kind, Name, Summary, About, Notes string
		Label, From, To                   string
		Price, Build                      int
		Setup                             json.RawMessage
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	sent.Name, sent.Summary, sent.About, sent.Notes = words.Tidy(sent.Name), words.Tidy(sent.Summary), words.Lines(sent.About), words.Lines(sent.Notes)
	var wrong []string
	if !between(sent.Name, 3, 80) {
		wrong = append(wrong, "itemName")
	}
	if !between(sent.Summary, 10, 200) {
		wrong = append(wrong, "summary")
	}
	if !between(sent.About, 0, 5000) {
		wrong = append(wrong, "about")
	}
	if !between(sent.Notes, 3, 1000) { // for every build, also the first
		wrong = append(wrong, "notes")
	}
	if !label.MatchString(sent.Label) {
		wrong = append(wrong, "label")
	}
	if sent.Build < 1 || sent.Build > mostBuild {
		wrong = append(wrong, "build")
	}
	if sent.Price != 0 && (sent.Price < leastPrice || sent.Price > mostPrice) {
		wrong = append(wrong, "price")
	}
	setup, bad := setups.Share(sent.Kind, sent.Setup)
	for _, f := range bad {
		if name := "file"; !slices.Contains(wrong, name) && f.Name != "own" {
			wrong = append(wrong, name)
		} else if f.Name == "own" {
			wrong = append(wrong, "fileOwn")
		}
	}
	if len(s.between(sent.From, sent.To)) == 0 { // whether it works with them, a test finds out
		wrong = append(wrong, "works")
	}
	if len(wrong) > 0 {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", wrong...)
	}
	id := r.PathValue("id")
	defer s.wake()
	return map[string]any{}, s.change(r, func(tx *sql.Tx) error {
		c, err := s.contributor(tx, who)
		if err != nil {
			return err
		}
		if c == nil {
			return errNotAllowed
		}
		if who.Email != "" && who.Email != c.Contact { // they changed it at the login server
			if _, err := tx.Exec(`UPDATE contributors SET contact = ? WHERE id = ?`, who.Email, c.id); err != nil {
				return err
			}
		}
		var testing int
		if err := tx.QueryRow(`SELECT count(*) FROM versions v JOIN items i ON i.id = v.item WHERE i.contributor = ? AND v.state = 'testing' AND v.item != ?`, c.id, id).Scan(&testing); err != nil {
			return err
		}
		if testing >= mostTesting {
			return problem(http.StatusConflict, "too_many_tests")
		}
		if id == "" {
			var count int
			if err := tx.QueryRow(`SELECT count(*) FROM items WHERE contributor = ?`, c.id).Scan(&count); err != nil {
				return err
			}
			if count >= mostItems {
				return problem(http.StatusConflict, "too_many")
			}
			id = random()[:16]
			if _, err := tx.Exec(`INSERT INTO items (id, contributor, kind, made) VALUES (?, ?, ?, ?)`, id, c.id, sent.Kind, s.now()); err != nil {
				return err
			}
		} else {
			var kind string
			err := tx.QueryRow(`SELECT kind FROM items WHERE id = ? AND contributor = ? AND hidden != 'admin'`, id, c.id).Scan(&kind)
			if errors.Is(err, sql.ErrNoRows) {
				return errNotFound
			}
			if err != nil {
				return err
			}
			if kind != sent.Kind {
				return problem(http.StatusUnprocessableEntity, "invalid", "fileKind")
			}
			var newest int
			if err := tx.QueryRow(`SELECT coalesce(max(number), 0) FROM versions WHERE item = ?`, id).Scan(&newest); err != nil {
				return err
			}
			if sent.Build <= newest {
				return problem(http.StatusUnprocessableEntity, "invalid", "build")
			}
			// What still waits is replaced by the new one.
			if _, err := tx.Exec(`UPDATE versions SET state = 'withdrawn', decided = ? WHERE item = ? AND state IN ('testing', 'waiting')`, s.now(), id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO versions (item, number, label, works_from, works_to, name, summary, about, notes, price, setup, sent) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, sent.Build, sent.Label, sent.From, sent.To, sent.Name, sent.Summary, sent.About, sent.Notes, sent.Price, string(setup), s.now()); err != nil {
			return err
		}
		if err := s.queue(tx, id, sent.Build, sent.From, sent.To); err != nil {
			return err
		}
		return s.note(tx, who, "sent", id, sent.Name)
	})
}

// works changes with which versions of OpenFMR the offered build works, such as when a new one came
// out. It counts as soon as the test passed. Nobody reviews it.
func (s *Shop) works(r *http.Request, who server.Session) (any, error) {
	var sent struct{ From, To string }
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	w, err := s.one(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if len(s.between(sent.From, sent.To)) == 0 {
		return nil, problem(http.StatusUnprocessableEntity, "invalid", "works")
	}
	defer s.wake()
	return s.ownChange(r, who, "works", func(tx *sql.Tx, id string) (bool, error) {
		return true, s.queue(tx, id, w.Version, sent.From, sent.To)
	})
}

// withdraw takes back a version that waits, or if none does, takes the item out of the marketplace.
func (s *Shop) withdraw(r *http.Request, who server.Session) (any, error) {
	return s.ownChange(r, who, "withdrawn", func(tx *sql.Tx, id string) (bool, error) {
		done, err := changed(tx.Exec(`UPDATE versions SET state = 'withdrawn', decided = ? WHERE item = ? AND state IN ('testing', 'waiting')`, s.now(), id))
		if done || err != nil {
			return done, err
		}
		return changed(tx.Exec(`UPDATE items SET hidden = 'contributor' WHERE id = ? AND hidden = ''`, id))
	})
}

func (s *Shop) offer(r *http.Request, who server.Session) (any, error) {
	return s.ownChange(r, who, "offered", func(tx *sql.Tx, id string) (bool, error) {
		return changed(tx.Exec(`UPDATE items SET hidden = '' WHERE id = ? AND hidden = 'contributor'`, id))
	})
}

func (s *Shop) ownChange(r *http.Request, who server.Session, did string, f func(*sql.Tx, string) (bool, error)) (any, error) {
	id := r.PathValue("id")
	return map[string]any{}, s.change(r, func(tx *sql.Tx) error {
		c, err := s.contributor(tx, who)
		if err != nil {
			return err
		}
		var mine bool
		if c != nil {
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM items WHERE id = ? AND contributor = ?)`, id, c.id).Scan(&mine); err != nil {
				return err
			}
		}
		if !mine {
			return errNotFound
		}
		done, err := f(tx, id)
		if err == nil && !done {
			err = errChanged
		}
		if err != nil {
			return err
		}
		return s.note(tx, who, did, id, "")
	})
}
