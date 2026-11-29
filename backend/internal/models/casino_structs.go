package models

import (
	"encoding/json"
	"time"
)

// --- AUTH & WALLET ---

type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type AuthResponse struct {
	Success      bool   `json:"success"`
	Message      string `json:"message,omitempty"`
	PlayerID     int    `json:"playerId,omitempty"`
	Username     string `json:"username,omitempty"`
	Role         string `json:"role,omitempty"`
	WalletID     int    `json:"walletId,omitempty"`
	BalanceCents int64  `json:"balanceCents"`
	Token        string `json:"token,omitempty"`
}

type WalletSummary struct {
	WalletID     int       `json:"walletId"`
	PlayerID     int       `json:"playerId"`
	Username     string    `json:"username"`
	Role         string    `json:"role"`
	BalanceCents int64     `json:"balanceCents"`
	Version      int       `json:"version"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type LedgerEntry struct {
	LedgerID          int64     `json:"ledgerId"`
	WalletID          int       `json:"walletId"`
	EntryType         string    `json:"entryType"`
	DeltaCents        int64     `json:"deltaCents"`
	BalanceAfterCents int64     `json:"balanceAfterCents"`
	GameMode          *string   `json:"gameMode,omitempty"`
	SessionID         *int64    `json:"sessionId,omitempty"`
	IssuedByPlayerID  *int      `json:"issuedByPlayerId,omitempty"`
	Note              *string   `json:"note,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
}

type AdminWalletAdjustRequest struct {
	AdminPlayerID  int    `json:"adminPlayerId"`
	TargetUsername string `json:"targetUsername"`
	DeltaCents     int64  `json:"deltaCents"` // Positive = HOUSE_MINT, Negative = HOUSE_REVOKE
	Note           string `json:"note"`
}

// --- SPACE PIRATES CONFIGS ---

type SPRuleset struct {
	RulesetID                  int     `json:"rulesetId"`
	Name                       string  `json:"name"`
	ArenaWidth                 float64 `json:"arenaWidth"`
	ArenaHeight                float64 `json:"arenaHeight"`
	AllowedMultipliers         []int   `json:"allowedMultipliers"`
	BossExpendedThreshold      int     `json:"bossExpendedThreshold"`
	BossWagerThresholdCents    int64   `json:"bossWagerThresholdCents"`
	BossEscapeSeconds          int     `json:"bossEscapeSeconds"`
	MaxActiveHarvesters        int     `json:"maxActiveHarvesters"`
	TargetClusterCount         int     `json:"targetClusterCount"`
	HarvesterSpawnIntervalSec  float64 `json:"harvesterSpawnIntervalSec"`
	HarvesterSparseIntervalSec float64 `json:"harvesterSparseIntervalSec"`
	HarvesterSparseThreshold   int     `json:"harvesterSparseThreshold"`
	PatrolSpawnIntervalSec     float64 `json:"patrolSpawnIntervalSec"`
	MaxActiveHouseEscorts      int     `json:"maxActiveHouseEscorts"`
	TargetRTPBps               int     `json:"targetRtpBps"` // Basis points: 9200 = 92.00% RTP
}

type SPHouseSquadEscort struct {
	UnitClass string `json:"unit_class"`
	Count     int    `json:"count"`
}

type SPHouseSquad struct {
	SquadID          int                  `json:"squadId"`
	RulesetID        int                  `json:"rulesetId"`
	Name             string               `json:"name"`
	TriggerType      string               `json:"triggerType"` // "harvester_convoy", "boss_event", "patrol_wave"
	LeadUnitClass    string               `json:"leadUnitClass"`
	LeadFactionRole  string               `json:"leadFactionRole"` // "house_harvester", "house_escort", "house_boss"
	Escorts          []SPHouseSquadEscort `json:"escorts"`
	SpawnWeight      int                  `json:"spawnWeight"`
	MaxConcurrent    int                  `json:"maxConcurrent"`
	SpawnIntervalSec float64              `json:"spawnIntervalSec"`
}

// SPConfigSnapshot is an immutable deep copy of Space Pirates configuration frozen onto a room at creation time.
type SPConfigSnapshot struct {
	Ruleset   SPRuleset               `json:"ruleset"`
	Units     map[string]SPUnitConfig `json:"units"`     // enabled units only (key: factionRole:unitClass)
	Resources map[string]SPResource   `json:"resources"` // key: resource_key
	Squads    []SPHouseSquad          `json:"squads"`
}

type AdminUpdateRulesetRequest struct {
	AdminPlayerID int       `json:"adminPlayerId"`
	Ruleset       SPRuleset `json:"ruleset"`
}

type AdminUpsertUnitRequest struct {
	AdminPlayerID int          `json:"adminPlayerId"`
	Unit          SPUnitConfig `json:"unit"`
}

type AdminUpdateResourceRequest struct {
	AdminPlayerID int        `json:"adminPlayerId"`
	Resource      SPResource `json:"resource"`
}

type AdminUpsertSquadRequest struct {
	AdminPlayerID int          `json:"adminPlayerId"`
	Squad         SPHouseSquad `json:"squad"`
}

type SPUnitConfig struct {
	UnitClass           string  `json:"unitClass"`
	FactionRole         string  `json:"factionRole"`
	WeightClass         int     `json:"weightClass"`
	BaseCostCents       int64   `json:"baseCostCents"`
	BaseBountyCents     int64   `json:"baseBountyCents"`
	MaxAmmo             int     `json:"maxAmmo"`
	DamagePerShot       float64 `json:"damagePerShot"`
	MaxCooldown         int     `json:"maxCooldown"`
	ShieldBase          float64 `json:"shieldBase"`
	HullBase            float64 `json:"hullBase"`
	Speed               float64 `json:"speed"`
	TurnRate            float64 `json:"turnRate"`
	ProjectileSpeed     float64 `json:"projectileSpeed"`
	ProjectileRange     float64 `json:"projectileRange"`
	OptimalRange        float64 `json:"optimalRange"`
	ProjType            string  `json:"projType"`
	CanFire             bool    `json:"canFire"`
	FillDurationSeconds int     `json:"fillDurationSeconds"`
	CryoRadius          float64 `json:"cryoRadius"`
	CryoDurationSeconds float64 `json:"cryoDurationSeconds"`
	CryoSlowFactor      float64 `json:"cryoSlowFactor"`
	AIBehavior          string  `json:"aiBehavior"`
	IsEnabled           bool    `json:"isEnabled"`
}

type SPResource struct {
	ResourceKey         string `json:"resourceKey"`
	EnumCode            uint8  `json:"enumCode"`
	DisplayName         string `json:"displayName"`
	Tier                string `json:"tier"`
	HarvesterUnitClass  string `json:"harvesterUnitClass"`
	MaxCargoBountyCents int64  `json:"maxCargoBountyCents"`
	SpawnWeight         int    `json:"spawnWeight"`
	ColorHex            string `json:"colorHex"`
}

type ClusterNodeSpec struct {
	DX             float64 `json:"dx"`
	DY             float64 `json:"dy"`
	Radius         float64 `json:"radius"`
	IsNode         bool    `json:"is_node"`
	SlotTier       *string `json:"slot_tier"`       // "common", "mid", "rare", "any", or null
	PinnedResource *string `json:"pinned_resource"` // Optional resource_key override
}

type SPClusterVariant struct {
	VariantID      int               `json:"variantId"`
	Name           string            `json:"name"`
	NodesLayout    []ClusterNodeSpec `json:"nodesLayout"`
	BoundingRadius float64           `json:"boundingRadius"`
	ScaleMin       float64           `json:"scaleMin"`
	ScaleMax       float64           `json:"scaleMax"`
	SpeedMin       float64           `json:"speedMin"`
	SpeedMax       float64           `json:"speedMax"`
	SpinRate       float64           `json:"spinRate"`
	MinWraps       int               `json:"minWraps"`
	MaxWraps       int               `json:"maxWraps"`
	SpawnWeight    int               `json:"spawnWeight"`
	MaxConcurrent  int               `json:"maxConcurrent"`
	IsEnabled      bool              `json:"isEnabled"`
	RawLayout      json.RawMessage   `json:"-"`
}

// --- SPACE PIRATES RTP & SESSION ANALYTICS ---

type SPAnalyticsWindow struct {
	TotalWageredCents int64   `json:"totalWageredCents"`
	TotalWonCents     int64   `json:"totalWonCents"`
	HouseNetCents     int64   `json:"houseNetCents"`
	RealizedRTPPct    float64 `json:"realizedRtpPct"`
	TotalDeploys      int64   `json:"totalDeploys"`
	TotalKills        int64   `json:"totalKills"`
}

type SPSessionRecord struct {
	SessionID            int64      `json:"sessionId"`
	TableID              string     `json:"tableId"`
	PlayerID             int        `json:"playerId"`
	Username             string     `json:"username"`
	SeatIndex            int8       `json:"seatIndex"`
	JoinedAt             time.Time  `json:"joinedAt"`
	LeftAt               *time.Time `json:"leftAt,omitempty"`
	StartingBalanceCents int64      `json:"startingBalanceCents"`
	EndingBalanceCents   *int64     `json:"endingBalanceCents,omitempty"`
	TotalWageredCents    int64      `json:"totalWageredCents"`
	TotalWonCents        int64      `json:"totalWonCents"`
	UnitsDeployed        int        `json:"unitsDeployed"`
	UnitsForfeited       int        `json:"unitsForfeited"`
}

type SPLiveSeatSummary struct {
	SeatIndex         int8   `json:"seatIndex"`
	PlayerID          int    `json:"playerId"`
	Username          string `json:"username"`
	ActiveMultiplier  uint8  `json:"activeMultiplier"`
	BalanceCents      int64  `json:"balanceCents"`
	TotalWageredCents int64  `json:"totalWageredCents"`
	TotalWonCents     int64  `json:"totalWonCents"`
	UnitsDeployed     int    `json:"unitsDeployed"`
}

type SPLiveRoomSummary struct {
	TableID                 string              `json:"tableId"`
	ConnectedClients        int                 `json:"connectedClients"`
	OccupiedSeats           int                 `json:"occupiedSeats"`
	ActiveUnits             int                 `json:"activeUnits"`
	BossActive              bool                `json:"bossActive"`
	BossMeterCurrentCents   int64               `json:"bossMeterCurrentCents"`
	BossMeterThresholdCents int64               `json:"bossMeterThresholdCents"`
	TargetRTPBps            int                 `json:"targetRtpBps"`
	Seats                   []SPLiveSeatSummary `json:"seats"`
}

type SPAnalyticsResponse struct {
	TargetRTPBps   int                 `json:"targetRtpBps"`
	AllTime        SPAnalyticsWindow   `json:"allTime"`
	Last24h        SPAnalyticsWindow   `json:"last24h"`
	LiveRooms      []SPLiveRoomSummary `json:"liveRooms"`
	RecentSessions []SPSessionRecord   `json:"recentSessions"`
}
