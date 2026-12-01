# Universal Map Builder — Arena vs. Theatre Map Types Roadmap

Splits PostgreSQL `maps` into two distinct map types:
- **`arena`** — Fixed to the authoritative Space Pirate's Arena (`spa_rulesets`) viewport dimensions. Used by **Space Pirates Casino** and **Space Pirate's Arena**.
- **`theatre`** — Customizable dimensions and sector presets. Used by **20v20 Team Deathmatch** and **Unit Testing Sandbox**.

---

## Step 1: PostgreSQL Schema Migration
**File:** `backend/migrations/015_map_types_arena_theatre.sql` (New File)

- **1.1** Add `map_type` column to `maps`:
  ```sql
  ALTER TABLE maps
      ADD COLUMN IF NOT EXISTS map_type TEXT NOT NULL DEFAULT 'theatre'
      CHECK (map_type IN ('arena', 'theatre'));
  ```
- **1.2** Add an index for filtered map lookups:
  ```sql
  CREATE INDEX IF NOT EXISTS idx_maps_map_type ON maps (map_type);
  ```
- **1.3** Wrap in `BEGIN; ... COMMIT;` for idempotency so the migration can be safely re-run. Existing maps default to `'theatre'`.

---

## Step 2: Backend Models, DB & API

### 2.1 Models
**File:** `backend/internal/models/env_structs.go`
- Add `MapType string ` + "`json:\"mapType\"`" + ` to `UniversalMapSummary` (automatically inherited by `UniversalMapDetail`).
- Add `MapType string ` + "`json:\"mapType\"`" + ` to `SaveUniversalMapRequest`.

### 2.2 Database Layer
**File:** `backend/internal/db/env_db.go`
- **`ListUniversalMaps(mapType string)`**:
  - Update signature to accept an optional `mapType` filter (`""`, `"arena"`, or `"theatre"`).
  - Include `m.map_type` in the `SELECT`, `GROUP BY`, and `rows.Scan(&m.MapType)`.
  - Append `WHERE m.map_type = $1` when `mapType` is `"arena"` or `"theatre"`.
- **`GetUniversalMapDetail(mapID int)`**:
  - Include `map_type` in the `SELECT` and scan into `detail.MapType`.
- **`SaveUniversalMap(req models.SaveUniversalMapRequest)`**:
  - Normalize `req.MapType`: if not `"arena"` or `"theatre"`, default to `"theatre"`.
  - **Server-side Arena dimension lock (Zero-Hardcoding):** When `req.MapType == "arena"`, override `req.Width` and `req.Height` using `db.SPACache.Ruleset.ArenaWidth` and `db.SPACache.Ruleset.ArenaHeight` (read under `SPACache.Mu.RLock()`).
  - Update `INSERT INTO maps` and `UPDATE maps` queries to persist `map_type`.

### 2.3 HTTP Handlers
**File:** `backend/internal/api/env_handlers.go`
- **`UniversalMapsHandler`**:
  - `GET /api/maps`: Read optional `mapType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mapType")))`. Validate if non-empty (`"arena"` or `"theatre"`), then pass to `db.ListUniversalMaps(mapType)`.
  - `POST /api/maps`: Normalize `req.MapType` (default `"theatre"`, reject invalid values with `400 Bad Request`) before calling `db.SaveUniversalMap(req)`.

---

## Step 3: Frontend Map Service
**File:** `src/services/mapService.ts`
- **3.1** Export `export type MapType = 'arena' | 'theatre';`.
- **3.2** Add `mapType: MapType;` to `MapDefinition` and `SaveUniversalMapPayload`.
- **3.3** Update `fetchMaps(mapType?: MapType): Promise<MapDefinition[]>` to append `?mapType=${encodeURIComponent(mapType)}` when provided.

---

## Step 4: Universal Map Builder — Map Composer Updates

### 4.1 Presets & Types
**File:** `src/components/mapBuilder/composer/composerTypes.ts`
- **4.1.1** Rename/split `ARENA_PRESETS` into `THEATRE_PRESETS` (keeping the Tactical, Skirmish, and Full Battle Sector presets for Theatre maps).
- **4.1.2** Add `MapTypeMeta` metadata (`arena` vs `theatre` labels, accent colors, descriptions) for consistent badges across the composer UI.

### 4.2 New Map Modal
**File:** `src/components/mapBuilder/composer/NewMapModal.tsx`
- **4.2.1** Accept `spaArenaWidth: number` and `spaArenaHeight: number` props (hydrated from `GET /api/arena/sp/config` in `MapComposerView`).
- **4.2.2** Add a 2-tab / 2-card map type selector at the top: **Arena** (Space Pirates Casino & SPA) vs. **Theatre** (TDM & Sandbox).
- **4.2.3** When **Arena** is selected:
  - Hide custom width/height inputs and Theatre presets.
  - Display a single locked **Fixed SPA Viewport** card showing `${spaArenaWidth} ×${spaArenaHeight}` with a **Create Arena Map** action calling `onCreateMap('arena', spaArenaWidth, spaArenaHeight, 'New Arena')`.
- **4.2.4** When **Theatre** is selected:
  - Show `THEATRE_PRESETS` cards and the custom width/height strip calling `onCreateMap('theatre', w, h, name)`.

### 4.3 Map Composer State & Orchestration
**File:** `src/components/mapBuilder/composer/MapComposerView.tsx`
- **4.3.1** Fetch `fetchSPAConfig()` on mount to read the authoritative `spaArenaWidth` and `spaArenaHeight` (with safe fallback if unavailable).
- **4.3.2** Add `const [mapType, setMapType] = useState<MapType>('theatre');`.
- **4.3.3** Update `handleCreateNewMap(type, width, height, defaultName)` to set `mapType` and lock dimensions to `spaArenaWidth × spaArenaHeight` when `type === 'arena'`.
- **4.3.4** Update `loadMapIntoEditor` to hydrate `setMapType(detail.mapType || 'theatre')`.
- **4.3.5** Update `handleSaveMap` to include `mapType` in `saveUniversalMap(...)`.
- **4.3.6** Pass `mapType`, `spaArenaWidth`, and `spaArenaHeight` down to `MapComposerCanvas`, `MapPropertiesModal`, `NewMapModal`, and `MapLibraryModal`.

### 4.4 Map Properties Modal
**File:** `src/components/mapBuilder/composer/MapPropertiesModal.tsx`
- **4.4.1** Display the active map type badge (`ARENA` in amber/emerald vs. `THEATRE` in cyan).
- **4.4.2** When `mapType === 'arena'`:
  - Replace editable Width/Height inputs and preset buttons with a read-only **Fixed SPA Viewport** readout (`${arenaW} ×${arenaH} px · Locked to SPA Ruleset`).
- **4.4.3** When `mapType === 'theatre'`:
  - Keep editable Width/Height inputs and `THEATRE_PRESETS` quick-select buttons.

### 4.5 Saved Maps Library Modal
**File:** `src/components/mapBuilder/composer/MapLibraryModal.tsx`
- **4.5.1** Add `All | Arena | Theatre` filter pills in the header/filter bar with live counts.
- **4.5.2** Render an `ARENA` or `THEATRE` badge on every saved map card.

### 4.6 Map Composer Canvas
**File:** `src/components/mapBuilder/composer/MapComposerCanvas.tsx`
- **4.6.1** Show the `ARENA` / `THEATRE` badge next to the map name in the top toolbar.
- **4.6.2** When `mapType === 'arena'`, render subtle 4-corner base/bay safe-zone guides on the canvas (matching the 4 SPA/Casino corner seats) so map authors avoid placing solid obstacles over spawn bays.

---

## Step 5: Game Mode Map Picker Filtering (TDM & Sandbox)
**File:** `src/components/common/MapPickerModal.tsx`
- **5.1** Update `loadMaps()` to call `fetchMaps('theatre')` so **20v20 Team Deathmatch** and **Unit Testing Sandbox** only display **Theatre** maps.
- **5.2** Update empty-state copy to mention creating a **Theatre** map in the Universal Map Builder.

---

## Step 6: Verification Checklist
- [ ] Run migration `015_map_types_arena_theatre.sql` against local PostgreSQL `spacetactics` DB.
- [ ] Backend build & tests: `cd backend && go test ./... && go build ./cmd/server`
- [ ] Frontend typecheck & build: `npx tsc --noEmit && npm run build`
- [ ] Manual UI check:
  - Create & save an **Arena** map -> verify dimensions are locked to SPA viewport and cannot be edited in Map Properties.
  - Create & save a **Theatre** map -> verify presets + custom dimensions work.
  - Verify `MapLibraryModal` filters `All / Arena / Theatre`.
  - Verify TDM & Sandbox `MapPickerModal` only lists **Theatre** maps.

---

## Next Phase (Deferred Until Map Builder Split Is Complete)
- Wire **Arena** map selection & `map_env_placements` loading into **Space Pirate's Arena** (`ArenaLobbyView.tsx`, `backend/internal/game/spacePiratesArena/`) and **Space Pirates Casino** (`SpacePiratesAdminCard.tsx`, `backend/internal/game/spacePirates/`).
