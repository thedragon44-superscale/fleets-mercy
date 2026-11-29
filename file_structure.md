# Project File Structure (`space-tactics-ui`)

> **Totals:** 78 directories, 561 files

## Top-Level Overview

| Path | Description |
| :--- | :--- |
| `assets_masters/` | Master high-resolution unit sprite PNGs (19 files) |
| `backend/` | Go server, REST/WebSocket APIs, game engines, FlatBuffers Go bindings, and SQL migrations |
| `game-mechanics/` | Design specs, lore, environment docs, unit configs, and stat variable references |
| `public/` | Static public assets (music tracks, audio credits, SVGs) |
| `schemas/` | FlatBuffers `.fbs` schema definitions |
| `scripts/` | Python asset pipeline utilities (normal map generation & sprite optimization) |
| `src/` | React + TypeScript frontend, renderers, hooks, services, and FlatBuffers TS bindings |
| `src-tauri/` | Tauri desktop shell (Rust source, capabilities, schemas, icons) |
| `update-roadmaps/` | Feature roadmaps, bug logs, and architecture migration plans |
| `.vscode/` | Workspace editor recommendations |

---

## Root Files

- `.env.example`
- `.env.local`
- `.gitignore`
- `file_structure.md`
- `GEMINI.md`
- `gemini_cli_guide.md`
- `index.html`
- `package.json`
- `package-lock.json`
- `postcss.config.js`
- `README.md`
- `tailwind.config.js`
- `tsconfig.json`
- `tsconfig.node.json`
- `vite.config.ts`
- `.vscode/extensions.json`

---

## `backend/`

```text
backend/
├── backendArchitecture.md
├── dbArchitecture.md
├── .env
├── .env.example
├── go.mod
├── go.sum
├── server
├── unit_templates.md
├── cmd/
│   ├── dump_db/
│   │   ├── db_dump_output.sql
│   │   └── main.go
│   └── server/
│       └── main.go
├── internal/
│   ├── api/
│   │   ├── basic_match_handlers.go
│   │   ├── casino_handlers.go
│   │   ├── env_handlers.go
│   │   └── handlers.go
│   ├── auth/
│   │   ├── token.go
│   │   └── token_test.go
│   ├── db/
│   │   ├── basic_match_db.go
│   │   ├── casino_db.go
│   │   ├── env_db.go
│   │   ├── env.go
│   │   ├── postgres.go
│   │   └── spa_db.go
│   ├── game/
│   │   ├── ai_behaviors.go
│   │   ├── ballistics.go
│   │   ├── collisions.go
│   │   ├── env_codec.go
│   │   ├── logistics.go
│   │   ├── movement.go
│   │   ├── movement_test.go
│   │   ├── physics.go
│   │   ├── radar.go
│   │   ├── room.go
│   │   ├── ws_client.go
│   │   ├── ws_client_test.go
│   │   ├── ai/
│   │   │   ├── ai_test.go
│   │   │   ├── doctrines.go
│   │   │   ├── orchestrator.go
│   │   │   ├── steering.go
│   │   │   ├── targeting.go
│   │   │   └── types.go
│   │   ├── basicMatch/
│   │   │   ├── ai_commander.go
│   │   │   ├── bays.go
│   │   │   ├── bays_test.go
│   │   │   ├── codec.go
│   │   │   ├── collisions_test.go
│   │   │   ├── economy_test.go
│   │   │   ├── economy_wreckage.go
│   │   │   ├── payloads.go
│   │   │   ├── room.go
│   │   │   ├── special_abilities.go
│   │   │   ├── special_abilities_test.go
│   │   │   ├── types.go
│   │   │   ├── umbrella.go
│   │   │   └── umbrella_test.go
│   │   ├── envphysics/
│   │   │   ├── physics.go
│   │   │   ├── types.go
│   │   │   └── world.go
│   │   ├── spacePirates/
│   │   │   ├── sp_ai.go
│   │   │   ├── sp_ballistics_test.go
│   │   │   ├── sp_codec.go
│   │   │   ├── sp_env_physics.go
│   │   │   ├── sp_room.go
│   │   │   ├── sp_types.go
│   │   │   └── sp_world.go
│   │   ├── spacePiratesArena/
│   │   │   ├── spa_ai_commander.go
│   │   │   ├── spa_ai.go
│   │   │   ├── spa_codec.go
│   │   │   ├── spa_env_physics.go
│   │   │   ├── spa_room.go
│   │   │   ├── spa_room_test.go
│   │   │   ├── spa_test_helpers_test.go
│   │   │   ├── spa_types.go
│   │   │   └── spa_world.go
│   │   └── teamDeathMatch/
│   │       ├── tdm_room.go
│   │       ├── tdm_rules.go
│   │       ├── tdm_spawner.go
│   │       └── tdm_visibility.go
│   ├── generated/
│   │   ├── BasicMatch/
│   │   │   ├── BMBeam.go, BMClientCommand.go, BMCryoCloud.go, BMDockedShip.go
│   │   │   ├── BMEnvComponent.go, BMEnvObject.go, BMEventLog.go, BMProjectile.go
│   │   │   ├── BMResourceNode.go, BMServerState.go, BMUnit.go, BMVortexMine.go
│   │   │   ├── BMWormhole.go, BMWreckField.go, ClientCommandType.go
│   │   │   ├── EnvComponentKind.go, EnvObjectType.go, Hull.go, ResourceStock.go
│   │   │   └── ResourceType.go, Shields.go, Vec2.go, VisibilityLevel.go
│   │   ├── SpacePirates/
│   │   │   ├── ClientActionType.go, EnvComponentKind.go, EnvObjectType.go, Hull.go
│   │   │   ├── ResourceType.go, Shields.go, SPAsteroidNode.go, SPClientAction.go
│   │   │   ├── SPCryoCloud.go, SPEnvComponent.go, SPEnvObject.go, SPPayoutEvent.go
│   │   │   └── SPProjectile.go, SPSeatState.go, SPServerState.go, SPUnit.go, Vec2.go
│   │   ├── SpacePiratesArena/
│   │   │   ├── AIDifficulty.go, ArenaEventKind.go, ClientActionType.go
│   │   │   ├── EliminationReason.go, EnvComponentKind.go, EnvObjectType.go, Hull.go
│   │   │   ├── MatchPhase.go, ResourceType.go, SeatKind.go, Shields.go
│   │   │   ├── SPAArenaEvent.go, SPACargoDrop.go, SPAClientAction.go, SPACryoCloud.go
│   │   │   ├── SPAEnvComponent.go, SPAEnvObject.go, SPAProjectile.go, SPASeatState.go
│   │   │   └── SPAServerState.go, SPAUnit.go, Vec2.go, WinReason.go
│   │   └── SpaceTactics/
│   │       ├── BehaviorConfigUpdate.go, ClientInput.go, EnvComponent.go
│   │       ├── EnvComponentKind.go, EnvObject.go, EnvObjectType.go, FleetUnit.go
│   │       ├── Hull.go, Projectile.go, SandboxCountPair.go, SandboxTimeControl.go
│   │       ├── ServerState.go, Shields.go, UnitConfigUpdate.go
│   │       └── UnitGroupingPayload.go, Vector2D.go
│   └── models/
│       ├── basic_match_structs.go
│       ├── casino_structs.go
│       ├── env_structs.go
│       ├── spa.go
│       └── structs.go
└── migrations/
    ├── 001_casino_and_space_pirates.sql
    ├── 002_universal_env_blueprints.sql
    ├── 003_universal_maps_and_sp_pool.sql
    ├── 004_normalize_unit_movement_baselines.sql
    ├── 005_add_thruster_control_stats.sql
    ├── 006_space_pirates_admin_config.sql
    ├── 007_sp_unit_ai_behavior.sql
    ├── 008_basic_match_and_core_ai.sql
    ├── 009_sp_unit_configs_decouple_baselines.sql
    ├── 010_sp_wager_boss_meter.sql
    ├── 011_sp_probabilistic_rtp.sql
    ├── 012_sp_gambling_roster_rebalance.sql
    ├── 013_sp_widescreen_arena.sql
    └── 014_space_pirates_arena.sql
```

---

## `src/`

```text
src/
├── App.css
├── App.tsx
├── config.ts
├── frontendArchitecture.md
├── main.tsx
├── vite-env.d.ts
├── assets/
│   ├── asset-gen.txt
│   ├── dragon_logo.png
│   ├── [19 unit sprites: aegis, assault, cryo, flagship, grav, ion, lancer, mining, phantom, plasma, recon, specter, supply, torpedo, turret, viper, vortex, wall, warp].png
│   └── normals/
│       └── [19 normal maps: <unit>_n.png]
├── audio/
│   └── spacePiratesAudio.ts
├── components/
│   ├── basicMatch/
│   │   ├── BasicMatchLoadoutSelect.tsx
│   │   └── BasicMatchViewport.tsx
│   ├── casino/
│   │   ├── CasinoLobby.tsx
│   │   ├── SpawnPoolManagerPanel.tsx
│   │   ├── WalletLedgerPanel.tsx
│   │   ├── admin/
│   │   │   ├── CasinoAdminDashboard.tsx
│   │   │   ├── SpacePiratesAdminCard.tsx
│   │   │   ├── SpacePiratesAnalyticsPanel.tsx
│   │   │   ├── SpacePiratesSquadsEditor.tsx
│   │   │   └── SpacePiratesUnitsEditor.tsx
│   │   └── spacePirates/
│   │       ├── DeployControlDeck.tsx
│   │       ├── SpacePiratesRulesModal.tsx
│   │       ├── SpacePiratesTableView.tsx
│   │       ├── SpacePiratesViewport.tsx
│   │       └── TableSeatsHUD.tsx
│   ├── common/
│   │   ├── FloatingWindow.tsx
│   │   ├── GlassSelect.tsx
│   │   ├── LoadingIndicator.tsx
│   │   ├── MapPickerModal.tsx
│   │   ├── MenuHeader.tsx
│   │   ├── MenuSpaceBackdrop.tsx
│   │   ├── radarRenderer.ts
│   │   ├── TacticalIcons.tsx
│   │   ├── TacticalRadar.tsx
│   │   ├── TacticalSelect.tsx
│   │   └── VariableInfoModal.tsx
│   ├── garage/
│   │   └── GarageDashboard.tsx
│   ├── mapBuilder/
│   │   ├── UniversalMapBuilder.tsx
│   │   ├── blueprints/
│   │   │   ├── BlueprintCanvas.tsx
│   │   │   ├── BlueprintLibraryModal.tsx
│   │   │   ├── BlueprintStudioView.tsx
│   │   │   ├── componentMeta.ts
│   │   │   ├── ComponentsModal.tsx
│   │   │   ├── MapObjectPropertiesModal.tsx
│   │   │   └── NewBlueprintModal.tsx
│   │   └── composer/
│   │       ├── composerTypes.ts
│   │       ├── MapComposerCanvas.tsx
│   │       ├── MapComposerView.tsx
│   │       ├── MapLibraryModal.tsx
│   │       ├── MapObjectsModal.tsx
│   │       ├── MapPropertiesModal.tsx
│   │       └── NewMapModal.tsx
│   ├── sandbox/
│   │   ├── constants.ts
│   │   ├── PracticeViewport.tsx
│   │   ├── SandboxCommandMenu.tsx
│   │   ├── modals/
│   │   │   ├── DockingModal.tsx
│   │   │   └── PilotSwitcherModal.tsx
│   │   └── UnitConfig/
│   │       ├── index.ts
│   │       ├── types.ts
│   │       ├── UnitConfigContainer.tsx
│   │       ├── UnitConfigHeader.tsx
│   │       ├── UnitConfigTabs.tsx
│   │       ├── common/
│   │       │   ├── ConfigCheckboxRow.tsx
│   │       │   ├── ConfigRow.tsx
│   │       │   └── ConfigSliderCard.tsx
│   │       └── tabs/
│   │           ├── AiSensorTab.tsx
│   │           ├── CombatTab.tsx
│   │           ├── LogisticsTab.tsx
│   │           ├── MovementTab.tsx
│   │           └── VitalsTab.tsx
│   ├── system/
│   │   ├── DeveloperSettingsDashboard.tsx
│   │   ├── LoginScreen.tsx
│   │   └── MainMenu.tsx
│   ├── teamDeathMatch/
│   │   ├── tdmViewport.tsx
│   │   └── unitSelection.tsx
│   └── viewport/
│       ├── CanvasToolBar.tsx
│       └── ViewportTopBar.tsx
├── config/
│   └── settingsStore.ts
├── constants/
│   └── variableDocs.ts
├── generated/
│   ├── basic_match_generated.ts
│   ├── game_state_generated.ts
│   ├── space_pirates_arena_generated.ts
│   ├── space_pirates_generated.ts
│   ├── basic-match/ (23 generated TS files)
│   ├── space-pirates/ (17 generated TS files)
│   ├── space-pirates-arena/ (23 generated TS files)
│   └── space-tactics/ (16 generated TS files)
├── hooks/
│   ├── useFlightControls.ts
│   ├── useGameSockets.ts
│   ├── useSpacePiratesSocket.ts
│   └── useUnitTemplates.ts
├── parsers/
│   ├── binaryCodec.ts
│   └── spacePiratesCodec.ts
├── renderer/
│   ├── canvas2dRenderer.ts
│   ├── createRenderer.ts
│   ├── interpolation.ts
│   ├── pixiEnvRenderer.ts
│   ├── pixiSprites.ts
│   ├── spaceBackdrop.ts
│   ├── spriteRegistry.ts
│   ├── vectorAssets.ts
│   ├── vfxEngine.ts
│   ├── vfxSprites.ts
│   ├── viewportCamera.ts
│   ├── viewportRenderer.ts
│   └── webgl2/
│       ├── glUtils.ts
│       ├── postProcess.ts
│       ├── shaders.ts
│       └── webgl2Renderer.ts
├── services/
│   ├── clusterService.ts
│   ├── envService.ts
│   ├── gameSocketService.ts
│   ├── mapService.ts
│   └── walletService.ts
├── types/
│   └── unitConfig.ts
└── utils/
    ├── envRenderer.ts
    └── groupingColors.ts
```

---

## `src-tauri/`

```text
src-tauri/
├── build.rs
├── Cargo.lock
├── Cargo.toml
├── .gitignore
├── tauri.conf.json
├── capabilities/
│   └── default.json
├── gen/
│   └── schemas/
│       ├── acl-manifests.json
│       ├── capabilities.json
│       ├── desktop-schema.json
│       └── linux-schema.json
├── icons/
│   └── [18 platform icon assets: .png, .icns, .ico]
└── src/
    ├── lib.rs
    └── main.rs
```

---

## `schemas/` & `scripts/`

```text
schemas/
├── basic_match.fbs
├── game_state.fbs
├── space_pirates_arena.fbs
└── space_pirates.fbs

scripts/
├── generate_normal_maps.py
└── optimize_sprites.py
```

---

## `assets_masters/` & `public/`

```text
assets_masters/
└── [19 master sprites: aegis, assault, cryo, flagship, grav, ion, lancer, mining, phantom, plasma, recon, specter, supply, torpedo, turret, viper, vortex, wall, warp].png

public/
├── tauri.svg
├── vite.svg
└── audio/
    ├── CREDITS.md
    └── music/
        ├── boss-theme.mp3
        ├── boss-theme.ogg
        ├── pit-theme.mp3
        └── pit-theme.ogg
```

---

## `game-mechanics/`

```text
game-mechanics/
├── formations.md
├── lore.md
├── mechanicsArchitecture.md
├── radar.md
├── unitConfigTree.md
├── unit-stat-variables.md
├── enviornment/
│   ├── 01-major-worlds-terrestrial-crusts.md
│   ├── 02-drifting-mineral-planetoids.md
│   ├── 03-gas-giant-atmospheres.md
│   ├── 04-deep-nebula-plasma.md
│   ├── 05-spatial-singularity-rifts.md
│   ├── 06-moons-satellites.md
│   ├── 07-dense-asteroid-belts.md
│   ├── 09-comets.md
│   └── environmentsMaster.md
├── resource-enonomy/
│   ├── resource-list.md
│   └── wreckage.md
├── unit-config/
│   ├── MASTER-UNIT-CONFIG.md
│   └── [21 unit config docs: aegis_repair, aegis_wall, assault_gunship, battalion_command_ship, command_escort, cryo_flak, flagship, grav_extractor, gun_emplacement, ion_interceptor, lancer_corvette, mining_barge, phantom_transport, plasma_skimmer, recon_probe, specter_jammer, supply_tender, torpedo_bomber, viper_interceptor, vortex_minelayer, warp_frigate].md
└── unit-specs/
    ├── MASTER_UNIT_BEHAVIORS.md
    ├── unit-list.md
    ├── units-by-weight.md
    └── [21 unit spec docs: aegis-repair, aegis-wall, assault-gunship, battalion-command, command-escort, cryo-flak, flagship, grav-extractor, gun-emplacement, ion-disabler, lancer-corvette, mining-barge, phantom, plasma-skimmer, recon, specter-jammer, supply-tender, torpedo-bomber, viper, vortex-minelayer, warp-frigate].md
```

---

## `update-roadmaps/`

- `ai_behaviors.md`
- `ai_behaviors_02.md`
- `backend_bugs.md`
- `ballistics_ammo.md`
- `basic_match_design.md`
- `component_restructure.md`
- `downstream-payloads.md`
- `downstream_payloads_02.md`
- `economy.md`
- `frontend_upgrades.md`
- `map_builder.md`
- `map_builder (copy).md`
- `map-objects.md`
- `payload_upgrade_roadmap.md`
- `space_pirates_design.md`
- `type_error_fixes.md`
- `UI_updates.md`
