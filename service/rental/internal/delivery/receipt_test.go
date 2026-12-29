package delivery

import (
	"net/http/httptest"
	"strings"
	"testing"

	"service-rental/internal/domain"
)

// Struk hanya keluar untuk tagihan lunas milik sendiri.
func TestReceipt(t *testing.T) {
	cases := []struct {
		name     string
		status   string
		hospital string
		txs      []domain.Transaction
		code     int
	}{
		{"lunas", domain.Paid, rs1, []domain.Transaction{{Status: domain.Failed}, {Status: domain.Paid, Amount: 1500000, Name: "<script>"}}, 200},
		{"belum lunas", domain.Unpaid, rs1, nil, 409},
		{"RS lain", domain.Paid, rs2, nil, 403},
		{"transaksi lunas tidak ada", domain.Paid, rs1, nil, 404},
	}
	for _, tc := range cases {
		r, repo, _ := app(nil)
		repo.InvoiceData.Status, repo.ContractData.HospitalID, repo.TxList = tc.status, tc.hospital, tc.txs
		req := httptest.NewRequest("GET", "/api/v1/invoices/"+tagihan+"/receipt", nil)
		req.Header.Set("Authorization", "Bearer "+token(domain.RoleHospital))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Errorf("%s = %d, seharusnya %d", tc.name, w.Code, tc.code)
		}
		if tc.code == 200 && (!strings.Contains(w.Body.String(), "Rp1.500.000") || strings.Contains(w.Body.String(), "<script>")) {
			t.Errorf("isi struk salah: %s", w.Body.String())
		}
	}
	r, repo, _ := app(nil)
	repo.InvoiceData.Status, repo.Fail["Transactions"] = domain.Paid, domain.ErrUpstream
	if code := send(r, "GET", "/api/v1/invoices/"+tagihan+"/receipt", domain.RoleAdmin, ""); code != 502 {
		t.Errorf("database gagal = %d", code)
	}
	if code := send(r, "GET", "/api/v1/invoices/abc/receipt", domain.RoleAdmin, ""); code != 400 {
		t.Errorf("id salah = %d", code)
	}
}
