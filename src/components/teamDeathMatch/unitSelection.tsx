// src/components/teamDeathMatch/unitSelection.tsx
import React, { useMemo, useState } from 'react';
import { useUnitTemplates } from '../../hooks/useUnitTemplates';
import { SPRITE_MANIFEST, UNIT_ASSET_FILENAMES } from '../../renderer/spriteRegistry';
import { UNIT_DB, UnitBlueprint } from '../garage/GarageDashboard';
import { MenuHeader } from '../common/MenuHeader';
import { MenuSpaceBackdrop } from '../common/MenuSpaceBackdrop';
import { IconArrowRight, IconCheck, IconCrosshair } from '../common/TacticalIcons';

type UnitClassFilter = 'ALL' | UnitBlueprint['classType'];

interface TdmUnitItem {
  id: string;
  name: string;
  role: string;
  classType: UnitBlueprint['classType'];
  weight: number;
  desc: string;
  sprite: string;
}

const CLASS_FILTERS: ReadonlyArray<{ id: UnitClassFilter; label: string }> = [
  { id: 'ALL', label: 'All' },
  { id: 'LIGHT', label: 'Light' },
  { id: 'INDUSTRIAL', label: 'Ind' },
  { id: 'MEDIUM', label: 'Med' },
  { id: 'HEAVY', label: 'Heavy' },
  { id: 'CAPITAL', label: 'Cap' },
];

const CLASS_BADGE_STYLE: Record<UnitBlueprint['classType'], string> = {
  LIGHT: 'text-cyan-300 border-cyan-400/30 bg-cyan-500/10',
  INDUSTRIAL: 'text-amber-300 border-amber-400/30 bg-amber-500/10',
  MEDIUM: 'text-sky-300 border-sky-400/30 bg-sky-500/10',
  HEAVY: 'text-purple-300 border-purple-400/30 bg-purple-500/10',
  CAPITAL: 'text-rose-300 border-rose-400/30 bg-rose-500/10',
};

const CLASS_ORDER: Record<UnitBlueprint['classType'], number> = {
  LIGHT: 0,
  INDUSTRIAL: 1,
  MEDIUM: 2,
  HEAVY: 3,
  CAPITAL: 4,
};

function formatUnitName(id: string): string {
  return id
    .split('_')
    .map((w) => (w ? w.charAt(0).toUpperCase() + w.slice(1) : ''))
    .join(' ');
}

function inferClassType(weight: number): UnitBlueprint['classType'] {
  if (weight <= 1) return 'LIGHT';
  if (weight === 2) return 'INDUSTRIAL';
  if (weight === 3) return 'MEDIUM';
  if (weight === 4) return 'HEAVY';
  return 'CAPITAL';
}

function resolveUnitSprite(unitId: string): string {
  const filename = UNIT_ASSET_FILENAMES[unitId] || 'viper.png';
  return SPRITE_MANIFEST[filename]?.url || SPRITE_MANIFEST['viper.png'].url;
}

interface TdmUnitSelectionScreenProps {
  onProceedToMapSelect: (pilotedUnit: string, customPool: string[]) => void;
  onBack: () => void;
}

export const TdmUnitSelectionScreen: React.FC<TdmUnitSelectionScreenProps> = ({
  onProceedToMapSelect,
  onBack,
}) => {
  const { templates } = useUnitTemplates();
  const [selectedUnitId, setSelectedUnitId] = useState<string>('viper_interceptor');
  const [classFilter, setClassFilter] = useState<UnitClassFilter>('ALL');

  // Defaults to true (enabled) for every unit class unless explicitly toggled off
  const [spawnPool, setSpawnPool] = useState<Record<string, boolean>>({});

  const allUnits = useMemo<TdmUnitItem[]>(() => {
    const metaById = new Map<string, UnitBlueprint>(UNIT_DB.map((u) => [u.id, u]));
    const seen = new Set<string>();
    const ids: string[] = [];

    for (const u of UNIT_DB) {
      seen.add(u.id);
      ids.push(u.id);
    }
    for (const key of Object.keys(templates)) {
      if (!seen.has(key)) {
        seen.add(key);
        ids.push(key);
      }
    }

    return ids
      .map((id) => {
        const meta = metaById.get(id);
        const tpl = templates[id];
        const weight = tpl?.weightClass ?? meta?.weight ?? 1;
        const classType = meta?.classType ?? inferClassType(weight);

        return {
          id,
          name: meta?.name || formatUnitName(id),
          role: meta?.role || 'Combat Hull',
          classType,
          weight,
          desc: meta?.doctrine || 'Live PostgreSQL unit blueprint ready for 20v20 skirmish deployment.',
          sprite: resolveUnitSprite(id),
        };
      })
      .sort((a, b) => {
        if (a.weight !== b.weight) return a.weight - b.weight;
        if (CLASS_ORDER[a.classType] !== CLASS_ORDER[b.classType]) {
          return CLASS_ORDER[a.classType] - CLASS_ORDER[b.classType];
        }
        return a.name.localeCompare(b.name);
      });
  }, [templates]);

  const filteredUnits = useMemo(
    () =>
      classFilter === 'ALL'
        ? allUnits
        : allUnits.filter((u) => u.classType === classFilter),
    [allUnits, classFilter]
  );

  const selectedUnit =
    allUnits.find((u) => u.id === selectedUnitId) || allUnits[0];
  const liveStats = templates[selectedUnit.id];

  const isInPool = (id: string) => spawnPool[id] ?? true;

  const activePool = useMemo(
    () => allUnits.filter((u) => spawnPool[u.id] ?? true).map((u) => u.id),
    [allUnits, spawnPool]
  );

  const isPoolEmpty = activePool.length === 0;

  const handleToggleSpawnPool = (id: string) => {
    setSpawnPool((prev) => ({
      ...prev,
      [id]: !(prev[id] ?? true),
    }));
  };

  const handleSetFilteredPool = (select: boolean) => {
    setSpawnPool((prev) => {
      const next = { ...prev };
      for (const unit of filteredUnits) {
        next[unit.id] = select;
      }
      return next;
    });
  };

  const handlePilotedOnly = () => {
    const next: Record<string, boolean> = {};
    for (const unit of allUnits) {
      next[unit.id] = unit.id === selectedUnit.id;
    }
    setSpawnPool(next);
  };

  const handleDeploy = () => {
    if (isPoolEmpty) return;
    onProceedToMapSelect(selectedUnit.id, activePool);
  };

  return (
    <div className="fixed inset-0 flex flex-col h-screen w-screen bg-[#050811] text-slate-100 select-none overflow-hidden">
      <MenuSpaceBackdrop accentTint="cyan" />

      <MenuHeader
        compact
        title="20v20 Team Deathmatch"
        subtitle="Step 1 of 2 · Piloted Hull & Full Fleet Spawn Pool"
        accent="cyan"
        icon={<IconCrosshair size={16} />}
        backLabel="Command Bridge"
        onBack={onBack}
        rightSlot={
          <div className="flex items-center gap-2 px-3 py-1 rounded-xl glass-recessed text-[11px] font-mono text-slate-300">
            <span className="text-slate-500">POOL</span>
            <strong className={isPoolEmpty ? 'text-rose-400' : 'text-cyan-300'}>
              {activePool.length}/{allUnits.length}
            </strong>
          </div>
        }
      />

      {/* Centered Compact Loadout Deck */}
      <main className="relative z-10 flex-1 min-h-0 overflow-y-auto casino-scroll">
        <div className="max-w-5xl mx-auto min-h-full px-5 py-5 flex items-center justify-center animate-menu-in">
          <div className="w-full grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
            {/* Left: Unified Full Fleet Roster (All Classes, Bounded Scroll) */}
            <section className="lg:col-span-7 rounded-2xl glass-panel flex flex-col overflow-hidden h-[480px]">
              {/* Pinned Header */}
              <div className="shrink-0 px-4 py-2.5 bg-white/[0.02] border-b border-white/[0.08] flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <h2 className="font-display text-base font-bold uppercase tracking-[0.09em] text-white leading-none">
                      Fleet Roster
                    </h2>
                    <span className="px-1.5 py-0.5 rounded-full bg-cyan-500/12 border border-cyan-400/35 text-cyan-300 text-[9px] font-mono font-bold uppercase">
                      {activePool.length}/{allUnits.length} Active
                    </span>
                  </div>
                  <p className="text-[10px] text-slate-400 mt-0.5">
                    Click card to pilot · Toggle check to include in 20v20 AI spawns.
                  </p>
                </div>

                <div className="flex items-center gap-1 shrink-0">
                  <button
                    type="button"
                    onClick={() => handleSetFilteredPool(true)}
                    title={
                      classFilter === 'ALL'
                        ? 'Enable all unit classes'
                        : `Enable all ${classFilter.toLowerCase()} classes`
                    }
                    className="px-2 py-1 rounded-md bg-white/[0.04] hover:bg-cyan-500/15 border border-white/10 hover:border-cyan-400/40 text-cyan-300 text-[10px] font-mono font-semibold cursor-pointer transition"
                  >
                    All
                  </button>
                  <button
                    type="button"
                    onClick={handlePilotedOnly}
                    title="Set AI spawn pool to mirror your currently piloted hull"
                    className="px-2 py-1 rounded-md bg-white/[0.04] hover:bg-amber-500/15 border border-white/10 hover:border-amber-400/40 text-amber-300 text-[10px] font-mono font-semibold cursor-pointer transition"
                  >
                    Mirror
                  </button>
                  <button
                    type="button"
                    onClick={() => handleSetFilteredPool(false)}
                    title={
                      classFilter === 'ALL'
                        ? 'Clear all unit classes'
                        : `Clear all ${classFilter.toLowerCase()} classes`
                    }
                    className="px-2 py-1 rounded-md bg-white/[0.04] hover:bg-rose-500/15 border border-white/10 hover:border-rose-400/40 text-rose-300 text-[10px] font-mono font-semibold cursor-pointer transition"
                  >
                    Clear
                  </button>
                </div>
              </div>

              {/* Pinned Class Filter Strip */}
              <div className="shrink-0 px-3 py-1.5 bg-[#040814]/45 border-b border-white/[0.07] flex items-center gap-1 overflow-x-auto casino-scroll">
                {CLASS_FILTERS.map((f) => {
                  const active = classFilter === f.id;
                  const count =
                    f.id === 'ALL'
                      ? allUnits.length
                      : allUnits.filter((u) => u.classType === f.id).length;
                  return (
                    <button
                      key={f.id}
                      type="button"
                      onClick={() => setClassFilter(f.id)}
                      className={`px-2 py-0.5 rounded-md text-[10px] font-mono font-semibold uppercase tracking-wider border cursor-pointer transition shrink-0 ${
                        active
                          ? 'bg-cyan-500/18 border-cyan-400/50 text-cyan-200'
                          : 'bg-white/[0.025] border-white/[0.07] text-slate-400 hover:text-slate-200 hover:border-white/15'
                      }`}
                    >
                      {f.label}{' '}
                      <span className={active ? 'text-cyan-300/80' : 'text-slate-500'}>
                        {count}
                      </span>
                    </button>
                  );
                })}
              </div>

              {/* Independently Scrollable Roster Grid */}
              <div className="flex-1 min-h-0 overflow-y-auto casino-scroll casino-scroll-panel p-2.5">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-1.5">
                  {filteredUnits.map((unit) => {
                    const isPiloted = selectedUnit.id === unit.id;
                    const inPool = isInPool(unit.id);

                    return (
                      <div
                        key={unit.id}
                        role="button"
                        tabIndex={0}
                        onClick={() => setSelectedUnitId(unit.id)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault();
                            setSelectedUnitId(unit.id);
                          }
                        }}
                        className={`group flex items-center justify-between gap-2 px-2.5 py-2 rounded-xl border text-left cursor-pointer transition-all focus:outline-none focus:ring-1 focus:ring-cyan-400/60 ${
                          isPiloted
                            ? 'bg-cyan-500/[0.13] border-cyan-400/75 shadow-[0_0_18px_rgba(34,211,238,0.14)]'
                            : inPool
                            ? 'bg-white/[0.03] border-white/[0.08] hover:border-white/22 hover:bg-white/[0.055]'
                            : 'bg-[#040814]/55 border-white/[0.05] hover:border-white/15 opacity-70 hover:opacity-95'
                        }`}
                      >
                        <div className="flex items-center gap-2 min-w-0">
                          <div
                            className={`w-9 h-9 rounded-lg glass-recessed flex items-center justify-center p-1 shrink-0 border transition ${
                              isPiloted ? 'border-cyan-400/45' : 'border-white/[0.06]'
                            }`}
                          >
                            <img
                              src={unit.sprite}
                              alt={unit.name}
                              className={`w-full h-full object-contain transition ${
                                isPiloted || inPool ? 'opacity-100' : 'opacity-45 grayscale'
                              }`}
                            />
                          </div>

                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <span
                                className={`text-xs font-semibold truncate ${
                                  isPiloted ? 'text-white' : 'text-slate-200'
                                }`}
                              >
                                {unit.name}
                              </span>
                              {isPiloted && (
                                <span className="px-1.5 py-0.25 rounded bg-cyan-400 text-slate-950 text-[8px] font-mono font-extrabold uppercase tracking-wider shrink-0">
                                  Pilot
                                </span>
                              )}
                            </div>
                            <div className="flex items-center gap-1.5 text-[10px] font-mono text-slate-400 truncate mt-0.5">
                              <span className="truncate">{unit.role}</span>
                              <span className="text-slate-500 shrink-0">· {unit.weight}W</span>
                            </div>
                          </div>
                        </div>

                        {/* Dedicated AI Spawn Pool Toggle */}
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            handleToggleSpawnPool(unit.id);
                          }}
                          aria-pressed={inPool}
                          title={
                            inPool
                              ? `Remove ${unit.name} from AI spawn pool`
                              : `Include ${unit.name} in AI spawn pool`
                          }
                          className="p-1.5 -mr-1 rounded-lg hover:bg-white/[0.06] transition shrink-0 cursor-pointer"
                        >
                          <span
                            className={`w-4.5 h-4.5 rounded-md border flex items-center justify-center transition ${
                              inPool
                                ? 'bg-cyan-400 border-cyan-300 text-slate-950 shadow-[0_0_8px_rgba(34,211,238,0.35)]'
                                : 'bg-[#040814]/80 border-white/20 text-transparent hover:border-white/35'
                            }`}
                          >
                            <IconCheck size={11} />
                          </span>
                        </button>
                      </div>
                    );
                  })}
                </div>
              </div>
            </section>

            {/* Right: Compact Piloted Hull Inspector & Next-Step CTA */}
            <section className="lg:col-span-5 rounded-2xl glass-panel-elevated tactical-corners p-4 flex flex-col justify-between gap-4 lg:h-[480px]">
              <div className="flex flex-col gap-3.5 min-h-0">
                {/* Hull Header */}
                <div className="flex items-start gap-3.5">
                  <div className="relative w-18 h-18 rounded-xl glass-recessed flex items-center justify-center p-2 shrink-0 overflow-hidden border border-cyan-400/20">
                    <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_center,rgba(34,211,238,0.18),transparent_68%)]" />
                    <img
                      src={selectedUnit.sprite}
                      alt={selectedUnit.name}
                      className="relative z-10 w-full h-full object-contain animate-ship-float drop-shadow-[0_0_12px_rgba(34,211,238,0.45)]"
                    />
                  </div>

                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-1.5 mb-1">
                      <span
                        className={`px-1.5 py-0.25 rounded border text-[9px] font-mono font-bold uppercase ${
                          CLASS_BADGE_STYLE[selectedUnit.classType]
                        }`}
                      >
                        {selectedUnit.classType}
                      </span>
                      <span className="text-[10px] font-mono text-slate-400 truncate">
                        {selectedUnit.role}
                      </span>
                    </div>
                    <h2 className="font-display text-xl font-bold uppercase tracking-wide text-white leading-tight truncate">
                      {selectedUnit.name}
                    </h2>
                    <p className="text-[11px] text-slate-300/85 leading-relaxed mt-1 line-clamp-3">
                      {selectedUnit.desc}
                    </p>
                  </div>
                </div>

                {/* Compact Live PostgreSQL Telemetry Grid */}
                <div className="rounded-xl glass-recessed p-3">
                  <div className="flex items-center justify-between pb-2 mb-2 border-b border-white/[0.07]">
                    <span className="text-[9px] font-mono font-bold uppercase tracking-[0.15em] text-slate-400">
                      Live Telemetry
                    </span>
                    <span className="inline-flex items-center gap-1 text-[9px] font-mono text-emerald-300">
                      <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" />
                      {liveStats ? 'SYNCED' : 'LOADING'}
                    </span>
                  </div>

                  <div className="grid grid-cols-2 gap-1.5 text-[11px]">
                    <div className="flex justify-between items-center px-2.5 py-1.5 rounded-lg bg-white/[0.025] border border-white/[0.05]">
                      <span className="text-slate-400">Speed</span>
                      <span className="font-mono font-bold text-cyan-300">
                        {liveStats?.speed != null ? liveStats.speed.toFixed(1) : '—'}
                      </span>
                    </div>
                    <div className="flex justify-between items-center px-2.5 py-1.5 rounded-lg bg-white/[0.025] border border-white/[0.05]">
                      <span className="text-slate-400">DPS</span>
                      <span className="font-mono font-bold text-amber-300">
                        {liveStats?.dps != null ? Math.round(liveStats.dps) : '—'}
                      </span>
                    </div>
                    <div className="flex justify-between items-center px-2.5 py-1.5 rounded-lg bg-white/[0.025] border border-white/[0.05]">
                      <span className="text-slate-400">Shields</span>
                      <span className="font-mono font-bold text-sky-300">
                        {liveStats?.shieldBase != null ? `${Math.round(liveStats.shieldBase)}` : '—'}
                      </span>
                    </div>
                    <div className="flex justify-between items-center px-2.5 py-1.5 rounded-lg bg-white/[0.025] border border-white/[0.05]">
                      <span className="text-slate-400">Hull</span>
                      <span className="font-mono font-bold text-emerald-300">
                        {liveStats?.hullBase != null ? `${Math.round(liveStats.hullBase)}` : '—'}
                      </span>
                    </div>
                    <div className="flex justify-between items-center px-2.5 py-1.5 rounded-lg bg-white/[0.025] border border-white/[0.05]">
                      <span className="text-slate-400">Sensors</span>
                      <span className="font-mono font-bold text-purple-300">
                        {liveStats?.sensorRange != null ? `${Math.round(liveStats.sensorRange)}m` : '—'}
                      </span>
                    </div>
                    <div className="flex justify-between items-center px-2.5 py-1.5 rounded-lg bg-white/[0.025] border border-white/[0.05]">
                      <span className="text-slate-400">Weight</span>
                      <span className="font-mono font-bold text-slate-100">
                        Tier {selectedUnit.weight}
                      </span>
                    </div>
                  </div>
                </div>
              </div>

              {/* Footer Summary & Next Step */}
              <div className="pt-3 border-t border-white/[0.08] flex flex-col gap-2.5">
                {isPoolEmpty ? (
                  <div className="px-3 py-2 rounded-lg bg-rose-500/12 border border-rose-400/45 text-rose-200 text-[11px] font-mono text-center">
                    Enable at least 1 class in the AI spawn pool.
                  </div>
                ) : (
                  <div className="flex items-center justify-between gap-2 text-[11px] font-mono text-slate-400 px-0.5">
                    <span className="truncate">
                      Pilot: <strong className="text-slate-100">{selectedUnit.name}</strong>
                    </span>
                    <span className="shrink-0">
                      Pool:{' '}
                      <strong className="text-cyan-300">
                        {activePool.length}/{allUnits.length}
                      </strong>
                    </span>
                  </div>
                )}

                <button
                  type="button"
                  onClick={handleDeploy}
                  disabled={isPoolEmpty}
                  className={`w-full py-2.5 rounded-xl font-display text-sm font-bold uppercase tracking-[0.14em] inline-flex items-center justify-center gap-2 transition-all ${
                    isPoolEmpty
                      ? 'bg-white/[0.05] text-slate-500 border border-white/10 cursor-not-allowed'
                      : 'bg-gradient-to-r from-cyan-400 to-sky-500 hover:from-cyan-300 hover:to-sky-400 text-slate-950 shadow-[0_8px_24px_rgba(34,211,238,0.26)] cursor-pointer active:scale-[0.99]'
                  }`}
                >
                  <span>Select Battle Sector</span>
                  <IconArrowRight size={15} />
                </button>
              </div>
            </section>
          </div>
        </div>
      </main>
    </div>
  );
};
