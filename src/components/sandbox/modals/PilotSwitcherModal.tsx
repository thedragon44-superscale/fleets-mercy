// src/components/sandbox/modals/PilotSwitcherModal.tsx
import React from 'react';
import { SQUAD_COLORS, BATTALION_BORDERS } from '../../../utils/groupingColors';

interface FleetUnitSimple {
  id: string;
  type: string;
  squadId?: number;
  battalionId?: number;
}

interface PilotSwitcherModalProps {
  isOpen: boolean;
  onClose: () => void;
  playerUnits: FleetUnitSimple[];
  controlledUnitId: string;
  onSelectUnit: (unitId: string) => void;
  embedded?: boolean;
}

const DEFAULT_SQUAD_BG = '#161922';

const BATTALION_BORDER_MAP: { [key: number]: string } = {
  1: 'border-amber-400/60',
  2: 'border-slate-200/60',
  3: 'border-cyan-400/60',
  4: 'border-purple-400/60',
};
const DEFAULT_BORDER_COLOR = 'border-slate-800';

export const PilotSwitcherModal: React.FC<PilotSwitcherModalProps> = ({
  isOpen,
  onClose,
  playerUnits = [],
  controlledUnitId,
  onSelectUnit,
  embedded = false,
}) => {
  if (!isOpen) return null;

  const rosterBody = (
    <div className="flex-1 overflow-y-auto pr-1 flex flex-col gap-2">
      <p className="text-[9px] text-slate-400 font-medium">
        Select an active sandbox unit below to take direct manual control of its flight path and weapon systems.
      </p>

      <div className="grid grid-cols-1 gap-1.5 mt-1">
        {playerUnits.map((unit) => {
          const isControlled = controlledUnitId === unit.id;
          const squadId = unit.squadId || 0;
          const battalionId = unit.battalionId || 0;

          const squadStyle = SQUAD_COLORS[squadId];
          const bgHex = squadStyle?.hex ? `${squadStyle.hex}22` : DEFAULT_SQUAD_BG;
          const borderCol = BATTALION_BORDER_MAP[battalionId] || DEFAULT_BORDER_COLOR;
          const battalionName = BATTALION_BORDERS[battalionId]?.name || `Battalion-${battalionId}`;

          return (
            <button
              key={unit.id}
              onClick={() => onSelectUnit(unit.id)}
              style={{ backgroundColor: isControlled ? '#38bdf8' : bgHex }}
              className={`p-2.5 rounded-lg border text-left flex items-center justify-between transition-all ${borderCol} ${
                isControlled
                  ? 'text-slate-950 border-white shadow-lg font-black'
                  : 'text-slate-200 hover:bg-slate-800/60'
              }`}
            >
              <div className="flex flex-col gap-0.5 min-w-0 pr-2">
                <div className="text-[10px] font-bold tracking-wide flex items-center gap-2">
                  <span className="truncate">{unit.id}</span>
                  {isControlled && (
                    <span className="text-[7px] bg-slate-950 text-cyan-400 px-1.5 py-0.5 rounded font-black uppercase shrink-0">
                      PILOTING
                    </span>
                  )}
                </div>
                <div className="text-[8px] opacity-80 uppercase flex gap-2">
                  <span>{unit.type}</span>
                  {squadId > 0 && <span>| Sq [{squadId}]</span>}
                  {battalionId > 0 && <span>| {battalionName}</span>}
                </div>
              </div>

              <span className="text-[9px] font-bold uppercase tracking-wider px-2 py-1 rounded bg-black/20 shrink-0">
                {isControlled ? 'Active' : 'Pilot ↗'}
              </span>
            </button>
          );
        })}

        {playerUnits.length === 0 && (
          <div className="text-slate-500 text-[10px] text-center py-8 border border-dashed border-slate-800 rounded-lg">
            No active player units. Spawn one using the Active Unit bar above or the Battlefield tab.
          </div>
        )}
      </div>
    </div>
  );

  if (embedded) {
    return (
      <div className="flex-1 min-h-0 flex flex-col p-3 overflow-hidden font-mono select-none">
        {rosterBody}
      </div>
    );
  }

  return (
    <div
      className="ui-interactive absolute top-4 left-[340px] w-[440px] max-h-[calc(100vh-90px)] bg-[#070c18]/92 border border-cyan-400/35 rounded-xl p-4 z-50 flex flex-col shadow-[0_20px_50px_rgba(0,0,0,0.72)] backdrop-blur-xl overflow-hidden font-mono select-none"
      onMouseDown={(e) => e.stopPropagation()}
      onClick={(e) => e.stopPropagation()}
    >
      <div className="flex justify-between items-center border-b border-white/[0.08] pb-3 mb-3 shrink-0">
        <div>
          <h2 className="font-display text-sm font-bold text-white uppercase tracking-[0.1em]">
            Active Units &amp; Pilot Switcher
          </h2>
          <p className="text-[10px] font-mono text-cyan-300/80 tracking-wider uppercase">
            Direct Cockpit Telemetry &amp; Control Link
          </p>
        </div>

        <button
          onClick={onClose}
          className="bg-white/[0.05] hover:bg-white/[0.12] text-slate-300 hover:text-white border border-white/10 px-3 py-1 rounded-lg font-semibold text-xs uppercase transition-all cursor-pointer"
        >
          Close
        </button>
      </div>

      {rosterBody}
    </div>
  );
};
