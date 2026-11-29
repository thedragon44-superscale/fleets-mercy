package basicMatch

import (
	"math"
	"testing"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/models"
)

func makeBasicMatchTestSnapshot() models.ModeConfigSnapshot {
	return models.ModeConfigSnapshot{
		Ruleset: models.GameModeRuleset{
			ModeKey:         "basic_match",
			FleetWeightCap:  100,
			RepairTime1WSec: 4,
			RepairTime2WSec: 7,
			RepairTime3WSec: 11,
			RepairTime4WSec: 16,
			RepairTime5WSec: 22,
			FogOfWarEnabled: false,
		},
		Units: map[string]models.ResolvedModeUnitConfig{
			"aegis_wall": {
				AI: models.ModeUnitAIConfig{
					CombatDoctrine: "directional_shield_intercept",
					RetreatPolicy:  "shield_break_retreat",
				},
				WeightClass:          5,
				ShieldBase:           1000,
				HullBase:             500,
				EffectivePayloadType: "umbrella_shield_emitter",
				EffectivePayloadConfig: models.PayloadConfig{
					UmbrellaExclusive:      true,
					UmbrellaRadius:         125,
					UmbrellaArcDeg:         180,
					BlocksEnemyProjectiles: true,
					BlocksEnemyBeams:       true,
					FriendlyPassThrough:    true,
				},
				EffectiveMaxAmmo: -1,
			},
			"lancer_corvette": {
				AI: models.ModeUnitAIConfig{
					CombatDoctrine: "standoff_sniper",
					RetreatPolicy:  "shield_break_retreat",
				},
				WeightClass:          4,
				ShieldBase:           400,
				HullBase:             400,
				ProjectileSpeed:      35,
				ProjectileRange:      1200,
				EffectivePayloadType: "railgun_slug",
				EffectivePayloadConfig: models.PayloadConfig{
					ShieldMult: 1.0,
					HullMult:   1.5,
				},
				EffectiveDPS:         250,
				EffectiveMaxCooldown: 20,
				EffectiveMaxAmmo:     10,
			},
			"flagship": {
				AI: models.ModeUnitAIConfig{
					CombatDoctrine: "strategic_rear_command",
					RetreatPolicy:  "none",
				},
				WeightClass:          5,
				ShieldBase:           2500,
				HullBase:             1875,
				EffectivePayloadType: "beam_raycast",
				EffectivePayloadConfig: models.PayloadConfig{
					BeamDurationSec: 3.0,
					BeamCooldownSec: 10.0,
					BeamRange:       2000,
					BeamWidth:       20,
					Piercing:        true,
					ShieldMult:      1.0,
					HullMult:        1.0,
				},
				EffectiveDPS:     600,
				EffectiveMaxAmmo: -1,
			},
		},
	}
}

func TestUmbrellaBlocksEnemyFrontFireAndProtectsLancerBehind(t *testing.T) {
	m := NewMatchState("basic_match", makeBasicMatchTestSnapshot(), nil)

	wall, _ := m.SpawnUnit("factionA", "aegis_wall", ai.Vec2{X: 1000, Y: 1000}, 1, 1, 0, true, "")
	lancer, _ := m.SpawnUnit("factionA", "lancer_corvette", ai.Vec2{X: 900, Y: 1000}, 1, 1, 1, false, "")
	wall.Agent.Angle = 0 // facing East (+X)
	wall.Agent.Intent.Ability = ai.AbilityProjectUmbrella
	UpdateUmbrellaStates(m)

	if !wall.Agent.UmbrellaActive {
		t.Fatalf("expected Aegis Wall umbrella to be active")
	}
	if lancer.Agent.UmbrellaActive {
		t.Fatalf("non-Aegis Wall unit must never have UmbrellaActive = true")
	}

	// Enemy projectile travelling West from X=1300 directly toward wall & lancer behind it
	m.Projectiles = append(m.Projectiles, &Projectile{
		ID: 1, FactionID: "factionB", PayloadType: "railgun_slug",
		Pos: ai.Vec2{X: 1180, Y: 1000}, PrevPos: ai.Vec2{X: 1220, Y: 1000},
		Vel: ai.Vec2{X: -80, Y: 0}, Life: 20, Damage: 300, ShieldMult: 1.0, HullMult: 1.0,
	})

	StepProjectiles(m)

	if len(m.Projectiles) != 0 {
		t.Fatalf("expected enemy projectile to be intercepted by Aegis Wall umbrella")
	}
	if wall.Agent.Shields.Front != 700 {
		t.Fatalf("expected wall Front shield to absorb 300 dmg (700 remaining), got %.2f", wall.Agent.Shields.Front)
	}
	if lancer.Agent.Shields.Front != 400 {
		t.Fatalf("expected Lancer behind wall to take 0 dmg, got Front shield=%.2f", lancer.Agent.Shields.Front)
	}
}

func TestFriendlyPassThroughAndZeroFriendlyFire(t *testing.T) {
	m := NewMatchState("basic_match", makeBasicMatchTestSnapshot(), nil)

	wall, _ := m.SpawnUnit("factionA", "aegis_wall", ai.Vec2{X: 1000, Y: 1000}, 1, 1, 0, true, "")
	lancer, _ := m.SpawnUnit("factionA", "lancer_corvette", ai.Vec2{X: 900, Y: 1000}, 1, 1, 1, false, "")
	enemy, _ := m.SpawnUnit("factionB", "lancer_corvette", ai.Vec2{X: 1300, Y: 1000}, 1, 1, 0, true, "")

	wall.Agent.Angle = 0
	wall.Agent.Intent.Ability = ai.AbilityProjectUmbrella
	UpdateUmbrellaStates(m)

	// Friendly Lancer fires East right through its own Aegis Wall's umbrella toward the enemy
	m.Projectiles = append(m.Projectiles, &Projectile{
		ID: 2, FactionID: "factionA", ShooterID: lancer.Agent.ID, PayloadType: "railgun_slug",
		Pos: ai.Vec2{X: 940, Y: 1000}, PrevPos: ai.Vec2{X: 900, Y: 1000},
		Vel: ai.Vec2{X: 90, Y: 0}, Life: 10, Damage: 250, ShieldMult: 1.0, HullMult: 1.0,
	})

	for i := 0; i < 6; i++ {
		StepProjectiles(m)
	}

	if wall.Agent.Shields.Front != 1000 {
		t.Fatalf("friendly fire must NEVER damage or be blocked by allied Aegis Wall, got Front=%.2f", wall.Agent.Shields.Front)
	}
	if enemy.Agent.TotalShields() >= 1600 {
		t.Fatalf("expected friendly railgun slug to pass through own umbrella and hit enemy, got enemy shields=%.2f", enemy.Agent.TotalShields())
	}

	// Direct friendly-fire guard in ApplyQuadrantDamage
	ApplyQuadrantDamage(m, lancer, 500, 1.0, 1.0, 0.0, 0, "factionA", wall.Agent.ID)
	if lancer.Agent.Shields.Front != 400 || lancer.Agent.Hull.Front != 400 {
		t.Fatalf("ApplyQuadrantDamage must strictly block friendly fire")
	}
}

func TestRearFlankBypassesUmbrellaAndBeamClipsAtUmbrella(t *testing.T) {
	m := NewMatchState("basic_match", makeBasicMatchTestSnapshot(), nil)

	wall, _ := m.SpawnUnit("factionA", "aegis_wall", ai.Vec2{X: 1000, Y: 1000}, 1, 1, 0, true, "")
	lancer, _ := m.SpawnUnit("factionA", "lancer_corvette", ai.Vec2{X: 920, Y: 1000}, 1, 1, 1, false, "")
	enemyFlag, _ := m.SpawnUnit("factionB", "flagship", ai.Vec2{X: 1500, Y: 1000}, 0, 0, 0, false, "")

	wall.Agent.Angle = 0 // Umbrella faces East (+X)
	wall.Agent.Intent.Ability = ai.AbilityProjectUmbrella
	UpdateUmbrellaStates(m)

	// 1. Enemy Piercing Core Beam from East (X=1500) shooting West (pi) must clip at wall umbrella (~X=1125)
	enemyFlag.Agent.Angle = math.Pi
	enemyFlag.Agent.Intent.WantsFire = true
	HandleUnitWeapon(m, enemyFlag)
	StepBeams(m)

	if len(m.Beams) != 1 {
		t.Fatalf("expected active enemy raycast beam")
	}
	if m.Beams[0].EndPos.X < 1100 {
		t.Fatalf("expected enemy piercing beam to clip at umbrella arc (~X=1125), got EndPos=%+v", m.Beams[0].EndPos)
	}
	if lancer.Agent.TotalShields() != 1600 {
		t.Fatalf("expected Lancer behind umbrella to take 0 beam dmg, got shields=%.2f", lancer.Agent.TotalShields())
	}

	// 2. Enemy flanking from West (rear 180 deg) shooting East bypasses umbrella and hits wall Rear shield
	m.Projectiles = append(m.Projectiles, &Projectile{
		ID: 99, FactionID: "factionB", PayloadType: "kinetic_laser",
		Pos: ai.Vec2{X: 980, Y: 1000}, PrevPos: ai.Vec2{X: 960, Y: 1000},
		Vel: ai.Vec2{X: 40, Y: 0}, Life: 5, Damage: 200, ShieldMult: 1.0, HullMult: 1.0,
	})
	// Move lancer out of the rear shot line so shot reaches wall rear directly
	lancer.Agent.Pos = ai.Vec2{X: 800, Y: 800}
	StepProjectiles(m)

	if wall.Agent.Shields.Rear >= 1000 {
		t.Fatalf("expected rear flanking shot to bypass front 180-deg umbrella and damage wall Rear shield, got Rear=%.2f", wall.Agent.Shields.Rear)
	}

	// 3. Shattering front shield collapses umbrella immediately
	blocked, _ := InterceptByUmbrella(m, "factionB", ai.Vec2{X: 1200, Y: 1000}, ai.Vec2{X: 1050, Y: 1000}, 2000)
	if !blocked || wall.Agent.UmbrellaActive || wall.Agent.Shields.Front != 0 {
		t.Fatalf("expected massive front hit to shatter umbrella immediately: blocked=%v active=%v front=%.2f", blocked, wall.Agent.UmbrellaActive, wall.Agent.Shields.Front)
	}
}
