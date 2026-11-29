// src/components/viewport/ViewportTopBar.tsx
import React from 'react';
import { IconFlask, IconLogout } from '../common/TacticalIcons';

interface ViewportTopBarProps {
  icon?: string;
  title: string;
  subtitle?: string;
  fps: number;
  tickMs?: number;
  playerCount: number;
  enemyCount: number;
  projectileCount?: number;
  // Optional time controls (Sandbox)
  showTimeControls?: boolean;
  simulationSpeed?: number;
  isPaused?: boolean;
  onTimeControl?: (nextPaused: boolean, nextSpeed: number) => void;
  // Optional navigation actions
  onNavigateHome?: () => void;
  onNavigateGarage?: () => void;
  onLogout?: () => void;
  rightSlot?: React.ReactNode;
}

const TIME_SPEEDS = [0.25, 0.5, 1.0, 2.0] as const;

export const ViewportTopBar: React.FC<ViewportTopBarProps> = ({
  title,
  subtitle,
  fps,
  tickMs,
  playerCount,
  enemyCount,
  projectileCount,
  showTimeControls = false,
  simulationSpeed = 1.0,
  isPaused = false,
  onTimeControl,
  onNavigateHome,
  onNavigateGarage,
  onLogout,
  rightSlot,
}) => {
  return (
    <header
      className="ui-interactive relative bg-[#070b15]/88 backdrop-blur-xl border border-white/[0.09] rounded-xl px-3.5 py-2 flex items-center justify-between shadow-[0_10px_28px_rgba(0,0,0,0.45)] shrink-0 gap-3 z-50"
      onMouseDown={(e) => e.stopPropagation()}
      onClick={(e) => e.stopPropagation()}
    >
      <div className="pointer-events-none absolute top-0 left-3 right-3 h-[1px] bg-gradient-to-r from-amber-400/50 via-cyan-400/25 to-transparent" />

      {/* Left: Title & Sector */}
      <div className="flex items-center gap-2.5 shrink-0">
        <div className="w-8 h-8 rounded-lg bg-amber-500/12 border border-amber-400/35 flex items-center justify-center text-amber-300 shadow-[0_0_14px_rgba(251,191,36,0.16)]">
          <IconFlask size={15} />
        </div>
        <div>
          <h1 className="font-display text-sm font-bold tracking-[0.1em] text-white uppercase leading-none">
            {title}
          </h1>
          {subtitle && (
            <p className="text-[10px] font-mono text-slate-400 tracking-wider uppercase mt-0.5">
              {subtitle}
            </p>
          )}
        </div>
      </div>

      {/* Center-Left: Optional Server Time Controls */}
      {showTimeControls && onTimeControl && (
        <div className="flex items-center gap-1 glass-recessed p-1 rounded-lg shrink-0 font-mono">
          <span className="text-[9px] font-bold text-slate-400 px-1.5 uppercase">Time</span>
          {TIME_SPEEDS.map((speed) => (
            <button
              key={speed}
              onClick={() => onTimeControl(false, speed)}
              className={`px-2 py-0.5 rounded-md text-[10px] font-bold uppercase transition-all cursor-pointer ${
                !isPaused && simulationSpeed === speed
                  ? 'bg-cyan-400 text-slate-950 shadow-[0_0_10px_rgba(34,211,238,0.35)]'
                  : 'text-slate-400 hover:text-white hover:bg-white/[0.05]'
              }`}
            >
              {speed}x
            </button>
          ))}
          <button
            onClick={() => onTimeControl(!isPaused, simulationSpeed)}
            className={`px-2.5 py-0.5 rounded-md text-[10px] font-bold uppercase transition-all cursor-pointer ${
              isPaused
                ? 'bg-rose-500 text-white animate-pulse'
                : 'bg-white/[0.06] text-slate-300 hover:text-white hover:bg-white/[0.12]'
            }`}
          >
            {isPaused ? 'PAUSED' : 'PAUSE'}
          </button>
        </div>
      )}

      {/* Center-Right: Live Measured Telemetry */}
      <div className="flex items-center gap-3 glass-recessed px-3 py-1.5 rounded-lg shrink-0 font-mono">
        <span className="text-[10px] text-slate-400">
          FPS <strong className="text-cyan-300">{fps}</strong>
        </span>
        {tickMs !== undefined && (
          <span className="text-[10px] text-slate-400">
            Tick <strong className="text-amber-300">{tickMs.toFixed(1)}ms</strong>
          </span>
        )}
        <span className="text-[10px] text-slate-400">
          Units{' '}
          <strong className="text-emerald-300">{playerCount}</strong>
          <span className="text-slate-600 mx-0.5">/</span>
          <strong className="text-rose-400">{enemyCount}</strong>
        </span>
        {projectileCount !== undefined && (
          <span className="text-[10px] text-slate-400">
            Proj <strong className="text-white">{projectileCount}</strong>
          </span>
        )}
      </div>

      {/* Right: Navigation & Custom Slot */}
      <div className="flex items-center gap-2 shrink-0">
        {rightSlot}
        {onNavigateHome && (
          <button
            onClick={onNavigateHome}
            className="bg-white/[0.05] hover:bg-white/[0.11] text-slate-200 border border-white/10 px-3 py-1 rounded-lg font-semibold text-[11px] uppercase tracking-wide transition-all cursor-pointer"
          >
            Bridge
          </button>
        )}
        {onNavigateGarage && (
          <button
            onClick={onNavigateGarage}
            className="bg-cyan-500/12 hover:bg-cyan-500/24 text-cyan-300 border border-cyan-400/35 px-3 py-1 rounded-lg font-semibold text-[11px] uppercase tracking-wide transition-all cursor-pointer"
          >
            Garage
          </button>
        )}
        {onLogout && (
          <button
            onClick={onLogout}
            className="bg-rose-500/12 hover:bg-rose-500/26 text-rose-300 border border-rose-400/35 p-1.5 rounded-lg transition-all cursor-pointer"
            title="Log Out"
          >
            <IconLogout size={13} />
          </button>
        )}
      </div>
    </header>
  );
};
