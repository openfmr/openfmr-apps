// Package shop is the marketplace: what contributors sent in, what was approved, what was sold, and
// what each contributor is owed. It has a database file of its own and never sees a patient record.
package shop

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	_ "modernc.org/sqlite" // one file, no server to run, and the program stays a single one

	"github.com/openfmr/openfmr-apps/kit/server"
)

const tables = `
CREATE TABLE IF NOT EXISTS contributors (
  id INTEGER PRIMARY KEY, issuer TEXT NOT NULL, subject TEXT NOT NULL, name TEXT NOT NULL, about TEXT NOT NULL,
  contact TEXT NOT NULL, agreed TEXT NOT NULL, UNIQUE (issuer, subject)) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS contributor_names ON contributors (lower(name));
CREATE TABLE IF NOT EXISTS items (
  id TEXT PRIMARY KEY, contributor INTEGER NOT NULL REFERENCES contributors, kind TEXT NOT NULL,
  hidden TEXT NOT NULL DEFAULT '' CHECK (hidden IN ('', 'contributor', 'admin')), why TEXT NOT NULL DEFAULT '',
  taken INTEGER NOT NULL DEFAULT 0, made TEXT NOT NULL) STRICT;
-- Everything that people see is in a version, so nothing changes in the marketplace without a review.
CREATE TABLE IF NOT EXISTS versions (
  item TEXT NOT NULL REFERENCES items, number INTEGER NOT NULL, name TEXT NOT NULL, summary TEXT NOT NULL,
  about TEXT NOT NULL, notes TEXT NOT NULL, price INTEGER NOT NULL CHECK (price >= 0), setup TEXT NOT NULL,
  state TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'approved', 'refused', 'withdrawn')),
  why TEXT NOT NULL DEFAULT '', sent TEXT NOT NULL, decided TEXT NOT NULL DEFAULT '', PRIMARY KEY (item, number)) STRICT;
CREATE UNIQUE INDEX IF NOT EXISTS one_waits ON versions (item) WHERE state = 'waiting';
-- Amounts are in the smallest part of the currency. share is what the marketplace keeps, and incentive the rest.
CREATE TABLE IF NOT EXISTS sales (
  id TEXT PRIMARY KEY, item TEXT NOT NULL REFERENCES items, version INTEGER NOT NULL,
  issuer TEXT NOT NULL, subject TEXT NOT NULL, price INTEGER NOT NULL CHECK (price > 0),
  share INTEGER NOT NULL, incentive INTEGER NOT NULL,
  state TEXT NOT NULL DEFAULT 'started' CHECK (state IN ('started', 'paid', 'failed', 'review', 'refunded')),
  detail TEXT NOT NULL DEFAULT '', reference TEXT NOT NULL DEFAULT '', address TEXT NOT NULL DEFAULT '',
  code TEXT UNIQUE, used INTEGER NOT NULL DEFAULT 0,
  started TEXT NOT NULL, settled TEXT NOT NULL DEFAULT '', refunded TEXT NOT NULL DEFAULT '', CHECK (share + incentive = price)) STRICT;
-- Nobody owns the same thing twice. A second payment for it waits for a person.
CREATE UNIQUE INDEX IF NOT EXISTS bought_once ON sales (item, issuer, subject) WHERE state = 'paid';
CREATE TABLE IF NOT EXISTS payouts (
  id INTEGER PRIMARY KEY, contributor INTEGER NOT NULL REFERENCES contributors, amount INTEGER NOT NULL CHECK (amount > 0),
  note TEXT NOT NULL, made TEXT NOT NULL) STRICT;
CREATE TABLE IF NOT EXISTS log (id INTEGER PRIMARY KEY, at TEXT NOT NULL, who TEXT NOT NULL, did TEXT NOT NULL, item TEXT NOT NULL, words TEXT NOT NULL) STRICT;
`

// Config says how a shop works.
type Config struct {
	File     string // of the database
	Currency string // such as "EUR". It has two decimals
	Share    int    // what the marketplace keeps of a price, in percent
	Pay      Payments
	Public   func(path string) string // the address of a page of this app
	Now      func() time.Time
}

// Shop is the marketplace.
type Shop struct {
	Config
	db *sql.DB
}

// Open opens the database, and makes it the first time.
func Open(c Config) (*Shop, error) {
	if len(c.Currency) != 3 || c.Currency != strings.ToUpper(c.Currency) || c.Share < 0 || c.Share > 100 {
		return nil, errors.New("the currency needs three capital letters, and the share a number from 0 to 100")
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	db, err := sql.Open("sqlite", "file:"+c.File+"?_pragma=journal_mode(wal)&_pragma=synchronous(full)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer at a time, so no two decisions can cross
	if _, err := db.Exec(tables); err != nil {
		db.Close()
		return nil, fmt.Errorf("the database file can't be used: %w", err)
	}
	return &Shop{c, db}, nil
}

func (s *Shop) Close() error { return s.db.Close() }

func (s *Shop) now() string { return s.Now().UTC().Format(time.RFC3339) }

// change runs f so that all of it is saved, or nothing.
func (s *Shop) change(r *http.Request, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type runner interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

// all reads every row before it returns, because there is only one connection.
func all[T any](db runner, scan func(*sql.Rows, *T) error, query string, values ...any) ([]T, error) {
	rows, err := db.Query(query, values...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []T{}
	for rows.Next() {
		var one T
		if err := scan(rows, &one); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// changed says whether a statement found what it should change.
func changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// note writes down who decided what. It is never changed.
func (s *Shop) note(tx runner, who server.Session, did, item, words string) error {
	name := who.UserName
	if name == "" {
		name = who.Person.Subject
	}
	_, err := tx.Exec(`INSERT INTO log (at, who, did, item, words) VALUES (?, ?, ?, ?, ?)`, s.now(), name, did, item, words)
	return err
}

func problem(status int, code string, fields ...string) error {
	p := &server.Problem{Status: status, Code: code}
	for _, f := range fields {
		p.Fields = append(p.Fields, server.Field{Name: f, Code: "invalid"})
	}
	return p
}

var (
	errNotFound   = problem(http.StatusNotFound, "not_found")
	errNotAllowed = problem(http.StatusForbidden, "not_allowed")
	errChanged    = problem(http.StatusConflict, "changed_by_someone_else")
)

func random() string { return strings.ToLower(rand.Text()) }
