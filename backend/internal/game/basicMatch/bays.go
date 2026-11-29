package basicMatch

import (
	"math"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/models"
)

// EnsureCarrierBay returns (creating if needed) the CarrierBay attached to a Flagship or Battalion Command Ship.
func EnsureCarrierBay(m *MatchState, factionID string, carrier *Unit) *CarrierBay {
	if m == nil || carrier == nil || carrier.Agent == nil {
		return nil
	}
	f := m.Factions[factionID]
	if f == nil {
		return nil
	}
	if f.Bays == nil {
		f.Bays = make(map[string]*CarrierBay, 3)
	}
	bay, exists := f.Bays[carrier.Agent.ID]
	if !exists {
		bay = &CarrierBay{
			CarrierUnitID: carrier.Agent.ID,
			IsFlagship:    carrier.Agent.IsFlagship,
			Docked:        make([]*DockedShip, 0, 16),
			LaunchQueue:   make([]*Unit, 0, 16),
		}
		f.Bays[carrier.Agent.ID] = bay
	}
	return bay
}

// isUnitDamaged reports whether any shield or hull quadrant is below base capacity.
func isUnitDamaged(a *ai.Agent) bool {
	if a == nil {
		return false
	}
	if a.ShieldBase > 0 {
		if a.Shields.Front < a.ShieldBase-0.01 ||
			a.Shields.Rear < a.ShieldBase-0.01 ||
			a.Shields.Port < a.ShieldBase-0.01 ||
			a.Shields.Starboard < a.ShieldBase-0.01 {
			return true
		}
	}
	if a.HullBase > 0 {
		if a.Hull.Front < a.HullBase-0.01 ||
			a.Hull.Rear < a.HullBase-0.01 ||
			a.Hull.Port < a.HullBase-0.01 ||
			a.Hull.Starboard < a.HullBase-0.01 {
			return true
		}
	}
	return false
}

// DockUnitIntoBay physically pulls u inside carrier's Port Docking Bay (leaving combat/physics space).
//   - Repair time is determined strictly by WeightClass (all 2W units share identical repair duration).
//   - Flagship bay: stays docked after repairs complete until manually redeployed.
//   - Battalion Command Ship bay: automatically enters Starboard staggered launch queue once repaired.
func DockUnitIntoBay(m *MatchState, u *Unit, carrier *Unit, isInitialLoad bool) bool {
	if m == nil || u == nil || u.Agent == nil || carrier == nil || carrier.Agent == nil {
		return false
	}
	if u.Agent.IsDestroyed || carrier.Agent.IsDestroyed || u.Agent.IsDocked {
		return false
	}
	if u.Agent.ID == carrier.Agent.ID || u.Agent.IsFlagship {
		return false
	}
	if u.Agent.FactionID != carrier.Agent.FactionID {
		return false
	}

	bay := EnsureCarrierBay(m, u.Agent.FactionID, carrier)
	if bay == nil {
		return false
	}

	a := u.Agent
	a.IsDocked = true
	a.UmbrellaActive = false
	a.Vel = ai.Vec2{}
	a.Intent = ai.AgentIntent{AIState: "DOCKED"}
	u.CurrentBayCarrierID = carrier.Agent.ID
	u.BurstRemaining = 0

	autoRelaunch := m.Config.Ruleset.BattalionBayAutoRelaunch
	if bay.IsFlagship {
		autoRelaunch = m.Config.Ruleset.FlagshipBayAutoRelaunch
	}
	// Initial match-start hangar loads stay parked until explicitly deployed
	if isInitialLoad {
		autoRelaunch = false
	}

	ds := &DockedShip{
		Unit:         u,
		AutoRelaunch: autoRelaunch,
	}

	if !isInitialLoad && isUnitDamaged(a) {
		repairSec := m.Config.Ruleset.RepairTimeForWeight(a.WeightClass)
		totalTicks := int(math.Round(repairSec * TickRateHz))
		if totalTicks < 1 {
			totalTicks = 1
		}
		ds.TotalRepairTicks = totalTicks
		ds.RepairRemainingTicks = totalTicks
		ds.MetalRequired = a.WeightClass * m.Config.Ruleset.RepairMetalPerWeight
		ds.RepairComplete = false
	} else {
		ds.RepairComplete = true
		// If entering a Battalion bay undamaged (e.g. brief pit-stop) with AutoRelaunch, queue immediately
		if autoRelaunch {
			bay.LaunchQueue = append(bay.LaunchQueue, u)
			return true
		}
	}

	bay.Docked = append(bay.Docked, ds)
	return true
}

// StepCarrierBays advances weight-based repairs (consuming faction Metal) and processes
// staggered Starboard Deployment Bay launches across all active carriers at 60Hz.
func StepCarrierBays(m *MatchState) {
	if m == nil {
		return
	}

	launchDelay := m.Config.Ruleset.StaggeredLaunchDelayTicks
	if launchDelay < 1 {
		launchDelay = 18
	}

	for _, faction := range m.Factions {
		if faction == nil {
			continue
		}
		for carrierID, bay := range faction.Bays {
			carrier := m.Units[carrierID]
			if carrier == nil || carrier.Agent == nil || carrier.Agent.IsDestroyed {
				continue
			}

			// 1. Advance docked ship repairs
			stillDocked := bay.Docked[:0]
			for _, ds := range bay.Docked {
				if ds == nil || ds.Unit == nil || ds.Unit.Agent == nil || ds.Unit.Agent.IsDestroyed {
					continue
				}

				if !ds.RepairComplete {
					if ds.RepairRemainingTicks > 0 {
						// Compute exact integer Metal increment due for advancing this tick
						nextDone := ds.TotalRepairTicks - (ds.RepairRemainingTicks - 1)
						expectedPaid := 0
						if ds.TotalRepairTicks > 0 && ds.MetalRequired > 0 {
							expectedPaid = int(math.Ceil(float64(ds.MetalRequired) * (float64(nextDone) / float64(ds.TotalRepairTicks))))
							if expectedPaid > ds.MetalRequired {
								expectedPaid = ds.MetalRequired
							}
						}
						metalDue := expectedPaid - ds.MetalPaid
						if metalDue > 0 {
							if faction.Resources["metal"] < metalDue {
								// Pause repair cleanly until Metal is replenished
								stillDocked = append(stillDocked, ds)
								continue
							}
							faction.Resources["metal"] -= metalDue
							ds.MetalPaid += metalDue
						}
						ds.RepairRemainingTicks--
					}

					if ds.RepairRemainingTicks <= 0 {
						finishDockRepair(ds)
						if ds.AutoRelaunch {
							// Battalion Command Ship: automatically relaunch when repairs finish
							bay.LaunchQueue = append(bay.LaunchQueue, ds.Unit)
							continue
						}
						// Flagship bay: stays docked until manually redeployed by player
					}
				}

				stillDocked = append(stillDocked, ds)
			}
			bay.Docked = stillDocked

			// 2. Process staggered Starboard Deployment Bay launches
			if bay.LaunchDebounceTicks > 0 {
				bay.LaunchDebounceTicks--
			}
			if bay.LaunchDebounceTicks == 0 && len(bay.LaunchQueue) > 0 {
				nextUnit := bay.LaunchQueue[0]
				bay.LaunchQueue = bay.LaunchQueue[1:]
				if nextUnit != nil && nextUnit.Agent != nil && !nextUnit.Agent.IsDestroyed {
					launchUnitFromStarboard(m, carrier, nextUnit)
					bay.LaunchDebounceTicks = launchDelay
				}
			}
		}
	}
}

func finishDockRepair(ds *DockedShip) {
	ds.RepairComplete = true
	ds.RepairRemainingTicks = 0
	a := ds.Unit.Agent
	a.Shields = models.QuadrantStats{
		Front:     a.ShieldBase,
		Rear:      a.ShieldBase,
		Port:      a.ShieldBase,
		Starboard: a.ShieldBase,
	}
	a.Hull = models.QuadrantStats{
		Front:     a.HullBase,
		Rear:      a.HullBase,
		Port:      a.HullBase,
		Starboard: a.HullBase,
	}
	a.IonDisabledTicks = 0
	a.CryoSlowMult = 1.0
	ds.Unit.Thermal = 0
	ds.Unit.ShieldRechargeDelay = 0
	// Refill Aegis Repair nanite cache while in bay
	if a.MaxResourceCache > 0 {
		a.ResourceCache = a.MaxResourceCache
	}
	// Refill finite ammo from port stockpile on full repair
	if a.MaxAmmo > 0 {
		a.CurrentAmmo = a.MaxAmmo
	}
}

func launchUnitFromStarboard(m *MatchState, carrier *Unit, u *Unit) {
	ca := carrier.Agent
	ua := u.Agent

	// Starboard exit vector (+90 deg from carrier heading)
	starboardAng := ca.Angle + math.Pi*0.5
	exitDist := 85.0 + float64(ua.WeightClass)*10.0
	exitX := ca.Pos.X + math.Cos(starboardAng)*exitDist
	exitY := ca.Pos.Y + math.Sin(starboardAng)*exitDist
	exitX = math.Max(60.0, math.Min(m.ArenaWidth-60.0, exitX))
	exitY = math.Max(60.0, math.Min(m.ArenaHeight-60.0, exitY))

	ua.Pos = ai.Vec2{X: exitX, Y: exitY}
	ua.Angle = starboardAng
	ua.Vel = ai.Vec2{
		X: math.Cos(starboardAng) * ua.EffectiveSpeed() * 0.9,
		Y: math.Sin(starboardAng) * ua.EffectiveSpeed() * 0.9,
	}
	ua.IsDocked = false
	ua.DockTargetID = ""
	ua.Intent = ai.AgentIntent{AIState: "LAUNCHED"}
	u.CurrentBayCarrierID = ""
}

// QueueManualDeployUnit moves a ready docked ship from a carrier bay (typically Flagship)
// into its Starboard staggered launch queue.
func QueueManualDeployUnit(m *MatchState, factionID string, carrierID string, unitID string) bool {
	f := m.Factions[factionID]
	if f == nil {
		return false
	}
	bay := f.Bays[carrierID]
	if bay == nil {
		return false
	}
	for i, ds := range bay.Docked {
		if ds != nil && ds.Unit != nil && ds.Unit.Agent.ID == unitID {
			if !ds.RepairComplete {
				return false // Still repairing
			}
			bay.LaunchQueue = append(bay.LaunchQueue, ds.Unit)
			bay.Docked = append(bay.Docked[:i], bay.Docked[i+1:]...)
			return true
		}
	}
	return false
}

// QueueManualDeploySquad queues all RepairComplete docked ships belonging to squadID from the
// faction's Flagship bay (or all bays if carrierID == "") into staggered launch queues.
func QueueManualDeploySquad(m *MatchState, factionID string, squadID int, carrierID string) int {
	f := m.Factions[factionID]
	if f == nil {
		return 0
	}
	deployed := 0
	for cID, bay := range f.Bays {
		if carrierID != "" && cID != carrierID {
			continue
		}
		remaining := bay.Docked[:0]
		for _, ds := range bay.Docked {
			if ds != nil && ds.Unit != nil && ds.Unit.Agent.SquadID == squadID && ds.RepairComplete {
				bay.LaunchQueue = append(bay.LaunchQueue, ds.Unit)
				deployed++
			} else {
				remaining = append(remaining, ds)
			}
		}
		bay.Docked = remaining
	}
	return deployed
}

// QueueManualDeployBattalion launches a Battalion Command Ship (and its docked escorts/squads) from Flagship.
func QueueManualDeployBattalion(m *MatchState, factionID string, battalionID int) int {
	f := m.Factions[factionID]
	if f == nil {
		return 0
	}
	bay := f.Bays[f.FlagshipID]
	if bay == nil {
		return 0
	}
	deployed := 0
	remaining := bay.Docked[:0]
	for _, ds := range bay.Docked {
		if ds != nil && ds.Unit != nil && ds.Unit.Agent.BattalionID == battalionID && ds.RepairComplete {
			bay.LaunchQueue = append(bay.LaunchQueue, ds.Unit)
			deployed++
		} else {
			remaining = append(remaining, ds)
		}
	}
	bay.Docked = remaining
	return deployed
}

// HandleCarrierBayDestruction emergency-ejects any ships still docked inside a destroyed carrier
// (e.g. a Battalion Command Ship) at their current HP/shields so units never leak in memory.
func HandleCarrierBayDestruction(m *MatchState, carrier *Unit) {
	if m == nil || carrier == nil || carrier.Agent == nil {
		return
	}
	f := m.Factions[carrier.Agent.FactionID]
	if f == nil {
		return
	}
	bay, exists := f.Bays[carrier.Agent.ID]
	if !exists || bay == nil {
		return
	}

	eject := func(u *Unit, idx int) {
		if u == nil || u.Agent == nil || u.Agent.IsDestroyed {
			return
		}
		ang := float64(idx) * (math.Pi * 0.4)
		u.Agent.Pos = ai.Vec2{
			X: math.Max(60, math.Min(m.ArenaWidth-60, carrier.Agent.Pos.X+math.Cos(ang)*90.0)),
			Y: math.Max(60, math.Min(m.ArenaHeight-60, carrier.Agent.Pos.Y+math.Sin(ang)*90.0)),
		}
		u.Agent.IsDocked = false
		u.CurrentBayCarrierID = ""
	}

	idx := 0
	for _, ds := range bay.Docked {
		if ds != nil {
			eject(ds.Unit, idx)
			idx++
		}
	}
	for _, u := range bay.LaunchQueue {
		eject(u, idx)
		idx++
	}
	bay.Docked = nil
	bay.LaunchQueue = nil
	delete(f.Bays, carrier.Agent.ID)
}
