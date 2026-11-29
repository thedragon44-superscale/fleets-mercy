// src/components/casino/admin/SpacePiratesSquadsEditor.tsx
// Compact accordion editor for Space Pirates House Squad formations (sp_house_squads).
import React, { useMemo, useState } from 'react';
import {
  SPHouseSquad,
  SPHouseSquadEscort,
  SPHouseSquadTriggerType,
  SPUnitConfig,
  adminDeleteSPSquad,
  adminSaveSPSquad,
} from '../../../services/clusterService';
import { GlassSelect, GlassSelectOption } from '../../common/GlassSelect';
import { IconChevronDown, IconPlus, IconTrash } from '../../common/TacticalIcons';
import { formatUnitClassName } from '../spacePirates/SpacePiratesRulesModal';

export interface SpacePiratesSquadsEditorProps {
  adminPlayerId: number;
  rulesetId: number;
  squads: SPHouseSquad[];
  units: Record<string, SPUnitConfig>;
  onConfigChanged: () => Promise<void>;
}

const TRIGGER_OPTIONS: GlassSelectOption[] = [
  { value: 'harvester_convoy', label: 'Harvester Convoy', dotColor: '#34d399' },
  { value: 'boss_event', label: 'Boss Event', dotColor: '#fbbf24' },
  { value: 'patrol_wave', label: 'Patrol Wave', dotColor: '#fb7185' },
];

const TRIGGER_BADGE: Record<SPHouseSquadTriggerType, { label: string; cls: string }> = {
  harvester_convoy: {
    label: 'Convoy',
    cls: 'bg-emerald-500/12 border-emerald-400/35 text-emerald-300',
  },
  boss_event: {
    label: 'Boss',
    cls: 'bg-amber-500/15 border-amber-400/45 text-amber-300',
  },
  patrol_wave: {
    label: 'Patrol',
    cls: 'bg-rose-500/12 border-rose-400/35 text-rose-300',
  },
};

function leadRoleForTrigger(
  trigger: SPHouseSquadTriggerType
): 'house_harvester' | 'house_escort' | 'house_boss' {
  if (trigger === 'harvester_convoy') return 'house_harvester';
  if (trigger === 'boss_event') return 'house_boss';
  return 'house_escort';
}

export const SpacePiratesSquadsEditor: React.FC<SpacePiratesSquadsEditorProps> = ({
  adminPlayerId,
  rulesetId,
  squads,
  units,
  onConfigChanged,
}) => {
  const [newName, setNewName] = useState<string>('');
  const [newTrigger, setNewTrigger] = useState<SPHouseSquadTriggerType>('patrol_wave');
  const [newLeadClass, setNewLeadClass] = useState<string>('');
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [drafts, setDrafts] = useState<Record<number, SPHouseSquad>>({});
  const [busyId, setBusyId] = useState<number | 'add' | null>(null);
  const [statusMsg, setStatusMsg] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const unitsByRole = useMemo(() => {
    const all = Object.values(units);
    return {
      house_harvester: all.filter((u) => u.factionRole === 'house_harvester'),
      house_escort: all.filter((u) => u.factionRole === 'house_escort'),
      house_boss: all.filter((u) => u.factionRole === 'house_boss'),
    };
  }, [units]);

  const leadOptionsFor = (trigger: SPHouseSquadTriggerType): GlassSelectOption[] => {
    const role = leadRoleForTrigger(trigger);
    return unitsByRole[role].map((u) => ({
      value: u.unitClass,
      label: formatUnitClassName(u.unitClass),
      badge: u.isEnabled ? `${u.weightClass}W` : 'Paused',
    }));
  };

  const escortOptions = useMemo<GlassSelectOption[]>(
    () =>
      unitsByRole.house_escort.map((u) => ({
        value: u.unitClass,
        label: formatUnitClassName(u.unitClass),
        badge: u.isEnabled ? `${u.weightClass}W` : 'Paused',
      })),
    [unitsByRole.house_escort]
  );

  const newLeadOptions = leadOptionsFor(newTrigger);
  const effectiveNewLead = newLeadOptions.some((o) => o.value === newLeadClass)
    ? newLeadClass
    : newLeadOptions[0]?.value || '';

  const getDraft = (sq: SPHouseSquad): SPHouseSquad => drafts[sq.squadId] || sq;

  const patchDraft = (sq: SPHouseSquad, patch: Partial<SPHouseSquad>) => {
    const cur = getDraft(sq);
    setDrafts((prev) => ({
      ...prev,
      [sq.squadId]: { ...cur, ...patch },
    }));
    setStatusMsg(null);
  };

  const handleAddSquad = async () => {
    if (!effectiveNewLead) return;
    const trimmedName =
      newName.trim() ||
      `${formatUnitClassName(effectiveNewLead)} ${
        newTrigger === 'boss_event' ? 'Armada' : newTrigger === 'patrol_wave' ? 'Patrol' : 'Convoy'
      }`;
    const defaultEscort = escortOptions[0]?.value;

    setBusyId('add');
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      const res = await adminSaveSPSquad(adminPlayerId, {
        squadId: 0,
        rulesetId: rulesetId || 1,
        name: trimmedName,
        triggerType: newTrigger,
        leadUnitClass: effectiveNewLead,
        leadFactionRole: leadRoleForTrigger(newTrigger),
        escorts: defaultEscort ? [{ unit_class: defaultEscort, count: 1 }] : [],
        spawnWeight: 10,
        maxConcurrent: newTrigger === 'boss_event' ? 1 : 2,
        spawnIntervalSec: 0,
      });
      setNewName('');
      await onConfigChanged();
      if (res.squadId) setExpandedId(res.squadId);
      setStatusMsg(`Added squad "${trimmedName}" (applies to new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to create house squad');
    } finally {
      setBusyId(null);
    }
  };

  const handleSaveSquad = async (sq: SPHouseSquad) => {
    const cur = getDraft(sq);
    setBusyId(sq.squadId);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      await adminSaveSPSquad(adminPlayerId, cur);
      setDrafts((prev) => {
        const copy = { ...prev };
        delete copy[sq.squadId];
        return copy;
      });
      await onConfigChanged();
      setStatusMsg(`Saved "${cur.name}" (applies to new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to save squad');
    } finally {
      setBusyId(null);
    }
  };

  const handleDeleteSquad = async (squadId: number, e: React.MouseEvent) => {
    e.stopPropagation();
    setBusyId(squadId);
    setErrorMsg(null);
    setStatusMsg(null);
    try {
      await adminDeleteSPSquad(adminPlayerId, squadId);
      setExpandedId((prev) => (prev === squadId ? null : prev));
      await onConfigChanged();
      setStatusMsg(`Removed squad #${squadId} (applies to new rooms).`);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Failed to remove squad');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="flex flex-col gap-2">
      {/* Add Squad Toolbar */}
      <div className="shrink-0 px-3 py-2 bg-white/[0.02] border-b border-white/[0.08] flex flex-wrap items-center gap-2">
        <input
          type="text"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="New squad name..."
          className="h-7 px-2.5 rounded-lg bg-[#040814]/90 border border-white/10 focus:border-amber-400/60 focus:outline-none text-xs text-slate-100 w-40 sm:w-44"
        />

        <GlassSelect
          value={newTrigger}
          options={TRIGGER_OPTIONS}
          onChange={(v) => setNewTrigger(v as SPHouseSquadTriggerType)}
          accent="amber"
          size="sm"
          className="w-36"
        />

        <GlassSelect
          value={effectiveNewLead}
          options={newLeadOptions}
          onChange={setNewLeadClass}
          placeholder="Lead unit..."
          accent="amber"
          size="sm"
          className="w-40"
        />

        <button
          type="button"
          disabled={!effectiveNewLead || busyId === 'add'}
          onClick={handleAddSquad}
          className="inline-flex items-center gap-1 h-7 px-2.5 rounded-lg bg-gradient-to-r from-amber-400 to-orange-400 hover:from-amber-300 hover:to-orange-300 disabled:opacity-40 text-slate-950 font-display text-xs font-bold uppercase tracking-[0.08em] cursor-pointer transition shrink-0"
        >
          <IconPlus size={12} />
          <span>{busyId === 'add' ? 'Adding...' : 'Add Squad'}</span>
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

      {/* Compact Accordion Squad List */}
      <div className="max-h-[360px] overflow-y-auto casino-scroll casino-scroll-panel p-2 flex flex-col gap-1">
        {squads.length === 0 ? (
          <div className="py-8 text-center text-xs font-mono text-slate-500">
            No house squads configured yet. Add a Harvester Convoy, Boss Armada, or Patrol Wave above.
          </div>
        ) : (
          squads.map((sq) => {
            const isExpanded = expandedId === sq.squadId;
            const isBusy = busyId === sq.squadId;
            const cur = getDraft(sq);
            const isDirty = Boolean(drafts[sq.squadId]);
            const badge = TRIGGER_BADGE[sq.triggerType];
            const leadOpts = leadOptionsFor(cur.triggerType);

            return (
              <div
                key={sq.squadId}
                className={`rounded-lg border transition ${
                  isExpanded
                    ? 'bg-white/[0.045] border-amber-400/40'
                    : 'bg-white/[0.02] border-white/[0.07] hover:border-white/[0.15]'
                }`}
              >
                <div
                  role="button"
                  tabIndex={0}
                  onClick={() => setExpandedId(isExpanded ? null : sq.squadId)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      setExpandedId(isExpanded ? null : sq.squadId);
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
                    <span className="font-semibold text-xs text-slate-100 truncate">
                      {sq.name}
                    </span>
                    <span
                      className={`px-1.5 py-0.25 rounded border text-[9px] font-mono font-bold uppercase shrink-0 ${badge.cls}`}
                    >
                      {badge.label}
                    </span>
                    <span className="hidden md:inline text-[10px] font-mono text-slate-400 truncate">
                      {formatUnitClassName(sq.leadUnitClass)}
                      {sq.escorts.length > 0
                        ? ` + ${sq.escorts
                            .map((e) => `${e.count}× ${formatUnitClassName(e.unit_class)}`)
                            .join(', ')}`
                        : ' (solo)'}
                    </span>
                    {isDirty && (
                      <span className="px-1 py-0.25 rounded bg-amber-500/15 border border-amber-400/40 text-amber-300 text-[8px] font-mono uppercase shrink-0">
                        Unsaved
                      </span>
                    )}
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    <span className="hidden sm:inline text-[10px] font-mono text-slate-400">
                      Wt:<strong className="text-amber-300">{sq.spawnWeight}</strong> · Max:
                      <strong className="text-slate-200">{sq.maxConcurrent}</strong>
                    </span>
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={(e) => handleDeleteSquad(sq.squadId, e)}
                      title="Remove squad"
                      aria-label="Remove squad"
                      className="p-1 rounded-md bg-rose-500/10 hover:bg-rose-500/24 border border-rose-400/30 text-rose-300 cursor-pointer transition"
                    >
                      <IconTrash size={11} />
                    </button>
                  </div>
                </div>

                {isExpanded && (
                  <div className="px-2.5 pb-2.5 pt-2 border-t border-white/[0.07] bg-[#040814]/55 rounded-b-lg flex flex-col gap-2">
                    <div className="flex flex-wrap items-end gap-1.5 text-[9px]">
                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Squad Name</span>
                        <input
                          type="text"
                          value={cur.name}
                          onChange={(e) => patchDraft(sq, { name: e.target.value })}
                          className="w-40 h-7 px-2 rounded-md bg-[#040814]/90 border border-white/10 focus:border-amber-400/60 focus:outline-none text-slate-100 font-mono text-[11px]"
                        />
                      </label>

                      <div className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Trigger</span>
                        <GlassSelect
                          value={cur.triggerType}
                          options={TRIGGER_OPTIONS}
                          onChange={(val) => {
                            const nextTrigger = val as SPHouseSquadTriggerType;
                            const nextRole = leadRoleForTrigger(nextTrigger);
                            const nextLeads = leadOptionsFor(nextTrigger);
                            patchDraft(sq, {
                              triggerType: nextTrigger,
                              leadFactionRole: nextRole,
                              leadUnitClass: nextLeads[0]?.value || cur.leadUnitClass,
                            });
                          }}
                          size="sm"
                          className="w-36"
                        />
                      </div>

                      <div className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Lead Unit</span>
                        <GlassSelect
                          value={cur.leadUnitClass}
                          options={leadOpts}
                          onChange={(val) => patchDraft(sq, { leadUnitClass: val })}
                          size="sm"
                          className="w-40"
                        />
                      </div>

                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Weight</span>
                        <input
                          type="number"
                          min="1"
                          max="500"
                          value={cur.spawnWeight}
                          onChange={(e) =>
                            patchDraft(sq, { spawnWeight: Math.max(1, Number(e.target.value) || 1) })
                          }
                          className="w-14 h-7 px-1.5 rounded-md bg-[#040814]/90 border border-white/10 text-amber-300 font-mono font-bold text-[11px]"
                        />
                      </label>

                      <label className="flex flex-col gap-0.5">
                        <span className="font-mono uppercase text-slate-400">Max</span>
                        <input
                          type="number"
                          min="1"
                          max="20"
                          value={cur.maxConcurrent}
                          onChange={(e) =>
                            patchDraft(sq, {
                              maxConcurrent: Math.max(1, Number(e.target.value) || 1),
                            })
                          }
                          className="w-14 h-7 px-1.5 rounded-md bg-[#040814]/90 border border-white/10 text-slate-100 font-mono text-[11px]"
                        />
                      </label>

                      {cur.triggerType === 'patrol_wave' && (
                        <label className="flex flex-col gap-0.5" title="0 = ruleset patrol interval">
                          <span className="font-mono uppercase text-slate-400">Int (s)</span>
                          <input
                            type="number"
                            step="0.5"
                            min="0"
                            value={cur.spawnIntervalSec}
                            onChange={(e) =>
                              patchDraft(sq, {
                                spawnIntervalSec: Math.max(0, Number(e.target.value) || 0),
                              })
                            }
                            className="w-16 h-7 px-1.5 rounded-md bg-[#040814]/90 border border-white/10 text-slate-100 font-mono text-[11px]"
                          />
                        </label>
                      )}

                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => handleSaveSquad(sq)}
                        className={`h-7 px-3 rounded-md text-[10px] font-display font-bold uppercase tracking-wider cursor-pointer transition ml-auto ${
                          isDirty
                            ? 'bg-amber-400 hover:bg-amber-300 text-slate-950'
                            : 'bg-white/[0.08] hover:bg-white/[0.14] border border-white/10 text-slate-200'
                        }`}
                      >
                        {isBusy ? '...' : isDirty ? 'Save*' : 'Save'}
                      </button>
                    </div>

                    {/* Escort Composition Builder */}
                    <div className="flex flex-wrap items-center gap-1.5 pt-1.5 border-t border-white/[0.06]">
                      <span className="text-[9px] font-mono uppercase tracking-wider text-rose-300 mr-1">
                        Escorts:
                      </span>
                      {cur.escorts.map((esc, idx) => (
                        <div
                          key={`${idx}-${esc.unit_class}`}
                          className="flex items-center gap-1 p-0.5 px-1 rounded-md bg-white/[0.03] border border-white/[0.08]"
                        >
                          <GlassSelect
                            value={esc.unit_class}
                            options={escortOptions}
                            onChange={(val) => {
                              const next = cur.escorts.map((item, i) =>
                                i === idx ? { ...item, unit_class: val } : item
                              );
                              patchDraft(sq, { escorts: next });
                            }}
                            size="sm"
                            className="w-32"
                          />
                          <span className="text-[10px] font-mono text-slate-400">×</span>
                          <input
                            type="number"
                            min="1"
                            max="12"
                            value={esc.count}
                            onChange={(e) => {
                              const cnt = Math.max(1, Math.min(12, Number(e.target.value) || 1));
                              const next = cur.escorts.map((item, i) =>
                                i === idx ? { ...item, count: cnt } : item
                              );
                              patchDraft(sq, { escorts: next });
                            }}
                            className="w-11 h-6 px-1 rounded bg-[#040814] border border-white/10 text-slate-100 font-mono text-[11px] text-center"
                          />
                          <button
                            type="button"
                            onClick={() => {
                              const next = cur.escorts.filter((_, i) => i !== idx);
                              patchDraft(sq, { escorts: next });
                            }}
                            className="p-1 rounded text-rose-300 hover:bg-rose-500/20 cursor-pointer"
                            title="Remove escort group"
                          >
                            <IconTrash size={10} />
                          </button>
                        </div>
                      ))}

                      <button
                        type="button"
                        disabled={escortOptions.length === 0}
                        onClick={() => {
                          const next: SPHouseSquadEscort[] = [
                            ...cur.escorts,
                            { unit_class: escortOptions[0].value, count: 1 },
                          ];
                          patchDraft(sq, { escorts: next });
                        }}
                        className="inline-flex items-center gap-1 h-6 px-2 rounded bg-rose-500/12 hover:bg-rose-500/24 border border-rose-400/35 text-rose-200 text-[10px] font-mono font-bold cursor-pointer transition"
                      >
                        <IconPlus size={10} />
                        <span>Escort</span>
                      </button>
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
