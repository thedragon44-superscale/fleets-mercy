~/Documents/space-tactics-ui$ tree -L 4 -I 'node_modules|dist|target|.git'
.
├── assets_masters
│   ├── aegis.png
│   ├── assault.png
│   ├── cryo.png
│   ├── flagship.png
│   ├── grav.png
│   ├── ion.png
│   ├── lancer.png
│   ├── mining.png
│   ├── phantom.png
│   ├── plasma.png
│   ├── recon.png
│   ├── specter.png
│   ├── supply.png
│   ├── torpedo.png
│   ├── turret.png
│   ├── viper.png
│   ├── vortex.png
│   ├── wall.png
│   └── warp.png
├── backend
│   ├── backendArchitecture.md
│   ├── cmd
│   │   ├── dump_db
│   │   │   ├── db_dump_output.sql
│   │   │   └── main.go
│   │   └── server
│   │       └── main.go
│   ├── dbArchitecture.md
│   ├── go.mod
│   ├── go.sum
│   ├── internal
│   │   ├── api
│   │   │   ├── basic_match_handlers.go
│   │   │   ├── casino_handlers.go
│   │   │   ├── env_handlers.go
│   │   │   ├── handlers.go
│   │   │   ├── lore_ai_handlers.go
│   │   │   └── spa_handlers.go
│   │   ├── auth
│   │   │   ├── token.go
│   │   │   └── token_test.go
│   │   ├── db
│   │   │   ├── basic_match_db.go
│   │   │   ├── casino_db.go
│   │   │   ├── env_db.go
│   │   │   ├── env.go
│   │   │   ├── lore_ai_db.go
│   │   │   ├── postgres.go
│   │   │   └── spa_db.go
│   │   ├── game
│   │   │   ├── ai
│   │   │   ├── ai_behaviors.go
│   │   │   ├── ballistics.go
│   │   │   ├── collisions.go
│   │   │   ├── env_codec.go
│   │   │   ├── envphysics
│   │   │   ├── logistics.go
│   │   │   ├── movement.go
│   │   │   ├── movement_test.go
│   │   │   ├── physics.go
│   │   │   ├── radar.go
│   │   │   ├── room.go
│   │   │   ├── spacePirates
│   │   │   ├── spacePiratesArena
│   │   │   ├── teamDeathMatch
│   │   │   ├── ws_client.go
│   │   │   └── ws_client_test.go
│   │   ├── generated
│   │   │   ├── SpacePirates
│   │   │   ├── SpacePiratesArena
│   │   │   └── SpaceTactics
│   │   └── models
│   │       ├── basic_match_structs.go
│   │       ├── casino_structs.go
│   │       ├── env_structs.go
│   │       ├── lore_ai.go
│   │       ├── spa.go
│   │       └── structs.go
│   ├── migrations
│   │   ├── 001_casino_and_space_pirates.sql
│   │   ├── 002_universal_env_blueprints.sql
│   │   ├── 003_universal_maps_and_sp_pool.sql
│   │   ├── 004_normalize_unit_movement_baselines.sql
│   │   ├── 005_add_thruster_control_stats.sql
│   │   ├── 006_space_pirates_admin_config.sql
│   │   ├── 007_sp_unit_ai_behavior.sql
│   │   ├── 008_basic_match_and_core_ai.sql
│   │   ├── 009_sp_unit_configs_decouple_baselines.sql
│   │   ├── 010_sp_wager_boss_meter.sql
│   │   ├── 011_sp_probabilistic_rtp.sql
│   │   ├── 012_sp_gambling_roster_rebalance.sql
│   │   ├── 013_sp_widescreen_arena.sql
│   │   ├── 014_space_pirates_arena.sql
│   │   ├── 015_map_types_arena_theatre.sql
│   │   └── 016_spa_beta_conditions_maps_lore_ai.sql
│   ├── server
│   └── unit_templates.md
├── Beta_Release_Roadmap.md
├── file_structure.md
├── game-mechanics
│   ├── enviornment
│   │   ├── 01-major-worlds-terrestrial-crusts.md
│   │   ├── 02-drifting-mineral-planetoids.md
│   │   ├── 03-gas-giant-atmospheres.md
│   │   ├── 04-deep-nebula-plasma.md
│   │   ├── 05-spatial-singularity-rifts.md
│   │   ├── 06-moons-satellites.md
│   │   ├── 07-dense-asteroid-belts.md
│   │   ├── 09-comets.md
│   │   └── environmentsMaster.md
│   ├── formations.md
│   ├── lore.md
│   ├── mechanicsArchitecture.md
│   ├── radar.md
│   ├── resource-enonomy
│   │   ├── resource-list.md
│   │   └── wreckage.md
│   ├── unit-config
│   │   ├── aegis_repair.md
│   │   ├── aegis_wall.md
│   │   ├── assault_gunship.md
│   │   ├── battalion_command_ship.md
│   │   ├── command_escort.md
│   │   ├── cryo_flak.md
│   │   ├── flagship.md
│   │   ├── grav_extractor.md
│   │   ├── gun_emplacement.md
│   │   ├── ion_interceptor.md
│   │   ├── lancer_corvette.md
│   │   ├── MASTER-UNIT-CONFIG.md
│   │   ├── mining_barge.md
│   │   ├── phantom_transport.md
│   │   ├── plasma_skimmer.md
│   │   ├── recon_probe.md
│   │   ├── specter_jammer.md
│   │   ├── supply_tender.md
│   │   ├── torpedo_bomber.md
│   │   ├── viper_interceptor.md
│   │   ├── vortex_minelayer.md
│   │   └── warp_frigate.md
│   ├── unitConfigTree.md
│   ├── unit-specs
│   │   ├── aegis-repair.md
│   │   ├── aegis-wall.md
│   │   ├── assault-gunship.md
│   │   ├── battalion-command.md
│   │   ├── command-escort.md
│   │   ├── cryo-flak.md
│   │   ├── flagship.md
│   │   ├── grav-extractor.md
│   │   ├── gun-emplacement.md
│   │   ├── ion-disabler.md
│   │   ├── lancer-corvette.md
│   │   ├── MASTER_UNIT_BEHAVIORS.md
│   │   ├── mining-barge.md
│   │   ├── phantom.md
│   │   ├── plasma-skimmer.md
│   │   ├── recon.md
│   │   ├── specter-jammer.md
│   │   ├── supply-tender.md
│   │   ├── torpedo-bomber.md
│   │   ├── unit-list.md
│   │   ├── units-by-weight.md
│   │   ├── viper.md
│   │   ├── vortex-minelayer.md
│   │   └── warp-frigate.md
│   └── unit-stat-variables.md
├── gemini_cli_guide.md
├── GEMINI.md
├── index.html
├── package.json
├── package-lock.json
├── postcss.config.js
├── public
│   ├── audio
│   │   ├── CREDITS.md
│   │   └── music
│   │       ├── boss-theme.mp3
│   │       ├── boss-theme.ogg
│   │       ├── pit-theme.mp3
│   │       └── pit-theme.ogg
│   ├── tauri.svg
│   └── vite.svg
├── README.md
├── schemas
│   ├── game_state.fbs
│   ├── space_pirates_arena.fbs
│   └── space_pirates.fbs
├── scripts
│   ├── generate_normal_maps.py
│   └── optimize_sprites.py
├── src
│   ├── App.css
│   ├── App.tsx
│   ├── assets
│   │   ├── aegis.png
│   │   ├── assault.png
│   │   ├── asset-gen.txt
│   │   ├── cryo.png
│   │   ├── dragon_logo.png
│   │   ├── flagship.png
│   │   ├── grav.png
│   │   ├── ion.png
│   │   ├── lancer.png
│   │   ├── mining.png
│   │   ├── normals
│   │   │   ├── aegis_n.png
│   │   │   ├── assault_n.png
│   │   │   ├── cryo_n.png
│   │   │   ├── flagship_n.png
│   │   │   ├── grav_n.png
│   │   │   ├── ion_n.png
│   │   │   ├── lancer_n.png
│   │   │   ├── mining_n.png
│   │   │   ├── phantom_n.png
│   │   │   ├── plasma_n.png
│   │   │   ├── recon_n.png
│   │   │   ├── specter_n.png
│   │   │   ├── supply_n.png
│   │   │   ├── torpedo_n.png
│   │   │   ├── turret_n.png
│   │   │   ├── viper_n.png
│   │   │   ├── vortex_n.png
│   │   │   ├── wall_n.png
│   │   │   └── warp_n.png
│   │   ├── phantom.png
│   │   ├── plasma.png
│   │   ├── recon.png
│   │   ├── specter.png
│   │   ├── supply.png
│   │   ├── torpedo.png
│   │   ├── turret.png
│   │   ├── viper.png
│   │   ├── vortex.png
│   │   ├── wall.png
│   │   └── warp.png
│   ├── audio
│   │   └── spacePiratesAudio.ts
│   ├── components
│   │   ├── casino
│   │   │   ├── admin
│   │   │   ├── CasinoLobby.tsx
│   │   │   ├── spacePirates
│   │   │   ├── SpawnPoolManagerPanel.tsx
│   │   │   └── WalletLedgerPanel.tsx
│   │   ├── common
│   │   │   ├── FloatingWindow.tsx
│   │   │   ├── GlassSelect.tsx
│   │   │   ├── LoadingIndicator.tsx
│   │   │   ├── MapPickerModal.tsx
│   │   │   ├── MenuHeader.tsx
│   │   │   ├── MenuSpaceBackdrop.tsx
│   │   │   ├── radarRenderer.ts
│   │   │   ├── TacticalIcons.tsx
│   │   │   ├── TacticalRadar.tsx
│   │   │   ├── TacticalSelect.tsx
│   │   │   └── VariableInfoModal.tsx
│   │   ├── garage
│   │   │   └── GarageDashboard.tsx
│   │   ├── mapBuilder
│   │   │   ├── blueprints
│   │   │   ├── composer
│   │   │   └── UniversalMapBuilder.tsx
│   │   ├── sandbox
│   │   │   ├── constants.ts
│   │   │   ├── modals
│   │   │   ├── PracticeViewport.tsx
│   │   │   ├── SandboxCommandMenu.tsx
│   │   │   └── UnitConfig
│   │   ├── spacePiratesArena
│   │   │   ├── ArenaDeployDeck.tsx
│   │   │   ├── ArenaDockingCard.tsx
│   │   │   ├── ArenaGarageView.tsx
│   │   │   ├── ArenaLobbyView.tsx
│   │   │   ├── ArenaSeatsHUD.tsx
│   │   │   ├── ArenaViewport.tsx
│   │   │   └── SpacePiratesArenaView.tsx
│   │   ├── system
│   │   │   ├── DeveloperSettingsDashboard.tsx
│   │   │   ├── LoginScreen.tsx
│   │   │   └── MainMenu.tsx
│   │   ├── teamDeathMatch
│   │   │   ├── tdmViewport.tsx
│   │   │   └── unitSelection.tsx
│   │   └── viewport
│   │       ├── CanvasToolBar.tsx
│   │       └── ViewportTopBar.tsx
│   ├── config
│   │   └── settingsStore.ts
│   ├── config.ts
│   ├── constants
│   │   └── variableDocs.ts
│   ├── frontendArchitecture.md
│   ├── generated
│   │   ├── game_state_generated.ts
│   │   ├── space-pirates
│   │   │   ├── client-action-type.ts
│   │   │   ├── env-component-kind.ts
│   │   │   ├── env-object-type.ts
│   │   │   ├── hull.ts
│   │   │   ├── resource-type.ts
│   │   │   ├── shields.ts
│   │   │   ├── spasteroid-node.ts
│   │   │   ├── spclient-action.ts
│   │   │   ├── spcryo-cloud.ts
│   │   │   ├── spenv-component.ts
│   │   │   ├── spenv-object.ts
│   │   │   ├── sppayout-event.ts
│   │   │   ├── spprojectile.ts
│   │   │   ├── spseat-state.ts
│   │   │   ├── spserver-state.ts
│   │   │   ├── spunit.ts
│   │   │   └── vec2.ts
│   │   ├── space-pirates-arena
│   │   │   ├── aidifficulty.ts
│   │   │   ├── arena-event-kind.ts
│   │   │   ├── client-action-type.ts
│   │   │   ├── elimination-reason.ts
│   │   │   ├── env-component-kind.ts
│   │   │   ├── env-object-type.ts
│   │   │   ├── hull.ts
│   │   │   ├── match-phase.ts
│   │   │   ├── resource-type.ts
│   │   │   ├── seat-kind.ts
│   │   │   ├── shields.ts
│   │   │   ├── spaarena-event.ts
│   │   │   ├── spacargo-drop.ts
│   │   │   ├── spaclient-action.ts
│   │   │   ├── spacryo-cloud.ts
│   │   │   ├── spaenv-component.ts
│   │   │   ├── spaenv-object.ts
│   │   │   ├── spaprojectile.ts
│   │   │   ├── spaseat-state.ts
│   │   │   ├── spaserver-state.ts
│   │   │   ├── spaunit.ts
│   │   │   ├── vec2.ts
│   │   │   └── win-reason.ts
│   │   ├── space_pirates_arena_generated.ts
│   │   ├── space_pirates_generated.ts
│   │   └── space-tactics
│   │       ├── behavior-config-update.ts
│   │       ├── client-input.ts
│   │       ├── env-component-kind.ts
│   │       ├── env-component.ts
│   │       ├── env-object.ts
│   │       ├── env-object-type.ts
│   │       ├── fleet-unit.ts
│   │       ├── hull.ts
│   │       ├── projectile.ts
│   │       ├── sandbox-count-pair.ts
│   │       ├── sandbox-time-control.ts
│   │       ├── server-state.ts
│   │       ├── shields.ts
│   │       ├── unit-config-update.ts
│   │       ├── unit-grouping-payload.ts
│   │       └── vector2d.ts
│   ├── hooks
│   │   ├── useFlightControls.ts
│   │   ├── useGameSockets.ts
│   │   ├── useSpacePiratesArenaSocket.ts
│   │   ├── useSpacePiratesSocket.ts
│   │   └── useUnitTemplates.ts
│   ├── main.tsx
│   ├── parsers
│   │   ├── binaryCodec.ts
│   │   ├── spacePiratesArenaCodec.ts
│   │   └── spacePiratesCodec.ts
│   ├── renderer
│   │   ├── canvas2dRenderer.ts
│   │   ├── createRenderer.ts
│   │   ├── interpolation.ts
│   │   ├── pixiEnvRenderer.ts
│   │   ├── pixiSprites.ts
│   │   ├── spaceBackdrop.ts
│   │   ├── spriteRegistry.ts
│   │   ├── vectorAssets.ts
│   │   ├── vfxEngine.ts
│   │   ├── vfxSprites.ts
│   │   ├── viewportCamera.ts
│   │   ├── viewportRenderer.ts
│   │   └── webgl2
│   │       ├── glUtils.ts
│   │       ├── postProcess.ts
│   │       ├── shaders.ts
│   │       └── webgl2Renderer.ts
│   ├── services
│   │   ├── clusterService.ts
│   │   ├── envService.ts
│   │   ├── gameSocketService.ts
│   │   ├── mapService.ts
│   │   ├── spaService.ts
│   │   └── walletService.ts
│   ├── types
│   │   └── unitConfig.ts
│   ├── utils
│   │   ├── envRenderer.ts
│   │   └── groupingColors.ts
│   └── vite-env.d.ts
├── src-tauri
│   ├── build.rs
│   ├── capabilities
│   │   └── default.json
│   ├── Cargo.lock
│   ├── Cargo.toml
│   ├── gen
│   │   └── schemas
│   │       ├── acl-manifests.json
│   │       ├── capabilities.json
│   │       ├── desktop-schema.json
│   │       └── linux-schema.json
│   ├── icons
│   │   ├── 128x128@2x.png
│   │   ├── 128x128.png
│   │   ├── 32x32.png
│   │   ├── icon.icns
│   │   ├── icon.ico
│   │   ├── icon.png
│   │   ├── Square107x107Logo.png
│   │   ├── Square142x142Logo.png
│   │   ├── Square150x150Logo.png
│   │   ├── Square284x284Logo.png
│   │   ├── Square30x30Logo.png
│   │   ├── Square310x310Logo.png
│   │   ├── Square44x44Logo.png
│   │   ├── Square71x71Logo.png
│   │   ├── Square89x89Logo.png
│   │   └── StoreLogo.png
│   ├── src
│   │   ├── lib.rs
│   │   └── main.rs
│   └── tauri.conf.json
├── tailwind.config.js
├── tsconfig.json
├── tsconfig.node.json
├── update-roadmaps
│   ├── ai_behaviors_02.md
│   ├── ai_behaviors.md
│   ├── backend_bugs.md
│   ├── ballistics_ammo.md
│   ├── basic_match_design.md
│   ├── component_restructure.md
│   ├── downstream_payloads_02.md
│   ├── downstream-payloads.md
│   ├── economy.md
│   ├── frontend_upgrades.md
│   ├── Map_Builder02.md
│   ├── map_builder (copy).md
│   ├── map_builder.md
│   ├── map-objects.md
│   ├── payload_upgrade_roadmap.md
│   ├── SPA_admin.md
│   ├── space_pirates_design.md
│   ├── type_error_fixes.md
│   └── UI_updates.md
└── vite.config.ts

72 directories, 385 files
blacc@blacc-Inspiron-7570:~/Documents/space-tactics-ui$ 


