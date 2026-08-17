package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"stormbridge/internal/domain"
	"stormbridge/internal/store"
)

func incident() domain.Incident {
	return domain.Incident{
		ID: "INC-TEST-01", Title: "Village road flooded", County: "North River", Township: "Pine Ford",
		Location: domain.GeoPoint{Latitude: 47.1, Longitude: 128.2}, Severity: domain.SeverityHigh,
		Status: domain.IncidentReported, PopulationAtRisk: 40,
	}
}

func TestDuplicateIncidentKeepsMachineReadableCause(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.CreateIncident("test", incident()); err != nil {
		t.Fatalf("first CreateIncident: %v", err)
	}
	err = db.CreateIncident("test", incident())
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("duplicate cause was lost: %v", err)
	}
}

func TestSnapshotSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CreateIncident("test", incident()); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Incident("INC-TEST-01")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != incident().Title || got.Version != 1 {
		t.Fatalf("unexpected persisted incident: %+v", got)
	}
}

func TestFailedUpdateDoesNotChangeRevision(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	before, _ := db.Snapshot()
	err = db.Update("test", "invalid", func(snapshot *domain.Snapshot) error {
		return domain.ErrConflict
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	after, _ := db.Snapshot()
	if after.Revision != before.Revision {
		t.Fatalf("failed update changed revision: before=%d after=%d", before.Revision, after.Revision)
	}
}
