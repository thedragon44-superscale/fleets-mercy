-- ============================================================================
-- Migration 011: Probabilistic Fish-Table RTP Configuration (Basis Points)
-- Safe to run multiple times (idempotent DDL + constraint guard).
--
-- Adds target_rtp_bps (integer basis points, e.g. 9200 = 92.00% RTP / 8% edge)
-- to sp_rulesets for authoritative memoryless probabilistic kill resolution.
-- ============================================================================

BEGIN;

ALTER TABLE sp_rulesets
    ADD COLUMN IF NOT EXISTS target_rtp_bps INT NOT NULL DEFAULT 9200;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'sp_rulesets_target_rtp_bps_check'
    ) THEN
        ALTER TABLE sp_rulesets
            ADD CONSTRAINT sp_rulesets_target_rtp_bps_check
            CHECK (target_rtp_bps BETWEEN 5000 AND 9900);
    END IF;
END $$;

COMMIT;
