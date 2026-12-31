package client

import (
	"context"
	"encoding/json"
	"fmt"
	"inquiry-service/internal/domain"
	"net/http"
	"os"
	"strings"
	"time"
)

type equipmentClient struct {
	baseURL    string
	httpClient *http.Client
	useStub   bool
}

func NewEquipmentClientFromEnv() domain.EquipmentClient {
	return &equipmentClient{
		baseURL: strings.TrimRight(os.Getenv("EQUIPMENT_SERVICE_URL"), "/"),
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		useStub: strings.EqualFold(os.Getenv("USE_EQUIPMENT_STUB"), "true"),
	}
}

func (c *equipmentClient) GetByID(ctx context.Context, equipmentID string) (*domain.EquipmentInfo, error) {
	if c.useStub {
		return &domain.EquipmentInfo{
			ID: equipmentID,
			Name: "Ventilator ICU (Stub)",
			MonthlyPrice: 4000000,
			YearlyPrice: 40000000,
			AvailableStock: 10,
		}, nil
	}

	if c.baseURL == "" {
		return nil, fmt.Errorf("EQUIPMENT_SERVICE_URL is not configured")
	}

	url := fmt.Sprintf("%s/api/v1/equipments/%s", c.baseURL, equipmentID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotFound {
		return nil, domain.ErrEquipmentInvalid
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("equipment service returned status %d", res.StatusCode)
	}

	var payload struct {
		ID string `json:"id"`
		Name string `json:"name"`
		MonthlyPrice int64 `json:"monthly_price"`
		YearlyPrice int64 `json:"yearly_price"`
		AvailableStock int `json:"available_stock"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		return nil, err
	}

	return &domain.EquipmentInfo{
		ID: payload.ID,
		Name: payload.Name,
		MonthlyPrice: payload.MonthlyPrice,
		YearlyPrice: payload.YearlyPrice,
		AvailableStock: payload.AvailableStock,
	}, nil
}