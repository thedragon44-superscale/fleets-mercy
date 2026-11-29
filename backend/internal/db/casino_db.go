package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"sync"

	"github.com/lib/pq"
	"space-tactics-server/internal/models"
)

var (
	ErrInsufficientFunds = errors.New("insufficient wallet balance")
	ErrPlayerNotFound    = errors.New("player not found")
	ErrUnauthorizedAdmin = errors.New("house_admin role required")
	ErrTableNotFound     = errors.New("casino table not found or inactive")
)

// Thread-safe in-memory cache for Space Pirates configs (refreshed on startup & admin save).
// Live rooms take an immutable SnapshotSPConfig() at creation time so admin edits apply only to newly created rooms.
type SPConfigCache struct {
	Mu        sync.RWMutex
	Ruleset   models.SPRuleset
	Units     map[string]models.SPUnitConfig // enabled units only (key: factionRole + ":" + unitClass)
	AllUnits  map[string]models.SPUnitConfig // all units including disabled (for Casino Admin)
	Resources map[string]models.SPResource   // key: resource_key
	Squads    []models.SPHouseSquad
	Clusters  []models.SPClusterVariant
}

var SPCache = &SPConfigCache{
	Units:     make(map[string]models.SPUnitConfig),
	AllUnits:  make(map[string]models.SPUnitConfig),
	Resources: make(map[string]models.SPResource),
	Squads:    make([]models.SPHouseSquad, 0),
	Clusters:  make([]models.SPClusterVariant, 0),
}

// DefaultAIBehavior returns the canonical Space Pirates AI behavior for a (factionRole, unitClass) pair.
func DefaultAIBehavior(factionRole, unitClass string) string {
	switch factionRole {
	case "player":
		switch unitClass {
		case "viper_interceptor":
			return "harvester_hunter"
		case "assault_gunship":
			return "escort_interceptor"
		case "cryo_flak":
			return "cryo_support"
		case "torpedo_bomber":
			return "heavy_bounty_striker"
		case "flagship":
			return "bounty_flagship"
		default:
			return "nearest_threat"
		}
	case "house_harvester":
		return "harvester_mine_escape"
	case "house_boss":
		return "boss_patrol"
	default:
		return "escort_cut_pie"
	}
}

// NormalizeSPUnitConfig ensures Space Pirates unit stats are self-contained and valid.
// sp_unit_configs is authoritative for Space Pirates; unit_templates is only consulted as
// a safe fallback for missing (<= 0) fields so Sandbox/Basic Match tuning never mutates Pit balance.
func NormalizeSPUnitConfig(u models.SPUnitConfig) models.SPUnitConfig {
	if strings.TrimSpace(u.AIBehavior) == "" {
		u.AIBehavior = DefaultAIBehavior(u.FactionRole, u.UnitClass)
	}

	tmpl, hasTmpl := GetTemplate(u.UnitClass)

	if u.WeightClass < 1 || u.WeightClass > 5 {
		if hasTmpl && tmpl.WeightClass >= 1 && tmpl.WeightClass <= 5 {
			u.WeightClass = tmpl.WeightClass
		} else {
			u.WeightClass = 1
		}
	}
	if u.ShieldBase <= 0 && hasTmpl && tmpl.ShieldBase > 0 {
		u.ShieldBase = tmpl.ShieldBase
	}
	if u.HullBase <= 0 && hasTmpl && tmpl.HullBase > 0 {
		u.HullBase = tmpl.HullBase
	}
	if u.Speed <= 0 {
		if hasTmpl && tmpl.Speed > 0 {
			u.Speed = math.Min(4.5, math.Max(0.8, tmpl.Speed*1.8))
		} else {
			u.Speed = 1.6
		}
	}
	if u.TurnRate <= 0 {
		if hasTmpl && tmpl.TurnRate > 0 {
			u.TurnRate = tmpl.TurnRate
		} else {
			u.TurnRate = 0.1
		}
	}
	// Space Pirates AI steers in rad/tick at 60Hz; normalize rad/s values if present.
	if u.TurnRate > 0.8 {
		u.TurnRate = u.TurnRate / 60.0
	}

	if u.CanFire {
		if u.ProjectileSpeed <= 0 {
			if hasTmpl && tmpl.ProjectileSpeed > 0 {
				u.ProjectileSpeed = math.Min(32.0, math.Max(10.0, tmpl.ProjectileSpeed))
			} else {
				u.ProjectileSpeed = 18.0
			}
		}
		if u.ProjectileRange <= 0 {
			if hasTmpl && tmpl.ProjectileRange > 0 {
				u.ProjectileRange = math.Min(1000.0, math.Max(300.0, tmpl.ProjectileRange))
			} else {
				u.ProjectileRange = 600.0
			}
		}
		if u.OptimalRange <= 0 {
			if hasTmpl && tmpl.OptimalRange > 0 {
				u.OptimalRange = math.Min(u.ProjectileRange*0.9, tmpl.OptimalRange)
			} else {
				u.OptimalRange = math.Round(u.ProjectileRange * 0.68)
			}
		}
	}
	return u
}

// SnapshotSPConfig returns an immutable deep copy of the current Space Pirates config cache
// so a newly created room freezes its own decoupled sp_unit_configs snapshot.
func SnapshotSPConfig() models.SPConfigSnapshot {
	SPCache.Mu.RLock()
	rs := SPCache.Ruleset
	if len(SPCache.Ruleset.AllowedMultipliers) > 0 {
		rs.AllowedMultipliers = make([]int, len(SPCache.Ruleset.AllowedMultipliers))
		copy(rs.AllowedMultipliers, SPCache.Ruleset.AllowedMultipliers)
	}

	rawUnits := make(map[string]models.SPUnitConfig, len(SPCache.Units))
	for k, v := range SPCache.Units {
		rawUnits[k] = v
	}

	resources := make(map[string]models.SPResource, len(SPCache.Resources))
	for k, v := range SPCache.Resources {
		resources[k] = v
	}

	squads := make([]models.SPHouseSquad, len(SPCache.Squads))
	for i, sq := range SPCache.Squads {
		sqCopy := sq
		if len(sq.Escorts) > 0 {
			sqCopy.Escorts = make([]models.SPHouseSquadEscort, len(sq.Escorts))
			copy(sqCopy.Escorts, sq.Escorts)
		} else {
			sqCopy.Escorts = []models.SPHouseSquadEscort{}
		}
		squads[i] = sqCopy
	}
	SPCache.Mu.RUnlock()

	units := make(map[string]models.SPUnitConfig, len(rawUnits))
	for k, v := range rawUnits {
		units[k] = NormalizeSPUnitConfig(v)
	}

	return models.SPConfigSnapshot{
		Ruleset:   rs,
		Units:     units,
		Resources: resources,
		Squads:    squads,
	}
}

// CreatePlayerWithWallet registers a new player with role='player' and a $0.00 wallet atomically.
func CreatePlayerWithWallet(username string, passwordHash string) (int, int, error) {
	tx, err := Conn.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()

	var playerID int
	err = tx.QueryRow(
		`INSERT INTO players (username, password_hash, role, is_active)
		 VALUES ($1, $2, 'player', TRUE)
		 RETURNING id`,
		username, passwordHash,
	).Scan(&playerID)
	if err != nil {
		return 0, 0, err
	}

	var walletID int
	err = tx.QueryRow(
		`INSERT INTO wallets (player_id, balance_cents)
		 VALUES ($1, 0)
		 RETURNING wallet_id`,
		playerID,
	).Scan(&walletID)
	if err != nil {
		return 0, 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return playerID, walletID, nil
}

// GetWalletByPlayerID fetches a player's wallet summary.
func GetWalletByPlayerID(playerID int) (*models.WalletSummary, error) {
	var w models.WalletSummary
	err := Conn.QueryRow(
		`SELECT w.wallet_id, p.id, p.username, p.role, w.balance_cents, w.version, w.updated_at
		 FROM wallets w
		 JOIN players p ON p.id = w.player_id
		 WHERE p.id = $1`,
		playerID,
	).Scan(&w.WalletID, &w.PlayerID, &w.Username, &w.Role, &w.BalanceCents, &w.Version, &w.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, ErrPlayerNotFound
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

// AdjustWalletAtomic performs a row-locked balance update and appends an immutable wallet_ledger row.
func AdjustWalletAtomic(
	playerID int,
	deltaCents int64,
	entryType string,
	gameMode *string,
	sessionID *int64,
	issuedByPlayerID *int,
	note *string,
) (int64, error) {
	tx, err := Conn.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var walletID int
	var currentBalance int64
	err = tx.QueryRow(
		`SELECT wallet_id, balance_cents FROM wallets WHERE player_id = $1 FOR UPDATE`,
		playerID,
	).Scan(&walletID, &currentBalance)
	if err == sql.ErrNoRows {
		return 0, ErrPlayerNotFound
	}
	if err != nil {
		return 0, err
	}

	newBalance := currentBalance + deltaCents
	if newBalance < 0 {
		return currentBalance, ErrInsufficientFunds
	}

	_, err = tx.Exec(
		`UPDATE wallets
		 SET balance_cents = $1, version = version + 1, updated_at = NOW()
		 WHERE wallet_id = $2`,
		newBalance, walletID,
	)
	if err != nil {
		return 0, err
	}

	_, err = tx.Exec(
		`INSERT INTO wallet_ledger (
			wallet_id, entry_type, delta_cents, balance_after_cents,
			game_mode, session_id, issued_by_player_id, note
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		walletID, entryType, deltaCents, newBalance,
		gameMode, sessionID, issuedByPlayerID, note,
	)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return newBalance, nil
}

// VerifyHouseAdmin checks that a player ID exists and holds role='house_admin'.
func VerifyHouseAdmin(playerID int) error {
	var role string
	err := Conn.QueryRow(`SELECT role FROM players WHERE id = $1 AND is_active = TRUE`, playerID).Scan(&role)
	if err != nil || role != "house_admin" {
		return ErrUnauthorizedAdmin
	}
	return nil
}

// GetPlayerIDByUsername resolves a username to its player ID.
func GetPlayerIDByUsername(username string) (int, error) {
	var id int
	err := Conn.QueryRow(`SELECT id FROM players WHERE username = $1`, username).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, ErrPlayerNotFound
	}
	return id, err
}

// GetWalletLedger returns the most recent ledger rows for a player.
func GetWalletLedger(playerID int, limit int) ([]models.LedgerEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := Conn.Query(
		`SELECT l.ledger_id, l.wallet_id, l.entry_type, l.delta_cents, l.balance_after_cents,
		        l.game_mode, l.session_id, l.issued_by_player_id, l.note, l.created_at
		 FROM wallet_ledger l
		 JOIN wallets w ON w.wallet_id = l.wallet_id
		 WHERE w.player_id = $1
		 ORDER BY l.created_at DESC
		 LIMIT $2`,
		playerID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]models.LedgerEntry, 0)
	for rows.Next() {
		var e models.LedgerEntry
		if err := rows.Scan(
			&e.LedgerID, &e.WalletID, &e.EntryType, &e.DeltaCents, &e.BalanceAfterCents,
			&e.GameMode, &e.SessionID, &e.IssuedByPlayerID, &e.Note, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		entries = append(entries, e)
	}
	return entries, nil
}

// ListAllPlayerWallets returns all players and their balances for the house_admin panel.
func ListAllPlayerWallets() ([]models.WalletSummary, error) {
	rows, err := Conn.Query(
		`SELECT w.wallet_id, p.id, p.username, p.role, w.balance_cents, w.version, w.updated_at
		 FROM players p
		 JOIN wallets w ON w.player_id = p.id
		 ORDER BY p.id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.WalletSummary, 0)
	for rows.Next() {
		var w models.WalletSummary
		if err := rows.Scan(&w.WalletID, &w.PlayerID, &w.Username, &w.Role, &w.BalanceCents, &w.Version, &w.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, w)
	}
	return list, nil
}

// OpenTableSession validates the target casino table is active and inserts a new table_sessions row.
func OpenTableSession(tableID string, playerID int, seatIndex int8, startingBalanceCents int64) (int64, error) {
	var active bool
	err := Conn.QueryRow(
		`SELECT is_active FROM casino_tables WHERE table_id = $1`,
		tableID,
	).Scan(&active)
	if err == sql.ErrNoRows || (err == nil && !active) {
		return 0, ErrTableNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("lookup casino_table %q: %w", tableID, err)
	}

	var sessionID int64
	err = Conn.QueryRow(
		`INSERT INTO table_sessions (table_id, player_id, seat_index, starting_balance_cents)
		 VALUES ($1, $2, $3, $4)
		 RETURNING session_id`,
		tableID, playerID, seatIndex, startingBalanceCents,
	).Scan(&sessionID)
	if err != nil {
		return 0, fmt.Errorf("open table_session: %w", err)
	}
	return sessionID, nil
}

// CloseTableSession finalizes an open table_sessions row with ending balance and RTP counters.
// Idempotent: only updates rows where left_at IS NULL.
func CloseTableSession(
	sessionID int64,
	endingBalanceCents int64,
	totalWageredCents int64,
	totalWonCents int64,
	unitsDeployed int,
	unitsForfeited int,
) error {
	if sessionID <= 0 {
		return nil
	}
	_, err := Conn.Exec(
		`UPDATE table_sessions
		 SET left_at = NOW(),
		     ending_balance_cents = $2,
		     total_wagered_cents = $3,
		     total_won_cents = $4,
		     units_deployed = $5,
		     units_forfeited = $6
		 WHERE session_id = $1 AND left_at IS NULL`,
		sessionID, endingBalanceCents, totalWageredCents, totalWonCents, unitsDeployed, unitsForfeited,
	)
	if err != nil {
		return fmt.Errorf("close table_session %d: %w", sessionID, err)
	}
	return nil
}

// LoadSPConfigCache loads all Space Pirates rulesets, unit configs, resources, house squads, and cluster variants from PostgreSQL.
func LoadSPConfigCache() error {
	// 1. Ruleset (graceful fallbacks if migration 011, 010, or 006 columns are pending)
	var rs models.SPRuleset
	var multJSON []byte
	err := Conn.QueryRow(
		`SELECT ruleset_id, name, arena_width, arena_height, array_to_json(allowed_multipliers),
		        boss_expended_threshold, boss_wager_threshold_cents, boss_escape_seconds, max_active_harvesters, target_cluster_count,
		        harvester_spawn_interval_sec, harvester_sparse_interval_sec, harvester_sparse_threshold,
		        patrol_spawn_interval_sec, max_active_house_escorts, target_rtp_bps
		 FROM sp_rulesets ORDER BY ruleset_id ASC LIMIT 1`,
	).Scan(
		&rs.RulesetID, &rs.Name, &rs.ArenaWidth, &rs.ArenaHeight, &multJSON,
		&rs.BossExpendedThreshold, &rs.BossWagerThresholdCents, &rs.BossEscapeSeconds, &rs.MaxActiveHarvesters, &rs.TargetClusterCount,
		&rs.HarvesterSpawnIntervalSec, &rs.HarvesterSparseIntervalSec, &rs.HarvesterSparseThreshold,
		&rs.PatrolSpawnIntervalSec, &rs.MaxActiveHouseEscorts, &rs.TargetRTPBps,
	)
	if err != nil {
		// Fallback before migration 011
		err2 := Conn.QueryRow(
			`SELECT ruleset_id, name, arena_width, arena_height, array_to_json(allowed_multipliers),
			        boss_expended_threshold, boss_wager_threshold_cents, boss_escape_seconds, max_active_harvesters, target_cluster_count,
			        harvester_spawn_interval_sec, harvester_sparse_interval_sec, harvester_sparse_threshold,
			        patrol_spawn_interval_sec, max_active_house_escorts
			 FROM sp_rulesets ORDER BY ruleset_id ASC LIMIT 1`,
		).Scan(
			&rs.RulesetID, &rs.Name, &rs.ArenaWidth, &rs.ArenaHeight, &multJSON,
			&rs.BossExpendedThreshold, &rs.BossWagerThresholdCents, &rs.BossEscapeSeconds, &rs.MaxActiveHarvesters, &rs.TargetClusterCount,
			&rs.HarvesterSpawnIntervalSec, &rs.HarvesterSparseIntervalSec, &rs.HarvesterSparseThreshold,
			&rs.PatrolSpawnIntervalSec, &rs.MaxActiveHouseEscorts,
		)
		if err2 == nil {
			rs.TargetRTPBps = 9200
		} else {
			// Fallback before migration 010
			err3 := Conn.QueryRow(
				`SELECT ruleset_id, name, arena_width, arena_height, array_to_json(allowed_multipliers),
				        boss_expended_threshold, boss_escape_seconds, max_active_harvesters, target_cluster_count,
				        harvester_spawn_interval_sec, harvester_sparse_interval_sec, harvester_sparse_threshold,
				        patrol_spawn_interval_sec, max_active_house_escorts
				 FROM sp_rulesets ORDER BY ruleset_id ASC LIMIT 1`,
			).Scan(
				&rs.RulesetID, &rs.Name, &rs.ArenaWidth, &rs.ArenaHeight, &multJSON,
				&rs.BossExpendedThreshold, &rs.BossEscapeSeconds, &rs.MaxActiveHarvesters, &rs.TargetClusterCount,
				&rs.HarvesterSpawnIntervalSec, &rs.HarvesterSparseIntervalSec, &rs.HarvesterSparseThreshold,
				&rs.PatrolSpawnIntervalSec, &rs.MaxActiveHouseEscorts,
			)
			if err3 == nil {
				rs.BossWagerThresholdCents = 5000
				rs.TargetRTPBps = 9200
			} else {
				log.Printf("⚠️ sp_rulesets migration 006/010/011 columns unavailable (%v); using base columns + defaults", err3)
				err4 := Conn.QueryRow(
					`SELECT ruleset_id, name, arena_width, arena_height, array_to_json(allowed_multipliers),
					        boss_expended_threshold, boss_escape_seconds, max_active_harvesters, target_cluster_count
					 FROM sp_rulesets ORDER BY ruleset_id ASC LIMIT 1`,
				).Scan(
					&rs.RulesetID, &rs.Name, &rs.ArenaWidth, &rs.ArenaHeight, &multJSON,
					&rs.BossExpendedThreshold, &rs.BossEscapeSeconds, &rs.MaxActiveHarvesters, &rs.TargetClusterCount,
				)
				if err4 != nil {
					return fmt.Errorf("load sp_rulesets: %w", err4)
				}
				rs.BossWagerThresholdCents = 5000
				rs.TargetRTPBps = 9200
				rs.HarvesterSpawnIntervalSec = 2.0
				rs.HarvesterSparseIntervalSec = 0.75
				rs.HarvesterSparseThreshold = 3
				rs.PatrolSpawnIntervalSec = 15.0
				rs.MaxActiveHouseEscorts = 16
			}
		}
	}
	if rs.BossWagerThresholdCents <= 0 {
		rs.BossWagerThresholdCents = 5000
	}
	if rs.TargetRTPBps < 5000 || rs.TargetRTPBps > 9900 {
		rs.TargetRTPBps = 9200
	}
	if err := json.Unmarshal(multJSON, &rs.AllowedMultipliers); err != nil {
		return fmt.Errorf("parse allowed_multipliers: %w", err)
	}

	// 2. Unit Configs (loads ai_behavior if migration 007 is applied, else derives default)
	unitMap := make(map[string]models.SPUnitConfig)
	allUnitMap := make(map[string]models.SPUnitConfig)
	hasAIBehaviorCol := true
	uRows, err := Conn.Query(
		`SELECT unit_class, faction_role, weight_class, base_cost_cents, base_bounty_cents,
		        max_ammo, damage_per_shot, max_cooldown, shield_base, hull_base,
		        speed, turn_rate, projectile_speed, projectile_range, optimal_range,
		        proj_type, can_fire, fill_duration_seconds, cryo_radius, cryo_duration_seconds,
		        cryo_slow_factor, ai_behavior, is_enabled
		 FROM sp_unit_configs
		 ORDER BY faction_role ASC, weight_class ASC, unit_class ASC`,
	)
	if err != nil {
		hasAIBehaviorCol = false
		uRows, err = Conn.Query(
			`SELECT unit_class, faction_role, weight_class, base_cost_cents, base_bounty_cents,
			        max_ammo, damage_per_shot, max_cooldown, shield_base, hull_base,
			        speed, turn_rate, projectile_speed, projectile_range, optimal_range,
			        proj_type, can_fire, fill_duration_seconds, cryo_radius, cryo_duration_seconds,
			        cryo_slow_factor, is_enabled
			 FROM sp_unit_configs
			 ORDER BY faction_role ASC, weight_class ASC, unit_class ASC`,
		)
		if err != nil {
			return fmt.Errorf("load sp_unit_configs: %w", err)
		}
	}
	defer uRows.Close()

	for uRows.Next() {
		var u models.SPUnitConfig
		if hasAIBehaviorCol {
			if err := uRows.Scan(
				&u.UnitClass, &u.FactionRole, &u.WeightClass, &u.BaseCostCents, &u.BaseBountyCents,
				&u.MaxAmmo, &u.DamagePerShot, &u.MaxCooldown, &u.ShieldBase, &u.HullBase,
				&u.Speed, &u.TurnRate, &u.ProjectileSpeed, &u.ProjectileRange, &u.OptimalRange,
				&u.ProjType, &u.CanFire, &u.FillDurationSeconds, &u.CryoRadius, &u.CryoDurationSeconds,
				&u.CryoSlowFactor, &u.AIBehavior, &u.IsEnabled,
			); err != nil {
				return err
			}
		} else {
			if err := uRows.Scan(
				&u.UnitClass, &u.FactionRole, &u.WeightClass, &u.BaseCostCents, &u.BaseBountyCents,
				&u.MaxAmmo, &u.DamagePerShot, &u.MaxCooldown, &u.ShieldBase, &u.HullBase,
				&u.Speed, &u.TurnRate, &u.ProjectileSpeed, &u.ProjectileRange, &u.OptimalRange,
				&u.ProjType, &u.CanFire, &u.FillDurationSeconds, &u.CryoRadius, &u.CryoDurationSeconds,
				&u.CryoSlowFactor, &u.IsEnabled,
			); err != nil {
				return err
			}
		}
		if strings.TrimSpace(u.AIBehavior) == "" {
			u.AIBehavior = DefaultAIBehavior(u.FactionRole, u.UnitClass)
		}
		key := u.FactionRole + ":" + u.UnitClass
		allUnitMap[key] = u
		if u.IsEnabled {
			unitMap[key] = u
		}
	}

	// 3. Resources
	resMap := make(map[string]models.SPResource)
	rRows, err := Conn.Query(
		`SELECT resource_key, enum_code, display_name, tier, harvester_unit_class,
		        max_cargo_bounty_cents, spawn_weight, color_hex
		 FROM sp_resources
		 ORDER BY enum_code ASC`,
	)
	if err != nil {
		return fmt.Errorf("load sp_resources: %w", err)
	}
	defer rRows.Close()

	for rRows.Next() {
		var res models.SPResource
		if err := rRows.Scan(
			&res.ResourceKey, &res.EnumCode, &res.DisplayName, &res.Tier, &res.HarvesterUnitClass,
			&res.MaxCargoBountyCents, &res.SpawnWeight, &res.ColorHex,
		); err != nil {
			return err
		}
		resMap[res.ResourceKey] = res
	}

	// 4. House Squads (gracefully falls back to empty slice if migration 006 hasn't been applied yet)
	squads, sqErr := GetSPHouseSquads(rs.RulesetID)
	if sqErr != nil {
		log.Printf("⚠️ sp_house_squads unavailable (run migration 006 if pending): %v", sqErr)
		squads = make([]models.SPHouseSquad, 0)
	}

	// 5. Cluster Variants
	clusters, err := GetAllClusterVariants(false)
	if err != nil {
		return fmt.Errorf("load sp_cluster_variants: %w", err)
	}

	SPCache.Mu.Lock()
	SPCache.Ruleset = rs
	SPCache.Units = unitMap
	SPCache.AllUnits = allUnitMap
	SPCache.Resources = resMap
	SPCache.Squads = squads
	SPCache.Clusters = clusters
	SPCache.Mu.Unlock()

	log.Printf("🏴‍☠️ Loaded Space Pirates DB config: %d/%d units enabled, %d resources, %d house squads, %d cluster variants",
		len(unitMap), len(allUnitMap), len(resMap), len(squads), len(clusters))
	return nil
}

// GetSPHouseSquads fetches all active house squad configurations for a ruleset from PostgreSQL.
func GetSPHouseSquads(rulesetID int) ([]models.SPHouseSquad, error) {
	query := `SELECT squad_id, ruleset_id, name, trigger_type, lead_unit_class, lead_faction_role,
	                 escort_composition, spawn_weight, max_concurrent, spawn_interval_sec
	          FROM sp_house_squads`
	var rows *sql.Rows
	var err error
	if rulesetID > 0 {
		query += ` WHERE ruleset_id = $1 ORDER BY trigger_type ASC, squad_id ASC`
		rows, err = Conn.Query(query, rulesetID)
	} else {
		query += ` ORDER BY ruleset_id ASC, trigger_type ASC, squad_id ASC`
		rows, err = Conn.Query(query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.SPHouseSquad, 0)
	for rows.Next() {
		var sq models.SPHouseSquad
		var rawEscorts []byte
		if err := rows.Scan(
			&sq.SquadID, &sq.RulesetID, &sq.Name, &sq.TriggerType,
			&sq.LeadUnitClass, &sq.LeadFactionRole, &rawEscorts,
			&sq.SpawnWeight, &sq.MaxConcurrent, &sq.SpawnIntervalSec,
		); err != nil {
			return nil, err
		}
		sq.Escorts = make([]models.SPHouseSquadEscort, 0)
		if len(rawEscorts) > 0 {
			_ = json.Unmarshal(rawEscorts, &sq.Escorts)
		}
		list = append(list, sq)
	}
	return list, nil
}

// UpdateSPRuleset persists changes to sp_rulesets and refreshes SPCache (new rooms only).
func UpdateSPRuleset(rs *models.SPRuleset) error {
	if rs.RulesetID <= 0 {
		SPCache.Mu.RLock()
		rs.RulesetID = SPCache.Ruleset.RulesetID
		SPCache.Mu.RUnlock()
		if rs.RulesetID <= 0 {
			rs.RulesetID = 1
		}
	}
	if rs.ArenaWidth < 1200 {
		rs.ArenaWidth = 1200
	}
	if rs.ArenaHeight < 800 {
		rs.ArenaHeight = 800
	}
	if rs.BossExpendedThreshold < 1 {
		rs.BossExpendedThreshold = 1
	}
	if rs.BossWagerThresholdCents < 100 {
		rs.BossWagerThresholdCents = 100
	}
	if rs.BossEscapeSeconds < 5 {
		rs.BossEscapeSeconds = 5
	}
	if rs.MaxActiveHarvesters < 1 {
		rs.MaxActiveHarvesters = 1
	}
	if rs.TargetClusterCount < 1 {
		rs.TargetClusterCount = 1
	}
	if rs.HarvesterSpawnIntervalSec <= 0 {
		rs.HarvesterSpawnIntervalSec = 2.0
	}
	if rs.HarvesterSparseIntervalSec <= 0 {
		rs.HarvesterSparseIntervalSec = 0.75
	}
	if rs.HarvesterSparseThreshold < 0 {
		rs.HarvesterSparseThreshold = 0
	}
	if rs.PatrolSpawnIntervalSec <= 0 {
		rs.PatrolSpawnIntervalSec = 15.0
	}
	if rs.MaxActiveHouseEscorts < 0 {
		rs.MaxActiveHouseEscorts = 0
	}
	if rs.TargetRTPBps <= 0 {
		rs.TargetRTPBps = 9200
	} else if rs.TargetRTPBps < 5000 {
		rs.TargetRTPBps = 5000
	} else if rs.TargetRTPBps > 9900 {
		rs.TargetRTPBps = 9900
	}

	mults := make([]int64, 0, len(rs.AllowedMultipliers))
	for _, m := range rs.AllowedMultipliers {
		if m > 0 && m <= 255 {
			mults = append(mults, int64(m))
		}
	}
	if len(mults) == 0 {
		mults = []int64{1}
	}

	_, err := Conn.Exec(
		`UPDATE sp_rulesets
		 SET name = COALESCE(NULLIF($1, ''), name),
		     arena_width = $2,
		     arena_height = $3,
		     allowed_multipliers = $4::SMALLINT[],
		     boss_expended_threshold = $5,
		     boss_wager_threshold_cents = $6,
		     boss_escape_seconds = $7,
		     max_active_harvesters = $8,
		     target_cluster_count = $9,
		     harvester_spawn_interval_sec = $10,
		     harvester_sparse_interval_sec = $11,
		     harvester_sparse_threshold = $12,
		     patrol_spawn_interval_sec = $13,
		     max_active_house_escorts = $14,
		     target_rtp_bps = $15,
		     updated_at = NOW()
		 WHERE ruleset_id = $16`,
		strings.TrimSpace(rs.Name),
		rs.ArenaWidth, rs.ArenaHeight, pq.Array(mults),
		rs.BossExpendedThreshold, rs.BossWagerThresholdCents, rs.BossEscapeSeconds,
		rs.MaxActiveHarvesters, rs.TargetClusterCount,
		rs.HarvesterSpawnIntervalSec, rs.HarvesterSparseIntervalSec,
		rs.HarvesterSparseThreshold, rs.PatrolSpawnIntervalSec,
		rs.MaxActiveHouseEscorts, rs.TargetRTPBps, rs.RulesetID,
	)
	if err != nil {
		return err
	}
	return LoadSPConfigCache()
}

// UpsertSPUnitConfig creates or updates an sp_unit_configs row and refreshes SPCache (new rooms only).
// Core hull stats are mirrored from unit_templates as single source of truth; Space Pirates persists
// economy, damage_per_shot, max_cooldown, max_ammo, fill_duration_seconds, ai_behavior, and is_enabled.
func UpsertSPUnitConfig(u *models.SPUnitConfig) error {
	u.UnitClass = strings.TrimSpace(u.UnitClass)
	u.FactionRole = strings.TrimSpace(u.FactionRole)
	if u.UnitClass == "" || u.FactionRole == "" {
		return errors.New("unitClass and factionRole are required")
	}
	if strings.TrimSpace(u.AIBehavior) == "" {
		u.AIBehavior = DefaultAIBehavior(u.FactionRole, u.UnitClass)
	}
	if u.BaseCostCents < 0 {
		u.BaseCostCents = 0
	}
	if u.BaseBountyCents < 0 {
		u.BaseBountyCents = 0
	}
	if strings.TrimSpace(u.ProjType) == "" {
		if u.CanFire {
			u.ProjType = "laser"
		} else {
			u.ProjType = "none"
		}
	}

	// Fill only missing (<= 0) fields from unit_templates; preserve Space Pirates' own stats verbatim.
	hydrated := NormalizeSPUnitConfig(*u)
	if hydrated.WeightClass < 1 {
		hydrated.WeightClass = 1
	} else if hydrated.WeightClass > 5 {
		hydrated.WeightClass = 5
	}

	_, err := Conn.Exec(
		`INSERT INTO sp_unit_configs (
			unit_class, faction_role, weight_class, base_cost_cents, base_bounty_cents,
			max_ammo, damage_per_shot, max_cooldown, shield_base, hull_base,
			speed, turn_rate, projectile_speed, projectile_range, optimal_range,
			proj_type, can_fire, fill_duration_seconds, cryo_radius, cryo_duration_seconds,
			cryo_slow_factor, ai_behavior, is_enabled
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23
		)
		ON CONFLICT (unit_class, faction_role)
		DO UPDATE SET
			weight_class = EXCLUDED.weight_class,
			base_cost_cents = EXCLUDED.base_cost_cents,
			base_bounty_cents = EXCLUDED.base_bounty_cents,
			max_ammo = EXCLUDED.max_ammo,
			damage_per_shot = EXCLUDED.damage_per_shot,
			max_cooldown = EXCLUDED.max_cooldown,
			shield_base = EXCLUDED.shield_base,
			hull_base = EXCLUDED.hull_base,
			speed = EXCLUDED.speed,
			turn_rate = EXCLUDED.turn_rate,
			projectile_speed = EXCLUDED.projectile_speed,
			projectile_range = EXCLUDED.projectile_range,
			optimal_range = EXCLUDED.optimal_range,
			proj_type = EXCLUDED.proj_type,
			can_fire = EXCLUDED.can_fire,
			fill_duration_seconds = EXCLUDED.fill_duration_seconds,
			cryo_radius = EXCLUDED.cryo_radius,
			cryo_duration_seconds = EXCLUDED.cryo_duration_seconds,
			cryo_slow_factor = EXCLUDED.cryo_slow_factor,
			ai_behavior = EXCLUDED.ai_behavior,
			is_enabled = EXCLUDED.is_enabled`,
		hydrated.UnitClass, hydrated.FactionRole, hydrated.WeightClass, hydrated.BaseCostCents, hydrated.BaseBountyCents,
		hydrated.MaxAmmo, hydrated.DamagePerShot, hydrated.MaxCooldown, hydrated.ShieldBase, hydrated.HullBase,
		hydrated.Speed, hydrated.TurnRate, hydrated.ProjectileSpeed, hydrated.ProjectileRange, hydrated.OptimalRange,
		hydrated.ProjType, hydrated.CanFire, hydrated.FillDurationSeconds, hydrated.CryoRadius, hydrated.CryoDurationSeconds,
		hydrated.CryoSlowFactor, hydrated.AIBehavior, hydrated.IsEnabled,
	)
	if err != nil {
		return err
	}
	return LoadSPConfigCache()
}

// DeleteSPUnitConfig deletes a unit config row by (faction_role, unit_class) and refreshes SPCache.
func DeleteSPUnitConfig(factionRole, unitClass string) error {
	_, err := Conn.Exec(
		`DELETE FROM sp_unit_configs WHERE faction_role = $1 AND unit_class = $2`,
		strings.TrimSpace(factionRole), strings.TrimSpace(unitClass),
	)
	if err != nil {
		return err
	}
	return LoadSPConfigCache()
}

// UpdateSPResource updates an sp_resources row (bounty cents, spawn weight, harvester class, tier, color) and refreshes SPCache.
func UpdateSPResource(res *models.SPResource) error {
	res.ResourceKey = strings.TrimSpace(res.ResourceKey)
	if res.ResourceKey == "" {
		return errors.New("resourceKey is required")
	}
	if res.MaxCargoBountyCents < 0 {
		res.MaxCargoBountyCents = 0
	}
	if res.SpawnWeight < 1 {
		res.SpawnWeight = 1
	}
	_, err := Conn.Exec(
		`UPDATE sp_resources
		 SET display_name = COALESCE(NULLIF($1, ''), display_name),
		     tier = COALESCE(NULLIF($2, ''), tier),
		     harvester_unit_class = COALESCE(NULLIF($3, ''), harvester_unit_class),
		     max_cargo_bounty_cents = $4,
		     spawn_weight = $5,
		     color_hex = COALESCE(NULLIF($6, ''), color_hex)
		 WHERE resource_key = $7`,
		strings.TrimSpace(res.DisplayName),
		strings.TrimSpace(res.Tier),
		strings.TrimSpace(res.HarvesterUnitClass),
		res.MaxCargoBountyCents,
		res.SpawnWeight,
		strings.TrimSpace(res.ColorHex),
		res.ResourceKey,
	)
	if err != nil {
		return err
	}
	return LoadSPConfigCache()
}

// UpsertSPHouseSquad inserts or updates an sp_house_squads row and refreshes SPCache.
func UpsertSPHouseSquad(sq *models.SPHouseSquad) (int, error) {
	sq.Name = strings.TrimSpace(sq.Name)
	if sq.Name == "" || strings.TrimSpace(sq.LeadUnitClass) == "" {
		return 0, errors.New("squad name and leadUnitClass are required")
	}
	if sq.RulesetID <= 0 {
		SPCache.Mu.RLock()
		sq.RulesetID = SPCache.Ruleset.RulesetID
		SPCache.Mu.RUnlock()
		if sq.RulesetID <= 0 {
			sq.RulesetID = 1
		}
	}
	if sq.SpawnWeight < 1 {
		sq.SpawnWeight = 1
	}
	if sq.MaxConcurrent < 1 {
		sq.MaxConcurrent = 1
	}
	if sq.SpawnIntervalSec < 0 {
		sq.SpawnIntervalSec = 0
	}

	cleanEscorts := make([]models.SPHouseSquadEscort, 0, len(sq.Escorts))
	for _, e := range sq.Escorts {
		uc := strings.TrimSpace(e.UnitClass)
		if uc != "" && e.Count > 0 {
			cleanEscorts = append(cleanEscorts, models.SPHouseSquadEscort{
				UnitClass: uc,
				Count:     e.Count,
			})
		}
	}
	escortBytes, err := json.Marshal(cleanEscorts)
	if err != nil {
		return 0, err
	}

	var id int
	if sq.SquadID > 0 {
		err = Conn.QueryRow(
			`UPDATE sp_house_squads
			 SET name = $1,
			     trigger_type = $2,
			     lead_unit_class = $3,
			     lead_faction_role = $4,
			     escort_composition = $5,
			     spawn_weight = $6,
			     max_concurrent = $7,
			     spawn_interval_sec = $8,
			     updated_at = NOW()
			 WHERE squad_id = $9
			 RETURNING squad_id`,
			sq.Name, sq.TriggerType, strings.TrimSpace(sq.LeadUnitClass), strings.TrimSpace(sq.LeadFactionRole),
			escortBytes, sq.SpawnWeight, sq.MaxConcurrent, sq.SpawnIntervalSec, sq.SquadID,
		).Scan(&id)
	} else {
		err = Conn.QueryRow(
			`INSERT INTO sp_house_squads (
				ruleset_id, name, trigger_type, lead_unit_class, lead_faction_role,
				escort_composition, spawn_weight, max_concurrent, spawn_interval_sec
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			RETURNING squad_id`,
			sq.RulesetID, sq.Name, sq.TriggerType, strings.TrimSpace(sq.LeadUnitClass), strings.TrimSpace(sq.LeadFactionRole),
			escortBytes, sq.SpawnWeight, sq.MaxConcurrent, sq.SpawnIntervalSec,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}
	if err := LoadSPConfigCache(); err != nil {
		return id, err
	}
	return id, nil
}

// DeleteSPHouseSquad deletes a house squad configuration by ID and refreshes SPCache.
func DeleteSPHouseSquad(squadID int) error {
	_, err := Conn.Exec(`DELETE FROM sp_house_squads WHERE squad_id = $1`, squadID)
	if err != nil {
		return err
	}
	return LoadSPConfigCache()
}

// GetAllClusterVariants fetches asteroid cluster blueprints from PostgreSQL.
func GetAllClusterVariants(includeDisabled bool) ([]models.SPClusterVariant, error) {
	query := `SELECT variant_id, name, nodes_layout, bounding_radius, scale_min, scale_max,
	                 speed_min, speed_max, spin_rate, min_wraps, max_wraps,
	                 spawn_weight, max_concurrent, is_enabled
	          FROM sp_cluster_variants`
	if !includeDisabled {
		query += ` WHERE is_enabled = TRUE`
	}
	query += ` ORDER BY variant_id ASC`

	rows, err := Conn.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.SPClusterVariant, 0)
	for rows.Next() {
		var c models.SPClusterVariant
		var raw []byte
		if err := rows.Scan(
			&c.VariantID, &c.Name, &raw, &c.BoundingRadius, &c.ScaleMin, &c.ScaleMax,
			&c.SpeedMin, &c.SpeedMax, &c.SpinRate, &c.MinWraps, &c.MaxWraps,
			&c.SpawnWeight, &c.MaxConcurrent, &c.IsEnabled,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &c.NodesLayout)
		list = append(list, c)
	}
	return list, nil
}

// ComputeBoundingRadius calculates the exact enclosing radius for whole-cluster screen wrapping.
func ComputeBoundingRadius(nodes []models.ClusterNodeSpec) float64 {
	maxR := 60.0
	for _, n := range nodes {
		edge := math.Hypot(n.DX, n.DY) + n.Radius
		if edge > maxR {
			maxR = edge
		}
	}
	return math.Ceil(maxR)
}

// UpsertClusterVariant inserts or updates a cluster variant and refreshes the live cache.
func UpsertClusterVariant(c *models.SPClusterVariant) (int, error) {
	c.BoundingRadius = ComputeBoundingRadius(c.NodesLayout)
	layoutBytes, err := json.Marshal(c.NodesLayout)
	if err != nil {
		return 0, err
	}

	var id int
	if c.VariantID > 0 {
		err = Conn.QueryRow(
			`UPDATE sp_cluster_variants
			 SET name = $1, nodes_layout = $2, bounding_radius = $3,
			     scale_min = $4, scale_max = $5, speed_min = $6, speed_max = $7,
			     spin_rate = $8, min_wraps = $9, max_wraps = $10,
			     spawn_weight = $11, max_concurrent = $12, is_enabled = $13, updated_at = NOW()
			 WHERE variant_id = $14
			 RETURNING variant_id`,
			c.Name, layoutBytes, c.BoundingRadius,
			c.ScaleMin, c.ScaleMax, c.SpeedMin, c.SpeedMax,
			c.SpinRate, c.MinWraps, c.MaxWraps,
			c.SpawnWeight, c.MaxConcurrent, c.IsEnabled, c.VariantID,
		).Scan(&id)
	} else {
		err = Conn.QueryRow(
			`INSERT INTO sp_cluster_variants (
				name, nodes_layout, bounding_radius, scale_min, scale_max,
				speed_min, speed_max, spin_rate, min_wraps, max_wraps,
				spawn_weight, max_concurrent, is_enabled
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			RETURNING variant_id`,
			c.Name, layoutBytes, c.BoundingRadius,
			c.ScaleMin, c.ScaleMax, c.SpeedMin, c.SpeedMax,
			c.SpinRate, c.MinWraps, c.MaxWraps,
			c.SpawnWeight, c.MaxConcurrent, c.IsEnabled,
		).Scan(&id)
	}
	if err != nil {
		return 0, err
	}

	_ = LoadSPConfigCache()
	return id, nil
}

// DeleteClusterVariant removes a cluster variant and refreshes the live cache.
func DeleteClusterVariant(variantID int) error {
	_, err := Conn.Exec(`DELETE FROM sp_cluster_variants WHERE variant_id = $1`, variantID)
	if err != nil {
		return err
	}
	_ = LoadSPConfigCache()
	return nil
}

// GetSPAnalytics queries PostgreSQL wallet_ledger and table_sessions for authoritative
// All-Time / 24h Space Pirates wager, payout, House Net P&L, realized RTP %, and recent sessions.
func GetSPAnalytics(sessionLimit int) (allTime models.SPAnalyticsWindow, last24h models.SPAnalyticsWindow, sessions []models.SPSessionRecord, err error) {
	if sessionLimit <= 0 || sessionLimit > 100 {
		sessionLimit = 30
	}

	computeWindow := func(since24h bool) (models.SPAnalyticsWindow, error) {
		var w models.SPAnalyticsWindow
		query := `
			SELECT
				COALESCE(SUM(CASE WHEN entry_type = 'UNIT_DEPLOY' THEN -delta_cents ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN entry_type = 'KILL_PAYOUT' THEN delta_cents ELSE 0 END), 0),
				COUNT(*) FILTER (WHERE entry_type = 'UNIT_DEPLOY'),
				COUNT(*) FILTER (WHERE entry_type = 'KILL_PAYOUT')
			FROM wallet_ledger
			WHERE game_mode = 'space_pirates'`
		if since24h {
			query += ` AND created_at >= NOW() - INTERVAL '24 hours'`
		}
		if qErr := Conn.QueryRow(query).Scan(&w.TotalWageredCents, &w.TotalWonCents, &w.TotalDeploys, &w.TotalKills); qErr != nil {
			return w, qErr
		}
		w.HouseNetCents = w.TotalWageredCents - w.TotalWonCents
		if w.TotalWageredCents > 0 {
			w.RealizedRTPPct = (float64(w.TotalWonCents) / float64(w.TotalWageredCents)) * 100.0
		}
		return w, nil
	}

	if allTime, err = computeWindow(false); err != nil {
		return allTime, last24h, nil, fmt.Errorf("query all-time sp analytics: %w", err)
	}
	if last24h, err = computeWindow(true); err != nil {
		return allTime, last24h, nil, fmt.Errorf("query 24h sp analytics: %w", err)
	}

	rows, qErr := Conn.Query(
		`SELECT ts.session_id, ts.table_id, ts.player_id, p.username, ts.seat_index,
		        ts.joined_at, ts.left_at, ts.starting_balance_cents, ts.ending_balance_cents,
		        ts.total_wagered_cents, ts.total_won_cents, ts.units_deployed, ts.units_forfeited
		 FROM table_sessions ts
		 JOIN players p ON p.id = ts.player_id
		 JOIN casino_tables ct ON ct.table_id = ts.table_id
		 WHERE ct.game_mode = 'space_pirates'
		 ORDER BY ts.joined_at DESC
		 LIMIT $1`,
		sessionLimit,
	)
	if qErr != nil {
		return allTime, last24h, nil, fmt.Errorf("query recent sp sessions: %w", qErr)
	}
	defer rows.Close()

	sessions = make([]models.SPSessionRecord, 0, sessionLimit)
	for rows.Next() {
		var s models.SPSessionRecord
		var leftAt sql.NullTime
		var endBal sql.NullInt64
		if scanErr := rows.Scan(
			&s.SessionID, &s.TableID, &s.PlayerID, &s.Username, &s.SeatIndex,
			&s.JoinedAt, &leftAt, &s.StartingBalanceCents, &endBal,
			&s.TotalWageredCents, &s.TotalWonCents, &s.UnitsDeployed, &s.UnitsForfeited,
		); scanErr != nil {
			return allTime, last24h, nil, scanErr
		}
		if leftAt.Valid {
			t := leftAt.Time
			s.LeftAt = &t
		}
		if endBal.Valid {
			v := endBal.Int64
			s.EndingBalanceCents = &v
		}
		sessions = append(sessions, s)
	}
	return allTime, last24h, sessions, nil
}
