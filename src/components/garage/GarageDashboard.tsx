// src/components/GarageDashboard.tsx
import React, { useState, useEffect, useMemo } from 'react';
import { API_BASE_URL } from '../../config';
import { useUnitTemplates } from '../../hooks/useUnitTemplates';
import { MenuSpaceBackdrop } from '../common/MenuSpaceBackdrop';
import { LoadingIndicator } from '../common/LoadingIndicator';
import {
  IconArrowLeft,
  IconArrowRight,
  IconClose,
  IconHangar,
  IconLogout,
} from '../common/TacticalIcons';

export interface UnitBlueprint {
  id: string;
  name: string;
  shortName: string;
  weight: number;
  classType: 'LIGHT' | 'INDUSTRIAL' | 'MEDIUM' | 'HEAVY' | 'CAPITAL';
  role: string;
  aiState: string;
  doctrine: string;
  // Comprehensive Template Variables from DB
  speed: string;
  strafingSpeed: string;
  turnRate: string;
  angularVelocity: string;
  accelerationCurve: string;
  shields: string;
  hull: string;
  shieldRegenRate: string;
  armorMitigation: string;
  dps: string;
  maxCooldown: string;
  projectileRange: string;
  projectileSpeed: string;
  optimalRange: string;
  maxRange: string;
  engagementRangeCap: string;
  visionRange: string;
  sensorRange: string;
  aggroRange: string;
  retreatMoraleThreshold: string;
  squadCohesionLeashRange: string;
  maxThermalCapacity: string;
  lateralThrustPower: string;
  reverseThrustPower: string;
  driftCoefficient: string;
  ammoCapacity: string;
}

// Data-Driven Configuration Constants & Limits
const MAX_FLEET_WEIGHT = 100;
const FLEET_SLOTS = [1, 2, 3, 4, 5] as const;
const SQUAD_KEYS = ['squad1', 'squad2', 'squad3', 'squad4'] as const;
const SQUAD_SLOTS = [0, 1, 2, 3, 4] as const;
const FLEET_TIERS = ['FLAGSHIP', 'BATTALION_1', 'BATTALION_2'] as const;

type StaticUnitMetadata = Omit<
  UnitBlueprint,
  | 'speed'
  | 'strafingSpeed'
  | 'turnRate'
  | 'angularVelocity'
  | 'accelerationCurve'
  | 'shields'
  | 'hull'
  | 'shieldRegenRate'
  | 'armorMitigation'
  | 'dps'
  | 'maxCooldown'
  | 'projectileRange'
  | 'projectileSpeed'
  | 'optimalRange'
  | 'maxRange'
  | 'engagementRangeCap'
  | 'visionRange'
  | 'sensorRange'
  | 'aggroRange'
  | 'retreatMoraleThreshold'
  | 'squadCohesionLeashRange'
  | 'maxThermalCapacity'
  | 'lateralThrustPower'
  | 'reverseThrustPower'
  | 'driftCoefficient'
  | 'ammoCapacity'
>;

// Static UI-only visual metadata fallback
const BASE_CATALOG_METADATA: StaticUnitMetadata[] = [
  { id: 'flagship', name: 'Player Flagship', shortName: 'Flagship', weight: 10, classType: 'CAPITAL', role: 'Fleet Command', aiState: 'MANUAL', doctrine: 'FLAGSHIP AI: Command mothership of the fleet. Houses deployment bays, repair drones, and strategic warhead launchers.' },
  { id: 'viper_interceptor', name: 'Viper Interceptor', shortName: 'Viper', weight: 1, classType: 'LIGHT', role: 'Air Superiority', aiState: 'SEEK', doctrine: 'SEEK AI: Auto-detects hostiles. Closes distance to deliver kinetic auto-cannon bursts.' },
  { id: 'recon_probe', name: 'Recon Probe', shortName: 'Recon', weight: 1, classType: 'LIGHT', role: 'Radar Expansion', aiState: 'SEEK', doctrine: 'SEEK AI: Unarmed scout. Maintains maximum sensor range from hostiles to paint targets through Fog of War.' },
  { id: 'phantom_transport', name: 'Phantom Transport', shortName: 'Phantom', weight: 1, classType: 'LIGHT', role: 'Covert Drop', aiState: 'GUARD', doctrine: 'GUARD AI: Heavy sensor cloaking. Stays near Flagship until ordered to execute boarding actions.' },
  { id: 'ion_interceptor', name: 'Ion Disabler', shortName: 'Ion Dis', weight: 1, classType: 'LIGHT', role: 'EMP Striker', aiState: 'SEEK', doctrine: 'SEEK AI: Fires ion pulses that strip enemy shields and lock down target RCS thrusters.' },
  { id: 'mining_barge', name: 'Mining Barge', shortName: 'Miner', weight: 2, classType: 'INDUSTRIAL', role: 'Resource Drill', aiState: 'GUARD', doctrine: 'GUARD AI: Holds formation off stern. Deploys mining lasers when near celestial bodies.' },
  { id: 'supply_tender', name: 'Supply Tender', shortName: 'Tender', weight: 2, classType: 'INDUSTRIAL', role: 'Ammo Logistics', aiState: 'GUARD', doctrine: 'GUARD AI: Resupplies torpedoes and ballistic rounds to friendly units in radius.' },
  { id: 'plasma_skimmer', name: 'Plasma Skimmer', shortName: 'Skimmer', weight: 2, classType: 'INDUSTRIAL', role: 'Energy Harvest', aiState: 'GUARD', doctrine: 'GUARD AI: Skims volatile nebula clouds to synthesize energy cells.' },
  { id: 'grav_extractor', name: 'Grav-Extractor', shortName: 'Grav Ext', weight: 2, classType: 'INDUSTRIAL', role: 'Gravity Harvest', aiState: 'GUARD', doctrine: 'GUARD AI: Attracts loose asteroid mineral nodes toward active Mining Barges.' },
  { id: 'assault_gunship', name: 'Assault Gunship', shortName: 'Gunship', weight: 3, classType: 'MEDIUM', role: 'Strafing Runs', aiState: 'SEEK', doctrine: 'SEEK AI: Heavy frontline brawler executing strafing passes.' },
  { id: 'command_escort', name: 'Command Escort', shortName: 'Cmd Esc', weight: 3, classType: 'MEDIUM', role: 'Capital Bodyguard', aiState: 'BODYGUARD', doctrine: 'BODYGUARD AI: Dedicated bodyguard that tethers to and shields flagship units.' },
  { id: 'aegis_repair', name: 'Aegis Repair', shortName: 'Aegis Rep', weight: 3, classType: 'MEDIUM', role: 'Field Maintenance', aiState: 'GUARD', doctrine: 'GUARD AI: Locks onto damaged friendly hulls, restoring hull quadrant plating.' },
  { id: 'vortex_minelayer', name: 'Vortex Minelayer', shortName: 'Minelayer', weight: 3, classType: 'MEDIUM', role: 'Spatial Traps', aiState: 'GUARD', doctrine: 'GUARD AI: Patrols flagship perimeter and drops explosive vortex mines.' },
  { id: 'lancer_corvette', name: 'Lancer Corvette', shortName: 'Lancer', weight: 4, classType: 'HEAVY', role: 'Anti-Armor Sniper', aiState: 'SEEK', doctrine: 'SEEK AI: Stand-off sniper that maintains range to fire railgun rounds.' },
  { id: 'cryo_flak', name: 'Cryo-Flak Frigate', shortName: 'Cryo-Flak', weight: 4, classType: 'HEAVY', role: 'Swarm Disruption', aiState: 'GUARD', doctrine: 'GUARD AI: Fires AOE cryo-flak shells that freeze enemy thrusters.' },
  { id: 'specter_jammer', name: 'Specter Jammer', shortName: 'Jammer', weight: 4, classType: 'HEAVY', role: 'Electronic Warfare', aiState: 'SEEK', doctrine: 'SEEK AI: EW Specialist that breaks enemy auto-targeting lock-ons.' },
  { id: 'battalion_command_ship', name: 'Battalion Command Ship', shortName: 'Batt Cmd', weight: 5, classType: 'CAPITAL', role: 'Fleet Command Hub', aiState: 'COMMAND_RELAY', doctrine: 'COMMAND_RELAY AI: Flagship command node with 4-quadrant shielding.' },
  { id: 'aegis_wall', name: 'Aegis Wall', shortName: 'Aegis Wall', weight: 5, classType: 'CAPITAL', role: 'Directional Shield', aiState: 'GUARD', doctrine: 'GUARD AI: Matches flagship orientation to project front shield barrier.' },
  { id: 'torpedo_bomber', name: 'Torpedo Bomber', shortName: 'T. Bomber', weight: 5, classType: 'CAPITAL', role: 'Capital Siege', aiState: 'SEEK', doctrine: 'SEEK AI: Anti-flagship platform firing heavy plasma torpedoes.' },
  { id: 'warp_frigate', name: 'Warp Frigate', shortName: 'Warp Frig', weight: 5, classType: 'CAPITAL', role: 'Teleport Anchor', aiState: 'GUARD', doctrine: 'GUARD AI: Spatial relay anchor that opens micro-wormholes for reserves.' },
  { id: 'gun_emplacement', name: 'Gun Emplacement', shortName: 'Turret', weight: 5, classType: 'CAPITAL', role: 'Static Defense', aiState: 'GUARD', doctrine: 'GUARD AI: Stationary defense platform locking down deposits.' }
];

export let UNIT_DB: UnitBlueprint[] = BASE_CATALOG_METADATA.map((m) => ({
  ...m,
  speed: '0.00',
  strafingSpeed: '0.00',
  turnRate: '0.00',
  angularVelocity: '0.00',
  accelerationCurve: '0.00',
  shields: '0',
  hull: '0',
  shieldRegenRate: '0.00',
  armorMitigation: '0.00',
  dps: '0.00',
  maxCooldown: '0 Ticks',
  projectileRange: '0',
  projectileSpeed: '0.00',
  optimalRange: '0',
  maxRange: '0',
  engagementRangeCap: '0',
  visionRange: '0',
  sensorRange: '0',
  aggroRange: '0',
  retreatMoraleThreshold: '0.00',
  squadCohesionLeashRange: '0',
  maxThermalCapacity: '0',
  lateralThrustPower: '0.00',
  reverseThrustPower: '0.00',
  driftCoefficient: '0.00',
  ammoCapacity: '0',
}));

export type SquadFormationType = 'WEDGE' | 'LINE_ABREAST' | 'ECHELON' | 'BOX_GUARD';
export type SquadDoctrineType = 'SEEK' | 'GUARD' | 'FLANK' | 'SCREEN' | 'ESCORT';
export type BattalionStanceType = 'AGGRESSIVE_BLITZ' | 'CONSOLIDATED_DEFENSE' | 'BALANCED_HOLD';

export interface TacticalSquadConfig {
  squadId: number;
  battalionId: number;
  leaderSlot: number;
  defaultFormation: SquadFormationType;
  defaultDoctrine: SquadDoctrineType;
  units: string[];
  buddyLinks?: { sourceSlot: number; targetSlot: number }[];
}

export interface TacticalBattalionConfig {
  battalionId: number;
  commandStance: BattalionStanceType;
  escorts: string[];
  squadIds: number[];
}

export interface LoadoutTacticalConfig {
  battalions?: TacticalBattalionConfig[];
  squads?: TacticalSquadConfig[];
}

const FORMATION_OPTIONS: SquadFormationType[] = ['WEDGE', 'LINE_ABREAST', 'ECHELON', 'BOX_GUARD'];
const DOCTRINE_OPTIONS: SquadDoctrineType[] = ['SEEK', 'GUARD', 'FLANK', 'SCREEN', 'ESCORT'];
const STANCE_OPTIONS: BattalionStanceType[] = ['AGGRESSIVE_BLITZ', 'BALANCED_HOLD', 'CONSOLIDATED_DEFENSE'];

export interface LoadoutData {
  id: number;
  playerId: number;
  loadoutIndex: number;
  name: string;
  fleetComposition: { [unitId: string]: number };
  squad1: string[];
  squad2: string[];
  squad3: string[];
  squad4: string[];
  squadLeaders?: { [squadKey: string]: number };
  tacticalConfig?: LoadoutTacticalConfig;
}

interface GarageProps {
  player: { id: number; username: string };
  onLaunchPractice: (activeLoadout: LoadoutData) => void;
  onLaunchBasicMatch?: (activeLoadout: LoadoutData) => void;
  onLogout: () => void;
  onNavigateHome: () => void;
}

export type FleetTier = typeof FLEET_TIERS[number];

const ASSET_FILENAME_MAP: { [unitId: string]: string } = {
  flagship: 'flagship.png', viper_interceptor: 'viper.png', recon_probe: 'recon.png', phantom_transport: 'phantom.png', ion_interceptor: 'ion.png',
  mining_barge: 'mining.png', supply_tender: 'supply.png', plasma_skimmer: 'plasma.png', grav_extractor: 'grav.png',
  assault_gunship: 'assault.png', command_escort: 'assault.png', aegis_repair: 'aegis.png', vortex_minelayer: 'vortex.png',
  lancer_corvette: 'lancer.png', cryo_flak: 'cryo.png', specter_jammer: 'specter.png', aegis_wall: 'wall.png',
  torpedo_bomber: 'torpedo.png', warp_frigate: 'warp.png', gun_emplacement: 'turret.png', battalion_command_ship: 'flagship.png'
};

const PREVIEW_ROTATION_CSS: { [unitId: string]: string } = {
  flagship: 'rotate(90deg)', battalion_command_ship: 'rotate(90deg)', command_escort: 'rotate(90deg)',
  aegis_repair: 'rotate(90deg)', assault_gunship: 'rotate(90deg)', grav_extractor: 'rotate(90deg)',
  mining_barge: 'rotate(90deg)', plasma_skimmer: 'rotate(90deg)', specter_jammer: 'rotate(90deg)',
  supply_tender: 'rotate(90deg)', torpedo_bomber: 'rotate(90deg)', vortex_minelayer: 'rotate(90deg)',
  lancer_corvette: 'rotate(-90deg)', viper_interceptor: 'rotate(-90deg)',
  cryo_flak: 'rotate(0deg)', ion_interceptor: 'rotate(0deg)', phantom_transport: 'rotate(0deg)',
  recon_probe: 'rotate(0deg)', gun_emplacement: 'rotate(0deg)', aegis_wall: 'rotate(0deg)',
  warp_frigate: 'rotate(0deg)'
};

const formatStat = (val: number | undefined, suffix: string = ''): string => {
  if (val === undefined || val === null) {
    return `0${suffix.includes('px') || suffix.includes('Ticks') ? suffix : ''}`;
  }
  return Number.isInteger(val) ? `${val}${suffix}` : `${val.toFixed(2)}${suffix}`;
};

export const GarageDashboard: React.FC<GarageProps> = ({
  player,
  onLaunchPractice,
  onLaunchBasicMatch,
  onLogout,
  onNavigateHome,
}) => {
  const { templates } = useUnitTemplates();

  const unitDbState: UnitBlueprint[] = useMemo(() => {
    const built = BASE_CATALOG_METADATA.map((meta) => {
      const t = templates[meta.id];
      return {
        ...meta,
        weight: t?.weightClass ?? meta.weight,
        speed: formatStat(t?.speed),
        strafingSpeed: formatStat(t?.strafingSpeed),
        turnRate: formatStat(t?.turnRate),
        angularVelocity: formatStat(t?.angularVelocity),
        accelerationCurve: formatStat(t?.accelerationCurve),
        shields: formatStat(t?.shieldBase),
        hull: formatStat(t?.hullBase),
        shieldRegenRate: formatStat(t?.shieldRegenRate),
        armorMitigation: formatStat(t?.armorMitigation),
        dps: formatStat(t?.dps),
        maxCooldown: formatStat(t?.maxCooldown, ' Ticks'),
        projectileRange: formatStat(t?.projectileRange),
        projectileSpeed: formatStat(t?.projectileSpeed),
        optimalRange: formatStat(t?.optimalRange),
        maxRange: formatStat(t?.maxRange),
        engagementRangeCap: formatStat(t?.engagementRangeCap),
        visionRange: formatStat(t?.visionRange),
        sensorRange: formatStat(t?.sensorRange),
        aggroRange: formatStat(t?.aggroRange),
        retreatMoraleThreshold: formatStat(t?.retreatMoraleThreshold),
        squadCohesionLeashRange: formatStat(t?.squadCohesionLeashRange),
        maxThermalCapacity: formatStat(t?.maxThermalCapacity),
        lateralThrustPower: formatStat(t?.lateralThrustPower),
        reverseThrustPower: formatStat(t?.reverseThrustPower),
        driftCoefficient: formatStat(t?.driftCoefficient),
        ammoCapacity: formatStat(t?.ammoCapacity),
      };
    });
    UNIT_DB = built;
    return built;
  }, [templates]);

  const [loadouts, setLoadouts] = useState<LoadoutData[]>([]);
  const [activeSlot, setActiveSlot] = useState<number>(1);
  const [activeTier, setActiveTier] = useState<FleetTier>('FLAGSHIP');
  const [activeLoadout, setActiveLoadout] = useState<LoadoutData | null>(null);
  const [inspectedUnitId, setInspectedUnitId] = useState<string>(BASE_CATALOG_METADATA[0].id);
  const [saving, setSaving] = useState(false);
  const [statusMsg, setStatusMsg] = useState('');

  const [pickerState, setPickerState] = useState<{ squadKey: typeof SQUAD_KEYS[number]; slotIdx: number } | null>(null);

  const inspectedUnit = useMemo(
    () => unitDbState.find((u) => u.id === inspectedUnitId) || unitDbState[0],
    [unitDbState, inspectedUnitId]
  );

  useEffect(() => {
    fetchLoadouts();
  }, [player.id]);

  const fetchLoadouts = async () => {
    try {
      const res = await fetch(`${API_BASE_URL}/api/loadouts?playerId=${player.id}`);
      const data = await res.json();
      if (Array.isArray(data)) {
        const formatted: LoadoutData[] = data.map((l) => {
          const parsedTac: LoadoutTacticalConfig =
            typeof l.tacticalConfig === 'string'
              ? JSON.parse(l.tacticalConfig)
              : l.tacticalConfig || {};
          const parsedLeaders: { [squadKey: string]: number } =
            typeof l.squadLeaders === 'string'
              ? JSON.parse(l.squadLeaders)
              : l.squadLeaders || {};
          if (parsedTac.squads) {
            parsedTac.squads.forEach((sq) => {
              const key = `squad${sq.squadId}`;
              if (parsedLeaders[key] === undefined && typeof sq.leaderSlot === 'number') {
                parsedLeaders[key] = sq.leaderSlot;
              }
            });
          }
          return {
            ...l,
            fleetComposition: typeof l.fleetComposition === 'string' ? JSON.parse(l.fleetComposition) : (l.fleetComposition || {}),
            squad1: typeof l.squad1 === 'string' ? JSON.parse(l.squad1) : (l.squad1 || []),
            squad2: typeof l.squad2 === 'string' ? JSON.parse(l.squad2) : (l.squad2 || []),
            squad3: typeof l.squad3 === 'string' ? JSON.parse(l.squad3) : (l.squad3 || []),
            squad4: typeof l.squad4 === 'string' ? JSON.parse(l.squad4) : (l.squad4 || []),
            squadLeaders: parsedLeaders,
            tacticalConfig: parsedTac,
          };
        });
        setLoadouts(formatted);
        const current = formatted.find((l) => l.loadoutIndex === activeSlot) || formatted[0];
        if (current) {
          setActiveLoadout(JSON.parse(JSON.stringify(current)));
        } else {
          setActiveLoadout({
            id: 0,
            playerId: player.id,
            loadoutIndex: activeSlot,
            name: `Loadout ${activeSlot}`,
            fleetComposition: {},
            squad1: [],
            squad2: [],
            squad3: [],
            squad4: [],
            squadLeaders: {},
          });
        }
      }
    } catch (err) {
      setStatusMsg('Telemetry connection failed.');
    }
  };

  const handleSelectSlot = (slotIdx: number) => {
    setActiveSlot(slotIdx);
    setPickerState(null);
    const selected = loadouts.find((l) => l.loadoutIndex === slotIdx);
    if (selected) {
      setActiveLoadout(JSON.parse(JSON.stringify(selected)));
    } else {
      setActiveLoadout({
        id: 0,
        playerId: player.id,
        loadoutIndex: slotIdx,
        name: `Loadout ${slotIdx}`,
        fleetComposition: {},
        squad1: [],
        squad2: [],
        squad3: [],
        squad4: [],
        squadLeaders: {},
      });
    }
  };

  const handleClearLoadout = () => {
    if (!activeLoadout) return;
    setActiveLoadout({
      ...activeLoadout,
      fleetComposition: {},
      squad1: [],
      squad2: [],
      squad3: [],
      squad4: [],
      squadLeaders: {},
    });
    setPickerState(null);
    setStatusMsg('SLOT CLEARED');
  };

  const updateFleetQuantity = (unitId: string, delta: number) => {
    if (!activeLoadout) return;
    const current = activeLoadout.fleetComposition[unitId] || 0;
    const nextVal = Math.max(0, current + delta);

    const newComp = { ...activeLoadout.fleetComposition, [unitId]: nextVal };
    let nextLoadout: LoadoutData = { ...activeLoadout, fleetComposition: newComp };

    if (nextVal === 0) {
      delete newComp[unitId];
      const nextLeaders = { ...(activeLoadout.squadLeaders || {}) };

      SQUAD_KEYS.forEach((sq) => {
        const oldList = activeLoadout[sq];
        const newList: string[] = [];
        const oldLeaderIdx = nextLeaders[sq];
        let newLeaderIdx: number | undefined;

        oldList.forEach((id, idx) => {
          if (id !== unitId) {
            if (oldLeaderIdx === idx) {
              newLeaderIdx = newList.length;
            }
            newList.push(id);
          }
        });

        nextLoadout = { ...nextLoadout, [sq]: newList };
        if (newLeaderIdx !== undefined) {
          nextLeaders[sq] = newLeaderIdx;
        } else {
          delete nextLeaders[sq];
        }
      });

      nextLoadout.squadLeaders = nextLeaders;
    }

    setActiveLoadout(nextLoadout);
  };

  const calculateTotalWeight = () => {
    if (!activeLoadout) return 0;
    return Object.entries(activeLoadout.fleetComposition).reduce((sum, [uId, count]) => {
      const u = unitDbState.find((x) => x.id === uId);
      return sum + (u ? u.weight * count : 0);
    }, 0);
  };

  const getAssignedCount = (unitId: string) => {
    if (!activeLoadout) return 0;
    const allSquads = SQUAD_KEYS.flatMap((sq) => activeLoadout[sq]);
    return allSquads.filter((id) => id === unitId).length;
  };

  const assignUnitToSlot = (squadKey: typeof SQUAD_KEYS[number], slotIdx: number, unitId: string) => {
    if (!activeLoadout) return;
    const arr = [...activeLoadout[squadKey]];
    arr[slotIdx] = unitId;
    setActiveLoadout({ ...activeLoadout, [squadKey]: arr });
    setPickerState(null);
  };

  const removeUnitFromSlot = (squadKey: typeof SQUAD_KEYS[number], slotIdx: number) => {
    if (!activeLoadout) return;
    const arr = [...activeLoadout[squadKey]];
    arr.splice(slotIdx, 1);

    const leaders = { ...(activeLoadout.squadLeaders || {}) };
    if (leaders[squadKey] === slotIdx) {
      delete leaders[squadKey];
    } else if (leaders[squadKey] !== undefined && leaders[squadKey] > slotIdx) {
      leaders[squadKey] = leaders[squadKey] - 1;
    }

    setActiveLoadout({ ...activeLoadout, [squadKey]: arr, squadLeaders: leaders });
  };

  const toggleSquadLeader = (squadKey: string, slotIdx: number) => {
    if (!activeLoadout) return;
    const currentLeaders = { ...(activeLoadout.squadLeaders || {}) };

    if (currentLeaders[squadKey] === slotIdx) {
      delete currentLeaders[squadKey];
    } else {
      currentLeaders[squadKey] = slotIdx;
    }

    setActiveLoadout({ ...activeLoadout, squadLeaders: currentLeaders });
  };

  const getSquadTactical = (sqIdx: number): TacticalSquadConfig => {
    const existing = activeLoadout?.tacticalConfig?.squads?.find((s) => s.squadId === sqIdx + 1);
    const sqKey = SQUAD_KEYS[sqIdx];
    const units = activeLoadout ? activeLoadout[sqKey] : [];
    const leaderSlot = activeLoadout?.squadLeaders?.[sqKey] ?? existing?.leaderSlot ?? 0;
    return {
      squadId: sqIdx + 1,
      battalionId: existing?.battalionId ?? 0,
      leaderSlot,
      defaultFormation: existing?.defaultFormation ?? 'WEDGE',
      defaultDoctrine: existing?.defaultDoctrine ?? 'SEEK',
      units,
      buddyLinks: existing?.buddyLinks ?? [],
    };
  };

  const updateSquadTactical = (sqIdx: number, patch: Partial<TacticalSquadConfig>) => {
    if (!activeLoadout) return;
    const currentSquads: TacticalSquadConfig[] = SQUAD_KEYS.map((_, i) => getSquadTactical(i));
    currentSquads[sqIdx] = { ...currentSquads[sqIdx], ...patch, squadId: sqIdx + 1 };
    setActiveLoadout({
      ...activeLoadout,
      tacticalConfig: {
        ...(activeLoadout.tacticalConfig || {}),
        squads: currentSquads,
      },
    });
  };

  const getBattalionStance = (battalionId: number): BattalionStanceType => {
    const found = activeLoadout?.tacticalConfig?.battalions?.find((b) => b.battalionId === battalionId);
    return found?.commandStance ?? 'BALANCED_HOLD';
  };

  const updateBattalionStance = (battalionId: number, commandStance: BattalionStanceType) => {
    if (!activeLoadout) return;
    const existing = activeLoadout.tacticalConfig?.battalions || [];
    const nextBatts: TacticalBattalionConfig[] = [1, 2].map((bid) => {
      const prev = existing.find((b) => b.battalionId === bid);
      return {
        battalionId: bid,
        commandStance: bid === battalionId ? commandStance : prev?.commandStance ?? 'BALANCED_HOLD',
        escorts: prev?.escorts ?? [],
        squadIds: SQUAD_KEYS.map((_, i) => i + 1).filter((sid) => getSquadTactical(sid - 1).battalionId === bid),
      };
    });
    setActiveLoadout({
      ...activeLoadout,
      tacticalConfig: {
        ...(activeLoadout.tacticalConfig || {}),
        battalions: nextBatts,
      },
    });
  };

  const buildSynchronizedTacticalConfig = (): LoadoutTacticalConfig => {
    const squads: TacticalSquadConfig[] = SQUAD_KEYS.map((sqKey, i) => {
      const base = getSquadTactical(i);
      return {
        ...base,
        units: activeLoadout ? activeLoadout[sqKey] : [],
        leaderSlot: activeLoadout?.squadLeaders?.[sqKey] ?? base.leaderSlot ?? 0,
      };
    });
    const battCount = Math.min(2, activeLoadout?.fleetComposition?.['battalion_command_ship'] || 0);
    const battalions: TacticalBattalionConfig[] = [];
    for (let bid = 1; bid <= battCount; bid++) {
      const prev = activeLoadout?.tacticalConfig?.battalions?.find((b) => b.battalionId === bid);
      battalions.push({
        battalionId: bid,
        commandStance: prev?.commandStance ?? 'BALANCED_HOLD',
        escorts: prev?.escorts ?? [],
        squadIds: squads.filter((s) => s.battalionId === bid && s.units.length > 0).map((s) => s.squadId),
      });
    }
    return { battalions, squads };
  };

  const saveCurrentLoadout = async () => {
    if (!activeLoadout) return;
    setSaving(true);
    setStatusMsg('');

    try {
      const tacticalConfig = buildSynchronizedTacticalConfig();
      const payload = {
        playerId: player.id,
        loadoutIndex: activeLoadout.loadoutIndex,
        name: activeLoadout.name,
        fleetComposition: activeLoadout.fleetComposition,
        squad1: activeLoadout.squad1,
        squad2: activeLoadout.squad2,
        squad3: activeLoadout.squad3,
        squad4: activeLoadout.squad4,
        squadLeaders: activeLoadout.squadLeaders || {},
        tacticalConfig,
      };

      const res = await fetch(`${API_BASE_URL}/api/loadouts/save`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });

      if (res.ok) {
        setStatusMsg('LOADOUT SAVED TO DATABASE');
        fetchLoadouts();
      } else {
        setStatusMsg('SAVE FAILED');
      }
    } catch (err) {
      setStatusMsg('SERVER ERROR');
    } finally {
      setSaving(false);
    }
  };

  if (!activeLoadout) {
    return <LoadingIndicator message="INITIALIZING HANGAR BAY..." />;
  }

  const totalWeight = calculateTotalWeight();
  const isOverCapacity = totalWeight > MAX_FLEET_WEIGHT;

  const getShipAssetUrl = (unitId: string) =>
    new URL(`../../assets/${ASSET_FILENAME_MAP[unitId] || 'viper.png'}`, import.meta.url).href;

  return (
    <div className="fixed inset-0 w-screen h-screen overflow-hidden bg-[#050811] text-slate-100 flex flex-col select-none">
      <MenuSpaceBackdrop accentTint="cyan" />

      {/* UNIFIED FROSTED COMMAND HEADER */}
      <header className="relative z-20 shrink-0 bg-[#070b15]/82 backdrop-blur-xl border-b border-white/[0.08] px-4 py-2.5 flex flex-wrap items-center justify-between shadow-[0_8px_30px_rgba(0,0,0,0.45)] gap-3">
        <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-cyan-400/55 via-sky-400/20 to-amber-400/40" />

        {/* Branding & Pilot */}
        <div className="flex items-center gap-3 shrink-0">
          <button
            type="button"
            onClick={onNavigateHome}
            className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white/[0.04] hover:bg-white/[0.1] border border-white/[0.1] text-slate-200 text-xs font-semibold transition cursor-pointer"
          >
            <IconArrowLeft size={13} className="text-slate-400" />
            <span>Bridge</span>
          </button>
          <div className="h-6 w-[1px] bg-white/[0.08]" />
          <div className="w-8 h-8 rounded-xl bg-cyan-500/12 border border-cyan-400/35 flex items-center justify-center text-cyan-300 shadow-[0_0_16px_rgba(34,211,238,0.18)]">
            <IconHangar size={16} />
          </div>
          <div>
            <h1 className="font-display text-base font-bold tracking-[0.1em] text-white uppercase leading-none">
              Hangar Bay Command
            </h1>
            <p className="text-[10px] font-mono text-slate-400 uppercase tracking-wider mt-0.5">
              Pilot: {player.username}
            </p>
          </div>
        </div>

        {/* Slot Selector & Fleet Tier Tabs */}
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="flex glass-recessed p-1 rounded-xl gap-1 shrink-0">
            {FLEET_SLOTS.map((idx) => (
              <button
                key={idx}
                type="button"
                onClick={() => handleSelectSlot(idx)}
                className={`px-2.5 py-1 rounded-lg text-[10px] font-mono font-bold uppercase transition-all cursor-pointer ${
                  activeSlot === idx
                    ? 'bg-cyan-400 text-slate-950 shadow-[0_0_12px_rgba(34,211,238,0.35)]'
                    : 'text-slate-400 hover:text-white hover:bg-white/[0.04]'
                }`}
              >
                Slot 0{idx}
              </button>
            ))}
          </div>

          <div className="flex glass-recessed p-1 rounded-xl gap-1 shrink-0">
            {FLEET_TIERS.map((tier) => (
              <button
                key={tier}
                type="button"
                onClick={() => setActiveTier(tier)}
                className={`px-3 py-1 rounded-lg text-[10px] font-mono font-bold uppercase transition-all cursor-pointer ${
                  activeTier === tier
                    ? 'bg-amber-400 text-slate-950 shadow-[0_0_12px_rgba(251,191,36,0.35)]'
                    : 'text-slate-400 hover:text-white hover:bg-white/[0.04]'
                }`}
              >
                {tier.replace('_', ' ')}
              </button>
            ))}
          </div>
        </div>

        {/* Loadout Name & Weight Bar */}
        <div className="flex items-center gap-3 glass-recessed px-3 py-1.5 rounded-xl flex-1 max-w-xs min-w-[210px]">
          <input
            type="text"
            value={activeLoadout.name}
            onChange={(e) => setActiveLoadout({ ...activeLoadout, name: e.target.value })}
            className="bg-transparent text-xs font-mono font-bold text-cyan-300 focus:outline-none w-28 truncate"
          />
          <div className="flex-1">
            <div
              className={`flex justify-between text-[9px] font-mono font-bold uppercase mb-1 ${
                isOverCapacity ? 'text-rose-400' : 'text-slate-400'
              }`}
            >
              <span>Weight</span>
              <span>
                {totalWeight}/{MAX_FLEET_WEIGHT}
              </span>
            </div>
            <div className="w-full bg-slate-900 h-1.5 rounded-full overflow-hidden">
              <div
                className={`h-full rounded-full transition-all ${
                  isOverCapacity
                    ? 'bg-rose-500 shadow-[0_0_10px_rgba(244,63,94,0.7)]'
                    : 'bg-gradient-to-r from-cyan-400 to-sky-400 shadow-[0_0_10px_rgba(34,211,238,0.5)]'
                }`}
                style={{ width: `${Math.min((totalWeight / MAX_FLEET_WEIGHT) * 100, 100)}%` }}
              />
            </div>
          </div>
        </div>

        {/* Action Controls */}
        <div className="flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={handleClearLoadout}
            className="bg-rose-500/10 hover:bg-rose-500/24 text-rose-300 border border-rose-400/35 font-semibold px-2.5 py-1.5 rounded-lg text-[11px] uppercase tracking-wider transition-all cursor-pointer"
            title="Wipe current loadout"
          >
            Clear
          </button>
          <button
            type="button"
            onClick={saveCurrentLoadout}
            disabled={saving}
            className="bg-gradient-to-r from-amber-400 to-orange-400 hover:from-amber-300 hover:to-orange-300 text-slate-950 font-display font-bold px-3.5 py-1.5 rounded-lg text-xs uppercase tracking-[0.12em] transition-all cursor-pointer shadow-md"
          >
            {saving ? 'Saving...' : 'Save'}
          </button>
          <button
            type="button"
            onClick={onLogout}
            title="Log Out"
            className="p-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/25 text-rose-300 border border-rose-400/30 transition-all cursor-pointer"
          >
            <IconLogout size={14} />
          </button>
        </div>
      </header>

      {/* MAIN 3-COLUMN GRID */}
      <div className="relative z-10 grid grid-cols-1 md:grid-cols-12 gap-3 p-3 flex-1 min-h-0 animate-menu-in">
        {/* COLUMN 1: REQUISITION CATALOG (Scrollable) */}
        <div className="md:col-span-3 glass-panel rounded-2xl p-3 flex flex-col min-h-0">
          <div className="flex justify-between items-center pb-2.5 border-b border-white/[0.08] mb-2.5 shrink-0">
            <h2 className="font-display text-sm font-bold uppercase tracking-[0.1em] text-white">
              Fleet Catalog
            </h2>
            <span className="text-[10px] font-mono text-slate-400 uppercase">Stock / Asgn</span>
          </div>

          <div className="flex-1 overflow-y-auto menu-scroll space-y-1.5 pr-1">
            {unitDbState.map((unit) => {
              const count = activeLoadout.fleetComposition[unit.id] || 0;
              const assigned = getAssignedCount(unit.id);
              const isSelected = inspectedUnit.id === unit.id;

              return (
                <div
                  key={unit.id}
                  onClick={() => setInspectedUnitId(unit.id)}
                  className={`border rounded-xl p-2 flex justify-between items-center gap-2 cursor-pointer transition-all ${
                    isSelected
                      ? 'bg-cyan-500/14 border-cyan-400/75 shadow-[0_0_16px_rgba(34,211,238,0.14)]'
                      : 'bg-white/[0.025] border-white/[0.07] hover:border-white/20 hover:bg-white/[0.05]'
                  }`}
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <img
                      src={getShipAssetUrl(unit.id)}
                      alt=""
                      className="w-7 h-7 object-contain shrink-0 opacity-90"
                    />
                    <div className="min-w-0">
                      <div className="text-xs font-semibold text-slate-100 truncate">
                        <span className="font-mono text-[10px] text-amber-300 mr-1">
                          {unit.weight}W
                        </span>
                        {unit.name}
                      </div>
                      <div
                        className={`text-[10px] font-mono ${
                          assigned < count ? 'text-cyan-300' : 'text-slate-400'
                        }`}
                      >
                        Stock: {count} · Asgn: {assigned}
                      </div>
                    </div>
                  </div>

                  <div
                    className="flex items-center gap-1 glass-recessed p-0.5 rounded-lg shrink-0"
                    onClick={(e) => e.stopPropagation()}
                  >
                    <button
                      type="button"
                      onClick={() => updateFleetQuantity(unit.id, -1)}
                      className="w-5 h-5 hover:bg-rose-500/20 text-rose-300 rounded flex items-center justify-center text-xs font-mono font-bold cursor-pointer transition"
                    >
                      -
                    </button>
                    <span className="w-4 text-center text-[11px] font-mono font-bold text-white">
                      {count}
                    </span>
                    <button
                      type="button"
                      onClick={() => updateFleetQuantity(unit.id, 1)}
                      className="w-5 h-5 hover:bg-cyan-500/20 text-cyan-300 rounded flex items-center justify-center text-xs font-mono font-bold cursor-pointer transition"
                    >
                      +
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        {/* COLUMN 2: HOTKEY SQUADS (Strict Formations Grid) */}
        <div className="md:col-span-6 glass-panel-elevated tactical-corners rounded-2xl p-3.5 flex flex-col min-h-0">
          <div className="flex flex-wrap justify-between items-center gap-2 pb-2.5 border-b border-white/[0.08] mb-2.5 shrink-0">
            <h2 className="font-display text-sm font-bold uppercase tracking-[0.12em] text-amber-300">
              Tactical Squads — {activeTier.replace('_', ' ')}
            </h2>
            {activeTier !== 'FLAGSHIP' ? (
              <div className="flex items-center gap-1.5">
                <span className="text-[9px] font-mono uppercase text-slate-400">Stance:</span>
                {STANCE_OPTIONS.map((st) => {
                  const bid = activeTier === 'BATTALION_1' ? 1 : 2;
                  const active = getBattalionStance(bid) === st;
                  return (
                    <button
                      key={st}
                      type="button"
                      onClick={() => updateBattalionStance(bid, st)}
                      className={`px-2 py-0.5 rounded text-[9px] font-mono font-bold uppercase cursor-pointer transition ${
                        active
                          ? 'bg-amber-400 text-slate-950'
                          : 'bg-white/[0.05] text-slate-400 hover:text-white'
                      }`}
                    >
                      {st.replace('_', ' ')}
                    </button>
                  );
                })}
              </div>
            ) : (
              <span className="text-[10px] font-mono text-slate-400 uppercase">
                Default Formation &amp; Doctrine · Emergent Overrides Active
              </span>
            )}
          </div>

          <div className="flex-1 grid grid-rows-4 gap-2.5 min-h-0">
            {SQUAD_KEYS.map((sqKey, sqIdx) => {
              const sqList = activeLoadout[sqKey];
              const leaderIdx = activeLoadout.squadLeaders?.[sqKey];
              const tac = getSquadTactical(sqIdx);

              return (
                <div
                  key={sqKey}
                  className="glass-recessed rounded-xl p-2.5 flex flex-col justify-between min-h-0"
                >
                  <div className="flex flex-wrap justify-between items-center gap-1.5 mb-1.5">
                    <div className="flex items-center gap-2">
                      <span className="text-[10px] font-mono font-bold uppercase tracking-[0.14em] text-amber-300">
                        Squad [{sqIdx + 1}]
                      </span>
                      <span className="text-[9px] font-mono text-slate-400 uppercase">
                        {sqList.length}/{SQUAD_SLOTS.length}
                      </span>
                    </div>

                    <div className="flex items-center gap-1.5">
                      <select
                        value={tac.defaultFormation}
                        onChange={(e) =>
                          updateSquadTactical(sqIdx, {
                            defaultFormation: e.target.value as SquadFormationType,
                          })
                        }
                        title="Default Formation Geometry"
                        className="bg-[#090f1d] border border-white/15 rounded px-1.5 py-0.5 text-[9px] font-mono font-bold text-cyan-300 uppercase focus:outline-none focus:border-cyan-400 cursor-pointer"
                      >
                        {FORMATION_OPTIONS.map((f) => (
                          <option key={f} value={f}>
                            {f.replace('_', ' ')}
                          </option>
                        ))}
                      </select>
                      <select
                        value={tac.defaultDoctrine}
                        onChange={(e) =>
                          updateSquadTactical(sqIdx, {
                            defaultDoctrine: e.target.value as SquadDoctrineType,
                          })
                        }
                        title="Default Tactical Doctrine"
                        className="bg-[#090f1d] border border-white/15 rounded px-1.5 py-0.5 text-[9px] font-mono font-bold text-amber-300 uppercase focus:outline-none focus:border-amber-400 cursor-pointer"
                      >
                        {DOCTRINE_OPTIONS.map((d) => (
                          <option key={d} value={d}>
                            {d}
                          </option>
                        ))}
                      </select>
                      <select
                        value={tac.battalionId}
                        onChange={(e) =>
                          updateSquadTactical(sqIdx, { battalionId: Number(e.target.value) })
                        }
                        title="Assigned Command Bay"
                        className="bg-[#090f1d] border border-white/15 rounded px-1.5 py-0.5 text-[9px] font-mono text-slate-300 uppercase focus:outline-none focus:border-sky-400 cursor-pointer"
                      >
                        <option value={0}>Flagship Bay</option>
                        <option value={1}>Battalion 1</option>
                        <option value={2}>Battalion 2</option>
                      </select>
                    </div>
                  </div>

                  <div className="grid grid-cols-5 gap-2 flex-1 min-h-0">
                    {SQUAD_SLOTS.map((slotIdx) => {
                      const unitId = sqList[slotIdx];
                      const unitObj = unitId ? unitDbState.find((u) => u.id === unitId) : null;
                      const isLeader = leaderIdx === slotIdx;

                      if (unitObj) {
                        return (
                          <div
                            key={slotIdx}
                            onClick={() => setPickerState({ squadKey: sqKey, slotIdx })}
                            className={`border rounded-lg p-1.5 flex flex-col justify-between cursor-pointer transition-all ${
                              isLeader
                                ? 'bg-amber-500/14 border-amber-400/75 shadow-[0_0_14px_rgba(251,191,36,0.16)]'
                                : 'bg-cyan-500/10 border-cyan-400/45 hover:border-cyan-300'
                            }`}
                          >
                            <div className="flex justify-between items-center gap-1">
                              <span
                                className={`text-[10px] font-semibold truncate ${
                                  isLeader ? 'text-amber-300' : 'text-cyan-200'
                                }`}
                              >
                                {unitObj.shortName}
                              </span>
                              <button
                                type="button"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  toggleSquadLeader(sqKey, slotIdx);
                                }}
                                className={`text-[8px] font-mono font-bold px-1 rounded transition-all cursor-pointer ${
                                  isLeader
                                    ? 'bg-amber-400 text-slate-950'
                                    : 'bg-white/[0.06] text-slate-400 hover:text-amber-300'
                                }`}
                                title="Set Squad Leader"
                              >
                                LDR
                              </button>
                            </div>

                            <div className="flex justify-between items-center text-[9px] font-mono text-slate-400">
                              <span>{unitObj.weight}W</span>
                              <button
                                type="button"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  removeUnitFromSlot(sqKey, slotIdx);
                                }}
                                className="text-rose-400 hover:text-rose-200 font-bold cursor-pointer"
                              >
                                ✕
                              </button>
                            </div>
                          </div>
                        );
                      }

                      return (
                        <div
                          key={slotIdx}
                          onClick={() => setPickerState({ squadKey: sqKey, slotIdx })}
                          className="bg-white/[0.02] border border-dashed border-white/[0.1] rounded-lg flex items-center justify-center text-[10px] font-mono text-slate-500 hover:border-cyan-400/60 hover:text-cyan-300 hover:bg-cyan-500/[0.06] cursor-pointer transition"
                        >
                          + Empty
                        </div>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>

          {statusMsg && (
            <div className="text-emerald-300 font-mono text-[11px] text-center mt-2">
              {statusMsg}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 mt-3 shrink-0">
            {onLaunchBasicMatch && (
              <button
                type="button"
                disabled={isOverCapacity || totalWeight === 0}
                onClick={async () => {
                  await saveCurrentLoadout();
                  onLaunchBasicMatch({ ...activeLoadout, tacticalConfig: buildSynchronizedTacticalConfig() });
                }}
                className={`w-full font-display font-bold py-2.5 rounded-xl text-sm uppercase tracking-[0.12em] inline-flex items-center justify-center gap-2 transition-all ${
                  isOverCapacity || totalWeight === 0
                    ? 'bg-white/[0.05] text-slate-500 border border-white/10 cursor-not-allowed'
                    : 'bg-gradient-to-r from-emerald-400 to-cyan-400 hover:from-emerald-300 hover:to-cyan-300 text-slate-950 shadow-[0_8px_24px_rgba(52,211,153,0.28)] cursor-pointer'
                }`}
              >
                <span>{isOverCapacity ? 'Over 100W Cap' : 'Launch 100W Basic Match'}</span>
                {!isOverCapacity && totalWeight > 0 && <IconArrowRight size={15} />}
              </button>
            )}
            <button
              type="button"
              disabled={isOverCapacity || totalWeight === 0}
              onClick={() => onLaunchPractice(activeLoadout)}
              className={`w-full font-display font-bold py-2.5 rounded-xl text-sm uppercase tracking-[0.12em] inline-flex items-center justify-center gap-2 transition-all ${
                !onLaunchBasicMatch ? 'sm:col-span-2 ' : ''
              }${
                isOverCapacity || totalWeight === 0
                  ? 'bg-white/[0.05] text-slate-500 border border-white/10 cursor-not-allowed'
                  : 'bg-gradient-to-r from-cyan-400 to-sky-400 hover:from-cyan-300 hover:to-sky-300 text-slate-950 shadow-[0_8px_24px_rgba(34,211,238,0.28)] cursor-pointer'
              }`}
            >
              <span>
                {isOverCapacity
                  ? 'Over Capacity'
                  : totalWeight === 0
                  ? 'Requisition Fleet First'
                  : 'Sandbox Practice'}
              </span>
              {!isOverCapacity && totalWeight > 0 && <IconArrowRight size={15} />}
            </button>
          </div>
        </div>

        {/* COLUMN 3: COMPREHENSIVE TELEMETRY INSPECTOR */}
        <div className="md:col-span-3 glass-panel rounded-2xl p-3 flex flex-col min-h-0">
          <div className="flex justify-between items-center pb-2.5 border-b border-white/[0.08] mb-2.5 shrink-0">
            <h2 className="font-display text-sm font-bold uppercase tracking-[0.1em] text-white">
              Telemetry &amp; DB Specs
            </h2>
            <span className="text-[9px] font-mono text-emerald-300 uppercase">PGSQL</span>
          </div>

          <div className="flex flex-col flex-1 min-h-0 space-y-2.5 overflow-y-auto menu-scroll pr-1">
            {/* HOLOGRAPHIC SHIP PREVIEW PEDESTAL */}
            <div className="glass-recessed rounded-xl aspect-[16/11] w-full flex flex-col items-center justify-center relative shrink-0 p-3 overflow-hidden">
              <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_center,rgba(34,211,238,0.16),transparent_68%)]" />
              <div className="pointer-events-none absolute w-28 h-28 rounded-full border border-cyan-400/20" />
              <div className="pointer-events-none absolute w-40 h-40 rounded-full border border-dashed border-white/[0.07]" />
              <img
                src={getShipAssetUrl(inspectedUnit.id)}
                alt={inspectedUnit.name}
                className="relative z-10 max-h-[84px] max-w-[110px] object-contain drop-shadow-[0_0_16px_rgba(34,211,238,0.55)]"
                style={{ transform: PREVIEW_ROTATION_CSS[inspectedUnit.id] || 'rotate(0deg)' }}
              />
              <span className="relative z-10 font-display text-sm font-bold tracking-[0.12em] uppercase text-cyan-200 mt-3">
                {inspectedUnit.name}
              </span>
            </div>

            {/* Comprehensive Specs Grid */}
            <div className="grid grid-cols-2 gap-1.5 shrink-0">
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Weight Class</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.weight} SLOTS</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Speed</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.speed}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Strafing Speed</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.strafingSpeed}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Turn Rate</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.turnRate}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Angular Vel</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.angularVelocity}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Accel Curve</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.accelerationCurve}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Shield Base</div>
                <div className="text-[11px] font-mono font-bold text-cyan-300">{inspectedUnit.shields} / QUAD</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Shield Regen</div>
                <div className="text-[11px] font-mono font-bold text-cyan-300">{inspectedUnit.shieldRegenRate}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Hull Base</div>
                <div className="text-[11px] font-mono font-bold text-rose-300">{inspectedUnit.hull} / QUAD</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Armor Mitig.</div>
                <div className="text-[11px] font-mono font-bold text-rose-300">{inspectedUnit.armorMitigation}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">DPS Output</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.dps}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Max Cooldown</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.maxCooldown}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Proj Range</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.projectileRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Proj Speed</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.projectileSpeed}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Optimal Range</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.optimalRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Max Range</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.maxRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Engage Cap</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.engagementRangeCap}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Vision Range</div>
                <div className="text-[11px] font-mono font-bold text-sky-300">{inspectedUnit.visionRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Sensor Range</div>
                <div className="text-[11px] font-mono font-bold text-sky-300">{inspectedUnit.sensorRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Aggro Range</div>
                <div className="text-[11px] font-mono font-bold text-sky-300">{inspectedUnit.aggroRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Retreat Thresh</div>
                <div className="text-[11px] font-mono font-bold text-purple-300">{inspectedUnit.retreatMoraleThreshold}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Squad Leash</div>
                <div className="text-[11px] font-mono font-bold text-purple-300">{inspectedUnit.squadCohesionLeashRange}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Thermal Cap</div>
                <div className="text-[11px] font-mono font-bold text-rose-300">{inspectedUnit.maxThermalCapacity}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Lateral Thrust</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.lateralThrustPower}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Reverse Thrust</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.reverseThrustPower}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Drift Coeff</div>
                <div className="text-[11px] font-mono font-bold text-white">{inspectedUnit.driftCoefficient}</div>
              </div>
              <div className="glass-recessed rounded-lg p-2 col-span-2">
                <div className="text-[9px] font-mono text-slate-500 uppercase">Ammo Capacity</div>
                <div className="text-[11px] font-mono font-bold text-amber-300">{inspectedUnit.ammoCapacity}</div>
              </div>
            </div>

            {/* Doctrine Description */}
            <div className="glass-recessed rounded-xl p-3 shrink-0">
              <span className="text-[10px] font-mono font-bold uppercase tracking-wider text-amber-300 block mb-1">
                Tactical Doctrine
              </span>
              <p className="text-[11px] text-slate-300 leading-relaxed">{inspectedUnit.doctrine}</p>
            </div>
          </div>
        </div>
      </div>

      {/* UNIT SELECTOR MODAL */}
      {pickerState && (
        <div
          onClick={() => setPickerState(null)}
          className="fixed inset-0 bg-[#03060d]/80 backdrop-blur-md z-50 flex justify-center items-center p-4"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-sm glass-panel-elevated tactical-corners rounded-2xl p-5 flex flex-col gap-3 animate-menu-in"
          >
            <div className="flex justify-between items-center border-b border-white/[0.08] pb-2.5">
              <span className="font-display text-base font-bold text-cyan-300 uppercase tracking-[0.1em]">
                Assign Unit — Squad [{pickerState.squadKey.replace('squad', '')}]
              </span>
              <button
                type="button"
                onClick={() => setPickerState(null)}
                className="p-1 rounded-lg bg-white/[0.05] hover:bg-white/[0.12] text-slate-300 cursor-pointer"
              >
                <IconClose size={14} />
              </button>
            </div>

            <div className="overflow-y-auto menu-scroll max-h-64 space-y-2 pr-1">
              {Object.entries(activeLoadout.fleetComposition).map(([uId, reqCount]) => {
                const assigned = getAssignedCount(uId);
                const unassignedStock = reqCount - assigned;

                const isCurrentlyAssignedHere =
                  activeLoadout[pickerState.squadKey][pickerState.slotIdx] === uId;
                if (unassignedStock <= 0 && !isCurrentlyAssignedHere) return null;

                const u = unitDbState.find((x) => x.id === uId);
                if (!u) return null;

                return (
                  <button
                    key={uId}
                    type="button"
                    onClick={() => assignUnitToSlot(pickerState.squadKey, pickerState.slotIdx, uId)}
                    className="w-full bg-white/[0.03] border border-white/[0.08] hover:border-cyan-400/60 hover:bg-cyan-500/10 rounded-xl p-2.5 flex justify-between items-center text-left transition-all cursor-pointer"
                  >
                    <div className="flex items-center gap-2.5">
                      <img src={getShipAssetUrl(u.id)} alt="" className="w-6 h-6 object-contain" />
                      <span className="text-xs font-semibold text-white">{u.name}</span>
                    </div>
                    <span className="text-[10px] font-mono text-cyan-300 font-bold">
                      Avail: {unassignedStock + (isCurrentlyAssignedHere ? 1 : 0)}
                    </span>
                  </button>
                );
              })}

              {Object.entries(activeLoadout.fleetComposition).every(
                ([uId, reqCount]) => reqCount - getAssignedCount(uId) <= 0
              ) && (
                <div className="text-rose-300 text-xs text-center py-5 leading-relaxed">
                  No unassigned units available in Catalog. Increase stock on the left panel first.
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
