package models

import (
	"encoding/json"
	"time"
)

// ValidWeaponPayloadTypes enumerates the canonical weapon/ability delivery types
// enforced by Migration 008 CHECK constraints on unit_templates & mode_unit_ai_configs.
var ValidWeaponPayloadTypes = map[string]bool{
	"none":                    true,
	"kinetic_laser":           true,
	"kinetic_rotary":          true,
	"ion_pulse":               true,
	"railgun_slug":            true,
	"torpedo_explosive":       true,
	"cryo_flak_shell":         true,
	"graviton_mine":           true,
	"heavy_artillery":         true,
	"beam_raycast":            true,
	"sabotage_pulse":          true,
	"repair_nanite_beam":      true,
	"umbrella_shield_emitter": true,
	"extraction_beam":         true,
	"resupply_tether":         true,
}

// PayloadConfig stores typed delivery parameters decoded from payload_config JSONB.
type PayloadConfig struct {
	// Ballistic / damage multipliers & burst behavior
	ShieldMult         float64        `json:"shield_mult,omitempty"`
	HullMult           float64        `json:"hull_mult,omitempty"`
	ArmorPierce        float64        `json:"armor_pierce,omitempty"`
	BurstCount         int            `json:"burst_count,omitempty"`
	FireCycleSec       float64        `json:"fire_cycle_sec,omitempty"`
	CooldownSec        float64        `json:"cooldown_sec,omitempty"`
	SustainedFireSec   float64        `json:"sustained_fire_sec,omitempty"`
	CoolingSec         float64        `json:"cooling_sec,omitempty"`
	AmmoRecipe         map[string]int `json:"ammo_recipe,omitempty"`

	// Ion / Stealth status parameters
	IonDisableSec      float64 `json:"ion_disable_sec,omitempty"`
	FreezeShieldRegen  bool    `json:"freeze_shield_regen,omitempty"`
	DecloakOnFire      bool    `json:"decloak_on_fire,omitempty"`
	StealthRecoverySec float64 `json:"stealth_recovery_sec,omitempty"`

	// Explosive Torpedo & Cryo-Flak cloud parameters
	AoERadius           float64 `json:"aoe_radius,omitempty"`
	InterceptableByCryo bool    `json:"interceptable_by_cryo,omitempty"`
	CloudRadius         float64 `json:"cloud_radius,omitempty"`
	CloudDurationSec    float64 `json:"cloud_duration_sec,omitempty"`
	SlowMult            float64 `json:"slow_mult,omitempty"`
	CooldownPenaltyMult float64 `json:"cooldown_penalty_mult,omitempty"`
	ShieldBypassDPS     float64 `json:"shield_bypass_dps,omitempty"`
	InterceptsTorpedoes bool    `json:"intercepts_torpedoes,omitempty"`

	// Graviton Vortex Mine parameters
	MineTriggerRadius float64 `json:"mine_trigger_radius,omitempty"`
	VortexRadius      float64 `json:"vortex_radius,omitempty"`
	VortexDurationSec float64 `json:"vortex_duration_sec,omitempty"`
	VortexPullForce   float64 `json:"vortex_pull_force,omitempty"`
	ShieldDamage      float64 `json:"shield_damage,omitempty"`
	HullDamage        float64 `json:"hull_damage,omitempty"`
	StripsStealth     bool    `json:"strips_stealth,omitempty"`

	// Continuous Raycast Beam parameters (Flagship & Battalion Command Ship)
	BeamDurationSec        float64 `json:"beam_duration_sec,omitempty"`
	BeamCooldownSec        float64 `json:"beam_cooldown_sec,omitempty"`
	BeamWidth              float64 `json:"beam_width,omitempty"`
	BeamRange              float64 `json:"beam_range,omitempty"`
	Piercing               bool    `json:"piercing,omitempty"`
	DropsFrontShieldOnFire bool    `json:"drops_front_shield_on_fire,omitempty"`

	// Exclusive Aegis Wall Projected Umbrella Shield parameters
	UmbrellaExclusive      bool    `json:"umbrella_exclusive,omitempty"`
	UmbrellaRadius         float64 `json:"umbrella_radius,omitempty"`
	UmbrellaArcDeg         float64 `json:"umbrella_arc_deg,omitempty"`
	BlocksEnemyProjectiles bool    `json:"blocks_enemy_projectiles,omitempty"`
	BlocksEnemyBeams       bool    `json:"blocks_enemy_beams,omitempty"`
	FriendlyPassThrough    bool    `json:"friendly_pass_through,omitempty"`

	// Field Repair (Aegis Repair Corvette)
	RepairRange                 float64 `json:"repair_range,omitempty"`
	RepairHullPerSec            float64 `json:"repair_hull_per_sec,omitempty"`
	RepairShieldPerSec          float64 `json:"repair_shield_per_sec,omitempty"`
	ReconstructShatteredShields bool    `json:"reconstruct_shattered_shields,omitempty"`
	MetalCostPerSec             float64 `json:"metal_cost_per_sec,omitempty"`

	// Harvesting (Mining Barge, Plasma Skimmer, Grav Extractor)
	ExtractRange         float64  `json:"extract_range,omitempty"`
	ResourceKeys         []string `json:"resource_keys,omitempty"`
	NebulaImmune         bool     `json:"nebula_immune,omitempty"`
	SingularityInterface bool     `json:"singularity_interface,omitempty"`

	// Logistics & Wreckage Salvage (Supply Tender)
	TetherRange          float64 `json:"tether_range,omitempty"`
	SalvageRange         float64 `json:"salvage_range,omitempty"`
	SynthDelaySec        float64 `json:"synth_delay_sec,omitempty"`
	InstantCrateTransfer bool    `json:"instant_crate_transfer,omitempty"`

	// Electronic Warfare Cloak Blanket (Specter Jammer)
	CloakRadius    float64 `json:"cloak_radius,omitempty"`
	MinShieldRatio float64 `json:"min_shield_ratio,omitempty"`

	// Strategic Wormhole Generator (Warp Frigate)
	MaxCanisters        int     `json:"max_canisters,omitempty"`
	WormholeRadius      float64 `json:"wormhole_radius,omitempty"`
	CollapseBlastRadius float64 `json:"collapse_blast_radius,omitempty"`
	CollapseBlastDamage float64 `json:"collapse_blast_damage,omitempty"`
}

// WreckageProfile defines structural metal/ore recovery and volatile death blasts.
type WreckageProfile struct {
	BaseMetal           int     `json:"base_metal"`
	BaseOre             int     `json:"base_ore"`
	PreservesAmmo       bool    `json:"preserves_ammo"`
	VolatileBlastRadius float64 `json:"volatile_blast_radius"`
	VolatileBlastDamage float64 `json:"volatile_blast_damage"`
}

// UnitHardwareMeta caches the Migration 008 universal hardware columns from unit_templates.
type UnitHardwareMeta struct {
	UnitClass          string          `json:"unitClass"`
	WeaponPayloadType  string          `json:"weaponPayloadType"`
	PayloadConfigRaw   json.RawMessage `json:"payloadConfigRaw,omitempty"`
	PayloadConfig      PayloadConfig   `json:"payloadConfig"`
	WreckageProfileRaw json.RawMessage `json:"wreckageProfileRaw,omitempty"`
	WreckageProfile    WreckageProfile `json:"wreckageProfile"`
	BaseAmmoCapacity   int             `json:"baseAmmoCapacity"`
}

// GameModeRuleset maps 1:1 to PostgreSQL game_mode_rulesets.
type GameModeRuleset struct {
	ModeKey                   string          `json:"modeKey"`
	DisplayName               string          `json:"displayName"`
	FleetWeightCap            int             `json:"fleetWeightCap"`
	MaxBattalions             int             `json:"maxBattalions"`
	MaxSquads                 int             `json:"maxSquads"`
	RepairTime1WSec           float64         `json:"repairTime1WSec"`
	RepairTime2WSec           float64         `json:"repairTime2WSec"`
	RepairTime3WSec           float64         `json:"repairTime3WSec"`
	RepairTime4WSec           float64         `json:"repairTime4WSec"`
	RepairTime5WSec           float64         `json:"repairTime5WSec"`
	RepairMetalPerWeight      int             `json:"repairMetalPerWeight"`
	FlagshipBayAutoRelaunch   bool            `json:"flagshipBayAutoRelaunch"`
	BattalionBayAutoRelaunch  bool            `json:"battalionBayAutoRelaunch"`
	StaggeredLaunchDelayTicks int             `json:"staggeredLaunchDelayTicks"`
	HarvesterCycleSec         float64         `json:"harvesterCycleSec"`
	HarvesterYieldPerCycle    int             `json:"harvesterYieldPerCycle"`
	HarvesterCargoCap         int             `json:"harvesterCargoCap"`
	WreckageDecaySec          float64         `json:"wreckageDecaySec"`
	StartingResources         map[string]int  `json:"startingResources"`
	FogOfWarEnabled           bool            `json:"fogOfWarEnabled"`
	CustomRules               json.RawMessage `json:"customRules,omitempty"`
	UpdatedAt                 time.Time       `json:"updatedAt"`
}

// RepairTimeForWeight returns the canonical repair duration (in seconds) for a unit's weight class (1W..5W).
func (r GameModeRuleset) RepairTimeForWeight(weightClass int) float64 {
	switch weightClass {
	case 1:
		return r.RepairTime1WSec
	case 2:
		return r.RepairTime2WSec
	case 3:
		return r.RepairTime3WSec
	case 4:
		return r.RepairTime4WSec
	case 5:
		return r.RepairTime5WSec
	default:
		if weightClass <= 1 {
			return r.RepairTime1WSec
		}
		return r.RepairTime5WSec
	}
}

// ModeUnitAIConfig maps 1:1 to PostgreSQL mode_unit_ai_configs.
type ModeUnitAIConfig struct {
	ModeKey                string          `json:"modeKey"`
	UnitClass              string          `json:"unitClass"`
	CombatDoctrine         string          `json:"combatDoctrine"`
	TargetingProfile       string          `json:"targetingProfile"`
	RetreatPolicy          string          `json:"retreatPolicy"`
	SupportRoutine         string          `json:"supportRoutine"`
	AggroRange             float64         `json:"aggroRange"`
	LeashRange             float64         `json:"leashRange"`
	RetreatThreshold       float64         `json:"retreatThreshold"`
	PreferredStandoffRatio float64         `json:"preferredStandoffRatio"`
	HazardAversion         float64         `json:"hazardAversion"`
	OverrideAmmoCapacity   *int            `json:"overrideAmmoCapacity,omitempty"`
	OverridePayloadType    *string         `json:"overridePayloadType,omitempty"`
	OverridePayloadConfig  json.RawMessage `json:"overridePayloadConfig,omitempty"`
	OverrideDPS            *float64        `json:"overrideDps,omitempty"`
	OverrideMaxCooldown    *int            `json:"overrideMaxCooldown,omitempty"`
	ExtraParams            json.RawMessage `json:"extraParams,omitempty"`
	UpdatedAt              time.Time       `json:"updatedAt"`
}

// ResolvedModeUnitConfig combines mode_unit_ai_configs with universal unit_templates
// hardware stats into an immutable, 60Hz-ready unit configuration.
type ResolvedModeUnitConfig struct {
	AI ModeUnitAIConfig `json:"ai"`

	// Universal physical baselines inherited from unit_templates
	WeightClass              int     `json:"weightClass"`
	ShieldBase               float64 `json:"shieldBase"`
	HullBase                 float64 `json:"hullBase"`
	ShieldRegenRate          float64 `json:"shieldRegenRate"`
	ShieldRechargeDelayTicks int     `json:"shieldRechargeDelayTicks"`
	ArmorMitigation          float64 `json:"armorMitigation"`
	Speed                    float64 `json:"speed"`
	StrafingSpeed            float64 `json:"strafingSpeed"`
	TurnRate                 float64 `json:"turnRate"`
	AngularVelocity          float64 `json:"angularVelocity"`
	LateralThrustPower       float64 `json:"lateralThrustPower"`
	ReverseThrustPower       float64 `json:"reverseThrustPower"`
	DriftCoefficient         float64 `json:"driftCoefficient"`
	AccelerationCurve        float64 `json:"accelerationCurve"`
	BrakingThrustPower       float64 `json:"brakingThrustPower"`
	InertialDamping          float64 `json:"inertialDamping"`
	VisionRange              int     `json:"visionRange"`
	SensorRange              float64 `json:"sensorRange"`
	ProjectileRange          float64 `json:"projectileRange"`
	ProjectileSpeed          float64 `json:"projectileSpeed"`
	OptimalRange             float64 `json:"optimalRange"`
	MaxRange                 float64 `json:"maxRange"`
	EngagementRangeCap       float64 `json:"engagementRangeCap"`
	MaxThermalCapacity       float64 `json:"maxThermalCapacity"`
	RadarImmunityActive      bool    `json:"radarImmunityActive"`
	StealthRecoverySec       float64 `json:"stealthRecoverySec"`
	ResourceHarvestingType   int     `json:"resourceHarvestingType"`
	WarpCanisterCapacity     int     `json:"warpCanisterCapacity"`
	RequiresReconTelemetry   bool    `json:"requiresReconTelemetry"`
	PortDockingBayStatus     bool    `json:"portDockingBayStatus"`
	StarboardDeploymentBay   bool    `json:"starboardDeploymentBay"`

	// Mode-resolved weapon, ammo & wreckage fields (overrides applied when non-null)
	EffectivePayloadType   string          `json:"effectivePayloadType"`
	EffectivePayloadConfig PayloadConfig   `json:"effectivePayloadConfig"`
	EffectiveMaxAmmo       int             `json:"effectiveMaxAmmo"` // -1 = infinite; > 0 = max & starting ammo
	EffectiveDPS           float64         `json:"effectiveDps"`
	EffectiveMaxCooldown   int             `json:"effectiveMaxCooldown"`
	WreckageProfile        WreckageProfile `json:"wreckageProfile"`
}

// ModeEmergentTrigger maps 1:1 to PostgreSQL mode_emergent_triggers.
type ModeEmergentTrigger struct {
	ModeKey        string          `json:"modeKey"`
	TriggerKey     string          `json:"triggerKey"`
	Enabled        bool            `json:"enabled"`
	Priority       int             `json:"priority"`
	MinHoldSec     float64         `json:"minHoldSec"`
	ThresholdValue float64         `json:"thresholdValue"`
	Radius         float64         `json:"radius"`
	Params         json.RawMessage `json:"params,omitempty"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

// BuddyLink declares an explicit 1-to-1 support tether inside a squad (by slot index).
type BuddyLink struct {
	SourceSlot int `json:"sourceSlot"`
	TargetSlot int `json:"targetSlot"`
}

// PresetBattalion defines a battalion command assignment inside a preset or Garage loadout.
type PresetBattalion struct {
	BattalionID   int      `json:"battalionId"`
	CommandStance string   `json:"commandStance"` // AGGRESSIVE_BLITZ, CONSOLIDATED_DEFENSE, BALANCED_HOLD
	Escorts       []string `json:"escorts"`
	SquadIDs      []int    `json:"squadIds"`
}

// PresetSquad defines a hotkey squad roster, leader, default formation/doctrine, and buddy links.
type PresetSquad struct {
	SquadID          int         `json:"squadId"`
	BattalionID      int         `json:"battalionId"` // 0 = Flagship bay, 1..2 = Battalion Command Ship
	LeaderSlot       int         `json:"leaderSlot"`
	DefaultFormation string      `json:"defaultFormation"` // WEDGE, LINE_ABREAST, ECHELON, BOX_GUARD
	DefaultDoctrine  string      `json:"defaultDoctrine"`  // SEEK, GUARD, FLANK, SCREEN, ESCORT
	Units            []string    `json:"units"`
	BuddyLinks       []BuddyLink `json:"buddyLinks,omitempty"`
}

// ModeFleetPreset maps 1:1 to PostgreSQL mode_fleet_presets (100W Enemy AI fleets).
type ModeFleetPreset struct {
	ModeKey          string            `json:"modeKey"`
	PresetKey        string            `json:"presetKey"`
	DisplayName      string            `json:"displayName"`
	Description      string            `json:"description"`
	TotalWeight      int               `json:"totalWeight"`
	SpawnWeight      int               `json:"spawnWeight"`
	FleetComposition map[string]int    `json:"fleetComposition"`
	Battalions       []PresetBattalion `json:"battalions"`
	Squads           []PresetSquad     `json:"squads"`
	Enabled          bool              `json:"enabled"`
	UpdatedAt        time.Time         `json:"updatedAt"`
}

// LoadoutTacticalConfig maps to player_loadouts.tactical_config JSONB for Garage customization.
type LoadoutTacticalConfig struct {
	Battalions []PresetBattalion `json:"battalions,omitempty"`
	Squads     []PresetSquad     `json:"squads,omitempty"`
}

// ModeConfigSnapshot is an immutable deep copy frozen at room startup so the 60Hz loop
// reads all mode rules, unit AI profiles, emergent triggers, and presets lock-free.
type ModeConfigSnapshot struct {
	Ruleset      GameModeRuleset                      `json:"ruleset"`
	Units        map[string]ResolvedModeUnitConfig    `json:"units"`        // key: unit_class
	Triggers     map[string]ModeEmergentTrigger       `json:"triggers"`     // key: trigger_key
	FleetPresets []ModeFleetPreset                    `json:"fleetPresets"` // enabled presets
}
