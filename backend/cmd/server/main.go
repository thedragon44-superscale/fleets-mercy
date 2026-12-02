package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"space-tactics-server/internal/api"
	"space-tactics-server/internal/auth"
	"space-tactics-server/internal/db"
	"space-tactics-server/internal/game"
	"space-tactics-server/internal/game/spacePirates"
	"space-tactics-server/internal/game/spacePiratesArena"
	"space-tactics-server/internal/game/teamDeathMatch"
)

var (
	roomMu      sync.Mutex
	activeRooms = make(map[int]*game.GameRoom)
)

func getOrCreateSandboxRoom(mapID int) *game.GameRoom {
	roomMu.Lock()
	defer roomMu.Unlock()

	if room, exists := activeRooms[mapID]; exists {
		return room
	}

	room := game.NewGameRoom(mapID)
	go room.Run()
	activeRooms[mapID] = room
	log.Printf("🗺️ Spawned Unit Testing Sandbox room for Map ID %d", mapID)
	return room
}

func main() {
	db.LoadDotEnv()
	auth.InitSecret()
	db.InitDB()
	if err := db.LoadSPConfigCache(); err != nil {
		log.Printf("⚠️ Failed to load Space Pirates DB config: %v", err)
	}
	if err := db.LoadEnvCache(); err != nil {
		log.Printf("⚠️ Failed to load Universal EnvCache (run migration 002 if pending): %v", err)
	}
	if err := db.LoadModeConfigs(); err != nil {
		log.Printf("⚠️ Failed to load Mode AI config cache (run migration 008 if pending): %v", err)
	}
	if err := db.LoadSPAConfigCache(); err != nil {
		log.Printf("⚠️ Failed to load Space Pirate's Arena config cache (run migration 014 if pending): %v", err)
	}
	if err := db.LoadLoreAICache(); err != nil {
		log.Printf("⚠️ Failed to load Lore & AI Commander cache (run migration 016 if pending): %v", err)
	}

	// Reload any cached Sandbox room immediately when its map is updated in Universal Map Builder
	api.OnMapUpdated = func(mapID int) {
		roomMu.Lock()
		room, exists := activeRooms[mapID]
		roomMu.Unlock()
		if exists && room != nil {
			room.ReloadMapStructures()
		}
	}

	// --- WEBSOCKET ROUTES ---

	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		mapIDStr := r.URL.Query().Get("mapId")
		mapID := 1
		if mapIDStr != "" {
			fmt.Sscanf(mapIDStr, "%d", &mapID)
		}

		room := getOrCreateSandboxRoom(mapID)
		room.HandleWS(w, r)
	})

	// Dedicated WebSocket route for 20v20 Team Deathmatch Mode
	http.HandleFunc("/ws/tdm", func(w http.ResponseWriter, r *http.Request) {
		mapIDStr := r.URL.Query().Get("mapId")
		if mapIDStr == "" {
			mapIDStr = r.URL.Query().Get("map")
		}
		mapID := 1
		if mapIDStr != "" {
			fmt.Sscanf(mapIDStr, "%d", &mapID)
		}

		pilotedUnit := r.URL.Query().Get("unit")
		if pilotedUnit == "" {
			pilotedUnit = "viper_interceptor"
		}

		poolStr := r.URL.Query().Get("pool")
		var customPool []string
		if poolStr != "" {
			customPool = strings.Split(poolStr, ",")
		}

		// Instantiate a fresh Team Deathmatch room instance and start its 60Hz ticker loop
		room := teamDeathMatch.NewTDMRoom(mapID, pilotedUnit, customPool)
		go room.Run()
		room.HandleWS(w, r)
	})

	// Dedicated pure-FlatBuffers WebSocket route for Space Pirates Casino Mode
	http.HandleFunc("/ws/casino/space-pirates", spacePirates.HandleTableWS)

	// Dedicated pure-FlatBuffers WebSocket route for Space Pirate's Arena (PvE/PvP 2-4 seats)
	http.HandleFunc("/ws/arena/space-pirates", spacePiratesArena.HandleArenaWS)

	// --- AUTH, WALLET & ADMIN ROUTES ---

	http.HandleFunc("/api/login", api.CasinoLoginHandler)
	http.HandleFunc("/api/register", api.RegisterHandler)
	http.HandleFunc("/api/wallet", api.GetWalletHandler)
	http.HandleFunc("/api/admin/players", api.AdminListPlayersHandler)
	http.HandleFunc("/api/admin/wallet/adjust", api.AdminAdjustWalletHandler)

	// --- SPACE PIRATES CONFIG & SPAWN POOL ROUTES ---

	http.HandleFunc("/api/casino/sp/config", api.GetSPConfigHandler)
	http.HandleFunc("/api/casino/sp/clusters", api.SPClustersHandler)
	http.HandleFunc("/api/casino/sp/pool", api.SPEnvPoolHandler)
	http.HandleFunc("/api/admin/sp/config", api.AdminGetSPConfigHandler)
	http.HandleFunc("/api/admin/sp/ruleset", api.AdminUpdateSPRulesetHandler)
	http.HandleFunc("/api/admin/sp/unit", api.AdminSPUnitHandler)
	http.HandleFunc("/api/admin/sp/resource", api.AdminUpdateSPResourceHandler)
	http.HandleFunc("/api/admin/sp/squad", api.AdminSPSquadHandler)
	http.HandleFunc("/api/admin/sp/analytics", api.AdminSPAnalyticsHandler)
	http.HandleFunc("/api/admin/sp/rooms/reset", api.AdminResetSPRoomHandler)

	// --- SPACE PIRATE'S ARENA ROUTES ---

	http.HandleFunc("/api/arena/sp/config", api.GetSPAConfigHandler)
	http.HandleFunc("/api/arena/sp/loadouts", api.GetSPALoadoutsHandler)
	http.HandleFunc("/api/arena/sp/loadouts/save", api.SaveSPALoadoutHandler)
	http.HandleFunc("/api/arena/sp/rooms", api.ListSPARoomsHandler)
	http.HandleFunc("/api/arena/sp/rooms/create", api.CreateSPARoomHandler)
	http.HandleFunc("/api/arena/sp/lore-ai", api.SPALoreAISnapshotHandler)
	http.HandleFunc("/api/admin/arena/sp/config", api.AdminGetSPAConfigHandler)
	http.HandleFunc("/api/admin/arena/sp/ruleset", api.AdminUpdateSPARulesetHandler)
	http.HandleFunc("/api/admin/arena/sp/ruleset/activate", api.AdminActivateSPARulesetHandler)
	http.HandleFunc("/api/admin/arena/sp/resource", api.AdminUpdateSPAResourceHandler)
	http.HandleFunc("/api/admin/arena/sp/unit", api.AdminSPAUnitHandler)
	http.HandleFunc("/api/admin/arena/sp/preset", api.AdminSPAAIPresetHandler)
	http.HandleFunc("/api/admin/arena/sp/map-pool", api.MapEnvSpawnPoolHandler)
	http.HandleFunc("/api/admin/arena/sp/map-floating", api.UpdateMapFloatingSettingsHandler)
	http.HandleFunc("/api/admin/arena/sp/lore/planet", api.AdminLorePlanetHandler)
	http.HandleFunc("/api/admin/arena/sp/lore/nation", api.AdminLoreNationHandler)
	http.HandleFunc("/api/admin/arena/sp/lore/navy", api.AdminLoreNavyHandler)
	http.HandleFunc("/api/admin/arena/sp/lore/rank", api.AdminLoreNavalRankHandler)
	http.HandleFunc("/api/admin/arena/sp/commanders", api.AdminSPAAICommanderHandler)

	// --- UNIVERSAL ENVIRONMENT BLUEPRINT & MAP ROUTES ---

	http.HandleFunc("/api/env/blueprints", api.EnvBlueprintsHandler)
	http.HandleFunc("/api/env/pools", api.EnvPoolsHandler)
	http.HandleFunc("/api/env/placements", api.EnvPlacementsHandler)

	// --- MODE-CONFIGURABLE AI, RULESETS & PRESET ROUTES ---

	http.HandleFunc("/api/modes/config", api.GetModeConfigHandler)
	http.HandleFunc("/api/modes/ruleset", api.UpsertModeRulesetHandler)
	http.HandleFunc("/api/modes/unit-ai", api.UpsertModeUnitAIHandler)
	http.HandleFunc("/api/modes/trigger", api.UpsertModeTriggerHandler)
	http.HandleFunc("/api/modes/preset", api.UpsertModePresetHandler)

	// --- EXISTING FLEET'S MERCY ROUTES ---

	http.HandleFunc("/api/loadouts", api.GetLoadoutsHandler)
	http.HandleFunc("/api/loadouts/save", api.SaveLoadoutHandler)

	http.HandleFunc("/api/maps", api.UniversalMapsHandler)
	http.HandleFunc("/api/map-detail", api.UniversalMapDetailHandler)

	http.HandleFunc("/api/templates", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			api.SaveTemplateHandler(w, r)
		} else {
			api.GetTemplatesHandler(w, r)
		}
	})

	listenAddr := strings.TrimSpace(os.Getenv("SERVER_ADDR"))
	if listenAddr == "" {
		port := strings.TrimSpace(os.Getenv("PORT"))
		if port == "" {
			port = "8080"
		}
		listenAddr = ":" + strings.TrimPrefix(port, ":")
	}

	log.Printf("Fleet's Mercy Server running on %s (Dynamic Map WS, TDM, Casino Auth/Wallet, Space Pirates & Space Pirate's Arena enabled)", listenAddr)
	log.Fatal(http.ListenAndServe(listenAddr, nil))
}
