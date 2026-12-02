// src/components/casino/admin/SpacePiratesArenaAdminCard.tsx
// Uniform square Space Pirate's Arena card for Casino Admin; launches centered config modals.
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { createPortal } from 'react-dom';
import { fetchModeEnvPools } from '../../../services/envService';
import {
  SPAAdminConfigResponse,
  SPAResource,
  SPARuleset,
  SPATiebreakerMode,
  adminUpdateSPAResource,
  adminUpdateSPARuleset,
} from '../../../services/spaService';
import { GlassSelect, GlassSelectOption } from '../../common/GlassSelect';
import {
  IconBook,
  IconChevronDown,
  IconClose,
  IconCrown,
  IconLayers,
  IconShield,
  IconSliders,
} from '../../common/TacticalIcons';
import {
  formatUnitClassName,
  getUnitSpriteUrl,
} from '../spacePirates/SpacePiratesRulesModal';
import { SpacePiratesArenaLoreAIEditor } from './SpacePiratesArenaLoreAIEditor';
import { SpacePiratesArenaMapPoolPanel } from './SpacePiratesArenaMapPoolPanel';
import { SpacePiratesArenaRulesModal } from './SpacePiratesArenaRulesModal';
import { SpacePiratesArenaUnitsEditor } from './SpacePiratesArenaUnitsEditor';

export interface SpacePiratesArenaAdminCardProps {
  adminConfig: SPAAdminConfigResponse | null;
  loading: boolean;
  onRefreshConfig: () => Promise<void>;
}

type ActiveModal =
  | null
  | 'rules-economy'
  | 'spawn-pool'
  | 'arena-units'
  | 'lore-ai'
  | 'rules-preview';

const TIEBREAKER_OPTIONS: GlassSelectOption[] = [
  { value: 'highest_capital', label: 'Highest Capital ($)', dotColor: '#34d399' },
  { value: 'highest_base_hp', label: 'Highest Base HP', dotColor: '#38bdf8' },
  { value: 'sudden_death', label: 'Sudden Death', dotColor: '#fb7185' },
];

export const SpacePiratesArenaAdminCard: React.FC<SpacePiratesArenaAdminCardProps> = ({
  adminConfig,
  loading,
  onRefreshConfig,
}) => {
  const [activeModal, setActiveModal] = useState<ActiveModal>(null);
  const [poolCount, setPoolCount] = useState<number>(0);

  // Ruleset form state (arena_width & arena_height intentionally kept hidden)
  const [rulesetDraft, setRulesetDraft] = useState<SPARuleset | null>(null);
  const [savingRuleset, setSavingRuleset] = useState<boolean>(false);
  const [rulesetMsg, setRulesetMsg] = useState<string | null>(null);
  const [rulesetErr, setRulesetErr] = useState<string | null>(null);

  // Resource tier accordion state
  const [expandedResKey, setExpandedResKey] = useState<string | null>(null);
  const [resDrafts, setResDrafts] = useState<Record<string, SPAResource>>({});
  const [busyResKey, setBusyResKey] = useState<string | null>(null);
  const [resMsg, setResMsg] = useState<string | null>(null);
  const [resErr, setResErr] = useState<string | null>(null);

  const loadPoolCount = useCallback(async () => {
    const rsId = adminConfig?.ruleset?.rulesetId || 1;
    try {
      const list = await fetchModeEnvPools('space_pirates_arena', rsId);
      setPoolCount(list.filter((e) => e.isEnabled).length);
    } catch {
      // non-fatal telemetry count
    }
  }, [adminConfig?.ruleset?.rulesetId]);

  useEffect(() => {
    if (!adminConfig?.ruleset) return;
    setRulesetDraft(adminConfig.ruleset);
    loadPoolCount();
  }, [adminConfig?.ruleset, loadPoolCount]);

  useEffect(() => {
    if (!activeModal || activeModal === 'rules-preview') return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        if (activeModal === 'spawn-pool') loadPoolCount();
        setActiveModal(null);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [activeModal, loadPoolCount]);

  const harvesterOptions = useMemo<GlassSelectOption[]>(() => {
    return Object.values(adminConfig?.units || {})
      .filter((u) => u.isHarvester)
      .map((u) => ({
        value: u.unitClass,
        label: u.displayName || formatUnitClassName(u.unitClass),
      }));
  }, [adminConfig?.units]);

  const resourcesSorted = useMemo(
    () =>
      Object.values(adminConfig?.resources || {}).sort((a, b) => a.enumCode - b.enumCode),
    [adminConfig?.resources]
  );

  const enabledUnitCount = useMemo(
    () =>
      Object.values(adminConfig?.units || {}).filter((u) => u.isEnabled && !u.isBase).length,
    [adminConfig?.units]
  );

  const previewConfig = useMemo(() => {
    if (!adminConfig) return null;
    const enabledUnits: SPAAdminConfigResponse['units'] = {};
    for (const [k, u] of Object.entries(adminConfig.units)) {
      if (u.isEnabled) enabledUnits[k] = u;
    }
    return {
      ruleset: adminConfig.ruleset,
      units: enabledUnits,
      resources: adminConfig.resources,
    };
  }, [adminConfig]);

  const handleCloseModal = () => {
    if (activeModal === 'spawn-pool') {
      loadPoolCount();
    }
    setActiveModal(null);
  };

  const handleSaveRuleset = async () => {
    if (!rulesetDraft) return;
    setSavingRuleset(true);
    setRulesetErr(null);
    setRulesetMsg(null);
    try {
      await adminUpdateSPARuleset(rulesetDraft);
      await onRefreshConfig();
      setRulesetMsg('Saved (applies to new rooms).');
    } catch (err) {
      setRulesetErr(err instanceof Error ? err.message : 'Failed to save Arena ruleset');
    } finally {
      setSavingRuleset(false);
    }
  };

  const getResDraft = (r: SPAResource): SPAResource => resDrafts[r.resourceKey] || r;

  const patchResDraft = (r: SPAResource, patch: Partial<SPAResource>) => {
    const cur = getResDraft(r);
    setResDrafts((prev) => ({
      ...prev,
      [r.resourceKey]: { ...cur, ...patch },
    }));
    setResMsg(null);
  };

  const handleSaveResource = async (r: SPAResource) => {
    const cur = getResDraft(r);
    setBusyResKey(r.resourceKey);
    setResErr(null);
    setResMsg(null);
    try {
      await adminUpdateSPAResource(cur);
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
    'h-7 px-1.5 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-slate-100 font-mono text-[11px]';

  const modalTitleMap: Record<Exclude<ActiveModal, null | 'rules-preview'>, string> = {
    'rules-economy': "Space Pirate's Arena — Ruleset & Dollar Resource Tiers",
    'spawn-pool': "Space Pirate's Arena — Per-Map Floating Spawn Pools",
    'arena-units': "Space Pirate's Arena — Unit Roster & AI Protocols",
    'lore-ai': "Space Pirate's Arena — Canon Lore & AI Naval Commanders",
  };

  const cardSprite = getUnitSpriteUrl('battalion_command_ship');

  return (
    <>
      {/* Uniform Compact Square Game Card */}
      <article className="relative overflow-hidden aspect-square w-full max-w-[290px] rounded-2xl glass-panel-elevated tactical-corners p-3.5 flex flex-col justify-between gap-2.5">
        <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_75%_65%_at_90%_10%,rgba(34,211,238,0.12),transparent_65%)]" />

        {/* Header */}
        <div className="relative z-10 flex items-start justify-between gap-2">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="w-9 h-9 rounded-lg bg-cyan-500/12 border border-cyan-400/35 flex items-center justify-center shrink-0">
              {cardSprite ? (
                <img
                  src={cardSprite}
                  alt="Space Pirate's Arena"
                  className="w-6 h-6 object-contain rotate-[55deg]"
                />
              ) : (
                <IconShield size={16} className="text-cyan-300" />
              )}
            </div>
            <div className="min-w-0">
              <h2 className="font-display text-base font-bold uppercase tracking-[0.07em] text-white leading-tight truncate">
                Pirate&apos;s Arena
              </h2>
              <span className="text-[9px] font-mono uppercase text-cyan-300 inline-flex items-center gap-1">
                <span className="w-1.5 h-1.5 rounded-full bg-cyan-400" />
                Live · New rooms
              </span>
            </div>
          </div>

          <button
            type="button"
            onClick={() => setActiveModal('rules-preview')}
            title="Preview Rules & Config Modal"
            className="p-1.5 rounded-lg bg-cyan-500/12 hover:bg-cyan-500/24 border border-cyan-400/35 text-cyan-200 cursor-pointer transition shrink-0"
          >
            <IconBook size={13} />
          </button>
        </div>

        {/* Compact Telemetry Strip */}
        <div className="relative z-10 grid grid-cols-3 gap-1 py-1.5 px-2 rounded-lg glass-recessed text-center font-mono text-[10px]">
          <div>
            <div className="text-[8px] uppercase text-slate-500">Units</div>
            <div className="font-bold text-cyan-300">{enabledUnitCount}</div>
          </div>
          <div className="border-x border-white/[0.07]">
            <div className="text-[8px] uppercase text-slate-500">Resources</div>
            <div className="font-bold text-emerald-300">{resourcesSorted.length}</div>
          </div>
          <div>
            <div className="text-[8px] uppercase text-slate-500">Pool Objs</div>
            <div className="font-bold text-sky-300">{poolCount}</div>
          </div>
        </div>

        {/* Compact Modal Launcher Buttons */}
        <div className="relative z-10 grid grid-cols-2 gap-1.5 flex-1 content-center">
          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('rules-economy')}
            className="h-9 px-2 rounded-lg bg-white/[0.04] hover:bg-cyan-500/16 border border-white/[0.09] hover:border-cyan-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-slate-100 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconSliders size={11} className="text-cyan-300 shrink-0" />
            <span className="truncate">Rules &amp; Eco</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('spawn-pool')}
            className="h-9 px-2 rounded-lg bg-white/[0.04] hover:bg-sky-500/16 border border-white/[0.09] hover:border-sky-400/45 text-[11px] font-display font-bold uppercase tracking-wider text-slate-100 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconLayers size={11} className="text-sky-300 shrink-0" />
            <span className="truncate">Spawn Pool</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('arena-units')}
            className="h-9 px-2 rounded-lg bg-cyan-500/10 hover:bg-cyan-500/20 border border-cyan-400/35 text-[11px] font-display font-bold uppercase tracking-wider text-cyan-200 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconShield size={11} className="text-cyan-300 shrink-0" />
            <span className="truncate">Units ({enabledUnitCount})</span>
          </button>

          <button
            type="button"
            disabled={loading && !adminConfig}
            onClick={() => setActiveModal('lore-ai')}
            className="h-9 px-2 rounded-lg bg-amber-500/10 hover:bg-amber-500/20 border border-amber-400/35 text-[11px] font-display font-bold uppercase tracking-wider text-amber-200 inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
          >
            <IconCrown size={11} className="text-amber-300 shrink-0" />
            <span className="truncate">Lore &amp; AI</span>
          </button>
        </div>

        {/* Footer */}
        <div className="relative z-10 flex items-center justify-between text-[9px] font-mono text-slate-500 border-t border-white/[0.07] pt-1.5">
          <span>
            Goal ${(adminConfig?.ruleset?.maxResourceMeter || 5000).toLocaleString()}
          </span>
          <span>Cap {adminConfig?.ruleset?.maxActiveUnitsPerSeat || 40} ships</span>
        </div>
      </article>

      {/* Centered Admin Config Modal */}
      {activeModal &&
        activeModal !== 'rules-preview' &&
        adminConfig &&
        createPortal(
          <div
            onClick={handleCloseModal}
            className="fixed inset-0 z-50 bg-[#03060d]/80 backdrop-blur-md flex items-center justify-center p-4 select-none"
          >
            <div
              onClick={(e) => e.stopPropagation()}
              className="w-full max-w-3xl max-h-[85vh] glass-panel-elevated tactical-corners rounded-2xl flex flex-col overflow-hidden animate-menu-in"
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
                  onClick={handleCloseModal}
                  aria-label="Close modal"
                  className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-rose-500/25 border border-white/10 text-slate-300 hover:text-rose-100 cursor-pointer transition"
                >
                  <IconClose size={13} />
                </button>
              </div>

              <div className="flex-1 min-h-0 overflow-y-auto casino-scroll casino-scroll-panel p-4">
                {activeModal === 'rules-economy' && (
                  <div className="flex flex-col gap-4">
                    {/* Ruleset Parameters (Arena W/H intentionally hidden) */}
                    <div className="rounded-xl bg-[#040814]/50 border border-white/[0.08] p-3 flex flex-col gap-2.5">
                      <div className="flex items-center justify-between gap-2 pb-1.5 border-b border-white/[0.07]">
                        <span className="font-display text-xs font-bold uppercase tracking-wider text-cyan-300">
                          Arena Economy, Pacing &amp; Corner Base
                        </span>
                        <div className="flex items-center gap-2">
                          {rulesetErr && (
                            <span className="text-[10px] font-mono text-rose-300">
                              {rulesetErr}
                            </span>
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
                        <div className="flex flex-col gap-2.5">
                        <div className="flex flex-wrap items-end gap-2 text-[9px]">
                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-cyan-300">Start ($)</span>
                            <input
                              type="number"
                              min="50"
                              step="50"
                              value={rulesetDraft.startingResource}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  startingResource: Math.max(
                                    50,
                                    Math.floor(Number(e.target.value) || 50)
                                  ),
                                })
                              }
                              className={`${numCls} w-20 text-cyan-300 font-bold`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-emerald-300">Goal ($)</span>
                            <input
                              type="number"
                              min="500"
                              step="100"
                              value={rulesetDraft.maxResourceMeter}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  maxResourceMeter: Math.max(
                                    100,
                                    Math.floor(Number(e.target.value) || 500)
                                  ),
                                })
                              }
                              className={`${numCls} w-22 text-emerald-300 font-bold`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-amber-300">Max Ships</span>
                            <input
                              type="number"
                              min="1"
                              max="120"
                              value={rulesetDraft.maxActiveUnitsPerSeat}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  maxActiveUnitsPerSeat: Math.max(
                                    1,
                                    Math.floor(Number(e.target.value) || 1)
                                  ),
                                })
                              }
                              className={`${numCls} w-16 text-amber-300 font-bold`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-sky-300">Map Objs</span>
                            <input
                              type="number"
                              min="1"
                              max="25"
                              value={rulesetDraft.targetClusterCount}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  targetClusterCount: Math.max(
                                    1,
                                    Math.floor(Number(e.target.value) || 1)
                                  ),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Drop TTL (s)</span>
                            <input
                              type="number"
                              min="5"
                              step="5"
                              value={rulesetDraft.cargoDropTtlSec}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  cargoDropTtlSec: Math.max(5, Number(e.target.value) || 5),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Offload Rad</span>
                            <input
                              type="number"
                              min="40"
                              step="5"
                              value={rulesetDraft.baseOffloadRadius}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  baseOffloadRadius: Math.max(40, Number(e.target.value) || 40),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Squad Mult</span>
                            <input
                              type="number"
                              min="0.25"
                              max="3"
                              step="0.05"
                              value={rulesetDraft.squadCostMultiplier}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  squadCostMultiplier: Math.max(0.25, Number(e.target.value) || 1),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Deploy CD (t)</span>
                            <input
                              type="number"
                              min="0"
                              max="120"
                              value={rulesetDraft.deployCooldownTicks}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  deployCooldownTicks: Math.max(
                                    0,
                                    Math.floor(Number(e.target.value) || 0)
                                  ),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Countdown (s)</span>
                            <input
                              type="number"
                              min="0"
                              max="30"
                              value={rulesetDraft.countdownSec}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  countdownSec: Math.max(0, Math.floor(Number(e.target.value) || 0)),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-emerald-300">
                              Base Regen/s
                            </span>
                            <input
                              type="number"
                              min="0"
                              step="5"
                              value={rulesetDraft.baseShieldRegenPerSec}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  baseShieldRegenPerSec: Math.max(0, Number(e.target.value) || 0),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">
                              Regen Delay (s)
                            </span>
                            <input
                              type="number"
                              min="0"
                              step="0.5"
                              value={rulesetDraft.baseRegenDelaySec}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  baseRegenDelaySec: Math.max(0, Number(e.target.value) || 0),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>
                        </div>

                        {/* Beta Conditions, Match Timer & Dollar Economy Levers */}
                        <div className="flex flex-wrap items-end gap-2 pt-2 border-t border-white/[0.06] text-[9px]">
                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-amber-300">Time Limit (s)</span>
                            <input
                              type="number"
                              min="0"
                              step="30"
                              value={rulesetDraft.matchTimeLimitSec}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  matchTimeLimitSec: Math.max(
                                    0,
                                    Math.floor(Number(e.target.value) || 0)
                                  ),
                                })
                              }
                              title="0 = No time limit"
                              className={`${numCls} w-20 text-amber-300`}
                            />
                          </label>

                          <div className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Tiebreaker</span>
                            <GlassSelect
                              value={rulesetDraft.tiebreakerMode || 'highest_capital'}
                              options={TIEBREAKER_OPTIONS}
                              onChange={(val) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  tiebreakerMode: val as SPATiebreakerMode,
                                })
                              }
                              accent="amber"
                              size="sm"
                              className="w-40"
                            />
                          </div>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-emerald-300">Passive $/s</span>
                            <input
                              type="number"
                              min="0"
                              step="1"
                              value={rulesetDraft.passiveCapitalPerSec}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  passiveCapitalPerSec: Math.max(
                                    0,
                                    Math.floor(Number(e.target.value) || 0)
                                  ),
                                })
                              }
                              className={`${numCls} w-18 text-emerald-300`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Cargo Drop %</span>
                            <input
                              type="number"
                              min="0"
                              max="1"
                              step="0.05"
                              value={rulesetDraft.cargoDropPct}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  cargoDropPct: Math.min(
                                    1,
                                    Math.max(0, Number(e.target.value) || 0)
                                  ),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Full Load Bonus</span>
                            <input
                              type="number"
                              min="0"
                              max="2"
                              step="0.05"
                              value={rulesetDraft.fullCargoOffloadBonusPct}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  fullCargoOffloadBonusPct: Math.max(
                                    0,
                                    Number(e.target.value) || 0
                                  ),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Min Players</span>
                            <input
                              type="number"
                              min="1"
                              max="4"
                              value={rulesetDraft.minPlayersToStart}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  minPlayersToStart: Math.min(
                                    4,
                                    Math.max(1, Math.floor(Number(e.target.value) || 2))
                                  ),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Safe Zone (px)</span>
                            <input
                              type="number"
                              min="0"
                              step="20"
                              value={rulesetDraft.baseSafeZoneRadius}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  baseSafeZoneRadius: Math.max(0, Number(e.target.value) || 0),
                                })
                              }
                              className={`${numCls} w-18`}
                            />
                          </label>
                        </div>

                        {/* Victory & Base Defense Toggles */}
                        <div className="flex flex-wrap items-center gap-3 pt-1.5 border-t border-white/[0.06] text-[10px] font-mono text-slate-300">
                          <label className="inline-flex items-center gap-1.5 cursor-pointer">
                            <input
                              type="checkbox"
                              checked={rulesetDraft.enableCapitalVictory}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  enableCapitalVictory: e.target.checked,
                                })
                              }
                              className="accent-emerald-400 cursor-pointer"
                            />
                            <span>Capital Goal Victory</span>
                          </label>

                          <label className="inline-flex items-center gap-1.5 cursor-pointer">
                            <input
                              type="checkbox"
                              checked={rulesetDraft.enableBaseDestructionVictory}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  enableBaseDestructionVictory: e.target.checked,
                                })
                              }
                              className="accent-rose-400 cursor-pointer"
                            />
                            <span>Base Destruction Elim</span>
                          </label>

                          <label className="inline-flex items-center gap-1.5 cursor-pointer">
                            <input
                              type="checkbox"
                              checked={rulesetDraft.enableBankruptcyElimination}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  enableBankruptcyElimination: e.target.checked,
                                })
                              }
                              className="accent-amber-400 cursor-pointer"
                            />
                            <span>Bankruptcy Elim</span>
                          </label>

                          <label className="inline-flex items-center gap-1.5 cursor-pointer">
                            <input
                              type="checkbox"
                              checked={rulesetDraft.basePointDefenseEnabled}
                              onChange={(e) =>
                                setRulesetDraft({
                                  ...rulesetDraft,
                                  basePointDefenseEnabled: e.target.checked,
                                })
                              }
                              className="accent-cyan-400 cursor-pointer"
                            />
                            <span>Base Point-Defense</span>
                          </label>
                        </div>
                        </div>
                      )}
                    </div>

                    {/* Resource Tier Accordion */}
                    <div className="rounded-xl bg-[#040814]/50 border border-white/[0.08] p-3 flex flex-col gap-2">
                      <div className="flex items-center justify-between gap-2 pb-1.5 border-b border-white/[0.07]">
                        <span className="font-display text-xs font-bold uppercase tracking-wider text-sky-300">
                          Arena Resource Tiers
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

                                <div className="flex items-center gap-2.5 text-[11px] font-mono shrink-0">
                                  <span className="text-[10px] text-amber-300 font-bold">
                                    T{r.tierRank || 1}
                                  </span>
                                  <span className="text-[10px] text-emerald-300">
                                    ${r.dollarValuePerUnit || r.yieldPerSec}/u
                                  </span>
                                  <span className="text-[10px] text-slate-400">
                                    Wt:{r.spawnWeight}
                                  </span>
                                  <span className="font-bold text-cyan-300">
                                    ${r.maxCargoValue}
                                  </span>
                                </div>
                              </div>

                              {isExpanded && (
                                <div className="px-2.5 pb-2 pt-2 border-t border-white/[0.07] bg-[#040814]/60 rounded-b-lg flex flex-wrap items-end gap-2 text-[9px]">
                                  <label className="flex flex-col gap-0.5">
                                    <span className="font-mono uppercase text-amber-300">
                                      Tier (1–5)
                                    </span>
                                    <input
                                      type="number"
                                      min="1"
                                      max="5"
                                      value={draft.tierRank || 1}
                                      onChange={(e) =>
                                        patchResDraft(r, {
                                          tierRank: Math.min(
                                            5,
                                            Math.max(1, Math.floor(Number(e.target.value) || 1))
                                          ),
                                        })
                                      }
                                      className={`${numCls} w-14 text-amber-300 font-bold`}
                                    />
                                  </label>

                                  <label className="flex flex-col gap-0.5">
                                    <span className="font-mono uppercase text-emerald-300">
                                      $/Unit
                                    </span>
                                    <input
                                      type="number"
                                      min="1"
                                      value={draft.dollarValuePerUnit || draft.yieldPerSec}
                                      onChange={(e) =>
                                        patchResDraft(r, {
                                          dollarValuePerUnit: Math.max(
                                            1,
                                            Math.floor(Number(e.target.value) || 1)
                                          ),
                                        })
                                      }
                                      className={`${numCls} w-20 text-emerald-300 font-bold`}
                                    />
                                  </label>

                                  <label className="flex flex-col gap-0.5">
                                    <span className="font-mono uppercase text-cyan-300">
                                      Max Cargo ($)
                                    </span>
                                    <input
                                      type="number"
                                      min="10"
                                      step="10"
                                      value={draft.maxCargoValue}
                                      onChange={(e) =>
                                        patchResDraft(r, {
                                          maxCargoValue: Math.max(
                                            10,
                                            Math.floor(Number(e.target.value) || 10)
                                          ),
                                        })
                                      }
                                      className={`${numCls} w-22 text-cyan-300 font-bold`}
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
                                      value={draft.spawnWeight}
                                      onChange={(e) =>
                                        patchResDraft(r, {
                                          spawnWeight: Math.max(
                                            1,
                                            Math.floor(Number(e.target.value) || 1)
                                          ),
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
                                      value={draft.harvesterUnitClass}
                                      options={harvesterOptions}
                                      onChange={(val) =>
                                        patchResDraft(r, { harvesterUnitClass: val })
                                      }
                                      accent="cyan"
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
                  <SpacePiratesArenaMapPoolPanel onChanged={loadPoolCount} />
                )}

                {activeModal === 'arena-units' && (
                  <SpacePiratesArenaUnitsEditor
                    units={adminConfig.units}
                    unitTemplates={adminConfig.unitTemplates}
                    onConfigChanged={onRefreshConfig}
                  />
                )}

                {activeModal === 'lore-ai' && (
                  <SpacePiratesArenaLoreAIEditor
                    units={adminConfig.units}
                    squadCostMultiplier={adminConfig.ruleset.squadCostMultiplier}
                    onChanged={() => {
                      void onRefreshConfig();
                    }}
                  />
                )}
              </div>
            </div>
          </div>,
          document.body
        )}

      {/* Read-Only Rules & Config Preview Modal */}
      <SpacePiratesArenaRulesModal
        open={activeModal === 'rules-preview'}
        onClose={() => setActiveModal(null)}
        config={previewConfig}
      />
    </>
  );
};
