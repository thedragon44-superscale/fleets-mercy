// src/components/casino/WalletLedgerPanel.tsx
// Compact, independently scrollable wallet audit ledger panel for the Casino Suite.
import React from 'react';
import { LedgerEntry, formatCents } from '../../services/walletService';
import { IconWallet } from '../common/TacticalIcons';

export interface WalletLedgerPanelProps {
  ledger: LedgerEntry[];
  loading: boolean;
  className?: string;
}

const ENTRY_TYPE_META: Record<
  LedgerEntry['entryType'],
  { short: string; cls: string }
> = {
  HOUSE_MINT: {
    short: 'MINT',
    cls: 'bg-emerald-500/14 border-emerald-400/35 text-emerald-300',
  },
  HOUSE_REVOKE: {
    short: 'REVOKE',
    cls: 'bg-rose-500/14 border-rose-400/35 text-rose-300',
  },
  UNIT_DEPLOY: {
    short: 'DEPLOY',
    cls: 'bg-amber-500/14 border-amber-400/35 text-amber-300',
  },
  KILL_PAYOUT: {
    short: 'PAYOUT',
    cls: 'bg-cyan-500/14 border-cyan-400/35 text-cyan-300',
  },
  SESSION_FORFEIT: {
    short: 'FORFEIT',
    cls: 'bg-slate-500/16 border-slate-400/30 text-slate-300',
  },
};

export const WalletLedgerPanel: React.FC<WalletLedgerPanelProps> = ({
  ledger,
  loading,
  className = '',
}) => {
  return (
    <section
      className={`rounded-2xl glass-panel flex flex-col overflow-hidden h-[440px] ${className}`}
    >
      {/* Pinned Compact Header */}
      <div className="shrink-0 px-3.5 py-2.5 bg-white/[0.02] border-b border-white/[0.08] flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 min-w-0">
          <div className="w-7 h-7 rounded-lg bg-emerald-500/12 border border-emerald-400/30 text-emerald-300 flex items-center justify-center shrink-0">
            <IconWallet size={13} />
          </div>
          <h3 className="font-display text-sm font-bold uppercase tracking-[0.09em] text-white truncate">
            Wallet Ledger
          </h3>
          <span className="px-1.5 py-0.5 rounded-full bg-white/[0.05] border border-white/10 text-[10px] font-mono text-slate-300 shrink-0">
            {ledger.length}
          </span>
        </div>
        <span className="text-[9px] font-mono uppercase tracking-wider text-slate-500 shrink-0">
          PG Audit Trail
        </span>
      </div>

      {/* Independently Scrollable Ledger Body */}
      <div className="flex-1 min-h-0 overflow-y-auto overflow-x-auto casino-scroll casino-scroll-panel">
        {loading ? (
          <div className="h-full flex items-center justify-center p-6 text-xs font-mono text-slate-500">
            Loading wallet ledger...
          </div>
        ) : ledger.length === 0 ? (
          <div className="h-full flex items-center justify-center p-6 text-xs font-mono text-slate-500">
            No ledger transactions yet.
          </div>
        ) : (
          <table className="w-full text-left text-[11px] border-collapse">
            <thead className="sticky top-0 z-10 bg-[#080d1a]/95 backdrop-blur-md text-[9px] font-mono uppercase tracking-wider text-slate-400 border-b border-white/[0.08]">
              <tr>
                <th className="px-3 py-2 font-semibold">Event</th>
                <th className="px-2.5 py-2 text-right font-semibold">Delta</th>
                <th className="px-2.5 py-2 text-right font-semibold">Balance</th>
                <th className="px-3 py-2 text-right font-semibold">Time</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-white/[0.05]">
              {ledger.map((row) => {
                const badge = ENTRY_TYPE_META[row.entryType] ?? {
                  short: row.entryType,
                  cls: 'bg-white/[0.06] border-white/15 text-slate-300',
                };
                const created = new Date(row.createdAt);
                const shortTime = created.toLocaleTimeString([], {
                  hour: '2-digit',
                  minute: '2-digit',
                  second: '2-digit',
                });

                return (
                  <tr
                    key={row.ledgerId}
                    className="hover:bg-white/[0.035] transition-colors"
                  >
                    <td className="px-3 py-2 max-w-[165px]">
                      <div className="flex items-center gap-1.5">
                        <span
                          className={`inline-block px-1.5 py-0.25 rounded border text-[9px] font-mono font-bold uppercase leading-tight ${badge.cls}`}
                          title={row.entryType}
                        >
                          {badge.short}
                        </span>
                      </div>
                      {row.note && (
                        <div
                          className="text-[10px] text-slate-400 truncate mt-0.5 leading-tight"
                          title={row.note}
                        >
                          {row.note}
                        </div>
                      )}
                    </td>
                    <td
                      className={`px-2.5 py-2 text-right font-mono font-bold whitespace-nowrap ${
                        row.deltaCents > 0
                          ? 'text-emerald-300'
                          : row.deltaCents < 0
                          ? 'text-rose-400'
                          : 'text-amber-300'
                      }`}
                    >
                      {row.deltaCents > 0 ? '+' : ''}
                      {formatCents(row.deltaCents)}
                    </td>
                    <td className="px-2.5 py-2 text-right font-mono text-slate-300 whitespace-nowrap">
                      {formatCents(row.balanceAfterCents)}
                    </td>
                    <td
                      className="px-3 py-2 text-right font-mono text-[10px] text-slate-500 whitespace-nowrap"
                      title={created.toLocaleString()}
                    >
                      {shortTime}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
    </section>
  );
};
