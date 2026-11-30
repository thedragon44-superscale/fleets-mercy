package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"space-tactics-server/internal/db"
	"space-tactics-server/internal/game/spacePiratesArena"
	"space-tactics-server/internal/models"
)

// GetSPAConfigHandler serves GET /api/arena/sp/config.
// Returns the active Space Pirate's Arena ruleset, enabled units, resources, and AI/starter presets.
func GetSPAConfigHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !db.SPACache.Loaded {
		http.Error(w, "Space Pirate's Arena config not loaded (run migration 014)", http.StatusServiceUnavailable)
		return
	}

	snap := db.SnapshotSPAConfig()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(snap)
}

// GetSPALoadoutsHandler serves GET /api/arena/sp/loadouts.
// Returns the authenticated player's saved Arena Garage slots (1..5) plus the DB starter default.
func GetSPALoadoutsHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	claims, ok := requireAuthClaims(w, r)
	if !ok {
		return
	}

	loadouts, err := db.GetPlayerSPALoadouts(claims.PlayerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	snap := db.SnapshotSPAConfig()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"loadouts":       loadouts,
		"starterDefault": db.StarterDefaultLoadout(snap),
	})
}

// SaveSPALoadoutHandler serves POST /api/arena/sp/loadouts/save.
// Validates and persists one Arena Garage slot (1..5) for the authenticated player.
func SaveSPALoadoutHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	claims, ok := requireAuthClaims(w, r)
	if !ok {
		return
	}

	var req models.SaveSPALoadoutRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}
	// Always bind to the authenticated player from the session token
	req.PlayerID = claims.PlayerID

	saved, err := db.SavePlayerSPALoadout(req)
	if errors.Is(err, db.ErrInvalidSPALoadout) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"loadout": saved,
	})
}

// ListSPARoomsHandler serves GET /api/arena/sp/rooms with all open PvP lobby rooms.
func ListSPARoomsHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rooms := spacePiratesArena.ListOpenPvPRooms()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rooms)
}

// CreateSPARoomHandler serves POST /api/arena/sp/rooms/create and spawns a fresh PvE/PvP room.
func CreateSPARoomHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if _, ok := requireAuthClaims(w, r); !ok {
		return
	}
	if !db.SPACache.Loaded {
		http.Error(w, "Space Pirate's Arena config not loaded (run migration 014)", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Mode string `json:"mode"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode != "pvp" {
		mode = "pve"
	}

	roomID := spacePiratesArena.NewRoomCode(mode)
	spacePiratesArena.GetOrCreateRoom(roomID, mode)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"roomId":  roomID,
		"mode":    mode,
	})
}

// --- SPACE PIRATE'S ARENA ADMIN HANDLERS (HOUSE_ADMIN ONLY) ---

// AdminGetSPAConfigHandler serves GET /api/admin/arena/sp/config.
// Returns active ruleset, all spa_unit_configs (including disabled), spa_resources, and master unit_templates.
func AdminGetSPAConfigHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := requireHouseAdmin(w, r); !ok {
		return
	}
	if !db.SPACache.Loaded {
		http.Error(w, "Space Pirate's Arena config not loaded (run migration 014)", http.StatusServiceUnavailable)
		return
	}

	snap := db.SnapshotSPAAdminConfig()
	allUnits := make(map[string]models.SPAUnitConfig, len(snap.Units))
	for k, v := range snap.Units {
		allUnits[k] = db.NormalizeSPAUnitConfig(v)
	}

	db.TemplatesMu.RLock()
	templates := make(map[string]models.FleetUnit, len(db.Templates))
	for k, v := range db.Templates {
		templates[k] = v
	}
	db.TemplatesMu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ruleset":       snap.Ruleset,
		"units":         allUnits,
		"resources":     snap.Resources,
		"unitTemplates": templates,
	})
}

// AdminUpdateSPARulesetHandler serves POST /api/admin/arena/sp/ruleset.
func AdminUpdateSPARulesetHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := requireHouseAdmin(w, r); !ok {
		return
	}

	var req struct {
		Ruleset models.SPARuleset `json:"ruleset"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	if err := db.UpdateSPARuleset(&req.Ruleset); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	updated := db.SnapshotSPAAdminConfig().Ruleset
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"ruleset": updated,
	})
}

// AdminUpdateSPAResourceHandler serves POST /api/admin/arena/sp/resource.
func AdminUpdateSPAResourceHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := requireHouseAdmin(w, r); !ok {
		return
	}

	var req struct {
		Resource models.SPAResource `json:"resource"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	if err := db.UpdateSPAResource(&req.Resource); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"resource": req.Resource,
	})
}

// AdminSPAUnitHandler serves POST (upsert) and DELETE /api/admin/arena/sp/unit.
func AdminSPAUnitHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	switch r.Method {
	case "POST":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		var req struct {
			Unit models.SPAUnitConfig `json:"unit"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := db.UpsertSPAUnitConfig(&req.Unit); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"unit":    db.NormalizeSPAUnitConfig(req.Unit),
		})

	case "DELETE":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		unitClass := strings.TrimSpace(r.URL.Query().Get("unitClass"))
		if unitClass == "" {
			http.Error(w, "unitClass is required", http.StatusBadRequest)
			return
		}
		if err := db.DeleteSPAUnitConfig(unitClass); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
