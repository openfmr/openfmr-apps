package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Payments is the replaceable part that takes money. The buyer pays on its page, never on ours.
type Payments interface {
	// Create starts a payment for one of our sales. Repeating it for the same sale makes no second one.
	Create(ctx context.Context, p Asked) (Start, error)
	// Status asks what became of a payment. Only this answer counts, never what a browser says.
	Status(ctx context.Context, reference string, amount int) (Payment, error)
}

// Asked is what we want to be paid.
type Asked struct {
	Sale         string
	Amount       int
	Method, Back string
	Words        string
}

// Start is where the buyer pays: an address to open, or if there are fields, to send them to as a form.
type Start struct {
	Reference string            `json:"-"`
	Address   string            `json:"address"`
	Fields    map[string]string `json:"fields,omitempty"`
}

// Payment is what the payment service says about one.
type Payment struct {
	State  string // "paid", "failed" or "" as long as nobody knows
	Sale   string // ours
	Amount int    // what we asked for, or -1 if it can't be read
}

var errPayments = errors.New("the payment service did not answer as expected")

// Paygate is the payment service of SajiloCharge, which takes cards and ConnectIPS.
type Paygate struct {
	address string
	key     string
	http    *http.Client
}

// NewPaygate needs the address before /v1/payments/, and the key that the service gave to this marketplace.
func NewPaygate(address, key string) (*Paygate, error) {
	if !safeAddress(address) {
		return nil, errors.New("the address of the payment service must use https, except on this computer")
	}
	if key == "" {
		return nil, errors.New("the payment service needs a key")
	}
	return &Paygate{strings.TrimRight(address, "/"), key, &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // the key goes nowhere else
	}}, nil
}

// safeAddress says whether nobody on the way can read what goes there.
func safeAddress(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname()))
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (p *Paygate) call(ctx context.Context, method, path string, body, answer any) error {
	var content io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		content = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.address+path, content)
	if err != nil {
		return errPayments
	}
	req.Header.Set("Authorization", "Api-Key "+p.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := p.http.Do(req)
	if err != nil {
		return errPayments // the error itself could hold the address of a payment
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return fmt.Errorf("%w: %d", errPayments, res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(answer) != nil {
		return errPayments
	}
	return nil
}

func (p *Paygate) Create(ctx context.Context, a Asked) (Start, error) {
	var answer struct {
		Reference string `json:"reference_id"`
		Address   string `json:"payment_url"`
		Amount    string `json:"amount"`
	}
	err := p.call(ctx, http.MethodPost, "/v1/payments/", map[string]string{
		"amount": decimal(a.Amount), "source_reference": a.Sale, "return_url": a.Back, "remarks": a.Words, "method": a.Method,
	}, &answer)
	if err != nil {
		return Start{}, err
	}
	page, err := url.Parse(answer.Address)
	if err != nil || answer.Reference == "" || page.Scheme != "https" && !loopback(page.Hostname()) || minor(answer.Amount) != a.Amount {
		return Start{}, errPayments
	}
	return Start{Reference: answer.Reference, Address: answer.Address}, nil
}

func (p *Paygate) Status(ctx context.Context, reference string, _ int) (Payment, error) {
	var answer struct {
		Reference string `json:"reference_id"`
		Sale      string `json:"source_reference"`
		Amount    string `json:"amount"`
		Status    string `json:"status"`
		// Its currency is the one of the buyer's card. The amount is always the one that we asked for.
	}
	if err := p.call(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(reference), nil, &answer); err != nil {
		return Payment{}, err
	}
	if answer.Reference != reference {
		return Payment{}, errPayments
	}
	state := map[string]string{"SUCCESS": "paid", "FAILED": "failed", "EXPIRED": "failed"}[answer.Status]
	return Payment{state, answer.Sale, minor(answer.Amount)}, nil
}

// decimal writes 12345 as "123.45".
func decimal(amount int) string { return fmt.Sprintf("%d.%02d", amount/100, amount%100) }

var money = regexp.MustCompile(`^(\d{1,12})(?:\.(\d{2}))?$`)

// minor reads "123.45" as 12345. It returns -1 if it is not an amount with two decimals or none.
func minor(text string) int {
	parts := money.FindStringSubmatch(text)
	if parts == nil {
		return -1
	}
	n, _ := strconv.Atoi(parts[1])
	cents, _ := strconv.Atoi(parts[2])
	return n*100 + cents
}
