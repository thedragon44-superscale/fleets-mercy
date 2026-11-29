package basicMatch

import (
	"encoding/json"
	"math"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/models"
)

// SpawnFactionFromPreset initializes a full 100W faction from a ModeFleetPreset (used for
// Enemy AI Commander and as fallback if a player hasn't built a Garage loadout yet).
// Flagship spawns in space; all 100W fleet units load into the Flagship's initial bay.
func SpawnFactionFromPreset(
	m *MatchState,
	factionID string,
	preset *models.ModeFleetPreset,
	flagshipPos ai.Vec2,
	initialAngle float64,
	isAI bool,
	playerID int,
) error {
	flagship, err := m.SpawnUnit(factionID, "flagship", flagshipPos, 0, 0, 0, false, "")
	if err != nil {
		return err
	}
	flagship.Agent.Angle = initialAngle
	flagship.Agent.IsPiloted = !isAI

	f := &FactionState{
		FactionID:  factionID,
		PlayerID:   playerID,
		IsAI:       isAI,
		FlagshipID: flagship.Agent.ID,
		Resources:  m.NewFactionResources(),
		Bays:       make(map[string]*CarrierBay, 3),
	}
	if preset != nil {
		f.PresetKey = preset.PresetKey
	}
	m.Factions[factionID] = f
	EnsureCarrierBay(m, factionID, flagship)

	if preset == nil {
		return nil
	}

	remainingCounts := make(map[string]int, len(preset.FleetComposition))
	for k, v := range preset.FleetComposition {
		remainingCounts[k] = v
	}

	// 1. Spawn Battalion Command Ships & their assigned escorts (docked in Flagship bay ready for deploy)
	battalionCmdIDs := make(map[int]string)
	for _, bCfg := range preset.Battalions {
		if remainingCounts["battalion_command_ship"] <= 0 {
			continue
		}
		remainingCounts["battalion_command_ship"]--
		cmdUnit, err := m.SpawnUnit(factionID, "battalion_command_ship", flagshipPos, bCfg.BattalionID, 0, 0, false, flagship.Agent.ID)
		if err != nil {
			continue
		}
		EnsureCarrierBay(m, factionID, cmdUnit)
		DockUnitIntoBay(m, cmdUnit, flagship, true)
		battalionCmdIDs[bCfg.BattalionID] = cmdUnit.Agent.ID

		bKey := ai.BattalionKey{FactionID: factionID, BattalionID: bCfg.BattalionID}
		stance := bCfg.CommandStance
		if stance == "" {
			stance = ai.StanceBalancedHold
		}
		m.Battalions[bKey] = &ai.BattalionState{
			Key:           bKey,
			CommandShipID: cmdUnit.Agent.ID,
			CommandStance: stance,
			SquadIDs:      append([]int(nil), bCfg.SquadIDs...),
			RelayActive:   true,
			Centroid:      flagshipPos,
		}

		for _, escCls := range bCfg.Escorts {
			if remainingCounts[escCls] <= 0 {
				continue
			}
			remainingCounts[escCls]--
			esc, err := m.SpawnUnit(factionID, escCls, flagshipPos, bCfg.BattalionID, 0, 0, false, cmdUnit.Agent.ID)
			if err == nil {
				esc.Agent.AnchorUnitID = cmdUnit.Agent.ID
				DockUnitIntoBay(m, esc, flagship, true)
			}
		}
	}

	// 2. Spawn Hotkey Squads (1..4) with designated leader, formation, doctrine & buddy links
	for _, sqCfg := range preset.Squads {
		sqKey := ai.SquadKey{FactionID: factionID, BattalionID: sqCfg.BattalionID, SquadID: sqCfg.SquadID}
		formation := sqCfg.DefaultFormation
		if formation == "" {
			formation = ai.FormationWedge
		}
		doctrine := sqCfg.DefaultDoctrine
		if doctrine == "" {
			doctrine = ai.DoctrineSeek
		}

		homeCarrier := flagship.Agent.ID
		if cid, ok := battalionCmdIDs[sqCfg.BattalionID]; ok {
			homeCarrier = cid
		}

		spawnedIDs := make([]string, 0, len(sqCfg.Units))
		leaderID := ""
		deputyOrder := make([]string, 0, len(sqCfg.Units))

		for slotIdx, cls := range sqCfg.Units {
			if remainingCounts[cls] <= 0 {
				continue
			}
			remainingCounts[cls]--
			isLdr := (slotIdx == sqCfg.LeaderSlot)
			u, err := m.SpawnUnit(factionID, cls, flagshipPos, sqCfg.BattalionID, sqCfg.SquadID, slotIdx, isLdr, homeCarrier)
			if err != nil {
				continue
			}
			DockUnitIntoBay(m, u, flagship, true)
			spawnedIDs = append(spawnedIDs, u.Agent.ID)
			if isLdr {
				leaderID = u.Agent.ID
			} else {
				deputyOrder = append(deputyOrder, u.Agent.ID)
			}
		}

		buddyPairs := make(map[string]string, len(sqCfg.BuddyLinks))
		for _, bl := range sqCfg.BuddyLinks {
			if bl.SourceSlot >= 0 && bl.SourceSlot < len(spawnedIDs) && bl.TargetSlot >= 0 && bl.TargetSlot < len(spawnedIDs) {
				srcID := spawnedIDs[bl.SourceSlot]
				dstID := spawnedIDs[bl.TargetSlot]
				buddyPairs[srcID] = dstID
				if srcAgent := m.Agents[srcID]; srcAgent != nil {
					srcAgent.BuddyID = dstID
				}
			}
		}

		m.Squads[sqKey] = &ai.SquadState{
			Key:                sqKey,
			LeaderID:           leaderID,
			DeputyOrder:        deputyOrder,
			DefaultFormation:   formation,
			DefaultDoctrine:    doctrine,
			ActiveFormation:    formation,
			ActiveDoctrine:     doctrine,
			InitialMemberCount: len(spawnedIDs),
			ActiveSynergies:    make(map[string]bool),
			BuddyPairs:         buddyPairs,
		}
	}

	// 3. Spawn remaining independent fleet assets (Recon Probes, Harvesters, Supply Tenders, Warp Frigates, reserves)
	for unitClass, count := range remainingCounts {
		for i := 0; i < count; i++ {
			u, err := m.SpawnUnit(factionID, unitClass, flagshipPos, 0, 0, i, false, flagship.Agent.ID)
			if err != nil {
				continue
			}
			DockUnitIntoBay(m, u, flagship, true)
		}
	}

	return nil
}

// ConvertPlayerLoadoutToPreset translates a Garage Dashboard player_loadouts row (including
// tactical_config JSONB) into a normalized ModeFleetPreset so player & AI factions share one loader.
func ConvertPlayerLoadoutToPreset(loadout models.PlayerLoadout) *models.ModeFleetPreset {
	comp := make(map[string]int)
	if len(loadout.FleetComposition) > 0 {
		_ = json.Unmarshal(loadout.FleetComposition, &comp)
	}
	if len(comp) == 0 {
		return nil
	}

	var tac models.LoadoutTacticalConfig
	if len(loadout.TacticalConfig) > 0 {
		_ = json.Unmarshal(loadout.TacticalConfig, &tac)
	}

	// Build squads from tactical_config if present, otherwise synthesize from squad_1..squad_4 JSON arrays
	squads := tac.Squads
	if len(squads) == 0 {
		rawSquads := []json.RawMessage{loadout.Squad1, loadout.Squad2, loadout.Squad3, loadout.Squad4}
		for idx, raw := range rawSquads {
			var list []string
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &list)
			}
			if len(list) == 0 {
				continue
			}
			squads = append(squads, models.PresetSquad{
				SquadID:          idx + 1,
				BattalionID:      0,
				LeaderSlot:       0,
				DefaultFormation: ai.FormationWedge,
				DefaultDoctrine:  ai.DoctrineSeek,
				Units:            list,
			})
		}
	}

	// Auto-create battalion entries if player included battalion_command_ship in fleetComposition
	battalions := tac.Battalions
	if len(battalions) == 0 && comp["battalion_command_ship"] > 0 {
		n := comp["battalion_command_ship"]
		if n > 2 {
			n = 2
		}
		for i := 1; i <= n; i++ {
			battalions = append(battalions, models.PresetBattalion{
				BattalionID:   i,
				CommandStance: ai.StanceBalancedHold,
			})
		}
	}

	return &models.ModeFleetPreset{
		ModeKey:          "basic_match",
		PresetKey:        "player_garage_loadout",
		DisplayName:      loadout.Name,
		FleetComposition: comp,
		Battalions:       battalions,
		Squads:           squads,
		Enabled:          true,
	}
}

// StepEnemyAICommander orchestrates strategic Flagship/Battalion deployments and post-repair
// relaunches for an AI-controlled 100W faction (factionB in Basic Match).
func StepEnemyAICommander(m *MatchState, factionID string) {
	f := m.Factions[factionID]
	if f == nil || !f.IsAI {
		return
	}
	bay := f.Bays[f.FlagshipID]
	if bay == nil {
		return
	}

	// Wave 1 (Tick 10): Immediately launch Recon Probes, Harvesters, Supply Tenders & independent support
	if m.Tick == 10 {
		remaining := bay.Docked[:0]
		for _, ds := range bay.Docked {
			if ds != nil && ds.Unit != nil && ds.RepairComplete && ds.Unit.Agent.SquadID == 0 && ds.Unit.Agent.BattalionID == 0 {
				bay.LaunchQueue = append(bay.LaunchQueue, ds.Unit)
			} else {
				remaining = append(remaining, ds)
			}
		}
		bay.Docked = remaining
		return
	}

	// Wave 2 (Tick 60): Deploy Battalion 1 and Squads 1 & 2
	if m.Tick == 60 {
		QueueManualDeployBattalion(m, factionID, 1)
		QueueManualDeploySquad(m, factionID, 1, f.FlagshipID)
		QueueManualDeploySquad(m, factionID, 2, f.FlagshipID)
		return
	}

	// Wave 3 (Tick 180): Deploy Battalion 2 and Squads 3 & 4
	if m.Tick == 180 {
		QueueManualDeployBattalion(m, factionID, 2)
		QueueManualDeploySquad(m, factionID, 3, f.FlagshipID)
		QueueManualDeploySquad(m, factionID, 4, f.FlagshipID)
		return
	}

	// Ongoing (every 3 seconds after opening): Redeploy any ships that finished repairing in the AI Flagship bay
	if m.Tick > 240 && m.Tick%180 == 0 && len(bay.Docked) > 0 {
		remaining := bay.Docked[:0]
		for _, ds := range bay.Docked {
			if ds != nil && ds.Unit != nil && ds.RepairComplete {
				bay.LaunchQueue = append(bay.LaunchQueue, ds.Unit)
			} else {
				remaining = append(remaining, ds)
			}
		}
		bay.Docked = remaining
	}
}

// RecallSquadToFlagship orders all surviving deployed members of squadID to dock back at their Flagship.
func RecallSquadToFlagship(m *MatchState, factionID string, squadID int) int {
	f := m.Factions[factionID]
	if f == nil {
		return 0
	}
	recalled := 0
	for key, sq := range m.Squads {
		if key.FactionID == factionID && key.SquadID == squadID {
			sq.OverrideKey = "manual_recall"
			sq.OverridePriority = 99
			sq.OverrideHoldUntilTick = m.Tick + uint64(math.Round(12.0*TickRateHz))
			sq.ActiveDoctrine = ai.DoctrineRetreat
			recalled++
		}
	}
	return recalled
}
