-- ============================================================================
-- Migration 010: Wager-Weighted Jackpot Boss Meter (Integer Cents)
-- Safe to run multiple times (idempotent DDL + constraint guard).
--
-- Replaces raw ship-count Boss triggering with integer-cent table wager
-- accumulation (default $50.00 = 5000 cents), closing the 1x Viper farming
-- exploit. Leaves legacy boss_expended_threshold untouched for safety.
-- ============================================================================

BEGIN;

ALTER TABLE sp_rulesets
    ADD COLUMN IF NOT EXISTS boss_wager_threshold_cents BIGINT NOT NULL DEFAULT 5000;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_boss_wager_threshold_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_boss_wager_threshold_check
            CHECK (boss_wager_threshold_cents > 0);
    END IF;
END $$;

COMMIT;
