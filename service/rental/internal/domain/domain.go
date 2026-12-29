package domain

import (
	"errors"
	"regexp"
	"time"
)

// Peran pengguna dari isi token (dibuat oleh layanan Akun).
const (
	RoleHospital = "HOSPITAL"
	RoleStaff    = "VENDOR_STAFF"
	RoleAdmin    = "VENDOR_ADMIN"
)

// Status kontrak.
const (
	Draft      = "DRAFT"
	Active     = "ACTIVE"
	Completed  = "COMPLETED"
	Cancelled  = "CANCELLED"
	Terminated = "TERMINATED"
)

// Status tagihan dan transaksi.
const (
	Unpaid  = "UNPAID"
	Pending = "PENDING"
	Paid    = "PAID"
	Overdue = "OVERDUE"
	Void    = "VOID"
	Expired = "EXPIRED"
	Failed  = "FAILED"

	RefundNeeded = "REFUND_NEEDED" // uang masuk ke tagihan yang sudah lunas atau batal
	Refunded     = "REFUNDED"      // uang sudah dikembalikan
)

const (
	Monthly = "MONTHLY"
	Yearly  = "YEARLY"
)

var (
	ErrNotFound  = errors.New("data tidak ditemukan")
	ErrForbidden = errors.New("tidak boleh mengakses data ini")
	ErrConflict  = errors.New("aksi tidak bisa dilakukan pada status sekarang")
	ErrInvalid   = errors.New("data yang dikirim tidak valid")
	ErrUpstream  = errors.New("layanan lain sedang bermasalah, coba lagi")
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ValidID memeriksa apakah sebuah ID berbentuk UUID.
func ValidID(id string) bool { return uuidPattern.MatchString(id) }

// Short mengambil 8 karakter awal UUID, untuk nama dan nomor yang pendek.
func Short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// Item adalah satu jenis alat yang disewa.
type Item struct {
	EquipmentID  string `json:"equipment_id"`
	Quantity     int    `json:"quantity"`
	BillingCycle string `json:"billing_cycle,omitempty"` // hanya dari inquiry
	Duration     int    `json:"duration,omitempty"`      // hanya dari inquiry
}

type Contract struct {
	ID            string    `json:"id"`
	InquiryID     string    `json:"inquiry_id"`
	HospitalID    string    `json:"hospital_id"`
	Items         []Item    `json:"items"`
	Price         int64     `json:"price"` // total harga paket selama sewa (rupiah)
	Period        string    `json:"period"`
	Duration      int       `json:"duration"` // jumlah bulan atau tahun
	StartDate     time.Time `json:"start_date"`
	EndDate       time.Time `json:"end_date"`
	Status        string    `json:"status"`
	StockReserved bool      `json:"stock_reserved"`
	StockReleased bool      `json:"stock_released"`
	CreatedAt     time.Time `json:"created_at"`
}

// Months adalah lama sewa dalam bulan, sama dengan jumlah tagihan.
func (c Contract) Months() int {
	if c.Period == Yearly {
		return c.Duration * 12
	}
	return c.Duration
}

type Invoice struct {
	ID         string    `json:"id"`
	ContractID string    `json:"contract_id"`
	Sequence   int       `json:"sequence"`
	Amount     int64     `json:"amount"`
	DueDate    time.Time `json:"due_date"`
	Status     string    `json:"status"`
}

type Transaction struct {
	ID              string    `json:"id"`
	InvoiceID       string    `json:"invoice_id"`
	OrderID         string    `json:"order_id"`
	Name            string    `json:"name"`
	Amount          int64     `json:"amount"`
	UserID          string    `json:"user_id"`
	TransactionDate time.Time `json:"transaction_date"`
	Status          string    `json:"status"`
	PaymentURL      string    `json:"payment_url"`
}

type TransactionHistory struct {
	ID            string    `json:"id"`
	TransactionID string    `json:"transaction_id"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// User adalah pemanggil API.
type User struct {
	ID         string
	Role       string
	HospitalID string
}

// CanSee: rumah sakit hanya boleh melihat miliknya, vendor boleh semua.
func (u User) CanSee(hospitalID string) bool {
	return u.Role != RoleHospital || u.HospitalID == hospitalID
}

// Inquiry adalah data yang diminta dari layanan Tawar.
type Inquiry struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	HospitalID  string `json:"hospital_id"`
	AgreedPrice int64  `json:"agreed_price"` // total harga semua alat selama sewa
	Items       []Item `json:"items"`
}

// Actor adalah pelaku perubahan status, dicatat di riwayat.
type Actor struct {
	ID     string // kosong = bukan pengguna
	Source string // USER, WEBHOOK, atau JOB
}

type Repository interface {
	As(a Actor) Repository
	LogWebhook(transactionID string, payload string) error
	CreateContract(c *Contract) error
	DeleteContract(id string) error
	SaveReserved(id string, invoices []Invoice) error
	Contract(id string) (Contract, error)
	Contracts(hospitalID string, page, limit int) ([]Contract, error)
	ChangeStatus(id string, from, to string) error
	CloseContract(id string, from, to string, voidAfter time.Time) error
	UndoActivate(id string) error
	Renew(id string, oldDuration, newDuration int, price int64, end time.Time, invoices []Invoice) error
	SetReleased(id string) error
	Unreleased() ([]Contract, error)
	ExpiredDrafts(before time.Time) ([]Contract, error)
	StuckDrafts(before time.Time) ([]Contract, error)

	Invoice(id string) (Invoice, error)
	Invoices(contractID string) ([]Invoice, error)
	InvoicesByStatus(status string, page, limit int) ([]Invoice, error)
	DueBetween(from, to time.Time) ([]Invoice, error)
	ClaimReminder(invoiceID string) (bool, error)
	UnclaimReminder(invoiceID string) error
	LateReturns(today time.Time) ([]Contract, error)
	MarkRefunded(transactionID string) error
	MarkOverdue(today time.Time) (int64, error)

	StartPayment(invoiceID string, t *Transaction) (existing *Transaction, err error)
	SetPaymentURL(orderID, url string) error
	Transaction(orderID string) (Transaction, error)
	Transactions(invoiceID string) ([]Transaction, error)
	PendingTransactions() ([]Transaction, error)
	ApplyStatus(orderID, status string, today time.Time) error
	Report(from, to time.Time, status string) ([]Transaction, error)
}

type Inquiries interface {
	Get(id string) (Inquiry, error)
}

// Equipment: reserve dan release harus aman dipanggil dua kali dengan contract_id yang sama.
type Equipment interface {
	Reserve(contractID, equipmentID string, qty int) error
	Release(contractID, equipmentID string, qty int) error
}

type Gateway interface {
	CreateLink(orderID string, amount int64) (string, error)
	Status(orderID string) (status string, amount int64, err error)
	ValidSignature(orderID, statusCode, grossAmount, signature string) bool
}

type Notifier interface {
	DueSoon(hospitalID string, inv Invoice) error
}
