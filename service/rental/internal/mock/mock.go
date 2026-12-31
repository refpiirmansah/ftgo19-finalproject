package mock

import (
	"time"

	"service-rental/internal/domain"
)

// ContractID adalah ID kontrak baru dari repository tiruan.
const ContractID = "77777777-7777-4777-8777-777777777777"

// Repo tiruan. Fail["NamaMethod"] membuat method itu mengembalikan error.
type Repo struct {
	ContractData domain.Contract
	InvoiceData  domain.Invoice
	TxData       domain.Transaction
	TxList       []domain.Transaction
	InvoiceList  []domain.Invoice
	Unfinished   []domain.Contract
	Stuck        []domain.Contract
	Old          *domain.Transaction
	Fail         map[string]error
	Reminded     bool
	By           domain.Actor
	Payload      string
	Calls        []string
	Applied      []string
	Saved        []domain.Invoice
}

// Catat method yang dipanggil.
func (r *Repo) call(name string) error {
	r.Calls = append(r.Calls, name)
	return r.Fail[name]
}

// Called memeriksa apakah sebuah method pernah dipanggil.
func (r *Repo) Called(name string) bool {
	for _, c := range r.Calls {
		if c == name {
			return true
		}
	}
	return false
}

// Tiruan semua method repository.
func (r *Repo) As(a domain.Actor) domain.Repository { r.By = a; return r }
func (r *Repo) LogWebhook(_, p string) error {
	r.Payload = p
	return r.call("LogWebhook")
}
func (r *Repo) CreateContract(c *domain.Contract) error {
	c.ID = ContractID
	return r.call("CreateContract")
}
func (r *Repo) DeleteContract(string) error { return r.call("DeleteContract") }
func (r *Repo) SaveReserved(_ string, i []domain.Invoice) error {
	r.Saved = i
	return r.call("SaveReserved")
}
func (r *Repo) Contract(string) (domain.Contract, error) { return r.ContractData, r.call("Contract") }
func (r *Repo) Contracts(string, int, int) ([]domain.Contract, error) {
	return []domain.Contract{r.ContractData}, r.call("Contracts")
}
func (r *Repo) ChangeStatus(string, string, string) error { return r.call("ChangeStatus") }
func (r *Repo) CloseContract(string, string, string, time.Time) error {
	return r.call("CloseContract")
}
func (r *Repo) UndoActivate(string) error { return r.call("UndoActivate") }
func (r *Repo) Renew(_ string, _, _ int, _ int64, _ time.Time, i []domain.Invoice) error {
	r.Saved = i
	return r.call("Renew")
}
func (r *Repo) SetReleased(string) error { return r.call("SetReleased") }
func (r *Repo) Unreleased() ([]domain.Contract, error) {
	return r.Unfinished, r.call("Unreleased")
}
func (r *Repo) Invoice(string) (domain.Invoice, error) { return r.InvoiceData, r.call("Invoice") }
func (r *Repo) Invoices(string) ([]domain.Invoice, error) {
	return r.InvoiceList, r.call("Invoices")
}
func (r *Repo) InvoicesByStatus(string, int, int) ([]domain.Invoice, error) {
	return r.InvoiceList, r.call("InvoicesByStatus")
}
func (r *Repo) DueBetween(time.Time, time.Time) ([]domain.Invoice, error) {
	return r.InvoiceList, r.call("DueBetween")
}
func (r *Repo) ClaimReminder(string) (bool, error) { return !r.Reminded, r.call("ClaimReminder") }
func (r *Repo) UnclaimReminder(string) error       { return r.call("UnclaimReminder") }
func (r *Repo) LateReturns(time.Time) ([]domain.Contract, error) {
	return []domain.Contract{r.ContractData}, r.call("LateReturns")
}
func (r *Repo) ExpiredDrafts(time.Time) ([]domain.Contract, error) {
	return []domain.Contract{r.ContractData}, r.call("ExpiredDrafts")
}
func (r *Repo) StuckDrafts(time.Time) ([]domain.Contract, error) {
	return r.Stuck, r.call("StuckDrafts")
}
func (r *Repo) MarkRefunded(string) error            { return r.call("MarkRefunded") }
func (r *Repo) MarkOverdue(time.Time) (int64, error) { return 0, r.call("MarkOverdue") }
func (r *Repo) StartPayment(string, *domain.Transaction) (*domain.Transaction, error) {
	return r.Old, r.call("StartPayment")
}
func (r *Repo) SetPaymentURL(string, string) error { return r.call("SetPaymentURL") }
func (r *Repo) Transaction(string) (domain.Transaction, error) {
	return r.TxData, r.call("Transaction")
}
func (r *Repo) Transactions(string) ([]domain.Transaction, error) {
	return r.TxList, r.call("Transactions")
}
func (r *Repo) PendingTransactions() ([]domain.Transaction, error) {
	return r.TxList, r.call("PendingTransactions")
}
func (r *Repo) ApplyStatus(_, status string, _ time.Time) error {
	r.Applied = append(r.Applied, status)
	return r.call("ApplyStatus")
}
func (r *Repo) Report(time.Time, time.Time, string) ([]domain.Transaction, error) {
	return r.TxList, r.call("Report")
}

// Gateway tiruan pengganti Midtrans.
type Gateway struct {
	StatusValue        string
	Amount             int64
	Valid              bool
	LinkErr, StatusErr error
	Links              int
}

// Tiruan method Midtrans.
func (g *Gateway) CreateLink(string, int64) (string, error) {
	g.Links++
	return "https://bayar.test/baru", g.LinkErr
}
func (g *Gateway) Status(string) (string, int64, error) {
	return g.StatusValue, g.Amount, g.StatusErr
}
func (g *Gateway) ValidSignature(string, string, string, string) bool { return g.Valid }

// Other tiruan pengganti layanan Tawar, Alat, dan email.
type Other struct {
	Inquiry                             domain.Inquiry
	GetErr, ReserveErr, ReleaseErr, Err error
	Released, Sent                      int
}

// Tiruan method layanan lain.
func (o *Other) Get(string) (domain.Inquiry, error)   { return o.Inquiry, o.GetErr }
func (o *Other) Reserve(string, string, int) error    { return o.ReserveErr }
func (o *Other) Release(string, string, int) error    { o.Released++; return o.ReleaseErr }
func (o *Other) DueSoon(string, domain.Invoice) error { o.Sent++; return o.Err }
