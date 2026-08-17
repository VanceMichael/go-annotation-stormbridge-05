package domain

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type IncidentStatus string

const (
	IncidentReported   IncidentStatus = "reported"
	IncidentAssessing  IncidentStatus = "assessing"
	IncidentMobilizing IncidentStatus = "mobilizing"
	IncidentActive     IncidentStatus = "active"
	IncidentContained  IncidentStatus = "contained"
	IncidentClosed     IncidentStatus = "closed"
)

type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

type ShelterStatus string

const (
	ShelterStandby ShelterStatus = "standby"
	ShelterOpen    ShelterStatus = "open"
	ShelterFull    ShelterStatus = "full"
	ShelterClosed  ShelterStatus = "closed"
)

type ConvoyStatus string

const (
	ConvoyReady       ConvoyStatus = "ready"
	ConvoyAssigned    ConvoyStatus = "assigned"
	ConvoyInTransit   ConvoyStatus = "in_transit"
	ConvoyAtSite      ConvoyStatus = "at_site"
	ConvoyReturning   ConvoyStatus = "returning"
	ConvoyUnavailable ConvoyStatus = "unavailable"
)

type ReservationStatus string

const (
	ReservationHeld      ReservationStatus = "held"
	ReservationCommitted ReservationStatus = "committed"
	ReservationReleased  ReservationStatus = "released"
)

type GeoPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type Contact struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
	Role  string `json:"role"`
}

type Incident struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	County           string         `json:"county"`
	Township         string         `json:"township"`
	Location         GeoPoint       `json:"location"`
	Severity         Severity       `json:"severity"`
	Status           IncidentStatus `json:"status"`
	PopulationAtRisk int            `json:"population_at_risk"`
	RoadsBlocked     []string       `json:"roads_blocked"`
	Needs            []Need         `json:"needs"`
	PrimaryShelterID string         `json:"primary_shelter_id,omitempty"`
	Commander        Contact        `json:"commander"`
	ReportedAt       time.Time      `json:"reported_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	Version          int64          `json:"version"`
}

type Need struct {
	SKU      string `json:"sku"`
	Quantity int64  `json:"quantity"`
	Priority int    `json:"priority"`
	Note     string `json:"note,omitempty"`
}

type Shelter struct {
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	County         string        `json:"county"`
	Location       GeoPoint      `json:"location"`
	Status         ShelterStatus `json:"status"`
	Capacity       int           `json:"capacity"`
	Occupied       int           `json:"occupied"`
	MedicalBeds    int           `json:"medical_beds"`
	OccupiedBeds   int           `json:"occupied_beds"`
	AccessibleBeds int           `json:"accessible_beds"`
	Contact        Contact       `json:"contact"`
	UpdatedAt      time.Time     `json:"updated_at"`
	Version        int64         `json:"version"`
}

type InventoryItem struct {
	SKU          string    `json:"sku"`
	Name         string    `json:"name"`
	Unit         string    `json:"unit"`
	Warehouse    string    `json:"warehouse"`
	OnHand       int64     `json:"on_hand"`
	Reserved     int64     `json:"reserved"`
	ReorderPoint int64     `json:"reorder_point"`
	ExpiresAt    time.Time `json:"expires_at,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
	Version      int64     `json:"version"`
}

func (i InventoryItem) Available() int64 {
	return i.OnHand - i.Reserved
}

type Reservation struct {
	ID          string            `json:"id"`
	IncidentID  string            `json:"incident_id"`
	SKU         string            `json:"sku"`
	Quantity    int64             `json:"quantity"`
	Status      ReservationStatus `json:"status"`
	RequestedBy string            `json:"requested_by"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	Version     int64             `json:"version"`
}

type Vehicle struct {
	ID              string   `json:"id"`
	Registration    string   `json:"registration"`
	PayloadKG       int64    `json:"payload_kg"`
	Capabilities    []string `json:"capabilities"`
	DriverName      string   `json:"driver_name"`
	DriverPhone     string   `json:"driver_phone"`
	CurrentOdometer int64    `json:"current_odometer"`
}

type Convoy struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Status          ConvoyStatus `json:"status"`
	Vehicles        []Vehicle    `json:"vehicles"`
	IncidentID      string       `json:"incident_id,omitempty"`
	ShelterID       string       `json:"shelter_id,omitempty"`
	RouteID         string       `json:"route_id,omitempty"`
	DepartureAt     time.Time    `json:"departure_at,omitempty"`
	ExpectedArrival time.Time    `json:"expected_arrival,omitempty"`
	UpdatedAt       time.Time    `json:"updated_at"`
	Version         int64        `json:"version"`
}

type RouteCandidate struct {
	ID                string    `json:"id"`
	Origin            string    `json:"origin"`
	Destination       string    `json:"destination"`
	DistanceKM        float64   `json:"distance_km"`
	ExpectedMinutes   int       `json:"expected_minutes"`
	FloodDepthCM      int       `json:"flood_depth_cm"`
	BlockedSegments   int       `json:"blocked_segments"`
	BridgeRisk        int       `json:"bridge_risk"`
	LandslideRisk     int       `json:"landslide_risk"`
	MedicalPriority   bool      `json:"medical_priority"`
	LastObservedAt    time.Time `json:"last_observed_at"`
	ObservationSource string    `json:"observation_source"`
}

type RouteScore struct {
	Route        RouteCandidate `json:"route"`
	Score        int            `json:"score"`
	Reasons      []string       `json:"reasons"`
	Disqualified bool           `json:"disqualified"`
}

type DispatchOrder struct {
	ID             string    `json:"id"`
	IncidentID     string    `json:"incident_id"`
	ConvoyID       string    `json:"convoy_id"`
	ShelterID      string    `json:"shelter_id"`
	RouteID        string    `json:"route_id"`
	ReservationIDs []string  `json:"reservation_ids"`
	IssuedBy       string    `json:"issued_by"`
	IssuedAt       time.Time `json:"issued_at"`
	Notes          string    `json:"notes,omitempty"`
	Version        int64     `json:"version"`
}

type AuditEvent struct {
	ID         string         `json:"id"`
	Actor      string         `json:"actor"`
	Action     string         `json:"action"`
	EntityType string         `json:"entity_type"`
	EntityID   string         `json:"entity_id"`
	At         time.Time      `json:"at"`
	Details    map[string]any `json:"details,omitempty"`
}

type Snapshot struct {
	SchemaVersion int                       `json:"schema_version"`
	Revision      int64                     `json:"revision"`
	Incidents     map[string]Incident       `json:"incidents"`
	Shelters      map[string]Shelter        `json:"shelters"`
	Inventory     map[string]InventoryItem  `json:"inventory"`
	Reservations  map[string]Reservation    `json:"reservations"`
	Convoys       map[string]Convoy         `json:"convoys"`
	Routes        map[string]RouteCandidate `json:"routes"`
	Dispatches    map[string]DispatchOrder  `json:"dispatches"`
	Audit         []AuditEvent              `json:"audit"`
	UpdatedAt     time.Time                 `json:"updated_at"`
}

func NewSnapshot(now time.Time) Snapshot {
	return Snapshot{
		SchemaVersion: 1,
		Incidents:     map[string]Incident{},
		Shelters:      map[string]Shelter{},
		Inventory:     map[string]InventoryItem{},
		Reservations:  map[string]Reservation{},
		Convoys:       map[string]Convoy{},
		Routes:        map[string]RouteCandidate{},
		Dispatches:    map[string]DispatchOrder{},
		Audit:         []AuditEvent{},
		UpdatedAt:     now.UTC(),
	}
}

func (s *Snapshot) Normalize(now time.Time) {
	if s.SchemaVersion == 0 {
		s.SchemaVersion = 1
	}
	if s.Incidents == nil {
		s.Incidents = map[string]Incident{}
	}
	if s.Shelters == nil {
		s.Shelters = map[string]Shelter{}
	}
	if s.Inventory == nil {
		s.Inventory = map[string]InventoryItem{}
	}
	if s.Reservations == nil {
		s.Reservations = map[string]Reservation{}
	}
	if s.Convoys == nil {
		s.Convoys = map[string]Convoy{}
	}
	if s.Routes == nil {
		s.Routes = map[string]RouteCandidate{}
	}
	if s.Dispatches == nil {
		s.Dispatches = map[string]DispatchOrder{}
	}
	if s.Audit == nil {
		s.Audit = []AuditEvent{}
	}
	s.UpdatedAt = now.UTC()
}

func (s Snapshot) Validate() error {
	if s.SchemaVersion != 1 {
		return fmt.Errorf("%w: unsupported schema version %d", ErrInvalid, s.SchemaVersion)
	}
	for id, incident := range s.Incidents {
		if id != incident.ID {
			return fmt.Errorf("%w: incident key %q does not match id %q", ErrInvalid, id, incident.ID)
		}
		if err := incident.Validate(); err != nil {
			return err
		}
	}
	for id, shelter := range s.Shelters {
		if id != shelter.ID {
			return fmt.Errorf("%w: shelter key %q does not match id %q", ErrInvalid, id, shelter.ID)
		}
		if err := shelter.Validate(); err != nil {
			return err
		}
	}
	for sku, item := range s.Inventory {
		if sku != item.SKU {
			return fmt.Errorf("%w: inventory key %q does not match sku %q", ErrInvalid, sku, item.SKU)
		}
		if err := item.Validate(); err != nil {
			return err
		}
	}
	for id, reservation := range s.Reservations {
		if id != reservation.ID {
			return fmt.Errorf("%w: reservation key %q does not match id %q", ErrInvalid, id, reservation.ID)
		}
		if err := reservation.Validate(); err != nil {
			return err
		}
	}
	for id, convoy := range s.Convoys {
		if id != convoy.ID {
			return fmt.Errorf("%w: convoy key %q does not match id %q", ErrInvalid, id, convoy.ID)
		}
		if err := convoy.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (s Snapshot) SortedIncidentIDs() []string {
	ids := make([]string, 0, len(s.Incidents))
	for id := range s.Incidents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (s Snapshot) SortedShelterIDs() []string {
	ids := make([]string, 0, len(s.Shelters))
	for id := range s.Shelters {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func normalizeID(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func NormalizeIncidentID(value string) string { return normalizeID(value) }
func NormalizeShelterID(value string) string  { return normalizeID(value) }
func NormalizeConvoyID(value string) string   { return normalizeID(value) }
func NormalizeSKU(value string) string        { return normalizeID(value) }
