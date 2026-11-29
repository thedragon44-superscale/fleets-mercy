package ai

import (
	"math"

	"space-tactics-server/internal/game/envphysics"
)

// ComputeHazardAvoidance returns an urgent evasion vector for Comets, Gas Giant Deep/Core,
// Dense Asteroid Belts (for 3W+), and soft arena-edge boundaries, respecting unit hardware immunities.
func ComputeHazardAvoidance(a *Agent, w *WorldContext) (Vec2, bool) {
	if a == nil || w == nil {
		return Vec2{}, false
	}

	var steer Vec2
	urgent := false

	aversion := 1.0
	if a.Config != nil && a.Config.AI.HazardAversion > 0 {
		aversion = a.Config.AI.HazardAversion
	}

	if w.EnvWorld != nil {
		raw, isUrgent := envphysics.ComputeHazardAvoidance(
			envphysics.Vec2{X: a.Pos.X, Y: a.Pos.Y},
			a.WeightClass,
			w.EnvWorld,
		)
		if isUrgent {
			// Respect hardware immunities (e.g. plasma_skimmer nebula immunity, grav_extractor singularity interface)
			steer.X += raw.X * aversion
			steer.Y += raw.Y * aversion
			urgent = true
		}
	}

	// Soft arena boundary avoidance so AI ships never pin themselves into map corners
	edgePad := 110.0 + float64(a.WeightClass)*15.0
	if w.ArenaWidth > edgePad*2 && w.ArenaHeight > edgePad*2 {
		if a.Pos.X < edgePad {
			steer.X += (edgePad - a.Pos.X) / edgePad * 1.5
		} else if a.Pos.X > w.ArenaWidth-edgePad {
			steer.X -= (a.Pos.X - (w.ArenaWidth - edgePad)) / edgePad * 1.5
		}
		if a.Pos.Y < edgePad {
			steer.Y += (edgePad - a.Pos.Y) / edgePad * 1.5
		} else if a.Pos.Y > w.ArenaHeight-edgePad {
			steer.Y -= (a.Pos.Y - (w.ArenaHeight - edgePad)) / edgePad * 1.5
		}
	}

	if steer.LenSq() > 1e-6 && urgent {
		return steer.Norm(), true
	}
	return steer, false
}

// ComputeFormationSlot computes a wingman's heading-relative formation position around leader.
// memberIdx is 0-based among non-leader wingmen; memberCount is total wingmen count.
func ComputeFormationSlot(
	formation string,
	leaderPos Vec2,
	leaderAngle float64,
	leaderWeight int,
	memberIdx int,
	memberCount int,
	sweepPhase float64,
	targetPos *Vec2,
) Vec2 {
	if memberCount <= 0 {
		return leaderPos
	}
	fwd := Vec2{X: math.Cos(leaderAngle), Y: math.Sin(leaderAngle)}
	right := Vec2{X: -fwd.Y, Y: fwd.X}
	spacing := 75.0 + float64(leaderWeight)*14.0

	switch formation {
	case FormationLineAbreast:
		rank := (memberIdx / 2) + 1
		side := 1.0
		if memberIdx%2 == 1 {
			side = -1.0
		}
		return leaderPos.Add(right.Scale(side * float64(rank) * spacing)).Add(fwd.Scale(-12.0))

	case FormationEchelon:
		step := float64(memberIdx + 1)
		return leaderPos.Add(fwd.Scale(-step * spacing * 0.75)).Add(right.Scale(step * spacing * 0.75))

	case FormationBoxGuard:
		ringR := math.Max(110.0, spacing*1.35)
		slotAngle := leaderAngle + (float64(memberIdx)/float64(memberCount))*math.Pi*2.0
		return Vec2{
			X: leaderPos.X + math.Cos(slotAngle)*ringR,
			Y: leaderPos.Y + math.Sin(slotAngle)*ringR,
		}

	case FormationWolfpack:
		center := leaderPos
		orbitR := 185.0
		if targetPos != nil {
			center = *targetPos
			orbitR = 230.0
		}
		phase := sweepPhase + (float64(memberIdx)/float64(memberCount))*math.Pi*2.0
		return Vec2{
			X: center.X + math.Cos(phase)*orbitR,
			Y: center.Y + math.Sin(phase)*orbitR,
		}

	default: // FormationWedge (45-degree arrowhead behind leader)
		rank := (memberIdx / 2) + 1
		side := 1.0
		if memberIdx%2 == 1 {
			side = -1.0
		}
		return leaderPos.
			Add(fwd.Scale(-float64(rank) * spacing * 0.85)).
			Add(right.Scale(side * float64(rank) * spacing * 0.85))
	}
}

// ComputeUmbrellaBunkerSlot places long-range sniper/siege units (e.g. Lancer Corvettes)
// directly behind an Aegis Wall's 180-degree front umbrella shield arc (Iron Anvil synergy).
func ComputeUmbrellaBunkerSlot(wall *Agent, bunkerIdx int, bunkerCount int) Vec2 {
	if wall == nil {
		return Vec2{}
	}
	fwd := Vec2{X: math.Cos(wall.Angle), Y: math.Sin(wall.Angle)}
	right := Vec2{X: -fwd.Y, Y: fwd.X}

	backDist := 95.0
	spread := 52.0
	offsetIdx := float64(bunkerIdx) - float64(bunkerCount-1)*0.5

	return wall.Pos.
		Add(fwd.Scale(-backDist)).
		Add(right.Scale(offsetIdx * spread))
}

// EffectiveWeaponRanges returns (optimalRange, fireRange) for an agent, respecting payload type and target stealth.
func EffectiveWeaponRanges(a *Agent, target *Agent) (float64, float64) {
	optRange := 360.0
	fireRange := 480.0

	if a.Config != nil {
		if a.Config.OptimalRange > 0 {
			optRange = a.Config.OptimalRange
		}
		if a.Config.ProjectileRange > 0 {
			fireRange = a.Config.ProjectileRange
		}
		if a.Config.EffectivePayloadType == "beam_raycast" && a.Config.EffectivePayloadConfig.BeamRange > 0 {
			fireRange = a.Config.EffectivePayloadConfig.BeamRange
			if optRange < fireRange*0.65 {
				optRange = fireRange * 0.80
			}
		}
		if a.Config.AI.PreferredStandoffRatio > 0 && fireRange > 0 {
			standoff := fireRange * a.Config.AI.PreferredStandoffRatio
			if standoff > 80.0 {
				optRange = standoff
			}
		}
	}

	if target != nil && (target.EnvStealthed || target.StealthActive || target.CloakedByJammer) {
		fireRange *= 0.5
		optRange = math.Min(optRange, fireRange*0.85)
	}
	return optRange, fireRange
}

// CanAgentFireNow checks hardware, ammo, ion-disable, and payload armed constraints.
func CanAgentFireNow(a *Agent) bool {
	if a == nil || a.IsDestroyed || a.IsDocked || a.IonDisabledTicks > 0 || a.IsOutOfAmmo() {
		return false
	}
	if a.Config == nil {
		return false
	}
	switch a.Config.EffectivePayloadType {
	case "none", "repair_nanite_beam", "umbrella_shield_emitter", "extraction_beam", "resupply_tether", "graviton_mine":
		return false
	}
	return a.Config.EffectiveDPS > 0
}

// SteerToPoint sets intent to fly smoothly to dst, braking gently inside arriveRadius.
func SteerToPoint(a *Agent, dst Vec2, speedMult float64, arriveRadius float64) {
	if a == nil {
		return
	}
	delta := dst.Sub(a.Pos)
	dist := delta.Len()
	if dist <= arriveRadius {
		a.Intent.DesiredVel = a.Vel.Scale(0.75)
		a.Intent.DesiredAngle = a.Angle
		a.Intent.TurnRateMult = 1.0
		return
	}
	desiredAng := math.Atan2(delta.Y, delta.X)
	spd := a.EffectiveSpeed() * speedMult
	a.Intent.DesiredAngle = desiredAng
	a.Intent.TurnRateMult = 1.0
	a.Intent.DesiredVel = Vec2{
		X: math.Cos(desiredAng) * spd,
		Y: math.Sin(desiredAng) * spd,
	}
}

// SteerEngageWithLOS moves toward or kites around target, flanks solid LOS obstacles,
// and sets WantsFire when clear LOS, weapon range, and nose alignment are satisfied.
func SteerEngageWithLOS(
	a *Agent,
	target *Agent,
	w *WorldContext,
	kiteIfTooClose bool,
	strafeBias float64,
) {
	if a == nil || target == nil || target.IsDestroyed {
		return
	}
	optRange, fireRange := EffectiveWeaponRanges(a, target)
	delta := target.Pos.Sub(a.Pos)
	dist := delta.Len()
	toTarget := math.Atan2(delta.Y, delta.X)
	hasLOS := w.HasLineOfSight(a.Pos, target.Pos)
	effSpeed := a.EffectiveSpeed()

	// Flanking around blocking solid terrain when close enough to engage
	if !hasLOS && dist <= fireRange*1.35 {
		a.Intent.AIState = "FLANK"
		a.Intent.WantsFire = false
		side := a.OrbitDir
		if side == 0 {
			side = 1.0
		}
		flankAngle := toTarget + side*(math.Pi*0.42)
		a.Intent.DesiredAngle = flankAngle
		a.Intent.TurnRateMult = 1.25
		a.Intent.DesiredVel = Vec2{
			X: math.Cos(flankAngle) * effSpeed,
			Y: math.Sin(flankAngle) * effSpeed,
		}
		return
	}

	a.Intent.DesiredAngle = toTarget
	a.Intent.TurnRateMult = 1.0

	if a.IsStationaryBolted {
		a.Intent.DesiredVel = Vec2{}
	} else if dist > optRange*1.05 {
		// Close to optimal range (with optional slight lateral weave)
		moveAng := toTarget + a.OrbitDir*strafeBias*0.25
		a.Intent.DesiredVel = Vec2{
			X: math.Cos(moveAng) * effSpeed,
			Y: math.Sin(moveAng) * effSpeed,
		}
	} else if kiteIfTooClose && dist < optRange*0.72 {
		// Standoff kiting (e.g. Lancer Railgun Corvette): reverse/slide away while keeping nose on target
		awayAng := toTarget + math.Pi + a.OrbitDir*0.3
		a.Intent.DesiredVel = Vec2{
			X: math.Cos(awayAng) * effSpeed * 0.85,
			Y: math.Sin(awayAng) * effSpeed * 0.85,
		}
	} else if strafeBias > 0 {
		// Lateral combat strafe at optimal range
		perpAng := toTarget + a.OrbitDir*(math.Pi*0.5)
		a.Intent.DesiredVel = Vec2{
			X: math.Cos(perpAng) * effSpeed * strafeBias,
			Y: math.Sin(perpAng) * effSpeed * strafeBias,
		}
	} else {
		a.Intent.DesiredVel = a.Vel.Scale(0.82)
	}

	if CanAgentFireNow(a) && dist <= fireRange && hasLOS && AngleDiffAbs(a.Angle, toTarget) < 0.35 {
		a.Intent.WantsFire = true
	}
}

// SteerCutThePie executes Viper Interceptor's signature doctrine: max-speed close into weapon range,
// then semi-circular strafing across the enemy's forward trajectory to box them in.
func SteerCutThePie(a *Agent, target *Agent, w *WorldContext) {
	if a == nil || target == nil || target.IsDestroyed {
		return
	}
	optRange, fireRange := EffectiveWeaponRanges(a, target)
	delta := target.Pos.Sub(a.Pos)
	dist := delta.Len()
	toTarget := math.Atan2(delta.Y, delta.X)
	hasLOS := w.HasLineOfSight(a.Pos, target.Pos)
	effSpeed := a.EffectiveSpeed()

	if !hasLOS && dist <= fireRange*1.3 {
		SteerEngageWithLOS(a, target, w, false, 0.7)
		return
	}

	a.Intent.AIState = "CUT_THE_PIE"
	a.SweepPhase += 0.055 * a.OrbitDir
	if a.OrbitDir == 0 {
		a.SweepPhase += 0.055
	}

	if dist > optRange*1.15 {
		// Intercept point slightly ahead of enemy heading
		leadPos := target.Pos.Add(Vec2{X: math.Cos(target.Angle), Y: math.Sin(target.Angle)}.Scale(80.0))
		SteerToPoint(a, leadPos, 1.05, 30.0)
	} else {
		// Semi-circle strafe sweeping across enemy nose
		pieAngle := target.Angle + math.Sin(a.SweepPhase)*1.15
		pieSlot := Vec2{
			X: target.Pos.X + math.Cos(pieAngle)*math.Max(140.0, optRange*0.75),
			Y: target.Pos.Y + math.Sin(pieAngle)*math.Max(140.0, optRange*0.75),
		}
		moveDir := pieSlot.Sub(a.Pos).Norm()
		a.Intent.DesiredVel = moveDir.Scale(effSpeed)
		a.Intent.DesiredAngle = toTarget
		a.Intent.TurnRateMult = 1.25
	}

	if CanAgentFireNow(a) && dist <= fireRange && hasLOS && AngleDiffAbs(a.Angle, toTarget) < 0.40 {
		a.Intent.WantsFire = true
	}
}

// SteerOrbit circles center at desiredRadius with tangential velocity + radial correction.
func SteerOrbit(a *Agent, center Vec2, desiredRadius float64, speedMult float64, faceCenter bool) {
	if a == nil {
		return
	}
	toCenter := center.Sub(a.Pos)
	dist := toCenter.Len()
	angleToCenter := math.Atan2(toCenter.Y, toCenter.X)

	dir := a.OrbitDir
	if dir == 0 {
		dir = 1.0
	}
	orbitAngle := angleToCenter + dir*(math.Pi*0.5)
	if dist > desiredRadius+80.0 {
		orbitAngle = angleToCenter + dir*(math.Pi*0.22)
	} else if dist < desiredRadius-80.0 {
		orbitAngle = angleToCenter + dir*(math.Pi*0.78)
	}

	effSpeed := a.EffectiveSpeed() * speedMult
	a.Intent.DesiredVel = Vec2{
		X: math.Cos(orbitAngle) * effSpeed,
		Y: math.Sin(orbitAngle) * effSpeed,
	}
	if faceCenter {
		a.Intent.DesiredAngle = angleToCenter
	} else {
		a.Intent.DesiredAngle = orbitAngle
	}
	a.Intent.TurnRateMult = 1.1
}

// SteerMeatshieldBehind positions a fragile support unit (Aegis Repair, Specter Jammer, Supply Tender)
// on the far side of its protected ally opposite the nearest enemy threat vector.
func SteerMeatshieldBehind(a *Agent, ally *Agent, threat *Agent, standoff float64) {
	if a == nil || ally == nil {
		return
	}
	var behindDir Vec2
	if threat != nil && !threat.IsDestroyed {
		behindDir = ally.Pos.Sub(threat.Pos).Norm()
	} else {
		behindDir = Vec2{X: -math.Cos(ally.Angle), Y: -math.Sin(ally.Angle)}
	}
	if behindDir.LenSq() < 1e-6 {
		behindDir = Vec2{X: -1, Y: 0}
	}
	slot := ally.Pos.Add(behindDir.Scale(standoff))
	SteerToPoint(a, slot, 1.0, 24.0)
	// Keep nose oriented toward ally for repair beam / tether visuals
	a.Intent.DesiredAngle = a.Pos.AngleTo(ally.Pos)
}

// SteerInterpose thrusts a heavy protector (Aegis Wall, Command Escort) directly between vip
// and threat while locking its front arc toward the threat vector.
func SteerInterpose(a *Agent, vip *Agent, threat *Agent, standoff float64) {
	if a == nil || vip == nil {
		return
	}
	var guardAngle float64
	if threat != nil && !threat.IsDestroyed {
		guardAngle = vip.Pos.AngleTo(threat.Pos)
	} else {
		guardAngle = vip.Angle
	}
	slot := Vec2{
		X: vip.Pos.X + math.Cos(guardAngle)*standoff,
		Y: vip.Pos.Y + math.Sin(guardAngle)*standoff,
	}
	SteerToPoint(a, slot, 1.05, 20.0)
	// Always lock front facing toward incoming threat (critical for Aegis Wall 180-deg umbrella!)
	a.Intent.DesiredAngle = guardAngle
	a.Intent.TurnRateMult = 1.2
}

// SteerFlee commands immediate max-speed flight directly away from threatPos.
func SteerFlee(a *Agent, threatPos Vec2, speedMult float64) {
	if a == nil {
		return
	}
	away := a.Pos.Sub(threatPos)
	if away.LenSq() < 1e-6 {
		away = Vec2{X: math.Cos(a.Angle), Y: math.Sin(a.Angle)}
	}
	fleeAngle := math.Atan2(away.Y, away.X)
	effSpeed := a.EffectiveSpeed() * speedMult
	a.Intent.DesiredAngle = fleeAngle
	a.Intent.TurnRateMult = 1.4
	a.Intent.DesiredVel = Vec2{
		X: math.Cos(fleeAngle) * effSpeed,
		Y: math.Sin(fleeAngle) * effSpeed,
	}
	a.Intent.WantsFire = false
}

// ApplyFriendlySeparation adds a gentle local repulsion nudge so allied ships in a formation
// remain cleanly spaced without overriding urgent avoidance or stationary bolted turrets.
func ApplyFriendlySeparation(a *Agent, w *WorldContext) {
	if a == nil || w == nil || a.IsStationaryBolted || a.IsDocked || a.IsDestroyed {
		return
	}
	minSpace := 42.0 + float64(a.WeightClass)*8.0
	var push Vec2
	for _, other := range w.Agents {
		if other == nil || other.ID == a.ID || other.IsDestroyed || other.IsDocked || other.FactionID != a.FactionID {
			continue
		}
		sepDist := minSpace + float64(other.WeightClass)*4.0
		delta := a.Pos.Sub(other.Pos)
		dSq := delta.LenSq()
		if dSq > 1e-4 && dSq < sepDist*sepDist {
			d := math.Sqrt(dSq)
			strength := (sepDist - d) / sepDist
			push.X += (delta.X / d) * strength
			push.Y += (delta.Y / d) * strength
		}
	}
	if push.LenSq() > 1e-6 {
		nudge := push.Scale(a.EffectiveSpeed() * 0.45)
		a.Intent.DesiredVel = a.Intent.DesiredVel.Add(nudge)
	}
}
