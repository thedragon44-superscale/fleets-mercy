// src/components/system/MainMenu.tsx
// Full-screen Tactical Command Bridge hub floating over the live deep-space backdrop.
import React, { useEffect, useState } from 'react';
import { AppView } from '../../App';
import { useSettingsStore } from '../../config/settingsStore';
import { PlayerSession, formatCents } from '../../services/walletService';
import { MapBuilderTab } from '../mapBuilder/UniversalMapBuilder';
import { MenuSpaceBackdrop } from '../common/MenuSpaceBackdrop';
import {
  IconArrowRight,
  IconCasino,
  IconClose,
  IconCpu,
  IconCrosshair,
  IconCrown,
  IconFlask,
  IconHangar,
  IconLogout,
  IconMap,
  IconOrbit,
  IconSliders,
  IconWallet,
} from '../common/TacticalIcons';
import dragonLogo from '../../assets/dragon_logo.png';
import flagshipImg from '../../assets/flagship.png';
import viperImg from '../../assets/viper.png';
import lancerImg from '../../assets/lancer.png';
import assaultImg from '../../assets/assault.png';
import cryoImg from '../../assets/cryo.png';
import ionImg from '../../assets/ion.png';

export interface MainMenuProps {
  player: PlayerSession;
  onNavigate: (view: AppView) => void;
  onOpenMapBuilder: (tab?: MapBuilderTab) => void;
  onLogout: () => void;
}

export const MainMenu: React.FC<MainMenuProps> = ({
  player,
  onNavigate,
  onOpenMapBuilder,
  onLogout,
}) => {
  const rendererMode = useSettingsStore((s) => s.rendererMode);
  const resolutionScale = useSettingsStore((s) => s.resolutionScale);
  const isAdmin = player.role === 'house_admin';
  const [mapBuilderChooserOpen, setMapBuilderChooserOpen] = useState<boolean>(false);

  useEffect(() => {
    if (!mapBuilderChooserOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMapBuilderChooserOpen(false);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [mapBuilderChooserOpen]);

  return (
    <div className="fixed inset-0 w-screen h-screen overflow-hidden bg-[#050811] text-slate-100 flex flex-col select-none">
      <MenuSpaceBackdrop accentTint="cyan" />

      {/* Top Commander Bridge Bar */}
      <header className="relative z-20 shrink-0 px-6 py-3.5 bg-[#070b15]/78 backdrop-blur-xl border-b border-white/[0.08] shadow-[0_8px_32px_rgba(0,0,0,0.45)]">
        <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-cyan-400/55 via-sky-400/20 to-amber-400/40" />
        <div className="max-w-7xl mx-auto flex flex-wrap items-center justify-between gap-4">
          {/* Brand Crest */}
          <div className="flex items-center gap-3.5">
            <div className="w-10 h-10 rounded-xl bg-cyan-500/10 border border-cyan-400/35 flex items-center justify-center shadow-[0_0_22px_rgba(34,211,238,0.18)] shrink-0">
              <img
                src={dragonLogo}
                alt="Fleet's Mercy"
                className="w-6 h-6 object-contain drop-shadow-[0_0_8px_rgba(34,211,238,0.7)]"
              />
            </div>
            <div>
              <h1 className="font-display text-xl font-bold uppercase tracking-[0.16em] text-white leading-none">
                Fleet&apos;s Mercy
              </h1>
              <p className="text-[10px] font-mono uppercase tracking-[0.2em] text-cyan-300/75 mt-1">
                Tactical Command Bridge
              </p>
            </div>
          </div>

          {/* Right: Live Graphics Badge, Wallet Pill, Pilot Profile, Logout */}
          <div className="flex flex-wrap items-center gap-2.5">
            <button
              type="button"
              onClick={() => onNavigate('developer-settings')}
              title="Open Graphics & Engine Tuning"
              className="hidden md:inline-flex items-center gap-2 px-3 py-1.5 rounded-lg bg-white/[0.03] hover:bg-white/[0.07] border border-white/[0.08] hover:border-cyan-400/35 text-[11px] font-mono text-slate-300 transition cursor-pointer"
            >
              <IconCpu size={13} className="text-emerald-400" />
              <span className="uppercase">
                {rendererMode === 'webgl2' ? 'WebGL2 Ultra' : 'Canvas2D'}
              </span>
              <span className="text-slate-600">·</span>
              <span className="text-cyan-300 uppercase">{resolutionScale}</span>
            </button>

            <button
              type="button"
              onClick={() => onNavigate('casino-lobby')}
              title="Open Casino Hub & Wallet Ledger"
              className="inline-flex items-center gap-2.5 px-3.5 py-1.5 rounded-lg bg-emerald-500/10 hover:bg-emerald-500/16 border border-emerald-400/35 transition cursor-pointer shadow-[0_0_18px_rgba(52,211,153,0.12)]"
            >
              <IconWallet size={14} className="text-emerald-400" />
              <span className="font-mono text-sm font-bold text-emerald-300">
                {formatCents(player.balanceCents)}
              </span>
            </button>

            <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-white/[0.03] border border-white/[0.08]">
              <span className="w-2 h-2 rounded-full bg-cyan-400 shadow-[0_0_8px_rgba(34,211,238,0.8)]" />
              <span className="text-xs font-semibold text-slate-100">{player.username}</span>
              {isAdmin && (
                <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-500/15 border border-amber-400/40 text-amber-300 text-[9px] font-mono font-bold uppercase tracking-wider">
                  <IconCrown size={10} />
                  Admin
                </span>
              )}
            </div>

            <button
              type="button"
              onClick={onLogout}
              title={`Log Out (${player.username})`}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-rose-500/10 hover:bg-rose-500/22 border border-rose-400/30 hover:border-rose-400/55 text-rose-300 hover:text-rose-100 text-xs font-semibold transition cursor-pointer"
            >
              <IconLogout size={14} />
              <span className="hidden sm:inline">Log Out</span>
            </button>
          </div>
        </div>
      </header>

      {/* Main Command Bridge Content */}
      <main className="relative z-10 flex-1 min-h-0 overflow-y-auto menu-scroll">
        <div className="max-w-7xl mx-auto min-h-full px-6 py-6 flex flex-col justify-center gap-5 animate-menu-in">
          {/* HERO FEATURE CARD: CASINO SUITE / SPACE PIRATES */}
          <section
            onClick={() => onNavigate('casino-lobby')}
            role="button"
            tabIndex={0}
            onKeyDown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onNavigate('casino-lobby');
              }
            }}
            className="group relative overflow-hidden glass-panel-elevated tactical-corners tactical-corners-amber rounded-2xl p-6 sm:p-7 cursor-pointer transition-all duration-300 hover:border-amber-400/45 hover:shadow-[0_24px_64px_-12px_rgba(251,191,36,0.2)] focus:outline-none focus:ring-2 focus:ring-amber-400/50"
          >
            {/* Atmospheric Hero Glow */}
            <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_65%_85%_at_85%_50%,rgba(251,191,36,0.13),transparent_65%),radial-gradient(ellipse_50%_70%_at_15%_15%,rgba(34,211,238,0.08),transparent_60%)] transition-opacity duration-300 group-hover:opacity-100 opacity-85" />
            <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-amber-400/70 via-orange-300/30 to-transparent" />

            <div className="relative z-10 grid grid-cols-1 lg:grid-cols-12 gap-6 items-center">
              {/* Left: Copy & Primary CTA */}
              <div className="lg:col-span-7 flex flex-col gap-3.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-amber-500/15 border border-amber-400/40 text-amber-300 text-[10px] font-mono font-bold uppercase tracking-[0.14em]">
                    <IconCasino size={12} />
                    Featured Casino Suite
                  </span>
                  <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-emerald-500/12 border border-emerald-400/30 text-emerald-300 text-[10px] font-mono font-bold uppercase tracking-[0.12em]">
                    <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
                    60Hz Live · 4 Seats
                  </span>
                </div>

                <div>
                  <h2 className="font-display text-3xl sm:text-4xl font-bold uppercase tracking-[0.08em] text-white leading-tight group-hover:text-amber-100 transition-colors">
                    Space Pirates — Everyone vs. House
                  </h2>
                  <p className="text-sm text-slate-300/90 leading-relaxed mt-1.5 max-w-xl">
                    Deploy autonomous 1W–5W strike fleets from your corner bay, outmaneuver drifting
                    celestial cover, and claim bounties from House harvesters and the Jackpot
                    Flagship Boss.
                  </p>
                </div>

                <div className="flex flex-wrap items-center gap-3 pt-1">
                  <span className="inline-flex items-center gap-2 px-5 py-2.5 rounded-xl bg-gradient-to-r from-amber-400 to-orange-500 group-hover:from-amber-300 group-hover:to-orange-400 text-slate-950 font-display text-sm font-bold uppercase tracking-[0.14em] shadow-[0_8px_28px_rgba(245,158,11,0.32)] transition-all group-hover:translate-x-0.5">
                    <span>Enter Casino Suite</span>
                    <IconArrowRight size={15} />
                  </span>

                  <div className="px-3.5 py-2 rounded-xl glass-recessed flex items-center gap-2.5">
                    <span className="text-[10px] font-mono uppercase tracking-wider text-slate-400">
                      Available Wallet
                    </span>
                    <span className="font-mono text-sm font-bold text-emerald-300">
                      {formatCents(player.balanceCents)}
                    </span>
                  </div>
                </div>
              </div>

              {/* Right: High-Res Ship Formation Showcase */}
              <div className="lg:col-span-5 relative h-40 sm:h-48 flex items-center justify-center">
                {/* Subtle Tactical Reticle Ring */}
                <div className="pointer-events-none absolute w-44 h-44 rounded-full border border-amber-400/15" />
                <div className="pointer-events-none absolute w-60 h-60 rounded-full border border-dashed border-cyan-400/12" />

                <img
                  src={viperImg}
                  alt=""
                  aria-hidden="true"
                  className="absolute left-6 sm:left-10 top-5 w-14 h-14 object-contain rotate-[-35deg] opacity-85 drop-shadow-[0_0_14px_rgba(34,211,238,0.45)] transition-transform duration-500 group-hover:-translate-x-1.5 group-hover:-translate-y-1"
                />
                <img
                  src={flagshipImg}
                  alt="Space Pirates Flagship"
                  className="relative z-10 w-36 sm:w-44 h-36 sm:h-44 object-contain rotate-[62deg] animate-ship-float drop-shadow-[0_0_28px_rgba(251,191,36,0.32)] transition-transform duration-500 group-hover:scale-105"
                />
                <img
                  src={viperImg}
                  alt=""
                  aria-hidden="true"
                  className="absolute right-6 sm:right-10 bottom-4 w-12 h-12 object-contain rotate-[-22deg] opacity-80 drop-shadow-[0_0_14px_rgba(251,191,36,0.4)] transition-transform duration-500 group-hover:translate-x-1.5 group-hover:translate-y-1"
                />
              </div>
            </div>
          </section>

          {/* 4-COLUMN TACTICAL OPERATIONS ROW */}
          <section className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
            {/* 0. Space Pirate's Arena (PvE / PvP 2–4 Seat Harvest & Fleet Combat) */}
            <button
              type="button"
              onClick={() => onNavigate('space-pirates-arena')}
              className="group relative overflow-hidden text-left glass-panel rounded-2xl p-5 flex flex-col justify-between gap-5 cursor-pointer transition-all duration-250 hover:-translate-y-0.5 hover:border-emerald-400/50 hover:bg-[#0b1b22]/82 hover:shadow-[0_18px_44px_-12px_rgba(52,211,153,0.22)]"
            >
              <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-emerald-400/65 via-cyan-400/25 to-transparent opacity-75 group-hover:opacity-100 transition-opacity" />

              <div className="flex items-start justify-between gap-3">
                <div className="w-10 h-10 rounded-xl bg-emerald-500/12 border border-emerald-400/35 text-emerald-300 flex items-center justify-center shrink-0">
                  <IconCrown size={20} />
                </div>

                <img
                  src={flagshipImg}
                  alt=""
                  aria-hidden="true"
                  className="w-14 h-14 object-contain rotate-[45deg] drop-shadow-[0_0_12px_rgba(52,211,153,0.4)] transition-transform duration-300 group-hover:scale-110"
                />
              </div>

              <div>
                <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-emerald-300/90 mb-1">
                  PvE / PvP · 2–4 Seats · 5,000 RES Goal
                </div>
                <h3 className="font-display text-2xl font-bold uppercase tracking-[0.06em] text-white">
                  Space Pirate&apos;s Arena
                </h3>
                <p className="text-xs text-slate-400 leading-relaxed mt-1.5">
                  Pure harvest economy with stealable cargo pods, custom Arena Garage squads &amp;
                  battalions, and 4-corner base warfare.
                </p>
              </div>

              <div className="pt-3 border-t border-white/[0.07] flex items-center justify-between text-xs font-display font-bold uppercase tracking-[0.12em] text-emerald-300">
                <span>Enter Arena Lobby</span>
                <IconArrowRight
                  size={15}
                  className="transition-transform group-hover:translate-x-1"
                />
              </div>
            </button>

            {/* 1. 20v20 Team Deathmatch */}
            <button
              type="button"
              onClick={() => onNavigate('tdm-unit-select')}
              className="group relative overflow-hidden text-left glass-panel rounded-2xl p-5 flex flex-col justify-between gap-5 cursor-pointer transition-all duration-250 hover:-translate-y-0.5 hover:border-cyan-400/45 hover:bg-[#0d1629]/82 hover:shadow-[0_18px_44px_-12px_rgba(34,211,238,0.22)]"
            >
              <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-cyan-400/60 via-blue-400/20 to-transparent opacity-70 group-hover:opacity-100 transition-opacity" />

              <div className="flex items-start justify-between gap-3">
                <div className="w-10 h-10 rounded-xl bg-cyan-500/12 border border-cyan-400/30 text-cyan-300 flex items-center justify-center shrink-0">
                  <IconCrosshair size={20} />
                </div>

                {/* Flanking Ship Art */}
                <div className="relative flex items-center gap-1 opacity-90">
                  <img
                    src={lancerImg}
                    alt=""
                    aria-hidden="true"
                    className="w-14 h-14 object-contain rotate-[-45deg] drop-shadow-[0_0_12px_rgba(34,211,238,0.35)] transition-transform duration-300 group-hover:scale-110"
                  />
                  <img
                    src={assaultImg}
                    alt=""
                    aria-hidden="true"
                    className="w-10 h-10 object-contain rotate-[45deg] opacity-75 -ml-3 mt-4 drop-shadow-[0_0_10px_rgba(56,189,248,0.3)]"
                  />
                </div>
              </div>

              <div>
                <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-cyan-300/85 mb-1">
                  40-Ship Fleet Skirmish
                </div>
                <h3 className="font-display text-2xl font-bold uppercase tracking-[0.06em] text-white">
                  20v20 Team Deathmatch
                </h3>
                <p className="text-xs text-slate-400 leading-relaxed mt-1.5">
                  Pilot your chosen hull across large-scale fleet engagements with customizable
                  procedural spawn rosters.
                </p>
              </div>

              <div className="pt-3 border-t border-white/[0.07] flex items-center justify-between text-xs font-display font-bold uppercase tracking-[0.12em] text-cyan-300">
                <span>Configure Loadout</span>
                <IconArrowRight
                  size={15}
                  className="transition-transform group-hover:translate-x-1"
                />
              </div>
            </button>

            {/* 2. Unit Testing Sandbox */}
            <button
              type="button"
              onClick={() => onNavigate('sandbox-map-select')}
              className="group relative overflow-hidden text-left glass-panel rounded-2xl p-5 flex flex-col justify-between gap-5 cursor-pointer transition-all duration-250 hover:-translate-y-0.5 hover:border-amber-400/45 hover:bg-[#141422]/82 hover:shadow-[0_18px_44px_-12px_rgba(251,191,36,0.18)]"
            >
              <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-amber-400/60 via-orange-400/20 to-transparent opacity-70 group-hover:opacity-100 transition-opacity" />

              <div className="flex items-start justify-between gap-3">
                <div className="w-10 h-10 rounded-xl bg-amber-500/12 border border-amber-400/30 text-amber-300 flex items-center justify-center shrink-0">
                  <IconFlask size={20} />
                </div>

                <div className="relative flex items-center gap-1 opacity-90">
                  <img
                    src={cryoImg}
                    alt=""
                    aria-hidden="true"
                    className="w-14 h-14 object-contain rotate-[-15deg] drop-shadow-[0_0_12px_rgba(251,191,36,0.3)] transition-transform duration-300 group-hover:scale-110"
                  />
                  <img
                    src={ionImg}
                    alt=""
                    aria-hidden="true"
                    className="w-10 h-10 object-contain rotate-[20deg] opacity-75 -ml-3 mt-4 drop-shadow-[0_0_10px_rgba(34,211,238,0.3)]"
                  />
                </div>
              </div>

              <div>
                <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-amber-300/85 mb-1">
                  60Hz Tactical Laboratory
                </div>
                <h3 className="font-display text-2xl font-bold uppercase tracking-[0.06em] text-white">
                  Unit Testing Sandbox
                </h3>
                <p className="text-xs text-slate-400 leading-relaxed mt-1.5">
                  Spawn custom formations, control simulation time scale, inspect live hitboxes, and
                  tune ship AI parameters in real time.
                </p>
              </div>

              <div className="pt-3 border-t border-white/[0.07] flex items-center justify-between text-xs font-display font-bold uppercase tracking-[0.12em] text-amber-300">
                <span>Select Sector Map</span>
                <IconArrowRight
                  size={15}
                  className="transition-transform group-hover:translate-x-1"
                />
              </div>
            </button>

            {/* 3. Universal Map Builder */}
            <button
              type="button"
              onClick={() => setMapBuilderChooserOpen(true)}
              className="group relative overflow-hidden text-left glass-panel rounded-2xl p-5 flex flex-col justify-between gap-5 cursor-pointer transition-all duration-250 hover:-translate-y-0.5 hover:border-sky-400/45 hover:bg-[#0d1428]/82 hover:shadow-[0_18px_44px_-12px_rgba(56,189,248,0.2)]"
            >
              <div className="pointer-events-none absolute top-0 left-0 right-0 h-[1px] bg-gradient-to-r from-sky-400/60 via-indigo-400/25 to-transparent opacity-70 group-hover:opacity-100 transition-opacity" />

              <div className="flex items-start justify-between gap-3">
                <div className="w-10 h-10 rounded-xl bg-sky-500/12 border border-sky-400/30 text-sky-300 flex items-center justify-center shrink-0">
                  <IconOrbit size={20} />
                </div>

                {/* Stylized Orbital Blueprint Emblem */}
                <div className="relative w-14 h-14 flex items-center justify-center">
                  <div className="absolute inset-0 rounded-full border border-sky-400/25 group-hover:scale-110 transition-transform duration-500" />
                  <div className="absolute inset-2.5 rounded-full border border-dashed border-indigo-300/35" />
                  <div className="w-4 h-4 rounded-full bg-gradient-to-br from-sky-300 to-indigo-500 shadow-[0_0_16px_rgba(56,189,248,0.65)]" />
                </div>
              </div>

              <div>
                <div className="text-[10px] font-mono uppercase tracking-[0.16em] text-sky-300/85 mb-1">
                  2-Tab Authoring Studio
                </div>
                <h3 className="font-display text-2xl font-bold uppercase tracking-[0.06em] text-white">
                  Universal Map Builder
                </h3>
                <p className="text-xs text-slate-400 leading-relaxed mt-1.5">
                  Design multi-part celestial object blueprints with orbital moons and compose
                  PostgreSQL-backed battle sectors.
                </p>
              </div>

              <div className="pt-3 border-t border-white/[0.07] flex items-center justify-between text-xs font-display font-bold uppercase tracking-[0.12em] text-sky-300">
                <span>Launch Studio</span>
                <IconArrowRight
                  size={15}
                  className="transition-transform group-hover:translate-x-1"
                />
              </div>
            </button>
          </section>

          {/* BOTTOM UTILITY DOCK */}
          <section
            className={`grid grid-cols-1 gap-4 ${
              isAdmin ? 'sm:grid-cols-3' : 'sm:grid-cols-2'
            }`}
          >
            {isAdmin && (
              <button
                type="button"
                onClick={() => onNavigate('casino-admin')}
                className="group glass-panel border-amber-400/30 rounded-xl px-5 py-4 flex items-center justify-between gap-4 text-left cursor-pointer transition-all hover:border-amber-400/60 hover:bg-[#1a1410]/82 hover:shadow-[0_14px_34px_-12px_rgba(251,191,36,0.22)]"
              >
                <div className="flex items-center gap-3.5 min-w-0">
                  <div className="w-10 h-10 rounded-xl bg-amber-500/15 border border-amber-400/40 text-amber-300 flex items-center justify-center shrink-0">
                    <IconCrown size={19} />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="font-display text-lg font-bold uppercase tracking-[0.08em] text-amber-200 leading-tight">
                        Casino Admin
                      </span>
                      <span className="px-1.5 py-0.5 rounded bg-amber-500/15 border border-amber-400/40 text-amber-300 text-[9px] font-mono uppercase">
                        House
                      </span>
                    </div>
                    <div className="text-xs text-slate-400 truncate mt-0.5">
                      Configure casino games, spawn pools, units &amp; House Treasury
                    </div>
                  </div>
                </div>
                <IconArrowRight
                  size={16}
                  className="text-slate-500 group-hover:text-amber-300 transition-all group-hover:translate-x-0.5 shrink-0"
                />
              </button>
            )}

            <button
              type="button"
              onClick={() => onNavigate('garage')}
              className="group glass-panel rounded-xl px-5 py-4 flex items-center justify-between gap-4 text-left cursor-pointer transition-all hover:border-cyan-400/40 hover:bg-[#0e172a]/80"
            >
              <div className="flex items-center gap-3.5 min-w-0">
                <div className="w-10 h-10 rounded-xl bg-cyan-500/10 border border-cyan-400/25 text-cyan-300 flex items-center justify-center shrink-0">
                  <IconHangar size={19} />
                </div>
                <div className="min-w-0">
                  <div className="font-display text-lg font-bold uppercase tracking-[0.08em] text-white leading-tight">
                    Hangar Garage
                  </div>
                  <div className="text-xs text-slate-400 truncate mt-0.5">
                    100W fleet requisition, hotkey formations &amp; live ship telemetry
                  </div>
                </div>
              </div>
              <IconArrowRight
                size={16}
                className="text-slate-500 group-hover:text-cyan-300 transition-all group-hover:translate-x-0.5 shrink-0"
              />
            </button>

            <button
              type="button"
              onClick={() => onNavigate('developer-settings')}
              className="group glass-panel rounded-xl px-5 py-4 flex items-center justify-between gap-4 text-left cursor-pointer transition-all hover:border-amber-400/40 hover:bg-[#151524]/80"
            >
              <div className="flex items-center gap-3.5 min-w-0">
                <div className="w-10 h-10 rounded-xl bg-amber-500/10 border border-amber-400/25 text-amber-300 flex items-center justify-center shrink-0">
                  <IconSliders size={19} />
                </div>
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="font-display text-lg font-bold uppercase tracking-[0.08em] text-white leading-tight">
                      Developer Tuning
                    </span>
                    <span className="px-1.5 py-0.5 rounded bg-emerald-500/12 border border-emerald-400/30 text-emerald-300 text-[9px] font-mono uppercase">
                      {rendererMode}
                    </span>
                  </div>
                  <div className="text-xs text-slate-400 truncate mt-0.5">
                    WebGL2 lighting, HDR bloom, DPR scale &amp; simulation controls
                  </div>
                </div>
              </div>
              <IconArrowRight
                size={16}
                className="text-slate-500 group-hover:text-amber-300 transition-all group-hover:translate-x-0.5 shrink-0"
              />
            </button>
          </section>
        </div>
      </main>

      {/* Map Builder Mode Chooser Modal */}
      {mapBuilderChooserOpen && (
        <div
          onClick={() => setMapBuilderChooserOpen(false)}
          className="fixed inset-0 z-50 bg-[#03060d]/78 backdrop-blur-md flex items-center justify-center p-4 select-none"
        >
          <div
            onClick={(e) => e.stopPropagation()}
            className="w-full max-w-2xl glass-panel-elevated tactical-corners rounded-2xl p-6 flex flex-col gap-5 animate-menu-in"
          >
            <div className="flex items-start justify-between gap-3 border-b border-white/[0.08] pb-3.5">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-9 h-9 rounded-xl bg-sky-500/14 border border-sky-400/35 text-sky-300 flex items-center justify-center shrink-0">
                  <IconOrbit size={18} />
                </div>
                <div className="min-w-0">
                  <span className="text-[10px] font-mono font-bold uppercase tracking-[0.16em] text-sky-300 block">
                    Universal Map Builder
                  </span>
                  <h2 className="font-display text-xl font-bold uppercase tracking-[0.08em] text-white leading-tight">
                    Choose Authoring Workspace
                  </h2>
                  <p className="text-xs text-slate-400 mt-0.5">
                    Select whether to author celestial object blueprints or compose a full battle sector.
                  </p>
                </div>
              </div>

              <button
                type="button"
                onClick={() => setMapBuilderChooserOpen(false)}
                aria-label="Close workspace chooser"
                className="p-1.5 rounded-lg bg-white/[0.05] hover:bg-rose-500/25 border border-white/10 hover:border-rose-400/40 text-slate-300 hover:text-rose-200 transition cursor-pointer shrink-0"
              >
                <IconClose size={14} />
              </button>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
              <button
                type="button"
                onClick={() => {
                  setMapBuilderChooserOpen(false);
                  onOpenMapBuilder('blueprints');
                }}
                className="group text-left p-5 rounded-xl bg-white/[0.03] hover:bg-amber-500/[0.08] border border-white/[0.09] hover:border-amber-400/50 transition cursor-pointer flex flex-col justify-between gap-4"
              >
                <div className="flex flex-col gap-2.5">
                  <div className="w-10 h-10 rounded-xl bg-amber-500/14 border border-amber-400/35 text-amber-300 flex items-center justify-center">
                    <IconOrbit size={20} />
                  </div>
                  <div>
                    <div className="text-[10px] font-mono font-bold uppercase tracking-[0.14em] text-amber-300">
                      Workspace 1
                    </div>
                    <h3 className="font-display text-xl font-bold uppercase tracking-[0.06em] text-white mt-0.5">
                      Object Blueprints
                    </h3>
                    <p className="text-xs text-slate-400 group-hover:text-slate-300 leading-relaxed mt-1.5">
                      Design individual celestial map objects — asteroid clusters, mineral
                      planetoids, major worlds, gas giants, nebulae, and orbiting moons.
                    </p>
                  </div>
                </div>

                <div className="pt-3 border-t border-white/[0.07] flex items-center justify-between text-xs font-display font-bold uppercase tracking-[0.12em] text-amber-300">
                  <span>Open Blueprints</span>
                  <IconArrowRight
                    size={15}
                    className="transition-transform group-hover:translate-x-1"
                  />
                </div>
              </button>

              <button
                type="button"
                onClick={() => {
                  setMapBuilderChooserOpen(false);
                  onOpenMapBuilder('composer');
                }}
                className="group text-left p-5 rounded-xl bg-white/[0.03] hover:bg-cyan-500/[0.08] border border-white/[0.09] hover:border-cyan-400/50 transition cursor-pointer flex flex-col justify-between gap-4"
              >
                <div className="flex flex-col gap-2.5">
                  <div className="w-10 h-10 rounded-xl bg-cyan-500/14 border border-cyan-400/35 text-cyan-300 flex items-center justify-center">
                    <IconMap size={20} />
                  </div>
                  <div>
                    <div className="text-[10px] font-mono font-bold uppercase tracking-[0.14em] text-cyan-300">
                      Workspace 2
                    </div>
                    <h3 className="font-display text-xl font-bold uppercase tracking-[0.06em] text-white mt-0.5">
                      Map Composer
                    </h3>
                    <p className="text-xs text-slate-400 group-hover:text-slate-300 leading-relaxed mt-1.5">
                      Assemble full battle sectors by placing celestial blueprints, tuning scale,
                      drift, and orbital moon links, and saving maps to PostgreSQL.
                    </p>
                  </div>
                </div>

                <div className="pt-3 border-t border-white/[0.07] flex items-center justify-between text-xs font-display font-bold uppercase tracking-[0.12em] text-cyan-300">
                  <span>Open Map Composer</span>
                  <IconArrowRight
                    size={15}
                    className="transition-transform group-hover:translate-x-1"
                  />
                </div>
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
