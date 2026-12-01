// src/components/spacePiratesArena/ArenaDeployDeck.tsx
import React, { useEffect, useMemo } from 'react';
import {
  SPAConnectionStatus,
  SPAHudState,
} from '../../hooks/useSpacePiratesArenaSocket';
import { MatchPhase, SPASeatSnapshot } from '../../parsers/spacePiratesArenaCodec';
import {
  SPAConfigSnapshot,
  SPAPlayerLoadout,
  SPAUnitConfig,
  computeSPASquadCost,
} from '../../services/spaService';
import { SQUAD_COLORS } from '../../utils/groupingColors';
import {
  formatUnitClassName,
  getUnitSpriteUrl,
} from '../casino/spacePirates/SpacePiratesRulesModal';
import { IconShield } from '../common/TacticalIcons';
import { ARENA_SEAT_COLORS } from './ArenaViewport';

export interface ArenaDeployDeckProps {
  status: SPAConnectionStatus;
  hud: SPAHudState;
  mySeat: SPASeatSnapshot | null;
  config: SPAConfigSnapshot | null;
  activeLoadout: SPAPlayerLoadout | null;
  onDeployUnit: (unitClass: string) => void;
  onDeploySquad: (compId: number) => void;
  onLeaveMatch: () => void;
}

const SQUAD_SLOTS = [1, 2, 3, 4] as const;
const SQUAD_KEYS = ['Q', 'W', 'E', 'R'] as const;

export const ArenaDeployDeck: React.FC<ArenaDeployDeckProps> = ({
  status,
  hud,
  mySeat,
  config,
  activeLoadout,
  onDeployUnit,
  onDeploySquad,
  onLeaveMatch,
}) => {
  const seatColor = mySeat ? ARENA_SEAT_COLORS[mySeat.seatIndex] || '#22d3ee' : '#64748b';
  const canCommand =
    status === 'connected' &&
    hud.phase === MatchPhase.Active &&
    !!mySeat &&
    !mySeat.eliminated &&
    mySeat.baseAlive;

  const resCurrent = mySeat?.resourceCurrent ?? 0;
  const resMax = mySeat?.resourceMax || hud.maxResourceMeter || 5000;
  const resPct = resMax > 0 ? Math.min(100, Math.round((resCurrent / resMax) * 100)) : 0;
  const shipCount = mySeat?.activeUnitCount ?? 0;
  const shipCap = hud.maxActiveUnitsPerSeat || 40;

  // All enabled non-base Arena units: Harvesters first, then 1W -> 5W (tie-break by cost, then name)
  const deployableUnits = useMemo<SPAUnitConfig[]>(() => {
    return Object.values(config?.units || {})
      .filter((u) => u.isEnabled && !u.isBase)
      .sort((a, b) => {
        if (a.isHarvester !== b.isHarvester) return a.isHarvester ? -1 : 1;
        if (a.weightClass !== b.weightClass) return a.weightClass - b.weightClass;
        if (a.resourceCost !== b.resourceCost) return a.resourceCost - b.resourceCost;
        return a.unitClass.localeCompare(b.unitClass);
      });
  }, [config?.units]);

  // Squad hotkeys only: Q / W / E / R
  useEffect(() => {
    if (!canCommand || !activeLoadout) return;
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      if (target && ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return;
      if (e.ctrlKey || e.metaKey || e.altKey) return;

      const sqIdx = SQUAD_KEYS.indexOf(e.key.toUpperCase() as (typeof SQUAD_KEYS)[number]);
      if (sqIdx < 0) return;

      const slotNum = SQUAD_SLOTS[sqIdx];
      const sq = activeLoadout.squads.find((s) => s.id === slotNum);
      if (sq) onDeploySquad(sq.id);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [canCommand, activeLoadout, onDeploySquad]);

  const hasTimeLimit = hud.matchTimeRemainingSec >= 0;
  const displaySec = hasTimeLimit
    ? Math.max(0, Math.ceil(hud.matchTimeRemainingSec))
    : Math.floor(hud.elapsedTicks / 60);
  const mins = Math.floor(displaySec / 60);
  const secs = displaySec % 60;
  const timerStr = `${mins}:${secs < 10 ? `0${secs}` : secs}`;
  const timerUrgent = hasTimeLimit && displaySec <= 30;

  return (
    <div className="relative w-full shrink-0 bg-[#070b15]/94 backdrop-blur-xl border-t border-white/[0.09] px-4 py-2 text-slate-100 select-none z-30 shadow-[0_-12px_36px_rgba(0,0,0,0.55)]">
      <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-cyan-400/35 via-amber-400/40 to-cyan-400/35" />

      {/* Pinned Top Status Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3 mb-2">
        <div className="flex items-center gap-2.5 text-[11px] font-mono">
          <span
            className={`inline-block w-2 h-2 rounded-full ${
              status === 'connected' ? 'bg-emerald-400' : 'bg-amber-400 animate-pulse'
            }`}
          />
          <span className="uppercase text-slate-300 font-semibold">
            {hud.roomId} · {hud.matchMode.toUpperCase()}
          </span>
          <span className="text-slate-600">|</span>
          <span
            className={`font-bold ${
              timerUrgent
                ? 'text-rose-400 animate-pulse'
                : hasTimeLimit
                ? 'text-amber-300'
                : 'text-cyan-300'
            }`}
            title={hasTimeLimit ? 'Match Time Remaining' : 'Match Elapsed Time'}
          >
            {hasTimeLimit ? `⏱ ${timerStr}` : timerStr}
          </span>
          <span className="text-slate-600">|</span>
          <span className="text-slate-300">
            Fleet: <strong className="text-white">{shipCount}</strong>/{shipCap}
          </span>
        </div>

        <div className="flex-1 max-w-xl flex items-center gap-2.5">
          <span className="text-[10px] font-mono font-bold uppercase tracking-[0.14em] text-amber-300 shrink-0">
            Victory Meter
          </span>
          <div className="flex-1 h-2.5 rounded-full bg-[#040814] border border-white/10 overflow-hidden p-[1px]">
            <div
              className="h-full rounded-full transition-all duration-150"
              style={{
                width: `${resPct}%`,
                background:
                  resPct >= 75
                    ? 'linear-gradient(90deg, #facc15, #f97316)'
                    : `linear-gradient(90deg, ${seatColor}, #38bdf8)`,
              }}
            />
          </div>
          <span className="text-xs font-mono font-bold text-amber-300 shrink-0 min-w-[132px] text-right">
            ${resCurrent.toLocaleString()} / ${resMax.toLocaleString()}
            {mySeat && mySeat.inTransitCargo > 0 && (
              <span className="text-emerald-300 ml-1">
                (+${mySeat.inTransitCargo.toLocaleString()})
              </span>
            )}
          </span>
        </div>

        <button
          type="button"
          onClick={onLeaveMatch}
          className="px-2.5 py-1 rounded-lg bg-rose-500/14 hover:bg-rose-500/28 border border-rose-400/40 text-rose-200 text-[10px] font-semibold uppercase tracking-wide cursor-pointer transition"
        >
          Exit Match
        </button>
      </div>

      {/* Main Deck: 4 Vertical Squad Pills (Left) + Compact Unit Squares Grid (Right) */}
      <div className="flex items-stretch gap-3">
        {/* Left: 4 Layered Squad Pills */}
        <div className="w-52 shrink-0 flex flex-col justify-between gap-1">
          {SQUAD_SLOTS.map((slotNum, idx) => {
            const sq = activeLoadout?.squads.find((s) => s.id === slotNum);
            const color = SQUAD_COLORS[slotNum] || SQUAD_COLORS[0];
            const hotkey = SQUAD_KEYS[idx];

            if (!sq) {
              return (
                <div
                  key={slotNum}
                  className="h-7 px-2.5 rounded-full border border-dashed border-white/[0.09] bg-white/[0.02] opacity-40 flex items-center justify-between gap-2 text-[10px] font-mono"
                >
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span className="px-1 rounded bg-white/10 text-[9px] font-bold text-slate-400">
                      {hotkey}
                    </span>
                    <span className="text-slate-500 truncate">Squad {slotNum}</span>
                  </div>
                  <span className="text-slate-600">—</span>
                </div>
              );
            }

            const cost = config
              ? computeSPASquadCost(sq, config.units, config.ruleset.squadCostMultiplier)
              : 0;
            const affordable =
              canCommand &&
              cost > 0 &&
              resCurrent >= cost &&
              shipCount + sq.units.length <= shipCap;

            return (
              <button
                key={slotNum}
                type="button"
                disabled={!affordable}
                onClick={() => onDeploySquad(sq.id)}
                title={`${sq.name} (${sq.units.length} ships · ${sq.formation} · ${sq.doctrine}) — $${cost}`}
                className="h-7 px-2.5 rounded-full border flex items-center justify-between gap-2 transition cursor-pointer disabled:opacity-35 disabled:cursor-not-allowed hover:brightness-125"
                style={{
                  backgroundColor: `${color.hex}24`,
                  borderColor: affordable ? `${color.hex}bb` : `${color.hex}44`,
                }}
              >
                <div className="flex items-center gap-1.5 min-w-0">
                  <span
                    className="px-1 rounded text-[9px] font-mono font-bold text-slate-950 shrink-0"
                    style={{ backgroundColor: color.hex }}
                  >
                    {hotkey}
                  </span>
                  <span className="font-display text-[11px] font-bold uppercase tracking-wide text-white truncate">
                    {sq.name}
                  </span>
                </div>
                <span className="font-mono text-[10px] font-bold text-amber-300 shrink-0">
                  ${cost}
                </span>
              </button>
            );
          })}
        </div>

        {/* Right: Compact 2-Row Grid of All Enabled Arena Units */}
        <div className="flex-1 min-w-0 overflow-x-auto casino-scroll">
          <div className="grid grid-rows-2 grid-flow-col auto-cols-[minmax(82px,1fr)] gap-1.5 h-full">
            {deployableUnits.map((cfg) => {
              const cost = cfg.resourceCost;
              const affordable = canCommand && resCurrent >= cost && shipCount + 1 <= shipCap;
              const sprite = getUnitSpriteUrl(cfg.unitClass);
              const label = cfg.displayName || formatUnitClassName(cfg.unitClass);
              const accentHex = cfg.isHarvester ? '#34d399' : seatColor;

              return (
                <button
                  key={cfg.unitClass}
                  type="button"
                  disabled={!affordable}
                  onClick={() => onDeployUnit(cfg.unitClass)}
                  title={`${label} (${cfg.weightClass}W${cfg.isHarvester ? ' · Harvester' : ''}) — $${cost}`}
                  className="h-[60px] px-1.5 py-1 rounded-lg border bg-white/[0.03] hover:bg-white/[0.09] disabled:opacity-35 disabled:cursor-not-allowed flex flex-col items-center justify-between transition cursor-pointer"
                  style={{
                    borderColor: affordable ? `${accentHex}77` : 'rgba(255,255,255,0.08)',
                  }}
                >
                  <div className="w-6 h-6 flex items-center justify-center shrink-0">
                    {sprite ? (
                      <img
                        src={sprite}
                        alt={label}
                        className="w-6 h-6 object-contain"
                        draggable={false}
                      />
                    ) : (
                      <IconShield size={14} className="text-cyan-300" />
                    )}
                  </div>
                  <span className="font-display text-[9px] font-bold uppercase tracking-tight text-slate-100 leading-none truncate w-full text-center">
                    {label}
                  </span>
                  <span className="font-mono text-[9px] font-bold leading-none text-amber-300">
                    ${cost}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
};
