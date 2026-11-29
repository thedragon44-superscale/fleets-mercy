package basicMatch

import (
	"math"

	"space-tactics-server/internal/game/ai"
)

// UpdateUmbrellaStates enforces the exclusive Aegis Wall projected umbrella rule:
// ONLY units with EffectivePayloadType == "umbrella_shield_emitter" (aegis_wall),
// intact front shield (> 0), not Ion-disabled, and projecting AbilityProjectUmbrella
// activate an external umbrella collider. Every other unit has UmbrellaActive = false.
func UpdateUmbrellaStates(m *MatchState) {
	if m == nil {
		return
	}
	for _, u := range m.Units {
		if u == nil || u.Agent == nil {
			continue
		}
		a := u.Agent
		if a.IsDestroyed || a.IsDocked || a.IonDisabledTicks > 0 || a.Config == nil {
			a.UmbrellaActive = false
			continue
		}
		if a.Config.EffectivePayloadType != "umbrella_shield_emitter" {
			a.UmbrellaActive = false
			continue
		}
		a.UmbrellaActive = a.Shields.Front > 0.01 && a.Intent.Ability == ai.AbilityProjectUmbrella
	}
}

// InterceptByUmbrella checks whether an enemy projectile or raycast beam segment (p0 -> p1)
// intersects any opposing active Aegis Wall's front-facing 180-degree umbrella shield arc.
//
// Rules enforced:
//   - Zero friendly fire / friendly pass-through: walls owned by attackerFaction never block allied fire.
//   - Exposed rear 180°: enemy shots flanking from behind the wall bypass the front arc and hit the rear hull.
//   - Shield absorption & shatter: damage is subtracted from wall.Shields.Front; hitting 0 collapses
//     UmbrellaActive immediately and emits shield-collapse events so the wall retreats to dock.
func InterceptByUmbrella(m *MatchState, attackerFaction string, p0, p1 ai.Vec2, damage float64) (bool, ai.Vec2) {
	if m == nil || damage <= 0 {
		return false, ai.Vec2{}
	}

	var hitWall *Unit
	bestT := 2.0
	var bestPoint ai.Vec2

	for _, u := range m.Units {
		if u == nil || u.Agent == nil {
			continue
		}
		a := u.Agent
		if a.IsDestroyed || a.IsDocked || !a.UmbrellaActive || a.Shields.Front <= 0.01 {
			continue
		}
		// Friendly pass-through (zero friendly fire / allies fire safely out through their own wall)
		if a.FactionID == attackerFaction {
			continue
		}
		if a.Config == nil || a.Config.EffectivePayloadType != "umbrella_shield_emitter" {
			continue
		}

		pcfg := a.Config.EffectivePayloadConfig
		radius := pcfg.UmbrellaRadius
		if radius <= 0 {
			radius = 125.0
		}
		arcDeg := pcfg.UmbrellaArcDeg
		if arcDeg <= 0 {
			arcDeg = 180.0
		}
		halfArcRad := (arcDeg * math.Pi / 180.0) * 0.5

		t, pt, ok := segmentIntersectsArc(p0, p1, a.Pos, radius, a.Angle, halfArcRad)
		if ok && t < bestT {
			bestT = t
			bestPoint = pt
			hitWall = u
		}
	}

	if hitWall == nil {
		return false, ai.Vec2{}
	}

	wa := hitWall.Agent
	if wa.Config != nil && wa.Config.ShieldRechargeDelayTicks > hitWall.ShieldRechargeDelay {
		hitWall.ShieldRechargeDelay = wa.Config.ShieldRechargeDelayTicks
	}

	wa.Shields.Front = math.Max(0, wa.Shields.Front-damage)
	if wa.Shields.Front <= 0.01 {
		wa.Shields.Front = 0
		wa.UmbrellaActive = false
		if m.EventBus != nil {
			m.EventBus.Emit(ai.TacticalEvent{
				Tick:        m.Tick,
				Kind:        ai.EventCapitalShieldCollapse,
				FactionID:   wa.FactionID,
				SourceID:    wa.ID,
				UnitClass:   wa.UnitClass,
				BattalionID: wa.BattalionID,
				SquadID:     wa.SquadID,
				Pos:         wa.Pos,
				Message:     "[SHIELD_COLLAPSE] Aegis Wall umbrella shattered; retreating to bay!",
			})
			m.EventBus.Emit(ai.TacticalEvent{
				Tick:      m.Tick,
				Kind:      ai.EventEnemyShieldCollapse,
				FactionID: wa.FactionID,
				SourceID:  wa.ID,
				UnitClass: wa.UnitClass,
				Pos:       wa.Pos,
			})
		}
	}

	return true, bestPoint
}

// segmentIntersectsArc finds the earliest parameter t in [0, 1] where line segment p0->p1
// intersects the circular arc centered at center with radius r and angular half-width halfArcRad
// around facingAngle.
func segmentIntersectsArc(p0, p1, center ai.Vec2, r, facingAngle, halfArcRad float64) (float64, ai.Vec2, bool) {
	dx := p1.X - p0.X
	dy := p1.Y - p0.Y
	fx := p0.X - center.X
	fy := p0.Y - center.Y

	a := dx*dx + dy*dy
	if a <= 1e-9 {
		return 0, ai.Vec2{}, false
	}
	b := 2.0 * (fx*dx + fy*dy)
	c := fx*fx + fy*fy - r*r

	disc := b*b - 4.0*a*c
	if disc < 0 {
		return 0, ai.Vec2{}, false
	}

	sqrtDisc := math.Sqrt(disc)
	inv2a := 0.5 / a
	candidates := [2]float64{
		(-b - sqrtDisc) * inv2a,
		(-b + sqrtDisc) * inv2a,
	}

	bestT := 2.0
	var bestPt ai.Vec2
	found := false

	for _, t := range candidates {
		if t < 0.0 || t > 1.0 {
			continue
		}
		pt := ai.Vec2{X: p0.X + dx*t, Y: p0.Y + dy*t}
		ang := math.Atan2(pt.Y-center.Y, pt.X-center.X)
		if ai.AngleDiffAbs(facingAngle, ang) <= halfArcRad {
			if t < bestT {
				bestT = t
				bestPt = pt
				found = true
			}
		}
	}

	return bestT, bestPt, found
}
