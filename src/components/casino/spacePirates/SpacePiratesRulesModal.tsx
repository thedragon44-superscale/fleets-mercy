// src/components/casino/spacePirates/SpacePiratesRulesModal.tsx
// Verbose, 100% PostgreSQL-driven Space Pirates Rules, Mechanics, Unit Roster & Squad Guide Modal.
import React, { useEffect, useMemo } from 'react';
import { createPortal } from 'react-dom';
import {
  SPConfigResponse,
  SPHouseSquad,
  SPUnitConfig,
  formatAIBehaviorLabel,
} from '../../../services/clusterService';
import { formatCents } from '../../../services/walletService';
import { SPRITE_MANIFEST, UNIT_ASSET_FILENAMES } from '../../../renderer/spriteRegistry';
import { IconBook, IconClose, IconCrown, IconShield } from '../../common/TacticalIcons';

export interface SpacePiratesRulesModalProps {
  open: boolean;
  onClose: () => void;
  config: SPConfigResponse | null;
}

export function formatUnitClassName(unitClass: string): string {
  return unitClass
    .split('_')
    .map((part) => (part ? part.charAt(0).toUpperCase() + part.slice(1) : ''))
    .join(' ');
}

export function getUnitSpriteUrl(unitClass: string): string | null {
  const filename = UNIT_ASSET_FILENAMES[unitClass];
  if (!filename) return null;
  return SPRITE_MANIFEST[filename]?.url ?? null;
}

function volatilityLabelForUnit(u: SPUnitConfig): { label: string; cls: string } {
  if (u.projType === 'cryo') {
    return { label: 'AoE Control', cls: 'text-sky-300' };
  }
  if (u.weightClass >= 5) return { label: 'Max Variance', cls: 'text-amber-300' };
  if (u.weightClass === 4) return { label: 'High Variance', cls: 'text-orange-300' };
  if (u.weightClass === 3) return { label: 'Med-High', cls: 'text-cyan-300' };
  if (u.weightClass === 2) return { label: 'Medium', cls: 'text-emerald-300' };
  return { label: 'Low Variance', cls: 'text-slate-300' };
}

function formatWagerPerShot(baseCostCents: number, maxAmmo: number): string {
  if (maxAmmo <= 0 || baseCostCents <= 0) return '$0.00';
  const centsPerShot = baseCostCents / maxAmmo;
  if (centsPerShot < 1) {
    return `${centsPerShot.toFixed(2)}¢`;
  }
  return `$${(centsPerShot / 100).toFixed(2)}`;
}

const TRIGGER_LABELS: Record<SPHouseSquad['triggerType'], { label: string; cls: string }> = {
  harvester_convoy: {
    label: 'Harvester Convoy',
    cls: 'bg-emerald-500/12 border-emerald-400/35 text-emerald-300',
  },
  boss_event: {
    label: 'Boss Event',
    cls: 'bg-amber-500/15 border-amber-400/45 text-amber-300',
  },
  patrol_wave: {
    label: 'Patrol Wave',
    cls: 'bg-rose-500/12 border-rose-400/35 text-rose-300',
  },
};

export const SpacePiratesRulesModal: React.FC<SpacePiratesRulesModalProps> = ({
  open,
  onClose,
  config,
}) => {
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, onClose]);

  const { playerUnits, harvesters, escorts, bosses, resources, maxMult } = useMemo(() => {
    const all = Object.values(config?.units || {}).filter((u) => u.isEnabled);
    const byWeightAndCost = (a: SPUnitConfig, b: SPUnitConfig) =>
      a.weightClass - b.weightClass ||
      a.baseCostCents - b.baseCostCents ||
      a.baseBountyCents - b.baseBountyCents;

    const mults = config?.ruleset?.allowedMultipliers || [1];
    return {
      playerUnits: all.filter((u) => u.factionRole === 'player').sort(byWeightAndCost),
      harvesters: all.filter((u) => u.factionRole === 'house_harvester').sort(byWeightAndCost),
      escorts: all.filter((u) => u.factionRole === 'house_escort').sort(byWeightAndCost),
      bosses: all.filter((u) => u.factionRole === 'house_boss').sort(byWeightAndCost),
      resources: Object.values(config?.resources || {}).sort((a, b) => a.enumCode - b.enumCode),
      maxMult: Math.max(...mults, 1),
    };
  }, [config]);

  if (!open) return null;

  const rs = config?.ruleset;
  const squads = config?.squads || [];

  return createPortal(
    <div
      onClick={onClose}
      className="fixed inset-0 z-50 bg-[#03060d]/82 backdrop-blur-md flex items-center justify-center p-4 select-none"
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="w-full max-w-5xl max-h-[88vh] glass-panel-elevated tactical-corners tactical-corners-amber rounded-2xl flex flex-col overflow-hidden animate-menu-in"
      >
        {/* Pinned Modal Header */}
        <div className="shrink-0 px-6 py-4 bg-[#070b15]/90 border-b border-white/[0.08] flex items-center justify-between gap-4">
          <div className="flex items-center gap-3 min-w-0">
            <div className="w-9 h-9 rounded-xl bg-amber-500/15 border border-amber-400/40 text-amber-300 flex items-center justify-center shrink-0">
              <IconBook size={18} />
            </div>
            <div className="min-w-0">
              <span className="text-[10px] font-mono font-bold uppercase tracking-[0.16em] text-amber-300 block">
                Official Field Manual · Live PostgreSQL Ruleset
              </span>
              <h2 className="font-display text-xl sm:text-2xl font-bold uppercase tracking-[0.08em] text-white leading-tight truncate">
                Space Pirates — Rules, Units &amp; Payouts
              </h2>
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            aria-label="Close Rules Modal"
            className="p-2 rounded-lg bg-white/[0.05] hover:bg-rose-500/25 border border-white/10 hover:border-rose-400/45 text-slate-300 hover:text-rose-100 cursor-pointer transition shrink-0"
          >
            <IconClose size={15} />
          </button>
        </div>

        {/* Scrollable Body */}
        <div className="flex-1 min-h-0 overflow-y-auto casino-scroll casino-scroll-panel p-6 flex flex-col gap-6">
          {!config || !rs ? (
            <div className="py-12 text-center text-xs font-mono text-slate-400">
              Loading Space Pirates configuration...
            </div>
          ) : (
            <>
              {/* 1. CORE RULES & TABLE PARAMETERS */}
              <section className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="font-display text-base font-bold uppercase tracking-[0.1em] text-cyan-300">
                    1. Core Gameplay &amp; Economy Rules
                  </h3>
                  <span className="text-[10px] font-mono text-slate-400">
                    Ruleset: <strong className="text-slate-200">{rs.name}</strong> · Arena{' '}
                    <strong className="text-slate-200">
                      {rs.arenaWidth}×{rs.arenaHeight}
                    </strong>
                  </span>
                </div>

                <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs text-slate-300 leading-relaxed">
                  <div className="p-3.5 rounded-xl glass-recessed flex flex-col gap-1.5">
                    <div className="font-display text-xs font-bold uppercase tracking-wider text-white">
                      Everyone vs. The House (4 Corner Seats)
                    </div>
                    <p>
                      Up to 4 players occupy the arena&apos;s corner deployment bays (NW, NE, SW,
                      SE). Player ships never damage other players—all fleets autonomously hunt
                      House harvesters, escorts, patrols, and the Jackpot Boss.
                    </p>
                  </div>

                  <div className="p-3.5 rounded-xl glass-recessed flex flex-col gap-1.5">
                    <div className="font-display text-xs font-bold uppercase tracking-wider text-white">
                      Bet Multipliers &amp; Probabilistic Bounties
                    </div>
                    <p>
                      Choose a multiplier ({rs.allowedMultipliers.map((m) => `${m}x`).join(', ')})
                      before deploying. Each ship costs{' '}
                      <span className="font-mono text-emerald-300">Base Cost × Multiplier</span>,
                      and every landed shot rolls independent knockout odds against the target&apos;s
                      live bounty—higher-weight hulls pack larger wager-per-shot rounds for bigger
                      single-shot knockout chances. Winning hits pay{' '}
                      <span className="font-mono text-amber-300">Live Bounty × Multiplier</span>.
                    </p>
                  </div>

                  <div className="p-3.5 rounded-xl glass-recessed flex flex-col gap-1.5">
                    <div className="font-display text-xs font-bold uppercase tracking-wider text-white">
                      Finite Ammo &amp; Wager-Weighted Boss Meter
                    </div>
                    <p>
                      Every deployed player ship carries finite ordnance and self-destructs once its
                      last round fires (or if destroyed by House fire or hazards). Every{' '}
                      <strong className="font-mono text-amber-300">
                        {formatCents(rs.bossWagerThresholdCents || 5000)}
                      </strong>{' '}
                      wagered across the table triggers the{' '}
                      <strong className="text-amber-200">Jackpot Boss Event</strong>, which patrols
                      the arena for{' '}
                      <strong className="font-mono text-rose-300">
                        {rs.bossEscapeSeconds}s
                      </strong>{' '}
                      before sprinting to escape.
                    </p>
                  </div>

                  <div className="p-3.5 rounded-xl glass-recessed flex flex-col gap-1.5">
                    <div className="font-display text-xs font-bold uppercase tracking-wider text-white">
                      Dynamic Cover, Stealth &amp; Forfeit Policy
                    </div>
                    <p>
                      Up to{' '}
                      <strong className="font-mono text-sky-300">{rs.targetClusterCount}</strong>{' '}
                      drifting celestial objects block weapons fire, exert gravity/repulsion, or
                      grant nebula stealth (50% lock-on range). Standing up or disconnecting
                      immediately forfeits active ships and in-flight projectiles with no refund.
                    </p>
                  </div>
                </div>
              </section>

              {/* 2. PLAYER DEPLOYABLE FLEET ROSTER */}
              <section className="flex flex-col gap-2.5">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="font-display text-base font-bold uppercase tracking-[0.1em] text-cyan-300">
                    2. Player Deployable Fleet ({playerUnits.length} Classes Available)
                  </h3>
                  <span className="text-[10px] font-mono text-slate-400">
                    Costs shown at 1x (and max {maxMult}x)
                  </span>
                </div>

                {playerUnits.length === 0 ? (
                  <div className="p-4 rounded-xl glass-recessed text-xs font-mono text-slate-400">
                    No player units are currently enabled in Space Pirates.
                  </div>
                ) : (
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
                    {playerUnits.map((u) => {
                      const sprite = getUnitSpriteUrl(u.unitClass);
                      return (
                        <div
                          key={u.unitClass}
                          className="p-3 rounded-xl glass-recessed border border-white/[0.07] flex items-start gap-3"
                        >
                          <div className="w-11 h-11 rounded-lg bg-[#040814] border border-cyan-400/25 flex items-center justify-center shrink-0">
                            {sprite ? (
                              <img
                                src={sprite}
                                alt={formatUnitClassName(u.unitClass)}
                                className="w-8 h-8 object-contain"
                              />
                            ) : (
                              <IconShield size={16} className="text-cyan-300" />
                            )}
                          </div>
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center justify-between gap-2">
                              <div className="flex items-center gap-1.5 min-w-0">
                                <span className="font-display text-sm font-bold uppercase tracking-wide text-white truncate">
                                  {formatUnitClassName(u.unitClass)}
                                </span>
                                <span className="px-1.5 py-0.25 rounded bg-cyan-500/12 border border-cyan-400/30 text-cyan-300 text-[9px] font-mono font-bold">
                                  {u.weightClass}W
                                </span>
                              </div>
                              <span className="font-mono text-xs font-bold text-emerald-300 shrink-0">
                                {formatCents(u.baseCostCents)}{' '}
                                <span className="text-[10px] text-slate-400 font-normal">
                                  ({formatCents(u.baseCostCents * maxMult)} @ {maxMult}x)
                                </span>
                              </span>
                            </div>

                            <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-[10px] font-mono text-slate-400">
                              <span>
                                Rounds: <strong className="text-slate-200">{u.maxAmmo}</strong>
                              </span>
                              <span>
                                Wager/Shot:{' '}
                                <strong className="text-emerald-300">
                                  {formatWagerPerShot(u.baseCostCents, u.maxAmmo)}
                                </strong>
                              </span>
                              <span>
                                Profile:{' '}
                                <strong className={volatilityLabelForUnit(u).cls}>
                                  {volatilityLabelForUnit(u).label}
                                </strong>
                              </span>
                              <span>
                                Weapon:{' '}
                                <strong className="text-cyan-200 uppercase">{u.projType}</strong>
                              </span>
                              <span>
                                AI:{' '}
                                <strong className="text-amber-200">
                                  {formatAIBehaviorLabel(u.aiBehavior)}
                                </strong>
                              </span>
                              {u.cryoRadius > 0 && (
                                <span className="text-sky-300">
                                  Cryo AoE: {Math.round(u.cryoSlowFactor * 100)}% slow (
                                  {u.cryoDurationSeconds}s)
                                </span>
                              )}
                            </div>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}
              </section>

              {/* 3. HOUSE FLEET ROSTER (HARVESTERS, ESCORTS, BOSSES) */}
              <section className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="font-display text-base font-bold uppercase tracking-[0.1em] text-amber-300">
                    3. House Fleet Roster &amp; Bounties
                  </h3>
                  <div className="flex flex-wrap items-center gap-2 text-[10px] font-mono text-slate-400">
                    <span>
                      Max Harvesters:{' '}
                      <strong className="text-slate-200">{rs.maxActiveHarvesters}</strong>
                    </span>
                    <span>·</span>
                    <span>
                      Cadence:{' '}
                      <strong className="text-slate-200">
                        {rs.harvesterSparseIntervalSec}s (&lt;{rs.harvesterSparseThreshold}) /{' '}
                        {rs.harvesterSpawnIntervalSec}s
                      </strong>
                    </span>
                    <span>·</span>
                    <span>
                      Max Escorts:{' '}
                      <strong className="text-slate-200">{rs.maxActiveHouseEscorts}</strong>
                    </span>
                  </div>
                </div>

                {/* Harvesters */}
                <div className="flex flex-col gap-1.5">
                  <div className="text-[10px] font-mono font-bold uppercase tracking-wider text-emerald-300">
                    House Harvesters ({harvesters.length}) — Bounty Scales With Harvested Cargo
                  </div>
                  <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
                    {harvesters.map((u) => {
                      const sprite = getUnitSpriteUrl(u.unitClass);
                      return (
                        <div
                          key={u.unitClass}
                          className="p-2.5 rounded-xl glass-recessed border border-emerald-400/20 flex items-center gap-2.5"
                        >
                          <div className="w-10 h-10 rounded-lg bg-[#040814] border border-emerald-400/25 flex items-center justify-center shrink-0">
                            {sprite && (
                              <img
                                src={sprite}
                                alt={formatUnitClassName(u.unitClass)}
                                className="w-7 h-7 object-contain"
                              />
                            )}
                          </div>
                          <div className="min-w-0 flex-1">
                            <div className="flex items-center justify-between gap-1">
                              <span className="font-display text-xs font-bold uppercase text-white truncate">
                                {formatUnitClassName(u.unitClass)}
                              </span>
                              <span className="font-mono text-xs font-bold text-amber-300 shrink-0">
                                {formatCents(u.baseBountyCents)}+
                              </span>
                            </div>
                            <div className="text-[10px] font-mono text-slate-400 mt-0.5">
                              {u.weightClass}W · Cargo Fill {u.fillDurationSeconds}s · Unarmed
                            </div>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </div>

                {/* Escorts & Bosses */}
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  <div className="flex flex-col gap-1.5">
                    <div className="text-[10px] font-mono font-bold uppercase tracking-wider text-rose-300">
                      House Escorts &amp; Raiders ({escorts.length})
                    </div>
                    <div className="flex flex-col gap-2">
                      {escorts.map((u) => {
                        const sprite = getUnitSpriteUrl(u.unitClass);
                        return (
                          <div
                            key={u.unitClass}
                            className="p-2.5 rounded-xl glass-recessed border border-rose-400/20 flex items-center gap-2.5"
                          >
                            <div className="w-9 h-9 rounded-lg bg-[#040814] border border-rose-400/25 flex items-center justify-center shrink-0">
                              {sprite && (
                                <img
                                  src={sprite}
                                  alt={formatUnitClassName(u.unitClass)}
                                  className="w-6 h-6 object-contain"
                                />
                              )}
                            </div>
                            <div className="min-w-0 flex-1">
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-display text-xs font-bold uppercase text-white truncate">
                                  {formatUnitClassName(u.unitClass)}
                                </span>
                                <span className="font-mono text-xs font-bold text-amber-300 shrink-0">
                                  {formatCents(u.baseBountyCents)}
                                </span>
                              </div>
                              <div className="text-[10px] font-mono text-slate-400 mt-0.5">
                                {u.weightClass}W · Armed ({u.projType}) ·{' '}
                                <span className="text-amber-200">
                                  {formatAIBehaviorLabel(u.aiBehavior)}
                                </span>
                              </div>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>

                  <div className="flex flex-col gap-1.5">
                    <div className="text-[10px] font-mono font-bold uppercase tracking-wider text-amber-300 flex items-center gap-1">
                      <IconCrown size={11} />
                      <span>Jackpot Bosses ({bosses.length})</span>
                    </div>
                    <div className="flex flex-col gap-2">
                      {bosses.map((u) => {
                        const sprite = getUnitSpriteUrl(u.unitClass);
                        return (
                          <div
                            key={u.unitClass}
                            className="p-2.5 rounded-xl glass-recessed border border-amber-400/35 flex items-center gap-2.5"
                          >
                            <div className="w-10 h-10 rounded-lg bg-amber-500/10 border border-amber-400/40 flex items-center justify-center shrink-0">
                              {sprite && (
                                <img
                                  src={sprite}
                                  alt={formatUnitClassName(u.unitClass)}
                                  className="w-8 h-8 object-contain"
                                />
                              )}
                            </div>
                            <div className="min-w-0 flex-1">
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-display text-xs font-bold uppercase text-amber-200 truncate">
                                  {formatUnitClassName(u.unitClass)}
                                </span>
                                <span className="font-mono text-xs font-bold text-amber-300 shrink-0">
                                  {formatCents(u.baseBountyCents)}{' '}
                                  <span className="text-[10px] text-emerald-300">
                                    (up to {formatCents(u.baseBountyCents * maxMult)})
                                  </span>
                                </span>
                              </div>
                              <div className="text-[10px] font-mono text-slate-400 mt-0.5">
                                {u.weightClass}W · Armed Boss ({u.projType}) · Escapes after{' '}
                                {rs.bossEscapeSeconds}s ·{' '}
                                <span className="text-amber-200">
                                  {formatAIBehaviorLabel(u.aiBehavior)}
                                </span>
                              </div>
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                </div>
              </section>

              {/* 4. CONFIGURED HOUSE SQUADS */}
              {squads.length > 0 && (
                <section className="flex flex-col gap-2.5">
                  <h3 className="font-display text-base font-bold uppercase tracking-[0.1em] text-amber-300">
                    4. Active House Squad Formations ({squads.length})
                  </h3>
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                    {squads.map((sq) => {
                      const badge = TRIGGER_LABELS[sq.triggerType];
                      return (
                        <div
                          key={sq.squadId}
                          className="p-3 rounded-xl glass-recessed border border-white/[0.07] flex flex-col gap-1.5"
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-display text-xs font-bold uppercase tracking-wide text-white truncate">
                              {sq.name}
                            </span>
                            <span
                              className={`px-1.5 py-0.5 rounded border text-[9px] font-mono font-bold uppercase shrink-0 ${badge.cls}`}
                            >
                              {badge.label}
                            </span>
                          </div>
                          <div className="text-[11px] font-mono text-slate-300">
                            Lead:{' '}
                            <strong className="text-white">
                              {formatUnitClassName(sq.leadUnitClass)}
                            </strong>
                            {sq.escorts.length > 0 ? (
                              <>
                                {' '}
                                + Escorts:{' '}
                                <span className="text-rose-200">
                                  {sq.escorts
                                    .map((e) => `${e.count}× ${formatUnitClassName(e.unit_class)}`)
                                    .join(', ')}
                                </span>
                              </>
                            ) : (
                              <span className="text-slate-500"> (Unescorted)</span>
                            )}
                          </div>
                          <div className="text-[10px] font-mono text-slate-500">
                            Weight {sq.spawnWeight} · Max Concurrent {sq.maxConcurrent}
                            {sq.triggerType === 'patrol_wave' &&
                              ` · Interval ${sq.spawnIntervalSec > 0 ? sq.spawnIntervalSec : rs.patrolSpawnIntervalSec}s`}
                          </div>
                        </div>
                      );
                    })}
                  </div>
                </section>
              )}

              {/* 5. RESOURCE BOUNTY TABLE */}
              <section className="flex flex-col gap-2.5">
                <h3 className="font-display text-base font-bold uppercase tracking-[0.1em] text-sky-300">
                  {squads.length > 0 ? '5' : '4'}. Harvestable Cargo Resource Bounty Table
                </h3>
                <div className="rounded-xl overflow-hidden border border-white/[0.08] glass-recessed">
                  <table className="w-full text-left text-xs border-collapse">
                    <thead className="bg-white/[0.03] text-[10px] font-mono uppercase tracking-wider text-slate-400 border-b border-white/[0.08]">
                      <tr>
                        <th className="px-3.5 py-2">Resource</th>
                        <th className="px-3 py-2">Tier</th>
                        <th className="px-3 py-2">Harvester</th>
                        <th className="px-3 py-2 text-right">Max Cargo (1x)</th>
                        <th className="px-3.5 py-2 text-right">Max Cargo ({maxMult}x)</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-white/[0.05]">
                      {resources.map((r) => (
                        <tr key={r.resourceKey} className="hover:bg-white/[0.025]">
                          <td className="px-3.5 py-2 font-semibold text-slate-100">
                            <span className="inline-flex items-center gap-2">
                              <span
                                className="w-2.5 h-2.5 rounded-full shrink-0"
                                style={{
                                  backgroundColor: r.colorHex,
                                  boxShadow: `0 0 8px ${r.colorHex}88`,
                                }}
                              />
                              {r.displayName}
                            </span>
                          </td>
                          <td className="px-3 py-2 font-mono text-[10px] uppercase text-slate-400">
                            {r.tier}
                          </td>
                          <td className="px-3 py-2 font-mono text-[11px] text-slate-300">
                            {formatUnitClassName(r.harvesterUnitClass)}
                          </td>
                          <td className="px-3 py-2 text-right font-mono font-bold text-emerald-300">
                            {formatCents(r.maxCargoBountyCents)}
                          </td>
                          <td className="px-3.5 py-2 text-right font-mono font-bold text-amber-300">
                            {formatCents(r.maxCargoBountyCents * maxMult)}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            </>
          )}
        </div>
      </div>
    </div>,
    document.body
  );
};
