package service

import (
	"sort"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/store"
)

type ReportService struct {
	store *store.Store
}

func NewReportService(store *store.Store) *ReportService {
	return &ReportService{store: store}
}

type Dashboard struct {
	Revision             int64           `json:"revision"`
	GeneratedAt          time.Time       `json:"generated_at"`
	OpenIncidents        int             `json:"open_incidents"`
	CriticalIncidents    int             `json:"critical_incidents"`
	PopulationAtRisk     int             `json:"population_at_risk"`
	ShelterCapacity      int             `json:"shelter_capacity"`
	ShelterOccupied      int             `json:"shelter_occupied"`
	MedicalBedsAvailable int             `json:"medical_beds_available"`
	ReadyConvoys         int             `json:"ready_convoys"`
	ActiveConvoys        int             `json:"active_convoys"`
	HeldReservations     int             `json:"held_reservations"`
	Shortages            []Shortage      `json:"shortages"`
	CountySummaries      []CountySummary `json:"county_summaries"`
}

type Shortage struct {
	SKU          string `json:"sku"`
	Warehouse    string `json:"warehouse"`
	Available    int64  `json:"available"`
	ReorderPoint int64  `json:"reorder_point"`
}

type CountySummary struct {
	County           string `json:"county"`
	OpenIncidents    int    `json:"open_incidents"`
	PopulationAtRisk int    `json:"population_at_risk"`
	ShelterCapacity  int    `json:"shelter_capacity"`
	ShelterOccupied  int    `json:"shelter_occupied"`
}

func (s *ReportService) Dashboard() (Dashboard, error) {
	var report Dashboard
	err := s.store.View(func(snapshot domain.Snapshot) error {
		report.Revision = snapshot.Revision
		report.GeneratedAt = snapshot.UpdatedAt
		counties := map[string]*CountySummary{}
		county := func(name string) *CountySummary {
			if counties[name] == nil {
				counties[name] = &CountySummary{County: name}
			}
			return counties[name]
		}
		for _, incident := range snapshot.Incidents {
			if incident.Status != domain.IncidentClosed {
				report.OpenIncidents++
				report.PopulationAtRisk += incident.PopulationAtRisk
				county(incident.County).OpenIncidents++
				county(incident.County).PopulationAtRisk += incident.PopulationAtRisk
				if incident.Severity == domain.SeverityCritical {
					report.CriticalIncidents++
				}
			}
		}
		for _, shelter := range snapshot.Shelters {
			if shelter.Status == domain.ShelterClosed {
				continue
			}
			report.ShelterCapacity += shelter.Capacity
			report.ShelterOccupied += shelter.Occupied
			report.MedicalBedsAvailable += shelter.MedicalBeds - shelter.OccupiedBeds
			county(shelter.County).ShelterCapacity += shelter.Capacity
			county(shelter.County).ShelterOccupied += shelter.Occupied
		}
		for _, convoy := range snapshot.Convoys {
			if convoy.Status == domain.ConvoyReady {
				report.ReadyConvoys++
			} else if convoy.Status != domain.ConvoyUnavailable {
				report.ActiveConvoys++
			}
		}
		for _, reservation := range snapshot.Reservations {
			if reservation.Status == domain.ReservationHeld {
				report.HeldReservations++
			}
		}
		for _, item := range snapshot.Inventory {
			if item.Available() <= item.ReorderPoint {
				report.Shortages = append(report.Shortages, Shortage{
					SKU: item.SKU, Warehouse: item.Warehouse, Available: item.Available(), ReorderPoint: item.ReorderPoint,
				})
			}
		}
		for _, summary := range counties {
			report.CountySummaries = append(report.CountySummaries, *summary)
		}
		sort.Slice(report.Shortages, func(i, j int) bool {
			left := report.Shortages[i].Available - report.Shortages[i].ReorderPoint
			right := report.Shortages[j].Available - report.Shortages[j].ReorderPoint
			if left != right {
				return left < right
			}
			return report.Shortages[i].SKU < report.Shortages[j].SKU
		})
		sort.Slice(report.CountySummaries, func(i, j int) bool {
			return report.CountySummaries[i].County < report.CountySummaries[j].County
		})
		return nil
	})
	return report, err
}
