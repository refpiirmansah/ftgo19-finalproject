package usecase

import (
	"errors"

	"service-rental/internal/domain"
)

// RunJobs: tandai tagihan telat, cek transaksi PENDING, ulangi pelepasan stok.
func (s *Service) RunJobs() error {
	_, all := s.Repo.MarkOverdue(s.today())

	pending, err := s.Repo.PendingTransactions()
	all = errors.Join(all, err)
	for _, t := range pending {
		all = errors.Join(all, s.sync(t))
	}
	all = errors.Join(all, s.cancelUnpaid())

	unreleased, err := s.Repo.Unreleased()
	all = errors.Join(all, err)
	for _, c := range unreleased {
		all = errors.Join(all, s.release(c))
	}
	return all
}

// cancelUnpaid membatalkan kontrak DRAFT yang lewat batas bayar, stoknya dikembalikan.
func (s *Service) cancelUnpaid() (all error) {
	if s.PaymentDeadline <= 0 {
		return nil
	}
	drafts, err := s.Repo.ExpiredDrafts(s.Now().Add(-s.PaymentDeadline))
	if err != nil {
		return err
	}
	for _, c := range drafts {
		// ErrConflict: sudah lunas atau sedang dibayar, jadi tidak dibatalkan.
		if err := s.Close(c.ID, domain.Cancelled); err != nil && !errors.Is(err, domain.ErrConflict) {
			all = errors.Join(all, err)
		}
	}
	return all
}

// Remind mengingatkan tagihan yang jatuh tempo dalam 3 hari. Satu tagihan satu pengingat.
func (s *Service) Remind() (sent int, all error) {
	today := s.today()
	list, err := s.Repo.DueBetween(today, today.AddDate(0, 0, 3))
	if err != nil {
		return 0, err
	}
	for _, inv := range list {
		if inv.Status != domain.Unpaid {
			continue
		}
		// Ditandai dulu supaya dua panggilan bersamaan tidak mengirim dua kali.
		first, err := s.Repo.ClaimReminder(inv.ID)
		if err != nil || !first {
			all = errors.Join(all, err)
			continue
		}
		c, err := s.Repo.Contract(inv.ContractID)
		if err == nil {
			err = s.Notifier.DueSoon(c.HospitalID, inv)
		}
		if err != nil { // gagal kirim: tanda dihapus supaya dicoba lagi
			all = errors.Join(all, err, s.Repo.UnclaimReminder(inv.ID))
			continue
		}
		sent++
	}
	return sent, all
}
