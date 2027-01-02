package client

import (
	"bytes"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"service-rental/internal/domain"
)

// httpClient membatasi waktu tunggu supaya layanan tidak ikut macet.
var httpClient = &http.Client{Timeout: 20 * time.Second}

// call mengirim request JSON dan membaca jawabannya.
func call(method, url string, header map[string]string, body, out any) (int, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return res.StatusCode, fmt.Errorf("%s %s: status %d %s", method, url, res.StatusCode, msg)
	}
	if out != nil {
		return res.StatusCode, json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode, nil
}

type Midtrans struct {
	ServerKey string
	SnapURL   string // https://app.sandbox.midtrans.com
	APIURL    string // https://api.sandbox.midtrans.com
}

// Header login Midtrans dari server key.
func (m Midtrans) auth() map[string]string {
	req := &http.Request{Header: http.Header{}}
	req.SetBasicAuth(m.ServerKey, "")
	return map[string]string{"Authorization": req.Header.Get("Authorization")}
}

// Minta link pembayaran yang berlaku 24 jam.
func (m Midtrans) CreateLink(orderID string, amount int64) (string, error) {
	body := map[string]any{
		"transaction_details": map[string]any{"order_id": orderID, "gross_amount": amount},
		"expiry":              map[string]any{"unit": "hour", "duration": 24},
	}
	var out struct {
		RedirectURL string `json:"redirect_url"`
	}
	_, err := call(http.MethodPost, m.SnapURL+"/snap/v1/transactions", m.auth(), body, &out)
	if err == nil && out.RedirectURL == "" {
		err = fmt.Errorf("midtrans tidak mengirim link")
	}
	return out.RedirectURL, err
}

// Cek status pembayaran langsung ke Midtrans.
func (m Midtrans) Status(orderID string) (string, int64, error) {
	var out struct {
		StatusCode        string `json:"status_code"`
		TransactionStatus string `json:"transaction_status"`
		FraudStatus       string `json:"fraud_status"`
		GrossAmount       string `json:"gross_amount"`
	}
	code, err := call(http.MethodGet, m.APIURL+"/v2/"+orderID+"/status", m.auth(), nil, &out)
	if code == http.StatusNotFound || out.StatusCode == "404" {
		return "", 0, domain.ErrNotFound
	}
	if err != nil {
		return "", 0, err
	}
	if out.TransactionStatus == "" {
		return "", 0, fmt.Errorf("midtrans status_code %s", out.StatusCode)
	}
	amount, err := strconv.ParseFloat(out.GrossAmount, 64)
	return mapStatus(out.TransactionStatus, out.FraudStatus), int64(amount), err
}

// mapStatus menerjemahkan status Midtrans ke status aplikasi.
func mapStatus(status, fraud string) string {
	switch status {
	case "settlement":
		return domain.Paid
	case "capture":
		if fraud == "accept" || fraud == "" {
			return domain.Paid
		}
		return domain.Pending
	case "pending":
		return domain.Pending
	case "expire":
		return domain.Expired
	case "deny", "cancel", "failure":
		return domain.Failed
	case "refund", "chargeback":
		return domain.Refunded
	}
	return ""
}

// Memastikan notifikasi benar dari Midtrans.
func (m Midtrans) ValidSignature(orderID, statusCode, grossAmount, signature string) bool {
	sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + m.ServerKey))
	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(signature)) == 1
}
