package usecase

import (
	"context"
	"errors"
	"inquiry-service/internal/domain"
	"inquiry-service/internal/entity"
	"testing"
)

type fakeRepo struct {
	getByIDData  *entity.Inquiry
	getByIDErr   error
	savedInquiry *entity.Inquiry
	savedOffer   *entity.InquiryOffer
	updated      *entity.Inquiry
	emailLogs    []entity.EmailLog
}

func (f *fakeRepo) Create(ctx context.Context, inquiry *entity.Inquiry) error {
	f.savedInquiry = inquiry
	return nil
}

func (f *fakeRepo) GetAll(ctx context.Context, hospitalID string) ([]entity.Inquiry, error) {
	return nil, nil
}

func (f *fakeRepo) GetByID(ctx context.Context, id string) (*entity.Inquiry, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	return f.getByIDData, nil
}

func (f *fakeRepo) CreateOfferAndSetNegotiating(ctx context.Context, offer *entity.InquiryOffer) error {
	f.savedOffer = offer
	return nil
}

func (f *fakeRepo) UpdateStatus(ctx context.Context, inquiry *entity.Inquiry) error {
	f.updated = inquiry
	return nil
}

func (f *fakeRepo) CreateEmailLog(ctx context.Context, log *entity.EmailLog) error {
	f.emailLogs = append(f.emailLogs, *log)
	return nil
}

func (f *fakeRepo) GetEmailLogs(ctx context.Context, inquiryID string) ([]entity.EmailLog, error) {
	return f.emailLogs, nil
}

type fakeEquipmentClient struct {
	data *domain.EquipmentInfo
	err  error
}

func (f *fakeEquipmentClient) GetByID(ctx context.Context, equipmentID string) (*domain.EquipmentInfo, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.data, nil
}

type fakeEmailSender struct {
	sentTo []string
	err    error
}

func (f *fakeEmailSender) Send(to, subject, body string) error {
	f.sentTo = append(f.sentTo, to)
	return f.err
}

func TestCreate_Success(t *testing.T) {
	repo := &fakeRepo{}
	equip := &fakeEquipmentClient{
		data: &domain.EquipmentInfo{
			ID: "eq-1", Name: "Ventilator", MonthlyPrice: 4000000, AvailableStock: 5,
		},
	}
	email := &fakeEmailSender{}
	uc := NewInquiryUsecase(repo, equip, email, "vendor@alkesmed.local")

	user := domain.AuthUser{
		UserID: "u-1", Role: entity.RoleHospital, HospitalID: "h-1",
		HospitalName: "RS A", Email: "rsa@mail.com", IsVerified: true,
	}
	input := domain.CreateInquiryInput{
		Items: []domain.CreateInquiryItemInput{
			{EquipmentID: "eq-1", Quantity: 2, BillingCycle: entity.BillingMonthly, Duration: 9},
			{EquipmentID: "eq-1", Quantity: 1, BillingCycle: entity.BillingMonthly, Duration: 9},
		},
	}

	got, err := uc.Create(context.Background(), user, input)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got.Status != entity.StatusPending || len(got.Items) != 2 {
		t.Fatalf("unexpected inquiry: status=%s items=%d", got.Status, len(got.Items))
	}
	if len(email.sentTo) != 2 || len(repo.emailLogs) != 2 {
		t.Fatalf("expected 2 emails & 2 logs, got %d emails & %d logs", len(email.sentTo), len(repo.emailLogs))
	}
}

func TestCreate_Failures(t *testing.T) {
	user := domain.AuthUser{
		UserID: "u-1", Role: entity.RoleHospital, HospitalID: "h-1",
		HospitalName: "RS A", Email: "rsa@mail.com", IsVerified: true,
	}
	equip := &fakeEquipmentClient{
		data: &domain.EquipmentInfo{ID: "eq-1", MonthlyPrice: 4000000, AvailableStock: 1},
	}

	t.Run("hospital not verified", func(t *testing.T) {
		unverified := user
		unverified.IsVerified = false
		uc := NewInquiryUsecase(&fakeRepo{}, equip, &fakeEmailSender{}, "v@mail.com")
		_, err := uc.Create(context.Background(), unverified, domain.CreateInquiryInput{
			Items: []domain.CreateInquiryItemInput{
				{EquipmentID: "eq-1", Quantity: 1, BillingCycle: entity.BillingMonthly, Duration: 9},
			},
		})
		if !errors.Is(err, domain.ErrNotVerified) {
			t.Fatalf("expected ErrNotVerified, got %v", err)
		}
	})

	t.Run("different billing cycle", func(t *testing.T) {
		uc := NewInquiryUsecase(&fakeRepo{}, equip, &fakeEmailSender{}, "v@mail.com")
		_, err := uc.Create(context.Background(), user, domain.CreateInquiryInput{
			Items: []domain.CreateInquiryItemInput{
				{EquipmentID: "eq-1", Quantity: 1, BillingCycle: entity.BillingMonthly, Duration: 9},
				{EquipmentID: "eq-1", Quantity: 1, BillingCycle: entity.BillingYearly, Duration: 9},
			},
		})
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	})

	t.Run("stock not enough", func(t *testing.T) {
		uc := NewInquiryUsecase(&fakeRepo{}, equip, &fakeEmailSender{}, "v@mail.com")
		_, err := uc.Create(context.Background(), user, domain.CreateInquiryInput{
			Items: []domain.CreateInquiryItemInput{
				{EquipmentID: "eq-1", Quantity: 5, BillingCycle: entity.BillingMonthly, Duration: 9},
			},
		})
		if !errors.Is(err, domain.ErrEquipmentInvalid) {
			t.Fatalf("expected ErrEquipmentInvalid, got %v", err)
		}
	})
}

func TestGetByID_AntiIDOR(t *testing.T) {
	repo := &fakeRepo{
		getByIDData: &entity.Inquiry{ID: "inq-1", HospitalID: "h-b"},
	}
	uc := NewInquiryUsecase(repo, &fakeEquipmentClient{}, &fakeEmailSender{}, "v@mail.com")

	rsA := domain.AuthUser{UserID: "u-1", Role: entity.RoleHospital, HospitalID: "h-a"}
	_, err := uc.GetByID(context.Background(), rsA, "inq-1")
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	vendor := domain.AuthUser{UserID: "u-v", Role: entity.RoleVendorStaff}
	got, err := uc.GetByID(context.Background(), vendor, "inq-1")
	if err != nil || got.ID != "inq-1" {
		t.Fatalf("expected vendor access ok, got err=%v", err)
	}
}

func TestSendOffer(t *testing.T) {
	repo := &fakeRepo{
		getByIDData: &entity.Inquiry{
			ID: "inq-1", HospitalID: "h-1", HospitalEmail: "rsa@mail.com", Status: entity.StatusPending,
		},
	}
	email := &fakeEmailSender{}
	uc := NewInquiryUsecase(repo, &fakeEquipmentClient{}, email, "v@mail.com")
	rs := domain.AuthUser{UserID: "u-1", Role: entity.RoleHospital, HospitalID: "h-1"}

	if _, err := uc.SendOffer(context.Background(), rs, "inq-1", 0, nil); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for price 0, got %v", err)
	}

	offer, err := uc.SendOffer(context.Background(), rs, "inq-1", 85000000, nil)
	if err != nil || repo.savedOffer == nil || offer.ProposedPrice != 85000000 || len(email.sentTo) != 1 {
		t.Fatalf("unexpected offer result: err=%v saved=%v emails=%d", err, repo.savedOffer, len(email.sentTo))
	}
}

func TestAccept(t *testing.T) {
	repo := &fakeRepo{
		getByIDData: &entity.Inquiry{
			ID: "inq-1", HospitalID: "h-1", HospitalEmail: "rsa@mail.com",
			Status: entity.StatusNegotiating,
			Offers: []entity.InquiryOffer{
				{ID: "o-1", ProposedPrice: 80000000},
				{ID: "o-2", ProposedPrice: 85000000},
			},
		},
	}
	email := &fakeEmailSender{}
	uc := NewInquiryUsecase(repo, &fakeEquipmentClient{}, email, "v@mail.com")

	staff := domain.AuthUser{UserID: "u-s", Role: entity.RoleVendorStaff}
	if _, err := uc.Accept(context.Background(), staff, "inq-1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for vendor staff, got %v", err)
	}

	admin := domain.AuthUser{UserID: "u-a", Role: entity.RoleVendorAdmin}
	got, err := uc.Accept(context.Background(), admin, "inq-1")
	if err != nil || got.Status != entity.StatusDeal || got.AgreedPrice == nil || *got.AgreedPrice != 85000000 || len(email.sentTo) != 2 {
		t.Fatalf("unexpected accept result: err=%v status=%s price=%v emails=%d", err, got.Status, got.AgreedPrice, len(email.sentTo))
	}
}

func TestReject(t *testing.T) {
	repo := &fakeRepo{
		getByIDData: &entity.Inquiry{
			ID: "inq-1", HospitalID: "h-1", HospitalEmail: "rsa@mail.com",
			Status: entity.StatusPending,
		},
	}
	uc := NewInquiryUsecase(repo, &fakeEquipmentClient{}, &fakeEmailSender{}, "v@mail.com")

	rs := domain.AuthUser{UserID: "u-1", Role: entity.RoleHospital, HospitalID: "h-1"}
	got, err := uc.Reject(context.Background(), rs, "inq-1", nil)
	if err != nil || got.Status != entity.StatusCancelled {
		t.Fatalf("expected CANCELLED, got err=%v status=%s", err, got.Status)
	}

	// Sudah CANCELLED -> tidak boleh ditolak lagi
	if _, err := uc.Reject(context.Background(), rs, "inq-1", nil); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}
}

func TestGetEmailLogs_HospitalForbidden(t *testing.T) {
	uc := NewInquiryUsecase(&fakeRepo{}, &fakeEquipmentClient{}, &fakeEmailSender{}, "v@mail.com")
	rs := domain.AuthUser{UserID: "u-1", Role: entity.RoleHospital, HospitalID: "h-1"}

	if _, err := uc.GetEmailLogs(context.Background(), rs, "inq-1"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}