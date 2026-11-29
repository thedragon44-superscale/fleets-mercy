package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"sync"

	"space-tactics-server/internal/models"
)

var (
	ErrInvalidSPALoadout = errors.New("invalid Space Pirate's Arena loadout")
)

// SPAConfigCache holds thread-safe in-memory Space Pirate's Arena configs hydrated from PostgreSQL.
// Live rooms take an immutable SnapshotSPAConfig() at creation time so runtime ticks never query PostgreSQL.
type SPAConfigCache struct {
	Mu        sync.RWMutex
	Loaded    bool
	Ruleset   models.SPARuleset
	Units     map[string]models.SPAUnitConfig // enabled units only (key: unit_class)
	Resources map[string]models.SPAResource   // key: resource_key
	AIPresets []models.SPAAIPreset
}

var SPACache = &SPAConfigCache{
	Units:     make(map[string]models.SPAUnitConfig),
	Resources: make(map[string]models.SPAResource),
	AIPresets: make([]models.SPAAIPreset, 0),
}

// LoadSPAConfigCache loads spa_rulesets, spa_resources, spa_unit_configs, and spa_ai_presets into SPACache.
func LoadSPAConfigCache() error {
	if Conn == nil {
		return errors.New("database connection is nil")
	}

	// 1. Active ruleset
	var rs models.SPARuleset
	err := Conn.QueryRow(`
		SELECT
			ruleset_id, name, arena_width, arena_height, target_cluster_count,
			starting_resource, max_resource_meter, max_active_units_per_seat,
			cargo_drop_ttl_sec, base_offload_radius,
			squad_cost_multiplier, battalion_cost_multiplier,
			deploy_cooldown_ticks, countdown_sec,
			base_shield_regen_per_sec, base_regen_delay_sec,
			is_active, updated_at
		FROM spa_rulesets
		WHERE is_active = TRUE
		ORDER BY ruleset_id ASC
		LIMIT 1
	`).Scan(
		&rs.RulesetID, &rs.Name, &rs.ArenaWidth, &rs.ArenaHeight, &rs.TargetClusterCount,
		&rs.StartingResource, &rs.MaxResourceMeter, &rs.MaxActiveUnitsPerSeat,
		&rs.CargoDropTTLSec, &rs.BaseOffloadRadius,
		&rs.SquadCostMultiplier, &rs.BattalionCostMultiplier,
		&rs.DeployCooldownTicks, &rs.CountdownSec,
		&rs.BaseShieldRegenPerSec, &rs.BaseRegenDelaySec,
		&rs.IsActive, &rs.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("load spa_rulesets: %w", err)
	}

	// 2. Resources
	resRows, err := Conn.Query(`
		SELECT
			resource_key, enum_code, display_name, tier, harvester_unit_class,
			yield_per_sec, max_cargo_value, spawn_weight, color_hex
		FROM spa_resources
		ORDER BY enum_code ASC
	`)
	if err != nil {
		return fmt.Errorf("load spa_resources: %w", err)
	}
	defer resRows.Close()

	resources := make(map[string]models.SPAResource)
	for resRows.Next() {
		var r models.SPAResource
		if err := resRows.Scan(
			&r.ResourceKey, &r.EnumCode, &r.DisplayName, &r.Tier, &r.HarvesterUnitClass,
			&r.YieldPerSec, &r.MaxCargoValue, &r.SpawnWeight, &r.ColorHex,
		); err != nil {
			return fmt.Errorf("scan spa_resources: %w", err)
		}
		resources[r.ResourceKey] = r
	}

	// 3. Unit configs
	unitRows, err := Conn.Query(`
		SELECT
			unit_class, display_name, role_tag, weight_class, resource_cost,
			is_base, unified_vitals, is_harvester, is_command_ship,
			cargo_capacity, harvest_rate_per_sec,
			ai_behavior, proj_type, can_fire,
			shield_base, hull_base, speed, turn_rate,
			damage_per_shot, max_cooldown, projectile_speed, projectile_range, optimal_range,
			max_ammo, cryo_radius, cryo_duration_seconds, cryo_slow_factor, rally_aura_radius, is_enabled
		FROM spa_unit_configs
		WHERE is_enabled = TRUE
		ORDER BY weight_class ASC, resource_cost ASC, unit_class ASC
	`)
	if err != nil {
		return fmt.Errorf("load spa_unit_configs: %w", err)
	}
	defer unitRows.Close()

	units := make(map[string]models.SPAUnitConfig)
	for unitRows.Next() {
		var u models.SPAUnitConfig
		if err := unitRows.Scan(
			&u.UnitClass, &u.DisplayName, &u.RoleTag, &u.WeightClass, &u.ResourceCost,
			&u.IsBase, &u.UnifiedVitals, &u.IsHarvester, &u.IsCommandShip,
			&u.CargoCapacity, &u.HarvestRatePerSec,
			&u.AIBehavior, &u.ProjType, &u.CanFire,
			&u.ShieldBase, &u.HullBase, &u.Speed, &u.TurnRate,
			&u.DamagePerShot, &u.MaxCooldown, &u.ProjectileSpeed, &u.ProjectileRange, &u.OptimalRange,
			&u.MaxAmmo, &u.CryoRadius, &u.CryoDurationSeconds, &u.CryoSlowFactor, &u.RallyAuraRadius, &u.IsEnabled,
		); err != nil {
			return fmt.Errorf("scan spa_unit_configs: %w", err)
		}
		if u.TurnRate > 0.8 {
			u.TurnRate = u.TurnRate / 60.0
		}
		units[u.UnitClass] = u
	}

	// 4. AI & Starter presets
	presetRows, err := Conn.Query(`
		SELECT
			preset_key, display_name, description, is_starter_default,
			individual_units, squads, battalions, is_enabled
		FROM spa_ai_presets
		WHERE is_enabled = TRUE
		ORDER BY is_starter_default DESC, preset_key ASC
	`)
	if err != nil {
		return fmt.Errorf("load spa_ai_presets: %w", err)
	}
	defer presetRows.Close()

	presets := make([]models.SPAAIPreset, 0)
	for presetRows.Next() {
		var p models.SPAAIPreset
		var indivRaw, squadsRaw, battRaw []byte
		if err := presetRows.Scan(
			&p.PresetKey, &p.DisplayName, &p.Description, &p.IsStarterDefault,
			&indivRaw, &squadsRaw, &battRaw, &p.IsEnabled,
		); err != nil {
			return fmt.Errorf("scan spa_ai_presets: %w", err)
		}
		_ = json.Unmarshal(indivRaw, &p.IndividualUnits)
		_ = json.Unmarshal(squadsRaw, &p.Squads)
		_ = json.Unmarshal(battRaw, &p.Battalions)
		presets = append(presets, p)
	}

	SPACache.Mu.Lock()
	SPACache.Loaded = true
	SPACache.Ruleset = rs
	SPACache.Resources = resources
	SPACache.Units = units
	SPACache.AIPresets = presets
	SPACache.Mu.Unlock()

	log.Printf("⚔️ Loaded Space Pirate's Arena config cache: ruleset=%q (%d/%d RES, cap=%d), %d units, %d resources, %d presets",
		rs.Name, rs.StartingResource, rs.MaxResourceMeter, rs.MaxActiveUnitsPerSeat, len(units), len(resources), len(presets))
	return nil
}

// SnapshotSPAConfig returns a deep-copied immutable snapshot for a new Arena room or API response.
func SnapshotSPAConfig() models.SPAConfigSnapshot {
	SPACache.Mu.RLock()
	defer SPACache.Mu.RUnlock()

	unitsCopy := make(map[string]models.SPAUnitConfig, len(SPACache.Units))
	for k, v := range SPACache.Units {
		unitsCopy[k] = v
	}
	resCopy := make(map[string]models.SPAResource, len(SPACache.Resources))
	for k, v := range SPACache.Resources {
		resCopy[k] = v
	}
	presetsCopy := make([]models.SPAAIPreset, len(SPACache.AIPresets))
	for i, p := range SPACache.AIPresets {
		cp := p
		cp.IndividualUnits = append([]string(nil), p.IndividualUnits...)
		cp.Squads = make([]models.SPASquadComp, len(p.Squads))
		for j, sq := range p.Squads {
			sqCopy := sq
			sqCopy.Units = append([]string(nil), sq.Units...)
			cp.Squads[j] = sqCopy
		}
		cp.Battalions = make([]models.SPABattalionComp, len(p.Battalions))
		for j, bt := range p.Battalions {
			btCopy := bt
			btCopy.Units = append([]string(nil), bt.Units...)
			cp.Battalions[j] = btCopy
		}
		presetsCopy[i] = cp
	}

	return models.SPAConfigSnapshot{
		Ruleset:   SPACache.Ruleset,
		Units:     unitsCopy,
		Resources: resCopy,
		AIPresets: presetsCopy,
	}
}

// ComputeSPASquadCost computes the integer resource cost of a Squad Comp.
func ComputeSPASquadCost(sq models.SPASquadComp, units map[string]models.SPAUnitConfig, mult float64) (int32, bool) {
	if len(sq.Units) == 0 {
		return 0, false
	}
	if mult <= 0 {
		mult = 1.0
	}
	var sum int32
	for _, cls := range sq.Units {
		cfg, ok := units[cls]
		if !ok || !cfg.IsEnabled || cfg.IsBase {
			return 0, false
		}
		sum += cfg.ResourceCost
	}
	if mult == 1.0 {
		return sum, true
	}
	return int32(math.Round(float64(sum) * mult)), true
}

// ComputeSPABattalionCost computes the integer resource cost of a Battalion Comp (command ship + escorts).
func ComputeSPABattalionCost(bt models.SPABattalionComp, units map[string]models.SPAUnitConfig, mult float64) (int32, bool) {
	if mult <= 0 {
		mult = 1.0
	}
	var sum int32
	count := 0
	if strings.TrimSpace(bt.CommandUnit) != "" {
		cfg, ok := units[bt.CommandUnit]
		if !ok || !cfg.IsEnabled || cfg.IsBase {
			return 0, false
		}
		sum += cfg.ResourceCost
		count++
	}
	for _, cls := range bt.Units {
		cfg, ok := units[cls]
		if !ok || !cfg.IsEnabled || cfg.IsBase {
			return 0, false
		}
		sum += cfg.ResourceCost
		count++
	}
	if count == 0 {
		return 0, false
	}
	if mult == 1.0 {
		return sum, true
	}
	return int32(math.Round(float64(sum) * mult)), true
}

// ComputeLoadoutMinDeployCost finds the cheapest deployable individual unit, squad, or battalion in a loadout.
func ComputeLoadoutMinDeployCost(loadout models.SPAPlayerLoadout, snap models.SPAConfigSnapshot) int32 {
	var minCost int32 = math.MaxInt32
	for _, cls := range loadout.IndividualUnits {
		if cfg, ok := snap.Units[cls]; ok && cfg.IsEnabled && !cfg.IsBase && cfg.ResourceCost > 0 {
			if cfg.ResourceCost < minCost {
				minCost = cfg.ResourceCost
			}
		}
	}
	for _, sq := range loadout.Squads {
		if c, ok := ComputeSPASquadCost(sq, snap.Units, snap.Ruleset.SquadCostMultiplier); ok && c > 0 && c < minCost {
			minCost = c
		}
	}
	for _, bt := range loadout.Battalions {
		if c, ok := ComputeSPABattalionCost(bt, snap.Units, snap.Ruleset.BattalionCostMultiplier); ok && c > 0 && c < minCost {
			minCost = c
		}
	}
	if minCost == math.MaxInt32 {
		// Fallback to global cheapest enabled non-base unit in the ruleset
		for _, cfg := range snap.Units {
			if cfg.IsEnabled && !cfg.IsBase && cfg.ResourceCost > 0 && cfg.ResourceCost < minCost {
				minCost = cfg.ResourceCost
			}
		}
	}
	if minCost == math.MaxInt32 {
		return 50
	}
	return minCost
}

// PresetToLoadout converts an SPAAIPreset into a normalized SPAPlayerLoadout structure.
func PresetToLoadout(p models.SPAAIPreset) models.SPAPlayerLoadout {
	return models.SPAPlayerLoadout{
		SlotIndex:       0,
		Name:            p.DisplayName,
		IndividualUnits: append([]string(nil), p.IndividualUnits...),
		Squads:          append([]models.SPASquadComp(nil), p.Squads...),
		Battalions:      append([]models.SPABattalionComp(nil), p.Battalions...),
	}
}

// StarterDefaultLoadout returns the DB-seeded starter default Arena Loadout.
func StarterDefaultLoadout(snap models.SPAConfigSnapshot) models.SPAPlayerLoadout {
	for _, p := range snap.AIPresets {
		if p.IsStarterDefault {
			return PresetToLoadout(p)
		}
	}
	if len(snap.AIPresets) > 0 {
		return PresetToLoadout(snap.AIPresets[0])
	}
	// Ultimate DB-derived fallback using whatever enabled units exist
	var indiv []string
	for cls, cfg := range snap.Units {
		if cfg.IsEnabled && !cfg.IsBase {
			indiv = append(indiv, cls)
		}
	}
	sort.Strings(indiv)
	if len(indiv) > 8 {
		indiv = indiv[:8]
	}
	return models.SPAPlayerLoadout{
		SlotIndex:       1,
		Name:            "Default Arena Fleet",
		IndividualUnits: indiv,
	}
}

// GetPlayerSPALoadouts returns all saved Arena Garage slots for playerID from PostgreSQL.
func GetPlayerSPALoadouts(playerID int) ([]models.SPAPlayerLoadout, error) {
	if Conn == nil {
		return nil, errors.New("database connection is nil")
	}
	rows, err := Conn.Query(`
		SELECT loadout_id, player_id, slot_index, name, individual_units, squads, battalions, updated_at
		FROM spa_player_loadouts
		WHERE player_id = $1
		ORDER BY slot_index ASC
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.SPAPlayerLoadout, 0, 5)
	for rows.Next() {
		var l models.SPAPlayerLoadout
		var indivRaw, squadsRaw, battRaw []byte
		if err := rows.Scan(&l.LoadoutID, &l.PlayerID, &l.SlotIndex, &l.Name, &indivRaw, &squadsRaw, &battRaw, &l.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(indivRaw, &l.IndividualUnits)
		_ = json.Unmarshal(squadsRaw, &l.Squads)
		_ = json.Unmarshal(battRaw, &l.Battalions)
		if l.IndividualUnits == nil {
			l.IndividualUnits = []string{}
		}
		if l.Squads == nil {
			l.Squads = []models.SPASquadComp{}
		}
		if l.Battalions == nil {
			l.Battalions = []models.SPABattalionComp{}
		}
		list = append(list, l)
	}
	return list, nil
}

// GetPlayerSPALoadoutSlot fetches a single Arena Garage loadout slot, or nil if not found.
func GetPlayerSPALoadoutSlot(playerID, slotIndex int) (*models.SPAPlayerLoadout, error) {
	if Conn == nil || playerID <= 0 || slotIndex < 1 || slotIndex > 5 {
		return nil, nil
	}
	var l models.SPAPlayerLoadout
	var indivRaw, squadsRaw, battRaw []byte
	err := Conn.QueryRow(`
		SELECT loadout_id, player_id, slot_index, name, individual_units, squads, battalions, updated_at
		FROM spa_player_loadouts
		WHERE player_id = $1 AND slot_index = $2
	`, playerID, slotIndex).Scan(&l.LoadoutID, &l.PlayerID, &l.SlotIndex, &l.Name, &indivRaw, &squadsRaw, &battRaw, &l.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(indivRaw, &l.IndividualUnits)
	_ = json.Unmarshal(squadsRaw, &l.Squads)
	_ = json.Unmarshal(battRaw, &l.Battalions)
	return &l, nil
}

// ValidateAndNormalizeSPALoadout enforces Arena Garage rules against the active PostgreSQL SPACache.
func ValidateAndNormalizeSPALoadout(req *models.SaveSPALoadoutRequest) error {
	snap := SnapshotSPAConfig()
	if req.PlayerID <= 0 {
		return fmt.Errorf("%w: invalid playerId", ErrInvalidSPALoadout)
	}
	if req.SlotIndex < 1 || req.SlotIndex > 5 {
		return fmt.Errorf("%w: slotIndex must be between 1 and 5", ErrInvalidSPALoadout)
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = fmt.Sprintf("Arena Loadout %d", req.SlotIndex)
	}
	if len(req.Name) > 80 {
		req.Name = req.Name[:80]
	}

	// 1. Validate Individual Units (1..8 unique enabled non-base units, >= 1 harvester)
	seen := make(map[string]bool)
	cleanedIndiv := make([]string, 0, len(req.IndividualUnits))
	hasHarvester := false
	for _, cls := range req.IndividualUnits {
		cls = strings.TrimSpace(cls)
		if cls == "" || seen[cls] {
			continue
		}
		cfg, ok := snap.Units[cls]
		if !ok || !cfg.IsEnabled || cfg.IsBase {
			return fmt.Errorf("%w: unknown or disabled unit class %q", ErrInvalidSPALoadout, cls)
		}
		seen[cls] = true
		cleanedIndiv = append(cleanedIndiv, cls)
		if cfg.IsHarvester {
			hasHarvester = true
		}
	}
	if len(cleanedIndiv) == 0 || len(cleanedIndiv) > 8 {
		return fmt.Errorf("%w: individualUnits must contain 1 to 8 unique unit classes", ErrInvalidSPALoadout)
	}
	if !hasHarvester {
		return fmt.Errorf("%w: individualUnits must include at least one harvester class", ErrInvalidSPALoadout)
	}
	req.IndividualUnits = cleanedIndiv

	// 2. Validate Squad Comps (0..4 squads, 2..5 units each, cost < max_resource_meter)
	if len(req.Squads) > 4 {
		return fmt.Errorf("%w: maximum 4 squad comps allowed", ErrInvalidSPALoadout)
	}
	validFormations := map[string]bool{"wedge": true, "line": true, "flank": true, "guard": true}
	validDoctrines := map[string]bool{
		"skirmish_seek": true, "raid_harvesters": true, "escort_harvesters": true, "assault_base": true,
	}
	cleanedSquads := make([]models.SPASquadComp, 0, len(req.Squads))
	for idx, sq := range req.Squads {
		if len(sq.Units) < 2 || len(sq.Units) > 5 {
			return fmt.Errorf("%w: squad %d must have between 2 and 5 ships", ErrInvalidSPALoadout, idx+1)
		}
		sq.ID = idx + 1
		sq.Name = strings.TrimSpace(sq.Name)
		if sq.Name == "" {
			sq.Name = fmt.Sprintf("Squad %d", sq.ID)
		}
		if !validFormations[sq.Formation] {
			sq.Formation = "wedge"
		}
		if !validDoctrines[sq.Doctrine] {
			sq.Doctrine = "skirmish_seek"
		}
		if sq.LeaderSlot < 0 || sq.LeaderSlot >= len(sq.Units) {
			sq.LeaderSlot = 0
		}
		cost, ok := ComputeSPASquadCost(sq, snap.Units, snap.Ruleset.SquadCostMultiplier)
		if !ok {
			return fmt.Errorf("%w: squad %d contains an invalid unit class", ErrInvalidSPALoadout, sq.ID)
		}
		if snap.Ruleset.MaxResourceMeter > 0 && cost >= snap.Ruleset.MaxResourceMeter {
			return fmt.Errorf("%w: squad %q costs %d which must be below max meter %d", ErrInvalidSPALoadout, sq.Name, cost, snap.Ruleset.MaxResourceMeter)
		}
		cleanedSquads = append(cleanedSquads, sq)
	}
	req.Squads = cleanedSquads

	// 3. Validate Battalion Comps (0..2 battalions, 1 command/anchor + 2..6 escorts, cost < max_resource_meter)
	if len(req.Battalions) > 2 {
		return fmt.Errorf("%w: maximum 2 battalion comps allowed", ErrInvalidSPALoadout)
	}
	validStances := map[string]bool{"vanguard": true, "siege": true, "defensive": true}
	cleanedBattalions := make([]models.SPABattalionComp, 0, len(req.Battalions))
	for idx, bt := range req.Battalions {
		bt.ID = idx + 1
		bt.Name = strings.TrimSpace(bt.Name)
		if bt.Name == "" {
			bt.Name = fmt.Sprintf("Battalion %d", bt.ID)
		}
		if !validStances[bt.Stance] {
			bt.Stance = "vanguard"
		}
		bt.CommandUnit = strings.TrimSpace(bt.CommandUnit)
		if bt.CommandUnit == "" {
			bt.CommandUnit = "battalion_command_ship"
		}
		if len(bt.Units) < 2 || len(bt.Units) > 6 {
			return fmt.Errorf("%w: battalion %d must have between 2 and 6 escort ships", ErrInvalidSPALoadout, bt.ID)
		}
		cost, ok := ComputeSPABattalionCost(bt, snap.Units, snap.Ruleset.BattalionCostMultiplier)
		if !ok {
			return fmt.Errorf("%w: battalion %d contains an invalid unit class", ErrInvalidSPALoadout, bt.ID)
		}
		if snap.Ruleset.MaxResourceMeter > 0 && cost >= snap.Ruleset.MaxResourceMeter {
			return fmt.Errorf("%w: battalion %q costs %d which must be below max meter %d", ErrInvalidSPALoadout, bt.Name, cost, snap.Ruleset.MaxResourceMeter)
		}
		cleanedBattalions = append(cleanedBattalions, bt)
	}
	req.Battalions = cleanedBattalions

	return nil
}

// SavePlayerSPALoadout validates and persists a player's Arena Garage slot to PostgreSQL.
func SavePlayerSPALoadout(req models.SaveSPALoadoutRequest) (models.SPAPlayerLoadout, error) {
	if Conn == nil {
		return models.SPAPlayerLoadout{}, errors.New("database connection is nil")
	}
	if err := ValidateAndNormalizeSPALoadout(&req); err != nil {
		return models.SPAPlayerLoadout{}, err
	}

	indivJSON, err := json.Marshal(req.IndividualUnits)
	if err != nil {
		return models.SPAPlayerLoadout{}, err
	}
	squadsJSON, err := json.Marshal(req.Squads)
	if err != nil {
		return models.SPAPlayerLoadout{}, err
	}
	battJSON, err := json.Marshal(req.Battalions)
	if err != nil {
		return models.SPAPlayerLoadout{}, err
	}

	var saved models.SPAPlayerLoadout
	err = Conn.QueryRow(`
		INSERT INTO spa_player_loadouts (player_id, slot_index, name, individual_units, squads, battalions, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		ON CONFLICT (player_id, slot_index)
		DO UPDATE SET
			name = EXCLUDED.name,
			individual_units = EXCLUDED.individual_units,
			squads = EXCLUDED.squads,
			battalions = EXCLUDED.battalions,
			updated_at = NOW()
		RETURNING loadout_id, player_id, slot_index, name, updated_at
	`, req.PlayerID, req.SlotIndex, req.Name, indivJSON, squadsJSON, battJSON).Scan(
		&saved.LoadoutID, &saved.PlayerID, &saved.SlotIndex, &saved.Name, &saved.UpdatedAt,
	)
	if err != nil {
		return models.SPAPlayerLoadout{}, err
	}
	saved.IndividualUnits = req.IndividualUnits
	saved.Squads = req.Squads
	saved.Battalions = req.Battalions
	return saved, nil
}
