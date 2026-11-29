package basicMatch

import (
	"fmt"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/game/envphysics"
	"space-tactics-server/internal/models"
)

const (
	TickRateHz = 60
)

// Canonical 5 macro-resource keys (standardized per economy.md & basic_match_design.md).
var CanonicalResourceKeys = []string{
	"metal",
	"ore",
	"isotopes",
	"plasma_gas",
	"graviton_cores",
}

// PilotInputState stores the latest WASD/aim/fire state for a human-piloted Flagship.
type PilotInputState struct {
	W        bool
	S        bool
	A        bool
	D        bool
	Angle    float64
	IsFiring bool
	Boost    bool
}

// Unit wraps an *ai.Agent with Basic Match runtime timers, weapon burst queues, and bay metadata.
type Unit struct {
	Agent *ai.Agent

	// Weapon & status timers
	Cooldown             int
	BurstRemaining       int
	BurstGapTicks        int
	Thermal              float64
	ShieldRechargeDelay  int
	StealthCooldownTicks int
	BeamActiveTicks      int
	BeamCooldownTicks    int
	MineCooldownTicks    int
	CurrentAngularVel    float64

	// Logistics & bay timers
	HarvestProgressTicks int
	SalvageProgressTicks int
	ResupplyProgressTicks int
	HomeCarrierID        string // Flagship or Battalion Command Ship this unit originally deployed from
	CurrentBayCarrierID  string // Non-empty while physically docked inside a carrier bay
	HasPreMadeCrates     map[string]int // Supply Tender instant-transfer ammo crates salvaged from wrecks
}

// Projectile represents an in-flight ballistic, ion, railgun, torpedo, cryo-flak, or artillery round.
type Projectile struct {
	ID                  uint64
	FactionID           string
	ShooterID           string
	PayloadType         string
	Pos                 ai.Vec2
	PrevPos             ai.Vec2
	Vel                 ai.Vec2
	Life                int
	Damage              float64
	ShieldMult          float64
	HullMult            float64
	ArmorPierce         float64
	AoERadius           float64
	IonDisableTicks     int
	CryoCloudRadius     float64
	CryoDurationTicks   int
	CryoSlowMult        float64
	CryoBypassDPS       float64
	InterceptsTorpedoes bool
	InterceptableByCryo bool
	RefractedBy         map[uint32]bool
}

// ActiveBeam represents a continuous sweeping/piercing raycast beam (Flagship / Battalion Command Ship).
type ActiveBeam struct {
	ID             uint64
	FactionID      string
	ShooterID      string
	Origin         ai.Vec2
	EndPos         ai.Vec2
	Angle          float64
	MaxRange       float64
	Width          float64
	DPSPerTick     float64
	ShieldMult     float64
	HullMult       float64
	ArmorPierce    float64
	Piercing       bool
	RemainingTicks int
}

// CryoCloud is a lingering area-denial cryogenic gas zone spawned by Cryo-Flak shells.
type CryoCloud struct {
	ID                  uint64
	FactionID           string
	Pos                 ai.Vec2
	Radius              float64
	RemainingTicks      int
	SlowMult            float64
	BypassDPSPerTick    float64
	InterceptsTorpedoes bool
}

// VortexMine is a proximity spatial anomaly mine deployed by Vortex Minelayers.
type VortexMine struct {
	ID                   uint64
	FactionID            string
	Pos                  ai.Vec2
	TriggerRadius        float64
	VortexRadius         float64
	PullForce            float64
	ShieldDamage         float64
	StripsStealth        bool
	Triggered            bool
	ArmDelayTicks        int
	RemainingVortexTicks int
}

// WormholeBridge is a spatial fold opened by a Relay Warp Frigate anchored to a Recon Probe.
type WormholeBridge struct {
	ID             uint64
	FactionID      string
	WarpFrigateID  string
	OriginPos      ai.Vec2 // Carrier / Flagship entry side
	ExitPos        ai.Vec2 // Frontline Warp Frigate exit side
	Radius         float64
	RemainingTicks int
	IsEmergencyTow bool
}

// ResourceNode wraps an *ai.ResourceNodeView with replenishment metadata.
type ResourceNode struct {
	View            *ai.ResourceNodeView
	MaxCapacity     int
	ReplenishPerMin float64
}

// WreckField wraps an *ai.WreckView with decay timing and origin metadata.
type WreckField struct {
	View                *ai.WreckView
	DestroyedUnitClass  string
	WeightClass         int
	RemainingDecayTicks int
}

// DockedShip tracks a unit physically inside a Flagship or Battalion Command Ship Port Docking Bay.
type DockedShip struct {
	Unit                 *Unit
	RepairRemainingTicks int
	TotalRepairTicks     int
	MetalRequired        int
	MetalPaid            int
	RepairComplete       bool
	AutoRelaunch         bool // false for Flagship (waits for manual redeploy), true for Battalion Command Ship
}

// CarrierBay manages Port Docking Bay repairs and Starboard Deployment Bay staggered launches.
type CarrierBay struct {
	CarrierUnitID       string
	IsFlagship          bool
	Docked              []*DockedShip
	LaunchQueue         []*Unit
	LaunchDebounceTicks int
}

// FactionState tracks one side of a 100W match (symmetric for Basic Match vs. AI and 1v1 PvP).
type FactionState struct {
	FactionID  string
	PlayerID   int
	IsAI       bool
	PresetKey  string
	FlagshipID string
	Resources  map[string]int
	Bays       map[string]*CarrierBay // key: carrier unit ID
	PilotInput PilotInputState
}

// MatchState holds the complete authoritative 60Hz state of a Basic Match / PvP room.
type MatchState struct {
	ModeKey     string
	Tick        uint64
	ArenaWidth  float64
	ArenaHeight float64
	Config      models.ModeConfigSnapshot
	EnvWorld    *envphysics.World

	Units         map[string]*Unit
	Agents        map[string]*ai.Agent
	Squads        map[ai.SquadKey]*ai.SquadState
	Battalions    map[ai.BattalionKey]*ai.BattalionState
	Factions      map[string]*FactionState
	Projectiles   []*Projectile
	Beams         []*ActiveBeam
	CryoClouds    []*CryoCloud
	VortexMines   []*VortexMine
	Wormholes     []*WormholeBridge
	ResourceNodes []*ResourceNode
	Wrecks        []*WreckField

	EventBus *ai.EventBus
	VisCache map[string]map[string]ai.VisibilityState // observerFaction -> unitID -> VisibilityState

	IsGameOver     bool
	WinningFaction string

	// Extension hooks wired cleanly by umbrella.go (Step 3.2) and economy_wreckage.go (Step 3.4)
	UmbrellaInterceptFn func(attackerFaction string, p0, p1 ai.Vec2, damage float64) (bool, ai.Vec2)
	OnUnitDestroyedFn   func(u *Unit)

	nextID uint64
}

// NewMatchState initializes an empty authoritative MatchState from an immutable ModeConfigSnapshot.
func NewMatchState(modeKey string, cfg models.ModeConfigSnapshot, envWorld *envphysics.World) *MatchState {
	arenaW, arenaH := 12000.0, 12000.0
	if envWorld != nil && envWorld.ArenaWidth > 0 && envWorld.ArenaHeight > 0 {
		arenaW = envWorld.ArenaWidth
		arenaH = envWorld.ArenaHeight
	}
	m := &MatchState{
		ModeKey:       modeKey,
		ArenaWidth:    arenaW,
		ArenaHeight:   arenaH,
		Config:        cfg,
		EnvWorld:      envWorld,
		Units:         make(map[string]*Unit, 96),
		Agents:        make(map[string]*ai.Agent, 96),
		Squads:        make(map[ai.SquadKey]*ai.SquadState, 16),
		Battalions:    make(map[ai.BattalionKey]*ai.BattalionState, 6),
		Factions:      make(map[string]*FactionState, 2),
		Projectiles:   make([]*Projectile, 0, 128),
		Beams:         make([]*ActiveBeam, 0, 8),
		CryoClouds:    make([]*CryoCloud, 0, 16),
		VortexMines:   make([]*VortexMine, 0, 32),
		Wormholes:     make([]*WormholeBridge, 0, 4),
		ResourceNodes: make([]*ResourceNode, 0, 20),
		Wrecks:        make([]*WreckField, 0, 32),
		EventBus:      ai.NewEventBus(48),
		VisCache:      make(map[string]map[string]ai.VisibilityState, 2),
	}
	m.UmbrellaInterceptFn = func(attackerFaction string, p0, p1 ai.Vec2, damage float64) (bool, ai.Vec2) {
		return InterceptByUmbrella(m, attackerFaction, p0, p1, damage)
	}
	m.OnUnitDestroyedFn = func(u *Unit) {
		SpawnWreckFromDestroyedUnit(m, u)
		HandleCarrierBayDestruction(m, u)
		HandleWarpFrigateCollapse(m, u)
	}
	return m
}

// NextID issues a monotonic match-local entity ID.
func (m *MatchState) NextID() uint64 {
	m.nextID++
	return m.nextID
}

// NewFactionResources returns a freshly initialized 5-resource treasury seeded from the mode ruleset.
func (m *MatchState) NewFactionResources() map[string]int {
	res := make(map[string]int, len(CanonicalResourceKeys))
	for _, k := range CanonicalResourceKeys {
		res[k] = m.Config.Ruleset.StartingResources[k]
	}
	return res
}

// SpawnUnit instantiates a hydrated Unit + AI Agent from the mode's immutable config snapshot.
// Finite ammo units automatically start full at EffectiveMaxAmmo (> 0).
func (m *MatchState) SpawnUnit(
	factionID string,
	unitClass string,
	pos ai.Vec2,
	battalionID int,
	squadID int,
	slotIndex int,
	isLeader bool,
	homeCarrierID string,
) (*Unit, error) {
	resolved, ok := m.Config.Units[unitClass]
	if !ok {
		return nil, fmt.Errorf("unit_class %q missing from mode %q config snapshot", unitClass, m.ModeKey)
	}
	resolvedCopy := resolved

	idNum := m.NextID()
	unitID := fmt.Sprintf("%s-%s-%d", factionID, unitClass, idNum)
	orbitDir := 1.0
	if idNum%2 == 1 {
		orbitDir = -1.0
	}

	// Canonical finite ammo rule: MaxAmmo > 0 sets both max AND starting ammo; -1 = infinite
	maxAmmo := resolvedCopy.EffectiveMaxAmmo
	startAmmo := maxAmmo

	maxRepairCache := 0.0
	startRepairCache := 0.0
	if unitClass == "aegis_repair" {
		maxRepairCache = 300.0
		startRepairCache = 300.0
	}

	maxCargo := 0
	if resolvedCopy.EffectivePayloadType == "extraction_beam" || unitClass == "supply_tender" {
		maxCargo = m.Config.Ruleset.HarvesterCargoCap
		if maxCargo <= 0 {
			maxCargo = 500
		}
	}

	warpCanisters := 0
	if unitClass == "warp_frigate" {
		if resolvedCopy.EffectivePayloadConfig.MaxCanisters > 0 {
			warpCanisters = resolvedCopy.EffectivePayloadConfig.MaxCanisters
		} else if resolvedCopy.EffectiveMaxAmmo > 0 {
			warpCanisters = resolvedCopy.EffectiveMaxAmmo
		} else if resolvedCopy.WarpCanisterCapacity > 0 {
			warpCanisters = resolvedCopy.WarpCanisterCapacity
		} else {
			warpCanisters = 10
		}
	}

	agent := &ai.Agent{
		ID:                   unitID,
		UnitClass:            unitClass,
		FactionID:            factionID,
		WeightClass:          resolvedCopy.WeightClass,
		BattalionID:          battalionID,
		SquadID:              squadID,
		SlotIndex:            slotIndex,
		IsSquadLeader:        isLeader,
		IsBattalionCommander: unitClass == "battalion_command_ship",
		IsFlagship:           unitClass == "flagship",
		Pos:                  pos,
		OrbitDir:             orbitDir,
		EnvDrag:              1.0,
		CryoSlowMult:         1.0,
		ShieldBase:           resolvedCopy.ShieldBase,
		HullBase:             resolvedCopy.HullBase,
		Shields: models.QuadrantStats{
			Front:     resolvedCopy.ShieldBase,
			Rear:      resolvedCopy.ShieldBase,
			Port:      resolvedCopy.ShieldBase,
			Starboard: resolvedCopy.ShieldBase,
		},
		Hull: models.QuadrantStats{
			Front:     resolvedCopy.HullBase,
			Rear:      resolvedCopy.HullBase,
			Port:      resolvedCopy.HullBase,
			Starboard: resolvedCopy.HullBase,
		},
		CurrentAmmo:      startAmmo,
		MaxAmmo:          maxAmmo,
		ResourceCache:    startRepairCache,
		MaxResourceCache: maxRepairCache,
		MaxCargoLoad:     maxCargo,
		WarpCanisters:    warpCanisters,
		StealthActive:    resolvedCopy.RadarImmunityActive,
		Config:           &resolvedCopy,
	}

	u := &Unit{
		Agent:         agent,
		HomeCarrierID: homeCarrierID,
	}
	if unitClass == "supply_tender" {
		u.HasPreMadeCrates = make(map[string]int)
	}

	m.Units[unitID] = u
	m.Agents[unitID] = agent
	return u, nil
}
