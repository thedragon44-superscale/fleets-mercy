package basicMatch

import (
	"fmt"
	"math"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/game/envphysics"
	"space-tactics-server/internal/models"
)

// HandleUnitWeapon advances per-tick weapon timers, thermal cooling, stealth recovery,
// finite ammo consumption, and payload-specific firing for a single active unit.
func HandleUnitWeapon(m *MatchState, u *Unit) {
	if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.Config == nil {
		return
	}
	a := u.Agent
	cfg := a.Config
	pcfg := cfg.EffectivePayloadConfig

	// 1. Tick status & weapon timers
	if u.Cooldown > 0 {
		u.Cooldown--
	}
	if u.BeamCooldownTicks > 0 {
		u.BeamCooldownTicks--
	}
	if u.BeamActiveTicks > 0 {
		u.BeamActiveTicks--
	}
	if u.MineCooldownTicks > 0 {
		u.MineCooldownTicks--
	}
	if u.ShieldRechargeDelay > 0 {
		u.ShieldRechargeDelay--
	}
	if a.IonDisabledTicks > 0 {
		a.IonDisabledTicks--
	}
	if u.StealthCooldownTicks > 0 {
		u.StealthCooldownTicks--
		if u.StealthCooldownTicks == 0 && cfg.RadarImmunityActive {
			a.StealthActive = true
		}
	}

	// Passive thermal cooling
	if u.Thermal > 0 {
		cool := 0.5
		if cfg.MaxThermalCapacity > 0 {
			cool = math.Max(0.5, cfg.MaxThermalCapacity*0.0025)
		}
		u.Thermal = math.Max(0, u.Thermal-cool)
	}

	// Continue in-progress burst shots cleanly
	if u.BurstRemaining > 0 {
		if u.BurstGapTicks > 0 {
			u.BurstGapTicks--
		} else if a.IonDisabledTicks == 0 && !a.IsOutOfAmmo() {
			launchProjectileFromUnit(m, u)
			u.BurstRemaining--
			u.BurstGapTicks = 4
		} else {
			u.BurstRemaining = 0
		}
	}

	// Check fire intent (AI or manually piloted Flagship)
	wantsFire := a.Intent.WantsFire
	if !wantsFire || a.IonDisabledTicks > 0 || a.IsOutOfAmmo() {
		return
	}

	payloadType := cfg.EffectivePayloadType
	switch payloadType {
	case "none", "repair_nanite_beam", "umbrella_shield_emitter", "extraction_beam", "resupply_tether", "graviton_mine":
		return

	case "beam_raycast":
		if u.BeamActiveTicks > 0 || u.BeamCooldownTicks > 0 || cfg.EffectiveDPS <= 0 {
			return
		}
		startRaycastBeam(m, u)
		return
	}

	if u.Cooldown > 0 || cfg.EffectiveDPS <= 0 {
		return
	}
	if cfg.MaxThermalCapacity > 0 && u.Thermal >= cfg.MaxThermalCapacity {
		return
	}

	// Launch primary shot
	launchProjectileFromUnit(m, u)

	// Queue extra burst shots if configured (e.g., Viper twin laser, Gunship rotary, Torpedo salvo)
	if pcfg.BurstCount > 1 {
		u.BurstRemaining = pcfg.BurstCount - 1
		u.BurstGapTicks = 4
	}

	// Apply weapon cooldown (stretched if unit is inside an enemy Cryo-Flak cloud)
	baseCD := cfg.EffectiveMaxCooldown
	if baseCD <= 0 {
		baseCD = 15
	}
	if a.CryoSlowMult > 0 && a.CryoSlowMult < 0.99 {
		baseCD = int(math.Round(float64(baseCD) * 1.4))
	}
	u.Cooldown = baseCD

	if cfg.MaxThermalCapacity > 0 {
		u.Thermal = math.Min(cfg.MaxThermalCapacity, u.Thermal+math.Max(4.0, cfg.MaxThermalCapacity*0.04))
	}
}

func launchProjectileFromUnit(m *MatchState, u *Unit) {
	a := u.Agent
	cfg := a.Config
	pcfg := cfg.EffectivePayloadConfig
	payloadType := cfg.EffectivePayloadType

	// Consume 1 finite ammo unit if MaxAmmo > 0
	if a.MaxAmmo > 0 {
		if a.CurrentAmmo <= 0 {
			return
		}
		a.CurrentAmmo--
	}

	// Decloak on fire for stealth infiltrators (Phantom Transport)
	if pcfg.DecloakOnFire && a.StealthActive {
		breakUnitStealth(m, u)
	}

	projSpeed := cfg.ProjectileSpeed
	if projSpeed <= 0 {
		projSpeed = 18.0
	}
	projRange := cfg.ProjectileRange
	if projRange <= 0 {
		projRange = 600.0
	}
	life := int(math.Round(projRange / projSpeed))
	if life < 2 {
		life = 2
	}

	shieldMult := pcfg.ShieldMult
	if shieldMult <= 0 {
		shieldMult = 1.0
	}
	hullMult := pcfg.HullMult
	if hullMult <= 0 {
		hullMult = 1.0
	}

	ionTicks := 0
	if payloadType == "ion_pulse" && pcfg.IonDisableSec > 0 {
		ionTicks = int(math.Round(pcfg.IonDisableSec * TickRateHz))
	}

	cryoDurTicks := 0
	if payloadType == "cryo_flak_shell" && pcfg.CloudDurationSec > 0 {
		cryoDurTicks = int(math.Round(pcfg.CloudDurationSec * TickRateHz))
	}

	muzzle := ai.Vec2{
		X: a.Pos.X + math.Cos(a.Angle)*28.0,
		Y: a.Pos.Y + math.Sin(a.Angle)*28.0,
	}
	vel := ai.Vec2{
		X: a.Vel.X*0.25 + math.Cos(a.Angle)*projSpeed,
		Y: a.Vel.Y*0.25 + math.Sin(a.Angle)*projSpeed,
	}

	m.Projectiles = append(m.Projectiles, &Projectile{
		ID:                  m.NextID(),
		FactionID:           a.FactionID,
		ShooterID:           a.ID,
		PayloadType:         payloadType,
		Pos:                 muzzle,
		PrevPos:             a.Pos,
		Vel:                 vel,
		Life:                life,
		Damage:              cfg.EffectiveDPS,
		ShieldMult:          shieldMult,
		HullMult:            hullMult,
		ArmorPierce:         pcfg.ArmorPierce,
		AoERadius:           pcfg.AoERadius,
		IonDisableTicks:     ionTicks,
		CryoCloudRadius:     pcfg.CloudRadius,
		CryoDurationTicks:   cryoDurTicks,
		CryoSlowMult:        pcfg.SlowMult,
		CryoBypassDPS:       pcfg.ShieldBypassDPS,
		InterceptsTorpedoes: pcfg.InterceptsTorpedoes,
		InterceptableByCryo: pcfg.InterceptableByCryo,
	})
}

func startRaycastBeam(m *MatchState, u *Unit) {
	a := u.Agent
	cfg := a.Config
	pcfg := cfg.EffectivePayloadConfig

	if a.MaxAmmo > 0 {
		if a.CurrentAmmo <= 0 {
			return
		}
		a.CurrentAmmo--
	}

	durSec := pcfg.BeamDurationSec
	if durSec <= 0 {
		durSec = 2.5
	}
	cdSec := pcfg.BeamCooldownSec
	if cdSec <= 0 {
		cdSec = 8.0
	}
	beamRange := pcfg.BeamRange
	if beamRange <= 0 {
		beamRange = cfg.ProjectileRange
	}
	if beamRange <= 0 {
		beamRange = 1400.0
	}
	width := pcfg.BeamWidth
	if width <= 0 {
		width = 18.0
	}

	// Battalion Command Ship drops its front shield while firing main capital battery
	if pcfg.DropsFrontShieldOnFire {
		a.Shields.Front = 0
		u.ShieldRechargeDelay = cfg.ShieldRechargeDelayTicks
	}

	durTicks := int(math.Round(durSec * TickRateHz))
	u.BeamActiveTicks = durTicks
	u.BeamCooldownTicks = durTicks + int(math.Round(cdSec*TickRateHz))

	shieldMult := pcfg.ShieldMult
	if shieldMult <= 0 {
		shieldMult = 1.0
	}
	hullMult := pcfg.HullMult
	if hullMult <= 0 {
		hullMult = 1.0
	}

	m.Beams = append(m.Beams, &ActiveBeam{
		ID:             m.NextID(),
		FactionID:      a.FactionID,
		ShooterID:      a.ID,
		Origin:         a.Pos,
		Angle:          a.Angle,
		MaxRange:       beamRange,
		Width:          width,
		DPSPerTick:     cfg.EffectiveDPS / float64(TickRateHz),
		ShieldMult:     shieldMult,
		HullMult:       hullMult,
		ArmorPierce:    pcfg.ArmorPierce,
		Piercing:       pcfg.Piercing,
		RemainingTicks: durTicks,
	})
}

// SpawnVortexMine deploys a proximity spatial vortex mine from a Vortex Minelayer.
func SpawnVortexMine(m *MatchState, u *Unit) bool {
	if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.Config == nil {
		return false
	}
	a := u.Agent
	if u.MineCooldownTicks > 0 || a.IonDisabledTicks > 0 || a.IsOutOfAmmo() {
		return false
	}
	pcfg := a.Config.EffectivePayloadConfig

	// Avoid stacking two friendly mines right on top of each other
	for _, existing := range m.VortexMines {
		if existing != nil && existing.FactionID == a.FactionID && existing.Pos.Dist(a.Pos) < 135.0 {
			return false
		}
	}

	if a.MaxAmmo > 0 {
		a.CurrentAmmo--
	}

	trigR := pcfg.MineTriggerRadius
	if trigR <= 0 {
		trigR = 95.0
	}
	vortexR := pcfg.VortexRadius
	if vortexR <= 0 {
		vortexR = 165.0
	}
	vortexSec := pcfg.VortexDurationSec
	if vortexSec <= 0 {
		vortexSec = 5.0
	}
	pull := pcfg.VortexPullForce
	if pull <= 0 {
		pull = 0.45
	}
	shieldDmg := pcfg.ShieldDamage
	if shieldDmg <= 0 {
		shieldDmg = 65.0
	}

	m.VortexMines = append(m.VortexMines, &VortexMine{
		ID:                   m.NextID(),
		FactionID:            a.FactionID,
		Pos:                  a.Pos,
		TriggerRadius:        trigR,
		VortexRadius:         vortexR,
		PullForce:            pull,
		ShieldDamage:         shieldDmg,
		StripsStealth:        pcfg.StripsStealth,
		ArmDelayTicks:        45, // 0.75s arming delay
		RemainingVortexTicks: int(math.Round(vortexSec * TickRateHz)),
	})

	cd := a.Config.EffectiveMaxCooldown
	if cd < 60 {
		cd = 90
	}
	u.MineCooldownTicks = cd
	return true
}

// StepProjectiles advances all projectiles, checks terrain cover, Cryo torpedo interception,
// exclusive Aegis Wall umbrella interception, and ship impacts/AoE blasts.
func StepProjectiles(m *MatchState) {
	kept := m.Projectiles[:0]

	for _, p := range m.Projectiles {
		p.PrevPos = p.Pos
		p.Pos.X += p.Vel.X
		p.Pos.Y += p.Vel.Y
		p.Life--

		// 1. Universal environment solid cover & Singularity Rift refraction
		if m.EnvWorld != nil {
			vel := envphysics.Vec2{X: p.Vel.X, Y: p.Vel.Y}
			if envphysics.StepProjectile(envphysics.Vec2{X: p.Pos.X, Y: p.Pos.Y}, &vel, &p.RefractedBy, m.EnvWorld) {
				if p.PayloadType == "cryo_flak_shell" {
					spawnCryoCloudFromProjectile(m, p)
				}
				continue
			}
			p.Vel.X = vel.X
			p.Vel.Y = vel.Y
		}

		// 2. Cryo-Flak cloud interception of incoming enemy torpedoes
		if p.InterceptableByCryo && isInterceptedByCryoCloud(m, p) {
			continue
		}

		// 3. Exclusive Aegis Wall Umbrella Shield interception (Step 3.2 hook)
		if m.UmbrellaInterceptFn != nil {
			if blocked, hitPos := m.UmbrellaInterceptFn(p.FactionID, p.PrevPos, p.Pos, p.Damage*p.ShieldMult); blocked {
				if p.PayloadType == "cryo_flak_shell" {
					p.Pos = hitPos
					spawnCryoCloudFromProjectile(m, p)
				}
				continue
			}
		}

		// 4. Direct ship hitbox checks
		hit := false
		impactAngle := math.Atan2(p.Vel.Y, p.Vel.X) + math.Pi
		for _, u := range m.Units {
			if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.FactionID == p.FactionID {
				continue
			}
			hitR := envphysics.ShipHitboxRadius(u.Agent.UnitClass, u.Agent.WeightClass) + 8.0
			if pointToSegmentDistSq(u.Agent.Pos, p.PrevPos, p.Pos) <= hitR*hitR {
				hit = true
				resolveProjectileImpact(m, p, u, impactAngle)
				break
			}
		}

		if hit {
			continue
		}
		if p.Life <= 0 {
			// Cryo-Flak airbursts into a lingering cryo cloud at end of range
			if p.PayloadType == "cryo_flak_shell" {
				spawnCryoCloudFromProjectile(m, p)
			}
			continue
		}
		kept = append(kept, p)
	}
	m.Projectiles = kept
}

func resolveProjectileImpact(m *MatchState, p *Projectile, primaryTarget *Unit, impactAngle float64) {
	// Cryo-Flak shell detonates into lingering Cryo Gas Cloud
	if p.PayloadType == "cryo_flak_shell" {
		spawnCryoCloudFromProjectile(m, p)
		ApplyQuadrantDamage(m, primaryTarget, p.Damage*0.5, p.ShieldMult, p.HullMult, p.ArmorPierce, impactAngle, p.FactionID, p.ShooterID)
		return
	}

	// Explosive Torpedo AoE splash damage
	if p.PayloadType == "torpedo_explosive" && p.AoERadius > 0 {
		for _, u := range m.Units {
			if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.FactionID == p.FactionID {
				continue
			}
			d := p.Pos.Dist(u.Agent.Pos)
			if d <= p.AoERadius {
				falloff := 1.0
				if u != primaryTarget {
					falloff = math.Max(0.35, 1.0-(d/p.AoERadius)*0.65)
				}
				ang := u.Agent.Pos.AngleTo(p.Pos)
				ApplyQuadrantDamage(m, u, p.Damage*falloff, p.ShieldMult, p.HullMult, p.ArmorPierce, ang, p.FactionID, p.ShooterID)
			}
		}
		return
	}

	// Standard direct impact (kinetic, rotary, railgun, ion, sabotage, artillery)
	ApplyQuadrantDamage(m, primaryTarget, p.Damage, p.ShieldMult, p.HullMult, p.ArmorPierce, impactAngle, p.FactionID, p.ShooterID)
	if p.IonDisableTicks > 0 && !primaryTarget.Agent.IsDestroyed {
		if p.IonDisableTicks > primaryTarget.Agent.IonDisabledTicks {
			primaryTarget.Agent.IonDisabledTicks = p.IonDisableTicks
		}
		primaryTarget.ShieldRechargeDelay = p.IonDisableTicks
	}
}

func spawnCryoCloudFromProjectile(m *MatchState, p *Projectile) {
	r := p.CryoCloudRadius
	if r <= 0 {
		r = 75.0
	}
	dur := p.CryoDurationTicks
	if dur <= 0 {
		dur = 10 * TickRateHz
	}
	slow := p.CryoSlowMult
	if slow <= 0 {
		slow = 0.55
	}
	m.CryoClouds = append(m.CryoClouds, &CryoCloud{
		ID:                  m.NextID(),
		FactionID:           p.FactionID,
		Pos:                 p.Pos,
		Radius:              r,
		RemainingTicks:      dur,
		SlowMult:            slow,
		BypassDPSPerTick:    p.CryoBypassDPS / float64(TickRateHz),
		InterceptsTorpedoes: p.InterceptsTorpedoes,
	})
}

func isInterceptedByCryoCloud(m *MatchState, p *Projectile) bool {
	for _, c := range m.CryoClouds {
		if c != nil && c.InterceptsTorpedoes && c.FactionID != p.FactionID {
			if p.Pos.Dist(c.Pos) <= c.Radius {
				return true
			}
		}
	}
	return false
}

// StepBeams updates active continuous raycast beams (Flagship Piercing Core Beam / Battalion Beam),
// clipping against solid environmental cover and the exclusive Aegis Wall Umbrella Shield.
func StepBeams(m *MatchState) {
	kept := m.Beams[:0]

	for _, b := range m.Beams {
		b.RemainingTicks--
		if b.RemainingTicks <= 0 {
			continue
		}
		shooter := m.Units[b.ShooterID]
		if shooter == nil || shooter.Agent == nil || shooter.Agent.IsDestroyed || shooter.Agent.IsDocked {
			continue
		}

		b.Origin = shooter.Agent.Pos
		b.Angle = shooter.Agent.Angle
		dir := ai.Vec2{X: math.Cos(b.Angle), Y: math.Sin(b.Angle)}
		b.EndPos = b.Origin.Add(dir.Scale(b.MaxRange))

		// Clip ray against exclusive Aegis Wall Umbrella Shield
		if m.UmbrellaInterceptFn != nil {
			if blocked, hitPos := m.UmbrellaInterceptFn(b.FactionID, b.Origin, b.EndPos, b.DPSPerTick*b.ShieldMult); blocked {
				b.EndPos = hitPos
			}
		}

		// Clip ray against solid blocking terrain
		if m.EnvWorld != nil {
			b.EndPos = clipRayToSolidTerrain(b.Origin, b.EndPos, m.EnvWorld)
		}

		// Apply continuous damage to enemy units intersecting the beam corridor
		var closestTarget *Unit
		closestDistSq := math.MaxFloat64
		impactAngle := b.Angle + math.Pi

		for _, u := range m.Units {
			if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.FactionID == b.FactionID {
				continue
			}
			hitR := envphysics.ShipHitboxRadius(u.Agent.UnitClass, u.Agent.WeightClass) + b.Width*0.5
			if pointToSegmentDistSq(u.Agent.Pos, b.Origin, b.EndPos) <= hitR*hitR {
				if b.Piercing {
					ApplyQuadrantDamage(m, u, b.DPSPerTick, b.ShieldMult, b.HullMult, b.ArmorPierce, impactAngle, b.FactionID, b.ShooterID)
				} else {
					dSq := b.Origin.Sub(u.Agent.Pos).LenSq()
					if dSq < closestDistSq {
						closestDistSq = dSq
						closestTarget = u
					}
				}
			}
		}
		if !b.Piercing && closestTarget != nil {
			b.EndPos = closestTarget.Agent.Pos
			ApplyQuadrantDamage(m, closestTarget, b.DPSPerTick, b.ShieldMult, b.HullMult, b.ArmorPierce, impactAngle, b.FactionID, b.ShooterID)
		}

		kept = append(kept, b)
	}
	m.Beams = kept
}

// StepCryoClouds applies slow multipliers and shield-bypass hull DoT inside active cryo clouds.
func StepCryoClouds(m *MatchState) {
	// Reset cryo slow before evaluating active clouds this tick
	for _, u := range m.Units {
		if u != nil && u.Agent != nil {
			u.Agent.CryoSlowMult = 1.0
		}
	}

	kept := m.CryoClouds[:0]
	for _, c := range m.CryoClouds {
		c.RemainingTicks--
		if c.RemainingTicks <= 0 {
			continue
		}
		for _, u := range m.Units {
			if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.FactionID == c.FactionID {
				continue
			}
			if u.Agent.Pos.Dist(c.Pos) <= c.Radius {
				if c.SlowMult < u.Agent.CryoSlowMult {
					u.Agent.CryoSlowMult = c.SlowMult
				}
				if c.BypassDPSPerTick > 0 {
					// Cryo gas bypasses shields for direct hull erosion (melts 1W swarms)
					applyShieldBypassHullDamage(m, u, c.BypassDPSPerTick, c.FactionID)
				}
			}
		}
		kept = append(kept, c)
	}
	m.CryoClouds = kept
}

// StepVortexMines handles proximity triggering, 5s graviton pull-in, shield damage, and stealth stripping.
func StepVortexMines(m *MatchState) {
	kept := m.VortexMines[:0]

	for _, vm := range m.VortexMines {
		if vm.ArmDelayTicks > 0 {
			vm.ArmDelayTicks--
			kept = append(kept, vm)
			continue
		}

		if !vm.Triggered {
			for _, u := range m.Units {
				if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.FactionID == vm.FactionID {
					continue
				}
				if u.Agent.Pos.Dist(vm.Pos) <= vm.TriggerRadius {
					vm.Triggered = true
					break
				}
			}
			if !vm.Triggered {
				kept = append(kept, vm)
				continue
			}
		}

		vm.RemainingVortexTicks--
		if vm.RemainingVortexTicks <= 0 {
			continue
		}

		shieldDmgPerTick := vm.ShieldDamage / float64(5*TickRateHz)
		for _, u := range m.Units {
			if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked || u.Agent.FactionID == vm.FactionID {
				continue
			}
			delta := vm.Pos.Sub(u.Agent.Pos)
			d := delta.Len()
			if d > 1.0 && d <= vm.VortexRadius {
				pullScale := (1.0 - d/vm.VortexRadius) * vm.PullForce
				u.Agent.Vel.X += (delta.X / d) * pullScale
				u.Agent.Vel.Y += (delta.Y / d) * pullScale

				// Vortex mines deal shield damage only (0 hull damage) and strip stealth
				if shieldDmgPerTick > 0 {
					ApplyQuadrantDamage(m, u, shieldDmgPerTick, 1.0, 0.0, 0.0, u.Agent.Pos.AngleTo(vm.Pos), vm.FactionID, "")
				}
				if vm.StripsStealth && (u.Agent.StealthActive || u.Agent.CloakedByJammer) {
					breakUnitStealth(m, u)
				}
			}
		}
		kept = append(kept, vm)
	}
	m.VortexMines = kept
}

// ApplyQuadrantDamage applies directional shield/hull damage, emits Reactive Event Bus signals
// on shield collapse / stealth break / unit destruction, and handles volatile death blasts.
func ApplyQuadrantDamage(
	m *MatchState,
	target *Unit,
	rawDamage float64,
	shieldMult float64,
	hullMult float64,
	armorPierce float64,
	impactAngle float64,
	attackerFaction string,
	attackerID string,
) {
	if target == nil || target.Agent == nil || target.Agent.IsDestroyed || target.Agent.IsDocked || rawDamage <= 0 {
		return
	}
	a := target.Agent
	// Strict zero-friendly-fire invariant across all weapons, AoE blasts, beams, mines, and explosions
	if attackerFaction != "" && a.FactionID == attackerFaction {
		return
	}
	wasShieldBroken := a.ShieldsBroken()

	// Taking damage breaks active stealth cloak
	if a.StealthActive && a.Config != nil && a.Config.EffectivePayloadConfig.DecloakOnFire {
		breakUnitStealth(m, target)
	}

	if a.Config != nil && a.Config.ShieldRechargeDelayTicks > target.ShieldRechargeDelay {
		target.ShieldRechargeDelay = a.Config.ShieldRechargeDelayTicks
	}

	relAngle := ai.NormalizeAngle(impactAngle - a.Angle)
	var shieldPtr, hullPtr *float64
	if relAngle >= -math.Pi/4 && relAngle <= math.Pi/4 {
		shieldPtr, hullPtr = &a.Shields.Front, &a.Hull.Front
	} else if relAngle > math.Pi/4 && relAngle < 3*math.Pi/4 {
		shieldPtr, hullPtr = &a.Shields.Starboard, &a.Hull.Starboard
	} else if relAngle < -math.Pi/4 && relAngle > -3*math.Pi/4 {
		shieldPtr, hullPtr = &a.Shields.Port, &a.Hull.Port
	} else {
		shieldPtr, hullPtr = &a.Shields.Rear, &a.Hull.Rear
	}

	armorMit := 0.0
	if a.Config != nil && a.Config.ArmorMitigation > 0 {
		armorMit = math.Max(0, a.Config.ArmorMitigation*(1.0-armorPierce))
	}

	remaining := rawDamage
	if *shieldPtr > 0 && shieldMult > 0 {
		shieldDmg := remaining * shieldMult
		if shieldDmg <= *shieldPtr {
			*shieldPtr -= shieldDmg
			remaining = 0
		} else {
			absorbedFraction := *shieldPtr / shieldDmg
			*shieldPtr = 0
			remaining *= (1.0 - absorbedFraction)
		}
	}

	if remaining > 0 && hullMult > 0 {
		hullDmg := remaining * hullMult * (1.0 - armorMit)
		*hullPtr = math.Max(0, *hullPtr-hullDmg)
	}

	// Emit reactive shield-collapse events when shields transition to broken
	if !wasShieldBroken && a.ShieldsBroken() && m.EventBus != nil {
		if a.IsFlagship || a.IsBattalionCommander || a.UnitClass == "aegis_wall" {
			m.EventBus.Emit(ai.TacticalEvent{
				Tick:        m.Tick,
				Kind:        ai.EventCapitalShieldCollapse,
				FactionID:   a.FactionID,
				SourceID:    a.ID,
				TargetID:    attackerID,
				UnitClass:   a.UnitClass,
				BattalionID: a.BattalionID,
				SquadID:     a.SquadID,
				Pos:         a.Pos,
				Message:     fmt.Sprintf("[SHIELD_COLLAPSE] %s shields breached!", a.UnitClass),
			})
		}
		m.EventBus.Emit(ai.TacticalEvent{
			Tick:      m.Tick,
			Kind:      ai.EventEnemyShieldCollapse,
			FactionID: a.FactionID,
			SourceID:  a.ID,
			UnitClass: a.UnitClass,
			Pos:       a.Pos,
		})
	}

	if a.Hull.Front <= 0 || a.Hull.Rear <= 0 || a.Hull.Port <= 0 || a.Hull.Starboard <= 0 {
		handleUnitDestroyed(m, target, attackerFaction)
	}
}

func applyShieldBypassHullDamage(m *MatchState, target *Unit, hullDamage float64, attackerFaction string) {
	if target == nil || target.Agent == nil || target.Agent.IsDestroyed || target.Agent.IsDocked || hullDamage <= 0 {
		return
	}
	a := target.Agent
	// Strict zero-friendly-fire invariant
	if attackerFaction != "" && a.FactionID == attackerFaction {
		return
	}
	a.Hull.Front = math.Max(0, a.Hull.Front-hullDamage)
	a.Hull.Rear = math.Max(0, a.Hull.Rear-hullDamage)
	a.Hull.Port = math.Max(0, a.Hull.Port-hullDamage)
	a.Hull.Starboard = math.Max(0, a.Hull.Starboard-hullDamage)
	if a.Hull.Front <= 0 || a.Hull.Rear <= 0 || a.Hull.Port <= 0 || a.Hull.Starboard <= 0 {
		handleUnitDestroyed(m, target, attackerFaction)
	}
}

func breakUnitStealth(m *MatchState, u *Unit) {
	a := u.Agent
	a.StealthActive = false
	a.CloakedByJammer = false
	recSec := 5.0
	if a.Config != nil && a.Config.EffectivePayloadConfig.StealthRecoverySec > 0 {
		recSec = a.Config.EffectivePayloadConfig.StealthRecoverySec
	}
	u.StealthCooldownTicks = int(math.Round(recSec * TickRateHz))

	if m.EventBus != nil {
		m.EventBus.Emit(ai.TacticalEvent{
			Tick:      m.Tick,
			Kind:      ai.EventStealthBroken,
			FactionID: a.FactionID,
			SourceID:  a.ID,
			UnitClass: a.UnitClass,
			Pos:       a.Pos,
			Message:   fmt.Sprintf("[STEALTH_BROKEN] Cloaked %s signature exposed!", a.UnitClass),
		})
	}
}

func handleUnitDestroyed(m *MatchState, target *Unit, attackerFaction string) {
	a := target.Agent
	if a.IsDestroyed {
		return
	}
	a.IsDestroyed = true
	a.UmbrellaActive = false
	a.Shields = models.QuadrantStats{}

	// Volatile death detonation for units carrying explosive ordnance (Torpedo Bombers, Minelayers)
	if a.Config != nil && a.Config.WreckageProfile.VolatileBlastDamage > 0 && a.Config.WreckageProfile.VolatileBlastRadius > 0 {
		ammoRatio := a.AmmoRatio()
		if ammoRatio > 0.1 {
			blastR := a.Config.WreckageProfile.VolatileBlastRadius
			blastDmg := a.Config.WreckageProfile.VolatileBlastDamage * ammoRatio
			for _, other := range m.Units {
				if other == nil || other.Agent == nil || other.Agent.IsDestroyed || other.Agent.IsDocked || other.Agent.ID == a.ID {
					continue
				}
				d := a.Pos.Dist(other.Agent.Pos)
				if d <= blastR {
					falloff := math.Max(0.3, 1.0-(d/blastR)*0.7)
					ApplyQuadrantDamage(m, other, blastDmg*falloff, 1.0, 1.0, 0.0, other.Agent.Pos.AngleTo(a.Pos), attackerFaction, a.ID)
				}
			}
		}
	}

	// Emit Reactive Event Bus notifications
	if m.EventBus != nil {
		m.EventBus.Emit(ai.TacticalEvent{
			Tick:        m.Tick,
			Kind:        ai.EventUnitDestroyed,
			FactionID:   a.FactionID,
			SourceID:    a.ID,
			UnitClass:   a.UnitClass,
			BattalionID: a.BattalionID,
			SquadID:     a.SquadID,
			Pos:         a.Pos,
		})
		if a.IsSquadLeader && a.SquadID > 0 {
			m.EventBus.Emit(ai.TacticalEvent{
				Tick:        m.Tick,
				Kind:        ai.EventSquadLeaderDestroyed,
				FactionID:   a.FactionID,
				SourceID:    a.ID,
				UnitClass:   a.UnitClass,
				BattalionID: a.BattalionID,
				SquadID:     a.SquadID,
				Pos:         a.Pos,
			})
		}
		if a.IsBattalionCommander {
			m.EventBus.Emit(ai.TacticalEvent{
				Tick:        m.Tick,
				Kind:        ai.EventBattalionCommandDestroyed,
				FactionID:   a.FactionID,
				SourceID:    a.ID,
				UnitClass:   a.UnitClass,
				BattalionID: a.BattalionID,
				Pos:         a.Pos,
			})
		}
		if a.UnitClass == "supply_tender" {
			m.EventBus.Emit(ai.TacticalEvent{
				Tick:      m.Tick,
				Kind:      ai.EventSupplyTenderDestroyed,
				FactionID: a.FactionID,
				SourceID:  a.ID,
				UnitClass: a.UnitClass,
				Pos:       a.Pos,
			})
		}
	}

	// Spawn battlefield wreckage field (Step 3.4 hook)
	if m.OnUnitDestroyedFn != nil {
		m.OnUnitDestroyedFn(target)
	}
}

// --- Geometry Helpers ---

func pointToSegmentDistSq(p, a, b ai.Vec2) float64 {
	abx := b.X - a.X
	aby := b.Y - a.Y
	lenSq := abx*abx + aby*aby
	if lenSq <= 1e-9 {
		return p.Sub(a).LenSq()
	}
	t := ((p.X-a.X)*abx + (p.Y-a.Y)*aby) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cx := a.X + t*abx
	cy := a.Y + t*aby
	dx := p.X - cx
	dy := p.Y - cy
	return dx*dx + dy*dy
}

func clipRayToSolidTerrain(origin, end ai.Vec2, envWorld *envphysics.World) ai.Vec2 {
	if envWorld == nil {
		return end
	}
	dir := end.Sub(origin)
	maxLen := dir.Len()
	if maxLen <= 1e-6 {
		return end
	}
	ux, uy := dir.X/maxLen, dir.Y/maxLen
	bestT := maxLen

	for _, obj := range envWorld.Objects {
		if obj == nil || obj.Physics.ProjectileBehavior != "block" {
			continue
		}
		for _, c := range obj.Components {
			if !envphysics.IsSolidBlockingComponent(c.Kind) {
				continue
			}
			ox := origin.X - c.Pos.X
			oy := origin.Y - c.Pos.Y
			b := ox*ux + oy*uy
			cc := ox*ox + oy*oy - c.Radius*c.Radius
			disc := b*b - cc
			if disc < 0 {
				continue
			}
			t := -b - math.Sqrt(disc)
			if t >= 0 && t < bestT {
				bestT = t
			}
		}
	}
	return origin.Add(ai.Vec2{X: ux * bestT, Y: uy * bestT})
}
