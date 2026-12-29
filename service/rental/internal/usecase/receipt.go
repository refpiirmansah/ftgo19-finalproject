package usecase

import "service-rental/internal/domain"

// Receipt adalah isi struk untuk tagihan yang sudah lunas.
type Receipt struct {
	Contract    domain.Contract
	Invoice     domain.Invoice
	Transaction domain.Transaction
}

// Receipt hanya tersedia untuk tagihan PAID. RS hanya bisa membuka struk miliknya.
func (s *Service) Receipt(u domain.User, invoiceID string) (r Receipt, err error) {
	if r.Invoice, err = s.invoiceFor(u, invoiceID); err != nil {
		return r, err
	}
	if r.Invoice.Status != domain.Paid {
		return r, domain.ErrConflict
	}
	if r.Contract, err = s.Get(u, r.Invoice.ContractID); err != nil {
		return r, err
	}
	list, err := s.Repo.Transactions(invoiceID)
	if err != nil {
		return r, err
	}
	// Satu tagihan bisa punya banyak transaksi, yang dipakai hanya yang lunas.
	for _, t := range list {
		if t.Status == domain.Paid {
			r.Transaction = t
			return r, nil
		}
	}
	return r, domain.ErrNotFound
}
