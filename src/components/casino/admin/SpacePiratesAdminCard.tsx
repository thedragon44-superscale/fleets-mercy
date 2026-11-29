// src/components/casino/admin/SpacePiratesAdminCard.tsx
// Uniform square Space Pirates card for Casino Admin; each config section launches a centered modal (zero scroll jump).
import React, { useEffect, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';
import {
  SPAdminConfigResponse,
  SPResourceConfig,
  SPRulesetConfig,
  adminUpdateSPResource,
  adminUpdateSPRuleset,
  centsToDollarInput,
  parseDollarsToCents,
} from '../../../services/clusterService';
import { formatCents } from '../../../services/walletService';
import { GlassSelect, GlassSelectOption } from '../../common/GlassSelect';
import {
  IconBook,
  IconChevronDown,
  IconClose,
  IconLayers,
  IconShield,
  IconSliders,
} from '../../common/TacticalIcons';
import { SpawnPoolManagerPanel } from '../SpawnPoolManagerPanel';
import {
  SpacePiratesRulesModal,
  formatUnitClassName,
} from '../spacePirates/SpacePiratesRulesModal';
import { SpacePiratesAnalyticsPanel } from './SpacePiratesAnalyticsPanel';
import { SpacePiratesSquadsEditor } from './SpacePiratesSquadsEditor';
import { SpacePiratesUnitsEditor } from './SpacePiratesUnitsEditor';
import flagshipImg from '../../../assets/flagship.png';

export interface SpacePiratesAdminCardProps {
  adminPlayerId: number;
  adminConfig: SPAdminConfigResponse | null;
  loading: boolean;
  onRefreshConfig: () => Promise<void>;
}

type ActiveModal =
  | null
  | 'rules-economy'
  | 'spawn-pool'
  | 'player-fleet'
  | 'house-units'
  | 'house-squads'
  | 'analytics'
  | 'rules-preview';

export const SpacePiratesAdminCard: React.FC<SpacePiratesAdminCardProps> = ({
  adminPlayerId,
  adminConfig,
  loading,
  onRefreshConfig,
}) => {
  const [activeModal, setActiveModal] = useState<ActiveModal>(null);

  // Ruleset form state
  const [rulesetDraft, setRulesetDraft] = useState<SPRulesetConfig | null>(null);
  const [multInput, setMultInput] = useState<string>('1, 2, 5, 10, 25');
  const [bossMeterInput, setBossMeterInput] = useState<string>('50.00');
  const [rtpInput, setRtpInput] = useState<string>('92.0');
  const [savingRuleset, setSavingRuleset] = useState<boolean>(false);
  const [rulesetMsg, setRulesetMsg] = useState<string | null>(null);
  const [rulesetErr, setRulesetErr] = useState<string | null>(null);

  // Resource bounty accordion state
  const [expandedResKey, setExpandedResKey] = useState<string | null>(null);
  const [resDrafts, setResDrafts] = useState<
    Record<string, { res: SPResourceConfig; bountyInput: string }>
  >({});
  const [busyResKey, setBusyResKey] = useState<string | null>(null);
  const [resMsg, setResMsg] = useState<string | null>(null);
  const [resErr, setResErr] = useState<string | null>(null);

  useEffect(() => {
    if (!adminConfig?.ruleset) return;
    setRulesetDraft(adminConfig.ruleset);
    setMultInput((adminConfig.ruleset.allowedMultipliers || [1]).join(', '));
    setBossMeterInput(centsToDollarInput(adminConfig.ruleset.bossWagerThresholdCents || 5000));
    setRtpInput(((adminConfig.ruleset.targetRtpBps || 9200) / 100).toFixed(1));
  }, [adminConfig?.ruleset]);

  useEffect(() => {
    if (!activeModal || activeModal === 'rules-preview') return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setActiveModal(null);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [activeModal]);

  const harvesterOptions = useMemo<GlassSelectOption[]>(() => {
    return Object.values(adminConfig?.units || {})
      .filter((u) => u.factionRole === 'house_harvester')
      .map((u) => ({
        value: u.unitClass,
        label: formatUnitClassName(u.unitClass),
      }));
  }, [adminConfig?.units]);

  const resourcesSorted = useMemo(
    () =>
      Object.values(adminConfig?.resources || {}).sort((a, b) => a.enumCode - b.enumCode),
    [adminConfig?.resources]
  );

  const counts = useMemo(() => {
    const allUnits = Object.values(adminConfig?.units || {});
    return {
      playerAvail: allUnits.filter((u) => u.factionRole === 'player' && u.isEnabled).length,
      houseAvail: allUnits.filter((u) => u.factionRole !== 'player' && u.isEnabled).length,
      squads: adminConfig?.squads?.length || 0,
      resources: resourcesSorted.length,
    };
  }, [adminConfig, resourcesSorted.length]);

  const previewConfig = useMemo(() => {
    if (!adminConfig) return null;
    const enabledUnits: SPAdminConfigResponse['units'] = {};
    for (const [k, u] of Object.entries(adminConfig.units)) {
      if (u.isEnabled) enabledUnits[k] = u;
    }
    return {
      ruleset: adminConfig.ruleset,
      units: enabledUnits,
      resources: adminConfig.resources,
      squads: adminConfig.squads,
    };
  }, [adminConfig]);

  const handleSaveRuleset = async () => {
    if (!rulesetDraft) return;
    setSavingRuleset(true);
    setRulesetErr(null);
    setRulesetMsg(null);
    try {
      const parsedMults = multInput
        .split(',')
        .map((s) => Math.floor(Number(s.trim())))
        .filter((n) => Number.isFinite(n) && n > 0 && n <= 255);
      const uniqueMults = Array.from(new Set(parsedMults)).sort((a, b) => a - b);
      if (uniqueMults.length === 0) {
        throw new Error('Enter at least one valid multiplier (1–255).');
      }

      const bossWagerThresholdCents = Math.max(100, parseDollarsToCents(bossMeterInput));
      const parsedRtpPct = Number(rtpInput);
      const targetRtpBps = Number.isFinite(parsedRtpPct)
        ? Math.min(9900, Math.max(5000, Math.round(parsedRtpPct * 100)))
        : 9200;

      await adminUpdateSPRuleset(adminPlayerId, {
        ...rulesetDraft,
        allowedMultipliers: uniqueMults,
        bossWagerThresholdCents,
        targetRtpBps,
      });
      await onRefreshConfig();
      setRulesetMsg('Saved (applies to new rooms).');
    } catch (err) {
      setRulesetErr(err instanceof Error ? err.message : 'Failed to save ruleset');
    } finally {
      setSavingRuleset(false);
    }
  };

  const getResDraft = (r: SPResourceConfig) => {
    if (resDrafts[r.resourceKey]) return resDrafts[r.resourceKey];
    return { res: r, bountyInput: centsToDollarInput(r.maxCargoBountyCents) };
  };

  const patchResDraft = (
    r: SPResourceConfig,
    patch: Partial<SPResourceConfig>,
    bountyInput?: string
  ) => {
    const cur = getResDraft(r);
    setResDrafts((prev) => ({
      ...prev,
      [r.resourceKey]: {
        res: { ...cur.res, ...patch },
        bountyInput: bountyInput !== undefined ? bountyInput : cur.bountyInput,
      },
    }));
    setResMsg(null);
  };

  const handleSaveResource = async (r: SPResourceConfig) => {
    const cur = getResDraft(r);
    setBusyResKey(r.resourceKey);
    setResErr(null);
    setResMsg(null);
    try {
      await adminUpdateSPResource(adminPlayerId, {
        ...cur.res,
        maxCargoBountyCents: parseDollarsToCents(cur.bountyInput),
      });
      setResDrafts((prev) => {
        const copy = { ...prev };
        delete copy[r.resourceKey];
        return copy;
      });
      await onRefreshConfig();
      setResMsg(`Updated ${r.displayName} (new rooms).`);
    } catch (err) {
      setResErr(err instanceof Error ? err.message : 'Failed to update resource');
    } finally {
      setBusyResKey(null);
    }
  };

  const numCls =
    'h-7 px-1.5 rounded-md bg-[#040814]/90 border border-white/10 focus:border-amber-400/60 focus:outline-none text-slate-100 font-mono text-[11px]';

  const modalTitleMap: Record<Exclude<ActiveModal, null | 'rules-preview'>, string> = {
    'rules-economy': 'Space Pirates — Ruleset & Resource Bounties',
    'spawn-pool': 'Space Pirates — Map Object Spawn Pool',
    'player-fleet': 'Space Pirates — Player Fleet Roster',
    'house-units': 'Space Pirates — House Fleet Roster',
    'house-squads': 'Space Pirates — House Squad Formations',
    analytics: 'Space Pirates — Live RTP & Session Analytics',
  };

  return (
    <>
      {/* Uniform Compact Square Game Card */}
      <article className="relative overflow-hidden aspect-square w-full max-w-[290px] rounded-2xl glass-panel-elevated tactical-corners tactical-corners-amber p-3.5 flex flex-col justify-between gap-2.5">
        <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_75%_65%_at_90%_10%,rgba(251,191,36,0.11),transparent_65%)]" />

        {/* Header */}
        <div className="relative z-10 flex items-start justify-between gap-2">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-9 h-9 rounded-lg bg-amber-500/12 border border-amber-400/35 flex items-center justify-center shrink-0">
              <img
                src={flagshipImg}
                alt="Space Pirates"
                className="w-6 h-6 object-contain rotate-[55deg]"
              />
            </div>
            <div className="min-w-0">
              <h2 className="font-display text-base font-bold uppercase tracking-[0.07em] text-white leading-tight truncate">
                Space Pirates
              </h2>
              <span className="text-[9px] font-mono uppercase text-emerald-300 inline-flex items-center gap-1">
                <span className="w-1.5 h-1.5 rounded-full bg-emerald-400" />
                Live · New rooms
              </span>
            </div>
          </div>

          <button
            type="button"
            onClick={() => setActiveModal('rules-preview')}
            title="Preview Rules & Unit Roster Modal"
            className="p-1.5 rounded-lg bg-amber-500/12 hover:bg-amber-500/24 border border-amber-400/35 text-amber-200 cursor-pointer transition shrink-0"
          >
            <IconBook size={13} />
          </button>
        </div>

        {/* Compact Telemetry Strip */}
        <div className="relative z-10 grid grid-cols-3 gap-1 py-1.5 px-2 rounded-lg glass-recessed text-center font-mono text-[10px]">
          <div>
            <div className="text-[8px] uppercase text-slate-500">Player</div>
            <div className="font-bold text-cyan-300">{counts.playerAvail}</div>
          </div>
          <div className="border-x border-white/[0.07]">
            <div className="text-[8px] uppercase text-slate-500">House</div>
            <div className="font-bold text-amber-300">{counts.houseAvail}</div>
          </div>
          <div>
            <div className="text-[8px] uppercase text-slate-500">Squads</div>
            <div className="font-bold text-rose-300">{counts.squads}</div>
          </div>
        </div>

        {/* Compact 2-Column Modal Launcher Grid */}
        <div className="relative z-10 grid grid-cols-2 gap-1.5 flex-1 content-center">
          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('rules-economy')}
            className="h-8 px-2 rounded-lg bg-white/[0.04] hover:bg-amber-500/16 border border-white/[0.09] hover:border-amber-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-slate-100 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconSliders size={11} className="text-amber-300 shrink-0" />
            <span className="truncate">Rules &amp; $</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('spawn-pool')}
            className="h-8 px-2 rounded-lg bg-white/[0.04] hover:bg-amber-500/16 border border-white/[0.09] hover:border-amber-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-slate-100 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconLayers size={11} className="text-sky-300 shrink-0" />
            <span className="truncate">Spawn Pool</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('player-fleet')}
            className="h-8 px-2 rounded-lg bg-white/[0.04] hover:bg-cyan-500/16 border border-white/[0.09] hover:border-cyan-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-slate-100 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconShield size={11} className="text-cyan-300 shrink-0" />
            <span className="truncate">Player Fleet</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('house-units')}
            className="h-8 px-2 rounded-lg bg-white/[0.04] hover:bg-rose-500/16 border border-white/[0.09] hover:border-rose-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-slate-100 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconShield size={11} className="text-rose-300 shrink-0" />
            <span className="truncate">House Units</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('house-squads')}
            className="h-8 px-2 rounded-lg bg-white/[0.04] hover:bg-amber-500/16 border border-white/[0.09] hover:border-amber-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-amber-200 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <span className="truncate">Squads ({counts.squads})</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('analytics')}
            className="h-8 px-2 rounded-lg bg-emerald-500/10 hover:bg-emerald-500/20 border border-emerald-400/35 text-[11px] font-display font-bold uppercase tracking-wider text-emerald-200 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <span className="truncate">RTP &amp; Stats</span>
          </button>
        </div>

        {/* Footer */}
        <div className="relative z-10 flex items-center justify-between text-[9px] font-mono text-slate-500 border-t border-white/[0.07] pt-1.5">
          <span>RTP {((adminConfig?.ruleset?.targetRtpBps || 9200) / 100).toFixed(1)}%</span>
          <span>Boss @ {formatCents(adminConfig?.ruleset?.bossWagerThresholdCents || 5000)}</span>
        </div>
      </article>

      {/* Centered Admin Config Modal (portaled to document.body so it sits cleanly above header & treasury bar) */}
      {activeModal &&
        activeModal !== 'rules-preview' &&
        adminConfig &&
        createPortal(
          <div
            onClick={() => setActiveModal(null)}
            className="fixed inset-0 z-50 bg-[#03060d]/80 backdrop-blur-md flex items-center justify-center p-4 select-none"
          >
            <div
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-3xl max-h-[85vh] glass-panel-elevated tactical-corners tactical-corners-amber rounded-2xl flex flex-col overflow-hidden animate-menu-in"
            >
            <div className="shrink-0 px-4 py-2.5 bg-[#070b15]/92 border-b border-white/[0.08] flex items-center justify-between gap-3">
              <div className="flex items-center gap-2 min-w-0">
                <span className="font-display text-sm sm:text-base font-bold uppercase tracking-[0.09em] text-white truncate">
                  {modalTitleMap[activeModal]}
                </span>
                <span className="px-1.5 py-0.5 rounded bg-white/[0.05] border border-white/10 text-[9px] font-mono text-slate-400 shrink-0">
                  New rooms only
                </span>
              </div>
              <button
                type="button"
                onClick={() => setActiveModal(null)}
                aria-label="Close modal"
                className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-rose-500/25 border border-white/10 text-slate-300 hover:text-rose-100 cursor-pointer transition"
              >
                <IconClose size={13} />
              </button>
            </div>

            <div className="flex-1 min-h-0 overflow-y-auto casino-scroll casino-scroll-panel p-4">
              {activeModal === 'rules-economy' && (
                <div className="flex flex-col gap-4">
                  {/* Compact Fit-to-Content Ruleset Bar */}
                  <div className="rounded-xl bg-[#040814]/50 border border-white/[0.08] p-3 flex flex-col gap-2.5">
                    <div className="flex items-center justify-between gap-2 pb-1.5 border-b border-white/[0.07]">
                      <span className="font-display text-xs font-bold uppercase tracking-wider text-amber-300">
                        Ruleset &amp; House Spawn Cadence
                      </span>
                      <div className="flex items-center gap-2">
                        {rulesetErr && (
                          <span className="text-[10px] font-mono text-rose-300">{rulesetErr}</span>
                        )}
                        {!rulesetErr && rulesetMsg && (
                          <span className="text-[10px] font-mono text-emerald-300">
                            {rulesetMsg}
                          </span>
                        )}
                        <button
                          type="button"
                          disabled={savingRuleset || !rulesetDraft}
                          onClick={handleSaveRuleset}
                          className="h-7 px-3 rounded-md bg-cyan-400 hover:bg-cyan-300 disabled:opacity-40 text-slate-950 font-display text-[11px] font-bold uppercase tracking-wider cursor-pointer transition"
                        >
                          {savingRuleset ? '...' : 'Save Ruleset'}
                        </button>
                      </div>
                    </div>

                    {rulesetDraft && (
                      <div className="flex flex-wrap items-end gap-2 text-[9px]">
                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-cyan-300">Multipliers</span>
                          <input
                            type="text"
                            value={multInput}
                            onChange={(e) => setMultInput(e.target.value)}
                            className={`${numCls} w-36 text-cyan-300 font-bold`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-emerald-300">Target RTP (%)</span>
                          <input
                            type="number"
                            step="0.5"
                            min="50"
                            max="99"
                            value={rtpInput}
                            onChange={(e) => setRtpInput(e.target.value)}
                            className={`${numCls} w-20 text-emerald-300 font-bold`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-amber-300">Boss Meter ($)</span>
                          <input
                            type="text"
                            value={bossMeterInput}
                            onChange={(e) => setBossMeterInput(e.target.value)}
                            className={`${numCls} w-20 text-amber-300 font-bold`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Boss Esc (s)</span>
                          <input
                            type="number"
                            min="5"
                            max="300"
                            value={rulesetDraft.bossEscapeSeconds}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                bossEscapeSeconds: Math.max(5, Number(e.target.value) || 5),
                              })
                            }
                            className={`${numCls} w-16`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Map Objs</span>
                          <input
                            type="number"
                            min="1"
                            max="25"
                            value={rulesetDraft.targetClusterCount}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                targetClusterCount: Math.max(1, Number(e.target.value) || 1),
                              })
                            }
                            className={`${numCls} w-14`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Max Harv</span>
                          <input
                            type="number"
                            min="1"
                            max="30"
                            value={rulesetDraft.maxActiveHarvesters}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                maxActiveHarvesters: Math.max(1, Number(e.target.value) || 1),
                              })
                            }
                            className={`${numCls} w-14`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-amber-300">Harv Int (s)</span>
                          <input
                            type="number"
                            step="0.25"
                            min="0.25"
                            value={rulesetDraft.harvesterSpawnIntervalSec}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                harvesterSpawnIntervalSec: Math.max(
                                  0.25,
                                  Number(e.target.value) || 0.25
                                ),
                              })
                            }
                            className={`${numCls} w-16`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-amber-300">Sparse (s)</span>
                          <input
                            type="number"
                            step="0.25"
                            min="0.25"
                            value={rulesetDraft.harvesterSparseIntervalSec}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                harvesterSparseIntervalSec: Math.max(
                                  0.25,
                                  Number(e.target.value) || 0.25
                                ),
                              })
                            }
                            className={`${numCls} w-16`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-amber-300">Sparse &lt;</span>
                          <input
                            type="number"
                            min="0"
                            max="20"
                            value={rulesetDraft.harvesterSparseThreshold}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                harvesterSparseThreshold: Math.max(0, Number(e.target.value) || 0),
                              })
                            }
                            className={`${numCls} w-14`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-rose-300">Patrol (s)</span>
                          <input
                            type="number"
                            step="0.5"
                            min="1"
                            value={rulesetDraft.patrolSpawnIntervalSec}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                patrolSpawnIntervalSec: Math.max(1, Number(e.target.value) || 1),
                              })
                            }
                            className={`${numCls} w-16`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-rose-300">Max Esc</span>
                          <input
                            type="number"
                            min="0"
                            max="50"
                            value={rulesetDraft.maxActiveHouseEscorts}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                maxActiveHouseEscorts: Math.max(0, Number(e.target.value) || 0),
                              })
                            }
                            className={`${numCls} w-14`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Arena W</span>
                          <input
                            type="number"
                            step="100"
                            min="1200"
                            value={rulesetDraft.arenaWidth}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                arenaWidth: Math.max(1200, Number(e.target.value) || 1200),
                              })
                            }
                            className={`${numCls} w-18`}
                          />
                        </label>

                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Arena H</span>
                          <input
                            type="number"
                            step="100"
                            min="800"
                            value={rulesetDraft.arenaHeight}
                            onChange={(e) =>
                              setRulesetDraft({
                                ...rulesetDraft,
                                arenaHeight: Math.max(800, Number(e.target.value) || 800),
                              })
                            }
                            className={`${numCls} w-18`}
                          />
                        </label>
                      </div>
                    )}
                  </div>

                  {/* Compact Resource Bounty Table Accordion */}
                  <div className="rounded-xl bg-[#040814]/50 border border-white/[0.08] p-3 flex flex-col gap-2">
                    <div className="flex items-center justify-between gap-2 pb-1.5 border-b border-white/[0.07]">
                      <span className="font-display text-xs font-bold uppercase tracking-wider text-sky-300">
                        Resource Bounty Table
                      </span>
                      <span className="text-[10px] font-mono text-slate-500">
                        {resErr ? (
                          <span className="text-rose-300">{resErr}</span>
                        ) : resMsg ? (
                          <span className="text-emerald-300">{resMsg}</span>
                        ) : (
                          'Click row to edit'
                        )}
                      </span>
                    </div>

                    <div className="flex flex-col gap-1">
                      {resourcesSorted.map((r) => {
                        const isExpanded = expandedResKey === r.resourceKey;
                        const draft = getResDraft(r);
                        const isDirty = Boolean(resDrafts[r.resourceKey]);
                        const isBusy = busyResKey === r.resourceKey;

                        return (
                          <div
                            key={r.resourceKey}
                            className={`rounded-lg border transition ${
                              isExpanded
                                ? 'bg-white/[0.045] border-sky-400/40'
                                : 'bg-white/[0.02] border-white/[0.07] hover:border-white/[0.15]'
                            }`}
                          >
                            <div
                              role="button"
                              tabIndex={0}
                              onClick={() =>
                                setExpandedResKey(isExpanded ? null : r.resourceKey)
                              }
                              onKeyDown={(e) => {
                                if (e.key === 'Enter' || e.key === ' ') {
                                  e.preventDefault();
                                  setExpandedResKey(isExpanded ? null : r.resourceKey);
                                }
                              }}
                              className="px-2.5 py-1.5 flex items-center justify-between gap-2 cursor-pointer"
                            >
                              <div className="flex items-center gap-2 min-w-0">
                                <IconChevronDown
                                  size={11}
                                  className={`text-slate-400 shrink-0 transition-transform duration-150 ${
                                    isExpanded ? 'rotate-180 text-sky-300' : '-rotate-90'
                                  }`}
                                />
                                <span
                                  className="w-2.5 h-2.5 rounded-full shrink-0"
                                  style={{
                                    backgroundColor: r.colorHex,
                                    boxShadow: `0 0 6px ${r.colorHex}88`,
                                  }}
                                />
                                <span className="text-xs font-semibold text-slate-100">
                                  {r.displayName}
                                </span>
                                <span className="text-[9px] font-mono uppercase text-slate-500">
                                  {r.tier} · {formatUnitClassName(r.harvesterUnitClass)}
                                </span>
                              </div>

                              <div className="flex items-center gap-2 text-[11px] font-mono shrink-0">
                                <span className="text-[10px] text-slate-400">
                                  Wt:{r.spawnWeight}
                                </span>
                                <span className="font-bold text-emerald-300">
                                  {formatCents(r.maxCargoBountyCents)}
                                </span>
                              </div>
                            </div>

                            {isExpanded && (
                              <div className="px-2.5 pb-2 pt-2 border-t border-white/[0.07] bg-[#040814]/60 rounded-b-lg flex flex-wrap items-end gap-2 text-[9px]">
                                <label className="flex flex-col gap-0.5">
                                  <span className="font-mono uppercase text-emerald-300">
                                    Max Cargo ($)
                                  </span>
                                  <input
                                    type="text"
                                    value={draft.bountyInput}
                                    onChange={(e) => patchResDraft(r, {}, e.target.value)}
                                    className={`${numCls} w-20 text-emerald-300 font-bold`}
                                  />
                                </label>
                                <label className="flex flex-col gap-0.5">
                                  <span className="font-mono uppercase text-slate-400">
                                    Weight
                                  </span>
                                  <input
                                    type="number"
                                    min="1"
                                    max="500"
                                    value={draft.res.spawnWeight}
                                    onChange={(e) =>
                                      patchResDraft(r, {
                                        spawnWeight: Math.max(1, Number(e.target.value) || 1),
                                      })
                                    }
                                    className={`${numCls} w-16`}
                                  />
                                </label>
                                <div className="flex flex-col gap-0.5">
                                  <span className="font-mono uppercase text-slate-400">
                                    Harvester
                                  </span>
                                  <GlassSelect
                                    value={draft.res.harvesterUnitClass}
                                    options={harvesterOptions}
                                    onChange={(val) =>
                                      patchResDraft(r, { harvesterUnitClass: val })
                                    }
                                    size="sm"
                                    className="w-40"
                                  />
                                </div>
                                <button
                                  type="button"
                                  disabled={isBusy}
                                  onClick={() => handleSaveResource(r)}
                                  className={`h-7 px-3 rounded-md text-[10px] font-display font-bold uppercase tracking-wider cursor-pointer transition ml-auto ${
                                    isDirty
                                      ? 'bg-sky-400 hover:bg-sky-300 text-slate-950'
                                      : 'bg-white/[0.08] hover:bg-white/[0.14] border border-white/10 text-slate-200'
                                  }`}
                                >
                                  {isBusy ? '...' : isDirty ? 'Save*' : 'Save'}
                                </button>
                              </div>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                </div>
              )}

              {activeModal === 'spawn-pool' && (
                <SpawnPoolManagerPanel
                  rulesetId={adminConfig.ruleset.rulesetId || 1}
                  embedded
                />
              )}

              {activeModal === 'player-fleet' && (
                <SpacePiratesUnitsEditor
                  mode="player"
                  adminPlayerId={adminPlayerId}
                  units={adminConfig.units}
                  unitTemplates={adminConfig.unitTemplates}
                  onConfigChanged={onRefreshConfig}
                />
              )}

              {activeModal === 'house-units' && (
                <SpacePiratesUnitsEditor
                  mode="house"
                  adminPlayerId={adminPlayerId}
                  units={adminConfig.units}
                  unitTemplates={adminConfig.unitTemplates}
                  onConfigChanged={onRefreshConfig}
                />
              )}

              {activeModal === 'house-squads' && (
                <SpacePiratesSquadsEditor
                  adminPlayerId={adminPlayerId}
                  rulesetId={adminConfig.ruleset.rulesetId || 1}
                  squads={adminConfig.squads}
                  units={adminConfig.units}
                  onConfigChanged={onRefreshConfig}
                />
              )}

              {activeModal === 'analytics' && (
                <SpacePiratesAnalyticsPanel adminPlayerId={adminPlayerId} />
              )}
            </div>
          </div>
        </div>,
          document.body
        )}

      {/* Verbose Player-Facing Rules & Roster Preview Modal */}
      <SpacePiratesRulesModal
        open={activeModal === 'rules-preview'}
        onClose={() => setActiveModal(null)}
        config={previewConfig}
      />
    </>
  );
};
