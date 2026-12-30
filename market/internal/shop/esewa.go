package shop

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Esewa is ePay version 2 of eSewa, a wallet. The buyer's browser sends it a signed form.
type Esewa struct {
	address string
	code    string
	secret  string
	http    *http.Client
}

// NewEsewa needs the address before /main/v2/form, and the product code and secret from eSewa.
func NewEsewa(address, code, secret string) (*Esewa, error) {
	if !safeAddress(address) {
		return nil, errors.New("the address of eSewa must use https, except on this computer")
	}
	if code == "" || secret == "" {
		return nil, errors.New("eSewa needs a product code and a secret")
	}
	return &Esewa{strings.TrimRight(address, "/"), code, secret, &http.Client{
		Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

const esewaPrefix = "OpenFMR-" // what the seller sees at eSewa, before our own number

func (e *Esewa) Create(_ context.Context, p Asked) (Start, error) {
	id, total := esewaPrefix+p.Sale, decimal(p.Amount)
	mac := hmac.New(sha256.New, []byte(e.secret))
	mac.Write([]byte("total_amount=" + total + ",transaction_uuid=" + id + ",product_code=" + e.code))
	return Start{Reference: id, Address: e.address + "/main/v2/form", Fields: map[string]string{
		"amount": total, "tax_amount": "0", "product_service_charge": "0", "product_delivery_charge": "0",
		"total_amount": total, "transaction_uuid": id, "product_code": e.code,
		"success_url": p.Back, "failure_url": p.Back + "?source_reference=" + url.QueryEscape(p.Sale),
		"signed_field_names": "total_amount,transaction_uuid,product_code",
		"signature":          base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	}}, nil
}

// Status asks eSewa. A payment that it doesn't know may still be on its way, so that is no answer.
func (e *Esewa) Status(ctx context.Context, reference string, amount int) (Payment, error) {
	question := url.Values{"product_code": {e.code}, "total_amount": {decimal(amount)}, "transaction_uuid": {reference}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.address+"/transaction/status/?"+question.Encode(), nil)
	if err != nil {
		return Payment{}, errPayments
	}
	res, err := e.http.Do(req)
	if err != nil {
		return Payment{}, errPayments
	}
	defer res.Body.Close()
	var answer struct {
		Status string          `json:"status"`
		ID     string          `json:"transaction_uuid"`
		Code   string          `json:"product_code"`
		Total  json.RawMessage `json:"total_amount"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&answer) != nil {
		return Payment{}, errPayments
	}
	switch strings.ToUpper(answer.Status) {
	case "COMPLETE":
		if answer.ID != reference || answer.Code != e.code {
			return Payment{}, errPayments
		}
		return Payment{"paid", strings.TrimPrefix(answer.ID, esewaPrefix), esewaAmount(answer.Total)}, nil
	case "CANCELED", "FULL_REFUND":
		return Payment{"failed", strings.TrimPrefix(reference, esewaPrefix), amount}, nil
	}
	return Payment{}, nil
}

// esewaAmount reads 1000, 1000.0 and "1,000.0", all of which eSewa writes.
func esewaAmount(raw json.RawMessage) int {
	text := strings.ReplaceAll(strings.Trim(string(raw), `"`), ",", "")
	if whole, cents, found := strings.Cut(text, "."); found && len(cents) == 1 {
		text = whole + "." + cents + "0"
	}
	return minor(text)
}

// esewaSale finds our number in what eSewa adds to the way back. It proves nothing: eSewa is asked.
func esewaSale(data string) string {
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(data, "="))
	if err != nil || len(raw) > 4096 {
		return ""
	}
	var answer struct {
		ID string `json:"transaction_uuid"`
	}
	_ = json.Unmarshal(raw, &answer)
	return strings.TrimPrefix(answer.ID, esewaPrefix)
}
