package usecase

import (
	"errors"
	"testing"
	"time"

	"service-rental/internal/domain"
	"service-rental/internal/mock"
)

var (
	now      = time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	boom     = errors.New("rusak")
	owner    = domain.User{ID: uidOwner, Role: domain.RoleHospital, HospitalID: rs1}
	stranger = domain.User{ID: uidOther, Role: domain.RoleHospital, HospitalID: rs2}
)

// ID tiruan berbentuk UUID.
const (
	uidOwner = "33333333-3333-4333-8333-333333333333"
	uidOther = "99999999-9999-4999-8999-999999999999"
	rs1      = "11111111-1111-4111-8111-111111111111"
	rs2      = "12121212-1212-4121-8121-121212121212"
	alat     = "22222222-2222-4222-8222-222222222222"
	inq      = "66666666-6666-4666-8666-666666666666"
	kontrak  = mock.ContractID
	tagihan  = "88888888-8888-4888-8888-888888888888"
)

// setup membuat service dengan semua tiruan.
func setup() (*Service, *mock.Repo, *mock.Gateway, *mock.Other) {
	repo := &mock.Repo{Fail: map[string]error{},
		ContractData: domain.Contract{ID: kontrak, HospitalID: rs1, Items: []domain.Item{{EquipmentID: alat, Quantity: 2}}, Price: 3000000, Period: domain.Monthly,
			Duration: 3, StartDate: now, EndDate: now.AddDate(0, 3, 0), Status: domain.Active, StockReserved: true},
		InvoiceData: domain.Invoice{ID: tagihan, ContractID: kontrak, Sequence: 1, Amount: 1000},
	}
	gateway := &mock.Gateway{Valid: true, Amount: 1000}
	other := &mock.Other{Inquiry: domain.Inquiry{ID: inq, Status: "DEAL", HospitalID: rs1, AgreedPrice: 3000000,
		Items: []domain.Item{{EquipmentID: alat, Quantity: 2, BillingCycle: domain.Monthly, Duration: 3}}}}
	s := &Service{Repo: repo, Inquiries: other, Equipment: other, Gateway: gateway, Notifier: other,
		Now: func() time.Time { return now }}
	return s, repo, gateway, other
}

// Gagalkan tes jika error tidak sesuai.
func want(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("err = %v, seharusnya %v", err, target)
	}
}

// Kontrak baru menghasilkan tagihan yang benar.
func TestCreate(t *testing.T) {
	s, repo, _, _ := setup()
	c, err := s.Create(inq, now)
	want(t, err, nil)
	if c.ID != kontrak || len(repo.Saved) != 3 || repo.Saved[0].Amount != 1000000 {
		t.Fatalf("c=%+v tagihan=%+v", c, repo.Saved)
	}
	// 31 Januari + 1 bulan harus 28 Februari, bukan 3 Maret.
	if got := repo.Saved[1].DueDate.Format(time.DateOnly); got != "2026-02-28" {
		t.Errorf("jatuh tempo ke-2 = %s", got)
	}
}

// Jatuh tempo kontrak tahunan.
func TestCreateYearly(t *testing.T) {
	s, repo, _, other := setup()
	other.Inquiry.Items[0].BillingCycle, other.Inquiry.Items[0].Duration = domain.Yearly, 1
	other.Inquiry.AgreedPrice = 90000000
	_, err := s.Create(inq, now)
	want(t, err, nil)
	if len(repo.Saved) != 12 || repo.Saved[0].Amount != 7500000 {
		t.Fatalf("tagihan=%+v", repo.Saved)
	}
	if got := repo.Saved[1].DueDate.Format(time.DateOnly); got != "2026-02-28" {
		t.Errorf("jatuh tempo ke-2 = %s", got)
	}
}

// Banyak alat: sisa pembagian masuk tagihan terakhir, alat kembar digabung.
func TestCreateManyItems(t *testing.T) {
	s, repo, _, other := setup()
	first := other.Inquiry.Items[0]
	second := first
	second.EquipmentID = tagihan
	other.Inquiry.Items = []domain.Item{first, second, first}
	other.Inquiry.AgreedPrice = 1000000
	c, err := s.Create(inq, now)
	want(t, err, nil)
	if len(c.Items) != 2 || c.Items[0].Quantity != 4 || repo.Saved[0].Amount != 333333 || repo.Saved[2].Amount != 333334 {
		t.Fatalf("c=%+v tagihan=%+v", c, repo.Saved)
	}
}

// Stok alat kedua kurang: alat pertama harus dikembalikan.
func TestSecondItemOutOfStock(t *testing.T) {
	s, repo, _, other := setup()
	second := other.Inquiry.Items[0]
	second.EquipmentID = tagihan
	other.Inquiry.Items = append(other.Inquiry.Items, second)
	s.Equipment = &failSecond{Other: other}
	_, err := s.Create(inq, now)
	want(t, err, domain.ErrConflict)
	if other.Released != 1 || !repo.Called("DeleteContract") {
		t.Fatal(other.Released, repo.Calls)
	}
}

type failSecond struct {
	*mock.Other
	n int
}

func (f *failSecond) Reserve(string, string, int) error {
	if f.n++; f.n == 2 {
		return domain.ErrConflict
	}
	return nil
}

// Semua kegagalan saat membuat kontrak.
func TestCreateFails(t *testing.T) {
	cases := []struct {
		name  string
		set   func(*mock.Repo, *mock.Other)
		err   error
		clean string // method pembersihan yang harus dipanggil
	}{
		{"inquiry gagal diambil", func(_ *mock.Repo, o *mock.Other) { o.GetErr = boom }, boom, ""},
		{"belum DEAL", func(_ *mock.Repo, o *mock.Other) { o.Inquiry.Status = "NEGOTIATION" }, domain.ErrConflict, ""},
		{"ID bukan UUID", func(_ *mock.Repo, o *mock.Other) { o.Inquiry.HospitalID = "1" }, domain.ErrInvalid, ""},
		{"durasi alat beda", func(_ *mock.Repo, o *mock.Other) {
			o.Inquiry.Items = append(o.Inquiry.Items, domain.Item{EquipmentID: tagihan, Quantity: 1, BillingCycle: domain.Monthly, Duration: 6})
		}, domain.ErrInvalid, ""},
		{"belum ada harga", func(_ *mock.Repo, o *mock.Other) { o.Inquiry.AgreedPrice = 0 }, domain.ErrInvalid, ""},
		{"data aneh", func(_ *mock.Repo, o *mock.Other) { o.Inquiry.Items[0].Quantity = 0 }, domain.ErrInvalid, ""},
		{"kontrak ganda", func(r *mock.Repo, _ *mock.Other) { r.Fail["CreateContract"] = domain.ErrConflict }, domain.ErrConflict, ""},
		{"stok kurang", func(_ *mock.Repo, o *mock.Other) { o.ReserveErr = domain.ErrConflict }, domain.ErrConflict, "DeleteContract"},
		{"layanan alat mati", func(_ *mock.Repo, o *mock.Other) { o.ReserveErr = boom }, boom, "DeleteContract"},
		{"gagal simpan tagihan", func(r *mock.Repo, _ *mock.Other) { r.Fail["SaveReserved"] = boom }, boom, "DeleteContract"},
		{"release juga gagal", func(_ *mock.Repo, o *mock.Other) { o.ReserveErr, o.ReleaseErr = boom, boom }, boom, "ChangeStatus"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, repo, _, other := setup()
			tc.set(repo, other)
			_, err := s.Create(inq, now)
			want(t, err, tc.err)
			if tc.clean != "" && !repo.Called(tc.clean) {
				t.Errorf("%s tidak dipanggil: %v", tc.clean, repo.Calls)
			}
		})
	}
}

// RS lain tidak boleh mengakses.
func TestOwnership(t *testing.T) {
	s, _, _, _ := setup()
	_, err := s.Get(stranger, kontrak)
	want(t, err, domain.ErrForbidden)
	_, err = s.Invoices(stranger, kontrak)
	want(t, err, domain.ErrForbidden)
	_, err = s.PayLink(stranger, tagihan)
	want(t, err, domain.ErrForbidden)
	_, err = s.History(stranger, tagihan)
	want(t, err, domain.ErrForbidden)
	_, err = s.CheckStatus(stranger, tagihan)
	want(t, err, domain.ErrForbidden)
	_, err = s.Renew(stranger, kontrak, 1, "2026-05-01")
	want(t, err, domain.ErrForbidden)
	_, err = s.List(domain.User{Role: domain.RoleHospital}, 1, 10)
	want(t, err, domain.ErrForbidden)
}

// Membaca data.
func TestReadData(t *testing.T) {
	s, repo, _, _ := setup()
	_, err := s.Get(owner, kontrak)
	want(t, err, nil)
	_, err = s.List(owner, 1, 10)
	want(t, err, nil)
	_, err = s.Invoices(owner, kontrak)
	want(t, err, nil)
	_, err = s.History(owner, tagihan)
	want(t, err, nil)
	_, err = s.AllInvoices(domain.Overdue, 1, 10)
	want(t, err, nil)
	repo.Fail["Invoice"] = domain.ErrNotFound
	_, err = s.History(owner, tagihan)
	want(t, err, domain.ErrNotFound)
}

// Aktivasi dan pembatalannya.
func TestActivateAndUndo(t *testing.T) {
	s, repo, _, _ := setup()
	want(t, s.Activate(kontrak), nil)
	want(t, s.UndoActivate(kontrak), nil)

	repo.ContractData.StockReserved = false
	want(t, s.Activate(kontrak), domain.ErrConflict)

	repo.Fail["Contract"] = domain.ErrNotFound
	want(t, s.Activate(kontrak), domain.ErrNotFound)
}

// Selesai, batal, dan hentikan.
func TestClose(t *testing.T) {
	for _, to := range []string{domain.Completed, domain.Cancelled, domain.Terminated} {
		t.Run(to, func(t *testing.T) {
			s, repo, _, other := setup()
			want(t, s.Close(kontrak, to), nil)
			if other.Released != 1 || !repo.Called("SetReleased") {
				t.Fatal("stok tidak dilepas")
			}
		})
	}
}

// Stok gagal dikembalikan atau status salah.
func TestCloseFails(t *testing.T) {
	s, repo, _, other := setup()
	other.ReleaseErr = boom // status tetap berubah, stok diulang nanti
	want(t, s.Close(kontrak, domain.Completed), nil)
	if repo.Called("SetReleased") {
		t.Fatal("stok belum boleh ditandai lepas")
	}
	repo.Fail["CloseContract"] = domain.ErrConflict
	want(t, s.Close(kontrak, domain.Completed), domain.ErrConflict)
}

// Perpanjangan kontrak.
func TestRenew(t *testing.T) {
	s, repo, _, _ := setup()
	end := repo.ContractData.EndDate.Format(time.DateOnly)

	c, err := s.Renew(owner, kontrak, 2, end)
	want(t, err, nil)
	if c.Duration != 5 || len(repo.Saved) != 2 || repo.Saved[0].Sequence != 4 || repo.Saved[0].Amount != 1000000 || c.Price != 5000000 {
		t.Fatalf("c=%+v tagihan=%+v", c, repo.Saved)
	}
	_, err = s.Renew(owner, kontrak, 0, end)
	want(t, err, domain.ErrInvalid)
	_, err = s.Renew(owner, kontrak, 1, "2000-01-01")
	want(t, err, domain.ErrConflict)
}

// Semua kondisi link bayar.
func TestPayLink(t *testing.T) {
	old := func(url string, age time.Duration) *domain.Transaction {
		return &domain.Transaction{PaymentURL: url, TransactionDate: now.Add(-age)}
	}
	cases := []struct {
		name  string
		old   *domain.Transaction
		link  error
		err   error
		links int
	}{
		{"link baru", nil, nil, nil, 1},
		{"pakai link lama", old("https://bayar.test/lama", time.Hour), nil, nil, 0},
		{"masih diproses", old("", time.Second), nil, domain.ErrConflict, 0},
		{"percobaan lama gagal", old("", time.Hour), nil, domain.ErrUpstream, 0},
		{"midtrans mati", nil, boom, domain.ErrUpstream, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, repo, gateway, _ := setup()
			repo.Old, gateway.LinkErr = tc.old, tc.link
			_, err := s.PayLink(owner, tagihan)
			want(t, err, tc.err)
			if gateway.Links != tc.links {
				t.Errorf("links = %d", gateway.Links)
			}
		})
	}
}

// Semua kondisi notifikasi Midtrans.
func TestNotify(t *testing.T) {
	cases := []struct {
		name      string
		status    string
		amount    int64
		valid     bool
		statusErr error
		age       time.Duration
		applied   int
		err       error
	}{
		{"lunas", domain.Paid, 1000, true, nil, 0, 1, nil},
		{"tanda tangan palsu", domain.Paid, 1000, false, nil, 0, 0, domain.ErrForbidden},
		{"jumlah beda", domain.Paid, 1, true, nil, 0, 0, domain.ErrInvalid},
		{"masih pending", domain.Pending, 1000, true, nil, 0, 0, nil},
		{"belum pilih cara bayar", "", 0, true, domain.ErrNotFound, time.Hour, 0, nil},
		{"link hangus", "", 0, true, domain.ErrNotFound, 26 * time.Hour, 1, nil},
		{"midtrans mati", "", 0, true, boom, 0, 0, domain.ErrUpstream},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, repo, gateway, _ := setup()
			repo.TxData = domain.Transaction{Status: domain.Pending, Amount: 1000, TransactionDate: now.Add(-tc.age)}
			*gateway = mock.Gateway{StatusValue: tc.status, Amount: tc.amount, Valid: tc.valid, StatusErr: tc.statusErr}
			want(t, s.Notify(Notification{OrderID: "INV-3-1"}), tc.err)
			if len(repo.Applied) != tc.applied {
				t.Errorf("applied = %v", repo.Applied)
			}
		})
	}
}

// Tombol cek status.
func TestCheckStatus(t *testing.T) {
	s, repo, gateway, _ := setup()
	repo.TxList = []domain.Transaction{{Status: domain.Pending, Amount: 1000}}
	gateway.StatusValue = domain.Paid
	_, err := s.CheckStatus(owner, tagihan)
	want(t, err, nil)
	if len(repo.Applied) != 1 || repo.Applied[0] != domain.Paid {
		t.Fatalf("applied = %v", repo.Applied)
	}
	gateway.StatusErr = boom
	_, err = s.CheckStatus(owner, tagihan)
	want(t, err, domain.ErrUpstream)
}

// Total laporan.
func TestReport(t *testing.T) {
	s, repo, _, _ := setup()
	repo.TxList = []domain.Transaction{{Amount: 100, Status: domain.Paid}, {Amount: 50, Status: domain.Failed}}
	r, err := s.Report(now, now, "")
	want(t, err, nil)
	if r.TotalPaid != 100 || r.Count != 2 {
		t.Fatalf("%+v", r)
	}
}

// Tugas berkala.
func TestRunJobs(t *testing.T) {
	s, repo, gateway, other := setup()
	repo.TxList = []domain.Transaction{{Status: domain.Pending, Amount: 1000}}
	repo.Unfinished = []domain.Contract{{ID: kontrak, Items: []domain.Item{{EquipmentID: alat, Quantity: 1}}}}
	gateway.StatusValue = domain.Paid
	want(t, s.RunJobs(), nil)
	if len(repo.Applied) != 1 || other.Released != 1 {
		t.Fatalf("applied=%v released=%d", repo.Applied, other.Released)
	}
	repo.Fail["MarkOverdue"] = boom
	want(t, s.RunJobs(), boom)
}

// Kontrak setengah jadi dibatalkan dan stoknya dilepas.
func TestCancelStuck(t *testing.T) {
	s, repo, _, other := setup()
	repo.Stuck = []domain.Contract{{ID: kontrak, Items: []domain.Item{{EquipmentID: alat, Quantity: 1}}}}
	want(t, s.RunJobs(), nil)
	if other.Released != 1 || !repo.Called("CloseContract") || !repo.Called("SetReleased") {
		t.Fatal(other.Released, repo.Calls)
	}

	// Layanan alat mati: kontrak dibiarkan dulu, dicoba lagi nanti.
	s, repo, _, other = setup()
	repo.Stuck = []domain.Contract{{ID: kontrak, Items: []domain.Item{{EquipmentID: alat, Quantity: 1}}}}
	other.ReserveErr = boom
	want(t, s.RunJobs(), boom)
	if repo.Called("CloseContract") {
		t.Fatal("belum boleh dibatalkan")
	}

	// Stok habis: tidak ada yang dilepas, kontrak tetap dibatalkan.
	s, repo, _, other = setup()
	repo.Stuck = []domain.Contract{{ID: kontrak, Items: []domain.Item{{EquipmentID: alat, Quantity: 1}}}}
	other.ReserveErr = domain.ErrConflict
	want(t, s.RunJobs(), nil)
	if other.Released != 0 || !repo.Called("SetReleased") {
		t.Fatal(other.Released, repo.Calls)
	}
}

// Pengingat.
func TestRemind(t *testing.T) {
	s, repo, _, other := setup()
	repo.InvoiceList = []domain.Invoice{{Status: domain.Unpaid}, {Status: domain.Paid}}
	sent, err := s.Remind()
	want(t, err, nil)
	if sent != 1 || other.Sent != 1 {
		t.Fatalf("sent=%d", sent)
	}
	other.Err = boom
	_, err = s.Remind()
	want(t, err, boom)
	repo.Fail["DueBetween"] = boom
	_, err = s.Remind()
	want(t, err, boom)
}

// Pengingat tidak dikirim dua kali.
func TestRemindOnce(t *testing.T) {
	s, repo, _, other := setup()
	repo.InvoiceList = []domain.Invoice{{Status: domain.Unpaid}}
	repo.Reminded = true
	sent, err := s.Remind()
	want(t, err, nil)
	if sent != 0 || other.Sent != 0 {
		t.Fatalf("sent=%d", sent)
	}
}

// Penunggak tidak boleh memperpanjang.
func TestRenewWithDebt(t *testing.T) {
	s, repo, _, _ := setup()
	repo.InvoiceList = []domain.Invoice{{Status: domain.Overdue, DueDate: now.AddDate(0, -1, 0)}}
	_, err := s.Renew(owner, kontrak, 1, repo.ContractData.EndDate.Format(time.DateOnly))
	want(t, err, domain.ErrConflict)
}

// Aktivasi dengan syarat tagihan pertama lunas.
func TestRequirePayment(t *testing.T) {
	s, repo, _, _ := setup()
	s.RequirePayment = true
	repo.InvoiceList = []domain.Invoice{{Status: domain.Unpaid}}
	want(t, s.Activate(kontrak), domain.ErrConflict)
	repo.InvoiceList[0].Status = domain.Paid
	want(t, s.Activate(kontrak), nil)
}

// Daftar telat kembali dan tandai refund.
func TestLateReturnsAndRefund(t *testing.T) {
	s, repo, _, _ := setup()
	list, err := s.LateReturns()
	want(t, err, nil)
	want(t, s.MarkRefunded(uidOwner), nil)
	if len(list) != 1 || !repo.Called("MarkRefunded") {
		t.Fatal(list, repo.Calls)
	}
}

// Kontrak lewat batas bayar dibatalkan; yang sedang dibayar dilewati.
func TestCancelUnpaid(t *testing.T) {
	s, repo, _, _ := setup()
	want(t, s.RunJobs(), nil)
	if repo.Called("ExpiredDrafts") {
		t.Fatal("tanpa batas waktu tidak boleh membatalkan")
	}
	s.PaymentDeadline = 24 * time.Hour
	want(t, s.RunJobs(), nil)
	if !repo.Called("CloseContract") {
		t.Fatal(repo.Calls)
	}
	repo.Fail["CloseContract"] = domain.ErrConflict
	want(t, s.RunJobs(), nil)
	boom := errors.New("boom")
	repo.Fail["CloseContract"] = boom
	want(t, s.RunJobs(), boom)
	repo.Fail["ExpiredDrafts"] = boom
	want(t, s.RunJobs(), boom)
}

// As tidak mengubah Service asli.
func TestAs(t *testing.T) {
	s, repo, _, _ := setup()
	c := s.As(domain.Actor{ID: uidOther, Source: "USER"})
	if c == s || repo.By.ID != uidOther {
		t.Fatal(repo.By)
	}
}

// Alat tidak ada: tidak perlu dilepas, kontrak langsung dihapus.
func TestCreateUnknownEquipment(t *testing.T) {
	s, repo, _, other := setup()
	other.ReserveErr = domain.ErrNotFound
	_, err := s.Create(inq, now)
	want(t, err, domain.ErrNotFound)
	if other.Released != 0 || !repo.Called("DeleteContract") {
		t.Fatal(other.Released, repo.Calls)
	}
}
