package planner_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/planner"
)

func routes(now time.Time) []domain.RouteCandidate {
	return []domain.RouteCandidate{
		{ID: "ROUTE-LONG", Origin: "Depot", Destination: "Shelter", DistanceKM: 55, ExpectedMinutes: 95, FloodDepthCM: 5, BridgeRisk: 10, LandslideRisk: 10, LastObservedAt: now, ObservationSource: "patrol"},
		{ID: "ROUTE-SHORT", Origin: "Depot", Destination: "Shelter", DistanceKM: 30, ExpectedMinutes: 45, FloodDepthCM: 9, BridgeRisk: 12, LandslideRisk: 8, LastObservedAt: now, ObservationSource: "drone"},
		{ID: "ROUTE-RISKY", Origin: "Depot", Destination: "Shelter", DistanceKM: 22, ExpectedMinutes: 35, FloodDepthCM: 70, BridgeRisk: 20, LandslideRisk: 10, LastObservedAt: now, ObservationSource: "camera"},
	}
}

func TestRankRoutesPreservesSubmittedOrder(t *testing.T) {
	now := time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)
	candidates := routes(now)
	want := []string{candidates[0].ID, candidates[1].ID, candidates[2].ID}
	scores, err := planner.RankRoutes(candidates, planner.DefaultPolicy(), now)
	if err != nil {
		t.Fatalf("RankRoutes: %v", err)
	}
	if scores[0].Route.ID == "ROUTE-RISKY" || scores[0].Disqualified {
		t.Fatalf("unsafe route ranked first: %+v", scores[0])
	}
	for index, candidate := range candidates {
		if candidate.ID != want[index] {
			t.Fatalf("candidate order changed at %d: got %s want %s", index, candidate.ID, want[index])
		}
	}
}

func TestRankRoutesRejectsStaleObservations(t *testing.T) {
	now := time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)
	candidates := routes(now)
	for index := range candidates {
		candidates[index].LastObservedAt = now.Add(-2 * time.Hour)
	}
	scores, err := planner.RankRoutes(candidates, planner.DefaultPolicy(), now)
	if !errors.Is(err, domain.ErrRouteUnavailable) {
		t.Fatalf("expected ErrRouteUnavailable, got %v", err)
	}
	for _, score := range scores {
		if !score.Disqualified {
			t.Fatalf("stale route was not disqualified: %+v", score)
		}
	}
}

func TestTrafficObservationStopsWhenRequestIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	err := planner.WaitTrafficWindow(ctx, 2*time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 300*time.Millisecond {
		t.Fatalf("canceled observation took too long: %s", elapsed)
	}
}

func TestTrafficObservationCompletesNormally(t *testing.T) {
	started := time.Now()
	if err := planner.WaitTrafficWindow(context.Background(), 20*time.Millisecond); err != nil {
		t.Fatalf("WaitTrafficWindow: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 15*time.Millisecond {
		t.Fatalf("observation returned before delay: %s", elapsed)
	}
}
