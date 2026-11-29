# Basic Match (100W PvP Model) & Mode-Configurable Core AI Design

> **Purpose:** Authoritative blueprint and phased implementation roadmap for the **100W Fleet-vs-Fleet Basic Match** game mode (architected to scale directly into **1v1 PvP**), built on a modular, **per-mode configurable Core AI, Weapon Payload, Squad/Battalion, Economy, Docking/Repair, and Wreckage engine**.
>
> **Isolation Guarantee:** Sandbox and 20v20 TDM (`backend/internal/game/teamDeathMatch/`) remain untouched. Finite ammo caps and mode-specific AI doctrines for Basic Match live in per-mode PostgreSQL tables (`mode_unit_ai_configs`, `game_mode_rulesets`, `mode_emergent_triggers`, `mode_fleet_presets`), inheriting universal hull/thruster/sensor baselines from `unit_templates`.

---

## 1. Core Design Pillars & Locked-In Rules

1. **100W Fleet vs. Fleet:**
   - Each faction deploys a free **Flagship (5W)** plus a **100W fleet** built in the **Garage Dashboard** (`player_loadouts`).
   - In Basic Match (vs. AI), the player pilots their Flagship directly while **every other unit is full AI** (both friendly squads/battalions and the enemy 100W fleet).
   - The enemy AI Commander randomly selects from **≥3 configurable 100W preset fleets** stored in PostgreSQL (`mode_fleet_presets`).
   - Built on a symmetric `factionA` / `factionB` seat model from Day 1 so **1v1 PvP** simply binds `factionB` to a second human WebSocket client.
2. **Per-Mode Configurable Core AI (No Autonomy Toggle):**
   - `unit_templates` holds universal physical/hardware specs across all modes.
   - Each game mode binds `(mode_key, unit_class)` to modular AI slots (`combat_doctrine`, `targeting_profile`, `retreat_policy`, `support_routine`), tunable ranges/thresholds, and optional weapon/ammo overrides.
   - Players pick each squad's **Default Formation**, **Default Doctrine**, **Leader**, **Buddy Links**, and **Battalion Stance** in the Garage Dashboard.
   - During combat, **emergent event-bus triggers and composition synergies** are always active (no autonomy toggle) and dynamically adapt/override default doctrines with priority ordering and hysteresis hold timers.
3. **Configurable Weapon / Payload Delivery & Finite Ammo:**
   - Every unit's weapon/ability delivery is configured via `weapon_payload_type` + `payload_config` (JSONB) in PostgreSQL (`kinetic_laser`, `kinetic_rotary`, `ion_pulse`, `railgun_slug`, `torpedo_explosive`, `cryo_flak_shell`, `graviton_mine`, `heavy_artillery`, `beam_raycast`, `sabotage_pulse`, `repair_nanite_beam`, `umbrella_shield_emitter`, `extraction_beam`, `resupply_tether`, `none`).
   - All finite-ammo units have a configurable `max_ammo` (which is also their **starting ammo** on spawn; `-1` = infinite). Basic Match sets finite ammo via `mode_unit_ai_configs.override_ammo_capacity` so TDM/Sandbox remain unaffected.
4. **Exclusive Aegis Wall Umbrella Shield:**
   - **Only `aegis_wall` (5W)** projects a physical front-facing umbrella energy barrier (`weapon_payload_type = 'umbrella_shield_emitter'`) that intercepts enemy projectiles, torpedoes, and beams in front of its hull to shelter allies positioned behind it (friendly outbound fire passes through).
   - All other units use personal hull/quadrant shields only.
5. **Docking Bays & Weight-Based Repair System:**
   - Retreating units physically **enter the carrier's Port Docking Bay** (leaving combat/physics space while repairing) and consume **Metal** over a repair duration determined strictly by **Weight Class** (all `2W` units share the exact same repair time):
     - Default Basic Match seeds: `1W = 4s`, `2W = 7s`, `3W = 11s`, `4W = 16s`, `5W = 22s`.
   - **Flagship Bay:** Unit transitions to `DOCKED_READY` and **stays in the bay until manually redeployed** by the player.
   - **Battalion Command Ship Bay:** Unit **automatically relaunches** from the Starboard Deployment Bay (staggered launch queue) back into its squad once repairs finish.
6. **5-Resource Economy, Logistics & Wreckage Salvage:**
   - Canonical **5 Macro-Resources**: `metal`, `ore`, `isotopes`, `plasma_gas`, `graviton_cores` (no 6th resource).
   - **Harvesters (`2W`):** `mining_barge` (`metal`, `ore`), `plasma_skimmer` (`isotopes`, `plasma_gas`; nebula-immune), `grav_extractor` (`graviton_cores`; singularity-interface). Require Recon telemetry to locate nodes in fog.
   - **Supply Tender (`2W`):** Exclusive wreckage salvager + mobile munitions synthesizer. Priority loop: *Critical Ammo/Repair Restock → Battlefield Wrecks (instant pre-made ammo crates + structural metal/ore) → Full Harvesters → Port Deposit*.
   - **Wreckage Fields:** Destroyed units drop structural metal/ore scaled by weight (`wreckage_profile`) plus any unspent finite ammo as pre-made crates. Units with volatile payloads (`torpedo_bomber`, `vortex_minelayer`) carry detonation risk on death.
7. **Fog of War & Radar Telemetry:**
   - 3 visibility states: `SHROUDED (0)`, `PINGED (1)` (extended radar/sensor bubbles — shows weight-class blips), `CLEAR (2)` (visual range — full hull/shield telemetry).
   - Environmental stealth zones (Nebula, Gas Giant Deep) halve visual range and block radar pings; `phantom_transport` and `specter_jammer`-cloaked allies are radar-immune until decloaked.

---

## 2. Core AI Matrix (All 21 Units — `'basic_match'` Defaults)

| Wt | `unit_class` | `weapon_payload_type` | `override_ammo_capacity` | `combat_doctrine` | `targeting_profile` | `retreat_policy` | `support_routine` |
| :-: | :--- | :--- | :-: | :--- | :--- | :--- | :--- |
| 1W | `viper_interceptor` | `kinetic_laser` | `-1` | `cut_the_pie` | `nearest_skirmish` | `fight_to_death` | `none` |
| 1W | `ion_interceptor` | `ion_pulse` | `-1` | `buddy_shadow_suppress` | `synced_highest_dps_ally` | `fight_to_death` | `none` |
| 1W | `recon_probe` | `none` | `0` | `recon_sweep_orbit` | `none` | `proximity_flee` | `recon_telemetry_anchor` |
| 1W | `phantom_transport` | `sabotage_pulse` | `-1` | `stealth_infiltrator` | `recon_hunter` | `fight_to_death` | `stealth_cloak` |
| 2W | `assault_gunship` | `kinetic_rotary` | `-1` | `hit_and_run_strafe` | `subsystem_and_logistics` | `shield_break_retreat` | `none` |
| 2W | `aegis_repair` | `repair_nanite_beam` | `-1` | `triage_meatshield_orbit` | `triage_priority` | `cache_depletion_fallback` | `field_repair_tether` |
| 2W | `mining_barge` | `extraction_beam` | `-1` | `harvester_extract_offload` | `resource_node_metal_ore` | `shield_break_retreat` | `harvest_offload` |
| 2W | `plasma_skimmer` | `extraction_beam` | `-1` | `harvester_extract_offload` | `resource_node_iso_plasma` | `shield_break_retreat` | `harvest_offload` |
| 2W | `grav_extractor` | `extraction_beam` | `-1` | `harvester_extract_offload` | `resource_node_graviton` | `shield_break_retreat` | `harvest_offload` |
| 2W | `supply_tender` | `resupply_tether` | `-1` | `logistics_courier_salvager` | `logistics_priority_queue` | `shield_break_retreat` | `munition_synth_and_salvage` |
| 3W | `command_escort` | `kinetic_laser` | `-1` | `capital_bodyguard_screen` | `closest_threat_to_vip` | `shield_break_retreat` | `passive_radar_relay` |
| 3W | `cryo_flak` | `cryo_flak_shell` | `40` | `area_denial_screen` | `anti_swarm_light` | `shield_break_retreat` | `cryo_corridor_denial` |
| 3W | `specter_jammer` | `none` | `0` | `cloak_blanket_shadow` | `none` | `shield_threshold_retreat` | `cloak_blanket_aura` |
| 3W | `vortex_minelayer` | `graviton_mine` | `50` | `chokepoint_mine_sow` | `terrain_bottleneck` | `shield_break_retreat` | `minefield_sow` |
| 4W | `lancer_corvette` | `railgun_slug` | `10` | `standoff_sniper` | `high_value_asset_priority` | `shield_break_retreat` | `none` |
| 4W | `torpedo_bomber` | `torpedo_explosive` | `12` | `siege_volley_cycle` | `shield_broken_capital` | `shield_break_retreat` | `none` |
| 4W | `gun_emplacement` | `heavy_artillery` | `60` | `landmark_bolt_turret` | `nearest_in_range` | `fight_to_death` | `landmark_anchor` |
| 5W | `aegis_wall` | `umbrella_shield_emitter` | `-1` | `directional_shield_intercept` | `highest_incoming_dps_vector` | `shield_break_retreat` | `umbrella_shield_projection` |
| 5W | `battalion_command_ship` | `beam_raycast` | `-1` | `command_rear_anchor` | `regional_defense` | `hull_threshold_retreat` | `battalion_bay_and_relay` |
| 5W | `flagship` | `beam_raycast` | `-1` | `strategic_rear_command` | `highest_threat_in_arc` | `none` | `flagship_bay_and_command` |
| 5W | `warp_frigate` | `none` | `10` | `recon_anchor_wormhole` | `none` | `fight_to_death` | `wormhole_bridge_and_tow` |

---

## 3. Runtime 5-Tier AI Priority Stack & Emergent Event Bus

Every 60Hz tick evaluates from highest to lowest priority, enforcing **minimum hold durations (hysteresis)** on overrides to prevent behavioral oscillation:

1. **Priority 0 — Hard Safety & Manual Pilot:** Player Flagship input override; urgent environmental hazard avoidance (Gas Giant Core, Comets, Dense Asteroid Belts for `3W+`, Singularity Core).
2. **Priority 1 — Individual Hard Interrupts:** `shield_break_retreat` (returns to Port Bay), Recon `<1,000m` flee, Aegis Repair `cache == 0` resupply run, Specter cloak-drop (`shields <= 75%`), or Flagship `EMERGENCY_WARP_EVACUATION`.
3. **Priority 2 — Reactive Event Bus Overrides (`mode_emergent_triggers`):**
   - `capital_shield_collapse`: Nearby escorts shift to `BODYGUARD`/`SCREEN` on breached capital (`min_hold_sec = 5.0`).
   - `enemy_shield_collapse`: Lancers & Torpedo Bombers execute `OPPORTUNITY_FIRE` on exposed quadrant (`min_hold_sec = 3.5`).
   - `squad_leader_destroyed`: Instant Deputy election; if a 2nd casualty occurs within `panic_window_sec` (4s), triggers panic fallback.
   - `squad_casualty_retreat`: ≥50% squad attrition triggers coordinated `RETREAT` to nearest port/command anchor (`min_hold_sec = 6.0`).
   - `battalion_command_destroyed`: Subordinate squads lose regional relay and shift to fallback or autonomous `SEEK`.
   - `stealth_broken`: Nearby Phantoms/Vipers converge on breach coordinates (`HUNT_PROTOCOL`, `min_hold_sec = 4.0`).
   - `resource_discovered` / `wreck_spawned`: Routes idle Harvesters / Supply Tenders via Fleet Array telemetry.
   - `supply_tender_destroyed`: Low-ammo finite squads shift to `CONSERVE_AMMO` / fallback routing.
   - `vanguard_breakthrough`: 3+ enemy screening kills in sector shifts frontline `GUARD` units to aggressive `SEEK` push.
4. **Priority 3 — Emergent Composition Synergies:**
   - **Leader-Class Modifier:** Lancer leader widens squad standoff; Viper/Gunship leader tightens dive aggression; Escort/Repair leader tightens defensive box.
   - **Iron Anvil (`aegis_wall` + `lancer_corvette`):** Lancers park behind the Aegis Wall's 180° umbrella arc.
   - **Ghost Strike (`specter_jammer` + `phantom_transport` / `viper_interceptor`):** Synchronized cloaked approach → simultaneous point-blank ambush decloak.
   - **Freezing Disablement (`ion_interceptor` + `cryo_flak` + `torpedo_bomber`):** Ion strips/freezes shields → Cryo slows target → Torpedoes fire override volley into hull.
   - **Wolfpack (`3+ viper_interceptor`):** Switches from linear formation to overlapping circular orbit swarm.
   - **Industrial Convoy (`harvester` + `supply_tender` + escorts):** Structured convoy perimeter protection.
5. **Priority 4 — Player-Set Garage Defaults:** Heading-relative formation (`WEDGE`, `LINE_ABREAST`, `ECHELON`, `BOX_GUARD`), default doctrine (`SEEK`, `GUARD`, `FLANK`, `SCREEN`, `ESCORT`), buddy links, and Battalion Stance (`AGGRESSIVE_BLITZ`, `CONSOLIDATED_DEFENSE`, `BALANCED_HOLD`).

---

## 4. Three 100W Enemy AI Preset Fleets (`mode_fleet_presets`)

1. **`iron_anvil_siege` (100W):** 2 Battalions, *Iron Anvil* (`aegis_wall` + 3 `lancer_corvette` + `aegis_repair`), chokepoint `gun_emplacement`/`cryo_flak`/`vortex_minelayer`, *Freezing Disablement* strike squad, full 5-resource logistics + `warp_frigate`.
2. **`ghost_strike_wolfpack` (100W):** 2 `AGGRESSIVE_BLITZ` Battalions, *Ghost Strike + Wolfpack* (`specter_jammer` + 3 `phantom_transport` + 5 `viper_interceptor`), fast Gunship/Viper flankers, cloaked Ion-Torpedo strikers, 4 `recon_probe` + full logistics.
3. **`balanced_combined_arms` (100W):** 2 `BALANCED_HOLD` Battalions, Hammer & Anvil frontline (`aegis_wall` + Gunships + Cryo + Repair) + flanking raiders + Lancer/Torpedo precision squad + convoy screen + full logistics.

---

## 5. Phased Micro-Step Implementation Roadmap

### Phase 1: PostgreSQL Schema, Models & In-Memory Cache
- [x] **1.1** Create idempotent migration `backend/migrations/008_basic_match_and_core_ai.sql` (`unit_templates` payload/wreckage columns, `player_loadouts.tactical_config`, `game_mode_rulesets`, `mode_unit_ai_configs`, `mode_emergent_triggers`, `mode_fleet_presets` + `'basic_match'` seeds) and apply locally.
- [x] **1.2** Add Go structs in `backend/internal/models/basic_match_structs.go` and thread-safe snapshot cache in `backend/internal/db/basic_match_db.go` (loaded at startup, refreshed on admin save; zero SQL inside 60Hz tick).
- [x] **1.3** Extend `backend/internal/db/postgres.go` & `backend/internal/api/handlers.go` to read/save `weapon_payload_type`, `payload_config`, `wreckage_profile`, and `player_loadouts.tactical_config`, plus add Basic Match config REST endpoints.

### Phase 2: Shared Modular Core AI & Squad Engine (`backend/internal/game/ai/`)
- [x] **2.1** Define mode-agnostic `AgentView`, `WorldView`, `SquadState`, `BattalionState`, `EventBus`, and `AIConfig` interfaces/structs so any mode can plug into `internal/game/ai/`.
- [x] **2.2** Implement shared tactical steering: universal hazard avoidance, LOS cover flanking, heading-relative formations (`WEDGE`, `LINE_ABREAST`, `ECHELON`, `BOX_GUARD`), and buddy/anchor tethering.
- [x] **2.3** Implement all modular **Targeting Profiles**, **Retreat Policies**, and **21 Unit Combat & Support Doctrines**.
- [x] **2.4** Implement **Reactive Event Bus** (with hysteresis hold timers), **Leader Election / Casualty Cascade**, and **Emergent Composition Synergies** (*Iron Anvil*, *Ghost Strike*, *Freezing Disablement*, *Wolfpack*, *Industrial Convoy*).

### Phase 3: Weapon Payloads, Aegis Umbrella, Economy, Docking Bays & Wreckage
- [x] **3.1** Implement data-driven weapon payload resolver (`kinetic_laser`, `kinetic_rotary`, `ion_pulse`, `railgun_slug`, `torpedo_explosive` AoE, `cryo_flak_shell` lingering clouds, `graviton_mine` spatial vortex + decloak, `heavy_artillery`, `beam_raycast`, `sabotage_pulse`, `repair_nanite_beam`).
- [x] **3.2** Implement exclusive **`aegis_wall` Umbrella Shield** arc collider (enemy projectile/beam interception + friendly pass-through + shatter retreat trigger).
- [x] **3.3** Implement **Docking Bays & Weight-Based Repair System** (Port Bay entry, Metal consumption, `1W..5W` timers, Flagship hold-until-redeploy vs. Battalion Command Ship auto staggered Starboard relaunch).
- [x] **3.4** Implement **5-Resource Nodes, Harvesters, Supply Tender Synthesis/Salvage Loop, and Battlefield Wreckage Fields** (structural metal/ore + preserved finite ammo crates + volatile death detonation).
- [x] **3.5** Implement **Warp Frigate** Recon-anchored wormholes (10 canisters, reinforcement bridge, `QUANTUM_TOW_EVACUATION`) & **Gun Emplacement** landmark bolting.

### Phase 4: Basic Match Room, Binary Protocol & Enemy AI Commander
- [x] **4.1** Author dedicated `schemas/basic_match.fbs` and compile Go + TypeScript bindings (`flatc`).
- [x] **4.2** Build `backend/internal/game/basicMatch/` room manager, 60Hz loop, Fog of War visibility filtering per faction, hotkey squad/battalion deploy & recall handlers, and `factionB` **AI Fleet Commander** (loads random 100W preset from `mode_fleet_presets`, manages Flagship/Battalion deployments, recalls, and economy).
- [x] **4.3** Register Basic Match WebSocket & REST routes in `backend/cmd/server/main.go`.

### Phase 5: Garage Dashboard Tactical Upgrade & Basic Match Frontend
- [x] **5.1** Upgrade `src/components/garage/GarageDashboard.tsx` to configure per-squad **Default Formation**, **Default Doctrine**, **Buddy Links**, and per-battalion **Command Stance** (persisted via `tactical_config`).
- [x] **5.2** Build `src/components/basicMatch/` Canvas viewport & HUD (Flagship piloting, Fog of War & Radar weight blips, Aegis Umbrella rendering, Cryo Clouds & Vortex Mines, Resource Nodes & Wreckage fields, Docking Bay / Deploy queue controls, 5-resource counters, and live Reactive Event Bus tactical feed).
- [x] **5.3** End-to-end verification (100W match playtest, `go build`, `tsc --noEmit`, 60Hz tick profiling, PvP two-client seat readiness check).
