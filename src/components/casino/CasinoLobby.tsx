// src/components/casino/CasinoLobby.tsx
// Player-facing Casino Suite Hub: choose a casino game to play, view rules & payouts, and track your wallet ledger.
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { SPConfigResponse, fetchSPConfig } from '../../services/clusterService';
import {
  LedgerEntry,
  PlayerSession,
  fetchWallet,
  formatCents,
} from '../../services/walletService';
import { MenuHeader } from '../common/MenuHeader';
import { MenuSpaceBackdrop } from '../common/MenuSpaceBackdrop';
import {
  IconArrowRight,
  IconBook,
  IconCasino,
  IconCrown,
  IconRefresh,
  IconWallet,
} from '../common/TacticalIcons';
import { SpacePiratesRulesModal } from './spacePirates/SpacePiratesRulesModal';
import { WalletLedgerPanel } from './WalletLedgerPanel';
import flagshipImg from '../../assets/flagship.png';

export interface CasinoLobbyProps {
  player: PlayerSession;
  onBalanceSync: (balanceCents: number) => void;
  onOpenSpacePirates: (tableId: string) => void;
  onBackToMenu: () => void;
}

export const CasinoLobby: React.FC<CasinoLobbyProps> = ({
  player,
  onBalanceSync,
  onOpenSpacePirates,
  onBackToMenu,
}) => {
  const [config, setConfig] = useState<SPConfigResponse | null>(null);
  const [ledger, setLedger] = useState<LedgerEntry[]>([]);
  const [balanceCents, setBalanceCents] = useState<number>(player.balanceCents);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);
  const [rulesModalOpen, setRulesModalOpen] = useState<boolean>(false);

  const isAdmin = player.role === 'house_admin';

  const refreshLobbyData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [walletRes, spCfg] = await Promise.all([
        fetchWallet(player.id),
        fetchSPConfig('sp-table-1'),
      ]);
      setBalanceCents(walletRes.wallet.balanceCents);
      onBalanceSync(walletRes.wallet.balanceCents);
      setLedger(walletRes.ledger);
      setConfig(spCfg);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load Casino Suite data');
    } finally {
      setLoading(false);
    }
  }, [player.id, onBalanceSync]);

  useEffect(() => {
    refreshLobbyData();
  }, [refreshLobbyData]);

  const { maxBossPayoutCents, enabledPlayerUnitsCount } = useMemo(() => {
    if (!config) return { maxBossPayoutCents: 0, enabledPlayerUnitsCount: 0 };
    const allUnits = Object.values(config.units || {}).filter((u) => u.isEnabled);
    const bosses = allUnits.filter((u) => u.factionRole === 'house_boss');
    const maxBossBase = bosses.reduce((m, u) => Math.max(m, u.baseBountyCents), 0);
    const maxMult = Math.max(...(config.ruleset.allowedMultipliers || [1]), 1);
    return {
      maxBossPayoutCents: maxBossBase * maxMult,
      enabledPlayerUnitsCount: allUnits.filter((u) => u.factionRole === 'player').length,
    };
  }, [config]);

  return (
    <div className="fixed inset-0 w-screen h-screen bg-[#050811] text-slate-100 flex flex-col overflow-hidden select-none">
      <MenuSpaceBackdrop accentTint="amber" />

      <MenuHeader
        title="Fleet's Mercy — Casino Suite"
        subtitle="Select a Casino Game · Everyone vs. The House"
        accent="amber"
        icon={<IconCasino size={18} />}
        backLabel="Command Bridge"
        onBack={onBackToMenu}
        rightSlot={
          <>
            <div className="px-3.5 py-1.5 rounded-xl glass-recessed flex items-center gap-3">
              <div className="w-7 h-7 rounded-lg bg-emerald-500/12 border border-emerald-400/30 text-emerald-300 flex items-center justify-center">
                <IconWallet size={14} />
              </div>
              <div className="text-right">
                <div className="flex items-center justify-end gap-1.5">
                  <span className="text-[10px] font-semibold text-slate-300">
                    {player.username}
                  </span>
                  {isAdmin && (
                    <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-500/15 border border-amber-400/45 text-amber-300 text-[9px] font-mono font-bold uppercase">
                      <IconCrown size={9} />
                      Admin
                    </span>
                  )}
                </div>
                <div className="font-mono text-sm font-bold text-emerald-300 leading-tight">
                  {formatCents(balanceCents)}
                </div>
              </div>
            </div>

            <button
              type="button"
              onClick={refreshLobbyData}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-white/[0.04] hover:bg-white/[0.09] border border-white/[0.1] text-slate-200 text-xs font-semibold cursor-pointer transition"
            >
              <IconRefresh size={13} className={loading ? 'animate-spin' : ''} />
              <span className="hidden sm:inline">Refresh</span>
            </button>
          </>
        }
      />

      <main className="relative z-10 flex-1 min-h-0 overflow-y-auto casino-scroll @container">
        <div className="max-w-6xl mx-auto w-full px-5 py-5 flex flex-col gap-5 animate-menu-in">
          {error && (
            <div className="shrink-0 p-3 rounded-xl bg-rose-500/12 border border-rose-400/45 text-rose-200 text-xs font-mono">
              {error}
            </div>
          )}

          {/* Game Selection + Personal Wallet Ledger */}
          <section className="grid grid-cols-1 @4xl:grid-cols-12 gap-5 items-start">
            {/* Left: Available Casino Games */}
            <div className="@4xl:col-span-7 flex flex-col gap-4">
              <div className="flex items-center justify-between px-0.5">
                <span className="text-[10px] font-mono font-bold uppercase tracking-[0.16em] text-amber-300/90">
                  Available Casino Games
                </span>
                <span className="text-[10px] font-mono text-slate-500">
                  More House Games Coming Soon
                </span>
              </div>

              {/* Game Card 1: Space Pirates */}
              <div className="relative overflow-hidden p-5 sm:p-6 rounded-2xl glass-panel-elevated tactical-corners tactical-corners-amber flex flex-col justify-between gap-4">
                <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_65%_75%_at_90%_15%,rgba(34,211,238,0.12),transparent_60%),radial-gradient(ellipse_55%_65%_at_15%_90%,rgba(251,191,36,0.1),transparent_60%)]" />
                <img
                  src={flagshipImg}
                  alt=""
                  aria-hidden="true"
                  className="pointer-events-none absolute -right-2 top-5 w-28 h-28 object-contain rotate-[58deg] opacity-25 drop-shadow-[0_0_20px_rgba(251,191,36,0.4)]"
                />

                <div className="relative z-10">
                  <div className="flex flex-wrap items-center justify-between gap-2 mb-2.5">
                    <span className="px-2.5 py-0.5 rounded-full bg-cyan-500/12 border border-cyan-400/35 text-cyan-300 text-[10px] font-mono font-bold uppercase tracking-[0.12em]">
                      60Hz Multiplayer Raid · 4 Seats
                    </span>
                    <span className="inline-flex items-center gap-1.5 text-[10px] font-mono font-bold text-emerald-300">
                      <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
                      TABLE LIVE
                    </span>
                  </div>

                  <h2 className="font-display text-2xl sm:text-3xl font-bold text-white uppercase tracking-[0.07em] mb-1.5">
                    Space Pirates — Pit #1
                  </h2>
                  <p className="text-xs sm:text-sm text-slate-300/90 leading-relaxed mb-4 max-w-lg">
                    Deploy autonomous strike fleets from your corner bay, outmaneuver drifting
                    celestial hazards, and claim last-hit bounties from House harvesters, escorts,
                    and the Jackpot Flagship Boss.
                  </p>

                  {config && (
                    <div className="grid grid-cols-3 gap-2 p-3 rounded-xl glass-recessed text-center">
                      <div>
                        <div className="text-[9px] font-mono uppercase tracking-wider text-slate-400">
                          Multipliers
                        </div>
                        <div className="font-mono text-xs font-bold text-cyan-300 mt-0.5">
                          {config.ruleset.allowedMultipliers.map((m) => `${m}x`).join(' · ')}
                        </div>
                      </div>
                      <div className="border-x border-white/[0.07] px-2">
                        <div className="text-[9px] font-mono uppercase tracking-wider text-slate-400">
                          Deployable Hulls
                        </div>
                        <div className="font-mono text-xs font-bold text-slate-100 mt-0.5">
                          {enabledPlayerUnitsCount} Classes
                        </div>
                      </div>
                      <div>
                        <div className="text-[9px] font-mono uppercase tracking-wider text-slate-400">
                          Max Boss Payout
                        </div>
                        <div className="font-mono text-xs font-bold text-amber-300 mt-0.5">
                          {formatCents(maxBossPayoutCents)}
                        </div>
                      </div>
                    </div>
                  )}
                </div>

                <div className="relative z-10 flex flex-wrap items-center gap-2.5">
                  <button
                    type="button"
                    onClick={() => onOpenSpacePirates('sp-table-1')}
                    className="flex-1 min-w-[200px] py-2.5 px-4 rounded-xl bg-gradient-to-r from-cyan-400 to-sky-400 hover:from-cyan-300 hover:to-sky-300 text-slate-950 font-display text-sm font-bold uppercase tracking-[0.14em] inline-flex items-center justify-center gap-2 cursor-pointer transition-all shadow-[0_8px_24px_rgba(34,211,238,0.25)] active:scale-[0.99]"
                  >
                    <span>Play Space Pirates</span>
                    <IconArrowRight size={15} />
                  </button>

                  <button
                    type="button"
                    onClick={() => setRulesModalOpen(true)}
                    className="py-2.5 px-4 rounded-xl bg-amber-500/12 hover:bg-amber-500/24 border border-amber-400/40 text-amber-200 font-display text-xs font-bold uppercase tracking-[0.12em] inline-flex items-center justify-center gap-1.5 cursor-pointer transition"
                  >
                    <IconBook size={14} />
                    <span>Rules &amp; Units</span>
                  </button>
                </div>
              </div>
            </div>

            {/* Right: Personal Wallet Ledger */}
            <div className="@4xl:col-span-5 flex flex-col gap-4">
              <div className="flex items-center justify-between px-0.5">
                <span className="text-[10px] font-mono font-bold uppercase tracking-[0.16em] text-emerald-300/90">
                  Your Transaction History
                </span>
              </div>
              <WalletLedgerPanel ledger={ledger} loading={loading} />
            </div>
          </section>
        </div>
      </main>

      <SpacePiratesRulesModal
        open={rulesModalOpen}
        onClose={() => setRulesModalOpen(false)}
        config={config}
      />
    </div>
  );
};
