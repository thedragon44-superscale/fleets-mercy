package ai

import (
	"math"

	"space-tactics-server/internal/game/envphysics"
	"space-tactics-server/internal/models"
)

// VisibilityState mirrors the 3-tier Fog of War radar model.
type VisibilityState uint8

const (
	VisibilityShrouded VisibilityState = 0 // Undetected in Fog of War
	VisibilityPinged   VisibilityState = 1 // Radar blip (weight class visible)
	VisibilityClear    VisibilityState = 2 // Direct visual range (full telemetry)
)

// Formation constants (Garage-configurable defaults & emergent overrides).
const (
	FormationWedge       = "WEDGE"
	FormationLineAbreast = "LINE_ABREAST"
	FormationEchelon     = "ECHELON"
	FormationBoxGuard    = "BOX_GUARD"
	FormationWolfpack    = "WOLFPACK"
)

// Squad doctrine constants (Garage-configurable defaults & emergent overrides).
const (
	DoctrineSeek      = "SEEK"
	DoctrineGuard     = "GUARD"
	DoctrineFlank     = "FLANK"
	DoctrineScreen    = "SCREEN"
	DoctrineEscort    = "ESCORT"
	DoctrineBodyguard = "BODYGUARD"
	DoctrineRetreat   = "RETREAT"
)

// Battalion macro command stances (Garage-configurable).
const (
	StanceAggressiveBlitz     = "AGGRESSIVE_BLITZ"
	StanceConsolidatedDefense = "CONSOLIDATED_DEFENSE"
	StanceBalancedHold        = "BALANCED_HOLD"
)

// Active synergy identifiers computed per squad.
const (
	SynergyIronAnvil           = "iron_anvil"
	SynergyGhostStrike         = "ghost_strike"
	SynergyFreezingDisablement = "freezing_disablement"
	SynergyWolfpack            = "wolfpack"
	SynergyIndustrialConvoy    = "industrial_convoy"
)

// AbilityAction identifies non-ballistic or special tactical requests emitted in AgentIntent.
type AbilityAction string

const (
	AbilityNone              AbilityAction = ""
	AbilityDockPort          AbilityAction = "DOCK_PORT"
	AbilityRepairTether      AbilityAction = "REPAIR_TETHER"
	AbilityHarvestNode       AbilityAction = "HARVEST_NODE"
	AbilityOffloadCargo      AbilityAction = "OFFLOAD_CARGO"
	AbilitySalvageWreck      AbilityAction = "SALVAGE_WRECK"
	AbilityResupplyAlly      AbilityAction = "RESUPPLY_ALLY"
	AbilitySowMine           AbilityAction = "SOW_MINE"
	AbilityBoltLandmark      AbilityAction = "BOLT_LANDMARK"
	AbilityOpenWormhole      AbilityAction = "OPEN_WORMHOLE"
	AbilityEmergencyWarpTow  AbilityAction = "EMERGENCY_WARP_TOW"
	AbilityJettisonCargo     AbilityAction = "JETTISON_CARGO"
	AbilityProjectUmbrella   AbilityAction = "PROJECT_UMBRELLA"
	AbilityProjectCloak      AbilityAction = "PROJECT_CLOAK"
)

// TacticalEventKind enumerates Reactive Event Bus signals that drive emergent AI overrides.
type TacticalEventKind string

const (
	EventCapitalShieldCollapse    TacticalEventKind = "capital_shield_collapse"
	EventEnemyShieldCollapse      TacticalEventKind = "enemy_shield_collapse"
	EventSquadLeaderDestroyed     TacticalEventKind = "squad_leader_destroyed"
	EventUnitDestroyed            TacticalEventKind = "unit_destroyed"
	EventBattalionCommandDestroyed TacticalEventKind = "battalion_command_destroyed"
	EventStealthBroken            TacticalEventKind = "stealth_broken"
	EventResourceDiscovered       TacticalEventKind = "resource_discovered"
	EventWreckSpawned             TacticalEventKind = "wreck_spawned"
	EventSupplyTenderDestroyed    TacticalEventKind = "supply_tender_destroyed"
	EventVanguardBreakthrough     TacticalEventKind = "vanguard_breakthrough"
	EventDoctrineOverride         TacticalEventKind = "doctrine_override"
)

// Vec2 is a lightweight 2D spatial vector used across steering, formations, and targeting.
type Vec2 struct {
	X float64
	Y float64
}

func (v Vec2) Add(o Vec2) Vec2    { return Vec2{X: v.X + o.X, Y: v.Y + o.Y} }
func (v Vec2) Sub(o Vec2) Vec2    { return Vec2{X: v.X - o.X, Y: v.Y - o.Y} }
func (v Vec2) Scale(s float64) Vec2 { return Vec2{X: v.X * s, Y: v.Y * s} }
func (v Vec2) LenSq() float64     { return v.X*v.X + v.Y*v.Y }
func (v Vec2) Len() float64       { return math.Hypot(v.X, v.Y) }
func (v Vec2) Dist(o Vec2) float64 { return math.Hypot(o.X-v.X, o.Y-v.Y) }
func (v Vec2) AngleTo(o Vec2) float64 {
	return math.Atan2(o.Y-v.Y, o.X-v.X)
}
func (v Vec2) Norm() Vec2 {
	l := v.Len()
	if l <= 1e-9 {
		return Vec2{}
	}
	return Vec2{X: v.X / l, Y: v.Y / l}
}

// NormalizeAngle wraps an angle in radians into [-pi, pi].
func NormalizeAngle(a float64) float64 {
	return math.Mod(a+math.Pi*3, math.Pi*2) - math.Pi
}

// AngleDiffAbs returns the shortest angular distance in radians [0, pi].
func AngleDiffAbs(a, b float64) float64 {
	return math.Abs(NormalizeAngle(b - a))
}

// RotateAngleStep steps current angle toward target by at most maxStep radians.
func RotateAngleStep(current, target, maxStep float64) float64 {
	diff := NormalizeAngle(target - current)
	if math.Abs(diff) <= maxStep {
		return target
	}
	if diff > 0 {
		return current + maxStep
	}
	return current - maxStep
}

// AgentIntent is the pure tactical decision output emitted by the AI engine each tick.
// The owning room applies thruster physics, weapon payloads, docking, and logistics from this intent.
type AgentIntent struct {
	AIState         string
	ActiveDoctrine  string
	DesiredVel      Vec2
	DesiredAngle    float64
	TurnRateMult    float64
	WantsFire       bool
	Ability         AbilityAction
	AbilityTargetID string
	AbilityPos      Vec2
	TargetUnitID    string
	TargetNodeID    uint32
	TargetWreckID   uint32
}

// Agent is the mode-agnostic per-unit runtime view passed into the AI engine.
type Agent struct {
	// Identity & Hierarchy
	ID                   string
	UnitClass            string
	FactionID            string
	WeightClass          int
	BattalionID          int
	SquadID              int
	SlotIndex            int
	IsSquadLeader        bool
	IsBattalionCommander bool
	IsFlagship           bool
	IsPiloted            bool
	IsDestroyed          bool
	IsDocked             bool
	IsStationaryBolted   bool

	// Spatial & Kinematics
	Pos        Vec2
	Vel        Vec2
	Angle      float64
	SweepPhase float64
	OrbitDir   float64 // +1.0 or -1.0 (deterministic per unit)
	EnvDrag    float64 // 0..1 multiplier from envphysics (defaults to 1.0)

	// Vitals (4-quadrant model)
	Shields    models.QuadrantStats
	Hull       models.QuadrantStats
	ShieldBase float64
	HullBase   float64

	// Finite Ammo, Logistics Caches & Warp Canisters
	CurrentAmmo      int     // -1 when infinite; >= 0 when finite
	MaxAmmo          int     // -1 = infinite; > 0 = max & starting ammo
	ResourceCache    float64 // Repair nanite / Metal cache on Aegis Repair or carrier bay
	MaxResourceCache float64
	CargoLoad        int
	MaxCargoLoad     int
	CargoResourceKey string
	WarpCanisters    int

	// Combat Status Flags
	StealthActive        bool
	EnvStealthed         bool
	CloakedByJammer      bool
	IonDisabledTicks     int
	CryoSlowMult         float64 // 1.0 = normal; < 1.0 = slowed
	UmbrellaActive       bool    // Exclusive to aegis_wall
	ConserveAmmoMode     bool    // Set when Supply Tender lost and ammo low
	StrafeResetTicks     int     // Internal timer for hit-and-run / siege loop phases
	OpportunityTargetID  string
	OpportunityUntilTick uint64
	HuntPos              Vec2
	HuntUntilTick        uint64

	// Persistent Tactical Links
	BuddyID      string
	AnchorUnitID string
	DockTargetID string
	TargetNodeID uint32
	TargetWreckID uint32

	// Mode-Resolved Immutable Config
	Config *models.ResolvedModeUnitConfig

	// Output written each tick by the AI engine
	Intent AgentIntent
}

// TotalShields returns the sum of all 4 shield quadrants.
func (a *Agent) TotalShields() float64 {
	return a.Shields.Front + a.Shields.Rear + a.Shields.Port + a.Shields.Starboard
}

// ShieldRatio returns average remaining shields across all 4 quadrants in [0, 1].
func (a *Agent) ShieldRatio() float64 {
	if a.ShieldBase <= 0 {
		return 0
	}
	return math.Max(0, math.Min(1, a.TotalShields()/(a.ShieldBase*4.0)))
}

// FrontShieldRatio returns front shield fraction in [0, 1] (critical for Aegis Wall umbrella).
func (a *Agent) FrontShieldRatio() float64 {
	if a.ShieldBase <= 0 {
		return 0
	}
	return math.Max(0, math.Min(1, a.Shields.Front/a.ShieldBase))
}

// ShieldsBroken reports whether shields have collapsed (front == 0 for umbrella wall, total <= 0 otherwise).
func (a *Agent) ShieldsBroken() bool {
	if a.ShieldBase <= 0 {
		return false
	}
	if a.Config != nil && a.Config.EffectivePayloadType == "umbrella_shield_emitter" {
		return a.Shields.Front <= 0.01
	}
	return a.TotalShields() <= 0.01
}

// MinHullRatio returns the lowest hull quadrant fraction in [0, 1].
func (a *Agent) MinHullRatio() float64 {
	if a.HullBase <= 0 {
		return 1
	}
	minH := math.Min(math.Min(a.Hull.Front, a.Hull.Rear), math.Min(a.Hull.Port, a.Hull.Starboard))
	return math.Max(0, math.Min(1, minH/a.HullBase))
}

// AmmoRatio returns finite ammo remaining in [0, 1], or 1.0 for infinite-ammo units.
func (a *Agent) AmmoRatio() float64 {
	if a.MaxAmmo <= 0 {
		return 1.0
	}
	return math.Max(0, math.Min(1, float64(a.CurrentAmmo)/float64(a.MaxAmmo)))
}

// IsOutOfAmmo reports true only for finite-ammo units with 0 shots remaining.
func (a *Agent) IsOutOfAmmo() bool {
	return a.MaxAmmo > 0 && a.CurrentAmmo <= 0
}

// EffectiveSpeed returns current movement speed scaled by environmental drag and cryo effects.
func (a *Agent) EffectiveSpeed() float64 {
	base := 1.5
	if a.Config != nil && a.Config.Speed > 0 {
		base = a.Config.Speed
	}
	drag := a.EnvDrag
	if drag <= 0 {
		drag = 1.0
	}
	cryo := a.CryoSlowMult
	if cryo <= 0 {
		cryo = 1.0
	}
	scale := math.Max(0.2, drag*cryo)
	return base * scale
}

// EffectiveTurnRateRadPerTick converts rad/s from unit_templates into rad/tick at 60Hz.
func (a *Agent) EffectiveTurnRateRadPerTick() float64 {
	if a.Config == nil || a.Config.TurnRate <= 0 {
		return 0.08
	}
	if a.Config.TurnRate > 0.8 {
		return a.Config.TurnRate / 60.0
	}
	return a.Config.TurnRate
}

// SquadKey uniquely identifies a squad within a faction and battalion.
type SquadKey struct {
	FactionID   string
	BattalionID int
	SquadID     int
}

// SquadState holds a squad's Garage defaults, active emergent overrides, synergies, and morale tracking.
type SquadState struct {
	Key                   SquadKey
	LeaderID              string
	DeputyOrder           []string // Ordered fallback unit IDs when LeaderID is destroyed
	DefaultFormation      string
	DefaultDoctrine       string
	ActiveFormation       string
	ActiveDoctrine        string
	OverrideKey           string
	OverridePriority      int
	OverrideHoldUntilTick uint64
	OverrideAnchorUnitID  string
	OverrideTargetUnitID  string
	OverrideTargetPos     Vec2
	InitialMemberCount    int
	RecentDeathTicks      []uint64
	FocusTargetID         string
	ActiveSynergies       map[string]bool
	BuddyPairs            map[string]string // sourceUnitID -> targetUnitID
}

// HasActiveOverride reports whether an emergent event override is currently holding this squad.
func (s *SquadState) HasActiveOverride(tick uint64) bool {
	return s.OverrideKey != "" && tick < s.OverrideHoldUntilTick
}

// BattalionKey uniquely identifies a battalion within a faction.
type BattalionKey struct {
	FactionID   string
	BattalionID int
}

// BattalionState tracks a regional Battalion Command Ship, its stance, relay state, and sector kills.
type BattalionState struct {
	Key             BattalionKey
	CommandShipID   string
	CommandStance   string // AGGRESSIVE_BLITZ, CONSOLIDATED_DEFENSE, BALANCED_HOLD
	SquadIDs        []int
	RelayActive     bool
	SectorKillTicks []uint64
	Centroid        Vec2
}

// ResourceNodeView is a read-only snapshot of a harvestable macro-resource node.
type ResourceNodeView struct {
	ID           uint32
	ResourceKey  string // metal, ore, isotopes, plasma_gas, graviton_cores
	Pos          Vec2
	Radius       float64
	CurrentStock int
	Depleted     bool
	DiscoveredBy map[string]bool // factionID -> discovered via Recon/visual
}

// WreckView is a read-only snapshot of a battlefield wreckage field salvageable exclusively by Supply Tenders.
type WreckView struct {
	ID                uint32
	Pos               Vec2
	StructuralMetal   int
	StructuralOre     int
	PreservedAmmo     map[string]int // unit_class -> pre-made ammo crates
	ClaimedByTenderID string
	FullySalvaged     bool
}

// HasPremadeAmmo reports whether the wreck holds intact unspent ammunition crates.
func (w *WreckView) HasPremadeAmmo() bool {
	for _, qty := range w.PreservedAmmo {
		if qty > 0 {
			return true
		}
	}
	return false
}

// TacticalEvent is emitted into EventBus when notable battlefield state changes occur.
type TacticalEvent struct {
	Tick       uint64
	Kind       TacticalEventKind
	FactionID  string // Faction affected (or observer faction for discovery/breach events)
	SourceID   string
	TargetID   string
	UnitClass  string
	BattalionID int
	SquadID    int
	Pos        Vec2
	Message    string
}

// EventLogEntry is a lightweight HUD-ready notification emitted by the Reactive Event Bus.
type EventLogEntry struct {
	Tick      uint64            `json:"tick"`
	FactionID string            `json:"factionId"`
	Kind      TacticalEventKind `json:"kind"`
	Message   string            `json:"message"`
}

// EventBus collects per-tick reactive triggers and maintains a bounded HUD event feed.
type EventBus struct {
	Pending    []TacticalEvent
	RecentLogs []EventLogEntry
	MaxLogs    int
}

// NewEventBus initializes a reactive event bus with a bounded tactical log buffer.
func NewEventBus(maxLogs int) *EventBus {
	if maxLogs <= 0 {
		maxLogs = 32
	}
	return &EventBus{
		Pending:    make([]TacticalEvent, 0, 32),
		RecentLogs: make([]EventLogEntry, 0, maxLogs),
		MaxLogs:    maxLogs,
	}
}

// Emit enqueues a tactical event for processing on the current tick's emergent override pass.
func (b *EventBus) Emit(ev TacticalEvent) {
	b.Pending = append(b.Pending, ev)
	if ev.Message != "" {
		b.AppendLog(EventLogEntry{
			Tick:      ev.Tick,
			FactionID: ev.FactionID,
			Kind:      ev.Kind,
			Message:   ev.Message,
		})
	}
}

// AppendLog pushes a formatted tactical entry into the bounded HUD feed.
func (b *EventBus) AppendLog(entry EventLogEntry) {
	b.RecentLogs = append(b.RecentLogs, entry)
	if len(b.RecentLogs) > b.MaxLogs {
		excess := len(b.RecentLogs) - b.MaxLogs
		b.RecentLogs = b.RecentLogs[excess:]
	}
}

// DrainPending returns all events queued since the previous tick and clears the pending slice.
func (b *EventBus) DrainPending() []TacticalEvent {
	if len(b.Pending) == 0 {
		return nil
	}
	out := make([]TacticalEvent, len(b.Pending))
	copy(out, b.Pending)
	b.Pending = b.Pending[:0]
	return out
}

// WorldContext bundles all read-only match state required by the 60Hz AI tick.
type WorldContext struct {
	Tick          uint64
	ArenaWidth    float64
	ArenaHeight   float64
	EnvWorld      *envphysics.World
	Agents        map[string]*Agent
	Squads        map[SquadKey]*SquadState
	Battalions    map[BattalionKey]*BattalionState
	ResourceNodes []*ResourceNodeView
	Wrecks        []*WreckView
	EventBus      *EventBus
	Config        models.ModeConfigSnapshot
	VisibilityFn  func(observerFaction string, targetUnitID string) VisibilityState
}

// GetVisibility safely queries Fog-of-War visibility (defaults to Clear when fog is disabled or VisibilityFn is nil).
func (w *WorldContext) GetVisibility(observerFaction, targetUnitID string) VisibilityState {
	if !w.Config.Ruleset.FogOfWarEnabled || w.VisibilityFn == nil {
		return VisibilityClear
	}
	return w.VisibilityFn(observerFaction, targetUnitID)
}

// HasLineOfSight checks whether universal environmental terrain blocks direct fire between a and b.
func (w *WorldContext) HasLineOfSight(a, b Vec2) bool {
	if w.EnvWorld == nil {
		return true
	}
	return w.EnvWorld.HasLineOfSight(envphysics.Vec2{X: a.X, Y: a.Y}, envphysics.Vec2{X: b.X, Y: b.Y})
}

// GetTrigger fetches an enabled mode emergent trigger by key.
func (w *WorldContext) GetTrigger(key string) (models.ModeEmergentTrigger, bool) {
	tr, ok := w.Config.Triggers[key]
	if !ok || !tr.Enabled {
		return models.ModeEmergentTrigger{}, false
	}
	return tr, true
}
