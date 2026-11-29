-- ============================================================================
-- Migration 006: Space Pirates Data-Driven Spawn Cadence & House Squad Configs
-- Safe to run multiple times (idempotent DDL + ON CONFLICT DO NOTHING seeds).
-- Preserves all existing sp_env_pool rows untouched (no re-enable / no delete).
-- ============================================================================

BEGIN;

-- ----------------------------------------------------------------------------
-- 1. EXTEND sp_rulesets WITH HOUSE SPAWN CADENCE & ESCORT CAP PARAMETERS
-- ----------------------------------------------------------------------------

ALTER TABLE sp_rulesets
    ADD COLUMN IF NOT EXISTS harvester_spawn_interval_sec  DOUBLE PRECISION NOT NULL DEFAULT 2.0,
    ADD COLUMN IF NOT EXISTS harvester_sparse_interval_sec DOUBLE PRECISION NOT NULL DEFAULT 0.75,
    ADD COLUMN IF NOT EXISTS harvester_sparse_threshold    INT NOT NULL DEFAULT 3,
    ADD COLUMN IF NOT EXISTS patrol_spawn_interval_sec     DOUBLE PRECISION NOT NULL DEFAULT 15.0,
    ADD COLUMN IF NOT EXISTS max_active_house_escorts      INT NOT NULL DEFAULT 16;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_harv_interval_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_harv_interval_check
            CHECK (harvester_spawn_interval_sec > 0 AND harvester_sparse_interval_sec > 0);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_sparse_threshold_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_sparse_threshold_check
            CHECK (harvester_sparse_threshold >= 0);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_patrol_interval_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_patrol_interval_check
            CHECK (patrol_spawn_interval_sec > 0);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_max_escorts_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_max_escorts_check
            CHECK (max_active_house_escorts >= 0);
    END IF;
END $$;

-- ----------------------------------------------------------------------------
-- 2. DATA-DRIVEN HOUSE SQUAD CONFIGURATIONS (HARVESTER CONVOYS, BOSS, PATROLS)
--    Membership in this table = active squad; delete row to deactivate.
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS sp_house_squads (
    squad_id           SERIAL PRIMARY KEY,
    ruleset_id         INT NOT NULL REFERENCES sp_rulesets(ruleset_id) ON DELETE CASCADE,
    name               VARCHAR(100) NOT NULL,
    trigger_type       VARCHAR(32) NOT NULL CHECK (
                           trigger_type IN ('harvester_convoy', 'boss_event', 'patrol_wave')
                       ),
    lead_unit_class    VARCHAR(64) NOT NULL,
    lead_faction_role  VARCHAR(32) NOT NULL CHECK (
                           lead_faction_role IN ('house_harvester', 'house_escort', 'house_boss')
                       ),
    escort_composition JSONB NOT NULL DEFAULT '[]'::jsonb, -- [{"unit_class":"viper_interceptor","count":1}]
    spawn_weight       INT NOT NULL DEFAULT 10 CHECK (spawn_weight > 0),
    max_concurrent     SMALLINT NOT NULL DEFAULT 4 CHECK (max_concurrent > 0),
    spawn_interval_sec DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (spawn_interval_sec >= 0),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ruleset_id, name)
);

CREATE INDEX IF NOT EXISTS idx_sp_house_squads_lookup
    ON sp_house_squads (ruleset_id, trigger_type);

-- ----------------------------------------------------------------------------
-- 3. IDEMPOTENT DEFAULT SQUAD SEEDS (1:1 WITH PRIOR ENGINE BEHAVIOR)
-- ----------------------------------------------------------------------------

INSERT INTO sp_house_squads (
    ruleset_id, name, trigger_type, lead_unit_class, lead_faction_role,
    escort_composition, spawn_weight, max_concurrent, spawn_interval_sec
)
SELECT
    r.ruleset_id,
    seed.name,
    seed.trigger_type,
    seed.lead_unit_class,
    seed.lead_faction_role,
    seed.escort_composition::jsonb,
    seed.spawn_weight,
    seed.max_concurrent,
    seed.spawn_interval_sec
FROM sp_rulesets r
CROSS JOIN (
    VALUES
        (
            'Mining Barge Convoy',
            'harvester_convoy',
            'mining_barge',
            'house_harvester',
            '[{"unit_class":"viper_interceptor","count":1}]',
            10, 4, 0.0
        ),
        (
            'Plasma Skimmer Convoy',
            'harvester_convoy',
            'plasma_skimmer',
            'house_harvester',
            '[{"unit_class":"viper_interceptor","count":1}]',
            10, 3, 0.0
        ),
        (
            'Graviton Extractor Convoy',
            'harvester_convoy',
            'grav_extractor',
            'house_harvester',
            '[{"unit_class":"viper_interceptor","count":2}]',
            10, 2, 0.0
        ),
        (
            'Jackpot Flagship Armada',
            'boss_event',
            'flagship',
            'house_boss',
            '[{"unit_class":"command_escort","count":2}]',
            10, 1, 0.0
        )
) AS seed (
    name, trigger_type, lead_unit_class, lead_faction_role,
    escort_composition, spawn_weight, max_concurrent, spawn_interval_sec
)
WHERE r.ruleset_id = (SELECT ruleset_id FROM sp_rulesets ORDER BY ruleset_id ASC LIMIT 1)
ON CONFLICT (ruleset_id, name) DO NOTHING;

COMMIT;
