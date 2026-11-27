import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  ArchiveRestore,
  CheckCircle2,
  Copy,
  Database,
  Download,
  FileCode2,
  FolderOpen,
  HardDrive,
  Lock,
  Pin,
  RefreshCw,
  Search,
  ShieldCheck,
  Tag,
  Trash2,
  Unlock,
  Upload,
} from 'lucide-react';
import type { DaemonSnapshot } from '@drivesync/shared';
import { formatBytes } from '@drivesync/shared';
import type {
  ConfigBackupPayload,
  DaemonClient,
  DiagnosticsReport,
  DuplicatesResponse,
  FolderVerifyResult,
  QuarantineItem,
  SearchResultItem,
  StorageAnalysis,
  TagPinItem,
} from '../api/daemonClient';

interface ToolsPageProps {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  initialSubTab?: ToolsSubTab;
  onRefreshSnapshot: () => Promise<void>;
}

export type ToolsSubTab =
  | 'search'
  | 'duplicates'
  | 'storage'
  | 'quarantine'
  | 'vault'
  | 'integrity'
  | 'tags'
  | 'diagnostics';

function formatUptime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 60) return `${Math.max(0, Math.round(seconds))}s`;
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (h > 0) return `${h}h ${m}min`;
  return `${m}min`;
}

export const ToolsPage: React.FC<ToolsPageProps> = ({
  client,
  snapshot,
  initialSubTab = 'search',
  onRefreshSnapshot,
}) => {
  const [subTab, setSubTab] = useState<ToolsSubTab>(initialSubTab);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  // Busca Global
  const [searchQuery, setSearchQuery] = useState('');
  const [searchExt, setSearchExt] = useState('');
  const [searchMinMb, setSearchMinMb] = useState('');
  const [searchResults, setSearchResults] = useState<SearchResultItem[]>([]);
  const [hasSearched, setHasSearched] = useState(false);

  // Duplicados
  const [duplicates, setDuplicates] = useState<DuplicatesResponse | null>(null);

  // Espaço
  const [storage, setStorage] = useState<StorageAnalysis | null>(null);

  // Quarentena
  const [quarantine, setQuarantine] = useState<QuarantineItem[]>([]);

  // Cofre AES-256-GCM
  const [vaultMode, setVaultMode] = useState<'encrypt' | 'decrypt'>('encrypt');
  const [vaultSource, setVaultSource] = useState('');
  const [vaultDest, setVaultDest] = useState('');
  const [vaultPass, setVaultPass] = useState('');

  // Integridade & .drivesyncignore
  const [selectedFolderId, setSelectedFolderId] = useState<string>(snapshot.folders[0]?.id ?? '');
  const [ignoreContent, setIgnoreContent] = useState('');
  const [verifyResult, setVerifyResult] = useState<FolderVerifyResult | null>(null);

  // Tags & Favoritos
  const [tags, setTags] = useState<TagPinItem[]>([]);
  const [tagFolderId, setTagFolderId] = useState<string>(snapshot.folders[0]?.id ?? '');
  const [tagRelPath, setTagRelPath] = useState('');
  const [tagLabel, setTagLabel] = useState('');
  const [tagPinned, setTagPinned] = useState(true);
  const [tagNote, setTagNote] = useState('');

  // Diagnóstico & Backup
  const [diagnostics, setDiagnostics] = useState<DiagnosticsReport | null>(null);
  const [backupJson, setBackupJson] = useState('');

  const clearFeedback = () => {
    setError(null);
    setNotice(null);
  };

  const runSearch = useCallback(
    async (q = searchQuery, ext = searchExt, minMb = searchMinMb) => {
      setBusy(true);
      setError(null);
      try {
        const minBytes = Number(minMb) > 0 ? Math.round(Number(minMb) * 1024 * 1024) : undefined;
        const items = await client.searchFiles({
          q: q.trim() || undefined,
          ext: ext.trim() || undefined,
          minSize: minBytes,
        });
        setSearchResults(Array.isArray(items) ? items : []);
        setHasSearched(true);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [client, searchQuery, searchExt, searchMinMb],
  );

  const loadDuplicates = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      setDuplicates(await client.findDuplicates());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [client]);

  const loadStorage = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      setStorage(await client.analyzeStorage());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [client]);

  const loadQuarantine = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      const list = await client.listQuarantine();
      setQuarantine(Array.isArray(list) ? list : []);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [client]);

  const loadIgnore = useCallback(
    async (folderId: string) => {
      if (!folderId) return;
      setBusy(true);
      setError(null);
      try {
        const res = await client.getFolderIgnore(folderId);
        setIgnoreContent(res.content ?? '');
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setBusy(false);
      }
    },
    [client],
  );

  const loadTags = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      const list = await client.listTags();
      setTags(Array.isArray(list) ? list : []);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [client]);

  const loadDiagnostics = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      setDiagnostics(await client.getDiagnostics());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }, [client]);

  useEffect(() => {
    clearFeedback();
    if (subTab === 'duplicates' && !duplicates) void loadDuplicates();
    if (subTab === 'storage' && !storage) void loadStorage();
    if (subTab === 'quarantine') void loadQuarantine();
    if (subTab === 'integrity' && selectedFolderId) void loadIgnore(selectedFolderId);
    if (subTab === 'tags') void loadTags();
    if (subTab === 'diagnostics') void loadDiagnostics();
  }, [
    subTab,
    duplicates,
    storage,
    selectedFolderId,
    loadDuplicates,
    loadStorage,
    loadQuarantine,
    loadIgnore,
    loadTags,
    loadDiagnostics,
  ]);

  const handleVaultSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!vaultSource.trim() || !vaultPass) return;
    setBusy(true);
    clearFeedback();
    try {
      const payload = {
        sourcePath: vaultSource.trim(),
        destPath: vaultDest.trim() || undefined,
        passphrase: vaultPass,
      };
      const res =
        vaultMode === 'encrypt'
          ? await client.vaultEncrypt(payload)
          : await client.vaultDecrypt(payload);
      setNotice(
        `${vaultMode === 'encrypt' ? 'Arquivo cifrado' : 'Arquivo decifrado'} com sucesso em "${res.outputPath}" (${formatBytes(res.sizeBytes)}).`,
      );
      setVaultPass('');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSaveIgnore = async () => {
    if (!selectedFolderId) return;
    setBusy(true);
    clearFeedback();
    try {
      await client.saveFolderIgnore(selectedFolderId, ignoreContent);
      setNotice('Regras do arquivo .drivesyncignore salvas.');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleVerifyIntegrity = async () => {
    if (!selectedFolderId) return;
    setBusy(true);
    clearFeedback();
    try {
      const res = await client.verifyFolderIntegrity(selectedFolderId);
      setVerifyResult(res);
      setNotice(
        `Verificação concluída: ${res.okCount}/${res.checkedCount} íntegro(s), ${res.issues.length} ocorrência(s).`,
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleAddTag = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!tagFolderId || (!tagLabel.trim() && !tagPinned)) return;
    setBusy(true);
    clearFeedback();
    try {
      await client.saveTag({
        folderId: tagFolderId,
        relativePath: tagRelPath.trim(),
        tag: tagLabel.trim() || undefined,
        pinned: tagPinned,
        note: tagNote.trim() || undefined,
      });
      setTagRelPath('');
      setTagLabel('');
      setTagNote('');
      setNotice('Tag / favorito salvo.');
      await loadTags();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleCompactDb = async () => {
    setBusy(true);
    clearFeedback();
    try {
      const res = await client.compactDatabase();
      setNotice(
        `Banco SQLite compactado: ${formatBytes(res.beforeBytes)} → ${formatBytes(res.afterBytes)} (${formatBytes(res.savedBytes)} liberados).`,
      );
      await loadDiagnostics();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleExportBackup = async () => {
    setBusy(true);
    clearFeedback();
    try {
      const payload = await client.exportBackup();
      const pretty = JSON.stringify(payload, null, 2);
      setBackupJson(pretty);
      setNotice('Backup JSON gerado sem segredos/tokens. Copie ou salve em local seguro.');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleImportBackup = async () => {
    if (!backupJson.trim()) return;
    setBusy(true);
    clearFeedback();
    try {
      const parsed = JSON.parse(backupJson) as ConfigBackupPayload;
      const res = await client.importBackup(parsed);
      const summary = Object.entries(res.imported ?? {})
        .map(([k, v]) => `${k}: ${v}`)
        .join(', ');
      setNotice(`Backup restaurado com sucesso (${summary || 'configurações atualizadas'}).`);
      await onRefreshSnapshot();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'JSON de backup inválido.');
    } finally {
      setBusy(false);
    }
  };

  const ramBudgetPercent = useMemo(() => {
    if (!diagnostics) return 0;
    const used = diagnostics.rssBytes || diagnostics.heapSysBytes;
    const budget = 50 * 1024 * 1024;
    return Math.min(100, Math.round((used / budget) * 100));
  }, [diagnostics]);

  const folderNameMap = useMemo(() => {
    const map = new Map<string, string>();
    for (const f of snapshot.folders) map.set(f.id, f.name);
    return map;
  }, [snapshot.folders]);

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Ferramentas & Segurança</h1>
          <p className="page-subtitle">
            Busca global, deduplicação MD5, uso de espaço, quarentena segura, cofre AES-256-GCM,
            integridade, tags, diagnóstico de RAM e backup de configuração.
          </p>
        </div>
      </div>

      <div className="subtabs" role="tablist" aria-label="Ferramentas do DriveSync">
        {(
          [
            { id: 'search', label: 'Busca Global', icon: <Search size={14} /> },
            { id: 'duplicates', label: 'Duplicados', icon: <Copy size={14} /> },
            { id: 'storage', label: 'Espaço', icon: <HardDrive size={14} /> },
            { id: 'quarantine', label: 'Quarentena', icon: <ArchiveRestore size={14} /> },
            { id: 'vault', label: 'Cofre AES-256', icon: <Lock size={14} /> },
            { id: 'integrity', label: 'Integridade & Ignore', icon: <ShieldCheck size={14} /> },
            { id: 'tags', label: 'Tags & Favoritos', icon: <Tag size={14} /> },
            { id: 'diagnostics', label: 'Diagnóstico & Backup', icon: <Activity size={14} /> },
          ] as Array<{ id: ToolsSubTab; label: string; icon: React.ReactNode }>
        ).map((item) => (
          <button
            key={item.id}
            type="button"
            role="tab"
            aria-selected={subTab === item.id}
            className={`subtab-btn ${subTab === item.id ? 'active' : ''}`}
            onClick={() => setSubTab(item.id)}
          >
            {item.icon} {item.label}
          </button>
        ))}
      </div>

      {error && <div className="alert-banner alert-error">{error}</div>}
      {notice && <div className="alert-banner alert-ok">{notice}</div>}

      {/* 1. Busca Global */}
      {subTab === 'search' && (
        <div className="card">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void runSearch();
            }}
            style={{ marginBottom: 14 }}
          >
            <div className="form-grid-3" style={{ marginBottom: 10 }}>
              <input
                aria-label="Buscar arquivo"
                className="input"
                placeholder="Nome ou caminho (ex.: relatorio, .iso, foto)"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
              />
              <input
                aria-label="Filtrar por extensão"
                className="input"
                placeholder="Extensão opcional (ex.: .pdf, .iso)"
                value={searchExt}
                onChange={(e) => setSearchExt(e.target.value)}
              />
              <input
                aria-label="Tamanho mínimo em MB"
                type="number"
                min={0}
                className="input tabular-nums"
                placeholder="Tamanho mínimo (MB)"
                value={searchMinMb}
                onChange={(e) => setSearchMinMb(e.target.value)}
              />
            </div>
            <button type="submit" className="btn btn-primary btn-sm" disabled={busy}>
              <Search size={14} /> {busy ? 'Buscando...' : 'Buscar em todas as pastas'}
            </button>
          </form>

          {!hasSearched ? (
            <div className="empty-state">
              Digite um termo, extensão ou tamanho mínimo para localizar arquivos locais e
              sincronizados em todas as pastas conectadas.
            </div>
          ) : searchResults.length === 0 ? (
            <div className="empty-state">Nenhum arquivo corresponde aos filtros informados.</div>
          ) : (
            <div style={{ maxHeight: 420, overflowY: 'auto' }}>
              {searchResults.map((item) => (
                <div key={`${item.folderId}:${item.relativePath}`} className="list-row">
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <div className="row-wrap" style={{ gap: 6 }}>
                      <strong>{item.name}</strong>
                      <span className="badge badge-muted">{item.folderName}</span>
                      <span className="badge badge-muted tabular-nums">
                        {formatBytes(item.sizeBytes)}
                      </span>
                      <span className="badge badge-syncing">{item.source}</span>
                    </div>
                    <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                      {item.relativePath}
                    </div>
                  </div>
                  {item.localPath && window.driveSyncDesktop?.openPathInExplorer && (
                    <button
                      type="button"
                      className="btn btn-sm"
                      onClick={() => void window.driveSyncDesktop?.openPathInExplorer(item.localPath!)}
                    >
                      <FolderOpen size={13} /> Abrir
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* 2. Duplicados MD5 */}
      {subTab === 'duplicates' && (
        <div className="card">
          <div className="page-header" style={{ marginBottom: 12 }}>
            <div>
              <h2 className="section-heading">Arquivos Duplicados (MD5)</h2>
              <p className="page-subtitle">
                {duplicates
                  ? `${duplicates.groups.length} grupo(s) encontrado(s) • Espaço recuperável: ${formatBytes(duplicates.totalReclaimableBytes)}`
                  : 'Compare o hash MD5 de todos os arquivos para encontrar cópias idênticas.'}
              </p>
            </div>
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={busy}
              onClick={() => void loadDuplicates()}
            >
              <RefreshCw size={14} /> {busy ? 'Analisando...' : 'Reescanear duplicados'}
            </button>
          </div>

          {!duplicates || duplicates.groups.length === 0 ? (
            <div className="empty-state">Nenhum arquivo duplicado encontrado.</div>
          ) : (
            <div style={{ display: 'grid', gap: 12 }}>
              {duplicates.groups.map((grp) => (
                <div key={grp.md5} className="panel-inset">
                  <div className="row-wrap" style={{ justifyContent: 'space-between', marginBottom: 6 }}>
                    <div className="row-wrap">
                      <span className="badge badge-warning tabular-nums">{grp.count} cópias</span>
                      <strong className="tabular-nums">{formatBytes(grp.sizeBytes)} cada</strong>
                      <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                        Recuperável: {formatBytes(grp.reclaimableBytes)}
                      </span>
                    </div>
                    <code style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                      MD5 {grp.md5.slice(0, 12)}
                    </code>
                  </div>
                  {grp.files.map((f) => (
                    <div key={`${f.folderId}:${f.relativePath}`} className="list-row">
                      <div style={{ fontSize: 12.5 }}>
                        <strong>{f.folderName}</strong> / {f.relativePath}
                      </div>
                      {window.driveSyncDesktop?.openPathInExplorer && (
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => void window.driveSyncDesktop?.openPathInExplorer(f.localPath)}
                        >
                          <FolderOpen size={13} /> Mostrar
                        </button>
                      )}
                    </div>
                  ))}
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* 3. Uso de Espaço */}
      {subTab === 'storage' && (
        <div>
          <div className="card">
            <div className="page-header" style={{ marginBottom: 12 }}>
              <div>
                <h2 className="section-heading">Análise de Armazenamento</h2>
                <p className="page-subtitle">
                  {storage
                    ? `${storage.totalFiles} arquivo(s) ocupando ${formatBytes(storage.totalBytes)} nas pastas conectadas.`
                    : 'Visualize o consumo por pasta, por categoria e os maiores arquivos.'}
                </p>
              </div>
              <button
                type="button"
                className="btn btn-sm"
                disabled={busy}
                onClick={() => void loadStorage()}
              >
                <RefreshCw size={14} /> Atualizar análise
              </button>
            </div>

            {storage && (
              <div className="form-grid-2">
                <div>
                  <strong style={{ fontSize: 13.5, display: 'block', marginBottom: 8 }}>
                    Por Pasta
                  </strong>
                  {storage.byFolder.map((f) => {
                    const pct =
                      storage.totalBytes > 0
                        ? Math.round((f.totalBytes / storage.totalBytes) * 100)
                        : 0;
                    return (
                      <div key={f.folderId} className="bar-row">
                        <div className="bar-row-head">
                          <span>{f.folderName}</span>
                          <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>
                            {formatBytes(f.totalBytes)} ({pct}%)
                          </span>
                        </div>
                        <div className="progress-track" style={{ marginTop: 0 }}>
                          <div className="progress-fill" style={{ width: `${pct}%` }} />
                        </div>
                      </div>
                    );
                  })}
                </div>

                <div>
                  <strong style={{ fontSize: 13.5, display: 'block', marginBottom: 8 }}>
                    Por Categoria
                  </strong>
                  {storage.byCategory.map((c) => {
                    const pct =
                      storage.totalBytes > 0
                        ? Math.round((c.totalBytes / storage.totalBytes) * 100)
                        : 0;
                    return (
                      <div key={c.category} className="bar-row">
                        <div className="bar-row-head">
                          <span>
                            {c.category} ({c.fileCount})
                          </span>
                          <span className="tabular-nums" style={{ color: 'var(--text-muted)' }}>
                            {formatBytes(c.totalBytes)}
                          </span>
                        </div>
                        <div className="progress-track" style={{ marginTop: 0 }}>
                          <div className="progress-fill progress-fill-ok" style={{ width: `${pct}%` }} />
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
          </div>

          {storage && storage.largestFiles.length > 0 && (
            <div className="card">
              <strong style={{ fontSize: 14.5, display: 'block', marginBottom: 8 }}>
                Maiores Arquivos
              </strong>
              {storage.largestFiles.slice(0, 15).map((f) => (
                <div key={`${f.folderId}:${f.relativePath}`} className="list-row">
                  <div style={{ minWidth: 0 }}>
                    <strong>{f.relativePath}</strong>
                    <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                      {f.folderName} • {f.category}
                    </div>
                  </div>
                  <span className="badge badge-muted tabular-nums">{formatBytes(f.sizeBytes)}</span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* 4. Quarentena */}
      {subTab === 'quarantine' && (
        <div className="card">
          <div className="page-header" style={{ marginBottom: 12 }}>
            <div>
              <h2 className="section-heading">Quarentena Segura ({quarantine.length})</h2>
              <p className="page-subtitle">
                Arquivos movidos para <code>.DriveSync-Quarentena</code> podem ser restaurados com
                segurança ou removidos definitivamente para liberar espaço.
              </p>
            </div>
            <div className="row-inline">
              <button
                type="button"
                className="btn btn-sm"
                disabled={busy}
                onClick={() => void loadQuarantine()}
              >
                <RefreshCw size={14} /> Atualizar
              </button>
              {quarantine.length > 0 && (
                <button
                  type="button"
                  className="btn btn-sm btn-danger"
                  disabled={busy}
                  onClick={async () => {
                    setBusy(true);
                    clearFeedback();
                    try {
                      const res = await client.purgeQuarantine();
                      setNotice(
                        `Quarentena limpa: ${res.removedCount} arquivo(s) removido(s) (${formatBytes(res.freedBytes)} liberados).`,
                      );
                      await loadQuarantine();
                    } catch (err) {
                      setError(err instanceof Error ? err.message : String(err));
                    } finally {
                      setBusy(false);
                    }
                  }}
                >
                  <Trash2 size={14} /> Limpar toda a quarentena
                </button>
              )}
            </div>
          </div>

          {quarantine.length === 0 ? (
            <div className="empty-state">Nenhum arquivo na quarentena no momento.</div>
          ) : (
            quarantine.map((item) => (
              <div key={item.id} className="list-row">
                <div style={{ minWidth: 0, flex: 1 }}>
                  <div className="row-wrap" style={{ gap: 6 }}>
                    <strong>{item.fileName}</strong>
                    <span className="badge badge-muted">{item.folderName}</span>
                    <span className="badge badge-muted tabular-nums">
                      {formatBytes(item.sizeBytes)}
                    </span>
                  </div>
                  <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                    Original: {item.originalRelPath}
                  </div>
                </div>
                <div className="row-inline">
                  <button
                    type="button"
                    className="btn btn-sm btn-primary"
                    disabled={busy}
                    onClick={async () => {
                      setBusy(true);
                      clearFeedback();
                      try {
                        const res = await client.restoreQuarantine(
                          item.folderId,
                          item.quarantineRelPath,
                        );
                        setNotice(`Restaurado em "${res.restoredPath}".`);
                        await loadQuarantine();
                      } catch (err) {
                        setError(err instanceof Error ? err.message : String(err));
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    <ArchiveRestore size={13} /> Restaurar
                  </button>
                  <button
                    type="button"
                    className="btn btn-sm btn-danger"
                    disabled={busy}
                    onClick={async () => {
                      setBusy(true);
                      clearFeedback();
                      try {
                        await client.purgeQuarantine({
                          folderId: item.folderId,
                          quarantineRelPath: item.quarantineRelPath,
                        });
                        setNotice(`"${item.fileName}" removido da quarentena.`);
                        await loadQuarantine();
                      } catch (err) {
                        setError(err instanceof Error ? err.message : String(err));
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    <Trash2 size={13} /> Apagar
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      )}

      {/* 5. Cofre AES-256-GCM */}
      {subTab === 'vault' && (
        <form className="card" onSubmit={handleVaultSubmit}>
          <div className="page-header" style={{ marginBottom: 12 }}>
            <div>
              <h2 className="section-heading">Cofre de Arquivos AES-256-GCM</h2>
              <p className="page-subtitle">
                Cifre arquivos sensíveis localmente com senha antes de sincronizar na nuvem (formato
                <code>.dsvault</code> com derivação scrypt + autenticação GCM).
              </p>
            </div>
            <div className="row-inline">
              <button
                type="button"
                className={`btn btn-sm ${vaultMode === 'encrypt' ? 'btn-primary' : ''}`}
                onClick={() => setVaultMode('encrypt')}
              >
                <Lock size={13} /> Cifrar arquivo
              </button>
              <button
                type="button"
                className={`btn btn-sm ${vaultMode === 'decrypt' ? 'btn-primary' : ''}`}
                onClick={() => setVaultMode('decrypt')}
              >
                <Unlock size={13} /> Decifrar .dsvault
              </button>
            </div>
          </div>

          <div className="form-group">
            <label className="form-label" htmlFor="vault-src">
              Caminho do arquivo de origem
            </label>
            <div className="row-inline">
              <input
                id="vault-src"
                className="input"
                placeholder={
                  vaultMode === 'encrypt'
                    ? '/caminho/para/documento.pdf'
                    : '/caminho/para/documento.pdf.dsvault'
                }
                value={vaultSource}
                onChange={(e) => setVaultSource(e.target.value)}
              />
              {window.driveSyncDesktop?.selectFilesToAdd && (
                <button
                  type="button"
                  className="btn"
                  onClick={async () => {
                    const picked = await window.driveSyncDesktop?.selectFilesToAdd();
                    if (picked && picked[0]) setVaultSource(picked[0]);
                  }}
                >
                  <FolderOpen size={14} /> Escolher
                </button>
              )}
            </div>
          </div>

          <div className="form-group">
            <label className="form-label" htmlFor="vault-dest">
              Caminho de destino (opcional — gera automaticamente se vazio)
            </label>
            <input
              id="vault-dest"
              className="input"
              placeholder="Deixe vazio para gerar ao lado do arquivo original"
              value={vaultDest}
              onChange={(e) => setVaultDest(e.target.value)}
            />
          </div>

          <div className="form-group">
            <label className="form-label" htmlFor="vault-pass">
              Senha do cofre (nunca é armazenada pelo DriveSync)
            </label>
            <input
              id="vault-pass"
              type="password"
              className="input"
              placeholder="Digite uma senha forte"
              value={vaultPass}
              onChange={(e) => setVaultPass(e.target.value)}
            />
          </div>

          <button
            type="submit"
            className="btn btn-primary"
            disabled={busy || !vaultSource.trim() || !vaultPass}
          >
            {vaultMode === 'encrypt' ? <Lock size={14} /> : <Unlock size={14} />}
            {busy
              ? 'Processando...'
              : vaultMode === 'encrypt'
                ? 'Cifrar arquivo com AES-256-GCM'
                : 'Decifrar arquivo'}
          </button>
        </form>
      )}

      {/* 6. Integridade MD5 & .drivesyncignore */}
      {subTab === 'integrity' && (
        <div>
          <div className="card">
            <div className="page-header" style={{ marginBottom: 12 }}>
              <div>
                <h2 className="section-heading">Auditoria de Integridade MD5 & .drivesyncignore</h2>
                <p className="page-subtitle">
                  Verifique hashes MD5 contra o índice sincronizado e edite padrões ignorados por
                  pasta.
                </p>
              </div>
              <select
                aria-label="Selecionar pasta para auditoria"
                className="select"
                style={{ width: 'auto', minWidth: 210 }}
                value={selectedFolderId}
                onChange={(e) => {
                  setSelectedFolderId(e.target.value);
                  setVerifyResult(null);
                  void loadIgnore(e.target.value);
                }}
              >
                {snapshot.folders.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.name}
                  </option>
                ))}
              </select>
            </div>

            {snapshot.folders.length === 0 ? (
              <div className="empty-state">Conecte ao menos uma pasta para auditar integridade.</div>
            ) : (
              <div style={{ display: 'grid', gap: 16 }}>
                <div>
                  <div className="row-wrap" style={{ justifyContent: 'space-between', marginBottom: 8 }}>
                    <div className="row-inline">
                      <ShieldCheck size={16} color="var(--primary)" />
                      <strong>Verificação de Integridade MD5</strong>
                    </div>
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      disabled={busy || !selectedFolderId}
                      onClick={() => void handleVerifyIntegrity()}
                    >
                      <CheckCircle2 size={14} /> Verificar integridade agora
                    </button>
                  </div>

                  {verifyResult && (
                    <div className="panel-inset">
                      <div className="row-wrap" style={{ gap: 8, marginBottom: 8 }}>
                        <span className="badge badge-ok tabular-nums">
                          Íntegros: {verifyResult.okCount}/{verifyResult.checkedCount}
                        </span>
                        <span className="badge badge-warning tabular-nums">
                          Modificados: {verifyResult.modifiedCount}
                        </span>
                        <span className="badge badge-error tabular-nums">
                          Ausentes: {verifyResult.missingCount}
                        </span>
                        <span className="badge badge-error tabular-nums">
                          Corrompidos: {verifyResult.corruptedCount}
                        </span>
                      </div>
                      {verifyResult.issues.length === 0 ? (
                        <div style={{ fontSize: 13, color: 'var(--success)' }}>
                          Todos os arquivos verificados conferem com o hash MD5 registrado.
                        </div>
                      ) : (
                        verifyResult.issues.map((issue) => (
                          <div key={`${issue.relativePath}:${issue.status}`} className="list-row">
                            <div>
                              <strong>{issue.relativePath}</strong>
                              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                                {issue.detail}
                              </div>
                            </div>
                            <span className="badge badge-warning">{issue.status}</span>
                          </div>
                        ))
                      )}
                    </div>
                  )}
                </div>

                <div>
                  <div className="row-wrap" style={{ justifyContent: 'space-between', marginBottom: 6 }}>
                    <label className="row-inline form-label" htmlFor="ignore-editor">
                      <FileCode2 size={16} color="var(--primary)" />
                      Editor .drivesyncignore
                    </label>
                    <button
                      type="button"
                      className="btn btn-sm"
                      disabled={busy || !selectedFolderId}
                      onClick={() => void handleSaveIgnore()}
                    >
                      Salvar .drivesyncignore
                    </button>
                  </div>
                  <textarea
                    id="ignore-editor"
                    className="textarea mono"
                    placeholder={'# Um padrão por linha\n*.tmp\ncache/\nnode_modules/'}
                    value={ignoreContent}
                    onChange={(e) => setIgnoreContent(e.target.value)}
                  />
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/* 7. Tags & Favoritos */}
      {subTab === 'tags' && (
        <div className="card">
          <h2 className="section-heading">Tags & Arquivos Fixados</h2>
          <p className="page-subtitle" style={{ marginBottom: 14 }}>
            Organize arquivos importantes com etiquetas e favoritos persistidos no motor local.
          </p>

          <form onSubmit={handleAddTag} className="panel-inset" style={{ marginBottom: 14 }}>
            <div className="form-grid-3" style={{ marginBottom: 10 }}>
              <select
                aria-label="Pasta da tag"
                className="select"
                value={tagFolderId}
                onChange={(e) => setTagFolderId(e.target.value)}
              >
                {snapshot.folders.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.name}
                  </option>
                ))}
              </select>
              <input
                className="input"
                placeholder="Caminho relativo (ex.: contratos/2026.pdf)"
                value={tagRelPath}
                onChange={(e) => setTagRelPath(e.target.value)}
              />
              <input
                className="input"
                placeholder="Etiqueta (ex.: importante, ps2, entrega)"
                value={tagLabel}
                onChange={(e) => setTagLabel(e.target.value)}
              />
            </div>
            <div className="row-wrap" style={{ justifyContent: 'space-between' }}>
              <div className="row-wrap" style={{ flex: 1 }}>
                <input
                  className="input"
                  style={{ maxWidth: 320 }}
                  placeholder="Nota opcional"
                  value={tagNote}
                  onChange={(e) => setTagNote(e.target.value)}
                />
                <label className="row-inline" style={{ cursor: 'pointer' }}>
                  <input
                    type="checkbox"
                    checked={tagPinned}
                    onChange={(e) => setTagPinned(e.target.checked)}
                  />
                  <Pin size={13} /> Fixar nos favoritos
                </label>
              </div>
              <button
                type="submit"
                className="btn btn-primary btn-sm"
                disabled={busy || !tagFolderId || (!tagLabel.trim() && !tagPinned)}
              >
                <Tag size={13} /> Adicionar tag
              </button>
            </div>
          </form>

          {tags.length === 0 ? (
            <div className="empty-state">Nenhuma tag ou favorito cadastrado ainda.</div>
          ) : (
            tags.map((item) => (
              <div key={item.id ?? `${item.folderId}:${item.relativePath}:${item.tag}`} className="list-row">
                <div>
                  <div className="row-wrap" style={{ gap: 6 }}>
                    {item.pinned && <Pin size={13} color="var(--primary)" />}
                    <strong>{item.relativePath || '(pasta inteira)'}</strong>
                    <span className="badge badge-muted">
                      {folderNameMap.get(item.folderId) || item.folderId}
                    </span>
                    {item.tag && <span className="badge badge-syncing">{item.tag}</span>}
                  </div>
                  {item.note && (
                    <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                      {item.note}
                    </div>
                  )}
                </div>
                {item.id && (
                  <button
                    type="button"
                    className="btn btn-sm btn-danger"
                    disabled={busy}
                    onClick={async () => {
                      setBusy(true);
                      clearFeedback();
                      try {
                        await client.deleteTag(item.id!);
                        await loadTags();
                      } catch (err) {
                        setError(err instanceof Error ? err.message : String(err));
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    <Trash2 size={13} /> Remover
                  </button>
                )}
              </div>
            ))
          )}
        </div>
      )}

      {/* 8. Diagnóstico de RAM, Compactar SQLite & Backup/Restore */}
      {subTab === 'diagnostics' && (
        <div>
          <div className="card">
            <div className="page-header" style={{ marginBottom: 12 }}>
              <div>
                <h2 className="section-heading">Diagnóstico de RAM & Motor Go</h2>
                <p className="page-subtitle">
                  Orçamento de memória do daemon puro: até 50 MiB. Compacte o banco SQLite para
                  reivindicar páginas livres.
                </p>
              </div>
              <div className="row-inline">
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={busy}
                  onClick={() => void loadDiagnostics()}
                >
                  <RefreshCw size={14} /> Atualizar métricas
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={busy}
                  onClick={() => void handleCompactDb()}
                >
                  <Database size={14} /> Compactar banco SQLite
                </button>
              </div>
            </div>

            {diagnostics ? (
              <>
                <div className="metrics-strip" style={{ marginBottom: 12 }}>
                  <div className="metric-cell">
                    <span className="metric-label">Memória RSS / Heap</span>
                    <span className="metric-value">
                      {formatBytes(diagnostics.rssBytes || diagnostics.heapAllocBytes)}
                    </span>
                    <span className="metric-hint">
                      Heap ativo: {formatBytes(diagnostics.heapAllocBytes)}
                    </span>
                  </div>
                  <div className="metric-cell">
                    <span className="metric-label">Banco SQLite</span>
                    <span className="metric-value">{formatBytes(diagnostics.sqliteBytes)}</span>
                    <span className="metric-hint">{diagnostics.foldersCount} pasta(s)</span>
                  </div>
                  <div className="metric-cell">
                    <span className="metric-label">Runtime</span>
                    <span className="metric-value">{diagnostics.numGoroutines} goroutines</span>
                    <span className="metric-hint">
                      Uptime {formatUptime(diagnostics.uptimeSeconds)} • {diagnostics.os}/
                      {diagnostics.arch}
                    </span>
                  </div>
                  <div className="metric-cell">
                    <span className="metric-label">Perfil & Estados</span>
                    <span className="metric-value">{diagnostics.memoryProfile}</span>
                    <span className="metric-hint">
                      Modo Jogo: {diagnostics.gameMode ? 'ativo' : 'desligado'} • Quiet:{' '}
                      {diagnostics.quietHoursActive ? 'ativo' : 'inativo'}
                    </span>
                  </div>
                </div>

                <div>
                  <div className="bar-row-head" style={{ marginBottom: 4 }}>
                    <span style={{ fontWeight: 600 }}>Uso frente ao alvo de 50 MiB (daemon)</span>
                    <span className="tabular-nums">{ramBudgetPercent}%</span>
                  </div>
                  <div className="progress-track" style={{ marginTop: 0 }}>
                    <div
                      className={`progress-fill ${
                        ramBudgetPercent > 85
                          ? 'progress-fill-danger'
                          : ramBudgetPercent > 65
                            ? 'progress-fill-warn'
                            : 'progress-fill-ok'
                      }`}
                      style={{ width: `${ramBudgetPercent}%` }}
                    />
                  </div>
                </div>
              </>
            ) : (
              <div className="empty-state">Carregando diagnóstico...</div>
            )}
          </div>

          <div className="card">
            <div className="page-header" style={{ marginBottom: 10 }}>
              <div>
                <h2 className="section-heading">Backup & Restore de Configuração (JSON)</h2>
                <p className="page-subtitle">
                  Exporta pastas, webhooks, tags e preferências sem incluir tokens OAuth, senhas ou
                  PIN.
                </p>
              </div>
              <div className="row-inline">
                <button
                  type="button"
                  className="btn btn-sm"
                  disabled={busy}
                  onClick={() => void handleExportBackup()}
                >
                  <Download size={14} /> Exportar JSON
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={busy || !backupJson.trim()}
                  onClick={() => void handleImportBackup()}
                >
                  <Upload size={14} /> Restaurar backup JSON
                </button>
              </div>
            </div>

            <textarea
              aria-label="Conteúdo JSON do backup"
              className="textarea mono"
              placeholder='Clique em "Exportar JSON" ou cole um backup JSON aqui para restaurar...'
              value={backupJson}
              onChange={(e) => setBackupJson(e.target.value)}
            />
          </div>
        </div>
      )}
    </div>
  );
};
