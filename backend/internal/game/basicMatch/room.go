package basicMatch

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"

	"space-tactics-server/internal/db"
	"space-tactics-server/internal/game"
	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/game/envphysics"
	BasicMatch "space-tactics-server/internal/generated/BasicMatch"
	"space-tactics-server/internal/models"

	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type seatClient struct {
	ws        *game.WSClient
	factionID string
}

// BasicMatchRoom runs an isolated 60Hz authoritative 100W Basic Match (PvP-ready via faction slots).
type BasicMatchRoom struct {
	mu                sync.Mutex
	inputMu           sync.Mutex
	match             *MatchState
	codec             *Codec
	mapID             int
	playerID          int
	loadoutIndex      int
	enemyPresetName   string
	clients           map[*seatClient]bool
	pendingInputs     map[string]PilotInputState
	pendingInputAt    map[string]time.Time
	pendingCommands   []factionCommand
	forceEnvBroadcast bool

	stopCh   chan struct{}
	stopOnce sync.Once
}

type factionCommand struct {
	factionID string
	cmd       DecodedCommand
}

// NewBasicMatchRoom creates a fresh 100W Basic Match room hydrated from an immutable DB snapshot.
func NewBasicMatchRoom(mapID int, playerID int, loadoutIndex int, playerLoadout *models.PlayerLoadout) *BasicMatchRoom {
	if mapID <= 0 {
		mapID = 1
	}
	cfgSnap, ok := db.SnapshotModeConfig("basic_match")
	if !ok {
		log.Printf("⚠️ basic_match mode config not found in ModeCache; attempting live reload")
		_ = db.LoadModeConfigs()
		cfgSnap, _ = db.SnapshotModeConfig("basic_match")
	}

	envWorld := envphysics.NewAuthoredWorld(mapID)
	room := &BasicMatchRoom{
		codec:             NewCodec(),
		mapID:             mapID,
		playerID:          playerID,
		loadoutIndex:      loadoutIndex,
		clients:           make(map[*seatClient]bool),
		pendingInputs:     make(map[string]PilotInputState, 2),
		pendingInputAt:    make(map[string]time.Time, 2),
		pendingCommands:   make([]factionCommand, 0, 16),
		forceEnvBroadcast: true,
		stopCh:            make(chan struct{}),
	}

	room.initMatch(cfgSnap, envWorld, playerLoadout)
	return room
}

func (r *BasicMatchRoom) initMatch(cfgSnap models.ModeConfigSnapshot, envWorld *envphysics.World, playerLoadout *models.PlayerLoadout) {
	m := NewMatchState("basic_match", cfgSnap, envWorld)
	SeedMapResourceNodes(m)

	// Pick random 100W enemy AI preset from PostgreSQL mode_fleet_presets
	enemyPreset := db.PickRandomFleetPreset(cfgSnap)
	enemyPresetName := "Standard 100W Fleet"
	if enemyPreset != nil {
		enemyPresetName = enemyPreset.DisplayName
	}
	r.enemyPresetName = enemyPresetName

	// Convert player's Garage loadout (fallback to a random 100W preset if player has no saved loadout)
	var playerPreset *models.ModeFleetPreset
	if playerLoadout != nil {
		playerPreset = ConvertPlayerLoadoutToPreset(*playerLoadout)
	}
	if playerPreset == nil {
		playerPreset = db.PickRandomFleetPreset(cfgSnap)
	}

	// Symmetric diagonal corners (SW for factionA, NE for factionB)
	posA := ai.Vec2{X: m.ArenaWidth * 0.14, Y: m.ArenaHeight * 0.86}
	posB := ai.Vec2{X: m.ArenaWidth * 0.86, Y: m.ArenaHeight * 0.14}

	if err := SpawnFactionFromPreset(m, "factionA", playerPreset, posA, -math.Pi/4, false, r.playerID); err != nil {
		log.Printf("⚠️ Failed to spawn factionA: %v", err)
	}
	if err := SpawnFactionFromPreset(m, "factionB", enemyPreset, posB, 3*math.Pi/4, true, 0); err != nil {
		log.Printf("⚠️ Failed to spawn factionB: %v", err)
	}

	r.match = m
	r.forceEnvBroadcast = true
	log.Printf("⚔️ Basic Match 100W initialized (Map %d) vs Enemy Preset: %s", r.mapID, enemyPresetName)
}

// Stop terminates the room's 60Hz goroutine cleanly once all clients disconnect.
func (r *BasicMatchRoom) Stop() {
	r.stopOnce.Do(func() {
		close(r.stopCh)
	})
}

// Run executes the 60Hz authoritative Basic Match loop.
func (r *BasicMatchRoom) Run() {
	ticker := time.NewTicker(time.Second / TickRateHz)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
		}

		// Snapshot inputs & discrete commands under lightweight inputMu
		r.inputMu.Lock()
		now := time.Now()
		snapInputs := make(map[string]PilotInputState, len(r.pendingInputs))
		for fid, inp := range r.pendingInputs {
			// Watchdog: clear latched keys if client heartbeats stop for >500ms
			if (inp.W || inp.S || inp.A || inp.D || inp.IsFiring || inp.Boost) &&
				!r.pendingInputAt[fid].IsZero() && now.Sub(r.pendingInputAt[fid]) > 500*time.Millisecond {
				inp.W, inp.S, inp.A, inp.D, inp.IsFiring, inp.Boost = false, false, false, false, false, false
				r.pendingInputs[fid] = inp
			}
			snapInputs[fid] = inp
		}
		cmds := make([]factionCommand, len(r.pendingCommands))
		copy(cmds, r.pendingCommands)
		r.pendingCommands = r.pendingCommands[:0]
		r.inputMu.Unlock()

		r.mu.Lock()
		r.applyCommandsLocked(cmds)
		for fid, inp := range snapInputs {
			if f := r.match.Factions[fid]; f != nil && !f.IsAI {
				f.PilotInput = inp
			}
		}

		r.StepTickLocked()

		if len(r.clients) == 0 {
			r.mu.Unlock()
			continue
		}

		includeEnv := r.forceEnvBroadcast || (r.match.EnvWorld != nil && r.match.EnvWorld.HasDynamicObjects()) || r.match.Tick%60 == 1
		r.forceEnvBroadcast = false

		// Encode per-faction Fog-of-War filtered FlatBuffers once per active faction
		payloadByFaction := make(map[string][]byte, 2)
		clients := make([]*seatClient, 0, len(r.clients))
		for sc := range r.clients {
			clients = append(clients, sc)
			if _, encoded := payloadByFaction[sc.factionID]; !encoded {
				payloadByFaction[sc.factionID] = r.codec.EncodeServerStateForFaction(r.match, sc.factionID, r.enemyPresetName, includeEnv)
			}
		}
		r.mu.Unlock()

		for _, sc := range clients {
			if payload := payloadByFaction[sc.factionID]; len(payload) > 0 {
				sc.ws.Enqueue(payload)
			}
		}
	}
}

func (r *BasicMatchRoom) applyCommandsLocked(cmds []factionCommand) {
	for _, fc := range cmds {
		f := r.match.Factions[fc.factionID]
		if f == nil {
			continue
		}
		switch fc.cmd.Command {
		case BasicMatch.ClientCommandTypeDeploySquad:
			carrierID := fc.cmd.CarrierID
			if carrierID == "" {
				carrierID = f.FlagshipID
			}
			QueueManualDeploySquad(r.match, fc.factionID, fc.cmd.SquadID, carrierID)

		case BasicMatch.ClientCommandTypeDeployBattalion:
			QueueManualDeployBattalion(r.match, fc.factionID, fc.cmd.BattalionID)

		case BasicMatch.ClientCommandTypeDeployUnit:
			carrierID := fc.cmd.CarrierID
			if carrierID == "" {
				carrierID = f.FlagshipID
			}
			QueueManualDeployUnit(r.match, fc.factionID, carrierID, fc.cmd.UnitID)

		case BasicMatch.ClientCommandTypeRecallSquad:
			RecallSquadToFlagship(r.match, fc.factionID, fc.cmd.SquadID)

		case BasicMatch.ClientCommandTypeResetMatch:
			cfgSnap, ok := db.SnapshotModeConfig("basic_match")
			if !ok {
				cfgSnap = r.match.Config
			}
			loadout := loadPlayerLoadoutFromDB(r.playerID, r.loadoutIndex)
			r.initMatch(cfgSnap, r.match.EnvWorld, loadout)
			return
		}
	}
}

// StepTickLocked advances the full 60Hz Basic Match simulation by one tick (caller holds r.mu).
func (r *BasicMatchRoom) StepTickLocked() {
	m := r.match
	if m == nil || m.IsGameOver {
		return
	}
	m.Tick++

	// 1. Universal Environment Physics world step (orbits, comets)
	if m.EnvWorld != nil {
		m.EnvWorld.StepAuthored()
	}

	// 2. O(N^2) Per-Faction Fog-of-War Visibility Cache & Resource Node Discovery
	RefreshVisibilityCache(m)
	UpdateResourceDiscovery(m)

	// 3. Area-denial hazards (Cryo Clouds & Graviton Vortex Mines)
	StepCryoClouds(m)
	StepVortexMines(m)

	// 4. AI Enemy Commander macro deployments
	for fid, f := range m.Factions {
		if f != nil && f.IsAI {
			StepEnemyAICommander(m, fid)
		}
	}

	// 5. Full 5-Tier Modular Core AI Pass (Reactive Event Bus + Synergies + All 21 Doctrines)
	nodeViews := make([]*ai.ResourceNodeView, 0, len(m.ResourceNodes))
	for _, rn := range m.ResourceNodes {
		if rn != nil && rn.View != nil {
			nodeViews = append(nodeViews, rn.View)
		}
	}
	wreckViews := make([]*ai.WreckView, 0, len(m.Wrecks))
	for _, wf := range m.Wrecks {
		if wf != nil && wf.View != nil && !wf.View.FullySalvaged {
			wreckViews = append(wreckViews, wf.View)
		}
	}

	worldCtx := &ai.WorldContext{
		Tick:          m.Tick,
		ArenaWidth:    m.ArenaWidth,
		ArenaHeight:   m.ArenaHeight,
		EnvWorld:      m.EnvWorld,
		Agents:        m.Agents,
		Squads:        m.Squads,
		Battalions:    m.Battalions,
		ResourceNodes: nodeViews,
		Wrecks:        wreckViews,
		EventBus:      m.EventBus,
		Config:        m.Config,
		VisibilityFn: func(observerFaction, targetUnitID string) ai.VisibilityState {
			if fm, ok := m.VisCache[observerFaction]; ok {
				return fm[targetUnitID]
			}
			return ai.VisibilityShrouded
		},
	}
	ai.StepAll(worldCtx)

	// 6. Apply Flagship Manual Pilot Controls, AI Kinematics, EnvPhysics & Shield Regen
	for _, u := range m.Units {
		if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
			continue
		}
		a := u.Agent
		if a.IsPiloted {
			if f := m.Factions[a.FactionID]; f != nil {
				applyFlagshipPilotKinematics(u, f.PilotInput, m.ArenaWidth, m.ArenaHeight)
			}
		} else {
			applyAIUnitKinematics(u, m.ArenaWidth, m.ArenaHeight)
		}
		applyEnvPhysicsToUnit(m, u)
		regenerateUnitShields(u)
	}

	resolveUnitCollisions(m)

	// 7. Continuous Auras (Exclusive Aegis Wall Umbrella & Specter Jammer Cloak)
	UpdateUmbrellaStates(m)
	UpdateSpecterCloakAuras(m)

	// 8. Non-Ballistic Abilities & Data-Driven Weapons
	for _, u := range m.Units {
		if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
			continue
		}
		DispatchUnitAbilities(m, u)
		HandleUnitWeapon(m, u)
	}

	// 9. Projectiles, Raycast Beams, Docking Bays, Wreckage Decay & Wormholes
	StepProjectiles(m)
	StepBeams(m)
	StepCarrierBays(m)
	StepWrecks(m)
	StepWormholes(m)

	// 10. Win Condition: Flagship Destruction
	checkMatchWinCondition(m)
}

// RefreshVisibilityCache computes per-faction Fog of War (Shrouded / Pinged / Clear) in O(N^2).
func RefreshVisibilityCache(m *MatchState) {
	if m.VisCache == nil {
		m.VisCache = make(map[string]map[string]ai.VisibilityState, len(m.Factions))
	}
	for fid := range m.Factions {
		if m.VisCache[fid] == nil {
			m.VisCache[fid] = make(map[string]ai.VisibilityState, len(m.Units))
		} else {
			clear(m.VisCache[fid])
		}
	}

	active := make([]*Unit, 0, len(m.Units))
	for _, u := range m.Units {
		if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
			continue
		}
		if m.EnvWorld != nil {
			u.Agent.EnvStealthed = envphysics.IsStealthedAt(envphysics.Vec2{X: u.Agent.Pos.X, Y: u.Agent.Pos.Y}, m.EnvWorld)
		} else {
			u.Agent.EnvStealthed = false
		}
		active = append(active, u)
	}

	for _, obs := range active {
		oa := obs.Agent
		fmap := m.VisCache[oa.FactionID]
		if fmap == nil {
			continue
		}
		baseVision := 600.0
		sensorRange := 600.0
		if oa.Config != nil {
			if oa.Config.VisionRange > 0 {
				baseVision = float64(oa.Config.VisionRange)
			}
			if oa.Config.SensorRange > 0 {
				sensorRange = oa.Config.SensorRange
			}
		}
		sensorSq := sensorRange * sensorRange

		for _, tgt := range active {
			ta := tgt.Agent
			if ta.FactionID == oa.FactionID {
				fmap[ta.ID] = ai.VisibilityClear
				continue
			}
			if fmap[ta.ID] == ai.VisibilityClear {
				continue
			}

			stealthed := ta.EnvStealthed || ta.StealthActive || ta.CloakedByJammer
			visR := baseVision
			if ta.EnvStealthed {
				visR *= 0.5
			}
			dSq := oa.Pos.Sub(ta.Pos).LenSq()

			if dSq <= visR*visR {
				fmap[ta.ID] = ai.VisibilityClear
				continue
			}
			if !stealthed && dSq <= sensorSq {
				fmap[ta.ID] = ai.VisibilityPinged
			}
		}
	}
}

func applyFlagshipPilotKinematics(u *Unit, inp PilotInputState, arenaW, arenaH float64) {
	a := u.Agent
	a.Intent.WantsFire = inp.IsFiring
	a.Intent.AIState = "PILOTED"

	cfg := a.Config
	var speed, strafingSpeed, turnRate, angularVel float64
	var accelCurve, revPower, latPower, brakingPower, driftCoeff, inertialDamp float64
	if cfg != nil {
		speed = cfg.Speed
		strafingSpeed = cfg.StrafingSpeed
		turnRate = cfg.TurnRate
		angularVel = cfg.AngularVelocity
		accelCurve = cfg.AccelerationCurve
		revPower = cfg.ReverseThrustPower
		latPower = cfg.LateralThrustPower
		brakingPower = cfg.BrakingThrustPower
		driftCoeff = cfg.DriftCoefficient
		inertialDamp = cfg.InertialDamping
	}

	// Preserve Cryo-Flak cloud slow effect on piloted Flagship
	cryo := a.CryoSlowMult
	if cryo <= 0 {
		cryo = 1.0
	}
	speed *= cryo
	strafingSpeed *= cryo

	// Delegate directly to the shared TDM/Sandbox flight engine (game.HandlePlayerMovement + game.ApplyUnitPhysics)
	// so ship-relative WASD, torque rotation, curved counter-thrust, speed scaling, and glide match 1:1.
	proxy := models.FleetUnit{
		ID:                 a.ID,
		Type:               a.UnitClass,
		WeightClass:        a.WeightClass,
		Pos:                models.Vector2D{X: a.Pos.X, Y: a.Pos.Y},
		Vel:                models.Vector2D{X: a.Vel.X, Y: a.Vel.Y},
		Angle:              a.Angle,
		CurrentAngularVel:  u.CurrentAngularVel,
		Speed:              speed,
		StrafingSpeed:      strafingSpeed,
		TurnRate:           turnRate,
		AngularVelocity:    angularVel,
		AccelerationCurve:  accelCurve,
		ReverseThrustPower: revPower,
		LateralThrustPower: latPower,
		BrakingThrustPower: brakingPower,
		DriftCoefficient:   driftCoeff,
		InertialDamping:    inertialDamp,
		IsFiring:           inp.IsFiring,
	}

	game.HandlePlayerMovement(&proxy, game.SandboxClientInput{
		W:        inp.W,
		S:        inp.S,
		A:        inp.A,
		D:        inp.D,
		Angle:    float32(inp.Angle),
		IsFiring: inp.IsFiring,
	}, arenaW, arenaH)
	game.ApplyUnitPhysics(&proxy, arenaW, arenaH)

	a.Pos.X = proxy.Pos.X
	a.Pos.Y = proxy.Pos.Y
	a.Vel.X = proxy.Vel.X
	a.Vel.Y = proxy.Vel.Y
	a.Angle = proxy.Angle
	u.CurrentAngularVel = proxy.CurrentAngularVel
}

func applyAIUnitKinematics(u *Unit, arenaW, arenaH float64) {
	a := u.Agent
	turnMult := a.Intent.TurnRateMult
	if turnMult <= 0 {
		turnMult = 1.0
	}
	a.Angle = ai.RotateAngleStep(a.Angle, a.Intent.DesiredAngle, a.EffectiveTurnRateRadPerTick()*turnMult)

	if a.IsStationaryBolted {
		a.Vel = ai.Vec2{}
		return
	}

	// Smooth inertial thrust toward AI DesiredVel
	blend := 0.22
	if a.WeightClass >= 4 {
		blend = 0.14
	}
	a.Vel.X += (a.Intent.DesiredVel.X - a.Vel.X) * blend
	a.Vel.Y += (a.Intent.DesiredVel.Y - a.Vel.Y) * blend

	maxSpd := a.EffectiveSpeed() * 1.5
	if cur := a.Vel.Len(); maxSpd > 0 && cur > maxSpd {
		a.Vel = a.Vel.Scale(maxSpd / cur)
	}

	a.Pos.X = math.Max(40, math.Min(arenaW-40, a.Pos.X+a.Vel.X))
	a.Pos.Y = math.Max(40, math.Min(arenaH-40, a.Pos.Y+a.Vel.Y))
}

func applyEnvPhysicsToUnit(m *MatchState, u *Unit) {
	if m.EnvWorld == nil || u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
		return
	}
	a := u.Agent
	st := envphysics.UnitState{
		UnitType:    a.UnitClass,
		WeightClass: a.WeightClass,
		Pos:         envphysics.Vec2{X: a.Pos.X, Y: a.Pos.Y},
		Vel:         envphysics.Vec2{X: a.Vel.X, Y: a.Vel.Y},
		Radius:      envphysics.ShipHitboxRadius(a.UnitClass, a.WeightClass),
	}
	envphysics.StepUnit(&st, m.EnvWorld)

	a.EnvStealthed = st.IsStealthed
	a.EnvDrag = st.DragScale
	a.Pos.X = st.Pos.X
	a.Pos.Y = st.Pos.Y
	a.Vel.X = st.Vel.X*st.DragScale + st.Accel.X
	a.Vel.Y = st.Vel.Y*st.DragScale + st.Accel.Y

	if st.InstantKill {
		handleUnitDestroyed(m, u, "")
		return
	}
	if st.ShieldDrain > 0 {
		a.Shields.Front = math.Max(0, a.Shields.Front-st.ShieldDrain)
		a.Shields.Rear = math.Max(0, a.Shields.Rear-st.ShieldDrain*0.5)
		a.Shields.Port = math.Max(0, a.Shields.Port-st.ShieldDrain*0.5)
		a.Shields.Starboard = math.Max(0, a.Shields.Starboard-st.ShieldDrain*0.5)
	}
	if st.DamageAmount > 0 {
		ang := math.Atan2(st.DamageSource.Y-a.Pos.Y, st.DamageSource.X-a.Pos.X)
		ApplyQuadrantDamage(m, u, st.DamageAmount, 1.0, 1.0, 0.0, ang, "", "")
	}
}

func regenerateUnitShields(u *Unit) {
	a := u.Agent
	if a.IsDestroyed || a.IsDocked || a.IonDisabledTicks > 0 || u.ShieldRechargeDelay > 0 || a.Config == nil {
		return
	}
	if a.Config.ShieldRegenRate <= 0 || a.ShieldBase <= 0 {
		return
	}
	regen := a.Config.ShieldRegenRate / float64(TickRateHz)
	// Note: Permanently shattered 0-HP shields require Aegis Repair or Docking Bay to reconstruct!
	if a.Shields.Front > 0.01 && a.Shields.Front < a.ShieldBase {
		a.Shields.Front = math.Min(a.ShieldBase, a.Shields.Front+regen)
	}
	if a.Shields.Rear > 0.01 && a.Shields.Rear < a.ShieldBase {
		a.Shields.Rear = math.Min(a.ShieldBase, a.Shields.Rear+regen)
	}
	if a.Shields.Port > 0.01 && a.Shields.Port < a.ShieldBase {
		a.Shields.Port = math.Min(a.ShieldBase, a.Shields.Port+regen)
	}
	if a.Shields.Starboard > 0.01 && a.Shields.Starboard < a.ShieldBase {
		a.Shields.Starboard = math.Min(a.ShieldBase, a.Shields.Starboard+regen)
	}
}

func resolveUnitCollisions(m *MatchState) {
	list := make([]*Unit, 0, len(m.Units))
	for _, u := range m.Units {
		if u != nil && u.Agent != nil && !u.Agent.IsDestroyed && !u.Agent.IsDocked {
			list = append(list, u)
		}
	}
	n := len(list)
	if n < 2 {
		return
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Agent.ID < list[j].Agent.ID
	})

	// Run 2 iterative passes per tick for stable multi-body cluster separation (matching game/collisions.go)
	for iteration := 0; iteration < 2; iteration++ {
		for i := 0; i < n; i++ {
			unitA := list[i]
			a := unitA.Agent
			if a.IsDestroyed || a.IsDocked {
				continue
			}
			rA := envphysics.ShipHitboxRadius(a.UnitClass, a.WeightClass)

			for j := i + 1; j < n; j++ {
				unitB := list[j]
				b := unitB.Agent
				if b.IsDestroyed || b.IsDocked {
					continue
				}
				if a.IsStationaryBolted && b.IsStationaryBolted {
					continue
				}

				rB := envphysics.ShipHitboxRadius(b.UnitClass, b.WeightClass)
				minD := rA + rB

				dx := b.Pos.X - a.Pos.X
				dy := b.Pos.Y - a.Pos.Y
				dist := math.Hypot(dx, dy)
				if dist >= minD {
					continue
				}

				var nx, ny, overlap float64
				if dist <= 0.1 {
					// Deterministic separation vector for stacked spawns at identical coordinates
					angle := float64((i+j)%8) * (math.Pi / 4.0)
					nx = math.Cos(angle)
					ny = math.Sin(angle)
					overlap = minD
				} else {
					nx = dx / dist
					ny = dy / dist
					overlap = minD - dist
				}

				// Bolted emplacements are immovable; otherwise asymmetric weight-class mass dominance
				var ratioA, ratioB float64
				if a.IsStationaryBolted {
					ratioA = 0.0
					ratioB = 1.0
				} else if b.IsStationaryBolted {
					ratioA = 1.0
					ratioB = 0.0
				} else {
					weightA := float64(a.WeightClass)
					if weightA < 1 {
						weightA = 1
					}
					weightB := float64(b.WeightClass)
					if weightB < 1 {
						weightB = 1
					}
					if weightA > weightB {
						ratioA = 0.0
						ratioB = 1.0
					} else if weightB > weightA {
						ratioA = 1.0
						ratioB = 0.0
					} else {
						ratioA = 0.5
						ratioB = 0.5
					}
				}

				a.Pos.X -= nx * overlap * ratioA
				a.Pos.Y -= ny * overlap * ratioA
				b.Pos.X += nx * overlap * ratioB
				b.Pos.Y += ny * overlap * ratioB

				// Cancel inward relative normal velocity on hitbox touch so ships do not bounce or grind
				relVx := b.Vel.X - a.Vel.X
				relVy := b.Vel.Y - a.Vel.Y
				relNormal := relVx*nx + relVy*ny
				if relNormal < 0 {
					a.Vel.X += nx * relNormal * ratioA
					a.Vel.Y += ny * relNormal * ratioA
					b.Vel.X -= nx * relNormal * ratioB
					b.Vel.Y -= ny * relNormal * ratioB
				}

				// Hostile high-speed ramming impact damage (preserves zero-friendly-fire during bay docking/formations)
				if a.FactionID != b.FactionID {
					impactVel := math.Hypot(a.Vel.X-b.Vel.X, a.Vel.Y-b.Vel.Y)
					if impactVel > 2.0 {
						impactAngle := math.Atan2(ny, nx)
						ApplyQuadrantDamage(m, unitB, impactVel*0.03, 1.0, 1.0, 0.0, impactAngle, a.FactionID, a.ID)
						ApplyQuadrantDamage(m, unitA, impactVel*0.03, 1.0, 1.0, 0.0, impactAngle+math.Pi, b.FactionID, b.ID)
					}
				}
			}
		}
	}
}

func checkMatchWinCondition(m *MatchState) {
	fA := m.Factions["factionA"]
	fB := m.Factions["factionB"]
	if fA == nil || fB == nil {
		return
	}
	flagA := m.Units[fA.FlagshipID]
	flagB := m.Units[fB.FlagshipID]

	aDead := flagA == nil || flagA.Agent == nil || flagA.Agent.IsDestroyed
	bDead := flagB == nil || flagB.Agent == nil || flagB.Agent.IsDestroyed

	if aDead && bDead {
		m.IsGameOver = true
		m.WinningFaction = "draw"
	} else if bDead {
		m.IsGameOver = true
		m.WinningFaction = "factionA"
	} else if aDead {
		m.IsGameOver = true
		m.WinningFaction = "factionB"
	}
}

// HandleWS attaches a human WebSocket client to a faction slot (defaults to factionA).
func (r *BasicMatchRoom) HandleWS(w http.ResponseWriter, req *http.Request, factionID string) {
	conn, err := wsUpgrader.Upgrade(w, req, nil)
	if err != nil {
		log.Printf("⚠️ Basic Match WebSocket upgrade failed: %v", err)
		r.Stop()
		return
	}

	wsClient := game.NewWSClient(conn)
	go wsClient.WritePump()

	sc := &seatClient{ws: wsClient, factionID: factionID}
	r.mu.Lock()
	r.clients[sc] = true
	r.forceEnvBroadcast = true
	r.mu.Unlock()

	defer func() {
		r.mu.Lock()
		delete(r.clients, sc)
		empty := len(r.clients) == 0
		r.mu.Unlock()
		wsClient.Close()
		if empty {
			r.Stop()
		}
	}()

	for {
		msgType, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		if msgType != websocket.BinaryMessage {
			continue
		}
		decoded, err := DecodeClientCommand(payload)
		if err != nil {
			continue
		}

		r.inputMu.Lock()
		if decoded.Command == BasicMatch.ClientCommandTypePilotInput {
			r.pendingInputs[factionID] = PilotInputState{
				W:        decoded.W,
				S:        decoded.S,
				A:        decoded.A,
				D:        decoded.D,
				Boost:    decoded.Boost,
				Angle:    decoded.Angle,
				IsFiring: decoded.IsFiring,
			}
			r.pendingInputAt[factionID] = time.Now()
		} else {
			r.pendingCommands = append(r.pendingCommands, factionCommand{
				factionID: factionID,
				cmd:       decoded,
			})
		}
		r.inputMu.Unlock()
	}
}

func loadPlayerLoadoutFromDB(playerID int, loadoutIndex int) *models.PlayerLoadout {
	if db.Conn == nil || playerID <= 0 {
		return nil
	}
	if loadoutIndex <= 0 {
		loadoutIndex = 1
	}
	var l models.PlayerLoadout
	var comp, s1, s2, s3, s4, tac []byte
	err := db.Conn.QueryRow(`
		SELECT id, player_id, loadout_index, name, fleet_composition, squad_1, squad_2, squad_3, squad_4, tactical_config
		FROM player_loadouts
		WHERE player_id = $1 AND loadout_index = $2
	`, playerID, loadoutIndex).Scan(&l.ID, &l.PlayerID, &l.LoadoutIndex, &l.Name, &comp, &s1, &s2, &s3, &s4, &tac)
	if err != nil {
		return nil
	}
	l.FleetComposition = json.RawMessage(comp)
	l.Squad1 = json.RawMessage(s1)
	l.Squad2 = json.RawMessage(s2)
	l.Squad3 = json.RawMessage(s3)
	l.Squad4 = json.RawMessage(s4)
	l.TacticalConfig = json.RawMessage(tac)
	return &l
}

// HandleBasicMatchWS is the HTTP handler mounted on /ws/basic-match.
func HandleBasicMatchWS(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	mapID, _ := strconv.Atoi(q.Get("mapId"))
	if mapID <= 0 {
		mapID = 1
	}
	playerID, _ := strconv.Atoi(q.Get("playerId"))
	loadoutIndex, _ := strconv.Atoi(q.Get("loadoutIndex"))
	if loadoutIndex <= 0 {
		loadoutIndex = 1
	}

	// Fetch player's Garage loadout outside the 60Hz tick
	loadout := loadPlayerLoadoutFromDB(playerID, loadoutIndex)

	room := NewBasicMatchRoom(mapID, playerID, loadoutIndex, loadout)
	go room.Run()
	room.HandleWS(w, req, "factionA")
}
