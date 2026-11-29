// src/components/system/LoginScreen.tsx
import React, { useState } from 'react';
import { API_BASE_URL } from '../../config';
import {
  PlayerSession,
  loginPlayer,
  registerPlayer,
} from '../../services/walletService';
import { MenuSpaceBackdrop } from '../common/MenuSpaceBackdrop';
import { IconArrowRight, IconShield } from '../common/TacticalIcons';
import dragonLogo from '../../assets/dragon_logo.png';
import flagshipImg from '../../assets/flagship.png';

interface LoginScreenProps {
  onLoginSuccess: (player: PlayerSession) => void;
}

export const LoginScreen: React.FC<LoginScreenProps> = ({ onLoginSuccess }) => {
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');

    const trimmedUser = username.trim();
    if (trimmedUser.length < 3 || password.length < 4) {
      setError('Username must be at least 3 characters and password at least 4 characters.');
      return;
    }
    if (mode === 'register' && password !== confirmPassword) {
      setError('Passwords do not match.');
      return;
    }

    setLoading(true);
    try {
      const data =
        mode === 'register'
          ? await registerPlayer(trimmedUser, password)
          : await loginPlayer(trimmedUser, password);

      if (data.success && data.playerId && data.username) {
        const playerSession: PlayerSession = {
          id: data.playerId,
          username: data.username,
          role: data.role === 'house_admin' ? 'house_admin' : 'player',
          walletId: data.walletId,
          balanceCents: data.balanceCents ?? 0,
          token: data.token,
        };
        localStorage.setItem('spacetactics_user', JSON.stringify(playerSession));
        onLoginSuccess(playerSession);
      } else {
        setError(data.message || 'Authentication failed');
      }
    } catch {
      setError(`Unable to reach auth server at ${API_BASE_URL}`);
    } finally {
      setLoading(false);
    }
  };

  const isRegister = mode === 'register';

  return (
    <div className="relative w-screen h-screen overflow-hidden bg-[#050811] flex justify-center items-center p-4 text-slate-100 select-none">
      <MenuSpaceBackdrop accentTint={isRegister ? 'sky' : 'cyan'} />

      {/* Subtle ambient flagship silhouette framing the deep-space bridge */}
      <img
        src={flagshipImg}
        alt=""
        aria-hidden="true"
        className="pointer-events-none fixed -right-24 -bottom-24 w-[520px] max-w-[55vw] opacity-[0.07] rotate-[-24deg] blur-[0.5px] select-none z-[1]"
      />

      <div className="relative z-10 w-full max-w-[440px] animate-menu-in">
        {/* Top Ambient Rim Glow */}
        <div
          className={`pointer-events-none absolute -inset-[1px] rounded-2xl blur-xl opacity-30 transition-colors duration-300 ${
            isRegister
              ? 'bg-gradient-to-br from-emerald-400/40 via-transparent to-cyan-500/30'
              : 'bg-gradient-to-br from-cyan-400/45 via-transparent to-sky-500/30'
          }`}
        />

        <form
          onSubmit={handleSubmit}
          className="relative glass-panel-elevated tactical-corners rounded-2xl p-7 sm:p-8 flex flex-col gap-5"
        >
          {/* Crest & Brand Identity */}
          <div className="flex flex-col items-center text-center">
            <div className="relative w-16 h-16 mb-3.5 flex items-center justify-center">
              <div
                className={`absolute inset-0 rounded-2xl border transition-colors ${
                  isRegister
                    ? 'bg-emerald-500/10 border-emerald-400/35 shadow-[0_0_28px_rgba(52,211,153,0.22)]'
                    : 'bg-cyan-500/10 border-cyan-400/35 shadow-[0_0_28px_rgba(34,211,238,0.22)]'
                }`}
              />
              <img
                src={dragonLogo}
                alt="Fleet's Mercy Crest"
                className="relative w-10 h-10 object-contain drop-shadow-[0_0_12px_rgba(34,211,238,0.55)]"
              />
            </div>

            <h1 className="font-display text-3xl font-bold uppercase tracking-[0.18em] text-white leading-none">
              Fleet&apos;s Mercy
            </h1>
            <div className="mt-2 inline-flex items-center gap-1.5 text-[10px] font-mono uppercase tracking-[0.2em] text-slate-400">
              <IconShield size={12} className={isRegister ? 'text-emerald-400' : 'text-cyan-400'} />
              <span>Command &amp; Casino Terminal Auth</span>
            </div>
          </div>

          {/* Mode Toggle Segmented Control */}
          <div className="grid grid-cols-2 rounded-xl p-1 gap-1 glass-recessed">
            <button
              type="button"
              onClick={() => {
                setMode('login');
                setError('');
              }}
              className={`py-2 rounded-lg font-display text-sm font-bold uppercase tracking-[0.12em] cursor-pointer transition-all ${
                !isRegister
                  ? 'bg-gradient-to-r from-cyan-400 to-sky-400 text-slate-950 shadow-[0_0_18px_rgba(34,211,238,0.3)]'
                  : 'text-slate-400 hover:text-slate-100 hover:bg-white/[0.04]'
              }`}
            >
              Sign In
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('register');
                setError('');
              }}
              className={`py-2 rounded-lg font-display text-sm font-bold uppercase tracking-[0.12em] cursor-pointer transition-all ${
                isRegister
                  ? 'bg-gradient-to-r from-emerald-400 to-teal-400 text-slate-950 shadow-[0_0_18px_rgba(52,211,153,0.3)]'
                  : 'text-slate-400 hover:text-slate-100 hover:bg-white/[0.04]'
              }`}
            >
              Create Account
            </button>
          </div>

          {error && (
            <div className="px-3.5 py-2.5 rounded-xl bg-rose-500/12 border border-rose-400/40 text-rose-200 text-xs leading-relaxed text-center">
              {error}
            </div>
          )}

          <div className="flex flex-col gap-3.5">
            <div>
              <label className="text-[11px] font-mono uppercase tracking-[0.14em] text-slate-400 block mb-1.5">
                Commander Callsign
              </label>
              <input
                type="text"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
                autoComplete="username"
                placeholder="Enter username"
                className="w-full px-3.5 py-2.5 rounded-xl bg-[#040814]/85 border border-white/10 focus:border-cyan-400/70 focus:ring-2 focus:ring-cyan-400/20 focus:outline-none text-slate-100 placeholder:text-slate-600 text-sm font-mono transition"
              />
            </div>

            <div>
              <label className="text-[11px] font-mono uppercase tracking-[0.14em] text-slate-400 block mb-1.5">
                Access Key
              </label>
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                autoComplete={isRegister ? 'new-password' : 'current-password'}
                placeholder="Enter password"
                className="w-full px-3.5 py-2.5 rounded-xl bg-[#040814]/85 border border-white/10 focus:border-cyan-400/70 focus:ring-2 focus:ring-cyan-400/20 focus:outline-none text-slate-100 placeholder:text-slate-600 text-sm font-mono transition"
              />
            </div>

            {isRegister && (
              <div>
                <label className="text-[11px] font-mono uppercase tracking-[0.14em] text-slate-400 block mb-1.5">
                  Confirm Access Key
                </label>
                <input
                  type="password"
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  required
                  autoComplete="new-password"
                  placeholder="Re-enter password"
                  className="w-full px-3.5 py-2.5 rounded-xl bg-[#040814]/85 border border-white/10 focus:border-emerald-400/70 focus:ring-2 focus:ring-emerald-400/20 focus:outline-none text-emerald-200 placeholder:text-slate-600 text-sm font-mono transition"
                />
                <p className="text-[11px] text-slate-400 mt-2 leading-relaxed">
                  New accounts start at <span className="font-mono text-emerald-300">$0.00</span>. A
                  House Admin can fund your wallet from the Casino Hub.
                </p>
              </div>
            )}
          </div>

          <button
            type="submit"
            disabled={loading}
            className={`mt-1 w-full py-3 rounded-xl font-display text-base font-bold uppercase tracking-[0.14em] inline-flex items-center justify-center gap-2 transition-all cursor-pointer disabled:opacity-50 active:scale-[0.99] ${
              isRegister
                ? 'bg-gradient-to-r from-emerald-400 to-teal-400 hover:from-emerald-300 hover:to-teal-300 text-slate-950 shadow-[0_10px_28px_rgba(52,211,153,0.28)]'
                : 'bg-gradient-to-r from-cyan-400 to-sky-400 hover:from-cyan-300 hover:to-sky-300 text-slate-950 shadow-[0_10px_28px_rgba(34,211,238,0.28)]'
            }`}
          >
            <span>
              {loading
                ? isRegister
                  ? 'Creating Account...'
                  : 'Authenticating...'
                : isRegister
                ? 'Register & Enter Bridge'
                : 'Access Command Bridge'}
            </span>
            {!loading && <IconArrowRight size={16} />}
          </button>

          <div className="pt-2 border-t border-white/[0.06] flex items-center justify-between text-[10px] font-mono text-slate-500">
            <span>UPLINK: {API_BASE_URL.replace(/^https?:\/\//, '')}</span>
            <span className="inline-flex items-center gap-1.5 text-emerald-400/80">
              <span className="w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse" />
              TLS / PGSQL
            </span>
          </div>
        </form>
      </div>
    </div>
  );
};
