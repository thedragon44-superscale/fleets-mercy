// src/components/casino/spacePirates/DeployControlDeck.tsx
import React, { useMemo, useState } from 'react';
import { spAudio } from '../../../audio/spacePiratesAudio';
import { useSettingsStore } from '../../../config/settingsStore';
import { SPConnectionStatus, SPHudState } from '../../../hooks/useSpacePiratesSocket';
import { SPSeatSnapshot } from '../../../parsers/spacePiratesCodec';
import { SPConfigResponse, SPUnitConfig } from '../../../services/clusterService';
import { formatCents } from '../../../services/walletService';
import {
  IconBook,
  IconCrown,
  IconVolume,
  IconVolumeOff,
  IconWallet,
} from '../../common/TacticalIcons';
import { SEAT_COLORS } from './SpacePiratesViewport';
import {
  SpacePiratesRulesModal,
  formatUnitClassName,
  getUnitSpriteUrl,
} from './SpacePiratesRulesModal';

export interface DeployControlDeckProps {
  status: SPConnectionStatus;
  hud: SPHudState;
  mySeat: SPSeatSnapshot | null;
  fallbackBalanceCents: number;
  config: SPConfigResponse | null;
  onJoinAnySeat: () => void;
  onLeaveSeat: () => void;
  onExitToLobby: () => void;
  onSelectMultiplier: (mult: number) => void;
  onDeployUnit: (unitClass: string) => void;
}

export const DeployControlDeck: React.FC<DeployControlDeckProps> = ({
  status,
  hud,
  mySeat,
  fallbackBalanceCents,
  config,
  onJoinAnySeat,
  onLeaveSeat,
  onExitToLobby,
  onSelectMultiplier,
  onDeployUnit,
}) => {
  const [confirmAction, setConfirmAction] = useState<'leave-seat' | 'exit-lobby' | null>(null);
  const [rulesOpen, setRulesOpen] = useState<boolean>(false);
  const [audioMenuOpen, setAudioMenuOpen] = useState<boolean>(false);

  const audioMuted = useSettingsStore((s) => s.audioMuted);
  const sfxVolume = useSettingsStore((s) => s.sfxVolume);
  const musicVolume = useSettingsStore((s) => s.musicVolume);
  const setSetting = useSettingsStore((s) => s.setSetting);

  const playerUnits = useMemo<SPUnitConfig[]>(() => {
    if (!config?.units) return [];
    return Object.values(config.units)
      .filter((u) => u.factionRole === 'player' && u.isEnabled)
      .sort((a, b) => a.weightClass - b.weightClass || a.baseCostCents - b.baseCostCents);
  }, [config]);

  const multipliers = useMemo<number[]>(() => {
    const allowed = config?.ruleset?.allowedMultipliers;
    return allowed && allowed.length > 0 ? allowed : [1, 2, 5, 10, 25];
  }, [config]);

  const activeMultiplier = mySeat?.activeMultiplier || multipliers[0] || 1;
  const liveBalanceCents = mySeat ? mySeat.balanceCents : fallbackBalanceCents;
  const seatColor = mySeat ? SEAT_COLORS[mySeat.seatIndex] || '#22d3ee' : '#64748b';

  const bossPct =
    hud.bossMeterThreshold > 0
      ? Math.min(100, Math.round((hud.bossMeterCurrent / hud.bossMeterThreshold) * 100))
      : 0;
  const bossSecondsLeft = (hud.bossEscapeTicksRemaining / 60).toFixed(1);

  const requestLeaveSeat = () => {
    if (mySeat && mySeat.activeUnitCount > 0) {
      setConfirmAction('leave-seat');
    } else {
      onLeaveSeat();
    }
  };

  const requestExitLobby = () => {
    if (mySeat && mySeat.activeUnitCount > 0) {
      setConfirmAction('exit-lobby');
    } else {
      if (mySeat) onLeaveSeat();
      onExitToLobby();
    }
  };

  return (
    <>
      <div className="relative w-full shrink-0 bg-[#070b15]/92 backdrop-blur-xl border-t border-white/[0.09] px-5 py-3 text-slate-100 select-none z-30 shadow-[0_-12px_36px_rgba(0,0,0,0.55)]">
        <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-cyan-400/35 via-amber-400/40 to-cyan-400/35" />

        {/* Top Row: Table Status + Boss Meter / Boss Escape Banner + Exit Actions */}
        <div className="flex items-center justify-between gap-4 mb-2.5">
          <div className="flex items-center gap-2.5">
            <span
              className={`inline-block w-2 h-2 rounded-full ${
                status === 'connected'
                  ? 'bg-emerald-400 shadow-[0_0_8px_rgba(52,211,153,0.85)]'
                  : status === 'connecting'
                  ? 'bg-amber-400 animate-pulse'
                  : 'bg-rose-500'
              }`}
            />
            <span className="text-[11px] font-mono font-semibold uppercase tracking-wider text-slate-300">
              {hud.tableId} <span className="text-slate-600">·</span> {status}
            </span>
          </div>

          {hud.bossActive ? (
            <div className="flex-1 max-w-xl px-4 py-1 rounded-full bg-rose-500/20 border border-rose-400/70 text-rose-200 font-display text-sm font-bold uppercase tracking-[0.14em] inline-flex items-center justify-center gap-2 animate-pulse shadow-[0_0_24px_rgba(244,63,94,0.3)]">
              <IconCrown size={14} className="text-amber-300" />
              <span>JACKPOT BOSS ACTIVE — ESCAPES IN {bossSecondsLeft}s</span>
            </div>
          ) : (
            <div className="flex-1 max-w-xl flex items-center gap-3">
              <span className="text-[10px] font-mono font-bold uppercase tracking-[0.14em] text-amber-300 shrink-0">
                Boss Meter
              </span>
              <div className="flex-1 h-2.5 rounded-full bg-[#040814] border border-white/10 overflow-hidden p-[1px]">
                <div
                  className="h-full rounded-full bg-gradient-to-r from-amber-400 via-orange-500 to-rose-500 transition-all duration-200 shadow-[0_0_12px_rgba(251,146,60,0.6)]"
                  style={{ width: `${bossPct}%` }}
                />
              </div>
              <span className="text-[10px] font-mono font-semibold text-slate-300 shrink-0 min-w-[104px] text-right">
                {formatCents(hud.bossMeterCurrent)}/{formatCents(hud.bossMeterThreshold)}
              </span>
            </div>
          )}

          <div className="flex items-center gap-2">
            {/* Compact Audio Mixer Popover (Mute + Independent SFX / Music Sliders) */}
            <div className="relative">
              <button
                type="button"
                onClick={() => {
                  spAudio.unlock();
                  setAudioMenuOpen((prev) => !prev);
                }}
                className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border text-[11px] font-semibold uppercase tracking-wide cursor-pointer transition ${
                  audioMuted
                    ? 'bg-rose-500/12 border-rose-400/40 text-rose-200 hover:bg-rose-500/20'
                    : 'bg-white/[0.05] hover:bg-cyan-500/15 border-white/10 hover:border-cyan-400/40 text-slate-200 hover:text-cyan-200'
                }`}
                title="Audio Settings (SFX & Background Music)"
              >
                {audioMuted ? <IconVolumeOff size={12} /> : <IconVolume size={12} />}
                <span>{audioMuted ? 'Muted' : 'Audio'}</span>
              </button>

              {audioMenuOpen && (
                <div className="absolute right-0 bottom-full mb-2 w-60 p-3 rounded-xl bg-[#070d1c]/96 backdrop-blur-xl border border-white/15 shadow-2xl z-50 flex flex-col gap-2.5">
                  <div className="flex items-center justify-between pb-1.5 border-b border-white/[0.08]">
                    <span className="font-display text-[11px] font-bold uppercase tracking-wider text-cyan-300">
                      Pit Audio Mixer
                    </span>
                    <button
                      type="button"
                      onClick={() => {
                        spAudio.unlock();
                        setSetting('audioMuted', !audioMuted);
                      }}
                      className={`px-2 py-0.5 rounded text-[10px] font-mono font-bold uppercase cursor-pointer border transition ${
                        audioMuted
                          ? 'bg-emerald-500/18 border-emerald-400/45 text-emerald-200'
                          : 'bg-rose-500/15 border-rose-400/40 text-rose-200'
                      }`}
                    >
                      {audioMuted ? 'Unmute' : 'Mute All'}
                    </button>
                  </div>

                  <label className="flex flex-col gap-1 text-[10px] font-mono text-slate-300">
                    <div className="flex items-center justify-between">
                      <span>Combat &amp; UI SFX</span>
                      <span className="text-cyan-300">{Math.round(sfxVolume * 100)}%</span>
                    </div>
                    <input
                      type="range"
                      min="0"
                      max="1"
                      step="0.05"
                      value={sfxVolume}
                      onChange={(e) => {
                        spAudio.unlock();
                        const val = Number(e.target.value);
                        if (audioMuted && val > 0) setSetting('audioMuted', false);
                        setSetting('sfxVolume', val);
                      }}
                      className="w-full accent-cyan-400 cursor-pointer"
                    />
                  </label>

                  <label className="flex flex-col gap-1 text-[10px] font-mono text-slate-300">
                    <div className="flex items-center justify-between">
                      <span>Music (CC0)</span>
                      <span className="text-amber-300">{Math.round(musicVolume * 100)}%</span>
                    </div>
                    <input
                      type="range"
                      min="0"
                      max="1"
                      step="0.05"
                      value={musicVolume}
                      onChange={(e) => {
                        spAudio.unlock();
                        const val = Number(e.target.value);
                        if (audioMuted && val > 0) setSetting('audioMuted', false);
                        setSetting('musicVolume', val);
                      }}
                      className="w-full accent-amber-400 cursor-pointer"
                    />
                  </label>

                  <div className="text-[9px] font-mono text-slate-500 pt-1 border-t border-white/[0.06]">
                    BGM: Juhani Junkala (CC0 Public Domain)
                  </div>
                </div>
              )}
            </div>

            <button
              type="button"
              onClick={() => setRulesOpen(true)}
              className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-white/[0.05] hover:bg-amber-500/18 border border-white/10 hover:border-amber-400/40 text-slate-200 hover:text-amber-200 text-[11px] font-semibold uppercase tracking-wide cursor-pointer transition"
              title="Open Space Pirates Rules & Unit Roster"
            >
              <IconBook size={12} />
              <span>Rules</span>
            </button>
            {mySeat && (
              <button
                type="button"
                onClick={requestLeaveSeat}
                className="px-3 py-1 rounded-lg bg-amber-500/12 hover:bg-amber-500/25 border border-amber-400/40 text-amber-200 text-[11px] font-semibold uppercase tracking-wide cursor-pointer transition"
              >
                Stand Up
              </button>
            )}
            <button
              type="button"
              onClick={requestExitLobby}
              className="px-3 py-1 rounded-lg bg-rose-500/14 hover:bg-rose-500/28 border border-rose-400/40 text-rose-200 text-[11px] font-semibold uppercase tracking-wide cursor-pointer transition"
            >
              Leave Table
            </button>
          </div>
        </div>

        {/* Bottom Row: Wallet + Multiplier + 1W-5W Deploy Dock */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          {/* Wallet & Seat Status */}
          <div className="flex items-center gap-3 min-w-[205px]">
            <div className="px-3.5 py-2 rounded-xl glass-recessed flex items-center gap-2.5">
              <IconWallet size={16} className="text-emerald-400 shrink-0" />
              <div>
                <div className="text-[9px] font-mono uppercase tracking-wider text-slate-400">
                  Wallet Balance
                </div>
                <div className="font-mono text-base font-bold text-emerald-300 leading-tight">
                  {formatCents(liveBalanceCents)}
                </div>
              </div>
            </div>

            {!mySeat && (
              <button
                type="button"
                disabled={status !== 'connected'}
                onClick={onJoinAnySeat}
                className="px-4 py-2.5 rounded-xl bg-gradient-to-r from-cyan-400 to-sky-400 hover:from-cyan-300 hover:to-sky-300 disabled:opacity-40 text-slate-950 font-display text-sm font-bold uppercase tracking-[0.12em] cursor-pointer transition shadow-[0_0_20px_rgba(34,211,238,0.28)]"
              >
                Take Open Seat
              </button>
            )}
          </div>

          {/* Bet Multiplier Selector */}
          <div className="flex items-center gap-1.5 glass-recessed p-1.5 rounded-xl">
            <span className="text-[10px] font-mono uppercase font-bold text-slate-400 px-2">
              Bet
            </span>
            {multipliers.map((mult) => {
              const selected = activeMultiplier === mult;
              return (
                <button
                  key={mult}
                  type="button"
                  disabled={!mySeat}
                  onClick={() => onSelectMultiplier(mult)}
                  className={`px-2.5 py-1.5 rounded-lg font-mono font-bold text-xs transition cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed ${
                    selected
                      ? 'text-slate-950 shadow-md'
                      : 'bg-white/[0.04] text-slate-300 hover:bg-white/[0.1] hover:text-white'
                  }`}
                  style={selected ? { backgroundColor: seatColor } : undefined}
                >
                  {mult}x
                </button>
              );
            })}
          </div>

          {/* Dynamic Deployable Hulls Dock */}
          <div className="flex items-center gap-2 flex-1 justify-end overflow-x-auto">
            {playerUnits.map((u) => {
              const costCents = u.baseCostCents * activeMultiplier;
              const canAfford =
                !!mySeat && mySeat.balanceCents >= costCents && status === 'connected';
              const label = formatUnitClassName(u.unitClass);
              const sprite = getUnitSpriteUrl(u.unitClass);

              return (
                <button
                  key={u.unitClass}
                  type="button"
                  disabled={!canAfford}
                  onClick={() => onDeployUnit(u.unitClass)}
                  className="group flex items-center gap-2.5 px-3 py-2 min-w-[132px] rounded-xl border bg-white/[0.03] hover:bg-white/[0.08] disabled:opacity-35 disabled:cursor-not-allowed transition-all cursor-pointer active:scale-[0.98]"
                  style={{
                    borderColor: canAfford ? `${seatColor}88` : 'rgba(255,255,255,0.08)',
                    boxShadow: canAfford ? `0 0 18px ${seatColor}18` : undefined,
                  }}
                >
                  {sprite && (
                    <img
                      src={sprite}
                      alt={label}
                      className="w-8 h-8 object-contain shrink-0 drop-shadow-[0_0_8px_rgba(34,211,238,0.3)] group-hover:scale-110 transition-transform"
                    />
                  )}
                  <div className="flex flex-col items-start min-w-0 flex-1">
                    <div className="w-full flex items-center justify-between gap-2 text-[9px] font-mono">
                      <span className="font-bold uppercase text-slate-400">{u.weightClass}W</span>
                      <span className="text-slate-500">{u.maxAmmo} rds</span>
                    </div>
                    <div className="font-display text-sm font-bold uppercase tracking-wide text-white leading-tight truncate">
                      {label}
                    </div>
                    <div className="font-mono text-xs font-bold text-emerald-300">
                      {formatCents(costCents)}
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* Forfeit-on-Exit Warning Modal */}
      {confirmAction && (
        <div className="fixed inset-0 z-50 bg-[#03060d]/80 backdrop-blur-md flex items-center justify-center p-4">
          <div className="w-full max-w-md p-6 rounded-2xl glass-panel-elevated border-rose-400/50 animate-menu-in">
            <h3 className="font-display text-xl font-bold text-rose-300 uppercase tracking-[0.1em] mb-2">
              Forfeit Active Fleet?
            </h3>
            <p className="text-xs text-slate-300 leading-relaxed mb-5">
              You currently have{' '}
              <strong className="font-mono text-white">
                {mySeat?.activeUnitCount || 0} active ship(s)
              </strong>{' '}
              in the arena. Leaving your seat immediately deletes all active units and in-flight
              projectiles with <strong className="text-rose-200">no refund</strong>.
            </p>
            <div className="flex items-center justify-end gap-2.5">
              <button
                type="button"
                onClick={() => setConfirmAction(null)}
                className="px-4 py-2 rounded-xl bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-slate-200 text-xs font-semibold uppercase cursor-pointer transition"
              >
                Cancel
              </button>
              <button
                type="button"
                onClick={() => {
                  const action = confirmAction;
                  setConfirmAction(null);
                  onLeaveSeat();
                  if (action === 'exit-lobby') {
                    onExitToLobby();
                  }
                }}
                className="px-4 py-2 rounded-xl bg-rose-500 hover:bg-rose-400 text-white font-display text-sm font-bold uppercase tracking-wider cursor-pointer transition shadow-lg shadow-rose-900/40"
              >
                Forfeit &amp; Leave
              </button>
            </div>
          </div>
        </div>
      )}
      {/* Space Pirates Rules & Roster Modal */}
      <SpacePiratesRulesModal
        open={rulesOpen}
        onClose={() => setRulesOpen(false)}
        config={config}
      />
    </>
  );
};
