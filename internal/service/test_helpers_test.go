package service_test

import (
	"path/filepath"
	"testing"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/planner"
	"stormbridge/internal/service"
	"stormbridge/internal/store"
)

type fixture struct {
	db        *store.Store
	incidents *service.IncidentService
	inventory *service.InventoryService
	convoys   *service.ConvoyService
	shelters  *service.ShelterService
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	result := fixture{
		db: db, incidents: service.NewIncidentService(db), inventory: service.NewInventoryService(db),
		convoys: service.NewConvoyService(db, planner.DefaultPolicy()), shelters: service.NewShelterService(db),
	}
	_, err = result.incidents.Report("test", service.ReportIncidentInput{
		ID: "INC-TEST-01", Title: "Flood response", County: "North River", Township: "Pine Ford",
		Latitude: 47.1, Longitude: 128.2, Severity: domain.SeverityHigh, PopulationAtRisk: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = result.inventory.Stock("test", service.StockInput{
		SKU: "WATER-1L", Name: "Water", Unit: "bottle", Warehouse: "Central", OnHand: 100, ReorderPoint: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = result.shelters.Register("test", domain.Shelter{
		ID: "SH-TEST-01", Name: "Sports Hall", County: "North River", Location: domain.GeoPoint{Latitude: 47.2, Longitude: 128.3},
		Status: domain.ShelterOpen, Capacity: 500, MedicalBeds: 20, AccessibleBeds: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = result.convoys.Register("test", domain.Convoy{
		ID: "CV-TEST-01", Name: "Test convoy", Status: domain.ConvoyReady,
		Vehicles: []domain.Vehicle{{ID: "TRUCK-01", Registration: "NR-T01", PayloadKG: 5000, DriverName: "Driver", DriverPhone: "13700000000"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []domain.RouteCandidate{
		{ID: "RT-TEST-A", Origin: "Central", Destination: "SH-TEST-01", DistanceKM: 30, ExpectedMinutes: 45, FloodDepthCM: 5, BridgeRisk: 10, LandslideRisk: 10, LastObservedAt: time.Now().UTC(), ObservationSource: "patrol"},
		{ID: "RT-TEST-B", Origin: "Central", Destination: "SH-TEST-01", DistanceKM: 35, ExpectedMinutes: 50, FloodDepthCM: 8, BridgeRisk: 12, LandslideRisk: 8, LastObservedAt: time.Now().UTC(), ObservationSource: "drone"},
	} {
		if err := db.PutRoute("test", route); err != nil {
			t.Fatal(err)
		}
	}
	return result
}
