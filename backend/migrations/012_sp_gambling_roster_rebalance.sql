-- ============================================================================
-- Migration 012: Space Pirates Probabilistic Gambling Roster Rebalance
-- Safe to run multiple times (idempotent UPDATE by (unit_class, faction_role)).
--
-- Raises low-end House base/escort bounties to eliminate overkill tax on 4W/5W
-- shots and tightens 4W/5W fire cadence so heavy hulls cleanly deliver their
-- paid magazine before high-value targets escape.
-- ============================================================================

BEGIN;

-- 1. House base/escort bounty floor adjustments (integer cents)
UPDATE sp_unit_configs
SET base_bounty_cents = CASE
    WHEN faction_role = 'house_harvester' AND unit_class = 'mining_barge'      THEN 15
    WHEN faction_role = 'house_harvester' AND unit_class = 'plasma_skimmer'    THEN 25
    WHEN faction_role = 'house_harvester' AND unit_class = 'grav_extractor'    THEN 40
    WHEN faction_role = 'house_escort'    AND unit_class = 'viper_interceptor' THEN 20
    WHEN faction_role = 'house_escort'    AND unit_class = 'command_escort'    THEN 35
    ELSE base_bounty_cents
END
WHERE (faction_role = 'house_harvester' AND unit_class IN ('mining_barge', 'plasma_skimmer', 'grav_extractor'))
   OR (faction_role = 'house_escort'    AND unit_class IN ('viper_interceptor', 'command_escort'));

-- 2. Snappier 4W/5W fire cadence so heavy hulls deliver all paid rounds reliably
UPDATE sp_unit_configs
SET max_cooldown = CASE
    WHEN faction_role = 'player' AND unit_class = 'torpedo_bomber' THEN 42
    WHEN faction_role = 'player' AND unit_class = 'flagship'       THEN 48
    ELSE max_cooldown
END
WHERE faction_role = 'player'
  AND unit_class IN ('torpedo_bomber', 'flagship');

COMMIT;
