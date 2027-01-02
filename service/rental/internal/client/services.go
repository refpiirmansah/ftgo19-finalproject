package client

import (
	"fmt"
	"log"
	"net/http"
	"strings"

	"service-rental/internal/domain"
)

// Services memanggil layanan milik anggota tim lain.
type Services struct {
	InquiryURL   string
	EquipmentURL string
	NotifyURL    string // kosong = pengingat hanya dicatat di log
	InternalKey  string
}

// Kunci rahasia antar layanan.
func (s Services) header() map[string]string {
	return map[string]string{"X-Internal-API-Key": s.InternalKey}
}

// Ambil data inquiry dari layanan Tawar.
func (s Services) Get(id string) (in domain.Inquiry, err error) {
	// Jawaban boleh langsung berisi inquiry atau dibungkus {"data": ...}.
	var body struct {
		domain.Inquiry
		Data *domain.Inquiry `json:"data"`
	}
	code, err := call(http.MethodGet, fmt.Sprintf("%s/api/v1/internal/inquiries/%s", s.InquiryURL, id), s.header(), nil, &body)
	if code == http.StatusNotFound {
		return in, domain.ErrNotFound
	}
	if err != nil {
		log.Print(err)
		return in, domain.ErrUpstream
	}
	if body.Data != nil {
		return *body.Data, nil
	}
	return body.Inquiry, nil
}

// Kirim permintaan stok ke layanan Alat.
func (s Services) stock(action string, contractID, equipmentID string, qty int) error {
	// Layanan Alat mengenali panggilan ulang dari reference_id saja,
	// jadi tiap alat dalam satu kontrak perlu reference_id sendiri.
	body := map[string]any{"reference_id": contractID + ":" + equipmentID, "equipment_id": equipmentID, "quantity": qty}
	if action == "release" {
		// Isinya tetap saat diulang, jadi stok tidak bertambah dua kali.
		body["release_id"] = contractID + ":" + equipmentID + ":release"
	}
	code, err := call(http.MethodPost, s.EquipmentURL+"/api/v1/internal/equipments/"+action, s.header(), body, nil)
	if code == http.StatusConflict {
		return domain.ErrConflict // stok tidak cukup
	}
	if action == "reserve" && code == http.StatusNotFound && strings.Contains(err.Error(), "alat tidak ditemukan") {
		return domain.ErrNotFound // ID alat tidak ada, jadi tidak terpesan
	}
	if action == "release" && code == http.StatusNotFound && strings.Contains(err.Error(), "tidak ada reservasi") {
		return nil
	}
	if err != nil {
		log.Print(err)
		return domain.ErrUpstream
	}
	return nil
}

// Pesan stok.
func (s Services) Reserve(contractID, equipmentID string, qty int) error {
	return s.stock("reserve", contractID, equipmentID, qty)
}

// Kembalikan stok.
func (s Services) Release(contractID, equipmentID string, qty int) error {
	return s.stock("release", contractID, equipmentID, qty)
}

// Kirim pengingat jatuh tempo.
func (s Services) DueSoon(hospitalID string, inv domain.Invoice) error {
	if s.NotifyURL == "" {
		log.Printf("pengingat: RS %s, tagihan %s jatuh tempo %s", hospitalID, inv.ID, inv.DueDate.Format("2006-01-02"))
		return nil
	}
	body := map[string]any{"hospital_id": hospitalID, "invoice_id": inv.ID, "amount": inv.Amount, "due_date": inv.DueDate.Format("2006-01-02")}
	_, err := call(http.MethodPost, s.NotifyURL+"/api/v1/internal/notifications/email", s.header(), body, nil)
	return err
}

// Mock menggantikan layanan teman selama belum jadi (MOCK_SERVICES=true).
type Mock struct{}

// ID tetap untuk data pura-pura, sama dengan isi token dari cmd/token.
const (
	MockHospitalID   = "11111111-1111-4111-8111-111111111111"
	MockEquipmentID  = "22222222-2222-4222-8222-222222222222"
	MockEquipmentID2 = "99999999-9999-4999-8999-999999999999"
)

// Get: semua inquiry dianggap DEAL berisi dua alat.
// ID berawalan "aaaaaaaa" = sewa 1 tahun 90 juta, lainnya 3 bulan 3 juta.
func (Mock) Get(id string) (domain.Inquiry, error) {
	price, cycle, duration := int64(3000000), domain.Monthly, 3
	if strings.HasPrefix(id, "aaaaaaaa") {
		price, cycle, duration = 90000000, domain.Yearly, 1
	}
	return domain.Inquiry{ID: id, Status: "DEAL", HospitalID: MockHospitalID, AgreedPrice: price, Items: []domain.Item{
		{EquipmentID: MockEquipmentID, Quantity: 2, BillingCycle: cycle, Duration: duration},
		{EquipmentID: MockEquipmentID2, Quantity: 1, BillingCycle: cycle, Duration: duration},
	}}, nil
}

func (Mock) Reserve(string, string, int) error { return nil }
func (Mock) Release(string, string, int) error { return nil }
