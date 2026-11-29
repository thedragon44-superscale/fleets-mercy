// src/components/viewport/CanvasToolBar.tsx
import React from 'react';
import { DebugOverlayFlags } from '../../renderer/vectorAssets';

export type CanvasToolMode = 'pilot' | 'spawn' | 'select';

interface CanvasToolBarProps {
  canvasMode: CanvasToolMode;
  onChangeMode: (mode: CanvasToolMode) => void;
  debugFlags: DebugOverlayFlags;
  onToggleDebugFlag: (flag: keyof DebugOverlayFlags) => void;
  isCameraLocked: boolean;
  onToggleCameraLock: () => void;
  zoomPercent: number;
  onResetZoom: () => void;
  // Optional studio drawer toggle buttons
  activeStudioTab?: 'inspector' | 'pilots' | 'docking' | null;
  onSelectStudioTab?: (tab: 'inspector' | 'pilots' | 'docking') => void;
}

const TOOL_MODES: ReadonlyArray<{ id: CanvasToolMode; label: string }> = [
  { id: 'pilot', label: 'Pilot' },
  { id: 'spawn', label: 'Click-Spawn' },
  { id: 'select', label: 'Pick/Inspect' },
];

const DEBUG_TOGGLES: ReadonlyArray<{ key: keyof DebugOverlayFlags; label: string }> = [
  { key: 'showRanges', label: 'Ranges' },
  { key: 'showVitals', label: 'Vitals/AI' },
  { key: 'showVelocity', label: 'Vel' },
  { key: 'showHitboxes', label: 'Box' },
];

export const CanvasToolBar: React.FC<CanvasToolBarProps> = ({
  canvasMode,
  onChangeMode,
  debugFlags,
  onToggleDebugFlag,
  isCameraLocked,
  onToggleCameraLock,
  zoomPercent,
  onResetZoom,
  activeStudioTab,
  onSelectStudioTab,
}) => {
  return (
    <div
      className="ui-interactive absolute top-3 left-1/2 -translate-x-1/2 flex flex-wrap items-center gap-1.5 bg-[#070c18]/88 border border-white/[0.1] rounded-xl px-2.5 py-1.5 z-40 backdrop-blur-xl shadow-[0_12px_32px_rgba(0,0,0,0.55)] font-mono"
      onMouseDown={(e) => e.stopPropagation()}
      onClick={(e) => e.stopPropagation()}
    >
      {/* Interaction Mode */}
      <div className="flex items-center gap-1 pr-2 border-r border-white/[0.08]">
        {TOOL_MODES.map((mode) => (
          <button
            key={mode.id}
            onClick={() => onChangeMode(mode.id)}
            className={`px-2 py-0.5 rounded-md text-[9px] font-bold uppercase transition-all cursor-pointer ${
              canvasMode === mode.id
                ? 'bg-amber-400 text-slate-950'
                : 'bg-white/[0.05] text-slate-300 hover:text-white'
            }`}
          >
            {mode.label}
          </button>
        ))}
      </div>

      {/* Debug Overlays */}
      <div className="flex items-center gap-1 pr-2 border-r border-white/[0.08]">
        {DEBUG_TOGGLES.map((item) => (
          <button
            key={item.key}
            onClick={() => onToggleDebugFlag(item.key)}
            className={`px-2 py-0.5 rounded-md text-[9px] font-bold uppercase transition-all border cursor-pointer ${
              debugFlags[item.key]
                ? 'bg-cyan-500/18 text-cyan-300 border-cyan-400/50'
                : 'bg-white/[0.03] text-slate-500 border-white/[0.07] hover:text-slate-300'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      {/* Camera Lock & Zoom */}
      <div className={`flex items-center gap-1 ${onSelectStudioTab ? 'pr-2 border-r border-white/[0.08]' : ''}`}>
        <button
          onClick={onToggleCameraLock}
          title="Toggle camera follow (Middle-click drag pans freely)"
          className={`px-2 py-0.5 rounded-md text-[9px] font-bold uppercase transition-all border cursor-pointer ${
            isCameraLocked
              ? 'bg-emerald-500/18 text-emerald-300 border-emerald-400/45'
              : 'bg-white/[0.03] text-amber-300 border-amber-400/45'
          }`}
        >
          {isCameraLocked ? 'Cam: Lock' : 'Cam: Free'}
        </button>
        <button
          onClick={onResetZoom}
          title="Reset zoom to 100% (Mouse wheel zooms)"
          className="px-2 py-0.5 rounded-md text-[9px] font-bold bg-white/[0.04] text-slate-300 border border-white/[0.08] hover:text-white cursor-pointer"
        >
          {zoomPercent}%
        </button>
      </div>

      {/* Right-Docked Studio Drawer Triggers */}
      {onSelectStudioTab && (
        <div className="flex items-center gap-1">
          {(
            [
              { id: 'inspector', label: 'Specs' },
              { id: 'pilots', label: 'Pilots' },
              { id: 'docking', label: 'Docking' },
            ] as const
          ).map((tab) => {
            const isOpen = activeStudioTab === tab.id;
            return (
              <button
                key={tab.id}
                onClick={() => onSelectStudioTab(tab.id)}
                className={`px-2 py-0.5 rounded-md text-[9px] font-bold uppercase transition-all border cursor-pointer ${
                  isOpen
                    ? 'bg-cyan-400 text-slate-950 border-cyan-300'
                    : 'bg-white/[0.05] text-slate-300 border-white/10 hover:text-white'
                }`}
              >
                {tab.label}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
};
