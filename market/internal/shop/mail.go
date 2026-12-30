package shop

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// Mail sends emails through a mail server, encrypted unless it is on this computer.
type Mail struct{ server, host, from, user, password string }

const mostMails = 20 // to one contributor in a day, whatever happens

// NewMail needs the mail server with its port, and the address that the emails come from.
func NewMail(server, from, user, password string) (*Mail, error) {
	host, _, err := net.SplitHostPort(server)
	if err != nil || host == "" || !isAddress(from) {
		return nil, errors.New("emails need a mail server such as mail.example.org:587, and an address to come from")
	}
	return &Mail{server, host, from, user, password}, nil
}

// isAddress accepts only a plain address, without a name around it.
func isAddress(text string) bool {
	a, err := mail.ParseAddress(text)
	return err == nil && a.Address == text && !strings.ContainsAny(text, "\r\n")
}

func (m *Mail) send(ctx context.Context, id, to, subject, text string, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", m.server)
	if err != nil {
		return err
	}
	defer conn.Close()
	until, _ := ctx.Deadline()
	_ = conn.SetDeadline(until)
	secure := &tls.Config{ServerName: m.host}
	direct := strings.HasSuffix(m.server, ":465")
	if direct {
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return err
	}
	defer c.Close()
	if !direct && !loopback(m.host) {
		if err := c.StartTLS(secure); err != nil {
			return err
		}
	}
	if m.user != "" {
		if err := c.Auth(smtp.PlainAuth("", m.user, m.password, m.host)); err != nil {
			return err
		}
	}
	if err := errors.Join(c.Mail(m.from), c.Rcpt(to)); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	var all bytes.Buffer
	fmt.Fprintf(&all, "From: OpenFMR Marketplace <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\nAuto-Submitted: auto-generated\r\n\r\n%s",
		m.from, to, mime.QEncoding.Encode("utf-8", subject), now.Format(time.RFC1123Z), id, m.from[strings.LastIndex(m.from, "@")+1:], strings.ReplaceAll(text, "\n", "\r\n"))
	if _, err := w.Write(all.Bytes()); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	_ = c.Quit() // it is sent already
	return nil
}

// tell writes the email about a test. It holds nothing that the contributor typed but the version, which
// is only numbers: an address can be somebody else's, and must not get what a stranger wants to say.
func (s *Shop) tell(tx runner, j job, ok bool, results []Tested) error {
	if s.Mail == nil || !isAddress(j.contact) {
		return nil
	}
	var today int
	if err := tx.QueryRow(`SELECT count(*) FROM mails WHERE contributor = ? AND made > ?`, j.contributor, s.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339)).Scan(&today); err != nil {
		return err
	}
	if today >= mostMails {
		return nil // the page says it too
	}
	subject := fmt.Sprintf("Version %s passed the test", j.label)
	text := fmt.Sprintf("Version %s (build %d) works with OpenFMR %s to %s.\n", j.label, j.number, j.from, j.to)
	switch {
	case !ok:
		subject = fmt.Sprintf("Version %s did not pass the test", j.label)
		text = fmt.Sprintf("Version %s (build %d) does not work with every version of OpenFMR from %s to %s:\n\n", j.label, j.number, j.from, j.to)
		for _, r := range results {
			if len(r.Wrong) > 0 {
				text += fmt.Sprintf("- OpenFMR %s can't use: %s\n", r.Version, strings.Join(r.Wrong, ", "))
			}
		}
		if text += "\nCorrect it, or choose only versions that it works with, and send it in again. "; j.state != "testing" {
			text += "What you offer now stays as it is.\n"
		} else {
			text += "Nobody reviews it before that.\n"
		}
	case j.state == "testing":
		text += "Now somebody reviews it.\n"
	default:
		text += "Clinics with these versions can have it from now on.\n"
	}
	text += "\nSee it here: " + s.Public("/contribute") + "\n\nYou get this because this address was given at the OpenFMR Marketplace.\n"
	_, err := tx.Exec(`INSERT INTO mails (id, contributor, address, subject, text, made) VALUES (?, ?, ?, ?, ?, ?)`, random(), j.contributor, j.contact, subject, text, s.now())
	return err
}

type letter struct {
	id, address, subject, text string
	tries                      int
}

// mailAll sends the emails that wait. One that can't be sent is tried again for about a day.
func (s *Shop) mailAll(ctx context.Context, log *slog.Logger) {
	if s.Mail == nil {
		return
	}
	list, err := all(s.db, func(rows *sql.Rows, l *letter) error {
		return rows.Scan(&l.id, &l.address, &l.subject, &l.text, &l.tries)
	}, `SELECT id, address, subject, text, tries FROM mails WHERE sent = '' AND after <= ? ORDER BY made LIMIT 20`, s.now())
	if err != nil {
		if ctx.Err() == nil {
			log.Error("the emails that wait could not be read")
		}
		return
	}
	for _, l := range list {
		query, value := `UPDATE mails SET sent = ?, address = '', text = '' WHERE id = ?`, s.now()
		if err := s.Mail.send(ctx, l.id, l.address, l.subject, l.text, s.Now()); err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Error("an email could not be sent", "tries", l.tries+1) // without the address
			query, value = `UPDATE mails SET tries = tries + 1, after = ? WHERE id = ?`, s.Now().Add(time.Duration((l.tries+1)*(l.tries+1))*time.Minute).UTC().Format(time.RFC3339)
			if l.tries+1 >= 16 {
				query, value = `UPDATE mails SET sent = 'never ' || ?, address = '', text = '' WHERE id = ?`, s.now()
			}
		}
		if _, err := s.db.Exec(query, value, l.id); err != nil {
			log.Error("an email could not be written down as sent")
			return
		}
	}
}
