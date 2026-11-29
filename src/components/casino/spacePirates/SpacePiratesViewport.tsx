// src/components/casino/spacePirates/SpacePiratesViewport.tsx
import React, { useEffect, useMemo, useRef } from 'react';
import { spAudio } from '../../../audio/spacePiratesAudio';
import { useSettingsStore } from '../../../config/settingsStore';
import {
  ResourceType,
  SPServerStateSnapshot,
  SPUnitSnapshot,
} from '../../../parsers/spacePiratesCodec';
import { SPResourceConfig } from '../../../services/clusterService';
import { formatCents } from '../../../services/walletService';
import { createViewportRenderer } from '../../../renderer/createRenderer';
import {
  InterpolationSnapshot,
  getInterpolatedUnits,
} from '../../../renderer/interpolation';
import { getUnitSpriteSize } from '../../../renderer/spriteRegistry';
import type { GlowColor } from '../../../renderer/vfxSprites';
import type {
  RenderBeacon,
  RenderCryoCloud,
  RenderFloatingText,
  RenderLegacyRock,
  RenderProjectile,
  RenderUnit,
  RenderUnitLabel,
  ViewportFrameState,
  ViewportRenderer,
} from '../../../renderer/viewportRenderer';

export const SEAT_COLORS = [
  '#22d3ee', // Seat 0 (NW): Cyan
  '#34d399', // Seat 1 (NE): Emerald
  '#fbbf24', // Seat 2 (SW): Amber
  '#c084fc', // Seat 3 (SE): Violet
] as const;

const SEAT_PLUME_COLORS: readonly GlowColor[] = ['cyan', 'emerald', 'amber', 'violet'];

export const HOUSE_COLOR = '#ef4444';

export type SPBossBannerEvent =
  | { kind: 'spawn' }
  | {
      kind: 'jackpot';
      winnerName: string;
      seatIndex: number;
      payoutCents: number;
      multiplier: number;
      isOwnSeat: boolean;
    }
  | { kind: 'escaped' };

export interface SpacePiratesViewportProps {
  latestStateRef: React.MutableRefObject<SPServerStateSnapshot | null>;
  consumeLatestSnapshot?: () => SPServerStateSnapshot | null;
  resources: Record<string, SPResourceConfig>;
  mySeatIndex?: number | null;
  onBossBanner?: (event: SPBossBannerEvent) => void;
  bottomInsetPx?: number;
}

interface TrackedAudioUnit {
  x: number;
  y: number;
  size: number;
  isHouse: boolean;
  isBoss: boolean;
  shieldRatio: number;
}

interface FloatingPayout {
  eventId: number;
  x: number;
  y: number;
  payoutCents: number;
  multiplier: number;
  seatIndex: number;
  wasBoss: boolean;
  bornMs: number;
}

function getSpacePiratesSpriteSize(unitType: string, isBoss: boolean): number {
  if (isBoss) return 112;
  switch (unitType) {
    case 'viper_interceptor':
      return 48;
    case 'assault_gunship':
      return 58;
    case 'cryo_flak':
    case 'command_escort':
    case 'mining_barge':
    case 'plasma_skimmer':
      return 64;
    case 'grav_extractor':
    case 'torpedo_bomber':
      return 74;
    case 'flagship':
      return 92;
    default:
      return getUnitSpriteSize(unitType);
  }
}

function getBetMultiplierTier(mult: number): number {
  if (mult >= 25) return 4;
  if (mult >= 10) return 3;
  if (mult >= 5) return 2;
  if (mult >= 2) return 1;
  return 0;
}

export const SpacePiratesViewport: React.FC<SpacePiratesViewportProps> = ({
  latestStateRef,
  consumeLatestSnapshot,
  resources,
  mySeatIndex = null,
  onBossBanner,
  bottomInsetPx = 0,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const seenPayoutIdsRef = useRef<Set<number>>(new Set());
  const activePopupsRef = useRef<FloatingPayout[]>([]);
  const unitHistoryRef = useRef<InterpolationSnapshot<SPUnitSnapshot>[]>([]);
  const lastSnapTickRef = useRef<number>(-1);
  const lastSnapTimeRef = useRef<number>(0);
  const audioPrimedRef = useRef<boolean>(false);
  const prevProjIdsRef = useRef<Set<string>>(new Set());
  const prevCryoIdsRef = useRef<Set<number>>(new Set());
  const prevAudioUnitsRef = useRef<Map<string, TrackedAudioUnit>>(new Map());
  const prevBossActiveRef = useRef<boolean>(false);
  const lastBossSecondRef = useRef<number>(999);
  const mySeatIndexRef = useRef<number | null>(mySeatIndex);
  const onBossBannerRef = useRef(onBossBanner);
  const bottomInsetRef = useRef<number>(bottomInsetPx);
  const rendererMode = useSettingsStore((s) => s.rendererMode);
  const resolutionScale = useSettingsStore((s) => s.resolutionScale);

  useEffect(() => {
    mySeatIndexRef.current = mySeatIndex;
  }, [mySeatIndex]);

  useEffect(() => {
    onBossBannerRef.current = onBossBanner;
  }, [onBossBanner]);

  useEffect(() => {
    bottomInsetRef.current = bottomInsetPx;
  }, [bottomInsetPx]);

  const colorByResourceEnum = useMemo(() => {
    const map: Record<number, string> = {
      [ResourceType.Metal]: '#94a3b8',
      [ResourceType.Ore]: '#d97706',
      [ResourceType.Isotope]: '#22c55e',
      [ResourceType.PlasmaGas]: '#a855f7',
      [ResourceType.GravitonCore]: '#38bdf8',
    };
    for (const r of Object.values(resources)) {
      map[r.enumCode] = r.colorHex;
    }
    return map;
  }, [resources]);

  const colorMapRef = useRef(colorByResourceEnum);
  useEffect(() => {
    colorMapRef.current = colorByResourceEnum;
  }, [colorByResourceEnum]);

  // Swappable ViewportRenderer (Ultra WebGL2 or Canvas2D per settings) — Single rAF loop
  useEffect(() => {
    const canvas = canvasRef.current;
    const container = containerRef.current;
    if (!canvas || !container) return;

    let destroyed = false;
    let rafId = 0;
    let lastErrLogMs = 0;

    unitHistoryRef.current = [];
    lastSnapTickRef.current = -1;
    lastSnapTimeRef.current = performance.now();
    audioPrimedRef.current = false;

    const renderer: ViewportRenderer = createViewportRenderer();
    renderer.init(canvas, { backgroundColor: '#050811' });

    const syncSize = () => {
      if (destroyed) return;
      const r = container.getBoundingClientRect();
      const w = Math.max(320, Math.floor(r.width));
      const h = Math.max(240, Math.floor(r.height));
      renderer.resize(w, h);
    };
    syncSize();
    const resizeObserver = new ResizeObserver(syncSize);
    resizeObserver.observe(container);

    const renderLoop = () => {
      if (destroyed) return;
      rafId = requestAnimationFrame(renderLoop);

      try {
        const now = performance.now();
        const snap = consumeLatestSnapshot ? consumeLatestSnapshot() : latestStateRef.current;
        const arenaW = snap && snap.arenaWidth > 0 ? snap.arenaWidth : 2800;
        const arenaH = snap && snap.arenaHeight > 0 ? snap.arenaHeight : 1400;
        const resColorMap = colorMapRef.current;

        // 1. 4 Corner Player Deployment Beacons
        const cornerDefs = [
          { x: 150, y: 150, label: 'NW' },
          { x: arenaW - 150, y: 150, label: 'NE' },
          { x: 150, y: arenaH - 150, label: 'SW' },
          { x: arenaW - 150, y: arenaH - 150, label: 'SE' },
        ];
        const beacons: RenderBeacon[] = [];
        for (let idx = 0; idx < 4; idx++) {
          const c = cornerDefs[idx];
          const seat = snap?.seats[idx];
          const occupied = !!seat?.occupied;
          beacons.push({
            x: c.x,
            y: c.y,
            radius: 68,
            color: SEAT_COLORS[idx],
            occupied,
            label: occupied && seat?.username ? seat.username : `${c.label} OPEN`,
          });
        }

        const legacyRocks: RenderLegacyRock[] = [];
        const cryoClouds: RenderCryoCloud[] = [];
        const projectiles: RenderProjectile[] = [];
        const units: RenderUnit[] = [];
        const floatingTexts: RenderFloatingText[] = [];

        if (snap) {
          // 2. Cached Universal Environment Objects (or legacy asteroid fallback)
          if (snap.envObjects.length > 0) {
            renderer.setEnvObjects(snap.envObjects, resColorMap);
          } else {
            renderer.setEnvObjects([], resColorMap);
            for (let i = 0; i < snap.asteroids.length; i++) {
              const rock = snap.asteroids[i];
              legacyRocks.push({
                id: rock.id,
                x: rock.pos.x,
                y: rock.pos.y,
                radius: rock.radius,
                isNode: rock.isNode,
                color: resColorMap[rock.resourceType] || '#94a3b8',
              });
            }
          }

          // 3. Cryo Flak Clouds
          for (let i = 0; i < snap.cryoClouds.length; i++) {
            const cl = snap.cryoClouds[i];
            const ratio =
              cl.maxTicks > 0 ? Math.max(0, Math.min(1, cl.remainingTicks / cl.maxTicks)) : 0.5;
            cryoClouds.push({
              id: cl.id,
              x: cl.pos.x,
              y: cl.pos.y,
              radius: cl.radius,
              ratio,
            });
          }

          // Track tick arrival timestamp for smooth between-tick projectile extrapolation (matches TDM)
          const isNewTick = snap.tick !== lastSnapTickRef.current;
          if (isNewTick) {
            lastSnapTimeRef.current = now;
          }
          const sinceSnapTicks = Math.min(2.5, Math.max(0, (now - lastSnapTimeRef.current) * 0.06));

          // 4. Projectiles (bounded extrapolation + wager multiplier scaling + vivid TDM plasma palette)
          for (let i = 0; i < snap.projectiles.length; i++) {
            const p = snap.projectiles[i];
            const color = p.isHouse ? '#ff2a6d' : SEAT_COLORS[p.seatIndex] ?? '#00f3ff';
            const kind: RenderProjectile['kind'] =
              p.projType === 'cryo'
                ? 'cryo'
                : p.projType === 'torpedo'
                ? 'torpedo'
                : p.projType === 'railgun'
                ? 'railgun'
                : 'laser';
            const radius = p.isHouse ? 3.2 : 3.0 + getBetMultiplierTier(p.betMultiplier) * 0.55;
            projectiles.push({
              x: p.pos.x + p.vel.x * sinceSnapTicks,
              y: p.pos.y + p.vel.y * sinceSnapTicks,
              vx: p.vel.x,
              vy: p.vel.y,
              kind,
              color,
              radius,
            });
          }

          // 5. Units (interpolated smoothly across snapshots; full VFX telemetry; zero HP/Shield/Ammo bars)
          if (isNewTick) {
            const tickReset = snap.tick < lastSnapTickRef.current;
            if (tickReset) {
              unitHistoryRef.current = [];
              audioPrimedRef.current = false;
            }
            lastSnapTickRef.current = snap.tick;
            unitHistoryRef.current.push({ timestamp: now, units: snap.units });
            if (unitHistoryRef.current.length > 10) {
              unitHistoryRef.current.shift();
            }

            // --- Reactive Combat & Boss Event Audio Diff (runs once per server tick) ---
            const curProjIds = new Set<string>();
            for (let i = 0; i < snap.projectiles.length; i++) {
              const p = snap.projectiles[i];
              curProjIds.add(p.id);
              if (audioPrimedRef.current && !prevProjIdsRef.current.has(p.id)) {
                if (p.projType === 'cryo') {
                  spAudio.playWeaponCryoLaunch(p.pos.x, arenaW);
                } else if (p.projType === 'torpedo') {
                  spAudio.playWeaponTorpedo(p.pos.x, arenaW, p.betMultiplier);
                } else if (p.projType === 'railgun') {
                  spAudio.playWeaponRailgun(p.pos.x, arenaW, p.isHouse);
                } else {
                  spAudio.playWeaponLaser(p.pos.x, arenaW, p.betMultiplier, p.isHouse);
                }
              }
            }
            prevProjIdsRef.current = curProjIds;

            const curCryoIds = new Set<number>();
            for (let i = 0; i < snap.cryoClouds.length; i++) {
              const cl = snap.cryoClouds[i];
              curCryoIds.add(cl.id);
              if (audioPrimedRef.current && !prevCryoIdsRef.current.has(cl.id)) {
                spAudio.playCryoDetonate(cl.pos.x, arenaW);
              }
            }
            prevCryoIdsRef.current = curCryoIds;

            const curAudioUnits = new Map<string, TrackedAudioUnit>();
            for (let i = 0; i < snap.units.length; i++) {
              const u = snap.units[i];
              const isBoss = u.isHouse && u.isBoss;
              const size = getSpacePiratesSpriteSize(u.unitType, isBoss);
              const avgShield =
                (u.shields.front + u.shields.rear + u.shields.port + u.shields.starboard) * 0.25;
              const shieldRatio =
                u.shieldBase > 0 ? Math.max(0, Math.min(1, avgShield / u.shieldBase)) : -1;

              if (audioPrimedRef.current) {
                const prev = prevAudioUnitsRef.current.get(u.id);
                if (
                  prev &&
                  prev.shieldRatio > 0 &&
                  shieldRatio >= 0 &&
                  prev.shieldRatio - shieldRatio > 0.015
                ) {
                  spAudio.playShieldHit(u.pos.x, arenaW);
                }
              }

              curAudioUnits.set(u.id, {
                x: u.pos.x,
                y: u.pos.y,
                size,
                isHouse: u.isHouse,
                isBoss,
                shieldRatio,
              });
            }

            if (audioPrimedRef.current) {
              prevAudioUnitsRef.current.forEach((prev, id) => {
                if (!curAudioUnits.has(id)) {
                  const escapedEdge =
                    prev.x < 38 || prev.x > arenaW - 38 || prev.y < 38 || prev.y > arenaH - 38;
                  if (!escapedEdge) {
                    spAudio.playShipExplode(prev.x, arenaW, prev.size, prev.isHouse, prev.isBoss);
                  }
                }
              });
            }
            prevAudioUnitsRef.current = curAudioUnits;

            let bossKilledThisTick = false;
            for (let i = 0; i < snap.payoutEvents.length; i++) {
              const ev = snap.payoutEvents[i];
              if (!seenPayoutIdsRef.current.has(ev.eventId)) {
                if (ev.wasBoss) bossKilledThisTick = true;
                if (audioPrimedRef.current) {
                  const isOwn =
                    mySeatIndexRef.current !== null && ev.seatIndex === mySeatIndexRef.current;
                  if (ev.wasBoss) {
                    spAudio.playBossJackpot(isOwn);
                    const winnerSeat = snap.seats.find((s) => s.seatIndex === ev.seatIndex);
                    onBossBannerRef.current?.({
                      kind: 'jackpot',
                      winnerName: winnerSeat?.username || `Seat ${ev.seatIndex + 1}`,
                      seatIndex: ev.seatIndex,
                      payoutCents: ev.payoutCents,
                      multiplier: ev.multiplier,
                      isOwnSeat: isOwn,
                    });
                  } else {
                    spAudio.playPayoutWin(ev.payoutCents, ev.multiplier, isOwn, ev.pos.x, arenaW);
                  }
                }
              }
            }

            if (!audioPrimedRef.current) {
              prevBossActiveRef.current = snap.bossActive;
              lastBossSecondRef.current = Math.ceil(snap.bossEscapeTicksRemaining / 60);
              spAudio.setBGMTrack(snap.bossActive ? 'boss' : 'pit');
              audioPrimedRef.current = true;
            } else {
              if (!prevBossActiveRef.current && snap.bossActive) {
                spAudio.playBossSpawn();
                spAudio.setBGMTrack('boss');
                onBossBannerRef.current?.({ kind: 'spawn' });
                lastBossSecondRef.current = Math.ceil(snap.bossEscapeTicksRemaining / 60);
              } else if (prevBossActiveRef.current && !snap.bossActive) {
                if (!bossKilledThisTick) {
                  spAudio.playBossEscaped();
                  onBossBannerRef.current?.({ kind: 'escaped' });
                }
                spAudio.setBGMTrack('pit');
                lastBossSecondRef.current = 999;
              } else if (snap.bossActive) {
                const secLeft = Math.ceil(snap.bossEscapeTicksRemaining / 60);
                if (secLeft > 0 && secLeft <= 10 && secLeft < lastBossSecondRef.current) {
                  spAudio.playBossCountdownTick(secLeft);
                }
                lastBossSecondRef.current = secLeft;
              }
              prevBossActiveRef.current = snap.bossActive;
            }
          }
          const renderUnits =
            unitHistoryRef.current.length > 0
              ? getInterpolatedUnits(unitHistoryRef.current, now)
              : snap.units;

          for (let i = 0; i < renderUnits.length; i++) {
            const u = renderUnits[i];
            const isBoss = u.isHouse && u.isBoss;
            const isHarvester = u.isHouse && u.isHarvester;
            const glowColor = u.isHouse
              ? isBoss
                ? '#f43f5e'
                : HOUSE_COLOR
              : SEAT_COLORS[u.seatIndex] ?? '#38bdf8';
            const betTier = u.isHouse ? 0 : getBetMultiplierTier(u.betMultiplier);
            const baseSize = getSpacePiratesSpriteSize(u.unitType, isBoss);
            const size = u.isHouse ? baseSize : Math.round(baseSize * (1 + betTier * 0.05));
            const halfR = size * 0.48;

            const labels: RenderUnitLabel[] = [];

            if (u.isHouse) {
              if (isBoss) {
                labels.push({
                  text: 'BOSS',
                  yOffset: -halfR - 22,
                  color: '#facc15',
                  fontSize: 18,
                  bold: true,
                });
              }
              if (u.currentBountyCents > 0) {
                labels.push({
                  text: formatCents(u.currentBountyCents),
                  yOffset: halfR + 22,
                  color: isBoss ? '#fde047' : '#fca5a5',
                  fontSize: 14,
                  bold: true,
                });
              }
            } else if (u.betMultiplier > 1) {
              const isHighRoller = u.betMultiplier >= 10;
              labels.push({
                text: u.betMultiplier >= 25 ? `★ ${u.betMultiplier}x` : `${u.betMultiplier}x`,
                yOffset: -halfR - 12,
                color: isHighRoller ? '#fde047' : glowColor,
                fontSize: isHighRoller ? 13 : 12,
                bold: true,
              });
            }

            // Internal ratio strictly for reactive shield impact sparks in VfxEngine (never shown as a bar)
            const avgShield =
              (u.shields.front + u.shields.rear + u.shields.port + u.shields.starboard) * 0.25;
            const shieldRatio =
              u.shieldBase > 0 ? Math.max(0, Math.min(1, avgShield / u.shieldBase)) : -1;
            const isCapitalMuzzle =
              isBoss || u.unitType === 'flagship' || u.unitType === 'torpedo_bomber';
            const unitSpd = Math.hypot(u.vel.x, u.vel.y);
            const plumeColor: GlowColor = u.isHouse
              ? isBoss
                ? 'amber'
                : 'rose'
              : SEAT_PLUME_COLORS[u.seatIndex] ?? 'cyan';

            units.push({
              id: u.id,
              unitType: u.unitType,
              x: u.pos.x,
              y: u.pos.y,
              vx: u.vel.x,
              vy: u.vel.y,
              faction: u.isHouse ? 'enemy' : 'player',
              isFiring: u.isFiring,
              shieldRatio,
              angle: u.angle,
              size,
              alpha: u.isStealthed ? 0.48 : 1,
              fallbackColor: glowColor,
              ring: {
                radius: halfR + (isBoss ? 10 : 4 + betTier * 1.1),
                strokeColor: glowColor,
                strokeAlpha: u.isStealthed
                  ? 0.25
                  : isBoss
                  ? 0.85
                  : u.isHouse
                  ? 0.42
                  : Math.min(0.9, 0.58 + betTier * 0.08),
                lineWidth: isBoss ? 2.6 : u.isHouse ? 1.5 : 1.6 + betTier * 0.3,
              },
              stealthRingRadius: u.isStealthed ? halfR + 10 : undefined,
              thrustScale: 2.4,
              plumeColor,
              thrustFlames: (isBoss || u.unitType === 'flagship') && unitSpd > 0.35,
              flagshipMuzzleFlash: u.isFiring && isCapitalMuzzle,
              muzzleFlashDot: u.isFiring && !isCapitalMuzzle,
              harvester: isHarvester
                ? {
                    ringRadius: halfR + 12,
                    cargoRatio: u.cargoRatio,
                    cargoColor: resColorMap[u.resourceType] || '#fbbf24',
                    isHarvesting: u.aiState === 'HARVEST',
                    beamColor: resColorMap[u.resourceType] || '#38bdf8',
                    beamLength: 46,
                  }
                : undefined,
              labels: labels.length > 0 ? labels : undefined,
            });
          }

          // 6. Floating Payout Popups
          for (let i = 0; i < snap.payoutEvents.length; i++) {
            const ev = snap.payoutEvents[i];
            if (!seenPayoutIdsRef.current.has(ev.eventId)) {
              seenPayoutIdsRef.current.add(ev.eventId);
              activePopupsRef.current.push({
                eventId: ev.eventId,
                x: ev.pos.x,
                y: ev.pos.y,
                payoutCents: ev.payoutCents,
                multiplier: ev.multiplier,
                seatIndex: ev.seatIndex,
                wasBoss: ev.wasBoss,
                bornMs: now,
              });
              if (seenPayoutIdsRef.current.size > 400) {
                const first = seenPayoutIdsRef.current.values().next().value;
                if (first !== undefined) seenPayoutIdsRef.current.delete(first);
              }
            }
          }

          const surviving: FloatingPayout[] = [];
          for (let i = 0; i < activePopupsRef.current.length; i++) {
            const pop = activePopupsRef.current[i];
            const age = now - pop.bornMs;
            const duration = pop.wasBoss ? 2200 : 1300;
            if (age >= duration) continue;
            surviving.push(pop);

            const t = age / duration;
            const riseY = pop.y - 18 - t * (pop.wasBoss ? 95 : 65);
            const alpha = t < 0.7 ? 1 : Math.max(0, 1 - (t - 0.7) / 0.3);
            const color = pop.wasBoss ? '#facc15' : SEAT_COLORS[pop.seatIndex] ?? '#4ade80';
            const txt = `+${formatCents(pop.payoutCents)}${
              pop.multiplier > 1 ? ` (${pop.multiplier}x)` : ''
            }`;

            floatingTexts.push({
              text: txt,
              x: pop.x,
              y: riseY,
              color,
              fontSize: pop.wasBoss ? 34 : 22,
              alpha,
            });
          }
          activePopupsRef.current = surviving;
        } else {
          renderer.setEnvObjects([], resColorMap);
        }

        const frame: ViewportFrameState = {
          now,
          worldWidth: arenaW,
          worldHeight: arenaH,
          backgroundColor: '#050811',
          backdrop: {
            kind: 'grid',
            spacing: 250,
            lineColor: 'rgba(0, 243, 255, 0.042)',
            borderColor: 'rgba(168, 85, 247, 0.9)',
            borderWidth: 4,
          },
          beacons,
          legacyRocks,
          cryoClouds,
          units,
          projectiles,
          floatingTexts,
        };

        renderer.render(frame, {
          mode: 'fit',
          arenaWidth: arenaW,
          arenaHeight: arenaH,
          padding: {
            top: 8,
            right: 8,
            bottom: bottomInsetRef.current + 8,
            left: 8,
          },
        });
      } catch (err) {
        const errNow = performance.now();
        if (errNow - lastErrLogMs > 2000) {
          lastErrLogMs = errNow;
          console.error('[SP CANVAS2D] Render tick error:', err);
        }
      }
    };

    rafId = requestAnimationFrame(renderLoop);

    return () => {
      destroyed = true;
      cancelAnimationFrame(rafId);
      resizeObserver.disconnect();
      renderer.destroy();
    };
  }, [latestStateRef, consumeLatestSnapshot, rendererMode, resolutionScale]);

  return (
    <div
      ref={containerRef}
      className="relative flex-1 w-full h-full overflow-hidden bg-slate-950 select-none"
      onContextMenu={(e) => e.preventDefault()}
    >
      <canvas
        key={rendererMode}
        ref={canvasRef}
        onContextMenu={(e) => e.preventDefault()}
        className="block w-full h-full cursor-crosshair"
      />
    </div>
  );
};
