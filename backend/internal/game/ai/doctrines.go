package ai

import (
	"math"
)

// ExecuteUnitDoctrine runs the agent's mode-configured CombatDoctrine, integrating
// squad formation slots, active synergies, emergent overrides, and support routines.
func ExecuteUnitDoctrine(
	a *Agent,
	squad *SquadState,
	battalion *BattalionState,
	leader *Agent,
	formationSlot *Vec2,
	w *WorldContext,
) {
	if a == nil || w == nil || a.Config == nil {
		return
	}

	// Squad-level emergent RETREAT override (respects fight_to_death units)
	if squad != nil && squad.ActiveDoctrine == DoctrineRetreat && a.Config.AI.RetreatPolicy != "fight_to_death" {
		steerRetreatToDock(a, w, false)
		return
	}

	// Active stealth-breach HUNT_PROTOCOL window
	if a.HuntUntilTick > w.Tick {
		target, dist := FindNearestAcquireableEnemy(a, a.HuntPos, 700.0, w)
		if target != nil {
			a.Intent.AIState = "HUNT_PROTOCOL"
			a.Intent.TargetUnitID = target.ID
			SteerEngageWithLOS(a, target, w, false, 0.5)
			return
		}
		if a.Pos.Dist(a.HuntPos) > 120.0 {
			a.Intent.AIState = "HUNT_PROTOCOL"
			SteerToPoint(a, a.HuntPos, 1.15, 90.0)
			return
		}
		_ = dist
	}

	doctrine := a.Config.AI.CombatDoctrine
	switch doctrine {
	case "cut_the_pie":
		runCutThePieDoctrine(a, squad, formationSlot, w)
	case "buddy_shadow_suppress":
		runBuddyShadowSuppressDoctrine(a, squad, formationSlot, w)
	case "recon_sweep_orbit":
		runReconSweepOrbitDoctrine(a, w)
	case "stealth_infiltrator":
		runStealthInfiltratorDoctrine(a, squad, formationSlot, w)
	case "hit_and_run_strafe":
		runHitAndRunStrafeDoctrine(a, squad, formationSlot, w)
	case "triage_meatshield_orbit":
		runTriageMeatshieldDoctrine(a, squad, w)
	case "harvester_extract_offload":
		runHarvesterDoctrine(a, w)
	case "logistics_courier_salvager":
		runSupplyTenderDoctrine(a, w)
	case "capital_bodyguard_screen":
		runCapitalBodyguardDoctrine(a, squad, w)
	case "area_denial_screen":
		runAreaDenialDoctrine(a, squad, formationSlot, w)
	case "cloak_blanket_shadow":
		runCloakBlanketDoctrine(a, squad, w)
	case "chokepoint_mine_sow":
		runChokepointMineSowDoctrine(a, squad, w)
	case "standoff_sniper":
		runStandoffSniperDoctrine(a, squad, formationSlot, w)
	case "siege_volley_cycle":
		runSiegeVolleyDoctrine(a, squad, formationSlot, w)
	case "landmark_bolt_turret":
		runLandmarkBoltTurretDoctrine(a, squad, w)
	case "directional_shield_intercept":
		runAegisWallDoctrine(a, squad, w)
	case "command_rear_anchor":
		runCommandRearAnchorDoctrine(a, battalion, w)
	case "strategic_rear_command":
		runStrategicFlagshipDoctrine(a, w)
	case "recon_anchor_wormhole":
		runWarpFrigateDoctrine(a, w)
	default:
		runGenericEngageDoctrine(a, squad, formationSlot, w)
	}
}

// --- 1. Viper Interceptor: Cut the Pie (+ Wolfpack Swarm Synergy) ---

func runCutThePieDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target != nil {
		a.Intent.TargetUnitID = target.ID
		// Wolfpack synergy (3+ Vipers): overlapping circular saturation orbits around target
		if squad != nil && squad.ActiveSynergies[SynergyWolfpack] {
			a.Intent.AIState = "WOLFPACK_SWARM"
			a.SweepPhase += 0.065 * a.OrbitDir
			orbitR := math.Max(150.0, a.Config.OptimalRange*0.65)
			SteerOrbit(a, target.Pos, orbitR, 1.1, true)
			_, fireRange := EffectiveWeaponRanges(a, target)
			toTarget := a.Pos.AngleTo(target.Pos)
			a.Intent.DesiredAngle = toTarget
			if CanAgentFireNow(a) && a.Pos.Dist(target.Pos) <= fireRange && w.HasLineOfSight(a.Pos, target.Pos) && AngleDiffAbs(a.Angle, toTarget) < 0.42 {
				a.Intent.WantsFire = true
			}
			return
		}
		SteerCutThePie(a, target, w)
		return
	}
	steerFormationOrPatrol(a, formationSlot, w)
}

// --- 2. Ion Disabler: Buddy Shadow & Shield/Turret Suppression ---

func runBuddyShadowSuppressDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target != nil {
		a.Intent.AIState = "ION_SUPPRESS"
		a.Intent.TargetUnitID = target.ID
		SteerEngageWithLOS(a, target, w, false, 0.65)
		return
	}
	// Shadow explicit buddy or highest-DPS squadmate when idle
	if a.BuddyID != "" {
		if buddy, ok := w.Agents[a.BuddyID]; ok && buddy != nil && !buddy.IsDestroyed && !buddy.IsDocked {
			a.Intent.AIState = "BUDDY_SHADOW"
			SteerOrbit(a, buddy.Pos, 110.0, 1.0, false)
			return
		}
	}
	steerFormationOrPatrol(a, formationSlot, w)
}

// --- 3. Recon Probe: Blind Sweep, Sibling Repulsion (2,300m) & Landmark Orbit (~1,800m) ---

func runReconSweepOrbitDoctrine(a *Agent, w *WorldContext) {
	a.Intent.AIState = "RECON_SWEEP"
	a.Intent.WantsFire = false
	effSpeed := a.EffectiveSpeed()

	// Repel friendly sibling Recon Probes to maintain 2,300m radar coverage spread
	const minSiblingDist = 2300.0
	var repel Vec2
	for _, sib := range w.Agents {
		if sib == nil || sib.ID == a.ID || sib.IsDestroyed || sib.IsDocked || sib.FactionID != a.FactionID || sib.UnitClass != "recon_probe" {
			continue
		}
		delta := a.Pos.Sub(sib.Pos)
		d := delta.Len()
		if d > 1.0 && d < minSiblingDist {
			factor := (minSiblingDist - d) / minSiblingDist
			repel = repel.Add(delta.Scale((factor * effSpeed * 1.8) / d))
		}
	}

	// Anchor into high-speed ~1,800m orbit around nearest environmental landmark or resource node
	var nearestCenter Vec2
	nearestR := 0.0
	hasAnchor := false
	minDist := math.MaxFloat64

	if w.EnvWorld != nil {
		for _, obj := range w.EnvWorld.Objects {
			if obj == nil || obj.ObjectType == "comet" {
				continue
			}
			c := Vec2{X: obj.Center.X, Y: obj.Center.Y}
			d := a.Pos.Dist(c)
			if d < minDist {
				minDist = d
				nearestCenter = c
				nearestR = obj.BoundingRadius
				hasAnchor = true
			}
		}
	}
	if !hasAnchor && len(w.ResourceNodes) > 0 {
		for _, node := range w.ResourceNodes {
			if node == nil || node.Depleted {
				continue
			}
			d := a.Pos.Dist(node.Pos)
			if d < minDist {
				minDist = d
				nearestCenter = node.Pos
				nearestR = node.Radius
				hasAnchor = true
			}
		}
	}

	if hasAnchor {
		orbitR := math.Max(1400.0, math.Min(1850.0, nearestR+900.0))
		SteerOrbit(a, nearestCenter, orbitR, 1.05, false)
	} else {
		// Wide perimeter sector sweep
		a.SweepPhase += 0.008 * a.OrbitDir
		cx, cy := w.ArenaWidth*0.5, w.ArenaHeight*0.5
		sweepTarget := Vec2{
			X: cx + math.Cos(a.SweepPhase)*(w.ArenaWidth*0.36),
			Y: cy + math.Sin(a.SweepPhase)*(w.ArenaHeight*0.36),
		}
		SteerToPoint(a, sweepTarget, 1.0, 120.0)
	}

	a.Intent.DesiredVel = a.Intent.DesiredVel.Add(repel)
	if spd := a.Intent.DesiredVel.Len(); spd > effSpeed*1.35 && spd > 1e-6 {
		a.Intent.DesiredVel = a.Intent.DesiredVel.Scale((effSpeed * 1.35) / spd)
	}
	if a.Intent.DesiredVel.LenSq() > 1e-4 {
		a.Intent.DesiredAngle = math.Atan2(a.Intent.DesiredVel.Y, a.Intent.DesiredVel.X)
	}
}

// --- 4. Phantom Transport: Stealth Infiltrator & Recon Hunter (+ Ghost Strike) ---

func runStealthInfiltratorDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target != nil {
		a.Intent.TargetUnitID = target.ID
		dist := a.Pos.Dist(target.Pos)
		// Ghost Strike synergy: stay tight & hold fire while cloaked until point-blank ambush range
		if squad != nil && squad.ActiveSynergies[SynergyGhostStrike] && (a.StealthActive || a.CloakedByJammer) && dist > 260.0 {
			a.Intent.AIState = "GHOST_APPROACH"
			SteerToPoint(a, target.Pos, 0.95, 180.0)
			a.Intent.WantsFire = false
			return
		}
		a.Intent.AIState = "RECON_HUNT"
		SteerEngageWithLOS(a, target, w, false, 0.45)
		return
	}
	steerFormationOrPatrol(a, formationSlot, w)
}

// --- 5. Assault Gunship: Hit-and-Run Vector Strafing Runs ---

func runHitAndRunStrafeDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target == nil {
		a.StrafeResetTicks = 0
		steerFormationOrPatrol(a, formationSlot, w)
		return
	}

	a.Intent.TargetUnitID = target.ID
	dist := a.Pos.Dist(target.Pos)
	optRange, _ := EffectiveWeaponRanges(a, target)

	if a.StrafeResetTicks > 0 {
		a.StrafeResetTicks--
		a.Intent.AIState = "STRAFE_RESET"
		away := a.Pos.Sub(target.Pos).Norm()
		perp := Vec2{X: -away.Y * a.OrbitDir, Y: away.X * a.OrbitDir}
		resetDir := away.Scale(0.65).Add(perp.Scale(0.75)).Norm()
		effSpeed := a.EffectiveSpeed() * 1.1
		a.Intent.DesiredVel = resetDir.Scale(effSpeed)
		a.Intent.DesiredAngle = math.Atan2(resetDir.Y, resetDir.X)
		a.Intent.WantsFire = false
		return
	}

	a.Intent.AIState = "STRAFE_PASS"
	SteerEngageWithLOS(a, target, w, false, 0.80)
	// After diving inside close range during a pass, sweep wide to reset the engagement vector
	if dist < math.Max(140.0, optRange*0.45) {
		a.StrafeResetTicks = 75 // ~1.25s high-speed breakaway loop
	}
}

// --- 6. Aegis Repair Corvette: Closed-Loop Triage & Meat-Shield Orbit ---

func runTriageMeatshieldDoctrine(a *Agent, squad *SquadState, w *WorldContext) {
	a.Intent.WantsFire = false
	patient := FindTriageTarget(a, squad, w)
	if patient == nil {
		// Shadow buddy or squad leader when everyone is healthy
		patient = FindVIPAnchor(a, squad, w)
	}
	if patient == nil {
		steerFormationOrPatrol(a, nil, w)
		return
	}

	threat, _ := FindNearestAcquireableEnemy(a, patient.Pos, 1200.0, w)
	repairRange := 220.0
	if a.Config.EffectivePayloadConfig.RepairRange > 0 {
		repairRange = a.Config.EffectivePayloadConfig.RepairRange
	}

	a.Intent.AIState = "TRIAGE_ORBIT"
	SteerMeatshieldBehind(a, patient, threat, math.Min(140.0, repairRange*0.65))

	if a.Pos.Dist(patient.Pos) <= repairRange && a.ResourceCache > 0 {
		shattered := patient.ShieldBase > 0 && (patient.Shields.Front <= 0.01 || patient.Shields.Rear <= 0.01 || patient.Shields.Port <= 0.01 || patient.Shields.Starboard <= 0.01)
		if shattered || patient.MinHullRatio() < 0.995 {
			a.Intent.Ability = AbilityRepairTether
			a.Intent.AbilityTargetID = patient.ID
			a.Intent.AbilityPos = patient.Pos
		}
	}
}

// --- 7. Harvesters (Mining Barge, Plasma Skimmer, Grav Extractor) ---

func runHarvesterDoctrine(a *Agent, w *WorldContext) {
	a.Intent.WantsFire = false
	cargoCap := a.MaxCargoLoad
	if cargoCap <= 0 {
		cargoCap = w.Config.Ruleset.HarvesterCargoCap
	}

	// Offload when cargo is full
	if cargoCap > 0 && a.CargoLoad >= cargoCap {
		a.Intent.AIState = "OFFLOAD_CARGO"
		dropOff := FindNearestFriendlyTender(a, w)
		if dropOff == nil {
			dropOff = FindNearestDockCarrier(a, w)
		}
		if dropOff != nil {
			SteerToPoint(a, dropOff.Pos, 1.0, 95.0)
			if a.Pos.Dist(dropOff.Pos) <= 180.0 {
				a.Intent.Ability = AbilityOffloadCargo
				a.Intent.AbilityTargetID = dropOff.ID
				a.Intent.AbilityPos = dropOff.Pos
			}
		}
		return
	}

	// Locate or validate current resource node
	var node *ResourceNodeView
	if a.TargetNodeID != 0 {
		for _, n := range w.ResourceNodes {
			if n != nil && n.ID == a.TargetNodeID && !n.Depleted && n.CurrentStock > 0 {
				node = n
				break
			}
		}
	}
	if node == nil {
		node = FindBestResourceNode(a, w)
		if node != nil {
			a.TargetNodeID = node.ID
		} else {
			a.TargetNodeID = 0
		}
	}

	if node == nil {
		// Hold near carrier until Recon Probes discover matching nodes
		a.Intent.AIState = "HOLD_FOR_RECON"
		if carrier := FindNearestDockCarrier(a, w); carrier != nil {
			SteerOrbit(a, carrier.Pos, 240.0, 0.7, false)
		}
		return
	}

	extractRange := 120.0
	if a.Config.EffectivePayloadConfig.ExtractRange > 0 {
		extractRange = a.Config.EffectivePayloadConfig.ExtractRange
	}
	standoff := node.Radius + extractRange*0.7
	a.Intent.TargetNodeID = node.ID

	if a.Pos.Dist(node.Pos) > node.Radius+extractRange {
		a.Intent.AIState = "APPROACH_NODE"
		SteerToPoint(a, node.Pos, 1.0, standoff)
	} else {
		a.Intent.AIState = "HARVEST"
		SteerToPoint(a, node.Pos, 0.4, standoff)
		a.Intent.DesiredAngle = a.Pos.AngleTo(node.Pos)
		a.Intent.Ability = AbilityHarvestNode
		a.Intent.AbilityPos = node.Pos
	}
}

// --- 8. Supply Tender (2W): Munitions Synthesizer, Harvester Courier & Exclusive Wreckage Salvager ---

func runSupplyTenderDoctrine(a *Agent, w *WorldContext) {
	a.Intent.WantsFire = false
	task := FindLogisticsTask(a, w)
	tetherRange := 220.0
	salvageRange := 160.0
	if a.Config.EffectivePayloadConfig.TetherRange > 0 {
		tetherRange = a.Config.EffectivePayloadConfig.TetherRange
	}
	if a.Config.EffectivePayloadConfig.SalvageRange > 0 {
		salvageRange = a.Config.EffectivePayloadConfig.SalvageRange
	}

	switch task.Kind {
	case LogisticsResupplyAlly:
		a.Intent.AIState = "RESUPPLY_TETHER"
		threat, _ := FindNearestAcquireableEnemy(a, task.TargetUnit.Pos, 1000.0, w)
		SteerMeatshieldBehind(a, task.TargetUnit, threat, tetherRange*0.65)
		if a.Pos.Dist(task.TargetUnit.Pos) <= tetherRange {
			a.Intent.Ability = AbilityResupplyAlly
			a.Intent.AbilityTargetID = task.TargetUnit.ID
			a.Intent.AbilityPos = task.TargetUnit.Pos
		}

	case LogisticsSalvageWreck:
		a.Intent.AIState = "SALVAGE_WRECK"
		a.Intent.TargetWreckID = task.Wreck.ID
		a.TargetWreckID = task.Wreck.ID
		SteerToPoint(a, task.Wreck.Pos, 1.05, salvageRange*0.6)
		if a.Pos.Dist(task.Wreck.Pos) <= salvageRange {
			a.Intent.Ability = AbilitySalvageWreck
			a.Intent.AbilityPos = task.Wreck.Pos
		}

	case LogisticsPickupHarvester:
		a.Intent.AIState = "HARVESTER_PICKUP"
		SteerToPoint(a, task.TargetUnit.Pos, 1.0, tetherRange*0.6)
		if a.Pos.Dist(task.TargetUnit.Pos) <= tetherRange {
			a.Intent.Ability = AbilityOffloadCargo
			a.Intent.AbilityTargetID = task.TargetUnit.ID
			a.Intent.AbilityPos = task.TargetUnit.Pos
		}

	case LogisticsDepositPort:
		a.Intent.AIState = "PORT_DEPOSIT"
		SteerToPoint(a, task.TargetUnit.Pos, 1.0, 120.0)
		if a.Pos.Dist(task.TargetUnit.Pos) <= tetherRange {
			a.Intent.Ability = AbilityOffloadCargo
			a.Intent.AbilityTargetID = task.TargetUnit.ID
			a.Intent.AbilityPos = task.TargetUnit.Pos
		}

	default:
		a.Intent.AIState = "LOGISTICS_STANDBY"
		if carrier := FindNearestDockCarrier(a, w); carrier != nil {
			SteerOrbit(a, carrier.Pos, 210.0, 0.75, false)
		}
	}
}

// --- 9. Command Escort: Capital Bodyguard Screen ---

func runCapitalBodyguardDoctrine(a *Agent, squad *SquadState, w *WorldContext) {
	vip := FindVIPAnchor(a, squad, w)
	target := SelectTarget(a, squad, w)

	if vip != nil {
		a.Intent.AIState = "BODYGUARD"
		standoff := 145.0
		if vip.IsFlagship || vip.IsBattalionCommander {
			standoff = 175.0
		}
		SteerInterpose(a, vip, target, standoff)
		if target != nil {
			a.Intent.TargetUnitID = target.ID
			_, fireRange := EffectiveWeaponRanges(a, target)
			toTarget := a.Pos.AngleTo(target.Pos)
			if a.Pos.Dist(target.Pos) <= fireRange {
				a.Intent.DesiredAngle = toTarget
				if CanAgentFireNow(a) && w.HasLineOfSight(a.Pos, target.Pos) && AngleDiffAbs(a.Angle, toTarget) < 0.35 {
					a.Intent.WantsFire = true
				}
			}
		}
		return
	}
	runGenericEngageDoctrine(a, squad, nil, w)
}

// --- 10. Cryo-Flak Frigate: Anti-Swarm Area Denial Screen ---

func runAreaDenialDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target != nil {
		a.Intent.AIState = "CRYO_DENIAL"
		a.Intent.TargetUnitID = target.ID
		SteerEngageWithLOS(a, target, w, true, 0.35)
		return
	}
	steerFormationOrPatrol(a, formationSlot, w)
}

// --- 11. Specter Radar Jammer: Rear Cloak Blanket Shadow ---

func runCloakBlanketDoctrine(a *Agent, squad *SquadState, w *WorldContext) {
	a.Intent.WantsFire = false
	anchor := FindVIPAnchor(a, squad, w)
	minShield := 0.75
	if a.Config.EffectivePayloadConfig.MinShieldRatio > 0 {
		minShield = a.Config.EffectivePayloadConfig.MinShieldRatio
	}

	if a.ShieldRatio() > minShield {
		a.Intent.Ability = AbilityProjectCloak
		a.Intent.AbilityPos = a.Pos
	}

	if anchor != nil {
		a.Intent.AIState = "CLOAK_SHADOW"
		threat, _ := FindNearestAcquireableEnemy(a, anchor.Pos, 1400.0, w)
		SteerMeatshieldBehind(a, anchor, threat, 125.0)
		return
	}
	steerFormationOrPatrol(a, nil, w)
}

// --- 12. Vortex Minelayer: Chokepoint Minefield Sowing ---

func runChokepointMineSowDoctrine(a *Agent, squad *SquadState, w *WorldContext) {
	a.Intent.WantsFire = false
	a.Intent.AIState = "SOW_MINES"

	// Patrol between nearest forward Recon Probe and closest enemy / arena center
	var patrolCenter Vec2
	hasCenter := false
	minReconDist := math.MaxFloat64
	for _, ally := range w.Agents {
		if ally != nil && !ally.IsDestroyed && !ally.IsDocked && ally.FactionID == a.FactionID && ally.UnitClass == "recon_probe" {
			d := a.Pos.Dist(ally.Pos)
			if d < minReconDist {
				minReconDist = d
				patrolCenter = ally.Pos
				hasCenter = true
			}
		}
	}
	if !hasCenter {
		patrolCenter = Vec2{X: w.ArenaWidth * 0.5, Y: w.ArenaHeight * 0.5}
	}

	threat, _ := FindNearestAcquireableEnemy(a, patrolCenter, 1600.0, w)
	if threat != nil {
		// Position along the corridor between recon sensor and incoming enemy
		mid := patrolCenter.Add(threat.Pos).Scale(0.5)
		a.SweepPhase += 0.03 * a.OrbitDir
		perpAngle := patrolCenter.AngleTo(threat.Pos) + math.Pi*0.5
		sowPt := mid.Add(Vec2{X: math.Cos(perpAngle), Y: math.Sin(perpAngle)}.Scale(math.Sin(a.SweepPhase) * 260.0))
		SteerToPoint(a, sowPt, 0.9, 60.0)
	} else {
		SteerOrbit(a, patrolCenter, 320.0, 0.85, false)
	}

	if !a.IsOutOfAmmo() && a.IonDisabledTicks <= 0 {
		a.Intent.Ability = AbilitySowMine
		a.Intent.AbilityPos = a.Pos
	}
}

// --- 13. Lancer Railgun Corvette: Standoff Sniper (+ Iron Anvil Bunker Synergy) ---

func runStandoffSniperDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)

	// Iron Anvil synergy: hold position behind squad's Aegis Wall 180-deg umbrella while sniping
	if squad != nil && squad.ActiveSynergies[SynergyIronAnvil] && formationSlot != nil {
		a.Intent.AIState = "IRON_ANVIL_SNIPE"
		SteerToPoint(a, *formationSlot, 1.0, 28.0)
		if target != nil {
			a.Intent.TargetUnitID = target.ID
			_, fireRange := EffectiveWeaponRanges(a, target)
			toTarget := a.Pos.AngleTo(target.Pos)
			a.Intent.DesiredAngle = toTarget
			if CanAgentFireNow(a) && a.Pos.Dist(target.Pos) <= fireRange && w.HasLineOfSight(a.Pos, target.Pos) && AngleDiffAbs(a.Angle, toTarget) < 0.25 {
				a.Intent.WantsFire = true
			}
		}
		return
	}

	if target != nil {
		a.Intent.AIState = "STANDOFF_SNIPE"
		a.Intent.TargetUnitID = target.ID
		SteerEngageWithLOS(a, target, w, true, 0.15)
		return
	}
	steerFormationOrPatrol(a, formationSlot, w)
}

// --- 14. Heavy Torpedo Bomber: Siege Approach -> Salvo -> Loop Cycle ---

func runSiegeVolleyDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target == nil {
		a.StrafeResetTicks = 0
		steerFormationOrPatrol(a, formationSlot, w)
		return
	}

	a.Intent.TargetUnitID = target.ID
	if a.StrafeResetTicks > 0 {
		a.StrafeResetTicks--
		a.Intent.AIState = "SIEGE_LOOP_OUT"
		away := a.Pos.Sub(target.Pos).Norm()
		perp := Vec2{X: -away.Y * a.OrbitDir, Y: away.X * a.OrbitDir}
		loopDir := away.Scale(0.75).Add(perp.Scale(0.65)).Norm()
		a.Intent.DesiredVel = loopDir.Scale(a.EffectiveSpeed())
		a.Intent.DesiredAngle = math.Atan2(loopDir.Y, loopDir.X)
		a.Intent.WantsFire = false
		return
	}

	a.Intent.AIState = "SIEGE_VOLLEY"
	// Aim approach toward rear blind spot if enemy capital shields are broken
	SteerEngageWithLOS(a, target, w, false, 0.35)
	if a.Intent.WantsFire && a.Pos.Dist(target.Pos) < 300.0 {
		a.StrafeResetTicks = 90 // ~1.5s volley loop-away
	}
}

// --- 15. Defensive Gun Emplacement: Recon-Anchored Transit -> Landmark Bolt Turret ---

func runLandmarkBoltTurretDoctrine(a *Agent, squad *SquadState, w *WorldContext) {
	if a.IsStationaryBolted {
		a.Intent.AIState = "BOLTED_TURRET"
		a.Intent.DesiredVel = Vec2{}
		target := SelectTarget(a, squad, w)
		if target != nil {
			a.Intent.TargetUnitID = target.ID
			_, fireRange := EffectiveWeaponRanges(a, target)
			toTarget := a.Pos.AngleTo(target.Pos)
			a.Intent.DesiredAngle = toTarget
			if CanAgentFireNow(a) && a.Pos.Dist(target.Pos) <= fireRange && w.HasLineOfSight(a.Pos, target.Pos) && AngleDiffAbs(a.Angle, toTarget) < 0.30 {
				a.Intent.WantsFire = true
			}
		}
		return
	}

	// Transit toward nearest celestial landmark accompanied by a friendly Recon Probe
	a.Intent.AIState = "TRANSIT_TO_LANDMARK"
	var bestLandmark Vec2
	bestR := 0.0
	hasLandmark := false
	minDist := math.MaxFloat64
	if w.EnvWorld != nil {
		for _, obj := range w.EnvWorld.Objects {
			if obj == nil || obj.ObjectType == "comet" || obj.ObjectType == "gas_giant" || obj.ObjectType == "singularity_rift" {
				continue
			}
			c := Vec2{X: obj.Center.X, Y: obj.Center.Y}
			d := a.Pos.Dist(c)
			if d < minDist {
				minDist = d
				bestLandmark = c
				bestR = obj.BoundingRadius
				hasLandmark = true
			}
		}
	}
	if !hasLandmark {
		// No landmarks on map: bolt at forward midfield position
		mid := Vec2{X: w.ArenaWidth * 0.5, Y: w.ArenaHeight * 0.5}
		if a.Pos.Dist(mid) > 350.0 {
			SteerToPoint(a, mid, 0.9, 120.0)
		} else {
			a.Intent.Ability = AbilityBoltLandmark
			a.Intent.AbilityPos = a.Pos
		}
		return
	}

	boltDist := bestR + 75.0
	approachDir := a.Pos.Sub(bestLandmark).Norm()
	if approachDir.LenSq() < 1e-6 {
		approachDir = Vec2{X: 1, Y: 0}
	}
	boltPoint := bestLandmark.Add(approachDir.Scale(boltDist))
	if a.Pos.Dist(boltPoint) > 65.0 {
		SteerToPoint(a, boltPoint, 0.9, 45.0)
	} else {
		a.Intent.DesiredVel = Vec2{}
		a.Intent.Ability = AbilityBoltLandmark
		a.Intent.AbilityPos = boltPoint
	}
}

// --- 16. Aegis Wall (5W): Exclusive Front-Facing Umbrella Shield Intercept ---

func runAegisWallDoctrine(a *Agent, squad *SquadState, w *WorldContext) {
	a.Intent.WantsFire = false
	threat := SelectTarget(a, squad, w)

	// Exclusive Umbrella Shield ability — ONLY valid for umbrella_shield_emitter with intact front shield
	if a.Config.EffectivePayloadType == "umbrella_shield_emitter" && !a.ShieldsBroken() {
		a.Intent.Ability = AbilityProjectUmbrella
		a.Intent.AbilityPos = a.Pos
	}

	// Determine what we are shielding: squad centroid (excluding self) or VIP anchor
	var shieldTarget *Agent
	if squad != nil {
		// Prefer protecting Lancers / high-value squadmates directly behind us
		bestWeight := -1
		for _, ally := range w.Agents {
			if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
				continue
			}
			if ally.SquadID == a.SquadID && ally.BattalionID == a.BattalionID {
				wScore := ally.WeightClass
				if ally.UnitClass == "lancer_corvette" || ally.UnitClass == "torpedo_bomber" {
					wScore += 10
				}
				if wScore > bestWeight {
					bestWeight = wScore
					shieldTarget = ally
				}
			}
		}
	}
	if shieldTarget == nil {
		shieldTarget = FindVIPAnchor(a, squad, w)
	}

	if shieldTarget != nil {
		a.Intent.AIState = "UMBRELLA_SCREEN"
		SteerInterpose(a, shieldTarget, threat, 115.0)
		return
	}

	// Solo vanguard hold: face heaviest threat
	if threat != nil {
		a.Intent.AIState = "UMBRELLA_HOLD"
		a.Intent.TargetUnitID = threat.ID
		a.Intent.DesiredAngle = a.Pos.AngleTo(threat.Pos)
		if a.Pos.Dist(threat.Pos) > 420.0 {
			SteerToPoint(a, threat.Pos, 0.85, 340.0)
		} else {
			a.Intent.DesiredVel = a.Vel.Scale(0.75)
		}
		return
	}
	steerFormationOrPatrol(a, nil, w)
}

// --- 17. Battalion Command Ship (5W): Rear Centroid Anchor & Regional Beam Defense ---

func runCommandRearAnchorDoctrine(a *Agent, battalion *BattalionState, w *WorldContext) {
	a.Intent.AIState = "COMMAND_ANCHOR"
	target := SelectTarget(a, nil, w)

	// Compute weighted rear centroid behind subordinate squads (staying safely behind vanguard)
	var sumPos Vec2
	count := 0.0
	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		if ally.BattalionID == a.BattalionID && !ally.IsBattalionCommander {
			sumPos = sumPos.Add(ally.Pos)
			count++
		}
	}

	if count > 0 {
		centroid := sumPos.Scale(1.0 / count)
		if battalion != nil {
			battalion.Centroid = centroid
		}
		retreatOffset := 320.0
		if battalion != nil && battalion.CommandStance == StanceAggressiveBlitz {
			retreatOffset = 220.0
		} else if battalion != nil && battalion.CommandStance == StanceConsolidatedDefense {
			retreatOffset = 380.0
		}

		anchorPos := centroid
		if target != nil {
			awayDir := centroid.Sub(target.Pos).Norm()
			anchorPos = centroid.Add(awayDir.Scale(retreatOffset))
		}
		SteerToPoint(a, anchorPos, 0.8, 90.0)
	}

	if target != nil {
		a.Intent.TargetUnitID = target.ID
		_, fireRange := EffectiveWeaponRanges(a, target)
		toTarget := a.Pos.AngleTo(target.Pos)
		if a.Pos.Dist(target.Pos) <= fireRange {
			a.Intent.DesiredAngle = toTarget
			if CanAgentFireNow(a) && w.HasLineOfSight(a.Pos, target.Pos) && AngleDiffAbs(a.Angle, toTarget) < 0.30 {
				a.Intent.WantsFire = true
			}
		}
	}
}

// --- 18. AI Flagship (5W): Strategic Rear Command (Used for Enemy AI Commander in Basic Match) ---

func runStrategicFlagshipDoctrine(a *Agent, w *WorldContext) {
	a.Intent.AIState = "STRATEGIC_COMMAND"
	target := SelectTarget(a, nil, w)

	// Hold behind friendly forces; gently kite if enemies breach close range
	var fleetCenter Vec2
	count := 0.0
	for _, ally := range w.Agents {
		if ally == nil || ally.ID == a.ID || ally.IsDestroyed || ally.IsDocked || ally.FactionID != a.FactionID {
			continue
		}
		fleetCenter = fleetCenter.Add(ally.Pos)
		count++
	}
	if count > 0 {
		center := fleetCenter.Scale(1.0 / count)
		desired := center
		if target != nil {
			away := center.Sub(target.Pos).Norm()
			desired = center.Add(away.Scale(520.0))
		}
		SteerToPoint(a, desired, 0.75, 160.0)
	}

	if target != nil {
		a.Intent.TargetUnitID = target.ID
		_, fireRange := EffectiveWeaponRanges(a, target)
		toTarget := a.Pos.AngleTo(target.Pos)
		if a.Pos.Dist(target.Pos) <= fireRange {
			a.Intent.DesiredAngle = toTarget
			if CanAgentFireNow(a) && w.HasLineOfSight(a.Pos, target.Pos) && AngleDiffAbs(a.Angle, toTarget) < 0.25 {
				a.Intent.WantsFire = true
			}
		}
	}
}

// --- 19. Relay Warp Frigate (5W): Recon-Anchored Wormhole Bridge & Emergency Tow ---

func runWarpFrigateDoctrine(a *Agent, w *WorldContext) {
	a.Intent.WantsFire = false

	// Check if friendly Flagship is in critical hull (<25%) -> Emergency Quantum Tow Evacuation!
	var flagship *Agent
	for _, ally := range w.Agents {
		if ally != nil && !ally.IsDestroyed && ally.FactionID == a.FactionID && ally.IsFlagship {
			flagship = ally
			break
		}
	}
	if flagship != nil && flagship.MinHullRatio() < 0.25 && a.WarpCanisters > 0 {
		a.Intent.AIState = "EMERGENCY_WARP_TOW"
		a.Intent.Ability = AbilityEmergencyWarpTow
		a.Intent.AbilityTargetID = flagship.ID
		a.Intent.AbilityPos = a.Pos
		a.Intent.DesiredVel = a.Vel.Scale(0.7)
		return
	}

	// Anchor onto designated or nearest forward friendly Recon Probe
	var recon *Agent
	if a.AnchorUnitID != "" {
		if cand, ok := w.Agents[a.AnchorUnitID]; ok && cand != nil && !cand.IsDestroyed && !cand.IsDocked {
			recon = cand
		}
	}
	if recon == nil {
		minDist := math.MaxFloat64
		for _, ally := range w.Agents {
			if ally != nil && !ally.IsDestroyed && !ally.IsDocked && ally.FactionID == a.FactionID && ally.UnitClass == "recon_probe" {
				d := a.Pos.Dist(ally.Pos)
				if d < minDist {
					minDist = d
					recon = ally
				}
			}
		}
	}

	if recon == nil {
		a.Intent.AIState = "WARP_STANDBY"
		if flagship != nil {
			SteerOrbit(a, flagship.Pos, 280.0, 0.7, false)
		}
		return
	}

	a.AnchorUnitID = recon.ID
	if a.Pos.Dist(recon.Pos) > 180.0 {
		a.Intent.AIState = "WARP_TRANSIT"
		SteerToPoint(a, recon.Pos, 1.0, 120.0)
	} else {
		a.Intent.AIState = "WARP_ANCHORED"
		a.Intent.DesiredVel = a.Vel.Scale(0.6)
		if a.WarpCanisters > 0 {
			a.Intent.Ability = AbilityOpenWormhole
			a.Intent.AbilityTargetID = recon.ID
			a.Intent.AbilityPos = a.Pos
		}
	}
}

// --- Shared Fallbacks ---

func runGenericEngageDoctrine(a *Agent, squad *SquadState, formationSlot *Vec2, w *WorldContext) {
	target := SelectTarget(a, squad, w)
	if target != nil {
		a.Intent.AIState = "ENGAGE"
		a.Intent.TargetUnitID = target.ID
		SteerEngageWithLOS(a, target, w, false, 0.25)
		return
	}
	steerFormationOrPatrol(a, formationSlot, w)
}

func steerFormationOrPatrol(a *Agent, formationSlot *Vec2, w *WorldContext) {
	if formationSlot != nil {
		a.Intent.AIState = "FORMATION"
		SteerToPoint(a, *formationSlot, 0.95, 32.0)
		return
	}
	a.Intent.AIState = "PATROL"
	center := Vec2{X: w.ArenaWidth * 0.5, Y: w.ArenaHeight * 0.5}
	if a.Pos.Dist(center) > 450.0 {
		SteerToPoint(a, center, 0.75, 220.0)
	} else {
		SteerOrbit(a, center, 380.0, 0.65, false)
	}
}
