package ai

import (
	"math"
)

// LogisticsTaskKind categorizes the Supply Tender's dynamic priority queue.
type LogisticsTaskKind uint8

const (
	LogisticsNone LogisticsTaskKind = iota
	LogisticsResupplyAlly
	LogisticsSalvageWreck
	LogisticsPickupHarvester
	LogisticsDepositPort
)

// LogisticsTask describes the highest-priority logistics job selected for a Supply Tender.
type LogisticsTask struct {
	Kind       LogisticsTaskKind
	TargetUnit *Agent
	Wreck      *WreckView
	Pos        Vec2
}

// CanAcquireEnemy enforces Fog-of-War visibility and 50% visual/weapon range against stealthed targets.
func CanAcquireEnemy(seeker *Agent, enemy *Agent, w *WorldContext) bool {
	if seeker == nil || enemy == nil || enemy.IsDestroyed || enemy.IsDocked || w == nil {
		return false
	}
	if enemy.FactionID == seeker.FactionID {
		return false
	}
	if w.GetVisibility(seeker.FactionID, enemy.ID) == VisibilityShrouded {
		return false
	}
	if enemy.EnvStealthed || enemy.StealthActive || enemy.CloakedByJammer {
		baseRange := 600.0
		if seeker.Config != nil && seeker.Config.VisionRange > 0 {
			baseRange = float64(seeker.Config.VisionRange)
		}
		if baseRange < 420.0 {
			baseRange = 420.0
		}
		if seeker.Pos.Dist(enemy.Pos) > baseRange*0.5 {
			return false
		}
	}
	return true
}

// FindNearestAcquireableEnemy returns the closest acquireable hostile within maxRange (0 = unlimited).
func FindNearestAcquireableEnemy(seeker *Agent, origin Vec2, maxRange float64, w *WorldContext) (*Agent, float64) {
	var best *Agent
	bestDist := math.MaxFloat64
	if maxRange > 0 {
		bestDist = maxRange
	}
	for _, cand := range w.Agents {
		if !CanAcquireEnemy(seeker, cand, w) {
			continue
		}
		d := origin.Dist(cand.Pos)
		if d < bestDist {
			bestDist = d
			best = cand
		}
	}
	return best, bestDist
}

// FindVIPAnchor locates the protected capital/VIP unit for escorts, walls, and bodyguards.
func FindVIPAnchor(a *Agent, squad *SquadState, w *WorldContext) *Agent {
	if a == nil || w == nil {
		return nil
	}
	if a.BuddyID != "" {
		if b, ok := w.Agents[a.BuddyID]; ok && b != nil && !b.IsDestroyed && !b.IsDocked {
			return b
		}
	}
	if squad != nil && squad.OverrideAnchorUnitID != "" {
		if anc, ok := w.Agents[squad.OverrideAnchorUnitID]; ok && anc != nil && !anc.IsDestroyed && !anc.IsDocked {
			return anc
		}
	}
	if a.AnchorUnitID != "" {
		if anc, ok := w.Agents[a.AnchorUnitID]; ok && anc != nil && !anc.IsDestroyed && !anc.IsDocked {
			return anc
		}
	}
	// Prefer same-battalion Battalion Command Ship, then Flagship, then Squad Leader
	var flagship *Agent
	for _, ally := range w.Agents {
		if ally == nil || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID || ally.ID == a.ID {
			continue
		}
		if a.BattalionID > 0 && ally.IsBattalionCommander && ally.BattalionID == a.BattalionID {
			return ally
		}
		if ally.IsFlagship {
			flagship = ally
		}
	}
	if flagship != nil {
		return flagship
	}
	if squad != nil && squad.LeaderID != "" && squad.LeaderID != a.ID {
		if ldr, ok := w.Agents[squad.LeaderID]; ok && ldr != nil && !ldr.IsDestroyed && !ldr.IsDocked {
			return ldr
		}
	}
	return nil
}

// SelectTarget chooses the best hostile unit according to the agent's mode-configured TargetingProfile.
func SelectTarget(a *Agent, squad *SquadState, w *WorldContext) *Agent {
	if a == nil || w == nil || a.Config == nil {
		return nil
	}
	profile := a.Config.AI.TargetingProfile
	if profile == "" || profile == "none" {
		return nil
	}

	aggroRange := a.Config.AI.AggroRange
	if aggroRange <= 0 {
		aggroRange = 1200.0
	}

	// Special synced targeting: Ion Disabler mirrors highest-DPS squadmate's locked target
	if profile == "synced_highest_dps_ally" {
		if target := findSyncedHighestDPSTarget(a, squad, w, aggroRange); target != nil {
			return target
		}
		// Fall through to nearest skirmish if no squadmate has a target locked
		profile = "nearest_skirmish"
	}

	anchorPos := a.Pos
	if profile == "closest_threat_to_vip" || profile == "highest_incoming_dps_vector" {
		if vip := FindVIPAnchor(a, squad, w); vip != nil {
			anchorPos = vip.Pos
		}
	}

	// Respect active OPPORTUNITY_FIRE lock if target is still valid and acquireable
	var oppID string
	if a.OpportunityTargetID != "" && w.Tick < a.OpportunityUntilTick {
		oppID = a.OpportunityTargetID
	}

	var best *Agent
	bestScore := -1e18

	for _, cand := range w.Agents {
		if !CanAcquireEnemy(a, cand, w) {
			continue
		}
		distSelf := a.Pos.Dist(cand.Pos)
		distAnchor := anchorPos.Dist(cand.Pos)
		if distSelf > aggroRange && distAnchor > aggroRange {
			continue
		}

		score := scoreTargetByProfile(profile, a, cand, distSelf, distAnchor, w)
		if oppID != "" && cand.ID == oppID {
			score += 2600.0
		}
		if squad != nil && squad.FocusTargetID != "" && cand.ID == squad.FocusTargetID {
			score += 350.0
		}

		if score > bestScore {
			bestScore = score
			best = cand
		}
	}
	return best
}

func findSyncedHighestDPSTarget(a *Agent, squad *SquadState, w *WorldContext, aggroRange float64) *Agent {
	// 1. Explicit buddy link takes precedence
	if a.BuddyID != "" {
		if buddy, ok := w.Agents[a.BuddyID]; ok && buddy != nil && !buddy.IsDestroyed && !buddy.IsDocked {
			if t, ok := w.Agents[buddy.Intent.TargetUnitID]; ok && CanAcquireEnemy(a, t, w) && a.Pos.Dist(t.Pos) <= aggroRange*1.25 {
				return t
			}
		}
	}
	// 2. Highest hull-DPS squadmate currently locking a valid target
	var bestDPS float64
	var synced *Agent
	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		if a.SquadID > 0 && (ally.SquadID != a.SquadID || ally.BattalionID != a.BattalionID) {
			continue
		}
		if ally.Intent.TargetUnitID == "" || ally.Config == nil {
			continue
		}
		t, ok := w.Agents[ally.Intent.TargetUnitID]
		if !ok || !CanAcquireEnemy(a, t, w) || a.Pos.Dist(t.Pos) > aggroRange*1.25 {
			continue
		}
		hullMult := ally.Config.EffectivePayloadConfig.HullMult
		if hullMult <= 0 {
			hullMult = 1.0
		}
		effHullDPS := ally.Config.EffectiveDPS * hullMult
		if effHullDPS > bestDPS {
			bestDPS = effHullDPS
			synced = t
		}
	}
	if synced != nil {
		return synced
	}
	// 3. Squad focus target fallback
	if squad != nil && squad.FocusTargetID != "" {
		if t, ok := w.Agents[squad.FocusTargetID]; ok && CanAcquireEnemy(a, t, w) && a.Pos.Dist(t.Pos) <= aggroRange*1.25 {
			return t
		}
	}
	return nil
}

func scoreTargetByProfile(profile string, a *Agent, cand *Agent, distSelf float64, distAnchor float64, w *WorldContext) float64 {
	switch profile {
	case "recon_hunter":
		bonus := 0.0
		switch cand.UnitClass {
		case "recon_probe":
			bonus = 3800.0
		case "supply_tender", "aegis_repair", "mining_barge", "plasma_skimmer", "grav_extractor":
			bonus = 1500.0
		case "specter_jammer", "phantom_transport":
			bonus = 1100.0
		}
		return bonus - distSelf

	case "subsystem_and_logistics":
		bonus := 0.0
		switch cand.UnitClass {
		case "supply_tender", "aegis_repair", "mining_barge", "plasma_skimmer", "grav_extractor":
			bonus = 2200.0
		case "specter_jammer", "warp_frigate", "lancer_corvette":
			bonus = 1200.0
		}
		if cand.ShieldsBroken() {
			bonus += 600.0
		}
		return bonus - distSelf

	case "closest_threat_to_vip":
		threatBonus := 0.0
		if cand.Config != nil {
			threatBonus = math.Min(500.0, cand.Config.EffectiveDPS*0.4)
		}
		return threatBonus - distAnchor*1.35 - distSelf*0.25

	case "anti_swarm_light":
		weightBonus := 0.0
		if cand.WeightClass == 1 {
			weightBonus = 1300.0
		} else if cand.WeightClass == 2 {
			weightBonus = 700.0
		}
		clusterBonus := 0.0
		for _, other := range w.Agents {
			if other != nil && other.ID != cand.ID && !other.IsDestroyed && !other.IsDocked && other.FactionID == cand.FactionID {
				if cand.Pos.Dist(other.Pos) <= 155.0 {
					clusterBonus += 320.0
				}
			}
		}
		return weightBonus + clusterBonus - distSelf

	case "high_value_asset_priority":
		hva := 0.0
		switch cand.UnitClass {
		case "flagship":
			hva = 5200.0
		case "battalion_command_ship":
			hva = 4400.0
		case "warp_frigate":
			hva = 3600.0
		case "mining_barge", "plasma_skimmer", "grav_extractor":
			hva = 3100.0
		case "supply_tender":
			hva = 2900.0
		case "recon_probe":
			hva = 2200.0
		case "aegis_repair", "aegis_wall":
			hva = 1800.0
		default:
			hva = float64(cand.WeightClass) * 250.0
		}
		if cand.ShieldsBroken() {
			hva += 1600.0
		}
		return hva - distSelf*0.35

	case "shield_broken_capital":
		score := float64(cand.WeightClass) * 450.0
		if cand.ShieldsBroken() {
			score += 3600.0
		} else if cand.ShieldRatio() < 0.25 {
			score += 1400.0
		}
		if cand.IonDisabledTicks > 0 {
			score += 2400.0
		}
		if cand.IsFlagship || cand.IsBattalionCommander {
			score += 1200.0
		}
		return score - distSelf*0.5

	case "highest_incoming_dps_vector":
		dps := 50.0
		if cand.Config != nil && cand.Config.EffectiveDPS > 0 {
			dps = cand.Config.EffectiveDPS
		}
		return (dps * 10.0) / (distAnchor + 150.0)

	case "regional_defense", "highest_threat_in_arc":
		dps := 50.0
		if cand.Config != nil && cand.Config.EffectiveDPS > 0 {
			dps = cand.Config.EffectiveDPS
		}
		arcPenalty := AngleDiffAbs(a.Angle, a.Pos.AngleTo(cand.Pos)) * 180.0
		return dps*0.8 + float64(cand.WeightClass)*160.0 - distSelf*0.7 - arcPenalty

	default: // nearest_skirmish, nearest_in_range
		bonus := 0.0
		if cand.ShieldsBroken() {
			bonus += 250.0
		}
		return bonus - distSelf
	}
}

// FindTriageTarget implements Aegis Repair Corvette's closed-loop telemetry triage priority:
// 1) Shattered 0-HP shield quadrant, 2) Critical hull (<25%), 3) Routine damaged hull.
// Restricts scans to its buddy, squad, or battalion anchor within 600m (blind to wider fleet).
func FindTriageTarget(a *Agent, squad *SquadState, w *WorldContext) *Agent {
	if a == nil || w == nil {
		return nil
	}
	const closedLoopRange = 650.0
	var best *Agent
	bestScore := -1e18

	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		inClosedLoop := false
		if a.BuddyID != "" && ally.ID == a.BuddyID {
			inClosedLoop = true
		} else if a.SquadID > 0 && ally.SquadID == a.SquadID && ally.BattalionID == a.BattalionID {
			inClosedLoop = true
		} else if a.BattalionID > 0 && ally.IsBattalionCommander && ally.BattalionID == a.BattalionID {
			inClosedLoop = true
		} else if a.BuddyID == "" && a.SquadID == 0 {
			inClosedLoop = true
		}
		if !inClosedLoop {
			continue
		}

		dist := a.Pos.Dist(ally.Pos)
		if dist > closedLoopRange {
			continue
		}

		shatteredShield := ally.ShieldBase > 0 && (ally.Shields.Front <= 0.01 || ally.Shields.Rear <= 0.01 || ally.Shields.Port <= 0.01 || ally.Shields.Starboard <= 0.01)
		hullRatio := ally.MinHullRatio()
		if !shatteredShield && hullRatio >= 0.995 {
			continue // Never waste nanites on full-health units
		}

		score := 0.0
		if shatteredShield {
			score += 3000.0
			if ally.IsFlagship || ally.IsBattalionCommander || ally.UnitClass == "aegis_wall" {
				score += 1000.0
			}
		}
		if hullRatio < 0.25 {
			score += 2200.0 + (1.0-hullRatio)*500.0
		} else if hullRatio < 0.995 {
			score += 600.0 + (1.0-hullRatio)*500.0
		}
		if ally.ID == a.BuddyID {
			score += 400.0
		}
		score -= dist * 0.5

		if score > bestScore {
			bestScore = score
			best = ally
		}
	}
	return best
}

// FindBestResourceNode locates the closest non-depleted resource node matching the harvester's
// ResourceKeys that has been discovered by the faction's Recon/visual telemetry.
func FindBestResourceNode(a *Agent, w *WorldContext) *ResourceNodeView {
	if a == nil || w == nil || a.Config == nil {
		return nil
	}
	allowed := a.Config.EffectivePayloadConfig.ResourceKeys
	if len(allowed) == 0 {
		return nil
	}
	isAllowed := func(key string) bool {
		for _, k := range allowed {
			if k == key {
				return true
			}
		}
		return false
	}

	var best *ResourceNodeView
	bestDist := math.MaxFloat64
	for _, node := range w.ResourceNodes {
		if node == nil || node.Depleted || node.CurrentStock <= 0 || !isAllowed(node.ResourceKey) {
			continue
		}
		// Fog-of-war telemetry gate: requires Recon/visual discovery when fog is enabled
		if w.Config.Ruleset.FogOfWarEnabled && a.Config.RequiresReconTelemetry {
			if node.DiscoveredBy == nil || !node.DiscoveredBy[a.FactionID] {
				continue
			}
		}
		d := a.Pos.Dist(node.Pos)
		if d < bestDist {
			bestDist = d
			best = node
		}
	}
	return best
}

// FindLogisticsTask evaluates the Supply Tender's 4-tier priority queue:
// 1) Critical ammo/repair restock, 2) Battlefield wrecks (preferring pre-made ammo crates),
// 3) Full/near-full Harvesters, 4) Port offload when Tender cargo is full.
func FindLogisticsTask(a *Agent, w *WorldContext) LogisticsTask {
	if a == nil || w == nil {
		return LogisticsTask{Kind: LogisticsNone}
	}

	// 1. Critical ammo depletion on finite-ammo combat units OR empty Aegis Repair cache
	var urgentAlly *Agent
	bestAllyScore := -1e18
	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		needsAmmo := ally.MaxAmmo > 0 && ally.AmmoRatio() <= 0.35
		needsRepairCache := ally.UnitClass == "aegis_repair" && ally.MaxResourceCache > 0 && (ally.ResourceCache/ally.MaxResourceCache) <= 0.25
		if !needsAmmo && !needsRepairCache {
			continue
		}
		dist := a.Pos.Dist(ally.Pos)
		urgency := 0.0
		if ally.IsOutOfAmmo() {
			urgency += 2500.0
		} else if needsAmmo {
			urgency += 1500.0 * (1.0 - ally.AmmoRatio())
		}
		if needsRepairCache {
			urgency += 1800.0
		}
		if ally.WeightClass >= 4 {
			urgency += 700.0 // Prioritize heavy siege ordnance (Lancer, Torpedo, Warp, Emplacement)
		}
		score := urgency - dist*0.4
		if score > bestAllyScore {
			bestAllyScore = score
			urgentAlly = ally
		}
	}
	if urgentAlly != nil {
		return LogisticsTask{
			Kind:       LogisticsResupplyAlly,
			TargetUnit: urgentAlly,
			Pos:        urgentAlly.Pos,
		}
	}

	// 2. If cargo bay is nearly full, deposit at nearest Flagship or Battalion Command bay
	if a.MaxCargoLoad > 0 && a.CargoLoad >= int(float64(a.MaxCargoLoad)*0.85) {
		if carrier := FindNearestDockCarrier(a, w); carrier != nil {
			return LogisticsTask{
				Kind:       LogisticsDepositPort,
				TargetUnit: carrier,
				Pos:        carrier.Pos,
			}
		}
	}

	// 3. Battlefield wreckage salvage (exclusive to Supply Tender; prefers intact pre-made ammo crates)
	var bestWreck *WreckView
	bestWreckScore := -1e18
	for _, wr := range w.Wrecks {
		if wr == nil || wr.FullySalvaged {
			continue
		}
		if wr.ClaimedByTenderID != "" && wr.ClaimedByTenderID != a.ID {
			continue
		}
		dist := a.Pos.Dist(wr.Pos)
		score := float64(wr.StructuralMetal+wr.StructuralOre) - dist*0.5
		if wr.HasPremadeAmmo() {
			score += 2200.0
		}
		if score > bestWreckScore {
			bestWreckScore = score
			bestWreck = wr
		}
	}
	if bestWreck != nil {
		return LogisticsTask{
			Kind:  LogisticsSalvageWreck,
			Wreck: bestWreck,
			Pos:   bestWreck.Pos,
		}
	}

	// 4. Collect cargo from loaded Harvesters
	var bestHarv *Agent
	bestHarvScore := -1e18
	for _, ally := range w.Agents {
		if ally == nil || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		if ally.MaxCargoLoad <= 0 || ally.CargoLoad < int(float64(ally.MaxCargoLoad)*0.45) {
			continue
		}
		dist := a.Pos.Dist(ally.Pos)
		score := float64(ally.CargoLoad)*3.0 - dist*0.5
		if score > bestHarvScore {
			bestHarvScore = score
			bestHarv = ally
		}
	}
	if bestHarv != nil {
		return LogisticsTask{
			Kind:       LogisticsPickupHarvester,
			TargetUnit: bestHarv,
			Pos:        bestHarv.Pos,
		}
	}

	// 5. Deposit partial cargo if carrying anything
	if a.CargoLoad > 0 {
		if carrier := FindNearestDockCarrier(a, w); carrier != nil {
			return LogisticsTask{
				Kind:       LogisticsDepositPort,
				TargetUnit: carrier,
				Pos:        carrier.Pos,
			}
		}
	}
	return LogisticsTask{Kind: LogisticsNone}
}

// FindNearestDockCarrier returns the closest active friendly Battalion Command Ship (preferring same battalion)
// or Flagship with an operational Port Docking Bay.
func FindNearestDockCarrier(a *Agent, w *WorldContext) *Agent {
	if a == nil || w == nil {
		return nil
	}
	var bestSameBatt *Agent
	bestSameDist := math.MaxFloat64
	var bestAny *Agent
	bestAnyDist := math.MaxFloat64

	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		hasPort := ally.IsFlagship || ally.IsBattalionCommander || (ally.Config != nil && ally.Config.PortDockingBayStatus)
		if !hasPort {
			continue
		}
		d := a.Pos.Dist(ally.Pos)
		if a.BattalionID > 0 && ally.IsBattalionCommander && ally.BattalionID == a.BattalionID && d < bestSameDist {
			bestSameDist = d
			bestSameBatt = ally
		}
		if d < bestAnyDist {
			bestAnyDist = d
			bestAny = ally
		}
	}
	if bestSameBatt != nil {
		return bestSameBatt
	}
	return bestAny
}

// FindNearestFriendlyTender locates the closest active friendly Supply Tender (used by Aegis Repair & Harvesters).
func FindNearestFriendlyTender(a *Agent, w *WorldContext) *Agent {
	var best *Agent
	bestDist := math.MaxFloat64
	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		if ally.UnitClass != "supply_tender" {
			continue
		}
		d := a.Pos.Dist(ally.Pos)
		if d < bestDist {
			bestDist = d
			best = ally
		}
	}
	return best
}

// EvaluateRetreatPolicy evaluates Priority 1 individual hard survival & logistics fallback interrupts.
// Returns true if a retreat/fallback policy took control of agent.Intent for this tick.
func EvaluateRetreatPolicy(a *Agent, squad *SquadState, w *WorldContext) bool {
	if a == nil || w == nil || a.Config == nil || a.IsStationaryBolted {
		return false
	}

	policy := a.Config.AI.RetreatPolicy
	switch policy {
	case "fight_to_death", "none", "":
		return false

	case "proximity_flee":
		// Recon Probe: flee at absolute maximum speed if any hostile closes within 1,000m
		threat, dist := FindNearestAcquireableEnemy(a, a.Pos, 1000.0, w)
		if threat != nil && dist < 1000.0 {
			a.Intent.AIState = "FLEE"
			a.Intent.ActiveDoctrine = DoctrineRetreat
			SteerFlee(a, threat.Pos, 1.45)
			return true
		}
		return false

	case "cache_depletion_fallback":
		// Aegis Repair Corvette: NEVER retreats on low HP — only breaks triage when Metal cache hits 0
		if a.MaxResourceCache > 0 && a.ResourceCache <= 0.1 {
			a.Intent.AIState = "RESUPPLY"
			a.Intent.ActiveDoctrine = DoctrineRetreat
			a.Intent.WantsFire = false
			dest := FindNearestFriendlyTender(a, w)
			if dest == nil {
				dest = FindNearestDockCarrier(a, w)
			}
			if dest != nil {
				SteerToPoint(a, dest.Pos, 1.15, 70.0)
				a.Intent.AbilityTargetID = dest.ID
				if a.Pos.Dist(dest.Pos) <= 180.0 {
					a.Intent.Ability = AbilityResupplyAlly
				}
			}
			return true
		}
		return false

	case "shield_threshold_retreat":
		// Specter Jammer: drops cloak and pulls back to safety when shields fall below threshold (0.75)
		thresh := a.Config.AI.RetreatThreshold
		if thresh <= 0 {
			thresh = 0.75
		}
		if a.ShieldRatio() <= thresh {
			return steerRetreatToDock(a, w, false)
		}
		return false

	case "hull_threshold_retreat":
		thresh := a.Config.AI.RetreatThreshold
		if thresh <= 0 {
			thresh = 0.25
		}
		if a.MinHullRatio() <= thresh {
			return steerRetreatToDock(a, w, false)
		}
		return false

	case "shield_break_retreat":
		if a.ShieldsBroken() {
			// Harvesters taking shield break while carrying cargo jettison load to spike escape acceleration
			jettison := a.CargoLoad > 0 && a.Config.EffectivePayloadType == "extraction_beam"
			return steerRetreatToDock(a, w, jettison)
		}
		return false
	}
	return false
}

// steerRetreatToDock routes a damaged unit into the nearest active Port Docking Bay.
// Upon arriving within docking range, emits AbilityDockPort so the room pulls it into the bay.
func steerRetreatToDock(a *Agent, w *WorldContext, jettisonCargo bool) bool {
	carrier := FindNearestDockCarrier(a, w)
	a.Intent.AIState = "RETREAT_DOCK"
	a.Intent.ActiveDoctrine = DoctrineRetreat
	a.Intent.WantsFire = false

	if jettisonCargo {
		a.Intent.Ability = AbilityJettisonCargo
	}

	if carrier == nil {
		// No carrier left: evade nearest enemy
		if threat, _ := FindNearestAcquireableEnemy(a, a.Pos, 1600.0, w); threat != nil {
			SteerFlee(a, threat.Pos, 1.2)
		}
		return true
	}

	a.DockTargetID = carrier.ID
	SteerToPoint(a, carrier.Pos, 1.2, 45.0)
	if a.Pos.Dist(carrier.Pos) <= 115.0 {
		a.Intent.Ability = AbilityDockPort
		a.Intent.AbilityTargetID = carrier.ID
		a.Intent.AbilityPos = carrier.Pos
	}
	return true
}
