package service_test

import (
	"context"
	"errors"
	"testing"

	"stormbridge/internal/domain"
	"stormbridge/internal/service"
)

func TestAssignConvoyWithoutShelterReturnsBusinessError(t *testing.T) {
	fixture := newFixture(t)
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("Assign panicked for an incident without a shelter: %v", recovered)
		}
	}()
	_, err := fixture.convoys.Assign(context.Background(), "test", service.AssignmentRequest{
		IncidentID: "INC-TEST-01", ConvoyID: "CV-TEST-01", RouteIDs: []string{"RT-TEST-A"}, IssuedBy: "dispatcher",
	})
	if !errors.Is(err, domain.ErrShelterRequired) {
		t.Fatalf("expected ErrShelterRequired, got %v", err)
	}
}

func TestAssignConvoyPersistsSelectedRouteAndShelter(t *testing.T) {
	fixture := newFixture(t)
	if _, err := fixture.incidents.SetPrimaryShelter("test", "INC-TEST-01", "SH-TEST-01"); err != nil {
		t.Fatal(err)
	}
	assignment, err := fixture.convoys.Assign(context.Background(), "test", service.AssignmentRequest{
		IncidentID: "INC-TEST-01", ConvoyID: "CV-TEST-01", RouteIDs: []string{"RT-TEST-A", "RT-TEST-B"}, IssuedBy: "dispatcher",
	})
	if err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if assignment.Convoy.ShelterID != "SH-TEST-01" || assignment.Order.ShelterID != "SH-TEST-01" {
		t.Fatalf("shelter not persisted: %+v", assignment)
	}
	if assignment.Convoy.RouteID == "" || assignment.Order.RouteID == "" {
		t.Fatalf("route not persisted: %+v", assignment)
	}
	stored, err := fixture.db.Convoy("CV-TEST-01")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != domain.ConvoyAssigned || stored.RouteID != assignment.Route.Route.ID {
		t.Fatalf("stored convoy mismatch: %+v", stored)
	}
}
