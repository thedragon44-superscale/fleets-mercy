-- ============================================================================
-- Migration 014: Space Pirate's Arena (2-4 Player PvE/PvP Pure-Harvest Arena)
-- Safe to run multiple times (idempotent DDL + ON CONFLICT DO NOTHING seeds).
--
-- Strictly isolated from Space Pirates Casino, Basic Match, TDM, and Sandbox.
-- Economy: 1,000 starting resource, 5,000 max victory cap, pure harvesting +
-- stealable dropped cargo pods, 50-275 unit costs, unified-pool Corner Base,
-- 40-ship active cap per commander, dedicated spa_player_loadouts garage.
-- ============================================================================

BEGIN;

-- ----------------------------------------------------------------------------
-- 1. ARENA RULESETS
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS spa_rulesets (
    ruleset_id                  SERIAL PRIMARY KEY,
    name                        VARCHAR(100) NOT NULL UNIQUE,
    arena_width                 DOUBLE PRECISION NOT NULL DEFAULT 2800.0 CHECK (arena_width >= 1200),
    arena_height                DOUBLE PRECISION NOT NULL DEFAULT 1400.0 CHECK (arena_height >= 800),
    target_cluster_count        INT NOT NULL DEFAULT 6 CHECK (target_cluster_count >= 1),
    starting_resource           INT NOT NULL DEFAULT 1000 CHECK (starting_resource > 0),
    max_resource_meter          INT NOT NULL DEFAULT 5000 CHECK (max_resource_meter >= starting_resource),
    max_active_units_per_seat   INT NOT NULL DEFAULT 40 CHECK (max_active_units_per_seat >= 1),
    cargo_drop_ttl_sec          DOUBLE PRECISION NOT NULL DEFAULT 45.0 CHECK (cargo_drop_ttl_sec > 0),
    base_offload_radius         DOUBLE PRECISION NOT NULL DEFAULT 135.0 CHECK (base_offload_radius > 0),
    squad_cost_multiplier       DOUBLE PRECISION NOT NULL DEFAULT 1.0 CHECK (squad_cost_multiplier > 0),
    battalion_cost_multiplier   DOUBLE PRECISION NOT NULL DEFAULT 1.0 CHECK (battalion_cost_multiplier > 0),
    deploy_cooldown_ticks       INT NOT NULL DEFAULT 15 CHECK (deploy_cooldown_ticks >= 0),
    countdown_sec               INT NOT NULL DEFAULT 3 CHECK (countdown_sec >= 0),
    base_shield_regen_per_sec   DOUBLE PRECISION NOT NULL DEFAULT 65.0 CHECK (base_shield_regen_per_sec >= 0),
    base_regen_delay_sec        DOUBLE PRECISION NOT NULL DEFAULT 6.0 CHECK (base_regen_delay_sec >= 0),
    is_active                   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO spa_rulesets (
    name, arena_width, arena_height, target_cluster_count,
    starting_resource, max_resource_meter, max_active_units_per_seat,
    cargo_drop_ttl_sec, base_offload_radius,
    squad_cost_multiplier, battalion_cost_multiplier,
    deploy_cooldown_ticks, countdown_sec,
    base_shield_regen_per_sec, base_regen_delay_sec, is_active
) VALUES (
    'Standard Space Pirate''s Arena',
    2800.0, 1400.0, 6,
    1000, 5000, 40,
    45.0, 135.0,
    1.0, 1.0,
    15, 3,
    65.0, 6.0, TRUE
)
ON CONFLICT (name) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 2. DRIFTING ARENA RESOURCE TIERS (ALL FEED THE UNIFIED RESOURCE METER)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS spa_resources (
    resource_key          VARCHAR(32) PRIMARY KEY,
    enum_code             SMALLINT NOT NULL UNIQUE, -- Matches SpacePiratesArena.ResourceType (1..5)
    display_name          VARCHAR(64) NOT NULL,
    tier                  VARCHAR(16) NOT NULL CHECK (tier IN ('common', 'mid', 'rare')),
    harvester_unit_class  VARCHAR(64) NOT NULL,
    yield_per_sec         INT NOT NULL DEFAULT 25 CHECK (yield_per_sec > 0),
    max_cargo_value       INT NOT NULL DEFAULT 180 CHECK (max_cargo_value > 0),
    spawn_weight          INT NOT NULL DEFAULT 10 CHECK (spawn_weight > 0),
    color_hex             VARCHAR(16) NOT NULL
);

INSERT INTO spa_resources (
    resource_key, enum_code, display_name, tier, harvester_unit_class,
    yield_per_sec, max_cargo_value, spawn_weight, color_hex
) VALUES
    ('metal',         1, 'Refined Metal',  'common', 'mining_barge',   28, 180, 32, '#94a3b8'),
    ('ore',           2, 'Hyper-Ore',      'common', 'mining_barge',   34, 220, 28, '#f59e0b'),
    ('isotope',       3, 'Flux Isotope',   'mid',    'plasma_skimmer', 42, 270, 20, '#38bdf8'),
    ('plasma_gas',    4, 'Plasma Gas',     'mid',    'plasma_skimmer', 48, 310, 14, '#a855f7'),
    ('graviton_core', 5, 'Graviton Core',  'rare',   'grav_extractor', 60, 400,  8, '#ec4899')
ON CONFLICT (resource_key) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 3. ARENA UNIT CONFIGS (1W-5W COSTS 50-275 + UNIFIED-POOL CORNER BASE)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS spa_unit_configs (
    unit_class             VARCHAR(64) PRIMARY KEY,
    display_name           VARCHAR(80) NOT NULL,
    role_tag               VARCHAR(48) NOT NULL DEFAULT 'Combat',
    weight_class           SMALLINT NOT NULL CHECK (weight_class BETWEEN 1 AND 10),
    resource_cost          INT NOT NULL DEFAULT 50 CHECK (resource_cost >= 0),
    is_base                BOOLEAN NOT NULL DEFAULT FALSE,
    unified_vitals         BOOLEAN NOT NULL DEFAULT FALSE,
    is_harvester           BOOLEAN NOT NULL DEFAULT FALSE,
    is_command_ship        BOOLEAN NOT NULL DEFAULT FALSE,
    cargo_capacity         INT NOT NULL DEFAULT 0 CHECK (cargo_capacity >= 0),
    harvest_rate_per_sec   INT NOT NULL DEFAULT 0 CHECK (harvest_rate_per_sec >= 0),
    ai_behavior            VARCHAR(64) NOT NULL DEFAULT 'skirmish_seek',
    proj_type              VARCHAR(32) NOT NULL DEFAULT 'laser',
    can_fire               BOOLEAN NOT NULL DEFAULT TRUE,
    shield_base            DOUBLE PRECISION NOT NULL DEFAULT 100.0 CHECK (shield_base >= 0),
    hull_base              DOUBLE PRECISION NOT NULL DEFAULT 100.0 CHECK (hull_base > 0),
    speed                  DOUBLE PRECISION NOT NULL DEFAULT 2.0 CHECK (speed >= 0),
    turn_rate              DOUBLE PRECISION NOT NULL DEFAULT 0.1 CHECK (turn_rate >= 0),
    damage_per_shot        DOUBLE PRECISION NOT NULL DEFAULT 20.0 CHECK (damage_per_shot >= 0),
    max_cooldown           INT NOT NULL DEFAULT 15 CHECK (max_cooldown >= 1),
    projectile_speed       DOUBLE PRECISION NOT NULL DEFAULT 18.0 CHECK (projectile_speed >= 0),
    projectile_range       DOUBLE PRECISION NOT NULL DEFAULT 420.0 CHECK (projectile_range >= 0),
    optimal_range          DOUBLE PRECISION NOT NULL DEFAULT 280.0 CHECK (optimal_range >= 0),
    max_ammo               INT NOT NULL DEFAULT -1, -- -1 = unlimited in Arena
    cryo_radius            DOUBLE PRECISION NOT NULL DEFAULT 0,
    cryo_duration_seconds  DOUBLE PRECISION NOT NULL DEFAULT 0,
    cryo_slow_factor       DOUBLE PRECISION NOT NULL DEFAULT 0,
    rally_aura_radius      DOUBLE PRECISION NOT NULL DEFAULT 0,
    is_enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO spa_unit_configs (
    unit_class, display_name, role_tag, weight_class, resource_cost,
    is_base, unified_vitals, is_harvester, is_command_ship,
    cargo_capacity, harvest_rate_per_sec,
    ai_behavior, proj_type, can_fire,
    shield_base, hull_base, speed, turn_rate,
    damage_per_shot, max_cooldown, projectile_speed, projectile_range, optimal_range,
    max_ammo, cryo_radius, cryo_duration_seconds, cryo_slow_factor, rally_aura_radius, is_enabled
) VALUES
    -- Stationary Corner Command Base (Unified Shield + Unified Hull Pool — NO Quadrants)
    ('corner_base', 'Command Base', 'Corner Citadel', 10, 0,
     TRUE, TRUE, FALSE, TRUE,
     0, 0,
     'base_point_defense', 'laser', TRUE,
     12000.0, 18000.0, 0.0, 0.06,
     36.0, 18, 22.0, 360.0, 340.0,
     -1, 0, 0, 0, 260.0, TRUE),

    -- 1W Light Units (50 - 65)
    ('viper_interceptor', 'Viper Interceptor', 'Fast Striker', 1, 50,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'skirmish_seek', 'laser', TRUE,
     70.0, 65.0, 3.85, 0.14,
     15.0, 10, 22.0, 360.0, 230.0,
     -1, 0, 0, 0, 0, TRUE),

    ('recon_probe', 'Recon Probe', 'Fast Scout', 1, 50,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'harvester_hunter', 'laser', TRUE,
     55.0, 55.0, 4.35, 0.16,
     10.0, 12, 23.0, 390.0, 270.0,
     -1, 0, 0, 0, 0, TRUE),

    ('ion_interceptor', 'Ion Disabler', 'Shield Breaker', 1, 65,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'harvester_hunter', 'ion', TRUE,
     85.0, 70.0, 3.55, 0.13,
     22.0, 14, 21.0, 380.0, 250.0,
     -1, 0, 0, 0, 0, TRUE),

    -- 2W Harvesters (85 - 110) — Pure-Harvest Economy Backbone
    ('mining_barge', 'Mining Barge', 'Ore/Metal Harvester', 2, 85,
     FALSE, FALSE, TRUE, FALSE,
     220, 32,
     'harvester_gather_return', 'laser', FALSE,
     165.0, 200.0, 2.15, 0.085,
     0.0, 60, 0.0, 0.0, 0.0,
     -1, 0, 0, 0, 0, TRUE),

    ('plasma_skimmer', 'Plasma Skimmer', 'Isotope/Gas Harvester', 2, 95,
     FALSE, FALSE, TRUE, FALSE,
     310, 44,
     'harvester_gather_return', 'laser', FALSE,
     180.0, 190.0, 2.35, 0.095,
     0.0, 60, 0.0, 0.0, 0.0,
     -1, 0, 0, 0, 0, TRUE),

    ('grav_extractor', 'Grav-Extractor', 'Graviton Harvester', 2, 110,
     FALSE, FALSE, TRUE, FALSE,
     400, 56,
     'harvester_gather_return', 'laser', FALSE,
     215.0, 240.0, 1.95, 0.075,
     0.0, 60, 0.0, 0.0, 0.0,
     -1, 0, 0, 0, 0, TRUE),

    -- 3W Medium Combat & Support (135 - 155)
    ('assault_gunship', 'Assault Gunship', 'Frontline Brawler', 3, 135,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'skirmish_seek', 'rotary', TRUE,
     190.0, 210.0, 2.75, 0.10,
     26.0, 11, 20.0, 420.0, 280.0,
     -1, 0, 0, 0, 0, TRUE),

    ('command_escort', 'Command Escort', 'Convoy Bodyguard', 3, 145,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'escort_harvesters', 'laser', TRUE,
     230.0, 220.0, 2.65, 0.105,
     24.0, 12, 22.0, 450.0, 310.0,
     -1, 0, 0, 0, 0, TRUE),

    ('aegis_repair', 'Aegis Repair', 'Field Support', 3, 155,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'escort_harvesters', 'laser', TRUE,
     240.0, 230.0, 2.35, 0.09,
     14.0, 16, 20.0, 390.0, 260.0,
     -1, 0, 0, 0, 210.0, TRUE),

    -- 4W Heavy Specialists (195 - 210)
    ('lancer_corvette', 'Lancer Corvette', 'Railgun Sniper', 4, 195,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'standoff_sniper', 'railgun', TRUE,
     260.0, 290.0, 2.15, 0.075,
     92.0, 38, 30.0, 680.0, 540.0,
     -1, 0, 0, 0, 0, TRUE),

    ('cryo_flak', 'Cryo-Flak Frigate', 'Area Denial', 4, 210,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'cryo_support', 'cryo', TRUE,
     290.0, 310.0, 2.05, 0.075,
     42.0, 44, 15.0, 470.0, 350.0,
     -1, 90.0, 5.5, 0.45, 0, TRUE),

    -- 5W Capital & Siege (240 - 275)
    ('aegis_wall', 'Aegis Wall', 'Heavy Bulwark', 5, 240,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'escort_harvesters', 'laser', TRUE,
     520.0, 540.0, 1.55, 0.055,
     38.0, 16, 20.0, 440.0, 310.0,
     -1, 0, 0, 0, 220.0, TRUE),

    ('torpedo_bomber', 'Torpedo Bomber', 'Base Siege', 5, 255,
     FALSE, FALSE, FALSE, FALSE,
     0, 0,
     'assault_base', 'torpedo', TRUE,
     360.0, 420.0, 1.75, 0.06,
     165.0, 52, 13.5, 560.0, 430.0,
     -1, 0, 0, 0, 0, TRUE),

    ('battalion_command_ship', 'Battalion Command', 'Fleet Anchor', 5, 275,
     FALSE, FALSE, FALSE, TRUE,
     0, 0,
     'battalion_anchor', 'railgun', TRUE,
     580.0, 640.0, 1.45, 0.05,
     105.0, 32, 26.0, 610.0, 470.0,
     -1, 0, 0, 0, 310.0, TRUE)
ON CONFLICT (unit_class) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 4. DEDICATED ARENA PLAYER LOADOUTS (SPACE PIRATE'S ARENA GARAGE)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS spa_player_loadouts (
    loadout_id       SERIAL PRIMARY KEY,
    player_id        INT NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    slot_index       SMALLINT NOT NULL CHECK (slot_index BETWEEN 1 AND 5),
    name             VARCHAR(80) NOT NULL DEFAULT 'Arena Fleet',
    individual_units JSONB NOT NULL DEFAULT '[]'::jsonb, -- ["mining_barge","plasma_skimmer","viper_interceptor",...]
    squads           JSONB NOT NULL DEFAULT '[]'::jsonb, -- [{id,name,formation,doctrine,leaderSlot,units:[...]}]
    battalions       JSONB NOT NULL DEFAULT '[]'::jsonb, -- [{id,name,stance,commandUnit,units:[...]}]
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (player_id, slot_index)
);

CREATE INDEX IF NOT EXISTS idx_spa_player_loadouts_player
    ON spa_player_loadouts (player_id, slot_index);

-- ----------------------------------------------------------------------------
-- 5. CURATED AI COMMANDER PRESETS & STARTER DEFAULT LOADOUT
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS spa_ai_presets (
    preset_key         VARCHAR(64) PRIMARY KEY,
    display_name       VARCHAR(80) NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    is_starter_default BOOLEAN NOT NULL DEFAULT FALSE,
    individual_units   JSONB NOT NULL DEFAULT '[]'::jsonb,
    squads             JSONB NOT NULL DEFAULT '[]'::jsonb,
    battalions         JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_enabled         BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO spa_ai_presets (
    preset_key, display_name, description, is_starter_default,
    individual_units, squads, battalions, is_enabled
) VALUES
(
    'starter_balanced',
    'Corsair Vanguard',
    'Balanced starter Arena loadout: all 3 harvester classes, pirate raid squads, convoy escorts, and heavy siege battalions.',
    TRUE,
    '["mining_barge","plasma_skimmer","grav_extractor","viper_interceptor","ion_interceptor","assault_gunship","cryo_flak","torpedo_bomber"]'::jsonb,
    '[
      {"id":1,"name":"Viper Raid Wing","formation":"wedge","doctrine":"raid_harvesters","leaderSlot":0,"units":["ion_interceptor","viper_interceptor","viper_interceptor","viper_interceptor"]},
      {"id":2,"name":"Convoy Escort","formation":"guard","doctrine":"escort_harvesters","leaderSlot":0,"units":["command_escort","assault_gunship","viper_interceptor"]},
      {"id":3,"name":"Frost Lance","formation":"line","doctrine":"skirmish_seek","leaderSlot":0,"units":["cryo_flak","lancer_corvette","viper_interceptor"]},
      {"id":4,"name":"Citadel Breakers","formation":"wedge","doctrine":"assault_base","leaderSlot":0,"units":["torpedo_bomber","assault_gunship","ion_interceptor"]}
    ]'::jsonb,
    '[
      {"id":1,"name":"Iron Armada","stance":"vanguard","commandUnit":"battalion_command_ship","units":["aegis_wall","lancer_corvette","assault_gunship","viper_interceptor","viper_interceptor"]},
      {"id":2,"name":"Siege Hammer","stance":"siege","commandUnit":"battalion_command_ship","units":["torpedo_bomber","torpedo_bomber","cryo_flak","command_escort"]}
    ]'::jsonb,
    TRUE
),
(
    'ai_corsair_raider',
    'Red Corsair Raiders',
    'Aggressive pirate AI focusing on fast interceptor packs, ion disablers, and cargo theft.',
    FALSE,
    '["mining_barge","plasma_skimmer","viper_interceptor","ion_interceptor","assault_gunship","cryo_flak"]'::jsonb,
    '[
      {"id":1,"name":"Cargo Jackals","formation":"flank","doctrine":"raid_harvesters","leaderSlot":0,"units":["ion_interceptor","ion_interceptor","viper_interceptor","viper_interceptor"]},
      {"id":2,"name":"Gunship Pack","formation":"wedge","doctrine":"skirmish_seek","leaderSlot":0,"units":["assault_gunship","assault_gunship","viper_interceptor"]},
      {"id":3,"name":"Freeze Trap","formation":"line","doctrine":"raid_harvesters","leaderSlot":0,"units":["cryo_flak","ion_interceptor","viper_interceptor"]},
      {"id":4,"name":"Base Raiders","formation":"wedge","doctrine":"assault_base","leaderSlot":0,"units":["torpedo_bomber","assault_gunship","viper_interceptor"]}
    ]'::jsonb,
    '[
      {"id":1,"name":"Raider Flag Group","stance":"vanguard","commandUnit":"battalion_command_ship","units":["cryo_flak","assault_gunship","assault_gunship","ion_interceptor","viper_interceptor"]},
      {"id":2,"name":"Torpedo Blitz","stance":"siege","commandUnit":"battalion_command_ship","units":["torpedo_bomber","torpedo_bomber","ion_interceptor","viper_interceptor"]}
    ]'::jsonb,
    TRUE
),
(
    'ai_iron_armada',
    'Iron Bulwark Fleet',
    'Defensive macro AI that protects high-tier harvesters behind Aegis Walls and Lancers before racing to 5,000.',
    FALSE,
    '["mining_barge","plasma_skimmer","grav_extractor","command_escort","aegis_repair","lancer_corvette","aegis_wall"]'::jsonb,
    '[
      {"id":1,"name":"Harvester Shield","formation":"guard","doctrine":"escort_harvesters","leaderSlot":0,"units":["aegis_wall","command_escort","aegis_repair"]},
      {"id":2,"name":"Railgun Line","formation":"line","doctrine":"skirmish_seek","leaderSlot":0,"units":["lancer_corvette","lancer_corvette","command_escort"]},
      {"id":3,"name":"Counter-Raid","formation":"wedge","doctrine":"raid_harvesters","leaderSlot":0,"units":["assault_gunship","ion_interceptor","viper_interceptor"]},
      {"id":4,"name":"Heavy Siege","formation":"line","doctrine":"assault_base","leaderSlot":0,"units":["torpedo_bomber","aegis_wall","lancer_corvette"]}
    ]'::jsonb,
    '[
      {"id":1,"name":"Phalanx Core","stance":"defensive","commandUnit":"battalion_command_ship","units":["aegis_wall","aegis_repair","lancer_corvette","command_escort","command_escort"]},
      {"id":2,"name":"Siege Dreadnoughts","stance":"siege","commandUnit":"battalion_command_ship","units":["torpedo_bomber","aegis_wall","lancer_corvette","cryo_flak"]}
    ]'::jsonb,
    TRUE
),
(
    'ai_harvest_rush',
    'Syndicate Rush',
    'High-tempo economic AI flooding the arena with harvesters and cheap Viper screens to hit 5,000 fast.',
    FALSE,
    '["mining_barge","plasma_skimmer","grav_extractor","viper_interceptor","recon_probe","command_escort","assault_gunship"]'::jsonb,
    '[
      {"id":1,"name":"Swarm Screen","formation":"wedge","doctrine":"escort_harvesters","leaderSlot":0,"units":["viper_interceptor","viper_interceptor","viper_interceptor","viper_interceptor"]},
      {"id":2,"name":"Scout Sweep","formation":"flank","doctrine":"raid_harvesters","leaderSlot":0,"units":["recon_probe","ion_interceptor","viper_interceptor","viper_interceptor"]},
      {"id":3,"name":"Escort Lance","formation":"guard","doctrine":"escort_harvesters","leaderSlot":0,"units":["command_escort","command_escort","viper_interceptor"]},
      {"id":4,"name":"Strike Wing","formation":"wedge","doctrine":"assault_base","leaderSlot":0,"units":["assault_gunship","assault_gunship","ion_interceptor","viper_interceptor"]}
    ]'::jsonb,
    '[
      {"id":1,"name":"Rapid Armada","stance":"vanguard","commandUnit":"battalion_command_ship","units":["assault_gunship","assault_gunship","command_escort","viper_interceptor","viper_interceptor","viper_interceptor"]},
      {"id":2,"name":"Breach Group","stance":"siege","commandUnit":"battalion_command_ship","units":["torpedo_bomber","cryo_flak","assault_gunship","ion_interceptor"]}
    ]'::jsonb,
    TRUE
)
ON CONFLICT (preset_key) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 6. SEED SPACE PIRATE'S ARENA DYNAMIC CELESTIAL ENVIRONMENT POOL
--    Copies currently enabled space_pirates pool blueprints cleanly if not seeded.
-- ----------------------------------------------------------------------------

INSERT INTO mode_env_pools (game_mode, ruleset_id, blueprint_id, spawn_weight, max_concurrent, scale_override, is_enabled)
SELECT
    'space_pirates_arena',
    r.ruleset_id,
    p.blueprint_id,
    p.spawn_weight,
    p.max_concurrent,
    p.scale_override,
    p.is_enabled
FROM spa_rulesets r
CROSS JOIN mode_env_pools p
WHERE r.is_active = TRUE
  AND p.game_mode = 'space_pirates'
  AND p.is_enabled = TRUE
ON CONFLICT (game_mode, ruleset_id, blueprint_id) DO NOTHING;

COMMIT;
