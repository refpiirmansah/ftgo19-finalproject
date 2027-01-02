package usecase

import (
	"errors"
	"time"

	"service-rental/internal/domain"
)

// Kontrak yang belum selesai dibuat selama ini dianggap gagal.
const stuckAfter = 10 * time.Minute

// RunJobs: tandai tagihan telat, cek transaksi PENDING, bereskan kontrak gagal, ulangi pelepasan stok.
func (s *Service) RunJobs() error {
	_, all := s.Repo.MarkOverdue(s.today())

	pending, err := s.Repo.PendingTransactions()
	all = errors.Join(all, err)
	for _, t := range pending {
		all = errors.Join(all, s.sync(t))
	}
	all = errors.Join(all, s.cancelUnpaid(), s.cancelStuck())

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

// cancelStuck membatalkan kontrak setengah jadi, misalnya server mati saat memesan stok.
// Setelah batal, inquiry-nya bisa dibuatkan kontrak lagi.
func (s *Service) cancelStuck() (all error) {
	drafts, err := s.Repo.StuckDrafts(s.Now().Add(-stuckAfter))
	if err != nil {
		return err
	}
	for _, c := range drafts {
		all = errors.Join(all, s.cancelOne(c))
	}
	return all
}

// cancelOne: tidak diketahui alat mana yang sudah terpesan, jadi semuanya dipesan
// ulang dulu (aman, reference_id sama) baru dilepas. Stok tidak bertambah salah.
func (s *Service) cancelOne(c domain.Contract) error {
	var reserved []domain.Item
	for _, it := range c.Items {
		err := s.Equipment.Reserve(c.ID, it.EquipmentID, it.Quantity)
		// Stok habis atau alat tidak ada, berarti belum pernah terpesan.
		if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return err // dicoba lagi pada putaran berikutnya
		}
		reserved = append(reserved, it)
	}
	// Tanggal lama = semua tagihan dibatalkan.
	err := s.Repo.CloseContract(c.ID, domain.Draft, domain.Cancelled, time.Date(1000, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return err
	}
	if err := s.releaseItems(c.ID, reserved); err != nil {
		return err
	}
	return s.Repo.SetReleased(c.ID)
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
