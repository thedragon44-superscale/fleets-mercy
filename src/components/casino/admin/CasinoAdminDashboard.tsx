// src/components/casino/admin/CasinoAdminDashboard.tsx
// Compact Casino Admin Dashboard: Pinned slim House Treasury bar + uniform square casino game cards grid.
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  SPAdminConfigResponse,
  adminFetchSPConfig,
  parseDollarsToCents,
} from '../../../services/clusterService';
import {
  PlayerSession,
  WalletSummary,
  adminAdjustWallet,
  adminListPlayers,
  fetchWallet,
  formatCents,
} from '../../../services/walletService';
import { GlassSelect, GlassSelectOption } from '../../common/GlassSelect';
import { MenuHeader } from '../../common/MenuHeader';
import { MenuSpaceBackdrop } from '../../common/MenuSpaceBackdrop';
import { IconCrown, IconRefresh, IconWallet } from '../../common/TacticalIcons';
import {
  SPAAdminConfigResponse,
  adminFetchSPAConfig,
} from '../../../services/spaService';
import { SpacePiratesAdminCard } from './SpacePiratesAdminCard';
import { SpacePiratesArenaAdminCard } from './SpacePiratesArenaAdminCard';

export interface CasinoAdminDashboardProps {
  player: PlayerSession;
  onBalanceSync: (balanceCents: number) => void;
  onBackToMenu: () => void;
}

const QUICK_MINT_PRESETS_CENTS = [1000, 5000, 10000, 50000];

export const CasinoAdminDashboard: React.FC<CasinoAdminDashboardProps> = ({
  player,
  onBalanceSync,
  onBackToMenu,
}) => {
  const [spAdminConfig, setSpAdminConfig] = useState<SPAdminConfigResponse | null>(null);
  const [spaAdminConfig, setSpaAdminConfig] = useState<SPAAdminConfigResponse | null>(null);
  const [allPlayers, setAllPlayers] = useState<WalletSummary[]>([]);
  const [balanceCents, setBalanceCents] = useState<number>(player.balanceCents);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  // Compact Pinned Treasury Bar state
  const [targetUsername, setTargetUsername] = useState<string>(player.username);
  const [amountDollars, setAmountDollars] = useState<string>('50.00');
  const [adminNote, setAdminNote] = useState<string>('House credit issue');
  const [adminBusy, setAdminBusy] = useState<boolean>(false);
  const [adminStatus, setAdminStatus] = useState<string | null>(null);
  const [adminError, setAdminError] = useState<string | null>(null);

  const isAdmin = player.role === 'house_admin';

  const refreshAll = useCallback(async () => {
    if (!isAdmin) return;
    setLoading(true);
    setError(null);
    try {
      const [walletRes, playersList, spCfg, spaCfg] = await Promise.all([
        fetchWallet(player.id),
        adminListPlayers(player.id),
        adminFetchSPConfig(player.id),
        adminFetchSPAConfig().catch(() => null),
      ]);
      setBalanceCents(walletRes.wallet.balanceCents);
      onBalanceSync(walletRes.wallet.balanceCents);
      setAllPlayers(playersList);
      setSpAdminConfig(spCfg);
      setSpaAdminConfig(spaCfg);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load Casino Admin data');
    } finally {
      setLoading(false);
    }
  }, [isAdmin, player.id, onBalanceSync]);

  const refreshSPOnly = useCallback(async () => {
    if (!isAdmin) return;
    const spCfg = await adminFetchSPConfig(player.id);
    setSpAdminConfig(spCfg);
  }, [isAdmin, player.id]);

  const refreshSPAOnly = useCallback(async () => {
    if (!isAdmin) return;
    const spaCfg = await adminFetchSPAConfig();
    setSpaAdminConfig(spaCfg);
  }, [isAdmin]);

  useEffect(() => {
    refreshAll();
  }, [refreshAll]);

  const playerOptions = useMemo<GlassSelectOption[]>(
    () =>
      allPlayers.map((w) => ({
        value: w.username,
        label: w.username,
        badge: w.role === 'house_admin' ? 'Admin' : undefined,
        meta: formatCents(w.balanceCents),
      })),
    [allPlayers]
  );

  const handleAdminAdjust = async (direction: 1 | -1, overrideCents?: number) => {
    setAdminError(null);
    setAdminStatus(null);
    const cents = overrideCents ?? parseDollarsToCents(amountDollars);
    if (cents <= 0) {
      setAdminError('Enter positive USD.');
      return;
    }
    const target = targetUsername.trim();
    if (!target) {
      setAdminError('Select a target account.');
      return;
    }

    setAdminBusy(true);
    try {
      const res = await adminAdjustWallet({
        adminPlayerId: player.id,
        targetUsername: target,
        deltaCents: direction * cents,
        note: adminNote.trim() || (direction > 0 ? 'House mint' : 'House revoke'),
      });
      setAdminStatus(
        `${direction > 0 ? '+' : '-'}${formatCents(cents)} ${target} → ${formatCents(res.balanceCents)}`
      );
      await refreshAll();
    } catch (err) {
      setAdminError(err instanceof Error ? err.message : 'Adjustment failed');
    } finally {
      setAdminBusy(false);
    }
  };

  if (!isAdmin) {
    return (
      <div className="fixed inset-0 w-screen h-screen bg-[#050811] text-slate-100 flex flex-col items-center justify-center gap-4 p-6">
        <div className="text-rose-300 font-display text-xl font-bold uppercase tracking-wider">
          House Admin Access Required
        </div>
        <button
          type="button"
          onClick={onBackToMenu}
          className="px-4 py-2 rounded-xl bg-white/[0.08] border border-white/15 text-xs font-semibold cursor-pointer"
        >
          Return to Command Bridge
        </button>
      </div>
    );
  }

  const totalPlayerFundsCents = allPlayers.reduce((sum, w) => sum + w.balanceCents, 0);

  return (
    <div className="fixed inset-0 w-screen h-screen bg-[#050811] text-slate-100 flex flex-col overflow-hidden select-none">
      <MenuSpaceBackdrop accentTint="amber" />

      <MenuHeader
        title="Casino Admin"
        subtitle="House Treasury · Casino Game Configurations"
        accent="amber"
        icon={<IconCrown size={18} />}
        backLabel="Command Bridge"
        onBack={onBackToMenu}
        rightSlot={
          <>
            <div className="px-3 py-1 rounded-lg glass-recessed flex items-center gap-2">
              <IconWallet size={13} className="text-emerald-400" />
              <span className="font-mono text-xs font-bold text-emerald-300">
                {formatCents(balanceCents)}
              </span>
            </div>

            <button
              type="button"
              onClick={refreshAll}
              className="inline-flex items-center gap-1.5 h-8 px-2.5 rounded-lg bg-white/[0.04] hover:bg-white/[0.09] border border-white/[0.1] text-slate-200 text-xs font-semibold cursor-pointer transition"
            >
              <IconRefresh size={12} className={loading ? 'animate-spin' : ''} />
              <span className="hidden sm:inline">Refresh</span>
            </button>
          </>
        }
      />

      {/* PINNED SLIM HOUSE TREASURY BAR (Always visible at top) */}
      <section className="relative z-20 shrink-0 px-4 py-2 bg-[#070c18]/92 backdrop-blur-xl border-b border-amber-400/25 flex flex-wrap items-center gap-2 text-xs">
        <div className="inline-flex items-center gap-1.5 pr-2 border-r border-white/[0.08] shrink-0">
          <IconCrown size={13} className="text-amber-300" />
          <span className="font-display text-xs font-bold uppercase tracking-[0.1em] text-amber-300">
            Treasury
          </span>
        </div>

        <GlassSelect
          value={targetUsername}
          options={playerOptions}
          onChange={setTargetUsername}
          placeholder="Select account..."
          accent="amber"
          size="sm"
          className="w-44"
          title="Target player wallet"
        />

        <div className="inline-flex items-center gap-1">
          <span className="text-[10px] font-mono text-slate-500">$</span>
          <input
            type="text"
            value={amountDollars}
            onChange={(e) => setAmountDollars(e.target.value)}
            placeholder="50.00"
            aria-label="Amount USD"
            className="w-20 h-7 px-2 rounded-md bg-[#040814]/90 border border-white/10 focus:border-emerald-400/60 focus:outline-none text-emerald-300 font-mono font-bold text-xs"
          />
        </div>

        <div className="inline-flex items-center gap-1">
          {QUICK_MINT_PRESETS_CENTS.map((preset) => (
            <button
              key={preset}
              type="button"
              disabled={adminBusy}
              onClick={() => handleAdminAdjust(1, preset)}
              className="h-7 px-1.5 rounded-md bg-emerald-500/10 hover:bg-emerald-500/22 border border-emerald-400/30 text-emerald-300 text-[10px] font-mono font-bold cursor-pointer transition"
            >
              +${preset / 100}
            </button>
          ))}
        </div>

        <input
          type="text"
          value={adminNote}
          onChange={(e) => setAdminNote(e.target.value)}
          placeholder="Audit note"
          aria-label="Audit note"
          className="w-36 h-7 px-2 rounded-md bg-[#040814]/90 border border-white/10 focus:border-white/25 focus:outline-none text-slate-200 text-[11px]"
        />

        <div className="inline-flex items-center gap-1">
          <button
            type="button"
            disabled={adminBusy}
            onClick={() => handleAdminAdjust(1)}
            className="h-7 px-2.5 rounded-md bg-emerald-400 hover:bg-emerald-300 disabled:opacity-40 text-slate-950 font-display text-[11px] font-bold uppercase tracking-wider cursor-pointer transition"
          >
            Mint
          </button>
          <button
            type="button"
            disabled={adminBusy}
            onClick={() => handleAdminAdjust(-1)}
            className="h-7 px-2.5 rounded-md bg-rose-500/15 hover:bg-rose-500/28 disabled:opacity-40 border border-rose-400/45 text-rose-200 font-display text-[11px] font-bold uppercase tracking-wider cursor-pointer transition"
          >
            Revoke
          </button>
        </div>

        <div className="ml-auto flex items-center gap-2.5 text-[10px] font-mono">
          {adminError && <span className="text-rose-300">{adminError}</span>}
          {!adminError && adminStatus && (
            <span className="text-emerald-300">{adminStatus}</span>
          )}
          <span className="text-slate-400 hidden xl:inline">
            {allPlayers.length} Accts ·{' '}
            <strong className="text-emerald-300">{formatCents(totalPlayerFundsCents)}</strong>
          </span>
        </div>
      </section>

      {/* UNIFORM SQUARE CASINO GAME CARDS GRID */}
      <main className="relative z-10 flex-1 min-h-0 overflow-y-auto casino-scroll">
        <div className="max-w-7xl mx-auto w-full px-5 py-5 flex flex-col gap-3.5 animate-menu-in">
          {error && (
            <div className="p-2.5 rounded-lg bg-rose-500/12 border border-rose-400/45 text-rose-200 text-xs font-mono">
              {error}
            </div>
          )}

          <div className="flex items-center justify-between px-0.5">
            <span className="text-[10px] font-mono font-bold uppercase tracking-[0.16em] text-slate-400">
              Casino Games (2 Active)
            </span>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4 gap-4 justify-items-start">
            <SpacePiratesAdminCard
              adminPlayerId={player.id}
              adminConfig={spAdminConfig}
              loading={loading}
              onRefreshConfig={refreshSPOnly}
            />
            <SpacePiratesArenaAdminCard
              adminConfig={spaAdminConfig}
              loading={loading}
              onRefreshConfig={refreshSPAOnly}
            />
          </div>
        </div>
      </main>
    </div>
  );
};
