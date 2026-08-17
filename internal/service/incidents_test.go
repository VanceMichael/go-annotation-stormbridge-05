package service_test

import (
	"errors"
	"testing"

	"stormbridge/internal/domain"
)

func TestIncidentTransitionUsesOptimisticVersion(t *testing.T) {
	fixture := newFixture(t)
	incident, err := fixture.db.Incident("INC-TEST-01")
	if err != nil {
		t.Fatal(err)
	}
	updated, err := fixture.incidents.Transition("test", incident.ID, domain.IncidentAssessing, incident.Version)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != domain.IncidentAssessing || updated.Version != incident.Version+1 {
		t.Fatalf("unexpected transition result: %+v", updated)
	}
	_, err = fixture.incidents.Transition("test", incident.ID, domain.IncidentMobilizing, incident.Version)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected stale version conflict, got %v", err)
	}
}

func TestShelterAdmissionCannotExceedCapacity(t *testing.T) {
	fixture := newFixture(t)
	if _, err := fixture.shelters.Admit("test", "SH-TEST-01", 500, 20); err != nil {
		t.Fatal(err)
	}
	_, err := fixture.shelters.Admit("test", "SH-TEST-01", 1, 0)
	if !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrCapacityExceeded) {
		t.Fatalf("expected capacity rejection, got %v", err)
	}
}
