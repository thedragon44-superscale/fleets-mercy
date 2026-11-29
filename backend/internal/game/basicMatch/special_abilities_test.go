package basicMatch

import (
	"testing"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/models"
)

func makeSpecialAbilityTestMatch() (*MatchState, *Unit) {
	snap := makeBasicMatchTestSnapshot()
	snap.Units["gun_emplacement"] = models.ResolvedModeUnitConfig{
		WeightClass: 4, ShieldBase: 0, HullBase: 1200, Speed: 0.6,
		EffectivePayloadType: "heavy_artillery",
		EffectiveMaxAmmo:     60,
	}
	snap.Units["warp_frigate"] = models.ResolvedModeUnitConfig{
		WeightClass: 5, ShieldBase: 1500, HullBase: 600, Speed: 1.15,
		EffectivePayloadType: "none",
		EffectivePayloadConfig: models.PayloadConfig{
			MaxCanisters:        10,
			WormholeRadius:      140,
			CollapseBlastRadius: 260,
			CollapseBlastDamage: 400,
		},
		EffectiveMaxAmmo: 10,
	}
	snap.Units["viper_interceptor"] = models.ResolvedModeUnitConfig{
		WeightClass: 1, ShieldBase: 100, HullBase: 50, Speed: 2.0, EffectiveMaxAmmo: -1,
	}

	m := NewMatchState("basic_match", snap, nil)
	flagship, _ := m.SpawnUnit("factionA", "flagship", ai.Vec2{X: 1000, Y: 1000}, 0, 0, 0, false, "")
	m.Factions["factionA"] = &FactionState{
		FactionID:  "factionA",
		FlagshipID: flagship.Agent.ID,
		Resources:  m.NewFactionResources(),
		Bays:       make(map[string]*CarrierBay),
	}
	m.Factions["factionB"] = &FactionState{
		FactionID: "factionB",
		Resources: m.NewFactionResources(),
		Bays:      make(map[string]*CarrierBay),
	}
	return m, flagship
}

func TestGunEmplacementBoltsStationary(t *testing.T) {
	m, flagship := makeSpecialAbilityTestMatch()
	turret, _ := m.SpawnUnit("factionA", "gun_emplacement", ai.Vec2{X: 2500, Y: 2500}, 1, 1, 0, false, flagship.Agent.ID)
	turret.Agent.Vel = ai.Vec2{X: 1.0, Y: 0.5}
	turret.Agent.Intent.Ability = ai.AbilityBoltLandmark
	turret.Agent.Intent.AbilityPos = ai.Vec2{X: 2520, Y: 2520}

	DispatchUnitAbilities(m, turret)

	if !turret.Agent.IsStationaryBolted {
		t.Fatalf("expected Gun Emplacement to bolt stationary")
	}
	if turret.Agent.Vel.X != 0 || turret.Agent.Vel.Y != 0 {
		t.Fatalf("expected bolted Gun Emplacement velocity to be zeroed, got %+v", turret.Agent.Vel)
	}
}

func TestWarpFrigateBridgeFoldTowAndCollapseZeroFriendlyFire(t *testing.T) {
	m, flagship := makeSpecialAbilityTestMatch()
	warp, _ := m.SpawnUnit("factionA", "warp_frigate", ai.Vec2{X: 5000, Y: 5000}, 0, 0, 0, false, flagship.Agent.ID)

	if warp.Agent.WarpCanisters != 10 {
		t.Fatalf("expected Warp Frigate to start with 10 canisters, got %d", warp.Agent.WarpCanisters)
	}

	// 1. Open reinforcement wormhole bridge
	warp.Agent.Intent.Ability = ai.AbilityOpenWormhole
	DispatchUnitAbilities(m, warp)
	if warp.Agent.WarpCanisters != 9 || len(m.Wormholes) != 1 {
		t.Fatalf("expected 1 open wormhole and 9 canisters left, got wormholes=%d canisters=%d", len(m.Wormholes), warp.Agent.WarpCanisters)
	}

	// 2. Friendly Viper enters wormhole origin near Flagship -> folds to frontline exit (~5000,5000)
	viper, _ := m.SpawnUnit("factionA", "viper_interceptor", m.Wormholes[0].OriginPos, 0, 1, 0, false, flagship.Agent.ID)
	StepWormholes(m)
	if viper.Agent.Pos.Dist(warp.Agent.Pos) > 200.0 {
		t.Fatalf("expected friendly Viper to fold through wormhole to frontline exit, got pos=%+v", viper.Agent.Pos)
	}

	// 3. Emergency Quantum Tow folds Flagship + nearby escort simultaneously
	escort, _ := m.SpawnUnit("factionA", "viper_interceptor", flagship.Agent.Pos.Add(ai.Vec2{X: 120, Y: 0}), 0, 1, 1, false, flagship.Agent.ID)
	warp.Agent.Intent.Ability = ai.AbilityEmergencyWarpTow
	DispatchUnitAbilities(m, warp)
	if flagship.Agent.Pos.Dist(warp.Agent.Pos) > 200.0 || escort.Agent.Pos.Dist(warp.Agent.Pos) > 260.0 {
		t.Fatalf("expected Emergency Quantum Tow to evacuate Flagship and nearby escort together")
	}

	// 4. Destroy Warp Frigate -> collapses wormholes & blasts nearby enemy (NEVER nearby friendly!)
	enemyNear, _ := m.SpawnUnit("factionB", "lancer_corvette", warp.Agent.Pos.Add(ai.Vec2{X: 120, Y: 0}), 1, 1, 0, false, "")
	allyShieldsBefore := viper.Agent.TotalShields()

	ApplyQuadrantDamage(m, warp, 9000, 1.0, 1.0, 1.0, 0, "factionB", enemyNear.Agent.ID)

	if len(m.Wormholes) != 0 {
		t.Fatalf("expected Warp Frigate death to collapse its wormholes, got %d remaining", len(m.Wormholes))
	}
	if enemyNear.Agent.TotalShields() >= 1600 {
		t.Fatalf("expected Warp Frigate collapse blast to damage nearby enemy")
	}
	if viper.Agent.TotalShields() != allyShieldsBefore {
		t.Fatalf("Warp Frigate collapse blast must NEVER cause friendly fire!")
	}
}
