# Space Pirate's Arena — Admin Suite & AI Behavior Roadmap

## Scope & Design Decisions
- **Arena Dimensions:** Keep `arena_width` and `arena_height` hidden from the Admin UI (all arenas share the standard Space Pirates dimensions until the Map Builder update).
- **Squad & Unit Behaviors:**
  - Pre-configured squads saved from `ArenaDockingCard` (`spa_player_loadouts`) honor their configured `formation` and `doctrine`.
  - Individually deployed units follow their configured `ai_behavior` from `spa_unit_configs`, mirroring Space Pirates' autonomous protocols and emergent behaviors (excluding automatic squad formations).
  - `aegis_repair` units actively heal damaged friendly ships and return to their Corner Base to resupply for the next healing run once depleted.
- **Excluded Modals:** No AI Presets modal and no Live Rooms modal on the Casino Admin card.
- **Rules & Config Preview:** Include a read-only modal displaying all active Arena rules, victory conditions, Corner Base specs, resource tiers, and enabled unit configurations.

---

## Phase 1: Backend Admin API & Spawn Pool Wiring

- **`backend/internal/db/spa_db.go`**
  - Add admin upsert/delete helpers for `spa_rulesets`, `spa_resources`, and `spa_unit_configs` (preserving existing `arena_width` and `arena_height` values).
  - Refresh `db.SPACache` immediately after any admin write so new Arena rooms pick up changes without restarting the server.
- **`backend/internal/api/spa_handlers.go`**
  - Add `house_admin`-gated endpoints:
    - `GET /api/admin/arena/sp/config` — Returns active ruleset, all `spa_unit_configs` (including disabled rows), `spa_resources`, and master `unit_templates`.
    - `POST /api/admin/arena/sp/ruleset` — Updates active `spa_rulesets` parameters.
    - `POST /api/admin/arena/sp/resource` — Updates `spa_resources` tier values (`yield_per_sec`, `max_cargo_value`, `spawn_weight`, `harvester_unit_class`).
    - `POST /api/admin/arena/sp/unit` — Creates or updates a `spa_unit_configs` entry.
    - `POST /api/admin/arena/sp/unit/delete` — Removes a unit from `spa_unit_configs`.
- **`backend/internal/api/env_handlers.go` (mode_env_pools)**
  - Accept a `gameMode` query/body parameter (`space_pirates` | `space_pirates_arena`, defaulting to `space_pirates`) so both modes share the same spawn pool endpoints.
- **`backend/cmd/server/main.go`**
  - Register the new `/api/admin/arena/sp/*` admin routes.

---

## Phase 2: SPA Unit AI, Emergent Behaviors & Aegis Repair Loop

- **`backend/internal/game/spacePiratesArena/spa_ai.go` & `spa_room.go`**
  - **Individual Unit Protocols:** Route individually deployed ships through their configured `ai_behavior` from `spa_unit_configs`, matching Space Pirates' autonomous targeting, kiting, interception, and emergent behaviors (with no auto-generated squad formations).
  - **Pre-Configured Squads:** Ensure squads deployed from `spa_player_loadouts` honor their saved `formation` (`wedge`, `line`, `flank`, `guard`) and `doctrine` (`skirmish_seek`, `raid_harvesters`, `escort_harvesters`, `assault_base`) while retaining emergent combat awareness.
  - **`aegis_repair` Healing & Resupply Cycle:**
    - Track repair supply/charges on `aegis_repair` units.
    - Seek the most damaged friendly ship, close within `rally_aura_radius`, and restore shield/hull while consuming repair charges.
    - When repair charges are depleted, transition to a return-to-base state, navigate back to the seat's Corner Base (`base_offload_radius`), refill repair charges, and resume the next healing run.

---

## Phase 3: Frontend Services & Casino Admin Dashboard

- **`src/services/spaService.ts`**
  - Add admin types and fetch/save/delete functions for `/api/admin/arena/sp/*`.
- **`src/services/envService.ts`**
  - Add optional `gameMode` parameter to `fetchSPEnvPool` and `saveSPEnvPoolEntry` (defaulting to `'space_pirates'`).
- **`src/components/casino/SpawnPoolManagerPanel.tsx`**
  - Add optional `gameMode?: 'space_pirates' | 'space_pirates_arena'` prop so the Arena Admin Card can reuse the existing spawn pool manager directly.
- **`src/components/casino/admin/SpacePiratesArenaUnitsEditor.tsx`**
  - Mirror `SpacePiratesUnitsEditor.tsx` for `spa_unit_configs`:
    - Add missing hulls from master `unit_templates`.
    - Toggle `is_enabled` availability per unit.
    - Tune `resource_cost`, `shield_base`, `hull_base`, `speed`, `turn_rate`, `damage_per_shot`, `max_cooldown`, projectile speed/range/optimal range, `proj_type`, Cryo AoE parameters, `rally_aura_radius`, harvester `cargo_capacity` / `harvest_rate_per_sec`, and individual `ai_behavior`.
- **`src/components/casino/admin/SpacePiratesArenaRulesModal.tsx`**
  - Read-only preview modal displaying the full active ruleset, victory conditions, Corner Base stats, resource tier table, and enabled unit roster/costs.
- **`src/components/casino/admin/SpacePiratesArenaAdminCard.tsx`**
  - Uniform `aspect-square max-w-[290px]` cyan-accented card matching `SpacePiratesAdminCard.tsx`.
  - Telemetry strip: **Enabled Units**, **Resources**, **Pool Objects**.
  - Top-right **Book icon** button launching `SpacePiratesArenaRulesModal`.
  - 3 editor modals:
    1. **Rules & Economy** (`spa_rulesets` excluding width/height + `spa_resources` accordion)
    2. **Spawn Pool** (`SpawnPoolManagerPanel` with `gameMode="space_pirates_arena"`)
    3. **Arena Units** (`SpacePiratesArenaUnitsEditor`)
- **`src/components/casino/admin/CasinoAdminDashboard.tsx`**
  - Fetch SPA admin config in `refreshAll`, add `refreshSPAOnly`, update active games count, and mount `SpacePiratesArenaAdminCard` beside `SpacePiratesAdminCard`.

---

## Verification Checklist
- `cd backend && go build ./...` compiles cleanly with zero errors.
- `npx tsc --noEmit` passes with zero TypeScript errors.
- Saving changes in **Rules & Economy**, **Spawn Pool**, or **Arena Units** persists to PostgreSQL and applies immediately to newly created Arena rooms.
- Individually deployed units follow their configured `ai_behavior`, pre-configured squads honor docking-bay formations/doctrines, and `aegis_repair` completes heal → return to base → resupply → heal cycles.
