package basicMatch

import (
	"testing"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/models"
)

func makeEconomyTestMatch() (*MatchState, *Unit) {
	snap := makeBasicMatchTestSnapshot()
	snap.Ruleset.HarvesterCycleSec = 3.0
	snap.Ruleset.HarvesterYieldPerCycle = 50
	snap.Ruleset.HarvesterCargoCap = 500
	snap.Ruleset.WreckageDecaySec = 180.0
	snap.Ruleset.StartingResources = map[string]int{
		"metal": 100, "ore": 100, "isotopes": 100, "plasma_gas": 100, "graviton_cores": 50,
	}

	lancerCfg := snap.Units["lancer_corvette"]
	lancerCfg.EffectivePayloadConfig.AmmoRecipe = map[string]int{"metal": 8, "plasma_gas": 4, "isotopes": 2}
	lancerCfg.WreckageProfile = models.WreckageProfile{BaseMetal: 400, BaseOre: 160, PreservesAmmo: true}
	snap.Units["lancer_corvette"] = lancerCfg

	snap.Units["supply_tender"] = models.ResolvedModeUnitConfig{
		WeightClass: 2, ShieldBase: 200, HullBase: 300, Speed: 1.15,
		EffectivePayloadType: "resupply_tether",
		EffectivePayloadConfig: models.PayloadConfig{
			TetherRange: 220, SalvageRange: 160, SynthDelaySec: 1.0, InstantCrateTransfer: true,
		},
		EffectiveMaxAmmo: -1,
	}
	snap.Units["mining_barge"] = models.ResolvedModeUnitConfig{
		WeightClass: 2, ShieldBase: 150, HullBase: 300, Speed: 1.1,
		EffectivePayloadType: "extraction_beam",
		EffectivePayloadConfig: models.PayloadConfig{
			ExtractRange: 120, ResourceKeys: []string{"metal", "ore"},
		},
		EffectiveMaxAmmo: -1,
	}
	snap.Units["aegis_repair"] = models.ResolvedModeUnitConfig{
		WeightClass: 2, ShieldBase: 800, HullBase: 100, Speed: 1.5,
		EffectivePayloadType: "repair_nanite_beam",
		EffectivePayloadConfig: models.PayloadConfig{
			RepairRange: 220, RepairHullPerSec: 60, RepairShieldPerSec: 60, ReconstructShatteredShields: true, MetalCostPerSec: 6,
		},
		EffectiveMaxAmmo: -1,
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

func TestWreckagePreMadeAmmoSalvageAndInstantResupply(t *testing.T) {
	m, _ := makeEconomyTestMatch()

	// Enemy Lancer dies with 6 unspent slugs remaining out of 10
	enemyLancer, _ := m.SpawnUnit("factionB", "lancer_corvette", ai.Vec2{X: 1500, Y: 1000}, 1, 1, 0, false, "")
	enemyLancer.Agent.CurrentAmmo = 6
	ApplyQuadrantDamage(m, enemyLancer, 5000, 1.0, 1.0, 1.0, 0, "factionA", "test")

	if len(m.Wrecks) != 1 {
		t.Fatalf("expected destroyed Lancer to spawn 1 wreckage field, got %d", len(m.Wrecks))
	}
	wf := m.Wrecks[0]
	if wf.View.PreservedAmmo["lancer_corvette"] != 6 || wf.View.StructuralMetal != 400 {
		t.Fatalf("expected wreck with 6 preserved Lancer slugs & 400 metal, got %+v", wf.View)
	}

	// Non-Tender ship cannot salvage the wreck
	allyLancer, _ := m.SpawnUnit("factionA", "lancer_corvette", ai.Vec2{X: 1520, Y: 1000}, 1, 1, 0, false, "")
	allyLancer.Agent.CurrentAmmo = 0
	allyLancer.Agent.Intent.Ability = ai.AbilitySalvageWreck
	allyLancer.Agent.Intent.TargetWreckID = wf.View.ID
	ProcessSupplyTenderAbility(m, allyLancer)
	if wf.View.PreservedAmmo["lancer_corvette"] != 6 {
		t.Fatalf("non-Supply Tender must NEVER be allowed to salvage wrecks")
	}

	// Supply Tender salvages wreck -> scoops 6 pre-made crates immediately (1 tick!)
	tender, _ := m.SpawnUnit("factionA", "supply_tender", ai.Vec2{X: 1510, Y: 1000}, 0, 0, 0, false, "")
	tender.Agent.Intent.Ability = ai.AbilitySalvageWreck
	tender.Agent.Intent.TargetWreckID = wf.View.ID
	ProcessSupplyTenderAbility(m, tender)
	if tender.HasPreMadeCrates["lancer_corvette"] != 6 {
		t.Fatalf("expected Supply Tender to scoop 6 pre-made Lancer crates immediately, got %d", tender.HasPreMadeCrates["lancer_corvette"])
	}

	// Instant transfer to depleted ally Lancer: 0 ticks delay & 0 raw resource cost!
	metalBefore := m.Factions["factionA"].Resources["metal"]
	tender.Agent.Intent.Ability = ai.AbilityResupplyAlly
	tender.Agent.Intent.AbilityTargetID = allyLancer.Agent.ID
	ProcessSupplyTenderAbility(m, tender)

	if allyLancer.Agent.CurrentAmmo != 6 {
		t.Fatalf("expected instant pre-made crate transfer to restore 6 slugs, got %d", allyLancer.Agent.CurrentAmmo)
	}
	if m.Factions["factionA"].Resources["metal"] != metalBefore {
		t.Fatalf("expected 0 metal cost for pre-made salvaged crates, metal changed from %d to %d",
			metalBefore, m.Factions["factionA"].Resources["metal"])
	}

	// Now synthesize remaining slugs from 5-resource recipe after 1s (60 ticks)
	for i := 0; i < 60; i++ {
		ProcessSupplyTenderAbility(m, tender)
	}
	if allyLancer.Agent.CurrentAmmo != 9 {
		t.Fatalf("expected synthesis cycle (+3 slugs = 25%% rounded up of 10) to bring ammo to 9, got %d", allyLancer.Agent.CurrentAmmo)
	}
	if m.Factions["factionA"].Resources["metal"] != metalBefore-8 {
		t.Fatalf("expected synthesis recipe to deduct 8 metal, got %d", m.Factions["factionA"].Resources["metal"])
	}
}

func TestHarvesterExtractionAndAegisFieldShieldReconstruction(t *testing.T) {
	m, flagship := makeEconomyTestMatch()
	SeedMapResourceNodes(m)

	var metalNode *ResourceNode
	for _, rn := range m.ResourceNodes {
		if rn.View.ResourceKey == "metal" {
			metalNode = rn
			break
		}
	}
	if metalNode == nil {
		t.Fatalf("expected SeedMapResourceNodes to create a metal node")
	}

	barge, _ := m.SpawnUnit("factionA", "mining_barge", metalNode.View.Pos.Add(ai.Vec2{X: metalNode.View.Radius + 40, Y: 0}), 0, 0, 0, false, flagship.Agent.ID)
	barge.Agent.Intent.Ability = ai.AbilityHarvestNode
	barge.Agent.Intent.TargetNodeID = metalNode.View.ID

	// Run 1 full 3-second extraction cycle (180 ticks) -> harvests 50 Metal
	for i := 0; i < 180; i++ {
		ProcessHarvesterAbility(m, barge)
	}
	if barge.Agent.CargoLoad != 50 || barge.Agent.CargoResourceKey != "metal" {
		t.Fatalf("expected Mining Barge to harvest 50 metal, got %d (%s)", barge.Agent.CargoLoad, barge.Agent.CargoResourceKey)
	}

	// Offload directly to Flagship treasury
	barge.Agent.Pos = flagship.Agent.Pos.Add(ai.Vec2{X: 80, Y: 0})
	barge.Agent.Intent.Ability = ai.AbilityOffloadCargo
	barge.Agent.Intent.AbilityTargetID = flagship.Agent.ID
	ProcessHarvesterAbility(m, barge)
	if m.Factions["factionA"].Resources["metal"] != 150 || barge.Agent.CargoLoad != 0 {
		t.Fatalf("expected offload to credit 50 metal (150 total), got metal=%d cargo=%d",
			m.Factions["factionA"].Resources["metal"], barge.Agent.CargoLoad)
	}

	// Aegis Repair reconstructs shattered 0-HP front shield on ally while consuming ResourceCache
	ally, _ := m.SpawnUnit("factionA", "lancer_corvette", ai.Vec2{X: 1200, Y: 1000}, 1, 1, 0, false, flagship.Agent.ID)
	ally.Agent.Shields.Front = 0
	repair, _ := m.SpawnUnit("factionA", "aegis_repair", ai.Vec2{X: 1280, Y: 1000}, 1, 1, 1, false, flagship.Agent.ID)
	repair.Agent.Intent.Ability = ai.AbilityRepairTether
	repair.Agent.Intent.AbilityTargetID = ally.Agent.ID

	cacheBefore := repair.Agent.ResourceCache
	for i := 0; i < 60; i++ {
		ProcessFieldRepairAbility(m, repair)
	}
	if ally.Agent.Shields.Front <= 0 {
		t.Fatalf("expected Aegis Repair to reconstruct shattered 0-HP front shield, got %.2f", ally.Agent.Shields.Front)
	}
	if repair.Agent.ResourceCache >= cacheBefore {
		t.Fatalf("expected Aegis Repair to consume ResourceCache during repair")
	}
}
