-- ============================================================================
-- Migration 015: Split Universal Maps into 'arena' and 'theatre' Map Types
-- Safe to run multiple times (idempotent DDL).
-- Existing maps default to 'theatre' (TDM & Sandbox).
-- ============================================================================

BEGIN;

ALTER TABLE maps
    ADD COLUMN IF NOT EXISTS map_type TEXT NOT NULL DEFAULT 'theatre'
    CHECK (map_type IN ('arena', 'theatre'));

CREATE INDEX IF NOT EXISTS idx_maps_map_type
    ON maps (map_type);

COMMIT;
