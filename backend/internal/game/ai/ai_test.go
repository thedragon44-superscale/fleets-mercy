package ai

import (
	"math"
	"testing"

	"space-tactics-server/internal/models"
)

func makeTestWorld() *WorldContext {
	return &WorldContext{
		Tick:        100,
		ArenaWidth:  6000,
		ArenaHeight: 6000,
		Agents:      make(map[string]*Agent),
		Squads:      make(map[SquadKey]*SquadState),
		Battalions:  make(map[BattalionKey]*BattalionState),
		EventBus:    NewEventBus(32),
		Config: models.ModeConfigSnapshot{
			Ruleset: models.GameModeRuleset{
				ModeKey:         "basic_match",
				FogOfWarEnabled: false,
			},
			Triggers: map[string]models.ModeEmergentTrigger{
				"capital_shield_collapse": {
					TriggerKey: "capital_shield_collapse", Enabled: true, Priority: 90, MinHoldSec: 5.0, Radius: 1200,
				},
				"squad_casualty_retreat": {
					TriggerKey: "squad_casualty_retreat", Enabled: true, Priority: 85, MinHoldSec: 6.0, ThresholdValue: 0.50,
				},
				"enemy_shield_collapse": {
					TriggerKey: "enemy_shield_collapse", Enabled: true, Priority: 70, MinHoldSec: 3.5, Radius: 2200,
				},
			},
		},
	}
}

func makeResolvedConfig(doctrine, targeting, retreat, payload string, dps, optRange, projRange, speed float64, maxAmmo int) *models.ResolvedModeUnitConfig {
	return &models.ResolvedModeUnitConfig{
		AI: models.ModeUnitAIConfig{
			CombatDoctrine:         doctrine,
			TargetingProfile:       targeting,
			RetreatPolicy:          retreat,
			AggroRange:             1800,
			PreferredStandoffRatio: 0.9,
			HazardAversion:         1.0,
		},
		Speed:                speed,
		TurnRate:             4.0,
		OptimalRange:         optRange,
		ProjectileRange:      projRange,
		VisionRange:          600,
		EffectivePayloadType: payload,
		EffectiveDPS:         dps,
		EffectiveMaxAmmo:     maxAmmo,
	}
}

func TestHeadingRelativeFormationAndIronAnvilBunker(t *testing.T) {
	// Leader facing North (-pi/2); wedge wingmen should sit South (Y > leader.Y) and left/right on X
	slotL := ComputeFormationSlot(FormationWedge, Vec2{X: 1000, Y: 1000}, -math.Pi/2, 3, 0, 2, 0, nil)
	slotR := ComputeFormationSlot(FormationWedge, Vec2{X: 1000, Y: 1000}, -math.Pi/2, 3, 1, 2, 0, nil)
	if slotL.Y <= 1000 || slotR.Y <= 1000 {
		t.Fatalf("expected wedge wingmen behind North-facing leader (Y > 1000), got L=%+v R=%+v", slotL, slotR)
	}
	if (slotL.X-1000)*(slotR.X-1000) >= 0 {
		t.Fatalf("expected symmetric port/starboard wedge slots, got L=%+v R=%+v", slotL, slotR)
	}

	// Iron Anvil bunker slot must place Lancer behind Aegis Wall's facing vector
	wall := &Agent{Pos: Vec2{X: 500, Y: 500}, Angle: 0} // facing East (+X)
	bunker := ComputeUmbrellaBunkerSlot(wall, 0, 1)
	if bunker.X >= wall.Pos.X {
		t.Fatalf("expected Iron Anvil bunker behind East-facing Aegis Wall (X < 500), got %+v", bunker)
	}
}

func TestAegisWallExclusiveUmbrellaAndShieldBreakRetreat(t *testing.T) {
	w := makeTestWorld()

	flagship := &Agent{
		ID: "fA-flagship", UnitClass: "flagship", FactionID: "factionA", WeightClass: 5,
		IsFlagship: true, Pos: Vec2{X: 1000, Y: 1000}, ShieldBase: 2500, HullBase: 1875,
		Shields: models.QuadrantStats{Front: 2500, Rear: 2500, Port: 2500, Starboard: 2500},
		Hull:    models.QuadrantStats{Front: 1875, Rear: 1875, Port: 1875, Starboard: 1875},
		Config:  makeResolvedConfig("strategic_rear_command", "highest_threat_in_arc", "none", "beam_raycast", 650, 1200, 2000, 1.4, -1),
	}
	flagship.Config.PortDockingBayStatus = true

	wall := &Agent{
		ID: "fA-wall", UnitClass: "aegis_wall", FactionID: "factionA", WeightClass: 5,
		Pos: Vec2{X: 1400, Y: 1000}, ShieldBase: 1000, HullBase: 500,
		Shields: models.QuadrantStats{Front: 1000, Rear: 200, Port: 200, Starboard: 200},
		Hull:    models.QuadrantStats{Front: 500, Rear: 500, Port: 500, Starboard: 500},
		Config:  makeResolvedConfig("directional_shield_intercept", "highest_incoming_dps_vector", "shield_break_retreat", "umbrella_shield_emitter", 0, 400, 600, 0.9, -1),
	}
	enemy := &Agent{
		ID: "fB-lancer", UnitClass: "lancer_corvette", FactionID: "factionB", WeightClass: 4,
		Pos: Vec2{X: 1900, Y: 1000}, ShieldBase: 400, HullBase: 400,
		Shields: models.QuadrantStats{Front: 400, Rear: 400, Port: 400, Starboard: 400},
		Hull:    models.QuadrantStats{Front: 400, Rear: 400, Port: 400, Starboard: 400},
		Config:  makeResolvedConfig("standoff_sniper", "high_value_asset_priority", "shield_break_retreat", "railgun_slug", 500, 900, 1200, 1.2, 10),
	}

	w.Agents[flagship.ID] = flagship
	w.Agents[wall.ID] = wall
	w.Agents[enemy.ID] = enemy

	// Intact front shield -> projects exclusive umbrella
	StepAll(w)
	if wall.Intent.Ability != AbilityProjectUmbrella {
		t.Fatalf("expected intact Aegis Wall to emit AbilityProjectUmbrella, got %q", wall.Intent.Ability)
	}
	if enemy.Intent.Ability == AbilityProjectUmbrella {
		t.Fatalf("non-Aegis Wall unit must never emit AbilityProjectUmbrella")
	}

	// Shatter Aegis Wall front shield -> immediately retreats to Flagship docking bay
	wall.Shields.Front = 0
	w.Tick++
	StepAll(w)
	if wall.Intent.AIState != "RETREAT_DOCK" {
		t.Fatalf("expected shattered Aegis Wall to enter RETREAT_DOCK, got %q", wall.Intent.AIState)
	}
	if wall.Intent.Ability == AbilityProjectUmbrella {
		t.Fatalf("shattered Aegis Wall must not project umbrella while retreating")
	}
}

func TestReconProbeProximityFlee(t *testing.T) {
	w := makeTestWorld()
	recon := &Agent{
		ID: "fA-recon", UnitClass: "recon_probe", FactionID: "factionA", WeightClass: 1,
		Pos: Vec2{X: 2000, Y: 2000}, ShieldBase: 20, HullBase: 20,
		Shields: models.QuadrantStats{Front: 20, Rear: 20, Port: 20, Starboard: 20},
		Hull:    models.QuadrantStats{Front: 20, Rear: 20, Port: 20, Starboard: 20},
		Config:  makeResolvedConfig("recon_sweep_orbit", "none", "proximity_flee", "none", 0, 0, 0, 2.4, 0),
	}
	enemy := &Agent{
		ID: "fB-viper", UnitClass: "viper_interceptor", FactionID: "factionB", WeightClass: 1,
		Pos: Vec2{X: 2500, Y: 2000}, ShieldBase: 100, HullBase: 50,
		Shields: models.QuadrantStats{Front: 100, Rear: 100, Port: 100, Starboard: 100},
		Hull:    models.QuadrantStats{Front: 50, Rear: 50, Port: 50, Starboard: 50},
		Config:  makeResolvedConfig("cut_the_pie", "nearest_skirmish", "fight_to_death", "kinetic_laser", 60, 400, 600, 2.0, -1),
	}
	w.Agents[recon.ID] = recon
	w.Agents[enemy.ID] = enemy

	StepAll(w)
	if recon.Intent.AIState != "FLEE" {
		t.Fatalf("expected Recon Probe <1000m from enemy to FLEE, got %q", recon.Intent.AIState)
	}
	if recon.Intent.DesiredVel.X >= 0 {
		t.Fatalf("expected Recon Probe to flee West (-X) away from East enemy, got vel=%+v", recon.Intent.DesiredVel)
	}
}

func TestReactiveEventBusOverridesAndHysteresisExpiry(t *testing.T) {
	w := makeTestWorld()
	sqKey := SquadKey{FactionID: "factionA", BattalionID: 1, SquadID: 1}
	sq := &SquadState{
		Key:                sqKey,
		LeaderID:           "fA-gunship-1",
		DefaultFormation:   FormationWedge,
		DefaultDoctrine:    DoctrineSeek,
		ActiveFormation:    FormationWedge,
		ActiveDoctrine:     DoctrineSeek,
		InitialMemberCount: 4,
	}
	w.Squads[sqKey] = sq

	g1 := &Agent{
		ID: "fA-gunship-1", UnitClass: "assault_gunship", FactionID: "factionA", WeightClass: 2,
		BattalionID: 1, SquadID: 1, IsSquadLeader: true, Pos: Vec2{X: 2000, Y: 2000},
		ShieldBase: 200, HullBase: 200,
		Shields: models.QuadrantStats{Front: 200, Rear: 200, Port: 200, Starboard: 200},
		Hull:    models.QuadrantStats{Front: 200, Rear: 200, Port: 200, Starboard: 200},
		Config:  makeResolvedConfig("hit_and_run_strafe", "subsystem_and_logistics", "shield_break_retreat", "kinetic_rotary", 200, 400, 600, 1.6, -1),
	}
	g2 := &Agent{
		ID: "fA-gunship-2", UnitClass: "assault_gunship", FactionID: "factionA", WeightClass: 2,
		BattalionID: 1, SquadID: 1, Pos: Vec2{X: 2050, Y: 2050},
		ShieldBase: 200, HullBase: 200,
		Shields: models.QuadrantStats{Front: 200, Rear: 200, Port: 200, Starboard: 200},
		Hull:    models.QuadrantStats{Front: 200, Rear: 200, Port: 200, Starboard: 200},
		Config:  makeResolvedConfig("hit_and_run_strafe", "subsystem_and_logistics", "shield_break_retreat", "kinetic_rotary", 200, 400, 600, 1.6, -1),
	}
	w.Agents[g1.ID] = g1
	w.Agents[g2.ID] = g2

	// Emit unit destroyed leaving 2/4 alive (50% casualties) -> triggers squad_casualty_retreat override
	w.EventBus.Emit(TacticalEvent{
		Tick: w.Tick, Kind: EventUnitDestroyed, FactionID: "factionA", BattalionID: 1, SquadID: 1, Pos: Vec2{X: 2000, Y: 2000},
	})
	StepAll(w)
	if sq.ActiveDoctrine != DoctrineRetreat {
		t.Fatalf("expected 50%% casualties to override squad doctrine to RETREAT, got %q", sq.ActiveDoctrine)
	}
	if g1.Intent.AIState != "RETREAT_DOCK" {
		t.Fatalf("expected squad member to execute RETREAT_DOCK during override, got %q", g1.Intent.AIState)
	}

	// Advance past 6s (360 ticks) hysteresis hold -> cleanly reverts back to Garage default (SEEK)
	w.Tick += 365
	StepAll(w)
	if sq.ActiveDoctrine != DoctrineSeek {
		t.Fatalf("expected expired override to revert to Garage default SEEK, got %q", sq.ActiveDoctrine)
	}
}

func TestSupplyTenderPreMadeAmmoWreckPriorityAndAegisCacheFallback(t *testing.T) {
	w := makeTestWorld()

	tender := &Agent{
		ID: "fA-tender", UnitClass: "supply_tender", FactionID: "factionA", WeightClass: 2,
		Pos: Vec2{X: 1000, Y: 1000}, ShieldBase: 200, HullBase: 300, MaxCargoLoad: 500,
		Shields: models.QuadrantStats{Front: 200, Rear: 200, Port: 200, Starboard: 200},
		Hull:    models.QuadrantStats{Front: 300, Rear: 300, Port: 300, Starboard: 300},
		Config:  makeResolvedConfig("logistics_courier_salvager", "logistics_priority_queue", "shield_break_retreat", "resupply_tether", 0, 200, 220, 1.15, -1),
	}
	w.Agents[tender.ID] = tender

	// Wreck 1 is closer (metal only); Wreck 2 is farther but has intact pre-made Lancer slugs
	w.Wrecks = []*WreckView{
		{ID: 1, Pos: Vec2{X: 1200, Y: 1000}, StructuralMetal: 200, StructuralOre: 80},
		{ID: 2, Pos: Vec2{X: 1600, Y: 1000}, StructuralMetal: 400, StructuralOre: 160, PreservedAmmo: map[string]int{"lancer_corvette": 6}},
	}

	StepAll(w)
	if tender.Intent.TargetWreckID != 2 {
		t.Fatalf("expected Supply Tender to prioritize pre-made ammo wreck #2, got #%d", tender.Intent.TargetWreckID)
	}

	// Aegis Repair with empty Metal cache must break triage to resupply at Tender (even at full HP)
	repair := &Agent{
		ID: "fA-repair", UnitClass: "aegis_repair", FactionID: "factionA", WeightClass: 2,
		Pos: Vec2{X: 1300, Y: 1000}, ShieldBase: 800, HullBase: 100,
		Shields:          models.QuadrantStats{Front: 800, Rear: 800, Port: 800, Starboard: 800},
		Hull:             models.QuadrantStats{Front: 100, Rear: 100, Port: 100, Starboard: 100},
		ResourceCache:    0,
		MaxResourceCache: 200,
		Config:           makeResolvedConfig("triage_meatshield_orbit", "triage_priority", "cache_depletion_fallback", "repair_nanite_beam", 0, 220, 220, 1.5, -1),
	}
	w.Agents[repair.ID] = repair

	w.Tick++
	StepAll(w)
	if repair.Intent.AIState != "RESUPPLY" || repair.Intent.AbilityTargetID != tender.ID {
		t.Fatalf("expected empty Aegis Repair to route to Supply Tender for RESUPPLY, got state=%q target=%q", repair.Intent.AIState, repair.Intent.AbilityTargetID)
	}
}
