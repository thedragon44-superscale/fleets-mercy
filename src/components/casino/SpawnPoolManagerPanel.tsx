// src/components/casino/SpawnPoolManagerPanel.tsx
// Compact accordion-based Space Pirates Spawn Pool Manager (membership in list = active; click row to tune).
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ENV_OBJECT_TYPE_META,
  EnvBlueprint,
  ModeEnvPoolEntry,
  SPEnvPoolEntry,
  deleteModeEnvPool,
  deleteSPEnvPoolEntry,
  fetchEnvBlueprints,
  fetchModeEnvPools,
  fetchSPEnvPool,
  saveModeEnvPool,
  saveSPEnvPoolEntry,
} from '../../services/envService';
import { GlassSelect, GlassSelectOption } from '../common/GlassSelect';
import { IconChevronDown, IconLayers, IconPlus, IconTrash } from '../common/TacticalIcons';

export interface SpawnPoolManagerPanelProps {
  rulesetId: number;
  gameMode?: 'space_pirates' | 'space_pirates_arena';
  className?: string;
  embedded?: boolean;
}

interface EditablePoolRow {
  poolId: number;
  rulesetId: number;
  blueprintId: number;
  spawnWeight: number;
  maxConcurrent: number;
  scaleOverride: string;
  speedMin: string;
  speedMax: string;
  minWraps: string;
  maxWraps: string;
  dirty: boolean;
}

function toEditableRow(entry: SPEnvPoolEntry): EditablePoolRow {
  return {
    poolId: entry.poolId,
    rulesetId: entry.rulesetId,
    blueprintId: entry.blueprintId,
    spawnWeight: entry.spawnWeight,
    maxConcurrent: entry.maxConcurrent,
    scaleOverride:
      entry.scaleOverride !== null && entry.scaleOverride !== undefined
        ? String(entry.scaleOverride)
        : '',
    speedMin:
      entry.speedMin !== null && entry.speedMin !== undefined ? String(entry.speedMin) : '',
    speedMax:
      entry.speedMax !== null && entry.speedMax !== undefined ? String(entry.speedMax) : '',
    minWraps:
      entry.minWraps !== null && entry.minWraps !== undefined ? String(entry.minWraps) : '',
    maxWraps:
      entry.maxWraps !== null && entry.maxWraps !== undefined ? String(entry.maxWraps) : '',
    dirty: false,
  };
}

function modeEntryToEditableRow(entry: ModeEnvPoolEntry): EditablePoolRow {
  return {
    poolId: entry.poolId,
    rulesetId: entry.rulesetId,
    blueprintId: entry.blueprintId,
    spawnWeight: entry.spawnWeight,
    maxConcurrent: entry.maxConcurrent,
    scaleOverride:
      entry.scaleOverride !== null && entry.scaleOverride !== undefined
        ? String(entry.scaleOverride)
        : '',
    speedMin: '',
    speedMax: '',
    minWraps: '',
    maxWraps: '',
    dirty: false,
  };
}

function parseOptionalFloat(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const v = Number(trimmed);
  return Number.isFinite(v) ? v : null;
}

function parseOptionalInt(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) return null;
  const v = Math.floor(Number(trimmed));
  return Number.isFinite(v) ? v : null;
}

export const SpawnPoolManagerPanel: React.FC<SpawnPoolManagerPanelProps> = ({
  rulesetId,
  gameMode = 'space_pirates',
  className = '',
  embedded = false,
}) => {
  const isModePool = gameMode !== 'space_pirates';
  const [blueprints, setBlueprints] = useState<EnvBlueprint[]>([]);
  const [rows, setRows] = useState<EditablePoolRow[]>([]);
  const [selectedBlueprintId, setSelectedBlueprintId] = useState<number>(0);
  const [expandedPoolId, setExpandedPoolId] = useState<number | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [busyId, setBusyId] = useState<number | 'add' | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const loadPool = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      if (isModePool) {
        const [bpList, poolList] = await Promise.all([
          fetchEnvBlueprints(),
          fetchModeEnvPools(gameMode, rulesetId),
        ]);
        setBlueprints(bpList);
        setRows(poolList.filter((e) => e.isEnabled).map(modeEntryToEditableRow));
        setSelectedBlueprintId((prev) =>
          prev > 0 && bpList.some((b) => b.blueprintId === prev)
            ? prev
            : bpList[0]?.blueprintId ?? 0
        );
      } else {
        const [bpList, poolList] = await Promise.all([
          fetchEnvBlueprints(),
          fetchSPEnvPool(rulesetId),
        ]);
        setBlueprints(bpList);
        // Only show active pool entries; legacy disabled rows remain untouched in PostgreSQL
        setRows(poolList.filter((e) => e.isEnabled).map(toEditableRow));
        setSelectedBlueprintId((prev) =>
          prev > 0 && bpList.some((b) => b.blueprintId === prev)
            ? prev
            : bpList[0]?.blueprintId ?? 0
        );
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to load spawn pool');
    } finally {
      setLoading(false);
    }
  }, [gameMode, isModePool, rulesetId]);

  useEffect(() => {
    loadPool();
  }, [loadPool]);

  const bpById = useMemo(() => {
    const m = new Map<number, EnvBlueprint>();
    for (const bp of blueprints) m.set(bp.blueprintId, bp);
    return m;
  }, [blueprints]);

  const blueprintOptions = useMemo<GlassSelectOption[]>(
    () =>
      blueprints.map((bp) => {
        const meta = ENV_OBJECT_TYPE_META[bp.objectType];
        return {
          value: String(bp.blueprintId),
          label: bp.name,
          badge: meta.short,
          badgeColor: meta.color,
          dotColor: meta.color,
          meta: `R:${Math.round(bp.boundingRadius)}`,
        };
      }),
    [blueprints]
  );

  const patchRow = (poolId: number, patch: Partial<EditablePoolRow>) => {
    setRows((prev) =>
      prev.map((r) => (r.poolId === poolId ? { ...r, ...patch, dirty: true } : r))
    );
    setStatusMsg(null);
  };

  const handleAddBlueprint = async () => {
    if (!selectedBlueprintId) return;
    setBusyId('add');
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      const bp = bpById.get(selectedBlueprintId);
      const isGiant = bp?.objectType === 'gas_giant' || bp?.objectType === 'major_world';
      const defaultScale =
        bp?.objectType === 'gas_giant'
          ? 0.65
          : bp?.objectType === 'major_world'
          ? 0.6
          : null;

      const saved = isModePool
        ? await saveModeEnvPool({
            gameMode,
            rulesetId: rulesetId || 1,
            blueprintId: selectedBlueprintId,
            spawnWeight: isGiant ? 8 : 15,
            maxConcurrent: isGiant ? 1 : 2,
            scaleOverride: defaultScale,
            isEnabled: true,
          })
        : await saveSPEnvPoolEntry({
            rulesetId: rulesetId || 1,
            blueprintId: selectedBlueprintId,
            spawnWeight: isGiant ? 8 : 15,
            maxConcurrent: isGiant ? 1 : 2,
            scaleOverride: defaultScale,
            speedMin: null,
            speedMax: null,
            minWraps: null,
            maxWraps: null,
            isEnabled: true,
          });
      await loadPool();
      if (saved?.poolId) {
        setExpandedPoolId(saved.poolId);
      }
      setStatusMsg(`Added "${bp?.name || `BP #${selectedBlueprintId}`}" (applies to new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to add blueprint to pool');
    } finally {
      setBusyId(null);
    }
  };

  const handleSaveRow = async (row: EditablePoolRow) => {
    setBusyId(row.poolId);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      if (isModePool) {
        await saveModeEnvPool({
          poolId: row.poolId,
          gameMode,
          rulesetId: row.rulesetId || rulesetId || 1,
          blueprintId: row.blueprintId,
          spawnWeight: Math.max(1, Math.floor(row.spawnWeight) || 10),
          maxConcurrent: Math.max(1, Math.floor(row.maxConcurrent) || 1),
          scaleOverride: parseOptionalFloat(row.scaleOverride),
          isEnabled: true,
        });
      } else {
        await saveSPEnvPoolEntry({
          poolId: row.poolId,
          rulesetId: row.rulesetId || rulesetId || 1,
          blueprintId: row.blueprintId,
          spawnWeight: Math.max(1, Math.floor(row.spawnWeight) || 10),
          maxConcurrent: Math.max(1, Math.floor(row.maxConcurrent) || 1),
          scaleOverride: parseOptionalFloat(row.scaleOverride),
          speedMin: parseOptionalFloat(row.speedMin),
          speedMax: parseOptionalFloat(row.speedMax),
          minWraps: parseOptionalInt(row.minWraps),
          maxWraps: parseOptionalInt(row.maxWraps),
          isEnabled: true,
        });
      }
      await loadPool();
      setStatusMsg(`Saved #${row.poolId} (applies to new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to save pool entry');
    } finally {
      setBusyId(null);
    }
  };

  const handleDeleteRow = async (poolId: number, e: React.MouseEvent) => {
    e.stopPropagation();
    setBusyId(poolId);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      if (isModePool) {
        await deleteModeEnvPool(poolId);
      } else {
        await deleteSPEnvPoolEntry(poolId);
      }
      setExpandedPoolId((prev) => (prev === poolId ? null : prev));
      await loadPool();
      setStatusMsg(`Removed #${poolId} from pool (applies to new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to delete pool entry');
    } finally {
      setBusyId(null);
    }
  };

  const inputClass =
    'w-16 px-1.5 py-0.5 h-7 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-slate-100 font-mono text-[11px] transition';

  return (
    <section
      className={`@container flex flex-col overflow-hidden ${
        embedded
          ? 'rounded-xl bg-[#040814]/45 border border-white/[0.08]'
          : 'rounded-2xl glass-panel border-amber-400/20'
      } ${className}`}
    >
      {/* Compact Header */}
      <div className="shrink-0 px-3 py-2 bg-white/[0.02] border-b border-white/[0.08] flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 min-w-0">
          <div className="w-6 h-6 rounded-md bg-amber-500/12 border border-amber-400/30 text-amber-300 flex items-center justify-center shrink-0">
            <IconLayers size={12} />
          </div>
          <h3 className="font-display text-xs font-bold uppercase tracking-[0.09em] text-white truncate">
            Map Object Spawn Pool
          </h3>
          <span className="px-1.5 py-0.5 rounded-full bg-amber-500/12 border border-amber-400/35 text-amber-300 text-[9px] font-mono font-bold uppercase shrink-0">
            {rows.length} In Pool
          </span>
        </div>
        <span className="text-[9px] font-mono text-slate-500 shrink-0 hidden sm:inline">
          Click row to tune · New rooms only
        </span>
      </div>

      {/* Compact Add Blueprint Toolbar */}
      <div className="shrink-0 px-3 py-2 bg-[#040814]/45 border-b border-white/[0.07] flex flex-wrap items-center gap-2">
        <GlassSelect
          value={selectedBlueprintId ? String(selectedBlueprintId) : ''}
          options={blueprintOptions}
          onChange={(val) => setSelectedBlueprintId(Number(val))}
          placeholder="Select map object blueprint..."
          emptyText="No blueprints in env_blueprints"
          disabled={blueprints.length === 0}
          accent="amber"
          size="sm"
          className="w-56 sm:w-64"
          title="Choose an environment blueprint from PostgreSQL to add to Space Pirates"
        />

        <button
          type="button"
          disabled={!selectedBlueprintId || busyId === 'add'}
          onClick={handleAddBlueprint}
          className="inline-flex items-center gap-1 h-7 px-2.5 rounded-lg bg-gradient-to-r from-amber-400 to-orange-400 hover:from-amber-300 hover:to-orange-300 disabled:opacity-40 text-slate-950 font-display text-xs font-bold uppercase tracking-[0.08em] cursor-pointer transition shrink-0"
        >
          <IconPlus size={12} />
          <span>{busyId === 'add' ? 'Adding...' : 'Add'}</span>
        </button>

        {errorMsg && (
          <span className="text-[10px] font-mono text-rose-300 truncate flex-1 min-w-[120px]">
            {errorMsg}
          </span>
        )}
        {!errorMsg && statusMsg && (
          <span className="text-[10px] font-mono text-emerald-300 truncate flex-1 min-w-[120px]">
            {statusMsg}
          </span>
        )}
      </div>

      {/* Compact Accordion Pool List */}
      <div className="flex-1 min-h-0 max-h-[340px] overflow-y-auto casino-scroll casino-scroll-panel p-2">
        {loading ? (
          <div className="py-8 flex items-center justify-center text-xs font-mono text-slate-500">
            Loading spawn pool...
          </div>
        ) : rows.length === 0 ? (
          <div className="py-8 flex items-center justify-center text-center text-xs text-slate-400 px-4">
            <span>
              No map objects in pool yet. Choose a blueprint above and click{' '}
              <span className="text-amber-300 font-semibold">Add</span>.
            </span>
          </div>
        ) : (
          <div className="flex flex-col gap-1">
            {rows.map((row) => {
              const bp = bpById.get(row.blueprintId);
              const meta = bp ? ENV_OBJECT_TYPE_META[bp.objectType] : null;
              const isBusy = busyId === row.poolId;
              const isExpanded = expandedPoolId === row.poolId;

              return (
                <div
                  key={row.poolId}
                  className={`rounded-lg border transition ${
                    isExpanded
                      ? 'bg-white/[0.045] border-amber-400/40'
                      : 'bg-white/[0.02] border-white/[0.07] hover:border-white/[0.15] hover:bg-white/[0.035]'
                  }`}
                >
                  {/* Single-Line Clickable Header */}
                  <div
                    role="button"
                    tabIndex={0}
                    onClick={() => setExpandedPoolId(isExpanded ? null : row.poolId)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault();
                        setExpandedPoolId(isExpanded ? null : row.poolId);
                      }
                    }}
                    className="px-2.5 py-1.5 flex items-center justify-between gap-2 cursor-pointer"
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      <IconChevronDown
                        size={12}
                        className={`text-slate-400 shrink-0 transition-transform duration-150 ${
                          isExpanded ? 'rotate-180 text-amber-300' : '-rotate-90'
                        }`}
                      />
                      <span
                        className="font-semibold text-xs text-slate-100 truncate"
                        title={bp?.name || `Blueprint #${row.blueprintId}`}
                      >
                        {bp?.name || `Blueprint #${row.blueprintId}`}
                      </span>
                      {meta && (
                        <span
                          className="px-1.5 py-0.25 rounded bg-[#040814] border border-white/10 text-[9px] font-mono font-bold uppercase shrink-0"
                          style={{ color: meta.color }}
                        >
                          {meta.short}
                        </span>
                      )}
                      {row.dirty && (
                        <span className="px-1 py-0.25 rounded bg-amber-500/15 border border-amber-400/40 text-amber-300 text-[8px] font-mono uppercase shrink-0">
                          Unsaved
                        </span>
                      )}
                    </div>

                    <div className="flex items-center gap-2 shrink-0">
                      <span className="hidden @sm:inline-flex items-center gap-1.5 text-[10px] font-mono text-slate-400">
                        <span>
                          Wt:<strong className="text-amber-300">{row.spawnWeight}</strong>
                        </span>
                        <span className="text-slate-600">·</span>
                        <span>
                          Max:<strong className="text-slate-200">{row.maxConcurrent}</strong>
                        </span>
                        <span className="text-slate-600">·</span>
                        <span>
                          Sc:<strong className="text-sky-300">{row.scaleOverride || 'Auto'}</strong>
                        </span>
                      </span>

                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={(e) => handleDeleteRow(row.poolId, e)}
                        title="Remove from pool"
                        aria-label="Remove from pool"
                        className="p-1 rounded-md bg-rose-500/10 hover:bg-rose-500/24 border border-rose-400/30 text-rose-300 cursor-pointer transition"
                      >
                        <IconTrash size={11} />
                      </button>
                    </div>
                  </div>

                  {/* Expandable Parameter Drawer (Only Rendered When Clicked) */}
                  {isExpanded && (
                    <div className="px-2.5 pb-2.5 pt-2 border-t border-white/[0.07] bg-[#040814]/45 rounded-b-lg flex flex-col gap-2">
                      <div className="flex flex-wrap items-end gap-1.5 text-[9px]">
                        {!isModePool && (
                          <>
                            <label className="flex flex-col gap-0.5" title="Minimum Drift Speed">
                              <span className="font-mono uppercase text-slate-400">Spd−</span>
                              <input
                                type="number"
                                step="0.05"
                                min="0"
                                placeholder={bp ? String(bp.motionProfile.speed_min) : 'BP'}
                                value={row.speedMin}
                                onChange={(e) => patchRow(row.poolId, { speedMin: e.target.value })}
                                className={inputClass}
                              />
                            </label>
                            <label className="flex flex-col gap-0.5" title="Maximum Drift Speed">
                              <span className="font-mono uppercase text-slate-400">Spd+</span>
                              <input
                                type="number"
                                step="0.05"
                                min="0"
                                placeholder={bp ? String(bp.motionProfile.speed_max) : 'BP'}
                                value={row.speedMax}
                                onChange={(e) => patchRow(row.poolId, { speedMax: e.target.value })}
                                className={inputClass}
                              />
                            </label>
                            <label className="flex flex-col gap-0.5" title="Minimum Arena Wraps">
                              <span className="font-mono uppercase text-slate-400">Wrp−</span>
                              <input
                                type="number"
                                min="0"
                                max="20"
                                placeholder={bp ? String(bp.motionProfile.min_wraps) : 'BP'}
                                value={row.minWraps}
                                onChange={(e) => patchRow(row.poolId, { minWraps: e.target.value })}
                                className="w-14 px-1.5 py-0.5 h-7 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-slate-100 font-mono text-[11px]"
                              />
                            </label>
                            <label className="flex flex-col gap-0.5" title="Maximum Arena Wraps">
                              <span className="font-mono uppercase text-slate-400">Wrp+</span>
                              <input
                                type="number"
                                min="0"
                                max="20"
                                placeholder={bp ? String(bp.motionProfile.max_wraps) : 'BP'}
                                value={row.maxWraps}
                                onChange={(e) => patchRow(row.poolId, { maxWraps: e.target.value })}
                                className="w-14 px-1.5 py-0.5 h-7 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-slate-100 font-mono text-[11px]"
                              />
                            </label>
                          </>
                        )}
                        <label className="flex flex-col gap-0.5" title="Spawn Weight">
                          <span className="font-mono uppercase text-slate-400">Weight</span>
                          <input
                            type="number"
                            min="1"
                            max="500"
                            value={row.spawnWeight}
                            onChange={(e) =>
                              patchRow(row.poolId, {
                                spawnWeight: Math.max(1, Number(e.target.value) || 1),
                              })
                            }
                            className="w-14 px-1.5 py-0.5 h-7 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-amber-300 font-mono font-bold text-[11px]"
                          />
                        </label>
                        <label className="flex flex-col gap-0.5" title="Max Concurrent Active">
                          <span className="font-mono uppercase text-slate-400">Max</span>
                          <input
                            type="number"
                            min="1"
                            max="12"
                            value={row.maxConcurrent}
                            onChange={(e) =>
                              patchRow(row.poolId, {
                                maxConcurrent: Math.max(1, Number(e.target.value) || 1),
                              })
                            }
                            className="w-14 px-1.5 py-0.5 h-7 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-slate-100 font-mono text-[11px]"
                          />
                        </label>
                        <label className="flex flex-col gap-0.5" title="Proportional Scale Override">
                          <span className="font-mono uppercase text-slate-400">Scale</span>
                          <input
                            type="number"
                            step="0.05"
                            min="0.2"
                            max="3.0"
                            placeholder="Auto"
                            value={row.scaleOverride}
                            onChange={(e) => patchRow(row.poolId, { scaleOverride: e.target.value })}
                            className={`${inputClass} text-sky-300`}
                          />
                        </label>

                        <button
                          type="button"
                          disabled={isBusy}
                          onClick={() => handleSaveRow(row)}
                          className={`h-7 px-3 rounded-md text-[10px] font-display font-bold uppercase tracking-wider cursor-pointer transition ml-auto ${
                            row.dirty
                              ? 'bg-cyan-400 hover:bg-cyan-300 text-slate-950'
                              : 'bg-white/[0.08] hover:bg-white/[0.14] border border-white/10 text-slate-200'
                          }`}
                        >
                          {isBusy ? '...' : row.dirty ? 'Save*' : 'Save'}
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
};
