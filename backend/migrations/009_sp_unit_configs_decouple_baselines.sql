-- ============================================================================
-- Migration 009: Decouple Space Pirates Unit Baselines from unit_templates
-- Safe to run multiple times (idempotent UPDATE by (unit_class, faction_role)).
--
-- Restores Space Pirates-tuned hull durability, arcade movement speeds, and
-- readable fixed-arena projectile speeds/ranges for the starter Player and
-- House rosters (including 25000/25000 Final Boss HP directly on house_boss).
-- Preserves admin economy settings (cost, bounty, ammo, dmg, cooldown, AI).
-- ============================================================================

BEGIN;

WITH sp_baselines (
    unit_class,
    faction_role,
    weight_class,
    shield_base,
    hull_base,
    speed,
    turn_rate,
    projectile_speed,
    projectile_range,
    optimal_range
) AS (
    VALUES
        -- Player Combat Roster (1W -> 5W)
        ('viper_interceptor', 'player',          1,  1200.0,   800.0, 4.2, 0.18, 22.0, 550.0, 320.0),
        ('assault_gunship',   'player',          2,  2400.0,  1600.0, 3.1, 0.13, 18.0, 650.0, 400.0),
        ('cryo_flak',         'player',          3,  3200.0,  2400.0, 2.4, 0.10, 16.0, 620.0, 420.0),
        ('torpedo_bomber',    'player',          4,  3600.0,  3200.0, 2.1, 0.09, 14.0, 750.0, 520.0),
        ('flagship',          'player',          5,  6500.0,  4500.0, 1.6, 0.07, 22.0, 850.0, 600.0),

        -- House Roster (Tiered Harvesters, Escorts, Jackpot Boss 25000/25000)
        ('mining_barge',      'house_harvester', 2,  1500.0,  3000.0, 1.5, 0.08,  0.0,   0.0,   0.0),
        ('plasma_skimmer',    'house_harvester', 2,  4000.0,  5000.0, 1.8, 0.09,  0.0,   0.0,   0.0),
        ('grav_extractor',    'house_harvester', 3,  6000.0,  8000.0, 1.3, 0.07,  0.0,   0.0,   0.0),
        ('viper_interceptor', 'house_escort',    1,   900.0,   900.0, 3.6, 0.16, 19.0, 500.0, 320.0),
        ('command_escort',    'house_escort',    3,  1800.0,  1400.0, 2.3, 0.11, 22.0, 650.0, 420.0),
        ('flagship',          'house_boss',      5, 25000.0, 25000.0, 1.1, 0.05, 20.0, 750.0, 520.0)
)
UPDATE sp_unit_configs uc
SET
    weight_class     = b.weight_class,
    shield_base      = b.shield_base,
    hull_base        = b.hull_base,
    speed            = b.speed,
    turn_rate        = b.turn_rate,
    projectile_speed = b.projectile_speed,
    projectile_range = b.projectile_range,
    optimal_range    = b.optimal_range
FROM sp_baselines b
WHERE uc.unit_class = b.unit_class
  AND uc.faction_role = b.faction_role;

COMMIT;
