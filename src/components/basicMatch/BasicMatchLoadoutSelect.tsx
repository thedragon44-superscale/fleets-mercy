// src/components/basicMatch/BasicMatchLoadoutSelect.tsx
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { API_BASE_URL } from '../../config';
import { useUnitTemplates } from '../../hooks/useUnitTemplates';
import { SPRITE_MANIFEST, UNIT_ASSET_FILENAMES } from '../../renderer/spriteRegistry';
import { MenuHeader } from '../common/MenuHeader';
import { MenuSpaceBackdrop } from '../common/MenuSpaceBackdrop';
import {
  IconArrowRight,
  IconCheck,
  IconHangar,
  IconLayers,
  IconRefresh,
} from '../common/TacticalIcons';

export interface SelectedBasicMatchLoadout {
  loadoutIndex: number;
  name: string;
  totalWeight: number;
  shipCount: number;
  isEmptyFallback: boolean;
}

interface RawLoadoutRecord {
  id: number;
  playerId: number;
  loadoutIndex: number;
  name: string;
  fleetComposition: Record<string, number> | string;
  squad1: string[] | string;
  squad2: string[] | string;
  squad3: string[] | string;
  squad4: string[] | string;
}

interface ParsedLoadoutCard {
  id: number;
  loadoutIndex: number;
  name: string;
  composition: Record<string, number>;
  squadCounts: [number, number, number, number];
  totalWeight: number;
  shipCount: number;
  entries: Array<{ unitClass: string; count: number; weight: number; sprite: string }>;
}

export interface BasicMatchLoadoutSelectProps {
  playerId: number;
  initialLoadoutIndex: number;
  onBack: () => void;
  onOpenGarage: () => void;
  onProceedToMapSelect: (selected: SelectedBasicMatchLoadout) => void;
}

function parseJsonSafe<T>(val: T | string | null | undefined, fallback: T): T {
  if (val === null || val === undefined) return fallback;
  if (typeof val === 'string') {
    try {
      return (JSON.parse(val) as T) ?? fallback;
    } catch {
      return fallback;
    }
  }
  return val;
}

function formatUnitName(unitClass: string): string {
  return unitClass
    .split('_')
    .map((w) => (w ? w.charAt(0).toUpperCase() + w.slice(1) : ''))
    .join(' ');
}

function resolveUnitSprite(unitClass: string): string {
  const filename = UNIT_ASSET_FILENAMES[unitClass] || 'viper.png';
  return SPRITE_MANIFEST[filename]?.url || SPRITE_MANIFEST['viper.png'].url;
}

export const BasicMatchLoadoutSelect: React.FC<BasicMatchLoadoutSelectProps> = ({
  playerId,
  initialLoadoutIndex,
  onBack,
  onOpenGarage,
  onProceedToMapSelect,
}) => {
  const { templates } = useUnitTemplates();
  const [rawLoadouts, setRawLoadouts] = useState<RawLoadoutRecord[]>([]);
  const [selectedSlot, setSelectedSlot] = useState<number>(initialLoadoutIndex || 1);
  const [loading, setLoading] = useState<boolean>(true);
  const [errorMsg, setErrorMsg] = useState<string>('');

  const loadLoadouts = useCallback(() => {
    setLoading(true);
    setErrorMsg('');
    fetch(`${API_BASE_URL}/api/loadouts?playerId=${playerId}`)
      .then((res) => {
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        return res.json();
      })
      .then((data) => {
        const list: RawLoadoutRecord[] = Array.isArray(data) ? data : [];
        setRawLoadouts(list);
        if (list.length > 0) {
          setSelectedSlot((prev) =>
            list.some((l) => l.loadoutIndex === prev) ? prev : list[0].loadoutIndex
          );
        } else {
          setSelectedSlot(1);
        }
      })
      .catch(() => {
        setRawLoadouts([]);
        setErrorMsg('Unable to fetch saved Garage loadouts from PostgreSQL.');
      })
      .finally(() => setLoading(false));
  }, [playerId]);

  useEffect(() => {
    loadLoadouts();
  }, [loadLoadouts]);

  const loadoutCards = useMemo<ParsedLoadoutCard[]>(() => {
    return rawLoadouts
      .map((raw) => {
        const comp = parseJsonSafe<Record<string, number>>(raw.fleetComposition, {});
        const s1 = parseJsonSafe<string[]>(raw.squad1, []);
        const s2 = parseJsonSafe<string[]>(raw.squad2, []);
        const s3 = parseJsonSafe<string[]>(raw.squad3, []);
        const s4 = parseJsonSafe<string[]>(raw.squad4, []);

        let totalWeight = 0;
        let shipCount = 0;
        const entries: ParsedLoadoutCard['entries'] = [];

        for (const [unitClass, rawCount] of Object.entries(comp)) {
          const count = Number(rawCount) || 0;
          if (count <= 0) continue;
          const weight = templates[unitClass]?.weightClass ?? 1;
          totalWeight += weight * count;
          shipCount += count;
          entries.push({
            unitClass,
            count,
            weight,
            sprite: resolveUnitSprite(unitClass),
          });
        }

        entries.sort((a, b) => b.weight - a.weight || b.count - a.count);

        return {
          id: raw.id,
          loadoutIndex: raw.loadoutIndex,
          name: raw.name?.trim() || `Loadout 0${raw.loadoutIndex}`,
          composition: comp,
          squadCounts: [s1.length, s2.length, s3.length, s4.length] as [number, number, number, number],
          totalWeight,
          shipCount,
          entries,
        };
      })
      .sort((a, b) => a.loadoutIndex - b.loadoutIndex);
  }, [rawLoadouts, templates]);

  const selectedCard = useMemo(
    () => loadoutCards.find((c) => c.loadoutIndex === selectedSlot) || null,
    [loadoutCards, selectedSlot]
  );

  const handleContinue = () => {
    if (selectedCard && selectedCard.shipCount > 0) {
      onProceedToMapSelect({
        loadoutIndex: selectedCard.loadoutIndex,
        name: selectedCard.name,
        totalWeight: selectedCard.totalWeight,
        shipCount: selectedCard.shipCount,
        isEmptyFallback: false,
      });
    } else {
      onProceedToMapSelect({
        loadoutIndex: selectedSlot || 1,
        name: 'Auto 100W Preset',
        totalWeight: 100,
        shipCount: 0,
        isEmptyFallback: true,
      });
    }
  };

  return (
    <div className="fixed inset-0 w-screen h-screen bg-[#050811] text-slate-100 flex flex-col overflow-hidden select-none">
      <MenuSpaceBackdrop accentTint="cyan" />

      <MenuHeader
        title="100W Basic Match"
        subtitle="Step 1 of 2 · Select Saved Garage Fleet Loadout"
        accent="cyan"
        icon={<IconLayers size={18} />}
        backLabel="Command Bridge"
        onBack={onBack}
        rightSlot={
          <>
            <button
              type="button"
              onClick={loadLoadouts}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-white/[0.04] hover:bg-white/[0.09] border border-white/[0.1] text-slate-300 hover:text-white text-xs font-semibold cursor-pointer transition"
            >
              <IconRefresh size={13} className={loading ? 'animate-spin' : ''} />
              <span>Refresh</span>
            </button>
            <button
              type="button"
              onClick={onOpenGarage}
              className="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-amber-500/14 hover:bg-amber-500/24 border border-amber-400/40 text-amber-300 text-xs font-semibold cursor-pointer transition"
            >
              <IconHangar size={14} />
              <span>Open Garage</span>
            </button>
          </>
        }
      />

      {/* Main Content */}
      <div className="relative z-10 flex-1 flex items-center justify-center p-6 overflow-hidden">
        <div className="w-full max-w-5xl glass-panel-elevated tactical-corners rounded-2xl p-6 sm:p-7 flex flex-col justify-between max-h-[84vh] animate-menu-in">
          <div className="min-h-0 flex flex-col">
            <div className="flex flex-wrap items-end justify-between gap-2 mb-5">
              <div>
                <div className="text-[10px] font-mono uppercase tracking-[0.18em] text-cyan-300 mb-1">
                  Fleet Deployment Manifest
                </div>
                <h2 className="font-display text-2xl font-bold uppercase tracking-[0.08em] text-white leading-none">
                  Choose Fleet Loadout
                </h2>
                <p className="text-xs text-slate-400 mt-1.5">
                  Select a saved Garage fleet roster from PostgreSQL to command against an enemy
                  100W AI battlegroup.
                </p>
              </div>
              <span className="px-2.5 py-1 rounded-lg glass-recessed text-[11px] font-mono text-slate-300">
                {loadoutCards.length} Saved Loadout{loadoutCards.length === 1 ? '' : 's'}
              </span>
            </div>

            {errorMsg && (
              <div className="mb-4 px-3.5 py-2 rounded-xl bg-rose-500/12 border border-rose-400/35 text-xs font-mono text-rose-300">
                {errorMsg}
              </div>
            )}

            {loading ? (
              <div className="py-16 text-center text-xs font-mono text-slate-400">
                Loading saved fleet loadouts from PostgreSQL...
              </div>
            ) : loadoutCards.length === 0 ? (
              <div className="py-12 px-6 rounded-xl glass-recessed border border-dashed border-white/15 text-center flex flex-col items-center gap-3">
                <div className="w-12 h-12 rounded-xl bg-cyan-500/12 border border-cyan-400/35 text-cyan-300 flex items-center justify-center">
                  <IconHangar size={22} />
                </div>
                <div className="font-display text-lg font-bold uppercase tracking-wider text-cyan-300">
                  No Saved Garage Loadouts
                </div>
                <p className="text-xs text-slate-400 max-w-md leading-relaxed">
                  You can build and save custom 100W fleet loadouts in the{' '}
                  <span className="text-amber-300 font-semibold">Fleet Garage</span>, or proceed
                  now to deploy with an automatically assigned 100W AI preset fleet.
                </p>
                <button
                  type="button"
                  onClick={onOpenGarage}
                  className="mt-2 inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-amber-500/15 hover:bg-amber-500/25 border border-amber-400/45 text-amber-200 font-display text-sm font-bold uppercase tracking-[0.12em] cursor-pointer transition"
                >
                  <IconHangar size={15} />
                  <span>Build Loadout in Garage</span>
                </button>
              </div>
            ) : (
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 overflow-y-auto menu-scroll pr-1 pb-2 max-h-[50vh]">
                {loadoutCards.map((card) => {
                  const isSelected = selectedSlot === card.loadoutIndex;
                  const isEmpty = card.shipCount === 0;
                  const activeSquads = card.squadCounts.filter((n) => n > 0).length;

                  return (
                    <button
                      key={card.loadoutIndex}
                      type="button"
                      onClick={() => setSelectedSlot(card.loadoutIndex)}
                      className={`group text-left p-4 rounded-xl border cursor-pointer transition-all flex flex-col justify-between min-h-[196px] ${
                        isSelected
                          ? 'bg-cyan-500/[0.11] border-cyan-400/80 shadow-[0_0_28px_rgba(34,211,238,0.18)]'
                          : 'bg-[#080d1a]/75 border-white/[0.08] hover:border-white/25 hover:bg-[#0c1427]/85'
                      }`}
                    >
                      <div>
                        <div className="flex items-center justify-between text-[10px] font-mono mb-2">
                          <span className="px-2 py-0.5 rounded font-bold bg-cyan-500/15 text-cyan-300 border border-cyan-400/30">
                            SLOT 0{card.loadoutIndex}
                          </span>
                          <span
                            className={`font-bold tabular-nums ${
                              isEmpty
                                ? 'text-amber-400'
                                : card.totalWeight > 100
                                ? 'text-rose-400'
                                : 'text-emerald-300'
                            }`}
                          >
                            {isEmpty ? '0W · EMPTY' : `${card.totalWeight} / 100W`}
                          </span>
                        </div>

                        <div className="font-display text-lg font-bold uppercase tracking-wide text-white truncate">
                          {card.name}
                        </div>

                        <div className="text-[11px] font-mono text-slate-400 mt-0.5">
                          {isEmpty
                            ? 'Uses Auto 100W Preset fallback'
                            : `${card.shipCount} Ship${card.shipCount === 1 ? '' : 's'} · ${activeSquads} Squad${activeSquads === 1 ? '' : 's'} Configured`}
                        </div>

                        {/* Visual Ship Roster Chips */}
                        {!isEmpty && (
                          <div className="mt-3 flex flex-wrap gap-1.5">
                            {card.entries.slice(0, 6).map((entry) => (
                              <span
                                key={entry.unitClass}
                                title={`${formatUnitName(entry.unitClass)} (${entry.weight}W × ${entry.count})`}
                                className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md glass-recessed border border-white/[0.07] text-[10px] font-mono text-slate-200"
                              >
                                <img
                                  src={entry.sprite}
                                  alt={entry.unitClass}
                                  className="w-4 h-4 object-contain"
                                />
                                <span>×{entry.count}</span>
                              </span>
                            ))}
                            {card.entries.length > 6 && (
                              <span className="px-1.5 py-0.5 rounded-md glass-recessed text-[10px] font-mono text-slate-400">
                                +{card.entries.length - 6} more
                              </span>
                            )}
                          </div>
                        )}
                      </div>

                      <div className="mt-3 pt-2.5 border-t border-white/[0.07] flex items-center justify-between text-[11px] font-mono text-slate-400">
                        <div className="flex items-center gap-1.5">
                          {card.squadCounts.map((cnt, idx) => (
                            <span
                              key={idx}
                              className={`px-1.5 py-0.5 rounded text-[9px] ${
                                cnt > 0
                                  ? 'bg-white/[0.07] text-slate-200'
                                  : 'bg-white/[0.02] text-slate-600'
                              }`}
                            >
                              S{idx + 1}:{cnt}
                            </span>
                          ))}
                        </div>
                        {isSelected && (
                          <span className="inline-flex items-center gap-1 font-bold text-cyan-300">
                            <IconCheck size={12} />
                            SELECTED
                          </span>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          {/* Footer Action */}
          <div className="pt-4 mt-5 border-t border-white/[0.08] flex flex-wrap items-center justify-between gap-3">
            <div className="text-xs font-mono text-slate-400 flex items-center gap-2">
              <span
                className={`w-2 h-2 rounded-full ${
                  selectedCard && selectedCard.shipCount > 0
                    ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.8)]'
                    : 'bg-amber-400'
                }`}
              />
              {selectedCard && selectedCard.shipCount > 0 ? (
                <span>
                  READY:{' '}
                  <strong className="text-emerald-300">
                    {selectedCard.name} (Slot 0{selectedCard.loadoutIndex} · {selectedCard.totalWeight}W)
                  </strong>
                </span>
              ) : (
                <span className="text-amber-300 font-semibold">
                  FALLBACK: AUTO 100W PRESET FLEET
                </span>
              )}
            </div>

            <button
              type="button"
              disabled={loading}
              onClick={handleContinue}
              className="inline-flex items-center gap-2 px-7 py-3 rounded-xl font-display text-sm font-bold uppercase tracking-[0.14em] transition-all shadow-lg cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed active:scale-[0.99] bg-gradient-to-r from-emerald-400 to-cyan-400 hover:from-emerald-300 hover:to-cyan-300 text-slate-950 shadow-cyan-500/25"
            >
              <span>Proceed to Map Selection</span>
              <IconArrowRight size={15} />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};
