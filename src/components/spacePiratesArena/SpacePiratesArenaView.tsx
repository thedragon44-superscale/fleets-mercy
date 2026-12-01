// src/components/spacePiratesArena/SpacePiratesArenaView.tsx
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useSpacePiratesArenaSocket } from '../../hooks/useSpacePiratesArenaSocket';
import { MatchPhase, WinReason } from '../../parsers/spacePiratesArenaCodec';
import { MapDefinition, fetchMaps } from '../../services/mapService';
import {
  LoreAISnapshot,
  SPAConfigSnapshot,
  SPAPlayerLoadout,
  createSPARoom,
  fetchSPAConfig,
  fetchSPALoadouts,
  fetchSPALoreAI,
} from '../../services/spaService';
import { PlayerSession } from '../../services/walletService';
import { ArenaDeployDeck } from './ArenaDeployDeck';
import { MapPickerModal } from '../common/MapPickerModal';
import { ArenaLobbyView } from './ArenaLobbyView';
import { ArenaSeatsHUD } from './ArenaSeatsHUD';
import { ARENA_SEAT_COLORS, ArenaViewport } from './ArenaViewport';

export interface SpacePiratesArenaViewProps {
  player: PlayerSession;
  onExitToMenu: () => void;
  onOpenMapBuilder?: () => void;
}

export const SpacePiratesArenaView: React.FC<SpacePiratesArenaViewProps> = ({
  player,
  onExitToMenu,
  onOpenMapBuilder,
}) => {
  const [config, setConfig] = useState<SPAConfigSnapshot | null>(null);
  const [loadouts, setLoadouts] = useState<SPAPlayerLoadout[]>([]);
  const [arenaMaps, setArenaMaps] = useState<MapDefinition[]>([]);
  const [loreAI, setLoreAI] = useState<LoreAISnapshot | null>(null);
  const [mapPickerOpen, setMapPickerOpen] = useState<boolean>(false);
  const [selectedLoadoutSlot, setSelectedLoadoutSlot] = useState<number>(1);
  const [error, setError] = useState<string | null>(null);

  const [roomId, setRoomId] = useState<string>('');
  const [matchMode, setMatchMode] = useState<'pve' | 'pvp'>('pve');
  const [deckHeight, setDeckHeight] = useState<number>(152);
  const deckWrapRef = useRef<HTMLDivElement | null>(null);

  // Bootstrap Arena config, player Arena loadouts, Arena maps, Lore AI Commanders, and an initial room
  useEffect(() => {
    let active = true;
    Promise.all([
      fetchSPAConfig(),
      fetchSPALoadouts(),
      createSPARoom('pve'),
      fetchMaps('arena'),
      fetchSPALoreAI(false).catch(() => null),
    ])
      .then(([cfg, ld, room, maps, lore]) => {
        if (!active) return;
        setConfig(cfg);
        setLoadouts(ld.loadouts);
        setArenaMaps(maps);
        setLoreAI(lore);
        if (ld.loadouts.length > 0) {
          setSelectedLoadoutSlot(ld.loadouts[0].slotIndex);
        }
        setRoomId(room.roomId);
        setMatchMode(room.mode);
      })
      .catch((err) => {
        if (active) {
          setError(
            err instanceof Error ? err.message : "Failed to initialize Space Pirate's Arena"
          );
        }
      });
    return () => {
      active = false;
    };
  }, []);

  const {
    status,
    latestStateRef,
    consumeLatestSnapshot,
    hud,
    mySeat,
    isHost,
    joinSeat,
    leaveSeat,
    configureSeat,
    setMap,
    selectLoadout,
    startMatch,
    resetMatch,
    deployUnit,
    deploySquad,
  } = useSpacePiratesArenaSocket(roomId, matchMode, player.id);

  useEffect(() => {
    const el = deckWrapRef.current;
    if (!el) return;
    const sync = () => {
      const h = Math.ceil(el.getBoundingClientRect().height);
      if (h > 0) setDeckHeight(h);
    };
    sync();
    const ro = new ResizeObserver(sync);
    ro.observe(el);
    return () => ro.disconnect();
  }, [hud.phase]);

  const activeLoadout = useMemo<SPAPlayerLoadout | null>(() => {
    return loadouts.find((l) => l.slotIndex === selectedLoadoutSlot) || null;
  }, [selectedLoadoutSlot, loadouts]);

  if (error) {
    return (
      <div className="fixed inset-0 bg-[#050811] text-slate-100 flex flex-col items-center justify-center gap-4 p-6">
        <div className="text-rose-300 font-mono text-sm">{error}</div>
        <button
          type="button"
          onClick={onExitToMenu}
          className="px-4 py-2 rounded-xl bg-white/10 hover:bg-white/20 text-xs font-mono uppercase cursor-pointer"
        >
          Back to Main Menu
        </button>
      </div>
    );
  }

  if (!config) {
    return (
      <div className="fixed inset-0 bg-[#050811] text-cyan-300 font-mono text-sm flex items-center justify-center">
        Loading Space Pirate&apos;s Arena...
      </div>
    );
  }

  if (hud.phase === MatchPhase.Lobby) {
    return (
      <>
        <ArenaLobbyView
          playerId={player.id}
          config={config}
          loadouts={loadouts}
          arenaMaps={arenaMaps}
          loreAI={loreAI}
          selectedLoadoutSlot={selectedLoadoutSlot}
          onSelectLoadoutSlot={(slot) => {
            setSelectedLoadoutSlot(slot);
            selectLoadout(slot);
          }}
          onLoadoutSaved={(saved) => {
            setLoadouts((prev) => {
              const next = prev.filter((l) => l.slotIndex !== saved.slotIndex);
              return [...next, saved].sort((a, b) => a.slotIndex - b.slotIndex);
            });
            setSelectedLoadoutSlot(saved.slotIndex);
            selectLoadout(saved.slotIndex);
          }}
          roomId={roomId}
          matchMode={matchMode}
          status={status}
          hud={hud}
          mySeat={mySeat}
          isHost={isHost}
          onJoinSeat={(idx) => joinSeat(player.id, idx, selectedLoadoutSlot)}
          onLeaveSeat={leaveSeat}
          onConfigureSeat={configureSeat}
          onSetMap={setMap}
          onOpenMapPicker={() => setMapPickerOpen(true)}
          onStartMatch={startMatch}
          onExitToMenu={() => {
            leaveSeat();
            onExitToMenu();
          }}
        />

        {mapPickerOpen && (
          <MapPickerModal
            mode="arena"
            initialMapId={hud.mapId}
            subtitle={`Room: ${roomId} · ${matchMode.toUpperCase()} Arena`}
            backLabel="Arena Lobby"
            onBack={() => setMapPickerOpen(false)}
            onLaunch={(pickedMapId) => {
              setMap(pickedMapId);
              setMapPickerOpen(false);
            }}
            onOpenMapBuilder={() => {
              setMapPickerOpen(false);
              onOpenMapBuilder?.();
            }}
          />
        )}
      </>
    );
  }

  const winnerSeat = hud.winnerSeatIndex >= 0 ? hud.seats[hud.winnerSeatIndex] : null;
  const countdownSec = Math.ceil(hud.countdownTicks / 60);

  return (
    <div className="fixed inset-0 w-screen h-screen bg-slate-950 overflow-hidden select-none">
      <div className="absolute inset-0">
        <ArenaViewport
          latestStateRef={latestStateRef}
          consumeLatestSnapshot={consumeLatestSnapshot}
          resources={config.resources}
          bottomInsetPx={deckHeight}
        />
      </div>

      {/* Playable Arena Overlay */}
      <div
        className="pointer-events-none absolute inset-x-0 top-0 z-20"
        style={{ bottom: deckHeight }}
      >
        <ArenaSeatsHUD
          seats={hud.seats}
          myPlayerId={player.id}
          maxActiveUnitsPerSeat={hud.maxActiveUnitsPerSeat}
        />

        {/* Countdown Overlay */}
        {hud.phase === MatchPhase.Countdown && (
          <div className="absolute inset-0 flex items-center justify-center">
            <div className="px-10 py-6 rounded-3xl bg-[#070b15]/88 backdrop-blur-md border-2 border-cyan-400/70 text-center shadow-[0_0_50px_rgba(34,211,238,0.35)]">
              <div className="text-xs font-mono uppercase tracking-[0.22em] text-cyan-300">
                Arena Launching In
              </div>
              <div className="font-display text-6xl font-extrabold text-white mt-1">
                {countdownSec}
              </div>
            </div>
          </div>
        )}

        {/* Finished Victory Overlay */}
        {hud.phase === MatchPhase.Finished && (
          <div className="pointer-events-auto absolute inset-0 bg-[#03060d]/72 backdrop-blur-sm flex items-center justify-center p-4">
            <div className="w-full max-w-lg p-7 rounded-2xl bg-[#070c18]/95 border border-amber-400/60 text-center shadow-2xl">
              <div className="text-xs font-mono uppercase tracking-[0.2em] text-amber-300">
                {hud.winReason === WinReason.ResourceGoalReached
                  ? 'Capital Victory Goal Reached'
                  : hud.winReason === WinReason.TimeLimitReached
                  ? 'Match Time Limit Reached'
                  : 'Last Commander Standing'}
              </div>
              <h2
                className="font-display text-3xl font-extrabold uppercase tracking-wider mt-1"
                style={{
                  color:
                    hud.winnerSeatIndex >= 0
                      ? ARENA_SEAT_COLORS[hud.winnerSeatIndex]
                      : '#e2e8f0',
                }}
              >
                {winnerSeat ? `${winnerSeat.username} Wins!` : 'Draw Match'}
              </h2>

              <div className="mt-5 flex items-center justify-center gap-3">
                {isHost && (
                  <button
                    type="button"
                    onClick={resetMatch}
                    className="px-5 py-2.5 rounded-xl bg-gradient-to-r from-amber-400 to-orange-500 text-slate-950 font-display text-sm font-bold uppercase tracking-wider cursor-pointer"
                  >
                    Return to Lobby
                  </button>
                )}
                <button
                  type="button"
                  onClick={() => {
                    leaveSeat();
                    onExitToMenu();
                  }}
                  className="px-5 py-2.5 rounded-xl bg-white/10 hover:bg-white/20 text-white font-display text-sm font-bold uppercase tracking-wider cursor-pointer"
                >
                  Main Menu
                </button>
              </div>
            </div>
          </div>
        )}
      </div>

      {/* Bottom Command Deck */}
      <div ref={deckWrapRef} className="absolute inset-x-0 bottom-0 z-30">
        <ArenaDeployDeck
          status={status}
          hud={hud}
          mySeat={mySeat}
          config={config}
          activeLoadout={activeLoadout}
          onDeployUnit={deployUnit}
          onDeploySquad={deploySquad}
          onLeaveMatch={() => {
            leaveSeat();
            onExitToMenu();
          }}
        />
      </div>
    </div>
  );
};
