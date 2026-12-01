-- ============================================================================
-- Migration 016: Space Pirate's Arena Beta — Game Conditions, 5-Resource
-- Dollar Hierarchy, Per-Map Floating Spawn Pools, Canon Lore & AI Commanders
-- Safe to run multiple times (idempotent DDL + ON CONFLICT seeds).
-- ============================================================================

BEGIN;

-- ----------------------------------------------------------------------------
-- 1. EXPAND spa_rulesets WITH FULL GAME CONDITIONS & DOLLAR CAPITAL LEVERS
-- ----------------------------------------------------------------------------

ALTER TABLE spa_rulesets
    ADD COLUMN IF NOT EXISTS enable_capital_victory BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS enable_base_destruction_victory BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS enable_bankruptcy_elimination BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS match_time_limit_sec INT NOT NULL DEFAULT 0
        CHECK (match_time_limit_sec >= 0),
    ADD COLUMN IF NOT EXISTS tiebreaker_mode TEXT NOT NULL DEFAULT 'highest_capital'
        CHECK (tiebreaker_mode IN ('highest_capital', 'highest_base_hp', 'sudden_death')),
    ADD COLUMN IF NOT EXISTS passive_capital_per_sec INT NOT NULL DEFAULT 0
        CHECK (passive_capital_per_sec >= 0),
    ADD COLUMN IF NOT EXISTS cargo_drop_pct DOUBLE PRECISION NOT NULL DEFAULT 1.0
        CHECK (cargo_drop_pct >= 0.0 AND cargo_drop_pct <= 1.0),
    ADD COLUMN IF NOT EXISTS full_cargo_offload_bonus_pct DOUBLE PRECISION NOT NULL DEFAULT 0.0
        CHECK (full_cargo_offload_bonus_pct >= 0.0 AND full_cargo_offload_bonus_pct <= 2.0),
    ADD COLUMN IF NOT EXISTS min_players_to_start SMALLINT NOT NULL DEFAULT 2
        CHECK (min_players_to_start >= 1 AND min_players_to_start <= 4),
    ADD COLUMN IF NOT EXISTS base_safe_zone_radius DOUBLE PRECISION NOT NULL DEFAULT 135.0
        CHECK (base_safe_zone_radius >= 0.0),
    ADD COLUMN IF NOT EXISTS base_point_defense_enabled BOOLEAN NOT NULL DEFAULT TRUE;

-- ----------------------------------------------------------------------------
-- 2. EXPAND spa_resources WITH 5-TIER DOLLAR HIERARCHY & ARCHETYPE DISCOVERY
--    Harvester cargo_capacity lives on spa_unit_configs for unit variance.
-- ----------------------------------------------------------------------------

ALTER TABLE spa_resources
    ADD COLUMN IF NOT EXISTS tier_rank SMALLINT NOT NULL DEFAULT 1
        CHECK (tier_rank BETWEEN 1 AND 5),
    ADD COLUMN IF NOT EXISTS dollar_value_per_unit INT NOT NULL DEFAULT 10
        CHECK (dollar_value_per_unit >= 1),
    ADD COLUMN IF NOT EXISTS allowed_object_types TEXT[] NOT NULL DEFAULT ARRAY['asteroid_cluster'];

UPDATE spa_resources
SET tier_rank = 1,
    dollar_value_per_unit = 10,
    allowed_object_types = ARRAY['asteroid_cluster', 'major_world', 'mineral_planetoid', 'moon']
WHERE resource_key = 'metal';

UPDATE spa_resources
SET tier_rank = 2,
    dollar_value_per_unit = 20,
    allowed_object_types = ARRAY['asteroid_cluster', 'major_world', 'mineral_planetoid', 'moon']
WHERE resource_key = 'ore';

UPDATE spa_resources
SET tier_rank = 3,
    dollar_value_per_unit = 40,
    allowed_object_types = ARRAY['gas_giant', 'nebula_field', 'moon']
WHERE resource_key IN ('isotope', 'isotopes');

UPDATE spa_resources
SET tier_rank = 4,
    dollar_value_per_unit = 75,
    allowed_object_types = ARRAY['gas_giant', 'nebula_field']
WHERE resource_key = 'plasma_gas';

UPDATE spa_resources
SET tier_rank = 5,
    dollar_value_per_unit = 150,
    allowed_object_types = ARRAY['singularity_rift']
WHERE resource_key = 'graviton_core';

-- ----------------------------------------------------------------------------
-- 3. PER-MAP FLOATING SPAWN POOL & FLOATING OBJECT SETTINGS
--    0 rows for a map_id = 0 floating objects spawned on that Arena map.
-- ----------------------------------------------------------------------------

ALTER TABLE maps
    ADD COLUMN IF NOT EXISTS max_floating_objects SMALLINT NOT NULL DEFAULT 6
        CHECK (max_floating_objects >= 0),
    ADD COLUMN IF NOT EXISTS float_spawn_interval_sec DOUBLE PRECISION NOT NULL DEFAULT 4.0
        CHECK (float_spawn_interval_sec >= 0.5);

CREATE TABLE IF NOT EXISTS map_env_spawn_pool (
    pool_id        SERIAL PRIMARY KEY,
    map_id         INT NOT NULL REFERENCES maps(map_id) ON DELETE CASCADE,
    blueprint_id   INT NOT NULL REFERENCES env_blueprints(blueprint_id) ON DELETE CASCADE,
    spawn_weight   INT NOT NULL DEFAULT 10 CHECK (spawn_weight > 0),
    max_concurrent SMALLINT NOT NULL DEFAULT 2 CHECK (max_concurrent > 0),
    scale_override DOUBLE PRECISION CHECK (scale_override IS NULL OR scale_override > 0),
    speed_min      DOUBLE PRECISION CHECK (speed_min IS NULL OR speed_min >= 0),
    speed_max      DOUBLE PRECISION CHECK (speed_max IS NULL OR speed_max >= 0),
    min_wraps      SMALLINT CHECK (min_wraps IS NULL OR min_wraps >= 0),
    max_wraps      SMALLINT CHECK (max_wraps IS NULL OR max_wraps >= 0),
    is_enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_map_env_spawn_pool_lookup
    ON map_env_spawn_pool (map_id, is_enabled);

-- ----------------------------------------------------------------------------
-- 4. CANON LORE HIERARCHY: PLANETS -> NATIONS -> NAVIES & NAVAL RANKS
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS lore_planets (
    planet_id    SERIAL PRIMARY KEY,
    planet_key   TEXT NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    accent_color TEXT NOT NULL DEFAULT '#38bdf8',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS lore_nations (
    nation_id    SERIAL PRIMARY KEY,
    planet_id    INT NOT NULL REFERENCES lore_planets(planet_id) ON DELETE RESTRICT,
    nation_key   TEXT NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    accent_color TEXT NOT NULL DEFAULT '#38bdf8',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_lore_nations_planet
    ON lore_nations (planet_id);

CREATE TABLE IF NOT EXISTS lore_navies (
    navy_id          SERIAL PRIMARY KEY,
    nation_id        INT NOT NULL REFERENCES lore_nations(nation_id) ON DELETE RESTRICT,
    navy_key         TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    doctrine_summary TEXT NOT NULL DEFAULT '',
    accent_color     TEXT NOT NULL DEFAULT '#38bdf8',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_lore_navies_nation
    ON lore_navies (nation_id);

CREATE TABLE IF NOT EXISTS lore_naval_ranks (
    rank_id      SERIAL PRIMARY KEY,
    rank_order   SMALLINT NOT NULL UNIQUE CHECK (rank_order >= 1),
    title        TEXT NOT NULL,
    abbreviation TEXT NOT NULL
);

-- Seed Canon Planets
INSERT INTO lore_planets (planet_key, name, description, accent_color) VALUES
    ('solaria_prime', 'Solaria-Prime', 'Ancient cradle world and bureaucratic center of the Interplanetary United Nations.', '#38bdf8'),
    ('thera_voss', 'Thera-Voss', 'High-gravity, hyper-dense terrestrial industrial heartland of the Voss-Born.', '#f97316'),
    ('aethelgard', 'Aethelgard', 'Gas super-giant encircled by permanent plasma storms and tethered Cloud League aerostats.', '#a855f7'),
    ('vesper_crown', 'Vesper-Crown', 'Ringed, resource-rich lost monolith governed by an absolute divine-right monarchy.', '#fbbf24')
ON CONFLICT (planet_key) DO NOTHING;

-- Seed Canon Nations
INSERT INTO lore_nations (planet_id, nation_key, name, description, accent_color)
SELECT p.planet_id, v.nation_key, v.name, v.description, v.accent_color
FROM (VALUES
    ('solaria_prime', 'iun', 'Interplanetary United Nations', 'Over-bureaucratic interstellar authority policing fractured diaspora trade lanes.', '#38bdf8'),
    ('thera_voss', 'voss_syndicates', 'Voss-Born Syndicates', 'Heavy-industrial corporate-national syndicates specializing in ballistic warfare and deep-crust extraction.', '#f97316'),
    ('aethelgard', 'cloud_leagues', 'Aethelgard Cloud Leagues', 'Decentralized Cirrus-Kin leagues executing agile, nebula-based isotopic harvesting and defense.', '#a855f7'),
    ('vesper_crown', 'vesper_monarchy', 'Monarchy of Vesper-Crown', 'Aristocratic royal monolith wielding ornate, disciplined fleet doctrines.', '#fbbf24')
) AS v(planet_key, nation_key, name, description, accent_color)
JOIN lore_planets p ON p.planet_key = v.planet_key
ON CONFLICT (nation_key) DO NOTHING;

-- Seed Canon Navies
INSERT INTO lore_navies (nation_id, navy_key, name, doctrine_summary, accent_color)
SELECT n.nation_id, v.navy_key, v.name, v.doctrine_summary, v.accent_color
FROM (VALUES
    ('iun', 'iun_peacekeeper_fleet', 'IUN Peacekeeper Fleet', 'Balanced escort lines and methodical sector containment.', '#38bdf8'),
    ('voss_syndicates', 'voss_iron_armada', 'Voss Iron Armada', 'Heavy-armor attrition pushes and fortified resource extraction.', '#f97316'),
    ('cloud_leagues', 'aethelgard_skimmer_wing', 'Aethelgard Skimmer Wing', 'High-speed raiding, nebula ambushes, and volatile gas dominance.', '#a855f7'),
    ('vesper_monarchy', 'royal_vesper_armada', 'Royal Vesper Armada', 'Coordinated aristocratic strike waves and decisive capital sieges.', '#fbbf24')
) AS v(nation_key, navy_key, name, doctrine_summary, accent_color)
JOIN lore_nations n ON n.nation_key = v.nation_key
ON CONFLICT (navy_key) DO NOTHING;

-- Seed Officer / Commander Naval Rank Ladder (Ensign -> Grand Admiral)
INSERT INTO lore_naval_ranks (rank_order, title, abbreviation) VALUES
    (1,  'Ensign',                'ENS'),
    (2,  'Lieutenant Junior Grade', 'LTJG'),
    (3,  'Lieutenant',            'LT'),
    (4,  'Lieutenant Commander',  'LCDR'),
    (5,  'Commander',             'CDR'),
    (6,  'Captain',               'CAPT'),
    (7,  'Commodore',             'CDRE'),
    (8,  'Rear Admiral',          'RADM'),
    (9,  'Vice Admiral',          'VADM'),
    (10, 'Admiral',               'ADM'),
    (11, 'Fleet Admiral',         'FADM'),
    (12, 'Grand Admiral',         'GADM')
ON CONFLICT (rank_order) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 5. AI NAVAL COMMANDERS (NAMED NPCs WITH SQUAD DOCKER + DEPLOY PROFILE)
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS spa_ai_commanders (
    commander_id     SERIAL PRIMARY KEY,
    navy_id          INT NOT NULL REFERENCES lore_navies(navy_id) ON DELETE RESTRICT,
    rank_id          INT NOT NULL REFERENCES lore_naval_ranks(rank_id) ON DELETE RESTRICT,
    name             TEXT NOT NULL,
    callsign         TEXT NOT NULL DEFAULT '',
    bio              TEXT NOT NULL DEFAULT '',
    individual_units JSONB NOT NULL DEFAULT '[]'::jsonb,
    squads           JSONB NOT NULL DEFAULT '[]'::jsonb,
    deploy_profile   JSONB NOT NULL DEFAULT '{
        "deployTempo": "adaptive",
        "openingDoctrine": "balanced",
        "minHarvesters": 1,
        "maxHarvesters": 3,
        "emergencyReserveDollars": 150,
        "baseDefenseTriggerPct": 70,
        "leaderSuppressionPct": 70,
        "cargoStealPriority": true,
        "squadRotation": "situational",
        "decisionIntervalSec": 2.0
    }'::jsonb,
    is_enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_spa_ai_commanders_lookup
    ON spa_ai_commanders (navy_id, is_enabled);

COMMIT;
