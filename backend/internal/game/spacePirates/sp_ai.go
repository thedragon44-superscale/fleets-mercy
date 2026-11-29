package spacePirates

import (
	"math"
	"sort"

	"space-tactics-server/internal/game/envphysics"
	"space-tactics-server/internal/models"
)

const (
	escortUnleashedIdleLimitTicks = 25 * TickRateHz // 25s without firing before retreating
	escortUnleashedMaxTicks       = 45 * TickRateHz // 45s hard cap for unleashed/patrol escorts
	selfDefenseWindowTicks        = 4 * TickRateHz  // 4s retaliation memory after taking House fire
	rcsVelocityBlend              = 0.28            // Responsive 2D lateral/reverse RCS thrust blend
	flankHoldDurationTicks        = 36              // 0.6s flank-side commitment so ships clear cover without oscillating
)

// UnitCurrentBountyCents computes the live 1x bounty (in cents) for any House unit.
// Harvesters accumulate CargoValueAccum monotonically per harvest tick so switching resource nodes
// after a cluster wrap never causes retroactive bounty jumps or drops.
func UnitCurrentBountyCents(u *Unit) int64 {
	if !u.IsHarvester || u.FillDurationTicks <= 0 {
		return u.BaseBountyCents
	}
	if u.CargoValueAccum > 0 {
		return u.BaseBountyCents + int64(math.Round(u.CargoValueAccum))
	}
	if u.HarvestTicks <= 0 || u.MaxCargoCents <= u.BaseBountyCents {
		return u.BaseBountyCents
	}
	ratio := math.Min(1.0, float64(u.HarvestTicks)/float64(u.FillDurationTicks))
	return u.BaseBountyCents + int64(math.Round(float64(u.MaxCargoCents-u.BaseBountyCents)*ratio))
}

func unitEnvSpeedScale(u *Unit, world *WorldState) float64 {
	drag := u.EnvDragScale
	if drag <= 0 {
		drag = 1.0
	}
	cryo := 1.0
	if u.IsHouse && world != nil {
		cryo = world.CryoSpeedMultiplier(u.Pos)
	}
	scale := drag * cryo
	if scale < 0.2 {
		scale = 0.2
	}
	return scale
}

// StepAI advances movement, targeting, hazard evasion, and firing intent for all House and Player units.
func StepAI(
	units map[string]*Unit,
	world *WorldState,
	detachedObjects map[uint32]bool,
	bossEscapeTicks uint32,
	resources map[string]models.SPResource,
	currentTick uint64,
) {
	// 1. Update House units (dispatched via Space Pirates data-driven AIBehavior)
	for _, u := range units {
		if u.IsDestroyed || !u.IsHouse {
			continue
		}
		switch u.AIBehavior {
		case "harvester_mine_escape":
			stepHarvesterAI(u, world, detachedObjects, resources)
		case "boss_patrol", "boss_hunter":
			stepBossAI(u, units, world, bossEscapeTicks)
		case "raider_aggressive":
			stepRaiderAI(u, units, world)
		case "escort_cut_pie":
			stepEscortAI(u, units, world)
		default:
			switch {
			case u.IsHarvester:
				stepHarvesterAI(u, world, detachedObjects, resources)
			case u.IsBoss:
				stepBossAI(u, units, world, bossEscapeTicks)
			default:
				stepEscortAI(u, units, world)
			}
		}
	}

	// 2. Update Player fleets independently per seat
	for seatIdx := int8(0); seatIdx < MaxSeats; seatIdx++ {
		stepPlayerSeatAI(seatIdx, units, world, currentTick)
	}
}

// ============================================================================
// 1. HOUSE HARVESTER AI (APPROACH -> HARVEST -> ESCAPE + WRAP DETACH + EVASION)
// ============================================================================

func stepHarvesterAI(u *Unit, world *WorldState, detachedObjects map[uint32]bool, resources map[string]models.SPResource) {
	u.IsFiring = false
	speedScale := unitEnvSpeedScale(u, world)
	effSpeed := u.Speed * speedScale

	// Urgent hazard evasion (Comets, Gas Giant Deep/Core, Dense Belts for 3W+)
	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent && u.AIState != "ESCAPE" {
		u.AIState = "EVADE"
		desired := math.Atan2(evade.Y, evade.X)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate*1.4)
		u.Vel.X = math.Cos(u.Angle)*effSpeed*1.1 + u.EnvAccel.X
		u.Vel.Y = math.Sin(u.Angle)*effSpeed*1.1 + u.EnvAccel.Y
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X, 25, world.ArenaWidth-25)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y, 25, world.ArenaHeight-25)
		return
	}

	// Already escaping: sprint to nearest arena edge and despawn off-screen
	if u.AIState == "ESCAPE" {
		edgeTarget := nearestArenaEdge(u.Pos, world.ArenaWidth, world.ArenaHeight)
		desired := steerAroundSolidObstacles(u, math.Atan2(edgeTarget.Y-u.Pos.Y, edgeTarget.X-u.Pos.X), world)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
		u.Vel.X = math.Cos(u.Angle)*effSpeed*1.15 + u.EnvAccel.X
		u.Vel.Y = math.Sin(u.Angle)*effSpeed*1.15 + u.EnvAccel.Y
		u.Pos.X += u.Vel.X
		u.Pos.Y += u.Vel.Y

		if u.Pos.X < -55 || u.Pos.X > world.ArenaWidth+55 || u.Pos.Y < -55 || u.Pos.Y > world.ArenaHeight+55 {
			u.IsDestroyed = true
		}
		return
	}

	// Check if current target object wrapped/expired or drifted out of bounds
	var targetNode *AsteroidNode
	if u.TargetNodeID != 0 {
		if detachedObjects[u.TargetClusterID] {
			u.TargetClusterID = 0
			u.TargetNodeID = 0
		} else if node, inBounds := world.FindNodeByID(u.TargetNodeID); inBounds {
			targetNode = node
		} else {
			u.TargetClusterID = 0
			u.TargetNodeID = 0
		}
	}

	if targetNode == nil {
		if u.FillDurationTicks > 0 && u.HarvestTicks >= u.FillDurationTicks {
			u.AIState = "ESCAPE"
			return
		}
		if node, ok := world.FindNearestResourceNode(u.Pos, u.UnitType); ok {
			targetNode = node
			u.TargetClusterID = node.ClusterID
			u.TargetNodeID = node.ID
			u.ResourceKey = node.ResourceKey
			u.ResourceType = node.ResourceType

			if res, exists := resources[node.ResourceKey]; exists {
				u.MaxCargoCents = res.MaxCargoBountyCents
			}
		}
	}

	if targetNode == nil {
		u.AIState = "APPROACH"
		cx, cy := world.ArenaWidth/2, world.ArenaHeight/2
		desired := math.Atan2(cy-u.Pos.Y, cx-u.Pos.X)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
		u.Vel.X = math.Cos(u.Angle)*effSpeed + u.EnvAccel.X
		u.Vel.Y = math.Sin(u.Angle)*effSpeed + u.EnvAccel.Y
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X, 25, world.ArenaWidth-25)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y, 25, world.ArenaHeight-25)
		return
	}

	dx := targetNode.Pos.X - u.Pos.X
	dy := targetNode.Pos.Y - u.Pos.Y
	dist := math.Hypot(dx, dy)
	harvestDist := targetNode.Radius + 75.0

	if dist > harvestDist {
		u.AIState = "APPROACH"
		desired := steerAroundSolidObstacles(u, math.Atan2(dy, dx), world)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
		u.Vel.X = math.Cos(u.Angle)*effSpeed + u.EnvAccel.X
		u.Vel.Y = math.Sin(u.Angle)*effSpeed + u.EnvAccel.Y
	} else {
		u.AIState = "HARVEST"
		desired := math.Atan2(dy, dx)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)

		standoff := targetNode.Radius + 52.0
		pull := (dist - standoff) * 0.08
		nx, ny := 0.0, 0.0
		if dist > 0.01 {
			nx, ny = dx/dist, dy/dist
		}
		u.Vel.X = targetNode.Vel.X + nx*pull*speedScale + u.EnvAccel.X
		u.Vel.Y = targetNode.Vel.Y + ny*pull*speedScale + u.EnvAccel.Y

		if u.FillDurationTicks > 0 && u.HarvestTicks < u.FillDurationTicks {
			u.HarvestTicks++
			if u.MaxCargoCents > u.BaseBountyCents {
				u.CargoValueAccum += float64(u.MaxCargoCents-u.BaseBountyCents) / float64(u.FillDurationTicks)
			}
			if u.HarvestTicks >= u.FillDurationTicks {
				u.AIState = "ESCAPE"
				u.TargetClusterID = 0
				u.TargetNodeID = 0
			}
		} else {
			u.HarvestTicks++
		}
	}

	u.Pos.X += u.Vel.X
	u.Pos.Y += u.Vel.Y
}

// ============================================================================
// 2. HOUSE COMBATANTS: ESCORTS ("CUTTING THE PIE") & JACKPOT BOSS
// ============================================================================

func stepHouseEscape(u *Unit, effSpeed float64, units map[string]*Unit, world *WorldState) {
	u.AIState = "ESCAPE"
	u.IsFiring = false
	edgeTarget := nearestArenaEdge(u.Pos, world.ArenaWidth, world.ArenaHeight)
	escapeCourse := steerAroundSolidObstacles(u, math.Atan2(edgeTarget.Y-u.Pos.Y, edgeTarget.X-u.Pos.X), world)

	// Decoupled nose aim & reverse/lateral thrust: armed retreating ships can rotate nose rearward to shoot pursuers
	aiming := false
	if u.CanFire && units != nil {
		if pursuer, _ := findNearestVisiblePlayerUnit(u, u.Pos, units, world); pursuer != nil {
			aiming = aimNoseAndFire(u, pursuer, world)
		}
	}
	if !aiming {
		u.Angle = rotateTowards(u.Angle, escapeCourse, u.TurnRate*1.1)
	}

	applyDecoupledThrust(u, escapeCourse, effSpeed*1.15)
	u.Pos.X += u.Vel.X + u.EnvAccel.X
	u.Pos.Y += u.Vel.Y + u.EnvAccel.Y

	margin := 60.0
	if u.IsBoss {
		margin = 80.0
	}
	if u.Pos.X < -margin || u.Pos.X > world.ArenaWidth+margin || u.Pos.Y < -margin || u.Pos.Y > world.ArenaHeight+margin {
		u.IsDestroyed = true
	}
}

func stepEscortAI(u *Unit, units map[string]*Unit, world *WorldState) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	if u.AIState == "ESCAPE" {
		stepHouseEscape(u, effSpeed, units, world)
		return
	}

	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		evadeCourse := math.Atan2(evade.Y, evade.X)
		aiming := false
		if u.CanFire {
			if threat, _ := findNearestVisiblePlayerUnit(u, u.Pos, units, world); threat != nil {
				aiming = aimNoseAndFire(u, threat, world)
			}
		}
		if !aiming {
			u.Angle = rotateTowards(u.Angle, evadeCourse, u.TurnRate*1.4)
		}
		applyDecoupledThrust(u, evadeCourse, effSpeed*1.1)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 25, world.ArenaWidth-25)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 25, world.ArenaHeight-25)
		return
	}

	var vip *Unit
	if u.BuddyID != "" {
		if cand, ok := units[u.BuddyID]; ok && !cand.IsDestroyed {
			vip = cand
			if vip.AIState == "ESCAPE" {
				u.EscortVIPWasEscaping = true
			}
		} else {
			u.BuddyID = ""
			// If our VIP escaped off-screen, follow it out so we never leak the escort cap
			if u.EscortVIPWasEscaping {
				stepHouseEscape(u, effSpeed, units, world)
				return
			}
		}
	}

	anchor := u.Pos
	if vip != nil {
		anchor = vip.Pos
	}
	threat, threatDist := findNearestVisiblePlayerUnit(u, anchor, units, world)

	if vip != nil {
		u.AIState = "ESCORT"
		u.EscortIdleTicks = 0
		u.EscortUnleashedTicks = 0
		u.SweepPhase += 0.045

		standoff := 110.0
		if vip.IsBoss {
			standoff = 155.0
		}

		baseAngle := vip.Angle
		if threat != nil {
			baseAngle = math.Atan2(threat.Pos.Y-vip.Pos.Y, threat.Pos.X-vip.Pos.X)
		}
		sweepAngle := baseAngle + math.Sin(u.SweepPhase)*0.65

		slotX := vip.Pos.X + math.Cos(sweepAngle)*standoff
		slotY := vip.Pos.Y + math.Sin(sweepAngle)*standoff

		// Decoupled nose aim while strafing smoothly along the VIP escort sweep slot
		aiming := aimNoseAndFire(u, threat, world)
		moveTowardsPointDecoupled(u, Vec2{X: slotX, Y: slotY}, effSpeed, 18.0, !aiming, world)
	} else {
		u.AIState = "SEEK"
		u.EscortUnleashedTicks++
		if threat != nil {
			engageTargetWithLOS(u, threat, threatDist, effSpeed, world)
		} else {
			moveTowardsPointDecoupled(u, Vec2{X: world.ArenaWidth / 2, Y: world.ArenaHeight / 2}, effSpeed*0.7, 120.0, true, world)
		}
		if u.IsFiring {
			u.EscortIdleTicks = 0
		} else {
			u.EscortIdleTicks++
		}
		if u.EscortIdleTicks >= escortUnleashedIdleLimitTicks || u.EscortUnleashedTicks >= escortUnleashedMaxTicks {
			u.AIState = "ESCAPE"
		}
	}

	u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 25, world.ArenaWidth-25)
	u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 25, world.ArenaHeight-25)
}

func stepRaiderAI(u *Unit, units map[string]*Unit, world *WorldState) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	if u.AIState == "ESCAPE" {
		stepHouseEscape(u, effSpeed, units, world)
		return
	}

	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		evadeCourse := math.Atan2(evade.Y, evade.X)
		aiming := false
		if u.CanFire {
			if threat, _ := findNearestVisiblePlayerUnit(u, u.Pos, units, world); threat != nil {
				aiming = aimNoseAndFire(u, threat, world)
			}
		}
		if !aiming {
			u.Angle = rotateTowards(u.Angle, evadeCourse, u.TurnRate*1.4)
		}
		applyDecoupledThrust(u, evadeCourse, effSpeed*1.1)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 25, world.ArenaWidth-25)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 25, world.ArenaHeight-25)
		return
	}

	u.EscortUnleashedTicks++
	threat, threatDist := findNearestVisiblePlayerUnit(u, u.Pos, units, world)
	if threat != nil {
		u.AIState = "RAIDER_HUNT"
		engageTargetWithLOS(u, threat, threatDist, effSpeed, world)
	} else {
		u.AIState = "PATROL"
		moveTowardsPointDecoupled(u, Vec2{X: world.ArenaWidth / 2, Y: world.ArenaHeight / 2}, effSpeed*0.8, 120.0, true, world)
	}
	if u.IsFiring {
		u.EscortIdleTicks = 0
	} else {
		u.EscortIdleTicks++
	}
	if u.EscortIdleTicks >= escortUnleashedIdleLimitTicks || u.EscortUnleashedTicks >= escortUnleashedMaxTicks {
		u.AIState = "ESCAPE"
	}

	u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 25, world.ArenaWidth-25)
	u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 25, world.ArenaHeight-25)
}

func stepBossAI(u *Unit, units map[string]*Unit, world *WorldState, bossEscapeTicks uint32) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	if bossEscapeTicks == 0 {
		stepHouseEscape(u, effSpeed*1.18, units, world)
		return
	}

	nearestPlayer, dist := findNearestVisiblePlayerUnit(u, u.Pos, units, world)

	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		evadeCourse := math.Atan2(evade.Y, evade.X)
		aiming := aimNoseAndFire(u, nearestPlayer, world)
		if !aiming {
			u.Angle = rotateTowards(u.Angle, evadeCourse, u.TurnRate*1.4)
		}
		applyDecoupledThrust(u, evadeCourse, effSpeed)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 60, world.ArenaWidth-60)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 60, world.ArenaHeight-60)
		return
	}

	if u.AIBehavior == "boss_hunter" && nearestPlayer != nil {
		u.AIState = "BOSS_HUNT"
		engageTargetWithLOS(u, nearestPlayer, dist, effSpeed, world)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 60, world.ArenaWidth-60)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 60, world.ArenaHeight-60)
		return
	}

	u.AIState = "BOSS_PATROL"
	u.SweepPhase += 0.008
	patrolX := world.ArenaWidth*0.5 + math.Cos(u.SweepPhase)*(world.ArenaWidth*0.26)
	patrolY := world.ArenaHeight*0.5 + math.Sin(u.SweepPhase*1.5)*(world.ArenaHeight*0.22)

	aiming := aimNoseAndFire(u, nearestPlayer, world)
	moveTowardsPointDecoupled(u, Vec2{X: patrolX, Y: patrolY}, effSpeed, 40.0, !aiming, world)

	u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 60, world.ArenaWidth-60)
	u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 60, world.ArenaHeight-60)
}

// ============================================================================
// 3. PER-SEAT PLAYER FLEET AI (DYNAMIC SQUADS + STEALTH + EVASION + LOS)
// ============================================================================

func stepPlayerSeatAI(seatIdx int8, units map[string]*Unit, world *WorldState, currentTick uint64) {
	seatUnits := make([]*Unit, 0, 16)
	for _, u := range units {
		if !u.IsDestroyed && !u.IsHouse && u.SeatIndex == seatIdx {
			seatUnits = append(seatUnits, u)
		}
	}
	if len(seatUnits) == 0 {
		return
	}

	sort.Slice(seatUnits, func(i, j int) bool {
		if seatUnits[i].WeightClass != seatUnits[j].WeightClass {
			return seatUnits[i].WeightClass > seatUnits[j].WeightClass
		}
		return seatUnits[i].ID < seatUnits[j].ID
	})

	flagships := make([]*Unit, 0, 4)
	for _, u := range seatUnits {
		if u.AIBehavior == "bounty_flagship" || u.WeightClass >= 5 {
			flagships = append(flagships, u)
		}
	}

	leaders := make([]*Unit, 0, 4)
	followers := make([]*Unit, 0, len(seatUnits))

	if len(flagships) >= 2 {
		flagshipSet := make(map[string]bool, len(flagships))
		for i, fs := range flagships {
			fs.IsSquadLeader = true
			fs.SquadID = int32(i + 1)
			fs.BuddyID = ""
			leaders = append(leaders, fs)
			flagshipSet[fs.ID] = true
		}
		rr := 0
		for _, u := range seatUnits {
			if flagshipSet[u.ID] {
				continue
			}
			leader := leaders[rr%len(leaders)]
			u.IsSquadLeader = false
			u.SquadID = leader.SquadID
			u.BuddyID = leader.ID
			followers = append(followers, u)
			rr++
		}
	} else {
		leader := seatUnits[0]
		leader.IsSquadLeader = true
		leader.SquadID = 1
		leader.BuddyID = ""
		leaders = append(leaders, leader)

		for i := 1; i < len(seatUnits); i++ {
			u := seatUnits[i]
			u.IsSquadLeader = false
			u.SquadID = 1
			u.BuddyID = leader.ID
			followers = append(followers, u)
		}
	}

	claimedTargets := make(map[string]bool)
	leaderTargets := make(map[int32]*Unit)

	for _, leader := range leaders {
		objTarget := pickLeaderTarget(leader, units, claimedTargets, world)
		if objTarget != nil {
			claimedTargets[objTarget.ID] = true
			leaderTargets[leader.SquadID] = objTarget
		}
		// Universal retaliation: any leader hit by a House ship immediately fires back at its attacker
		retal := resolveRetaliationTarget(leader, units, world, currentTick)
		activeTarget := objTarget
		isRetaliating := false
		if retal != nil {
			activeTarget = retal
			isRetaliating = true
			if leaderTargets[leader.SquadID] == nil {
				leaderTargets[leader.SquadID] = retal
			}
		}
		stepPlayerLeader(leader, activeTarget, isRetaliating, world)
	}

	for _, f := range followers {
		leader := units[f.BuddyID]
		leaderTarget := leaderTargets[f.SquadID]
		stepPlayerFollower(f, leader, leaderTarget, units, world, currentTick)
	}
}

func resolveRetaliationTarget(u *Unit, units map[string]*Unit, world *WorldState, currentTick uint64) *Unit {
	if u.LastAttackerID == "" {
		return nil
	}
	if currentTick < u.LastAttackedTick || currentTick-u.LastAttackedTick > selfDefenseWindowTicks {
		u.LastAttackerID = ""
		return nil
	}
	attacker, ok := units[u.LastAttackerID]
	if !ok || attacker == nil || attacker.IsDestroyed || !attacker.IsHouse {
		u.LastAttackerID = ""
		return nil
	}
	// Note: Do NOT gate retaliation on CanAcquireTarget — if a House combatant fires from
	// inside a nebula, the Player ship must dive inside 50% stealth lock range to fight back.
	maxRange := math.Max(u.ProjectileRange*1.35, 650.0)
	if math.Hypot(attacker.Pos.X-u.Pos.X, attacker.Pos.Y-u.Pos.Y) > maxRange {
		return nil
	}
	return attacker
}

func pickLeaderTarget(leader *Unit, units map[string]*Unit, claimed map[string]bool, world *WorldState) *Unit {
	var bestUnclaimed, bestFallback *Unit
	bestUnclaimedScore := -1e18
	bestFallbackScore := -1e18

	for _, cand := range units {
		if cand.IsDestroyed || !cand.IsHouse {
			continue
		}
		// Space Pirates Close-to-Flush Stealth Rule:
		// Player AI can still pursue stealthed House targets (e.g. Plasma Skimmers mining inside a Nebula)
		// so they actively close inside 50% lock-on range instead of ignoring or turning away from them.
		// Exposed targets at comparable distance still receive a mild radar-priority preference.
		stealthPenalty := 0.0
		if IsUnitStealthed(cand, world) && !CanAcquireTarget(leader, cand, world) {
			stealthPenalty = 160.0
		}
		dist := math.Hypot(cand.Pos.X-leader.Pos.X, cand.Pos.Y-leader.Pos.Y)
		bounty := float64(UnitCurrentBountyCents(cand))
		score := 0.0

		switch leader.AIBehavior {
		case "bounty_flagship":
			roleBonus := 0.0
			if cand.IsBoss {
				roleBonus = 1500.0
			} else if cand.IsHarvester {
				roleBonus = 600.0
			}
			score = roleBonus + bounty*100.0 - dist*2.5
		case "heavy_bounty_striker":
			tierBonus := 0.0
			if cand.IsBoss {
				tierBonus = 12000.0
			} else if cand.UnitType == "grav_extractor" {
				tierBonus = 4500.0
			} else if cand.UnitType == "plasma_skimmer" {
				tierBonus = 2500.0
			} else if cand.IsHarvester {
				tierBonus = 1200.0
			}
			score = tierBonus + bounty*25.0 - dist*2.2
		case "cryo_support":
			nearbyCount := 0.0
			for _, other := range units {
				if !other.IsDestroyed && other.IsHouse && math.Hypot(other.Pos.X-cand.Pos.X, other.Pos.Y-cand.Pos.Y) < 160 {
					nearbyCount++
				}
			}
			harvBonus := 0.0
			if cand.IsHarvester || cand.IsBoss {
				harvBonus = 400
			}
			score = nearbyCount*350.0 + harvBonus + bounty*5.0 - dist*0.35
		case "escort_interceptor":
			escortBonus := 0.0
			if !cand.IsHarvester && !cand.IsBoss {
				escortBonus = 180
			}
			score = escortBonus + bounty*2.0 - dist
		case "nearest_threat":
			score = -dist
		default: // harvester_hunter: strictly prioritize Harvesters across full widescreen arena unless retaliating
			harvBonus := 0.0
			if cand.IsHarvester {
				harvBonus = 10000.0
			}
			score = harvBonus + bounty*2.0 - dist
		}
		score -= stealthPenalty

		if score > bestFallbackScore {
			bestFallbackScore = score
			bestFallback = cand
		}
		if !claimed[cand.ID] && score > bestUnclaimedScore {
			bestUnclaimedScore = score
			bestUnclaimed = cand
		}
	}

	if bestUnclaimed != nil {
		return bestUnclaimed
	}
	return bestFallback
}

func stepPlayerLeader(u *Unit, target *Unit, isRetaliating bool, world *WorldState) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		evadeCourse := math.Atan2(evade.Y, evade.X)
		aiming := aimNoseAndFire(u, target, world)
		if !aiming {
			u.Angle = rotateTowards(u.Angle, evadeCourse, u.TurnRate*1.4)
		}
		applyDecoupledThrust(u, evadeCourse, effSpeed*1.1)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 30, world.ArenaWidth-30)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 30, world.ArenaHeight-30)
		return
	}

	if target == nil {
		// Patrol inward so ships close within 50% visual range if all remaining targets are stealthed
		u.AIState = "PATROL"
		moveTowardsPointDecoupled(u, Vec2{X: world.ArenaWidth / 2, Y: world.ArenaHeight / 2}, effSpeed*0.75, 160.0, true, world)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 30, world.ArenaWidth-30)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 30, world.ArenaHeight-30)
		return
	}

	if isRetaliating {
		u.AIState = "RETALIATE"
	} else {
		u.AIState = "ENGAGE"
	}
	dist := math.Hypot(target.Pos.X-u.Pos.X, target.Pos.Y-u.Pos.Y)
	engageTargetWithLOS(u, target, dist, effSpeed, world)

	u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 30, world.ArenaWidth-30)
	u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 30, world.ArenaHeight-30)
}

func stepPlayerFollower(u *Unit, leader *Unit, leaderTarget *Unit, units map[string]*Unit, world *WorldState, currentTick uint64) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	// Universal retaliation: ALL player follower classes immediately break off to fight back when hit
	retal := resolveRetaliationTarget(u, units, world, currentTick)

	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		evadeCourse := math.Atan2(evade.Y, evade.X)
		aimTarget := retal
		if aimTarget == nil {
			aimTarget = leaderTarget
		}
		aiming := aimNoseAndFire(u, aimTarget, world)
		if !aiming {
			u.Angle = rotateTowards(u.Angle, evadeCourse, u.TurnRate*1.4)
		}
		applyDecoupledThrust(u, evadeCourse, effSpeed*1.1)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 30, world.ArenaWidth-30)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 30, world.ArenaHeight-30)
		return
	}

	if retal != nil {
		u.AIState = "RETALIATE"
		dRetal := math.Hypot(retal.Pos.X-u.Pos.X, retal.Pos.Y-u.Pos.Y)
		engageTargetWithLOS(u, retal, dRetal, effSpeed, world)
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 30, world.ArenaWidth-30)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 30, world.ArenaHeight-30)
		return
	}

	if leader == nil || leader.IsDestroyed {
		stepPlayerLeader(u, leaderTarget, false, world)
		return
	}

	switch u.AIBehavior {
	case "harvester_hunter":
		// Vipers stay strictly focused on Harvesters when unprovoked (only breaking off on retaliation above).
		// Pursue stealthed Harvesters inward to close inside 50% lock-on range rather than avoiding them.
		var target *Unit
		if leaderTarget != nil && !leaderTarget.IsDestroyed && leaderTarget.IsHarvester {
			target = leaderTarget
		} else {
			target = findNearestVisibleHarvester(u, u.Pos, units, world)
		}
		if target == nil && leaderTarget != nil && !leaderTarget.IsDestroyed {
			target = leaderTarget
		}

		if target != nil {
			u.AIState = "ENGAGE"
			dTarget := math.Hypot(target.Pos.X-u.Pos.X, target.Pos.Y-u.Pos.Y)
			engageTargetWithLOS(u, target, dTarget, effSpeed, world)
			break
		}

		u.AIState = "ESCORT"
		u.SweepPhase += 0.06
		orbitAngle := leader.Angle + math.Sin(u.SweepPhase)*1.2
		slot := Vec2{
			X: leader.Pos.X + math.Cos(orbitAngle)*85.0,
			Y: leader.Pos.Y + math.Sin(orbitAngle)*85.0,
		}
		moveTowardsPointDecoupled(u, slot, effSpeed, 20.0, true, world)

	case "escort_interceptor":
		peelEscort := findNearestHouseEscort(u, leader.Pos, 360.0, units, world)
		if peelEscort == nil {
			peelEscort = findNearestHouseEscort(u, u.Pos, 320.0, units, world)
		}
		target := leaderTarget
		if peelEscort != nil {
			target = peelEscort
		}
		if target != nil && !target.IsDestroyed && u.ProjectileRange > 0 {
			dTarget := math.Hypot(target.Pos.X-u.Pos.X, target.Pos.Y-u.Pos.Y)
			dLeader := math.Hypot(u.Pos.X-leader.Pos.X, u.Pos.Y-leader.Pos.Y)
			effRange := u.ProjectileRange
			if IsUnitStealthed(target, world) {
				effRange *= 0.5
			}
			hasLOS := world.HasLineOfSight(u.Pos, target.Pos)
			shouldIntercept := peelEscort != nil ||
				!hasLOS ||
				dTarget > effRange*0.92 ||
				(u.AIState == "INTERCEPT" && dTarget > effRange*0.72)
			if shouldIntercept && dLeader < 520.0 {
				u.AIState = "INTERCEPT"
				engageTargetWithLOS(u, target, dTarget, effSpeed, world)
				break
			}
		}

		u.AIState = "FORMATION"
		// Forward-flank escort screen ahead-side of the leader so Gunships stay inside firing
		// range and screen incoming threats without yo-yoing behind long-range Flagships.
		refAngle := leader.Angle
		if target != nil && !target.IsDestroyed {
			refAngle = math.Atan2(target.Pos.Y-leader.Pos.Y, target.Pos.X-leader.Pos.X)
		}
		flankSign := 1.0
		if len(u.ID) > 0 && u.ID[len(u.ID)-1]%2 == 1 {
			flankSign = -1.0
		}
		screenAngle := refAngle + flankSign*(math.Pi*0.28)
		slot := Vec2{
			X: leader.Pos.X + math.Cos(screenAngle)*85.0,
			Y: leader.Pos.Y + math.Sin(screenAngle)*85.0,
		}
		aiming := aimNoseAndFire(u, target, world)
		moveTowardsPointDecoupled(u, slot, effSpeed, 20.0, !aiming, world)

	case "cryo_support":
		u.AIState = "CRYO_SUPPORT"
		if leaderTarget != nil && !leaderTarget.IsDestroyed {
			dist := math.Hypot(leaderTarget.Pos.X-u.Pos.X, leaderTarget.Pos.Y-u.Pos.Y)
			engageThreshold := u.ProjectileRange * 1.15
			if engageThreshold <= 0 {
				engageThreshold = 500.0
			}
			if dist > engageThreshold {
				if opp := findOpportunisticInRangeTarget(u, units, world); opp != nil {
					aiming := aimNoseAndFire(u, opp, world)
					moveTowardsPointDecoupled(u, leaderTarget.Pos, effSpeed, u.OptimalRange*0.8, !aiming, world)
					break
				}
			}
			engageTargetWithLOS(u, leaderTarget, dist, effSpeed, world)
		} else {
			opp := findOpportunisticInRangeTarget(u, units, world)
			aiming := aimNoseAndFire(u, opp, world)
			moveTowardsPointDecoupled(u, leader.Pos, effSpeed, 95.0, !aiming, world)
		}

	default: // heavy_bounty_striker, bounty_flagship, nearest_threat
		u.AIState = "FOCUS_FIRE"
		if leaderTarget != nil && !leaderTarget.IsDestroyed {
			dist := math.Hypot(leaderTarget.Pos.X-u.Pos.X, leaderTarget.Pos.Y-u.Pos.Y)
			engageThreshold := u.ProjectileRange * 1.15
			if engageThreshold <= 0 {
				engageThreshold = 500.0
			}
			if dist > engageThreshold {
				if opp := findOpportunisticInRangeTarget(u, units, world); opp != nil {
					aiming := aimNoseAndFire(u, opp, world)
					moveTowardsPointDecoupled(u, leaderTarget.Pos, effSpeed, u.OptimalRange*0.8, !aiming, world)
					break
				}
			}
			engageTargetWithLOS(u, leaderTarget, dist, effSpeed, world)
		} else {
			opp := findOpportunisticInRangeTarget(u, units, world)
			aiming := aimNoseAndFire(u, opp, world)
			moveTowardsPointDecoupled(u, leader.Pos, effSpeed, 110.0, !aiming, world)
		}
	}

	u.Pos.X = clampFloat(u.Pos.X+u.Vel.X+u.EnvAccel.X, 30, world.ArenaWidth-30)
	u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y+u.EnvAccel.Y, 30, world.ArenaHeight-30)
}

// ============================================================================
// 4. SHARED DECOUPLED RCS THRUST, NOSE AIM, LOS FLANKING & TARGET HELPERS
// ============================================================================

// applyDecoupledThrust drives u.Vel along courseAngle independently of u.Angle (nose aim),
// using forward/lateral/reverse RCS thrust scaling so ships can strafe or retreat while firing.
func applyDecoupledThrust(u *Unit, courseAngle float64, maxSpeed float64) {
	align := math.Cos(angleDiffAbs(u.Angle, courseAngle))
	thrustScale := 0.82 + 0.18*((align+1.0)*0.5) // 1.00 forward, 0.91 lateral, 0.82 reverse
	desiredVx := math.Cos(courseAngle) * maxSpeed * thrustScale
	desiredVy := math.Sin(courseAngle) * maxSpeed * thrustScale
	u.Vel.X += (desiredVx - u.Vel.X) * rcsVelocityBlend
	u.Vel.Y += (desiredVy - u.Vel.Y) * rcsVelocityBlend
}

func moveTowardsPointDecoupled(u *Unit, dst Vec2, speed float64, arriveRadius float64, faceCourse bool, world *WorldState) {
	dx := dst.X - u.Pos.X
	dy := dst.Y - u.Pos.Y
	dist := math.Hypot(dx, dy)
	if dist <= arriveRadius {
		u.Vel.X *= 0.82
		u.Vel.Y *= 0.82
		return
	}
	course := steerAroundSolidObstacles(u, math.Atan2(dy, dx), world)
	if faceCourse {
		u.Angle = rotateTowards(u.Angle, course, u.TurnRate)
	}
	applyDecoupledThrust(u, course, speed)
}

// aimNoseAndFire rotates u.Angle cleanly toward the moving-target intercept solution without
// modifying u.Vel, returning true while actively tracking a target within engagement envelope.
func aimNoseAndFire(u *Unit, target *Unit, world *WorldState) bool {
	if target == nil || target.IsDestroyed || !u.CanFire {
		return false
	}
	if !CanAcquireTarget(u, target, world) {
		return false
	}
	dist := math.Hypot(target.Pos.X-u.Pos.X, target.Pos.Y-u.Pos.Y)
	fireRange := u.ProjectileRange
	if fireRange <= 0 {
		fireRange = 450.0
	}
	if IsUnitStealthed(target, world) {
		fireRange *= 0.5
	}
	if dist > fireRange*1.25 {
		return false
	}

	aimAngle, leadPos, interceptDist := computeInterceptAim(u, target)
	u.Angle = rotateTowards(u.Angle, aimAngle, u.TurnRate)
	if !u.IsHouse {
		if _, _, inRift := findCoveringRiftField(target.Pos, world); inRift {
			riftFireRange := riftCloseEngagementRange(u, target) + 28.0
			if dist > riftFireRange {
				return true
			}
		}
	}
	tol := firingToleranceRad(u, target, interceptDist)
	if dist <= fireRange &&
		interceptDist <= fireRange &&
		angleDiffAbs(u.Angle, aimAngle) <= tol &&
		world.HasLineOfSight(u.Pos, target.Pos) &&
		world.HasLineOfSight(u.Pos, leadPos) {
		u.IsFiring = true
	}
	return true
}

func engageTargetWithLOS(u *Unit, target *Unit, dist float64, effSpeed float64, world *WorldState) {
	optRange := u.OptimalRange
	if optRange <= 0 {
		optRange = 360.0
	}
	fireRange := u.ProjectileRange
	if fireRange <= 0 {
		fireRange = optRange * 1.25
	}
	if IsUnitStealthed(target, world) {
		// Must close inside 50% visual/weapon acquisition range to fire on a stealthed target;
		// pull optRange comfortably inside the stealth firing envelope so ships never jitter on the boundary.
		fireRange *= 0.5
		optRange = math.Min(optRange, fireRange*0.78)
	}

	// Option 2A Singularity Rift Assault: when a Player target (e.g. Graviton Extractor) sits inside
	// a refracting rift_field, dive to point-blank and hold paid ammo while outside the close envelope
	// so shots land before the 26 deg refraction lever arm bends them wide.
	riftFireCap := fireRange
	if !u.IsHouse {
		if _, _, inRift := findCoveringRiftField(target.Pos, world); inRift {
			closeRange := riftCloseEngagementRange(u, target)
			optRange = math.Min(optRange, closeRange)
			riftFireCap = math.Min(fireRange, closeRange+28.0)
		}
	}

	hasLOS := world.HasLineOfSight(u.Pos, target.Pos)
	toTarget := math.Atan2(target.Pos.Y-u.Pos.Y, target.Pos.X-u.Pos.X)
	aimAngle, leadPos, interceptDist := computeInterceptAim(u, target)
	hasLeadLOS := hasLOS
	if hasLOS && !math.IsInf(interceptDist, 1) {
		hasLeadLOS = world.HasLineOfSight(u.Pos, leadPos)
	}

	if (!hasLOS || !hasLeadLOS) && dist <= fireRange*1.25 {
		u.AIState = "FLANK"
		u.IsFiring = false
		flankOffset := math.Pi * 0.42
		if dist > optRange {
			// Blend inward while clearing cover so ships close ground around wide clusters/planetoids
			flankOffset = math.Pi * 0.32
		}
		side := pickOpenFlankSide(u, toTarget, flankOffset, world)
		flankCourse := steerAroundSolidObstacles(u, toTarget+side*flankOffset, world)
		// Strafe around obstacle while keeping nose pre-aimed at target
		if !math.IsInf(interceptDist, 1) {
			u.Angle = rotateTowards(u.Angle, aimAngle, u.TurnRate)
		} else {
			u.Angle = rotateTowards(u.Angle, toTarget, u.TurnRate)
		}
		applyDecoupledThrust(u, flankCourse, effSpeed)
		return
	}
	u.FlankHoldTicks = 0

	// Nose tracks intercept lead within firing envelope, or travel course while closing from afar
	if dist <= fireRange*1.25 && !math.IsInf(interceptDist, 1) {
		u.Angle = rotateTowards(u.Angle, aimAngle, u.TurnRate)
	} else {
		closeCourse := steerAroundSolidObstacles(u, toTarget, world)
		u.Angle = rotateTowards(u.Angle, closeCourse, u.TurnRate)
	}

	// Decoupled RCS thrust maintains standoff (forward approach, hold, or reverse thrust if too close)
	if dist > optRange {
		closeCourse := steerAroundSolidObstacles(u, toTarget, world)
		applyDecoupledThrust(u, closeCourse, effSpeed)
	} else if dist < optRange*0.45 {
		retreatCourse := steerAroundSolidObstacles(u, toTarget+math.Pi, world)
		applyDecoupledThrust(u, retreatCourse, effSpeed*0.85)
	} else {
		u.Vel.X *= 0.84
		u.Vel.Y *= 0.84
	}

	tol := firingToleranceRad(u, target, interceptDist)
	if u.CanFire &&
		dist <= riftFireCap &&
		interceptDist <= fireRange &&
		hasLOS &&
		hasLeadLOS &&
		angleDiffAbs(u.Angle, aimAngle) <= tol {
		u.IsFiring = true
	}
}

// computeInterceptAim solves the exact 2D intercept lead angle for a moving target.
// Returns (aimAngle, leadPos, interceptDist). If no intercept is possible (e.g. fleeing faster
// than projectile speed), returns directAngle with +Inf interceptDist so paid ammo isn't wasted.
func computeInterceptAim(shooter, target *Unit) (float64, Vec2, float64) {
	rx := target.Pos.X - shooter.Pos.X
	ry := target.Pos.Y - shooter.Pos.Y
	directDist := math.Hypot(rx, ry)
	directAngle := math.Atan2(ry, rx)

	vp := shooter.ProjectileSpeed
	if vp <= 0 || directDist < 1.0 {
		return directAngle, target.Pos, directDist
	}

	vx, vy := target.Vel.X, target.Vel.Y
	vSq := vx*vx + vy*vy
	if vSq < 1e-6 {
		return directAngle, target.Pos, directDist
	}

	a := vSq - vp*vp
	b := 2.0 * (rx*vx + ry*vy)
	c := rx*rx + ry*ry

	t := -1.0
	if math.Abs(a) < 1e-6 {
		if b < -1e-6 {
			t = -c / b
		}
	} else {
		disc := b*b - 4.0*a*c
		if disc >= 0 {
			sqrtD := math.Sqrt(disc)
			t1 := (-b - sqrtD) / (2.0 * a)
			t2 := (-b + sqrtD) / (2.0 * a)
			if t1 > 0 && t2 > 0 {
				t = math.Min(t1, t2)
			} else if t1 > 0 {
				t = t1
			} else if t2 > 0 {
				t = t2
			}
		}
	}

	if t <= 0 {
		// Target outruns projectile; keep tracking directly but flag unreachable for fire gating
		return directAngle, target.Pos, math.Inf(1)
	}

	// Subtract barrel muzzle travel time so close-range lead doesn't over-lead
	muzzle := shipCollisionRadius(shooter.UnitType, shooter.WeightClass) + 6.0
	t -= muzzle / vp
	if t < 0 {
		t = 0
	}
	if shooter.ProjectileRange > 0 {
		maxT := (shooter.ProjectileRange / vp) * 1.5
		if t > maxT {
			t = maxT
		}
	}

	leadPos := Vec2{
		X: target.Pos.X + vx*t,
		Y: target.Pos.Y + vy*t,
	}
	interceptDist := math.Hypot(leadPos.X-shooter.Pos.X, leadPos.Y-shooter.Pos.Y)
	aimAngle := math.Atan2(leadPos.Y-shooter.Pos.Y, leadPos.X-shooter.Pos.X)
	return aimAngle, leadPos, interceptDist
}

// firingToleranceRad returns a target-angular-width-aware firing cone (tight for paid player ammo,
// slightly looser for House infinite-ammo combatants).
func firingToleranceRad(shooter, target *Unit, dist float64) float64 {
	if math.IsInf(dist, 1) || math.IsNaN(dist) {
		return 0.04
	}
	hitR := shipCollisionRadius(target.UnitType, target.WeightClass)
	if shooter.ProjType == "cryo" && shooter.CryoRadius > 0 {
		hitR += shooter.CryoRadius * 0.35
	}
	angHalf := math.Atan2(hitR*0.9, math.Max(1.0, dist))
	if !shooter.IsHouse {
		minTol, maxTol := 0.04, 0.14
		if shooter.ProjType == "cryo" {
			minTol, maxTol = 0.06, 0.18
		}
		return clampFloat(angHalf, minTol, maxTol)
	}
	return clampFloat(angHalf*1.4, 0.08, 0.22)
}

// steerAroundSolidObstacles checks a forward corridor along desiredAngle for solid rocks/cores
// and deflects smoothly around the clearer tangent side so ships do not grind into obstacles.
func steerAroundSolidObstacles(u *Unit, desiredAngle float64, world *WorldState) float64 {
	if world == nil || world.Env == nil || len(world.Env.Objects) == 0 {
		return desiredAngle
	}

	shipR := shipCollisionRadius(u.UnitType, u.WeightClass)
	lookahead := 95.0 + shipR
	dirX := math.Cos(desiredAngle)
	dirY := math.Sin(desiredAngle)
	segA := envphysics.Vec2{X: u.Pos.X, Y: u.Pos.Y}
	segB := envphysics.Vec2{X: u.Pos.X + dirX*lookahead, Y: u.Pos.Y + dirY*lookahead}

	bestT := 2.0
	var blockCenter Vec2
	blockR := 0.0

	for _, obj := range world.Env.Objects {
		if obj.ObjectType == "gas_giant" || obj.ObjectType == "nebula_field" {
			continue
		}
		if _, ok := envphysics.SegmentCircleHitT(segA, segB, obj.Center, obj.BoundingRadius+shipR+18.0); !ok {
			continue
		}
		for _, c := range obj.Components {
			if !envphysics.IsSolidBlockingComponent(c.Kind) && c.Kind != "rift_core" {
				continue
			}
			clearR := c.Radius + shipR + 14.0
			if hitT, ok := envphysics.SegmentCircleHitT(segA, segB, c.Pos, clearR); ok && hitT < bestT {
				bestT = hitT
				blockCenter = Vec2{X: c.Pos.X, Y: c.Pos.Y}
				blockR = clearR
			}
		}
	}

	if blockR <= 0 {
		return desiredAngle
	}

	// Pick tangent side away from obstacle center relative to desired ray
	relX := blockCenter.X - u.Pos.X
	relY := blockCenter.Y - u.Pos.Y
	cross := dirX*relY - dirY*relX
	side := -1.0
	if cross < 0 {
		side = 1.0
	}
	// Blend stronger deflection the closer the obstacle is
	urgency := 1.0 - clampFloat(bestT, 0, 1)
	deflect := (0.45 + 0.85*urgency) * side
	return desiredAngle + deflect
}

// findCoveringRiftField reports whether targetPos lies inside (or immediately beside)
// an active Singularity Rift projectile refraction bubble.
func findCoveringRiftField(targetPos Vec2, world *WorldState) (Vec2, float64, bool) {
	if world == nil || world.Env == nil {
		return Vec2{}, 0, false
	}
	for _, obj := range world.Env.Objects {
		if obj.Physics.ProjectileBehavior != "refract" || obj.Physics.RefractAngleRad == 0 {
			continue
		}
		refractR := obj.Physics.RepulsionRadius
		fx, fy := obj.Center.X, obj.Center.Y
		for _, c := range obj.Components {
			if c.Kind == "rift_field" {
				refractR = c.Radius
				fx, fy = c.Pos.X, c.Pos.Y
				break
			}
		}
		if refractR > 0 && math.Hypot(targetPos.X-fx, targetPos.Y-fy) <= refractR+24.0 {
			return Vec2{X: fx, Y: fy}, refractR, true
		}
	}
	return Vec2{}, 0, false
}

// riftCloseEngagementRange returns the close-in standoff distance inside a Singularity Rift
// where first-tick straight travel + target hitbox overcomes refraction deflection.
func riftCloseEngagementRange(shooter, target *Unit) float64 {
	if shooter.ProjType == "cryo" {
		return 130.0
	}
	return shipCollisionRadius(shooter.UnitType, shooter.WeightClass) +
		shipCollisionRadius(target.UnitType, target.WeightClass) + 38.0
}

// pickOpenFlankSide evaluates +/-flankOffset candidate flank vectors against arena margins,
// solid obstacle clearance, and velocity-heading continuity, latching the chosen side for
// flankHoldDurationTicks so nose-aimed flanking ships never flip-flop behind cover.
func pickOpenFlankSide(u *Unit, toTarget float64, flankOffset float64, world *WorldState) float64 {
	if world == nil || world.Env == nil {
		return 1.0
	}

	isSideBlocked := func(side float64) bool {
		ang := toTarget + side*flankOffset
		px := u.Pos.X + math.Cos(ang)*90.0
		py := u.Pos.Y + math.Sin(ang)*90.0
		margin := math.Min(math.Min(px, world.ArenaWidth-px), math.Min(py, world.ArenaHeight-py))
		if margin < 65.0 {
			return true
		}
		return !world.HasLineOfSight(u.Pos, Vec2{X: px, Y: py})
	}

	if u.FlankHoldTicks > 0 && u.FlankSide != 0 {
		u.FlankHoldTicks--
		if !isSideBlocked(float64(u.FlankSide)) {
			return float64(u.FlankSide)
		}
	}

	probeDist := 165.0
	velSpd := math.Hypot(u.Vel.X, u.Vel.Y)
	velHeading := math.Atan2(u.Vel.Y, u.Vel.X)

	scoreSide := func(side float64) float64 {
		ang := toTarget + side*flankOffset
		px := u.Pos.X + math.Cos(ang)*probeDist
		py := u.Pos.Y + math.Sin(ang)*probeDist
		score := 0.0
		// Prefer staying comfortably inside arena walls
		margin := math.Min(math.Min(px, world.ArenaWidth-px), math.Min(py, world.ArenaHeight-py))
		if margin < 95.0 {
			score -= (95.0 - margin) * 4.0
		}
		// Prefer clear LOS along both short (90px) and extended (165px) probe rays
		if world.HasLineOfSight(u.Pos, Vec2{X: u.Pos.X + math.Cos(ang)*90.0, Y: u.Pos.Y + math.Sin(ang)*90.0}) {
			score += 80.0
		}
		if world.HasLineOfSight(u.Pos, Vec2{X: px, Y: py}) {
			score += 200.0
		}
		// Continuity bias against actual velocity heading (not nose Angle, which aims at target during FLANK)
		if velSpd > 0.35 {
			score -= angleDiffAbs(velHeading, ang) * 55.0
		} else if u.FlankSide != 0 && side == float64(u.FlankSide) {
			score += 25.0
		}
		return score
	}

	chosen := 1.0
	if scoreSide(-1.0) > scoreSide(1.0) {
		chosen = -1.0
	}
	u.FlankSide = int8(chosen)
	u.FlankHoldTicks = flankHoldDurationTicks
	return chosen
}

// findOpportunisticInRangeTarget returns the highest-value House unit already inside
// clear weapon range (preferring Harvesters/Boss) so followers cruising toward a distant
// leaderTarget can fire on the move via 6-DOF decoupled aim without leaving the squad.
func findOpportunisticInRangeTarget(u *Unit, units map[string]*Unit, world *WorldState) *Unit {
	if !u.CanFire {
		return nil
	}
	baseRange := u.ProjectileRange
	if baseRange <= 0 {
		baseRange = 450.0
	}
	var best *Unit
	bestScore := -1e18
	for _, cand := range units {
		if cand.IsDestroyed || !cand.IsHouse {
			continue
		}
		effRange := baseRange * 0.95
		if IsUnitStealthed(cand, world) {
			effRange = baseRange * 0.5
		}
		d := math.Hypot(cand.Pos.X-u.Pos.X, cand.Pos.Y-u.Pos.Y)
		if d > effRange {
			continue
		}
		if _, _, inRift := findCoveringRiftField(cand.Pos, world); inRift {
			if d > riftCloseEngagementRange(u, cand)+28.0 {
				continue
			}
		}
		if !world.HasLineOfSight(u.Pos, cand.Pos) {
			continue
		}
		score := float64(UnitCurrentBountyCents(cand))*4.0 - d
		if cand.IsHarvester || cand.IsBoss {
			score += 2000.0
		}
		if score > bestScore {
			bestScore = score
			best = cand
		}
	}
	return best
}

func findNearestVisiblePlayerUnit(seeker *Unit, origin Vec2, units map[string]*Unit, world *WorldState) (*Unit, float64) {
	var best *Unit
	bestDist := math.MaxFloat64
	for _, cand := range units {
		if cand.IsDestroyed || cand.IsHouse {
			continue
		}
		if !CanAcquireTarget(seeker, cand, world) {
			continue
		}
		d := math.Hypot(cand.Pos.X-origin.X, cand.Pos.Y-origin.Y)
		if d < bestDist {
			bestDist = d
			best = cand
		}
	}
	return best, bestDist
}

func findNearestVisibleHarvester(seeker *Unit, origin Vec2, units map[string]*Unit, world *WorldState) *Unit {
	var best *Unit
	bestEffDist := math.MaxFloat64
	for _, cand := range units {
		if cand.IsDestroyed || !cand.IsHouse || !cand.IsHarvester {
			continue
		}
		d := math.Hypot(cand.Pos.X-origin.X, cand.Pos.Y-origin.Y)
		effDist := d
		// Prefer exposed harvesters at comparable distance, but still pursue stealthed harvesters inward
		if IsUnitStealthed(cand, world) && !CanAcquireTarget(seeker, cand, world) {
			effDist += 180.0
		}
		if effDist < bestEffDist {
			bestEffDist = effDist
			best = cand
		}
	}
	return best
}

func findNearestHouseEscort(seeker *Unit, origin Vec2, maxRange float64, units map[string]*Unit, world *WorldState) *Unit {
	var best *Unit
	bestEffDist := math.MaxFloat64
	for _, cand := range units {
		if cand.IsDestroyed || !cand.IsHouse || cand.IsHarvester {
			continue
		}
		d := math.Hypot(cand.Pos.X-origin.X, cand.Pos.Y-origin.Y)
		if d >= maxRange {
			continue
		}
		effDist := d
		if IsUnitStealthed(cand, world) && !CanAcquireTarget(seeker, cand, world) {
			effDist += 140.0
		}
		if effDist < bestEffDist {
			bestEffDist = effDist
			best = cand
		}
	}
	return best
}

func nearestArenaEdge(pos Vec2, arenaW, arenaH float64) Vec2 {
	dLeft := pos.X
	dRight := arenaW - pos.X
	dTop := pos.Y
	dBottom := arenaH - pos.Y

	minD := dLeft
	target := Vec2{X: -90, Y: pos.Y}
	if dRight < minD {
		minD = dRight
		target = Vec2{X: arenaW + 90, Y: pos.Y}
	}
	if dTop < minD {
		minD = dTop
		target = Vec2{X: pos.X, Y: -90}
	}
	if dBottom < minD {
		target = Vec2{X: pos.X, Y: arenaH + 90}
	}
	return target
}

func rotateTowards(current, target, maxStep float64) float64 {
	diff := math.Mod(target-current+math.Pi*3, math.Pi*2) - math.Pi
	if math.Abs(diff) <= maxStep {
		return target
	}
	if diff > 0 {
		return current + maxStep
	}
	return current - maxStep
}

func angleDiffAbs(a, b float64) float64 {
	return math.Abs(math.Mod(b-a+math.Pi*3, math.Pi*2) - math.Pi)
}
