package models

import "time"

// SPARuleset mirrors the PostgreSQL spa_rulesets table for Space Pirate's Arena.
type SPARuleset struct {
	RulesetID               int       `json:"rulesetId"`
	Name                    string    `json:"name"`
	ArenaWidth              float64   `json:"arenaWidth"`
	ArenaHeight             float64   `json:"arenaHeight"`
	TargetClusterCount      int       `json:"targetClusterCount"`
	StartingResource        int32     `json:"startingResource"`
	MaxResourceMeter        int32     `json:"maxResourceMeter"`
	MaxActiveUnitsPerSeat   int       `json:"maxActiveUnitsPerSeat"`
	CargoDropTTLSec         float64   `json:"cargoDropTtlSec"`
	BaseOffloadRadius       float64   `json:"baseOffloadRadius"`
	SquadCostMultiplier     float64   `json:"squadCostMultiplier"`
	BattalionCostMultiplier float64   `json:"battalionCostMultiplier"`
	DeployCooldownTicks     int       `json:"deployCooldownTicks"`
	CountdownSec            int       `json:"countdownSec"`
	BaseShieldRegenPerSec   float64   `json:"baseShieldRegenPerSec"`
	BaseRegenDelaySec       float64   `json:"baseRegenDelaySec"`
	IsActive                bool      `json:"isActive"`
	UpdatedAt               time.Time `json:"updatedAt"`

	// Beta Game Conditions & Dollar Capital Levers
	EnableCapitalVictory         bool    `json:"enableCapitalVictory"`
	EnableBaseDestructionVictory bool    `json:"enableBaseDestructionVictory"`
	EnableBankruptcyElimination  bool    `json:"enableBankruptcyElimination"`
	MatchTimeLimitSec            int     `json:"matchTimeLimitSec"`
	TiebreakerMode               string  `json:"tiebreakerMode"` // "highest_capital", "highest_base_hp", "sudden_death"
	PassiveCapitalPerSec         int32   `json:"passiveCapitalPerSec"`
	CargoDropPct                 float64 `json:"cargoDropPct"`
	FullCargoOffloadBonusPct     float64 `json:"fullCargoOffloadBonusPct"`
	MinPlayersToStart            int     `json:"minPlayersToStart"`
	BaseSafeZoneRadius           float64 `json:"baseSafeZoneRadius"`
	BasePointDefenseEnabled      bool    `json:"basePointDefenseEnabled"`
}

// SPAResource mirrors the PostgreSQL spa_resources table.
type SPAResource struct {
	ResourceKey        string   `json:"resourceKey"`
	EnumCode           int16    `json:"enumCode"`
	DisplayName        string   `json:"displayName"`
	Tier               string   `json:"tier"`
	TierRank           int      `json:"tierRank"`           // 1 (Metal) .. 5 (Graviton Core)
	DollarValuePerUnit int32    `json:"dollarValuePerUnit"` // Authoritative $ payout per harvested unit
	AllowedObjectTypes []string `json:"allowedObjectTypes"` // Celestial archetypes allowed to yield this resource
	HarvesterUnitClass string   `json:"harvesterUnitClass"`
	YieldPerSec        int32    `json:"yieldPerSec"`
	MaxCargoValue      int32    `json:"maxCargoValue"` // Deprecated: harvester SPAUnitConfig.CargoCapacity is authoritative
	SpawnWeight        int      `json:"spawnWeight"`
	ColorHex           string   `json:"colorHex"`
}

// SPAUnitConfig mirrors the PostgreSQL spa_unit_configs table.
type SPAUnitConfig struct {
	UnitClass           string  `json:"unitClass"`
	DisplayName         string  `json:"displayName"`
	RoleTag             string  `json:"roleTag"`
	WeightClass         int     `json:"weightClass"`
	ResourceCost        int32   `json:"resourceCost"`
	IsBase              bool    `json:"isBase"`
	UnifiedVitals       bool    `json:"unifiedVitals"`
	IsHarvester         bool    `json:"isHarvester"`
	IsCommandShip       bool    `json:"isCommandShip"`
	CargoCapacity       int32   `json:"cargoCapacity"`
	HarvestRatePerSec   int32   `json:"harvestRatePerSec"`
	AIBehavior          string  `json:"aiBehavior"`
	ProjType            string  `json:"projType"`
	CanFire             bool    `json:"canFire"`
	ShieldBase          float64 `json:"shieldBase"`
	HullBase            float64 `json:"hullBase"`
	Speed               float64 `json:"speed"`
	TurnRate            float64 `json:"turnRate"`
	DamagePerShot       float64 `json:"damagePerShot"`
	MaxCooldown         int     `json:"maxCooldown"`
	ProjectileSpeed     float64 `json:"projectileSpeed"`
	ProjectileRange     float64 `json:"projectileRange"`
	OptimalRange        float64 `json:"optimalRange"`
	MaxAmmo             int     `json:"maxAmmo"`
	CryoRadius          float64 `json:"cryoRadius"`
	CryoDurationSeconds float64 `json:"cryoDurationSeconds"`
	CryoSlowFactor      float64 `json:"cryoSlowFactor"`
	RallyAuraRadius     float64 `json:"rallyAuraRadius"`
	IsEnabled           bool    `json:"isEnabled"`
}

// SPASquadComp defines one deployable Squad Comp inside an Arena Loadout (slots 1..4).
type SPASquadComp struct {
	ID         int      `json:"id"`
	Name       string   `json:"name"`
	Formation  string   `json:"formation"` // "wedge", "line", "flank", "guard"
	Doctrine   string   `json:"doctrine"`  // "skirmish_seek", "raid_harvesters", "escort_harvesters", "assault_base"
	LeaderSlot int      `json:"leaderSlot"`
	Units      []string `json:"units"`
}

// SPABattalionComp defines one deployable Battalion Comp inside an Arena Loadout (slots 1..2).
type SPABattalionComp struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Stance      string   `json:"stance"`      // "vanguard", "siege", "defensive"
	CommandUnit string   `json:"commandUnit"` // e.g. "battalion_command_ship"
	Units       []string `json:"units"`
}

// SPAPlayerLoadout mirrors a player's saved Arena Garage slot in spa_player_loadouts.
type SPAPlayerLoadout struct {
	LoadoutID       int                `json:"loadoutId"`
	PlayerID        int                `json:"playerId"`
	SlotIndex       int                `json:"slotIndex"`
	Name            string             `json:"name"`
	IndividualUnits []string           `json:"individualUnits"`
	Squads          []SPASquadComp     `json:"squads"`
	Battalions      []SPABattalionComp `json:"battalions"`
	UpdatedAt       time.Time          `json:"updatedAt"`
}

// SPAAIPreset mirrors a curated AI / starter Arena Loadout in spa_ai_presets.
type SPAAIPreset struct {
	PresetKey        string             `json:"presetKey"`
	DisplayName      string             `json:"displayName"`
	Description      string             `json:"description"`
	IsStarterDefault bool               `json:"isStarterDefault"`
	IndividualUnits  []string           `json:"individualUnits"`
	Squads           []SPASquadComp     `json:"squads"`
	Battalions       []SPABattalionComp `json:"battalions"`
	IsEnabled        bool               `json:"isEnabled"`
}

// SPAConfigSnapshot is an immutable config snapshot frozen onto each live Arena room at creation time.
type SPAConfigSnapshot struct {
	Ruleset   SPARuleset               `json:"ruleset"`
	Units     map[string]SPAUnitConfig `json:"units"`
	Resources map[string]SPAResource   `json:"resources"`
	AIPresets []SPAAIPreset            `json:"aiPresets"`
}

// SaveSPALoadoutRequest is the JSON payload for POST /api/arena/sp/loadouts/save.
type SaveSPALoadoutRequest struct {
	PlayerID        int                `json:"playerId"`
	SlotIndex       int                `json:"slotIndex"`
	Name            string             `json:"name"`
	IndividualUnits []string           `json:"individualUnits"`
	Squads          []SPASquadComp     `json:"squads"`
	Battalions      []SPABattalionComp `json:"battalions"`
}

// SPARoomSummary describes a joinable Arena room for the PvP room browser.
type SPARoomSummary struct {
	RoomID       string `json:"roomId"`
	MatchMode    string `json:"matchMode"`
	Phase        string `json:"phase"`
	MapID        int    `json:"mapId"`
	HumanCount   int    `json:"humanCount"`
	AICount      int    `json:"aiCount"`
	OpenSlots    int    `json:"openSlots"`
	HostUsername string `json:"hostUsername"`
}
