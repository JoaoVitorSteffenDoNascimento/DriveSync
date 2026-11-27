import React, { useEffect, useState } from 'react';
import {
  Check,
  CheckCircle2,
  CloudDownload,
  Copy,
  Cpu,
  ExternalLink,
  FolderOpen,
  Gamepad2,
  Gauge,
  LogOut,
  Moon,
  RefreshCw,
  Share2,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import type {
  AppSettings,
  AppUpdateCheckResult,
  DaemonSnapshot,
  MemoryProfile,
  RemoteDeletePolicy,
} from '@drivesync/shared';
import { APP_VERSION, formatBytes } from '@drivesync/shared';
import type { DaemonClient } from '../api/daemonClient';

const DOWNLOAD_SITE_URL = 'https://joaovitorsteffendonascimento.github.io/DriveSync/';
const RELEASES_URL = 'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases';

const MEMORY_PROFILES: Array<{
  id: MemoryProfile;
  title: string;
  target: string;
  detail: string;
}> = [
  {
    id: 'ultra_light',
    title: 'Ultra-Leve',
    target: '≤ 50 MiB daemon',
    detail: 'GC agressivo (30%) e limite de 48 MiB no motor Go. Ideal para PCs modestos.',
  },
  {
    id: 'balanced',
    title: 'Equilibrado',
    target: 'Até 96 MiB daemon',
    detail: 'Equilíbrio entre baixo uso de RAM e velocidade em pastas com muitos arquivos.',
  },
  {
    id: 'performance',
    title: 'Performance',
    target: 'Até 160 MiB daemon',
    detail: 'Menos ciclos de GC para transferências intensas e múltiplos streams.',
  },
];

interface Props {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  updateInfo: AppUpdateCheckResult | null;
  checkingUpdate: boolean;
  installingUpdate: boolean;
  updateMessage: string | null;
  onCheckUpdate: () => void;
  onInstallUpdate: () => void;
  onOpenConnectGoogle: () => void;
  onRefresh: () => Promise<void>;
}

export const SettingsPage: React.FC<Props> = ({
  client,
  snapshot,
  updateInfo,
  checkingUpdate,
  installingUpdate,
  updateMessage,
  onCheckUpdate,
  onInstallUpdate,
  onOpenConnectGoogle,
  onRefresh,
}) => {
  const [form, setForm] = useState<AppSettings>(snapshot.settings);
  const [saving, setSaving] = useState(false);
  const [savedNotice, setSavedNotice] = useState<string | null>(null);
  const [quickBusy, setQuickBusy] = useState(false);
  const [copiedLink, setCopiedLink] = useState(false);
  const [confirmUninstall, setConfirmUninstall] = useState(false);
  const [purgeOnUninstall, setPurgeOnUninstall] = useState(false);
  const [uninstalling, setUninstalling] = useState(false);
  const [uninstallStatus, setUninstallStatus] = useState<string | null>(null);

  useEffect(() => {
    setForm((prev) => ({
      ...prev,
      gameMode: snapshot.settings.gameMode,
      memoryProfile: snapshot.settings.memoryProfile,
    }));
  }, [snapshot.settings.gameMode, snapshot.settings.memoryProfile]);

  const handleCopyShareLink = async () => {
    try {
      await navigator.clipboard.writeText(DOWNLOAD_SITE_URL);
      setCopiedLink(true);
      setTimeout(() => setCopiedLink(false), 2500);
    } catch {
      setCopiedLink(false);
    }
  };

  const platform = window.driveSyncDesktop?.getPlatformInfo().platform ?? 'linux';
  const activeProfile: MemoryProfile = form.memoryProfile || 'ultra_light';

  const handleSelectMemoryProfile = async (profile: MemoryProfile) => {
    setForm((prev) => ({ ...prev, memoryProfile: profile }));
    if (typeof client.setMemoryProfile !== 'function') return;
    setQuickBusy(true);
    setSavedNotice(null);
    try {
      await client.setMemoryProfile(profile);
      await onRefresh();
      setSavedNotice('Perfil de memória aplicado ao motor Go.');
    } finally {
      setQuickBusy(false);
    }
  };

  const handleToggleGameMode = async (enabled: boolean) => {
    setForm((prev) => ({ ...prev, gameMode: enabled }));
    if (typeof client.setGameMode !== 'function') return;
    setQuickBusy(true);
    setSavedNotice(null);
    try {
      await client.setGameMode(enabled);
      await onRefresh();
      setSavedNotice(
        enabled
          ? 'Modo Jogo / Foco ativado — sincronizações em segundo plano pausadas.'
          : 'Modo Jogo / Foco desativado.',
      );
    } finally {
      setQuickBusy(false);
    }
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setSavedNotice(null);
    try {
      await client.updateSettings(form);
      if (window.driveSyncDesktop) {
        await window.driveSyncDesktop.setAutoStart(form.startOnBoot);
      }
      await onRefresh();
      setSavedNotice('Configurações salvas');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Configurações</h1>
          <p className="page-subtitle">
            Perfil de memória, Modo Jogo, controle de banda, horário silencioso, conta Google Drive
            e preferências do dispositivo.
          </p>
        </div>
      </div>

      {/* Desempenho, Memória & Modo Jogo */}
      <div className="card">
        <div className="row-wrap" style={{ justifyContent: 'space-between', marginBottom: 12 }}>
          <div className="row-inline">
            <Cpu size={18} color="var(--primary)" />
            <h2 className="section-heading" style={{ margin: 0 }}>
              Perfil de Memória & Modo Jogo
            </h2>
          </div>
          <button
            type="button"
            className={`gamemode-pill ${form.gameMode ? 'active' : ''}`}
            disabled={quickBusy}
            onClick={() => void handleToggleGameMode(!form.gameMode)}
          >
            <Gamepad2 size={14} />
            {form.gameMode ? 'Modo Jogo / Foco: Ativo' : 'Ativar Modo Jogo / Foco'}
          </button>
        </div>

        <p className="page-subtitle" style={{ marginBottom: 12 }}>
          Ajuste o orçamento de RAM do daemon em tempo real sem reiniciar o DriveSync.
        </p>

        <div className="choice-grid-3">
          {MEMORY_PROFILES.map((item) => {
            const selected = activeProfile === item.id;
            return (
              <button
                key={item.id}
                type="button"
                className={`choice-card ${selected ? 'selected' : ''}`}
                disabled={quickBusy}
                onClick={() => void handleSelectMemoryProfile(item.id)}
              >
                <div className="row-inline" style={{ justifyContent: 'space-between', width: '100%' }}>
                  <strong>{item.title}</strong>
                  <span className={`badge ${selected ? 'badge-syncing' : 'badge-muted'}`}>
                    {item.target}
                  </span>
                </div>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>{item.detail}</span>
              </button>
            );
          })}
        </div>
      </div>

      <div className="card">
        <div className="row-inline" style={{ justifyContent: 'space-between', gap: 12 }}>
          <div>
            <strong style={{ fontSize: 15 }}>Atualização do Aplicativo</strong>
            <div style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 4 }}>
              Versão instalada: <strong className="tabular-nums">v{APP_VERSION}</strong>
              {updateInfo?.hasUpdate
                ? ` • Nova versão v${updateInfo.latestVersion} disponível!`
                : updateInfo
                  ? ' • Aplicativo atualizado'
                  : ''}
            </div>
            {updateMessage && (
              <div style={{ fontSize: 12.5, color: 'var(--primary)', marginTop: 4 }}>
                {updateMessage}
              </div>
            )}
          </div>

          <div className="row-inline">
            <button
              type="button"
              className="btn btn-sm"
              disabled={checkingUpdate || installingUpdate}
              onClick={onCheckUpdate}
            >
              <RefreshCw size={14} />
              {checkingUpdate ? 'Verificando...' : 'Verificar atualizações'}
            </button>
            <button
              type="button"
              className={`btn btn-sm ${updateInfo?.hasUpdate ? 'btn-primary' : ''}`}
              disabled={installingUpdate}
              onClick={onInstallUpdate}
            >
              <CloudDownload size={14} />
              {installingUpdate
                ? 'Atualizando...'
                : updateInfo?.hasUpdate
                  ? `Atualizar agora (v${updateInfo.latestVersion})`
                  : 'Reinstalar versão mais recente'}
            </button>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="row-inline" style={{ justifyContent: 'space-between' }}>
          <div>
            <strong style={{ fontSize: 15 }}>Conta Google Drive</strong>
            <div style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 4 }}>
              {snapshot.account.connected
                ? `Conectado como ${snapshot.account.displayName || snapshot.account.email} (${snapshot.account.email})`
                : 'Nenhuma conta conectada ainda.'}
            </div>
          </div>

          <div className="row-inline">
            <button type="button" className="btn btn-sm" onClick={onOpenConnectGoogle}>
              {snapshot.account.connected ? 'Trocar conta' : 'Conectar conta'}
            </button>
            {snapshot.account.connected && (
              <button
                type="button"
                className="btn btn-sm btn-danger"
                onClick={async () => {
                  await client.disconnectAccount();
                  await onRefresh();
                }}
              >
                <LogOut size={14} /> Desconectar
              </button>
            )}
          </div>
        </div>
      </div>

      <form className="card" onSubmit={handleSave}>
        <div className="form-group">
          <label className="form-label" htmlFor="cfg-device-name">
            Nome deste computador (visível na aba Dispositivos)
          </label>
          <input
            id="cfg-device-name"
            className="input"
            value={form.deviceName}
            onChange={(e) => setForm({ ...form, deviceName: e.target.value })}
          />
        </div>

        <div className="form-group">
          <label className="form-label" htmlFor="cfg-default-delete">
            Comportamento padrão quando um arquivo já baixado for apagado no Drive
          </label>
          <select
            id="cfg-default-delete"
            className="select"
            value={form.defaultOnRemoteDelete}
            onChange={(e) =>
              setForm({ ...form, defaultOnRemoteDelete: e.target.value as RemoteDeletePolicy })
            }
          >
            <option value="keep_local">
              Não apagar do PC — manter já baixados (apaga somente no Drive)
            </option>
            <option value="mirror_trash">Apagar do PC também (mover para Quarentena local)</option>
          </select>
        </div>

        <div className="form-grid-2" style={{ marginBottom: 14 }}>
          <div className="form-group" style={{ marginBottom: 0 }}>
            <label className="form-label" htmlFor="cfg-poll-sec">
              Intervalo de checagem na nuvem (segundos — Delta Sync leve)
            </label>
            <input
              id="cfg-poll-sec"
              type="number"
              min={5}
              max={3600}
              className="input tabular-nums"
              value={form.pollIntervalSeconds}
              onChange={(e) =>
                setForm({ ...form, pollIntervalSeconds: Math.max(5, Number(e.target.value) || 15) })
              }
            />
          </div>

          <div className="form-group" style={{ marginBottom: 0 }}>
            <label className="form-label" htmlFor="cfg-sync-root">
              Pasta base para novas pastas da conta
            </label>
            <div className="row-inline">
              <input
                id="cfg-sync-root"
                className="input"
                placeholder="Ex.: /home/usuario/DriveSync"
                value={form.syncRootPath ?? ''}
                onChange={(e) => setForm({ ...form, syncRootPath: e.target.value })}
              />
              {window.driveSyncDesktop && (
                <button
                  type="button"
                  className="btn"
                  onClick={async () => {
                    const chosen = await window.driveSyncDesktop?.selectLocalFolder();
                    if (chosen) setForm({ ...form, syncRootPath: chosen });
                  }}
                >
                  <FolderOpen size={15} /> Escolher
                </button>
              )}
            </div>
          </div>
        </div>

        {/* Limitador de Banda & Quiet Hours */}
        <div className="panel-inset" style={{ marginBottom: 14 }}>
          <div className="row-inline" style={{ marginBottom: 10 }}>
            <Gauge size={16} color="var(--primary)" />
            <strong style={{ fontSize: 13.5 }}>Limitador de Banda & Horário Silencioso (Quiet Hours)</strong>
          </div>

          <div className="form-grid-2" style={{ marginBottom: 10 }}>
            <div className="form-group" style={{ marginBottom: 0 }}>
              <label className="form-label" htmlFor="cfg-max-up-kbps">
                Limite de Upload (KB/s — 0 = ilimitado)
              </label>
              <input
                id="cfg-max-up-kbps"
                type="number"
                min={0}
                step={64}
                className="input tabular-nums"
                value={form.maxUploadKbps ?? 0}
                onChange={(e) =>
                  setForm({ ...form, maxUploadKbps: Math.max(0, Number(e.target.value) || 0) })
                }
              />
            </div>

            <div className="form-group" style={{ marginBottom: 0 }}>
              <label className="form-label" htmlFor="cfg-max-down-kbps">
                Limite de Download (KB/s — 0 = ilimitado)
              </label>
              <input
                id="cfg-max-down-kbps"
                type="number"
                min={0}
                step={64}
                className="input tabular-nums"
                value={form.maxDownloadKbps ?? 0}
                onChange={(e) =>
                  setForm({ ...form, maxDownloadKbps: Math.max(0, Number(e.target.value) || 0) })
                }
              />
            </div>
          </div>

          <div className="form-grid-2">
            <div className="form-group" style={{ marginBottom: 0 }}>
              <label className="form-label row-inline" htmlFor="cfg-quiet-start">
                <Moon size={13} /> Quiet Hours — Início (HH:MM)
              </label>
              <input
                id="cfg-quiet-start"
                type="time"
                className="input tabular-nums"
                value={form.quietHoursStart ?? ''}
                onChange={(e) => setForm({ ...form, quietHoursStart: e.target.value })}
              />
            </div>

            <div className="form-group" style={{ marginBottom: 0 }}>
              <label className="form-label row-inline" htmlFor="cfg-quiet-end">
                <Moon size={13} /> Quiet Hours — Fim (HH:MM)
              </label>
              <input
                id="cfg-quiet-end"
                type="time"
                className="input tabular-nums"
                value={form.quietHoursEnd ?? ''}
                onChange={(e) => setForm({ ...form, quietHoursEnd: e.target.value })}
              />
            </div>
          </div>
        </div>

        <div className="form-group">
          <label className="row-inline" style={{ cursor: 'pointer' }}>
            <input
              type="checkbox"
              checked={Boolean(form.autoSyncAccountFolders)}
              onChange={(e) => setForm({ ...form, autoSyncAccountFolders: e.target.checked })}
            />
            <span>Conectar automaticamente pastas encontradas na mesma conta Google usando essa pasta base</span>
          </label>
        </div>

        <div className="form-group">
          <label className="row-inline" style={{ cursor: 'pointer' }}>
            <input
              type="checkbox"
              checked={form.startOnBoot}
              onChange={(e) => setForm({ ...form, startOnBoot: e.target.checked })}
            />
            <span>Iniciar DriveSync automaticamente ao ligar o computador</span>
          </label>
        </div>

        <div className="form-group">
          <label className="row-inline" style={{ cursor: 'pointer' }}>
            <input
              type="checkbox"
              checked={form.minimizeToTray}
              onChange={(e) => setForm({ ...form, minimizeToTray: e.target.checked })}
            />
            <span>Continuar sincronizando na bandeja do sistema ao fechar a janela</span>
          </label>
        </div>

        {platform === 'linux' && (
          <div className="form-group">
            <label className="row-inline" style={{ cursor: 'pointer' }}>
              <input
                type="checkbox"
                checked={form.enableWaybarBridge}
                onChange={(e) => setForm({ ...form, enableWaybarBridge: e.target.checked })}
              />
              <span>Atualizar arquivo de status compatível com Waybar (nuvem-status.json)</span>
            </label>
          </div>
        )}

        <div className="panel-inset">
          <div className="row-inline">
            <ShieldCheck size={18} color="var(--primary)" />
            <div>
              <strong className="tabular-nums">
                Limitação fixa de upload: {formatBytes(form.maxUploadBytes)}
              </strong>
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                Arquivos acima de 4 GB são barrados automaticamente antes do envio para evitar
                travamentos e consumo excessivo de banda.
              </div>
            </div>
          </div>
        </div>

        <div className="row-inline" style={{ justifyContent: 'space-between', marginTop: 14 }}>
          <div>
            {savedNotice && (
              <span className="row-inline" style={{ color: 'var(--success)', fontSize: 13 }}>
                <CheckCircle2 size={15} /> {savedNotice}
              </span>
            )}
          </div>
          <button type="submit" className="btn btn-primary" disabled={saving}>
            {saving ? 'Salvando...' : 'Salvar configurações'}
          </button>
        </div>
      </form>

      <div className="card">
        <div className="row-inline" style={{ justifyContent: 'space-between', alignItems: 'flex-start' }}>
          <div style={{ flex: 1 }}>
            <div className="row-inline" style={{ gap: 8 }}>
              <Share2 size={17} color="var(--primary)" />
              <strong style={{ fontSize: 15 }}>Compartilhar o DriveSync</strong>
            </div>
            <p style={{ fontSize: 13, color: 'var(--text-muted)', margin: '6px 0 10px' }}>
              Envie o link abaixo para outras pessoas baixarem o instalador do Windows (.exe / .msi),
              Linux (.AppImage / .deb / .rpm / .pacman), macOS (.dmg) ou Android (.apk):
            </p>
            <code
              style={{
                display: 'block',
                fontSize: 12,
                padding: '8px 10px',
                borderRadius: 8,
                background: 'var(--surface-muted)',
                wordBreak: 'break-all',
              }}
            >
              {DOWNLOAD_SITE_URL}
            </code>
          </div>
        </div>
        <div className="row-wrap" style={{ marginTop: 12, gap: 8 }}>
          <button type="button" className="btn btn-primary" onClick={handleCopyShareLink}>
            {copiedLink ? <Check size={15} /> : <Copy size={15} />}
            {copiedLink ? 'Link copiado!' : 'Copiar link de download'}
          </button>
          <a
            className="btn"
            href={DOWNLOAD_SITE_URL}
            target="_blank"
            rel="noreferrer"
            style={{ textDecoration: 'none' }}
          >
            <ExternalLink size={15} /> Abrir site de downloads
          </a>
          <a
            className="btn"
            href={RELEASES_URL}
            target="_blank"
            rel="noreferrer"
            style={{ textDecoration: 'none' }}
          >
            <ExternalLink size={15} /> GitHub Releases
          </a>
        </div>
      </div>

      <div className="card" style={{ borderColor: 'rgba(185, 28, 28, 0.35)' }}>
        <div className="row-inline" style={{ justifyContent: 'space-between', alignItems: 'flex-start', gap: 12 }}>
          <div style={{ flex: 1 }}>
            <div className="row-inline" style={{ gap: 8 }}>
              <Trash2 size={17} color="var(--danger)" />
              <strong style={{ fontSize: 15 }}>Desinstalar DriveSync</strong>
            </div>
            <p style={{ fontSize: 13, color: 'var(--text-muted)', margin: '6px 0 0' }}>
              Remove o aplicativo, atalhos do menu e inicialização automática deste computador.
              Suas pastas e arquivos já sincronizados no PC e no Google Drive não serão apagados.
            </p>
            {uninstallStatus && (
              <div style={{ fontSize: 12.5, color: 'var(--primary)', marginTop: 8 }}>
                {uninstallStatus}
              </div>
            )}
          </div>

          {!confirmUninstall && (
            <button
              type="button"
              className="btn btn-sm btn-danger"
              disabled={uninstalling}
              onClick={() => setConfirmUninstall(true)}
            >
              <Trash2 size={14} /> Desinstalar aplicativo
            </button>
          )}
        </div>

        {confirmUninstall && (
          <div className="panel-inset" style={{ marginTop: 14 }}>
            <label className="row-inline" style={{ cursor: 'pointer', fontSize: 13 }}>
              <input
                type="checkbox"
                checked={purgeOnUninstall}
                onChange={(e) => setPurgeOnUninstall(e.target.checked)}
              />
              <span>Apagar também os dados locais da conta e configurações deste computador</span>
            </label>

            <div className="row-inline" style={{ marginTop: 12, gap: 8, justifyContent: 'flex-end' }}>
              <button
                type="button"
                className="btn btn-sm"
                disabled={uninstalling}
                onClick={() => setConfirmUninstall(false)}
              >
                Cancelar
              </button>
              <button
                type="button"
                className="btn btn-sm btn-danger"
                disabled={uninstalling}
                onClick={async () => {
                  setUninstalling(true);
                  setUninstallStatus(null);
                  try {
                    if (window.driveSyncDesktop?.uninstallApp) {
                      const res = await window.driveSyncDesktop.uninstallApp({
                        purgeData: purgeOnUninstall,
                      });
                      setUninstallStatus(res.detail);
                    } else {
                      setUninstallStatus(
                        'No Linux, execute ~/.local/bin/drivesync-uninstall para concluir a remoção.',
                      );
                    }
                  } catch (err) {
                    setUninstallStatus(
                      err instanceof Error ? err.message : 'Não foi possível iniciar a desinstalação.',
                    );
                    setUninstalling(false);
                  }
                }}
              >
                <Trash2 size={14} />
                {uninstalling ? 'Desinstalando...' : 'Confirmar desinstalação'}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
