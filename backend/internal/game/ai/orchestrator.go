package ai

import (
	"fmt"
	"math"
	"sort"

	"space-tactics-server/internal/models"
)

const tickRateHz = 60.0

// StepAll executes one full 60Hz tactical AI pass across all squads, battalions, and active agents:
//   Pass 1: Reactive Event Bus triggers (with priority & hysteresis hold timers)
//   Pass 2: Squad leadership re-election, synergy detection, leader-class modifiers & focus targets
//   Pass 3: Per-agent 5-tier priority evaluation (Hazard -> Retreat -> Override/Synergy/Doctrine -> Separation)
func StepAll(w *WorldContext) {
	if w == nil || len(w.Agents) == 0 {
		return
	}

	// Pass 1: Process reactive battlefield events into squad/unit emergent overrides
	processReactiveEvents(w)

	// Pass 2: Group active squad members deterministically, refresh synergies & leadership
	squadMembers := refreshSquadsAndSynergies(w)

	// Pass 3: Execute per-agent 5-tier priority stack
	for _, a := range w.Agents {
		if a == nil || a.IsDestroyed || a.IsDocked || a.IsPiloted {
			continue
		}
		if a.OrbitDir == 0 {
			if len(a.ID) > 0 && a.ID[len(a.ID)-1]%2 == 1 {
				a.OrbitDir = -1.0
			} else {
				a.OrbitDir = 1.0
			}
		}

		// Reset output intent for this tick
		a.Intent = AgentIntent{
			DesiredAngle: a.Angle,
			TurnRateMult: 1.0,
		}

		var squad *SquadState
		if a.SquadID > 0 {
			squad = w.Squads[SquadKey{FactionID: a.FactionID, BattalionID: a.BattalionID, SquadID: a.SquadID}]
			if squad != nil {
				a.Intent.ActiveDoctrine = squad.ActiveDoctrine
			}
		}
		var battalion *BattalionState
		if a.BattalionID > 0 {
			battalion = w.Battalions[BattalionKey{FactionID: a.FactionID, BattalionID: a.BattalionID}]
		}

		// Priority 0: Hard Environmental Hazard Safety
		if evadeDir, urgent := ComputeHazardAvoidance(a, w); urgent {
			effSpeed := a.EffectiveSpeed() * 1.15
			a.Intent.AIState = "EVADE"
			a.Intent.DesiredAngle = math.Atan2(evadeDir.Y, evadeDir.X)
			a.Intent.TurnRateMult = 1.4
			a.Intent.DesiredVel = evadeDir.Scale(effSpeed)
			a.Intent.WantsFire = false
			continue
		}

		// Priority 1: Individual Hard Survival & Logistics Interrupts
		if EvaluateRetreatPolicy(a, squad, w) {
			continue
		}

		// Priority 2-4: Compute heading-relative formation slot (or Iron Anvil bunker slot)
		var leader *Agent
		var slotPtr *Vec2
		if squad != nil {
			leader = w.Agents[squad.LeaderID]
			members := squadMembers[squad.Key]
			if slot, ok := resolveAgentFormationSlot(a, squad, leader, members, w); ok {
				slotPtr = &slot
			}
		}

		ExecuteUnitDoctrine(a, squad, battalion, leader, slotPtr, w)
		ApplyFriendlySeparation(a, w)
	}
}

// ============================================================================
// PASS 1: REACTIVE EVENT BUS (WITH PRIORITY & HYSTERESIS HOLD TIMERS)
// ============================================================================

func processReactiveEvents(w *WorldContext) {
	if w.EventBus == nil {
		return
	}
	events := w.EventBus.DrainPending()
	if len(events) == 0 {
		return
	}

	for _, ev := range events {
		switch ev.Kind {
		case EventCapitalShieldCollapse:
			handleCapitalShieldCollapse(ev, w)
		case EventEnemyShieldCollapse:
			handleEnemyShieldCollapse(ev, w)
		case EventSquadLeaderDestroyed:
			handleSquadLeaderDestroyed(ev, w)
		case EventUnitDestroyed:
			handleUnitDestroyed(ev, w)
		case EventBattalionCommandDestroyed:
			handleBattalionCommandDestroyed(ev, w)
		case EventStealthBroken:
			handleStealthBroken(ev, w)
		case EventSupplyTenderDestroyed:
			handleSupplyTenderDestroyed(ev, w)
		case EventResourceDiscovered, EventWreckSpawned:
			// Passive wake-up: Harvesters and Supply Tenders automatically scan updated nodes/wrecks in Pass 3
		}
	}
}

func applySquadOverride(
	sq *SquadState,
	triggerKey string,
	tr models.ModeEmergentTrigger,
	doctrine string,
	anchorUnitID string,
	targetUnitID string,
	tick uint64,
	bus *EventBus,
	logMsg string,
) bool {
	if sq == nil {
		return false
	}
	// Hysteresis guard: do not let a lower-priority trigger interrupt an active hold window
	if sq.HasActiveOverride(tick) && tr.Priority < sq.OverridePriority {
		return false
	}
	holdTicks := uint64(math.Round(tr.MinHoldSec * tickRateHz))
	if holdTicks == 0 {
		holdTicks = 60
	}
	sq.OverrideKey = triggerKey
	sq.OverridePriority = tr.Priority
	sq.OverrideHoldUntilTick = tick + holdTicks
	sq.ActiveDoctrine = doctrine
	sq.OverrideAnchorUnitID = anchorUnitID
	sq.OverrideTargetUnitID = targetUnitID

	if bus != nil && logMsg != "" {
		bus.AppendLog(EventLogEntry{
			Tick:      tick,
			FactionID: sq.Key.FactionID,
			Kind:      EventDoctrineOverride,
			Message:   logMsg,
		})
	}
	return true
}

func handleCapitalShieldCollapse(ev TacticalEvent, w *WorldContext) {
	tr, ok := w.GetTrigger(string(EventCapitalShieldCollapse))
	if !ok {
		return
	}
	radius := tr.Radius
	if radius <= 0 {
		radius = 1200.0
	}
	for _, sq := range w.Squads {
		if sq == nil || sq.Key.FactionID != ev.FactionID {
			continue
		}
		ldr := w.Agents[sq.LeaderID]
		if ldr == nil || ldr.IsDestroyed || ldr.IsDocked {
			continue
		}
		if ldr.Pos.Dist(ev.Pos) <= radius {
			applySquadOverride(
				sq,
				tr.TriggerKey,
				tr,
				DoctrineBodyguard,
				ev.SourceID,
				ev.TargetID,
				w.Tick,
				w.EventBus,
				fmt.Sprintf("[TACTICAL_SHIFT] Squad %d locked to capital defense vector after shield collapse.", sq.Key.SquadID),
			)
		}
	}
}

func handleEnemyShieldCollapse(ev TacticalEvent, w *WorldContext) {
	tr, ok := w.GetTrigger(string(EventEnemyShieldCollapse))
	if !ok {
		return
	}
	radius := tr.Radius
	if radius <= 0 {
		radius = 2200.0
	}
	holdTicks := uint64(math.Round(tr.MinHoldSec * tickRateHz))
	if holdTicks == 0 {
		holdTicks = 180
	}

	notified := false
	for _, a := range w.Agents {
		if a == nil || a.IsDestroyed || a.IsDocked || a.FactionID == ev.FactionID {
			continue // Only alert factions opposing the breached enemy
		}
		if a.UnitClass != "lancer_corvette" && a.UnitClass != "torpedo_bomber" {
			continue
		}
		if a.Pos.Dist(ev.Pos) <= radius {
			a.OpportunityTargetID = ev.SourceID
			a.OpportunityUntilTick = w.Tick + holdTicks
			notified = true
		}
	}
	if notified && w.EventBus != nil {
		w.EventBus.AppendLog(EventLogEntry{
			Tick:      w.Tick,
			FactionID: "",
			Kind:      EventEnemyShieldCollapse,
			Message:   "[OPPORTUNITY_FIRE] Enemy shield collapse detected; siege & sniper units locking breach.",
		})
	}
}

func handleSquadLeaderDestroyed(ev TacticalEvent, w *WorldContext) {
	tr, ok := w.GetTrigger(string(EventSquadLeaderDestroyed))
	if !ok {
		return
	}
	sq := w.Squads[SquadKey{FactionID: ev.FactionID, BattalionID: ev.BattalionID, SquadID: ev.SquadID}]
	if sq == nil {
		return
	}

	electSquadDeputy(sq, w)
	sq.RecentDeathTicks = append(sq.RecentDeathTicks, w.Tick)

	// Panic check: 2+ deaths inside panic window (4s) -> temporary RETREAT rout
	panicWindowTicks := uint64(4 * tickRateHz)
	recentCount := 0
	for _, t := range sq.RecentDeathTicks {
		if w.Tick >= t && w.Tick-t <= panicWindowTicks {
			recentCount++
		}
	}
	if recentCount >= 2 {
		applySquadOverride(
			sq,
			tr.TriggerKey,
			tr,
			DoctrineRetreat,
			"",
			"",
			w.Tick,
			w.EventBus,
			fmt.Sprintf("[ROUT_TRIGGER] Squad %d leader lost under heavy fire; executing fallback.", sq.Key.SquadID),
		)
	}
}

func handleUnitDestroyed(ev TacticalEvent, w *WorldContext) {
	// 1. Friendly squad attrition check (>= 50% casualty rate -> squad_casualty_retreat)
	if ev.SquadID > 0 {
		sq := w.Squads[SquadKey{FactionID: ev.FactionID, BattalionID: ev.BattalionID, SquadID: ev.SquadID}]
		if sq != nil {
			sq.RecentDeathTicks = append(sq.RecentDeathTicks, w.Tick)
			if tr, ok := w.GetTrigger("squad_casualty_retreat"); ok && sq.InitialMemberCount > 0 {
				alive := countAliveSquadMembers(sq.Key, w)
				casualtyRatio := 1.0 - (float64(alive) / float64(sq.InitialMemberCount))
				thresh := tr.ThresholdValue
				if thresh <= 0 {
					thresh = 0.50
				}
				if alive > 0 && casualtyRatio >= thresh {
					applySquadOverride(
						sq,
						tr.TriggerKey,
						tr,
						DoctrineRetreat,
						"",
						"",
						w.Tick,
						w.EventBus,
						fmt.Sprintf("[TACTICAL_RETREAT] Squad %d sustained %.0f%% casualties; falling back to bay.", sq.Key.SquadID, casualtyRatio*100.0),
					)
				}
			}
		}
	}

	// 2. Enemy kill momentum -> vanguard_breakthrough for opposing battalions in sector
	if tr, ok := w.GetTrigger(string(EventVanguardBreakthrough)); ok {
		radius := tr.Radius
		if radius <= 0 {
			radius = 1500.0
		}
		killThreshold := int(tr.ThresholdValue)
		if killThreshold <= 0 {
			killThreshold = 3
		}
		windowTicks := uint64(15 * tickRateHz)

		for _, batt := range w.Battalions {
			if batt == nil || batt.Key.FactionID == ev.FactionID {
				continue
			}
			if batt.Centroid.Dist(ev.Pos) > radius {
				continue
			}
			batt.SectorKillTicks = append(batt.SectorKillTicks, w.Tick)
			recent := batt.SectorKillTicks[:0]
			for _, t := range batt.SectorKillTicks {
				if w.Tick >= t && w.Tick-t <= windowTicks {
					recent = append(recent, t)
				}
			}
			batt.SectorKillTicks = recent
			if len(recent) >= killThreshold {
				for _, sqID := range batt.SquadIDs {
					sq := w.Squads[SquadKey{FactionID: batt.Key.FactionID, BattalionID: batt.Key.BattalionID, SquadID: sqID}]
					if sq != nil && sq.ActiveDoctrine == DoctrineGuard {
						applySquadOverride(
							sq,
							tr.TriggerKey,
							tr,
							DoctrineSeek,
							"",
							"",
							w.Tick,
							w.EventBus,
							fmt.Sprintf("[VANGUARD_BREAKTHROUGH] Battalion %d Squad %d pushing forward to exploit breach.", batt.Key.BattalionID, sqID),
						)
					}
				}
			}
		}
	}
}

func handleBattalionCommandDestroyed(ev TacticalEvent, w *WorldContext) {
	tr, ok := w.GetTrigger(string(EventBattalionCommandDestroyed))
	if !ok {
		return
	}
	batt := w.Battalions[BattalionKey{FactionID: ev.FactionID, BattalionID: ev.BattalionID}]
	if batt != nil {
		batt.RelayActive = false
	}

	fallbackDoc := DoctrineRetreat
	if batt != nil && batt.CommandStance == StanceAggressiveBlitz {
		fallbackDoc = DoctrineSeek
	}
	for _, sq := range w.Squads {
		if sq == nil || sq.Key.FactionID != ev.FactionID || sq.Key.BattalionID != ev.BattalionID {
			continue
		}
		applySquadOverride(
			sq,
			tr.TriggerKey,
			tr,
			fallbackDoc,
			"",
			"",
			w.Tick,
			w.EventBus,
			fmt.Sprintf("[COMMAND_DISRUPTION] Battalion %d command anchor lost; Squad %d shifting to %s.", ev.BattalionID, sq.Key.SquadID, fallbackDoc),
		)
	}
}

func handleStealthBroken(ev TacticalEvent, w *WorldContext) {
	tr, ok := w.GetTrigger(string(EventStealthBroken))
	if !ok {
		return
	}
	radius := tr.Radius
	if radius <= 0 {
		radius = 1400.0
	}
	holdTicks := uint64(math.Round(tr.MinHoldSec * tickRateHz))
	if holdTicks == 0 {
		holdTicks = 240
	}

	for _, a := range w.Agents {
		if a == nil || a.IsDestroyed || a.IsDocked || a.FactionID == ev.FactionID {
			continue
		}
		if a.UnitClass != "phantom_transport" && a.UnitClass != "viper_interceptor" && a.UnitClass != "assault_gunship" {
			continue
		}
		if a.Pos.Dist(ev.Pos) <= radius {
			a.HuntPos = ev.Pos
			a.HuntUntilTick = w.Tick + holdTicks
		}
	}
}

func handleSupplyTenderDestroyed(ev TacticalEvent, w *WorldContext) {
	tr, ok := w.GetTrigger(string(EventSupplyTenderDestroyed))
	if !ok {
		return
	}
	lowAmmoRatio := tr.ThresholdValue
	if lowAmmoRatio <= 0 {
		lowAmmoRatio = 0.30
	}
	for _, a := range w.Agents {
		if a == nil || a.IsDestroyed || a.IsDocked || a.FactionID != ev.FactionID {
			continue
		}
		if a.MaxAmmo > 0 && a.AmmoRatio() <= lowAmmoRatio {
			a.ConserveAmmoMode = true
		}
	}
	if w.EventBus != nil {
		w.EventBus.AppendLog(EventLogEntry{
			Tick:      w.Tick,
			FactionID: ev.FactionID,
			Kind:      EventSupplyTenderDestroyed,
			Message:   "[LOGISTICS_COLLAPSE] Supply Tender lost; low-ammo squads entering conservation mode.",
		})
	}
}

// ============================================================================
// PASS 2: SQUAD LEADERSHIP, HYSTERESIS EXPIRY, SYNERGIES & FOCUS TARGETS
// ============================================================================

func refreshSquadsAndSynergies(w *WorldContext) map[SquadKey][]*Agent {
	membersBySquad := make(map[SquadKey][]*Agent, len(w.Squads))

	for _, a := range w.Agents {
		if a == nil || a.IsDestroyed || a.IsDocked || a.SquadID <= 0 {
			continue
		}
		key := SquadKey{FactionID: a.FactionID, BattalionID: a.BattalionID, SquadID: a.SquadID}
		membersBySquad[key] = append(membersBySquad[key], a)
	}

	for key, members := range membersBySquad {
		sort.Slice(members, func(i, j int) bool {
			if members[i].SlotIndex != members[j].SlotIndex {
				return members[i].SlotIndex < members[j].SlotIndex
			}
			return members[i].ID < members[j].ID
		})
		membersBySquad[key] = members

		sq := w.Squads[key]
		if sq == nil {
			continue
		}
		if sq.ActiveSynergies == nil {
			sq.ActiveSynergies = make(map[string]bool)
		} else {
			clear(sq.ActiveSynergies)
		}

		// 1. Cleanly revert expired emergent overrides back to Garage defaults
		if sq.OverrideKey != "" && w.Tick >= sq.OverrideHoldUntilTick {
			sq.OverrideKey = ""
			sq.OverridePriority = 0
			sq.OverrideAnchorUnitID = ""
			sq.OverrideTargetUnitID = ""
			sq.ActiveDoctrine = sq.DefaultDoctrine
			sq.ActiveFormation = sq.DefaultFormation
		}
		if sq.ActiveDoctrine == "" {
			sq.ActiveDoctrine = sq.DefaultDoctrine
		}
		if sq.ActiveFormation == "" {
			sq.ActiveFormation = sq.DefaultFormation
		}

		// 2. Ensure a live squad leader exists (Deputy re-election)
		leader := w.Agents[sq.LeaderID]
		if leader == nil || leader.IsDestroyed || leader.IsDocked {
			electSquadDeputy(sq, w)
			leader = w.Agents[sq.LeaderID]
		}

		// 3. Detect live Emergent Composition Synergies
		var (
			hasWall, hasLancer, hasTorpedo, hasIon, hasCryo bool
			hasActiveJammer, hasPhantom, hasHarvester       bool
			hasTenderOrEscort                               bool
			viperCount                                      int
		)
		for _, m := range members {
			switch m.UnitClass {
			case "aegis_wall":
				if !m.ShieldsBroken() {
					hasWall = true
				}
			case "lancer_corvette":
				hasLancer = true
			case "torpedo_bomber":
				hasTorpedo = true
			case "ion_interceptor":
				hasIon = true
			case "cryo_flak":
				hasCryo = true
			case "specter_jammer":
				if m.ShieldRatio() > 0.75 {
					hasActiveJammer = true
				}
			case "phantom_transport":
				hasPhantom = true
			case "viper_interceptor":
				viperCount++
			case "mining_barge", "plasma_skimmer", "grav_extractor":
				hasHarvester = true
			case "supply_tender", "command_escort":
				hasTenderOrEscort = true
			}
		}

		if hasWall && (hasLancer || hasTorpedo) {
			sq.ActiveSynergies[SynergyIronAnvil] = true
		}
		if hasActiveJammer && (hasPhantom || viperCount > 0) {
			sq.ActiveSynergies[SynergyGhostStrike] = true
		}
		if hasTorpedo && (hasIon || hasCryo) {
			sq.ActiveSynergies[SynergyFreezingDisablement] = true
		}
		if viperCount >= 3 {
			sq.ActiveSynergies[SynergyWolfpack] = true
			if !sq.HasActiveOverride(w.Tick) {
				sq.ActiveFormation = FormationWolfpack
			}
		}
		if hasHarvester && hasTenderOrEscort {
			sq.ActiveSynergies[SynergyIndustrialConvoy] = true
			if !sq.HasActiveOverride(w.Tick) {
				sq.ActiveFormation = FormationBoxGuard
			}
		}

		// 4. Leader-class doctrine/formation refinement (only when no active override)
		if leader != nil && !sq.HasActiveOverride(w.Tick) {
			if (leader.UnitClass == "aegis_repair" || leader.UnitClass == "command_escort") && sq.DefaultFormation == "" {
				sq.ActiveFormation = FormationBoxGuard
			}
		}

		// 5. Update squad focus target from leader
		if leader != nil {
			if t := SelectTarget(leader, sq, w); t != nil {
				sq.FocusTargetID = t.ID
			} else {
				sq.FocusTargetID = ""
			}
		}
	}

	return membersBySquad
}

func electSquadDeputy(sq *SquadState, w *WorldContext) {
	if sq == nil {
		return
	}
	// Clear leader flag on previous leader if present
	if prev, ok := w.Agents[sq.LeaderID]; ok && prev != nil {
		prev.IsSquadLeader = false
	}
	// 1. Try explicit DeputyOrder
	for _, candID := range sq.DeputyOrder {
		if cand, ok := w.Agents[candID]; ok && cand != nil && !cand.IsDestroyed && !cand.IsDocked {
			sq.LeaderID = cand.ID
			cand.IsSquadLeader = true
			return
		}
	}
	// 2. Fallback: highest-weight surviving squad member
	var best *Agent
	for _, a := range w.Agents {
		if a == nil || a.IsDestroyed || a.IsDocked {
			continue
		}
		if a.FactionID == sq.Key.FactionID && a.BattalionID == sq.Key.BattalionID && a.SquadID == sq.Key.SquadID {
			if best == nil || a.WeightClass > best.WeightClass || (a.WeightClass == best.WeightClass && a.ID < best.ID) {
				best = a
			}
		}
	}
	if best != nil {
		sq.LeaderID = best.ID
		best.IsSquadLeader = true
	} else {
		sq.LeaderID = ""
	}
}

func countAliveSquadMembers(key SquadKey, w *WorldContext) int {
	n := 0
	for _, a := range w.Agents {
		if a != nil && !a.IsDestroyed && !a.IsDocked &&
			a.FactionID == key.FactionID && a.BattalionID == key.BattalionID && a.SquadID == key.SquadID {
			n++
		}
	}
	return n
}

func resolveAgentFormationSlot(a *Agent, sq *SquadState, leader *Agent, members []*Agent, w *WorldContext) (Vec2, bool) {
	if a == nil || sq == nil {
		return Vec2{}, false
	}

	// Iron Anvil synergy: place Lancers / Torpedo Bombers directly behind squad's Aegis Wall umbrella
	if sq.ActiveSynergies[SynergyIronAnvil] && (a.UnitClass == "lancer_corvette" || a.UnitClass == "torpedo_bomber") {
		var wall *Agent
		bunkerIdx := 0
		bunkerCount := 0
		for _, m := range members {
			if m.UnitClass == "aegis_wall" && !m.ShieldsBroken() && wall == nil {
				wall = m
			}
			if m.UnitClass == "lancer_corvette" || m.UnitClass == "torpedo_bomber" {
				if m.ID == a.ID {
					bunkerIdx = bunkerCount
				}
				bunkerCount++
			}
		}
		if wall != nil && bunkerCount > 0 {
			return ComputeUmbrellaBunkerSlot(wall, bunkerIdx, bunkerCount), true
		}
	}

	if leader == nil || leader.ID == a.ID || leader.IsDestroyed || leader.IsDocked {
		return Vec2{}, false
	}

	wingIdx := 0
	wingCount := 0
	for _, m := range members {
		if m.ID == leader.ID {
			continue
		}
		if m.ID == a.ID {
			wingIdx = wingCount
		}
		wingCount++
	}
	if wingCount == 0 {
		return Vec2{}, false
	}

	var focusPos *Vec2
	if sq.FocusTargetID != "" {
		if t, ok := w.Agents[sq.FocusTargetID]; ok && t != nil && !t.IsDestroyed {
			p := t.Pos
			focusPos = &p
		}
	}

	return ComputeFormationSlot(
		sq.ActiveFormation,
		leader.Pos,
		leader.Angle,
		leader.WeightClass,
		wingIdx,
		wingCount,
		a.SweepPhase,
		focusPos,
	), true
}
