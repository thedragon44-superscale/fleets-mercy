package spacePiratesArena

import (
	"fmt"
	"math"

	SpacePiratesArena "space-tactics-server/internal/generated/SpacePiratesArena"
	"space-tactics-server/internal/models"
)

const (
	cargoPickupRadius  = 52.0
	flankHoldTicks     = 36
	rcsVelocityBlend   = 0.28
	squadLeashRadius   = 210.0
	baseAggroRange     = 360.0
	harvestOrbitOffset = 34.0
)

// HarvestDeliveryCallback is invoked when a harvester delivers cargo to its Corner Base.
type HarvestDeliveryCallback func(seatIdx int8, amount int32, stolen bool, resType SpacePiratesArena.ResourceType, pos Vec2)

// StepAI advances movement, harvesting, cargo pickup/delivery, rally auras, and firing intent for all Arena units.
func StepAI(
	units map[string]*Unit,
	seats *[MaxSeats]Seat,
	world *WorldState,
	detachedObjects map[uint32]bool,
	ruleset models.SPARuleset,
	resources map[string]models.SPAResource,
	currentTick uint64,
	onDelivery HarvestDeliveryCallback,
) {
	// Pre-index Corner Bases & Squad Leaders & Battalion Anchors & Rally Emitters
	var bases [MaxSeats]*Unit
	type squadKey struct {
		seat    int8
		squadID int32
	}
	squadLeaders := make(map[squadKey]*Unit, 16)
	battalionAnchors := make(map[squadKey]*Unit, 8)
	rallySources := make([]*Unit, 0, 12)

	for _, u := range units {
		if u == nil || u.IsDestroyed || u.SeatIndex < 0 || int(u.SeatIndex) >= MaxSeats {
			continue
		}
		if u.IsBase {
			bases[u.SeatIndex] = u
		}
		if u.IsSquadLeader && u.SquadID > 0 {
			squadLeaders[squadKey{seat: u.SeatIndex, squadID: u.SquadID}] = u
		}
		if u.IsCommandShip && !u.IsBase && u.BattalionID > 0 {
			battalionAnchors[squadKey{seat: u.SeatIndex, squadID: u.BattalionID}] = u
		}
		if u.RallyAuraRadius > 0 {
			rallySources = append(rallySources, u)
		}
	}

	// Apply gentle shield-regen / repair rally auras (Aegis Repair, Aegis Wall, Battalion Command Ship, Corner Base)
	if len(rallySources) > 0 {
		for _, src := range rallySources {
			regenPerTick := 0.25
			if src.UnitType == "aegis_repair" {
				regenPerTick = 0.65
			} else if src.IsBase {
				regenPerTick = 0.45
			}
			for _, ally := range units {
				if ally == nil || ally.IsDestroyed || ally.ID == src.ID || ally.SeatIndex != src.SeatIndex || ally.IsBase {
					continue
				}
				if math.Hypot(ally.Pos.X-src.Pos.X, ally.Pos.Y-src.Pos.Y) <= src.RallyAuraRadius {
					ally.Shields.Front = math.Min(ally.ShieldBase, ally.Shields.Front+regenPerTick)
					ally.Shields.Rear = math.Min(ally.ShieldBase, ally.Shields.Rear+regenPerTick)
					ally.Shields.Port = math.Min(ally.ShieldBase, ally.Shields.Port+regenPerTick)
					ally.Shields.Starboard = math.Min(ally.ShieldBase, ally.Shields.Starboard+regenPerTick)
					if src.UnitType == "aegis_repair" {
						ally.Hull.Front = math.Min(ally.HullBase, ally.Hull.Front+0.35)
						ally.Hull.Rear = math.Min(ally.HullBase, ally.Hull.Rear+0.35)
						ally.Hull.Port = math.Min(ally.HullBase, ally.Hull.Port+0.35)
						ally.Hull.Starboard = math.Min(ally.HullBase, ally.Hull.Starboard+0.35)
					}
				}
			}
		}
	}

	// Step each living unit
	for _, u := range units {
		if u == nil || u.IsDestroyed || u.SeatIndex < 0 || int(u.SeatIndex) >= MaxSeats {
			continue
		}
		if u.IsBase {
			stepBaseAI(u, units, world, ruleset, currentTick)
			continue
		}
		if u.IsHarvester {
			stepHarvesterAI(u, bases[u.SeatIndex], world, detachedObjects, ruleset, resources, onDelivery)
			continue
		}
		leader := squadLeaders[squadKey{seat: u.SeatIndex, squadID: u.SquadID}]
		anchor := battalionAnchors[squadKey{seat: u.SeatIndex, squadID: u.BattalionID}]
		stepCombatUnitAI(u, leader, anchor, bases, units, seats, world)
	}
}

func unitEnvSpeedScale(u *Unit, world *WorldState) float64 {
	drag := u.EnvDragScale
	if drag <= 0 {
		drag = 1.0
	}
	cryo := 1.0
	if world != nil {
		cryo = world.CryoSpeedMultiplier(u.Pos, u.SeatIndex)
	}
	scale := drag * cryo
	if scale < 0.25 {
		scale = 0.25
	}
	return scale
}

// ============================================================================
// 1. CORNER COMMAND BASE (UNIFIED SHIELD REGEN + POINT-DEFENSE TURRET)
// ============================================================================

func stepBaseAI(u *Unit, units map[string]*Unit, world *WorldState, ruleset models.SPARuleset, currentTick uint64) {
	u.Vel = Vec2{}
	u.IsFiring = false

	// Unified shield regen after out-of-combat delay
	delayTicks := uint64(math.Round(ruleset.BaseRegenDelaySec * TickRateHz))
	if u.UnifiedVitals && u.UnifiedShield < u.ShieldBase && ruleset.BaseShieldRegenPerSec > 0 {
		if currentTick >= u.LastDamagedTick+delayTicks {
			u.UnifiedShield = math.Min(u.ShieldBase, u.UnifiedShield+ruleset.BaseShieldRegenPerSec/TickRateHz)
		}
	}

	// Find closest hostile within point-defense range
	var target *Unit
	bestDist := u.ProjectileRange
	if bestDist <= 0 {
		bestDist = baseAggroRange
	}
	for _, other := range units {
		if other == nil || other.IsDestroyed || other.SeatIndex == u.SeatIndex || other.IsBase {
			continue
		}
		if other.IsStealthed {
			continue
		}
		d := math.Hypot(other.Pos.X-u.Pos.X, other.Pos.Y-u.Pos.Y)
		if d <= bestDist && world.HasLineOfSight(u.Pos, other.Pos) {
			bestDist = d
			target = other
		}
	}

	if target == nil {
		u.AIState = "HOLD"
		return
	}

	u.AIState = "DEFEND"
	desired := math.Atan2(target.Pos.Y-u.Pos.Y, target.Pos.X-u.Pos.X)
	u.Angle = rotateTowards(u.Angle, desired, math.Max(0.08, u.TurnRate))
	if math.Abs(normalizeAngle(desired-u.Angle)) < 0.25 {
		u.IsFiring = true
	}
}

// ============================================================================
// 2. HARVESTER AI (SCOOP DROPS -> MINE PASSING NODES -> RETURN TO BASE)
// ============================================================================

func stepHarvesterAI(
	u *Unit,
	homeBase *Unit,
	world *WorldState,
	detachedObjects map[uint32]bool,
	ruleset models.SPARuleset,
	resources map[string]models.SPAResource,
	onDelivery HarvestDeliveryCallback,
) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	// Urgent hazard avoidance
	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		desired := math.Atan2(evade.Y, evade.X)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate*1.4)
		moveShip(u, effSpeed*1.1, world)
		return
	}

	// Determine home return coordinates
	homePos := SeatSpawnPoints(world.ArenaWidth, world.ArenaHeight)[u.SeatIndex]
	if homeBase != nil && !homeBase.IsDestroyed {
		homePos = homeBase.Pos
	}
	offloadRadius := ruleset.BaseOffloadRadius
	if offloadRadius <= 0 {
		offloadRadius = 135.0
	}

	// Check shield distress while carrying cargo (>= 25% full -> rush home!)
	shieldRatio := averageShieldRatio(u)
	shouldReturn := u.CargoCapacity > 0 && u.CargoHeld >= u.CargoCapacity
	if !shouldReturn && u.CargoHeld > 0 && u.CargoCapacity > 0 {
		if shieldRatio < 0.25 && float64(u.CargoHeld) >= float64(u.CargoCapacity)*0.25 {
			shouldReturn = true
		}
	}

	if shouldReturn || u.AIState == "RETURN" {
		if u.CargoHeld <= 0 {
			u.AIState = "SEEK"
		} else {
			u.AIState = "RETURN"
			distHome := math.Hypot(homePos.X-u.Pos.X, homePos.Y-u.Pos.Y)
			if distHome <= offloadRadius {
				delivered := u.CargoHeld
				stolen := u.CarryingStolen
				resType := u.ResourceType
				u.CargoHeld = 0
				u.CargoFracAccum = 0
				u.CarryingStolen = false
				u.TargetCargoDropID = 0
				u.AIState = "SEEK"
				if onDelivery != nil && delivered > 0 {
					onDelivery(u.SeatIndex, delivered, stolen, resType, homePos)
				}
				return
			}
			desired := steerAroundSolidObstacles(u, math.Atan2(homePos.Y-u.Pos.Y, homePos.X-u.Pos.X), world)
			u.Angle = rotateTowards(u.Angle, desired, u.TurnRate*1.15)
			moveShip(u, effSpeed*1.08, world)
			return
		}
	}

	// Priority 1: Stealable / dropped Cargo Pod!
	var drop *CargoDrop
	if u.TargetCargoDropID != 0 {
		drop = world.FindCargoDropByID(u.TargetCargoDropID)
		if drop == nil {
			u.TargetCargoDropID = 0
		}
	}
	if drop == nil && u.CargoHeld < u.CargoCapacity {
		drop = world.FindNearestCargoDrop(u.Pos, 950.0)
		if drop != nil {
			u.TargetCargoDropID = drop.ID
		}
	}
	if drop != nil && drop.Amount > 0 && u.CargoHeld < u.CargoCapacity {
		dist := math.Hypot(drop.Pos.X-u.Pos.X, drop.Pos.Y-u.Pos.Y)
		if dist <= cargoPickupRadius {
			space := u.CargoCapacity - u.CargoHeld
			take := drop.Amount
			if take > space {
				take = space
			}
			drop.Amount -= take
			u.CargoHeld += take
			if drop.ResourceType != SpacePiratesArena.ResourceTypeNone {
				u.ResourceType = drop.ResourceType
				u.ResourceKey = drop.ResourceKey
			}
			if drop.OriginalSeatIndex != u.SeatIndex {
				u.CarryingStolen = true
			}
			u.TargetCargoDropID = 0
			if u.CargoHeld >= u.CargoCapacity || float64(u.CargoHeld) >= float64(u.CargoCapacity)*0.55 {
				u.AIState = "RETURN"
			}
			return
		}
		u.AIState = "SCOOP"
		desired := steerAroundSolidObstacles(u, math.Atan2(drop.Pos.Y-u.Pos.Y, drop.Pos.X-u.Pos.X), world)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate*1.1)
		moveShip(u, effSpeed*1.05, world)
		return
	}

	// Priority 2: Drifting celestial resource node compatible with this harvester class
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
		// If we already mined >= 50% cargo and our node wrapped away, return home to bank it!
		if u.CargoHeld > 0 && u.CargoCapacity > 0 && float64(u.CargoHeld) >= float64(u.CargoCapacity)*0.50 {
			u.AIState = "RETURN"
			return
		}
		if node, ok := world.FindNearestResourceNode(u.Pos, u.UnitType); ok {
			targetNode = node
			u.TargetNodeID = node.ID
			u.TargetClusterID = node.ClusterID
		} else if nodeAny, ok := world.FindNearestResourceNode(u.Pos, ""); ok {
			// Fallback to any drifting node at reduced rate if preferred tier hasn't drifted in yet
			targetNode = nodeAny
			u.TargetNodeID = nodeAny.ID
			u.TargetClusterID = nodeAny.ClusterID
		}
	}

	if targetNode == nil {
		// Patrol gently near mid-field awaiting next drifting cluster
		u.AIState = "PATROL"
		cx, cy := world.ArenaWidth*0.5, world.ArenaHeight*0.5
		desired := steerAroundSolidObstacles(u, math.Atan2(cy-u.Pos.Y, cx-u.Pos.X), world)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
		moveShip(u, effSpeed*0.75, world)
		return
	}

	dx := targetNode.Pos.X - u.Pos.X
	dy := targetNode.Pos.Y - u.Pos.Y
	dist := math.Hypot(dx, dy)
	mineRange := targetNode.Radius + harvestOrbitOffset + 22.0

	if dist <= mineRange {
		u.AIState = "HARVEST"
		// Face the node and match its drift smoothly
		desired := math.Atan2(dy, dx)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate*1.2)
		orbitDist := targetNode.Radius + harvestOrbitOffset
		pull := clampFloat((dist-orbitDist)*0.12, -1.2, 1.2)
		nx, ny := 1.0, 0.0
		if dist > 0.01 {
			nx, ny = dx/dist, dy/dist
		}
		u.Vel.X = targetNode.Vel.X + nx*pull + u.EnvAccel.X
		u.Vel.Y = targetNode.Vel.Y + ny*pull + u.EnvAccel.Y
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X, 30, world.ArenaWidth-30)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y, 30, world.ArenaHeight-30)

		// Accumulate integer resource cargo based on resource tier + harvester yield
		ratePerSec := float64(u.HarvestRatePerSec)
		if ratePerSec <= 0 {
			ratePerSec = 30.0
		}
		if resCfg, ok := resources[targetNode.ResourceKey]; ok {
			ratePerSec = (ratePerSec + float64(resCfg.YieldPerSec)) * 0.5
			if resCfg.HarvesterUnitClass != u.UnitType {
				ratePerSec *= 0.65 // Off-specialty node mines slightly slower
			}
			u.ResourceKey = resCfg.ResourceKey
			u.ResourceType = SpacePiratesArena.ResourceType(resCfg.EnumCode)
		} else if targetNode.ResourceType != SpacePiratesArena.ResourceTypeNone {
			u.ResourceType = targetNode.ResourceType
			u.ResourceKey = targetNode.ResourceKey
		}

		u.CargoFracAccum += ratePerSec / TickRateHz
		if u.CargoFracAccum >= 1.0 {
			whole := int32(math.Floor(u.CargoFracAccum))
			u.CargoFracAccum -= float64(whole)
			u.CargoHeld += whole
			if u.CargoHeld >= u.CargoCapacity {
				u.CargoHeld = u.CargoCapacity
				u.AIState = "RETURN"
			}
		}
		return
	}

	// Approach target node
	u.AIState = "APPROACH"
	desired := steerAroundSolidObstacles(u, math.Atan2(dy, dx), world)
	u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
	moveShip(u, effSpeed, world)
}

// ============================================================================
// 3. COMBAT, SQUAD FORMATION & BATTALION AI (PVP / 4-WAY FFA)
// ============================================================================

func stepCombatUnitAI(
	u *Unit,
	squadLeader *Unit,
	battalionAnchor *Unit,
	bases [MaxSeats]*Unit,
	units map[string]*Unit,
	seats *[MaxSeats]Seat,
	world *WorldState,
) {
	u.IsFiring = false
	effSpeed := u.Speed * unitEnvSpeedScale(u, world)

	if evade, urgent := ComputeHazardAvoidanceVector(u, world); urgent {
		u.AIState = "EVADE"
		desired := math.Atan2(evade.Y, evade.X)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate*1.4)
		moveShip(u, effSpeed*1.1, world)
		return
	}

	doctrine := u.Doctrine
	if doctrine == "" {
		doctrine = u.AIBehavior
	}

	// Choose hostile target using doctrine priority
	target := selectHostileTarget(u, doctrine, bases, units, seats, world)

	// Escort Harvesters doctrine: stay close to friendly harvesters when no close threat
	if doctrine == "escort_harvesters" {
		vip := findMostValuableFriendlyHarvester(u, units)
		if vip != nil {
			distVIP := math.Hypot(vip.Pos.X-u.Pos.X, vip.Pos.Y-u.Pos.Y)
			if target == nil || math.Hypot(target.Pos.X-vip.Pos.X, target.Pos.Y-vip.Pos.Y) > 460.0 {
				if distVIP > 130.0 {
					u.AIState = "ESCORT"
					desired := steerAroundSolidObstacles(u, math.Atan2(vip.Pos.Y-u.Pos.Y, vip.Pos.X-u.Pos.X), world)
					u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
					moveShip(u, effSpeed, world)
					return
				}
			}
		}
	}

	// Formation cohesion for wingmen when far from squad leader (or battalion anchor)
	if !u.IsSquadLeader && squadLeader != nil && !squadLeader.IsDestroyed && squadLeader.ID != u.ID {
		formPt := computeFormationSlot(squadLeader, u.Formation, u.SlotOffset)
		distForm := math.Hypot(formPt.X-u.Pos.X, formPt.Y-u.Pos.Y)
		if target == nil || distForm > squadLeashRadius*1.45 {
			u.AIState = "FORM"
			desired := steerAroundSolidObstacles(u, math.Atan2(formPt.Y-u.Pos.Y, formPt.X-u.Pos.X), world)
			u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
			moveShip(u, effSpeed*1.05, world)
			return
		}
	} else if !u.IsCommandShip && battalionAnchor != nil && !battalionAnchor.IsDestroyed && battalionAnchor.ID != u.ID {
		distAnchor := math.Hypot(battalionAnchor.Pos.X-u.Pos.X, battalionAnchor.Pos.Y-u.Pos.Y)
		if target == nil || distAnchor > 340.0 {
			u.AIState = "BATTALION"
			desired := steerAroundSolidObstacles(u, math.Atan2(battalionAnchor.Pos.Y-u.Pos.Y, battalionAnchor.Pos.X-u.Pos.X), world)
			u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
			moveShip(u, effSpeed, world)
			return
		}
	}

	if target == nil {
		// Patrol toward center arena
		u.AIState = "PATROL"
		cx, cy := world.ArenaWidth*0.5, world.ArenaHeight*0.5
		desired := steerAroundSolidObstacles(u, math.Atan2(cy-u.Pos.Y, cx-u.Pos.X), world)
		u.Angle = rotateTowards(u.Angle, desired, u.TurnRate)
		moveShip(u, effSpeed*0.8, world)
		return
	}

	// Combat engagement: approach/standoff/cut-the-pie + line-of-sight lead aiming
	dx := target.Pos.X - u.Pos.X
	dy := target.Pos.Y - u.Pos.Y
	dist := math.Hypot(dx, dy)
	optRange := u.OptimalRange
	if optRange <= 0 {
		optRange = 260.0
	}
	fireRange := u.ProjectileRange
	if fireRange <= 0 {
		fireRange = optRange * 1.25
	}
	hasLOS := world.HasLineOfSight(u.Pos, target.Pos)

	// Lead aim angle
	aimAngle := math.Atan2(dy, dx)
	if u.ProjectileSpeed > 1.0 && dist > 1.0 {
		tFlight := clampFloat(dist/u.ProjectileSpeed, 0, 28)
		lx := target.Pos.X + target.Vel.X*tFlight - u.Pos.X
		ly := target.Pos.Y + target.Vel.Y*tFlight - u.Pos.Y
		aimAngle = math.Atan2(ly, lx)
	}

	if !hasLOS || dist > optRange*1.08 {
		u.AIState = "ENGAGE"
		moveAngle := steerAroundSolidObstacles(u, math.Atan2(dy, dx), world)
		u.Angle = rotateTowards(u.Angle, moveAngle, u.TurnRate*1.1)
		moveShip(u, effSpeed, world)
	} else if dist < optRange*0.65 && !target.IsBase {
		// Standoff kite / strafe
		u.AIState = "KITE"
		u.Angle = rotateTowards(u.Angle, aimAngle, u.TurnRate*1.25)
		strafeDir := 1.0
		if u.FlankSide < 0 {
			strafeDir = -1.0
		}
		backAngle := aimAngle + math.Pi + strafeDir*0.55
		targetVx := math.Cos(backAngle)*effSpeed*0.75 + u.EnvAccel.X
		targetVy := math.Sin(backAngle)*effSpeed*0.75 + u.EnvAccel.Y
		u.Vel.X += (targetVx - u.Vel.X) * rcsVelocityBlend
		u.Vel.Y += (targetVy - u.Vel.Y) * rcsVelocityBlend
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X, 28, world.ArenaWidth-28)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y, 28, world.ArenaHeight-28)
	} else {
		// Optimal firing orbit / strafe
		u.AIState = "FIRE"
		u.Angle = rotateTowards(u.Angle, aimAngle, u.TurnRate*1.3)
		strafeDir := 1.0
		if u.FlankSide < 0 {
			strafeDir = -1.0
		}
		orbitAngle := aimAngle + strafeDir*(math.Pi*0.48)
		targetVx := math.Cos(orbitAngle)*effSpeed*0.68 + u.EnvAccel.X
		targetVy := math.Sin(orbitAngle)*effSpeed*0.68 + u.EnvAccel.Y
		u.Vel.X += (targetVx - u.Vel.X) * rcsVelocityBlend
		u.Vel.Y += (targetVy - u.Vel.Y) * rcsVelocityBlend
		u.Pos.X = clampFloat(u.Pos.X+u.Vel.X, 28, world.ArenaWidth-28)
		u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y, 28, world.ArenaHeight-28)
	}

	if u.CanFire && hasLOS && dist <= fireRange+UnitHitboxRadius(target) {
		if math.Abs(normalizeAngle(aimAngle-u.Angle)) < 0.24 {
			u.IsFiring = true
		}
	}
}

func selectHostileTarget(
	u *Unit,
	doctrine string,
	bases [MaxSeats]*Unit,
	units map[string]*Unit,
	seats *[MaxSeats]Seat,
	world *WorldState,
) *Unit {
	var best *Unit
	bestScore := math.MaxFloat64

	// Check if own Corner Base is under immediate threat
	myBase := bases[u.SeatIndex]

	for _, other := range units {
		if other == nil || other.IsDestroyed || other.SeatIndex == u.SeatIndex || other.SeatIndex < 0 {
			continue
		}
		if other.IsStealthed && math.Hypot(other.Pos.X-u.Pos.X, other.Pos.Y-u.Pos.Y) > 190.0 {
			continue
		}

		d := math.Hypot(other.Pos.X-u.Pos.X, other.Pos.Y-u.Pos.Y)
		score := d

		// Race-to-5000 awareness: prioritize stopping a rival near victory!
		rivalSeat := &seats[other.SeatIndex]
		if rivalSeat.ResourceMax > 0 && float64(rivalSeat.ResourceCurrent) >= float64(rivalSeat.ResourceMax)*0.72 {
			score -= 220.0
		}

		// Urgent defense of own Corner Base
		if myBase != nil && !myBase.IsDestroyed && !other.IsBase {
			dToMyBase := math.Hypot(other.Pos.X-myBase.Pos.X, other.Pos.Y-myBase.Pos.Y)
			if dToMyBase < 420.0 {
				score -= 360.0
			}
		}

		switch doctrine {
		case "raid_harvesters", "harvester_hunter":
			if other.IsHarvester {
				score -= 520.0 + float64(other.CargoHeld)*1.4
			} else if other.IsBase {
				score += 400.0
			}
		case "assault_base":
			if other.IsBase {
				score -= 620.0
			} else if d > 360.0 {
				score += 180.0
			}
		case "escort_harvesters":
			if other.IsBase {
				score += 600.0
			} else if other.IsHarvester {
				score -= 100.0
			}
		case "cryo_support":
			if other.IsHarvester && other.CargoHeld > 0 {
				score -= 320.0
			} else if other.WeightClass <= 2 {
				score -= 140.0
			}
		case "standoff_sniper":
			if other.WeightClass >= 4 || other.IsHarvester {
				score -= 240.0
			}
		default: // skirmish_seek, battalion_anchor
			if other.IsHarvester && other.CargoHeld > 0 {
				score -= 210.0
			}
			if other.IsBase {
				score += 220.0
			}
		}

		if !world.HasLineOfSight(u.Pos, other.Pos) {
			score += 95.0
		}

		if score < bestScore {
			bestScore = score
			best = other
		}
	}

	return best
}

func findMostValuableFriendlyHarvester(u *Unit, units map[string]*Unit) *Unit {
	var best *Unit
	bestScore := -1.0
	for _, ally := range units {
		if ally == nil || ally.IsDestroyed || ally.SeatIndex != u.SeatIndex || !ally.IsHarvester {
			continue
		}
		score := float64(ally.CargoHeld)*2.0 + 100.0 - math.Hypot(ally.Pos.X-u.Pos.X, ally.Pos.Y-u.Pos.Y)*0.08
		if score > bestScore {
			bestScore = score
			best = ally
		}
	}
	return best
}

func computeFormationSlot(leader *Unit, formation string, slotIdx int) Vec2 {
	if slotIdx <= 0 {
		slotIdx = 1
	}
	side := 1.0
	if slotIdx%2 == 0 {
		side = -1.0
	}
	rank := float64((slotIdx + 1) / 2)

	var localX, localY float64
	switch formation {
	case "line":
		localX = 0
		localY = side * rank * 56.0
	case "flank":
		localX = 35.0
		localY = side * rank * 78.0
	case "guard":
		angle := float64(slotIdx) * (2.0 * math.Pi / 5.0)
		localX = math.Cos(angle) * 68.0
		localY = math.Sin(angle) * 68.0
	default: // wedge
		localX = -rank * 48.0
		localY = side * rank * 48.0
	}

	c, s := math.Cos(leader.Angle), math.Sin(leader.Angle)
	return Vec2{
		X: leader.Pos.X + localX*c - localY*s,
		Y: leader.Pos.Y + localX*s + localY*c,
	}
}

func moveShip(u *Unit, effSpeed float64, world *WorldState) {
	targetVx := math.Cos(u.Angle)*effSpeed + u.EnvAccel.X
	targetVy := math.Sin(u.Angle)*effSpeed + u.EnvAccel.Y
	u.Vel.X += (targetVx - u.Vel.X) * rcsVelocityBlend
	u.Vel.Y += (targetVy - u.Vel.Y) * rcsVelocityBlend
	u.Pos.X = clampFloat(u.Pos.X+u.Vel.X, 28, world.ArenaWidth-28)
	u.Pos.Y = clampFloat(u.Pos.Y+u.Vel.Y, 28, world.ArenaHeight-28)
}

func steerAroundSolidObstacles(u *Unit, desiredAngle float64, world *WorldState) float64 {
	if world == nil || world.Env == nil {
		return desiredAngle
	}
	lookAhead := 125.0 + float64(u.WeightClass)*12.0
	probeX := u.Pos.X + math.Cos(desiredAngle)*lookAhead
	probeY := u.Pos.Y + math.Sin(desiredAngle)*lookAhead
	if world.HasLineOfSight(u.Pos, Vec2{X: probeX, Y: probeY}) {
		if u.FlankHoldTicks > 0 {
			u.FlankHoldTicks--
		}
		return desiredAngle
	}

	if u.FlankHoldTicks <= 0 || u.FlankSide == 0 {
		leftAngle := desiredAngle - 0.85
		rightAngle := desiredAngle + 0.85
		leftClear := world.HasLineOfSight(u.Pos, Vec2{
			X: u.Pos.X + math.Cos(leftAngle)*lookAhead,
			Y: u.Pos.Y + math.Sin(leftAngle)*lookAhead,
		})
		rightClear := world.HasLineOfSight(u.Pos, Vec2{
			X: u.Pos.X + math.Cos(rightAngle)*lookAhead,
			Y: u.Pos.Y + math.Sin(rightAngle)*lookAhead,
		})
		if leftClear && !rightClear {
			u.FlankSide = -1
		} else if rightClear && !leftClear {
			u.FlankSide = 1
		} else if u.FlankSide == 0 {
			u.FlankSide = 1
		}
		u.FlankHoldTicks = flankHoldTicks
	} else {
		u.FlankHoldTicks--
	}

	return normalizeAngle(desiredAngle + float64(u.FlankSide)*0.95)
}

func averageShieldRatio(u *Unit) float64 {
	if u.ShieldBase <= 0 {
		return 1.0
	}
	if u.UnifiedVitals {
		return clampFloat(u.UnifiedShield/u.ShieldBase, 0, 1)
	}
	avg := (u.Shields.Front + u.Shields.Rear + u.Shields.Port + u.Shields.Starboard) / 4.0
	return clampFloat(avg/u.ShieldBase, 0, 1)
}

func formatSeatLabel(seatIdx int8) string {
	return fmt.Sprintf("seat-%d", seatIdx)
}
