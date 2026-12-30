package entity

import "time"

const (
	// Inquiry Status
	StatusPending     = "PENDING"
	StatusNegotiating = "NEGOTIATING"
	StatusDeal        = "DEAL"
	StatusRejected    = "REJECTED"
	StatusCancelled   = "CANCELLED"

	// Inquiry Item Billing
	BillingMonthly = "MONTHLY"
	BillingYearly  = "YEARLY"

	// Inquiry Offer Role
	RoleHospital    = "HOSPITAL"
	RoleVendorStaff = "VENDOR_STAFF"
	RoleVendorAdmin = "VENDOR_ADMIN"

	// Email log Status
	EmailStatusSent   = "SENT"
	EmailStatusFailed = "FAILED"
)

type Inquiry struct {
	ID            string         `gorm:"type:uuid;primaryKey" json:"id"`
	HospitalID    string         `gorm:"type:uuid;not null;index" json:"hospital_id"`
	HospitalEmail string         `gorm:"type:varchar(255);not null" json:"hospital_email"`
	HospitalName  string         `gorm:"type:varchar(255);not null" json:"hospital_name"`
	Status        string         `gorm:"type:varchar(50);not null;default:'PENDING'" json:"status"`
	AgreedPrice   *int64         `gorm:"type:bigint" json:"agreed_price"`
	Notes         *string        `gorm:"type:text" json:"notes"`
	CreatedAt     time.Time      `gorm:"not null;default:now()" json:"created_at"`
	UpdatedAt     time.Time      `gorm:"not null;default:now()" json:"updated_at"`
	ClosedBy      *string        `gorm:"type:uuid" json:"closed_by"`
	ClosedAt      *time.Time     `json:"closed_at"`
	Items         []InquiryItem  `gorm:"foreignKey:InquiryID;constraint:OnDelete:CASCADE" json:"items,omitempty"`
	Offers        []InquiryOffer `gorm:"foreignKey:InquiryID;constraint:OnDelete:CASCADE" json:"offers,omitempty"`
	EmailLogs     []EmailLog     `gorm:"foreignKey:InquiryID;constraint:OnDelete:CASCADE" json:"email_logs,omitempty"`
}

type InquiryItem struct {
	ID            string `gorm:"type:uuid;primaryKey" json:"id"`
	InquiryID     string `gorm:"type:uuid;not null;index" json:"inquiry_id"`
	EquipmentID   string `gorm:"type:uuid;not null;index" json:"equipment_id"`
	EquipmentName string `gorm:"type:varchar(255);not null" json:"equipment_name"`
	BasePrice     int64  `gorm:"type:bigint;not null" json:"base_price"`
	Quantity      int    `gorm:"not null" json:"quantity"`
	BillingCycle  string `gorm:"type:varchar(20);not null" json:"billing_cycle"`
	Duration      int    `gorm:"not null" json:"duration"`
}

type InquiryOffer struct {
	ID            string    `gorm:"type:uuid;primaryKey" json:"id"`
	InquiryID     string    `gorm:"type:uuid;not null;index" json:"inquiry_id"`
	SenderUserID  string    `gorm:"type:uuid;not null;index" json:"sender_user_id"`
	SenderRole    string    `gorm:"type:varchar(30);not null" json:"sender_role"`
	ProposedPrice int64     `gorm:"type:bigint;not null" json:"proposed_price"`
	Message       *string   `gorm:"type:text" json:"message"`
	CreatedAt     time.Time `gorm:"not null;default:now()" json:"created_at"`
}

type EmailLog struct {
	ID             string    `gorm:"type:uuid;primaryKey" json:"id"`
	InquiryID      string    `gorm:"type:uuid;not null;index" json:"inquiry_id"`
	RecipientEmail string    `gorm:"type:varchar(255);not null" json:"recipient_email"`
	Subject        string    `gorm:"type:varchar(255);not null" json:"subject"`
	Status         string    `gorm:"type:varchar(30);not null" json:"status"`
	EmailError     *string   `gorm:"type:text" json:"email_error"`
	CreatedAt      time.Time `gorm:"not null;default:now()" json:"created_at"`
}
