// src/components/casino/admin/SpacePiratesUnitsEditor.tsx
// Compact accordion editor for Space Pirates Player & House units.
// sp_unit_configs is self-contained & authoritative for Space Pirates (decoupled from Sandbox/Basic Match);
// configures availability, cost/bounty, hull/speed/ballistics, weapons/Cryo AoE, ammo/fill, and mode AI behavior.
import React, { useMemo, useState } from 'react';
import {
  SPFactionRole,
  SPUnitConfig,
  SPUnitTemplateSummary,
  SP_HOUSE_AI_BEHAVIORS,
  SP_PLAYER_AI_BEHAVIORS,
  adminDeleteSPUnit,
  adminSaveSPUnit,
  centsToDollarInput,
  formatAIBehaviorLabel,
  parseDollarsToCents,
} from '../../../services/clusterService';
import { formatCents } from '../../../services/walletService';
import { GlassSelect, GlassSelectOption } from '../../common/GlassSelect';
import { IconChevronDown, IconPlus, IconTrash } from '../../common/TacticalIcons';
import {
  formatUnitClassName,
  getUnitSpriteUrl,
} from '../spacePirates/SpacePiratesRulesModal';

export interface SpacePiratesUnitsEditorProps {
  mode: 'player' | 'house';
  adminPlayerId: number;
  units: Record<string, SPUnitConfig>;
  unitTemplates: Record<string, SPUnitTemplateSummary>;
  onConfigChanged: () => Promise<void>;
}

const HOUSE_ROLE_META: Record<
  Exclude<SPFactionRole, 'player'>,
  { short: string; cls: string }
> = {
  house_harvester: {
    short: 'Harv',
    cls: 'bg-emerald-500/12 border-emerald-400/35 text-emerald-300',
  },
  house_escort: {
    short: 'Escort',
    cls: 'bg-rose-500/12 border-rose-400/35 text-rose-300',
  },
  house_boss: {
    short: 'Boss',
    cls: 'bg-amber-500/15 border-amber-400/45 text-amber-300',
  },
};

export const SpacePiratesUnitsEditor: React.FC<SpacePiratesUnitsEditorProps> = ({
  mode,
  adminPlayerId,
  units,
  unitTemplates,
  onConfigChanged,
}) => {
  const [selectedTemplate, setSelectedTemplate] = useState<string>('');
  const [selectedHouseRole, setSelectedHouseRole] =
    useState<Exclude<SPFactionRole, 'player'>>('house_escort');
  const [expandedKey, setExpandedKey] = useState<string | null>(null);
  const [drafts, setDrafts] = useState<
    Record<string, { unit: SPUnitConfig; moneyInput: string }>
  >({});
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const unitList = useMemo(() => {
    const roleOrder: Record<SPFactionRole, number> = {
      player: 0,
      house_harvester: 1,
      house_escort: 2,
      house_boss: 3,
    };
    return Object.values(units)
      .filter((u) => (mode === 'player' ? u.factionRole === 'player' : u.factionRole !== 'player'))
      .sort(
        (a, b) =>
          roleOrder[a.factionRole] - roleOrder[b.factionRole] ||
          a.weightClass - b.weightClass ||
          a.unitClass.localeCompare(b.unitClass)
      );
  }, [units, mode]);

  const templateOptions = useMemo<GlassSelectOption[]>(() => {
    const targetRole: SPFactionRole = mode === 'player' ? 'player' : selectedHouseRole;
    return Object.keys(unitTemplates)
      .sort()
      .map((key) => {
        const tmpl = unitTemplates[key];
        const exists = Boolean(units[`${targetRole}:${key}`]);
        return {
          value: key,
          label: formatUnitClassName(key),
          badge: tmpl?.weightClass ? `${tmpl.weightClass}W` : undefined,
          meta: exists ? 'Added' : undefined,
        };
      });
  }, [unitTemplates, units, mode, selectedHouseRole]);

  const activeTemplateKey = selectedTemplate || templateOptions[0]?.value || '';

  const aiBehaviorOptions = useMemo<GlassSelectOption[]>(() => {
    const list = mode === 'player' ? SP_PLAYER_AI_BEHAVIORS : SP_HOUSE_AI_BEHAVIORS;
    return list.map((b) => ({
      value: b.value,
      label: b.label,
    }));
  }, [mode]);

  const getDraft = (u: SPUnitConfig) => {
    const key = `${u.factionRole}:${u.unitClass}`;
    if (drafts[key]) return drafts[key];
    return {
      unit: u,
      moneyInput: centsToDollarInput(mode === 'player' ? u.baseCostCents : u.baseBountyCents),
    };
  };

  const patchDraft = (
    u: SPUnitConfig,
    patch: Partial<SPUnitConfig>,
    moneyInput?: string
  ) => {
    const key = `${u.factionRole}:${u.unitClass}`;
    const cur = getDraft(u);
    setDrafts((prev) => ({
      ...prev,
      [key]: {
        unit: { ...cur.unit, ...patch },
        moneyInput: moneyInput !== undefined ? moneyInput : cur.moneyInput,
      },
    }));
    setStatusMsg(null);
  };

  const handleAddUnit = async () => {
    if (!activeTemplateKey) return;
    const role: SPFactionRole = mode === 'player' ? 'player' : selectedHouseRole;
    const key = `${role}:${activeTemplateKey}`;
    if (units[key]) {
      setExpandedKey(key);
      setStatusMsg(`"${formatUnitClassName(activeTemplateKey)}" is already in this roster.`);
      return;
    }

    const tmpl = unitTemplates[activeTemplateKey];
    const weight = Math.max(1, Math.min(5, Math.round(tmpl?.weightClass || 2)));
    const isHarvester = role === 'house_harvester';
    const isBoss = role === 'house_boss';

    const defaultAI =
      role === 'player'
        ? 'nearest_threat'
        : isHarvester
        ? 'harvester_mine_escape'
        : isBoss
        ? 'boss_patrol'
        : 'escort_cut_pie';

    const rawTurn = tmpl?.turnRate || 0.1;
    const spTurnRate = Number((rawTurn > 0.8 ? rawTurn / 60 : rawTurn).toFixed(3));
    const spSpeed = Number(Math.min(4.5, Math.max(1.0, (tmpl?.speed || 1.5) * 1.8)).toFixed(2));
    const spProjSpeed = isHarvester
      ? 0
      : Math.min(32, Math.max(12, Math.round(tmpl?.projectileSpeed || 18)));
    const spProjRange = isHarvester
      ? 0
      : Math.min(950, Math.max(350, Math.round(tmpl?.projectileRange || 600)));
    const spOptRange = isHarvester
      ? 0
      : Math.min(
          Math.round(spProjRange * 0.9),
          Math.round(tmpl?.optimalRange && tmpl.optimalRange > 0 ? tmpl.optimalRange : spProjRange * 0.68)
        );

    const newUnit: SPUnitConfig = {
      unitClass: activeTemplateKey,
      factionRole: role,
      weightClass: weight,
      baseCostCents: mode === 'player' ? weight * 20 : 0,
      baseBountyCents: isBoss ? 500 : isHarvester ? 10 : mode === 'house' ? 15 : 0,
      maxAmmo: mode === 'player' ? Math.max(4, 34 - weight * 6) : -1,
      damagePerShot: isHarvester ? 0 : Math.max(25, Math.round((tmpl?.dps || 40) * 1.2)),
      maxCooldown: isHarvester ? 0 : Math.max(8, Math.round(tmpl?.maxCooldown || 16)),
      shieldBase: isBoss ? 25000 : tmpl?.shieldBase || 1500,
      hullBase: isBoss ? 25000 : tmpl?.hullBase || 1200,
      speed: isBoss ? 1.1 : spSpeed,
      turnRate: isBoss ? 0.05 : spTurnRate,
      projectileSpeed: spProjSpeed,
      projectileRange: spProjRange,
      optimalRange: spOptRange,
      projType: isHarvester ? 'none' : activeTemplateKey === 'cryo_flak' ? 'cryo' : 'laser',
      canFire: !isHarvester,
      fillDurationSeconds: isHarvester ? 35 : 0,
      cryoRadius: activeTemplateKey === 'cryo_flak' ? 85 : 0,
      cryoDurationSeconds: activeTemplateKey === 'cryo_flak' ? 6 : 0,
      cryoSlowFactor: activeTemplateKey === 'cryo_flak' ? 0.45 : 0,
      aiBehavior: defaultAI,
      isEnabled: true,
    };

    setBusyKey('add');
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      await adminSaveSPUnit(adminPlayerId, newUnit);
      await onConfigChanged();
      setExpandedKey(key);
      setStatusMsg(`Added ${formatUnitClassName(activeTemplateKey)} (new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to add unit');
    } finally {
      setBusyKey(null);
    }
  };

  const handleToggleAvailable = async (u: SPUnitConfig, nextEnabled: boolean) => {
    const key = `${u.factionRole}:${u.unitClass}`;
    setBusyKey(key);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      const cur = getDraft(u);
      await adminSaveSPUnit(adminPlayerId, { ...cur.unit, isEnabled: nextEnabled });
      setDrafts((prev) => {
        const copy = { ...prev };
        delete copy[key];
        return copy;
      });
      await onConfigChanged();
      setStatusMsg(
        `${formatUnitClassName(u.unitClass)} ${nextEnabled ? 'available' : 'paused'} (new rooms).`
      );
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to toggle availability');
    } finally {
      setBusyKey(null);
    }
  };

  const handleSaveUnit = async (u: SPUnitConfig) => {
    const key = `${u.factionRole}:${u.unitClass}`;
    const cur = getDraft(u);
    const cents = parseDollarsToCents(cur.moneyInput);

    setBusyKey(key);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      await adminSaveSPUnit(adminPlayerId, {
        ...cur.unit,
        baseCostCents: mode === 'player' ? cents : 0,
        baseBountyCents: mode === 'house' ? cents : 0,
      });
      setDrafts((prev) => {
        const copy = { ...prev };
        delete copy[key];
        return copy;
      });
      await onConfigChanged();
      setStatusMsg(`Saved ${formatUnitClassName(u.unitClass)} (new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to save unit');
    } finally {
      setBusyKey(null);
    }
  };

  const handleDeleteUnit = async (u: SPUnitConfig, e: React.MouseEvent) => {
    e.stopPropagation();
    const key = `${u.factionRole}:${u.unitClass}`;
    setBusyKey(key);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      await adminDeleteSPUnit(adminPlayerId, u.factionRole, u.unitClass);
      setExpandedKey((prev) => (prev === key ? null : prev));
      setDrafts((prev) => {
        const copy = { ...prev };
        delete copy[key];
        return copy;
      });
      await onConfigChanged();
      setStatusMsg(`Removed ${formatUnitClassName(u.unitClass)}.`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to remove unit');
    } finally {
      setBusyKey(null);
    }
  };

  const numCls =
    'px-1.5 py-0.5 h-7 rounded-md bg-[#040814]/90 border border-white/10 focus:border-cyan-400/60 focus:outline-none text-slate-100 font-mono text-[11px]';

  const houseRoleOptions: GlassSelectOption[] = [
    { value: 'house_harvester', label: 'Harvester', dotColor: '#34d399' },
    { value: 'house_escort', label: 'Escort', dotColor: '#fb7185' },
    { value: 'house_boss', label: 'Boss', dotColor: '#fbbf24' },
  ];

  const projTypeOptions: GlassSelectOption[] = [
    { value: 'laser', label: 'Laser', dotColor: '#38bdf8' },
    { value: 'torpedo', label: 'Torpedo', dotColor: '#fb923c' },
    { value: 'railgun', label: 'Railgun', dotColor: '#a78bfa' },
    { value: 'cryo', label: 'Cryo AoE', dotColor: '#67e8f9' },
    { value: 'none', label: 'None', dotColor: '#64748b' },
  ];

  return (
    <div className="flex flex-col gap-2">
      {/* Compact Add Toolbar */}
      <div className="flex flex-wrap items-center gap-1.5 pb-2 border-b border-white/[0.08]">
        <GlassSelect
          value={activeTemplateKey}
          options={templateOptions}
          onChange={setSelectedTemplate}
          placeholder="Select hull..."
          accent={mode === 'player' ? 'cyan' : 'amber'}
          size="sm"
          className="w-48"
        />

        {mode === 'house' && (
          <GlassSelect
            value={selectedHouseRole}
            options={houseRoleOptions}
            onChange={(val) => setSelectedHouseRole(val as Exclude<SPFactionRole, 'player'>)}
            accent="amber"
            size="sm"
            className="w-28"
          />
        )}

        <button
          type="button"
          disabled={!activeTemplateKey || busyKey === 'add'}
          onClick={handleAddUnit}
          className={`inline-flex items-center gap-1 h-7 px-2.5 rounded-md disabled:opacity-40 text-slate-950 font-display text-[11px] font-bold uppercase tracking-wider cursor-pointer transition shrink-0 ${
            mode === 'player'
              ? 'bg-cyan-400 hover:bg-cyan-300'
              : 'bg-amber-400 hover:bg-amber-300'
          }`}
        >
          <IconPlus size={11} />
          <span>{busyKey === 'add' ? 'Adding...' : 'Add'}</span>
        </button>

        <span className="text-[10px] font-mono text-slate-500 ml-auto">
          Independent Space Pirates stats (new hulls seed defaults from templates)
        </span>
      </div>

      {errorMsg && <div className="text-[10px] font-mono text-rose-300">{errorMsg}</div>}
      {!errorMsg && statusMsg && (
        <div className="text-[10px] font-mono text-emerald-300">{statusMsg}</div>
      )}

      {/* Compact Accordion Unit List */}
      <div className="max-h-[55vh] overflow-y-auto casino-scroll casino-scroll-panel flex flex-col gap-1 pr-0.5">
        {unitList.length === 0 ? (
          <div className="py-6 text-center text-xs font-mono text-slate-500">
            No {mode} units configured.
          </div>
        ) : (
          unitList.map((u) => {
            const key = `${u.factionRole}:${u.unitClass}`;
            const isExpanded = expandedKey === key;
            const isBusy = busyKey === key;
            const draft = getDraft(u);
            const isDirty = Boolean(drafts[key]);
            const sprite = getUnitSpriteUrl(u.unitClass);
            const roleMeta =
              u.factionRole !== 'player' ? HOUSE_ROLE_META[u.factionRole] : null;
            const aiMeta = [...SP_PLAYER_AI_BEHAVIORS, ...SP_HOUSE_AI_BEHAVIORS].find(
              (b) => b.value === draft.unit.aiBehavior
            );

            return (
              <div
                key={key}
                className={`rounded-lg border transition ${
                  !u.isEnabled
                    ? 'bg-[#040814]/55 border-white/[0.05] opacity-65'
                    : isExpanded
                    ? 'bg-white/[0.045] border-cyan-400/40'
                    : 'bg-white/[0.02] border-white/[0.07] hover:border-white/[0.16]'
                }`}
              >
                {/* Single-line Row Header */}
                <div
                  role="button"
                  tabIndex={0}
                  onClick={() => setExpandedKey(isExpanded ? null : key)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      setExpandedKey(isExpanded ? null : key);
                    }
                  }}
                  className="px-2.5 py-1.5 flex items-center justify-between gap-2 cursor-pointer"
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <IconChevronDown
                      size={11}
                      className={`text-slate-400 shrink-0 transition-transform duration-150 ${
                        isExpanded ? 'rotate-180 text-cyan-300' : '-rotate-90'
                      }`}
                    />
                    {sprite && (
                      <img
                        src={sprite}
                        alt={formatUnitClassName(u.unitClass)}
                        className="w-5 h-5 object-contain shrink-0"
                      />
                    )}
                    <span className="font-semibold text-xs text-slate-100 truncate">
                      {formatUnitClassName(u.unitClass)}
                    </span>
                    <span className="px-1 rounded bg-white/[0.05] border border-white/10 text-[9px] font-mono text-slate-300 shrink-0">
                      {u.weightClass}W
                    </span>
                    {roleMeta && (
                      <span
                        className={`px-1.5 rounded border text-[9px] font-mono font-bold uppercase shrink-0 ${roleMeta.cls}`}
                      >
                        {roleMeta.short}
                      </span>
                    )}
                    <span className="hidden sm:inline text-[10px] font-mono text-amber-200/80 truncate">
                      {formatAIBehaviorLabel(u.aiBehavior)}
                    </span>
                    {isDirty && (
                      <span className="px-1 rounded bg-amber-500/15 border border-amber-400/40 text-amber-300 text-[8px] font-mono uppercase shrink-0">
                        *
                      </span>
                    )}
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    <span className="text-[11px] font-mono font-bold text-emerald-300">
                      {mode === 'player'
                        ? formatCents(u.baseCostCents)
                        : formatCents(u.baseBountyCents)}
                    </span>

                    <label
                      onClick={(e) => e.stopPropagation()}
                      className="inline-flex items-center gap-1 cursor-pointer shrink-0"
                      title={u.isEnabled ? 'Available in new rooms' : 'Paused'}
                    >
                      <span className="relative inline-flex items-center">
                        <input
                          type="checkbox"
                          checked={u.isEnabled}
                          disabled={isBusy}
                          onChange={(e) => handleToggleAvailable(u, e.target.checked)}
                          className="sr-only peer"
                        />
                        <div className="w-7 h-4 rounded-full bg-slate-800 border border-white/10 peer-checked:bg-emerald-500/30 peer-checked:border-emerald-400/60 transition-colors" />
                        <div className="absolute left-0.5 w-3 h-3 rounded-full bg-slate-400 peer-checked:bg-emerald-300 peer-checked:translate-x-3 transition-transform" />
                      </span>
                    </label>

                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={(e) => handleDeleteUnit(u, e)}
                      title="Remove from Space Pirates"
                      aria-label="Remove unit"
                      className="p-1 rounded bg-rose-500/10 hover:bg-rose-500/24 border border-rose-400/30 text-rose-300 cursor-pointer transition"
                    >
                      <IconTrash size={10} />
                    </button>
                  </div>
                </div>

                {/* Tight Fit-to-Content Expanded Drawer */}
                {isExpanded && (
                  <div className="px-2.5 pb-2.5 pt-2 border-t border-white/[0.07] bg-[#040814]/55 rounded-b-lg flex flex-col gap-2">
                    <div className="flex flex-wrap items-end gap-2 text-[9px]">
                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-emerald-300">
                          {mode === 'player' ? 'Cost ($)' : 'Bounty ($)'}
                        </span>
                        <input
                          type="text"
                          value={draft.moneyInput}
                          onChange={(e) => patchDraft(u, {}, e.target.value)}
                          className={`${numCls} w-20 text-emerald-300 font-bold`}
                        />
                      </label>

                      {u.factionRole !== 'house_harvester' && (
                        <>
                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Dmg/Shot</span>
                            <input
                              type="number"
                              min="0"
                              value={draft.unit.damagePerShot}
                              onChange={(e) =>
                                patchDraft(u, {
                                  damagePerShot: Math.max(0, Number(e.target.value) || 0),
                                })
                              }
                              className={`${numCls} w-20`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Cooldown</span>
                            <input
                              type="number"
                              min="0"
                              value={draft.unit.maxCooldown}
                              onChange={(e) =>
                                patchDraft(u, {
                                  maxCooldown: Math.max(0, Number(e.target.value) || 0),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>
                        </>
                      )}

                      {mode === 'player' && (
                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Max Ammo</span>
                          <input
                            type="number"
                            min="1"
                            max="500"
                            value={draft.unit.maxAmmo}
                            onChange={(e) =>
                              patchDraft(u, { maxAmmo: Math.max(1, Number(e.target.value) || 1) })
                            }
                            className={`${numCls} w-16`}
                          />
                        </label>
                      )}

                      {u.factionRole === 'house_harvester' && (
                        <label className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-slate-400">Fill (s)</span>
                          <input
                            type="number"
                            min="1"
                            max="600"
                            value={draft.unit.fillDurationSeconds}
                            onChange={(e) =>
                              patchDraft(u, {
                                fillDurationSeconds: Math.max(1, Number(e.target.value) || 1),
                              })
                            }
                            className={`${numCls} w-16`}
                          />
                        </label>
                      )}

                      <div className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-amber-300">AI Behavior</span>
                        <GlassSelect
                          value={draft.unit.aiBehavior}
                          options={aiBehaviorOptions}
                          onChange={(val) => patchDraft(u, { aiBehavior: val })}
                          accent="amber"
                          size="sm"
                          className="w-44"
                        />
                      </div>

                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => handleSaveUnit(u)}
                        className={`h-7 px-3 rounded-md text-[10px] font-display font-bold uppercase tracking-wider cursor-pointer transition ml-auto ${
                          isDirty
                            ? 'bg-cyan-400 hover:bg-cyan-300 text-slate-950'
                            : 'bg-white/[0.08] hover:bg-white/[0.14] border border-white/10 text-slate-200'
                        }`}
                      >
                        {isBusy ? '...' : isDirty ? 'Save*' : 'Save'}
                      </button>
                    </div>

                    {/* Decoupled Space Pirates Hull, Speed & Ballistics Row */}
                    <div className="flex flex-wrap items-end gap-2 text-[9px] pt-1 border-t border-white/[0.05]">
                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-cyan-300">Shield</span>
                        <input
                          type="number"
                          min="0"
                          step="100"
                          value={draft.unit.shieldBase}
                          onChange={(e) =>
                            patchDraft(u, { shieldBase: Math.max(0, Number(e.target.value) || 0) })
                          }
                          className={`${numCls} w-20`}
                        />
                      </label>

                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-cyan-300">Hull</span>
                        <input
                          type="number"
                          min="1"
                          step="100"
                          value={draft.unit.hullBase}
                          onChange={(e) =>
                            patchDraft(u, { hullBase: Math.max(1, Number(e.target.value) || 1) })
                          }
                          className={`${numCls} w-20`}
                        />
                      </label>

                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Speed</span>
                        <input
                          type="number"
                          min="0.1"
                          max="12"
                          step="0.1"
                          value={draft.unit.speed}
                          onChange={(e) =>
                            patchDraft(u, { speed: Math.max(0.1, Number(e.target.value) || 0.1) })
                          }
                          className={`${numCls} w-16`}
                        />
                      </label>

                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Turn</span>
                        <input
                          type="number"
                          min="0.01"
                          max="0.8"
                          step="0.01"
                          value={draft.unit.turnRate}
                          onChange={(e) =>
                            patchDraft(u, {
                              turnRate: Math.max(0.01, Number(e.target.value) || 0.05),
                            })
                          }
                          className={`${numCls} w-16`}
                        />
                      </label>

                      {u.factionRole !== 'house_harvester' && (
                        <>
                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Proj Spd</span>
                            <input
                              type="number"
                              min="1"
                              max="100"
                              step="1"
                              value={draft.unit.projectileSpeed}
                              onChange={(e) =>
                                patchDraft(u, {
                                  projectileSpeed: Math.max(1, Number(e.target.value) || 1),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Range</span>
                            <input
                              type="number"
                              min="100"
                              max="2000"
                              step="25"
                              value={draft.unit.projectileRange}
                              onChange={(e) =>
                                patchDraft(u, {
                                  projectileRange: Math.max(100, Number(e.target.value) || 100),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-slate-400">Opt Rng</span>
                            <input
                              type="number"
                              min="50"
                              max="2000"
                              step="25"
                              value={draft.unit.optimalRange}
                              onChange={(e) =>
                                patchDraft(u, {
                                  optimalRange: Math.max(50, Number(e.target.value) || 50),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>
                        </>
                      )}
                    </div>

                    {/* Weapon Type, Can Fire & Cryo AoE Parameters Row */}
                    <div className="flex flex-wrap items-end gap-2 text-[9px] pt-1 border-t border-white/[0.05]">
                      <label className="flex flex-col gap-0.5 cursor-pointer">
                        <span className="font-mono uppercase text-slate-400">Can Fire</span>
                        <span className="h-7 px-2 rounded-md bg-[#040814]/90 border border-white/10 inline-flex items-center gap-1.5 font-mono text-[11px] text-slate-200">
                          <input
                            type="checkbox"
                            checked={draft.unit.canFire}
                            onChange={(e) => {
                              const nextFire = e.target.checked;
                              patchDraft(u, {
                                canFire: nextFire,
                                projType: nextFire
                                  ? draft.unit.projType && draft.unit.projType !== 'none'
                                    ? draft.unit.projType
                                    : 'laser'
                                  : 'none',
                              });
                            }}
                            className="accent-cyan-400 cursor-pointer"
                          />
                          <span>{draft.unit.canFire ? 'Yes' : 'No'}</span>
                        </span>
                      </label>

                      {draft.unit.canFire && (
                        <div className="flex flex-col gap-0.5">
                          <span className="font-mono uppercase text-sky-300">Projectile</span>
                          <GlassSelect
                            value={draft.unit.projType || 'laser'}
                            options={projTypeOptions}
                            onChange={(val) => {
                              const patch: Partial<SPUnitConfig> = {
                                projType: val,
                                canFire: val !== 'none',
                              };
                              if (val === 'cryo') {
                                if (draft.unit.cryoRadius <= 0) patch.cryoRadius = 85;
                                if (draft.unit.cryoDurationSeconds <= 0) patch.cryoDurationSeconds = 6;
                                if (draft.unit.cryoSlowFactor <= 0) patch.cryoSlowFactor = 0.45;
                              }
                              patchDraft(u, patch);
                            }}
                            accent="cyan"
                            size="sm"
                            className="w-32"
                          />
                        </div>
                      )}

                      {draft.unit.canFire && draft.unit.projType === 'cryo' && (
                        <>
                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-cyan-300">Cryo Rad</span>
                            <input
                              type="number"
                              min="10"
                              max="400"
                              step="5"
                              value={draft.unit.cryoRadius}
                              onChange={(e) =>
                                patchDraft(u, {
                                  cryoRadius: Math.max(10, Number(e.target.value) || 10),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-cyan-300">Cryo Dur (s)</span>
                            <input
                              type="number"
                              min="0.5"
                              max="30"
                              step="0.5"
                              value={draft.unit.cryoDurationSeconds}
                              onChange={(e) =>
                                patchDraft(u, {
                                  cryoDurationSeconds: Math.max(0.5, Number(e.target.value) || 0.5),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>

                          <label className="flex flex-col gap-0.5">
                            <span className="font-mono uppercase text-cyan-300">Slow Factor</span>
                            <input
                              type="number"
                              min="0.1"
                              max="0.95"
                              step="0.05"
                              value={draft.unit.cryoSlowFactor}
                              onChange={(e) =>
                                patchDraft(u, {
                                  cryoSlowFactor: Math.min(
                                    0.95,
                                    Math.max(0.1, Number(e.target.value) || 0.45)
                                  ),
                                })
                              }
                              className={`${numCls} w-16`}
                            />
                          </label>
                        </>
                      )}
                    </div>

                    <div className="flex flex-wrap items-center justify-between gap-2 text-[9px] font-mono text-slate-500 pt-1 border-t border-white/[0.05]">
                      <span>{aiMeta?.summary || 'Space Pirates autonomous AI profile'}</span>
                      <span>
                        {draft.unit.weightClass}W · {draft.unit.shieldBase}/{draft.unit.hullBase} HP
                        · Spd {draft.unit.speed}
                      </span>
                    </div>
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};
