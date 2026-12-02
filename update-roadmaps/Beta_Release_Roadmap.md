# Space Pirate's Arena — Beta Release Master Roadmap

Transitions **Space Pirate's Arena (SPA)** into the core Beta game format with 100% PostgreSQL-driven configuration:
1. **Two-Layer Arena Maps** — Permanent landmarks (`map_env_placements`) + per-map floating spawn pools (`map_env_spawn_pool`, 0 entries = 0 floaters) + Lobby map selection synced over FlatBuffers.
2. **5-Resource Dollar Capital Economy** — Unified Dollar Capital (`$`) meter, Tier 1–5 resource hierarchy with admin-set dollar values, harvester-driven `cargo_capacity` (unit model variance), and archetype-locked resource discovery (`allowed_object_types`).
3. **Expanded Game Conditions** — Admin-configurable win/loss toggles, match timer & tiebreakers, cargo drop %, passive capital trickle, and base protection rules.
4. **Canon Lore & Named AI Naval Commanders** — Relational `Planets → Nations → Navies → Naval Ranks (Ensign to Grand Admiral) → AI Commanders`, each configured in Admin with their own Squad Docker loadout and macro AI Deploy Profile.

---

## Pre-Flight Upload Queue (Files Needed Before Editing)

Files marked **[UPLOAD]** must be uploaded before we generate edits for their phase. Files marked **[UPLOADED]** are already in context.

### Backend
- `[UPLOAD]` `schemas/space_pirates_arena.fbs`
- `[UPLOAD]` `backend/cmd/server/main.go`
- `[UPLOAD]` `backend/migrations/014_space_pirates_arena.sql`
- `[UPLOAD]` All `.go` files inside `backend/internal/game/spacePiratesArena/`
- `[UPLOAD]` All `.go` files inside `backend/internal/game/envphysics/`

### Frontend
- `[UPLOAD]` `src/parsers/spacePiratesArenaCodec.ts`
- `[UPLOAD]` `src/hooks/useSpacePiratesArenaSocket.ts`
- `[UPLOAD]` `src/components/spacePiratesArena/SpacePiratesArenaView.tsx`
- `[UPLOAD]` `src/components/spacePiratesArena/ArenaDockingCard.tsx`
- `[UPLOAD]` `src/components/spacePiratesArena/ArenaSeatsHUD.tsx`
- `[UPLOAD]` `src/components/spacePiratesArena/ArenaDeployDeck.tsx`
- `[UPLOAD]` `src/components/spacePiratesArena/ArenaViewport.tsx`
- `[UPLOAD]` `src/components/casino/admin/SpacePiratesArenaUnitsEditor.tsx`
- `[UPLOAD]` `src/components/casino/admin/SpacePiratesArenaRulesModal.tsx`

---

## Phase 1: PostgreSQL Schema Migration

### 1.1 `[CREATE]` `backend/migrations/016_spa_beta_conditions_maps_lore_ai.sql`
**Why:** Establishes all Beta tables and columns idempotently (`BEGIN; ... COMMIT;`) with zero hardcoding.
- **1.1.1 Expand `spa_rulesets` (Game Conditions & Dollar Capital):**
  - Add win/loss condition flags: `enable_capital_victory BOOLEAN NOT NULL DEFAULT TRUE`, `enable_base_destruction_victory BOOLEAN NOT NULL DEFAULT TRUE`, `enable_bankruptcy_elimination BOOLEAN NOT NULL DEFAULT TRUE`.
  - Add match timer & tiebreaker: `match_time_limit_sec INT NOT NULL DEFAULT 0` (`0` = unlimited), `tiebreaker_mode TEXT NOT NULL DEFAULT 'highest_capital' CHECK (tiebreaker_mode IN ('highest_capital', 'highest_base_hp', 'sudden_death'))`.
  - Add economy & logistics levers: `passive_capital_per_sec INT NOT NULL DEFAULT 0`, `cargo_drop_pct DOUBLE PRECISION NOT NULL DEFAULT 1.0`, `full_cargo_offload_bonus_pct DOUBLE PRECISION NOT NULL DEFAULT 0.0`.
  - Add lobby & base rules: `min_players_to_start SMALLINT NOT NULL DEFAULT 2`, `base_safe_zone_radius DOUBLE PRECISION NOT NULL DEFAULT 135.0`, `base_point_defense_enabled BOOLEAN NOT NULL DEFAULT TRUE`.
- **1.1.2 Expand `spa_resources` (5-Resource Dollar Hierarchy & Archetype Discovery):**
  - Add `tier_rank SMALLINT NOT NULL DEFAULT 1 CHECK (tier_rank BETWEEN 1 AND 5)`.
  - Add `dollar_value_per_unit INT NOT NULL DEFAULT 10` (authoritative dollar payout per harvested cargo unit; harvester `cargo_capacity` on `spa_unit_configs` controls total load size).
  - Add `allowed_object_types TEXT[] NOT NULL DEFAULT ARRAY['asteroid_cluster']`.
  - Seed/update canonical discovery mapping:
    - Tier 1 `metal` → `ARRAY['asteroid_cluster', 'major_world', 'mineral_planetoid', 'moon']` (Mining Barge)
    - Tier 2 `ore` → `ARRAY['asteroid_cluster', 'major_world', 'mineral_planetoid', 'moon']` (Mining Barge)
    - Tier 3 `isotopes` → `ARRAY['gas_giant', 'nebula_field', 'moon']` (Plasma Skimmer)
    - Tier 4 `plasma_gas` → `ARRAY['gas_giant', 'nebula_field']` (Plasma Skimmer)
    - Tier 5 `graviton_core` → `ARRAY['singularity_rift']` (Grav Extractor)
- **1.1.3 Per-Map Floating Spawn Pool & Settings:**
  - Add per-map floating controls on `maps`: `max_floating_objects SMALLINT NOT NULL DEFAULT 6`, `float_spawn_interval_sec DOUBLE PRECISION NOT NULL DEFAULT 4.0`.
  - Create `map_env_spawn_pool` (`pool_id`, `map_id REFERENCES maps(map_id) ON DELETE CASCADE`, `blueprint_id REFERENCES env_blueprints(blueprint_id) ON DELETE CASCADE`, `spawn_weight`, `max_concurrent`, `scale_override`, `speed_min`, `speed_max`, `min_wraps`, `max_wraps`, `is_enabled`, timestamps).
- **1.1.4 Canon Lore & AI Naval Commander Tables:**
  - Create `lore_planets` (`planet_id`, `planet_key UNIQUE`, `name`, `description`, `accent_color`, `created_at`). Seed: **Solaria-Prime**, **Thera-Voss**, **Aethelgard**, **Vesper-Crown**.
  - Create `lore_nations` (`nation_id`, `planet_id REFERENCES lore_planets`, `nation_key UNIQUE`, `name`, `description`, `accent_color`, `created_at`). Seed: **Interplanetary United Nations (IUN)**, **Voss-Born Syndicates**, **Aethelgard Cloud Leagues**, **Monarchy of Vesper-Crown**.
  - Create `lore_navies` (`navy_id`, `nation_id REFERENCES lore_nations`, `navy_key UNIQUE`, `name`, `doctrine_summary`, `accent_color`, `created_at`). Seed one flagship navy per nation.
  - Create `lore_naval_ranks` (`rank_id`, `rank_order UNIQUE`, `title`, `abbreviation`). Seed full Officer/Commander ladder (1–12): **Ensign (ENS)**, **Lieutenant Junior Grade (LTJG)**, **Lieutenant (LT)**, **Lieutenant Commander (LCDR)**, **Commander (CDR)**, **Captain (CAPT)**, **Commodore (CDRE)**, **Rear Admiral (RADM)**, **Vice Admiral (VADM)**, **Admiral (ADM)**, **Fleet Admiral (FADM)**, **Grand Admiral (GADM)**.
  - Create `spa_ai_commanders` (`commander_id`, `navy_id REFERENCES lore_navies`, `rank_id REFERENCES lore_naval_ranks`, `name`, `callsign`, `bio`, `individual_units JSONB`, `squads JSONB`, `deploy_profile JSONB`, `is_enabled BOOLEAN`, `updated_at`).

---

## Phase 2: FlatBuffers Schema & Binary Bindings

### 2.1 `[UPDATE / UPLOAD]` `schemas/space_pirates_arena.fbs`
**Why:** Syncs selected Arena map and named AI Naval Commanders live across PvP lobbies and match HUDs.
- Add `SetMap` to `ClientActionType` enum and `map_id: int32` field to `SPAClientAction`.
- Add `ai_commander_id: int32` to `SPAClientAction` (for `ConfigureSeat`) and `SPASeatState` (so clients render the commander's rank, name, and navy).
- Add `map_id: int32` and `match_time_remaining_sec: float32` to `SPAServerState`.
- Regenerate Go and TypeScript bindings with `flatc`:
  ```bash
  flatc --go -o backend/internal/generated schemas/space_pirates_arena.fbs
  flatc --ts -o src/generated schemas/space_pirates_arena.fbs
  ```

---

## Phase 3: Backend Models, Database Layer & HTTP API

### 3.1 `[UPDATE / UPLOADED]` `backend/internal/models/spa.go`
**Why:** Mirrors all new `spa_rulesets` game conditions and `spa_resources` dollar-value/discovery fields.
- Add the new game condition fields to `SPARuleset`.
- Update `SPAResource` with `TierRank int`, `DollarValuePerUnit int32`, and `AllowedObjectTypes []string` (deprecate/remove resource-side `MaxCargoValue` in favor of unit-side `SPAUnitConfig.CargoCapacity`).
- Add `MapID int` to `SPARoomSummary`.

### 3.2 `[CREATE]` `backend/internal/models/lore_ai.go`
**Why:** Keeps Lore hierarchy and AI Naval Commander structs decoupled and modular.
- Define `LorePlanet`, `LoreNation`, `LoreNavy`, `LoreNavalRank`.
- Define `AIDeployProfile` (`DeployTempo`, `OpeningDoctrine`, `MinHarvesters`, `MaxHarvesters`, `EmergencyReserveDollars`, `BaseDefenseTriggerPct`, `LeaderSuppressionPct`, `CargoStealPriority`, `SquadRotation`, `DecisionIntervalSec`).
- Define `SPAAICommander` (with hydrated `RankTitle`, `RankAbbr`, `NavyName`, `NationName`, `PlanetName`, `IndividualUnits`, `Squads`, `DeployProfile`).

### 3.3 `[UPDATE / UPLOADED]` `backend/internal/models/env_structs.go`
**Why:** Supports per-map floating spawn pools and per-map floating cap/cadence.
- Add `MaxFloatingObjects int` and `FloatSpawnIntervalSec float64` to `UniversalMapSummary` and `SaveUniversalMapRequest`.
- Add `MapEnvSpawnPoolEntry` struct (`PoolID`, `MapID`, `BlueprintID`, `SpawnWeight`, `MaxConcurrent`, `ScaleOverride`, `SpeedMin`, `SpeedMax`, `MinWraps`, `MaxWraps`, `IsEnabled`, `*EnvBlueprint`).

### 3.4 `[UPDATE / UPLOADED]` `backend/internal/db/env_db.go`
**Why:** Persists and caches `map_env_spawn_pool` rows per `map_id` and per-map floating settings.
- Add `MapSpawnPools map[int][]models.MapEnvSpawnPoolEntry` to `EnvCache` and load inside `LoadEnvCache()`.
- Update `ListUniversalMaps`, `GetUniversalMapDetail`, and `SaveUniversalMap` to read/write `max_floating_objects` and `float_spawn_interval_sec`.
- Add `GetMapEnvSpawnPool(mapID int)`, `UpsertMapEnvSpawnPoolEntry(e)`, `DeleteMapEnvSpawnPoolEntry(poolID int)`, and `UpdateMapFloatingSettings(mapID, maxFloating, intervalSec)`.

### 3.5 `[UPDATE / UPLOADED]` `backend/internal/db/spa_db.go`
**Why:** Loads and persists expanded `spa_rulesets` conditions and `spa_resources` (`tier_rank`, `dollar_value_per_unit`, `allowed_object_types`).
- Update `LoadSPAConfigCache`, `UpdateSPARuleset`, and `UpdateSPAResource` queries to cover all new columns.
- Ensure `NormalizeSPAUnitConfig` and `UpsertSPAUnitConfig` enforce valid `CargoCapacity` and `HarvestRatePerSec` for harvester classes (so harvester unit configs are the single source of truth for max cargo).

### 3.6 `[CREATE]` `backend/internal/db/lore_ai_db.go`
**Why:** Provides thread-safe cache (`LoreAICache`) and full CRUD for Planets, Nations, Navies, Naval Ranks, and AI Commanders.
- `LoadLoreAICache()` loaded at server startup and refreshed on Admin writes.
- CRUD functions for `lore_planets`, `lore_nations`, `lore_navies`, `lore_naval_ranks`, and `spa_ai_commanders` (validating commander `IndividualUnits` and `Squads` against `SPACache` using the same rules as player docking cards).

### 3.7 `[UPDATE / UPLOADED]` `backend/internal/api/env_handlers.go`
**Why:** Exposes per-map floating spawn pool CRUD for SPA Admin.
- Add `MapEnvSpawnPoolHandler` (`GET / POST / DELETE /api/admin/arena/sp/map-pool`) and `UpdateMapFloatingSettingsHandler` (`POST /api/admin/arena/sp/map-floating`).

### 3.8 `[CREATE]` `backend/internal/api/lore_ai_handlers.go`
**Why:** Exposes public read endpoints (for Lobby dropdowns) and `house_admin`-gated CRUD endpoints (for Admin Lore & AI Commander management).
- `GET /api/arena/sp/lore-ai` (returns planets, nations, navies, ranks, enabled AI commanders).
- `POST / DELETE /api/admin/arena/sp/lore/{planet,nation,navy,rank}` and `POST / DELETE /api/admin/arena/sp/commanders`.

### 3.9 `[UPDATE / UPLOAD]` `backend/cmd/server/main.go`
**Why:** Boots `db.LoadLoreAICache()` on startup and registers all new HTTP routes.

---

## Phase 4: Backend 60Hz Arena Simulation & AI Commander Brain

### 4.1 `[UPDATE / UPLOAD]` `backend/internal/game/envphysics/*.go`
**Why:** Distinguishes permanent authored landmarks from edge-wrapping floating objects and enforces `allowed_object_types` on resource node rolls.
- Add `IsPermanent bool` flag on environment instances so permanent `map_env_placements` never despawn on wrap and do not count toward `max_floating_objects`.
- Update resource node rolling (`Roll Tier`) to filter candidate resources by `allowed_object_types` matching the blueprint's `object_type`.

### 4.2 `[UPDATE / UPLOAD]` `backend/internal/game/spacePiratesArena/*.go`
**Why:** Wires Arena map selection, two-layer environment hydration, Dollar Capital harvesting, expanded game conditions, and AI Naval Commander deploy brains into the 60Hz loop.
- **Map Sync & Hydration:**
  - Handle `ClientActionTypeSetMap` (host-only in Lobby) to validate `map_type == 'arena'` and set `room.MapID`.
  - Broadcast `room.MapID` and `matchTimeRemainingSec` in `SPAServerState`.
  - On match start: hydrate `map_env_placements` as permanent objects, then load `map_env_spawn_pool` for `room.MapID`. If pool has **0 enabled entries**, spawn **0 floating objects**; otherwise spawn weighted-random floaters up to the map's `max_floating_objects`.
- **Dollar Capital & Harvester Cargo Logic:**
  - Compute harvested dollar value from `resource.DollarValuePerUnit * harvestRate` capped by the **harvester unit's** `SPAUnitConfig.CargoCapacity`.
  - Apply `cargo_drop_pct` on harvester kill and `full_cargo_offload_bonus_pct` on full-load delivery.
- **Expanded Game Conditions:**
  - Respect `enable_capital_victory`, `enable_base_destruction_victory`, `enable_bankruptcy_elimination`, `min_players_to_start`, `passive_capital_per_sec`, `base_safe_zone_radius`, `base_point_defense_enabled`, and `match_time_limit_sec` + `tiebreaker_mode`.
- **AI Naval Commander Macro-Brain:**
  - Replace hardcoded Recruit/Tactician/Corsair timers with `SPAAICommander.DeployProfile` + their authored `IndividualUnits` and `Squads`.
  - Evaluate opening doctrine (`eco_boom` / `early_raider` / `balanced`), harvester min/max + emergency dollar reserve guardrails, reactive triggers (base defense, leader suppression, cargo steal), spending tempo (`swarm_stream` / `wave_hoarder` / `adaptive`), and squad rotation.

---

## Phase 5: Frontend Services, Codec & Map Builder Enforcement

### 5.1 `[UPDATE / UPLOADED]` `src/services/spaService.ts`
**Why:** Syncs TypeScript interfaces with the expanded `SPARuleset` conditions and `SPAResource` dollar hierarchy (`tierRank`, `dollarValuePerUnit`, `allowedObjectTypes`).

### 5.2 `[UPDATE / UPLOADED]` `src/services/envService.ts` & `src/services/mapService.ts`
**Why:** Adds `MapEnvSpawnPoolEntry` types/API calls (`fetchMapEnvSpawnPool`, `saveMapEnvSpawnPoolEntry`, `deleteMapEnvSpawnPoolEntry`, `updateMapFloatingSettings`) and `maxFloatingObjects` / `floatSpawnIntervalSec` on `MapDefinition`.

### 5.3 `[CREATE]` `src/services/loreAiService.ts`
**Why:** Typed REST client for Planets, Nations, Navies, Naval Ranks, and AI Naval Commanders (public lobby fetch + admin CRUD).

### 5.4 `[UPDATE / UPLOAD]` `src/parsers/spacePiratesArenaCodec.ts` & `src/hooks/useSpacePiratesArenaSocket.ts`
**Why:** Serializes `SetMap(mapId)` and `aiCommanderId` on `ConfigureSeat`; deserializes `mapId`, `matchTimeRemainingSec`, and seat `aiCommanderId` into `SPAHudState`.

### 5.5 `[UPDATE / UPLOADED]` `src/components/mapBuilder/blueprints/ComponentsModal.tsx` & `BlueprintStudioView.tsx`
**Why:** Enforces canon resource discovery rules directly in Object Blueprints.
- Pass `blueprint.objectType` and `spaResources` (with `allowedObjectTypes`) into `ComponentsModal`.
- Disable **Resource Slot** checkbox on non-harvestable archetypes (`asteroid_belt`, `comet`).
- Filter the **Pinned Resource** dropdown strictly to resources whose `allowedObjectTypes` includes the active blueprint's `objectType`.

---

## Phase 6: Frontend SPA Admin Dashboard Overhaul

### 6.1 `[UPDATE / UPLOADED]` `src/components/casino/admin/SpacePiratesArenaAdminCard.tsx`
**Why:** Expands the SPA Admin card into a complete Beta control center.
- **Rules & Game Conditions Modal:**
  - Starting Capital (`$`), Win Capital Goal (`$`), Win/Loss toggles (Capital Victory, Last Base Standing, Bankruptcy), Match Timer & Tiebreaker, Cargo Drop \%, Offload Bonus \%, Passive Capital/sec, Min Players, Base Safe-Zone Radius, Base Point-Defense toggle. - **5-Resource Dollar Hierarchy Accordion:** Tier 1–5 rank, Dollar Value/unit (`$`), Spawn Weight, Harvester Class, and Allowed Archetype multi-select chips (removing resource-side max cargo).
- **Per-Map Floating Spawn Pool Modal:**
  - Add an **Arena Map Selector** (`fetchMaps('arena')`) + per-map `Max Floating Objects` & `Spawn Interval (s)` inputs above the pool list.
  - Wire the pool list to `map_env_spawn_pool` for the selected `mapId` (showing a clear note that 0 entries = 0 floating objects).
- **Lore & AI Commanders Launcher:** Add button on the card opening the new Lore & AI Commanders modal.

### 6.2 `[UPDATE / UPLOAD]` `src/components/casino/admin/SpacePiratesArenaUnitsEditor.tsx`
**Why:** Makes harvester `cargoCapacity` and `harvestRatePerSec` first-class editable fields on harvester units so different harvester models/variants can carry distinct max loads.

### 6.3 `[CREATE]` `src/components/casino/admin/SpacePiratesArenaLoreAIModal.tsx`
**Why:** Dedicated Admin studio for worldbuilding and AI bot authoring.
- **Tab 1 — Galactic Lore:** Manage Planets, Nations (linked to Planet), Navies (linked to Nation), and Naval Ranks (Ensign → Grand Admiral).
- **Tab 2 — AI Naval Commanders:** Create/edit named AI Soldiers assigned to a Navy & Rank, embed the shared Squad Docker editor (4 squads × 5 ships + individual roster), and configure their **AI Deploy Profile** (tempo, opening doctrine, harvester guardrails, emergency dollar reserve, reactive triggers, cadence).

### 6.4 `[UPDATE / UPLOAD]` `src/components/casino/admin/SpacePiratesArenaRulesModal.tsx`
**Why:** Displays updated Dollar Capital (`$`) values, active game conditions, and the 5-resource discovery table in the player-facing rules modal.

---

## Phase 7: Arena Lobby Map Picker, AI Commanders & Dollar HUD

### 7.1 `[UPDATE / UPLOADED]` `src/components/common/MapPickerModal.tsx`
**Why:** Adds `mode: 'arena' | 'sandbox' | 'tdm'` so Arena Lobby can reuse the exact same modal filtered to `fetchMaps('arena')` with `"Select Arena Map"` confirmation.

### 7.2 `[UPDATE / UPLOADED]` `src/App.tsx` & `[UPLOAD]` `src/components/spacePiratesArena/SpacePiratesArenaView.tsx`
**Why:** Threads `onOpenMapBuilder={() => openMapBuilder('composer')}` into `SpacePiratesArenaView`, opens `MapPickerModal` (`mode="arena"`), and connects `setMap(mapId)` + `loreAi` commander data to `ArenaLobbyView`.

### 7.3 `[UPDATE / UPLOADED]` `src/components/spacePiratesArena/ArenaLobbyView.tsx`
**Why:** Lets the host pick the Arena Map and assign named AI Naval Commanders to bot seats.
- Add **Arena Map** bar to the left room card (shows selected map name, dimensions, landmark count, and **Choose Map** button for host; blocks launch until an Arena map is chosen).
- Replace the generic AI Difficulty/Preset dropdowns with an **AI Naval Commander** picker (displaying `Rank Abbr + Name · Navy (Planet)`).
- Update economy copy from `RES` to Dollar Capital (`$`).  ### 7.4 `[UPDATE / UPLOAD]` `ArenaSeatsHUD.tsx`, `ArenaDeployDeck.tsx`, `ArenaViewport.tsx` **Why:** Displays unified Dollar Capital (`$`) formatting, match timer countdown (when enabled), and AI Naval Commander rank/callsign badges during live 60Hz matches.

---

## Phase 8: Verification & Beta Gate Checklist
- [ ] Run migration `016_spa_beta_conditions_maps_lore_ai.sql` against local `spacetactics` PostgreSQL.
- [ ] Regenerate FlatBuffers Go & TS bindings via `flatc`.
- [ ] Backend build & tests: `cd backend && go test ./... && go build ./cmd/server` (update `spa_room_test.go` fixtures to match new conditions).
- [ ] Frontend typecheck & build: `npx tsc --noEmit && npm run build`.
- [ ] End-to-End Beta Verification:
  - Blueprint `ComponentsModal` blocks resource slots on Belts/Comets and filters pinned resources to valid archetypes.
  - Arena Map A with 0 floating pool entries spawns only its permanent landmarks; Arena Map B with metal/ore pool spawns only metal/ore floaters on top of its landmarks.
  - Harvester `cargoCapacity` in Unit Config controls max dollar load per trip.
  - AI Naval Commander (e.g., *CAPT. Vance — Voss-Born Fleet*) deploys using their authored Squad Docker and Deploy Profile in a live 60Hz match.
  - Host selects an Arena map in Lobby and all seated clients sync before launch.
