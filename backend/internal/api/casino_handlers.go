package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"space-tactics-server/internal/auth"
	"space-tactics-server/internal/db"
	"space-tactics-server/internal/game/spacePirates"
	"space-tactics-server/internal/models"

	"golang.org/x/crypto/bcrypt"
)

func enableCasinoCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

func requireAuthClaims(w http.ResponseWriter, r *http.Request) (*auth.Claims, bool) {
	claims, err := auth.VerifyToken(auth.ExtractToken(r))
	if err != nil {
		http.Error(w, "Unauthorized: valid session token required", http.StatusUnauthorized)
		return nil, false
	}
	return claims, true
}

func requireHouseAdmin(w http.ResponseWriter, r *http.Request) (*auth.Claims, bool) {
	claims, ok := requireAuthClaims(w, r)
	if !ok {
		return nil, false
	}
	if err := db.VerifyHouseAdmin(claims.PlayerID); err != nil {
		http.Error(w, "Unauthorized: house_admin required", http.StatusForbidden)
		return nil, false
	}
	return claims, true
}

// RegisterHandler lets players self-register (starts with role='player' and $0.00 balance).
func RegisterHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req models.RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Password) < 4 {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(models.AuthResponse{
			Success: false,
			Message: "Username must be at least 3 characters and password at least 4 characters.",
		})
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	playerID, walletID, err := db.CreatePlayerWithWallet(req.Username, string(hash))
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		json.NewEncoder(w).Encode(models.AuthResponse{
			Success: false,
			Message: "Username is already taken.",
		})
		return
	}

	token, err := auth.SignToken(playerID, req.Username, "player")
	if err != nil {
		http.Error(w, "Failed to issue session token", http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(models.AuthResponse{
		Success:      true,
		PlayerID:     playerID,
		Username:     req.Username,
		Role:         "player",
		WalletID:     walletID,
		BalanceCents: 0,
		Token:        token,
	})
}

// CasinoLoginHandler verifies bcrypt OR legacy plaintext passwords (auto-upgrading legacy hashes on login)
// and returns role + wallet balance.
func CasinoLoginHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req models.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	var id int
	var storedHash, role string
	var isActive bool
	err := db.Conn.QueryRow(
		`SELECT id, password_hash, role, is_active FROM players WHERE username = $1`,
		req.Username,
	).Scan(&id, &storedHash, &role, &isActive)

	w.Header().Set("Content-Type", "application/json")
	if err == sql.ErrNoRows || !isActive {
		json.NewEncoder(w).Encode(models.AuthResponse{Success: false, Message: "Invalid credentials"})
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	valid := false
	if strings.HasPrefix(storedHash, "$2a$") || strings.HasPrefix(storedHash, "$2b$") {
		valid = bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(req.Password)) == nil
	} else if storedHash == req.Password {
		valid = true
		// Transparently upgrade legacy plaintext password (e.g., admin01) to bcrypt
		if upgraded, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost); err == nil {
			_, _ = db.Conn.Exec(`UPDATE players SET password_hash = $1 WHERE id = $2`, string(upgraded), id)
		}
	}

	if !valid {
		json.NewEncoder(w).Encode(models.AuthResponse{Success: false, Message: "Invalid credentials"})
		return
	}

	_, _ = db.Conn.Exec(`UPDATE players SET last_login_at = NOW() WHERE id = $1`, id)

	wallet, err := db.GetWalletByPlayerID(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	token, err := auth.SignToken(id, req.Username, role)
	if err != nil {
		http.Error(w, "Failed to issue session token", http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(models.AuthResponse{
		Success:      true,
		PlayerID:     id,
		Username:     req.Username,
		Role:         role,
		WalletID:     wallet.WalletID,
		BalanceCents: wallet.BalanceCents,
		Token:        token,
	})
}

// GetWalletHandler returns the authenticated player's current balance and recent ledger entries.
func GetWalletHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	claims, ok := requireAuthClaims(w, r)
	if !ok {
		return
	}

	playerID := claims.PlayerID
	if rawPID := strings.TrimSpace(r.URL.Query().Get("playerId")); rawPID != "" {
		parsed, err := strconv.Atoi(rawPID)
		if err != nil {
			http.Error(w, "Invalid playerId", http.StatusBadRequest)
			return
		}
		if parsed != claims.PlayerID && db.VerifyHouseAdmin(claims.PlayerID) != nil {
			http.Error(w, "Forbidden: cannot inspect another player's wallet", http.StatusForbidden)
			return
		}
		playerID = parsed
	}

	wallet, err := db.GetWalletByPlayerID(playerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	ledger, _ := db.GetWalletLedger(playerID, 25)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"wallet": wallet,
		"ledger": ledger,
	})
}

// AdminListPlayersHandler returns all accounts & balances for the house_admin panel.
func AdminListPlayersHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	if _, ok := requireHouseAdmin(w, r); !ok {
		return
	}

	players, err := db.ListAllPlayerWallets()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(players)
}

// AdminAdjustWalletHandler gives house_admin unlimited currency minting or revoking power.
func AdminAdjustWalletHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}
	if r.Method != "POST" {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	claims, ok := requireHouseAdmin(w, r)
	if !ok {
		return
	}

	var req models.AdminWalletAdjustRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	if req.DeltaCents == 0 {
		http.Error(w, "deltaCents cannot be zero", http.StatusBadRequest)
		return
	}

	targetID, err := db.GetPlayerIDByUsername(strings.TrimSpace(req.TargetUsername))
	if err != nil {
		http.Error(w, "Target player not found", http.StatusNotFound)
		return
	}

	entryType := "HOUSE_MINT"
	if req.DeltaCents < 0 {
		entryType = "HOUSE_REVOKE"
	}
	note := req.Note
	if note == "" {
		note = "Admin adjustment"
	}

	issuedBy := claims.PlayerID
	newBal, err := db.AdjustWalletAtomic(targetID, req.DeltaCents, entryType, nil, nil, &issuedBy, &note)
	if errors.Is(err, db.ErrInsufficientFunds) {
		http.Error(w, "Cannot revoke more than player's current balance", http.StatusBadRequest)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":      true,
		"targetId":     targetID,
		"balanceCents": newBal,
	})
}

// GetSPConfigHandler returns Space Pirates ruleset, enabled units, resources, and house squads.
// If tableId refers to an already-live SpacePiratesRoom, returns that room's frozen startup snapshot
// so players at a live table always see the exact rules enforced by that table.
func GetSPConfigHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	tableID := strings.TrimSpace(r.URL.Query().Get("tableId"))
	var snap models.SPConfigSnapshot
	if tableID != "" {
		if activeSnap, ok := spacePirates.GetActiveRoomConfig(tableID); ok {
			snap = activeSnap
		} else {
			snap = db.SnapshotSPConfig()
		}
	} else {
		snap = db.SnapshotSPConfig()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(snap)
}

// AdminGetSPConfigHandler returns the full Space Pirates admin view (including disabled units & available unit_templates).
func AdminGetSPConfigHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	if _, ok := requireHouseAdmin(w, r); !ok {
		return
	}

	db.SPCache.Mu.RLock()
	ruleset := db.SPCache.Ruleset
	rawAllUnits := make(map[string]models.SPUnitConfig, len(db.SPCache.AllUnits))
	for k, v := range db.SPCache.AllUnits {
		rawAllUnits[k] = v
	}
	resources := make(map[string]models.SPResource, len(db.SPCache.Resources))
	for k, v := range db.SPCache.Resources {
		resources[k] = v
	}
	squads := make([]models.SPHouseSquad, len(db.SPCache.Squads))
	copy(squads, db.SPCache.Squads)
	db.SPCache.Mu.RUnlock()

	// Normalize Space Pirates decoupled unit configs for display & editing
	allUnits := make(map[string]models.SPUnitConfig, len(rawAllUnits))
	for k, v := range rawAllUnits {
		allUnits[k] = db.NormalizeSPUnitConfig(v)
	}

	db.TemplatesMu.RLock()
	templates := make(map[string]models.FleetUnit, len(db.Templates))
	for k, v := range db.Templates {
		templates[k] = v
	}
	db.TemplatesMu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"ruleset":       ruleset,
		"units":         allUnits,
		"resources":     resources,
		"squads":        squads,
		"unitTemplates": templates,
	})
}

// AdminUpdateSPRulesetHandler updates sp_rulesets in PostgreSQL and refreshes SPCache (applies to new rooms only).
func AdminUpdateSPRulesetHandler(w http.ResponseWriter, r *http.Request) {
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

	var req models.AdminUpdateRulesetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	if err := db.UpdateSPRuleset(&req.Ruleset); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	db.SPCache.Mu.RLock()
	updated := db.SPCache.Ruleset
	db.SPCache.Mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"ruleset": updated,
	})
}

// AdminSPUnitHandler handles POST (upsert) and DELETE for sp_unit_configs (applies to new rooms only).
func AdminSPUnitHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	switch r.Method {
	case "POST":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		var req models.AdminUpsertUnitRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
			return
		}
		if err := db.UpsertSPUnitConfig(&req.Unit); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"unit":    req.Unit,
		})

	case "DELETE":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		factionRole := strings.TrimSpace(r.URL.Query().Get("factionRole"))
		unitClass := strings.TrimSpace(r.URL.Query().Get("unitClass"))
		if factionRole == "" || unitClass == "" {
			http.Error(w, "factionRole and unitClass are required", http.StatusBadRequest)
			return
		}
		if err := db.DeleteSPUnitConfig(factionRole, unitClass); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// AdminUpdateSPResourceHandler updates an sp_resources row (bounty cents, spawn weight, harvester class).
func AdminUpdateSPResourceHandler(w http.ResponseWriter, r *http.Request) {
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

	var req models.AdminUpdateResourceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}
	if err := db.UpdateSPResource(&req.Resource); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"resource": req.Resource,
	})
}

// AdminSPSquadHandler handles POST (upsert) and DELETE for sp_house_squads (applies to new rooms only).
func AdminSPSquadHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	switch r.Method {
	case "POST":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		var req models.AdminUpsertSquadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
			return
		}
		id, err := db.UpsertSPHouseSquad(&req.Squad)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.Squad.SquadID = id
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"squadId": id,
			"squad":   req.Squad,
		})

	case "DELETE":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		squadID, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil || squadID <= 0 {
			http.Error(w, "Missing or invalid id", http.StatusBadRequest)
			return
		}
		if err := db.DeleteSPHouseSquad(squadID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// SPClustersHandler provides GET / POST / DELETE CRUD for the Asteroid Cluster Designer.
func SPClustersHandler(w http.ResponseWriter, r *http.Request) {
	enableCasinoCORS(w)
	if r.Method == "OPTIONS" {
		return
	}

	switch r.Method {
	case "GET":
		list, err := db.GetAllClusterVariants(true)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(list)

	case "POST":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		var req models.SPClusterVariant
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.Name) == "" || len(req.NodesLayout) == 0 {
			http.Error(w, "Cluster name and at least one rock/node are required", http.StatusBadRequest)
			return
		}

		id, err := db.UpsertClusterVariant(&req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":        true,
			"variantId":      id,
			"boundingRadius": req.BoundingRadius,
		})

	case "DELETE":
		if _, ok := requireHouseAdmin(w, r); !ok {
			return
		}
		id, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil {
			http.Error(w, "Missing or invalid id", http.StatusBadRequest)
			return
		}
		if err := db.DeleteClusterVariant(id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"success": true})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// AdminSPAnalyticsHandler returns live + historical Space Pirates RTP, House Net P&L, active rooms, and recent sessions.
func AdminSPAnalyticsHandler(w http.ResponseWriter, r *http.Request) {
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

	allTime, last24h, sessions, err := db.GetSPAnalytics(30)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	db.SPCache.Mu.RLock()
	targetRTPBps := db.SPCache.Ruleset.TargetRTPBps
	db.SPCache.Mu.RUnlock()
	if targetRTPBps <= 0 {
		targetRTPBps = 9200
	}

	liveRooms := spacePirates.GetLiveRoomsSummary()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(models.SPAnalyticsResponse{
		TargetRTPBps:   targetRTPBps,
		AllTime:        allTime,
		Last24h:        last24h,
		LiveRooms:      liveRooms,
		RecentSessions: sessions,
	})
}

// AdminResetSPRoomHandler safely shuts down a running Space Pirates room so new config edits take effect
// without restarting the server. Returns 409 Conflict if players are seated unless force=true.
func AdminResetSPRoomHandler(w http.ResponseWriter, r *http.Request) {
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
		TableID string `json:"tableId"`
		Force   bool   `json:"force"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	tableID := strings.TrimSpace(req.TableID)
	if tableID == "" {
		tableID = "sp-table-1"
	}

	occupied, wasRunning, err := spacePirates.ResetRoom(tableID, req.Force)
	if errors.Is(err, spacePirates.ErrRoomHasSeatedPlayers) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":       false,
			"tableId":       tableID,
			"occupiedSeats": occupied,
			"message":       fmt.Sprintf("%d player(s) currently seated at %s; confirm force reload to reset", occupied, tableID),
		})
		return
	}
	if errors.Is(err, db.ErrTableNotFound) {
		http.Error(w, "Space Pirates table not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":       true,
		"tableId":       tableID,
		"wasRunning":    wasRunning,
		"vacatedSeats":  occupied,
	})
}
