package client

import (
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"service-rental/internal/domain"
)

// fake membuat server tiruan yang selalu menjawab sama.
func fake(t *testing.T, code int, body string) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
		io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// Membuat link bayar.
func TestCreateLink(t *testing.T) {
	m := Midtrans{SnapURL: fake(t, 201, `{"redirect_url":"https://bayar"}`)}
	if url, err := m.CreateLink("A", 1000); err != nil || url != "https://bayar" {
		t.Fatal(url, err)
	}
	for _, m := range []Midtrans{{SnapURL: fake(t, 401, `{}`)}, {SnapURL: fake(t, 201, `{}`)}} {
		if _, err := m.CreateLink("A", 1000); err == nil {
			t.Fatal("harusnya error")
		}
	}
}

// Terjemahan status Midtrans.
func TestStatus(t *testing.T) {
	for midtrans, app := range map[string]string{
		"settlement": domain.Paid, "capture": domain.Paid, "pending": domain.Pending,
		"expire": domain.Expired, "deny": domain.Failed, "refund": domain.Refunded,
		"chargeback": domain.Refunded, "partial_refund": "",
	} {
		m := Midtrans{APIURL: fake(t, 200, `{"transaction_status":"`+midtrans+`","gross_amount":"1000.00"}`)}
		status, amount, err := m.Status("A")
		if err != nil || status != app || amount != 1000 {
			t.Errorf("%s: %s %d %v", midtrans, status, amount, err)
		}
	}
	if mapStatus("capture", "challenge") != domain.Pending {
		t.Error("capture challenge harus PENDING")
	}
	_, _, err := Midtrans{APIURL: fake(t, 200, `{"status_code":"404"}`)}.Status("A")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Error(err)
	}
	if _, _, err := (Midtrans{APIURL: fake(t, 500, ``)}).Status("A"); err == nil {
		t.Error("harusnya error")
	}
}

// Tanda tangan asli dan palsu.
func TestValidSignature(t *testing.T) {
	m := Midtrans{ServerKey: "kunci"}
	sum := sha512.Sum512([]byte("A" + "200" + "1000.00" + "kunci"))
	if !m.ValidSignature("A", "200", "1000.00", hex.EncodeToString(sum[:])) {
		t.Error("tanda tangan asli ditolak")
	}
	if m.ValidSignature("A", "200", "9000.00", hex.EncodeToString(sum[:])) {
		t.Error("tanda tangan palsu diterima")
	}
}

// Panggilan ke layanan lain.
func TestServices(t *testing.T) {
	ok := fake(t, 200, `{"id":"x","status":"DEAL"}`)
	s := Services{InquiryURL: ok, EquipmentURL: ok, NotifyURL: ok}
	if in, err := s.Get("x"); err != nil || in.Status != "DEAL" {
		t.Fatal(in, err)
	}
	if err := errors.Join(s.Reserve("c", "e", 1), s.Release("c", "e", 1), s.DueSoon("rs", domain.Invoice{})); err != nil {
		t.Fatal(err)
	}
	if err := (Services{}).DueSoon("rs", domain.Invoice{}); err != nil {
		t.Fatal(err)
	}
	if _, err := (Services{InquiryURL: fake(t, 404, ``)}).Get("x"); !errors.Is(err, domain.ErrNotFound) {
		t.Error(err)
	}
	if _, err := (Services{InquiryURL: fake(t, 500, ``)}).Get("x"); !errors.Is(err, domain.ErrUpstream) {
		t.Error(err)
	}
	if err := (Services{EquipmentURL: fake(t, 409, ``)}).Reserve("c", "e", 1); !errors.Is(err, domain.ErrConflict) {
		t.Error(err)
	}
	if err := (Services{EquipmentURL: fake(t, 500, ``)}).Release("c", "e", 1); !errors.Is(err, domain.ErrUpstream) {
		t.Error(err)
	}
}

// Layanan pura-pura.
func TestMockServices(t *testing.T) {
	m := Mock{}
	in, err := m.Get("abc")
	if err != nil || in.ID != "abc" || in.Status != "DEAL" {
		t.Fatal(in, err)
	}
	if err := errors.Join(m.Reserve("c", "e", 1), m.Release("c", "e", 1)); err != nil {
		t.Fatal(err)
	}
}

// Inquiry berawalan "aaaaaaaa" menjadi sewa tahunan.
func TestMockYearly(t *testing.T) {
	in, _ := Mock{}.Get("aaaaaaaa-0000-4000-8000-000000000001")
	if in.Items[0].BillingCycle != domain.Yearly || in.AgreedPrice != 90000000 {
		t.Fatal(in)
	}
}
