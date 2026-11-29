package basicMatch

import (
	"testing"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/models"
)

func makeBayTestMatch() (*MatchState, *Unit, *Unit) {
	snap := makeBasicMatchTestSnapshot()
	snap.Ruleset.RepairMetalPerWeight = 50
	snap.Ruleset.FlagshipBayAutoRelaunch = false
	snap.Ruleset.BattalionBayAutoRelaunch = true
	snap.Ruleset.StaggeredLaunchDelayTicks = 10
	snap.Ruleset.StartingResources = map[string]int{
		"metal": 600, "ore": 300, "isotopes": 200, "plasma_gas": 200, "graviton_cores": 100,
	}

	snap.Units["viper_interceptor"] = models.ResolvedModeUnitConfig{
		WeightClass: 1, ShieldBase: 100, HullBase: 50, Speed: 2.0, EffectiveMaxAmmo: -1,
	}
	snap.Units["assault_gunship"] = models.ResolvedModeUnitConfig{
		WeightClass: 2, ShieldBase: 200, HullBase: 200, Speed: 1.6, EffectiveMaxAmmo: -1,
	}
	snap.Units["aegis_repair"] = models.ResolvedModeUnitConfig{
		WeightClass: 2, ShieldBase: 800, HullBase: 100, Speed: 1.5, EffectiveMaxAmmo: -1,
	}
	snap.Units["battalion_command_ship"] = models.ResolvedModeUnitConfig{
		WeightClass: 5, ShieldBase: 1500, HullBase: 1200, Speed: 1.3, PortDockingBayStatus: true, StarboardDeploymentBay: true, EffectiveMaxAmmo: -1,
	}

	m := NewMatchState("basic_match", snap, nil)
	flagship, _ := m.SpawnUnit("factionA", "flagship", ai.Vec2{X: 1000, Y: 1000}, 0, 0, 0, false, "")
	battCmd, _ := m.SpawnUnit("factionA", "battalion_command_ship", ai.Vec2{X: 2000, Y: 1000}, 1, 0, 0, false, flagship.Agent.ID)

	m.Factions["factionA"] = &FactionState{
		FactionID:  "factionA",
		FlagshipID: flagship.Agent.ID,
		Resources:  m.NewFactionResources(),
		Bays:       make(map[string]*CarrierBay),
	}
	EnsureCarrierBay(m, "factionA", flagship)
	EnsureCarrierBay(m, "factionA", battCmd)
	return m, flagship, battCmd
}

func TestWeightClassIdenticalRepairTimeForAll2WUnits(t *testing.T) {
	m, flagship, _ := makeBayTestMatch()

	viper, _ := m.SpawnUnit("factionA", "viper_interceptor", ai.Vec2{X: 1010, Y: 1000}, 0, 1, 0, false, flagship.Agent.ID)
	gunship, _ := m.SpawnUnit("factionA", "assault_gunship", ai.Vec2{X: 1020, Y: 1000}, 0, 1, 1, false, flagship.Agent.ID)
	repair, _ := m.SpawnUnit("factionA", "aegis_repair", ai.Vec2{X: 1030, Y: 1000}, 0, 1, 2, false, flagship.Agent.ID)
	lancer, _ := m.SpawnUnit("factionA", "lancer_corvette", ai.Vec2{X: 1040, Y: 1000}, 0, 1, 3, false, flagship.Agent.ID)

	// Damage all 4 units
	viper.Agent.Shields.Front = 0
	gunship.Agent.Shields.Front = 0
	repair.Agent.Hull.Rear = 20
	lancer.Agent.Shields.Front = 0

	DockUnitIntoBay(m, viper, flagship, false)
	DockUnitIntoBay(m, gunship, flagship, false)
	DockUnitIntoBay(m, repair, flagship, false)
	DockUnitIntoBay(m, lancer, flagship, false)

	bay := m.Factions["factionA"].Bays[flagship.Agent.ID]
	if len(bay.Docked) != 4 {
		t.Fatalf("expected 4 docked units, got %d", len(bay.Docked))
	}

	// 1W = 4s (240 ticks), all 2W = 7s (420 ticks), 4W = 16s (960 ticks)
	if bay.Docked[0].TotalRepairTicks != 240 {
		t.Fatalf("expected 1W viper repair = 240 ticks, got %d", bay.Docked[0].TotalRepairTicks)
	}
	if bay.Docked[1].TotalRepairTicks != 420 || bay.Docked[2].TotalRepairTicks != 420 {
		t.Fatalf("expected BOTH 2W units (gunship & aegis_repair) to share identical 420 tick repair time, got %d and %d",
			bay.Docked[1].TotalRepairTicks, bay.Docked[2].TotalRepairTicks)
	}
	if bay.Docked[3].TotalRepairTicks != 960 {
		t.Fatalf("expected 4W lancer repair = 960 ticks, got %d", bay.Docked[3].TotalRepairTicks)
	}
}

func TestFlagshipStaysDockedUntilManualDeployWhileBattalionAutoRelaunches(t *testing.T) {
	m, flagship, battCmd := makeBayTestMatch()

	flagShipUnit, _ := m.SpawnUnit("factionA", "assault_gunship", ai.Vec2{X: 1020, Y: 1000}, 0, 1, 0, true, flagship.Agent.ID)
	battUnit, _ := m.SpawnUnit("factionA", "assault_gunship", ai.Vec2{X: 2020, Y: 1000}, 1, 2, 0, true, battCmd.Agent.ID)

	flagShipUnit.Agent.Shields.Front = 0
	flagShipUnit.Agent.Hull.Front = 50
	battUnit.Agent.Shields.Front = 0
	battUnit.Agent.Hull.Front = 50

	DockUnitIntoBay(m, flagShipUnit, flagship, false)
	DockUnitIntoBay(m, battUnit, battCmd, false)

	// Step past 7s (420 ticks) + launch debounce
	for i := 0; i < 440; i++ {
		StepCarrierBays(m)
	}

	// Flagship unit must be 100% repaired AND STILL DOCKED waiting for manual redeploy!
	if !flagShipUnit.Agent.IsDocked {
		t.Fatalf("expected unit repaired in Flagship bay to stay docked until manually redeployed")
	}
	if flagShipUnit.Agent.Shields.Front != 200 || flagShipUnit.Agent.Hull.Front != 200 {
		t.Fatalf("expected Flagship docked unit to be repaired to 100%%, got shields=%.1f hull=%.1f",
			flagShipUnit.Agent.Shields.Front, flagShipUnit.Agent.Hull.Front)
	}

	// Battalion Command Ship unit must have AUTOMATICALLY relaunched at 100% shields & hull!
	if battUnit.Agent.IsDocked {
		t.Fatalf("expected unit repaired in Battalion Command Ship bay to auto-relaunch upon completion")
	}
	if battUnit.Agent.Shields.Front != 200 || battUnit.Agent.Hull.Front != 200 {
		t.Fatalf("expected auto-relaunched Battalion unit to have 100%% shields & hull, got shields=%.1f hull=%.1f",
			battUnit.Agent.Shields.Front, battUnit.Agent.Hull.Front)
	}

	// Now manually redeploy Squad 1 from Flagship bay
	count := QueueManualDeploySquad(m, "factionA", 1, flagship.Agent.ID)
	if count != 1 {
		t.Fatalf("expected manual deploy to queue 1 ship, got %d", count)
	}
	StepCarrierBays(m)
	if flagShipUnit.Agent.IsDocked {
		t.Fatalf("expected Flagship unit to launch after manual deploy")
	}
}

func TestRepairPausesWhenMetalDepletedAndResumes(t *testing.T) {
	m, flagship, _ := makeBayTestMatch()
	m.Factions["factionA"].Resources["metal"] = 0

	gunship, _ := m.SpawnUnit("factionA", "assault_gunship", ai.Vec2{X: 1020, Y: 1000}, 0, 1, 0, true, flagship.Agent.ID)
	gunship.Agent.Shields.Front = 0
	DockUnitIntoBay(m, gunship, flagship, false)

	for i := 0; i < 100; i++ {
		StepCarrierBays(m)
	}
	bay := m.Factions["factionA"].Bays[flagship.Agent.ID]
	if bay.Docked[0].RepairComplete || bay.Docked[0].RepairRemainingTicks != 420 {
		t.Fatalf("expected repair to pause at 0 Metal (420 ticks left), got %d complete=%v",
			bay.Docked[0].RepairRemainingTicks, bay.Docked[0].RepairComplete)
	}

	// Replenish Metal -> repair completes cleanly and deducts exact MetalRequired (2W * 50 = 100)
	m.Factions["factionA"].Resources["metal"] = 150
	for i := 0; i < 425; i++ {
		StepCarrierBays(m)
	}
	if !bay.Docked[0].RepairComplete {
		t.Fatalf("expected repair to complete once Metal replenished")
	}
	if m.Factions["factionA"].Resources["metal"] != 50 {
		t.Fatalf("expected exact 100 Metal deducted (50 remaining), got %d", m.Factions["factionA"].Resources["metal"])
	}
}
