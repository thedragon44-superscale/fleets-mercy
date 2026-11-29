package spacePiratesArena

import (
	"math"

	"space-tactics-server/internal/db"
	SpacePiratesArena "space-tactics-server/internal/generated/SpacePiratesArena"
)

// StepAICommanders executes strategic deployment decisions for all AI-controlled seats.
// 100% fair economy: AI commanders spend strictly from seat.ResourceCurrent and respect the 40-ship cap.
func (r *ArenaRoom) stepAICommanders() {
	for i := 0; i < MaxSeats; i++ {
		seat := &r.seats[i]
		if !seat.Occupied || seat.Kind != SpacePiratesArena.SeatKindAI || seat.Eliminated {
			continue
		}
		if r.tick < seat.NextAIDecision || seat.DeployCooldown > 0 {
			continue
		}

		// Reaction cadence by difficulty
		var interval uint64
		switch seat.AIDifficulty {
		case SpacePiratesArena.AIDifficultyRecruit:
			interval = 140 // ~2.3s
		case SpacePiratesArena.AIDifficultyCorsair:
			interval = 50 // ~0.83s
		default: // Tactician
			interval = 85 // ~1.4s
		}
		seat.NextAIDecision = r.tick + interval

		r.decideAIDeploy(int8(i))
	}
}

func (r *ArenaRoom) decideAIDeploy(seatIdx int8) {
	seat := &r.seats[seatIdx]
	activeShips, activeHarvesters := r.countSeatUnits(seatIdx)
	maxShips := r.config.Ruleset.MaxActiveUnitsPerSeat
	if activeShips >= maxShips {
		return
	}

	// Assess tactical situation
	baseUnderAttack := false
	if base := r.units[seat.BaseUnitID]; base != nil && !base.IsDestroyed {
		if r.tick > 0 && r.tick <= base.LastDamagedTick+4*TickRateHz {
			baseUnderAttack = true
		}
	}

	rivalNearVictory := false
	for i := 0; i < MaxSeats; i++ {
		if int8(i) == seatIdx {
			continue
		}
		other := &r.seats[i]
		if other.Occupied && !other.Eliminated && other.ResourceMax > 0 {
			if float64(other.ResourceCurrent) >= float64(other.ResourceMax)*0.68 {
				rivalNearVictory = true
				break
			}
		}
	}

	// Race-to-5000 finish: if AI is >= 82% of goal with active harvesters and safe base, STOP spending to clinch victory!
	if !baseUnderAttack && activeHarvesters >= 2 && seat.ResourceMax > 0 {
		pct := float64(seat.ResourceCurrent) / float64(seat.ResourceMax)
		holdThreshold := 0.86
		if seat.AIDifficulty == SpacePiratesArena.AIDifficultyCorsair {
			holdThreshold = 0.80
		}
		if pct >= holdThreshold {
			return
		}
	}

	// Priority 1: Always maintain a harvester economy (target 2-4 harvesters depending on ship count & difficulty)
	desiredHarvesters := 2
	if seat.AIDifficulty == SpacePiratesArena.AIDifficultyTactician {
		desiredHarvesters = 3
	} else if seat.AIDifficulty == SpacePiratesArena.AIDifficultyCorsair {
		desiredHarvesters = 4
	}
	if activeHarvesters < desiredHarvesters {
		if harvCls := r.pickAffordableHarvester(seatIdx); harvCls != "" {
			if r.deployIndividualUnitLocked(seatIdx, harvCls) {
				return
			}
		}
	}

	// Priority 2: Urgent base defense
	if baseUnderAttack {
		if r.tryDeployAffordableSquad(seatIdx, "escort_harvesters", "skirmish_seek") {
			return
		}
		if combatCls := r.pickAffordableCombatUnit(seatIdx); combatCls != "" {
			r.deployIndividualUnitLocked(seatIdx, combatCls)
		}
		return
	}

	// Priority 3: Rival near 5,000 or stealable Cargo Drop opportunity -> send raiders or siege!
	if rivalNearVictory {
		if len(r.world.CargoDrops) > 0 && activeHarvesters < desiredHarvesters+1 {
			if harvCls := r.pickAffordableHarvester(seatIdx); harvCls != "" && r.deployIndividualUnitLocked(seatIdx, harvCls) {
				return
			}
		}
		if r.tryDeployAffordableBattalion(seatIdx, "siege", "vanguard") {
			return
		}
		if r.tryDeployAffordableSquad(seatIdx, "raid_harvesters", "assault_base") {
			return
		}
	}

	// Priority 4: Battalion push when resource reserve is comfortable (>= 45% of max, unless holding for victory)
	if seat.ResourceMax > 0 && float64(seat.ResourceCurrent) >= float64(seat.ResourceMax)*0.45 && activeShips <= maxShips-6 {
		if r.tryDeployAffordableBattalion(seatIdx, "vanguard", "siege") {
			return
		}
	}

	// Priority 5: Deploy balanced combat/raid/escort squads while keeping a small harvester-replacement reserve
	reserve := int32(110)
	if activeHarvesters >= 2 {
		reserve = 60
	}
	if seat.ResourceCurrent > reserve {
		if activeShips < 8 {
			if r.tryDeployAffordableSquad(seatIdx, "raid_harvesters", "escort_harvesters") {
				return
			}
		} else {
			if r.tryDeployAffordableSquad(seatIdx, "skirmish_seek", "assault_base") {
				return
			}
		}
		// Fallback to affordable individual combat ship if squad too pricey
		if activeShips < 6 {
			if combatCls := r.pickAffordableCombatUnit(seatIdx); combatCls != "" {
				r.deployIndividualUnitLocked(seatIdx, combatCls)
			}
		}
	}
}

func (r *ArenaRoom) pickAffordableHarvester(seatIdx int8) string {
	seat := &r.seats[seatIdx]
	best := ""
	bestCost := int32(math.MaxInt32)

	// Prefer higher-tier harvesters when resource is plentiful
	preferRich := seat.ResourceCurrent >= 500
	if preferRich {
		bestCost = -1
	}

	for _, cls := range seat.Loadout.IndividualUnits {
		cfg, ok := r.config.Units[cls]
		if !ok || !cfg.IsEnabled || !cfg.IsHarvester || cfg.ResourceCost > seat.ResourceCurrent {
			continue
		}
		if preferRich {
			if cfg.ResourceCost > bestCost {
				bestCost = cfg.ResourceCost
				best = cls
			}
		} else {
			if cfg.ResourceCost < bestCost {
				bestCost = cfg.ResourceCost
				best = cls
			}
		}
	}
	return best
}

func (r *ArenaRoom) pickAffordableCombatUnit(seatIdx int8) string {
	seat := &r.seats[seatIdx]
	best := ""
	var bestCost int32 = -1
	for _, cls := range seat.Loadout.IndividualUnits {
		cfg, ok := r.config.Units[cls]
		if !ok || !cfg.IsEnabled || cfg.IsBase || cfg.IsHarvester {
			continue
		}
		if cfg.ResourceCost <= seat.ResourceCurrent && cfg.ResourceCost > bestCost {
			bestCost = cfg.ResourceCost
			best = cls
		}
	}
	return best
}

func (r *ArenaRoom) tryDeployAffordableSquad(seatIdx int8, preferredDoctrine, fallbackDoctrine string) bool {
	seat := &r.seats[seatIdx]
	activeShips, _ := r.countSeatUnits(seatIdx)
	maxShips := r.config.Ruleset.MaxActiveUnitsPerSeat

	pick := func(doc string) int {
		for _, sq := range seat.Loadout.Squads {
			if doc != "" && sq.Doctrine != doc {
				continue
			}
			if activeShips+len(sq.Units) > maxShips {
				continue
			}
			cost, ok := db.ComputeSPASquadCost(sq, r.config.Units, r.config.Ruleset.SquadCostMultiplier)
			if ok && cost <= seat.ResourceCurrent {
				return sq.ID
			}
		}
		return 0
	}

	if id := pick(preferredDoctrine); id > 0 {
		return r.deploySquadLocked(seatIdx, id)
	}
	if id := pick(fallbackDoctrine); id > 0 {
		return r.deploySquadLocked(seatIdx, id)
	}
	if id := pick(""); id > 0 {
		return r.deploySquadLocked(seatIdx, id)
	}
	return false
}

func (r *ArenaRoom) tryDeployAffordableBattalion(seatIdx int8, preferredStance, fallbackStance string) bool {
	seat := &r.seats[seatIdx]
	activeShips, _ := r.countSeatUnits(seatIdx)
	maxShips := r.config.Ruleset.MaxActiveUnitsPerSeat

	pick := func(stance string) int {
		for _, bt := range seat.Loadout.Battalions {
			if stance != "" && bt.Stance != stance {
				continue
			}
			shipCount := len(bt.Units)
			if bt.CommandUnit != "" {
				shipCount++
			}
			if activeShips+shipCount > maxShips {
				continue
			}
			cost, ok := db.ComputeSPABattalionCost(bt, r.config.Units, r.config.Ruleset.BattalionCostMultiplier)
			if ok && cost <= seat.ResourceCurrent {
				return bt.ID
			}
		}
		return 0
	}

	if id := pick(preferredStance); id > 0 {
		return r.deployBattalionLocked(seatIdx, id)
	}
	if id := pick(fallbackStance); id > 0 {
		return r.deployBattalionLocked(seatIdx, id)
	}
	if id := pick(""); id > 0 {
		return r.deployBattalionLocked(seatIdx, id)
	}
	return false
}
