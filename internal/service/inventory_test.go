package service_test

import (
	"fmt"
	"testing"

	"stormbridge/internal/service"
)

func TestReserveBatchNeverExceedsAvailableStock(t *testing.T) {
	fixture := newFixture(t)
	requests := make([]service.ReserveRequest, 8)
	for index := range requests {
		requests[index] = service.ReserveRequest{
			ReservationID: fmt.Sprintf("RSV-%02d", index+1),
			IncidentID:    "INC-TEST-01",
			SKU:           "WATER-1L",
			Quantity:      25,
			RequestedBy:   "dispatcher",
		}
	}
	results, err := fixture.inventory.ReserveBatch("test", requests)
	if err != nil {
		t.Fatalf("ReserveBatch: %v", err)
	}
	granted := 0
	for _, result := range results {
		if result.Granted {
			granted++
		}
	}
	if granted != 4 {
		t.Fatalf("granted %d reservations, want 4", granted)
	}
	item, err := fixture.db.InventoryItem("WATER-1L")
	if err != nil {
		t.Fatal(err)
	}
	if item.Reserved != 100 || item.Available() != 0 {
		t.Fatalf("stock exceeded: on_hand=%d reserved=%d available=%d", item.OnHand, item.Reserved, item.Available())
	}
}

func TestReleaseReturnsStockToAvailability(t *testing.T) {
	fixture := newFixture(t)
	reservation, err := fixture.inventory.Reserve("test", service.ReserveRequest{
		ReservationID: "RSV-RELEASE", IncidentID: "INC-TEST-01", SKU: "WATER-1L", Quantity: 30, RequestedBy: "dispatcher",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.inventory.Release("test", reservation.ID); err != nil {
		t.Fatal(err)
	}
	item, err := fixture.db.InventoryItem("WATER-1L")
	if err != nil {
		t.Fatal(err)
	}
	if item.Reserved != 0 || item.Available() != 100 {
		t.Fatalf("released stock mismatch: %+v", item)
	}
}

func TestCommitConsumesOnHandAndReservedStock(t *testing.T) {
	fixture := newFixture(t)
	reservation, err := fixture.inventory.Reserve("test", service.ReserveRequest{
		ReservationID: "RSV-COMMIT", IncidentID: "INC-TEST-01", SKU: "WATER-1L", Quantity: 30, RequestedBy: "dispatcher",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.inventory.Commit("test", reservation.ID); err != nil {
		t.Fatal(err)
	}
	item, err := fixture.db.InventoryItem("WATER-1L")
	if err != nil {
		t.Fatal(err)
	}
	if item.OnHand != 70 || item.Reserved != 0 || item.Available() != 70 {
		t.Fatalf("committed stock mismatch: %+v", item)
	}
}
