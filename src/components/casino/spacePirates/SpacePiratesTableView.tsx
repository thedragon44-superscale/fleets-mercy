// src/components/casino/spacePirates/SpacePiratesTableView.tsx
import React, { useCallback, useEffect, useRef, useState } from 'react';
import { spAudio } from '../../../audio/spacePiratesAudio';
import { useSpacePiratesSocket } from '../../../hooks/useSpacePiratesSocket';
import { SPConfigResponse, fetchSPConfig } from '../../../services/clusterService';
import { PlayerSession, formatCents } from '../../../services/walletService';
import { IconCrown } from '../../common/TacticalIcons';
import { DeployControlDeck } from './DeployControlDeck';
import {
  SEAT_COLORS,
  SPBossBannerEvent,
  SpacePiratesViewport,
} from './SpacePiratesViewport';
import { TableSeatsHUD } from './TableSeatsHUD';

export interface SpacePiratesTableViewProps {
  tableId: string;
  player: PlayerSession;
  onBalanceSync: (balanceCents: number) => void;
  onExitToLobby: () => void;
}

export const SpacePiratesTableView: React.FC<SpacePiratesTableViewProps> = ({
  tableId,
  player,
  onBalanceSync,
  onExitToLobby,
}) => {
  const [config, setConfig] = useState<SPConfigResponse | null>(null);
  const [configError, setConfigError] = useState<string | null>(null);
  const [bossBanner, setBossBanner] = useState<SPBossBannerEvent | null>(null);
  const [deckHeight, setDeckHeight] = useState<number>(132);
  const deckWrapRef = useRef<HTMLDivElement | null>(null);
  const bossBannerTimerRef = useRef<number | null>(null);

  useEffect(() => {
    const el = deckWrapRef.current;
    if (!el) return;
    const syncDeckHeight = () => {
      const h = Math.ceil(el.getBoundingClientRect().height);
      if (h > 0) setDeckHeight(h);
    };
    syncDeckHeight();
    const ro = new ResizeObserver(syncDeckHeight);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const handleBossBanner = useCallback((ev: SPBossBannerEvent) => {
    setBossBanner(ev);
    if (bossBannerTimerRef.current !== null) {
      window.clearTimeout(bossBannerTimerRef.current);
    }
    const ttlMs = ev.kind === 'jackpot' ? 3800 : ev.kind === 'spawn' ? 2800 : 2200;
    bossBannerTimerRef.current = window.setTimeout(() => {
      setBossBanner(null);
      bossBannerTimerRef.current = null;
    }, ttlMs);
  }, []);

  useEffect(() => {
    return () => {
      if (bossBannerTimerRef.current !== null) {
        window.clearTimeout(bossBannerTimerRef.current);
      }
    };
  }, []);

  const {
    status,
    latestStateRef,
    consumeLatestSnapshot,
    hud,
    mySeat,
    joinSeat,
    leaveSeat,
    setMultiplier,
    deployUnit,
  } = useSpacePiratesSocket(tableId, player.id);

  // Load Space Pirates config for this table (matches live room's frozen startup snapshot)
  useEffect(() => {
    let active = true;
    fetchSPConfig(tableId)
      .then((cfg) => {
        if (active) setConfig(cfg);
      })
      .catch((err) => {
        if (active) {
          setConfigError(err instanceof Error ? err.message : 'Failed to load Space Pirates config');
        }
      });
    return () => {
      active = false;
    };
  }, [tableId]);

  // Debounce root App balance sync so combat wallet updates don't re-render the root App tree on every shot/kill
  const latestSeatBalanceRef = useRef<number | null>(null);
  const lastSyncedBalanceRef = useRef<number>(player.balanceCents);
  const onBalanceSyncRef = useRef(onBalanceSync);
  onBalanceSyncRef.current = onBalanceSync;

  useEffect(() => {
    if (!mySeat) return;
    latestSeatBalanceRef.current = mySeat.balanceCents;
    if (mySeat.balanceCents === lastSyncedBalanceRef.current) return;

    const timer = window.setTimeout(() => {
      if (
        latestSeatBalanceRef.current !== null &&
        latestSeatBalanceRef.current !== lastSyncedBalanceRef.current
      ) {
        lastSyncedBalanceRef.current = latestSeatBalanceRef.current;
        onBalanceSyncRef.current(latestSeatBalanceRef.current);
      }
    }, 1500);

    return () => window.clearTimeout(timer);
  }, [mySeat]);

  // Start Pit CC0 background music on table entry; fade out cleanly on exit
  useEffect(() => {
    spAudio.startBGM('pit');
    return () => {
      spAudio.stopBGM();
    };
  }, [tableId]);

  const handleJoinSeat = useCallback(
    (seatIndex: number) => {
      spAudio.unlock();
      spAudio.playSeatJoin();
      joinSeat(player.id, seatIndex);
    },
    [joinSeat, player.id]
  );

  const handleLeaveSeat = useCallback(() => {
    spAudio.playSeatLeave();
    leaveSeat();
  }, [leaveSeat]);

  const handleSelectMultiplier = useCallback(
    (mult: number) => {
      spAudio.unlock();
      spAudio.playBetChange(mult);
      setMultiplier(mult);
    },
    [setMultiplier]
  );

  const handleDeployUnit = useCallback(
    (unitClass: string) => {
      spAudio.unlock();
      const unitCfg = config?.units?.[`player:${unitClass}`];
      spAudio.playDeployUnit(unitCfg?.weightClass ?? 2, mySeat?.activeMultiplier ?? 1);
      deployUnit(unitClass);
    },
    [config, deployUnit, mySeat]
  );

  // Flush final wallet balance up to App immediately when exiting the table
  useEffect(() => {
    return () => {
      if (
        latestSeatBalanceRef.current !== null &&
        latestSeatBalanceRef.current !== lastSyncedBalanceRef.current
      ) {
        lastSyncedBalanceRef.current = latestSeatBalanceRef.current;
        onBalanceSyncRef.current(latestSeatBalanceRef.current);
      }
    };
  }, []);

  return (
    <div className="fixed inset-0 w-screen h-screen bg-slate-950 overflow-hidden select-none">
      {/* Full-window deep-space canvas (nebula + starfield span 100% of window; arena fits cleanly above bottom deck) */}
      <div className="absolute inset-0">
        <SpacePiratesViewport
          latestStateRef={latestStateRef}
          consumeLatestSnapshot={consumeLatestSnapshot}
          resources={config?.resources || {}}
          mySeatIndex={mySeat ? mySeat.seatIndex : null}
          onBossBanner={handleBossBanner}
          bottomInsetPx={deckHeight}
        />
      </div>

      {configError && (
        <div className="absolute top-0 inset-x-0 z-40 px-4 py-1.5 bg-rose-500/20 backdrop-blur-md border-b border-rose-500/40 text-rose-300 text-xs font-mono text-center">
          {configError}
        </div>
      )}

      {/* Playable Arena Overlay Region (sits cleanly above DeployControlDeck) */}
      <div
        className="pointer-events-none absolute inset-x-0 top-0 z-20"
        style={{ bottom: deckHeight }}
      >
        {/* Non-blocking Boss Entrance / Jackpot Celebration / Escaped Banner */}
        {bossBanner && (
          <div className="pointer-events-none absolute inset-x-0 top-14 z-30 flex justify-center px-4 animate-menu-in">
            {bossBanner.kind === 'spawn' && (
              <div className="px-6 py-3 rounded-2xl bg-[#1a0710]/90 backdrop-blur-md border-2 border-rose-400/75 shadow-[0_0_40px_rgba(244,63,94,0.45)] flex items-center gap-3">
                <IconCrown size={22} className="text-amber-300 shrink-0 animate-pulse" />
                <div className="text-center">
                  <div className="font-display text-lg sm:text-2xl font-extrabold uppercase tracking-[0.18em] text-rose-200 leading-tight">
                    Jackpot Boss Incoming
                  </div>
                  <div className="text-[11px] font-mono uppercase tracking-[0.14em] text-amber-300/90">
                    House Flagship Entering The Pit — Claim The Bounty
                  </div>
                </div>
                <IconCrown size={22} className="text-amber-300 shrink-0 animate-pulse" />
              </div>
            )}

            {bossBanner.kind === 'jackpot' && (
              <div className="px-7 py-3.5 rounded-2xl bg-[#1b1404]/92 backdrop-blur-md border-2 border-amber-400/85 shadow-[0_0_48px_rgba(251,191,36,0.5)] flex items-center gap-3.5">
                <IconCrown size={24} className="text-amber-300 shrink-0" />
                <div className="text-center">
                  <div className="font-display text-xl sm:text-2xl font-extrabold uppercase tracking-[0.16em] text-amber-300 leading-tight">
                    {bossBanner.isOwnSeat ? 'You Claimed The Jackpot!' : 'Jackpot Boss Defeated!'}
                  </div>
                  <div className="mt-0.5 flex items-center justify-center gap-2 font-mono text-xs sm:text-sm">
                    <span
                      className="font-bold"
                      style={{ color: SEAT_COLORS[bossBanner.seatIndex] ?? '#fde047' }}
                    >
                      {bossBanner.winnerName}
                    </span>
                    <span className="text-slate-400">won</span>
                    <span className="font-extrabold text-emerald-300 text-sm sm:text-base">
                      +{formatCents(bossBanner.payoutCents)}
                    </span>
                    {bossBanner.multiplier > 1 && (
                      <span className="px-1.5 py-0.25 rounded bg-amber-400/20 border border-amber-300/50 text-amber-200 text-[11px] font-bold">
                        {bossBanner.multiplier}x
                      </span>
                    )}
                  </div>
                </div>
                <IconCrown size={24} className="text-amber-300 shrink-0" />
              </div>
            )}

            {bossBanner.kind === 'escaped' && (
              <div className="px-5 py-2.5 rounded-xl bg-[#090e1c]/90 backdrop-blur-md border border-slate-500/55 shadow-[0_0_24px_rgba(15,23,42,0.75)] text-center">
                <div className="font-display text-base font-bold uppercase tracking-[0.16em] text-slate-200">
                  Boss Escaped
                </div>
                <div className="text-[10px] font-mono uppercase tracking-[0.14em] text-amber-300/80">
                  Flagship Warped Out — Boss Meter Reset
                </div>
              </div>
            )}
          </div>
        )}

        <TableSeatsHUD
          seats={hud.seats}
          myPlayerId={player.id}
          isSeated={!!mySeat}
          onJoinSeat={handleJoinSeat}
        />
      </div>

      {/* Floating Translucent Deploy Control Deck over bottom of full-window space canvas */}
      <div ref={deckWrapRef} className="absolute inset-x-0 bottom-0 z-30">
        <DeployControlDeck
          status={status}
          hud={hud}
          mySeat={mySeat}
          fallbackBalanceCents={player.balanceCents}
          config={config}
          onJoinAnySeat={() => handleJoinSeat(-1)}
          onLeaveSeat={handleLeaveSeat}
          onExitToLobby={onExitToLobby}
          onSelectMultiplier={handleSelectMultiplier}
          onDeployUnit={handleDeployUnit}
        />
      </div>
    </div>
  );
};
