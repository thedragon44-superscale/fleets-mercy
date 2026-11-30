// src/components/spacePiratesArena/ArenaGarageView.tsx
import React, { useEffect, useMemo, useState } from 'react';
import {
  SPABattalionComp,
  SPABattalionStance,
  SPAConfigSnapshot,
  SPAPlayerLoadout,
  SPASquadComp,
  SPASquadDoctrine,
  SPASquadFormation,
  SPAUnitConfig,
  computeSPABattalionCost,
  computeSPASquadCost,
  saveSPALoadout,
} from '../../services/spaService';

export interface ArenaGarageViewProps {
  config: SPAConfigSnapshot;
  loadouts: SPAPlayerLoadout[];
  starterDefault: SPAPlayerLoadout;
  initialSlot?: number;
  onSaved: (saved: SPAPlayerLoadout) => void;
  onBack: () => void;
}

const FORMATIONS: SPASquadFormation[] = ['wedge', 'line', 'flank', 'guard'];
const DOCTRINES: SPASquadDoctrine[] = [
  'skirmish_seek',
  'raid_harvesters',
  'escort_harvesters',
  'assault_base',
];
const STANCES: SPABattalionStance[] = ['vanguard', 'siege', 'defensive'];

export const ArenaGarageView: React.FC<ArenaGarageViewProps> = ({
  config,
  loadouts,
  starterDefault,
  initialSlot = 1,
  onSaved,
  onBack,
}) => {
  const [slotIndex, setSlotIndex] = useState<number>(Math.max(1, Math.min(5, initialSlot)));
  const [name, setName] = useState<string>('');
  const [individualUnits, setIndividualUnits] = useState<string[]>([]);
  const [squads, setSquads] = useState<SPASquadComp[]>([]);
  const [battalions, setBattalions] = useState<SPABattalionComp[]>([]);
  const [saving, setSaving] = useState<boolean>(false);
  const [statusMsg, setStatusMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const deployableUnits = useMemo<SPAUnitConfig[]>(() => {
    return Object.values(config.units)
      .filter((u) => u.isEnabled && !u.isBase)
      .sort((a, b) => a.weightClass - b.weightClass || a.resourceCost - b.resourceCost);
  }, [config.units]);

  const commandUnits = useMemo<SPAUnitConfig[]>(() => {
    const cmds = deployableUnits.filter((u) => u.isCommandShip || u.weightClass >= 4);
    return cmds.length > 0 ? cmds : deployableUnits;
  }, [deployableUnits]);

  // Hydrate editor whenever selected slot changes
  useEffect(() => {
    const existing = loadouts.find((l) => l.slotIndex === slotIndex);
    const src = existing || starterDefault;
    setName(existing ? existing.name : `Arena Loadout ${slotIndex}`);
    setIndividualUnits([...(src.individualUnits || [])]);
    setSquads((src.squads || []).map((s) => ({ ...s, units: [...s.units] })));
    setBattalions((src.battalions || []).map((b) => ({ ...b, units: [...b.units] })));
    setStatusMsg(null);
  }, [slotIndex, loadouts, starterDefault]);

  const hasHarvester = individualUnits.some((cls) => config.units[cls]?.isHarvester);

  const toggleIndividualUnit = (cls: string) => {
    setIndividualUnits((prev) => {
      if (prev.includes(cls)) return prev.filter((c) => c !== cls);
      if (prev.length >= 8) return prev;
      return [...prev, cls];
    });
  };

  const addSquad = () => {
    if (squads.length >= 4) return;
    const defaultUnit =
      deployableUnits.find((u) => !u.isHarvester)?.unitClass || deployableUnits[0]?.unitClass;
    if (!defaultUnit) return;
    setSquads((prev) => [
      ...prev,
      {
        id: prev.length + 1,
        name: `Strike Squad ${prev.length + 1}`,
        formation: 'wedge',
        doctrine: 'skirmish_seek',
        leaderSlot: 0,
        units: [defaultUnit, defaultUnit],
      },
    ]);
  };

  const updateSquad = (idx: number, patch: Partial<SPASquadComp>) => {
    setSquads((prev) => prev.map((s, i) => (i === idx ? { ...s, ...patch } : s)));
  };

  const removeSquad = (idx: number) => {
    setSquads((prev) => prev.filter((_, i) => i !== idx).map((s, i) => ({ ...s, id: i + 1 })));
  };

  const addBattalion = () => {
    if (battalions.length >= 2) return;
    const cmd = commandUnits[0]?.unitClass || 'battalion_command_ship';
    const escort =
      deployableUnits.find((u) => !u.isHarvester)?.unitClass || deployableUnits[0]?.unitClass;
    if (!escort) return;
    setBattalions((prev) => [
      ...prev,
      {
        id: prev.length + 1,
        name: `Battle Group ${prev.length + 1}`,
        stance: 'vanguard',
        commandUnit: cmd,
        units: [escort, escort],
      },
    ]);
  };

  const updateBattalion = (idx: number, patch: Partial<SPABattalionComp>) => {
    setBattalions((prev) => prev.map((b, i) => (i === idx ? { ...b, ...patch } : b)));
  };

  const removeBattalion = (idx: number) => {
    setBattalions((prev) => prev.filter((_, i) => i !== idx).map((b, i) => ({ ...b, id: i + 1 })));
  };

  const handleSave = async () => {
    setStatusMsg(null);
    if (individualUnits.length === 0 || !hasHarvester) {
      setStatusMsg({
        kind: 'err',
        text: 'Select 1–8 Individual Units including at least 1 Harvester.',
      });
      return;
    }
    setSaving(true);
    try {
      const res = await saveSPALoadout({
        slotIndex,
        name: name.trim() || `Arena Loadout ${slotIndex}`,
        individualUnits,
        squads,
        battalions,
      });
      onSaved(res.loadout);
      setStatusMsg({ kind: 'ok', text: `Saved Slot ${slotIndex} to PostgreSQL.` });
    } catch (err) {
      setStatusMsg({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Failed to save loadout',
      });
    } finally {
      setSaving(false);
    }
  };

  const maxMeter = config.ruleset.maxResourceMeter;

  return (
    <div className="fixed inset-0 w-screen h-screen bg-[#050811] text-slate-100 flex flex-col overflow-hidden select-none">
      {/* Header */}
      <header className="shrink-0 px-6 py-3.5 bg-[#070b15]/90 border-b border-white/[0.08] flex items-center justify-between gap-4">
        <div>
          <div className="text-[10px] font-mono uppercase tracking-[0.2em] text-amber-300">
            Space Pirate&apos;s Arena
          </div>
          <h1 className="font-display text-xl font-bold uppercase tracking-[0.12em] text-white">
            Arena Fleet Loadout Garage
          </h1>
        </div>

        <div className="flex items-center gap-2.5">
          {statusMsg && (
            <span
              className={`px-3 py-1 rounded-lg text-xs font-mono border ${
                statusMsg.kind === 'ok'
                  ? 'bg-emerald-500/15 border-emerald-400/40 text-emerald-300'
                  : 'bg-rose-500/15 border-rose-400/40 text-rose-300'
              }`}
            >
              {statusMsg.text}
            </span>
          )}
          <button
            type="button"
            disabled={saving}
            onClick={handleSave}
            className="px-4 py-2 rounded-xl bg-gradient-to-r from-emerald-400 to-cyan-400 hover:brightness-110 disabled:opacity-40 text-slate-950 font-display text-xs font-bold uppercase tracking-[0.12em] cursor-pointer transition"
          >
            {saving ? 'Saving...' : `Save Slot ${slotIndex}`}
          </button>
          <button
            type="button"
            onClick={onBack}
            className="px-4 py-2 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-xs font-semibold uppercase cursor-pointer transition"
          >
            Back to Lobby
          </button>
        </div>
      </header>

      {/* Body */}
      <main className="flex-1 min-h-0 overflow-y-auto p-6">
        <div className="max-w-7xl mx-auto flex flex-col gap-6">
          {/* Slot Selector & Name */}
          <div className="flex flex-wrap items-center justify-between gap-4 p-4 rounded-2xl bg-white/[0.03] border border-white/[0.08]">
            <div className="flex items-center gap-2">
              {[1, 2, 3, 4, 5].map((slot) => {
                const saved = loadouts.find((l) => l.slotIndex === slot);
                const active = slotIndex === slot;
                return (
                  <button
                    key={slot}
                    type="button"
                    onClick={() => setSlotIndex(slot)}
                    className={`px-3.5 py-2 rounded-xl font-mono text-xs font-bold uppercase cursor-pointer border transition ${
                      active
                        ? 'bg-cyan-500/20 border-cyan-400 text-cyan-200'
                        : 'bg-white/[0.03] border-white/10 text-slate-400 hover:text-white'
                    }`}
                  >
                    Slot 0{slot} {saved ? '●' : ''}
                  </button>
                );
              })}
            </div>

            <div className="flex items-center gap-2.5">
              <label className="text-[11px] font-mono uppercase text-slate-400">Loadout Name</label>
              <input
                type="text"
                maxLength={80}
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="px-3 py-1.5 rounded-lg bg-[#040814] border border-white/15 text-sm text-white focus:outline-none focus:border-cyan-400 w-64"
              />
            </div>
          </div>

          {/* Section 1: Individual Units (1..8, >= 1 Harvester) */}
          <section className="p-5 rounded-2xl bg-white/[0.03] border border-white/[0.08]">
            <div className="flex items-center justify-between mb-3">
              <div>
                <h2 className="font-display text-lg font-bold uppercase tracking-wider text-white">
                  1. Individual Units ({individualUnits.length} / 8)
                </h2>
                <p className="text-xs text-slate-400">
                  Bound to hotkeys 1–8. Must include at least one Harvester to refill your{' '}
                  {maxMeter.toLocaleString()} RES victory meter.
                </p>
              </div>
              <span
                className={`px-2.5 py-1 rounded-lg text-[11px] font-mono font-bold uppercase border ${
                  hasHarvester
                    ? 'bg-emerald-500/15 border-emerald-400/40 text-emerald-300'
                    : 'bg-rose-500/15 border-rose-400/40 text-rose-300'
                }`}
              >
                {hasHarvester ? 'Harvester Ready' : 'Harvester Required'}
              </span>
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-2.5">
              {deployableUnits.map((u) => {
                const selected = individualUnits.includes(u.unitClass);
                const slotNum = individualUnits.indexOf(u.unitClass) + 1;
                return (
                  <button
                    key={u.unitClass}
                    type="button"
                    onClick={() => toggleIndividualUnit(u.unitClass)}
                    className={`p-3 rounded-xl border text-left transition cursor-pointer ${
                      selected
                        ? 'bg-cyan-500/15 border-cyan-400/80 shadow-[0_0_16px_rgba(34,211,238,0.16)]'
                        : 'bg-[#070c18]/80 border-white/[0.08] hover:border-white/25'
                    }`}
                  >
                    <div className="flex items-center justify-between text-[10px] font-mono text-slate-400">
                      <span>
                        {u.weightClass}W{u.isHarvester ? ' · HARVESTER' : ''}
                      </span>
                      {selected && (
                        <span className="px-1.5 py-0.25 rounded bg-cyan-400 text-slate-950 font-bold">
                          #{slotNum}
                        </span>
                      )}
                    </div>
                    <div className="font-display text-sm font-bold uppercase text-white mt-1 truncate">
                      {u.displayName}
                    </div>
                    <div className="font-mono text-xs font-bold text-amber-300 mt-0.5">
                      {u.resourceCost} RES
                    </div>
                  </button>
                );
              })}
            </div>
          </section>

          {/* Section 2: Squad Comps (0..4) */}
          <section className="p-5 rounded-2xl bg-white/[0.03] border border-white/[0.08]">
            <div className="flex items-center justify-between mb-3">
              <div>
                <h2 className="font-display text-lg font-bold uppercase tracking-wider text-white">
                  2. Squad Comps ({squads.length} / 4)
                </h2>
                <p className="text-xs text-slate-400">
                  Bound to hotkeys Q–R. Each squad deploys 2–5 ships in formation.
                </p>
              </div>
              <button
                type="button"
                disabled={squads.length >= 4}
                onClick={addSquad}
                className="px-3.5 py-1.5 rounded-lg bg-cyan-500/20 hover:bg-cyan-500/30 disabled:opacity-40 border border-cyan-400/50 text-cyan-200 text-xs font-mono font-bold uppercase cursor-pointer"
              >
                + Add Squad
              </button>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
              {squads.map((sq, idx) => {
                const cost = computeSPASquadCost(
                  sq,
                  config.units,
                  config.ruleset.squadCostMultiplier
                );
                const overCap = cost >= maxMeter;
                return (
                  <div
                    key={idx}
                    className="p-4 rounded-xl bg-[#070c18]/85 border border-white/10 flex flex-col gap-3"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <input
                        type="text"
                        value={sq.name}
                        onChange={(e) => updateSquad(idx, { name: e.target.value })}
                        className="px-2.5 py-1 rounded bg-[#040814] border border-white/15 text-sm font-bold text-white flex-1"
                      />
                      <span
                        className={`font-mono text-xs font-bold px-2 py-1 rounded ${
                          overCap ? 'bg-rose-500/20 text-rose-300' : 'bg-amber-500/15 text-amber-300'
                        }`}
                      >
                        {cost} RES
                      </span>
                      <button
                        type="button"
                        onClick={() => removeSquad(idx)}
                        className="px-2 py-1 rounded bg-rose-500/15 hover:bg-rose-500/30 text-rose-300 text-xs font-mono cursor-pointer"
                      >
                        Remove
                      </button>
                    </div>

                    <div className="grid grid-cols-2 gap-2">
                      <select
                        value={sq.formation}
                        onChange={(e) =>
                          updateSquad(idx, { formation: e.target.value as SPASquadFormation })
                        }
                        className="px-2.5 py-1.5 rounded bg-[#040814] border border-white/15 text-xs font-mono text-slate-200"
                      >
                        {FORMATIONS.map((f) => (
                          <option key={f} value={f}>
                            Formation: {f}
                          </option>
                        ))}
                      </select>
                      <select
                        value={sq.doctrine}
                        onChange={(e) =>
                          updateSquad(idx, { doctrine: e.target.value as SPASquadDoctrine })
                        }
                        className="px-2.5 py-1.5 rounded bg-[#040814] border border-white/15 text-xs font-mono text-slate-200"
                      >
                        {DOCTRINES.map((d) => (
                          <option key={d} value={d}>
                            Doctrine: {d}
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className="flex flex-col gap-1.5">
                      {sq.units.map((cls, uIdx) => (
                        <div key={uIdx} className="flex items-center gap-2">
                          <span className="text-[10px] font-mono text-slate-400 w-12">
                            {uIdx === 0 ? 'LEADER' : `SHIP ${uIdx + 1}`}
                          </span>
                          <select
                            value={cls}
                            onChange={(e) => {
                              const next = [...sq.units];
                              next[uIdx] = e.target.value;
                              updateSquad(idx, { units: next });
                            }}
                            className="flex-1 px-2 py-1 rounded bg-[#040814] border border-white/15 text-xs text-slate-200"
                          >
                            {deployableUnits.map((u) => (
                              <option key={u.unitClass} value={u.unitClass}>
                                {u.displayName} ({u.resourceCost} RES)
                              </option>
                            ))}
                          </select>
                          {sq.units.length > 2 && (
                            <button
                              type="button"
                              onClick={() =>
                                updateSquad(idx, {
                                  units: sq.units.filter((_, j) => j !== uIdx),
                                })
                              }
                              className="px-2 py-1 rounded bg-white/5 hover:bg-rose-500/25 text-slate-400 hover:text-rose-200 text-xs cursor-pointer"
                            >
                              ×
                            </button>
                          )}
                        </div>
                      ))}
                      {sq.units.length < 5 && (
                        <button
                          type="button"
                          onClick={() =>
                            updateSquad(idx, {
                              units: [...sq.units, sq.units[sq.units.length - 1]],
                            })
                          }
                          className="self-start text-[11px] font-mono text-cyan-300 hover:text-cyan-200 cursor-pointer mt-1"
                        >
                          + Add Ship ({sq.units.length}/5)
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </section>

          {/* Section 3: Battalion Comps (0..2) */}
          <section className="p-5 rounded-2xl bg-white/[0.03] border border-white/[0.08]">
            <div className="flex items-center justify-between mb-3">
              <div>
                <h2 className="font-display text-lg font-bold uppercase tracking-wider text-white">
                  3. Battalion Comps ({battalions.length} / 2)
                </h2>
                <p className="text-xs text-slate-400">
                  Bound to hotkeys Z–X. Command Ship + 2–6 escort ships.
                </p>
              </div>
              <button
                type="button"
                disabled={battalions.length >= 2}
                onClick={addBattalion}
                className="px-3.5 py-1.5 rounded-lg bg-amber-500/20 hover:bg-amber-500/30 disabled:opacity-40 border border-amber-400/50 text-amber-200 text-xs font-mono font-bold uppercase cursor-pointer"
              >
                + Add Battalion
              </button>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
              {battalions.map((bt, idx) => {
                const cost = computeSPABattalionCost(
                  bt,
                  config.units,
                  config.ruleset.battalionCostMultiplier
                );
                const overCap = cost >= maxMeter;
                return (
                  <div
                    key={idx}
                    className="p-4 rounded-xl bg-[#070c18]/85 border border-white/10 flex flex-col gap-3"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <input
                        type="text"
                        value={bt.name}
                        onChange={(e) => updateBattalion(idx, { name: e.target.value })}
                        className="px-2.5 py-1 rounded bg-[#040814] border border-white/15 text-sm font-bold text-white flex-1"
                      />
                      <span
                        className={`font-mono text-xs font-bold px-2 py-1 rounded ${
                          overCap ? 'bg-rose-500/20 text-rose-300' : 'bg-amber-500/15 text-amber-300'
                        }`}
                      >
                        {cost} RES
                      </span>
                      <button
                        type="button"
                        onClick={() => removeBattalion(idx)}
                        className="px-2 py-1 rounded bg-rose-500/15 hover:bg-rose-500/30 text-rose-300 text-xs font-mono cursor-pointer"
                      >
                        Remove
                      </button>
                    </div>

                    <div className="grid grid-cols-2 gap-2">
                      <select
                        value={bt.commandUnit}
                        onChange={(e) => updateBattalion(idx, { commandUnit: e.target.value })}
                        className="px-2.5 py-1.5 rounded bg-[#040814] border border-white/15 text-xs font-mono text-amber-200"
                      >
                        {commandUnits.map((u) => (
                          <option key={u.unitClass} value={u.unitClass}>
                            CMD: {u.displayName} ({u.resourceCost} RES)
                          </option>
                        ))}
                      </select>
                      <select
                        value={bt.stance}
                        onChange={(e) =>
                          updateBattalion(idx, { stance: e.target.value as SPABattalionStance })
                        }
                        className="px-2.5 py-1.5 rounded bg-[#040814] border border-white/15 text-xs font-mono text-slate-200"
                      >
                        {STANCES.map((st) => (
                          <option key={st} value={st}>
                            Stance: {st}
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className="flex flex-col gap-1.5">
                      {bt.units.map((cls, uIdx) => (
                        <div key={uIdx} className="flex items-center gap-2">
                          <span className="text-[10px] font-mono text-slate-400 w-16">
                            ESCORT {uIdx + 1}
                          </span>
                          <select
                            value={cls}
                            onChange={(e) => {
                              const next = [...bt.units];
                              next[uIdx] = e.target.value;
                              updateBattalion(idx, { units: next });
                            }}
                            className="flex-1 px-2 py-1 rounded bg-[#040814] border border-white/15 text-xs text-slate-200"
                          >
                            {deployableUnits.map((u) => (
                              <option key={u.unitClass} value={u.unitClass}>
                                {u.displayName} ({u.resourceCost} RES)
                              </option>
                            ))}
                          </select>
                          {bt.units.length > 2 && (
                            <button
                              type="button"
                              onClick={() =>
                                updateBattalion(idx, {
                                  units: bt.units.filter((_, j) => j !== uIdx),
                                })
                              }
                              className="px-2 py-1 rounded bg-white/5 hover:bg-rose-500/25 text-slate-400 hover:text-rose-200 text-xs cursor-pointer"
                            >
                              ×
                            </button>
                          )}
                        </div>
                      ))}
                      {bt.units.length < 6 && (
                        <button
                          type="button"
                          onClick={() =>
                            updateBattalion(idx, {
                              units: [...bt.units, bt.units[bt.units.length - 1]],
                            })
                          }
                          className="self-start text-[11px] font-mono text-amber-300 hover:text-amber-200 cursor-pointer mt-1"
                        >
                          + Add Escort ({bt.units.length}/6)
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        </div>
      </main>
    </div>
  );
};
