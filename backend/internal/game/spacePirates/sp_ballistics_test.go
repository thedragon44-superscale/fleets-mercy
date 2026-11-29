package spacePirates

import (
	"math"
	"testing"

	"space-tactics-server/internal/game/envphysics"
	SpacePirates "space-tactics-server/internal/generated/SpacePirates"
	"space-tactics-server/internal/models"
)

func newTestRoomWithRock(rockPos Vec2, rockRadius float64) *SpacePiratesRoom {
	envWorld := &envphysics.World{
		ArenaWidth:  2400,
		ArenaHeight: 1600,
	}
	if rockRadius > 0 {
		envWorld.Objects = []*envphysics.ActiveEnvObject{
			{
				ID:             1,
				ObjectType:     "asteroid_cluster",
				Center:         envphysics.Vec2{X: rockPos.X, Y: rockPos.Y},
				BoundingRadius: rockRadius + 4,
				Physics:        models.EnvPhysicsProfile{ProjectileBehavior: "block"},
				Components: []*envphysics.EnvComponent{
					{
						ID:     10,
						Kind:   "solid_rock",
						Pos:    envphysics.Vec2{X: rockPos.X, Y: rockPos.Y},
						Radius: rockRadius,
					},
				},
			},
		}
	}

	return &SpacePiratesRoom{
		tableID: "test-table",
		config: models.SPConfigSnapshot{
			Ruleset: models.SPRuleset{
				ArenaWidth:              2400,
				ArenaHeight:             1600,
				BossWagerThresholdCents: 5000,
				TargetRTPBps:            9200,
			},
		},
		world: &WorldState{
			ArenaWidth:  2400,
			ArenaHeight: 1600,
			Env:         envWorld,
			CryoClouds:  make([]*CryoCloud, 0, 8),
		},
		units:       make(map[string]*Unit),
		projectiles: make([]*Projectile, 0, 8),
		dbQueue:     make([]dbWriteOp, 0, 64),
		dbNotify:    make(chan struct{}, 1),
		stopCh:      make(chan struct{}),
	}
}

func TestSweptProjectileHitsFastTargetWithoutTunneling(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)

	// Target Viper (hitbox 18px) sitting midway along a 250px/tick ray
	target := &Unit{
		ID:              "h-esc-1",
		UnitType:        "viper_interceptor",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 300, Y: 500},
		Shields:         NewUniformVitals(100),
		Hull:            NewUniformVitals(100),
		BaseBountyCents: 15,
	}
	r.units[target.ID] = target

	r.projectiles = append(r.projectiles, &Projectile{
		ID:             "pr-1",
		OwnerID:        "seat-0",
		SeatIndex:      0,
		IsHouse:        false,
		ProjType:       "railgun",
		Pos:            Vec2{X: 150, Y: 500},
		Vel:            Vec2{X: 250, Y: 0}, // Endpoint is X=400, skipping completely past X=300!
		Life:           5,
		Damage:         250,
		ShotValueCents: 100.0, // P(kill) = 1.0 against 15c target so geometry test is deterministic
		BetMultiplier:  1,
	})

	r.stepProjectilesLocked()

	if !target.IsDestroyed {
		t.Fatalf("expected fast swept projectile (250 px/tick) to hit and destroy target at X=300")
	}
	if len(r.projectiles) != 0 {
		t.Fatalf("expected projectile to be consumed on hit, got %d remaining", len(r.projectiles))
	}
}

func TestSweptProjectileHitsShipInFrontOfRock(t *testing.T) {
	// Rock behind the target along the same tick's ray
	r := newTestRoomWithRock(Vec2{X: 360, Y: 500}, 40)

	target := &Unit{
		ID:              "h-harv-1",
		UnitType:        "mining_barge",
		IsHouse:         true,
		WeightClass:     2,
		Pos:             Vec2{X: 260, Y: 500},
		Shields:         NewUniformVitals(100),
		Hull:            NewUniformVitals(100),
		BaseBountyCents: 10,
	}
	r.units[target.ID] = target

	r.projectiles = append(r.projectiles, &Projectile{
		ID:             "pr-2",
		OwnerID:        "seat-0",
		SeatIndex:      0,
		IsHouse:        false,
		ProjType:       "railgun",
		Pos:            Vec2{X: 180, Y: 500},
		Vel:            Vec2{X: 180, Y: 0}, // Ends inside rock at X=360, passes ship at X=260 first
		Life:           5,
		Damage:         250,
		ShotValueCents: 100.0,
		BetMultiplier:  1,
	})

	r.stepProjectilesLocked()

	if !target.IsDestroyed {
		t.Fatalf("expected ship in front of rock (X=260) to be hit before rock behind it (X=360)")
	}
}

func TestSweptProjectileRockBlocksShipBehindCover(t *testing.T) {
	// Rock strictly in front of the target along the ray
	r := newTestRoomWithRock(Vec2{X: 260, Y: 500}, 35)

	target := &Unit{
		ID:          "h-harv-2",
		UnitType:    "mining_barge",
		IsHouse:     true,
		WeightClass: 2,
		Pos:         Vec2{X: 350, Y: 500},
		Shields:     NewUniformVitals(100),
		Hull:        NewUniformVitals(100),
	}
	r.units[target.ID] = target

	r.projectiles = append(r.projectiles, &Projectile{
		ID:            "pr-3",
		OwnerID:       "seat-0",
		SeatIndex:     0,
		IsHouse:       false,
		ProjType:      "laser",
		Pos:           Vec2{X: 180, Y: 500},
		Vel:           Vec2{X: 220, Y: 0},
		Life:          5,
		Damage:        250,
		BetMultiplier: 1,
	})

	r.stepProjectilesLocked()

	if target.IsDestroyed {
		t.Fatalf("expected solid rock at X=260 to block laser before reaching ship at X=350")
	}
	if len(r.projectiles) != 0 {
		t.Fatalf("expected blocked projectile to be removed")
	}
}

func TestCryoShellDetonatesOnCoverImpact(t *testing.T) {
	r := newTestRoomWithRock(Vec2{X: 300, Y: 500}, 40)

	r.projectiles = append(r.projectiles, &Projectile{
		ID:            "pr-cryo",
		OwnerID:       "seat-0",
		SeatIndex:     0,
		IsHouse:       false,
		ProjType:      "cryo",
		Pos:           Vec2{X: 200, Y: 500},
		Vel:           Vec2{X: 140, Y: 0}, // Hits rock surface at X=260
		Life:          10,
		Damage:        450,
		BetMultiplier: 2,
		CryoRadius:    85,
		CryoDuration:  360,
		CryoSlow:      0.45,
	})

	r.stepProjectilesLocked()

	if len(r.world.CryoClouds) != 1 {
		t.Fatalf("expected Cryo shell to detonate into 1 cloud on cover impact, got %d", len(r.world.CryoClouds))
	}
	cl := r.world.CryoClouds[0]
	if math.Abs(cl.Pos.X-260) > 1.0 || math.Abs(cl.Pos.Y-500) > 1.0 {
		t.Fatalf("expected Cryo cloud at rock impact point (260, 500), got (%.2f, %.2f)", cl.Pos.X, cl.Pos.Y)
	}
}

func TestPredictiveLeadAimInterceptsMovingTarget(t *testing.T) {
	shooter := &Unit{
		ID:              "p0-1",
		UnitType:        "torpedo_bomber",
		WeightClass:     4,
		Pos:             Vec2{X: 200, Y: 500},
		ProjectileSpeed: 14.0,
		ProjectileRange: 750.0,
	}
	target := &Unit{
		ID:          "h-harv-1",
		UnitType:    "plasma_skimmer",
		IsHouse:     true,
		WeightClass: 2,
		Pos:         Vec2{X: 600, Y: 500},
		Vel:         Vec2{X: 0, Y: 2.0}, // Moving perpendicularly down (+Y)
	}

	aimAngle, leadPos, interceptDist := computeInterceptAim(shooter, target)
	if aimAngle <= 0.05 {
		t.Fatalf("expected positive lead angle ahead of +Y moving target, got %.4f rad", aimAngle)
	}
	if leadPos.Y <= target.Pos.Y+30 {
		t.Fatalf("expected leadPos.Y substantially ahead of target (500), got %.2f", leadPos.Y)
	}
	if interceptDist > shooter.ProjectileRange {
		t.Fatalf("expected reachable interceptDist <= 750, got %.2f", interceptDist)
	}

	// Verify simulated projectile fired along aimAngle actually hits moving target
	muzzle := shipCollisionRadius(shooter.UnitType, shooter.WeightClass) + 6.0
	px := shooter.Pos.X + math.Cos(aimAngle)*muzzle
	py := shooter.Pos.Y + math.Sin(aimAngle)*muzzle
	vx := math.Cos(aimAngle) * shooter.ProjectileSpeed
	vy := math.Sin(aimAngle) * shooter.ProjectileSpeed
	tx, ty := target.Pos.X, target.Pos.Y
	hitR := shipCollisionRadius(target.UnitType, target.WeightClass)

	hit := false
	for tick := 0; tick < 60; tick++ {
		prev := envphysics.Vec2{X: px, Y: py}
		px += vx
		py += vy
		tx += target.Vel.X
		ty += target.Vel.Y
		if _, ok := envphysics.SegmentCircleHitT(prev, envphysics.Vec2{X: px, Y: py}, envphysics.Vec2{X: tx, Y: ty}, hitR); ok {
			hit = true
			break
		}
	}
	if !hit {
		t.Fatalf("expected torpedo fired along computed lead angle to intercept moving plasma_skimmer")
	}
}

func TestPlayerHoldsFireWhenOffAxis(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	shooter := &Unit{
		ID:              "p0-2",
		UnitType:        "flagship",
		IsHouse:         false,
		WeightClass:     5,
		Pos:             Vec2{X: 200, Y: 500},
		Angle:           0.25, // ~14.3 deg off-axis (would have fired under old 0.35 rad cone!)
		TurnRate:        0.04, // Turns to 0.21 rad — still well outside tight tolerance
		CanFire:         true,
		ProjectileSpeed: 22.0,
		ProjectileRange: 850.0,
		OptimalRange:    600.0,
	}
	target := &Unit{
		ID:          "h-harv-1",
		UnitType:    "mining_barge",
		IsHouse:     true,
		WeightClass: 2,
		Pos:         Vec2{X: 700, Y: 500},
	}

	engageTargetWithLOS(shooter, target, 500.0, 1.6, r.world)
	if shooter.IsFiring {
		t.Fatalf("expected player flagship aimed 0.21 rad off-axis at 500px range to hold paid ammo")
	}
}

func TestCryoDetonationSplitsBurstAndCloudDoT(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)

	// Two House ships within 85px Cryo AoE radius; burst budget split evenly across both
	targetA := &Unit{
		ID:              "h-harv-1",
		UnitType:        "mining_barge",
		IsHouse:         true,
		WeightClass:     2,
		Pos:             Vec2{X: 500, Y: 500},
		Shields:         NewUniformVitals(1000),
		Hull:            NewUniformVitals(1000),
		BaseBountyCents: 1000,
	}
	targetB := &Unit{
		ID:              "h-esc-1",
		UnitType:        "viper_interceptor",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 550, Y: 500}, // 50px away from detonation
		Shields:         NewUniformVitals(100),
		Hull:            NewUniformVitals(100),
		BaseBountyCents: 10, // Per-unit burst budget = 50c -> P(kill) = 1.0 against 10c escort
	}
	r.units[targetA.ID] = targetA
	r.units[targetB.ID] = targetB

	r.projectiles = append(r.projectiles, &Projectile{
		ID:             "pr-cryo-burst",
		OwnerID:        "seat-0",
		SeatIndex:      0,
		IsHouse:        false,
		ProjType:       "cryo",
		Pos:            Vec2{X: 460, Y: 500},
		Vel:            Vec2{X: 50, Y: 0},
		Life:           5,
		Damage:         450,
		ShotValueCents: 200.0, // 100c burst (50c each across 2 targets) + 100c lingering cloud budget
		BetMultiplier:  1,
		CryoRadius:     85,
		CryoDuration:   360,
		CryoSlow:       0.45,
	})

	r.stepProjectilesLocked()

	if !targetB.IsDestroyed {
		t.Fatalf("expected nearby escort within Cryo AoE radius to die to immediate burst budget")
	}
	if len(r.world.CryoClouds) != 1 {
		t.Fatalf("expected 1 lingering Cryo cloud after detonation, got %d", len(r.world.CryoClouds))
	}
	if math.Abs(r.world.CryoClouds[0].RemainingBudgetCents-100.0) > 0.001 {
		t.Fatalf("expected lingering cloud budget 100.0c (50%% of 200c), got %.4f", r.world.CryoClouds[0].RemainingBudgetCents)
	}
}

func TestEscortRetreatsWhenVIPEscapesOrIdleTimeout(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)

	vip := &Unit{
		ID:          "h-harv-esc",
		UnitType:    "mining_barge",
		IsHouse:     true,
		IsHarvester: true,
		WeightClass: 2,
		Pos:         Vec2{X: 2380, Y: 800},
		AIState:     "ESCAPE",
	}
	escort := &Unit{
		ID:          "h-esc-vip",
		UnitType:    "viper_interceptor",
		IsHouse:     true,
		WeightClass: 1,
		Pos:         Vec2{X: 2250, Y: 800},
		Speed:       3.6,
		TurnRate:    0.16,
		BuddyID:     vip.ID,
		AIState:     "ESCORT",
	}
	r.units[vip.ID] = vip
	r.units[escort.ID] = escort

	// Tick 1: escort observes VIP is escaping
	stepEscortAI(escort, r.units, r.world)
	if !escort.EscortVIPWasEscaping {
		t.Fatalf("expected escort to record EscortVIPWasEscaping when VIP is in ESCAPE")
	}

	// VIP warps off-screen
	vip.IsDestroyed = true
	stepEscortAI(escort, r.units, r.world)
	if escort.AIState != "ESCAPE" {
		t.Fatalf("expected escort to transition to ESCAPE after VIP warps out, got %q", escort.AIState)
	}

	// Independent unleashed escort hits idle timeout and switches to ESCAPE
	orphan := &Unit{
		ID:              "h-esc-orphan",
		UnitType:        "viper_interceptor",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 1200, Y: 800},
		Speed:           3.6,
		TurnRate:        0.16,
		AIState:         "SEEK",
		EscortIdleTicks: escortUnleashedIdleLimitTicks - 1,
	}
	stepEscortAI(orphan, map[string]*Unit{orphan.ID: orphan}, r.world)
	if orphan.AIState != "ESCAPE" {
		t.Fatalf("expected idle unleashed escort to transition to ESCAPE, got %q", orphan.AIState)
	}
}

func TestBossSurvivesGasGiantCoreInstantKill(t *testing.T) {
	envWorld := &envphysics.World{
		ArenaWidth:  2400,
		ArenaHeight: 1600,
		Objects: []*envphysics.ActiveEnvObject{
			{
				ID:             1,
				ObjectType:     "gas_giant",
				Center:         envphysics.Vec2{X: 1000, Y: 800},
				BoundingRadius: 200,
				Components: []*envphysics.EnvComponent{
					{ID: 1, Kind: "gas_core", Pos: envphysics.Vec2{X: 1000, Y: 800}, Radius: 60},
				},
			},
		},
	}
	world := &WorldState{ArenaWidth: 2400, ArenaHeight: 1600, Env: envWorld}

	boss := &Unit{
		ID:          "h-boss-1",
		UnitType:    "flagship",
		IsHouse:     true,
		IsBoss:      true,
		WeightClass: 5,
		Pos:         Vec2{X: 1010, Y: 800},
		Shields:     NewUniformVitals(25000),
		Hull:        NewUniformVitals(25000),
	}

	killed := StepUnitEnvPhysics(boss, world)
	if killed || boss.IsDestroyed {
		t.Fatalf("expected Jackpot Boss to survive gas_core contact instead of instant deletion")
	}
	if boss.Shields.Front >= 25000 {
		t.Fatalf("expected Boss to take heavy shield drain on gas_core contact, got %.1f", boss.Shields.Front)
	}
}

func TestHarvesterBountyMonotonicAcrossResourceSwitch(t *testing.T) {
	// Harvester mines Ore (75c max, 5c base) for 15s (half of 30s) -> ~40c, then switches to Metal (50c max)
	u := &Unit{
		ID:                "h-harv-mono",
		UnitType:          "mining_barge",
		IsHouse:           true,
		IsHarvester:       true,
		BaseBountyCents:   5,
		MaxCargoCents:     75,
		FillDurationTicks: 1800, // 30s
	}

	// Simulate 900 ticks on Ore (+70c / 1800 per tick = +35c -> 40c total)
	for i := 0; i < 900; i++ {
		u.HarvestTicks++
		u.CargoValueAccum += float64(u.MaxCargoCents-u.BaseBountyCents) / float64(u.FillDurationTicks)
	}
	bountyBefore := UnitCurrentBountyCents(u)
	if bountyBefore != 40 {
		t.Fatalf("expected 40c after half-fill on Ore, got %dc", bountyBefore)
	}

	// Cluster wraps; harvester switches to Metal (50c max) for 1 tick
	u.MaxCargoCents = 50
	u.HarvestTicks++
	u.CargoValueAccum += float64(u.MaxCargoCents-u.BaseBountyCents) / float64(u.FillDurationTicks)
	bountyAfter := UnitCurrentBountyCents(u)
	if bountyAfter < bountyBefore {
		t.Fatalf("expected strictly monotonic bounty when switching Ore->Metal: before=%dc after=%dc", bountyBefore, bountyAfter)
	}
}

func TestWagerWeightedBossMeter(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	r.config = normalizeSnapshot(models.SPConfigSnapshot{
		Ruleset: models.SPRuleset{
			ArenaWidth:              2400,
			ArenaHeight:             1600,
			BossWagerThresholdCents: 5000, // $50.00
			BossEscapeSeconds:       50,
			MaxActiveHarvesters:     8,
		},
		Units: map[string]models.SPUnitConfig{
			"player:viper_interceptor": {
				UnitClass:     "viper_interceptor",
				FactionRole:   "player",
				WeightClass:   1,
				BaseCostCents: 10, // $0.10
				MaxAmmo:       30,
				IsEnabled:     true,
			},
			"player:flagship": {
				UnitClass:     "flagship",
				FactionRole:   "player",
				WeightClass:   5,
				BaseCostCents: 100, // $1.00
				MaxAmmo:       4,
				IsEnabled:     true,
			},
			"house_boss:flagship": {
				UnitClass:       "flagship",
				FactionRole:     "house_boss",
				WeightClass:     5,
				BaseBountyCents: 500,
				ShieldBase:      25000,
				HullBase:        25000,
				IsEnabled:       true,
			},
		},
	})

	// Seat 0 with $200.00 balance
	r.seats[0] = Seat{
		SeatIndex:        0,
		Occupied:         true,
		PlayerID:         1,
		Username:         "tester",
		BalanceCents:     20000,
		ActiveMultiplier: 1,
	}

	// Deploy 40 x $0.10 Vipers = $4.00 wagered (must NOT trigger $50.00 Boss Meter!)
	for i := 0; i < 40; i++ {
		r.handleDeployUnitLocked(nil, "viper_interceptor")
	}
	r.stepHouseSpawnersLocked(r.config.Ruleset)
	if r.bossActive {
		t.Fatalf("expected 40 x $0.10 ($4.00) NOT to trigger $50.00 wager-weighted Boss Meter")
	}
	if r.bossMeterCurrentCents != 400 {
		t.Fatalf("expected bossMeterCurrentCents=400, got %d", r.bossMeterCurrentCents)
	}

	// Switch to 25x and deploy 2 Flagships (2 x $25.00 = $50.00 -> total $54.00 >= $50.00)
	r.seats[0].ActiveMultiplier = 25
	r.handleDeployUnitLocked(nil, "flagship")
	r.handleDeployUnitLocked(nil, "flagship")
	r.stepHouseSpawnersLocked(r.config.Ruleset)

	if !r.bossActive {
		t.Fatalf("expected Boss to spawn after $54.00 wagered >= $50.00 threshold")
	}
	if r.bossMeterCurrentCents != 0 {
		t.Fatalf("expected bossMeterCurrentCents to reset to 0 on Boss spawn, got %d", r.bossMeterCurrentCents)
	}

	// Deploying while Boss is active must NOT pre-fill the next Boss Meter
	r.handleDeployUnitLocked(nil, "flagship")
	if r.bossMeterCurrentCents != 0 {
		t.Fatalf("expected Boss Meter to stay 0 while Boss is active, got %d", r.bossMeterCurrentCents)
	}
}

func TestProbabilisticRTPConvergence1xAnd25x(t *testing.T) {
	runTrial := func(mult uint8, trials int) float64 {
		r := newTestRoomWithRock(Vec2{}, 0)
		r.config.Ruleset.TargetRTPBps = 9200 // 92.00%
		r.seats[0] = Seat{SeatIndex: 0, Occupied: true, PlayerID: 1, BalanceCents: 100000000}

		// 5W Flagship: 100c * mult / 4 shots = 25c * mult per shot against 500c * mult Boss
		shotCost := 25.0 * float64(mult)
		totalWagered := shotCost * float64(trials)
		for i := 0; i < trials; i++ {
			boss := &Unit{
				ID:              "h-boss",
				UnitType:        "flagship",
				IsHouse:         true,
				IsBoss:          true,
				BaseBountyCents: 500,
				ShieldBase:      25000,
				Shields:         NewUniformVitals(25000),
			}
			r.popAllDBOps()
			r.rollProbabilisticHouseKillLocked(boss, Vec2{}, shotCost, 0, mult)
		}
		return float64(r.seats[0].TotalWon) / totalWagered
	}

	rtp1x := runTrial(1, 100000)
	rtp25x := runTrial(25, 100000)

	if math.Abs(rtp1x-0.92) > 0.055 {
		t.Fatalf("expected 1x realized RTP near 0.92 (+/-0.055), got %.4f", rtp1x)
	}
	if math.Abs(rtp25x-0.92) > 0.055 {
		t.Fatalf("expected 25x realized RTP near 0.92 (+/-0.055), got %.4f", rtp25x)
	}
}

func TestCryoMultiTargetAoEDoesNotInflateRTP(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	r.config.Ruleset.TargetRTPBps = 9200 // 92.00% -> 50% burst share should average 46.00%
	r.seats[0] = Seat{SeatIndex: 0, Occupied: true, PlayerID: 1, BalanceCents: 100000000}

	const trials = 50000
	const shotCost = 50.0 / 12.0 // $0.50 Cryo Flak / 12 rounds
	totalWagered := shotCost * float64(trials)

	for i := 0; i < trials; i++ {
		// 4 stacked $1.00 (100c) Harvesters inside the exact same Cryo blast radius
		r.units = map[string]*Unit{
			"h1": {ID: "h1", UnitType: "plasma_skimmer", IsHouse: true, WeightClass: 2, Pos: Vec2{X: 500, Y: 500}, BaseBountyCents: 100},
			"h2": {ID: "h2", UnitType: "plasma_skimmer", IsHouse: true, WeightClass: 2, Pos: Vec2{X: 510, Y: 500}, BaseBountyCents: 100},
			"h3": {ID: "h3", UnitType: "plasma_skimmer", IsHouse: true, WeightClass: 2, Pos: Vec2{X: 500, Y: 510}, BaseBountyCents: 100},
			"h4": {ID: "h4", UnitType: "plasma_skimmer", IsHouse: true, WeightClass: 2, Pos: Vec2{X: 510, Y: 510}, BaseBountyCents: 100},
		}
		r.world.CryoClouds = r.world.CryoClouds[:0]
		r.popAllDBOps()
		r.detonateCryoShellLocked(&Projectile{
			ID:             "pr-c",
			OwnerID:        "seat-0",
			SeatIndex:      0,
			IsHouse:        false,
			ProjType:       "cryo",
			ShotValueCents: shotCost,
			BetMultiplier:  1,
			CryoRadius:     85,
			CryoDuration:   360,
			CryoSlow:       0.45,
		}, Vec2{X: 505, Y: 505})
	}

	burstRTP := float64(r.seats[0].TotalWon) / totalWagered
	// Expected burst RTP is strictly 0.50 * 0.92 = 0.46 (NOT 4 * 0.46 = 1.84!)
	if math.Abs(burstRTP-0.46) > 0.06 {
		t.Fatalf("expected 4-target Cryo burst RTP near 0.46 (+/-0.06), got %.4f", burstRTP)
	}
}

func TestGlobalSingleSeatEnforcement(t *testing.T) {
	const pid = 99901
	defer releaseGlobalPlayerSeat(pid, "sp-table-1")
	defer releaseGlobalPlayerSeat(pid, "sp-table-2")

	if !claimGlobalPlayerSeat(pid, "sp-table-1") {
		t.Fatalf("expected first seat claim on sp-table-1 to succeed")
	}
	if claimGlobalPlayerSeat(pid, "sp-table-1") {
		t.Fatalf("expected duplicate seat claim on same table to be rejected")
	}
	if claimGlobalPlayerSeat(pid, "sp-table-2") {
		t.Fatalf("expected simultaneous seat claim on second table to be rejected")
	}

	// Releasing with wrong tableID must not unlock
	releaseGlobalPlayerSeat(pid, "sp-table-2")
	if claimGlobalPlayerSeat(pid, "sp-table-2") {
		t.Fatalf("expected release with mismatched tableID not to clear seat ownership")
	}

	releaseGlobalPlayerSeat(pid, "sp-table-1")
	if !claimGlobalPlayerSeat(pid, "sp-table-2") {
		t.Fatalf("expected seat claim on sp-table-2 to succeed after vacating sp-table-1")
	}
}

func TestOverflowSafeFIFODBQueueDrainsOnStop(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)

	const totalOps = 500
	const pid = 99902
	processed := make([]int64, 0, totalOps)
	r.dbOpExecutor = func(op dbWriteOp) {
		defer finishPlayerDBOp(op.playerID)
		processed = append(processed, op.deltaCents)
	}

	for i := 1; i <= totalOps; i++ {
		r.enqueueDBOp(dbWriteOp{
			kind:       dbOpAdjustWallet,
			playerID:   pid,
			deltaCents: int64(i),
		})
	}

	done := make(chan struct{})
	go func() {
		r.dbWriterLoop()
		close(done)
	}()

	close(r.stopCh)
	<-done

	if len(processed) != totalOps {
		t.Fatalf("expected all %d queued ops to drain before shutdown, got %d", totalOps, len(processed))
	}
	for i := 0; i < totalOps; i++ {
		if processed[i] != int64(i+1) {
			t.Fatalf("expected strict FIFO ordering at idx %d: want %d, got %d", i, i+1, processed[i])
		}
	}
}

func TestCodecOmitsLegacyAsteroidsWhenEnvObjectsPresent(t *testing.T) {
	r := newTestRoomWithRock(Vec2{X: 1200, Y: 800}, 42)
	codec := NewCodec()

	buf := codec.EncodeServerState(ServerStateSnapshot{
		Tick:    42,
		TableID: "sp-table-1",
		World:   r.world,
		Units:   r.units,
	})

	state := SpacePirates.GetRootAsSPServerState(buf, 0)
	if state.EnvObjectsLength() != 1 {
		t.Fatalf("expected 1 env object encoded, got %d", state.EnvObjectsLength())
	}
	if state.AsteroidsLength() != 0 {
		t.Fatalf("expected legacy asteroids vector to be omitted (len 0), got %d", state.AsteroidsLength())
	}

	var eo SpacePirates.SPEnvObject
	if !state.EnvObjects(&eo, 0) {
		t.Fatalf("failed to read env object 0")
	}
	if eo.ComponentsLength() != 1 {
		t.Fatalf("expected 1 asteroid rock component inside env object 0, got %d", eo.ComponentsLength())
	}
}

func TestResetRoomProtectsSeatedPlayersUntilForced(t *testing.T) {
	const pid = 99903
	r := newTestRoomWithRock(Vec2{}, 0)
	r.tableID = defaultTableID
	r.dbOpExecutor = func(op dbWriteOp) {
		defer finishPlayerDBOp(op.playerID)
	}

	roomsMu.Lock()
	prev := activeRooms[defaultTableID]
	activeRooms[defaultTableID] = r
	roomsMu.Unlock()
	defer func() {
		roomsMu.Lock()
		if prev != nil {
			activeRooms[defaultTableID] = prev
		} else {
			delete(activeRooms, defaultTableID)
		}
		roomsMu.Unlock()
		releaseGlobalPlayerSeat(pid, defaultTableID)
	}()

	if !claimGlobalPlayerSeat(pid, defaultTableID) {
		t.Fatalf("failed to claim test seat")
	}
	r.seats[0] = Seat{
		SeatIndex: 0,
		Occupied:  true,
		PlayerID:  pid,
		SessionID: 555,
		Username:  "pilot",
	}

	// Non-forced reset must refuse while a player is seated
	occ, running, err := ResetRoom(defaultTableID, false)
	if err != ErrRoomHasSeatedPlayers || !running || occ != 1 {
		t.Fatalf("expected ErrRoomHasSeatedPlayers with occ=1 running=true, got occ=%d running=%v err=%v", occ, running, err)
	}

	// Unknown table must return ErrTableNotFound
	if _, _, err := ResetRoom("nonexistent-pit", true); err == nil {
		t.Fatalf("expected error for unknown tableID")
	}

	// Forced reset must vacate seat, release global seat lock, remove active room, and close stopCh
	occ, running, err = ResetRoom(defaultTableID, true)
	if err != nil || !running || occ != 1 {
		t.Fatalf("expected forced reset to succeed with occ=1 running=true, got occ=%d running=%v err=%v", occ, running, err)
	}

	select {
	case <-r.stopCh:
	default:
		t.Fatalf("expected room stopCh to be closed after forced reset")
	}

	if !claimGlobalPlayerSeat(pid, defaultTableID) {
		t.Fatalf("expected global player seat lock to be released on forced reset")
	}
}

func TestViperStaysOnHarvesterUntilAttackedThenRetaliates(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	r.tick = 100

	// Deploy 2 Player Vipers (one becomes squad leader, one becomes follower)
	pLeader := &Unit{
		ID:              "p0-1",
		UnitType:        "viper_interceptor",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     1,
		Pos:             Vec2{X: 800, Y: 800},
		Angle:           0,
		Shields:         NewUniformVitals(1200),
		Hull:            NewUniformVitals(800),
		ShieldBase:      1200,
		HullBase:        800,
		Speed:           4.2,
		TurnRate:        0.18,
		CanFire:         true,
		ProjectileSpeed: 22,
		ProjectileRange: 550,
		OptimalRange:    320,
		AIBehavior:      "harvester_hunter",
	}
	pFollower := &Unit{
		ID:              "p0-2",
		UnitType:        "viper_interceptor",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     1,
		Pos:             Vec2{X: 820, Y: 840},
		Angle:           0,
		Shields:         NewUniformVitals(1200),
		Hull:            NewUniformVitals(800),
		ShieldBase:      1200,
		HullBase:        800,
		Speed:           4.2,
		TurnRate:        0.18,
		CanFire:         true,
		ProjectileSpeed: 22,
		ProjectileRange: 550,
		OptimalRange:    320,
		AIBehavior:      "harvester_hunter",
	}
	// Harvester to the EAST (+X), House Viper to the WEST (-X)
	harvester := &Unit{
		ID:              "h-harv-1",
		UnitType:        "mining_barge",
		FactionRole:     "house_harvester",
		IsHouse:         true,
		IsHarvester:     true,
		WeightClass:     2,
		Pos:             Vec2{X: 1120, Y: 800},
		Shields:         NewUniformVitals(1500),
		Hull:            NewUniformVitals(3000),
		BaseBountyCents: 100,
	}
	houseViper := &Unit{
		ID:              "h-esc-1",
		UnitType:        "viper_interceptor",
		FactionRole:     "house_escort",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 600, Y: 800},
		Shields:         NewUniformVitals(900),
		Hull:            NewUniformVitals(900),
		BaseBountyCents: 25,
	}

	r.units[pLeader.ID] = pLeader
	r.units[pFollower.ID] = pFollower
	r.units[harvester.ID] = harvester
	r.units[houseViper.ID] = houseViper

	// 1. Unprovoked: both leader and follower Vipers must stay aimed EAST at the Harvester (not the closer House Viper west)
	for i := 0; i < 15; i++ {
		r.tick++
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
	}
	if angleDiffAbs(pLeader.Angle, 0) > 0.25 {
		t.Fatalf("expected unprovoked leader Viper to aim east at Harvester (0 rad), got %.2f", pLeader.Angle)
	}
	if angleDiffAbs(pFollower.Angle, 0) > 0.35 {
		t.Fatalf("expected unprovoked follower Viper to aim east at Harvester (0 rad), got %.2f", pFollower.Angle)
	}

	// 2. House Viper hits both Player Vipers via swept projectile
	r.projectiles = append(r.projectiles,
		&Projectile{
			ID:            "hp-1",
			OwnerID:       "house",
			ShooterUnitID: houseViper.ID,
			IsHouse:       true,
			ProjType:      "laser",
			Pos:           Vec2{X: pLeader.Pos.X - 5, Y: pLeader.Pos.Y},
			PrevPos:       Vec2{X: pLeader.Pos.X - 20, Y: pLeader.Pos.Y},
			JustSpawned:   true,
			Vel:           Vec2{X: 25, Y: 0},
			Life:          10,
			Damage:        50,
		},
		&Projectile{
			ID:            "hp-2",
			OwnerID:       "house",
			ShooterUnitID: houseViper.ID,
			IsHouse:       true,
			ProjType:      "laser",
			Pos:           Vec2{X: pFollower.Pos.X - 5, Y: pFollower.Pos.Y},
			PrevPos:       Vec2{X: pFollower.Pos.X - 20, Y: pFollower.Pos.Y},
			JustSpawned:   true,
			Vel:           Vec2{X: 25, Y: 0},
			Life:          10,
			Damage:        50,
		},
	)
	r.stepProjectilesLocked()

	if pLeader.LastAttackerID != houseViper.ID || pFollower.LastAttackerID != houseViper.ID {
		t.Fatalf("expected House projectile hit to record LastAttackerID=%q on both Vipers (got %q, %q)",
			houseViper.ID, pLeader.LastAttackerID, pFollower.LastAttackerID)
	}

	// 3. Now both Player Vipers must break off from the Harvester, turn WEST toward House Viper, and fire back
	leaderFired := false
	followerFired := false
	for i := 0; i < 35; i++ {
		r.tick++
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
		if pLeader.IsFiring {
			leaderFired = true
		}
		if pFollower.IsFiring {
			followerFired = true
		}
	}
	if pLeader.AIState != "RETALIATE" || !leaderFired {
		t.Fatalf("expected leader Viper to RETALIATE and fire back (state=%s fired=%v angle=%.2f)", pLeader.AIState, leaderFired, pLeader.Angle)
	}
	if pFollower.AIState != "RETALIATE" || !followerFired {
		t.Fatalf("expected follower Viper to RETALIATE and fire back (state=%s fired=%v angle=%.2f)", pFollower.AIState, followerFired, pFollower.Angle)
	}
	if math.Cos(pLeader.Angle) > -0.7 || math.Cos(pFollower.Angle) > -0.7 {
		t.Fatalf("expected retaliating Vipers to point west toward House Viper (cos=%.2f, %.2f)", math.Cos(pLeader.Angle), math.Cos(pFollower.Angle))
	}
}

func TestHeavyFlagshipRetaliatesAgainstHouseViper(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	r.tick = 200

	flagship := &Unit{
		ID:              "p0-fs",
		UnitType:        "flagship",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     5,
		Pos:             Vec2{X: 1000, Y: 800},
		Angle:           0,
		Shields:         NewUniformVitals(6500),
		Hull:            NewUniformVitals(4500),
		Speed:           1.6,
		TurnRate:        0.12,
		CanFire:         true,
		ProjectileSpeed: 22,
		ProjectileRange: 850,
		OptimalRange:    600,
		AIBehavior:      "bounty_flagship",
	}
	boss := &Unit{
		ID:              "h-boss-1",
		UnitType:        "flagship",
		FactionRole:     "house_boss",
		IsHouse:         true,
		IsBoss:          true,
		WeightClass:     5,
		Pos:             Vec2{X: 1500, Y: 800},
		BaseBountyCents: 2000,
	}
	houseViper := &Unit{
		ID:              "h-esc-9",
		UnitType:        "viper_interceptor",
		FactionRole:     "house_escort",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 700, Y: 800},
		BaseBountyCents: 25,
	}

	r.units[flagship.ID] = flagship
	r.units[boss.ID] = boss
	r.units[houseViper.ID] = houseViper

	// Record hit from House Viper
	flagship.LastAttackerID = houseViper.ID
	flagship.LastAttackedTick = r.tick

	fired := false
	for i := 0; i < 40; i++ {
		r.tick++
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
		if flagship.IsFiring {
			fired = true
		}
	}
	if flagship.AIState != "RETALIATE" || !fired || math.Cos(flagship.Angle) > -0.7 {
		t.Fatalf("expected heavy Flagship to retaliate westward against attacking House Viper (state=%s fired=%v cos=%.2f)",
			flagship.AIState, fired, math.Cos(flagship.Angle))
	}
}

func TestRetreatingShipFiresRearwardViaReverseThrust(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)

	// Retreating House Escort near left edge (should flee WEST: Vel.X < 0)
	// while a Player pursuer is directly EAST of it (+X: Angle ≈ 0).
	escort := &Unit{
		ID:              "h-esc-retreat",
		UnitType:        "viper_interceptor",
		FactionRole:     "house_escort",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 300, Y: 800},
		Angle:           math.Pi, // initially facing west
		Speed:           3.6,
		TurnRate:        0.18,
		CanFire:         true,
		ProjectileSpeed: 19,
		ProjectileRange: 500,
		OptimalRange:    320,
		AIState:         "ESCAPE",
	}
	pursuer := &Unit{
		ID:          "p0-chaser",
		UnitType:    "viper_interceptor",
		FactionRole: "player",
		SeatIndex:   0,
		IsHouse:     false,
		WeightClass: 1,
		Pos:         Vec2{X: 560, Y: 800}, // 260px east of retreating escort
	}
	r.units[escort.ID] = escort
	r.units[pursuer.ID] = pursuer

	startX := escort.Pos.X
	firedWhileRetreating := false
	for i := 0; i < 35 && !escort.IsDestroyed; i++ {
		stepEscortAI(escort, r.units, r.world)
		if escort.IsFiring && escort.Vel.X < -0.5 && math.Cos(escort.Angle) > 0.85 {
			firedWhileRetreating = true
		}
	}

	if escort.Pos.X >= startX-30 {
		t.Fatalf("expected escaping escort to keep retreating west via reverse thrust (startX=%.1f endX=%.1f)", startX, escort.Pos.X)
	}
	if !firedWhileRetreating {
		t.Fatalf("expected retreating escort to rotate nose east (Angle=%.2f) and fire back while flying west (Vel.X=%.2f)", escort.Angle, escort.Vel.X)
	}
}

func TestPlayerPursuesStealthedPlasmaSkimmerIntoNebula(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	r.world.Env.Objects = []*envphysics.ActiveEnvObject{
		{
			ID:             1,
			ObjectType:     "nebula_field",
			Center:         envphysics.Vec2{X: 1200, Y: 700},
			BoundingRadius: 140,
			Physics: models.EnvPhysicsProfile{
				ProjectileBehavior: "pass",
				RadarOpaque:        true,
				VisualRangeMult:    0.5,
			},
			Components: []*envphysics.EnvComponent{
				{
					ID:     10,
					Kind:   "nebula_blob",
					Pos:    envphysics.Vec2{X: 1200, Y: 700},
					Radius: 110,
				},
			},
		},
	}

	skimmer := &Unit{
		ID:              "h-harv-neb",
		UnitType:        "plasma_skimmer",
		FactionRole:     "house_harvester",
		IsHouse:         true,
		IsHarvester:     true,
		WeightClass:     2,
		Pos:             Vec2{X: 1200, Y: 700},
		BaseBountyCents: 25,
	}
	viper := &Unit{
		ID:              "p0-viper",
		UnitType:        "viper_interceptor",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     1,
		Pos:             Vec2{X: 680, Y: 700}, // 520px west (> 275px stealth lock range, > 320px OptimalRange)
		Angle:           0,
		Speed:           4.2,
		TurnRate:        0.18,
		CanFire:         true,
		ProjectileSpeed: 22,
		ProjectileRange: 550,
		OptimalRange:    320,
		AIBehavior:      "harvester_hunter",
	}
	r.units[skimmer.ID] = skimmer
	r.units[viper.ID] = viper

	firedOutsideStealthRange := false
	firedInsideStealthRange := false
	for i := 0; i < 160; i++ {
		r.tick++
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
		StepUnitEnvPhysics(skimmer, r.world)
		StepUnitEnvPhysics(viper, r.world)
		d := math.Hypot(skimmer.Pos.X-viper.Pos.X, skimmer.Pos.Y-viper.Pos.Y)
		if viper.IsFiring {
			if d > viper.ProjectileRange*0.5+1.0 {
				firedOutsideStealthRange = true
			} else {
				firedInsideStealthRange = true
			}
		}
	}

	if firedOutsideStealthRange {
		t.Fatalf("expected Viper to hold fire on stealthed plasma_skimmer until inside 50%% lock range (275px)")
	}
	finalDist := math.Hypot(skimmer.Pos.X-viper.Pos.X, skimmer.Pos.Y-viper.Pos.Y)
	if finalDist > 260.0 || !firedInsideStealthRange {
		t.Fatalf("expected Viper to dive into nebula and fire on stealthed plasma_skimmer (finalDist=%.1f fired=%v state=%s)",
			finalDist, firedInsideStealthRange, viper.AIState)
	}

	// Verify House AI still respects nebula stealth against a stealthed Player ship beyond 50% range
	stealthedPlayer := &Unit{
		ID:          "p0-hidden",
		UnitType:    "viper_interceptor",
		FactionRole: "player",
		SeatIndex:   0,
		IsHouse:     false,
		WeightClass: 1,
		Pos:         Vec2{X: 1200, Y: 700},
	}
	houseEscort := &Unit{
		ID:              "h-esc-1",
		UnitType:        "viper_interceptor",
		FactionRole:     "house_escort",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 800, Y: 700}, // 400px > 250px stealth range
		ProjectileRange: 500,
	}
	onlyHidden := map[string]*Unit{stealthedPlayer.ID: stealthedPlayer, houseEscort.ID: houseEscort}
	if seen, _ := findNearestVisiblePlayerUnit(houseEscort, houseEscort.Pos, onlyHidden, r.world); seen != nil {
		t.Fatalf("expected House escort to remain unable to acquire stealthed Player ship at 400px")
	}
}

func TestFlankCommitsAroundCoverAndResolvesLeadLOSDeadlock(t *testing.T) {
	r := newTestRoomWithRock(Vec2{X: 1000, Y: 700}, 55)

	viper := &Unit{
		ID:              "p0-flank",
		UnitType:        "viper_interceptor",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     1,
		Pos:             Vec2{X: 820, Y: 700},
		Angle:           0,
		Speed:           4.2,
		TurnRate:        0.18,
		CanFire:         true,
		ProjectileSpeed: 22,
		ProjectileRange: 550,
		OptimalRange:    320,
		AIBehavior:      "harvester_hunter",
	}
	harv := &Unit{
		ID:              "h-harv-cover",
		UnitType:        "mining_barge",
		FactionRole:     "house_harvester",
		IsHouse:         true,
		IsHarvester:     true,
		WeightClass:     2,
		Pos:             Vec2{X: 1180, Y: 700},
		Vel:             Vec2{X: 0, Y: 0.35},
		BaseBountyCents: 50,
	}
	r.units[viper.ID] = viper
	r.units[harv.ID] = harv

	var lastSide int8
	flips := 0
	clearedAndFired := false
	for i := 0; i < 160; i++ {
		r.tick++
		harv.Pos.Y += harv.Vel.Y
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
		if viper.AIState == "FLANK" {
			if lastSide != 0 && viper.FlankSide != 0 && viper.FlankSide != lastSide {
				flips++
			}
			if viper.FlankSide != 0 {
				lastSide = viper.FlankSide
			}
		}
		if viper.IsFiring {
			clearedAndFired = true
			break
		}
	}

	if flips > 1 {
		t.Fatalf("expected committed flank around rock without flip-flop oscillation, got %d flips", flips)
	}
	if !clearedAndFired {
		t.Fatalf("expected Viper to flank around cover, regain target+lead LOS, and fire (pos=(%.1f,%.1f) state=%s)",
			viper.Pos.X, viper.Pos.Y, viper.AIState)
	}
}

func TestSingularityRiftPointBlankAssault(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	r.world.Env.Objects = []*envphysics.ActiveEnvObject{
		{
			ID:             1,
			ObjectType:     "singularity_rift",
			Center:         envphysics.Vec2{X: 1400, Y: 700},
			BoundingRadius: 170,
			Physics: models.EnvPhysicsProfile{
				ProjectileBehavior: "refract",
				RefractAngleRad:    0.45,
				RepulsionRadius:    165,
			},
			Components: []*envphysics.EnvComponent{
				{
					ID:          10,
					Kind:        "rift_field",
					Pos:         envphysics.Vec2{X: 1400, Y: 700},
					Radius:      165,
					InnerRadius: 42,
				},
				{
					ID:     11,
					Kind:   "rift_core",
					Pos:    envphysics.Vec2{X: 1400, Y: 700},
					Radius: 42,
				},
			},
		},
	}

	grav := &Unit{
		ID:              "h-harv-grav",
		UnitType:        "grav_extractor",
		FactionRole:     "house_harvester",
		IsHouse:         true,
		IsHarvester:     true,
		WeightClass:     3,
		Pos:             Vec2{X: 1494, Y: 700}, // 94px from rift center, inside 165px rift_field
		ShieldBase:      6000,
		HullBase:        8000,
		Shields:         NewUniformVitals(6000),
		Hull:            NewUniformVitals(8000),
		BaseBountyCents: 100000, // huge bounty so first hit triggers cosmetic shield pulse cleanly
	}
	viper := &Unit{
		ID:              "p0-rift-viper",
		UnitType:        "viper_interceptor",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     1,
		Pos:             Vec2{X: 1760, Y: 700}, // 266px east of grav_extractor, outside rift_field
		Angle:           math.Pi,
		Speed:           4.2,
		TurnRate:        0.18,
		CanFire:         true,
		MaxCooldown:     10,
		MaxAmmo:         30,
		CurrentAmmo:     30,
		WagerCents:      10,
		ProjectileSpeed: 22,
		ProjectileRange: 550,
		OptimalRange:    320,
		ProjType:        "laser",
		AIBehavior:      "harvester_hunter",
	}
	r.units[grav.ID] = grav
	r.units[viper.ID] = viper

	maxRiftFireDist := riftCloseEngagementRange(viper, grav) + 28.0
	firedTooFar := false
	hitLanded := false
	for i := 0; i < 120; i++ {
		r.tick++
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
		d := math.Hypot(grav.Pos.X-viper.Pos.X, grav.Pos.Y-viper.Pos.Y)
		if viper.IsFiring && d > maxRiftFireDist+1.0 {
			firedTooFar = true
		}
		r.stepWeaponsLocked()
		r.stepProjectilesLocked()
		if grav.IsDestroyed ||
			grav.Shields.Front < 6000 || grav.Shields.Rear < 6000 ||
			grav.Shields.Port < 6000 || grav.Shields.Starboard < 6000 {
			hitLanded = true
			break
		}
	}

	if firedTooFar {
		t.Fatalf("expected Viper to hold paid ammo outside point-blank rift envelope (<=%.1fpx)", maxRiftFireDist)
	}
	if !hitLanded {
		t.Fatalf("expected Viper to dive into rift_field and land a hit on grav_extractor (dist=%.1f ammo=%d/%d)",
			math.Hypot(grav.Pos.X-viper.Pos.X, grav.Pos.Y-viper.Pos.Y), viper.CurrentAmmo, viper.MaxAmmo)
	}
}

func TestGasGiantOuterNodeNotBlockedByEvade(t *testing.T) {
	r := newTestRoomWithRock(Vec2{}, 0)
	// 0.65-scaled Aether Gas Giant (gas_deep r=121.55, outer skim1 node at 128.7)
	r.world.Env.Objects = []*envphysics.ActiveEnvObject{
		{
			ID:             1,
			ObjectType:     "gas_giant",
			Center:         envphysics.Vec2{X: 1400, Y: 700},
			BoundingRadius: 146.25,
			Components: []*envphysics.EnvComponent{
				{ID: 10, Kind: "gas_core", Pos: envphysics.Vec2{X: 1400, Y: 700}, Radius: 85.8},
				{ID: 11, Kind: "gas_deep", Pos: envphysics.Vec2{X: 1400, Y: 700}, Radius: 121.55, InnerRadius: 85.8},
				{ID: 12, Kind: "gas_outer", Pos: envphysics.Vec2{X: 1400, Y: 700}, Radius: 143.0, InnerRadius: 121.55},
			},
		},
	}

	outerShip := &Unit{ID: "p0-1", UnitType: "viper_interceptor", WeightClass: 1, Pos: Vec2{X: 1555, Y: 700}} // 155px from center
	if _, urgent := ComputeHazardAvoidanceVector(outerShip, r.world); urgent {
		t.Fatalf("expected outer-ring combat/harvest zone (155px) not to trigger Gas Giant EVADE")
	}

	deepEdgeShip := &Unit{ID: "p0-2", UnitType: "viper_interceptor", WeightClass: 1, Pos: Vec2{X: 1525, Y: 700}} // 125px (< 121.55 + 10)
	steer, urgent := ComputeHazardAvoidanceVector(deepEdgeShip, r.world)
	if !urgent || steer.X <= 0 {
		t.Fatalf("expected ship at gas_deep edge (125px) to urgently steer outward (urgent=%v steer=(%.2f,%.2f))", urgent, steer.X, steer.Y)
	}
}

func TestGunshipForwardScreenNoYoYoAndLeaderViperDiscipline(t *testing.T) {
	// 1. Assault Gunship follower under Flagship settles forward-flank and fires without yo-yoing
	r := newTestRoomWithRock(Vec2{}, 0)
	r.world.ArenaWidth = 2800
	r.world.ArenaHeight = 1400
	r.world.Env.ArenaWidth = 2800
	r.world.Env.ArenaHeight = 1400

	flagship := &Unit{
		ID:              "p0-1",
		UnitType:        "flagship",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     5,
		Pos:             Vec2{X: 800, Y: 700},
		Angle:           0,
		Speed:           1.6,
		TurnRate:        0.07,
		CanFire:         true,
		ProjectileSpeed: 22,
		ProjectileRange: 850,
		OptimalRange:    600,
		AIBehavior:      "bounty_flagship",
	}
	gunship := &Unit{
		ID:              "p0-2",
		UnitType:        "assault_gunship",
		FactionRole:     "player",
		SeatIndex:       0,
		IsHouse:         false,
		WeightClass:     2,
		Pos:             Vec2{X: 740, Y: 720},
		Angle:           0,
		Speed:           3.1,
		TurnRate:        0.13,
		CanFire:         true,
		ProjectileSpeed: 18,
		ProjectileRange: 650,
		OptimalRange:    400,
		AIBehavior:      "escort_interceptor",
	}
	harv := &Unit{
		ID:              "h-harv-1",
		UnitType:        "mining_barge",
		FactionRole:     "house_harvester",
		IsHouse:         true,
		IsHarvester:     true,
		WeightClass:     2,
		Pos:             Vec2{X: 1400, Y: 700}, // 600px east of Flagship
		BaseBountyCents: 100,
	}
	r.units[flagship.ID] = flagship
	r.units[gunship.ID] = gunship
	r.units[harv.ID] = harv

	transitions := 0
	prevState := ""
	gunshipFired := false
	for i := 0; i < 120; i++ {
		r.tick++
		stepPlayerSeatAI(0, r.units, r.world, r.tick)
		if prevState != "" && gunship.AIState != prevState {
			transitions++
		}
		prevState = gunship.AIState
		if gunship.IsFiring {
			gunshipFired = true
		}
	}

	if gunship.Pos.X <= flagship.Pos.X {
		t.Fatalf("expected Gunship forward-flank screen ahead of Flagship (gunshipX=%.1f flagshipX=%.1f)", gunship.Pos.X, flagship.Pos.X)
	}
	if !gunshipFired {
		t.Fatalf("expected Gunship in forward-flank screen to fire on Harvester (dist=%.1f state=%s)",
			math.Hypot(harv.Pos.X-gunship.Pos.X, harv.Pos.Y-gunship.Pos.Y), gunship.AIState)
	}
	if transitions > 2 {
		t.Fatalf("expected Gunship not to yo-yo between INTERCEPT and FORMATION, got %d transitions", transitions)
	}

	// 2. Unprovoked leader Viper keeps strict Harvester discipline across 2800x1400 widescreen pit
	leaderViper := &Unit{
		ID:              "p1-1",
		UnitType:        "viper_interceptor",
		FactionRole:     "player",
		SeatIndex:       1,
		IsHouse:         false,
		WeightClass:     1,
		Pos:             Vec2{X: 200, Y: 700},
		ProjectileRange: 550,
		AIBehavior:      "harvester_hunter",
	}
	nearEscort := &Unit{
		ID:              "h-esc-near",
		UnitType:        "viper_interceptor",
		FactionRole:     "house_escort",
		IsHouse:         true,
		WeightClass:     1,
		Pos:             Vec2{X: 400, Y: 700}, // 200px away
		BaseBountyCents: 20,
	}
	farHarv := &Unit{
		ID:              "h-harv-far",
		UnitType:        "mining_barge",
		FactionRole:     "house_harvester",
		IsHouse:         true,
		IsHarvester:     true,
		WeightClass:     2,
		Pos:             Vec2{X: 2600, Y: 700}, // 2400px away
		BaseBountyCents: 15,
	}
	wideUnits := map[string]*Unit{
		leaderViper.ID: leaderViper,
		nearEscort.ID:  nearEscort,
		farHarv.ID:     farHarv,
	}
	picked := pickLeaderTarget(leaderViper, wideUnits, map[string]bool{}, r.world)
	if picked == nil || picked.ID != farHarv.ID {
		gotID := "<nil>"
		if picked != nil {
			gotID = picked.ID
		}
		t.Fatalf("expected unprovoked leader Viper to prioritize far Harvester (%s) over near Escort across 2800px pit, got %s", farHarv.ID, gotID)
	}
}





