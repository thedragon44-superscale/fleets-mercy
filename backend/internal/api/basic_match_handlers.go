package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"space-tactics-server/internal/db"
	"space-tactics-server/internal/models"
)

func sortedPayloadTypes() []string {
	out := make([]string, 0, len(models.ValidWeaponPayloadTypes))
	for k := range models.ValidWeaponPayloadTypes {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// GetModeConfigHandler returns the hydrated ModeConfigSnapshot for ?mode=basic_match (default).
func GetModeConfigHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w)
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	modeKey := strings.TrimSpace(r.URL.Query().Get("mode"))
	if modeKey == "" {
		modeKey = "basic_match"
	}

	snapshot, ok := db.SnapshotModeConfig(modeKey)
	if !ok {
		http.Error(w, fmt.Sprintf("Mode config '%s' not found", modeKey), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"modeKey":            modeKey,
		"ruleset":            snapshot.Ruleset,
		"units":              snapshot.Units,
		"triggers":           snapshot.Triggers,
		"fleetPresets":       snapshot.FleetPresets,
		"weaponPayloadTypes": sortedPayloadTypes(),
	})
}

// UpsertModeRulesetHandler persists per-mode ruleset settings (repair times, fleet cap, economy) and refreshes ModeCache.
func UpsertModeRulesetHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w)
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req models.GameModeRuleset
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}
	req.ModeKey = strings.TrimSpace(req.ModeKey)
	if req.ModeKey == "" || strings.TrimSpace(req.DisplayName) == "" {
		http.Error(w, "modeKey and displayName are required", http.StatusBadRequest)
		return
	}
	if req.FleetWeightCap <= 0 {
		http.Error(w, "fleetWeightCap must be > 0", http.StatusBadRequest)
		return
	}
	if req.RepairTime1WSec <= 0 || req.RepairTime2WSec <= 0 || req.RepairTime3WSec <= 0 || req.RepairTime4WSec <= 0 || req.RepairTime5WSec <= 0 {
		http.Error(w, "all weight-class repair times (1W..5W) must be > 0", http.StatusBadRequest)
		return
	}

	if err := db.UpsertModeRuleset(req); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

// UpsertModeUnitAIHandler persists a unit's per-mode AI doctrine and optional weapon/ammo overrides.
func UpsertModeUnitAIHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w)
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req models.ModeUnitAIConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}
	req.ModeKey = strings.TrimSpace(req.ModeKey)
	req.UnitClass = strings.TrimSpace(req.UnitClass)
	if req.ModeKey == "" || req.UnitClass == "" {
		http.Error(w, "modeKey and unitClass are required", http.StatusBadRequest)
		return
	}
	if req.OverridePayloadType != nil && *req.OverridePayloadType != "" && !models.ValidWeaponPayloadTypes[*req.OverridePayloadType] {
		http.Error(w, "Invalid overridePayloadType", http.StatusBadRequest)
		return
	}

	if err := db.UpsertModeUnitAIConfig(req); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

// UpsertModeTriggerHandler persists an emergent event-bus trigger config for a game mode.
func UpsertModeTriggerHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w)
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req models.ModeEmergentTrigger
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}
	req.ModeKey = strings.TrimSpace(req.ModeKey)
	req.TriggerKey = strings.TrimSpace(req.TriggerKey)
	if req.ModeKey == "" || req.TriggerKey == "" {
		http.Error(w, "modeKey and triggerKey are required", http.StatusBadRequest)
		return
	}
	if req.MinHoldSec < 0 {
		http.Error(w, "minHoldSec must be >= 0", http.StatusBadRequest)
		return
	}

	if err := db.UpsertModeEmergentTrigger(req); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"success": true})
}

// UpsertModePresetHandler validates fleet weight against live unit_templates and upserts a 100W enemy AI preset.
func UpsertModePresetHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(&w)
	if r.Method == http.MethodOptions {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var req models.ModeFleetPreset
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}
	req.ModeKey = strings.TrimSpace(req.ModeKey)
	req.PresetKey = strings.TrimSpace(req.PresetKey)
	if req.ModeKey == "" || req.PresetKey == "" || strings.TrimSpace(req.DisplayName) == "" {
		http.Error(w, "modeKey, presetKey, and displayName are required", http.StatusBadRequest)
		return
	}
	if req.SpawnWeight <= 0 {
		req.SpawnWeight = 10
	}

	snapshot, ok := db.SnapshotModeConfig(req.ModeKey)
	if !ok {
		http.Error(w, fmt.Sprintf("Mode '%s' does not exist", req.ModeKey), http.StatusBadRequest)
		return
	}

	computedWeight := 0
	for unitClass, count := range req.FleetComposition {
		if count <= 0 {
			continue
		}
		tmpl, exists := db.GetTemplate(unitClass)
		if !exists {
			http.Error(w, fmt.Sprintf("Unknown unit_class in fleetComposition: %s", unitClass), http.StatusBadRequest)
			return
		}
		computedWeight += tmpl.WeightClass * count
	}
	if computedWeight <= 0 || computedWeight > snapshot.Ruleset.FleetWeightCap {
		http.Error(w, fmt.Sprintf("Preset fleet weight %dW must be between 1W and %dW", computedWeight, snapshot.Ruleset.FleetWeightCap), http.StatusBadRequest)
		return
	}
	req.TotalWeight = computedWeight

	if err := db.UpsertModeFleetPreset(req); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":     true,
		"totalWeight": computedWeight,
	})
}
