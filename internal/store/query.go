package store

import (
	"fmt"
	"sort"

	"stormbridge/internal/domain"
)

func (s *Store) Incident(id string) (domain.Incident, error) {
	id = domain.NormalizeIncidentID(id)
	var result domain.Incident
	err := s.View(func(snapshot domain.Snapshot) error {
		incident, exists := snapshot.Incidents[id]
		if !exists {
			return fmt.Errorf("incident %s: %w", id, domain.ErrNotFound)
		}
		result = incident
		return nil
	})
	return result, err
}

func (s *Store) Shelter(id string) (domain.Shelter, error) {
	id = domain.NormalizeShelterID(id)
	var result domain.Shelter
	err := s.View(func(snapshot domain.Snapshot) error {
		shelter, exists := snapshot.Shelters[id]
		if !exists {
			return fmt.Errorf("shelter %s: %w", id, domain.ErrNotFound)
		}
		result = shelter
		return nil
	})
	return result, err
}

func (s *Store) InventoryItem(sku string) (domain.InventoryItem, error) {
	sku = domain.NormalizeSKU(sku)
	var result domain.InventoryItem
	err := s.View(func(snapshot domain.Snapshot) error {
		item, exists := snapshot.Inventory[sku]
		if !exists {
			return fmt.Errorf("inventory %s: %w", sku, domain.ErrNotFound)
		}
		result = item
		return nil
	})
	return result, err
}

func (s *Store) Convoy(id string) (domain.Convoy, error) {
	id = domain.NormalizeConvoyID(id)
	var result domain.Convoy
	err := s.View(func(snapshot domain.Snapshot) error {
		convoy, exists := snapshot.Convoys[id]
		if !exists {
			return fmt.Errorf("convoy %s: %w", id, domain.ErrNotFound)
		}
		result = convoy
		return nil
	})
	return result, err
}

func (s *Store) Route(id string) (domain.RouteCandidate, error) {
	id = domain.NormalizeSKU(id)
	var result domain.RouteCandidate
	err := s.View(func(snapshot domain.Snapshot) error {
		route, exists := snapshot.Routes[id]
		if !exists {
			return fmt.Errorf("route %s: %w", id, domain.ErrNotFound)
		}
		result = route
		return nil
	})
	return result, err
}

func (s *Store) ListIncidents(status domain.IncidentStatus) ([]domain.Incident, error) {
	result := []domain.Incident{}
	err := s.View(func(snapshot domain.Snapshot) error {
		for _, incident := range snapshot.Incidents {
			if status == "" || incident.Status == status {
				result = append(result, incident)
			}
		}
		sort.Slice(result, func(i, j int) bool {
			if result[i].Severity != result[j].Severity {
				return severityWeight(result[i].Severity) > severityWeight(result[j].Severity)
			}
			return result[i].ID < result[j].ID
		})
		return nil
	})
	return result, err
}

func severityWeight(severity domain.Severity) int {
	switch severity {
	case domain.SeverityCritical:
		return 4
	case domain.SeverityHigh:
		return 3
	case domain.SeverityMedium:
		return 2
	default:
		return 1
	}
}

func (s *Store) ListShelters(county string, onlyAvailable bool) ([]domain.Shelter, error) {
	result := []domain.Shelter{}
	err := s.View(func(snapshot domain.Snapshot) error {
		for _, shelter := range snapshot.Shelters {
			if county != "" && shelter.County != county {
				continue
			}
			if onlyAvailable && (shelter.Status != domain.ShelterOpen || shelter.Occupied >= shelter.Capacity) {
				continue
			}
			result = append(result, shelter)
		}
		sort.Slice(result, func(i, j int) bool {
			left := result[i].Capacity - result[i].Occupied
			right := result[j].Capacity - result[j].Occupied
			if left != right {
				return left > right
			}
			return result[i].ID < result[j].ID
		})
		return nil
	})
	return result, err
}

func (s *Store) ListInventory(warehouse string) ([]domain.InventoryItem, error) {
	result := []domain.InventoryItem{}
	err := s.View(func(snapshot domain.Snapshot) error {
		for _, item := range snapshot.Inventory {
			if warehouse == "" || item.Warehouse == warehouse {
				result = append(result, item)
			}
		}
		sort.Slice(result, func(i, j int) bool {
			if result[i].Available() != result[j].Available() {
				return result[i].Available() < result[j].Available()
			}
			return result[i].SKU < result[j].SKU
		})
		return nil
	})
	return result, err
}

func (s *Store) AuditEvents(limit int) ([]domain.AuditEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	result := []domain.AuditEvent{}
	err := s.View(func(snapshot domain.Snapshot) error {
		start := len(snapshot.Audit) - limit
		if start < 0 {
			start = 0
		}
		result = append(result, snapshot.Audit[start:]...)
		return nil
	})
	return result, err
}
