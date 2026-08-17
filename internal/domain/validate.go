package domain

import (
	"fmt"
	"regexp"
	"strings"
)

var identifierPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,63}$`)

func validateIdentifier(kind, value string) error {
	if !identifierPattern.MatchString(value) {
		return fmt.Errorf("%w: %s %q must match %s", ErrInvalid, kind, value, identifierPattern)
	}
	return nil
}

func (p GeoPoint) Validate() error {
	if p.Latitude < -90 || p.Latitude > 90 {
		return fmt.Errorf("%w: latitude %.6f is outside [-90,90]", ErrInvalid, p.Latitude)
	}
	if p.Longitude < -180 || p.Longitude > 180 {
		return fmt.Errorf("%w: longitude %.6f is outside [-180,180]", ErrInvalid, p.Longitude)
	}
	return nil
}

func (c Contact) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("%w: contact name is required", ErrInvalid)
	}
	if strings.TrimSpace(c.Role) == "" {
		return fmt.Errorf("%w: contact role is required", ErrInvalid)
	}
	if len(strings.TrimSpace(c.Phone)) < 7 {
		return fmt.Errorf("%w: contact phone is too short", ErrInvalid)
	}
	return nil
}

func (n Need) Validate() error {
	if err := validateIdentifier("need sku", NormalizeSKU(n.SKU)); err != nil {
		return err
	}
	if n.Quantity <= 0 {
		return fmt.Errorf("%w: need quantity must be positive", ErrInvalid)
	}
	if n.Priority < 1 || n.Priority > 5 {
		return fmt.Errorf("%w: need priority must be within [1,5]", ErrInvalid)
	}
	return nil
}

func (i Incident) Validate() error {
	if err := validateIdentifier("incident id", NormalizeIncidentID(i.ID)); err != nil {
		return err
	}
	if strings.TrimSpace(i.Title) == "" {
		return fmt.Errorf("%w: incident title is required", ErrInvalid)
	}
	if strings.TrimSpace(i.County) == "" || strings.TrimSpace(i.Township) == "" {
		return fmt.Errorf("%w: incident county and township are required", ErrInvalid)
	}
	if err := i.Location.Validate(); err != nil {
		return fmt.Errorf("incident %s location: %w", i.ID, err)
	}
	switch i.Severity {
	case SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical:
	default:
		return fmt.Errorf("%w: unsupported incident severity %q", ErrInvalid, i.Severity)
	}
	switch i.Status {
	case IncidentReported, IncidentAssessing, IncidentMobilizing, IncidentActive, IncidentContained, IncidentClosed:
	default:
		return fmt.Errorf("%w: unsupported incident status %q", ErrInvalid, i.Status)
	}
	if i.PopulationAtRisk < 0 {
		return fmt.Errorf("%w: population at risk cannot be negative", ErrInvalid)
	}
	for index, need := range i.Needs {
		if err := need.Validate(); err != nil {
			return fmt.Errorf("incident %s need %d: %w", i.ID, index, err)
		}
	}
	if i.Commander.Name != "" {
		if err := i.Commander.Validate(); err != nil {
			return fmt.Errorf("incident %s commander: %w", i.ID, err)
		}
	}
	return nil
}

func (s Shelter) Validate() error {
	if err := validateIdentifier("shelter id", NormalizeShelterID(s.ID)); err != nil {
		return err
	}
	if strings.TrimSpace(s.Name) == "" || strings.TrimSpace(s.County) == "" {
		return fmt.Errorf("%w: shelter name and county are required", ErrInvalid)
	}
	if err := s.Location.Validate(); err != nil {
		return fmt.Errorf("shelter %s location: %w", s.ID, err)
	}
	switch s.Status {
	case ShelterStandby, ShelterOpen, ShelterFull, ShelterClosed:
	default:
		return fmt.Errorf("%w: unsupported shelter status %q", ErrInvalid, s.Status)
	}
	if s.Capacity <= 0 || s.Occupied < 0 || s.Occupied > s.Capacity {
		return fmt.Errorf("%w: invalid shelter occupancy %d/%d", ErrInvalid, s.Occupied, s.Capacity)
	}
	if s.MedicalBeds < 0 || s.OccupiedBeds < 0 || s.OccupiedBeds > s.MedicalBeds {
		return fmt.Errorf("%w: invalid medical bed occupancy %d/%d", ErrInvalid, s.OccupiedBeds, s.MedicalBeds)
	}
	if s.AccessibleBeds < 0 || s.AccessibleBeds > s.Capacity {
		return fmt.Errorf("%w: invalid accessible bed count", ErrInvalid)
	}
	if s.Contact.Name != "" {
		if err := s.Contact.Validate(); err != nil {
			return fmt.Errorf("shelter %s contact: %w", s.ID, err)
		}
	}
	return nil
}

func (i InventoryItem) Validate() error {
	if err := validateIdentifier("inventory sku", NormalizeSKU(i.SKU)); err != nil {
		return err
	}
	if strings.TrimSpace(i.Name) == "" || strings.TrimSpace(i.Unit) == "" || strings.TrimSpace(i.Warehouse) == "" {
		return fmt.Errorf("%w: inventory name, unit, and warehouse are required", ErrInvalid)
	}
	if i.OnHand < 0 || i.Reserved < 0 || i.Reserved > i.OnHand {
		return fmt.Errorf("%w: invalid inventory stock on_hand=%d reserved=%d", ErrInvalid, i.OnHand, i.Reserved)
	}
	if i.ReorderPoint < 0 {
		return fmt.Errorf("%w: reorder point cannot be negative", ErrInvalid)
	}
	return nil
}

func (r Reservation) Validate() error {
	if err := validateIdentifier("reservation id", normalizeID(r.ID)); err != nil {
		return err
	}
	if err := validateIdentifier("reservation incident id", NormalizeIncidentID(r.IncidentID)); err != nil {
		return err
	}
	if err := validateIdentifier("reservation sku", NormalizeSKU(r.SKU)); err != nil {
		return err
	}
	if r.Quantity <= 0 {
		return fmt.Errorf("%w: reservation quantity must be positive", ErrInvalid)
	}
	switch r.Status {
	case ReservationHeld, ReservationCommitted, ReservationReleased:
	default:
		return fmt.Errorf("%w: unsupported reservation status %q", ErrInvalid, r.Status)
	}
	if strings.TrimSpace(r.RequestedBy) == "" {
		return fmt.Errorf("%w: requested_by is required", ErrInvalid)
	}
	return nil
}

func (v Vehicle) Validate() error {
	if err := validateIdentifier("vehicle id", normalizeID(v.ID)); err != nil {
		return err
	}
	if strings.TrimSpace(v.Registration) == "" || strings.TrimSpace(v.DriverName) == "" {
		return fmt.Errorf("%w: vehicle registration and driver are required", ErrInvalid)
	}
	if v.PayloadKG <= 0 || v.CurrentOdometer < 0 {
		return fmt.Errorf("%w: invalid vehicle payload or odometer", ErrInvalid)
	}
	return nil
}

func (c Convoy) Validate() error {
	if err := validateIdentifier("convoy id", NormalizeConvoyID(c.ID)); err != nil {
		return err
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("%w: convoy name is required", ErrInvalid)
	}
	switch c.Status {
	case ConvoyReady, ConvoyAssigned, ConvoyInTransit, ConvoyAtSite, ConvoyReturning, ConvoyUnavailable:
	default:
		return fmt.Errorf("%w: unsupported convoy status %q", ErrInvalid, c.Status)
	}
	if len(c.Vehicles) == 0 {
		return fmt.Errorf("%w: convoy must have at least one vehicle", ErrInvalid)
	}
	seen := map[string]struct{}{}
	for _, vehicle := range c.Vehicles {
		if err := vehicle.Validate(); err != nil {
			return fmt.Errorf("convoy %s: %w", c.ID, err)
		}
		id := normalizeID(vehicle.ID)
		if _, exists := seen[id]; exists {
			return fmt.Errorf("%w: duplicate vehicle %s", ErrDuplicate, id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func (r RouteCandidate) Validate() error {
	if err := validateIdentifier("route id", normalizeID(r.ID)); err != nil {
		return err
	}
	if strings.TrimSpace(r.Origin) == "" || strings.TrimSpace(r.Destination) == "" {
		return fmt.Errorf("%w: route origin and destination are required", ErrInvalid)
	}
	if r.DistanceKM <= 0 || r.ExpectedMinutes <= 0 {
		return fmt.Errorf("%w: route distance and duration must be positive", ErrInvalid)
	}
	if r.FloodDepthCM < 0 || r.BlockedSegments < 0 || r.BridgeRisk < 0 || r.BridgeRisk > 100 || r.LandslideRisk < 0 || r.LandslideRisk > 100 {
		return fmt.Errorf("%w: route risk values are invalid", ErrInvalid)
	}
	return nil
}

var incidentTransitions = map[IncidentStatus]map[IncidentStatus]bool{
	IncidentReported:   {IncidentAssessing: true, IncidentClosed: true},
	IncidentAssessing:  {IncidentMobilizing: true, IncidentClosed: true},
	IncidentMobilizing: {IncidentActive: true, IncidentContained: true},
	IncidentActive:     {IncidentContained: true},
	IncidentContained:  {IncidentActive: true, IncidentClosed: true},
	IncidentClosed:     {},
}

func CanTransitionIncident(from, to IncidentStatus) bool {
	return incidentTransitions[from][to]
}
