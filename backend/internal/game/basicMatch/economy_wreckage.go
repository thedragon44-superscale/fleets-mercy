package basicMatch

import (
	"fmt"
	"math"

	"space-tactics-server/internal/game/ai"
)

// SeedMapResourceNodes populates balanced 5-resource extraction nodes (metal, ore, isotopes,
// plasma_gas, graviton_cores) anchored to authored envphysics structures with symmetric fallbacks.
func SeedMapResourceNodes(m *MatchState) {
	if m == nil {
		return
	}
	m.ResourceNodes = m.ResourceNodes[:0]
	counts := map[string]int{
		"metal":          0,
		"ore":            0,
		"isotopes":       0,
		"plasma_gas":     0,
		"graviton_cores": 0,
	}

	addNode := func(resKey string, pos ai.Vec2, radius float64, stock int, replenish float64) {
		nodeID := uint32(m.NextID())
		m.ResourceNodes = append(m.ResourceNodes, &ResourceNode{
			View: &ai.ResourceNodeView{
				ID:           nodeID,
				ResourceKey:  resKey,
				Pos:          pos,
				Radius:       radius,
				CurrentStock: stock,
				Depleted:     false,
				DiscoveredBy: make(map[string]bool, 2),
			},
			MaxCapacity:     stock,
			ReplenishPerMin: replenish,
		})
		counts[resKey]++
	}

	// 1. Bind resource nodes to authored environmental structures where present
	if m.EnvWorld != nil {
		rockIdx := 0
		gasIdx := 0
		for _, obj := range m.EnvWorld.Objects {
			if obj == nil || obj.ObjectType == "comet" {
				continue
			}
			pos := ai.Vec2{X: obj.Center.X, Y: obj.Center.Y}
			r := math.Max(90.0, obj.BoundingRadius*0.45)

			switch obj.ObjectType {
			case "asteroid_belt", "planetoid", "major_world", "moon":
				resKey := "metal"
				if rockIdx%2 == 1 {
					resKey = "ore"
				}
				rockIdx++
				addNode(resKey, pos, r, 10000, 0)
			case "gas_giant", "nebula_field":
				resKey := "plasma_gas"
				if gasIdx%2 == 1 {
					resKey = "isotopes"
				}
				gasIdx++
				addNode(resKey, pos, r, 6000, 100)
			case "singularity_rift":
				addNode("graviton_cores", pos, r, 1500, 50)
			}
		}
	}

	// 2. Guarantee balanced symmetric coverage of all 5 canonical resources on every map
	w, h := m.ArenaWidth, m.ArenaHeight
	if counts["metal"] < 2 {
		addNode("metal", ai.Vec2{X: w * 0.22, Y: h * 0.68}, 110, 10000, 0)
		addNode("metal", ai.Vec2{X: w * 0.78, Y: h * 0.32}, 110, 10000, 0)
	}
	if counts["ore"] < 2 {
		addNode("ore", ai.Vec2{X: w * 0.32, Y: h * 0.78}, 110, 10000, 0)
		addNode("ore", ai.Vec2{X: w * 0.68, Y: h * 0.22}, 110, 10000, 0)
	}
	if counts["isotopes"] < 2 {
		addNode("isotopes", ai.Vec2{X: w * 0.26, Y: h * 0.42}, 120, 6000, 100)
		addNode("isotopes", ai.Vec2{X: w * 0.74, Y: h * 0.58}, 120, 6000, 100)
	}
	if counts["plasma_gas"] < 2 {
		addNode("plasma_gas", ai.Vec2{X: w * 0.42, Y: h * 0.28}, 120, 6000, 100)
		addNode("plasma_gas", ai.Vec2{X: w * 0.58, Y: h * 0.72}, 120, 6000, 100)
	}
	if counts["graviton_cores"] < 1 {
		addNode("graviton_cores", ai.Vec2{X: w * 0.50, Y: h * 0.50}, 130, 1500, 50)
	}
}

// UpdateResourceDiscovery reveals resource nodes to factions whose Recon/sensor bubbles reach them,
// emitting EventResourceDiscovered on first detection so idle Harvesters auto-route.
func UpdateResourceDiscovery(m *MatchState) {
	if m == nil || len(m.ResourceNodes) == 0 {
		return
	}
	for _, rn := range m.ResourceNodes {
		if rn == nil || rn.View == nil {
			continue
		}
		// Slow anomaly/gas vent regeneration once per 30 seconds
		if rn.ReplenishPerMin > 0 && m.Tick > 0 && m.Tick%(30*TickRateHz) == 0 && rn.View.CurrentStock < rn.MaxCapacity {
			add := int(math.Round(rn.ReplenishPerMin * 0.5))
			rn.View.CurrentStock = int(math.Min(float64(rn.MaxCapacity), float64(rn.View.CurrentStock+add)))
			if rn.View.CurrentStock > 0 {
				rn.View.Depleted = false
			}
		}

		for _, u := range m.Units {
			if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.Config == nil {
				continue
			}
			fid := u.Agent.FactionID
			if rn.View.DiscoveredBy[fid] {
				continue
			}
			scanRange := math.Max(float64(u.Agent.Config.VisionRange), u.Agent.Config.SensorRange)
			if scanRange <= 0 {
				scanRange = 600.0
			}
			if u.Agent.Pos.Dist(rn.View.Pos) <= scanRange+rn.View.Radius {
				rn.View.DiscoveredBy[fid] = true
				if m.EventBus != nil {
					m.EventBus.Emit(ai.TacticalEvent{
						Tick:      m.Tick,
						Kind:      ai.EventResourceDiscovered,
						FactionID: fid,
						SourceID:  u.Agent.ID,
						Pos:       rn.View.Pos,
						Message:   fmt.Sprintf("[RESOURCE_DISCOVERED] %s node charted by %s.", rn.View.ResourceKey, u.Agent.UnitClass),
					})
				}
			}
		}
	}
}

// SpawnWreckFromDestroyedUnit creates a salvageable WreckField from a destroyed unit's
// WreckageProfile plus any unspent finite ammunition preserved as pre-made crates.
func SpawnWreckFromDestroyedUnit(m *MatchState, u *Unit) {
	if m == nil || u == nil || u.Agent == nil || u.Agent.Config == nil {
		return
	}
	a := u.Agent
	prof := a.Config.WreckageProfile

	baseMetal := prof.BaseMetal
	if baseMetal <= 0 {
		baseMetal = a.WeightClass * 100
	}
	baseOre := prof.BaseOre
	if baseOre <= 0 {
		baseOre = a.WeightClass * 40
	}

	preserved := make(map[string]int)
	if prof.PreservesAmmo && a.MaxAmmo > 0 && a.CurrentAmmo > 0 {
		preserved[a.UnitClass] = a.CurrentAmmo
	}

	decaySec := m.Config.Ruleset.WreckageDecaySec
	if decaySec <= 0 {
		decaySec = 180.0
	}

	wreckID := uint32(m.NextID())
	wf := &WreckField{
		View: &ai.WreckView{
			ID:              wreckID,
			Pos:             a.Pos,
			StructuralMetal: baseMetal,
			StructuralOre:   baseOre,
			PreservedAmmo:   preserved,
		},
		DestroyedUnitClass:  a.UnitClass,
		WeightClass:         a.WeightClass,
		RemainingDecayTicks: int(math.Round(decaySec * TickRateHz)),
	}
	m.Wrecks = append(m.Wrecks, wf)

	if m.EventBus != nil {
		m.EventBus.Emit(ai.TacticalEvent{
			Tick:      m.Tick,
			Kind:      ai.EventWreckSpawned,
			FactionID: a.FactionID,
			SourceID:  a.ID,
			UnitClass: a.UnitClass,
			Pos:       a.Pos,
		})
	}
}

// StepWrecks advances decay timers and prunes fully salvaged or expired wreckage fields.
func StepWrecks(m *MatchState) {
	if m == nil {
		return
	}
	kept := m.Wrecks[:0]
	for _, wf := range m.Wrecks {
		if wf == nil || wf.View == nil || wf.View.FullySalvaged {
			continue
		}
		wf.RemainingDecayTicks--
		if wf.RemainingDecayTicks <= 0 {
			continue
		}
		// Release stale Tender claims if claiming Tender died or docked
		if wf.View.ClaimedByTenderID != "" {
			tender := m.Units[wf.View.ClaimedByTenderID]
			if tender == nil || tender.Agent == nil || tender.Agent.IsDestroyed || tender.Agent.IsDocked {
				wf.View.ClaimedByTenderID = ""
			}
		}
		kept = append(kept, wf)
	}
	m.Wrecks = kept
}

// ProcessHarvesterAbility executes extraction cycles, cargo offloads, and emergency cargo jettisons.
func ProcessHarvesterAbility(m *MatchState, u *Unit) {
	if m == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return
	}
	a := u.Agent

	switch a.Intent.Ability {
	case ai.AbilityJettisonCargo:
		a.CargoLoad = 0
		a.CargoResourceKey = ""
		u.HarvestProgressTicks = 0

	case ai.AbilityHarvestNode:
		var node *ResourceNode
		for _, rn := range m.ResourceNodes {
			if rn != nil && rn.View != nil && rn.View.ID == a.Intent.TargetNodeID {
				node = rn
				break
			}
		}
		if node == nil || node.View.Depleted || node.View.CurrentStock <= 0 {
			return
		}
		extractRange := 130.0
		if a.Config != nil && a.Config.EffectivePayloadConfig.ExtractRange > 0 {
			extractRange = a.Config.EffectivePayloadConfig.ExtractRange
		}
		if a.Pos.Dist(node.View.Pos) > node.View.Radius+extractRange+30.0 {
			return
		}

		cycleTicks := int(math.Round(m.Config.Ruleset.HarvesterCycleSec * TickRateHz))
		if cycleTicks < 1 {
			cycleTicks = 180
		}
		u.HarvestProgressTicks++
		if u.HarvestProgressTicks >= cycleTicks {
			u.HarvestProgressTicks = 0
			yield := m.Config.Ruleset.HarvesterYieldPerCycle
			if yield <= 0 {
				yield = 50
			}
			capSpace := a.MaxCargoLoad - a.CargoLoad
			if capSpace <= 0 {
				return
			}
			if yield > capSpace {
				yield = capSpace
			}
			if yield > node.View.CurrentStock {
				yield = node.View.CurrentStock
			}
			if yield > 0 {
				node.View.CurrentStock -= yield
				a.CargoLoad += yield
				a.CargoResourceKey = node.View.ResourceKey
				if node.View.CurrentStock <= 0 {
					node.View.CurrentStock = 0
					node.View.Depleted = true
				}
			}
		}

	case ai.AbilityOffloadCargo:
		if a.CargoLoad <= 0 {
			return
		}
		target := m.Units[a.Intent.AbilityTargetID]
		if target == nil || target.Agent == nil || target.Agent.IsDestroyed || target.Agent.FactionID != a.FactionID {
			return
		}
		if a.Pos.Dist(target.Agent.Pos) > 220.0 {
			return
		}
		resKey := a.CargoResourceKey
		if resKey == "" {
			resKey = "metal"
		}
		// Offloading to Flagship / Battalion Command deposits directly into faction treasury
		if target.Agent.IsFlagship || target.Agent.IsBattalionCommander {
			if f := m.Factions[a.FactionID]; f != nil {
				f.Resources[resKey] += a.CargoLoad
			}
			a.CargoLoad = 0
			a.CargoResourceKey = ""
			return
		}
		// Offloading to Supply Tender transfers into Tender cargo (and credits treasury upon port deposit)
		if target.Agent.UnitClass == "supply_tender" {
			space := target.Agent.MaxCargoLoad - target.Agent.CargoLoad
			if space > 0 {
				transfer := a.CargoLoad
				if transfer > space {
					transfer = space
				}
				target.Agent.CargoLoad += transfer
				target.Agent.CargoResourceKey = resKey
				a.CargoLoad -= transfer
				if a.CargoLoad <= 0 {
					a.CargoLoad = 0
					a.CargoResourceKey = ""
				}
			}
		}
	}
}

// ProcessSupplyTenderAbility executes exclusive wreckage salvage (pre-made crates + structural metal/ore),
// instant crate transfer or recipe-based ammo synthesis, Aegis Repair cache restocking, and port deposits.
func ProcessSupplyTenderAbility(m *MatchState, u *Unit) {
	if m == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return
	}
	a := u.Agent
	if a.UnitClass != "supply_tender" {
		return // Strictly exclusive to Supply Tender (2W)
	}
	faction := m.Factions[a.FactionID]
	if faction == nil {
		return
	}
	if u.HasPreMadeCrates == nil {
		u.HasPreMadeCrates = make(map[string]int)
	}

	switch a.Intent.Ability {
	case ai.AbilitySalvageWreck:
		var wf *WreckField
		for _, cand := range m.Wrecks {
			if cand != nil && cand.View != nil && cand.View.ID == a.Intent.TargetWreckID && !cand.View.FullySalvaged {
				wf = cand
				break
			}
		}
		if wf == nil {
			return
		}
		salvageRange := 180.0
		if a.Config != nil && a.Config.EffectivePayloadConfig.SalvageRange > 0 {
			salvageRange = a.Config.EffectivePayloadConfig.SalvageRange + 20.0
		}
		if a.Pos.Dist(wf.View.Pos) > salvageRange {
			return
		}
		wf.View.ClaimedByTenderID = a.ID

		// 1. Instant collection of intact pre-made ammo crates (0-second delay!)
		for cls, qty := range wf.View.PreservedAmmo {
			if qty > 0 {
				u.HasPreMadeCrates[cls] += qty
				delete(wf.View.PreservedAmmo, cls)
			}
		}

		// 2. Break down structural Metal & Ore over ticks (60 ticks = 1s per salvage pulse)
		u.SalvageProgressTicks++
		if u.SalvageProgressTicks >= TickRateHz {
			u.SalvageProgressTicks = 0
			metalTake := int(math.Min(100, float64(wf.View.StructuralMetal)))
			oreTake := int(math.Min(50, float64(wf.View.StructuralOre)))
			wf.View.StructuralMetal -= metalTake
			wf.View.StructuralOre -= oreTake
			faction.Resources["metal"] += metalTake
			faction.Resources["ore"] += oreTake

			if wf.View.StructuralMetal <= 0 && wf.View.StructuralOre <= 0 && !wf.View.HasPremadeAmmo() {
				wf.View.FullySalvaged = true
				a.TargetWreckID = 0
			}
		}

	case ai.AbilityResupplyAlly:
		ally := m.Units[a.Intent.AbilityTargetID]
		if ally == nil || ally.Agent == nil || ally.Agent.IsDestroyed || ally.Agent.IsDocked || ally.Agent.FactionID != a.FactionID {
			return
		}
		tetherRange := 240.0
		if a.Config != nil && a.Config.EffectivePayloadConfig.TetherRange > 0 {
			tetherRange = a.Config.EffectivePayloadConfig.TetherRange + 20.0
		}
		if a.Pos.Dist(ally.Agent.Pos) > tetherRange {
			return
		}

		// Case A: Refill Aegis Repair Corvette nanite Metal cache
		if ally.Agent.UnitClass == "aegis_repair" && ally.Agent.MaxResourceCache > 0 {
			need := int(math.Ceil(ally.Agent.MaxResourceCache - ally.Agent.ResourceCache))
			if need > 0 && faction.Resources["metal"] > 0 {
				take := need
				if take > faction.Resources["metal"] {
					take = faction.Resources["metal"]
				}
				faction.Resources["metal"] -= take
				ally.Agent.ResourceCache = math.Min(ally.Agent.MaxResourceCache, ally.Agent.ResourceCache+float64(take))
			}
			return
		}

		// Case B: Resupply finite-ammo combat/siege unit
		if ally.Agent.MaxAmmo <= 0 || ally.Agent.CurrentAmmo >= ally.Agent.MaxAmmo {
			return
		}
		missing := ally.Agent.MaxAmmo - ally.Agent.CurrentAmmo

		// Instant 0-second transfer if Tender holds salvaged pre-made ammo crates for this class!
		if crates := u.HasPreMadeCrates[ally.Agent.UnitClass]; crates > 0 {
			give := missing
			if give > crates {
				give = crates
			}
			ally.Agent.CurrentAmmo += give
			u.HasPreMadeCrates[ally.Agent.UnitClass] -= give
			if u.HasPreMadeCrates[ally.Agent.UnitClass] <= 0 {
				delete(u.HasPreMadeCrates, ally.Agent.UnitClass)
			}
			u.ResupplyProgressTicks = 0
			return
		}

		// Standard synthesis ticker consuming AmmoRecipe from faction's 5-resource treasury
		synthSec := 2.5
		if a.Config != nil && a.Config.EffectivePayloadConfig.SynthDelaySec > 0 {
			synthSec = a.Config.EffectivePayloadConfig.SynthDelaySec
		}
		synthTicks := int(math.Round(synthSec * TickRateHz))
		if synthTicks < 1 {
			synthTicks = 1
		}
		u.ResupplyProgressTicks++
		if u.ResupplyProgressTicks < synthTicks {
			return
		}
		u.ResupplyProgressTicks = 0

		recipe := ally.Agent.Config.EffectivePayloadConfig.AmmoRecipe
		if !canAffordRecipe(faction.Resources, recipe) {
			return
		}
		deductRecipe(faction.Resources, recipe)
		// Each synthesis cycle restores 25% of max ammo (at least 1 round)
		batch := int(math.Max(1, math.Ceil(float64(ally.Agent.MaxAmmo)*0.25)))
		if batch > missing {
			batch = missing
		}
		ally.Agent.CurrentAmmo += batch

	case ai.AbilityOffloadCargo:
		target := m.Units[a.Intent.AbilityTargetID]
		if target == nil || target.Agent == nil || target.Agent.IsDestroyed || target.Agent.FactionID != a.FactionID {
			return
		}
		if a.Pos.Dist(target.Agent.Pos) > 240.0 {
			return
		}
		// Pick up from harvester OR deposit at carrier port
		if target.Agent.IsFlagship || target.Agent.IsBattalionCommander {
			if a.CargoLoad > 0 {
				resKey := a.CargoResourceKey
				if resKey == "" {
					resKey = "metal"
				}
				faction.Resources[resKey] += a.CargoLoad
				a.CargoLoad = 0
				a.CargoResourceKey = ""
			}
		} else if target.Agent.CargoLoad > 0 {
			space := a.MaxCargoLoad - a.CargoLoad
			if space > 0 {
				take := target.Agent.CargoLoad
				if take > space {
					take = space
				}
				a.CargoLoad += take
				a.CargoResourceKey = target.Agent.CargoResourceKey
				target.Agent.CargoLoad -= take
				if target.Agent.CargoLoad <= 0 {
					target.Agent.CargoLoad = 0
					target.Agent.CargoResourceKey = ""
				}
			}
		}
	}
}

// ProcessFieldRepairAbility runs Aegis Repair Corvette's Dual Nanite Repair Beams:
// restores shattered 0-HP shield quadrants first, then patches the most damaged hull quadrant,
// consuming Metal from its internal ResourceCache.
func ProcessFieldRepairAbility(m *MatchState, u *Unit) {
	if m == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return
	}
	a := u.Agent
	if a.Intent.Ability != ai.AbilityRepairTether || a.ResourceCache <= 0 || a.Config == nil {
		return
	}
	patient := m.Units[a.Intent.AbilityTargetID]
	if patient == nil || patient.Agent == nil || patient.Agent.IsDestroyed || patient.Agent.IsDocked || patient.Agent.FactionID != a.FactionID {
		return
	}
	pcfg := a.Config.EffectivePayloadConfig
	repairRange := pcfg.RepairRange
	if repairRange <= 0 {
		repairRange = 220.0
	}
	if a.Pos.Dist(patient.Agent.Pos) > repairRange+20.0 {
		return
	}

	costPerTick := pcfg.MetalCostPerSec / float64(TickRateHz)
	if costPerTick <= 0 {
		costPerTick = 0.1
	}
	if a.ResourceCache < costPerTick {
		a.ResourceCache = 0
		return
	}

	pa := patient.Agent
	repaired := false

	// Priority 1: Reconstruct shattered 0-HP shield quadrants
	if pcfg.ReconstructShatteredShields && pa.ShieldBase > 0 {
		shieldHeal := pcfg.RepairShieldPerSec / float64(TickRateHz)
		if shieldHeal <= 0 {
			shieldHeal = 1.0
		}
		quads := []*float64{&pa.Shields.Front, &pa.Shields.Rear, &pa.Shields.Port, &pa.Shields.Starboard}
		var lowest *float64
		for _, q := range quads {
			if *q < pa.ShieldBase-0.01 && (lowest == nil || *q < *lowest) {
				lowest = q
			}
		}
		if lowest != nil && *lowest <= pa.ShieldBase*0.25 {
			*lowest = math.Min(pa.ShieldBase, *lowest+shieldHeal)
			repaired = true
		}
	}

	// Priority 2: Patch most damaged hull quadrant
	if !repaired && pa.HullBase > 0 {
		hullHeal := pcfg.RepairHullPerSec / float64(TickRateHz)
		if hullHeal <= 0 {
			hullHeal = 0.75
		}
		quads := []*float64{&pa.Hull.Front, &pa.Hull.Rear, &pa.Hull.Port, &pa.Hull.Starboard}
		var lowest *float64
		for _, q := range quads {
			if *q < pa.HullBase-0.01 && (lowest == nil || *q < *lowest) {
				lowest = q
			}
		}
		if lowest != nil {
			*lowest = math.Min(pa.HullBase, *lowest+hullHeal)
			repaired = true
		}
	}

	if repaired {
		a.ResourceCache = math.Max(0, a.ResourceCache-costPerTick)
	}
}

// UpdateSpecterCloakAuras refreshes radar-cloaking blankets projected by active Specter Jammers.
func UpdateSpecterCloakAuras(m *MatchState) {
	if m == nil {
		return
	}
	for _, u := range m.Units {
		if u != nil && u.Agent != nil {
			u.Agent.CloakedByJammer = false
		}
	}
	for _, jammer := range m.Units {
		if jammer == nil || jammer.Agent == nil || jammer.Agent.IsDestroyed || jammer.Agent.IsDocked {
			continue
		}
		ja := jammer.Agent
		if ja.Intent.Ability != ai.AbilityProjectCloak || ja.Config == nil {
			continue
		}
		pcfg := ja.Config.EffectivePayloadConfig
		minRatio := pcfg.MinShieldRatio
		if minRatio <= 0 {
			minRatio = 0.75
		}
		if ja.ShieldRatio() <= minRatio {
			continue
		}
		cloakR := pcfg.CloakRadius
		if cloakR <= 0 {
			cloakR = 260.0
		}
		for _, ally := range m.Units {
			if ally == nil || ally.Agent == nil || ally.Agent.IsDestroyed || ally.Agent.IsDocked || ally.Agent.FactionID != ja.FactionID {
				continue
			}
			// Units recently firing/decloaked cannot be instantly re-cloaked while cooldown runs
			if ally.StealthCooldownTicks > 0 {
				continue
			}
			if ja.Pos.Dist(ally.Agent.Pos) <= cloakR {
				ally.Agent.CloakedByJammer = true
			}
		}
	}
}

func canAffordRecipe(treasury map[string]int, recipe map[string]int) bool {
	for resKey, cost := range recipe {
		if cost > 0 && treasury[resKey] < cost {
			return false
		}
	}
	return true
}

func deductRecipe(treasury map[string]int, recipe map[string]int) {
	for resKey, cost := range recipe {
		if cost > 0 {
			treasury[resKey] -= cost
			if treasury[resKey] < 0 {
				treasury[resKey] = 0
			}
		}
	}
}
