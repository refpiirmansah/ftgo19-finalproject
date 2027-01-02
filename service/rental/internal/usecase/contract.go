package usecase

import (
	"errors"
	"log"
	"strings"
	"time"

	"service-rental/internal/domain"
)

type Service struct {
	Repo      domain.Repository
	Inquiries domain.Inquiries
	Equipment domain.Equipment
	Gateway   domain.Gateway
	Notifier  domain.Notifier
	Now       func() time.Time

	RequirePayment  bool          // true: tagihan pertama harus lunas sebelum aktivasi
	PaymentDeadline time.Duration // batas bayar kontrak DRAFT, 0 = tanpa batas
}

// As membuat salinan Service yang mencatat siapa pelakunya.
func (s *Service) As(a domain.Actor) *Service {
	c := *s
	c.Repo = s.Repo.As(a)
	return &c
}

// Tanggal hari ini tanpa jam.
func (s *Service) today() time.Time {
	y, m, d := s.Now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, s.Now().Location())
}

// addMonths menjaga tanggal akhir bulan: 31 Januari + 1 bulan = 28/29 Februari.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

// schedule membuat tagihan bulanan ke-from sampai ke-to.
func schedule(c domain.Contract, from, to int, amount int64) []domain.Invoice {
	var list []domain.Invoice
	for i := from; i <= to; i++ {
		list = append(list, domain.Invoice{
			ContractID: c.ID,
			Sequence:   i,
			Amount:     amount,
			DueDate:    addMonths(c.StartDate, i-1),
			Status:     domain.Unpaid,
		})
	}
	return list
}

// readItems memeriksa alat di inquiry; alat yang sama digabung.
// Semua alat harus punya periode dan durasi yang sama.
func readItems(items []domain.Item) (out []domain.Item, period string, duration int, err error) {
	index := map[string]int{}
	for _, it := range items {
		cycle, id := strings.ToUpper(it.BillingCycle), strings.ToLower(it.EquipmentID)
		if period == "" {
			period, duration = cycle, it.Duration
		}
		if !domain.ValidID(id) || it.Quantity < 1 || cycle != period || it.Duration != duration {
			return nil, "", 0, domain.ErrInvalid
		}
		if i, ok := index[id]; ok {
			out[i].Quantity += it.Quantity
			continue
		}
		index[id] = len(out)
		out = append(out, domain.Item{EquipmentID: id, Quantity: it.Quantity})
	}
	if (period != domain.Monthly && period != domain.Yearly) || duration < 1 || duration > 600 {
		return nil, "", 0, domain.ErrInvalid
	}
	return out, period, duration, nil
}

// Membuat kontrak dari inquiry DEAL, memesan stok, dan membuat tagihan.
func (s *Service) Create(inquiryID string, start time.Time) (domain.Contract, error) {
	in, err := s.Inquiries.Get(inquiryID)
	if err != nil {
		return domain.Contract{}, err
	}
	if in.Status != "DEAL" {
		return domain.Contract{}, domain.ErrConflict
	}
	items, period, duration, err := readItems(in.Items)
	if err != nil {
		return domain.Contract{}, err
	}
	c := domain.Contract{
		InquiryID: in.ID, HospitalID: in.HospitalID, Items: items,
		Price: in.AgreedPrice, Period: period, Duration: duration,
		StartDate: start, Status: domain.Draft,
	}
	months := c.Months()
	c.EndDate = addMonths(start, months)
	if c.Price < int64(months) || !domain.ValidID(c.InquiryID) || !domain.ValidID(c.HospitalID) {
		return domain.Contract{}, domain.ErrInvalid
	}
	// Kontrak disimpan dulu: inquiry_id unik mencegah kontrak ganda.
	if err := s.Repo.CreateContract(&c); err != nil {
		return domain.Contract{}, err
	}

	for i, it := range c.Items {
		if err := s.Equipment.Reserve(c.ID, it.EquipmentID, it.Quantity); err != nil {
			reserved := c.Items[:i+1] // hasil alat ke-i belum pasti, ikut dilepas
			if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) {
				reserved = c.Items[:i] // alat ke-i ditolak, jadi tidak terpesan
			}
			s.undoCreate(c, reserved)
			return domain.Contract{}, err
		}
	}

	// Total dibagi rata per bulan, sisa pembagian masuk tagihan terakhir.
	invoices := schedule(c, 1, months, c.Price/int64(months))
	invoices[months-1].Amount += c.Price % int64(months)
	if err := s.Repo.SaveReserved(c.ID, invoices); err != nil {
		s.undoCreate(c, c.Items)
		return domain.Contract{}, err
	}
	c.StockReserved = true
	return c, nil
}

// releaseItems mengembalikan stok beberapa alat; satu gagal tidak menghentikan yang lain.
func (s *Service) releaseItems(contractID string, items []domain.Item) error {
	var errs []error
	for _, it := range items {
		errs = append(errs, s.Equipment.Release(contractID, it.EquipmentID, it.Quantity))
	}
	return errors.Join(errs...)
}

// undoCreate melepas stok lalu menghapus kontrak yang gagal dibuat.
func (s *Service) undoCreate(c domain.Contract, reserved []domain.Item) {
	if err := s.releaseItems(c.ID, reserved); err != nil {
		// Ditandai batal supaya tugas terjadwal mencoba melepas stok lagi.
		log.Printf("release gagal, kontrak %s: %v", c.ID, err)
		if err := s.Repo.ChangeStatus(c.ID, domain.Draft, domain.Cancelled); err != nil {
			log.Printf("gagal menandai kontrak %s: %v", c.ID, err)
		}
		return
	}
	if err := s.Repo.DeleteContract(c.ID); err != nil {
		log.Printf("gagal menghapus kontrak %s: %v", c.ID, err)
	}
}

// Detail kontrak sesuai hak akses.
func (s *Service) Get(u domain.User, id string) (domain.Contract, error) {
	c, err := s.Repo.Contract(id)
	if err == nil && !u.CanSee(c.HospitalID) {
		return domain.Contract{}, domain.ErrForbidden
	}
	return c, err
}

// RS hanya melihat kontraknya sendiri.
func (s *Service) List(u domain.User, page, limit int) ([]domain.Contract, error) {
	var hospitalID string
	if u.Role == domain.RoleHospital {
		if u.HospitalID == "" {
			return nil, domain.ErrForbidden
		}
		hospitalID = u.HospitalID
	}
	return s.Repo.Contracts(hospitalID, page, limit)
}

// DRAFT menjadi ACTIVE jika stok sudah dipesan.
func (s *Service) Activate(id string) error {
	c, err := s.Repo.Contract(id)
	if err != nil {
		return err
	}
	if !c.StockReserved {
		return domain.ErrConflict
	}
	if s.RequirePayment {
		invoices, err := s.Repo.Invoices(id)
		if err != nil {
			return err
		}
		if len(invoices) == 0 || invoices[0].Status != domain.Paid {
			return domain.ErrConflict
		}
	}
	return s.Repo.ChangeStatus(id, domain.Draft, domain.Active)
}

// UndoActivate untuk salah klik; ditolak kalau sudah ada pembayaran.
func (s *Service) UndoActivate(id string) error {
	return s.Repo.UndoActivate(id)
}

// Close dipakai untuk selesai, batal, dan berhenti di tengah jalan.
func (s *Service) Close(id string, to string) error {
	from := domain.Active
	var voidAfter time.Time // kosong = tidak ada tagihan yang dibatalkan
	switch to {
	case domain.Cancelled:
		from, voidAfter = domain.Draft, time.Date(1000, 1, 1, 0, 0, 0, 0, time.UTC) // semua tagihan
	case domain.Terminated:
		voidAfter = s.today() // tagihan yang belum jatuh tempo dibatalkan
	}
	if err := s.Repo.CloseContract(id, from, to, voidAfter); err != nil {
		return err
	}
	c, err := s.Repo.Contract(id)
	if err != nil {
		return err
	}
	if err := s.release(c); err != nil {
		// Status sudah berubah; pelepasan stok diulang oleh tugas terjadwal.
		log.Printf("release tertunda, kontrak %s: %v", id, err)
	}
	return nil
}

// Kembalikan stok lalu catat.
func (s *Service) release(c domain.Contract) error {
	if err := s.releaseItems(c.ID, c.Items); err != nil {
		return err
	}
	return s.Repo.SetReleased(c.ID)
}

// Renew memperpanjang kontrak. oldEnd mencegah klik ganda memperpanjang dua kali.
func (s *Service) Renew(u domain.User, id string, periods int, oldEnd string) (domain.Contract, error) {
	c, err := s.Get(u, id)
	if err != nil {
		return c, err
	}
	if periods < 1 || periods > 60 {
		return c, domain.ErrInvalid
	}
	if c.Status != domain.Active || c.EndDate.Format(time.DateOnly) != oldEnd {
		return c, domain.ErrConflict
	}
	// Penyewa yang masih menunggak tidak boleh memperpanjang.
	invoices, err := s.Repo.Invoices(id)
	if err != nil {
		return c, err
	}
	for _, i := range invoices {
		if i.Status != domain.Paid && i.Status != domain.Void && i.DueDate.Format(time.DateOnly) < s.today().Format(time.DateOnly) {
			return c, domain.ErrConflict
		}
	}
	old, oldMonths := c.Duration, c.Months()
	monthly := c.Price / int64(oldMonths) // cicilan per bulan tetap sama
	c.Duration += periods
	months := c.Months()
	if months > 600 {
		return c, domain.ErrInvalid
	}
	c.Price += monthly * int64(months-oldMonths)
	c.EndDate = addMonths(c.StartDate, months)
	err = s.Repo.Renew(id, old, c.Duration, c.Price, c.EndDate, schedule(c, oldMonths+1, months, monthly))
	return c, err
}

// Tagihan satu kontrak sesuai hak akses.
func (s *Service) Invoices(u domain.User, contractID string) ([]domain.Invoice, error) {
	if _, err := s.Get(u, contractID); err != nil {
		return nil, err
	}
	return s.Repo.Invoices(contractID)
}

// invoiceFor mengambil tagihan sekaligus memeriksa kepemilikannya.
func (s *Service) invoiceFor(u domain.User, id string) (domain.Invoice, error) {
	inv, err := s.Repo.Invoice(id)
	if err != nil {
		return inv, err
	}
	if _, err := s.Get(u, inv.ContractID); err != nil {
		return domain.Invoice{}, err
	}
	return inv, nil
}

// AllInvoices untuk vendor, misalnya melihat semua yang OVERDUE.
func (s *Service) AllInvoices(status string, page, limit int) ([]domain.Invoice, error) {
	return s.Repo.InvoicesByStatus(status, page, limit)
}

// LateReturns: kontrak yang masa sewanya habis tetapi belum diselesaikan.
func (s *Service) LateReturns() ([]domain.Contract, error) {
	return s.Repo.LateReturns(s.today())
}
