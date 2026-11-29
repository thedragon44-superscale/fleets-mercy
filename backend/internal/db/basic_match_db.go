package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"

	"space-tactics-server/internal/models"
)

// ModeConfigCache stores per-mode rulesets, unit AI configs, emergent triggers,
// fleet presets, and universal unit hardware metadata in thread-safe memory.
// Rooms call SnapshotModeConfig(modeKey) at creation time so 60Hz ticks never touch SQL.
type ModeConfigCache struct {
	Mu           sync.RWMutex
	HardwareMeta map[string]models.UnitHardwareMeta              // key: unit_class
	Rulesets     map[string]models.GameModeRuleset               // key: mode_key
	UnitConfigs  map[string]map[string]models.ModeUnitAIConfig   // key: mode_key -> unit_class
	Triggers     map[string]map[string]models.ModeEmergentTrigger // key: mode_key -> trigger_key
	FleetPresets map[string][]models.ModeFleetPreset             // key: mode_key -> presets
}

var ModeCache = &ModeConfigCache{
	HardwareMeta: make(map[string]models.UnitHardwareMeta),
	Rulesets:     make(map[string]models.GameModeRuleset),
	UnitConfigs:  make(map[string]map[string]models.ModeUnitAIConfig),
	Triggers:     make(map[string]map[string]models.ModeEmergentTrigger),
	FleetPresets: make(map[string][]models.ModeFleetPreset),
}

// LoadModeConfigs loads universal payload/wreckage hardware metadata plus all per-mode
// rulesets, unit AI configs, emergent triggers, and fleet presets into ModeCache.
func LoadModeConfigs() error {
	if Conn == nil {
		return fmt.Errorf("database connection not initialized")
	}

	nextHardware := make(map[string]models.UnitHardwareMeta)
	nextRulesets := make(map[string]models.GameModeRuleset)
	nextUnitCfgs := make(map[string]map[string]models.ModeUnitAIConfig)
	nextTriggers := make(map[string]map[string]models.ModeEmergentTrigger)
	nextPresets := make(map[string][]models.ModeFleetPreset)

	// 1. Universal hardware metadata from unit_templates (Migration 008)
	hwRows, err := Conn.Query(`
		SELECT unit_class, weapon_payload_type, payload_config, wreckage_profile, ammo_capacity
		FROM unit_templates
	`)
	if err != nil {
		return fmt.Errorf("query unit_templates hardware meta: %w", err)
	}
	defer hwRows.Close()

	for hwRows.Next() {
		var meta models.UnitHardwareMeta
		var payloadRaw, wreckRaw []byte
		if err := hwRows.Scan(&meta.UnitClass, &meta.WeaponPayloadType, &payloadRaw, &wreckRaw, &meta.BaseAmmoCapacity); err != nil {
			return fmt.Errorf("scan unit_templates hardware meta: %w", err)
		}
		meta.PayloadConfigRaw = copyRawJSON(payloadRaw, "{}")
		meta.WreckageProfileRaw = copyRawJSON(wreckRaw, "{}")
		_ = json.Unmarshal(meta.PayloadConfigRaw, &meta.PayloadConfig)
		_ = json.Unmarshal(meta.WreckageProfileRaw, &meta.WreckageProfile)
		nextHardware[meta.UnitClass] = meta
	}
	if err := hwRows.Err(); err != nil {
		return fmt.Errorf("iterate unit_templates hardware meta: %w", err)
	}

	// 2. Per-mode rulesets
	rsRows, err := Conn.Query(`
		SELECT
			mode_key, display_name, fleet_weight_cap, max_battalions, max_squads,
			repair_time_1w_sec, repair_time_2w_sec, repair_time_3w_sec, repair_time_4w_sec, repair_time_5w_sec,
			repair_metal_per_weight, flagship_bay_auto_relaunch, battalion_bay_auto_relaunch,
			staggered_launch_delay_ticks, harvester_cycle_sec, harvester_yield_per_cycle,
			harvester_cargo_cap, wreckage_decay_sec, starting_resources, fog_of_war_enabled,
			custom_rules, updated_at
		FROM game_mode_rulesets
		ORDER BY mode_key ASC
	`)
	if err != nil {
		return fmt.Errorf("query game_mode_rulesets: %w", err)
	}
	defer rsRows.Close()

	for rsRows.Next() {
		var rs models.GameModeRuleset
		var startResRaw, customRaw []byte
		if err := rsRows.Scan(
			&rs.ModeKey, &rs.DisplayName, &rs.FleetWeightCap, &rs.MaxBattalions, &rs.MaxSquads,
			&rs.RepairTime1WSec, &rs.RepairTime2WSec, &rs.RepairTime3WSec, &rs.RepairTime4WSec, &rs.RepairTime5WSec,
			&rs.RepairMetalPerWeight, &rs.FlagshipBayAutoRelaunch, &rs.BattalionBayAutoRelaunch,
			&rs.StaggeredLaunchDelayTicks, &rs.HarvesterCycleSec, &rs.HarvesterYieldPerCycle,
			&rs.HarvesterCargoCap, &rs.WreckageDecaySec, &startResRaw, &rs.FogOfWarEnabled,
			&customRaw, &rs.UpdatedAt,
		); err != nil {
			return fmt.Errorf("scan game_mode_rulesets: %w", err)
		}
		rs.StartingResources = make(map[string]int)
		if len(startResRaw) > 0 {
			_ = json.Unmarshal(startResRaw, &rs.StartingResources)
		}
		rs.CustomRules = copyRawJSON(customRaw, "{}")
		nextRulesets[rs.ModeKey] = rs
	}
	if err := rsRows.Err(); err != nil {
		return fmt.Errorf("iterate game_mode_rulesets: %w", err)
	}

	// 3. Per-mode unit AI configs & overrides
	uRows, err := Conn.Query(`
		SELECT
			mode_key, unit_class, combat_doctrine, targeting_profile, retreat_policy, support_routine,
			aggro_range, leash_range, retreat_threshold, preferred_standoff_ratio, hazard_aversion,
			override_ammo_capacity, override_payload_type, override_payload_config,
			override_dps, override_max_cooldown, extra_params, updated_at
		FROM mode_unit_ai_configs
		ORDER BY mode_key ASC, unit_class ASC
	`)
	if err != nil {
		return fmt.Errorf("query mode_unit_ai_configs: %w", err)
	}
	defer uRows.Close()

	totalUnitConfigs := 0
	for uRows.Next() {
		var cfg models.ModeUnitAIConfig
		var ovAmmo, ovCooldown sql.NullInt64
		var ovPayloadType sql.NullString
		var ovDPS sql.NullFloat64
		var ovPayloadCfg, extraRaw []byte

		if err := uRows.Scan(
			&cfg.ModeKey, &cfg.UnitClass, &cfg.CombatDoctrine, &cfg.TargetingProfile, &cfg.RetreatPolicy, &cfg.SupportRoutine,
			&cfg.AggroRange, &cfg.LeashRange, &cfg.RetreatThreshold, &cfg.PreferredStandoffRatio, &cfg.HazardAversion,
			&ovAmmo, &ovPayloadType, &ovPayloadCfg,
			&ovDPS, &ovCooldown, &extraRaw, &cfg.UpdatedAt,
		); err != nil {
			return fmt.Errorf("scan mode_unit_ai_configs: %w", err)
		}
		if ovAmmo.Valid {
			v := int(ovAmmo.Int64)
			cfg.OverrideAmmoCapacity = &v
		}
		if ovPayloadType.Valid && strings.TrimSpace(ovPayloadType.String) != "" {
			s := strings.TrimSpace(ovPayloadType.String)
			cfg.OverridePayloadType = &s
		}
		if len(ovPayloadCfg) > 0 {
			cfg.OverridePayloadConfig = copyRawJSON(ovPayloadCfg, "{}")
		}
		if ovDPS.Valid {
			v := ovDPS.Float64
			cfg.OverrideDPS = &v
		}
		if ovCooldown.Valid {
			v := int(ovCooldown.Int64)
			cfg.OverrideMaxCooldown = &v
		}
		cfg.ExtraParams = copyRawJSON(extraRaw, "{}")

		if nextUnitCfgs[cfg.ModeKey] == nil {
			nextUnitCfgs[cfg.ModeKey] = make(map[string]models.ModeUnitAIConfig)
		}
		nextUnitCfgs[cfg.ModeKey][cfg.UnitClass] = cfg
		totalUnitConfigs++
	}
	if err := uRows.Err(); err != nil {
		return fmt.Errorf("iterate mode_unit_ai_configs: %w", err)
	}

	// 4. Per-mode emergent event triggers
	tRows, err := Conn.Query(`
		SELECT mode_key, trigger_key, enabled, priority, min_hold_sec, threshold_value, radius, params, updated_at
		FROM mode_emergent_triggers
		ORDER BY mode_key ASC, priority DESC, trigger_key ASC
	`)
	if err != nil {
		return fmt.Errorf("query mode_emergent_triggers: %w", err)
	}
	defer tRows.Close()

	totalTriggers := 0
	for tRows.Next() {
		var tr models.ModeEmergentTrigger
		var paramsRaw []byte
		if err := tRows.Scan(
			&tr.ModeKey, &tr.TriggerKey, &tr.Enabled, &tr.Priority,
			&tr.MinHoldSec, &tr.ThresholdValue, &tr.Radius, &paramsRaw, &tr.UpdatedAt,
		); err != nil {
			return fmt.Errorf("scan mode_emergent_triggers: %w", err)
		}
		tr.Params = copyRawJSON(paramsRaw, "{}")
		if nextTriggers[tr.ModeKey] == nil {
			nextTriggers[tr.ModeKey] = make(map[string]models.ModeEmergentTrigger)
		}
		nextTriggers[tr.ModeKey][tr.TriggerKey] = tr
		totalTriggers++
	}
	if err := tRows.Err(); err != nil {
		return fmt.Errorf("iterate mode_emergent_triggers: %w", err)
	}

	// 5. Per-mode 100W fleet presets
	pRows, err := Conn.Query(`
		SELECT
			mode_key, preset_key, display_name, description, total_weight, spawn_weight,
			fleet_composition, battalions, squads, enabled, updated_at
		FROM mode_fleet_presets
		ORDER BY mode_key ASC, preset_key ASC
	`)
	if err != nil {
		return fmt.Errorf("query mode_fleet_presets: %w", err)
	}
	defer pRows.Close()

	totalPresets := 0
	for pRows.Next() {
		var p models.ModeFleetPreset
		var compRaw, battRaw, squadRaw []byte
		if err := pRows.Scan(
			&p.ModeKey, &p.PresetKey, &p.DisplayName, &p.Description, &p.TotalWeight, &p.SpawnWeight,
			&compRaw, &battRaw, &squadRaw, &p.Enabled, &p.UpdatedAt,
		); err != nil {
			return fmt.Errorf("scan mode_fleet_presets: %w", err)
		}
		p.FleetComposition = make(map[string]int)
		if len(compRaw) > 0 {
			_ = json.Unmarshal(compRaw, &p.FleetComposition)
		}
		if len(battRaw) > 0 {
			_ = json.Unmarshal(battRaw, &p.Battalions)
		}
		if len(squadRaw) > 0 {
			_ = json.Unmarshal(squadRaw, &p.Squads)
		}
		nextPresets[p.ModeKey] = append(nextPresets[p.ModeKey], p)
		totalPresets++
	}
	if err := pRows.Err(); err != nil {
		return fmt.Errorf("iterate mode_fleet_presets: %w", err)
	}

	ModeCache.Mu.Lock()
	ModeCache.HardwareMeta = nextHardware
	ModeCache.Rulesets = nextRulesets
	ModeCache.UnitConfigs = nextUnitCfgs
	ModeCache.Triggers = nextTriggers
	ModeCache.FleetPresets = nextPresets
	ModeCache.Mu.Unlock()

	log.Printf(
		"🧠 Mode AI cache loaded: %d rulesets, %d unit AI configs, %d emergent triggers, %d fleet presets, %d hardware profiles",
		len(nextRulesets), totalUnitConfigs, totalTriggers, totalPresets, len(nextHardware),
	)
	return nil
}

// GetUnitHardwareMeta returns a copy of a unit's universal payload & wreckage metadata.
func GetUnitHardwareMeta(unitClass string) (models.UnitHardwareMeta, bool) {
	ModeCache.Mu.RLock()
	meta, ok := ModeCache.HardwareMeta[unitClass]
	ModeCache.Mu.RUnlock()
	if !ok {
		return models.UnitHardwareMeta{}, false
	}
	return cloneHardwareMeta(meta), true
}

// HydrateModeUnitConfig merges universal unit_templates physical stats + hardware metadata
// with a mode's ModeUnitAIConfig overrides (leaving unit_templates untouched).
func HydrateModeUnitConfig(cfg models.ModeUnitAIConfig, tmpl models.FleetUnit, hasTmpl bool, hw models.UnitHardwareMeta, hasHw bool) models.ResolvedModeUnitConfig {
	res := models.ResolvedModeUnitConfig{
		AI: cloneModeUnitAIConfig(cfg),
	}

	if hasTmpl {
		res.WeightClass = tmpl.WeightClass
		res.ShieldBase = tmpl.ShieldBase
		res.HullBase = tmpl.HullBase
		res.ShieldRegenRate = tmpl.ShieldRegenRate
		res.ShieldRechargeDelayTicks = tmpl.ShieldRechargeDelayTicks
		res.ArmorMitigation = tmpl.ArmorMitigation
		res.Speed = tmpl.Speed
		res.StrafingSpeed = tmpl.StrafingSpeed
		res.TurnRate = tmpl.TurnRate
		res.AngularVelocity = tmpl.AngularVelocity
		res.LateralThrustPower = tmpl.LateralThrustPower
		res.ReverseThrustPower = tmpl.ReverseThrustPower
		res.DriftCoefficient = tmpl.DriftCoefficient
		res.AccelerationCurve = tmpl.AccelerationCurve
		res.BrakingThrustPower = tmpl.BrakingThrustPower
		res.InertialDamping = tmpl.InertialDamping
		res.VisionRange = tmpl.VisionRange
		res.SensorRange = tmpl.SensorRange
		res.ProjectileRange = tmpl.ProjectileRange
		res.ProjectileSpeed = tmpl.ProjectileSpeed
		res.OptimalRange = tmpl.OptimalRange
		res.MaxRange = tmpl.MaxRange
		res.EngagementRangeCap = tmpl.EngagementRangeCap
		res.MaxThermalCapacity = tmpl.MaxThermalCapacity
		res.RadarImmunityActive = tmpl.RadarImmunityActive
		res.StealthRecoverySec = tmpl.StealthTimer
		res.ResourceHarvestingType = tmpl.ResourceHarvestingType
		res.WarpCanisterCapacity = tmpl.WarpCanisterCapacity
		res.RequiresReconTelemetry = tmpl.RequiresReconTelemetry
		res.PortDockingBayStatus = tmpl.PortDockingBayStatus
		res.StarboardDeploymentBay = tmpl.StarboardDeploymentBayStatus
		res.EffectiveMaxAmmo = tmpl.MaxAmmoCapacity
		res.EffectiveDPS = tmpl.DPS
		res.EffectiveMaxCooldown = tmpl.MaxCooldown
	}

	var basePayloadRaw json.RawMessage
	if hasHw {
		res.EffectivePayloadType = hw.WeaponPayloadType
		basePayloadRaw = hw.PayloadConfigRaw
		res.WreckageProfile = hw.WreckageProfile
		if !hasTmpl {
			res.EffectiveMaxAmmo = hw.BaseAmmoCapacity
		}
	}
	if res.EffectivePayloadType == "" {
		res.EffectivePayloadType = "kinetic_laser"
	}

	// Apply nullable per-mode overrides cleanly without mutating unit_templates
	if cfg.OverrideAmmoCapacity != nil {
		res.EffectiveMaxAmmo = *cfg.OverrideAmmoCapacity
	}
	if cfg.OverridePayloadType != nil && *cfg.OverridePayloadType != "" {
		res.EffectivePayloadType = *cfg.OverridePayloadType
	}
	if cfg.OverrideDPS != nil {
		res.EffectiveDPS = *cfg.OverrideDPS
	}
	if cfg.OverrideMaxCooldown != nil {
		res.EffectiveMaxCooldown = *cfg.OverrideMaxCooldown
	}

	mergedPayloadRaw := mergeJSONObjects(basePayloadRaw, cfg.OverridePayloadConfig)
	if len(mergedPayloadRaw) > 0 {
		_ = json.Unmarshal(mergedPayloadRaw, &res.EffectivePayloadConfig)
	}

	return res
}

// SnapshotModeConfig returns an immutable, hydrated deep copy of all config data for modeKey.
func SnapshotModeConfig(modeKey string) (models.ModeConfigSnapshot, bool) {
	ModeCache.Mu.RLock()
	rs, ok := ModeCache.Rulesets[modeKey]
	if !ok {
		ModeCache.Mu.RUnlock()
		return models.ModeConfigSnapshot{}, false
	}

	rawUnits := make(map[string]models.ModeUnitAIConfig, len(ModeCache.UnitConfigs[modeKey]))
	for k, v := range ModeCache.UnitConfigs[modeKey] {
		rawUnits[k] = cloneModeUnitAIConfig(v)
	}

	hwSnapshot := make(map[string]models.UnitHardwareMeta, len(ModeCache.HardwareMeta))
	for k, v := range ModeCache.HardwareMeta {
		hwSnapshot[k] = cloneHardwareMeta(v)
	}

	triggers := make(map[string]models.ModeEmergentTrigger, len(ModeCache.Triggers[modeKey]))
	for k, v := range ModeCache.Triggers[modeKey] {
		vCopy := v
		vCopy.Params = copyRawJSON(v.Params, "{}")
		triggers[k] = vCopy
	}

	presets := make([]models.ModeFleetPreset, 0, len(ModeCache.FleetPresets[modeKey]))
	for _, p := range ModeCache.FleetPresets[modeKey] {
		if !p.Enabled {
			continue
		}
		presets = append(presets, cloneFleetPreset(p))
	}
	ModeCache.Mu.RUnlock()

	rsCopy := cloneRuleset(rs)
	resolvedUnits := make(map[string]models.ResolvedModeUnitConfig, len(rawUnits))
	for unitClass, cfg := range rawUnits {
		tmpl, hasTmpl := GetTemplate(unitClass)
		hw, hasHw := hwSnapshot[unitClass]
		resolvedUnits[unitClass] = HydrateModeUnitConfig(cfg, tmpl, hasTmpl, hw, hasHw)
	}

	return models.ModeConfigSnapshot{
		Ruleset:      rsCopy,
		Units:        resolvedUnits,
		Triggers:     triggers,
		FleetPresets: presets,
	}, true
}

// PickRandomFleetPreset selects an enabled 100W preset fleet via weighted random choice.
func PickRandomFleetPreset(snapshot models.ModeConfigSnapshot) *models.ModeFleetPreset {
	if len(snapshot.FleetPresets) == 0 {
		return nil
	}
	totalWeight := 0
	for _, p := range snapshot.FleetPresets {
		w := p.SpawnWeight
		if w <= 0 {
			w = 1
		}
		totalWeight += w
	}
	roll := rand.Intn(totalWeight)
	acc := 0
	for i := range snapshot.FleetPresets {
		w := snapshot.FleetPresets[i].SpawnWeight
		if w <= 0 {
			w = 1
		}
		acc += w
		if roll < acc {
			chosen := cloneFleetPreset(snapshot.FleetPresets[i])
			return &chosen
		}
	}
	chosen := cloneFleetPreset(snapshot.FleetPresets[0])
	return &chosen
}

// UpsertModeRuleset persists a GameModeRuleset and refreshes ModeCache.
func UpsertModeRuleset(rs models.GameModeRuleset) error {
	if Conn == nil {
		return fmt.Errorf("database connection not initialized")
	}
	startResBytes, err := json.Marshal(rs.StartingResources)
	if err != nil {
		return fmt.Errorf("marshal starting_resources: %w", err)
	}
	customBytes := copyRawJSON(rs.CustomRules, "{}")

	_, err = Conn.Exec(`
		INSERT INTO game_mode_rulesets (
			mode_key, display_name, fleet_weight_cap, max_battalions, max_squads,
			repair_time_1w_sec, repair_time_2w_sec, repair_time_3w_sec, repair_time_4w_sec, repair_time_5w_sec,
			repair_metal_per_weight, flagship_bay_auto_relaunch, battalion_bay_auto_relaunch,
			staggered_launch_delay_ticks, harvester_cycle_sec, harvester_yield_per_cycle,
			harvester_cargo_cap, wreckage_decay_sec, starting_resources, fog_of_war_enabled,
			custom_rules, updated_at
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9, $10,
			$11, $12, $13,
			$14, $15, $16,
			$17, $18, $19::jsonb, $20,
			$21::jsonb, NOW()
		)
		ON CONFLICT (mode_key) DO UPDATE SET
			display_name                 = EXCLUDED.display_name,
			fleet_weight_cap             = EXCLUDED.fleet_weight_cap,
			max_battalions               = EXCLUDED.max_battalions,
			max_squads                   = EXCLUDED.max_squads,
			repair_time_1w_sec           = EXCLUDED.repair_time_1w_sec,
			repair_time_2w_sec           = EXCLUDED.repair_time_2w_sec,
			repair_time_3w_sec           = EXCLUDED.repair_time_3w_sec,
			repair_time_4w_sec           = EXCLUDED.repair_time_4w_sec,
			repair_time_5w_sec           = EXCLUDED.repair_time_5w_sec,
			repair_metal_per_weight      = EXCLUDED.repair_metal_per_weight,
			flagship_bay_auto_relaunch   = EXCLUDED.flagship_bay_auto_relaunch,
			battalion_bay_auto_relaunch  = EXCLUDED.battalion_bay_auto_relaunch,
			staggered_launch_delay_ticks = EXCLUDED.staggered_launch_delay_ticks,
			harvester_cycle_sec          = EXCLUDED.harvester_cycle_sec,
			harvester_yield_per_cycle    = EXCLUDED.harvester_yield_per_cycle,
			harvester_cargo_cap          = EXCLUDED.harvester_cargo_cap,
			wreckage_decay_sec           = EXCLUDED.wreckage_decay_sec,
			starting_resources           = EXCLUDED.starting_resources,
			fog_of_war_enabled           = EXCLUDED.fog_of_war_enabled,
			custom_rules                 = EXCLUDED.custom_rules,
			updated_at                   = NOW()
	`,
		rs.ModeKey, rs.DisplayName, rs.FleetWeightCap, rs.MaxBattalions, rs.MaxSquads,
		rs.RepairTime1WSec, rs.RepairTime2WSec, rs.RepairTime3WSec, rs.RepairTime4WSec, rs.RepairTime5WSec,
		rs.RepairMetalPerWeight, rs.FlagshipBayAutoRelaunch, rs.BattalionBayAutoRelaunch,
		rs.StaggeredLaunchDelayTicks, rs.HarvesterCycleSec, rs.HarvesterYieldPerCycle,
		rs.HarvesterCargoCap, rs.WreckageDecaySec, string(startResBytes), rs.FogOfWarEnabled,
		string(customBytes),
	)
	if err != nil {
		return fmt.Errorf("upsert game_mode_rulesets: %w", err)
	}
	return LoadModeConfigs()
}

// UpsertModeUnitAIConfig persists a unit's per-mode AI doctrine & optional weapon/ammo overrides.
func UpsertModeUnitAIConfig(cfg models.ModeUnitAIConfig) error {
	if Conn == nil {
		return fmt.Errorf("database connection not initialized")
	}
	if cfg.OverridePayloadType != nil && *cfg.OverridePayloadType != "" {
		if !models.ValidWeaponPayloadTypes[*cfg.OverridePayloadType] {
			return fmt.Errorf("invalid override_payload_type: %s", *cfg.OverridePayloadType)
		}
	}

	var ovPayloadCfg interface{}
	if len(cfg.OverridePayloadConfig) > 0 {
		ovPayloadCfg = string(cfg.OverridePayloadConfig)
	}
	extraBytes := copyRawJSON(cfg.ExtraParams, "{}")

	_, err := Conn.Exec(`
		INSERT INTO mode_unit_ai_configs (
			mode_key, unit_class, combat_doctrine, targeting_profile, retreat_policy, support_routine,
			aggro_range, leash_range, retreat_threshold, preferred_standoff_ratio, hazard_aversion,
			override_ammo_capacity, override_payload_type, override_payload_config,
			override_dps, override_max_cooldown, extra_params, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14::jsonb,
			$15, $16, $17::jsonb, NOW()
		)
		ON CONFLICT (mode_key, unit_class) DO UPDATE SET
			combat_doctrine          = EXCLUDED.combat_doctrine,
			targeting_profile        = EXCLUDED.targeting_profile,
			retreat_policy           = EXCLUDED.retreat_policy,
			support_routine          = EXCLUDED.support_routine,
			aggro_range              = EXCLUDED.aggro_range,
			leash_range              = EXCLUDED.leash_range,
			retreat_threshold        = EXCLUDED.retreat_threshold,
			preferred_standoff_ratio = EXCLUDED.preferred_standoff_ratio,
			hazard_aversion          = EXCLUDED.hazard_aversion,
			override_ammo_capacity   = EXCLUDED.override_ammo_capacity,
			override_payload_type    = EXCLUDED.override_payload_type,
			override_payload_config  = EXCLUDED.override_payload_config,
			override_dps             = EXCLUDED.override_dps,
			override_max_cooldown    = EXCLUDED.override_max_cooldown,
			extra_params             = EXCLUDED.extra_params,
			updated_at               = NOW()
	`,
		cfg.ModeKey, cfg.UnitClass, cfg.CombatDoctrine, cfg.TargetingProfile, cfg.RetreatPolicy, cfg.SupportRoutine,
		cfg.AggroRange, cfg.LeashRange, cfg.RetreatThreshold, cfg.PreferredStandoffRatio, cfg.HazardAversion,
		cfg.OverrideAmmoCapacity, cfg.OverridePayloadType, ovPayloadCfg,
		cfg.OverrideDPS, cfg.OverrideMaxCooldown, string(extraBytes),
	)
	if err != nil {
		return fmt.Errorf("upsert mode_unit_ai_configs: %w", err)
	}
	return LoadModeConfigs()
}

// UpsertModeEmergentTrigger persists a reactive event trigger config and refreshes ModeCache.
func UpsertModeEmergentTrigger(tr models.ModeEmergentTrigger) error {
	if Conn == nil {
		return fmt.Errorf("database connection not initialized")
	}
	paramsBytes := copyRawJSON(tr.Params, "{}")

	_, err := Conn.Exec(`
		INSERT INTO mode_emergent_triggers (
			mode_key, trigger_key, enabled, priority, min_hold_sec, threshold_value, radius, params, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, NOW())
		ON CONFLICT (mode_key, trigger_key) DO UPDATE SET
			enabled         = EXCLUDED.enabled,
			priority        = EXCLUDED.priority,
			min_hold_sec    = EXCLUDED.min_hold_sec,
			threshold_value = EXCLUDED.threshold_value,
			radius          = EXCLUDED.radius,
			params          = EXCLUDED.params,
			updated_at      = NOW()
	`,
		tr.ModeKey, tr.TriggerKey, tr.Enabled, tr.Priority, tr.MinHoldSec, tr.ThresholdValue, tr.Radius, string(paramsBytes),
	)
	if err != nil {
		return fmt.Errorf("upsert mode_emergent_triggers: %w", err)
	}
	return LoadModeConfigs()
}

// UpsertModeFleetPreset persists a 100W enemy AI preset fleet and refreshes ModeCache.
func UpsertModeFleetPreset(p models.ModeFleetPreset) error {
	if Conn == nil {
		return fmt.Errorf("database connection not initialized")
	}
	compBytes, err := json.Marshal(p.FleetComposition)
	if err != nil {
		return fmt.Errorf("marshal fleet_composition: %w", err)
	}
	battBytes, err := json.Marshal(p.Battalions)
	if err != nil {
		return fmt.Errorf("marshal battalions: %w", err)
	}
	squadBytes, err := json.Marshal(p.Squads)
	if err != nil {
		return fmt.Errorf("marshal squads: %w", err)
	}

	_, err = Conn.Exec(`
		INSERT INTO mode_fleet_presets (
			mode_key, preset_key, display_name, description, total_weight, spawn_weight,
			fleet_composition, battalions, squads, enabled, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9::jsonb, $10, NOW())
		ON CONFLICT (mode_key, preset_key) DO UPDATE SET
			display_name      = EXCLUDED.display_name,
			description       = EXCLUDED.description,
			total_weight      = EXCLUDED.total_weight,
			spawn_weight      = EXCLUDED.spawn_weight,
			fleet_composition = EXCLUDED.fleet_composition,
			battalions        = EXCLUDED.battalions,
			squads            = EXCLUDED.squads,
			enabled           = EXCLUDED.enabled,
			updated_at        = NOW()
	`,
		p.ModeKey, p.PresetKey, p.DisplayName, p.Description, p.TotalWeight, p.SpawnWeight,
		string(compBytes), string(battBytes), string(squadBytes), p.Enabled,
	)
	if err != nil {
		return fmt.Errorf("upsert mode_fleet_presets: %w", err)
	}
	return LoadModeConfigs()
}

// --- Internal Deep-Copy & JSONB Overlay Helpers ---

func copyRawJSON(raw []byte, fallback string) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(fallback)
	}
	cp := make([]byte, len(raw))
	copy(cp, raw)
	return json.RawMessage(cp)
}

func mergeJSONObjects(baseRaw, overrideRaw json.RawMessage) json.RawMessage {
	if len(overrideRaw) == 0 {
		return copyRawJSON(baseRaw, "{}")
	}
	merged := make(map[string]json.RawMessage)
	if len(baseRaw) > 0 {
		_ = json.Unmarshal(baseRaw, &merged)
	}
	overrides := make(map[string]json.RawMessage)
	if err := json.Unmarshal(overrideRaw, &overrides); err == nil {
		for k, v := range overrides {
			merged[k] = v
		}
	}
	out, err := json.Marshal(merged)
	if err != nil {
		return copyRawJSON(baseRaw, "{}")
	}
	return json.RawMessage(out)
}

func cloneHardwareMeta(m models.UnitHardwareMeta) models.UnitHardwareMeta {
	cp := m
	cp.PayloadConfigRaw = copyRawJSON(m.PayloadConfigRaw, "{}")
	cp.WreckageProfileRaw = copyRawJSON(m.WreckageProfileRaw, "{}")
	if len(m.PayloadConfig.ResourceKeys) > 0 {
		cp.PayloadConfig.ResourceKeys = append([]string(nil), m.PayloadConfig.ResourceKeys...)
	}
	if len(m.PayloadConfig.AmmoRecipe) > 0 {
		cp.PayloadConfig.AmmoRecipe = make(map[string]int, len(m.PayloadConfig.AmmoRecipe))
		for k, v := range m.PayloadConfig.AmmoRecipe {
			cp.PayloadConfig.AmmoRecipe[k] = v
		}
	}
	return cp
}

func cloneRuleset(rs models.GameModeRuleset) models.GameModeRuleset {
	cp := rs
	cp.StartingResources = make(map[string]int, len(rs.StartingResources))
	for k, v := range rs.StartingResources {
		cp.StartingResources[k] = v
	}
	cp.CustomRules = copyRawJSON(rs.CustomRules, "{}")
	return cp
}

func cloneModeUnitAIConfig(c models.ModeUnitAIConfig) models.ModeUnitAIConfig {
	cp := c
	if c.OverrideAmmoCapacity != nil {
		v := *c.OverrideAmmoCapacity
		cp.OverrideAmmoCapacity = &v
	}
	if c.OverridePayloadType != nil {
		s := *c.OverridePayloadType
		cp.OverridePayloadType = &s
	}
	if len(c.OverridePayloadConfig) > 0 {
		cp.OverridePayloadConfig = copyRawJSON(c.OverridePayloadConfig, "{}")
	}
	if c.OverrideDPS != nil {
		v := *c.OverrideDPS
		cp.OverrideDPS = &v
	}
	if c.OverrideMaxCooldown != nil {
		v := *c.OverrideMaxCooldown
		cp.OverrideMaxCooldown = &v
	}
	cp.ExtraParams = copyRawJSON(c.ExtraParams, "{}")
	return cp
}

func cloneFleetPreset(p models.ModeFleetPreset) models.ModeFleetPreset {
	cp := p
	cp.FleetComposition = make(map[string]int, len(p.FleetComposition))
	for k, v := range p.FleetComposition {
		cp.FleetComposition[k] = v
	}
	if len(p.Battalions) > 0 {
		cp.Battalions = make([]models.PresetBattalion, len(p.Battalions))
		for i, b := range p.Battalions {
			bCopy := b
			bCopy.Escorts = append([]string(nil), b.Escorts...)
			bCopy.SquadIDs = append([]int(nil), b.SquadIDs...)
			cp.Battalions[i] = bCopy
		}
	}
	if len(p.Squads) > 0 {
		cp.Squads = make([]models.PresetSquad, len(p.Squads))
		for i, sq := range p.Squads {
			sqCopy := sq
			sqCopy.Units = append([]string(nil), sq.Units...)
			sqCopy.BuddyLinks = append([]models.BuddyLink(nil), sq.BuddyLinks...)
			cp.Squads[i] = sqCopy
		}
	}
	return cp
}
