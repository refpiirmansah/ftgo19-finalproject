package usecase

import (
	"context"
	"fmt"
	"inquiry-service/internal/domain"
	"inquiry-service/internal/entity"
	"time"

	"github.com/google/uuid"
)

type inquiryUsecase struct {
	repo domain.InquiryRepository
	equipmentClient domain.EquipmentClient
	emailSender domain.EmailSender
	vendorEmail string
}

func NewInquiryUsecase(
		repo domain.InquiryRepository,
		equipmentClient domain.EquipmentClient,
		emailSender domain.EmailSender,
		vendorEmail string,
	) domain.InquiryUsecase {
	return &inquiryUsecase{
		repo: repo,
		equipmentClient: equipmentClient,
		emailSender: emailSender,
		vendorEmail: vendorEmail,
	}
}

func (u *inquiryUsecase) sendAndLogEmail(ctx context.Context, inquiryID, to, subject, body string) {
	status := entity.EmailStatusSent
	var emailErr *string

	if to == "" {
		return
	}

	err := u.emailSender.Send(to, subject, body)
	if err != nil {
		status = entity.EmailStatusFailed
		msg := err.Error()
		emailErr = &msg
	}

	_ = u.repo.CreateEmailLog(ctx, &entity.EmailLog{
		ID: uuid.NewString(),
		InquiryID: inquiryID,
		RecipientEmail: to,
		Subject: subject,
		Status: status,
		EmailError: emailErr,
		CreatedAt: time.Now(),
	})
}

func (u *inquiryUsecase) Create(ctx context.Context, user domain.AuthUser, input domain.CreateInquiryInput) (*entity.Inquiry, error) {
	// 1. Cek hospital yang sudah terverifikasi
	if user.Role != entity.RoleHospital {
		return nil, domain.ErrForbidden
	}
	if !user.IsVerified {
		return nil, domain.ErrNotVerified
	}

	// 2. Validasi input dan cek setiap alat ke service 2
	if len(input.Items) == 0 {
		return nil, domain.ErrInvalidInput
	}

	inquiryID := uuid.NewString()
	firstCycle := input.Items[0].BillingCycle
	firstDuration := input.Items[0].Duration
	items := make([]entity.InquiryItem, 0, len(input.Items))

	for _, item := range input.Items {
		if item.EquipmentID == "" || item.Quantity <= 0 || item.Duration <= 0 {
			return nil, domain.ErrInvalidInput
		}
		if item.BillingCycle != entity.BillingMonthly && item.BillingCycle != entity.BillingYearly {
			return nil, domain.ErrInvalidInput
		}
		
		// 3. Kesepakatan dengan service 4: semua item
		// dalam 1 inquiry wajib sama baik siklus maupun durasi
		if item.BillingCycle != firstCycle || item.Duration != firstDuration {
			return nil, domain.ErrInvalidInput
		}

		equip, err := u.equipmentClient.GetByID(ctx, item.EquipmentID)
		if err != nil {
			return nil, err
		}
		if equip.AvailableStock < item.Quantity {
			return nil, domain.ErrEquipmentInvalid
		}

		basePrice := equip.YearlyPrice
		if item.BillingCycle == entity.BillingMonthly {
			basePrice = equip.MonthlyPrice
		}

		items = append(items, entity.InquiryItem{
			ID: uuid.NewString(),
			InquiryID: inquiryID,
			EquipmentID: equip.ID,
			EquipmentName: equip.Name,
			BasePrice: basePrice,
			Quantity: item.Quantity,
			BillingCycle: item.BillingCycle,
			Duration: item.Duration,
		})
	}

	// 4. Simpan semua data inquiry ke DB
	now := time.Now()
	inquiry := &entity.Inquiry{
		ID: inquiryID,
		HospitalID: user.HospitalID,
		HospitalEmail: user.Email,
		HospitalName: user.HospitalName,
		Status: entity.StatusPending,
		Notes: input.Notes,
		CreatedAt: now,
		UpdatedAt: now,
		Items: items,
	}

	if err := u.repo.Create(ctx, inquiry); err != nil {
		return nil, err
	}

	// 5. kirim email konfirmasi ke RS dan notif ke vendor
	body := fmt.Sprintf("Inquiry baru %s telah dibuat oleh %s.", inquiry.ID, inquiry.HospitalName)
	u.sendAndLogEmail(ctx, inquiry.ID, user.Email, "Konfirmasi Inquiry Baru", body)
	u.sendAndLogEmail(ctx, inquiry.ID, u.vendorEmail, "Inquiry Baru Masuk", body)

	return inquiry, nil
}
	
func (u *inquiryUsecase) GetAll(ctx context.Context, user domain.AuthUser) ([]entity.Inquiry, error) {
	var hospitalID string

	if user.Role == entity.RoleHospital {
		hospitalID = user.HospitalID 
	}

	return u.repo.GetAll(ctx, hospitalID)
}
	
func (u *inquiryUsecase) GetByID(ctx context.Context, user domain.AuthUser, id string) (*entity.Inquiry, error) {
	inquiry, err := u.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if user.Role == entity.RoleHospital && inquiry.HospitalID != user.HospitalID {
		return nil, domain.ErrForbidden
	}

	return inquiry, nil 
}
	
func (u *inquiryUsecase) GetInternalByID(ctx context.Context, inquiryID string) (*entity.Inquiry, error) {
	return u.repo.GetByID(ctx, inquiryID)
}
	
func (u *inquiryUsecase) SendOffer(ctx context.Context, user domain.AuthUser, inquiryID string, proposedPrice int64, message *string) (*entity.InquiryOffer, error) {
	// 1. Validasi harga Anti-IDOR via ID
	if proposedPrice <= 0 {
		return nil, domain.ErrInvalidInput
	}

	inquiry, err := u.GetByID(ctx, user, inquiryID)
	if err != nil {
		return nil, err
	}

	// 2. Cek inquiry apakah masih aktif 
	if inquiry.Status != entity.StatusPending && inquiry.Status != entity.StatusNegotiating {
		return nil, domain.ErrInvalidStatus
	} 
	
	// 3. menyimpan offer dan ubah status ke nego
	offer := &entity.InquiryOffer{
		ID: uuid.NewString(),
		InquiryID: inquiry.ID,
		SenderUserID: user.UserID,
		SenderRole: user.Role,
		ProposedPrice: proposedPrice,
		Message: message,
		CreatedAt: time.Now(),
	}

	if err := u.repo.CreateOfferAndSetNegotiating(ctx, offer); err != nil {
		return nil, err
	}
	
	// 4. krim email notif ke lawan nego
	body := fmt.Sprintf("Tawaran baru untuk inquiry %s sebesar Rp %d.", inquiry.ID, proposedPrice)
	if user.Role == entity.RoleHospital {
		u.sendAndLogEmail(ctx, inquiry.ID, u.vendorEmail, "Tawaran Baru Masuk", body)
	} else {
		u.sendAndLogEmail(ctx, inquiry.ID, inquiry.HospitalEmail, "Balasan Tawaran Vendor", body)
	}

	return offer, nil
}
	
func (u *inquiryUsecase) Accept(ctx context.Context, user domain.AuthUser, inquiryID string) (*entity.Inquiry, error) {
	// 1. Cek role pihak hospital dan vendor_admin
	if user.Role != entity.RoleHospital && user.Role != entity.RoleVendorAdmin {
		return nil, domain.ErrForbidden
	}

	inquiry, err := u.GetByID(ctx, user, inquiryID)
	if err != nil {
		return nil, err
	}

	// 2. Cek status aktif dan cek barang yang ditawar
	if inquiry.Status != entity.StatusPending && inquiry.Status != entity.StatusNegotiating {
		return nil, domain.ErrInvalidStatus
	} 
	if len(inquiry.Offers) == 0 {
		return nil, domain.ErrNoOfferToAccept
	}

	// 3. Menyimpan ke DB untuk mengambil harga dari tawaran terakhir
	lastOffer := inquiry.Offers[len(inquiry.Offers) -1]
	agreedPrice := lastOffer.ProposedPrice
	now := time.Now()

	inquiry.Status = entity.StatusDeal
	inquiry.AgreedPrice = &agreedPrice
	inquiry.ClosedBy = &user.UserID
	inquiry.ClosedAt = &now
	inquiry.UpdatedAt = now

	if err := u.repo.UpdateStatus(ctx, inquiry); err != nil {
		return nil, err
	}

	// 4. Kirim email konfirmasi ke RS & vendor
	body := fmt.Sprintf("Inquiry %s telah DEAL dengan total harga Rp %d.", inquiry.ID, agreedPrice)
	u.sendAndLogEmail(ctx, inquiry.ID, inquiry.HospitalEmail, "Inquiry DEAL", body)
	u.sendAndLogEmail(ctx, inquiry.ID, u.vendorEmail, "Inquiry DEAL", body)

	return inquiry, nil
}
	
func (u *inquiryUsecase) Reject(ctx context.Context, user domain.AuthUser, inquiryID string, reason *string) (*entity.Inquiry, error) {
	inquiry, err := u.GetByID(ctx, user, inquiryID)
	if err != nil {
		return nil, err
	}

	if inquiry.Status != entity.StatusPending && inquiry.Status != entity.StatusNegotiating {
		return nil, domain.ErrInvalidStatus
	}

	if user.Role == entity.RoleHospital {
		inquiry.Status = entity.StatusCancelled
	} else {
		inquiry.Status = entity.StatusRejected
	}

	now := time.Now()
	inquiry.ClosedBy = &user.UserID
	inquiry.ClosedAt = &now
	inquiry.UpdatedAt = now
	if reason != nil {
		inquiry.Notes = reason
	}

	if err := u.repo.UpdateStatus(ctx, inquiry); err != nil {
		return nil, err
	}

	if user.Role == entity.RoleHospital {
		u.sendAndLogEmail(ctx, inquiry.ID, u.vendorEmail, "Inquiry dibatalkan", "Inquiry "+inquiry.ID+" dibatalkan oleh rumah sakit.")
	} else {
		u.sendAndLogEmail(ctx, inquiry.ID, inquiry.HospitalEmail, "Inquiry ditolak", "Inquiry "+inquiry.ID+" ditolak oleh vendor.")
	}

	return inquiry, nil
}
	
func (u *inquiryUsecase) GetEmailLogs(ctx context.Context, user domain.AuthUser, inquiryID string) ([]entity.EmailLog, error) {
	if user.Role != entity.RoleVendorAdmin && user.Role != entity.RoleVendorStaff {
		return nil, domain.ErrForbidden
	}

	_, err := u.repo.GetByID(ctx, inquiryID) 
	if err != nil {
		return nil, err
	}

	return u.repo.GetEmailLogs(ctx, inquiryID)
}