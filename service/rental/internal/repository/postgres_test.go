package repository

import (
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	"service-rental/internal/domain"
)

var day = time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

// ID tiruan berbentuk UUID.
const (
	cid = "77777777-7777-4777-8777-777777777777" // kontrak
	iid = "33333333-3333-4333-8333-333333333333" // tagihan
	tid = "55555555-5555-4555-8555-555555555555" // transaksi
	uid = "99999999-9999-4999-8999-999999999999" // pengguna
)

// setup membuat repository dengan database tiruan.
func setup(t *testing.T) (*Repo, sqlmock.Sqlmock) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return &Repo{db: db}, m
}

// Baris kontrak tiruan.
func contractRows(status string) *sqlmock.Rows {
	return sqlmock.NewRows(make([]string, 13)).AddRow(cid, "inq", "rs", 500, domain.Monthly, 3, day, day, status, true, false, day,
		[]byte(`[{"equipment_id":"alat","quantity":2}]`))
}

// Baris tagihan tiruan.
func invoiceRows(status string) *sqlmock.Rows {
	return sqlmock.NewRows(make([]string, 6)).AddRow(iid, cid, 1, 1000, day, status)
}

// Baris transaksi tiruan.
func txRows(status string) *sqlmock.Rows {
	return sqlmock.NewRows(make([]string, 9)).AddRow(tid, iid, "INV-3-1", "sewa", 1000, uid, day, status, "url")
}

// Hasil perintah berhasil.
func ok() driver.Result { return sqlmock.NewResult(1, 1) }

// Hasil INSERT ... RETURNING id.
func newID(id string) *sqlmock.Rows { return sqlmock.NewRows([]string{"id"}).AddRow(id) }

// Gagalkan tes jika error tidak sesuai.
func want(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("err = %v, seharusnya %v", err, target)
	}
}

// Query baca data.
func TestReads(t *testing.T) {
	r, m := setup(t)
	m.ExpectQuery("FROM contracts").WillReturnRows(contractRows(domain.Draft))
	m.ExpectQuery("FROM contracts").WillReturnRows(contractRows(domain.Draft))
	m.ExpectQuery("FROM contracts").WillReturnRows(contractRows(domain.Completed))
	m.ExpectQuery("FROM invoices").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectQuery("FROM invoices").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectQuery("FROM invoices").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectQuery("FROM invoices").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectQuery("FROM transactions").WillReturnRows(txRows(domain.Paid))
	m.ExpectQuery("FROM transactions").WillReturnRows(txRows(domain.Paid))
	m.ExpectQuery("FROM transactions").WillReturnRows(txRows(domain.Pending))
	m.ExpectQuery("FROM transactions").WillReturnRows(txRows(domain.Paid))

	_, e1 := r.Contract(cid)
	_, e2 := r.Contracts(uid, 1, 20)
	_, e3 := r.Unreleased()
	_, e4 := r.Invoice(iid)
	_, e5 := r.Invoices(cid)
	_, e6 := r.InvoicesByStatus("", 1, 20)
	_, e7 := r.DueBetween(day, day)
	_, e8 := r.Transaction("INV-3-1")
	_, e9 := r.Transactions(iid)
	_, e10 := r.PendingTransactions()
	_, e11 := r.Report(day, day, "")
	want(t, errors.Join(e1, e2, e3, e4, e5, e6, e7, e8, e9, e10, e11), nil)

	m.ExpectQuery("FROM contracts").WillReturnRows(sqlmock.NewRows(make([]string, 13)))
	_, err := r.Contract(cid)
	want(t, err, domain.ErrNotFound)
}

// Query ubah data.
func TestSimpleWrites(t *testing.T) {
	r, m := setup(t)
	history := func() { m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok()) }
	m.ExpectExec("DELETE FROM contracts").WillReturnResult(ok())
	m.ExpectBegin()
	m.ExpectQuery("INSERT INTO contracts").WillReturnRows(newID(cid))
	m.ExpectExec("INSERT INTO contract_items").WillReturnResult(ok())
	history()
	m.ExpectCommit()
	m.ExpectExec("DELETE FROM contracts").WillReturnResult(ok())
	m.ExpectBegin()
	m.ExpectExec("UPDATE contracts SET status").WillReturnResult(ok())
	history()
	m.ExpectCommit()
	m.ExpectExec("UPDATE contracts SET stock_released").WillReturnResult(ok())
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectExec("UPDATE invoices").WillReturnResult(ok())
	history()
	m.ExpectCommit()
	m.ExpectExec("UPDATE transactions SET payment_url").WillReturnResult(ok())
	m.ExpectBegin()
	m.ExpectExec("UPDATE contracts SET status").WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectRollback()

	c := domain.Contract{InquiryID: uid, Items: []domain.Item{{EquipmentID: uid, Quantity: 1}}}
	want(t, r.CreateContract(&c), nil)
	if c.ID != cid {
		t.Fatal(c.ID)
	}
	want(t, r.DeleteContract(cid), nil)
	want(t, r.ChangeStatus(cid, domain.Draft, domain.Active), nil)
	want(t, r.SetReleased(cid), nil)
	n, err := r.MarkOverdue(day)
	want(t, err, nil)
	if n != 1 {
		t.Fatal(n)
	}
	want(t, r.SetPaymentURL("INV-3-1", "url"), nil)
	want(t, r.ChangeStatus(cid, domain.Draft, domain.Active), domain.ErrConflict)
}

// Kontrak ganda.
func TestDuplicateContract(t *testing.T) {
	r, m := setup(t)
	m.ExpectExec("DELETE FROM contracts").WillReturnResult(ok())
	m.ExpectBegin()
	m.ExpectQuery("INSERT INTO contracts").WillReturnError(&pq.Error{Code: "23505"})
	m.ExpectRollback()
	want(t, r.CreateContract(&domain.Contract{}), domain.ErrConflict)
}

// Simpan tagihan dan perpanjang.
func TestSaveAndRenew(t *testing.T) {
	r, m := setup(t)
	m.ExpectBegin()
	m.ExpectQuery("INSERT INTO invoices").WillReturnRows(newID(iid))
	m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
	m.ExpectExec("UPDATE contracts SET stock_reserved").WillReturnResult(ok())
	m.ExpectCommit()
	m.ExpectBegin()
	m.ExpectExec("UPDATE contracts SET duration").WillReturnResult(ok())
	m.ExpectQuery("INSERT INTO invoices").WillReturnRows(newID(iid))
	m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
	m.ExpectCommit()
	m.ExpectBegin()
	m.ExpectExec("UPDATE contracts SET duration").WillReturnResult(sqlmock.NewResult(0, 0))
	m.ExpectRollback()

	invoices := []domain.Invoice{{ContractID: cid, Sequence: 1}}
	want(t, r.SaveReserved(cid, invoices), nil)
	want(t, r.Renew(cid, 3, 4, 100, day, invoices), nil)
	want(t, r.Renew(cid, 3, 4, 100, day, invoices), domain.ErrConflict)
}

// Akhiri kontrak dan batalkan aktivasi.
func TestCloseAndUndo(t *testing.T) {
	r, m := setup(t)
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(contractRows(domain.Draft))
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectQuery("due_date").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectExec("UPDATE invoices").WillReturnResult(ok())
	m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
	m.ExpectExec("UPDATE contracts").WillReturnResult(ok())
	m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
	m.ExpectCommit()
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(contractRows(domain.Active))
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Paid))
	m.ExpectRollback()
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(contractRows(domain.Active))
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectExec("UPDATE contracts").WillReturnResult(ok())
	m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
	m.ExpectCommit()
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(contractRows(domain.Completed))
	m.ExpectRollback()

	// Hentikan ditolak kalau tagihan mendatang sedang dibayar.
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(contractRows(domain.Active))
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Pending))
	m.ExpectRollback()

	want(t, r.CloseContract(cid, domain.Draft, domain.Cancelled, day), nil)
	want(t, r.UndoActivate(cid), domain.ErrConflict)
	want(t, r.UndoActivate(cid), nil)
	want(t, r.CloseContract(cid, domain.Active, domain.Completed, time.Time{}), domain.ErrConflict)
	want(t, r.CloseContract(cid, domain.Active, domain.Terminated, day), domain.ErrConflict)
}

// Mulai pembayaran.
func TestStartPayment(t *testing.T) {
	r, m := setup(t)
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Unpaid))
	m.ExpectQuery("INSERT INTO transactions").WillReturnRows(newID(tid))
	m.ExpectExec("INSERT INTO transaction_histories").WillReturnResult(ok())
	m.ExpectExec("UPDATE invoices").WillReturnResult(ok())
	m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
	m.ExpectCommit()
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Pending))
	m.ExpectQuery("FROM transactions").WillReturnRows(txRows(domain.Pending))
	m.ExpectCommit()
	m.ExpectBegin()
	m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(domain.Paid))
	m.ExpectRollback()

	tx := domain.Transaction{InvoiceID: iid, Status: domain.Pending}
	old, err := r.StartPayment(iid, &tx)
	want(t, err, nil)
	if old != nil || tx.ID != tid {
		t.Fatal(old, tx.ID)
	}
	old, err = r.StartPayment(iid, &tx)
	want(t, err, nil)
	if old == nil {
		t.Fatal("transaksi lama tidak dikembalikan")
	}
	_, err = r.StartPayment(iid, &tx)
	want(t, err, domain.ErrConflict)
}

// Perubahan status pembayaran.
func TestApplyStatus(t *testing.T) {
	cases := []struct {
		name, invoice, old, status string
		others                     int
		next                       string // status tagihan baru; kosong = tidak diubah
	}{
		{"lunas", domain.Pending, domain.Pending, domain.Paid, 0, domain.Paid},
		{"hangus", domain.Pending, domain.Pending, domain.Expired, 0, domain.Unpaid},
		{"gagal tapi ada transaksi lain", domain.Pending, domain.Pending, domain.Failed, 1, ""},
		{"PAID tidak turun", domain.Paid, domain.Paid, domain.Expired, 0, ""},
		{"bayar tagihan batal", domain.Void, domain.Pending, domain.Paid, 0, ""},
		{"bayar dua kali", domain.Paid, domain.Expired, domain.Paid, 0, ""},
		{"webhook refund dobel", domain.Paid, domain.RefundNeeded, domain.Paid, 0, ""},
		{"refund tagihan lunas", domain.Paid, domain.Paid, domain.Refunded, 0, domain.Unpaid},
		{"refund pembayaran ganda", domain.Paid, domain.RefundNeeded, domain.Refunded, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, m := setup(t)
			m.ExpectQuery("FROM transactions").WillReturnRows(txRows(tc.old))
			m.ExpectBegin()
			m.ExpectQuery("FOR UPDATE").WillReturnRows(invoiceRows(tc.invoice))
			m.ExpectQuery("FOR UPDATE").WillReturnRows(txRows(tc.old))
			moneyIn := tc.old == domain.Paid || tc.old == domain.RefundNeeded
			final := moneyIn && tc.status != domain.Refunded
			if !final {
				saved := tc.status
				if tc.status == domain.Paid && (tc.invoice == domain.Paid || tc.invoice == domain.Void) {
					saved = domain.RefundNeeded
				}
				m.ExpectExec("UPDATE transactions").WithArgs(saved, tid).WillReturnResult(ok())
				m.ExpectExec("INSERT INTO transaction_histories").WillReturnResult(ok())
			}
			if !final && (tc.status == domain.Expired || tc.status == domain.Failed ||
				tc.status == domain.Refunded && tc.old == domain.Paid) {
				m.ExpectQuery("SELECT COUNT").WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(tc.others))
			}
			if tc.next != "" {
				m.ExpectExec("UPDATE invoices").WithArgs(tc.next, iid).WillReturnResult(ok())
				m.ExpectExec("INSERT INTO (contract|invoice)_histories").WillReturnResult(ok())
			}
			m.ExpectCommit()
			want(t, r.ApplyStatus("INV-3-1", tc.status, day), nil)
		})
	}
}

// Pengingat, telat kembali, dan refund.
func TestReminderLateRefund(t *testing.T) {
	r, m := setup(t)
	m.ExpectExec("INSERT INTO reminders").WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec("DELETE FROM reminders").WillReturnResult(ok())
	m.ExpectQuery("FROM contracts").WillReturnRows(contractRows(domain.Active))
	m.ExpectBegin()
	m.ExpectExec("UPDATE transactions").WillReturnResult(ok())
	m.ExpectExec("INSERT INTO transaction_histories").WillReturnResult(ok())
	m.ExpectCommit()

	first, e1 := r.ClaimReminder(iid)
	e2 := r.UnclaimReminder(iid)
	_, e3 := r.LateReturns(day)
	e4 := r.MarkRefunded(tid)
	want(t, errors.Join(e1, e2, e3, e4), nil)
	if !first {
		t.Fatal("harusnya pengingat pertama")
	}
}

// Daftar kontrak lewat batas bayar.
func TestExpiredDrafts(t *testing.T) {
	r, m := setup(t)
	m.ExpectQuery("contract_histories").WillReturnRows(contractRows(domain.Draft))
	list, err := r.ExpiredDrafts(day)
	want(t, err, nil)
	if len(list) != 1 {
		t.Fatal(list)
	}
}

// Pelaku ikut tercatat di riwayat, dan isi webhook disimpan.
func TestActorAndWebhookLog(t *testing.T) {
	r, m := setup(t)
	m.ExpectExec("INSERT INTO webhook_logs").WillReturnResult(ok())
	m.ExpectBegin()
	m.ExpectExec("UPDATE contracts").WillReturnResult(ok())
	m.ExpectExec("INSERT INTO contract_histories").
		WithArgs(cid, domain.Active, uid, "USER", sqlmock.AnyArg()).WillReturnResult(ok())
	m.ExpectCommit()

	want(t, r.LogWebhook(tid, "{}"), nil)
	want(t, r.As(domain.Actor{ID: uid, Source: "USER"}).ChangeStatus(cid, domain.Draft, domain.Active), nil)
}
