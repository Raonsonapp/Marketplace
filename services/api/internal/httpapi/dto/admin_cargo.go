package dto

import (
	"time"

	"tajikshop/api/internal/models"
	"tajikshop/api/internal/pkg/money"
)

// AdminCargoTariffResponse includes operator-only configuration fields that
// are intentionally omitted from the public tariff endpoint.
type AdminCargoTariffResponse struct {
	Destination      string      `json:"destination"`
	RatePerKg        money.Money `json:"rate_per_kg"`
	WarehouseAddress string      `json:"warehouse_address"`
	ContactPhone     string      `json:"contact_phone"`
	EstimatedDaysMin *int        `json:"estimated_days_min,omitempty"`
	EstimatedDaysMax *int        `json:"estimated_days_max,omitempty"`
	IsActive         bool        `json:"is_active"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

// NewAdminCargoTariffListResponse converts all operator tariff rows.
func NewAdminCargoTariffListResponse(tariffs []models.CargoTariff) []AdminCargoTariffResponse {
	out := make([]AdminCargoTariffResponse, len(tariffs))
	for i, tariff := range tariffs {
		out[i] = AdminCargoTariffResponse{
			Destination: tariff.Destination,
			RatePerKg: tariff.RatePerKg,
			WarehouseAddress: tariff.WarehouseAddress,
			ContactPhone: tariff.ContactPhone,
			EstimatedDaysMin: tariff.EstimatedDaysMin,
			EstimatedDaysMax: tariff.EstimatedDaysMax,
			IsActive: tariff.IsActive,
			UpdatedAt: tariff.UpdatedAt,
		}
	}
	return out
}
