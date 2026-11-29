// src/components/casino/spacePirates/TableSeatsHUD.tsx
import React from 'react';
import { SPSeatSnapshot } from '../../../parsers/spacePiratesCodec';
import { formatCents } from '../../../services/walletService';
import { SEAT_COLORS } from './SpacePiratesViewport';

export interface TableSeatsHUDProps {
  seats: SPSeatSnapshot[];
  myPlayerId: number;
  isSeated: boolean;
  onJoinSeat: (seatIndex: number) => void;
}

const CORNER_POSITIONS = [
  { label: 'NW · SEAT 1', className: 'top-3 left-3' },
  { label: 'NE · SEAT 2', className: 'top-3 right-3' },
  { label: 'SW · SEAT 3', className: 'bottom-3 left-3' },
  { label: 'SE · SEAT 4', className: 'bottom-3 right-3' },
] as const;

export const TableSeatsHUD: React.FC<TableSeatsHUDProps> = ({
  seats,
  myPlayerId,
  isSeated,
  onJoinSeat,
}) => {
  return (
    <div className="pointer-events-none absolute inset-0 z-20">
      {CORNER_POSITIONS.map((corner, idx) => {
        const seat = seats[idx];
        const color = SEAT_COLORS[idx];
        const occupied = !!seat?.occupied;
        const isMe = occupied && seat.playerId === myPlayerId;

        return (
          <div
            key={idx}
            className={`pointer-events-auto absolute ${corner.className} w-56 px-3.5 py-2.5 rounded-xl bg-[#070c18]/82 backdrop-blur-md border shadow-[0_10px_28px_rgba(0,0,0,0.5)] transition`}
            style={{
              borderColor: occupied ? `${color}${isMe ? 'cc' : '66'}` : 'rgba(255, 255, 255, 0.1)',
              boxShadow: isMe ? `0 0 22px ${color}24` : undefined,
            }}
          >
            <div className="flex items-center justify-between gap-2 mb-1.5">
              <div className="flex items-center gap-2 min-w-0">
                <span
                  className="w-2.5 h-2.5 rounded-full shrink-0"
                  style={{
                    backgroundColor: occupied ? color : '#475569',
                    boxShadow: occupied ? `0 0 8px ${color}aa` : undefined,
                  }}
                />
                <span className="font-display text-sm font-bold tracking-wide truncate text-slate-100">
                  {occupied ? seat.username : corner.label}
                </span>
              </div>
              {isMe && (
                <span
                  className="px-1.5 py-0.5 rounded text-[9px] font-mono font-bold uppercase text-slate-950 shrink-0"
                  style={{ backgroundColor: color }}
                >
                  YOU
                </span>
              )}
            </div>

            {occupied ? (
              <div className="flex items-center justify-between text-xs font-mono text-slate-300">
                <span className="font-bold text-emerald-300">
                  {formatCents(seat.balanceCents)}
                </span>
                <div className="flex items-center gap-2 text-[10px]">
                  <span
                    className="px-1.5 py-0.5 rounded font-bold"
                    style={{ backgroundColor: `${color}22`, color }}
                  >
                    {seat.activeMultiplier}x
                  </span>
                  <span className="text-slate-400">
                    {seat.activeUnitCount} ship{seat.activeUnitCount === 1 ? '' : 's'}
                  </span>
                </div>
              </div>
            ) : (
              <div className="flex items-center justify-between">
                <span className="text-[10px] font-mono uppercase text-slate-500">Empty Bay</span>
                {!isSeated && (
                  <button
                    type="button"
                    onClick={() => onJoinSeat(idx)}
                    className="px-2.5 py-0.5 rounded-md font-display text-xs font-bold uppercase tracking-wider text-slate-950 cursor-pointer transition hover:brightness-110"
                    style={{ backgroundColor: color }}
                  >
                    Sit Here
                  </button>
                )}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
};
