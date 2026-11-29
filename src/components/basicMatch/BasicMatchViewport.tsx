import React, { useEffect, useRef, useState, useCallback } from 'react';
import * as flatbuffers from 'flatbuffers';
import { WS_BASE_URL } from '../../config';
import { useSettingsStore } from '../../config/settingsStore';
import { BMServerState } from '../../generated/basic-match/bmserver-state';
import { BMClientCommand } from '../../generated/basic-match/bmclient-command';
import { ClientCommandType } from '../../generated/basic-match/client-command-type';
import { VisibilityLevel } from '../../generated/basic-match/visibility-level';
import { ResourceType } from '../../generated/basic-match/resource-type';
import { RenderableEnvObject } from '../../utils/envRenderer';
import { createViewportRenderer } from '../../renderer/createRenderer';
import { getUnitSpriteSize } from '../../renderer/spriteRegistry';
import { getInterpolatedUnits, getInterpolatedUnitById } from '../../renderer/interpolation';
import { useFlightControls } from '../../hooks/useFlightControls';
import type {
  RenderBeam,
  RenderCryoCloud,
  RenderProjectile,
  RenderRadarBlip,
  RenderResourceNode,
  RenderUnit,
  RenderUnitBar,
  RenderUnitLabel,
  RenderUnitRangeCircle,
  RenderVortexMine,
  RenderWormhole,
  RenderWreckField,
  ViewportFrameState,
  ViewportRenderer,
} from '../../renderer/viewportRenderer';
import { TacticalRadar } from '../common/TacticalRadar';
import {
  RADAR_REDRAW_INTERVAL_MS,
  RadarUnit,
  renderTacticalRadar,
} from '../common/radarRenderer';

export interface BasicMatchViewportProps {
  mapId: number;
  playerId: number;
  loadoutIndex: number;
  onExitToMenu: () => void;
  onOpenGarage: () => void;
  onChangeLoadout?: () => void;
}

interface HudResourceStock {
  metal: number;
  ore: number;
  isotopes: number;
  plasmaGas: number;
  gravitonCores: number;
}

interface HudDockedShip {
  unitId: string;
  unitClass: string;
  weightClass: number;
  squadId: number;
  battalionId: number;
  carrierId: string;
  isFlagshipBay: boolean;
  repairRemainingTicks: number;
  totalRepairTicks: number;
  repairComplete: boolean;
}

interface HudEventLog {
  tick: number;
  kind: string;
  message: string;
}

interface HudShieldState {
  front: number;
  rear: number;
  port: number;
  starboard: number;
}

interface HudTelemetryState {
  fps: number;
  zoomPercent: number;
  totalActive: number;
  pilotedAlive: boolean;
  shields: HudShieldState | null;
}

const round1 = (v: number | undefined): number => Math.round((v || 0) * 10) / 10;

interface ParsedBMUnit {
  id: string;
  unitClass: string;
  factionId: string;
  weightClass: number;
  squadId: number;
  isLeader: boolean;
  isFlagship: boolean;
  pos: { x: number; y: number };
  vel: { x: number; y: number };
  angle: number;
  shields: { front: number; rear: number; port: number; starboard: number };
  shieldBase: number;
  shieldRatio: number;
  hullRatio: number;
  visibility: VisibilityLevel;
  aiState: string;
  isFiring: boolean;
  currentAmmo: number;
  maxAmmo: number;
  isStealthed: boolean;
  isBolted: boolean;
  umbrellaActive: boolean;
  umbrellaRadius: number;
  umbrellaArcDeg: number;
  cargoRatio: number;
  cargoResource: ResourceType;
  visionRange: number;
  sensorRange: number;
}

interface ParsedBMState {
  tick: number;
  arenaWidth: number;
  arenaHeight: number;
  yourFactionId: string;
  yourFlagshipId: string;
  enemyPresetName: string;
  isGameOver: boolean;
  winningFaction: string;
  friendlyAlive: number;
  resources: HudResourceStock;
  dockedShips: HudDockedShip[];
  eventLogs: HudEventLog[];
  units: ParsedBMUnit[];
  projectiles: { x: number; y: number; vx: number; vy: number; factionId: string; payloadType: string }[];
  beams: { ox: number; oy: number; ex: number; ey: number; width: number; factionId: string; piercing: boolean }[];
  cryoClouds: { id: number; x: number; y: number; r: number; remainingTicks: number; factionId: string }[];
  vortexMines: { x: number; y: number; r: number; triggered: boolean; factionId: string }[];
  wormholes: { ox: number; oy: number; ex: number; ey: number; r: number; factionId: string; isTow: boolean }[];
  resourceNodes: { id: number; type: ResourceType; x: number; y: number; r: number; stock: number; max: number; depleted: boolean }[];
  wrecks: { id: number; x: number; y: number; weightClass: number; hasAmmo: boolean; metal: number }[];
}

const GRID_SPACING = 500;
const MIN_ZOOM = 0.2;
const MAX_ZOOM = 1.5;
const DEFAULT_ZOOM = 0.75;

const lerpAngleShort = (from: number, to: number, t: number): number => {
  const twoPi = Math.PI * 2;
  let diff = (to - from) % twoPi;
  if (diff > Math.PI) diff -= twoPi;
  if (diff < -Math.PI) diff += twoPi;
  return from + diff * t;
};

const RESOURCE_COLORS: Record<number, string> = {
  [ResourceType.Metal]: '#94a3b8',
  [ResourceType.Ore]: '#d97706',
  [ResourceType.Isotopes]: '#34d399',
  [ResourceType.PlasmaGas]: '#c084fc',
  [ResourceType.GravitonCores]: '#38bdf8',
};

const RESOURCE_LABELS: Record<number, string> = {
  [ResourceType.Metal]: 'MTL',
  [ResourceType.Ore]: 'ORE',
  [ResourceType.Isotopes]: 'ISO',
  [ResourceType.PlasmaGas]: 'PLS',
  [ResourceType.GravitonCores]: 'GRV',
};

const formatClassShort = (cls: string) =>
  cls
    .split('_')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ');

function unpackBMServerState(buf: ArrayBuffer): {
  state: ParsedBMState;
  envObjects: RenderableEnvObject[] | null;
} {
  const bb = new flatbuffers.ByteBuffer(new Uint8Array(buf));
  const st = BMServerState.getRootAsBMServerState(bb);

  const yourFactionId = st.yourFactionId() || 'factionA';
  const units: ParsedBMUnit[] = [];
  let friendlyAlive = 0;

  for (let i = 0; i < st.unitsLength(); i++) {
    const u = st.units(i);
    if (!u) continue;
    const pos = u.pos();
    const vel = u.vel();
    const sh = u.shields();
    const hu = u.hull();
    const shBase = u.shieldBase() || 1;
    const huBase = u.hullBase() || 1;
    const shF = sh ? sh.front() : 0;
    const shR = sh ? sh.rear() : 0;
    const shP = sh ? sh.port() : 0;
    const shS = sh ? sh.starboard() : 0;
    const shTotal = shF + shR + shP + shS;
    const huTotal = hu ? hu.front() + hu.rear() + hu.port() + hu.starboard() : 0;
    const fid = u.factionId() || '';
    if (fid === yourFactionId) friendlyAlive++;

    units.push({
      id: u.id() || '',
      unitClass: u.unitClass() || '',
      factionId: fid,
      weightClass: u.weightClass(),
      squadId: u.squadId(),
      isLeader: u.isSquadLeader(),
      isFlagship: u.isFlagship(),
      pos: { x: pos ? pos.x() : 0, y: pos ? pos.y() : 0 },
      vel: { x: vel ? vel.x() : 0, y: vel ? vel.y() : 0 },
      angle: u.angle(),
      shields: { front: shF, rear: shR, port: shP, starboard: shS },
      shieldBase: u.shieldBase(),
      shieldRatio: Math.max(0, Math.min(1, shTotal / (shBase * 4))),
      hullRatio: Math.max(0, Math.min(1, huTotal / (huBase * 4))),
      visibility: u.visibility(),
      aiState: u.aiState() || '',
      isFiring: u.isFiring(),
      currentAmmo: u.currentAmmo(),
      maxAmmo: u.maxAmmo(),
      isStealthed: u.isStealthed(),
      isBolted: u.isBolted(),
      umbrellaActive: u.umbrellaActive(),
      umbrellaRadius: u.umbrellaRadius() || 125,
      umbrellaArcDeg: u.umbrellaArcDeg() || 180,
      cargoRatio: u.cargoRatio(),
      cargoResource: u.cargoResource(),
      visionRange: u.visionRange(),
      sensorRange: u.sensorRange(),
    });
  }

  const projectiles = [];
  for (let i = 0; i < st.projectilesLength(); i++) {
    const p = st.projectiles(i);
    if (!p) continue;
    const pos = p.pos();
    const vel = p.vel();
    projectiles.push({
      x: pos ? pos.x() : 0,
      y: pos ? pos.y() : 0,
      vx: vel ? vel.x() : 0,
      vy: vel ? vel.y() : 0,
      factionId: p.factionId() || '',
      payloadType: p.payloadType() || 'kinetic_laser',
    });
  }

  const beams = [];
  for (let i = 0; i < st.beamsLength(); i++) {
    const bm = st.beams(i);
    if (!bm) continue;
    const o = bm.origin();
    const e = bm.endPos();
    beams.push({
      ox: o ? o.x() : 0,
      oy: o ? o.y() : 0,
      ex: e ? e.x() : 0,
      ey: e ? e.y() : 0,
      width: bm.width() || 16,
      factionId: bm.factionId() || '',
      piercing: bm.piercing(),
    });
  }

  const cryoClouds = [];
  for (let i = 0; i < st.cryoCloudsLength(); i++) {
    const cc = st.cryoClouds(i);
    if (!cc) continue;
    const p = cc.pos();
    cryoClouds.push({
      id: Number(cc.id()),
      x: p ? p.x() : 0,
      y: p ? p.y() : 0,
      r: cc.radius(),
      remainingTicks: cc.remainingTicks(),
      factionId: cc.factionId() || '',
    });
  }

  const vortexMines = [];
  for (let i = 0; i < st.vortexMinesLength(); i++) {
    const vm = st.vortexMines(i);
    if (!vm) continue;
    const p = vm.pos();
    vortexMines.push({
      x: p ? p.x() : 0,
      y: p ? p.y() : 0,
      r: vm.vortexRadius(),
      triggered: vm.triggered(),
      factionId: vm.factionId() || '',
    });
  }

  const wormholes = [];
  for (let i = 0; i < st.wormholesLength(); i++) {
    const wh = st.wormholes(i);
    if (!wh) continue;
    const o = wh.originPos();
    const e = wh.exitPos();
    wormholes.push({
      ox: o ? o.x() : 0,
      oy: o ? o.y() : 0,
      ex: e ? e.x() : 0,
      ey: e ? e.y() : 0,
      r: wh.radius(),
      factionId: wh.factionId() || '',
      isTow: wh.isEmergencyTow(),
    });
  }

  const resourceNodes = [];
  for (let i = 0; i < st.resourceNodesLength(); i++) {
    const rn = st.resourceNodes(i);
    if (!rn) continue;
    const p = rn.pos();
    resourceNodes.push({
      id: rn.id(),
      type: rn.resourceType(),
      x: p ? p.x() : 0,
      y: p ? p.y() : 0,
      r: rn.radius(),
      stock: rn.currentStock(),
      max: rn.maxCapacity(),
      depleted: rn.depleted(),
    });
  }

  const wrecks = [];
  for (let i = 0; i < st.wrecksLength(); i++) {
    const wf = st.wrecks(i);
    if (!wf) continue;
    const p = wf.pos();
    wrecks.push({
      id: wf.id(),
      x: p ? p.x() : 0,
      y: p ? p.y() : 0,
      weightClass: wf.weightClass(),
      hasAmmo: wf.hasPremadeAmmo(),
      metal: wf.structuralMetal(),
    });
  }

  let envObjects: RenderableEnvObject[] | null = null;
  if (st.envObjectsLength() > 0) {
    envObjects = [];
    for (let i = 0; i < st.envObjectsLength(); i++) {
      const eo = st.envObjects(i);
      if (!eo) continue;
      const p = eo.pos();
      const v = eo.vel();
      const components = [];
      for (let j = 0; j < eo.componentsLength(); j++) {
        const c = eo.components(j);
        if (!c) continue;
        const cp = c.pos();
        const cv = c.vel();
        components.push({
          id: c.id(),
          kind: c.kind(),
          pos: { x: cp ? cp.x() : 0, y: cp ? cp.y() : 0 },
          vel: { x: cv ? cv.x() : 0, y: cv ? cv.y() : 0 },
          radius: c.radius(),
          innerRadius: c.innerRadius(),
          isNode: c.isNode(),
          resourceType: c.resourceType(),
          colorHex: c.colorHex() || '#334155',
        });
      }
      envObjects.push({
        id: eo.id(),
        blueprintId: eo.blueprintId(),
        objectType: eo.objectType(),
        pos: { x: p ? p.x() : 0, y: p ? p.y() : 0 },
        vel: { x: v ? v.x() : 0, y: v ? v.y() : 0 },
        angle: eo.angle(),
        boundingRadius: eo.boundingRadius(),
        parentObjectId: eo.parentObjectId(),
        orbitRadius: eo.orbitRadius(),
        components,
      });
    }
  }

  const res = st.resources();
  const resources: HudResourceStock = res
    ? {
        metal: res.metal(),
        ore: res.ore(),
        isotopes: res.isotopes(),
        plasmaGas: res.plasmaGas(),
        gravitonCores: res.gravitonCores(),
      }
    : { metal: 0, ore: 0, isotopes: 0, plasmaGas: 0, gravitonCores: 0 };

  const dockedShips: HudDockedShip[] = [];
  for (let i = 0; i < st.dockedShipsLength(); i++) {
    const ds = st.dockedShips(i);
    if (!ds) continue;
    dockedShips.push({
      unitId: ds.unitId() || '',
      unitClass: ds.unitClass() || '',
      weightClass: ds.weightClass(),
      squadId: ds.squadId(),
      battalionId: ds.battalionId(),
      carrierId: ds.carrierId() || '',
      isFlagshipBay: ds.isFlagshipBay(),
      repairRemainingTicks: ds.repairRemainingTicks(),
      totalRepairTicks: ds.totalRepairTicks(),
      repairComplete: ds.repairComplete(),
    });
  }

  const eventLogs: HudEventLog[] = [];
  for (let i = 0; i < st.eventLogsLength(); i++) {
    const lg = st.eventLogs(i);
    if (!lg) continue;
    eventLogs.push({
      tick: Number(lg.tick()),
      kind: lg.kind() || '',
      message: lg.message() || '',
    });
  }

  return {
    state: {
      tick: Number(st.tick()),
      arenaWidth: st.arenaWidth() || 12000,
      arenaHeight: st.arenaHeight() || 12000,
      yourFactionId,
      yourFlagshipId: st.yourFlagshipId() || '',
      enemyPresetName: st.enemyPresetName() || 'Enemy 100W Fleet',
      isGameOver: st.isGameOver(),
      winningFaction: st.winningFaction() || '',
      friendlyAlive,
      resources,
      dockedShips,
      eventLogs,
      units,
      projectiles,
      beams,
      cryoClouds,
      vortexMines,
      wormholes,
      resourceNodes,
      wrecks,
    },
    envObjects,
  };
}

export const BasicMatchViewport: React.FC<BasicMatchViewportProps> = ({
  mapId,
  playerId,
  loadoutIndex,
  onExitToMenu,
  onOpenGarage,
  onChangeLoadout,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const radarCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const wsRef = useRef<WebSocket | null>(null);

  // High-frequency 60Hz simulation state lives in refs with O(1) latest-frame coalescing
  const pendingBufferRef = useRef<ArrayBuffer | null>(null);
  const pendingTimestampRef = useRef<number>(0);
  const snapshotRef = useRef<ParsedBMState | null>(null);
  const cachedEnvObjectsRef = useRef<RenderableEnvObject[]>([]);
  const serverHistoryRef = useRef<{ timestamp: number; units: ParsedBMUnit[] }[]>([]);
  const cameraPosRef = useRef({ x: 6000, y: 6000 });
  const renderPosRef = useRef({ x: 6000, y: 6000 });
  const renderAngleRef = useRef<number>(0);
  const zoomRef = useRef<number>(DEFAULT_ZOOM);
  const isInitializedRef = useRef<boolean>(false);

  const rendererMode = useSettingsStore((s) => s.rendererMode);
  const resolutionScale = useSettingsStore((s) => s.resolutionScale);

  const [connected, setConnected] = useState(false);
  const [enemyPreset, setEnemyPreset] = useState('Loading 100W Fleet...');
  const [resources, setResources] = useState<HudResourceStock>({
    metal: 0,
    ore: 0,
    isotopes: 0,
    plasmaGas: 0,
    gravitonCores: 0,
  });
  const [dockedShips, setDockedShips] = useState<HudDockedShip[]>([]);
  const [eventLogs, setEventLogs] = useState<HudEventLog[]>([]);
  const [matchClock, setMatchClock] = useState('00:00');
  const [activeUnitCount, setActiveUnitCount] = useState(0);
  const [gameOver, setGameOver] = useState<{ over: boolean; winner: string }>({ over: false, winner: '' });
  const [telemetry, setTelemetry] = useState<HudTelemetryState>({
    fps: 60,
    zoomPercent: Math.round(DEFAULT_ZOOM * 100),
    totalActive: 0,
    pilotedAlive: true,
    shields: null,
  });

  const sendCommand = useCallback(
    (
      command: ClientCommandType,
      opts?: { squadId?: number; battalionId?: number; unitId?: string; carrierId?: string }
    ) => {
      const ws = wsRef.current;
      if (!ws || ws.readyState !== WebSocket.OPEN) return;

      if (command === ClientCommandType.ResetMatch) {
        pendingBufferRef.current = null;
        pendingTimestampRef.current = 0;
        snapshotRef.current = null;
        cachedEnvObjectsRef.current = [];
        serverHistoryRef.current = [];
        isInitializedRef.current = false;
      }

      const b = new flatbuffers.Builder(128);
      const unitOff = opts?.unitId ? b.createString(opts.unitId) : 0;
      const carrierOff = opts?.carrierId ? b.createString(opts.carrierId) : 0;

      BMClientCommand.startBMClientCommand(b);
      BMClientCommand.addCommand(b, command);
      if (opts?.squadId !== undefined) BMClientCommand.addSquadId(b, opts.squadId);
      if (opts?.battalionId !== undefined) BMClientCommand.addBattalionId(b, opts.battalionId);
      if (unitOff) BMClientCommand.addUnitId(b, unitOff);
      if (carrierOff) BMClientCommand.addCarrierId(b, carrierOff);
      const root = BMClientCommand.endBMClientCommand(b);
      b.finish(root);
      const raw = b.asUint8Array();
      const copy = new Uint8Array(raw.byteLength);
      copy.set(raw);
      ws.send(copy);
    },
    []
  );

  // Shared TDM/Sandbox flight controls (ship-relative WASD, LMB/Space fire, 35px deadzone, instant flush)
  const { keysRef, tickFlightInput, clearInputs } = useFlightControls<ParsedBMUnit>({
    canvasRef,
    cameraPosRef,
    zoomRef,
    canControl: !gameOver.over,
    resolvePilotedUnit: (units) => {
      const flagId = snapshotRef.current?.yourFlagshipId;
      if (!flagId) return undefined;
      return units.find((u) => u.id === flagId);
    },
    onSendInput: (payload) => {
      const ws = wsRef.current;
      if (!ws || ws.readyState !== WebSocket.OPEN) return false;

      const b = new flatbuffers.Builder(64);
      BMClientCommand.startBMClientCommand(b);
      BMClientCommand.addCommand(b, ClientCommandType.PilotInput);
      BMClientCommand.addW(b, !!payload.keys['w']);
      BMClientCommand.addS(b, !!payload.keys['s']);
      BMClientCommand.addA(b, !!payload.keys['a']);
      BMClientCommand.addD(b, !!payload.keys['d']);
      BMClientCommand.addBoost(b, false);
      BMClientCommand.addAngle(b, payload.angle);
      BMClientCommand.addIsFiring(b, payload.isFiring);
      const root = BMClientCommand.endBMClientCommand(b);
      b.finish(root);
      const raw = b.asUint8Array();
      const copy = new Uint8Array(raw.byteLength);
      copy.set(raw);
      ws.send(copy);
      return true;
    },
    onCustomKeyDown: (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return false;
      const k = e.key.toLowerCase();
      if (!e.repeat && k === 'r') {
        clearInputs();
        sendCommand(ClientCommandType.ResetMatch);
        return true;
      }
      if (['1', '2', '3', '4'].includes(k)) {
        const sq = Number(k);
        if (e.shiftKey) {
          sendCommand(ClientCommandType.RecallSquad, { squadId: sq });
        } else {
          sendCommand(ClientCommandType.DeploySquad, { squadId: sq });
        }
        return true;
      }
      if (k === '5') {
        sendCommand(ClientCommandType.DeployBattalion, { battalionId: 1 });
        return true;
      }
      if (k === '6') {
        sendCommand(ClientCommandType.DeployBattalion, { battalionId: 2 });
        return true;
      }
      return false;
    },
  });

  // WebSocket Connection with O(1) Latest-Frame Coalescing
  useEffect(() => {
    let closedByCleanup = false;
    pendingBufferRef.current = null;
    pendingTimestampRef.current = 0;
    snapshotRef.current = null;
    cachedEnvObjectsRef.current = [];
    serverHistoryRef.current = [];
    isInitializedRef.current = false;
    clearInputs();

    const url = `${WS_BASE_URL}/ws/basic-match?mapId=${mapId}&playerId=${playerId}&loadoutIndex=${loadoutIndex}`;
    const ws = new WebSocket(url);
    ws.binaryType = 'arraybuffer';
    wsRef.current = ws;

    ws.onopen = () => {
      if (closedByCleanup || wsRef.current !== ws) {
        ws.close();
        return;
      }
      setConnected(true);
    };

    ws.onmessage = (ev) => {
      if (closedByCleanup || wsRef.current !== ws) return;
      if (ev.data instanceof ArrayBuffer) {
        pendingBufferRef.current = ev.data;
        pendingTimestampRef.current = performance.now();
      }
    };

    ws.onclose = () => {
      if (wsRef.current === ws) {
        wsRef.current = null;
      }
      if (!closedByCleanup) {
        setConnected(false);
      }
    };

    return () => {
      closedByCleanup = true;
      pendingBufferRef.current = null;
      if (wsRef.current === ws) {
        wsRef.current = null;
      }
      ws.close();
    };
  }, [mapId, playerId, loadoutIndex, clearInputs]);

  // Shared ViewportRenderer (Ultra WebGL2 / Canvas2D) — Matching TDM's 60Hz Pipeline
  useEffect(() => {
    const canvas = canvasRef.current;
    const container = containerRef.current;
    if (!canvas || !container) return;

    let destroyed = false;
    let rafId = 0;
    let viewW = 1;
    let viewH = 1;

    const renderer: ViewportRenderer = createViewportRenderer();
    renderer.init(canvas, { backgroundColor: '#050811' });

    const syncSize = () => {
      if (destroyed) return;
      const r = container.getBoundingClientRect();
      viewW = Math.max(1, Math.floor(r.width));
      viewH = Math.max(1, Math.floor(r.height));
      renderer.resize(viewW, viewH);
    };
    syncSize();
    const resizeObserver = new ResizeObserver(syncSize);
    resizeObserver.observe(container);

    const liveUnitMap = new Map<string, ParsedBMUnit>();
    let lastRadarDrawMs = 0;
    let lastErrLogMs = 0;
    let lastTime = performance.now();
    let lastSnapTime = lastTime;
    let lastHudSyncTime = 0;
    let fpsAvg = 60;

    const renderLoop = () => {
      if (destroyed) return;
      rafId = requestAnimationFrame(renderLoop);

      try {
        const currentTime = performance.now();
        const rawDt = (currentTime - lastTime) / 1000;
        const dt = Math.min(Math.max(rawDt, 0.001), 0.1);
        lastTime = currentTime;

        if (rawDt > 0 && rawDt < 0.5) {
          fpsAvg = fpsAvg * 0.92 + (1 / rawDt) * 0.08;
        }
        const currentFps = Math.max(1, Math.round(fpsAvg));

        // 0. Decode ONLY the latest arrived binary frame (O(1) packet coalescing)
        const pendingBuf = pendingBufferRef.current;
        if (pendingBuf) {
          const snapTime = pendingTimestampRef.current || currentTime;
          pendingBufferRef.current = null;
          const unpacked = unpackBMServerState(pendingBuf);
          snapshotRef.current = unpacked.state;
          lastSnapTime = snapTime;

          if (unpacked.envObjects && unpacked.envObjects.length > 0) {
            cachedEnvObjectsRef.current = unpacked.envObjects;
          }

          const clearUnits = unpacked.state.units.filter(
            (u) => u.factionId === unpacked.state.yourFactionId || u.visibility === VisibilityLevel.Clear
          );
          if (clearUnits.length === 0) {
            serverHistoryRef.current = [];
            isInitializedRef.current = false;
          } else {
            serverHistoryRef.current.push({
              timestamp: snapTime,
              units: clearUnits,
            });
            if (serverHistoryRef.current.length > 20) {
              serverHistoryRef.current.shift();
            }
          }
        }

        const st = snapshotRef.current;
        if (!st) return;

        const mapW = st.arenaWidth || 12000;
        const mapH = st.arenaHeight || 12000;

        liveUnitMap.clear();
        const clearLiveUnits: ParsedBMUnit[] = [];
        const radarBlips: RenderRadarBlip[] = [];

        for (let i = 0; i < st.units.length; i++) {
          const u = st.units[i];
          const friendly = u.factionId === st.yourFactionId;
          if (!friendly && u.visibility === VisibilityLevel.Pinged) {
            radarBlips.push({
              x: u.pos.x,
              y: u.pos.y,
              label: `${u.weightClass}W`,
              color: '#f59e0b',
            });
            continue;
          }
          liveUnitMap.set(u.id, u);
          clearLiveUnits.push(u);
        }

        const flagshipUnit = tickFlightInput(currentTime, clearLiveUnits);

        const sinceSnapTicks = Math.min(2.5, Math.max(0, (currentTime - lastSnapTime) * 0.06));

        // Smooth piloted flagship & camera tracking (matching TDM's 20ms jitter buffer + exponential follow)
        if (flagshipUnit) {
          const interpPilot = getInterpolatedUnitById(
            serverHistoryRef.current,
            flagshipUnit.id,
            currentTime,
            20
          );
          const targetX = interpPilot ? interpPilot.x : flagshipUnit.pos.x;
          const targetY = interpPilot ? interpPilot.y : flagshipUnit.pos.y;
          const targetAngle = interpPilot ? interpPilot.angle : flagshipUnit.angle;

          if (
            !isInitializedRef.current ||
            Math.hypot(targetX - renderPosRef.current.x, targetY - renderPosRef.current.y) > 220
          ) {
            renderPosRef.current = { x: targetX, y: targetY };
            renderAngleRef.current = targetAngle;
            cameraPosRef.current = { x: targetX, y: targetY };
            isInitializedRef.current = true;
          } else {
            const lerpRate = 1.0 - Math.exp(-32.0 * dt);
            renderPosRef.current.x += (targetX - renderPosRef.current.x) * lerpRate;
            renderPosRef.current.y += (targetY - renderPosRef.current.y) * lerpRate;
            renderAngleRef.current = lerpAngleShort(renderAngleRef.current, targetAngle, lerpRate);

            const camLerp = 1.0 - Math.exp(-16.0 * dt);
            cameraPosRef.current.x += (renderPosRef.current.x - cameraPosRef.current.x) * camLerp;
            cameraPosRef.current.y += (renderPosRef.current.y - cameraPosRef.current.y) * camLerp;
          }
        }

        const cameraX = cameraPosRef.current.x;
        const cameraY = cameraPosRef.current.y;
        const z = zoomRef.current;

        // 1. Universal Celestial EnvObjects (O(1) fast-skip when static map ref is unchanged)
        const liveEnvObjects = cachedEnvObjectsRef.current;
        renderer.setEnvObjects(liveEnvObjects, RESOURCE_COLORS);

        // 2. Interpolated Fleet Units -> ViewportFrameState (TDM visuals + Tactical RTS depletion overlays)
        const interpolatedUnits =
          clearLiveUnits.length > 0 ? getInterpolatedUnits(serverHistoryRef.current, currentTime) : [];
        const unitsToDraw =
          interpolatedUnits && interpolatedUnits.length > 0 ? interpolatedUnits : clearLiveUnits;

        const renderUnits: RenderUnit[] = [];
        for (let i = 0; i < unitsToDraw.length; i++) {
          const u = unitsToDraw[i];
          const latest = liveUnitMap.get(u.id);
          if (!latest) continue;

          const friendly = latest.factionId === st.yourFactionId;
          const isPiloted = flagshipUnit?.id === latest.id;
          const rx = isPiloted ? renderPosRef.current.x : u.pos.x;
          const ry = isPiloted ? renderPosRef.current.y : u.pos.y;
          const angle = isPiloted ? renderAngleRef.current : u.angle;
          const size = getUnitSpriteSize(latest.unitClass);
          const halfH = size / 2;
          const isCapital =
            latest.isFlagship ||
            latest.unitClass === 'flagship' ||
            latest.unitClass === 'battalion_command_ship';
          const factionColor = friendly ? '#22d3ee' : '#fb7185';

          // Tactical RTS: only show shield/hull bars when actively depleted
          let bars: RenderUnitBar[] | undefined;
          const shieldDepleted = latest.shieldBase > 0 && latest.shieldRatio < 0.995;
          const hullDepleted = latest.hullRatio < 0.995;
          if (shieldDepleted || hullDepleted) {
            const barW = Math.max(30, size * 0.78);
            const barY = -halfH - 14;
            bars = [];
            if (latest.shieldBase > 0) {
              bars.push({
                yOffset: barY,
                width: barW,
                height: 3.5,
                ratio: latest.shieldRatio,
                fillColor: '#38bdf8',
                bgColor: 'rgba(15, 23, 42, 0.8)',
              });
            }
            bars.push({
              yOffset: latest.shieldBase > 0 ? barY + 4.5 : barY,
              width: barW,
              height: 3.5,
              ratio: latest.hullRatio,
              fillColor: '#f43f5e',
              bgColor: 'rgba(15, 23, 42, 0.8)',
            });
          }

          // Tactical RTS: only show ammo readout when ammo is being depleted
          let labels: RenderUnitLabel[] | undefined;
          if (latest.maxAmmo > 0 && latest.currentAmmo < latest.maxAmmo) {
            labels = [
              {
                text: `${latest.currentAmmo}/${latest.maxAmmo}`,
                yOffset: halfH + 13,
                color: latest.currentAmmo === 0 ? '#fb7185' : '#fde047',
                fontSize: 10,
                bold: true,
              },
            ];
          }

          // Subtle friendly recon sensor ring for long-range sensor ships
          let ranges: RenderUnitRangeCircle[] | undefined;
          if (friendly && latest.sensorRange > 900) {
            ranges = [{ radius: latest.sensorRange, color: '#22d3ee', alpha: 0.08 }];
          }

          renderUnits.push({
            id: latest.id,
            unitType: latest.unitClass,
            x: rx,
            y: ry,
            vx: latest.vel.x,
            vy: latest.vel.y,
            faction: friendly ? 'player' : 'enemy',
            isFiring: latest.isFiring,
            shieldRatio: latest.shieldRatio,
            angle,
            size,
            alpha: latest.isStealthed ? 0.48 : 1,
            fallbackColor: factionColor,
            ring: isPiloted
              ? {
                  radius: Math.max(34, halfH + 8),
                  strokeColor: '#22d3ee',
                  strokeAlpha: 0.8,
                  lineWidth: 2,
                }
              : latest.isLeader
              ? {
                  radius: Math.max(22, halfH + 5),
                  strokeColor: '#fbbf24',
                  strokeAlpha: 0.72,
                  lineWidth: 1.8,
                }
              : {
                  radius: Math.max(20, halfH + 4),
                  strokeColor: factionColor,
                  strokeAlpha: 0.35,
                  lineWidth: 1.4,
                },
            ranges,
            stealthRingRadius: latest.isStealthed ? halfH + 8 : undefined,
            thrustFlames: isCapital && isPiloted && !!keysRef.current['w'],
            flagshipMuzzleFlash: isCapital && latest.isFiring,
            shieldArcs: isCapital
              ? {
                  radius: 52,
                  front: latest.shields.front,
                  rear: latest.shields.rear,
                  port: latest.shields.port,
                  starboard: latest.shields.starboard,
                }
              : undefined,
            umbrellaArc: latest.umbrellaActive
              ? {
                  radius: latest.umbrellaRadius,
                  arcDeg: latest.umbrellaArcDeg,
                  color: friendly ? '#22d3ee' : '#fb7185',
                }
              : undefined,
            harvester:
              latest.cargoRatio > 0.01 || latest.aiState === 'HARVESTING'
                ? {
                    ringRadius: halfH + 7,
                    cargoRatio: latest.cargoRatio,
                    cargoColor: RESOURCE_COLORS[latest.cargoResource] || '#38bdf8',
                    isHarvesting: latest.aiState === 'HARVESTING',
                    beamColor: RESOURCE_COLORS[latest.cargoResource] || '#34d399',
                    beamLength: 36,
                  }
                : undefined,
            bars,
            labels,
          });
        }

        // 3. Projectiles (bounded extrapolation + payload-specific additive bolts)
        const renderProjectiles: RenderProjectile[] = [];
        for (let i = 0; i < st.projectiles.length; i++) {
          const p = st.projectiles[i];
          const friendly = p.factionId === st.yourFactionId;
          let kind: RenderProjectile['kind'] = 'dot';
          let color = friendly ? '#00f3ff' : '#ff2a6d';
          let radius = 3;

          if (p.payloadType === 'torpedo_explosive') {
            kind = 'torpedo';
            color = '#f97316';
            radius = 5;
          } else if (p.payloadType === 'ion_pulse') {
            kind = 'laser';
            color = '#a855f7';
            radius = 4;
          } else if (p.payloadType === 'cryo_flak_shell') {
            kind = 'cryo';
            color = '#67e8f9';
            radius = 5;
          } else if (p.payloadType === 'railgun_slug') {
            kind = 'railgun';
            color = '#fde047';
            radius = 4.5;
          }

          renderProjectiles.push({
            x: p.x + p.vx * sinceSnapTicks,
            y: p.y + p.vy * sinceSnapTicks,
            vx: p.vx,
            vy: p.vy,
            kind,
            color,
            radius,
          });
        }

        // 4. Beams, Cryo Clouds, Vortex Mines, Wormholes, Resource Nodes & Wrecks
        const renderBeams: RenderBeam[] = st.beams.map((bm) => ({
          ox: bm.ox,
          oy: bm.oy,
          ex: bm.ex,
          ey: bm.ey,
          width: bm.width,
          color: bm.factionId === st.yourFactionId ? '#22d3ee' : '#f43f5e',
          piercing: bm.piercing,
        }));

        const renderCryoClouds: RenderCryoCloud[] = st.cryoClouds.map((cc) => ({
          id: cc.id,
          x: cc.x,
          y: cc.y,
          radius: cc.r,
          ratio: cc.remainingTicks > 0 ? Math.min(1, cc.remainingTicks / 180) : 0.85,
        }));

        const renderVortexMines: RenderVortexMine[] = st.vortexMines.map((vm) => ({
          x: vm.x,
          y: vm.y,
          radius: vm.r,
          triggered: vm.triggered,
          color: '#c084fc',
        }));

        const renderWormholes: RenderWormhole[] = st.wormholes.map((wh) => ({
          ox: wh.ox,
          oy: wh.oy,
          ex: wh.ex,
          ey: wh.ey,
          radius: wh.r,
          color: wh.isTow ? '#fbbf24' : '#38bdf8',
          isTow: wh.isTow,
        }));

        const renderResourceNodes: RenderResourceNode[] = st.resourceNodes.map((rn) => ({
          id: rn.id,
          x: rn.x,
          y: rn.y,
          radius: rn.r,
          color: RESOURCE_COLORS[rn.type] || '#94a3b8',
          label: `${RESOURCE_LABELS[rn.type] || 'RES'} ${rn.stock}`,
          depleted: rn.depleted,
        }));

        const renderWrecks: RenderWreckField[] = st.wrecks.map((wf) => ({
          id: wf.id,
          x: wf.x,
          y: wf.y,
          label: wf.hasAmmo ? 'AMMO' : `${wf.weightClass}W`,
          hasAmmo: wf.hasAmmo,
        }));

        const frame: ViewportFrameState = {
          now: currentTime,
          worldWidth: mapW,
          worldHeight: mapH,
          backgroundColor: '#050811',
          backdrop: {
            kind: 'grid',
            spacing: GRID_SPACING,
            lineColor: 'rgba(0, 243, 255, 0.042)',
            borderColor: 'rgba(168, 85, 247, 0.9)',
            borderWidth: 4,
          },
          cryoClouds: renderCryoClouds,
          beams: renderBeams,
          vortexMines: renderVortexMines,
          wormholes: renderWormholes,
          resourceNodes: renderResourceNodes,
          wrecks: renderWrecks,
          radarBlips,
          units: renderUnits,
          projectiles: renderProjectiles,
        };

        renderer.render(frame, {
          mode: 'camera',
          x: cameraX,
          y: cameraY,
          zoom: z,
        });

        // 5. Throttled Shared Tactical Radar Minimap (~12Hz)
        if (currentTime - lastRadarDrawMs >= RADAR_REDRAW_INTERVAL_MS) {
          lastRadarDrawMs = currentTime;
          const radarCanvas = radarCanvasRef.current;
          const radarCtx = radarCanvas?.getContext('2d');
          if (radarCtx && radarCanvas) {
            const radarUnits: RadarUnit[] = st.units.map((u) => {
              const isPiloted = flagshipUnit?.id === u.id;
              return {
                x: isPiloted ? renderPosRef.current.x : u.pos.x,
                y: isPiloted ? renderPosRef.current.y : u.pos.y,
                weightClass: u.weightClass,
                affiliation:
                  u.id === st.yourFlagshipId
                    ? 'controlled'
                    : u.factionId === st.yourFactionId
                    ? 'friendly'
                    : 'enemy',
                unitClass: u.unitClass,
                sensorRange: u.sensorRange,
              };
            });

            renderTacticalRadar(radarCtx, radarCanvas.width, radarCanvas.height, {
              mapWidth: mapW,
              mapHeight: mapH,
              units: radarUnits,
              envObjects: liveEnvObjects,
              resourceNodes: st.resourceNodes.map((rn) => ({
                x: rn.x,
                y: rn.y,
                color: RESOURCE_COLORS[rn.type] || '#94a3b8',
                depleted: rn.depleted,
              })),
              wrecks: st.wrecks.map((wf) => ({
                x: wf.x,
                y: wf.y,
                hasPremadeAmmo: wf.hasAmmo,
              })),
              camera: {
                centerX: cameraX,
                centerY: cameraY,
                viewWidth: viewW,
                viewHeight: viewH,
                zoom: z,
              },
              unitShapeMode: 'weight-symbols',
              showReconBubbles: true,
              borderColor: 'rgba(34, 211, 238, 0.45)',
              colors: {
                controlled: '#38bdf8',
                friendly: '#22c55e',
                enemy: '#ef4444',
              },
            });
          }
        }

        // 6. Low-frequency HUD state sync (~6Hz or immediately on game over)
        if (currentTime - lastHudSyncTime >= 160 || st.isGameOver) {
          lastHudSyncTime = currentTime;
          setEnemyPreset(st.enemyPresetName);
          setActiveUnitCount(st.friendlyAlive);

          const totalSec = Math.floor(st.tick / 60);
          const mm = String(Math.floor(totalSec / 60)).padStart(2, '0');
          const ss = String(totalSec % 60).padStart(2, '0');
          setMatchClock(`${mm}:${ss}`);

          setResources(st.resources);
          setDockedShips(st.dockedShips);
          setEventLogs(st.eventLogs);

          const zoomPercent = Math.round(z * 100);
          const totalActive = st.units.length;
          const nextShields: HudShieldState | null = flagshipUnit
            ? {
                front: round1(flagshipUnit.shields.front),
                rear: round1(flagshipUnit.shields.rear),
                port: round1(flagshipUnit.shields.port),
                starboard: round1(flagshipUnit.shields.starboard),
              }
            : null;

          setTelemetry((prev) => {
            const shieldsSame =
              prev.shields === nextShields ||
              (prev.shields !== null &&
                nextShields !== null &&
                prev.shields.front === nextShields.front &&
                prev.shields.rear === nextShields.rear &&
                prev.shields.port === nextShields.port &&
                prev.shields.starboard === nextShields.starboard);
            if (
              prev.fps === currentFps &&
              prev.zoomPercent === zoomPercent &&
              prev.totalActive === totalActive &&
              prev.pilotedAlive === !!flagshipUnit &&
              shieldsSame
            ) {
              return prev;
            }
            return {
              fps: currentFps,
              zoomPercent,
              totalActive,
              pilotedAlive: !!flagshipUnit,
              shields: nextShields,
            };
          });

          if (st.isGameOver) {
            setGameOver({ over: true, winner: st.winningFaction });
          } else {
            setGameOver((prev) => (prev.over ? { over: false, winner: '' } : prev));
          }
        }
      } catch (err) {
        const now = performance.now();
        if (now - lastErrLogMs > 2000) {
          lastErrLogMs = now;
          console.error('[BASIC MATCH RENDERER] Render tick error:', err);
        }
      }
    };

    rafId = requestAnimationFrame(renderLoop);

    return () => {
      destroyed = true;
      cancelAnimationFrame(rafId);
      resizeObserver.disconnect();
      renderer.destroy();
    };
  }, [rendererMode, resolutionScale, tickFlightInput, keysRef]);

  const handleCanvasWheel = (e: React.WheelEvent<HTMLCanvasElement>) => {
    const zoomFactor = e.deltaY < 0 ? 1.12 : 0.89;
    zoomRef.current = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, zoomRef.current * zoomFactor));
  };

  const flagshipDocked = dockedShips.filter((d) => d.isFlagshipBay);
  const battalionDocked = dockedShips.filter((d) => !d.isFlagshipBay);

  return (
    <div
      ref={containerRef}
      className="fixed inset-0 w-screen h-screen overflow-hidden bg-[#050811] text-slate-100 select-none"
      onContextMenu={(e) => e.preventDefault()}
    >
      <canvas
        key={rendererMode}
        ref={canvasRef}
        onWheel={handleCanvasWheel}
        onContextMenu={(e) => e.preventDefault()}
        className="w-full h-full block cursor-crosshair"
      />

      {/* TOP 3-PILL FLOATING HUD BAR (TDM Layout + 5-Resource Treasury) */}
      <div className="absolute top-4 left-4 right-4 z-20 flex flex-wrap items-center justify-between pointer-events-none gap-3">
        {/* Left Pill: Quit, Mode/Map/Clock, Quick Actions */}
        <div className="ui-interactive bg-[#070c18]/82 border border-white/[0.1] px-3.5 py-2 rounded-xl backdrop-blur-xl shadow-lg flex items-center gap-2.5 pointer-events-auto">
          <button
            type="button"
            onClick={onExitToMenu}
            className="px-3 py-1 bg-white/[0.06] hover:bg-white/[0.14] border border-white/10 text-slate-200 text-xs font-semibold rounded-lg transition cursor-pointer"
          >
            Quit Match
          </button>
          <div className="text-xs font-mono text-cyan-300 tracking-wide">
            BASIC MATCH <span className="text-slate-600">//</span> MAP #{mapId}{' '}
            <span className="text-slate-600">·</span>{' '}
            <span className="text-slate-200 tabular-nums">{matchClock}</span>
          </div>
          <div className="flex items-center gap-1.5 pl-1 border-l border-white/[0.08]">
            <button
              type="button"
              onClick={() => {
                clearInputs();
                sendCommand(ClientCommandType.ResetMatch);
              }}
              className="px-2 py-1 rounded-lg bg-amber-500/12 hover:bg-amber-500/24 border border-amber-400/35 text-amber-200 text-[11px] font-mono font-bold uppercase transition cursor-pointer"
              title="Reset Match [R]"
            >
              Reset
            </button>
            <button
              type="button"
              onClick={onOpenGarage}
              className="px-2 py-1 rounded-lg bg-cyan-500/12 hover:bg-cyan-500/24 border border-cyan-400/35 text-cyan-200 text-[11px] font-mono font-bold uppercase transition cursor-pointer"
            >
              Garage
            </button>
          </div>
        </div>

        {/* Center Pill: Live Matchup + 5 Canonical Macro-Resources */}
        <div className="bg-[#070c18]/82 border border-white/[0.1] px-4 py-2 rounded-xl backdrop-blur-xl shadow-lg flex flex-wrap items-center gap-3 text-xs font-mono">
          <div className="flex items-center gap-2.5">
            <span className="text-cyan-300 font-bold tabular-nums">
              ALLIED: {activeUnitCount}
            </span>
            <span className="text-slate-600 font-display text-sm font-bold">VS</span>
            <span className="text-rose-400 font-bold truncate max-w-[180px]" title={enemyPreset}>
              {enemyPreset}
            </span>
          </div>
          <div className="hidden xl:block h-3.5 w-[1px] bg-white/[0.1]" />
          <div className="flex flex-wrap items-center gap-1.5 text-[11px] tabular-nums">
            <span className="px-1.5 py-0.5 rounded bg-slate-800/75 border border-slate-600/35 text-slate-200">
              MTL <b>{resources.metal}</b>
            </span>
            <span className="px-1.5 py-0.5 rounded bg-amber-950/60 border border-amber-500/35 text-amber-300">
              ORE <b>{resources.ore}</b>
            </span>
            <span className="px-1.5 py-0.5 rounded bg-emerald-950/60 border border-emerald-500/35 text-emerald-300">
              ISO <b>{resources.isotopes}</b>
            </span>
            <span className="px-1.5 py-0.5 rounded bg-purple-950/60 border border-purple-500/35 text-purple-300">
              PLS <b>{resources.plasmaGas}</b>
            </span>
            <span className="px-1.5 py-0.5 rounded bg-sky-950/60 border border-sky-500/35 text-sky-300">
              GRV <b>{resources.gravitonCores}</b>
            </span>
          </div>
        </div>

        {/* Right Pill: Exact TDM FPS / Zoom / Active Telemetry */}
        <div className="bg-[#070c18]/82 border border-white/[0.1] px-4 py-2 rounded-xl backdrop-blur-xl shadow-lg text-xs font-mono text-slate-300 tabular-nums">
          FPS: <span className="text-emerald-300 font-bold">{telemetry.fps}</span>{' '}
          <span className="text-slate-600 mx-1">|</span> Zoom:{' '}
          <span className="text-amber-300 font-bold">{telemetry.zoomPercent}%</span>{' '}
          <span className="text-slate-600 mx-1">|</span> Active:{' '}
          <span className="text-cyan-300 font-bold">{telemetry.totalActive}</span>
        </div>
      </div>

      {/* BOTTOM-LEFT: PILOTED FLAGSHIP 4-QUADRANT SHIELD HUD (Exact TDM Card) */}
      {telemetry.pilotedAlive && telemetry.shields && (
        <div className="absolute bottom-4 left-4 z-20 bg-[#070c18]/84 border border-cyan-400/35 px-4 py-3 rounded-xl backdrop-blur-xl pointer-events-none font-mono text-[11px] leading-relaxed text-cyan-300 shadow-[0_12px_32px_rgba(0,0,0,0.55)] tabular-nums min-w-[180px]">
          <div className="mb-1.5 pb-1.5 border-b border-white/[0.08] flex items-center justify-between gap-3">
            <span className="text-[9px] uppercase tracking-widest text-slate-400">PILOTING</span>
            <span className="text-[10px] font-bold uppercase tracking-wide text-amber-300">
              FLAGSHIP
            </span>
          </div>
          <div className="flex justify-between gap-4">
            <span className="text-slate-400">FRONT SHD</span>
            <span className="text-cyan-300 font-bold">{telemetry.shields.front.toFixed(1)}</span>
          </div>
          <div className="flex justify-between gap-4">
            <span className="text-slate-400">REAR SHD</span>
            <span className="text-cyan-300 font-bold">{telemetry.shields.rear.toFixed(1)}</span>
          </div>
          <div className="flex justify-between gap-4">
            <span className="text-slate-400">PORT SHD</span>
            <span className="text-cyan-300 font-bold">{telemetry.shields.port.toFixed(1)}</span>
          </div>
          <div className="flex justify-between gap-4">
            <span className="text-slate-400">STBD SHD</span>
            <span className="text-cyan-300 font-bold">{telemetry.shields.starboard.toFixed(1)}</span>
          </div>
        </div>
      )}

      {/* BOTTOM-LEFT (SIDE-BY-SIDE): BAY DEPLOYMENT & WEIGHT REPAIR QUEUES */}
      <aside
        className={`ui-interactive pointer-events-auto absolute bottom-4 ${
          telemetry.pilotedAlive && telemetry.shields ? 'left-[208px]' : 'left-4'
        } z-20 w-80 bg-[#070c18]/84 backdrop-blur-xl border border-white/[0.1] rounded-xl p-3 flex flex-col gap-2.5 shadow-[0_12px_32px_rgba(0,0,0,0.55)]`}
      >
        <div className="flex justify-between items-center border-b border-white/[0.08] pb-1.5">
          <span className="font-display text-xs font-bold uppercase tracking-[0.12em] text-amber-300">
            Flagship &amp; Battalion Bays
          </span>
          <span className="text-[9px] font-mono text-slate-400">WASD · LMB/Space Fire</span>
        </div>

        {/* Hotkey Squad & Battalion Deploy Bar */}
        <div className="grid grid-cols-4 gap-1.5">
          {[1, 2, 3, 4].map((sq) => (
            <div key={sq} className="flex flex-col gap-1">
              <button
                type="button"
                onClick={() => sendCommand(ClientCommandType.DeploySquad, { squadId: sq })}
                className="px-1.5 py-1 rounded-lg bg-cyan-500/15 hover:bg-cyan-500/30 border border-cyan-400/40 text-cyan-200 text-[10px] font-mono font-bold uppercase transition cursor-pointer"
                title={`Hotkey [${sq}] Deploy Squad ${sq}`}
              >
                [{sq}] Dep
              </button>
              <button
                type="button"
                onClick={() => sendCommand(ClientCommandType.RecallSquad, { squadId: sq })}
                className="px-1.5 py-0.5 rounded-md bg-white/[0.04] hover:bg-amber-500/20 border border-white/10 text-slate-400 hover:text-amber-200 text-[9px] font-mono uppercase transition cursor-pointer"
                title={`Shift+[${sq}] Recall Squad ${sq}`}
              >
                Recall
              </button>
            </div>
          ))}
        </div>

        <div className="grid grid-cols-2 gap-1.5">
          {[1, 2].map((bid) => (
            <button
              key={bid}
              type="button"
              onClick={() => sendCommand(ClientCommandType.DeployBattalion, { battalionId: bid })}
              className="px-2 py-1 rounded-lg bg-amber-500/15 hover:bg-amber-500/30 border border-amber-400/40 text-amber-200 text-[10px] font-mono font-bold uppercase transition cursor-pointer"
            >
              [{bid + 4}] Deploy Batt {bid}
            </button>
          ))}
        </div>

        {/* Live Docked Ships List */}
        <div className="max-h-36 overflow-y-auto space-y-1 pr-0.5">
          {flagshipDocked.length === 0 && battalionDocked.length === 0 ? (
            <div className="text-[10px] font-mono text-slate-500 text-center py-1.5">
              All fleet ships currently deployed in sector
            </div>
          ) : (
            <>
              {flagshipDocked.map((d) => {
                const pct =
                  d.totalRepairTicks > 0
                    ? Math.round(((d.totalRepairTicks - d.repairRemainingTicks) / d.totalRepairTicks) * 100)
                    : 100;
                return (
                  <button
                    key={d.unitId}
                    type="button"
                    disabled={!d.repairComplete}
                    onClick={() =>
                      sendCommand(ClientCommandType.DeployUnit, {
                        unitId: d.unitId,
                        carrierId: d.carrierId,
                      })
                    }
                    className={`w-full text-left px-2 py-1 rounded-lg border text-[10px] font-mono flex items-center justify-between transition ${
                      d.repairComplete
                        ? 'bg-emerald-500/10 hover:bg-emerald-500/25 border-emerald-400/35 text-emerald-200 cursor-pointer'
                        : 'bg-white/[0.03] border-white/10 text-slate-400 cursor-wait'
                    }`}
                  >
                    <span className="truncate">
                      {d.weightClass}W {formatClassShort(d.unitClass)}
                    </span>
                    <span className="shrink-0 ml-2">
                      {d.repairComplete ? 'DEPLOY' : `REP ${pct}%`}
                    </span>
                  </button>
                );
              })}
              {battalionDocked.map((d) => {
                const pct =
                  d.totalRepairTicks > 0
                    ? Math.round(((d.totalRepairTicks - d.repairRemainingTicks) / d.totalRepairTicks) * 100)
                    : 100;
                return (
                  <div
                    key={d.unitId}
                    className="w-full px-2 py-1 rounded-lg border bg-amber-500/10 border-amber-400/30 text-amber-200 text-[10px] font-mono flex items-center justify-between"
                  >
                    <span className="truncate">
                      B{d.battalionId} · {d.weightClass}W {formatClassShort(d.unitClass)}
                    </span>
                    <span className="shrink-0 ml-2">AUTO {pct}%</span>
                  </div>
                );
              })}
            </>
          )}
        </div>
      </aside>

      {/* RIGHT: REACTIVE EVENT BUS TACTICAL FEED (stacked cleanly above Tactical Radar) */}
      <aside className="pointer-events-none absolute bottom-[208px] right-4 z-20 w-72 bg-[#070c18]/82 backdrop-blur-xl border border-white/[0.1] rounded-xl p-3 shadow-lg">
        <div className="text-[10px] font-mono font-bold uppercase tracking-[0.14em] text-cyan-300 border-b border-white/[0.08] pb-1 mb-1.5">
          Reactive AI Telemetry Feed
        </div>
        <div className="space-y-1 max-h-32 overflow-hidden">
          {eventLogs.length === 0 ? (
            <div className="text-[10px] font-mono text-slate-500">
              Awaiting emergent combat &amp; recon events...
            </div>
          ) : (
            eventLogs.slice(-5).map((ev, i) => (
              <div key={`${ev.tick}-${i}`} className="text-[10px] font-mono text-slate-200 leading-snug">
                {ev.message}
              </div>
            ))
          )}
        </div>
      </aside>

      {/* SHARED TACTICAL RADAR (identical position & module as Sandbox and TDM) */}
      <TacticalRadar
        canvasRef={radarCanvasRef}
        size={180}
        label="Basic Match Radar"
        accent="cyan"
        positionClass="bottom-4 right-4"
      />

      {/* CONNECTION STATUS OVERLAY (Exact TDM Frosted Overlay) */}
      {!connected && (
        <div className="absolute inset-0 z-30 bg-[#050811]/85 backdrop-blur-md flex items-center justify-center">
          <div className="glass-panel-elevated tactical-corners rounded-2xl px-8 py-6 text-center">
            <div className="font-display text-xl font-bold uppercase tracking-[0.14em] text-amber-300 animate-pulse">
              Connecting to Basic Match Server...
            </div>
            <div className="text-[11px] font-mono text-slate-400 mt-1">
              Establishing 60Hz FlatBuffers telemetry link
            </div>
          </div>
        </div>
      )}

      {/* MATCH OVER MODAL OVERLAY (Exact TDM Modal) */}
      {gameOver.over && (
        <div className="ui-interactive absolute inset-0 bg-[#040710]/85 backdrop-blur-lg flex items-center justify-center z-50 p-4">
          <div className="glass-panel-elevated tactical-corners p-8 rounded-2xl max-w-md w-full text-center animate-menu-in">
            <div className="text-[11px] font-mono tracking-[0.22em] text-slate-400 mb-2 uppercase">
              Match Concluded
            </div>

            <h2
              className={`font-display text-5xl font-bold mb-3 tracking-[0.1em] uppercase ${
                gameOver.winner === 'factionA'
                  ? 'text-cyan-300 drop-shadow-[0_0_24px_rgba(34,211,238,0.45)]'
                  : gameOver.winner === 'draw'
                  ? 'text-amber-300 drop-shadow-[0_0_24px_rgba(251,191,36,0.4)]'
                  : 'text-rose-400 drop-shadow-[0_0_24px_rgba(251,113,133,0.45)]'
              }`}
            >
              {gameOver.winner === 'factionA'
                ? 'Victory!'
                : gameOver.winner === 'draw'
                ? 'Mutual Draw'
                : 'Defeat'}
            </h2>

            <p className="text-sm text-slate-300/90 leading-relaxed mb-7">
              {gameOver.winner === 'factionA'
                ? `Enemy ${enemyPreset} Command Flagship neutralized.`
                : gameOver.winner === 'draw'
                ? 'Both Command Flagships were destroyed simultaneously in the engagement.'
                : 'Your Command Flagship was destroyed in combat.'}
            </p>

            <div className="space-y-2.5">
              <button
                type="button"
                onClick={() => {
                  clearInputs();
                  sendCommand(ClientCommandType.ResetMatch);
                }}
                className="w-full py-3 bg-gradient-to-r from-cyan-400 to-sky-400 hover:from-cyan-300 hover:to-sky-300 text-slate-950 font-display text-base font-bold uppercase tracking-[0.14em] rounded-xl transition cursor-pointer shadow-[0_8px_24px_rgba(34,211,238,0.28)]"
              >
                Play Again (Same Loadout)
              </button>

              <button
                type="button"
                onClick={onChangeLoadout || onOpenGarage}
                className="w-full py-3 bg-white/[0.06] hover:bg-white/[0.12] text-cyan-200 font-display text-sm font-bold uppercase tracking-[0.12em] rounded-xl transition border border-cyan-400/35 cursor-pointer"
              >
                {onChangeLoadout ? 'Change Loadout & Sector' : 'Open Garage & Loadout'}
              </button>

              <button
                type="button"
                onClick={onExitToMenu}
                className="w-full py-2.5 bg-white/[0.03] hover:bg-white/[0.08] text-slate-300 font-display text-sm font-bold uppercase tracking-[0.12em] rounded-xl transition border border-white/[0.08] cursor-pointer"
              >
                Command Bridge
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
