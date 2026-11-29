-- ============================================================================
-- Migration 013: Widescreen Space Pirates Pit Arena Dimensions (2800 x 1400)
-- Safe to run multiple times (idempotent UPDATE only when still on legacy 2400x1600).
--
-- Matches a ~2:1 widescreen Pit viewport above the floating DeployControlDeck
-- so the glowing arena fills modern 16:9 windows cleanly with zero distortion.
-- ============================================================================

BEGIN;

UPDATE sp_rulesets
SET
    arena_width  = 2800.0,
    arena_height = 1400.0,
    updated_at   = NOW()
WHERE arena_width = 2400.0
  AND arena_height = 1600.0;

COMMIT;
