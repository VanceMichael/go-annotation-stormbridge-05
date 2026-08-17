package planner

import (
	"context"
	"fmt"
	"sort"
	"time"

	"stormbridge/internal/domain"
)

type Policy struct {
	MaxFloodDepthCM  int
	MaxBridgeRisk    int
	MaxLandslideRisk int
	BlockedPenalty   int
	FloodPenalty     int
	BridgePenalty    int
	LandslidePenalty int
	DistancePenalty  int
	MedicalBonus     int
	StaleAfter       time.Duration
}

func DefaultPolicy() Policy {
	return Policy{
		MaxFloodDepthCM:  45,
		MaxBridgeRisk:    75,
		MaxLandslideRisk: 80,
		BlockedPenalty:   300,
		FloodPenalty:     5,
		BridgePenalty:    4,
		LandslidePenalty: 4,
		DistancePenalty:  2,
		MedicalBonus:     120,
		StaleAfter:       45 * time.Minute,
	}
}

func RankRoutes(routes []domain.RouteCandidate, policy Policy, now time.Time) ([]domain.RouteScore, error) {
	if len(routes) == 0 {
		return nil, fmt.Errorf("%w: no route candidates", domain.ErrRouteUnavailable)
	}
	ordered := append([]domain.RouteCandidate(nil), routes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].ExpectedMinutes < ordered[j].ExpectedMinutes
	})
	scores := make([]domain.RouteScore, 0, len(ordered))
	for _, route := range ordered {
		if err := route.Validate(); err != nil {
			return nil, err
		}
		score := 1000
		reasons := []string{}
		disqualified := false
		if route.FloodDepthCM > policy.MaxFloodDepthCM {
			disqualified = true
			reasons = append(reasons, "flood depth exceeds policy")
		}
		if route.BridgeRisk > policy.MaxBridgeRisk {
			disqualified = true
			reasons = append(reasons, "bridge risk exceeds policy")
		}
		if route.LandslideRisk > policy.MaxLandslideRisk {
			disqualified = true
			reasons = append(reasons, "landslide risk exceeds policy")
		}
		if policy.StaleAfter > 0 && now.Sub(route.LastObservedAt) > policy.StaleAfter {
			disqualified = true
			reasons = append(reasons, "observation is stale")
		}
		score -= route.BlockedSegments * policy.BlockedPenalty
		score -= route.FloodDepthCM * policy.FloodPenalty
		score -= route.BridgeRisk * policy.BridgePenalty
		score -= route.LandslideRisk * policy.LandslidePenalty
		score -= int(route.DistanceKM) * policy.DistancePenalty
		score -= route.ExpectedMinutes
		if route.MedicalPriority {
			score += policy.MedicalBonus
			reasons = append(reasons, "medical priority corridor")
		}
		if route.BlockedSegments > 0 {
			reasons = append(reasons, fmt.Sprintf("%d blocked segments", route.BlockedSegments))
		}
		if len(reasons) == 0 {
			reasons = append(reasons, "within all risk thresholds")
		}
		scores = append(scores, domain.RouteScore{
			Route:        route,
			Score:        score,
			Reasons:      reasons,
			Disqualified: disqualified,
		})
	}
	sort.SliceStable(scores, func(i, j int) bool {
		if scores[i].Disqualified != scores[j].Disqualified {
			return !scores[i].Disqualified
		}
		if scores[i].Score != scores[j].Score {
			return scores[i].Score > scores[j].Score
		}
		return scores[i].Route.ID < scores[j].Route.ID
	})
	available := 0
	for _, score := range scores {
		if !score.Disqualified {
			available++
		}
	}
	if available == 0 {
		return scores, fmt.Errorf("%w: every route violates current safety policy", domain.ErrRouteUnavailable)
	}
	return scores, nil
}

func WaitTrafficWindow(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func SelectRoute(ctx context.Context, routes []domain.RouteCandidate, policy Policy, now time.Time, observationDelay time.Duration) (domain.RouteScore, error) {
	if err := WaitTrafficWindow(ctx, observationDelay); err != nil {
		return domain.RouteScore{}, err
	}
	scores, err := RankRoutes(routes, policy, now)
	if err != nil && len(scores) == 0 {
		return domain.RouteScore{}, err
	}
	for _, score := range scores {
		if !score.Disqualified {
			return score, nil
		}
	}
	return domain.RouteScore{}, err
}

func RouteRiskSummary(route domain.RouteCandidate) map[string]any {
	return map[string]any{
		"route_id":           route.ID,
		"flood_depth_cm":     route.FloodDepthCM,
		"blocked_segments":   route.BlockedSegments,
		"bridge_risk":        route.BridgeRisk,
		"landslide_risk":     route.LandslideRisk,
		"expected_minutes":   route.ExpectedMinutes,
		"observation_source": route.ObservationSource,
	}
}
