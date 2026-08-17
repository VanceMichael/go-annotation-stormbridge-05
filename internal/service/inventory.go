package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/store"
)

type InventoryService struct {
	store *store.Store
	now   func() time.Time
}

func NewInventoryService(store *store.Store) *InventoryService {
	return &InventoryService{store: store, now: func() time.Time { return time.Now().UTC() }}
}

type StockInput struct {
	SKU          string    `json:"sku"`
	Name         string    `json:"name"`
	Unit         string    `json:"unit"`
	Warehouse    string    `json:"warehouse"`
	OnHand       int64     `json:"on_hand"`
	ReorderPoint int64     `json:"reorder_point"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func (s *InventoryService) Stock(actor string, input StockInput) (domain.InventoryItem, error) {
	item := domain.InventoryItem{
		SKU:          domain.NormalizeSKU(input.SKU),
		Name:         strings.TrimSpace(input.Name),
		Unit:         strings.TrimSpace(input.Unit),
		Warehouse:    strings.TrimSpace(input.Warehouse),
		OnHand:       input.OnHand,
		ReorderPoint: input.ReorderPoint,
		ExpiresAt:    input.ExpiresAt,
	}
	if current, err := s.store.InventoryItem(item.SKU); err == nil {
		item.Reserved = current.Reserved
	}
	if err := s.store.PutInventory(actor, item); err != nil {
		return domain.InventoryItem{}, err
	}
	return s.store.InventoryItem(item.SKU)
}

type ReserveRequest struct {
	ReservationID string `json:"reservation_id"`
	IncidentID    string `json:"incident_id"`
	SKU           string `json:"sku"`
	Quantity      int64  `json:"quantity"`
	RequestedBy   string `json:"requested_by"`
}

type ReserveResult struct {
	Reservation domain.Reservation `json:"reservation"`
	Granted     bool               `json:"granted"`
	Reason      string             `json:"reason,omitempty"`
}

func normalizeReserveRequest(request ReserveRequest) ReserveRequest {
	request.ReservationID = domain.NormalizeSKU(request.ReservationID)
	request.IncidentID = domain.NormalizeIncidentID(request.IncidentID)
	request.SKU = domain.NormalizeSKU(request.SKU)
	request.RequestedBy = strings.TrimSpace(request.RequestedBy)
	return request
}

func (s *InventoryService) Reserve(actor string, request ReserveRequest) (domain.Reservation, error) {
	results, err := s.ReserveBatch(actor, []ReserveRequest{request})
	if err != nil {
		return domain.Reservation{}, err
	}
	if len(results) != 1 || !results[0].Granted {
		reason := "reservation rejected"
		if len(results) == 1 && results[0].Reason != "" {
			reason = results[0].Reason
		}
		return domain.Reservation{}, fmt.Errorf("%w: %s", domain.ErrInsufficientStock, reason)
	}
	return results[0].Reservation, nil
}

func (s *InventoryService) ReserveBatch(actor string, requests []ReserveRequest) ([]ReserveResult, error) {
	if len(requests) == 0 {
		return []ReserveResult{}, nil
	}
	normalized := make([]ReserveRequest, len(requests))
	seenIDs := map[string]struct{}{}
	for index, request := range requests {
		request = normalizeReserveRequest(request)
		if request.ReservationID == "" || request.IncidentID == "" || request.SKU == "" || request.RequestedBy == "" || request.Quantity <= 0 {
			return nil, fmt.Errorf("%w: invalid reservation request at index %d", domain.ErrInvalid, index)
		}
		if _, exists := seenIDs[request.ReservationID]; exists {
			return nil, fmt.Errorf("%w: reservation id %s appears more than once", domain.ErrDuplicate, request.ReservationID)
		}
		seenIDs[request.ReservationID] = struct{}{}
		normalized[index] = request
	}
	results := make([]ReserveResult, len(normalized))
	err := s.store.Update(actor, "reserve_inventory_batch", func(snapshot *domain.Snapshot) error {
		available := map[string]int64{}
		reservedAtStart := map[string]int64{}
		for sku, item := range snapshot.Inventory {
			available[sku] = item.Available()
			reservedAtStart[sku] = item.Reserved
		}
		for index, request := range normalized {
			if _, exists := snapshot.Reservations[request.ReservationID]; exists {
				return fmt.Errorf("reservation %s: %w", request.ReservationID, domain.ErrDuplicate)
			}
			if _, exists := snapshot.Incidents[request.IncidentID]; !exists {
				return fmt.Errorf("incident %s: %w", request.IncidentID, domain.ErrNotFound)
			}
			item, exists := snapshot.Inventory[request.SKU]
			if !exists {
				return fmt.Errorf("inventory %s: %w", request.SKU, domain.ErrNotFound)
			}
			if available[request.SKU] < request.Quantity {
				results[index] = ReserveResult{Granted: false, Reason: fmt.Sprintf("available=%d requested=%d", available[request.SKU], request.Quantity)}
				continue
			}
			now := s.now()
			reservation := domain.Reservation{
				ID:          request.ReservationID,
				IncidentID:  request.IncidentID,
				SKU:         request.SKU,
				Quantity:    request.Quantity,
				Status:      domain.ReservationHeld,
				RequestedBy: request.RequestedBy,
				CreatedAt:   now,
				UpdatedAt:   now,
				Version:     1,
			}
			item.Reserved = reservedAtStart[request.SKU] + request.Quantity
			item.Version++
			item.UpdatedAt = now
			snapshot.Inventory[request.SKU] = item
			snapshot.Reservations[reservation.ID] = reservation
			results[index] = ReserveResult{Reservation: reservation, Granted: true}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return results, nil
}

func (s *InventoryService) Release(actor, reservationID string) (domain.Reservation, error) {
	reservationID = domain.NormalizeSKU(reservationID)
	var result domain.Reservation
	err := s.store.Update(actor, "release_inventory", func(snapshot *domain.Snapshot) error {
		reservation, exists := snapshot.Reservations[reservationID]
		if !exists {
			return fmt.Errorf("reservation %s: %w", reservationID, domain.ErrNotFound)
		}
		if reservation.Status == domain.ReservationReleased {
			result = reservation
			return nil
		}
		if reservation.Status == domain.ReservationCommitted {
			return fmt.Errorf("%w: committed reservation %s cannot be released", domain.ErrConflict, reservationID)
		}
		item := snapshot.Inventory[reservation.SKU]
		if item.Reserved < reservation.Quantity {
			return fmt.Errorf("%w: inventory reservation accounting underflow", domain.ErrConflict)
		}
		item.Reserved -= reservation.Quantity
		item.Version++
		item.UpdatedAt = s.now()
		reservation.Status = domain.ReservationReleased
		reservation.Version++
		reservation.UpdatedAt = s.now()
		snapshot.Inventory[item.SKU] = item
		snapshot.Reservations[reservation.ID] = reservation
		result = reservation
		return nil
	})
	return result, err
}

func (s *InventoryService) Commit(actor, reservationID string) (domain.Reservation, error) {
	reservationID = domain.NormalizeSKU(reservationID)
	var result domain.Reservation
	err := s.store.Update(actor, "commit_inventory", func(snapshot *domain.Snapshot) error {
		reservation, exists := snapshot.Reservations[reservationID]
		if !exists {
			return fmt.Errorf("reservation %s: %w", reservationID, domain.ErrNotFound)
		}
		if reservation.Status == domain.ReservationCommitted {
			result = reservation
			return nil
		}
		if reservation.Status != domain.ReservationHeld {
			return fmt.Errorf("%w: reservation %s is %s", domain.ErrConflict, reservationID, reservation.Status)
		}
		item := snapshot.Inventory[reservation.SKU]
		if item.Reserved < reservation.Quantity || item.OnHand < reservation.Quantity {
			return fmt.Errorf("%w: inventory accounting underflow", domain.ErrConflict)
		}
		item.Reserved -= reservation.Quantity
		item.OnHand -= reservation.Quantity
		item.Version++
		item.UpdatedAt = s.now()
		reservation.Status = domain.ReservationCommitted
		reservation.Version++
		reservation.UpdatedAt = s.now()
		snapshot.Inventory[item.SKU] = item
		snapshot.Reservations[reservation.ID] = reservation
		result = reservation
		return nil
	})
	return result, err
}

func (s *InventoryService) Shortages() ([]domain.InventoryItem, error) {
	items, err := s.store.ListInventory("")
	if err != nil {
		return nil, err
	}
	result := make([]domain.InventoryItem, 0)
	for _, item := range items {
		if item.Available() <= item.ReorderPoint {
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		left := result[i].Available() - result[i].ReorderPoint
		right := result[j].Available() - result[j].ReorderPoint
		if left != right {
			return left < right
		}
		return result[i].SKU < result[j].SKU
	})
	return result, nil
}
