// src/App.tsx
import { useState, useEffect, useCallback } from 'react';
import { LoginScreen } from './components/system/LoginScreen';
import { MainMenu } from './components/system/MainMenu';
import { GarageDashboard } from './components/garage/GarageDashboard';
import { PracticeViewport } from './components/sandbox/PracticeViewport';
import { DeveloperSettingsDashboard } from './components/system/DeveloperSettingsDashboard';
import { TdmUnitSelectionScreen } from './components/teamDeathMatch/unitSelection';
import { TdmViewport } from './components/teamDeathMatch/tdmViewport';
import { CasinoLobby } from './components/casino/CasinoLobby';
import { CasinoAdminDashboard } from './components/casino/admin/CasinoAdminDashboard';
import { SpacePiratesTableView } from './components/casino/spacePirates/SpacePiratesTableView';
import { BasicMatchViewport } from './components/basicMatch/BasicMatchViewport';
import {
  BasicMatchLoadoutSelect,
  SelectedBasicMatchLoadout,
} from './components/basicMatch/BasicMatchLoadoutSelect';
import { MapBuilderTab, UniversalMapBuilder } from './components/mapBuilder/UniversalMapBuilder';
import { MapPickerModal } from './components/common/MapPickerModal';
import { fetchWallet, PlayerSession, setAuthToken } from './services/walletService';
import { refreshUnitTemplates } from './hooks/useUnitTemplates';

export type AppView =
  | 'login'
  | 'main-menu'
  | 'garage'
  | 'basic-match-loadout-select'
  | 'basic-match-map-select'
  | 'basic-match'
  | 'sandbox-map-select'
  | 'sandbox-mode'
  | 'developer-settings'
  | 'tdm-unit-select'
  | 'tdm-map-select'
  | 'tdm-viewport'
  | 'casino-lobby'
  | 'casino-admin'
  | 'space-pirates'
  | 'universal-map-builder';

const formatUnitLabel = (id: string) =>
  id
    .split('_')
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ');

export default function App() {
  const [player, setPlayer] = useState<PlayerSession | null>(null);
  const [view, setView] = useState<AppView>('login');
  const [selectedMapId, setSelectedMapId] = useState<number>(0);
  const [activeCasinoTableId, setActiveCasinoTableId] = useState<string>('sp-table-1');
  const [mapBuilderInitialTab, setMapBuilderInitialTab] = useState<MapBuilderTab>('composer');

  // TDM & Basic Match Pre-Launch State
  const [tdmPilotedUnit, setTdmPilotedUnit] = useState<string>('viper_interceptor');
  const [tdmCustomPool, setTdmCustomPool] = useState<string[]>([]);
  const [basicMatchLoadoutSlot, setBasicMatchLoadoutSlot] = useState<number>(1);
  const [basicMatchLoadoutMeta, setBasicMatchLoadoutMeta] =
    useState<SelectedBasicMatchLoadout | null>(null);

  useEffect(() => {
    const savedUser = localStorage.getItem('spacetactics_user');
    if (savedUser) {
      try {
        const parsed = JSON.parse(savedUser);
        if (typeof parsed?.token !== 'string' || !parsed.token.trim()) {
          localStorage.removeItem('spacetactics_user');
          setAuthToken(null);
          return;
        }
        setAuthToken(parsed.token);
        const restored: PlayerSession = {
          id: parsed.id,
          username: parsed.username,
          role: parsed.role === 'house_admin' ? 'house_admin' : 'player',
          walletId: parsed.walletId,
          balanceCents: typeof parsed.balanceCents === 'number' ? parsed.balanceCents : 0,
          token: parsed.token,
        };
        setPlayer(restored);
        setView('main-menu');

        // Refresh real role & balance from PostgreSQL on restore
        fetchWallet(restored.id)
          .then(({ wallet }) => {
            const synced: PlayerSession = {
              id: wallet.playerId,
              username: wallet.username,
              role: wallet.role,
              walletId: wallet.walletId,
              balanceCents: wallet.balanceCents,
              token: restored.token,
            };
            localStorage.setItem('spacetactics_user', JSON.stringify(synced));
            setPlayer(synced);
          })
          .catch((err: Error & { status?: number }) => {
            if (err?.status === 401 || err?.status === 403) {
              localStorage.removeItem('spacetactics_user');
              setAuthToken(null);
              setPlayer(null);
              setView('login');
            }
          });
      } catch {
        localStorage.removeItem('spacetactics_user');
        setAuthToken(null);
      }
    }
  }, []);

  // Pre-warm shared PostgreSQL unit templates once logged in
  useEffect(() => {
    if (player) {
      refreshUnitTemplates();
    }
  }, [player]);

  const handleLoginSuccess = (user: PlayerSession) => {
    setAuthToken(user.token || null);
    setPlayer(user);
    setView('main-menu');
  };

  const handleBalanceSync = useCallback((balanceCents: number) => {
    setPlayer((prev) => {
      if (!prev || prev.balanceCents === balanceCents) return prev;
      const next = { ...prev, balanceCents };
      localStorage.setItem('spacetactics_user', JSON.stringify(next));
      return next;
    });
  }, []);

  const handleLogout = () => {
    localStorage.removeItem('spacetactics_user');
    setAuthToken(null);
    setPlayer(null);
    setView('login');
  };

  const openMapBuilder = (tab: MapBuilderTab = 'composer') => {
    setMapBuilderInitialTab(tab);
    setView('universal-map-builder');
  };

  if (view === 'login' || !player) {
    return <LoginScreen onLoginSuccess={handleLoginSuccess} />;
  }

  // Full-Screen Tactical Command Bridge Hub
  if (view === 'main-menu') {
    return (
      <MainMenu
        player={player}
        onNavigate={setView}
        onOpenMapBuilder={openMapBuilder}
        onLogout={handleLogout}
      />
    );
  }

  // TDM Flow: 1. Unit Selection & Spawn Pool Config
  if (view === 'tdm-unit-select') {
    return (
      <TdmUnitSelectionScreen
        onBack={() => setView('main-menu')}
        onProceedToMapSelect={(pilotedUnit, customPool) => {
          setTdmPilotedUnit(pilotedUnit);
          setTdmCustomPool(customPool);
          setView('tdm-map-select');
        }}
      />
    );
  }

  // TDM Flow: 2. Shared Pre-Launch Map Picker
  if (view === 'tdm-map-select') {
    return (
      <MapPickerModal
        mode="tdm"
        subtitle={`Piloted Hull: ${formatUnitLabel(tdmPilotedUnit)} · Spawn Pool: ${tdmCustomPool.length} Classes`}
        onBack={() => setView('tdm-unit-select')}
        onLaunch={(mapId) => {
          setSelectedMapId(mapId);
          setView('tdm-viewport');
        }}
        onOpenMapBuilder={() => openMapBuilder('composer')}
      />
    );
  }

  // TDM Flow: 3. 60Hz Viewport & End-of-Match Modal
  if (view === 'tdm-viewport') {
    return (
      <TdmViewport
        mapId={selectedMapId}
        pilotedUnit={tdmPilotedUnit}
        customPool={tdmCustomPool}
        onBackToMenu={() => setView('main-menu')}
        onChangeLoadout={() => setView('tdm-unit-select')}
      />
    );
  }

  // Unit Testing Sandbox Flow: 1. Shared Pre-Launch Map Picker
  if (view === 'sandbox-map-select') {
    return (
      <MapPickerModal
        mode="sandbox"
        onBack={() => setView('main-menu')}
        onLaunch={(mapId) => {
          setSelectedMapId(mapId);
          setView('sandbox-mode');
        }}
        onOpenMapBuilder={() => openMapBuilder('composer')}
      />
    );
  }

  // Unit Testing Sandbox Flow: 2. 60Hz Sandbox Viewport
  if (view === 'sandbox-mode') {
    return (
      <PracticeViewport
        mapId={selectedMapId}
        onNavigateGarage={() => setView('garage')}
        onNavigateHome={() => setView('main-menu')}
        onLogout={handleLogout}
      />
    );
  }

  // 100W Basic Match Flow: 1. Fleet Loadout Selection
  if (view === 'basic-match-loadout-select') {
    return (
      <BasicMatchLoadoutSelect
        playerId={player.id}
        initialLoadoutIndex={basicMatchLoadoutSlot}
        onBack={() => setView('main-menu')}
        onOpenGarage={() => setView('garage')}
        onProceedToMapSelect={(selected) => {
          setBasicMatchLoadoutSlot(selected.loadoutIndex);
          setBasicMatchLoadoutMeta(selected);
          setView('basic-match-map-select');
        }}
      />
    );
  }

  // 100W Basic Match Flow: 2. Shared Pre-Launch Sector Map Picker
  if (view === 'basic-match-map-select') {
    const loadoutSubtitle = basicMatchLoadoutMeta
      ? basicMatchLoadoutMeta.isEmptyFallback
        ? `Loadout: Auto 100W Preset · 100W Fleet Command vs. Enemy AI`
        : `Loadout: ${basicMatchLoadoutMeta.name} (Slot 0${basicMatchLoadoutMeta.loadoutIndex} · ${basicMatchLoadoutMeta.totalWeight}W) · 100W Fleet Command`
      : `Garage Loadout Slot 0${basicMatchLoadoutSlot} · 100W Fleet Command`;

    return (
      <MapPickerModal
        mode="basic-match"
        subtitle={loadoutSubtitle}
        onBack={() => setView('basic-match-loadout-select')}
        onLaunch={(mapId) => {
          setSelectedMapId(mapId);
          setView('basic-match');
        }}
        onOpenMapBuilder={() => openMapBuilder('composer')}
      />
    );
  }

  // 100W Basic Match Flow: 3. 60Hz Authoritative Viewport
  if (view === 'basic-match') {
    return (
      <BasicMatchViewport
        mapId={selectedMapId}
        playerId={player.id}
        loadoutIndex={basicMatchLoadoutSlot}
        onExitToMenu={() => setView('main-menu')}
        onOpenGarage={() => setView('garage')}
        onChangeLoadout={() => setView('basic-match-loadout-select')}
      />
    );
  }

  // Garage Dashboard View
  if (view === 'garage') {
    return (
      <GarageDashboard
        player={player}
        onLaunchPractice={() => setView('sandbox-map-select')}
        onLaunchBasicMatch={(loadout) => {
          setBasicMatchLoadoutSlot(loadout.loadoutIndex || 1);
          setView('basic-match-map-select');
        }}
        onLogout={handleLogout}
        onNavigateHome={() => setView('main-menu')}
      />
    );
  }

  // Developer Settings Dashboard View
  if (view === 'developer-settings') {
    return <DeveloperSettingsDashboard onNavigateHome={() => setView('main-menu')} />;
  }

  // Casino Suite Lobby (Player-facing casino game selector + personal wallet ledger)
  if (view === 'casino-lobby') {
    return (
      <CasinoLobby
        player={player}
        onBalanceSync={handleBalanceSync}
        onOpenSpacePirates={(tableId) => {
          setActiveCasinoTableId(tableId);
          setView('space-pirates');
        }}
        onBackToMenu={() => setView('main-menu')}
      />
    );
  }

  // Casino Admin Dashboard (House Treasury + Data-Driven Casino Game Configs)
  if (view === 'casino-admin') {
    return (
      <CasinoAdminDashboard
        player={player}
        onBalanceSync={handleBalanceSync}
        onBackToMenu={() => setView('main-menu')}
      />
    );
  }

  // Space Pirates 60Hz Multiplayer Casino Table
  if (view === 'space-pirates') {
    return (
      <SpacePiratesTableView
        tableId={activeCasinoTableId}
        player={player}
        onBalanceSync={handleBalanceSync}
        onExitToLobby={() => setView('casino-lobby')}
      />
    );
  }

  // Universal Map Builder (2-Tab Studio: Object Blueprints + Map Composer)
  if (view === 'universal-map-builder') {
    return (
      <UniversalMapBuilder
        initialTab={mapBuilderInitialTab}
        onExit={() => setView('main-menu')}
      />
    );
  }

  return null;
}
