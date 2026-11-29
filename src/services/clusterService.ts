// src/services/clusterService.ts
import { API_BASE_URL } from '../config';
import { getAuthHeaders } from './walletService';

// --- SPACE PIRATES CONFIG TYPES (1:1 with backend/internal/models/casino_structs.go) ---

export type SPFactionRole = 'player' | 'house_harvester' | 'house_escort' | 'house_boss';
export type SPResourceTier = 'common' | 'mid' | 'rare';
export type ClusterSlotTier = SPResourceTier | 'any' | null;
export type SPHouseSquadTriggerType = 'harvester_convoy' | 'boss_event' | 'patrol_wave';

export interface SPRulesetConfig {
  rulesetId: number;
  name: string;
  arenaWidth: number;
  arenaHeight: number;
  allowedMultipliers: number[];
  bossExpendedThreshold: number;
  bossWagerThresholdCents: number;
  bossEscapeSeconds: number;
  maxActiveHarvesters: number;
  targetClusterCount: number;
  harvesterSpawnIntervalSec: number;
  harvesterSparseIntervalSec: number;
  harvesterSparseThreshold: number;
  patrolSpawnIntervalSec: number;
  maxActiveHouseEscorts: number;
  targetRtpBps: number;
}

export interface SPAIBehaviorOption {
  value: string;
  label: string;
  summary: string;
}

export const SP_PLAYER_AI_BEHAVIORS: SPAIBehaviorOption[] = [
  { value: 'harvester_hunter', label: 'Harvester Hunter', summary: 'Targets harvesters & low-hull ships; orbits leader as follower' },
  { value: 'escort_interceptor', label: 'Escort Interceptor', summary: 'Prioritizes House escorts; holds rear-guard behind leader' },
  { value: 'cryo_support', label: 'Cryo Support', summary: 'Targets dense House clusters & harvesters for AoE slow' },
  { value: 'heavy_bounty_striker', label: 'Heavy Bounty Striker', summary: 'Focuses Boss & high-tier harvesters; focus-fires leader target' },
  { value: 'bounty_flagship', label: 'Bounty Flagship', summary: 'Targets highest live bounty anywhere; splits squads when 2+' },
  { value: 'nearest_threat', label: 'Nearest Threat', summary: 'Engages closest visible House ship; focus-fires as follower' },
];

export const SP_HOUSE_AI_BEHAVIORS: SPAIBehaviorOption[] = [
  { value: 'harvester_mine_escape', label: 'Harvester (Mine & Escape)', summary: 'Approaches resource node, harvests until full, then escapes' },
  { value: 'escort_cut_pie', label: 'Escort (Cut the Pie)', summary: 'Sweeps protective arc around VIP; hunts players if VIP falls' },
  { value: 'raider_aggressive', label: 'Aggressive Raider', summary: 'Ignores VIP tether and actively hunts & flanks player ships' },
  { value: 'boss_patrol', label: 'Boss Patrol', summary: 'Center figure-8 patrol engaging players until escape timer' },
  { value: 'boss_hunter', label: 'Boss Hunter', summary: 'Actively pursues & flanks player fleets until escape timer' },
];

export function formatAIBehaviorLabel(behavior?: string): string {
  if (!behavior) return 'Default';
  const match = [...SP_PLAYER_AI_BEHAVIORS, ...SP_HOUSE_AI_BEHAVIORS].find(
    (b) => b.value === behavior
  );
  return match ? match.label : behavior;
}

export interface SPUnitConfig {
  unitClass: string;
  factionRole: SPFactionRole;
  weightClass: number;
  baseCostCents: number; // Integer cents
  baseBountyCents: number; // Integer cents
  maxAmmo: number;
  damagePerShot: number;
  maxCooldown: number;
  shieldBase: number;
  hullBase: number;
  speed: number;
  turnRate: number;
  projectileSpeed: number;
  projectileRange: number;
  optimalRange: number;
  projType: string;
  canFire: boolean;
  fillDurationSeconds: number;
  cryoRadius: number;
  cryoDurationSeconds: number;
  cryoSlowFactor: number;
  aiBehavior: string;
  isEnabled: boolean;
}

export interface SPResourceConfig {
  resourceKey: string;
  enumCode: number;
  displayName: string;
  tier: SPResourceTier;
  harvesterUnitClass: string;
  maxCargoBountyCents: number; // Integer cents
  spawnWeight: number;
  colorHex: string;
}

export interface SPHouseSquadEscort {
  unit_class: string;
  count: number;
}

export interface SPHouseSquad {
  squadId: number;
  rulesetId: number;
  name: string;
  triggerType: SPHouseSquadTriggerType;
  leadUnitClass: string;
  leadFactionRole: 'house_harvester' | 'house_escort' | 'house_boss';
  escorts: SPHouseSquadEscort[];
  spawnWeight: number;
  maxConcurrent: number;
  spawnIntervalSec: number;
}

export interface SPConfigResponse {
  ruleset: SPRulesetConfig;
  units: Record<string, SPUnitConfig>; // key: `${factionRole}:${unitClass}`
  resources: Record<string, SPResourceConfig>; // key: resourceKey
  squads: SPHouseSquad[];
}

export interface SPUnitTemplateSummary {
  type?: string;
  weightClass?: number;
  shieldBase?: number;
  hullBase?: number;
  speed?: number;
  turnRate?: number;
  dps?: number;
  maxCooldown?: number;
  projectileSpeed?: number;
  projectileRange?: number;
  optimalRange?: number;
}

export interface SPAdminConfigResponse extends SPConfigResponse {
  unitTemplates: Record<string, SPUnitTemplateSummary>;
}

export interface SPAnalyticsWindow {
  totalWageredCents: number;
  totalWonCents: number;
  houseNetCents: number;
  realizedRtpPct: number;
  totalDeploys: number;
  totalKills: number;
}

export interface SPSessionRecord {
  sessionId: number;
  tableId: string;
  playerId: number;
  username: string;
  seatIndex: number;
  joinedAt: string;
  leftAt?: string;
  startingBalanceCents: number;
  endingBalanceCents?: number;
  totalWageredCents: number;
  totalWonCents: number;
  unitsDeployed: number;
  unitsForfeited: number;
}

export interface SPLiveSeatSummary {
  seatIndex: number;
  playerId: number;
  username: string;
  activeMultiplier: number;
  balanceCents: number;
  totalWageredCents: number;
  totalWonCents: number;
  unitsDeployed: number;
}

export interface SPLiveRoomSummary {
  tableId: string;
  connectedClients: number;
  occupiedSeats: number;
  activeUnits: number;
  bossActive: boolean;
  bossMeterCurrentCents: number;
  bossMeterThresholdCents: number;
  targetRtpBps: number;
  seats: SPLiveSeatSummary[];
}

export interface SPAnalyticsResponse {
  targetRtpBps: number;
  allTime: SPAnalyticsWindow;
  last24h: SPAnalyticsWindow;
  liveRooms: SPLiveRoomSummary[];
  recentSessions: SPSessionRecord[];
}

// --- ASTEROID CLUSTER VARIANT TYPES ---

export interface ClusterNodeSpec {
  dx: number;
  dy: number;
  radius: number;
  is_node: boolean;
  slot_tier: ClusterSlotTier;
  pinned_resource: string | null;
}

export interface SPClusterVariant {
  variantId: number; // 0 for unsaved new cluster
  name: string;
  nodesLayout: ClusterNodeSpec[];
  boundingRadius: number;
  scaleMin: number;
  scaleMax: number;
  speedMin: number;
  speedMax: number;
  spinRate: number;
  minWraps: number;
  maxWraps: number;
  spawnWeight: number;
  maxConcurrent: number;
  isEnabled: boolean;
}

export interface SaveClusterVariantResponse {
  success: boolean;
  variantId: number;
  boundingRadius: number;
}

// --- HELPERS ---

export function computeClusterBoundingRadius(nodes: ClusterNodeSpec[]): number {
  let maxR = 60;
  for (const n of nodes) {
    const edge = Math.hypot(n.dx, n.dy) + n.radius;
    if (edge > maxR) {
      maxR = edge;
    }
  }
  return Math.ceil(maxR);
}

/**
 * Parses a USD string (e.g., "1.25", "50", "0.05") strictly into integer cents without float drift.
 */
export function parseDollarsToCents(raw: string): number {
  const cleaned = raw.replace(/[^0-9.]/g, '');
  if (!cleaned) return 0;
  const parts = cleaned.split('.');
  const whole = parseInt(parts[0] || '0', 10) || 0;
  const fracStr = (parts[1] || '').padEnd(2, '0').slice(0, 2);
  const frac = parseInt(fracStr, 10) || 0;
  return whole * 100 + frac;
}

/**
 * Formats integer cents as a clean editable USD string (e.g., 25 -> "0.25", 500 -> "5.00").
 */
export function centsToDollarInput(cents: number): string {
  const safe = Math.max(0, Math.trunc(Number.isFinite(cents) ? cents : 0));
  const dollars = Math.floor(safe / 100);
  const rem = safe % 100;
  return `${dollars}.${rem < 10 ? `0${rem}` : rem}`;
}

async function parseErrorMessage(res: Response, fallback: string): Promise<string> {
  try {
    const text = await res.text();
    return text.trim() || `${fallback} (HTTP ${res.status})`;
  } catch {
    return `${fallback} (HTTP ${res.status})`;
  }
}

// --- PUBLIC SPACE PIRATES CONFIG CALLS ---

/**
 * Fetches Space Pirates ruleset, enabled units, resource tiers, and house squads.
 * When tableId is provided and that table is live, returns the live table's frozen startup snapshot.
 */
export async function fetchSPConfig(tableId?: string): Promise<SPConfigResponse> {
  const qs = tableId ? `?tableId=${encodeURIComponent(tableId)}` : '';
  const res = await fetch(`${API_BASE_URL}/api/casino/sp/config${qs}`);
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to load Space Pirates config'));
  }
  const data = (await res.json()) as SPConfigResponse;
  return {
    ...data,
    squads: Array.isArray(data.squads) ? data.squads : [],
  };
}

// --- HOUSE ADMIN SPACE PIRATES CONFIG CRUD CALLS ---

export async function adminFetchSPConfig(adminPlayerId: number): Promise<SPAdminConfigResponse> {
  const res = await fetch(
    `${API_BASE_URL}/api/admin/sp/config?adminPlayerId=${encodeURIComponent(adminPlayerId)}`,
    { headers: getAuthHeaders() }
  );
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to load Space Pirates admin config'));
  }
  const data = (await res.json()) as SPAdminConfigResponse;
  return {
    ...data,
    squads: Array.isArray(data.squads) ? data.squads : [],
    unitTemplates: data.unitTemplates || {},
  };
}

export async function adminUpdateSPRuleset(
  adminPlayerId: number,
  ruleset: SPRulesetConfig
): Promise<{ success: boolean; ruleset: SPRulesetConfig }> {
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/ruleset`, {
    method: 'POST',
    headers: getAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ adminPlayerId, ruleset }),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to update Space Pirates ruleset'));
  }
  return (await res.json()) as { success: boolean; ruleset: SPRulesetConfig };
}

export async function adminSaveSPUnit(
  adminPlayerId: number,
  unit: SPUnitConfig
): Promise<{ success: boolean; unit: SPUnitConfig }> {
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/unit`, {
    method: 'POST',
    headers: getAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({
      adminPlayerId,
      unit: {
        ...unit,
        baseCostCents: Math.max(0, Math.trunc(unit.baseCostCents)),
        baseBountyCents: Math.max(0, Math.trunc(unit.baseBountyCents)),
      },
    }),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to save Space Pirates unit config'));
  }
  return (await res.json()) as { success: boolean; unit: SPUnitConfig };
}

export async function adminDeleteSPUnit(
  adminPlayerId: number,
  factionRole: SPFactionRole,
  unitClass: string
): Promise<{ success: boolean }> {
  const qs = new URLSearchParams({
    adminPlayerId: String(adminPlayerId),
    factionRole,
    unitClass,
  });
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/unit?${qs.toString()}`, {
    method: 'DELETE',
    headers: getAuthHeaders(),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to delete Space Pirates unit config'));
  }
  return (await res.json()) as { success: boolean };
}

export async function adminUpdateSPResource(
  adminPlayerId: number,
  resource: SPResourceConfig
): Promise<{ success: boolean; resource: SPResourceConfig }> {
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/resource`, {
    method: 'POST',
    headers: getAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({
      adminPlayerId,
      resource: {
        ...resource,
        maxCargoBountyCents: Math.max(0, Math.trunc(resource.maxCargoBountyCents)),
      },
    }),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to update resource bounty'));
  }
  return (await res.json()) as { success: boolean; resource: SPResourceConfig };
}

export async function adminSaveSPSquad(
  adminPlayerId: number,
  squad: SPHouseSquad
): Promise<{ success: boolean; squadId: number; squad: SPHouseSquad }> {
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/squad`, {
    method: 'POST',
    headers: getAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ adminPlayerId, squad }),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to save house squad config'));
  }
  return (await res.json()) as { success: boolean; squadId: number; squad: SPHouseSquad };
}

export async function adminDeleteSPSquad(
  adminPlayerId: number,
  squadId: number
): Promise<{ success: boolean }> {
  const qs = new URLSearchParams({
    adminPlayerId: String(adminPlayerId),
    id: String(squadId),
  });
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/squad?${qs.toString()}`, {
    method: 'DELETE',
    headers: getAuthHeaders(),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to delete house squad config'));
  }
  return (await res.json()) as { success: boolean };
}

export async function adminFetchSPAnalytics(adminPlayerId: number): Promise<SPAnalyticsResponse> {
  const res = await fetch(
    `${API_BASE_URL}/api/admin/sp/analytics?adminPlayerId=${encodeURIComponent(adminPlayerId)}`,
    { headers: getAuthHeaders() }
  );
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to load Space Pirates analytics'));
  }
  const data = (await res.json()) as SPAnalyticsResponse;
  return {
    ...data,
    liveRooms: Array.isArray(data.liveRooms) ? data.liveRooms : [],
    recentSessions: Array.isArray(data.recentSessions) ? data.recentSessions : [],
  };
}

export interface AdminResetSPRoomResult {
  success: boolean;
  tableId: string;
  wasRunning?: boolean;
  vacatedSeats?: number;
  occupiedSeats?: number;
  conflict?: boolean;
  message?: string;
}

export async function adminResetSPRoom(
  tableId: string,
  force = false
): Promise<AdminResetSPRoomResult> {
  const res = await fetch(`${API_BASE_URL}/api/admin/sp/rooms/reset`, {
    method: 'POST',
    headers: getAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify({ tableId, force }),
  });
  if (res.status === 409) {
    const body = (await res.json().catch(() => ({}))) as Partial<AdminResetSPRoomResult>;
    return {
      success: false,
      conflict: true,
      tableId: body.tableId || tableId,
      occupiedSeats: body.occupiedSeats ?? 0,
      message: body.message || 'Players are currently seated at this table.',
    };
  }
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to reset Space Pirates room'));
  }
  return (await res.json()) as AdminResetSPRoomResult;
}

// --- LEGACY ASTEROID CLUSTER VARIANTS ---

export async function fetchClusterVariants(): Promise<SPClusterVariant[]> {
  const res = await fetch(`${API_BASE_URL}/api/casino/sp/clusters`);
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to load asteroid cluster variants'));
  }
  const data = await res.json();
  return Array.isArray(data) ? (data as SPClusterVariant[]) : [];
}

export async function saveClusterVariant(variant: SPClusterVariant): Promise<SaveClusterVariantResponse> {
  const res = await fetch(`${API_BASE_URL}/api/casino/sp/clusters`, {
    method: 'POST',
    headers: getAuthHeaders({ 'Content-Type': 'application/json' }),
    body: JSON.stringify(variant),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to save asteroid cluster variant'));
  }
  return (await res.json()) as SaveClusterVariantResponse;
}

export async function deleteClusterVariant(variantId: number): Promise<{ success: boolean }> {
  const res = await fetch(`${API_BASE_URL}/api/casino/sp/clusters?id=${encodeURIComponent(variantId)}`, {
    method: 'DELETE',
    headers: getAuthHeaders(),
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res, 'Failed to delete asteroid cluster variant'));
  }
  return (await res.json()) as { success: boolean };
}
