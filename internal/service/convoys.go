package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/planner"
	"stormbridge/internal/store"
)

type ConvoyService struct {
	store  *store.Store
	policy planner.Policy
	now    func() time.Time
}

func NewConvoyService(store *store.Store, policy planner.Policy) *ConvoyService {
	return &ConvoyService{store: store, policy: policy, now: func() time.Time { return time.Now().UTC() }}
}

func (s *ConvoyService) Register(actor string, convoy domain.Convoy) (domain.Convoy, error) {
	if convoy.Status == "" {
		convoy.Status = domain.ConvoyReady
	}
	if err := s.store.PutConvoy(actor, convoy); err != nil {
		return domain.Convoy{}, err
	}
	return s.store.Convoy(convoy.ID)
}

type AssignmentRequest struct {
	IncidentID      string        `json:"incident_id"`
	ConvoyID        string        `json:"convoy_id"`
	RouteIDs        []string      `json:"route_ids"`
	ReservationIDs  []string      `json:"reservation_ids"`
	IssuedBy        string        `json:"issued_by"`
	ObservationWait time.Duration `json:"observation_wait"`
	DepartureAt     time.Time     `json:"departure_at"`
	Notes           string        `json:"notes"`
}

type Assignment struct {
	Convoy domain.Convoy        `json:"convoy"`
	Order  domain.DispatchOrder `json:"order"`
	Route  domain.RouteScore    `json:"route"`
}

func (s *ConvoyService) Assign(ctx context.Context, actor string, request AssignmentRequest) (Assignment, error) {
	incidentID := domain.NormalizeIncidentID(request.IncidentID)
	convoyID := domain.NormalizeConvoyID(request.ConvoyID)
	incident, err := s.store.Incident(incidentID)
	if err != nil {
		return Assignment{}, err
	}
	if incident.PrimaryShelterID == "" {
		return Assignment{}, fmt.Errorf("incident %s: %w", incidentID, domain.ErrShelterRequired)
	}
	if _, err := s.store.Shelter(incident.PrimaryShelterID); err != nil {
		return Assignment{}, err
	}
	convoy, err := s.store.Convoy(convoyID)
	if err != nil {
		return Assignment{}, err
	}
	if convoy.Status != domain.ConvoyReady {
		return Assignment{}, fmt.Errorf("%w: convoy %s is %s", domain.ErrConflict, convoyID, convoy.Status)
	}
	routes := make([]domain.RouteCandidate, 0, len(request.RouteIDs))
	for _, routeID := range request.RouteIDs {
		route, err := s.store.Route(routeID)
		if err != nil {
			return Assignment{}, err
		}
		routes = append(routes, route)
	}
	route, err := planner.SelectRoute(ctx, routes, s.policy, s.now(), request.ObservationWait)
	if err != nil {
		return Assignment{}, err
	}
	departure := request.DepartureAt
	if departure.IsZero() {
		departure = s.now().Add(15 * time.Minute)
	}
	orderID := fmt.Sprintf("DSP-%s-%s-%d", incidentID, convoyID, departure.Unix())
	var assignment Assignment
	err = s.store.Update(actor, "assign_convoy", func(snapshot *domain.Snapshot) error {
		storedIncident, exists := snapshot.Incidents[incidentID]
		if !exists {
			return fmt.Errorf("incident %s: %w", incidentID, domain.ErrNotFound)
		}
		storedConvoy, exists := snapshot.Convoys[convoyID]
		if !exists {
			return fmt.Errorf("convoy %s: %w", convoyID, domain.ErrNotFound)
		}
		if storedConvoy.Status != domain.ConvoyReady {
			return fmt.Errorf("%w: convoy %s changed state to %s", domain.ErrConflict, convoyID, storedConvoy.Status)
		}
		for _, reservationID := range request.ReservationIDs {
			reservationID = domain.NormalizeSKU(reservationID)
			reservation, exists := snapshot.Reservations[reservationID]
			if !exists {
				return fmt.Errorf("reservation %s: %w", reservationID, domain.ErrNotFound)
			}
			if reservation.IncidentID != incidentID || reservation.Status != domain.ReservationHeld {
				return fmt.Errorf("%w: reservation %s is not a held reservation for incident %s", domain.ErrConflict, reservationID, incidentID)
			}
		}
		storedConvoy.Status = domain.ConvoyAssigned
		storedConvoy.IncidentID = incidentID
		storedConvoy.ShelterID = storedIncident.PrimaryShelterID
		storedConvoy.RouteID = route.Route.ID
		storedConvoy.DepartureAt = departure
		storedConvoy.ExpectedArrival = departure.Add(time.Duration(route.Route.ExpectedMinutes) * time.Minute)
		storedConvoy.Version++
		storedConvoy.UpdatedAt = s.now()
		order := domain.DispatchOrder{
			ID:             orderID,
			IncidentID:     incidentID,
			ConvoyID:       convoyID,
			ShelterID:      storedIncident.PrimaryShelterID,
			RouteID:        route.Route.ID,
			ReservationIDs: append([]string(nil), request.ReservationIDs...),
			IssuedBy:       request.IssuedBy,
			IssuedAt:       s.now(),
			Notes:          request.Notes,
			Version:        1,
		}
		snapshot.Convoys[convoyID] = storedConvoy
		snapshot.Dispatches[orderID] = order
		assignment = Assignment{Convoy: storedConvoy, Order: order, Route: route}
		return nil
	})
	if err != nil {
		return Assignment{}, err
	}
	return assignment, nil
}

func (s *ConvoyService) Advance(actor, convoyID string, to domain.ConvoyStatus) (domain.Convoy, error) {
	convoyID = domain.NormalizeConvoyID(convoyID)
	err := s.store.Update(actor, "advance_convoy", func(snapshot *domain.Snapshot) error {
		convoy, exists := snapshot.Convoys[convoyID]
		if !exists {
			return fmt.Errorf("convoy %s: %w", convoyID, domain.ErrNotFound)
		}
		if !validConvoyTransition(convoy.Status, to) {
			return fmt.Errorf("%w: convoy %s cannot transition from %s to %s", domain.ErrConflict, convoyID, convoy.Status, to)
		}
		convoy.Status = to
		convoy.Version++
		convoy.UpdatedAt = s.now()
		if to == domain.ConvoyReady {
			convoy.IncidentID = ""
			convoy.ShelterID = ""
			convoy.RouteID = ""
			convoy.DepartureAt = time.Time{}
			convoy.ExpectedArrival = time.Time{}
		}
		snapshot.Convoys[convoyID] = convoy
		return nil
	})
	if err != nil {
		return domain.Convoy{}, err
	}
	return s.store.Convoy(convoyID)
}

func validConvoyTransition(from, to domain.ConvoyStatus) bool {
	transitions := map[domain.ConvoyStatus]map[domain.ConvoyStatus]bool{
		domain.ConvoyReady:       {domain.ConvoyAssigned: true, domain.ConvoyUnavailable: true},
		domain.ConvoyAssigned:    {domain.ConvoyInTransit: true, domain.ConvoyReady: true},
		domain.ConvoyInTransit:   {domain.ConvoyAtSite: true, domain.ConvoyUnavailable: true},
		domain.ConvoyAtSite:      {domain.ConvoyReturning: true},
		domain.ConvoyReturning:   {domain.ConvoyReady: true, domain.ConvoyUnavailable: true},
		domain.ConvoyUnavailable: {domain.ConvoyReady: true},
	}
	return transitions[from][to]
}

func ConvoyPayload(convoy domain.Convoy) int64 {
	var total int64
	for _, vehicle := range convoy.Vehicles {
		total += vehicle.PayloadKG
	}
	return total
}

func ConvoyCapabilities(convoy domain.Convoy) []string {
	seen := map[string]struct{}{}
	for _, vehicle := range convoy.Vehicles {
		for _, capability := range vehicle.Capabilities {
			seen[capability] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for capability := range seen {
		result = append(result, capability)
	}
	sort.Strings(result)
	return result
}
