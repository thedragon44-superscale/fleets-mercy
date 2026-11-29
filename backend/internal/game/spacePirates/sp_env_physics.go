package spacePirates

import (
	"math"

	"space-tactics-server/internal/game/envphysics"
)

// StepUnitEnvPhysics delegates environmental simulation to the shared envphysics package
// and applies any resulting instant kills, directional damage, or shield drain to a Space Pirates unit.
func StepUnitEnvPhysics(u *Unit, world *WorldState) bool {
	if u == nil || u.IsDestroyed || world == nil || world.Env == nil {
		return false
	}

	st := envphysics.UnitState{
		UnitType:    u.UnitType,
		WeightClass: u.WeightClass,
		Pos:         envphysics.Vec2{X: u.Pos.X, Y: u.Pos.Y},
		Vel:         envphysics.Vec2{X: u.Vel.X, Y: u.Vel.Y},
		Radius:      envphysics.ShipHitboxRadius(u.UnitType, u.WeightClass),
	}
	envphysics.StepUnit(&st, world.Env)

	u.Pos.X = st.Pos.X
	u.Pos.Y = st.Pos.Y
	u.Vel.X = st.Vel.X
	u.Vel.Y = st.Vel.Y
	u.IsStealthed = st.IsStealthed
	u.EnvDragScale = st.DragScale
	u.EnvAccel = Vec2{X: st.Accel.X, Y: st.Accel.Y}

	if st.InstantKill {
		if u.IsBoss {
			// Jackpot Boss is immune to environmental instant-kill (e.g. Gas Giant core) so
			// hazards never wipe the table's Boss Meter for $0 payout; apply heavy shield drain + shove instead.
			const bossHazardDrain = 1500.0
			u.Shields.Front = math.Max(0, u.Shields.Front-bossHazardDrain)
			u.Shields.Rear = math.Max(0, u.Shields.Rear-bossHazardDrain*0.5)
			u.Shields.Port = math.Max(0, u.Shields.Port-bossHazardDrain*0.5)
			u.Shields.Starboard = math.Max(0, u.Shields.Starboard-bossHazardDrain*0.5)
			for _, obj := range world.Env.Objects {
				if obj.ObjectType != "gas_giant" {
					continue
				}
				dx := u.Pos.X - obj.Center.X
				dy := u.Pos.Y - obj.Center.Y
				d := math.Hypot(dx, dy)
				if d < obj.BoundingRadius+80 {
					nx, ny := 1.0, 0.0
					if d > 0.01 {
						nx, ny = dx/d, dy/d
					}
					u.Pos.X = clampFloat(u.Pos.X+nx*60.0, 60, world.ArenaWidth-60)
					u.Pos.Y = clampFloat(u.Pos.Y+ny*60.0, 60, world.ArenaHeight-60)
					break
				}
			}
			return false
		}
		u.IsDestroyed = true
		return true
	}
	if st.ShieldDrain > 0 {
		u.Shields.Front = math.Max(0, u.Shields.Front-st.ShieldDrain)
		u.Shields.Rear = math.Max(0, u.Shields.Rear-st.ShieldDrain*0.5)
		u.Shields.Port = math.Max(0, u.Shields.Port-st.ShieldDrain*0.5)
		u.Shields.Starboard = math.Max(0, u.Shields.Starboard-st.ShieldDrain*0.5)
	}
	if st.DamageAmount > 0 {
		if applyDirectionalDamage(u, Vec2{X: st.DamageSource.X, Y: st.DamageSource.Y}, st.DamageAmount) {
			return true
		}
	}
	return false
}

// ApplyProjectileEnvPhysicsSwept delegates continuous swept solid cover blocking and
// Singularity Rift refraction to envphysics so fast projectiles never tunnel through obstacles.
func ApplyProjectileEnvPhysicsSwept(prevPos Vec2, p *Projectile, world *WorldState) (bool, float64, Vec2) {
	if p == nil || world == nil || world.Env == nil {
		return false, 1.0, Vec2{}
	}
	vel := envphysics.Vec2{X: p.Vel.X, Y: p.Vel.Y}
	blocked, hitT, hitPos := envphysics.StepProjectileSwept(
		envphysics.Vec2{X: prevPos.X, Y: prevPos.Y},
		envphysics.Vec2{X: p.Pos.X, Y: p.Pos.Y},
		&vel,
		&p.RefractedBy,
		world.Env,
	)
	p.Vel.X = vel.X
	p.Vel.Y = vel.Y
	return blocked, hitT, Vec2{X: hitPos.X, Y: hitPos.Y}
}

// ApplyProjectileEnvPhysics delegates solid cover blocking and Singularity Rift refraction to envphysics.
func ApplyProjectileEnvPhysics(p *Projectile, world *WorldState) bool {
	if p == nil || world == nil || world.Env == nil {
		return false
	}
	vel := envphysics.Vec2{X: p.Vel.X, Y: p.Vel.Y}
	blocked := envphysics.StepProjectile(
		envphysics.Vec2{X: p.Pos.X, Y: p.Pos.Y},
		&vel,
		&p.RefractedBy,
		world.Env,
	)
	p.Vel.X = vel.X
	p.Vel.Y = vel.Y
	return blocked
}

func IsUnitStealthed(u *Unit, world *WorldState) bool {
	if u == nil {
		return false
	}
	if world != nil && world.Env != nil && len(world.Env.Objects) > 0 {
		return envphysics.IsStealthedAt(envphysics.Vec2{X: u.Pos.X, Y: u.Pos.Y}, world.Env)
	}
	return u.IsStealthed
}

func CanAcquireTarget(seeker, target *Unit, world *WorldState) bool {
	if seeker == nil || target == nil || target.IsDestroyed {
		return false
	}
	return envphysics.CanAcquireTarget(
		envphysics.Vec2{X: seeker.Pos.X, Y: seeker.Pos.Y},
		envphysics.Vec2{X: target.Pos.X, Y: target.Pos.Y},
		IsUnitStealthed(target, world),
		seeker.ProjectileRange,
	)
}

// ComputeHazardAvoidanceVector computes Space Pirates-scoped hazard evasion for Comets
// and Gas Giant deep zones. Uses a tight clearance buffer around gas_deep (c.Radius + 10)
// so outer-ring resource nodes (skim1/skim2) remain harvestable and contestable while ships
// still steer clear of gas_deep DoT and lethal gas_core (keeping shared envphysics untouched).
func ComputeHazardAvoidanceVector(u *Unit, world *WorldState) (Vec2, bool) {
	if u == nil || world == nil || world.Env == nil {
		return Vec2{}, false
	}
	var steer Vec2
	urgent := false

	for _, obj := range world.Env.Objects {
		if obj.ObjectType == "comet" {
			spd := math.Hypot(obj.Vel.X, obj.Vel.Y)
			if spd > 0.5 {
				relX := u.Pos.X - obj.Center.X
				relY := u.Pos.Y - obj.Center.Y
				fwd := (relX*obj.Vel.X + relY*obj.Vel.Y) / spd
				if fwd > -30 && fwd < 440 {
					perp := (relX*(-obj.Vel.Y) + relY*obj.Vel.X) / spd
					if math.Abs(perp) < 105 {
						side := 1.0
						if perp < 0 {
							side = -1.0
						}
						steer.X += (-obj.Vel.Y / spd) * side * 2.5
						steer.Y += (obj.Vel.X / spd) * side * 2.5
						urgent = true
					}
				}
			}
			continue
		}

		if obj.ObjectType == "gas_giant" {
			dx := u.Pos.X - obj.Center.X
			dy := u.Pos.Y - obj.Center.Y
			dist := math.Hypot(dx, dy)
			for _, c := range obj.Components {
				if c.Kind == "gas_deep" && dist < c.Radius+10.0 && dist > 0.01 {
					steer.X += (dx / dist) * 2.0
					steer.Y += (dy / dist) * 2.0
					urgent = true
					break
				}
			}
			continue
		}
	}

	return steer, urgent
}
