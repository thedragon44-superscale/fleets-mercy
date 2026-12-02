-- ============================================================================
-- Migration 017: Space Pirate's Arena Rematch Lifecycle & DB-Driven Tuning
-- Safe to run multiple times (idempotent DDL).
-- ============================================================================

BEGIN;

-- ----------------------------------------------------------------------------
-- 1. EXPAND spa_rulesets WITH REMATCH LIFECYCLE, DEFAULT MAP & TUNING JSONB
-- ----------------------------------------------------------------------------

ALTER TABLE spa_rulesets
    ADD COLUMN IF NOT EXISTS allow_instant_rematch BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS rematch_countdown_sec INT NOT NULL DEFAULT 3
        CHECK (rematch_countdown_sec >= 0),
    ADD COLUMN IF NOT EXISTS rematch_map_mode TEXT NOT NULL DEFAULT 'same'
        CHECK (rematch_map_mode IN ('same', 'random_arena', 'rotate_arena')),
    ADD COLUMN IF NOT EXISTS reload_config_on_rematch BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS default_arena_map_id INT REFERENCES maps(map_id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS tuning JSONB NOT NULL DEFAULT '{
        "nonSpecialtyHarvestMult": 0.65,
        "cargoPickupRadius": 52.0,
        "cargoSeekRange": 950.0,
        "harvesterRetreatShieldPct": 0.25,
        "rallyAuraRegenPerSec": 15.0,
        "baseRallyRegenPerSec": 27.0,
        "repairSupplyMax": 600.0,
        "cryoDamageMult": 1.5,
        "cryoBaseDamageMult": 0.35,
        "cryoMinSpeedFloor": 0.25,
        "squadLeashRadius": 210.0,
        "cornerBaseMargin": 175.0,
        "openingWindowSec": 45,
        "capitalClinchHoldPct": 0.85,
        "recruitIntervalMult": 1.35,
        "tacticianIntervalMult": 1.0,
        "corsairIntervalMult": 0.72
    }'::jsonb;

-- Ensure existing rows have a non-empty tuning object
UPDATE spa_rulesets
SET tuning = '{
    "nonSpecialtyHarvestMult": 0.65,
    "cargoPickupRadius": 52.0,
    "cargoSeekRange": 950.0,
    "harvesterRetreatShieldPct": 0.25,
    "rallyAuraRegenPerSec": 15.0,
    "baseRallyRegenPerSec": 27.0,
    "repairSupplyMax": 600.0,
    "cryoDamageMult": 1.5,
    "cryoBaseDamageMult": 0.35,
    "cryoMinSpeedFloor": 0.25,
    "squadLeashRadius": 210.0,
    "cornerBaseMargin": 175.0,
    "openingWindowSec": 45,
    "capitalClinchHoldPct": 0.85,
    "recruitIntervalMult": 1.35,
    "tacticianIntervalMult": 1.0,
    "corsairIntervalMult": 0.72
}'::jsonb
WHERE tuning IS NULL OR tuning = '{}'::jsonb;

COMMIT;
