package delivery

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"service-rental/internal/domain"
	"service-rental/internal/mock"
	"service-rental/internal/usecase"
)

const secret, key = "rahasia-tes", "kunci-tes"

// ID tiruan berbentuk UUID.
const (
	userID  = "33333333-3333-4333-8333-333333333333"
	rs1     = "11111111-1111-4111-8111-111111111111"
	rs2     = "12121212-1212-4121-8121-121212121212"
	kontrak = mock.ContractID
	tagihan = "88888888-8888-4888-8888-888888888888"
)

// Token untuk tes.
func token(role string) string {
	t, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": userID, "role": role, "hospital_id": rs1, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte(secret))
	return t
}

// app membuat router dengan database dan layanan tiruan.
func app(ping error) (*gin.Engine, *mock.Repo, *mock.Gateway) {
	gin.SetMode(gin.TestMode)
	end := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &mock.Repo{Fail: map[string]error{},
		ContractData: domain.Contract{ID: kontrak, HospitalID: rs1, Status: domain.Active, StockReserved: true,
			Period: domain.Monthly, Duration: 3, StartDate: end.AddDate(0, -3, 0), EndDate: end},
		InvoiceData: domain.Invoice{ID: tagihan, ContractID: kontrak},
		TxData:      domain.Transaction{Status: domain.Pending, Amount: 1000},
	}
	gateway := &mock.Gateway{Valid: true, StatusValue: domain.Paid, Amount: 1000}
	other := &mock.Other{Inquiry: domain.Inquiry{ID: userID, Status: "DEAL", HospitalID: rs1, AgreedPrice: 1000,
		Items: []domain.Item{{EquipmentID: rs2, Quantity: 1, BillingCycle: domain.Monthly, Duration: 1}}}}
	s := &usecase.Service{Repo: repo, Inquiries: other, Equipment: other, Gateway: gateway,
		Notifier: other, Now: time.Now}
	return Router(s, Config{JWTSecret: secret, InternalKey: key, Ping: func() error { return ping }}), repo, gateway
}

// Kirim request dan ambil kode HTTP.
func send(r *gin.Engine, method, path, role, body string) int {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if role == "INTERNAL" {
		req.Header.Set("X-Internal-API-Key", key)
	} else if role != "" {
		req.Header.Set("Authorization", "Bearer "+token(role))
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w.Code
}

// TestEndpoints memanggil setiap alamat API: berhasil, peran salah, dan data salah.
func TestEndpoints(t *testing.T) {
	const rs, staff, admin = domain.RoleHospital, domain.RoleStaff, domain.RoleAdmin
	create := `{"inquiry_id":"66666666-6666-4666-8666-666666666666","start_date":"2027-01-01"}`
	renew := `{"periods":1,"current_end_date":"2027-01-01"}`
	cases := []struct {
		method, path, role, body string
		code                     int
	}{
		{"GET", "/health", "", "", 200},
		{"POST", "/api/v1/contracts", staff, create, 201},
		{"POST", "/api/v1/contracts", rs, create, 403},
		{"POST", "/api/v1/contracts", "", create, 401},
		{"POST", "/api/v1/contracts", staff, `{}`, 400},
		{"POST", "/api/v1/contracts", staff, `{"inquiry_id":"66666666-6666-4666-8666-666666666666","start_date":"besok"}`, 400},
		{"GET", "/api/v1/contracts?page=2&limit=5", rs, "", 200},
		{"GET", "/api/v1/contracts/" + kontrak + "", rs, "", 200},
		{"GET", "/api/v1/contracts/abc", rs, "", 400},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/activate", staff, "", 200},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/activate", rs, "", 403},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/undo-activate", admin, "", 200},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/undo-activate", staff, "", 403},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/complete", staff, "", 200},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/cancel", staff, "", 200},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/terminate", admin, "", 200},
		{"PATCH", "/api/v1/contracts/" + kontrak + "/terminate", staff, "", 403},
		{"POST", "/api/v1/contracts/" + kontrak + "/renew", rs, renew, 200},
		{"POST", "/api/v1/contracts/" + kontrak + "/renew", rs, `{}`, 400},
		{"POST", "/api/v1/contracts/" + kontrak + "/renew", staff, renew, 403},
		{"GET", "/api/v1/contracts/" + kontrak + "/invoices", rs, "", 200},
		{"GET", "/api/v1/invoices?status=OVERDUE", admin, "", 200},
		{"GET", "/api/v1/reports/late-returns", staff, "", 200},
		{"GET", "/api/v1/reports/late-returns", rs, "", 403},
		{"PATCH", "/api/v1/transactions/" + tagihan + "/refunded", admin, "", 200},
		{"PATCH", "/api/v1/transactions/" + tagihan + "/refunded", staff, "", 403},
		{"GET", "/api/v1/invoices", rs, "", 403},
		{"POST", "/api/v1/invoices/" + tagihan + "/pay-link", rs, "", 200},
		{"POST", "/api/v1/invoices/" + tagihan + "/pay-link", admin, "", 403},
		{"POST", "/api/v1/invoices/" + tagihan + "/check-status", rs, "", 200},
		{"GET", "/api/v1/invoices/" + tagihan + "/transactions", rs, "", 200},
		{"GET", "/api/v1/reports/transactions?from=2026-12-01&to=2026-12-31", admin, "", 200},
		{"GET", "/api/v1/reports/transactions", admin, "", 400},
		{"GET", "/api/v1/reports/transactions?from=2026-12-01&to=2026-12-31", staff, "", 403},
		{"POST", "/api/v1/payments/notification", "", `{"order_id":"INV-3-1"}`, 200},
		{"POST", "/api/v1/payments/notification", "", `bukan json`, 400},
		{"POST", "/api/v1/internal/jobs/run", "INTERNAL", "", 200},
		{"POST", "/api/v1/internal/jobs/run", "", "", 401},
		{"POST", "/api/v1/internal/jobs/reminders", "INTERNAL", "", 200},
	}
	for _, tc := range cases {
		r, _, _ := app(nil)
		if code := send(r, tc.method, tc.path, tc.role, tc.body); code != tc.code {
			t.Errorf("%s %s sebagai %q = %d, seharusnya %d", tc.method, tc.path, tc.role, code, tc.code)
		}
	}
}

// Error menjadi kode HTTP yang tepat.
func TestErrorCodes(t *testing.T) {
	for err, code := range map[error]int{
		domain.ErrNotFound: 404, domain.ErrConflict: 409, domain.ErrUpstream: 502, errors.New("rusak"): 500,
	} {
		r, repo, _ := app(nil)
		repo.Fail["Contract"] = err
		if got := send(r, "GET", "/api/v1/contracts/"+kontrak, domain.RoleAdmin, ""); got != code {
			t.Errorf("%v = %d, seharusnya %d", err, got, code)
		}
	}
}

// Database mati dan notifikasi tak dikenal.
func TestSpecialCases(t *testing.T) {
	r, _, _ := app(errors.New("mati"))
	if code := send(r, "GET", "/health", "", ""); code != http.StatusServiceUnavailable {
		t.Errorf("health = %d", code)
	}

	r, repo, gateway := app(nil)
	repo.Fail["Transaction"] = domain.ErrNotFound // tombol test di dashboard Midtrans
	if code := send(r, "POST", "/api/v1/payments/notification", "", `{}`); code != 200 {
		t.Errorf("notifikasi tak dikenal = %d", code)
	}
	gateway.Valid = false
	if code := send(r, "POST", "/api/v1/payments/notification", "", `{}`); code != 403 {
		t.Errorf("tanda tangan salah = %d", code)
	}
}
