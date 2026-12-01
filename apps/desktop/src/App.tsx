import React, { Suspense, lazy, useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  Cpu,
  Cloud,
  CloudDownload,
  FolderSync,
  Gamepad2,
  GitBranch,
  Layers,
  Radio,
  Search,
  Settings,
  Users,
  Wrench,
} from 'lucide-react';
import type {
  AppUpdateCheckResult,
  AppUpdatePlatform,
  DaemonSnapshot,
  FolderRuntimeState,
} from '@drivesync/shared';
import {
  APP_VERSION,
  GITHUB_RELEASES_LATEST_API,
  GITHUB_RELEASES_URL,
  formatBytes,
  normalizeEmail,
  parseGitHubReleaseForPlatform,
} from '@drivesync/shared';
import { DaemonClient } from './api/daemonClient';
import type { AppNavTab } from './components/CommandPalette';
import { FoldersPage } from './pages/FoldersPage';
import type { EditionInfo } from './types/global';

// Lazy loading das telas secundárias e modais pesados para reduzir RAM e acelerar abertura
const ConnectFolderWizard = lazy(() =>
  import('./components/ConnectFolderWizard').then((m) => ({ default: m.ConnectFolderWizard })),
);
const ConnectGoogleModal = lazy(() =>
  import('./components/ConnectGoogleModal').then((m) => ({ default: m.ConnectGoogleModal })),
);
const CommandPalette = lazy(() =>
  import('./components/CommandPalette').then((m) => ({ default: m.CommandPalette })),
);
const ActivityPage = lazy(() =>
  import('./pages/ActivityPage').then((m) => ({ default: m.ActivityPage })),
);
const BranchGraphPage = lazy(() =>
  import('./pages/BranchGraphPage').then((m) => ({ default: m.BranchGraphPage })),
);
const DevicesAndPeoplePage = lazy(() =>
  import('./pages/DevicesAndPeoplePage').then((m) => ({ default: m.DevicesAndPeoplePage })),
);
const ServicesPage = lazy(() =>
  import('./pages/ServicesPage').then((m) => ({ default: m.ServicesPage })),
);
const SettingsPage = lazy(() =>
  import('./pages/SettingsPage').then((m) => ({ default: m.SettingsPage })),
);
const StreamPage = lazy(() =>
  import('./pages/StreamPage').then((m) => ({ default: m.StreamPage })),
);
const EmulatorsPage = lazy(() =>
  import('./pages/EmulatorsPage').then((m) => ({ default: m.EmulatorsPage })),
);
const IFCloudSettingsPage = lazy(() =>
  import('./pages/IFCloudSettingsPage').then((m) => ({ default: m.IFCloudSettingsPage })),
);
const ToolsPage = lazy(() =>
  import('./pages/ToolsPage').then((m) => ({ default: m.ToolsPage })),
);

function mapDesktopPlatform(raw: string | undefined): AppUpdatePlatform {
  if (raw === 'win32') return 'windows';
  if (raw === 'darwin') return 'macos';
  return 'linux';
}

export const App: React.FC<{ overrideClient?: DaemonClient }> = ({ overrideClient }) => {
  const [client, setClient] = useState<DaemonClient | null>(overrideClient ?? null);
  const [snapshot, setSnapshot] = useState<DaemonSnapshot | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [tab, setTab] = useState<AppNavTab>('folders');
  const [edition, setEdition] = useState<EditionInfo | null>(null);
  const [editionReady, setEditionReady] = useState<boolean>(
    () => !window.driveSyncDesktop?.getEditionInfo,
  );
  const isIFCloud = edition?.edition === 'ifcloud';
  const appName = edition?.appName || 'DriveSync';

  // Detecta a edição (IFCloud = UI leve só com Jogos, Emuladores e Configurações)
  useEffect(() => {
    let cancelled = false;
    const getter = window.driveSyncDesktop?.getEditionInfo;
    if (!getter) {
      setEditionReady(true);
      return undefined;
    }
    void getter()
      .then((info) => {
        if (cancelled || !info) return;
        setEdition(info);
        if (info.edition === 'ifcloud') {
          setTab('games');
          document.title = `${info.appName} — Jogos`;
        }
      })
      .catch(() => {})
      .finally(() => {
        if (!cancelled) setEditionReady(true);
      });
    return () => {
      cancelled = true;
    };
  }, []);
  const [graphFolderId, setGraphFolderId] = useState<string | undefined>(undefined);
  const [activityTab, setActivityTab] = useState<'activity' | 'blocked_4gb' | 'blocked_sender'>('activity');
  const [showWizard, setShowWizard] = useState(false);
  const [showConnectGoogle, setShowConnectGoogle] = useState(false);
  const [showPalette, setShowPalette] = useState(false);
  const [togglingGameMode, setTogglingGameMode] = useState(false);
  const [authError, setAuthError] = useState<string | null>(null);
  const [updateInfo, setUpdateInfo] = useState<AppUpdateCheckResult | null>(null);
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [installingUpdate, setInstallingUpdate] = useState(false);
  const [updateMessage, setUpdateMessage] = useState<string | null>(null);

  const checkUpdates = useCallback(
    async (manual = false) => {
      if (!manual && overrideClient && !window.driveSyncDesktop?.checkForUpdates) {
        return;
      }
      setCheckingUpdate(true);
      if (manual) setUpdateMessage(null);
      try {
        let info: AppUpdateCheckResult;
        if (window.driveSyncDesktop?.checkForUpdates) {
          info = await window.driveSyncDesktop.checkForUpdates(false);
        } else {
          const res = await fetch(GITHUB_RELEASES_LATEST_API, {
            headers: { Accept: 'application/vnd.github+json' },
          });
          if (!res.ok) throw new Error(`HTTP ${res.status}`);
          const payload = await res.json();
          const platform = mapDesktopPlatform(window.driveSyncDesktop?.getPlatformInfo().platform);
          info = parseGitHubReleaseForPlatform(payload, APP_VERSION, platform);
        }
        setUpdateInfo(info);
        if (manual) {
          setUpdateMessage(
            info.hasUpdate
              ? `Nova versão v${info.latestVersion} disponível!`
              : `Você já está usando a versão mais recente (v${APP_VERSION}).`,
          );
        }
      } catch (err) {
        if (manual) {
          setUpdateMessage(
            err instanceof Error
              ? `Erro ao verificar atualizações: ${err.message}`
              : 'Erro ao verificar atualizações.',
          );
        }
      } finally {
        setCheckingUpdate(false);
      }
    },
    [overrideClient],
  );

  const handleInstallUpdate = useCallback(async () => {
    setInstallingUpdate(true);
    setUpdateMessage(null);
    try {
      if (window.driveSyncDesktop?.installUpdate) {
        const res = await window.driveSyncDesktop.installUpdate(updateInfo?.downloadUrl);
        setUpdateMessage(res.detail || 'Atualização iniciada.');
      } else {
        window.open(updateInfo?.downloadUrl || GITHUB_RELEASES_URL, '_blank', 'noopener,noreferrer');
      }
    } catch (err) {
      setUpdateMessage(
        err instanceof Error ? `Falha ao atualizar: ${err.message}` : 'Falha ao iniciar atualização.',
      );
      setInstallingUpdate(false);
    }
  }, [updateInfo]);

  useEffect(() => {
    if (!editionReady || isIFCloud) return undefined;
    void checkUpdates(false);
    if (!window.driveSyncDesktop?.onUpdateAvailable) return undefined;
    return window.driveSyncDesktop.onUpdateAvailable((info) => {
      setUpdateInfo(info);
    });
  }, [checkUpdates, editionReady, isIFCloud]);

  // Atalho global Ctrl+K / Cmd+K para abrir Paleta de Comandos
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (isIFCloud) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setShowPalette((open) => !open);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [isIFCloud]);

  useEffect(() => {
    if (overrideClient) {
      setClient(overrideClient);
      return;
    }
    let cancelled = false;
    async function init() {
      try {
        const conn = window.driveSyncDesktop
          ? await window.driveSyncDesktop.getDaemonConnection()
          : {
              baseUrl: 'http://127.0.0.1:47831',
              wsUrl: 'ws://127.0.0.1:47831/ws',
              token: '',
            };
        if (!cancelled) {
          setClient(new DaemonClient(conn));
        }
      } catch (err) {
        if (!cancelled) {
          setLoadError(err instanceof Error ? err.message : String(err));
        }
      }
    }
    void init();
    return () => {
      cancelled = true;
    };
  }, [overrideClient]);

  const refresh = useCallback(async () => {
    if (!client) return;
    try {
      const snap = await client.getSnapshot();
      setSnapshot(snap);
      setLoadError(null);
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : String(err));
    }
  }, [client]);

  useEffect(() => {
    if (!client) return;
    void refresh();
    let dirtyTimer: ReturnType<typeof setTimeout> | null = null;
    const scheduleRefresh = () => {
      if (dirtyTimer) return;
      dirtyTimer = setTimeout(() => {
        dirtyTimer = null;
        void refresh();
      }, 250);
    };
    const unsub = client.connectWebSocket((ev) => {
      if (ev.type === 'folder_runtime' && ev.payload) {
        const rt = ev.payload as FolderRuntimeState;
        setSnapshot((prev) =>
          prev
            ? {
                ...prev,
                runtime: {
                  ...prev.runtime,
                  [rt.folderId]: rt,
                },
              }
            : prev,
        );
        return;
      }
      if (ev.type === 'auth_result') {
        const res = ev.payload as { ok?: boolean; error?: string };
        if (res && res.ok === false && res.error) {
          setAuthError(res.error);
        } else {
          setAuthError(null);
        }
        void refresh();
        return;
      }
      if (ev.type === 'snapshot_dirty') {
        scheduleRefresh();
      }
    });
    return () => {
      if (dirtyTimer) clearTimeout(dirtyTimer);
      unsub();
    };
  }, [client, refresh]);

  const handleToggleGameMode = useCallback(async () => {
    if (!client || !snapshot || typeof client.setGameMode !== 'function') return;
    setTogglingGameMode(true);
    try {
      const updated = await client.setGameMode(!snapshot.settings.gameMode);
      setSnapshot((prev) => (prev ? { ...prev, settings: updated } : prev));
    } catch {
      await refresh();
    } finally {
      setTogglingGameMode(false);
    }
  }, [client, snapshot, refresh]);

  const handleSyncAll = useCallback(async () => {
    if (!client || !snapshot) return;
    for (const folder of snapshot.folders) {
      if (!folder.paused) {
        await client.syncNow(folder.id).catch(() => {});
      }
    }
    await refresh();
  }, [client, snapshot, refresh]);

  const blocked4gbCount = useMemo(
    () => snapshot?.blockedFiles.filter((b) => b.reason === 'exceeds_4gb').length ?? 0,
    [snapshot],
  );

  const myDevicesCount = useMemo(() => {
    if (!snapshot) return 0;
    const myEmail = normalizeEmail(snapshot.account.email);
    const seen = new Set<string>();
    for (const d of snapshot.devices) {
      const devEmail = normalizeEmail(d.accountEmail);
      const isMine = myEmail ? d.isCurrentDevice || devEmail === myEmail : Boolean(d.isCurrentDevice);
      if (isMine) seen.add(d.deviceId);
    }
    return seen.size;
  }, [snapshot]);

  if (loadError && !snapshot) {
    return (
      <div className="content" style={{ margin: '48px auto' }}>
        <div className="card">
          <h2 style={{ marginTop: 0 }}>Conectando ao motor do {appName}...</h2>
          <p style={{ color: 'var(--text-muted)' }}>{loadError}</p>
          <button type="button" className="btn btn-primary" onClick={() => void refresh()}>
            Tentar novamente
          </button>
        </div>
      </div>
    );
  }

  if (!client || !snapshot || !editionReady) {
    return (
      <div className="content" style={{ margin: '48px auto' }}>
        <div className="card">Carregando {appName}...</div>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-logo">
            <Cloud size={19} />
          </div>
          <div>
            <div className="brand-title">{appName}</div>
            <div className="brand-sub">
              {isIFCloud ? `Jogos Plug & Play • v${APP_VERSION}` : `Simples e seguro • v${APP_VERSION}`}
            </div>
          </div>
        </div>

        {isIFCloud ? (
          <>
            <button
              type="button"
              className={`nav-btn ${tab === 'games' ? 'active' : ''}`}
              onClick={() => setTab('games')}
            >
              <Gamepad2 size={17} /> Jogos
            </button>
            <button
              type="button"
              className={`nav-btn ${tab === 'emulators' ? 'active' : ''}`}
              onClick={() => setTab('emulators')}
            >
              <Cpu size={17} /> Emuladores
            </button>
            <button
              type="button"
              className={`nav-btn ${tab === 'settings' ? 'active' : ''}`}
              onClick={() => setTab('settings')}
            >
              <Settings size={17} /> Configurações
            </button>
            <div className="sidebar-footer">
              <div>
                <strong>Modo:</strong> Jogos Plug &amp; Play
              </div>
              <div style={{ marginTop: 4 }}>Nuvem pública ativa</div>
            </div>
          </>
        ) : (
          <>

        <button
          type="button"
          className={`nav-btn ${tab === 'folders' ? 'active' : ''}`}
          onClick={() => setTab('folders')}
        >
          <FolderSync size={17} /> Pastas
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'graph' ? 'active' : ''}`}
          onClick={() => setTab('graph')}
        >
          <GitBranch size={17} /> Grafo & Branches
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'games' ? 'active' : ''}`}
          onClick={() => setTab('games')}
        >
          <Gamepad2 size={17} /> Jogos
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'stream' ? 'active' : ''}`}
          onClick={() => setTab('stream')}
        >
          <Radio size={17} /> Streaming
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'tools' ? 'active' : ''}`}
          onClick={() => setTab('tools')}
        >
          <Wrench size={17} /> Ferramentas
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'services' ? 'active' : ''}`}
          onClick={() => setTab('services')}
        >
          <Layers size={17} /> Serviços
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'devices' ? 'active' : ''}`}
          onClick={() => setTab('devices')}
        >
          <Users size={17} /> Meus Dispositivos
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'activity' ? 'active' : ''}`}
          onClick={() => {
            setActivityTab('activity');
            setTab('activity');
          }}
        >
          <Activity size={17} /> Atividade
          {blocked4gbCount > 0 && <span className="nav-badge">{blocked4gbCount}</span>}
        </button>

        <button
          type="button"
          className={`nav-btn ${tab === 'settings' ? 'active' : ''}`}
          onClick={() => setTab('settings')}
        >
          <Settings size={17} /> Configurações
        </button>

        <div className="sidebar-footer">
          <div>
            <strong>Limite de upload:</strong> {formatBytes(snapshot.settings.maxUploadBytes)}
          </div>
          <div style={{ marginTop: 4 }}>Meus dispositivos: {myDevicesCount}</div>
        </div>
          </>
        )}
      </aside>

      <div className="main-area">
        <header className="topbar">
          <span style={{ fontSize: 13, color: 'var(--text-muted)' }}>
            Dispositivo: <strong>{snapshot.settings.deviceName}</strong>
          </span>

          <div className="topbar-actions">
            {!isIFCloud && (
            <button
              type="button"
              className="cmd-trigger"
              aria-label="Abrir paleta de comandos"
              onClick={() => setShowPalette(true)}
            >
              <Search size={14} />
              <span>Comandos</span>
              <span className="kbd">Ctrl+K</span>
            </button>
            )}

            <button
              type="button"
              className={`gamemode-pill ${snapshot.settings.gameMode ? 'active' : ''}`}
              disabled={togglingGameMode}
              onClick={() => void handleToggleGameMode()}
              title="Pausa sincronizações em segundo plano enquanto você joga ou trabalha"
            >
              <Gamepad2 size={14} />
              <span>{snapshot.settings.gameMode ? 'Modo Jogo ativo' : 'Modo Jogo'}</span>
            </button>

            {isIFCloud ? (
              <span className="account-pill" title="Biblioteca pública de jogos ativa (sem login)">
                <span className="dot ok" />
                <span>{appName} • Sem Login</span>
              </span>
            ) : (
            <button
              type="button"
              className="account-pill"
              onClick={() => setShowConnectGoogle(true)}
            >
              <span className={`dot ${snapshot.account.connected ? 'ok' : 'warn'}`} />
              <span>
                {snapshot.account.connected
                  ? snapshot.account.email || 'Google Drive conectado'
                  : 'Conectar Google Drive'}
              </span>
            </button>
            )}
          </div>
        </header>

        <main className={tab === 'graph' ? 'content-fullbleed' : 'content'}>
          {!isIFCloud && updateInfo?.hasUpdate && tab !== 'graph' && (
            <div className="card" style={{ borderColor: 'var(--primary)', marginBottom: 16 }}>
              <div className="row-inline" style={{ justifyContent: 'space-between', gap: 12 }}>
                <div>
                  <strong style={{ fontSize: 14 }}>
                    Nova atualização disponível: v{updateInfo.latestVersion}
                  </strong>
                  <div style={{ fontSize: 12.5, color: 'var(--text-muted)', marginTop: 2 }}>
                    Versão instalada: v{APP_VERSION}
                    {updateInfo.assetSizeBytes ? ` • ${formatBytes(updateInfo.assetSizeBytes)}` : ''}
                  </div>
                </div>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={installingUpdate}
                  onClick={() => void handleInstallUpdate()}
                >
                  <CloudDownload size={15} />
                  {installingUpdate ? 'Atualizando...' : 'Atualizar agora'}
                </button>
              </div>
            </div>
          )}

          {tab === 'folders' && !isIFCloud && (
            <FoldersPage
              client={client}
              snapshot={snapshot}
              onOpenWizard={() => setShowWizard(true)}
              onOpenConnectGoogle={() => setShowConnectGoogle(true)}
              onNavigateBlocked={() => {
                setActivityTab('blocked_4gb');
                setTab('activity');
              }}
              onOpenGraph={(folderId) => {
                setGraphFolderId(folderId);
                setTab('graph');
              }}
              onRefresh={refresh}
            />
          )}

          <Suspense fallback={<div className="empty-state">Carregando...</div>}>
            {tab === 'graph' && (
              <BranchGraphPage
                client={client}
                snapshot={snapshot}
                initialFolderId={graphFolderId}
                onRefreshSnapshot={refresh}
              />
            )}

            {tab === 'games' && (
              <StreamPage
                key="games"
                mode="games"
                isIFCloud={isIFCloud}
                client={client}
                snapshot={snapshot}
                onRefreshSnapshot={refresh}
              />
            )}

            {tab === 'stream' && (
              <StreamPage
                key="stream"
                mode="stream"
                client={client}
                snapshot={snapshot}
                onRefreshSnapshot={refresh}
              />
            )}

            {tab === 'tools' && (
              <ToolsPage client={client} snapshot={snapshot} onRefreshSnapshot={refresh} />
            )}

            {tab === 'services' && (
              <ServicesPage
                client={client}
                snapshot={snapshot}
                onOpenConnectGoogle={() => setShowConnectGoogle(true)}
                onOpenConnectFolder={() => setShowWizard(true)}
                onRefresh={refresh}
              />
            )}

            {tab === 'devices' && (
              <DevicesAndPeoplePage client={client} snapshot={snapshot} onRefresh={refresh} />
            )}

            {tab === 'activity' && (
              <ActivityPage key={activityTab} snapshot={snapshot} initialTab={activityTab} />
            )}

            {tab === 'emulators' && <EmulatorsPage client={client} />}

            {tab === 'settings' && isIFCloud && (
              <IFCloudSettingsPage
                client={client}
                snapshot={snapshot}
                edition={edition}
                onRefresh={refresh}
              />
            )}

            {tab === 'settings' && !isIFCloud && (
              <SettingsPage
                client={client}
                snapshot={snapshot}
                updateInfo={updateInfo}
                checkingUpdate={checkingUpdate}
                installingUpdate={installingUpdate}
                updateMessage={updateMessage}
                onCheckUpdate={() => void checkUpdates(true)}
                onInstallUpdate={() => void handleInstallUpdate()}
                onOpenConnectGoogle={() => setShowConnectGoogle(true)}
                onRefresh={refresh}
              />
            )}
          </Suspense>
        </main>
      </div>

      <Suspense fallback={null}>
        {showPalette && !isIFCloud && (
          <CommandPalette
            client={client}
            snapshot={snapshot}
            onNavigate={(nextTab) => setTab(nextTab)}
            onSyncAll={handleSyncAll}
            onToggleGameMode={handleToggleGameMode}
            onClose={() => setShowPalette(false)}
          />
        )}

        {showConnectGoogle && (
          <ConnectGoogleModal
            client={client}
            account={snapshot.account}
            externalError={authError}
            onClose={() => {
              setAuthError(null);
              setShowConnectGoogle(false);
            }}
            onUpdated={refresh}
          />
        )}

        {showWizard && (
          <ConnectFolderWizard
            client={client}
            defaultOnRemoteDelete={snapshot.settings.defaultOnRemoteDelete}
            githubAccount={snapshot.github}
            onClose={() => setShowWizard(false)}
            onCreated={refresh}
          />
        )}
      </Suspense>
    </div>
  );
};
