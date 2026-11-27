import React, { useCallback, useEffect, useState } from 'react';
import {
  Bell,
  CheckCircle2,
  Cloud,
  ExternalLink,
  GitBranch,
  Globe,
  HardDrive,
  KeyRound,
  Lock,
  LogOut,
  Network,
  Plus,
  RefreshCw,
  Search,
  Send,
  Server,
  ShieldCheck,
  Terminal,
  Trash2,
  Zap,
} from 'lucide-react';
import type { DaemonSnapshot, GitHubRepoItem } from '@drivesync/shared';
import type {
  DaemonClient,
  ExternalProvider,
  ExternalServicePublic,
  NetworkInterfaceInfo,
  RcloneRemoteInfo,
  WebhookConfig,
} from '../api/daemonClient';

interface ServicesPageProps {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  onOpenConnectGoogle: () => void;
  onOpenConnectFolder: () => void;
  onRefresh: () => Promise<void>;
}

const PROVIDER_META: Record<
  ExternalProvider,
  { label: string; endpointPlaceholder: string; secretLabel: string }
> = {
  gitlab: {
    label: 'GitLab',
    endpointPlaceholder: 'https://gitlab.com',
    secretLabel: 'Personal Access Token (glpat-...)',
  },
  s3: {
    label: 'S3 / R2 / MinIO / B2',
    endpointPlaceholder: 'https://s3.amazonaws.com ou endpoint R2/MinIO',
    secretLabel: 'Secret Access Key',
  },
  webdav: {
    label: 'WebDAV / Nextcloud',
    endpointPlaceholder: 'https://nuvem.exemplo.com/remote.php/dav/files/usuario/',
    secretLabel: 'Senha ou App Password',
  },
  dropbox: {
    label: 'Dropbox',
    endpointPlaceholder: 'https://api.dropboxapi.com (opcional)',
    secretLabel: 'Access Token OAuth2',
  },
  onedrive: {
    label: 'OneDrive / Microsoft Graph',
    endpointPlaceholder: 'https://graph.microsoft.com/v1.0 (opcional)',
    secretLabel: 'Access Token OAuth2',
  },
  sftp_lan: {
    label: 'SFTP / Servidor LAN',
    endpointPlaceholder: '192.168.1.50 ou nas.local',
    secretLabel: 'Senha ou chave privada (opcional)',
  },
};

export const ServicesPage: React.FC<ServicesPageProps> = ({
  client,
  snapshot,
  onOpenConnectGoogle,
  onOpenConnectFolder,
  onRefresh,
}) => {
  const gh = snapshot.github;
  const [patInput, setPatInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [repos, setRepos] = useState<GitHubRepoItem[]>([]);
  const [repoSearch, setRepoSearch] = useState('');
  const [loadingRepos, setLoadingRepos] = useState(false);

  const [showCreateRepo, setShowCreateRepo] = useState(false);
  const [newRepoName, setNewRepoName] = useState('');
  const [newRepoDesc, setNewRepoDesc] = useState('');
  const [newRepoPrivate, setNewRepoPrivate] = useState(true);

  // Hub Multi-Nuvem
  const [externalServices, setExternalServices] = useState<ExternalServicePublic[]>([]);
  const [showAddExternal, setShowAddExternal] = useState(false);
  const [extProvider, setExtProvider] = useState<ExternalProvider>('s3');
  const [extName, setExtName] = useState('');
  const [extEndpoint, setExtEndpoint] = useState('');
  const [extBucket, setExtBucket] = useState('');
  const [extRegion, setExtRegion] = useState('us-east-1');
  const [extUsername, setExtUsername] = useState('');
  const [extAccessKey, setExtAccessKey] = useState('');
  const [extSecret, setExtSecret] = useState('');
  const [extPort, setExtPort] = useState('');
  const [testingExtId, setTestingExtId] = useState<string | null>(null);

  // Rclone & Rede / Tailscale Mesh
  const [rcloneConfigPath, setRcloneConfigPath] = useState('');
  const [rcloneRemotes, setRcloneRemotes] = useState<RcloneRemoteInfo[]>([]);
  const [networkIfaces, setNetworkIfaces] = useState<NetworkInterfaceInfo[]>([]);

  // Webhooks
  const [webhooks, setWebhooks] = useState<WebhookConfig[]>([]);
  const [showAddWebhook, setShowAddWebhook] = useState(false);
  const [whName, setWhName] = useState('');
  const [whProvider, setWhProvider] = useState<'discord' | 'slack' | 'telegram' | 'custom'>('discord');
  const [whUrl, setWhUrl] = useState('');
  const [whChatId, setWhChatId] = useState('');
  const [testingWhId, setTestingWhId] = useState<string | null>(null);

  const loadRepos = useCallback(async () => {
    if (!gh?.connected) {
      setRepos([]);
      return;
    }
    setLoadingRepos(true);
    try {
      const list = await client.listGitHubRepos();
      setRepos(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingRepos(false);
    }
  }, [client, gh?.connected]);

  const loadExtendedHub = useCallback(async () => {
    const tasks: Promise<void>[] = [];
    if (typeof client.listExternalServices === 'function') {
      tasks.push(
        client
          .listExternalServices()
          .then((list) => setExternalServices(Array.isArray(list) ? list : []))
          .catch(() => {}),
      );
    }
    if (typeof client.listRcloneRemotes === 'function') {
      tasks.push(
        client
          .listRcloneRemotes()
          .then((res) => {
            setRcloneConfigPath(res?.configPath || '');
            setRcloneRemotes(Array.isArray(res?.remotes) ? res.remotes : []);
          })
          .catch(() => {}),
      );
    }
    if (typeof client.listNetworkInterfaces === 'function') {
      tasks.push(
        client
          .listNetworkInterfaces()
          .then((res) => setNetworkIfaces(Array.isArray(res?.interfaces) ? res.interfaces : []))
          .catch(() => {}),
      );
    }
    if (typeof client.listWebhooks === 'function') {
      tasks.push(
        client
          .listWebhooks()
          .then((list) => setWebhooks(Array.isArray(list) ? list : []))
          .catch(() => {}),
      );
    }
    await Promise.all(tasks);
  }, [client]);

  useEffect(() => {
    void loadRepos();
    void loadExtendedHub();
  }, [loadRepos, loadExtendedHub]);

  const handleConnectGHCLI = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const info = await client.connectGitHub({ useGhCli: true });
      setNotice(`GitHub conectado automaticamente como @${info.login}!`);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleConnectPAT = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!patInput.trim()) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const info = await client.connectGitHub({ token: patInput.trim() });
      setPatInput('');
      setNotice(`GitHub conectado com segurança (token cifrado AES-256) como @${info.login}!`);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleDisconnectGH = async () => {
    setBusy(true);
    setError(null);
    try {
      await client.disconnectGitHub();
      setRepos([]);
      setNotice('Conta GitHub desconectada e credenciais locais apagadas.');
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleCreateRepo = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newRepoName.trim()) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const created = await client.createGitHubRepo({
        name: newRepoName.trim(),
        description: newRepoDesc.trim(),
        private: newRepoPrivate,
      });
      setNewRepoName('');
      setNewRepoDesc('');
      setShowCreateRepo(false);
      setNotice(`Repositório '${created.fullName}' criado no GitHub!`);
      await loadRepos();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSaveExternal = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!extName.trim()) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const saved = await client.saveExternalService({
        provider: extProvider,
        name: extName.trim(),
        endpoint: extEndpoint.trim() || undefined,
        bucket: extBucket.trim() || undefined,
        region: extProvider === 's3' ? extRegion.trim() || undefined : undefined,
        username: extUsername.trim() || undefined,
        accessKey: extAccessKey.trim() || undefined,
        secret: extSecret.trim() || undefined,
        port: Number(extPort) > 0 ? Number(extPort) : undefined,
        enabled: true,
      });
      setExtName('');
      setExtEndpoint('');
      setExtBucket('');
      setExtUsername('');
      setExtAccessKey('');
      setExtSecret('');
      setExtPort('');
      setShowAddExternal(false);
      setNotice(`Conector "${saved.name}" salvo com credenciais cifradas em AES-256-GCM.`);
      await Promise.all([loadExtendedHub(), onRefresh()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleTestExternal = async (svc: ExternalServicePublic) => {
    setTestingExtId(svc.id);
    setError(null);
    setNotice(null);
    try {
      const res = await client.testExternalService({ id: svc.id, provider: svc.provider as ExternalProvider });
      if (res.ok) {
        setNotice(`${svc.name}: ${res.message} (${res.latencyMs} ms)`);
      } else {
        setError(`${svc.name}: ${res.message}`);
      }
      await loadExtendedHub();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setTestingExtId(null);
    }
  };

  const handleDeleteExternal = async (id: string, name: string) => {
    setBusy(true);
    setError(null);
    try {
      await client.deleteExternalService(id);
      setNotice(`Conector "${name}" removido.`);
      await Promise.all([loadExtendedHub(), onRefresh()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSaveWebhook = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!whName.trim() || !whUrl.trim()) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const saved = await client.saveWebhook({
        name: whName.trim(),
        provider: whProvider,
        url: whUrl.trim(),
        chatId: whProvider === 'telegram' ? whChatId.trim() || undefined : undefined,
        events: ['sync_complete', 'conflict', 'error'],
        enabled: true,
      });
      setWhName('');
      setWhUrl('');
      setWhChatId('');
      setShowAddWebhook(false);
      setNotice(`Webhook "${saved.name}" configurado.`);
      await Promise.all([loadExtendedHub(), onRefresh()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleTestWebhook = async (wh: WebhookConfig) => {
    const key = wh.id || wh.url;
    setTestingWhId(key);
    setError(null);
    setNotice(null);
    try {
      await client.testWebhook(wh);
      setNotice(`Notificação de teste enviada para "${wh.name}".`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setTestingWhId(null);
    }
  };

  const handleDeleteWebhook = async (id: string, name: string) => {
    setBusy(true);
    setError(null);
    try {
      await client.deleteWebhook(id);
      setNotice(`Webhook "${name}" removido.`);
      await Promise.all([loadExtendedHub(), onRefresh()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const filteredRepos = repos.filter((r) => {
    const q = repoSearch.trim().toLowerCase();
    if (!q) return true;
    return (
      r.fullName.toLowerCase().includes(q) ||
      (r.description || '').toLowerCase().includes(q)
    );
  });

  const providerSpec = PROVIDER_META[extProvider];

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Serviços & Integrações</h1>
          <p className="page-subtitle">
            Conecte Google Drive, GitHub, nuvens S3/WebDAV/GitLab/Dropbox/OneDrive, Rclone, rede
            Tailscale e notificações em 1 clique.
          </p>
        </div>
        <button type="button" className="btn btn-primary" onClick={onOpenConnectFolder}>
          <Plus size={15} /> Conectar Pasta / Projeto
        </button>
      </div>

      {error && <div className="alert-banner alert-error">{error}</div>}
      {notice && <div className="alert-banner alert-ok">{notice}</div>}

      {/* Conectores Principais: Google Drive & GitHub */}
      <div className="choice-grid" style={{ marginBottom: 16 }}>
        <div className="card" style={{ marginBottom: 0 }}>
          <div className="row-inline" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
            <div className="row-inline">
              <Cloud size={20} color="var(--primary)" />
              <strong style={{ fontSize: 15 }}>Google Drive</strong>
            </div>
            <span className={`badge ${snapshot.account.connected ? 'badge-ok' : 'badge-warning'}`}>
              {snapshot.account.connected ? 'Conectado' : 'Desconectado'}
            </span>
          </div>
          <p style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 0 }}>
            {snapshot.account.connected
              ? `Conta ativa: ${snapshot.account.email}`
              : 'Conecte sua conta Google para espelhar pastas pessoais e Drive Master da equipe.'}
          </p>
          <button type="button" className="btn btn-sm" onClick={onOpenConnectGoogle}>
            {snapshot.account.connected ? 'Gerenciar conta Google' : 'Conectar Google Drive'}
          </button>
        </div>

        <div className="card" style={{ marginBottom: 0 }}>
          <div className="row-inline" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
            <div className="row-inline">
              <GitBranch size={20} color="var(--primary)" />
              <strong style={{ fontSize: 15 }}>GitHub + Branches</strong>
            </div>
            <span className={`badge ${gh?.connected ? 'badge-ok' : 'badge-muted'}`}>
              {gh?.connected ? `@${gh.login}` : 'Não conectado'}
            </span>
          </div>
          <p style={{ fontSize: 13, color: 'var(--text-muted)', marginTop: 0 }}>
            {gh?.connected
              ? `Conectado via ${gh.authSource === 'gh_cli' ? 'GitHub CLI' : 'Token cifrado AES-256'}${
                  gh.name ? ` • ${gh.name}` : ''
                }.`
              : 'Conecte seu GitHub para unir Drive + GitHub + Local em 1 único botão de sincronização.'}
          </p>
          {gh?.connected ? (
            <div className="row-inline">
              <button
                type="button"
                className="btn btn-sm"
                disabled={loadingRepos}
                onClick={() => void loadRepos()}
              >
                <RefreshCw size={14} /> Atualizar repos
              </button>
              <button
                type="button"
                className="btn btn-sm btn-danger"
                disabled={busy}
                onClick={() => void handleDisconnectGH()}
              >
                <LogOut size={14} /> Desconectar
              </button>
            </div>
          ) : (
            <div style={{ display: 'grid', gap: 8 }}>
              {gh?.hasGhCli && (
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={busy}
                  onClick={() => void handleConnectGHCLI()}
                >
                  <Zap size={14} /> Conectar em 1 clique (via GitHub CLI `gh`)
                </button>
              )}
              <form onSubmit={handleConnectPAT} className="row-inline">
                <input
                  className="input"
                  type="password"
                  placeholder="Cole seu GitHub Token (ghp_... ou github_pat_...)"
                  value={patInput}
                  onChange={(e) => setPatInput(e.target.value)}
                />
                <button
                  type="submit"
                  className="btn btn-primary btn-sm"
                  disabled={busy || !patInput.trim()}
                >
                  <KeyRound size={14} /> Conectar
                </button>
              </form>
            </div>
          )}
        </div>
      </div>

      {/* Conectores Multi-Nuvem (GitLab, S3/R2/MinIO/B2, WebDAV/Nextcloud, Dropbox, OneDrive, SFTP/LAN) */}
      <div className="card">
        <div className="page-header" style={{ marginBottom: 12 }}>
          <div>
            <h2 className="section-heading">Conectores Multi-Nuvem ({externalServices.length})</h2>
            <p className="page-subtitle">
              Adicione GitLab, S3 / Cloudflare R2 / MinIO / Backblaze B2, WebDAV / Nextcloud,
              Dropbox, OneDrive ou SFTP/LAN com credenciais cifradas em AES-256-GCM.
            </p>
          </div>
          <button
            type="button"
            className="btn btn-primary btn-sm"
            onClick={() => setShowAddExternal((v) => !v)}
          >
            <Plus size={14} /> {showAddExternal ? 'Fechar formulário' : 'Adicionar conector'}
          </button>
        </div>

        {showAddExternal && (
          <form onSubmit={handleSaveExternal} className="panel-inset" style={{ marginBottom: 14 }}>
            <div className="form-grid-2" style={{ marginBottom: 10 }}>
              <div className="form-group" style={{ marginBottom: 0 }}>
                <label className="form-label" htmlFor="ext-provider">
                  Provedor
                </label>
                <select
                  id="ext-provider"
                  className="select"
                  value={extProvider}
                  onChange={(e) => setExtProvider(e.target.value as ExternalProvider)}
                >
                  {(Object.keys(PROVIDER_META) as ExternalProvider[]).map((key) => (
                    <option key={key} value={key}>
                      {PROVIDER_META[key].label}
                    </option>
                  ))}
                </select>
              </div>
              <div className="form-group" style={{ marginBottom: 0 }}>
                <label className="form-label" htmlFor="ext-name">
                  Nome de exibição
                </label>
                <input
                  id="ext-name"
                  className="input"
                  placeholder="Ex.: MinIO Casa, Nextcloud Equipe, GitLab Trabalho"
                  value={extName}
                  onChange={(e) => setExtName(e.target.value)}
                />
              </div>
            </div>

            <div className="form-grid-2" style={{ marginBottom: 10 }}>
              <div className="form-group" style={{ marginBottom: 0 }}>
                <label className="form-label" htmlFor="ext-endpoint">
                  Endpoint / Host
                </label>
                <input
                  id="ext-endpoint"
                  className="input"
                  placeholder={providerSpec.endpointPlaceholder}
                  value={extEndpoint}
                  onChange={(e) => setExtEndpoint(e.target.value)}
                />
              </div>
              <div className="form-group" style={{ marginBottom: 0 }}>
                <label className="form-label" htmlFor="ext-secret">
                  {providerSpec.secretLabel}
                </label>
                <input
                  id="ext-secret"
                  type="password"
                  className="input"
                  placeholder="Armazenado cifrado no cofre local"
                  value={extSecret}
                  onChange={(e) => setExtSecret(e.target.value)}
                />
              </div>
            </div>

            {extProvider === 's3' && (
              <div className="form-grid-3" style={{ marginBottom: 10 }}>
                <input
                  className="input"
                  placeholder="Bucket (ex.: drivesync-backup)"
                  value={extBucket}
                  onChange={(e) => setExtBucket(e.target.value)}
                />
                <input
                  className="input"
                  placeholder="Região (ex.: us-east-1 ou auto)"
                  value={extRegion}
                  onChange={(e) => setExtRegion(e.target.value)}
                />
                <input
                  className="input"
                  placeholder="Access Key ID"
                  value={extAccessKey}
                  onChange={(e) => setExtAccessKey(e.target.value)}
                />
              </div>
            )}

            {(extProvider === 'webdav' || extProvider === 'sftp_lan') && (
              <div className="form-grid-2" style={{ marginBottom: 10 }}>
                <input
                  className="input"
                  placeholder="Usuário"
                  value={extUsername}
                  onChange={(e) => setExtUsername(e.target.value)}
                />
                {extProvider === 'sftp_lan' && (
                  <input
                    className="input tabular-nums"
                    type="number"
                    placeholder="Porta SSH (padrão 22)"
                    value={extPort}
                    onChange={(e) => setExtPort(e.target.value)}
                  />
                )}
              </div>
            )}

            <div className="row-inline" style={{ justifyContent: 'flex-end' }}>
              <button
                type="submit"
                className="btn btn-primary btn-sm"
                disabled={busy || !extName.trim()}
              >
                Salvar conector
              </button>
            </div>
          </form>
        )}

        {externalServices.length === 0 ? (
          <div className="panel-inset" style={{ fontSize: 13, color: 'var(--text-muted)' }}>
            Nenhum conector externo adicionado ainda. Clique em "Adicionar conector" para ligar
            GitLab, S3/R2/MinIO/B2, WebDAV/Nextcloud, Dropbox, OneDrive ou SFTP/LAN.
          </div>
        ) : (
          externalServices.map((svc) => (
            <div key={svc.id} className="list-row">
              <div style={{ minWidth: 0, flex: 1 }}>
                <div className="row-wrap" style={{ gap: 6 }}>
                  <Server size={15} color="var(--primary)" />
                  <strong>{svc.name}</strong>
                  <span className="badge badge-muted">
                    {PROVIDER_META[svc.provider as ExternalProvider]?.label ?? svc.provider}
                  </span>
                  {svc.lastTestedAt && (
                    <span className={`badge ${svc.lastTestOk ? 'badge-ok' : 'badge-error'}`}>
                      {svc.lastTestOk ? 'Verificado' : 'Falha no teste'}
                    </span>
                  )}
                </div>
                <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                  {[svc.endpoint, svc.bucket && `bucket: ${svc.bucket}`, svc.lastTestMsg]
                    .filter(Boolean)
                    .join(' • ') || 'Pronto para testar conexão'}
                </div>
              </div>
              <div className="row-inline">
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={testingExtId === svc.id || busy}
                  onClick={() => void handleTestExternal(svc)}
                >
                  <Zap size={13} />
                  {testingExtId === svc.id ? 'Testando...' : 'Testar conexão'}
                </button>
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={busy}
                  onClick={() => void handleDeleteExternal(svc.id, svc.name)}
                >
                  <Trash2 size={13} /> Remover
                </button>
              </div>
            </div>
          ))
        )}
      </div>

      {/* Remotes Rclone detectados & Interfaces de Rede / Tailscale Mesh */}
      <div className="choice-grid" style={{ marginBottom: 16 }}>
        <div className="card" style={{ marginBottom: 0 }}>
          <div className="row-inline" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
            <div className="row-inline">
              <HardDrive size={17} color="var(--primary)" />
              <strong style={{ fontSize: 15 }}>Remotes Rclone detectados</strong>
            </div>
            <span className="badge badge-muted tabular-nums">{rcloneRemotes.length}</span>
          </div>
          {rcloneConfigPath && (
            <div style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 8 }}>
              Config: <code>{rcloneConfigPath}</code>
            </div>
          )}
          {rcloneRemotes.length === 0 ? (
            <div style={{ fontSize: 13, color: 'var(--text-muted)' }}>
              Nenhum remote detectado automaticamente em <code>rclone.conf</code>.
            </div>
          ) : (
            rcloneRemotes.map((rem) => (
              <div key={rem.name} className="list-row">
                <div>
                  <strong>{rem.name}</strong>
                  {rem.scope && (
                    <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                      Escopo: {rem.scope}
                    </div>
                  )}
                </div>
                <span className="badge badge-syncing">{rem.type}</span>
              </div>
            ))
          )}
        </div>

        <div className="card" style={{ marginBottom: 0 }}>
          <div className="row-inline" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
            <div className="row-inline">
              <Network size={17} color="var(--primary)" />
              <strong style={{ fontSize: 15 }}>Interfaces de Rede & Tailscale Mesh</strong>
            </div>
            <button
              type="button"
              className="btn btn-sm"
              onClick={() => void loadExtendedHub()}
              title="Reescanear interfaces de rede"
            >
              <RefreshCw size={13} />
            </button>
          </div>
          {networkIfaces.length === 0 ? (
            <div style={{ fontSize: 13, color: 'var(--text-muted)' }}>
              Nenhuma interface LAN ou Tailscale/ZeroTier ativa detectada.
            </div>
          ) : (
            networkIfaces.map((nic) => (
              <div key={`${nic.name}:${nic.ip}`} className="list-row">
                <div className="row-inline">
                  <Globe size={14} color={nic.isMesh ? 'var(--primary)' : 'var(--success)'} />
                  <div>
                    <strong className="mono">{nic.ip}</strong>
                    <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{nic.name}</div>
                  </div>
                </div>
                <span className={`badge ${nic.isMesh ? 'badge-syncing' : 'badge-ok'}`}>
                  {nic.kind === 'tailscale'
                    ? 'Tailscale Mesh'
                    : nic.kind === 'zerotier'
                      ? 'ZeroTier Mesh'
                      : nic.isMesh
                        ? 'VPN Mesh'
                        : 'LAN Local'}
                </span>
              </div>
            ))
          )}
        </div>
      </div>

      {/* Webhooks de Notificação (Discord, Slack, Telegram, Custom) */}
      <div className="card">
        <div className="page-header" style={{ marginBottom: 12 }}>
          <div>
            <h2 className="section-heading">Webhooks de Notificação ({webhooks.length})</h2>
            <p className="page-subtitle">
              Receba alertas de sincronização, conflitos e erros no Discord, Slack, Telegram ou
              endpoint HTTP personalizado.
            </p>
          </div>
          <button
            type="button"
            className="btn btn-sm btn-primary"
            onClick={() => setShowAddWebhook((v) => !v)}
          >
            <Bell size={14} /> {showAddWebhook ? 'Fechar formulário' : 'Novo webhook'}
          </button>
        </div>

        {showAddWebhook && (
          <form onSubmit={handleSaveWebhook} className="panel-inset" style={{ marginBottom: 14 }}>
            <div className="form-grid-3" style={{ marginBottom: 10 }}>
              <input
                className="input"
                placeholder="Nome (ex.: Discord Equipe)"
                value={whName}
                onChange={(e) => setWhName(e.target.value)}
              />
              <select
                aria-label="Tipo de webhook"
                className="select"
                value={whProvider}
                onChange={(e) =>
                  setWhProvider(e.target.value as 'discord' | 'slack' | 'telegram' | 'custom')
                }
              >
                <option value="discord">Discord</option>
                <option value="slack">Slack</option>
                <option value="telegram">Telegram Bot</option>
                <option value="custom">HTTP Personalizado</option>
              </select>
              <input
                className="input"
                placeholder="URL do webhook (https://...)"
                value={whUrl}
                onChange={(e) => setWhUrl(e.target.value)}
              />
            </div>
            {whProvider === 'telegram' && (
              <div className="form-group" style={{ marginBottom: 10 }}>
                <input
                  className="input"
                  placeholder="Chat ID do Telegram (ex.: -1001234567890)"
                  value={whChatId}
                  onChange={(e) => setWhChatId(e.target.value)}
                />
              </div>
            )}
            <div className="row-inline" style={{ justifyContent: 'flex-end' }}>
              <button
                type="submit"
                className="btn btn-primary btn-sm"
                disabled={busy || !whName.trim() || !whUrl.trim()}
              >
                Salvar webhook
              </button>
            </div>
          </form>
        )}

        {webhooks.length === 0 ? (
          <div className="panel-inset" style={{ fontSize: 13, color: 'var(--text-muted)' }}>
            Nenhum webhook cadastrado. Adicione um endpoint do Discord, Slack ou Telegram para
            receber notificações automáticas.
          </div>
        ) : (
          webhooks.map((wh) => {
            const key = wh.id || wh.url;
            return (
              <div key={key} className="list-row">
                <div style={{ minWidth: 0, flex: 1 }}>
                  <div className="row-wrap" style={{ gap: 6 }}>
                    <Bell size={14} color="var(--primary)" />
                    <strong>{wh.name}</strong>
                    <span className="badge badge-muted">{wh.provider}</span>
                    <span className={`badge ${wh.enabled ? 'badge-ok' : 'badge-muted'}`}>
                      {wh.enabled ? 'Ativo' : 'Pausado'}
                    </span>
                  </div>
                  <div
                    className="mono"
                    style={{
                      fontSize: 11.5,
                      color: 'var(--text-muted)',
                      marginTop: 2,
                      overflow: 'hidden',
                      textOverflow: 'ellipsis',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {wh.url}
                  </div>
                </div>
                <div className="row-inline">
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={testingWhId === key || busy}
                    onClick={() => void handleTestWebhook(wh)}
                  >
                    <Send size={13} />
                    {testingWhId === key ? 'Enviando...' : 'Testar'}
                  </button>
                  {wh.id && (
                    <button
                      type="button"
                      className="btn btn-sm btn-danger"
                      disabled={busy}
                      onClick={() => void handleDeleteWebhook(wh.id!, wh.name)}
                    >
                      <Trash2 size={13} /> Remover
                    </button>
                  )}
                </div>
              </div>
            );
          })
        )}
      </div>

      {/* Segurança de Integração */}
      <div className="card">
        <div className="row-inline" style={{ marginBottom: 8 }}>
          <ShieldCheck size={18} color="var(--success)" />
          <strong style={{ fontSize: 14.5 }}>Segurança Multi-Serviços (Drive + GitHub + Local)</strong>
        </div>
        <div style={{ display: 'grid', gap: 6, fontSize: 13, color: 'var(--text-muted)' }}>
          <div>
            • <strong>Cofre local cifrado:</strong> tokens do Google Drive, GitHub e serviços
            externos ficam criptografados em AES-256-GCM e <strong>nunca</strong> são gravados em{' '}
            <code>.git/config</code>.
          </div>
          <div>
            • <strong>Proteção automática <code>.gitignore</code>:</strong> antes de commitar no
            GitHub, o DriveSync bloqueia automaticamente <code>.env</code>, <code>.vault.key</code>,{' '}
            <code>*.key</code>, <code>*.pem</code>, <code>.drivesync/</code> e{' '}
            <code>node_modules/</code>.
          </div>
          <div>
            • <strong>Pull/Push sem perda de dados:</strong> se houver conflito com o GitHub durante
            o <code>pull --rebase</code>, o rebase é abortado e suas alterações são preservadas em
            uma branch <code>conflict/github-...</code>.
          </div>
        </div>
      </div>

      {/* Repositórios GitHub (quando conectado) */}
      {gh?.connected && (
        <div className="card">
          <div className="page-header" style={{ marginBottom: 12 }}>
            <div>
              <strong style={{ fontSize: 15 }}>Seus Repositórios GitHub ({repos.length})</strong>
              <p className="page-subtitle">
                Disponíveis para vincular em qualquer pasta no modo <strong>Drive + GitHub</strong>{' '}
                ou <strong>Somente GitHub</strong>.
              </p>
            </div>
            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={() => setShowCreateRepo((s) => !s)}
            >
              <Plus size={14} /> Novo Repositório
            </button>
          </div>

          {showCreateRepo && (
            <form onSubmit={handleCreateRepo} className="panel-inset" style={{ marginBottom: 12 }}>
              <div className="row-inline" style={{ marginBottom: 8 }}>
                <input
                  className="input"
                  placeholder="Nome do repositório (ex.: meu-projeto)"
                  value={newRepoName}
                  onChange={(e) => setNewRepoName(e.target.value)}
                />
                <input
                  className="input"
                  placeholder="Descrição opcional"
                  value={newRepoDesc}
                  onChange={(e) => setNewRepoDesc(e.target.value)}
                />
              </div>
              <div className="row-inline" style={{ justifyContent: 'space-between' }}>
                <label className="row-inline" style={{ fontSize: 13, cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={newRepoPrivate}
                    onChange={(e) => setNewRepoPrivate(e.target.checked)}
                  />
                  <Lock size={13} /> Repositório privado (recomendado)
                </label>
                <button
                  type="submit"
                  className="btn btn-primary btn-sm"
                  disabled={busy || !newRepoName.trim()}
                >
                  Criar no GitHub
                </button>
              </div>
            </form>
          )}

          <div className="row-inline" style={{ marginBottom: 10 }}>
            <Search size={15} color="var(--text-muted)" />
            <input
              className="input"
              placeholder="Buscar repositório por nome ou descrição..."
              value={repoSearch}
              onChange={(e) => setRepoSearch(e.target.value)}
            />
          </div>

          {loadingRepos ? (
            <p style={{ color: 'var(--text-muted)', margin: 0 }}>Carregando repositórios...</p>
          ) : filteredRepos.length === 0 ? (
            <p style={{ color: 'var(--text-muted)', margin: 0 }}>Nenhum repositório encontrado.</p>
          ) : (
            <div style={{ maxHeight: 280, overflowY: 'auto' }}>
              {filteredRepos.slice(0, 30).map((repo) => (
                <div key={repo.id} className="list-row">
                  <div>
                    <div className="row-inline">
                      <strong>{repo.fullName}</strong>
                      <span className="badge badge-muted">
                        {repo.private ? 'Privado' : 'Público'}
                      </span>
                      <span className="badge badge-muted">{repo.defaultBranch}</span>
                    </div>
                    {repo.description && (
                      <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                        {repo.description}
                      </div>
                    )}
                  </div>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => void window.driveSyncDesktop?.openExternalUrl(repo.htmlUrl)}
                  >
                    <ExternalLink size={13} /> Abrir
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* Status dos Conectores do Sistema */}
      <div className="card">
        <strong style={{ fontSize: 15, display: 'block', marginBottom: 10 }}>
          Status dos Conectores do Sistema
        </strong>
        {(snapshot.services ?? []).map((srv) => (
          <div key={srv.id} className="list-row">
            <div className="row-inline">
              {srv.category === 'git' ? (
                <Terminal size={17} color="var(--primary)" />
              ) : (
                <Cloud size={17} color="var(--primary)" />
              )}
              <div>
                <strong>{srv.name}</strong>
                <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{srv.detail}</div>
              </div>
            </div>
            <span className={`badge ${srv.connected ? 'badge-ok' : 'badge-muted'}`}>
              {srv.connected ? (
                <span className="row-inline" style={{ gap: 4 }}>
                  <CheckCircle2 size={12} /> Ativo
                </span>
              ) : (
                'Disponível'
              )}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
};
