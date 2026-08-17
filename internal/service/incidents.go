package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/store"
)

type IncidentService struct {
	store *store.Store
	now   func() time.Time
}

func NewIncidentService(store *store.Store) *IncidentService {
	return &IncidentService{store: store, now: func() time.Time { return time.Now().UTC() }}
}

type ReportIncidentInput struct {
	ID               string          `json:"id"`
	Title            string          `json:"title"`
	County           string          `json:"county"`
	Township         string          `json:"township"`
	Latitude         float64         `json:"latitude"`
	Longitude        float64         `json:"longitude"`
	Severity         domain.Severity `json:"severity"`
	PopulationAtRisk int             `json:"population_at_risk"`
	RoadsBlocked     []string        `json:"roads_blocked"`
	Needs            []domain.Need   `json:"needs"`
	Commander        domain.Contact  `json:"commander"`
}

func (s *IncidentService) Report(actor string, input ReportIncidentInput) (domain.Incident, error) {
	incident := domain.Incident{
		ID:               domain.NormalizeIncidentID(input.ID),
		Title:            strings.TrimSpace(input.Title),
		County:           strings.TrimSpace(input.County),
		Township:         strings.TrimSpace(input.Township),
		Location:         domain.GeoPoint{Latitude: input.Latitude, Longitude: input.Longitude},
		Severity:         input.Severity,
		Status:           domain.IncidentReported,
		PopulationAtRisk: input.PopulationAtRisk,
		RoadsBlocked:     uniqueStrings(input.RoadsBlocked),
		Needs:            normalizeNeeds(input.Needs),
		Commander:        input.Commander,
	}
	if err := s.store.CreateIncident(actor, incident); err != nil {
		return domain.Incident{}, err
	}
	return s.store.Incident(incident.ID)
}

func uniqueStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func normalizeNeeds(needs []domain.Need) []domain.Need {
	merged := map[string]domain.Need{}
	for _, need := range needs {
		need.SKU = domain.NormalizeSKU(need.SKU)
		if existing, exists := merged[need.SKU]; exists {
			existing.Quantity += need.Quantity
			if need.Priority > existing.Priority {
				existing.Priority = need.Priority
			}
			if existing.Note == "" {
				existing.Note = need.Note
			}
			merged[need.SKU] = existing
		} else {
			merged[need.SKU] = need
		}
	}
	result := make([]domain.Need, 0, len(merged))
	for _, need := range merged {
		result = append(result, need)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Priority != result[j].Priority {
			return result[i].Priority > result[j].Priority
		}
		return result[i].SKU < result[j].SKU
	})
	return result
}

func (s *IncidentService) Transition(actor, id string, to domain.IncidentStatus, expectedVersion int64) (domain.Incident, error) {
	id = domain.NormalizeIncidentID(id)
	err := s.store.Update(actor, "transition_incident", func(snapshot *domain.Snapshot) error {
		incident, exists := snapshot.Incidents[id]
		if !exists {
			return fmt.Errorf("incident %s: %w", id, domain.ErrNotFound)
		}
		if expectedVersion > 0 && incident.Version != expectedVersion {
			return fmt.Errorf("%w: incident %s version is %d, expected %d", domain.ErrConflict, id, incident.Version, expectedVersion)
		}
		if !domain.CanTransitionIncident(incident.Status, to) {
			return fmt.Errorf("%w: incident %s cannot transition from %s to %s", domain.ErrConflict, id, incident.Status, to)
		}
		incident.Status = to
		incident.Version++
		incident.UpdatedAt = s.now()
		snapshot.Incidents[id] = incident
		return nil
	})
	if err != nil {
		return domain.Incident{}, err
	}
	return s.store.Incident(id)
}

func (s *IncidentService) SetPrimaryShelter(actor, incidentID, shelterID string) (domain.Incident, error) {
	incidentID = domain.NormalizeIncidentID(incidentID)
	shelterID = domain.NormalizeShelterID(shelterID)
	err := s.store.Update(actor, "set_primary_shelter", func(snapshot *domain.Snapshot) error {
		incident, exists := snapshot.Incidents[incidentID]
		if !exists {
			return fmt.Errorf("incident %s: %w", incidentID, domain.ErrNotFound)
		}
		shelter, exists := snapshot.Shelters[shelterID]
		if !exists {
			return fmt.Errorf("shelter %s: %w", shelterID, domain.ErrNotFound)
		}
		if shelter.Status != domain.ShelterOpen || shelter.Occupied >= shelter.Capacity {
			return fmt.Errorf("%w: shelter %s is not accepting evacuees", domain.ErrCapacityExceeded, shelterID)
		}
		incident.PrimaryShelterID = shelterID
		incident.Version++
		incident.UpdatedAt = s.now()
		snapshot.Incidents[incidentID] = incident
		return nil
	})
	if err != nil {
		return domain.Incident{}, err
	}
	return s.store.Incident(incidentID)
}
