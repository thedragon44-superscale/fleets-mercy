// src/components/casino/admin/SpacePiratesAnalyticsPanel.tsx
// Authoritative PostgreSQL RTP, House Net P&L, Live Room Seats & Recent Sessions panel for Casino Admin.
import React, { useCallback, useEffect, useState } from 'react';
import {
  SPAnalyticsResponse,
  SPAnalyticsWindow,
  adminFetchSPAnalytics,
  adminResetSPRoom,
} from '../../../services/clusterService';
import { formatCents } from '../../../services/walletService';
import { IconRefresh } from '../../common/TacticalIcons';

export interface SpacePiratesAnalyticsPanelProps {
  adminPlayerId: number;
}

function formatSignedCents(cents: number): string {
  if (cents > 0) return `+${formatCents(cents)}`;
  if (cents < 0) return `-${formatCents(Math.abs(cents))}`;
  return formatCents(0);
}

const WindowSummaryCard: React.FC<{
  title: string;
  win: SPAnalyticsWindow;
  targetRtpPct: number;
}> = ({ title, win, targetRtpPct }) => {
  const netCls =
    win.houseNetCents > 0
      ? 'text-emerald-300'
      : win.houseNetCents < 0
      ? 'text-rose-300'
      : 'text-slate-300';
  const rtpDelta = win.totalWageredCents > 0 ? win.realizedRtpPct - targetRtpPct : 0;

  return (
    <div className="rounded-xl bg-[#040814]/60 border border-white/[0.08] p-3 flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2 pb-1 border-b border-white/[0.06]">
        <span className="font-display text-xs font-bold uppercase tracking-wider text-amber-300">
          {title}
        </span>
        <span className="text-[10px] font-mono text-slate-400">
          {win.totalDeploys.toLocaleString()} deploys · {win.totalKills.toLocaleString()} kills
        </span>
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 font-mono">
        <div className="p-2 rounded-lg bg-white/[0.025] border border-white/[0.05]">
          <div className="text-[9px] uppercase text-slate-500">Wagered</div>
          <div className="text-xs font-bold text-slate-100 mt-0.5">
            {formatCents(win.totalWageredCents)}
          </div>
        </div>
        <div className="p-2 rounded-lg bg-white/[0.025] border border-white/[0.05]">
          <div className="text-[9px] uppercase text-slate-500">Paid Out</div>
          <div className="text-xs font-bold text-cyan-300 mt-0.5">
            {formatCents(win.totalWonCents)}
          </div>
        </div>
        <div className="p-2 rounded-lg bg-white/[0.025] border border-white/[0.05]">
          <div className="text-[9px] uppercase text-slate-500">House Net</div>
          <div className={`text-xs font-bold mt-0.5 ${netCls}`}>
            {formatSignedCents(win.houseNetCents)}
          </div>
        </div>
        <div className="p-2 rounded-lg bg-white/[0.025] border border-white/[0.05]">
          <div className="text-[9px] uppercase text-slate-500">Realized RTP</div>
          <div className="text-xs font-bold text-amber-300 mt-0.5">
            {win.totalWageredCents > 0 ? `${win.realizedRtpPct.toFixed(2)}%` : '—'}
          </div>
          {win.totalWageredCents > 0 && (
            <div className="text-[9px] text-slate-500">
              {rtpDelta >= 0 ? '+' : ''}
              {rtpDelta.toFixed(1)}% vs {targetRtpPct.toFixed(1)}%
            </div>
          )}
        </div>
      </div>
    </div>
  );
};

export const SpacePiratesAnalyticsPanel: React.FC<SpacePiratesAnalyticsPanelProps> = ({
  adminPlayerId,
}) => {
  const [data, setData] = useState<SPAnalyticsResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);
  const [resetBusyTable, setResetBusyTable] = useState<string | null>(null);
  const [confirmForceTable, setConfirmForceTable] = useState<{
    tableId: string;
    occupiedSeats: number;
  } | null>(null);
  const [resetNotice, setResetNotice] = useState<string | null>(null);

  const loadAnalytics = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await adminFetchSPAnalytics(adminPlayerId);
      setData(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load Space Pirates analytics');
    } finally {
      setLoading(false);
    }
  }, [adminPlayerId]);

  const handleResetRoom = async (tableId: string, force: boolean) => {
    setResetBusyTable(tableId);
    setError(null);
    setResetNotice(null);
    try {
      const res = await adminResetSPRoom(tableId, force);
      if (res.conflict) {
        setConfirmForceTable({
          tableId: res.tableId,
          occupiedSeats: res.occupiedSeats ?? 0,
        });
        return;
      }
      setConfirmForceTable(null);
      setResetNotice(
        res.wasRunning
          ? `Reloaded ${res.tableId} (${res.vacatedSeats ?? 0} seat(s) safely closed). Next connection spawns fresh with saved config.`
          : `${res.tableId} was not running; next connection will use the latest saved config.`
      );
      await loadAnalytics();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to reload room');
    } finally {
      setResetBusyTable(null);
    }
  };

  useEffect(() => {
    loadAnalytics();
  }, [loadAnalytics]);

  const targetRtpPct = ((data?.targetRtpBps || 9200) / 100);

  return (
    <div className="flex flex-col gap-3.5">
      <div className="flex items-center justify-between gap-2">
        <span className="text-[10px] font-mono text-slate-400">
          Authoritative PostgreSQL ledger rollups · Target RTP:{' '}
          <strong className="text-emerald-300">{targetRtpPct.toFixed(1)}%</strong>
        </span>
        <button
          type="button"
          disabled={loading}
          onClick={loadAnalytics}
          className="inline-flex items-center gap-1.5 h-7 px-2.5 rounded-md bg-white/[0.05] hover:bg-white/[0.1] border border-white/10 text-[11px] font-mono text-slate-200 cursor-pointer transition"
        >
          <IconRefresh size={11} className={loading ? 'animate-spin' : ''} />
          <span>Refresh</span>
        </button>
      </div>

      {error && (
        <div className="p-2.5 rounded-lg bg-rose-500/12 border border-rose-400/40 text-rose-200 text-xs font-mono">
          {error}
        </div>
      )}

      {resetNotice && (
        <div className="p-2.5 rounded-lg bg-emerald-500/12 border border-emerald-400/40 text-emerald-200 text-xs font-mono">
          {resetNotice}
        </div>
      )}

      {loading && !data ? (
        <div className="py-10 text-center text-xs font-mono text-slate-500">
          Loading Pit RTP &amp; session analytics...
        </div>
      ) : data ? (
        <>
          <WindowSummaryCard
            title="All-Time Space Pirates Performance"
            win={data.allTime}
            targetRtpPct={targetRtpPct}
          />
          <WindowSummaryCard
            title="Last 24 Hours"
            win={data.last24h}
            targetRtpPct={targetRtpPct}
          />

          {/* Live Active Tables */}
          <div className="rounded-xl bg-[#040814]/60 border border-white/[0.08] p-3 flex flex-col gap-2">
            <div className="flex items-center justify-between gap-2 pb-1 border-b border-white/[0.06]">
              <span className="font-display text-xs font-bold uppercase tracking-wider text-cyan-300">
                Live Active Tables ({data.liveRooms.length})
              </span>
            </div>

            {data.liveRooms.length === 0 ? (
              <div className="py-3 text-center text-[11px] font-mono text-slate-500">
                No active Space Pirates rooms running right now.
              </div>
            ) : (
              <div className="flex flex-col gap-2">
                {data.liveRooms.map((room) => (
                  <div
                    key={room.tableId}
                    className="p-2.5 rounded-lg bg-white/[0.025] border border-white/[0.07] flex flex-col gap-1.5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono">
                      <div className="flex items-center gap-2">
                        <span className="font-bold text-white">{room.tableId}</span>
                        <span className="px-1.5 py-0.25 rounded bg-cyan-500/12 border border-cyan-400/30 text-cyan-300 text-[9px]">
                          {room.occupiedSeats}/4 seated · {room.connectedClients} ws
                        </span>
                        {room.bossActive && (
                          <span className="px-1.5 py-0.25 rounded bg-rose-500/20 border border-rose-400/50 text-rose-200 text-[9px] font-bold">
                            BOSS ACTIVE
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2">
                        <span className="text-[10px] text-slate-400">
                          Boss Meter: {formatCents(room.bossMeterCurrentCents)} /{' '}
                          {formatCents(room.bossMeterThresholdCents)} · RTP{' '}
                          {(room.targetRtpBps / 100).toFixed(1)}%
                        </span>
                        <button
                          type="button"
                          disabled={resetBusyTable === room.tableId}
                          onClick={() => handleResetRoom(room.tableId, false)}
                          title="Shut down this room so newly saved Admin config edits take effect on next connect"
                          className="h-6 px-2 rounded bg-amber-500/15 hover:bg-amber-500/28 border border-amber-400/40 text-amber-200 text-[10px] font-mono font-bold cursor-pointer transition"
                        >
                          {resetBusyTable === room.tableId ? 'Reloading...' : 'Reload Room'}
                        </button>
                      </div>
                    </div>

                    {confirmForceTable?.tableId === room.tableId && (
                      <div className="flex flex-wrap items-center justify-between gap-2 px-2.5 py-1.5 rounded bg-rose-500/12 border border-rose-400/45 text-[10px] font-mono text-rose-200">
                        <span>
                          {confirmForceTable.occupiedSeats} player(s) currently seated. Force
                          reload will safely close sessions &amp; reconnect clients into fresh
                          config.
                        </span>
                        <div className="flex items-center gap-1.5">
                          <button
                            type="button"
                            disabled={resetBusyTable === room.tableId}
                            onClick={() => handleResetRoom(room.tableId, true)}
                            className="h-6 px-2 rounded bg-rose-500/30 hover:bg-rose-500/45 border border-rose-400/60 text-white font-bold cursor-pointer transition"
                          >
                            Confirm Force Reload
                          </button>
                          <button
                            type="button"
                            onClick={() => setConfirmForceTable(null)}
                            className="h-6 px-2 rounded bg-white/[0.06] hover:bg-white/[0.12] border border-white/10 text-slate-300 cursor-pointer transition"
                          >
                            Cancel
                          </button>
                        </div>
                      </div>
                    )}

                    {room.seats.length > 0 && (
                      <div className="flex flex-wrap gap-1.5 pt-1 border-t border-white/[0.05]">
                        {room.seats.map((s) => {
                          const net = s.totalWonCents - s.totalWageredCents;
                          return (
                            <span
                              key={`${room.tableId}-${s.seatIndex}`}
                              className="px-2 py-0.5 rounded bg-[#070c18] border border-white/[0.08] text-[10px] font-mono text-slate-300"
                            >
                              S{s.seatIndex + 1} <strong className="text-white">{s.username}</strong>{' '}
                              ({s.activeMultiplier}x) · W:{formatCents(s.totalWageredCents)} · P&amp;L:{' '}
                              <span className={net >= 0 ? 'text-emerald-300' : 'text-rose-300'}>
                                {formatSignedCents(net)}
                              </span>
                            </span>
                          );
                        })}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Recent Table Sessions */}
          <div className="rounded-xl bg-[#040814]/60 border border-white/[0.08] overflow-hidden">
            <div className="px-3 py-2 border-b border-white/[0.06] flex items-center justify-between">
              <span className="font-display text-xs font-bold uppercase tracking-wider text-slate-200">
                Recent Table Sessions ({data.recentSessions.length})
              </span>
            </div>
            {data.recentSessions.length === 0 ? (
              <div className="py-5 text-center text-[11px] font-mono text-slate-500">
                No table sessions recorded yet.
              </div>
            ) : (
              <div className="max-h-64 overflow-y-auto overflow-x-auto casino-scroll casino-scroll-panel">
                <table className="w-full text-left text-[11px] font-mono border-collapse">
                  <thead className="sticky top-0 bg-[#070b15]/95 text-[9px] uppercase text-slate-400 border-b border-white/[0.07]">
                    <tr>
                      <th className="px-2.5 py-1.5">Player</th>
                      <th className="px-2 py-1.5">Table</th>
                      <th className="px-2 py-1.5 text-right">Wagered</th>
                      <th className="px-2 py-1.5 text-right">Won</th>
                      <th className="px-2 py-1.5 text-right">House Net</th>
                      <th className="px-2 py-1.5 text-right">Units</th>
                      <th className="px-2.5 py-1.5 text-right">Status</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/[0.05]">
                    {data.recentSessions.map((sess) => {
                      const houseNet = sess.totalWageredCents - sess.totalWonCents;
                      const isLive = !sess.leftAt;
                      return (
                        <tr key={sess.sessionId} className="hover:bg-white/[0.025]">
                          <td className="px-2.5 py-1.5 text-slate-100 font-semibold">
                            {sess.username}
                          </td>
                          <td className="px-2 py-1.5 text-slate-400">{sess.tableId}</td>
                          <td className="px-2 py-1.5 text-right text-slate-200">
                            {formatCents(sess.totalWageredCents)}
                          </td>
                          <td className="px-2 py-1.5 text-right text-cyan-300">
                            {formatCents(sess.totalWonCents)}
                          </td>
                          <td
                            className={`px-2 py-1.5 text-right font-bold ${
                              houseNet > 0
                                ? 'text-emerald-300'
                                : houseNet < 0
                                ? 'text-rose-300'
                                : 'text-slate-400'
                            }`}
                          >
                            {formatSignedCents(houseNet)}
                          </td>
                          <td className="px-2 py-1.5 text-right text-slate-400">
                            {sess.unitsDeployed}
                            {sess.unitsForfeited > 0 && (
                              <span className="text-amber-300"> ({sess.unitsForfeited}f)</span>
                            )}
                          </td>
                          <td className="px-2.5 py-1.5 text-right">
                            {isLive ? (
                              <span className="px-1.5 py-0.25 rounded bg-emerald-500/15 border border-emerald-400/40 text-emerald-300 text-[9px] font-bold">
                                LIVE
                              </span>
                            ) : (
                              <span className="text-[10px] text-slate-500">
                                {new Date(sess.leftAt!).toLocaleTimeString([], {
                                  hour: '2-digit',
                                  minute: '2-digit',
                                })}
                              </span>
                            )}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
};
