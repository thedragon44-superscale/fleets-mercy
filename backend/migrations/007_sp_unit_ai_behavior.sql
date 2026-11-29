-- ============================================================================
-- Migration 007: Space Pirates Mode-Specific AI Behavior & Boss HP Multiplier
-- Safe to run multiple times (idempotent DDL + empty-only backfill).
--
-- Core hull stats (weight_class, shield_base, hull_base, speed, turn_rate,
-- projectile_speed, projectile_range, optimal_range) are now inherited from
-- unit_templates as the single source of truth across all game modes.
-- ============================================================================

BEGIN;

-- 1. Boss HP Multiplier on sp_rulesets (scales unit_templates shield/hull for house_boss units)
ALTER TABLE sp_rulesets
    ADD COLUMN IF NOT EXISTS boss_hp_multiplier DOUBLE PRECISION NOT NULL DEFAULT 4.0;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_boss_hp_mult_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_boss_hp_mult_check
            CHECK (boss_hp_multiplier > 0);
    END IF;
END $$;

-- 2. Mode-specific AI behavior selector on sp_unit_configs
ALTER TABLE sp_unit_configs
    ADD COLUMN IF NOT EXISTS ai_behavior VARCHAR(48) NOT NULL DEFAULT '';

-- Idempotent backfill (only populates rows that do not yet have an ai_behavior set)
UPDATE sp_unit_configs
SET ai_behavior = CASE
    WHEN faction_role = 'player' AND unit_class = 'viper_interceptor' THEN 'harvester_hunter'
    WHEN faction_role = 'player' AND unit_class = 'assault_gunship'   THEN 'escort_interceptor'
    WHEN faction_role = 'player' AND unit_class = 'cryo_flak'         THEN 'cryo_support'
    WHEN faction_role = 'player' AND unit_class = 'torpedo_bomber'    THEN 'heavy_bounty_striker'
    WHEN faction_role = 'player' AND unit_class = 'flagship'          THEN 'bounty_flagship'
    WHEN faction_role = 'player'                                      THEN 'nearest_threat'
    WHEN faction_role = 'house_harvester'                             THEN 'harvester_mine_escape'
    WHEN faction_role = 'house_escort'                                THEN 'escort_cut_pie'
    WHEN faction_role = 'house_boss'                                  THEN 'boss_patrol'
    ELSE 'nearest_threat'
END
WHERE ai_behavior = '';

COMMIT;
