package basicMatch

import (
	"errors"

	"space-tactics-server/internal/game/ai"
	"space-tactics-server/internal/game/envphysics"
	BasicMatch "space-tactics-server/internal/generated/BasicMatch"

	flatbuffers "github.com/google/flatbuffers/go"
)

var ErrInvalidCommandPayload = errors.New("invalid Basic Match FlatBuffers command payload")

// DecodedCommand is the parsed Go representation of an upstream BMClientCommand packet.
type DecodedCommand struct {
	Command     BasicMatch.ClientCommandType
	W           bool
	S           bool
	A           bool
	D           bool
	Boost       bool
	Angle       float64
	IsFiring    bool
	SquadID     int
	BattalionID int
	UnitID      string
	CarrierID   string
}

// Codec reuses a FlatBuffers builder and scratch slices for low-allocation 60Hz encoding.
type Codec struct {
	builder        *flatbuffers.Builder
	unitOffsets    []flatbuffers.UOffsetT
	projOffsets    []flatbuffers.UOffsetT
	beamOffsets    []flatbuffers.UOffsetT
	cryoOffsets    []flatbuffers.UOffsetT
	mineOffsets    []flatbuffers.UOffsetT
	wormOffsets    []flatbuffers.UOffsetT
	nodeOffsets    []flatbuffers.UOffsetT
	wreckOffsets   []flatbuffers.UOffsetT
	dockedOffsets  []flatbuffers.UOffsetT
	logOffsets     []flatbuffers.UOffsetT
	envObjOffsets  []flatbuffers.UOffsetT
	envCompOffsets []flatbuffers.UOffsetT
}

func NewCodec() *Codec {
	return &Codec{
		builder:        flatbuffers.NewBuilder(24576),
		unitOffsets:    make([]flatbuffers.UOffsetT, 0, 96),
		projOffsets:    make([]flatbuffers.UOffsetT, 0, 128),
		beamOffsets:    make([]flatbuffers.UOffsetT, 0, 8),
		cryoOffsets:    make([]flatbuffers.UOffsetT, 0, 16),
		mineOffsets:    make([]flatbuffers.UOffsetT, 0, 32),
		wormOffsets:    make([]flatbuffers.UOffsetT, 0, 4),
		nodeOffsets:    make([]flatbuffers.UOffsetT, 0, 20),
		wreckOffsets:   make([]flatbuffers.UOffsetT, 0, 32),
		dockedOffsets:  make([]flatbuffers.UOffsetT, 0, 48),
		logOffsets:     make([]flatbuffers.UOffsetT, 0, 32),
		envObjOffsets:  make([]flatbuffers.UOffsetT, 0, 16),
		envCompOffsets: make([]flatbuffers.UOffsetT, 0, 16),
	}
}

func resourceKeyToEnum(key string) BasicMatch.ResourceType {
	switch key {
	case "metal":
		return BasicMatch.ResourceTypeMetal
	case "ore":
		return BasicMatch.ResourceTypeOre
	case "isotopes":
		return BasicMatch.ResourceTypeIsotopes
	case "plasma_gas":
		return BasicMatch.ResourceTypePlasmaGas
	case "graviton_cores":
		return BasicMatch.ResourceTypeGravitonCores
	default:
		return BasicMatch.ResourceTypeNone
	}
}

func envObjTypeToEnum(t string) BasicMatch.EnvObjectType {
	switch t {
	case "major_world":
		return BasicMatch.EnvObjectTypeMajorWorld
	case "mineral_planetoid", "planetoid":
		return BasicMatch.EnvObjectTypeMineralPlanetoid
	case "gas_giant":
		return BasicMatch.EnvObjectTypeGasGiant
	case "nebula_field":
		return BasicMatch.EnvObjectTypeNebulaField
	case "singularity_rift":
		return BasicMatch.EnvObjectTypeSingularityRift
	case "moon":
		return BasicMatch.EnvObjectTypeMoon
	case "asteroid_belt":
		return BasicMatch.EnvObjectTypeAsteroidBelt
	case "asteroid_cluster":
		return BasicMatch.EnvObjectTypeAsteroidCluster
	case "comet":
		return BasicMatch.EnvObjectTypeComet
	default:
		return BasicMatch.EnvObjectTypeUnknown
	}
}

func envCompKindToEnum(k string) BasicMatch.EnvComponentKind {
	switch k {
	case "solid_rock":
		return BasicMatch.EnvComponentKindSolidRock
	case "resource_node":
		return BasicMatch.EnvComponentKindResourceNode
	case "solid_core":
		return BasicMatch.EnvComponentKindSolidCore
	case "cave_mouth":
		return BasicMatch.EnvComponentKindCaveMouth
	case "crater_node":
		return BasicMatch.EnvComponentKindCraterNode
	case "gas_core":
		return BasicMatch.EnvComponentKindGasCore
	case "gas_deep":
		return BasicMatch.EnvComponentKindGasDeep
	case "gas_outer":
		return BasicMatch.EnvComponentKindGasOuter
	case "nebula_blob":
		return BasicMatch.EnvComponentKindNebulaBlob
	case "rift_core":
		return BasicMatch.EnvComponentKindRiftCore
	case "rift_field":
		return BasicMatch.EnvComponentKindRiftField
	case "comet_core":
		return BasicMatch.EnvComponentKindCometCore
	default:
		return BasicMatch.EnvComponentKindSolidRock
	}
}

// EncodeServerStateForFaction serializes a Fog-of-War filtered BMServerState payload for viewerFaction.
func (c *Codec) EncodeServerStateForFaction(m *MatchState, viewerFaction string, enemyPresetName string, includeEnv bool) []byte {
	b := c.builder
	b.Reset()

	viewer := m.Factions[viewerFaction]
	flagshipID := ""
	var resMetal, resOre, resIso, resPlasma, resGrav int32
	if viewer != nil {
		flagshipID = viewer.FlagshipID
		resMetal = int32(viewer.Resources["metal"])
		resOre = int32(viewer.Resources["ore"])
		resIso = int32(viewer.Resources["isotopes"])
		resPlasma = int32(viewer.Resources["plasma_gas"])
		resGrav = int32(viewer.Resources["graviton_cores"])
	}

	// 1. Units (strict server-side Fog of War filtering)
	c.unitOffsets = c.unitOffsets[:0]
	for _, u := range m.Units {
		if u == nil || u.Agent == nil || u.Agent.IsDestroyed || u.Agent.IsDocked {
			continue
		}
		a := u.Agent
		vis := ai.VisibilityClear
		if a.FactionID != viewerFaction && m.Config.Ruleset.FogOfWarEnabled {
			if fm, ok := m.VisCache[viewerFaction]; ok {
				vis = fm[a.ID]
			} else {
				vis = ai.VisibilityShrouded
			}
		}
		if vis == ai.VisibilityShrouded {
			continue // Never leak shrouded enemies over the wire
		}

		unitClassStr := a.UnitClass
		aiStateStr := a.Intent.AIState
		doctrineStr := a.Intent.ActiveDoctrine
		var shF, shR, shP, shS, huF, huR, huP, huS, shBase, huBase float32
		var curAmmo, maxAmmo int32
		var umbrellaActive bool
		var umbrellaR, umbrellaArc float32
		var cargoRatio float32
		var cargoRes BasicMatch.ResourceType
		var visRange int32
		var sensRange float32
		var isFiring bool

		if vis == ai.VisibilityClear {
			shF, shR, shP, shS = float32(a.Shields.Front), float32(a.Shields.Rear), float32(a.Shields.Port), float32(a.Shields.Starboard)
			huF, huR, huP, huS = float32(a.Hull.Front), float32(a.Hull.Rear), float32(a.Hull.Port), float32(a.Hull.Starboard)
			shBase, huBase = float32(a.ShieldBase), float32(a.HullBase)
			curAmmo, maxAmmo = int32(a.CurrentAmmo), int32(a.MaxAmmo)
			umbrellaActive = a.UmbrellaActive
			if a.Config != nil {
				umbrellaR = float32(a.Config.EffectivePayloadConfig.UmbrellaRadius)
				umbrellaArc = float32(a.Config.EffectivePayloadConfig.UmbrellaArcDeg)
				if a.FactionID == viewerFaction {
					visRange = int32(a.Config.VisionRange)
					sensRange = float32(a.Config.SensorRange)
				}
			}
			if a.MaxCargoLoad > 0 {
				cargoRatio = float32(a.CargoLoad) / float32(a.MaxCargoLoad)
				cargoRes = resourceKeyToEnum(a.CargoResourceKey)
			}
			isFiring = a.Intent.WantsFire || u.BeamActiveTicks > 0
		} else {
			// Pinged radar blip: expose only position, faction, and weight class
			unitClassStr = "radar_blip"
			aiStateStr = ""
			doctrineStr = ""
		}

		idOff := b.CreateString(a.ID)
		clsOff := b.CreateString(unitClassStr)
		facOff := b.CreateString(a.FactionID)
		stateOff := b.CreateString(aiStateStr)
		docOff := b.CreateString(doctrineStr)

		BasicMatch.BMUnitStart(b)
		BasicMatch.BMUnitAddId(b, idOff)
		BasicMatch.BMUnitAddUnitClass(b, clsOff)
		BasicMatch.BMUnitAddFactionId(b, facOff)
		BasicMatch.BMUnitAddWeightClass(b, byte(a.WeightClass))
		BasicMatch.BMUnitAddBattalionId(b, int32(a.BattalionID))
		BasicMatch.BMUnitAddSquadId(b, int32(a.SquadID))
		BasicMatch.BMUnitAddIsSquadLeader(b, a.IsSquadLeader)
		BasicMatch.BMUnitAddIsFlagship(b, a.IsFlagship)
		BasicMatch.BMUnitAddPos(b, BasicMatch.CreateVec2(b, float32(a.Pos.X), float32(a.Pos.Y)))
		BasicMatch.BMUnitAddVel(b, BasicMatch.CreateVec2(b, float32(a.Vel.X), float32(a.Vel.Y)))
		BasicMatch.BMUnitAddAngle(b, float32(a.Angle))
		BasicMatch.BMUnitAddShields(b, BasicMatch.CreateShields(b, shF, shR, shP, shS))
		BasicMatch.BMUnitAddHull(b, BasicMatch.CreateHull(b, huF, huR, huP, huS))
		BasicMatch.BMUnitAddShieldBase(b, shBase)
		BasicMatch.BMUnitAddHullBase(b, huBase)
		BasicMatch.BMUnitAddVisibility(b, BasicMatch.VisibilityLevel(vis))
		BasicMatch.BMUnitAddAiState(b, stateOff)
		BasicMatch.BMUnitAddActiveDoctrine(b, docOff)
		BasicMatch.BMUnitAddIsFiring(b, isFiring)
		BasicMatch.BMUnitAddCurrentAmmo(b, curAmmo)
		BasicMatch.BMUnitAddMaxAmmo(b, maxAmmo)
		BasicMatch.BMUnitAddIsStealthed(b, a.StealthActive || a.EnvStealthed || a.CloakedByJammer)
		BasicMatch.BMUnitAddIsBolted(b, a.IsStationaryBolted)
		BasicMatch.BMUnitAddUmbrellaActive(b, umbrellaActive)
		BasicMatch.BMUnitAddUmbrellaRadius(b, umbrellaR)
		BasicMatch.BMUnitAddUmbrellaArcDeg(b, umbrellaArc)
		BasicMatch.BMUnitAddCargoRatio(b, cargoRatio)
		BasicMatch.BMUnitAddCargoResource(b, cargoRes)
		BasicMatch.BMUnitAddVisionRange(b, visRange)
		BasicMatch.BMUnitAddSensorRange(b, sensRange)
		c.unitOffsets = append(c.unitOffsets, BasicMatch.BMUnitEnd(b))
	}
	unitsVec := finishOffsetVector(b, c.unitOffsets, BasicMatch.BMServerStateStartUnitsVector)

	// 2. Projectiles
	c.projOffsets = c.projOffsets[:0]
	for _, p := range m.Projectiles {
		facOff := b.CreateString(p.FactionID)
		payOff := b.CreateString(p.PayloadType)
		BasicMatch.BMProjectileStart(b)
		BasicMatch.BMProjectileAddId(b, p.ID)
		BasicMatch.BMProjectileAddFactionId(b, facOff)
		BasicMatch.BMProjectileAddPayloadType(b, payOff)
		BasicMatch.BMProjectileAddPos(b, BasicMatch.CreateVec2(b, float32(p.Pos.X), float32(p.Pos.Y)))
		BasicMatch.BMProjectileAddVel(b, BasicMatch.CreateVec2(b, float32(p.Vel.X), float32(p.Vel.Y)))
		c.projOffsets = append(c.projOffsets, BasicMatch.BMProjectileEnd(b))
	}
	projsVec := finishOffsetVector(b, c.projOffsets, BasicMatch.BMServerStateStartProjectilesVector)

	// 3. Continuous Raycast Beams
	c.beamOffsets = c.beamOffsets[:0]
	for _, bm := range m.Beams {
		facOff := b.CreateString(bm.FactionID)
		BasicMatch.BMBeamStart(b)
		BasicMatch.BMBeamAddId(b, bm.ID)
		BasicMatch.BMBeamAddFactionId(b, facOff)
		BasicMatch.BMBeamAddOrigin(b, BasicMatch.CreateVec2(b, float32(bm.Origin.X), float32(bm.Origin.Y)))
		BasicMatch.BMBeamAddEndPos(b, BasicMatch.CreateVec2(b, float32(bm.EndPos.X), float32(bm.EndPos.Y)))
		BasicMatch.BMBeamAddWidth(b, float32(bm.Width))
		BasicMatch.BMBeamAddPiercing(b, bm.Piercing)
		c.beamOffsets = append(c.beamOffsets, BasicMatch.BMBeamEnd(b))
	}
	beamsVec := finishOffsetVector(b, c.beamOffsets, BasicMatch.BMServerStateStartBeamsVector)

	// 4. Cryo Clouds
	c.cryoOffsets = c.cryoOffsets[:0]
	for _, cc := range m.CryoClouds {
		facOff := b.CreateString(cc.FactionID)
		BasicMatch.BMCryoCloudStart(b)
		BasicMatch.BMCryoCloudAddId(b, cc.ID)
		BasicMatch.BMCryoCloudAddFactionId(b, facOff)
		BasicMatch.BMCryoCloudAddPos(b, BasicMatch.CreateVec2(b, float32(cc.Pos.X), float32(cc.Pos.Y)))
		BasicMatch.BMCryoCloudAddRadius(b, float32(cc.Radius))
		BasicMatch.BMCryoCloudAddRemainingTicks(b, uint16(cc.RemainingTicks))
		c.cryoOffsets = append(c.cryoOffsets, BasicMatch.BMCryoCloudEnd(b))
	}
	cryosVec := finishOffsetVector(b, c.cryoOffsets, BasicMatch.BMServerStateStartCryoCloudsVector)

	// 5. Vortex Mines (enemy un-triggered mines hidden until triggered)
	c.mineOffsets = c.mineOffsets[:0]
	for _, vm := range m.VortexMines {
		if vm.FactionID != viewerFaction && !vm.Triggered {
			continue
		}
		facOff := b.CreateString(vm.FactionID)
		BasicMatch.BMVortexMineStart(b)
		BasicMatch.BMVortexMineAddId(b, vm.ID)
		BasicMatch.BMVortexMineAddFactionId(b, facOff)
		BasicMatch.BMVortexMineAddPos(b, BasicMatch.CreateVec2(b, float32(vm.Pos.X), float32(vm.Pos.Y)))
		BasicMatch.BMVortexMineAddVortexRadius(b, float32(vm.VortexRadius))
		BasicMatch.BMVortexMineAddTriggered(b, vm.Triggered)
		BasicMatch.BMVortexMineAddRemainingTicks(b, uint16(vm.RemainingVortexTicks))
		c.mineOffsets = append(c.mineOffsets, BasicMatch.BMVortexMineEnd(b))
	}
	minesVec := finishOffsetVector(b, c.mineOffsets, BasicMatch.BMServerStateStartVortexMinesVector)

	// 6. Wormholes
	c.wormOffsets = c.wormOffsets[:0]
	for _, wh := range m.Wormholes {
		facOff := b.CreateString(wh.FactionID)
		BasicMatch.BMWormholeStart(b)
		BasicMatch.BMWormholeAddId(b, wh.ID)
		BasicMatch.BMWormholeAddFactionId(b, facOff)
		BasicMatch.BMWormholeAddOriginPos(b, BasicMatch.CreateVec2(b, float32(wh.OriginPos.X), float32(wh.OriginPos.Y)))
		BasicMatch.BMWormholeAddExitPos(b, BasicMatch.CreateVec2(b, float32(wh.ExitPos.X), float32(wh.ExitPos.Y)))
		BasicMatch.BMWormholeAddRadius(b, float32(wh.Radius))
		BasicMatch.BMWormholeAddRemainingTicks(b, uint16(wh.RemainingTicks))
		BasicMatch.BMWormholeAddIsEmergencyTow(b, wh.IsEmergencyTow)
		c.wormOffsets = append(c.wormOffsets, BasicMatch.BMWormholeEnd(b))
	}
	wormsVec := finishOffsetVector(b, c.wormOffsets, BasicMatch.BMServerStateStartWormholesVector)

	// 7. Discovered Resource Nodes
	c.nodeOffsets = c.nodeOffsets[:0]
	for _, rn := range m.ResourceNodes {
		if rn == nil || rn.View == nil {
			continue
		}
		if m.Config.Ruleset.FogOfWarEnabled && !rn.View.DiscoveredBy[viewerFaction] {
			continue
		}
		BasicMatch.BMResourceNodeStart(b)
		BasicMatch.BMResourceNodeAddId(b, rn.View.ID)
		BasicMatch.BMResourceNodeAddResourceType(b, resourceKeyToEnum(rn.View.ResourceKey))
		BasicMatch.BMResourceNodeAddPos(b, BasicMatch.CreateVec2(b, float32(rn.View.Pos.X), float32(rn.View.Pos.Y)))
		BasicMatch.BMResourceNodeAddRadius(b, float32(rn.View.Radius))
		BasicMatch.BMResourceNodeAddCurrentStock(b, int32(rn.View.CurrentStock))
		BasicMatch.BMResourceNodeAddMaxCapacity(b, int32(rn.MaxCapacity))
		BasicMatch.BMResourceNodeAddDepleted(b, rn.View.Depleted)
		c.nodeOffsets = append(c.nodeOffsets, BasicMatch.BMResourceNodeEnd(b))
	}
	nodesVec := finishOffsetVector(b, c.nodeOffsets, BasicMatch.BMServerStateStartResourceNodesVector)

	// 8. Battlefield Wreckage Fields
	c.wreckOffsets = c.wreckOffsets[:0]
	for _, wf := range m.Wrecks {
		if wf == nil || wf.View == nil || wf.View.FullySalvaged {
			continue
		}
		clsOff := b.CreateString(wf.DestroyedUnitClass)
		BasicMatch.BMWreckFieldStart(b)
		BasicMatch.BMWreckFieldAddId(b, wf.View.ID)
		BasicMatch.BMWreckFieldAddUnitClass(b, clsOff)
		BasicMatch.BMWreckFieldAddWeightClass(b, byte(wf.WeightClass))
		BasicMatch.BMWreckFieldAddPos(b, BasicMatch.CreateVec2(b, float32(wf.View.Pos.X), float32(wf.View.Pos.Y)))
		BasicMatch.BMWreckFieldAddStructuralMetal(b, int32(wf.View.StructuralMetal))
		BasicMatch.BMWreckFieldAddStructuralOre(b, int32(wf.View.StructuralOre))
		BasicMatch.BMWreckFieldAddHasPremadeAmmo(b, wf.View.HasPremadeAmmo())
		c.wreckOffsets = append(c.wreckOffsets, BasicMatch.BMWreckFieldEnd(b))
	}
	wrecksVec := finishOffsetVector(b, c.wreckOffsets, BasicMatch.BMServerStateStartWrecksVector)

	// 9. Viewer's Docked Ships (Flagship & Battalion Bays)
	c.dockedOffsets = c.dockedOffsets[:0]
	if viewer != nil {
		for carrierID, bay := range viewer.Bays {
			if bay == nil {
				continue
			}
			for _, ds := range bay.Docked {
				if ds == nil || ds.Unit == nil || ds.Unit.Agent == nil {
					continue
				}
				da := ds.Unit.Agent
				uidOff := b.CreateString(da.ID)
				clsOff := b.CreateString(da.UnitClass)
				carOff := b.CreateString(carrierID)
				BasicMatch.BMDockedShipStart(b)
				BasicMatch.BMDockedShipAddUnitId(b, uidOff)
				BasicMatch.BMDockedShipAddUnitClass(b, clsOff)
				BasicMatch.BMDockedShipAddWeightClass(b, byte(da.WeightClass))
				BasicMatch.BMDockedShipAddSquadId(b, int32(da.SquadID))
				BasicMatch.BMDockedShipAddBattalionId(b, int32(da.BattalionID))
				BasicMatch.BMDockedShipAddCarrierId(b, carOff)
				BasicMatch.BMDockedShipAddIsFlagshipBay(b, bay.IsFlagship)
				BasicMatch.BMDockedShipAddRepairRemainingTicks(b, int32(ds.RepairRemainingTicks))
				BasicMatch.BMDockedShipAddTotalRepairTicks(b, int32(ds.TotalRepairTicks))
				BasicMatch.BMDockedShipAddRepairComplete(b, ds.RepairComplete)
				c.dockedOffsets = append(c.dockedOffsets, BasicMatch.BMDockedShipEnd(b))
			}
		}
	}
	dockedVec := finishOffsetVector(b, c.dockedOffsets, BasicMatch.BMServerStateStartDockedShipsVector)

	// 10. Reactive Event Bus Tactical Logs (last 12 relevant to viewer)
	c.logOffsets = c.logOffsets[:0]
	if m.EventBus != nil && len(m.EventBus.RecentLogs) > 0 {
		start := len(m.EventBus.RecentLogs) - 12
		if start < 0 {
			start = 0
		}
		for _, entry := range m.EventBus.RecentLogs[start:] {
			if entry.FactionID != "" && entry.FactionID != viewerFaction {
				continue
			}
			facOff := b.CreateString(entry.FactionID)
			kindOff := b.CreateString(string(entry.Kind))
			msgOff := b.CreateString(entry.Message)
			BasicMatch.BMEventLogStart(b)
			BasicMatch.BMEventLogAddTick(b, entry.Tick)
			BasicMatch.BMEventLogAddFactionId(b, facOff)
			BasicMatch.BMEventLogAddKind(b, kindOff)
			BasicMatch.BMEventLogAddMessage(b, msgOff)
			c.logOffsets = append(c.logOffsets, BasicMatch.BMEventLogEnd(b))
		}
	}
	logsVec := finishOffsetVector(b, c.logOffsets, BasicMatch.BMServerStateStartEventLogsVector)

	// 11. Universal Environment Objects (sent periodically or when dynamic objects move)
	var envVec flatbuffers.UOffsetT
	if includeEnv && m.EnvWorld != nil {
		envVec = c.encodeEnvObjects(b, m.EnvWorld)
	}

	yourFacOff := b.CreateString(viewerFaction)
	yourFlagOff := b.CreateString(flagshipID)
	presetOff := b.CreateString(enemyPresetName)
	winnerOff := b.CreateString(m.WinningFaction)

	BasicMatch.BMServerStateStart(b)
	BasicMatch.BMServerStateAddTick(b, m.Tick)
	BasicMatch.BMServerStateAddArenaWidth(b, float32(m.ArenaWidth))
	BasicMatch.BMServerStateAddArenaHeight(b, float32(m.ArenaHeight))
	BasicMatch.BMServerStateAddYourFactionId(b, yourFacOff)
	BasicMatch.BMServerStateAddYourFlagshipId(b, yourFlagOff)
	BasicMatch.BMServerStateAddEnemyPresetName(b, presetOff)
	BasicMatch.BMServerStateAddResources(b, BasicMatch.CreateResourceStock(b, resMetal, resOre, resIso, resPlasma, resGrav))
	BasicMatch.BMServerStateAddUnits(b, unitsVec)
	BasicMatch.BMServerStateAddProjectiles(b, projsVec)
	BasicMatch.BMServerStateAddBeams(b, beamsVec)
	BasicMatch.BMServerStateAddCryoClouds(b, cryosVec)
	BasicMatch.BMServerStateAddVortexMines(b, minesVec)
	BasicMatch.BMServerStateAddWormholes(b, wormsVec)
	BasicMatch.BMServerStateAddResourceNodes(b, nodesVec)
	BasicMatch.BMServerStateAddWrecks(b, wrecksVec)
	BasicMatch.BMServerStateAddDockedShips(b, dockedVec)
	BasicMatch.BMServerStateAddEventLogs(b, logsVec)
	if envVec != 0 {
		BasicMatch.BMServerStateAddEnvObjects(b, envVec)
	}
	BasicMatch.BMServerStateAddIsGameOver(b, m.IsGameOver)
	BasicMatch.BMServerStateAddWinningFaction(b, winnerOff)
	root := BasicMatch.BMServerStateEnd(b)

	b.Finish(root)
	finished := b.FinishedBytes()
	out := make([]byte, len(finished))
	copy(out, finished)
	return out
}

func (c *Codec) encodeEnvObjects(b *flatbuffers.Builder, envWorld *envphysics.World) flatbuffers.UOffsetT {
	c.envObjOffsets = c.envObjOffsets[:0]
	for _, obj := range envWorld.Objects {
		if obj == nil {
			continue
		}
		c.envCompOffsets = c.envCompOffsets[:0]
		for _, comp := range obj.Components {
			colorOff := b.CreateString(comp.ColorHex)
			BasicMatch.BMEnvComponentStart(b)
			BasicMatch.BMEnvComponentAddId(b, comp.ID)
			BasicMatch.BMEnvComponentAddKind(b, envCompKindToEnum(comp.Kind))
			BasicMatch.BMEnvComponentAddPos(b, BasicMatch.CreateVec2(b, float32(comp.Pos.X), float32(comp.Pos.Y)))
			BasicMatch.BMEnvComponentAddVel(b, BasicMatch.CreateVec2(b, float32(comp.Vel.X), float32(comp.Vel.Y)))
			BasicMatch.BMEnvComponentAddRadius(b, float32(comp.Radius))
			BasicMatch.BMEnvComponentAddInnerRadius(b, float32(comp.InnerRadius))
			BasicMatch.BMEnvComponentAddIsNode(b, comp.IsNode)
			BasicMatch.BMEnvComponentAddResourceType(b, resourceKeyToEnum(comp.ResourceKey))
			BasicMatch.BMEnvComponentAddColorHex(b, colorOff)
			c.envCompOffsets = append(c.envCompOffsets, BasicMatch.BMEnvComponentEnd(b))
		}
		compsVec := finishOffsetVector(b, c.envCompOffsets, BasicMatch.BMEnvObjectStartComponentsVector)

		BasicMatch.BMEnvObjectStart(b)
		BasicMatch.BMEnvObjectAddId(b, obj.ID)
		BasicMatch.BMEnvObjectAddBlueprintId(b, int32(obj.BlueprintID))
		BasicMatch.BMEnvObjectAddObjectType(b, envObjTypeToEnum(obj.ObjectType))
		BasicMatch.BMEnvObjectAddPos(b, BasicMatch.CreateVec2(b, float32(obj.Center.X), float32(obj.Center.Y)))
		BasicMatch.BMEnvObjectAddVel(b, BasicMatch.CreateVec2(b, float32(obj.Vel.X), float32(obj.Vel.Y)))
		BasicMatch.BMEnvObjectAddAngle(b, float32(obj.Angle))
		BasicMatch.BMEnvObjectAddBoundingRadius(b, float32(obj.BoundingRadius))
		BasicMatch.BMEnvObjectAddParentObjectId(b, obj.ParentObjectID)
		BasicMatch.BMEnvObjectAddOrbitRadius(b, float32(obj.OrbitRadius))
		BasicMatch.BMEnvObjectAddComponents(b, compsVec)
		c.envObjOffsets = append(c.envObjOffsets, BasicMatch.BMEnvObjectEnd(b))
	}
	return finishOffsetVector(b, c.envObjOffsets, BasicMatch.BMServerStateStartEnvObjectsVector)
}

func finishOffsetVector(
	b *flatbuffers.Builder,
	offsets []flatbuffers.UOffsetT,
	startFn func(*flatbuffers.Builder, int) flatbuffers.UOffsetT,
) flatbuffers.UOffsetT {
	startFn(b, len(offsets))
	for i := len(offsets) - 1; i >= 0; i-- {
		b.PrependUOffsetT(offsets[i])
	}
	return b.EndVector(len(offsets))
}

// DecodeClientCommand parses an upstream binary BMClientCommand message.
func DecodeClientCommand(payload []byte) (DecodedCommand, error) {
	if len(payload) < 8 {
		return DecodedCommand{}, ErrInvalidCommandPayload
	}
	cmd := BasicMatch.GetRootAsBMClientCommand(payload, 0)
	return DecodedCommand{
		Command:     cmd.Command(),
		W:           cmd.W(),
		S:           cmd.S(),
		A:           cmd.A(),
		D:           cmd.D(),
		Boost:       cmd.Boost(),
		Angle:       float64(cmd.Angle()),
		IsFiring:    cmd.IsFiring(),
		SquadID:     int(cmd.SquadId()),
		BattalionID: int(cmd.BattalionId()),
		UnitID:      string(cmd.UnitId()),
		CarrierID:   string(cmd.CarrierId()),
	}, nil
}
