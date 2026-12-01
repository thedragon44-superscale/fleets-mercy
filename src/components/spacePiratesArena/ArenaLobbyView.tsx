// src/components/spacePiratesArena/ArenaLobbyView.tsx
import React, { useMemo } from 'react';
import {
  SPAConnectionStatus,
  SPAHudState,
} from '../../hooks/useSpacePiratesArenaSocket';
import {
  AIDifficulty,
  SPASeatSnapshot,
  SeatKind,
} from '../../parsers/spacePiratesArenaCodec';
import { MapDefinition } from '../../services/mapService';
import {
  LoreAISnapshot,
  SPAConfigSnapshot,
  SPAPlayerLoadout,
} from '../../services/spaService';
import { ARENA_SEAT_COLORS } from './ArenaViewport';
import { ArenaDockingCard } from './ArenaDockingCard';
import { GlassSelect, GlassSelectOption } from '../common/GlassSelect';

export interface ArenaLobbyViewProps {
  playerId: number;
  config: SPAConfigSnapshot;
  loadouts: SPAPlayerLoadout[];
  arenaMaps: MapDefinition[];
  loreAI: LoreAISnapshot | null;
  selectedLoadoutSlot: number;
  onSelectLoadoutSlot: (slot: number) => void;
  onLoadoutSaved: (saved: SPAPlayerLoadout) => void;
  roomId: string;
  matchMode: 'pve' | 'pvp';
  status: SPAConnectionStatus;
  hud: SPAHudState;
  mySeat: SPASeatSnapshot | null;
  isHost: boolean;
  onJoinSeat: (seatIndex: number) => void;
  onLeaveSeat: () => void;
  onConfigureSeat: (
    seatIndex: number,
    kind: SeatKind,
    difficulty?: AIDifficulty,
    presetKey?: string,
    aiCommanderId?: number
  ) => void;
  onSetMap: (mapId: number) => void;
  onStartMatch: () => void;
  onExitToMenu: () => void;
}

const SEAT_CORNERS = ['NW · Seat 1', 'NE · Seat 2', 'SW · Seat 3', 'SE · Seat 4'];

const AI_DIFFICULTY_OPTIONS: GlassSelectOption[] = [
  { value: String(AIDifficulty.Recruit), label: 'Recruit', dotColor: '#34d399' },
  { value: String(AIDifficulty.Tactician), label: 'Tactician', dotColor: '#38bdf8' },
  { value: String(AIDifficulty.Corsair), label: 'Corsair', dotColor: '#fb7185' },
];

export const ArenaLobbyView: React.FC<ArenaLobbyViewProps> = ({
  playerId,
  config,
  loadouts,
  arenaMaps,
  loreAI,
  selectedLoadoutSlot,
  onSelectLoadoutSlot,
  onLoadoutSaved,
  roomId,
  matchMode,
  status,
  hud,
  mySeat,
  isHost,
  onJoinSeat,
  onLeaveSeat,
  onConfigureSeat,
  onSetMap,
  onStartMatch,
  onExitToMenu,
}) => {
  const aiPresetOptions = useMemo<GlassSelectOption[]>(
    () =>
      config.aiPresets.map((p) => ({
        value: p.presetKey,
        label: p.displayName,
      })),
    [config.aiPresets]
  );

  const aiCommanderOptions = useMemo<GlassSelectOption[]>(() => {
    const opts: GlassSelectOption[] = [
      { value: '0', label: 'Generic AI Preset', dotColor: '#64748b' },
    ];
    for (const cmd of loreAI?.commanders || []) {
      if (!cmd.isEnabled) continue;
      const prefix = cmd.rankAbbr ? `${cmd.rankAbbr} ` : '';
      const suffix = cmd.navyName ? ` · ${cmd.navyName}` : '';
      opts.push({
        value: String(cmd.commanderId),
        label: `${prefix}${cmd.name}${suffix}`,
        dotColor: cmd.navyAccentColor || '#38bdf8',
      });
    }
    return opts;
  }, [loreAI]);

  const mapOptions = useMemo<GlassSelectOption[]>(() => {
    const opts: GlassSelectOption[] = [
      { value: '0', label: 'Dynamic Default Arena', dotColor: '#22d3ee' },
    ];
    for (const m of arenaMaps) {
      opts.push({
        value: String(m.id),
        label: `${m.name} (${Math.round(m.width)}×${Math.round(m.height)})`,
        dotColor: '#fbbf24',
      });
    }
    return opts;
  }, [arenaMaps]);

  const selectedMap = useMemo(
    () => arenaMaps.find((m) => m.id === hud.mapId) || null,
    [arenaMaps, hud.mapId]
  );

  const occupiedCount = hud.seats.filter((s) => s.occupied).length;
  const hasAnyHumanSeated = hud.seats.some((s) => s.occupied && s.kind === SeatKind.Human);
  const canManageSeats = isHost || !hasAnyHumanSeated;
  const minPlayers = Math.max(1, config.ruleset.minPlayersToStart || 2);
  const canStart = isHost && occupiedCount >= minPlayers && status === 'connected';

  return (
    <div className="fixed inset-0 w-screen h-screen bg-[#050811] text-slate-100 flex flex-col overflow-hidden select-none">
      {/* Header */}
      <header className="shrink-0 px-6 py-3.5 bg-[#070b15]/90 border-b border-white/[0.08] flex items-center justify-between gap-4">
        <div>
          <div className="text-[10px] font-mono uppercase tracking-[0.2em] text-cyan-300">
            Dollar Capital Economy · First to ${config.ruleset.maxResourceMeter.toLocaleString()}
          </div>
          <h1 className="font-display text-2xl font-bold uppercase tracking-[0.12em] text-white">
            Space Pirate&apos;s Arena
          </h1>
        </div>

        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={onExitToMenu}
            className="px-4 py-2 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-xs font-semibold uppercase cursor-pointer transition"
          >
            Main Menu
          </button>
        </div>
      </header>

      <main className="flex-1 min-h-0 overflow-y-auto p-6">
        <div className="max-w-7xl mx-auto grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
          {/* Left Card: 4-Corner Seat Setup */}
          <div className="lg:col-span-5 p-5 rounded-2xl bg-white/[0.03] border border-white/[0.08] flex flex-col justify-between gap-5">
            <div>
              <div className="flex items-center justify-between mb-4">
                <div>
                  <span className="text-[10px] font-mono uppercase tracking-wider text-slate-400">
                    Active Room · {matchMode.toUpperCase()} · {status}
                  </span>
                  <h2 className="font-display text-xl font-bold uppercase tracking-wider text-white">
                    {roomId || 'Connecting...'}
                  </h2>
                </div>
                <div className="text-xs font-mono text-slate-300">
                  Seats Ready: <strong className="text-cyan-300">{occupiedCount}</strong> / 4
                </div>
              </div>

              {/* Arena Map Selector */}
              <div className="mb-4 p-3 rounded-xl bg-[#070c18]/90 border border-white/[0.08] flex flex-col gap-1.5">
                <div className="flex items-center justify-between text-[10px] font-mono uppercase text-slate-400">
                  <span>Arena Map</span>
                  {selectedMap ? (
                    <span className="text-amber-300">
                      {selectedMap.placementCount ?? 0} Landmarks · Max{' '}
                      {selectedMap.maxFloatingObjects ?? 0} Floaters
                    </span>
                  ) : (
                    <span className="text-cyan-300">Dynamic Spawner</span>
                  )}
                </div>
                {canManageSeats ? (
                  <GlassSelect
                    value={String(hud.mapId || 0)}
                    options={mapOptions}
                    onChange={(val) => onSetMap(Number(val))}
                    accent="amber"
                    size="xs"
                    title="Select Arena Map"
                    className="w-full"
                  />
                ) : (
                  <div className="text-xs font-mono font-bold text-white">
                    {selectedMap ? selectedMap.name : 'Dynamic Default Arena'}
                  </div>
                )}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
                {SEAT_CORNERS.map((label, idx) => {
                  const seat = hud.seats[idx];
                  const color = ARENA_SEAT_COLORS[idx];
                  const isMe =
                    !!seat?.occupied &&
                    seat.kind === SeatKind.Human &&
                    seat.playerId === playerId;
                  const canConfigure =
                    canManageSeats && !(seat?.occupied && seat.kind === SeatKind.Human);
                  const canClear =
                    canManageSeats && !isMe && (!!seat?.occupied || seat?.kind === SeatKind.Closed);

                  return (
                    <div
                      key={idx}
                      className="p-4 rounded-xl bg-[#070c18]/90 border flex flex-col gap-3"
                      style={{
                        borderColor: seat?.occupied ? `${color}88` : 'rgba(255,255,255,0.09)',
                      }}
                    >
                      <div className="flex items-center justify-between">
                        <div className="flex items-center gap-2">
                          <span
                            className="w-2.5 h-2.5 rounded-full"
                            style={{ backgroundColor: seat?.occupied ? color : '#475569' }}
                          />
                          <span className="font-mono text-xs font-bold uppercase text-slate-300">
                            {label}
                          </span>
                        </div>
                        {isMe && (
                          <span
                            className="px-1.5 py-0.5 rounded text-[9px] font-mono font-bold text-slate-950"
                            style={{ backgroundColor: color }}
                          >
                            YOU{isHost ? ' · HOST' : ''}
                          </span>
                        )}
                      </div>

                      <div className="text-sm font-display font-bold text-white truncate">
                        {seat?.occupied
                          ? seat.username
                          : seat?.kind === SeatKind.Human
                          ? 'Open Human Slot'
                          : 'Closed Corner'}
                      </div>

                      {!mySeat && seat && !seat.occupied && seat.kind === SeatKind.Human && (
                        <button
                          type="button"
                          onClick={() => onJoinSeat(idx)}
                          className="px-3 py-1.5 rounded-lg font-display text-xs font-bold uppercase text-slate-950 cursor-pointer"
                          style={{ backgroundColor: color }}
                        >
                          Take Seat
                        </button>
                      )}

                      {isMe && (
                        <button
                          type="button"
                          onClick={onLeaveSeat}
                          className="px-3 py-1.5 rounded-lg bg-rose-500/15 hover:bg-rose-500/25 border border-rose-400/40 text-rose-200 font-display text-xs font-bold uppercase tracking-wider cursor-pointer transition"
                        >
                          Leave Seat
                        </button>
                      )}

                      {canClear && (
                        <button
                          type="button"
                          onClick={() => onConfigureSeat(idx, SeatKind.Human)}
                          className="px-3 py-1.5 rounded-lg bg-slate-800/80 hover:bg-rose-500/20 border border-white/10 hover:border-rose-400/40 text-slate-300 hover:text-rose-200 font-display text-xs font-bold uppercase tracking-wider cursor-pointer transition"
                        >
                          Clear Seat
                        </button>
                      )}

                      {canConfigure && seat && (
                        <div className="flex flex-col gap-2 pt-2 border-t border-white/[0.07]">
                          <div className="grid grid-cols-3 gap-1">
                            {(
                              [
                                { k: SeatKind.Human, l: 'Human' },
                                { k: SeatKind.AI, l: 'AI Bot' },
                                { k: SeatKind.Closed, l: 'Closed' },
                              ] as const
                            ).map((opt) => (
                              <button
                                key={opt.l}
                                type="button"
                                onClick={() =>
                                  onConfigureSeat(
                                    idx,
                                    opt.k,
                                    seat.aiDifficulty ?? AIDifficulty.Tactician,
                                    seat.aiPresetKey,
                                    opt.k === SeatKind.AI ? seat.aiCommanderId : 0
                                  )
                                }
                                className={`py-1 rounded text-[10px] font-mono font-bold uppercase cursor-pointer border ${
                                  seat.kind === opt.k
                                    ? 'bg-cyan-500/25 border-cyan-400 text-cyan-200'
                                    : 'bg-white/[0.03] border-white/10 text-slate-400'
                                }`}
                              >
                                {opt.l}
                              </button>
                            ))}
                          </div>

                          {seat.kind === SeatKind.AI && (
                            <div className="flex flex-col gap-1.5">
                              {aiCommanderOptions.length > 1 && (
                                <GlassSelect
                                  value={String(seat.aiCommanderId || 0)}
                                  options={aiCommanderOptions}
                                  onChange={(val) =>
                                    onConfigureSeat(
                                      idx,
                                      SeatKind.AI,
                                      seat.aiDifficulty,
                                      seat.aiPresetKey,
                                      Number(val)
                                    )
                                  }
                                  accent="cyan"
                                  size="xs"
                                  title="AI Naval Commander"
                                  className="w-full"
                                />
                              )}
                              {(!seat.aiCommanderId || seat.aiCommanderId <= 0) && (
                                <div className="grid grid-cols-2 gap-1.5">
                                  <GlassSelect
                                    value={String(seat.aiDifficulty)}
                                    options={AI_DIFFICULTY_OPTIONS}
                                    onChange={(val) =>
                                      onConfigureSeat(
                                        idx,
                                        SeatKind.AI,
                                        Number(val) as AIDifficulty,
                                        seat.aiPresetKey,
                                        0
                                      )
                                    }
                                    accent="cyan"
                                    size="xs"
                                    title="AI Difficulty"
                                    className="w-full"
                                  />
                                  <GlassSelect
                                    value={seat.aiPresetKey}
                                    options={aiPresetOptions}
                                    onChange={(val) =>
                                      onConfigureSeat(
                                        idx,
                                        SeatKind.AI,
                                        seat.aiDifficulty,
                                        val,
                                        0
                                      )
                                    }
                                    accent="amber"
                                    size="xs"
                                    align="right"
                                    title="AI Fleet Preset"
                                    className="w-full"
                                  />
                                </div>
                              )}
                            </div>
                          )}

                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>

            <div className="pt-4 border-t border-white/[0.08] flex items-center justify-between gap-4">
              <div className="text-xs text-slate-400">
                Start with{' '}
                <strong className="text-amber-300">
                  ${config.ruleset.startingResource.toLocaleString()}
                </strong>
                . Harvest nodes &amp; steal enemy cargo pods. First to{' '}
                <strong className="text-amber-300">
                  ${config.ruleset.maxResourceMeter.toLocaleString()}
                </strong>{' '}
                or last base standing wins.
              </div>
              <button
                type="button"
                disabled={!canStart}
                onClick={onStartMatch}
                className="px-6 py-3 rounded-xl bg-gradient-to-r from-amber-400 to-orange-500 hover:brightness-110 disabled:opacity-35 text-slate-950 font-display text-sm font-bold uppercase tracking-[0.14em] cursor-pointer transition shrink-0"
              >
                {isHost ? 'Launch Arena Match' : 'Waiting for Host...'}
              </button>
            </div>
          </div>

          {/* Right Card: Fleet Docking Card */}
          <div className="lg:col-span-7">
            <ArenaDockingCard
              config={config}
              loadouts={loadouts}
              selectedSlot={selectedLoadoutSlot}
              onSelectSlot={onSelectLoadoutSlot}
              onSaved={onLoadoutSaved}
            />
          </div>
        </div>
      </main>
    </div>
  );
};
