-- ============================================================================
-- Migration 008: Basic Match (100W PvP Model) & Mode-Configurable Core AI
-- Safe to run multiple times (idempotent DDL, empty-only backfills, ON CONFLICT).
--
-- Leaves unit_templates.ammo_capacity untouched so TDM & Sandbox remain
-- unaffected; Basic Match finite ammo caps live in mode_unit_ai_configs.
-- ============================================================================

BEGIN;

-- ----------------------------------------------------------------------------
-- 1. UNIVERSAL HARDWARE EXTENSIONS ON unit_templates
--    (Weapon Payload Delivery Type, Payload Config JSONB, Wreckage Profile)
-- ----------------------------------------------------------------------------

ALTER TABLE unit_templates
    ADD COLUMN IF NOT EXISTS weapon_payload_type VARCHAR(48) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS payload_config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS wreckage_profile    JSONB NOT NULL DEFAULT '{}'::jsonb;

-- Empty-only backfill for weapon_payload_type (preserves custom edits)
UPDATE unit_templates
SET weapon_payload_type = CASE unit_class
    WHEN 'viper_interceptor'      THEN 'kinetic_laser'
    WHEN 'ion_interceptor'        THEN 'ion_pulse'
    WHEN 'recon_probe'            THEN 'none'
    WHEN 'phantom_transport'      THEN 'sabotage_pulse'
    WHEN 'assault_gunship'        THEN 'kinetic_rotary'
    WHEN 'aegis_repair'           THEN 'repair_nanite_beam'
    WHEN 'mining_barge'           THEN 'extraction_beam'
    WHEN 'plasma_skimmer'         THEN 'extraction_beam'
    WHEN 'grav_extractor'         THEN 'extraction_beam'
    WHEN 'supply_tender'          THEN 'resupply_tether'
    WHEN 'command_escort'         THEN 'kinetic_laser'
    WHEN 'cryo_flak'              THEN 'cryo_flak_shell'
    WHEN 'specter_jammer'         THEN 'none'
    WHEN 'vortex_minelayer'       THEN 'graviton_mine'
    WHEN 'lancer_corvette'        THEN 'railgun_slug'
    WHEN 'torpedo_bomber'         THEN 'torpedo_explosive'
    WHEN 'gun_emplacement'        THEN 'heavy_artillery'
    WHEN 'aegis_wall'             THEN 'umbrella_shield_emitter'
    WHEN 'battalion_command_ship' THEN 'beam_raycast'
    WHEN 'flagship'               THEN 'beam_raycast'
    WHEN 'warp_frigate'           THEN 'none'
    ELSE 'kinetic_laser'
END
WHERE weapon_payload_type = '';

ALTER TABLE unit_templates
    ALTER COLUMN weapon_payload_type SET DEFAULT 'kinetic_laser';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'unit_templates_weapon_payload_type_check'
    ) THEN
        ALTER TABLE unit_templates
            ADD CONSTRAINT unit_templates_weapon_payload_type_check
            CHECK (weapon_payload_type IN (
                'none',
                'kinetic_laser',
                'kinetic_rotary',
                'ion_pulse',
                'railgun_slug',
                'torpedo_explosive',
                'cryo_flak_shell',
                'graviton_mine',
                'heavy_artillery',
                'beam_raycast',
                'sabotage_pulse',
                'repair_nanite_beam',
                'umbrella_shield_emitter',
                'extraction_beam',
                'resupply_tether'
            ));
    END IF;
END $$;

-- Empty-only backfill for payload_config JSONB
UPDATE unit_templates
SET payload_config = CASE unit_class
    WHEN 'viper_interceptor'      THEN '{"shield_mult":1.0,"hull_mult":1.0,"burst_count":2}'::jsonb
    WHEN 'ion_interceptor'        THEN '{"shield_mult":2.2,"hull_mult":0.25,"ion_disable_sec":2.0,"freeze_shield_regen":true}'::jsonb
    WHEN 'recon_probe'            THEN '{}'::jsonb
    WHEN 'phantom_transport'      THEN '{"shield_mult":1.0,"hull_mult":1.2,"decloak_on_fire":true,"stealth_recovery_sec":5.0}'::jsonb
    WHEN 'assault_gunship'        THEN '{"shield_mult":1.0,"hull_mult":1.0,"burst_count":3}'::jsonb
    WHEN 'aegis_repair'           THEN '{"repair_range":220.0,"repair_hull_per_sec":45.0,"repair_shield_per_sec":60.0,"reconstruct_shattered_shields":true,"metal_cost_per_sec":6.0}'::jsonb
    WHEN 'mining_barge'           THEN '{"extract_range":120.0,"resource_keys":["metal","ore"]}'::jsonb
    WHEN 'plasma_skimmer'         THEN '{"extract_range":120.0,"nebula_immune":true,"resource_keys":["isotopes","plasma_gas"]}'::jsonb
    WHEN 'grav_extractor'         THEN '{"extract_range":140.0,"singularity_interface":true,"resource_keys":["graviton_cores"]}'::jsonb
    WHEN 'supply_tender'          THEN '{"tether_range":220.0,"salvage_range":160.0,"synth_delay_sec":2.5,"instant_crate_transfer":true}'::jsonb
    WHEN 'command_escort'         THEN '{"shield_mult":1.0,"hull_mult":1.0,"fire_cycle_sec":3.0,"cooldown_sec":1.0}'::jsonb
    WHEN 'cryo_flak'              THEN '{"cloud_radius":75.0,"cloud_duration_sec":10.0,"slow_mult":0.55,"cooldown_penalty_mult":1.4,"shield_bypass_dps":18.0,"intercepts_torpedoes":true,"ammo_recipe":{"metal":4,"plasma_gas":4}}'::jsonb
    WHEN 'specter_jammer'         THEN '{"cloak_radius":260.0,"min_shield_ratio":0.75}'::jsonb
    WHEN 'vortex_minelayer'       THEN '{"mine_trigger_radius":95.0,"vortex_radius":165.0,"vortex_duration_sec":5.0,"vortex_pull_force":0.45,"shield_damage":65.0,"hull_damage":0.0,"strips_stealth":true,"ammo_recipe":{"metal":3,"plasma_gas":2,"graviton_cores":1}}'::jsonb
    WHEN 'lancer_corvette'        THEN '{"shield_mult":0.85,"hull_mult":1.65,"armor_pierce":0.5,"ammo_recipe":{"metal":8,"plasma_gas":4,"isotopes":2}}'::jsonb
    WHEN 'torpedo_bomber'         THEN '{"aoe_radius":85.0,"shield_mult":0.35,"hull_mult":2.4,"burst_count":2,"interceptable_by_cryo":true,"ammo_recipe":{"ore":6,"isotopes":5,"plasma_gas":4}}'::jsonb
    WHEN 'gun_emplacement'        THEN '{"shield_mult":1.1,"hull_mult":1.2,"sustained_fire_sec":10.0,"cooling_sec":3.0,"ammo_recipe":{"ore":5,"graviton_cores":2}}'::jsonb
    WHEN 'aegis_wall'             THEN '{"umbrella_exclusive":true,"umbrella_radius":125.0,"umbrella_arc_deg":180.0,"blocks_enemy_projectiles":true,"blocks_enemy_beams":true,"friendly_pass_through":true}'::jsonb
    WHEN 'battalion_command_ship' THEN '{"beam_duration_sec":2.5,"beam_cooldown_sec":8.0,"beam_width":16.0,"piercing":false,"drops_front_shield_on_fire":true}'::jsonb
    WHEN 'flagship'               THEN '{"beam_duration_sec":3.0,"beam_cooldown_sec":10.0,"beam_width":22.0,"piercing":true,"beam_range":2000.0}'::jsonb
    WHEN 'warp_frigate'           THEN '{"max_canisters":10,"wormhole_radius":140.0,"collapse_blast_radius":260.0,"collapse_blast_damage":400.0,"ammo_recipe":{"graviton_cores":10}}'::jsonb
    ELSE '{}'::jsonb
END
WHERE payload_config = '{}'::jsonb;

-- Empty-only backfill for wreckage_profile JSONB (structural metal/ore scaled by weight + volatile blast risk)
UPDATE unit_templates
SET wreckage_profile = CASE unit_class
    WHEN 'torpedo_bomber'   THEN '{"base_metal":400,"base_ore":160,"preserves_ammo":true,"volatile_blast_radius":150.0,"volatile_blast_damage":220.0}'::jsonb
    WHEN 'vortex_minelayer' THEN '{"base_metal":300,"base_ore":120,"preserves_ammo":true,"volatile_blast_radius":130.0,"volatile_blast_damage":150.0}'::jsonb
    ELSE jsonb_build_object(
        'base_metal', GREATEST(1, weight_class) * 100,
        'base_ore', GREATEST(1, weight_class) * 40,
        'preserves_ammo', TRUE,
        'volatile_blast_radius', 0.0,
        'volatile_blast_damage', 0.0
    )
END
WHERE wreckage_profile = '{}'::jsonb;

-- Universal hardware corrections (non-destructive, does NOT touch ammo_capacity)
UPDATE unit_templates SET weight_class = 2 WHERE unit_class = 'supply_tender' AND weight_class <> 2;
UPDATE unit_templates SET radar_immunity_active = TRUE WHERE unit_class = 'phantom_transport' AND radar_immunity_active = FALSE;
UPDATE unit_templates SET resource_harvesting_type = 1 WHERE unit_class = 'mining_barge' AND resource_harvesting_type = 0;
UPDATE unit_templates SET resource_harvesting_type = 3 WHERE unit_class = 'plasma_skimmer' AND resource_harvesting_type = 0;
UPDATE unit_templates SET resource_harvesting_type = 5 WHERE unit_class = 'grav_extractor' AND resource_harvesting_type = 0;
UPDATE unit_templates
SET
    sensor_range         = CASE WHEN sensor_range = 0 THEN 1200.0 ELSE sensor_range END,
    optimal_range        = CASE WHEN optimal_range = 0 THEN 1200.0 ELSE optimal_range END,
    max_range            = CASE WHEN max_range = 0 THEN 2000.0 ELSE max_range END,
    engagement_range_cap = CASE WHEN engagement_range_cap = 0 THEN 2000.0 ELSE engagement_range_cap END
WHERE unit_class = 'flagship';

-- ----------------------------------------------------------------------------
-- 2. GARAGE LOADOUT TACTICAL EXTENSION (BACKWARD-COMPATIBLE)
-- ----------------------------------------------------------------------------

ALTER TABLE player_loadouts
    ADD COLUMN IF NOT EXISTS tactical_config JSONB NOT NULL DEFAULT '{}'::jsonb;

-- ----------------------------------------------------------------------------
-- 3. PER-MODE RULESETS (100W FLEET CAP, WEIGHT REPAIR TIMES, 5-RESOURCE ECON)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS game_mode_rulesets (
    mode_key                     VARCHAR(64) PRIMARY KEY,
    display_name                 VARCHAR(100) NOT NULL,
    fleet_weight_cap             INT NOT NULL DEFAULT 100 CHECK (fleet_weight_cap > 0),
    max_battalions               SMALLINT NOT NULL DEFAULT 2 CHECK (max_battalions >= 0),
    max_squads                   SMALLINT NOT NULL DEFAULT 4 CHECK (max_squads > 0),
    repair_time_1w_sec           DOUBLE PRECISION NOT NULL DEFAULT 4.0  CHECK (repair_time_1w_sec > 0),
    repair_time_2w_sec           DOUBLE PRECISION NOT NULL DEFAULT 7.0  CHECK (repair_time_2w_sec > 0),
    repair_time_3w_sec           DOUBLE PRECISION NOT NULL DEFAULT 11.0 CHECK (repair_time_3w_sec > 0),
    repair_time_4w_sec           DOUBLE PRECISION NOT NULL DEFAULT 16.0 CHECK (repair_time_4w_sec > 0),
    repair_time_5w_sec           DOUBLE PRECISION NOT NULL DEFAULT 22.0 CHECK (repair_time_5w_sec > 0),
    repair_metal_per_weight      INT NOT NULL DEFAULT 50 CHECK (repair_metal_per_weight >= 0),
    flagship_bay_auto_relaunch   BOOLEAN NOT NULL DEFAULT FALSE,
    battalion_bay_auto_relaunch  BOOLEAN NOT NULL DEFAULT TRUE,
    staggered_launch_delay_ticks INT NOT NULL DEFAULT 18 CHECK (staggered_launch_delay_ticks >= 1),
    harvester_cycle_sec          DOUBLE PRECISION NOT NULL DEFAULT 3.0 CHECK (harvester_cycle_sec > 0),
    harvester_yield_per_cycle    INT NOT NULL DEFAULT 50 CHECK (harvester_yield_per_cycle > 0),
    harvester_cargo_cap          INT NOT NULL DEFAULT 500 CHECK (harvester_cargo_cap > 0),
    wreckage_decay_sec           DOUBLE PRECISION NOT NULL DEFAULT 180.0 CHECK (wreckage_decay_sec > 0),
    starting_resources           JSONB NOT NULL DEFAULT '{"metal":600,"ore":300,"isotopes":200,"plasma_gas":200,"graviton_cores":100}'::jsonb,
    fog_of_war_enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    custom_rules                 JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at                   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO game_mode_rulesets (
    mode_key, display_name, fleet_weight_cap, max_battalions, max_squads,
    repair_time_1w_sec, repair_time_2w_sec, repair_time_3w_sec, repair_time_4w_sec, repair_time_5w_sec,
    repair_metal_per_weight, flagship_bay_auto_relaunch, battalion_bay_auto_relaunch,
    staggered_launch_delay_ticks, harvester_cycle_sec, harvester_yield_per_cycle,
    harvester_cargo_cap, wreckage_decay_sec, starting_resources, fog_of_war_enabled
) VALUES (
    'basic_match',
    'Basic Match (100W Fleet Command)',
    100, 2, 4,
    4.0, 7.0, 11.0, 16.0, 22.0,
    50, FALSE, TRUE,
    18, 3.0, 50,
    500, 180.0,
    '{"metal":600,"ore":300,"isotopes":200,"plasma_gas":200,"graviton_cores":100}'::jsonb,
    TRUE
)
ON CONFLICT (mode_key) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 4. PER-MODE UNIT AI CONFIGS & WEAPON/AMMO OVERRIDES
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS mode_unit_ai_configs (
    mode_key                 VARCHAR(64) NOT NULL REFERENCES game_mode_rulesets(mode_key) ON DELETE CASCADE,
    unit_class               VARCHAR(64) NOT NULL,
    combat_doctrine          VARCHAR(64) NOT NULL,
    targeting_profile        VARCHAR(64) NOT NULL,
    retreat_policy           VARCHAR(64) NOT NULL,
    support_routine          VARCHAR(64) NOT NULL DEFAULT 'none',
    aggro_range              DOUBLE PRECISION NOT NULL DEFAULT 800.0,
    leash_range              DOUBLE PRECISION NOT NULL DEFAULT 500.0,
    retreat_threshold        DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    preferred_standoff_ratio DOUBLE PRECISION NOT NULL DEFAULT 0.85,
    hazard_aversion          DOUBLE PRECISION NOT NULL DEFAULT 1.0,
    override_ammo_capacity   INT,
    override_payload_type    VARCHAR(48),
    override_payload_config  JSONB,
    override_dps             DOUBLE PRECISION,
    override_max_cooldown    INT,
    extra_params             JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (mode_key, unit_class),
    CHECK (override_payload_type IS NULL OR override_payload_type IN (
        'none',
        'kinetic_laser',
        'kinetic_rotary',
        'ion_pulse',
        'railgun_slug',
        'torpedo_explosive',
        'cryo_flak_shell',
        'graviton_mine',
        'heavy_artillery',
        'beam_raycast',
        'sabotage_pulse',
        'repair_nanite_beam',
        'umbrella_shield_emitter',
        'extraction_beam',
        'resupply_tether'
    ))
);

INSERT INTO mode_unit_ai_configs (
    mode_key, unit_class, combat_doctrine, targeting_profile, retreat_policy, support_routine,
    aggro_range, leash_range, retreat_threshold, preferred_standoff_ratio, hazard_aversion,
    override_ammo_capacity
) VALUES
    ('basic_match', 'viper_interceptor',      'cut_the_pie',                  'nearest_skirmish',            'fight_to_death',           'none',                        700.0,  550.0, 0.00, 0.70, 1.0, -1),
    ('basic_match', 'ion_interceptor',        'buddy_shadow_suppress',        'synced_highest_dps_ally',     'fight_to_death',           'none',                        700.0,  450.0, 0.00, 0.80, 1.0, -1),
    ('basic_match', 'recon_probe',            'recon_sweep_orbit',            'none',                        'proximity_flee',           'recon_telemetry_anchor',     2500.0,    0.0, 0.00, 1.00, 1.3,  0),
    ('basic_match', 'phantom_transport',      'stealth_infiltrator',          'recon_hunter',                'fight_to_death',           'stealth_cloak',              1200.0,  650.0, 0.00, 0.45, 1.1, -1),
    ('basic_match', 'assault_gunship',        'hit_and_run_strafe',           'subsystem_and_logistics',     'shield_break_retreat',     'none',                        850.0,  500.0, 0.00, 0.75, 1.0, -1),
    ('basic_match', 'aegis_repair',           'triage_meatshield_orbit',      'triage_priority',             'cache_depletion_fallback', 'field_repair_tether',         600.0,  320.0, 0.00, 0.50, 1.2, -1),
    ('basic_match', 'mining_barge',           'harvester_extract_offload',    'resource_node_metal_ore',     'shield_break_retreat',     'harvest_offload',             600.0,  250.0, 0.00, 0.50, 1.4, -1),
    ('basic_match', 'plasma_skimmer',         'harvester_extract_offload',    'resource_node_iso_plasma',    'shield_break_retreat',     'harvest_offload',             600.0,  250.0, 0.00, 0.50, 1.0, -1),
    ('basic_match', 'grav_extractor',         'harvester_extract_offload',    'resource_node_graviton',      'shield_break_retreat',     'harvest_offload',             600.0,  250.0, 0.00, 0.50, 0.8, -1),
    ('basic_match', 'supply_tender',          'logistics_courier_salvager',   'logistics_priority_queue',    'shield_break_retreat',     'munition_synth_and_salvage',  600.0,  300.0, 0.00, 0.50, 1.4, -1),
    ('basic_match', 'command_escort',         'capital_bodyguard_screen',     'closest_threat_to_vip',       'shield_break_retreat',     'passive_radar_relay',        1200.0,  280.0, 0.10, 0.80, 1.0, -1),
    ('basic_match', 'cryo_flak',              'area_denial_screen',           'anti_swarm_light',            'shield_break_retreat',     'cryo_corridor_denial',        750.0,  400.0, 0.10, 0.85, 1.1, 40),
    ('basic_match', 'specter_jammer',         'cloak_blanket_shadow',         'none',                        'shield_threshold_retreat', 'cloak_blanket_aura',          600.0,  260.0, 0.75, 0.60, 1.3,  0),
    ('basic_match', 'vortex_minelayer',       'chokepoint_mine_sow',          'terrain_bottleneck',          'shield_break_retreat',     'minefield_sow',               800.0,  500.0, 0.00, 0.85, 1.2, 50),
    ('basic_match', 'lancer_corvette',        'standoff_sniper',              'high_value_asset_priority',   'shield_break_retreat',     'none',                       1800.0,  600.0, 0.00, 0.96, 1.2, 10),
    ('basic_match', 'torpedo_bomber',         'siege_volley_cycle',           'shield_broken_capital',       'shield_break_retreat',     'none',                       1000.0,  550.0, 0.00, 0.75, 1.1, 12),
    ('basic_match', 'gun_emplacement',        'landmark_bolt_turret',         'nearest_in_range',            'fight_to_death',           'landmark_anchor',            1000.0,    0.0, 0.00, 0.95, 1.0, 60),
    ('basic_match', 'aegis_wall',             'directional_shield_intercept', 'highest_incoming_dps_vector', 'shield_break_retreat',     'umbrella_shield_projection',  900.0,  350.0, 0.00, 0.65, 1.2, -1),
    ('basic_match', 'battalion_command_ship', 'command_rear_anchor',          'regional_defense',            'hull_threshold_retreat',   'battalion_bay_and_relay',    1200.0,  600.0, 0.25, 0.90, 1.4, -1),
    ('basic_match', 'flagship',               'strategic_rear_command',       'highest_threat_in_arc',       'none',                     'flagship_bay_and_command',   2000.0,    0.0, 0.00, 0.92, 1.5, -1),
    ('basic_match', 'warp_frigate',           'recon_anchor_wormhole',        'none',                        'fight_to_death',           'wormhole_bridge_and_tow',    1500.0,    0.0, 0.00, 1.00, 1.3, 10)
ON CONFLICT (mode_key, unit_class) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 5. PER-MODE EMERGENT EVENT BUS TRIGGERS (ALWAYS ACTIVE IN BASIC MATCH / PVP)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS mode_emergent_triggers (
    mode_key        VARCHAR(64) NOT NULL REFERENCES game_mode_rulesets(mode_key) ON DELETE CASCADE,
    trigger_key     VARCHAR(64) NOT NULL,
    enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    priority        SMALLINT NOT NULL DEFAULT 50,
    min_hold_sec    DOUBLE PRECISION NOT NULL DEFAULT 4.0 CHECK (min_hold_sec >= 0),
    threshold_value DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    radius          DOUBLE PRECISION NOT NULL DEFAULT 0.0,
    params          JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (mode_key, trigger_key)
);

INSERT INTO mode_emergent_triggers (
    mode_key, trigger_key, enabled, priority, min_hold_sec, threshold_value, radius, params
) VALUES
    ('basic_match', 'capital_shield_collapse',     TRUE, 90, 5.0, 0.00, 1200.0, '{"override_doctrine":"BODYGUARD","applies_to":["command_escort","aegis_wall","viper_interceptor"]}'::jsonb),
    ('basic_match', 'squad_casualty_retreat',      TRUE, 85, 6.0, 0.50,    0.0, '{"override_doctrine":"RETREAT","exclude_policies":["fight_to_death"]}'::jsonb),
    ('basic_match', 'squad_leader_destroyed',      TRUE, 80, 4.0, 2.00,    0.0, '{"elect_deputy":true,"panic_window_sec":4.0,"panic_override":"RETREAT"}'::jsonb),
    ('basic_match', 'battalion_command_destroyed', TRUE, 78, 6.0, 0.00, 1800.0, '{"fallback_doctrine":"RETREAT","high_morale_doctrine":"SEEK"}'::jsonb),
    ('basic_match', 'enemy_shield_collapse',       TRUE, 70, 3.5, 0.00, 2200.0, '{"override_target":"opportunity_fire","applies_to":["lancer_corvette","torpedo_bomber"]}'::jsonb),
    ('basic_match', 'stealth_broken',              TRUE, 68, 4.0, 0.00, 1400.0, '{"override_doctrine":"SEEK","applies_to":["phantom_transport","viper_interceptor","assault_gunship"]}'::jsonb),
    ('basic_match', 'supply_tender_destroyed',     TRUE, 65, 8.0, 0.30,    0.0, '{"low_ammo_mode":"CONSERVE_AMMO"}'::jsonb),
    ('basic_match', 'vanguard_breakthrough',       TRUE, 60, 6.0, 3.00, 1500.0, '{"kill_window_sec":15.0,"override_doctrine":"SEEK","applies_to":["aegis_wall","command_escort","assault_gunship"]}'::jsonb),
    ('basic_match', 'resource_discovered',         TRUE, 55, 2.0, 0.00,    0.0, '{"route_idle_harvesters":true}'::jsonb),
    ('basic_match', 'wreck_spawned',               TRUE, 55, 2.0, 0.00,    0.0, '{"route_idle_tenders":true,"prioritize_premade_ammo":true}'::jsonb)
ON CONFLICT (mode_key, trigger_key) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 6. CONFIGURABLE 100W ENEMY AI PRESET FLEETS (3 DISTINCT PRESETS SEEDED)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS mode_fleet_presets (
    mode_key          VARCHAR(64) NOT NULL REFERENCES game_mode_rulesets(mode_key) ON DELETE CASCADE,
    preset_key        VARCHAR(64) NOT NULL,
    display_name      VARCHAR(100) NOT NULL,
    description       TEXT NOT NULL DEFAULT '',
    total_weight      INT NOT NULL CHECK (total_weight > 0),
    spawn_weight      INT NOT NULL DEFAULT 10 CHECK (spawn_weight > 0),
    fleet_composition JSONB NOT NULL DEFAULT '{}'::jsonb,
    battalions        JSONB NOT NULL DEFAULT '[]'::jsonb,
    squads            JSONB NOT NULL DEFAULT '[]'::jsonb,
    enabled           BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (mode_key, preset_key)
);

INSERT INTO mode_fleet_presets (
    mode_key, preset_key, display_name, description, total_weight, spawn_weight,
    fleet_composition, battalions, squads, enabled
) VALUES
(
    'basic_match',
    'iron_anvil_siege',
    'Iron Anvil Siege',
    'Heavy armor, directional Aegis Wall + Lancer sniper bunker, fortified chokepoints, and Freezing Disablement siege squad.',
    100,
    10,
    '{
        "battalion_command_ship": 2,
        "command_escort": 5,
        "aegis_wall": 1,
        "lancer_corvette": 3,
        "aegis_repair": 1,
        "cryo_flak": 3,
        "gun_emplacement": 2,
        "vortex_minelayer": 1,
        "torpedo_bomber": 2,
        "ion_interceptor": 2,
        "assault_gunship": 2,
        "viper_interceptor": 2,
        "recon_probe": 3,
        "mining_barge": 2,
        "plasma_skimmer": 1,
        "grav_extractor": 1,
        "supply_tender": 2,
        "warp_frigate": 1
    }'::jsonb,
    '[
        {"battalionId":1,"commandStance":"CONSOLIDATED_DEFENSE","escorts":["command_escort","command_escort"],"squadIds":[1,2]},
        {"battalionId":2,"commandStance":"BALANCED_HOLD","escorts":["command_escort","command_escort"],"squadIds":[3]}
    ]'::jsonb,
    '[
        {"squadId":1,"battalionId":1,"leaderSlot":0,"defaultFormation":"BOX_GUARD","defaultDoctrine":"SCREEN","units":["aegis_wall","lancer_corvette","lancer_corvette","lancer_corvette","aegis_repair"],"buddyLinks":[{"sourceSlot":4,"targetSlot":0}]},
        {"squadId":2,"battalionId":1,"leaderSlot":0,"defaultFormation":"LINE_ABREAST","defaultDoctrine":"GUARD","units":["cryo_flak","cryo_flak","gun_emplacement","gun_emplacement","vortex_minelayer"],"buddyLinks":[]},
        {"squadId":3,"battalionId":2,"leaderSlot":0,"defaultFormation":"WEDGE","defaultDoctrine":"SEEK","units":["torpedo_bomber","torpedo_bomber","ion_interceptor","ion_interceptor","cryo_flak"],"buddyLinks":[{"sourceSlot":2,"targetSlot":0},{"sourceSlot":3,"targetSlot":1}]},
        {"squadId":4,"battalionId":0,"leaderSlot":0,"defaultFormation":"BOX_GUARD","defaultDoctrine":"ESCORT","units":["command_escort","assault_gunship","assault_gunship","viper_interceptor","viper_interceptor"],"buddyLinks":[]}
    ]'::jsonb,
    TRUE
),
(
    'basic_match',
    'ghost_strike_wolfpack',
    'Ghost Strike Wolfpack',
    'Cloaked Specter/Phantom/Viper ambush squads, aggressive Blitz battalions, fast Gunship flankers, and heavy Recon saturation.',
    100,
    10,
    '{
        "battalion_command_ship": 2,
        "command_escort": 3,
        "specter_jammer": 2,
        "phantom_transport": 3,
        "viper_interceptor": 12,
        "assault_gunship": 4,
        "ion_interceptor": 5,
        "torpedo_bomber": 3,
        "cryo_flak": 2,
        "aegis_repair": 2,
        "vortex_minelayer": 1,
        "lancer_corvette": 1,
        "recon_probe": 4,
        "mining_barge": 2,
        "plasma_skimmer": 2,
        "grav_extractor": 1,
        "supply_tender": 2
    }'::jsonb,
    '[
        {"battalionId":1,"commandStance":"AGGRESSIVE_BLITZ","escorts":["command_escort","command_escort"],"squadIds":[1,2]},
        {"battalionId":2,"commandStance":"AGGRESSIVE_BLITZ","escorts":["command_escort"],"squadIds":[3,4]}
    ]'::jsonb,
    '[
        {"squadId":1,"battalionId":1,"leaderSlot":0,"defaultFormation":"ECHELON","defaultDoctrine":"FLANK","units":["specter_jammer","phantom_transport","phantom_transport","phantom_transport","viper_interceptor","viper_interceptor","viper_interceptor","viper_interceptor","viper_interceptor"],"buddyLinks":[]},
        {"squadId":2,"battalionId":1,"leaderSlot":0,"defaultFormation":"WEDGE","defaultDoctrine":"FLANK","units":["assault_gunship","assault_gunship","assault_gunship","assault_gunship","viper_interceptor","viper_interceptor","viper_interceptor","viper_interceptor","ion_interceptor","ion_interceptor"],"buddyLinks":[]},
        {"squadId":3,"battalionId":2,"leaderSlot":0,"defaultFormation":"ECHELON","defaultDoctrine":"SEEK","units":["specter_jammer","torpedo_bomber","torpedo_bomber","torpedo_bomber","ion_interceptor","ion_interceptor","ion_interceptor"],"buddyLinks":[{"sourceSlot":4,"targetSlot":1},{"sourceSlot":5,"targetSlot":2},{"sourceSlot":6,"targetSlot":3}]},
        {"squadId":4,"battalionId":2,"leaderSlot":0,"defaultFormation":"LINE_ABREAST","defaultDoctrine":"SCREEN","units":["cryo_flak","cryo_flak","aegis_repair","aegis_repair","vortex_minelayer","lancer_corvette"],"buddyLinks":[{"sourceSlot":2,"targetSlot":0},{"sourceSlot":3,"targetSlot":5}]}
    ]'::jsonb,
    TRUE
),
(
    'basic_match',
    'balanced_combined_arms',
    'Balanced Combined Arms',
    'Classic Hammer & Anvil frontline backed by precision anti-capital strikers, stealth convoy screening, and full 5-resource logistics.',
    100,
    10,
    '{
        "battalion_command_ship": 2,
        "command_escort": 5,
        "aegis_wall": 1,
        "assault_gunship": 5,
        "cryo_flak": 2,
        "aegis_repair": 2,
        "viper_interceptor": 4,
        "ion_interceptor": 4,
        "phantom_transport": 1,
        "lancer_corvette": 2,
        "torpedo_bomber": 2,
        "vortex_minelayer": 1,
        "specter_jammer": 1,
        "recon_probe": 3,
        "mining_barge": 2,
        "plasma_skimmer": 1,
        "grav_extractor": 1,
        "supply_tender": 2,
        "gun_emplacement": 1
    }'::jsonb,
    '[
        {"battalionId":1,"commandStance":"BALANCED_HOLD","escorts":["command_escort","command_escort"],"squadIds":[1,2]},
        {"battalionId":2,"commandStance":"BALANCED_HOLD","escorts":["command_escort","command_escort"],"squadIds":[3,4]}
    ]'::jsonb,
    '[
        {"squadId":1,"battalionId":1,"leaderSlot":0,"defaultFormation":"WEDGE","defaultDoctrine":"SEEK","units":["aegis_wall","assault_gunship","assault_gunship","cryo_flak","cryo_flak","aegis_repair","aegis_repair"],"buddyLinks":[{"sourceSlot":5,"targetSlot":0},{"sourceSlot":6,"targetSlot":3}]},
        {"squadId":2,"battalionId":1,"leaderSlot":0,"defaultFormation":"ECHELON","defaultDoctrine":"FLANK","units":["assault_gunship","assault_gunship","assault_gunship","viper_interceptor","viper_interceptor","viper_interceptor","viper_interceptor","ion_interceptor","ion_interceptor","phantom_transport"],"buddyLinks":[]},
        {"squadId":3,"battalionId":2,"leaderSlot":0,"defaultFormation":"LINE_ABREAST","defaultDoctrine":"SEEK","units":["lancer_corvette","lancer_corvette","torpedo_bomber","torpedo_bomber","ion_interceptor","ion_interceptor"],"buddyLinks":[{"sourceSlot":4,"targetSlot":2},{"sourceSlot":5,"targetSlot":3}]},
        {"squadId":4,"battalionId":2,"leaderSlot":0,"defaultFormation":"BOX_GUARD","defaultDoctrine":"ESCORT","units":["command_escort","vortex_minelayer","specter_jammer"],"buddyLinks":[]}
    ]'::jsonb,
    TRUE
)
ON CONFLICT (mode_key, preset_key) DO NOTHING;

COMMIT;
