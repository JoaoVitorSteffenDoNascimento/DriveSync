import React, { useEffect, useMemo, useState } from 'react';
import {
  Check,
  ChevronRight,
  Cloud,
  Code2,
  Crown,
  Folder,
  FolderArchive,
  FolderOpen,
  FolderPlus,
  GitBranch,
  KeyRound,
  Lock,
  Plus,
  Search,
  ShieldAlert,
  UserCheck,
  X,
  Zap,
} from 'lucide-react';
import type {
  FolderKind,
  FolderUsageMode,
  GitHubAccountInfo,
  GitHubRepoItem,
  LocalDeletePolicy,
  RemoteDeletePolicy,
  RemoteFolderItem,
  SenderPolicyMode,
  SyncDirection,
  SyncTargetMode,
} from '@drivesync/shared';
import { LARGE_LIBRARY_MAX_UPLOAD_BYTES, validateCreateFolderInput } from '@drivesync/shared';
import type { DaemonClient } from '../api/daemonClient';

interface Props {
  client: DaemonClient;
  defaultOnRemoteDelete: RemoteDeletePolicy;
  githubAccount?: GitHubAccountInfo;
  onClose: () => void;
  onCreated: () => Promise<void>;
}

const STEP_LABELS = ['1. Tipo', '2. Serviços', '3. Pastas & Repo', '4. Regras'];

export const ConnectFolderWizard: React.FC<Props> = ({
  client,
  defaultOnRemoteDelete,
  githubAccount,
  onClose,
  onCreated,
}) => {
  const [step, setStep] = useState<1 | 2 | 3 | 4>(1);

  // Passo 1: Projeto vs Arquivos Pessoais + Pessoal / Master / Código
  const [usageMode, setUsageMode] = useState<FolderUsageMode>('project');
  const [kind, setKind] = useState<FolderKind>('master');
  const [joinByCode, setJoinByCode] = useState(false);
  const [codeInput, setCodeInput] = useState('');
  const [resolvingCode, setResolvingCode] = useState(false);
  const [resolvedInfo, setResolvedInfo] = useState<string | null>(null);

  // Passo 2: Onde conectar (Drive, GitHub ou Ambos)
  const [syncTarget, setSyncTarget] = useState<SyncTargetMode>('drive_and_github');

  // Passo 3: Local + Drive + GitHub
  const [name, setName] = useState('Meu Projeto');
  const [localPath, setLocalPath] = useState('');

  const [driveTab, setDriveTab] = useState<'my_drive' | 'shared'>('my_drive');
  const [driveParentStack, setDriveParentStack] = useState<{ id: string; name: string }[]>([
    { id: 'root', name: 'Meu Drive' },
  ]);
  const [driveFolders, setDriveFolders] = useState<RemoteFolderItem[]>([]);
  const [driveSearch, setDriveSearch] = useState('');
  const [selectedDriveFolder, setSelectedDriveFolder] = useState<RemoteFolderItem | null>(null);
  const [newDriveFolderName, setNewDriveFolderName] = useState('');
  const [loadingDrive, setLoadingDrive] = useState(false);

  // GitHub
  const [ghInfo, setGhInfo] = useState<GitHubAccountInfo>(
    githubAccount ?? { connected: false, authSource: 'none' },
  );
  const [ghTokenInput, setGhTokenInput] = useState('');
  const [ghRepos, setGhRepos] = useState<GitHubRepoItem[]>([]);
  const [ghSearch, setGhSearch] = useState('');
  const [loadingGH, setLoadingGH] = useState(false);
  const [selectedGHRepo, setSelectedGHRepo] = useState<GitHubRepoItem | null>(null);
  const [manualGHRepo, setManualGHRepo] = useState('');
  const [ghBranch, setGhBranch] = useState('main');
  const [newGHRepoName, setNewGHRepoName] = useState('');
  const [newGHPrivate, setNewGHPrivate] = useState(true);

  // Passo 4: Regras
  const [direction, setDirection] = useState<SyncDirection>('bidirectional');
  const [onRemoteDelete, setOnRemoteDelete] = useState<RemoteDeletePolicy>(defaultOnRemoteDelete);
  const [onLocalDelete, setOnLocalDelete] = useState<LocalDeletePolicy>('ignore');
  const [senderMode, setSenderMode] = useState<SenderPolicyMode>('blocklist');
  const [unknownSenderAction, setUnknownSenderAction] = useState<'allow' | 'block'>('allow');
  const [initialAllowedEmails, setInitialAllowedEmails] = useState('');
  const [initialBlockedEmails, setInitialBlockedEmails] = useState('');
  const [allowLargeFiles, setAllowLargeFiles] = useState(false);

  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const needsDrive = syncTarget === 'drive' || syncTarget === 'drive_and_github';
  const needsGitHub = syncTarget === 'github' || syncTarget === 'drive_and_github';
  const currentDriveParent = driveParentStack[driveParentStack.length - 1];

  const loadDriveFolders = async () => {
    setLoadingDrive(true);
    setError(null);
    try {
      const items = await client.listDriveFolders(
        driveTab === 'shared' ? 'root' : currentDriveParent.id,
        driveTab === 'shared',
      );
      setDriveFolders(items);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingDrive(false);
    }
  };

  const loadGitHubRepos = async () => {
    setLoadingGH(true);
    try {
      const status = await client.getGitHubStatus();
      setGhInfo(status);
      if (status.connected) {
        const list = await client.listGitHubRepos();
        setGhRepos(list);
      }
    } catch {
      // ignora se GitHub não conectado ainda
    } finally {
      setLoadingGH(false);
    }
  };

  useEffect(() => {
    if (step === 3 && needsDrive && !(joinByCode && selectedDriveFolder)) {
      void loadDriveFolders();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, needsDrive, driveTab, currentDriveParent.id, joinByCode]);

  useEffect(() => {
    if (step === 3 && needsGitHub) {
      void loadGitHubRepos();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, needsGitHub]);

  const filteredDriveFolders = useMemo(() => {
    const q = driveSearch.trim().toLowerCase();
    if (!q) return driveFolders;
    return driveFolders.filter((f) => f.name.toLowerCase().includes(q));
  }, [driveFolders, driveSearch]);

  const filteredGHRepos = useMemo(() => {
    const q = ghSearch.trim().toLowerCase();
    if (!q) return ghRepos;
    return ghRepos.filter(
      (r) =>
        r.fullName.toLowerCase().includes(q) ||
        (r.description || '').toLowerCase().includes(q),
    );
  }, [ghRepos, ghSearch]);

  const handleChooseUsage = (mode: FolderUsageMode) => {
    setUsageMode(mode);
    if (mode === 'project') {
      setSyncTarget('drive_and_github');
      if (name === 'Minha Pasta Pessoal') setName('Meu Projeto');
    } else {
      setSyncTarget('drive');
      if (name === 'Meu Projeto') setName('Minha Pasta Pessoal');
    }
  };

  const handleSelectKind = (nextKind: FolderKind) => {
    setJoinByCode(false);
    setKind(nextKind);
    if (nextKind === 'personal') {
      setName(usageMode === 'project' ? 'Meu Projeto Pessoal' : 'Minha Pasta Pessoal');
      setDirection('bidirectional');
      setSenderMode('all');
    } else {
      setName(usageMode === 'project' ? 'Projeto Equipe (Master)' : 'Drive Master Compartilhado');
      setDirection('bidirectional');
      setOnRemoteDelete('keep_local');
      setOnLocalDelete('ignore');
      setSenderMode('blocklist');
    }
  };

  const handleResolveCode = async () => {
    const trimmed = codeInput.trim();
    if (!trimmed) return;
    setResolvingCode(true);
    setError(null);
    setResolvedInfo(null);
    try {
      const res = await client.resolveFolderCode(trimmed);
      setKind(res.kind);
      setName(res.remoteFolderName || 'Drive Master');
      setSelectedDriveFolder({
        id: res.remoteFolderId,
        name: res.remoteFolderName,
        shared: true,
        ownerEmail: res.ownerEmail,
        ownerName: res.ownerName,
        canWrite: res.canWrite,
      });
      setDirection(res.canWrite ? 'bidirectional' : 'receive_only');
      setOnRemoteDelete('keep_local');
      setOnLocalDelete('ignore');
      setSenderMode('blocklist');
      setResolvedInfo(
        `Pasta encontrada: ${res.remoteFolderName}${res.ownerEmail ? ` (Dono: ${res.ownerEmail})` : ''} — ${
          res.canWrite ? 'Leitura e escrita' : 'Somente leitura'
        }`,
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setResolvingCode(false);
    }
  };

  const handleBrowseLocal = async () => {
    if (window.driveSyncDesktop) {
      const chosen = await window.driveSyncDesktop.selectLocalFolder();
      if (chosen) {
        setLocalPath(chosen);
        const parts = chosen.replace(/\\/g, '/').split('/').filter(Boolean);
        const base = parts[parts.length - 1];
        if (base && (!name.trim() || name === 'Meu Projeto' || name === 'Minha Pasta Pessoal')) {
          setName(base);
        }
      }
    }
  };

  const handleCreateDriveFolder = async () => {
    const trimmed = newDriveFolderName.trim();
    if (!trimmed) return;
    setError(null);
    try {
      const created = await client.createDriveFolder(trimmed, currentDriveParent.id);
      setNewDriveFolderName('');
      setSelectedDriveFolder(created);
      await loadDriveFolders();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const handleQuickConnectGH = async (useGhCli: boolean) => {
    setError(null);
    setLoadingGH(true);
    try {
      const info = useGhCli
        ? await client.connectGitHub({ useGhCli: true })
        : await client.connectGitHub({ token: ghTokenInput.trim() });
      setGhInfo(info);
      setGhTokenInput('');
      const list = await client.listGitHubRepos();
      setGhRepos(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingGH(false);
    }
  };

  const handleQuickCreateGHRepo = async () => {
    const trimmed = newGHRepoName.trim();
    if (!trimmed) return;
    setError(null);
    setLoadingGH(true);
    try {
      const created = await client.createGitHubRepo({
        name: trimmed,
        private: newGHPrivate,
      });
      setNewGHRepoName('');
      setSelectedGHRepo(created);
      setManualGHRepo(created.fullName);
      setGhBranch(created.defaultBranch || 'main');
      const list = await client.listGitHubRepos();
      setGhRepos(list);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoadingGH(false);
    }
  };

  const buildGitHubLink = () => {
    if (!needsGitHub) return undefined;
    if (selectedGHRepo) {
      return {
        owner: selectedGHRepo.owner,
        repo: selectedGHRepo.name,
        fullName: selectedGHRepo.fullName,
        cloneUrl: selectedGHRepo.cloneUrl,
        htmlUrl: selectedGHRepo.htmlUrl,
        branch: ghBranch.trim() || selectedGHRepo.defaultBranch || 'main',
        private: selectedGHRepo.private,
        autoCommit: true,
      };
    }
    const raw = manualGHRepo.trim();
    if (!raw) return undefined;
    if (raw.startsWith('https://')) {
      return { cloneUrl: raw, branch: ghBranch.trim() || 'main', autoCommit: true };
    }
    return { fullName: raw, branch: ghBranch.trim() || 'main', autoCommit: true };
  };

  const handleSubmit = async () => {
    const rules = [
      ...initialAllowedEmails
        .split(/[,;\n]/)
        .map((e) => e.trim().toLowerCase())
        .filter(Boolean)
        .map((email) => ({ email, allowed: true })),
      ...initialBlockedEmails
        .split(/[,;\n]/)
        .map((e) => e.trim().toLowerCase())
        .filter(Boolean)
        .map((email) => ({ email, allowed: false })),
    ];

    const payload = {
      name: name.trim(),
      localPath: localPath.trim(),
      remoteFolderId: needsDrive ? (selectedDriveFolder?.id ?? '') : '',
      remoteFolderName: needsDrive ? (selectedDriveFolder?.name ?? '') : '',
      kind,
      usageMode,
      syncTarget,
      github: buildGitHubLink(),
      direction,
      onRemoteDelete,
      onLocalDelete,
      senderPolicy: {
        mode: kind === 'personal' ? ('all' as const) : senderMode,
        unknownSenderAction,
        rules,
      },
      allowLargeFiles,
      maxFileBytes: allowLargeFiles ? LARGE_LIBRARY_MAX_UPLOAD_BYTES : undefined,
    };

    const errs = validateCreateFolderInput(payload);
    if (errs.length > 0) {
      setError(errs[0]);
      return;
    }

    setSaving(true);
    setError(null);
    try {
      await client.createSyncFolder(payload);
      await onCreated();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const canAdvanceStep3 =
    Boolean(name.trim()) &&
    Boolean(localPath.trim()) &&
    (!needsDrive || Boolean(selectedDriveFolder)) &&
    (!needsGitHub || Boolean(selectedGHRepo || manualGHRepo.trim()));

  return (
    <div className="modal-backdrop" role="dialog" aria-modal="true" aria-label="Conectar Pasta">
      <div className="modal-box" style={{ maxWidth: 820, width: '94vw' }}>
        <div className="page-header" style={{ marginBottom: 10 }}>
          <div>
            <h2 className="page-title" style={{ fontSize: 18 }}>
              Conectar Pasta / Projeto
            </h2>
            <p className="page-subtitle">
              Configure o tipo de pasta, escolha os serviços (Drive, GitHub ou ambos) e organize tudo em poucos cliques.
            </p>
          </div>
          <button type="button" className="btn btn-sm" onClick={onClose} aria-label="Fechar">
            <X size={16} />
          </button>
        </div>

        {/* Stepper visual limpo */}
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(4, 1fr)',
            gap: 8,
            marginBottom: 14,
          }}
        >
          {STEP_LABELS.map((label, idx) => {
            const num = (idx + 1) as 1 | 2 | 3 | 4;
            const active = step === num;
            const done = step > num;
            return (
              <button
                key={label}
                type="button"
                onClick={() => {
                  if (num <= step) setStep(num);
                }}
                style={{
                  padding: '7px 10px',
                  borderRadius: 8,
                  border: `1px solid ${active ? 'var(--primary)' : done ? 'var(--success)' : 'var(--border)'}`,
                  background: active
                    ? 'var(--primary-soft)'
                    : done
                      ? 'var(--success-soft)'
                      : 'var(--surface-muted)',
                  color: active ? 'var(--primary)' : done ? 'var(--success)' : 'var(--text-muted)',
                  fontWeight: 700,
                  fontSize: 12,
                  cursor: num <= step ? 'pointer' : 'default',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 6,
                }}
              >
                {done && <Check size={13} />}
                <span>{label}</span>
              </button>
            );
          })}
        </div>

        {error && <div className="alert-banner alert-error">{error}</div>}

        {/* PASSO 1: Projeto vs Arquivos Pessoais + Pessoal / Master / Código */}
        {step === 1 && (
          <div>
            <div style={{ fontSize: 12.5, fontWeight: 700, marginBottom: 8, color: 'var(--text-muted)' }}>
              O QUE VOCÊ VAI GUARDAR NESTA PASTA?
            </div>
            <div className="choice-grid" style={{ marginBottom: 16 }}>
              <button
                type="button"
                className={`choice-card ${usageMode === 'project' ? 'selected' : ''}`}
                onClick={() => handleChooseUsage('project')}
              >
                <Code2 size={22} color="#8b5cf6" />
                <strong>Projeto / Código / Equipe</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Habilita grafo visual de branches, commits, pasta pessoal isolada, votação ≥3 votos na main e conexão 1-clique com GitHub.
                </span>
              </button>

              <button
                type="button"
                className={`choice-card ${usageMode === 'personal_files' ? 'selected' : ''}`}
                onClick={() => handleChooseUsage('personal_files')}
              >
                <FolderArchive size={22} color="var(--primary)" />
                <strong>Arquivos Pessoais / Backup</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Ideal para documentos, fotos, vídeos, PDFs e backups pessoais sincronizados de forma simples e direta.
                </span>
              </button>
            </div>

            <div style={{ fontSize: 12.5, fontWeight: 700, marginBottom: 8, color: 'var(--text-muted)' }}>
              MODO DE COMPARTILHAMENTO
            </div>
            <div className="choice-grid" style={{ marginBottom: 12 }}>
              <button
                type="button"
                className={`choice-card ${!joinByCode && kind === 'master' ? 'selected' : ''}`}
                onClick={() => handleSelectKind('master')}
              >
                <Crown size={19} color="var(--primary)" />
                <strong>Drive Master (Compartilhado)</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Cada usuário tem sua branch/pasta pessoal, com filtro de remetentes e votação na main.
                </span>
              </button>

              <button
                type="button"
                className={`choice-card ${!joinByCode && kind === 'personal' ? 'selected' : ''}`}
                onClick={() => handleSelectKind('personal')}
              >
                <Lock size={19} color="var(--primary)" />
                <strong>Somente Minha Conta</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Espelha entre seus próprios PCs e celular logados no seu e-mail.
                </span>
              </button>
            </div>

            <button
              type="button"
              className={`choice-card ${joinByCode ? 'selected' : ''}`}
              style={{ width: '100%', marginBottom: 12 }}
              onClick={() => setJoinByCode(true)}
            >
              <div className="row-inline">
                <KeyRound size={17} color="var(--primary)" />
                <strong>Entrar usando Código ou Link de uma Pasta Compartilhada</strong>
              </div>
              <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                Cole um código (DS1... ou DS-XXXX-XXXX) ou link do Google Drive para conectar automaticamente.
              </span>
            </button>

            {joinByCode && (
              <div className="card" style={{ background: 'var(--surface-muted)', boxShadow: 'none' }}>
                <div className="row-inline">
                  <input
                    className="input"
                    placeholder="Cole código DS1..., DS-XXXX-XXXX ou link do Drive"
                    value={codeInput}
                    onChange={(e) => setCodeInput(e.target.value)}
                  />
                  <button
                    type="button"
                    className="btn btn-primary btn-sm"
                    disabled={resolvingCode || !codeInput.trim()}
                    onClick={() => void handleResolveCode()}
                  >
                    <Search size={14} /> {resolvingCode ? 'Buscando...' : 'Buscar'}
                  </button>
                </div>
                {resolvedInfo && (
                  <div style={{ fontSize: 12, color: 'var(--success)', fontWeight: 600, marginTop: 6 }}>
                    {resolvedInfo}
                  </div>
                )}
              </div>
            )}

            <div className="modal-actions">
              <button type="button" className="btn" onClick={onClose}>
                Cancelar
              </button>
              <button
                type="button"
                className="btn btn-primary"
                disabled={joinByCode && !selectedDriveFolder}
                onClick={() => {
                  setError(null);
                  setStep(2);
                }}
              >
                Próximo: Escolher Serviços <ChevronRight size={15} />
              </button>
            </div>
          </div>
        )}

        {/* PASSO 2: Selecionar Destinos (Somente Drive, Drive + GitHub, Somente GitHub) */}
        {step === 2 && (
          <div>
            <div style={{ fontSize: 12.5, fontWeight: 700, marginBottom: 10, color: 'var(--text-muted)' }}>
              ONDE VOCÊ QUER CONECTAR ESTA PASTA?
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12, marginBottom: 16 }}>
              <button
                type="button"
                className={`choice-card ${syncTarget === 'drive' ? 'selected' : ''}`}
                onClick={() => setSyncTarget('drive')}
              >
                <Cloud size={22} color="var(--primary)" />
                <strong>Somente Google Drive</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Sincronização bidirecional PC ↔ Google Drive com limite de 4 GB e proteção contra exclusão.
                </span>
              </button>

              <button
                type="button"
                className={`choice-card ${syncTarget === 'drive_and_github' ? 'selected' : ''}`}
                onClick={() => setSyncTarget('drive_and_github')}
              >
                <div className="row-inline">
                  <Zap size={20} color="#8b5cf6" />
                  <span className="badge badge-ok" style={{ fontSize: 10 }}>1 Clique</span>
                </div>
                <strong>Drive + GitHub + Local</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Sincroniza arquivos no Drive e código/branches no GitHub com um único botão (e proteção .gitignore).
                </span>
              </button>

              <button
                type="button"
                className={`choice-card ${syncTarget === 'github' ? 'selected' : ''}`}
                onClick={() => setSyncTarget('github')}
              >
                <GitBranch size={22} color="#10b981" />
                <strong>Somente GitHub + Local</strong>
                <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  Usa apenas sua pasta local + repositório GitHub com o grafo visual de branches e commits.
                </span>
              </button>
            </div>

            <div className="modal-actions">
              <button type="button" className="btn" onClick={() => setStep(1)}>
                Voltar
              </button>
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setError(null);
                  setStep(3);
                }}
              >
                Próximo: Selecionar Pastas <ChevronRight size={15} />
              </button>
            </div>
          </div>
        )}

        {/* PASSO 3: Layout Split-View Organizado (PC Local à esquerda + Drive / GitHub à direita) */}
        {step === 3 && (
          <div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1.25fr', gap: 16, alignItems: 'start' }}>
              {/* Coluna Esquerda: Pasta no PC */}
              <div className="card" style={{ marginBottom: 0, background: 'var(--surface-muted)', boxShadow: 'none' }}>
                <strong style={{ fontSize: 14, display: 'block', marginBottom: 10 }}>
                  1. Pasta no Computador
                </strong>

                <div className="form-group">
                  <label className="form-label" htmlFor="wizard-name">
                    Nome de exibição
                  </label>
                  <input
                    id="wizard-name"
                    className="input"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Ex.: Projeto App ou Documentos"
                  />
                </div>

                <div className="form-group">
                  <label className="form-label" htmlFor="wizard-local-path">
                    Caminho da pasta local
                  </label>
                  <div className="row-inline">
                    <input
                      id="wizard-local-path"
                      className="input"
                      value={localPath}
                      onChange={(e) => setLocalPath(e.target.value)}
                      placeholder="/home/usuario/Projetos/..."
                    />
                    <button type="button" className="btn btn-sm" onClick={() => void handleBrowseLocal()}>
                      <FolderOpen size={14} /> Escolher
                    </button>
                  </div>
                </div>

                <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 8 }}>
                  <strong>Resumo selecionado:</strong>
                  <div style={{ marginTop: 4 }}>
                    • Tipo: {usageMode === 'project' ? 'Projeto' : 'Arquivos Pessoais'} (
                    {kind === 'master' ? 'Compartilhado' : 'Pessoal'})
                  </div>
                  <div>
                    • Destino:{' '}
                    {syncTarget === 'drive_and_github'
                      ? 'Google Drive + GitHub + Local'
                      : syncTarget === 'github'
                        ? 'Somente GitHub + Local'
                        : 'Somente Google Drive'}
                  </div>
                  {selectedDriveFolder && (
                    <div style={{ color: 'var(--success)' }}>
                      • Drive: {selectedDriveFolder.name}
                    </div>
                  )}
                  {(selectedGHRepo || manualGHRepo.trim()) && (
                    <div style={{ color: '#a78bfa' }}>
                      • GitHub: {selectedGHRepo?.fullName || manualGHRepo.trim()} ({ghBranch})
                    </div>
                  )}
                </div>
              </div>

              {/* Coluna Direita: Seletor organizado de Google Drive e/ou GitHub */}
              <div style={{ display: 'grid', gap: 12 }}>
                {needsDrive && (
                  <div className="card" style={{ marginBottom: 0 }}>
                    <div className="row-inline" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
                      <strong style={{ fontSize: 14 }}>
                        <Cloud size={14} style={{ verticalAlign: 'middle', marginRight: 5 }} />
                        Pasta no Google Drive
                      </strong>
                      <div className="row-inline" style={{ gap: 6 }}>
                        <button
                          type="button"
                          className={`btn btn-sm ${driveTab === 'my_drive' ? 'btn-primary' : ''}`}
                          onClick={() => {
                            setDriveTab('my_drive');
                            setDriveParentStack([{ id: 'root', name: 'Meu Drive' }]);
                          }}
                        >
                          Meu Drive
                        </button>
                        <button
                          type="button"
                          className={`btn btn-sm ${driveTab === 'shared' ? 'btn-primary' : ''}`}
                          onClick={() => setDriveTab('shared')}
                        >
                          Compartilhados
                        </button>
                      </div>
                    </div>

                    {/* Breadcrumbs + Busca */}
                    {driveTab === 'my_drive' && (
                      <div className="row-inline" style={{ gap: 4, fontSize: 11.5, marginBottom: 6, flexWrap: 'wrap' }}>
                        {driveParentStack.map((item, i) => (
                          <React.Fragment key={item.id}>
                            {i > 0 && <span>/</span>}
                            <button
                              type="button"
                              style={{
                                border: 'none',
                                background: 'transparent',
                                color: 'var(--primary)',
                                cursor: 'pointer',
                                padding: 0,
                                fontWeight: i === driveParentStack.length - 1 ? 700 : 500,
                              }}
                              onClick={() => setDriveParentStack(driveParentStack.slice(0, i + 1))}
                            >
                              {item.name}
                            </button>
                          </React.Fragment>
                        ))}
                      </div>
                    )}

                    <div className="row-inline" style={{ marginBottom: 8 }}>
                      <Search size={14} color="var(--text-muted)" />
                      <input
                        className="input"
                        placeholder="Filtrar pastas do Drive por nome..."
                        value={driveSearch}
                        onChange={(e) => setDriveSearch(e.target.value)}
                      />
                    </div>

                    <div
                      style={{
                        maxHeight: 165,
                        overflowY: 'auto',
                        border: '1px solid var(--border)',
                        borderRadius: 8,
                        padding: 4,
                        marginBottom: 8,
                      }}
                    >
                      {loadingDrive ? (
                        <div style={{ padding: 10, fontSize: 12.5, color: 'var(--text-muted)' }}>
                          Carregando pastas...
                        </div>
                      ) : filteredDriveFolders.length === 0 ? (
                        <div style={{ padding: 10, fontSize: 12.5, color: 'var(--text-muted)' }}>
                          Nenhuma pasta encontrada.
                        </div>
                      ) : (
                        filteredDriveFolders.map((item) => {
                          const isSel = selectedDriveFolder?.id === item.id;
                          return (
                            <div
                              key={item.id}
                              className="list-row"
                              style={{
                                padding: '6px 8px',
                                borderRadius: 6,
                                background: isSel ? 'var(--primary-soft)' : 'transparent',
                                cursor: 'pointer',
                              }}
                              onClick={() => setSelectedDriveFolder(item)}
                              onDoubleClick={() => {
                                if (driveTab === 'my_drive') {
                                  setDriveParentStack([...driveParentStack, { id: item.id, name: item.name }]);
                                }
                              }}
                            >
                              <div className="row-inline" style={{ gap: 6 }}>
                                <Folder size={15} color="var(--primary)" />
                                <span style={{ fontSize: 13, fontWeight: isSel ? 700 : 500 }}>
                                  {item.name}
                                </span>
                              </div>
                              <div className="row-inline" style={{ gap: 5 }}>
                                {driveTab === 'my_drive' && (
                                  <button
                                    type="button"
                                    className="btn btn-sm"
                                    style={{ padding: '2px 7px', fontSize: 11 }}
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      setDriveParentStack([...driveParentStack, { id: item.id, name: item.name }]);
                                    }}
                                  >
                                    Abrir
                                  </button>
                                )}
                                {isSel && <span className="badge badge-ok">Selecionada</span>}
                              </div>
                            </div>
                          );
                        })
                      )}
                    </div>

                    {driveTab === 'my_drive' && (
                      <div className="row-inline">
                        <input
                          className="input"
                          placeholder="Criar nova pasta neste local do Drive..."
                          value={newDriveFolderName}
                          onChange={(e) => setNewDriveFolderName(e.target.value)}
                        />
                        <button
                          type="button"
                          className="btn btn-sm"
                          disabled={!newDriveFolderName.trim()}
                          onClick={() => void handleCreateDriveFolder()}
                        >
                          <FolderPlus size={14} /> Criar
                        </button>
                      </div>
                    )}
                  </div>
                )}

                {needsGitHub && (
                  <div className="card" style={{ marginBottom: 0 }}>
                    <div className="row-inline" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
                      <strong style={{ fontSize: 14 }}>
                        <GitBranch size={14} style={{ verticalAlign: 'middle', marginRight: 5 }} />
                        Repositório no GitHub
                      </strong>
                      <span className={`badge ${ghInfo.connected ? 'badge-ok' : 'badge-warning'}`}>
                        {ghInfo.connected ? `@${ghInfo.login}` : 'Conectar GitHub'}
                      </span>
                    </div>

                    {!ghInfo.connected ? (
                      <div style={{ display: 'grid', gap: 8 }}>
                        {ghInfo.hasGhCli && (
                          <button
                            type="button"
                            className="btn btn-primary btn-sm"
                            disabled={loadingGH}
                            onClick={() => void handleQuickConnectGH(true)}
                          >
                            <Zap size={14} /> Conectar GitHub em 1 clique (`gh` CLI)
                          </button>
                        )}
                        <div className="row-inline">
                          <input
                            className="input"
                            type="password"
                            placeholder="Ou cole seu GitHub Token (ghp_...)"
                            value={ghTokenInput}
                            onChange={(e) => setGhTokenInput(e.target.value)}
                          />
                          <button
                            type="button"
                            className="btn btn-primary btn-sm"
                            disabled={loadingGH || !ghTokenInput.trim()}
                            onClick={() => void handleQuickConnectGH(false)}
                          >
                            Conectar
                          </button>
                        </div>
                      </div>
                    ) : (
                      <>
                        <div className="row-inline" style={{ marginBottom: 6 }}>
                          <Search size={14} color="var(--text-muted)" />
                          <input
                            className="input"
                            placeholder="Buscar repositório ou digite usuario/repo abaixo..."
                            value={ghSearch}
                            onChange={(e) => setGhSearch(e.target.value)}
                          />
                        </div>

                        <div
                          style={{
                            maxHeight: 130,
                            overflowY: 'auto',
                            border: '1px solid var(--border)',
                            borderRadius: 8,
                            padding: 4,
                            marginBottom: 8,
                          }}
                        >
                          {filteredGHRepos.length === 0 ? (
                            <div style={{ padding: 8, fontSize: 12, color: 'var(--text-muted)' }}>
                              Nenhum repositório listado.
                            </div>
                          ) : (
                            filteredGHRepos.slice(0, 20).map((repo) => {
                              const isSel = selectedGHRepo?.id === repo.id;
                              return (
                                <div
                                  key={repo.id}
                                  className="list-row"
                                  style={{
                                    padding: '5px 8px',
                                    borderRadius: 6,
                                    background: isSel ? 'var(--primary-soft)' : 'transparent',
                                    cursor: 'pointer',
                                  }}
                                  onClick={() => {
                                    setSelectedGHRepo(repo);
                                    setManualGHRepo(repo.fullName);
                                    setGhBranch(repo.defaultBranch || 'main');
                                  }}
                                >
                                  <span style={{ fontSize: 12.5, fontWeight: isSel ? 700 : 500 }}>
                                    {repo.fullName}
                                  </span>
                                  <span className="badge badge-muted">
                                    {repo.private ? 'Privado' : 'Público'}
                                  </span>
                                </div>
                              );
                            })
                          )}
                        </div>

                        <div className="row-inline" style={{ marginBottom: 8 }}>
                          <input
                            className="input"
                            placeholder="Criar novo repo no GitHub (ex.: meu-projeto)"
                            value={newGHRepoName}
                            onChange={(e) => setNewGHRepoName(e.target.value)}
                          />
                          <label className="row-inline" style={{ fontSize: 12, whiteSpace: 'nowrap' }}>
                            <input
                              type="checkbox"
                              checked={newGHPrivate}
                              onChange={(e) => setNewGHPrivate(e.target.checked)}
                            />
                            Privado
                          </label>
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={loadingGH || !newGHRepoName.trim()}
                            onClick={() => void handleQuickCreateGHRepo()}
                          >
                            <Plus size={13} /> Criar
                          </button>
                        </div>
                      </>
                    )}

                    <div className="row-inline" style={{ marginTop: 6 }}>
                      <input
                        className="input"
                        placeholder="usuario/repositorio ou https://github.com/usuario/repo"
                        value={manualGHRepo}
                        onChange={(e) => {
                          setManualGHRepo(e.target.value);
                          setSelectedGHRepo(null);
                        }}
                      />
                      <input
                        className="input"
                        style={{ width: 120 }}
                        placeholder="Branch"
                        value={ghBranch}
                        onChange={(e) => setGhBranch(e.target.value)}
                      />
                    </div>
                  </div>
                )}
              </div>
            </div>

            <div className="modal-actions">
              <button type="button" className="btn" onClick={() => setStep(2)}>
                Voltar
              </button>
              <button
                type="button"
                className="btn btn-primary"
                disabled={!canAdvanceStep3}
                onClick={() => {
                  setError(null);
                  setStep(4);
                }}
              >
                Próximo: Revisar Regras <ChevronRight size={15} />
              </button>
            </div>
          </div>
        )}

        {/* PASSO 4: Regras de Segurança, Exclusão e Remetentes */}
        {step === 4 && (
          <div>
            <div className="choice-grid" style={{ marginBottom: 12 }}>
              <div className="form-group">
                <label className="form-label">Direção de sincronização</label>
                <select
                  className="select"
                  value={direction}
                  onChange={(e) => setDirection(e.target.value as SyncDirection)}
                >
                  <option value="bidirectional">Enviar e receber (recomendado)</option>
                  <option value="receive_only">Somente receber neste PC</option>
                </select>
              </div>

              <div className="form-group">
                <label className="form-label">Se alguém apagar no Drive</label>
                <select
                  className="select"
                  value={onRemoteDelete}
                  onChange={(e) => setOnRemoteDelete(e.target.value as RemoteDeletePolicy)}
                >
                  <option value="keep_local">Manter no meu PC (não apagar o que já baixei)</option>
                  <option value="mirror_trash">Mover para Quarentena local</option>
                </select>
              </div>
            </div>

            {kind === 'master' && needsDrive && (
              <div className="card" style={{ background: 'var(--surface-muted)', boxShadow: 'none' }}>
                <div className="row-inline" style={{ marginBottom: 8 }}>
                  <UserCheck size={16} color="var(--primary)" />
                  <strong style={{ fontSize: 13.5 }}>Filtro de Remetentes (Drive Master)</strong>
                </div>
                <div className="form-group" style={{ marginBottom: 8 }}>
                  <select
                    className="select"
                    value={senderMode}
                    onChange={(e) => setSenderMode(e.target.value as SenderPolicyMode)}
                  >
                    <option value="blocklist">Receber de todos, exceto bloqueados</option>
                    <option value="allowlist">Receber somente de pessoas aprovadas</option>
                    <option value="all">Receber de todos sem filtro</option>
                  </select>
                </div>
                {senderMode !== 'all' && (
                  <div className="choice-grid">
                    <div className="form-group" style={{ marginBottom: 0 }}>
                      <label className="form-label">E-mails permitidos (opcional)</label>
                      <input
                        className="input"
                        placeholder="joao@gmail.com, maria@gmail.com"
                        value={initialAllowedEmails}
                        onChange={(e) => setInitialAllowedEmails(e.target.value)}
                      />
                    </div>
                    <div className="form-group" style={{ marginBottom: 0 }}>
                      <label className="form-label">E-mails bloqueados (opcional)</label>
                      <input
                        className="input"
                        placeholder="luiz@gmail.com"
                        value={initialBlockedEmails}
                        onChange={(e) => setInitialBlockedEmails(e.target.value)}
                      />
                    </div>
                  </div>
                )}
                {senderMode === 'allowlist' && (
                  <div className="form-group" style={{ marginTop: 8, marginBottom: 0 }}>
                    <label className="form-label">Se um novo remetente aparecer</label>
                    <select
                      className="select"
                      value={unknownSenderAction}
                      onChange={(e) => setUnknownSenderAction(e.target.value as 'allow' | 'block')}
                    >
                      <option value="block">Bloquear até eu aprovar</option>
                      <option value="allow">Permitir automaticamente</option>
                    </select>
                  </div>
                )}
              </div>
            )}

            <div className="panel-inset" style={{ marginBottom: 12 }}>
              <label className="checkbox-row" htmlFor="wizard-allow-large-files">
                <input
                  id="wizard-allow-large-files"
                  type="checkbox"
                  checked={allowLargeFiles}
                  onChange={(e) => setAllowLargeFiles(e.target.checked)}
                />
                <span>
                  <strong>
                    Modo Biblioteca Grande (permitir arquivos de até 32 GB e imagens .iso/.chd/.7z)
                  </strong>
                  <span className="checkbox-hint tabular-nums">
                    Desmarcado por padrão (trava segura de 4 GB). Ative apenas para bibliotecas de
                    jogos, ISOs ou arquivos grandes de até 32 GB.
                  </span>
                </span>
              </label>
            </div>

            <div className="alert-banner alert-warn" style={{ marginBottom: 12 }}>
              <ShieldAlert size={16} style={{ flexShrink: 0 }} />
              <span className="tabular-nums">
                {needsGitHub
                  ? `Proteção ativa: .env, chaves privadas e metadados internos são bloqueados automaticamente no .gitignore antes de subir para o GitHub, e arquivos acima de ${allowLargeFiles ? '32 GB' : '4 GB'} são bloqueados no Drive.`
                  : `Trava de segurança ativa: arquivos acima de ${allowLargeFiles ? '32 GB' : '4 GB'} são bloqueados automaticamente para proteger sua cota e conexão.`}
              </span>
            </div>

            <div className="modal-actions">
              <button type="button" className="btn" onClick={() => setStep(3)}>
                Voltar
              </button>
              <button
                type="button"
                className="btn btn-primary"
                disabled={saving}
                onClick={() => void handleSubmit()}
              >
                {saving ? 'Conectando...' : 'Conectar e Sincronizar'}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
