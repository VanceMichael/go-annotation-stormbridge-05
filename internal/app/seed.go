package app

import (
	"errors"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/planner"
	"stormbridge/internal/service"
	"stormbridge/internal/store"
)

func Seed(store *store.Store) error {
	now := time.Now().UTC().Truncate(time.Second)
	incidents := service.NewIncidentService(store)
	shelters := service.NewShelterService(store)
	inventory := service.NewInventoryService(store)
	convoys := service.NewConvoyService(store, defaultPolicy())
	actor := "system-seed"

	_, err := incidents.Report(actor, service.ReportIncidentInput{
		ID:               "INC-FLOOD-001",
		Title:            "River overflow isolates three villages",
		County:           "North River",
		Township:         "Pine Ford",
		Latitude:         47.312,
		Longitude:        128.774,
		Severity:         domain.SeverityCritical,
		PopulationAtRisk: 860,
		RoadsBlocked:     []string{"County Road 14", "Old Mill Bridge"},
		Needs: []domain.Need{
			{SKU: "WATER-1L", Quantity: 2400, Priority: 5},
			{SKU: "BLANKET", Quantity: 900, Priority: 4},
			{SKU: "MEDKIT", Quantity: 80, Priority: 5},
		},
		Commander: domain.Contact{Name: "Lin Wei", Phone: "13800000001", Role: "incident commander"},
	})
	if err != nil && !errors.Is(err, domain.ErrDuplicate) {
		return err
	}

	_, err = incidents.Report(actor, service.ReportIncidentInput{
		ID:               "INC-LANDSLIDE-002",
		Title:            "Landslide blocks mountain evacuation road",
		County:           "East Ridge",
		Township:         "Cedar Pass",
		Latitude:         46.982,
		Longitude:        129.117,
		Severity:         domain.SeverityHigh,
		PopulationAtRisk: 320,
		RoadsBlocked:     []string{"Provincial Road 8"},
		Needs: []domain.Need{
			{SKU: "RATION", Quantity: 1000, Priority: 4},
			{SKU: "FUEL-D", Quantity: 1200, Priority: 3},
		},
		Commander: domain.Contact{Name: "Zhao Min", Phone: "13800000002", Role: "field coordinator"},
	})
	if err != nil && !errors.Is(err, domain.ErrDuplicate) {
		return err
	}

	shelterInputs := []domain.Shelter{
		{
			ID: "SH-NR-01", Name: "North River Sports Hall", County: "North River",
			Location: domain.GeoPoint{Latitude: 47.291, Longitude: 128.801}, Status: domain.ShelterOpen,
			Capacity: 1200, Occupied: 180, MedicalBeds: 60, OccupiedBeds: 12, AccessibleBeds: 80,
			Contact: domain.Contact{Name: "Chen Yu", Phone: "13900000001", Role: "shelter manager"},
		},
		{
			ID: "SH-ER-01", Name: "East Ridge Vocational School", County: "East Ridge",
			Location: domain.GeoPoint{Latitude: 46.911, Longitude: 129.088}, Status: domain.ShelterOpen,
			Capacity: 600, Occupied: 90, MedicalBeds: 20, OccupiedBeds: 4, AccessibleBeds: 30,
			Contact: domain.Contact{Name: "Sun Li", Phone: "13900000002", Role: "shelter manager"},
		},
	}
	for _, shelter := range shelterInputs {
		if _, err := shelters.Register(actor, shelter); err != nil {
			return err
		}
	}

	stock := []service.StockInput{
		{SKU: "WATER-1L", Name: "Bottled drinking water", Unit: "bottle", Warehouse: "Central Depot", OnHand: 8000, ReorderPoint: 2000, ExpiresAt: now.AddDate(1, 0, 0)},
		{SKU: "BLANKET", Name: "Thermal emergency blanket", Unit: "piece", Warehouse: "Central Depot", OnHand: 2500, ReorderPoint: 500},
		{SKU: "MEDKIT", Name: "Emergency medical kit", Unit: "kit", Warehouse: "Medical Depot", OnHand: 300, ReorderPoint: 100, ExpiresAt: now.AddDate(0, 8, 0)},
		{SKU: "RATION", Name: "Ready-to-eat ration", Unit: "pack", Warehouse: "East Depot", OnHand: 5000, ReorderPoint: 1200, ExpiresAt: now.AddDate(1, 6, 0)},
		{SKU: "FUEL-D", Name: "Diesel fuel", Unit: "litre", Warehouse: "East Depot", OnHand: 12000, ReorderPoint: 3000},
	}
	for _, item := range stock {
		if _, err := inventory.Stock(actor, item); err != nil {
			return err
		}
	}

	convoyInputs := []domain.Convoy{
		{
			ID: "CV-NORTH-01", Name: "North heavy logistics", Status: domain.ConvoyReady,
			Vehicles: []domain.Vehicle{
				{ID: "TRUCK-101", Registration: "NR-A101", PayloadKG: 12000, Capabilities: []string{"high-clearance", "refrigerated"}, DriverName: "Han Qiang", DriverPhone: "13700000001", CurrentOdometer: 82000},
				{ID: "TRUCK-102", Registration: "NR-A102", PayloadKG: 10000, Capabilities: []string{"high-clearance"}, DriverName: "Ma Jun", DriverPhone: "13700000002", CurrentOdometer: 76000},
			},
		},
		{
			ID: "CV-MED-01", Name: "Medical rapid response", Status: domain.ConvoyReady,
			Vehicles: []domain.Vehicle{
				{ID: "AMB-201", Registration: "NR-M201", PayloadKG: 1800, Capabilities: []string{"medical", "satellite"}, DriverName: "Wang Rui", DriverPhone: "13700000003", CurrentOdometer: 42000},
				{ID: "VAN-202", Registration: "NR-M202", PayloadKG: 2500, Capabilities: []string{"medical", "refrigerated"}, DriverName: "Liu Fang", DriverPhone: "13700000004", CurrentOdometer: 39000},
			},
		},
	}
	for _, convoy := range convoyInputs {
		if _, err := convoys.Register(actor, convoy); err != nil {
			return err
		}
	}

	routes := []domain.RouteCandidate{
		{ID: "RT-NR-A", Origin: "Central Depot", Destination: "SH-NR-01", DistanceKM: 42.5, ExpectedMinutes: 68, FloodDepthCM: 18, BlockedSegments: 0, BridgeRisk: 24, LandslideRisk: 15, MedicalPriority: true, LastObservedAt: now, ObservationSource: "road patrol"},
		{ID: "RT-NR-B", Origin: "Central Depot", Destination: "SH-NR-01", DistanceKM: 37.2, ExpectedMinutes: 61, FloodDepthCM: 32, BlockedSegments: 1, BridgeRisk: 48, LandslideRisk: 12, LastObservedAt: now, ObservationSource: "drone survey"},
		{ID: "RT-ER-A", Origin: "East Depot", Destination: "SH-ER-01", DistanceKM: 55.8, ExpectedMinutes: 92, FloodDepthCM: 8, BlockedSegments: 0, BridgeRisk: 20, LandslideRisk: 35, LastObservedAt: now, ObservationSource: "transport bureau"},
	}
	for _, route := range routes {
		if err := store.PutRoute(actor, route); err != nil {
			return err
		}
	}

	if _, err := incidents.SetPrimaryShelter(actor, "INC-FLOOD-001", "SH-NR-01"); err != nil {
		return err
	}
	return nil
}

func defaultPolicy() planner.Policy {
	return planner.DefaultPolicy()
}
