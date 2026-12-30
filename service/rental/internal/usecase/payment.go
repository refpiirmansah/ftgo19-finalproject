package usecase

import (
	"errors"
	"fmt"
	"log"
	"time"

	"service-rental/internal/domain"
)

// PayLink membuat link bayar. Kalau masih ada yang PENDING, link lama dikembalikan.
func (s *Service) PayLink(u domain.User, invoiceID string) (domain.Transaction, error) {
	inv, err := s.invoiceFor(u, invoiceID)
	if err != nil {
		return domain.Transaction{}, err
	}
	now := s.Now()
	// order_id dibuat pendek karena Midtrans membatasi 50 karakter.
	t := domain.Transaction{
		InvoiceID:       inv.ID,
		OrderID:         fmt.Sprintf("INV-%s-%d", domain.Short(inv.ID), now.UnixNano()),
		Name:            fmt.Sprintf("Sewa kontrak %s periode %d", domain.Short(inv.ContractID), inv.Sequence),
		Amount:          inv.Amount,
		UserID:          u.ID,
		TransactionDate: now,
		Status:          domain.Pending,
	}
	old, err := s.Repo.StartPayment(inv.ID, &t)
	if err != nil {
		return t, err
	}
	if old != nil {
		if old.PaymentURL == "" {
			// Lebih dari 1 menit tanpa link = percobaan gagal, boleh diulang.
			if now.Sub(old.TransactionDate) > time.Minute {
				if err := s.Repo.ApplyStatus(old.OrderID, domain.Failed, s.today()); err != nil {
					return t, err
				}
				return t, domain.ErrUpstream
			}
			return t, domain.ErrConflict // permintaan sebelumnya masih diproses
		}
		return *old, nil
	}

	url, err := s.Gateway.CreateLink(t.OrderID, t.Amount)
	if err != nil {
		if e := s.Repo.ApplyStatus(t.OrderID, domain.Failed, s.today()); e != nil {
			log.Printf("gagal menandai %s: %v", t.OrderID, e)
		}
		return t, errors.Join(domain.ErrUpstream, err)
	}
	t.PaymentURL = url
	return t, s.Repo.SetPaymentURL(t.OrderID, url)
}

type Notification struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionStatus string `json:"transaction_status"`
	Raw               string `json:"-"` // isi asli dari Midtrans
}

// Notify memproses kabar dari Midtrans. Status diambil ulang langsung dari Midtrans
// karena transaction_status tidak ikut dalam tanda tangan.
func (s *Service) Notify(n Notification) error {
	if !s.Gateway.ValidSignature(n.OrderID, n.StatusCode, n.GrossAmount, n.SignatureKey) {
		return domain.ErrForbidden
	}
	t, err := s.Repo.Transaction(n.OrderID)
	if err != nil {
		return err
	}
	// Gagal mencatat log tidak boleh menghambat pembayaran.
	if err := s.Repo.LogWebhook(t.ID, n.Raw); err != nil {
		log.Printf("log webhook %s gagal: %v", n.OrderID, err)
	}
	return s.sync(t)
}

// sync menyamakan status transaksi dengan Midtrans.
func (s *Service) sync(t domain.Transaction) error {
	status, amount, err := s.Gateway.Status(t.OrderID)
	if errors.Is(err, domain.ErrNotFound) {
		// RS belum memilih cara bayar; link hangus setelah 24 jam.
		if t.Status == domain.Pending && s.Now().Sub(t.TransactionDate) > 25*time.Hour {
			return s.Repo.ApplyStatus(t.OrderID, domain.Expired, s.today())
		}
		return nil
	}
	if err != nil {
		return errors.Join(domain.ErrUpstream, err)
	}
	if status == "" || status == t.Status {
		return nil
	}
	if status == domain.Paid && amount != t.Amount {
		log.Printf("jumlah tidak cocok %s: %d != %d", t.OrderID, amount, t.Amount)
		return domain.ErrInvalid
	}
	return s.Repo.ApplyStatus(t.OrderID, status, s.today())
}

// CheckStatus untuk tombol "Cek status" kalau RS sudah bayar tapi belum berubah.
func (s *Service) CheckStatus(u domain.User, invoiceID string) (domain.Invoice, error) {
	list, err := s.History(u, invoiceID)
	if err != nil {
		return domain.Invoice{}, err
	}
	for _, t := range list {
		if t.Status != domain.Paid {
			if err := s.sync(t); err != nil {
				return domain.Invoice{}, err
			}
		}
	}
	return s.Repo.Invoice(invoiceID)
}

// Riwayat percobaan bayar satu tagihan.
func (s *Service) History(u domain.User, invoiceID string) ([]domain.Transaction, error) {
	if _, err := s.invoiceFor(u, invoiceID); err != nil {
		return nil, err
	}
	return s.Repo.Transactions(invoiceID)
}

type Report struct {
	TotalPaid    int64                `json:"total_paid"`
	Count        int                  `json:"count"`
	Transactions []domain.Transaction `json:"transactions"`
}

// Daftar transaksi dan total yang lunas.
func (s *Service) Report(from, to time.Time, status string) (Report, error) {
	list, err := s.Repo.Report(from, to, status)
	r := Report{Count: len(list), Transactions: list}
	for _, t := range list {
		if t.Status == domain.Paid {
			r.TotalPaid += t.Amount
		}
	}
	return r, err
}

// MarkRefunded dipakai admin setelah uang benar-benar dikembalikan.
func (s *Service) MarkRefunded(transactionID string) error {
	return s.Repo.MarkRefunded(transactionID)
}
