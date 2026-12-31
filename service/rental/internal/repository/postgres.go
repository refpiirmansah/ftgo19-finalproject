package repository

import (
	"cmp"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/lib/pq"

	"service-rental/internal/domain"
)

//go:embed schema.sql
var schema string

type Repo struct {
	db *sql.DB
	by domain.Actor
}

// As membuat salinan Repo yang mencatat siapa pelakunya.
func (r *Repo) As(a domain.Actor) domain.Repository {
	c := *r
	c.by = a
	return &c
}

// LogWebhook menyimpan isi notifikasi Midtrans apa adanya.
func (r *Repo) LogWebhook(transactionID string, payload string) error {
	return exec(r.db, `INSERT INTO webhook_logs (transaction_id, payload, created_at) VALUES ($1, $2, $3)`,
		transactionID, payload, time.Now())
}

// txn adalah transaksi database beserta pelakunya.
type txn struct {
	*sql.Tx
	by domain.Actor
}

// Open menyambung ke PostgreSQL dan membuat tabel kalau belum ada.
func Open(dsn string) (*Repo, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetConnMaxLifetime(3 * time.Minute)
	db.SetMaxOpenConns(10)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	return &Repo{db: db}, nil
}

// Cek database masih hidup.
func (r *Repo) Ping() error { return r.db.Ping() }

// Error database menjadi error aplikasi.
func translate(err error) error {
	var dup *pq.Error
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return domain.ErrNotFound
	case errors.As(err, &dup) && dup.Code == "23505": // data kembar
		return domain.ErrConflict
	}
	return err
}

// querier dipenuhi oleh *sql.DB dan *sql.Tx.
type querier interface {
	Query(q string, args ...any) (*sql.Rows, error)
	QueryRow(q string, args ...any) *sql.Row
	Exec(q string, args ...any) (sql.Result, error)
}

// inTx menjalankan beberapa perintah sekaligus: berhasil semua atau batal semua.
func (r *Repo) inTx(do func(*txn) error) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(&txn{tx, r.by}); err != nil {
		return err
	}
	return tx.Commit()
}

// Perintah tanpa hasil data.
func exec(q querier, query string, args ...any) error {
	_, err := q.Exec(query, args...)
	return err
}

// changed: kalau tidak ada baris yang berubah, berarti statusnya sudah beda.
func changed(q querier, query string, args ...any) error {
	res, err := q.Exec(query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(domain.ErrConflict, err)
	}
	return nil
}

// record mencatat riwayat status beserta pelakunya.
func record(tx *txn, entity, id, status string) error {
	// entity hanya nama tabel dari kode ini, bukan input pengguna.
	query := `INSERT INTO ` + entity + `_histories (` + entity + `_id, status, actor_id, source, created_at) VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5)`
	source := cmp.Or(tx.by.Source, "SYSTEM")
	return exec(tx, query, id, status, tx.by.ID, source, time.Now())
}

// setContract mengubah status kontrak sekaligus mencatatnya.
func setContract(tx *txn, id string, status string) error {
	if err := exec(tx, `UPDATE contracts SET status = $1 WHERE id = $2`, status, id); err != nil {
		return err
	}
	return record(tx, "contract", id, status)
}

// setInvoice mengubah status tagihan sekaligus mencatatnya.
func setInvoice(tx *txn, id string, status string) error {
	if err := exec(tx, `UPDATE invoices SET status = $1 WHERE id = $2`, status, id); err != nil {
		return err
	}
	return record(tx, "invoice", id, status)
}

type scanner interface{ Scan(dest ...any) error }

// list membaca banyak baris memakai fungsi pembaca satu baris.
func list[T any](q querier, read func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		item, err := read(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

const (
	selectContract = `SELECT id, inquiry_id, hospital_id, price, period, duration, start_date, end_date, status, stock_reserved, stock_released, created_at,
		(SELECT json_agg(json_build_object('equipment_id', equipment_id, 'quantity', quantity) ORDER BY equipment_id) FROM contract_items WHERE contract_id = contracts.id)
		FROM contracts `
	selectInvoice     = `SELECT id, contract_id, sequence, amount, due_date, status FROM invoices `
	selectTransaction = `SELECT id, invoice_id, order_id, name, amount, user_id, transaction_date, status, payment_url FROM transactions `
)

// Satu baris menjadi kontrak beserta daftar alatnya.
func readContract(s scanner) (c domain.Contract, err error) {
	var items []byte
	err = s.Scan(&c.ID, &c.InquiryID, &c.HospitalID, &c.Price, &c.Period,
		&c.Duration, &c.StartDate, &c.EndDate, &c.Status, &c.StockReserved, &c.StockReleased, &c.CreatedAt, &items)
	if err == nil && len(items) > 0 {
		err = json.Unmarshal(items, &c.Items)
	}
	return c, translate(err)
}

// Satu baris menjadi tagihan.
func readInvoice(s scanner) (i domain.Invoice, err error) {
	err = s.Scan(&i.ID, &i.ContractID, &i.Sequence, &i.Amount, &i.DueDate, &i.Status)
	return i, translate(err)
}

// Satu baris menjadi transaksi.
func readTransaction(s scanner) (t domain.Transaction, err error) {
	err = s.Scan(&t.ID, &t.InvoiceID, &t.OrderID, &t.Name, &t.Amount, &t.UserID, &t.TransactionDate, &t.Status, &t.PaymentURL)
	return t, translate(err)
}

// Simpan kontrak baru.
func (r *Repo) CreateContract(c *domain.Contract) error {
	// Kontrak gagal yang stoknya sudah dilepas boleh diganti.
	err := exec(r.db, `DELETE FROM contracts WHERE inquiry_id = $1 AND status = $2 AND stock_reserved = FALSE AND stock_released = TRUE`,
		c.InquiryID, domain.Cancelled)
	if err != nil {
		return err
	}
	return r.inTx(func(tx *txn) error {
		err := tx.QueryRow(`INSERT INTO contracts (inquiry_id, hospital_id, price, period, duration, start_date, end_date, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			c.InquiryID, c.HospitalID, c.Price, c.Period, c.Duration, c.StartDate, c.EndDate, c.Status, time.Now()).Scan(&c.ID)
		if err != nil {
			return translate(err)
		}
		for _, it := range c.Items {
			err := exec(tx, `INSERT INTO contract_items (contract_id, equipment_id, quantity) VALUES ($1, $2, $3)`,
				c.ID, it.EquipmentID, it.Quantity)
			if err != nil {
				return translate(err)
			}
		}
		return record(tx, "contract", c.ID, c.Status)
	})
}

// Hapus kontrak yang gagal dibuat.
func (r *Repo) DeleteContract(id string) error {
	return exec(r.db, `DELETE FROM contracts WHERE id = $1`, id)
}

// Simpan daftar tagihan.
func insertInvoices(q *txn, invoices []domain.Invoice) error {
	for _, i := range invoices {
		var id string
		err := q.QueryRow(`INSERT INTO invoices (contract_id, sequence, amount, due_date, status) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			i.ContractID, i.Sequence, i.Amount, i.DueDate, i.Status).Scan(&id)
		if err != nil {
			return translate(err)
		}
		if err := record(q, "invoice", id, i.Status); err != nil {
			return err
		}
	}
	return nil
}

// Simpan tagihan dan tandai stok dipesan.
func (r *Repo) SaveReserved(id string, invoices []domain.Invoice) error {
	return r.inTx(func(tx *txn) error {
		if err := insertInvoices(tx, invoices); err != nil {
			return err
		}
		return exec(tx, `UPDATE contracts SET stock_reserved = TRUE WHERE id = $1`, id)
	})
}

// Ambil satu kontrak.
func (r *Repo) Contract(id string) (domain.Contract, error) {
	return readContract(r.db.QueryRow(selectContract+`WHERE id = $1`, id))
}

// Contracts: hospitalID 0 berarti semua rumah sakit.
func (r *Repo) Contracts(hospitalID string, page, limit int) ([]domain.Contract, error) {
	return list(r.db, readContract, selectContract+`WHERE ($1::text = '' OR hospital_id::text = $2) ORDER BY created_at DESC, id LIMIT $3 OFFSET $4`,
		hospitalID, hospitalID, limit, (page-1)*limit)
}

// Ubah status jika status lama cocok.
func (r *Repo) ChangeStatus(id string, from, to string) error {
	return r.inTx(func(tx *txn) error {
		if err := changed(tx, `UPDATE contracts SET status = $1 WHERE id = $2 AND status = $3`, to, id, from); err != nil {
			return err
		}
		return record(tx, "contract", id, to)
	})
}

// lockContract mengunci kontrak dan memastikan statusnya sesuai.
func lockContract(tx *txn, id string, status string) error {
	c, err := readContract(tx.QueryRow(selectContract+`WHERE id = $1 FOR UPDATE`, id))
	if err == nil && c.Status != status {
		return domain.ErrConflict
	}
	return err
}

// notPaid menolak aksi kalau ada tagihan lunas atau sedang dibayar.
func notPaid(tx *txn, contractID string) error {
	invoices, err := list(tx, readInvoice, selectInvoice+`WHERE contract_id = $1 FOR UPDATE`, contractID)
	if err != nil {
		return err
	}
	busy := func(i domain.Invoice) bool { return i.Status == domain.Paid || i.Status == domain.Pending }
	if slices.ContainsFunc(invoices, busy) {
		return domain.ErrConflict
	}
	return nil
}

// voidInvoices membatalkan tagihan yang jatuh tempo setelah tanggal tertentu.
func voidInvoices(tx *txn, contractID string, after string) error {
	invoices, err := list(tx, readInvoice, selectInvoice+`WHERE contract_id = $1 AND due_date > $2 FOR UPDATE`, contractID, after)
	if err != nil {
		return err
	}
	for _, i := range invoices {
		switch i.Status {
		case domain.Pending: // sedang dibayar: cek status dulu, baru hentikan
			return domain.ErrConflict
		case domain.Unpaid, domain.Overdue:
			if err := setInvoice(tx, i.ID, domain.Void); err != nil {
				return err
			}
		}
	}
	return nil
}

// CloseContract mengakhiri kontrak. voidAfter kosong = tagihan tidak diubah.
func (r *Repo) CloseContract(id string, from, to string, voidAfter time.Time) error {
	return r.inTx(func(tx *txn) error {
		if err := lockContract(tx, id, from); err != nil {
			return err
		}
		if to == domain.Cancelled {
			if err := notPaid(tx, id); err != nil {
				return err
			}
		}
		if !voidAfter.IsZero() {
			if err := voidInvoices(tx, id, voidAfter.Format(time.DateOnly)); err != nil {
				return err
			}
		}
		return setContract(tx, id, to)
	})
}

// ACTIVE kembali ke DRAFT jika belum ada pembayaran.
func (r *Repo) UndoActivate(id string) error {
	return r.inTx(func(tx *txn) error {
		if err := lockContract(tx, id, domain.Active); err != nil {
			return err
		}
		if err := notPaid(tx, id); err != nil {
			return err
		}
		return setContract(tx, id, domain.Draft)
	})
}

// Tambah durasi dan tagihan.
func (r *Repo) Renew(id string, oldDuration, newDuration int, price int64, end time.Time, invoices []domain.Invoice) error {
	return r.inTx(func(tx *txn) error {
		err := changed(tx, `UPDATE contracts SET duration = $1, end_date = $2, price = $3 WHERE id = $4 AND status = $5 AND duration = $6`,
			newDuration, end, price, id, domain.Active, oldDuration)
		if err != nil {
			return err
		}
		return insertInvoices(tx, invoices)
	})
}

// Tandai stok sudah kembali.
func (r *Repo) SetReleased(id string) error {
	return exec(r.db, `UPDATE contracts SET stock_released = TRUE WHERE id = $1`, id)
}

// Kontrak berakhir yang stoknya belum kembali.
func (r *Repo) Unreleased() ([]domain.Contract, error) {
	return list(r.db, readContract, selectContract+`WHERE stock_released = FALSE AND status IN ($1, $2, $3)`,
		domain.Completed, domain.Cancelled, domain.Terminated)
}

// Kontrak yang masih DRAFT dan statusnya tidak berubah sejak batas waktu.
func (r *Repo) ExpiredDrafts(before time.Time) ([]domain.Contract, error) {
	return list(r.db, readContract, selectContract+`WHERE status = $1 AND stock_reserved = TRUE
		AND NOT EXISTS (SELECT 1 FROM contract_histories h WHERE h.contract_id = contracts.id AND h.created_at > $2)`,
		domain.Draft, before)
}

// Kontrak setengah jadi: masih DRAFT tetapi pemesanan stok tidak pernah selesai.
func (r *Repo) StuckDrafts(before time.Time) ([]domain.Contract, error) {
	return list(r.db, readContract, selectContract+`WHERE status = $1 AND stock_reserved = FALSE AND created_at < $2`,
		domain.Draft, before)
}

// Ambil satu tagihan.
func (r *Repo) Invoice(id string) (domain.Invoice, error) {
	return readInvoice(r.db.QueryRow(selectInvoice+`WHERE id = $1`, id))
}

// Tagihan satu kontrak.
func (r *Repo) Invoices(contractID string) ([]domain.Invoice, error) {
	return list(r.db, readInvoice, selectInvoice+`WHERE contract_id = $1 ORDER BY sequence`, contractID)
}

// Tagihan menurut status.
func (r *Repo) InvoicesByStatus(status string, page, limit int) ([]domain.Invoice, error) {
	return list(r.db, readInvoice, selectInvoice+`WHERE ($1::text = '' OR status = $2) ORDER BY due_date, contract_id, sequence LIMIT $3 OFFSET $4`,
		status, status, limit, (page-1)*limit)
}

// Tagihan yang jatuh tempo di antara dua tanggal.
func (r *Repo) DueBetween(from, to time.Time) ([]domain.Invoice, error) {
	return list(r.db, readInvoice, selectInvoice+`WHERE due_date BETWEEN $1 AND $2`,
		from.Format(time.DateOnly), to.Format(time.DateOnly))
}

// ClaimReminder mengembalikan false kalau pengingat sudah pernah dikirim.
func (r *Repo) ClaimReminder(invoiceID string) (bool, error) {
	res, err := r.db.Exec(`INSERT INTO reminders (invoice_id) VALUES ($1) ON CONFLICT DO NOTHING`, invoiceID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Hapus tanda pengingat yang gagal terkirim.
func (r *Repo) UnclaimReminder(invoiceID string) error {
	return exec(r.db, `DELETE FROM reminders WHERE invoice_id = $1`, invoiceID)
}

// Kontrak aktif yang tanggal selesainya sudah lewat.
func (r *Repo) LateReturns(today time.Time) ([]domain.Contract, error) {
	return list(r.db, readContract, selectContract+`WHERE status = $1 AND end_date < $2 ORDER BY end_date`,
		domain.Active, today.Format(time.DateOnly))
}

// REFUND_NEEDED menjadi REFUNDED.
func (r *Repo) MarkRefunded(transactionID string) error {
	return r.inTx(func(tx *txn) error {
		err := changed(tx, `UPDATE transactions SET status = $1 WHERE id = $2 AND status = $3`,
			domain.Refunded, transactionID, domain.RefundNeeded)
		if err != nil {
			return err
		}
		return record(tx, "transaction", transactionID, domain.Refunded)
	})
}

// Tandai tagihan yang lewat tanggal.
func (r *Repo) MarkOverdue(today time.Time) (int64, error) {
	var total int64
	err := r.inTx(func(tx *txn) error {
		invoices, err := list(tx, readInvoice, selectInvoice+`WHERE status = $1 AND due_date < $2 FOR UPDATE`,
			domain.Unpaid, today.Format(time.DateOnly))
		if err != nil {
			return err
		}
		for _, i := range invoices {
			if err := setInvoice(tx, i.ID, domain.Overdue); err != nil {
				return err
			}
		}
		total = int64(len(invoices))
		return nil
	})
	return total, err
}

// StartPayment menyimpan transaksi baru, atau mengembalikan yang masih PENDING.
func (r *Repo) StartPayment(invoiceID string, t *domain.Transaction) (existing *domain.Transaction, err error) {
	err = r.inTx(func(tx *txn) error {
		inv, err := readInvoice(tx.QueryRow(selectInvoice+`WHERE id = $1 FOR UPDATE`, invoiceID))
		if err != nil {
			return err
		}
		switch inv.Status {
		case domain.Paid, domain.Void:
			return domain.ErrConflict
		case domain.Pending:
			old, err := readTransaction(tx.QueryRow(selectTransaction+`WHERE invoice_id = $1 AND status = $2 ORDER BY transaction_date DESC LIMIT 1`,
				invoiceID, domain.Pending))
			existing = &old
			return err
		}
		err = tx.QueryRow(`INSERT INTO transactions (invoice_id, order_id, name, amount, user_id, transaction_date, status) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			t.InvoiceID, t.OrderID, t.Name, t.Amount, t.UserID, t.TransactionDate, t.Status).Scan(&t.ID)
		if err != nil {
			return translate(err)
		}
		if err := record(tx, "transaction", t.ID, t.Status); err != nil {
			return err
		}
		return setInvoice(tx, invoiceID, domain.Pending)
	})
	return existing, err
}

// Simpan link bayar.
func (r *Repo) SetPaymentURL(orderID, url string) error {
	return exec(r.db, `UPDATE transactions SET payment_url = $1 WHERE order_id = $2`, url, orderID)
}

// Cari transaksi dari order_id.
func (r *Repo) Transaction(orderID string) (domain.Transaction, error) {
	return readTransaction(r.db.QueryRow(selectTransaction+`WHERE order_id = $1`, orderID))
}

// Transaksi satu tagihan.
func (r *Repo) Transactions(invoiceID string) ([]domain.Transaction, error) {
	return list(r.db, readTransaction, selectTransaction+`WHERE invoice_id = $1 ORDER BY transaction_date DESC`, invoiceID)
}

// Transaksi yang belum selesai.
func (r *Repo) PendingTransactions() ([]domain.Transaction, error) {
	return list(r.db, readTransaction, selectTransaction+`WHERE status = $1`, domain.Pending)
}

// ApplyStatus mengubah status transaksi dan tagihannya sekaligus.
func (r *Repo) ApplyStatus(orderID, status string, today time.Time) error {
	found, err := r.Transaction(orderID)
	if err != nil {
		return err
	}
	return r.inTx(func(tx *txn) error {
		// Urutan kunci selalu tagihan dulu, lalu transaksi.
		inv, err := readInvoice(tx.QueryRow(selectInvoice+`WHERE id = $1 FOR UPDATE`, found.InvoiceID))
		if err != nil {
			return err
		}
		t, err := readTransaction(tx.QueryRow(selectTransaction+`WHERE id = $1 FOR UPDATE`, found.ID))
		if err != nil {
			return err
		}
		// Uang yang sudah masuk hanya bisa berubah karena refund; kabar yang sama diabaikan.
		old := t.Status
		moneyIn := old == domain.Paid || old == domain.RefundNeeded
		if old == status || old == domain.Refunded || (moneyIn && status != domain.Refunded) {
			return nil
		}
		// Refund atas tagihan lunas membuka tagihan itu lagi.
		reopen := status == domain.Refunded && old == domain.Paid && inv.Status == domain.Paid
		closed := !reopen && (inv.Status == domain.Paid || inv.Status == domain.Void)
		if closed && status == domain.Paid {
			status = domain.RefundNeeded // tidak ikut dihitung di total lunas
		}
		if err := exec(tx, `UPDATE transactions SET status = $1 WHERE id = $2`, status, t.ID); err != nil {
			return err
		}
		if err := record(tx, "transaction", t.ID, status); err != nil {
			return err
		}
		if closed {
			if status == domain.RefundNeeded {
				log.Printf("PERLU REFUND MANUAL: %s dibayar padahal tagihan %s %s", orderID, inv.ID, inv.Status)
			}
			return nil
		}
		if status == domain.Refunded && old == domain.RefundNeeded {
			return nil // yang dikembalikan pembayaran ganda, tagihan tidak berubah
		}
		next := status
		if status == domain.Expired || status == domain.Failed || status == domain.Refunded {
			// Jangan ubah tagihan kalau ada transaksi lain yang masih berjalan.
			var others int
			err := tx.QueryRow(`SELECT COUNT(*) FROM transactions WHERE invoice_id = $1 AND status = $2`, inv.ID, domain.Pending).Scan(&others)
			if err != nil || others > 0 {
				return err
			}
			next = domain.Unpaid
			if inv.DueDate.Format(time.DateOnly) < today.Format(time.DateOnly) {
				next = domain.Overdue
			}
		}
		if next == inv.Status {
			return nil
		}
		return setInvoice(tx, inv.ID, next)
	})
}

// Transaksi pada rentang tanggal.
func (r *Repo) Report(from, to time.Time, status string) ([]domain.Transaction, error) {
	return list(r.db, readTransaction, selectTransaction+`WHERE transaction_date >= $1 AND transaction_date < $2 AND ($3::text = '' OR status = $4) ORDER BY transaction_date`,
		from, to.AddDate(0, 0, 1), status, status)
}
