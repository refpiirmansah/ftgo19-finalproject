package model

type CreateInquiryItemRequest struct {
	EquipmentID string `json:"equipment_id"`
	Quantity int `json:"quantity"`
	BillingCycle string `json:"billing_cycle"`
	Duration int `json:"duration"`
}

type CreateInquiryRequest struct {
	Notes *string `json:"notes"`
	Items []CreateInquiryItemRequest `json:"items"`
}

type SendOfferRequest struct {
	ProposedPrice int64 `json:"proposed_price"`
	Message *string `json:"message"`
}

type RejectInquiryRequest struct {
	Reason *string `json:"reason"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}