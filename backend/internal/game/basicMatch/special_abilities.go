package basicMatch

import (
	"fmt"
	"math"

	"space-tactics-server/internal/game/ai"
)

// DispatchUnitAbilities routes an active unit's non-ballistic AI ability intent to the matching subsystem.
func DispatchUnitAbilities(m *MatchState, u *Unit) {
	if m == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return
	}
	a := u.Agent
	switch a.Intent.Ability {
	case ai.AbilityNone, ai.AbilityProjectUmbrella, ai.AbilityProjectCloak:
		// Continuous auras handled in dedicated passes (UpdateUmbrellaStates / UpdateSpecterCloakAuras)
		return

	case ai.AbilityDockPort:
		carrier := m.Units[a.Intent.AbilityTargetID]
		if carrier != nil && carrier.Agent != nil && !carrier.Agent.IsDestroyed && a.Pos.Dist(carrier.Agent.Pos) <= 130.0 {
			DockUnitIntoBay(m, u, carrier, false)
		}

	case ai.AbilityRepairTether:
		ProcessFieldRepairAbility(m, u)

	case ai.AbilityHarvestNode, ai.AbilityJettisonCargo:
		ProcessHarvesterAbility(m, u)

	case ai.AbilityOffloadCargo:
		if a.UnitClass == "supply_tender" {
			ProcessSupplyTenderAbility(m, u)
		} else {
			ProcessHarvesterAbility(m, u)
		}

	case ai.AbilitySalvageWreck, ai.AbilityResupplyAlly:
		ProcessSupplyTenderAbility(m, u)

	case ai.AbilitySowMine:
		SpawnVortexMine(m, u)

	case ai.AbilityBoltLandmark:
		ProcessLandmarkBoltAbility(m, u)

	case ai.AbilityOpenWormhole, ai.AbilityEmergencyWarpTow:
		ProcessWarpFrigateAbility(m, u)
	}
}

// ProcessLandmarkBoltAbility permanently anchors a Defensive Gun Emplacement onto its landmark.
func ProcessLandmarkBoltAbility(m *MatchState, u *Unit) bool {
	if m == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return false
	}
	a := u.Agent
	if a.UnitClass != "gun_emplacement" || a.IsStationaryBolted {
		return false
	}
	a.IsStationaryBolted = true
	a.Vel = ai.Vec2{}
	if a.Intent.AbilityPos.LenSq() > 1.0 {
		a.Pos = clampToArena(a.Intent.AbilityPos, m.ArenaWidth, m.ArenaHeight, 60.0)
	}
	if m.EventBus != nil {
		m.EventBus.AppendLog(ai.EventLogEntry{
			Tick:      m.Tick,
			FactionID: a.FactionID,
			Kind:      ai.EventDoctrineOverride,
			Message:   "[FORTIFIED] Defensive Gun Emplacement bolted onto landmark perimeter.",
		})
	}
	return true
}

// ProcessWarpFrigateAbility handles frontline reinforcement wormhole bridges and Emergency Quantum Tow evacuations.
func ProcessWarpFrigateAbility(m *MatchState, u *Unit) bool {
	if m == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return false
	}
	a := u.Agent
	if a.UnitClass != "warp_frigate" || a.WarpCanisters <= 0 || a.IonDisabledTicks > 0 {
		return false
	}
	f := m.Factions[a.FactionID]
	if f == nil {
		return false
	}
	flagship := m.Units[f.FlagshipID]
	if flagship == nil || flagship.Agent == nil || flagship.Agent.IsDestroyed {
		return false
	}

	wormholeR := 140.0
	if a.Config != nil && a.Config.EffectivePayloadConfig.WormholeRadius > 0 {
		wormholeR = a.Config.EffectivePayloadConfig.WormholeRadius
	}

	// Emergency Quantum Tow: fold critical Flagship + nearby attached allies to Warp Frigate's anchor simultaneously
	if a.Intent.Ability == ai.AbilityEmergencyWarpTow {
		a.WarpCanisters--
		if a.MaxAmmo > 0 {
			a.CurrentAmmo = a.WarpCanisters
		}

		origin := flagship.Agent.Pos
		exit := clampToArena(a.Pos.Add(ai.Vec2{X: 90, Y: 0}), m.ArenaWidth, m.ArenaHeight, 120.0)
		flagship.Agent.Pos = exit
		flagship.Agent.Vel = ai.Vec2{}

		towed := 0
		for _, ally := range m.Units {
			if ally == nil || ally.Agent == nil || ally.Agent.IsDestroyed || ally.Agent.IsDocked {
				continue
			}
			aa := ally.Agent
			if aa.FactionID != a.FactionID || aa.ID == flagship.Agent.ID || aa.ID == a.ID || aa.IsStationaryBolted {
				continue
			}
			if aa.Pos.Dist(origin) <= 450.0 {
				ang := float64(towed) * 0.85
				offset := ai.Vec2{X: math.Cos(ang) * 115.0, Y: math.Sin(ang) * 115.0}
				aa.Pos = clampToArena(exit.Add(offset), m.ArenaWidth, m.ArenaHeight, 80.0)
				aa.Vel = ai.Vec2{}
				towed++
			}
		}

		m.Wormholes = append(m.Wormholes, &WormholeBridge{
			ID:             m.NextID(),
			FactionID:      a.FactionID,
			WarpFrigateID:  a.ID,
			OriginPos:      origin,
			ExitPos:        exit,
			Radius:         wormholeR * 1.25,
			RemainingTicks: 3 * TickRateHz,
			IsEmergencyTow: true,
		})

		if m.EventBus != nil {
			m.EventBus.AppendLog(ai.EventLogEntry{
				Tick:      m.Tick,
				FactionID: a.FactionID,
				Kind:      ai.EventDoctrineOverride,
				Message:   fmt.Sprintf("[QUANTUM_TOW] Warp Frigate evacuated Flagship and %d attached ships!", towed),
			})
		}
		return true
	}

	// Standard Reinforcement Bridge: only open if this Warp Frigate does not already have an active wormhole
	for _, existing := range m.Wormholes {
		if existing != nil && existing.WarpFrigateID == a.ID && existing.RemainingTicks > 0 {
			return false
		}
	}

	a.WarpCanisters--
	if a.MaxAmmo > 0 {
		a.CurrentAmmo = a.WarpCanisters
	}

	origin := clampToArena(
		flagship.Agent.Pos.Add(ai.Vec2{X: math.Cos(flagship.Agent.Angle) * 140.0, Y: math.Sin(flagship.Agent.Angle) * 140.0}),
		m.ArenaWidth, m.ArenaHeight, 100.0,
	)

	m.Wormholes = append(m.Wormholes, &WormholeBridge{
		ID:             m.NextID(),
		FactionID:      a.FactionID,
		WarpFrigateID:  a.ID,
		OriginPos:      origin,
		ExitPos:        a.Pos,
		Radius:         wormholeR,
		RemainingTicks: 12 * TickRateHz,
		IsEmergencyTow: false,
	})
	return true
}

// StepWormholes advances open wormhole durations and folds entering friendly reinforcements to the frontline exit.
func StepWormholes(m *MatchState) {
	if m == nil {
		return
	}
	kept := m.Wormholes[:0]

	for _, wh := range m.Wormholes {
		if wh == nil {
			continue
		}
		wh.RemainingTicks--
		if wh.RemainingTicks <= 0 {
			continue
		}
		// Wormhole collapses immediately if its anchor Warp Frigate is destroyed
		frigate := m.Units[wh.WarpFrigateID]
		if frigate == nil || frigate.Agent == nil || frigate.Agent.IsDestroyed {
			continue
		}

		if !wh.IsEmergencyTow {
			foldedIdx := 0
			for _, u := range m.Units {
				if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
					continue
				}
				a := u.Agent
				if a.FactionID != wh.FactionID || a.IsFlagship || a.IsStationaryBolted || a.ID == wh.WarpFrigateID {
					continue
				}
				if a.Pos.Dist(wh.OriginPos) <= wh.Radius {
					ang := float64(foldedIdx)*1.1 + float64(m.Tick%7)*0.3
					exitPos := wh.ExitPos.Add(ai.Vec2{
						X: math.Cos(ang) * (wh.Radius * 0.7),
						Y: math.Sin(ang) * (wh.Radius * 0.7),
					})
					a.Pos = clampToArena(exitPos, m.ArenaWidth, m.ArenaHeight, 75.0)
					foldedIdx++
				}
			}
		}

		kept = append(kept, wh)
	}
	m.Wormholes = kept
}

// HandleWarpFrigateCollapse implements COLLAPSE_INWARD_DEFENSE when a Relay Warp Frigate dies:
// closes its own wormholes plus nearby enemy wormholes and deals zero-friendly-fire distortion damage.
func HandleWarpFrigateCollapse(m *MatchState, u *Unit) {
	if m == nil || u == nil || u.Agent == nil || u.Agent.UnitClass != "warp_frigate" {
		return
	}
	a := u.Agent
	blastR := 260.0
	blastDmg := 400.0
	if a.Config != nil {
		if a.Config.EffectivePayloadConfig.CollapseBlastRadius > 0 {
			blastR = a.Config.EffectivePayloadConfig.CollapseBlastRadius
		}
		if a.Config.EffectivePayloadConfig.CollapseBlastDamage > 0 {
			blastDmg = a.Config.EffectivePayloadConfig.CollapseBlastDamage
		}
	}

	// Collapse own wormholes and any enemy wormhole within spatial distortion radius
	kept := m.Wormholes[:0]
	for _, wh := range m.Wormholes {
		if wh == nil {
			continue
		}
		if wh.WarpFrigateID == a.ID {
			continue
		}
		if wh.FactionID != a.FactionID && (wh.OriginPos.Dist(a.Pos) <= blastR || wh.ExitPos.Dist(a.Pos) <= blastR) {
			continue
		}
		kept = append(kept, wh)
	}
	m.Wormholes = kept

	// Spatial distortion AoE blast (zero friendly fire enforced by ApplyQuadrantDamage!)
	for _, other := range m.Units {
		if other == nil || other.Agent == nil || other.Agent.IsDestroyed || other.Agent.IsDocked || other.Agent.ID == a.ID {
			continue
		}
		if other.Agent.FactionID == a.FactionID {
			continue
		}
		d := a.Pos.Dist(other.Agent.Pos)
		if d <= blastR {
			falloff := math.Max(0.35, 1.0-(d/blastR)*0.65)
			ApplyQuadrantDamage(m, other, blastDmg*falloff, 1.0, 1.0, 0.25, other.Agent.Pos.AngleTo(a.Pos), a.FactionID, a.ID)
		}
	}
}

func clampToArena(p ai.Vec2, w, h, pad float64) ai.Vec2 {
	return ai.Vec2{
		X: math.Max(pad, math.Min(w-pad, p.X)),
		Y: math.Max(pad, math.Min(h-pad, p.Y)),
	}
}
