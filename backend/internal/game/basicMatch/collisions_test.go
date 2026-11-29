package basicMatch

import (
	"math"
	"testing"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/game/envphysics"
	"space-tactics-server/internal/models"
)

func newCollisionTestMatch() *MatchState {
	cfg := models.ModeConfigSnapshot{
		Ruleset: models.GameModeRuleset{
			ModeKey:           "basic_match",
			StartingResources: map[string]int{},
		},
		Units: map[string]models.ResolvedModeUnitConfig{
			"flagship": {
				WeightClass: 5,
				ShieldBase:  1000,
				HullBase:    1000,
			},
			"viper_interceptor": {
				WeightClass: 1,
				ShieldBase:  100,
				HullBase:    100,
			},
			"gun_emplacement": {
				WeightClass: 5,
				ShieldBase:  500,
				HullBase:    500,
			},
		},
	}
	return NewMatchState("basic_match", cfg, nil)
}

func TestResolveUnitCollisionsAsymmetricMassDominance(t *testing.T) {
	m := newCollisionTestMatch()
	flagship, err := m.SpawnUnit("factionA", "flagship", ai.Vec2{X: 1000, Y: 1000}, 0, 0, 0, false, "")
	if err != nil {
		t.Fatalf("spawn flagship: %v", err)
	}
	viper, err := m.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 1020, Y: 1000}, 0, 1, 0, false, "")
	if err != nil {
		t.Fatalf("spawn viper: %v", err)
	}
	viper.Agent.Vel = ai.Vec2{X: -6.0, Y: 0}

	resolveUnitCollisions(m)

	if math.Abs(flagship.Agent.Pos.X-1000) > 1e-6 || math.Abs(flagship.Agent.Pos.Y-1000) > 1e-6 {
		t.Fatalf("expected 5W flagship to remain stationary against 1W viper, got (%.2f, %.2f)", flagship.Agent.Pos.X, flagship.Agent.Pos.Y)
	}
	minDist := envphysics.ShipHitboxRadius("flagship", 5) + envphysics.ShipHitboxRadius("viper_interceptor", 1)
	actualDist := math.Hypot(viper.Agent.Pos.X-flagship.Agent.Pos.X, viper.Agent.Pos.Y-flagship.Agent.Pos.Y)
	if actualDist < minDist-0.01 {
		t.Fatalf("expected viper separated to >= %.2f, got %.2f", minDist, actualDist)
	}
	if viper.Agent.Vel.X < -1e-6 {
		t.Fatalf("expected inward normal velocity cancelled on viper, got vx=%.3f", viper.Agent.Vel.X)
	}
}

func TestResolveUnitCollisionsStackedSpawnsSeparateDeterministically(t *testing.T) {
	m := newCollisionTestMatch()
	u1, _ := m.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 500, Y: 500}, 0, 1, 0, false, "")
	u2, _ := m.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 500, Y: 500}, 0, 1, 1, false, "")

	resolveUnitCollisions(m)

	dist := math.Hypot(u2.Agent.Pos.X-u1.Agent.Pos.X, u2.Agent.Pos.Y-u1.Agent.Pos.Y)
	minDist := envphysics.ShipHitboxRadius("viper_interceptor", 1) * 2
	if dist < minDist-0.01 {
		t.Fatalf("expected stacked spawns separated to >= %.2f, got %.2f", minDist, dist)
	}
}

func TestResolveUnitCollisionsBoltedTurretImmovable(t *testing.T) {
	m := newCollisionTestMatch()
	turret, _ := m.SpawnUnit("factionA", "gun_emplacement", ai.Vec2{X: 800, Y: 800}, 0, 1, 0, false, "")
	turret.Agent.IsStationaryBolted = true
	flagship, _ := m.SpawnUnit("factionB", "flagship", ai.Vec2{X: 820, Y: 800}, 0, 0, 0, false, "")

	resolveUnitCollisions(m)

	if turret.Agent.Pos.X != 800 || turret.Agent.Pos.Y != 800 {
		t.Fatalf("expected bolted gun emplacement to stay immovable, got (%.2f, %.2f)", turret.Agent.Pos.X, turret.Agent.Pos.Y)
	}
	minDist := envphysics.ShipHitboxRadius("gun_emplacement", 5) + envphysics.ShipHitboxRadius("flagship", 5)
	if dist := math.Hypot(flagship.Agent.Pos.X-800, flagship.Agent.Pos.Y-800); dist < minDist-0.01 {
		t.Fatalf("expected flagship pushed clear of bolted turret (>= %.2f), got %.2f", minDist, dist)
	}
}

func TestResolveUnitCollisionsHostileRamDamageVsZeroFriendlyFire(t *testing.T) {
	m := newCollisionTestMatch()
	ally1, _ := m.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 300, Y: 300}, 0, 1, 0, false, "")
	ally2, _ := m.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 310, Y: 300}, 0, 1, 1, false, "")
	ally1.Agent.Vel = ai.Vec2{X: 0, Y: 10}
	ally2.Agent.Vel = ai.Vec2{X: 0, Y: -10}

	resolveUnitCollisions(m)
	if ally1.Agent.TotalShields() != 400 || ally2.Agent.TotalShields() != 400 {
		t.Fatalf("expected zero friendly ramming damage, got ally1=%.2f ally2=%.2f", ally1.Agent.TotalShields(), ally2.Agent.TotalShields())
	}

	m2 := newCollisionTestMatch()
	a, _ := m2.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 300, Y: 300}, 0, 1, 0, false, "")
	b, _ := m2.SpawnUnit("factionB", "viper_interceptor", ai.Vec2{X: 310, Y: 300}, 0, 1, 0, false, "")
	a.Agent.Vel = ai.Vec2{X: 0, Y: 10}
	b.Agent.Vel = ai.Vec2{X: 0, Y: -10}

	resolveUnitCollisions(m2)
	if a.Agent.TotalShields() >= 400 || b.Agent.TotalShields() >= 400 {
		t.Fatalf("expected hostile glancing high-speed collision to apply impact damage, got a=%.2f b=%.2f", a.Agent.TotalShields(), b.Agent.TotalShields())
	}
}
