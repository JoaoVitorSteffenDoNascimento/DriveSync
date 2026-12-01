import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  FolderSync,
  Gamepad2,
  GitBranch,
  Layers,
  Radio,
  RefreshCw,
  Search,
  Settings,
  Users,
  Wrench,
} from 'lucide-react';
import type { DaemonSnapshot } from '@drivesync/shared';
import { formatBytes } from '@drivesync/shared';
import type { DaemonClient, SearchResultItem } from '../api/daemonClient';

export type AppNavTab =
  | 'folders'
  | 'graph'
  | 'games'
  | 'emulators'
  | 'stream'
  | 'tools'
  | 'services'
  | 'devices'
  | 'activity'
  | 'settings';

interface CommandPaletteProps {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  onNavigate: (tab: AppNavTab) => void;
  onSyncAll: () => Promise<void>;
  onToggleGameMode: () => Promise<void>;
  onClose: () => void;
}

interface PaletteAction {
  id: string;
  label: string;
  hint: string;
  icon: React.ReactNode;
  run: () => void | Promise<void>;
}

export const CommandPalette: React.FC<CommandPaletteProps> = ({
  client,
  snapshot,
  onNavigate,
  onSyncAll,
  onToggleGameMode,
  onClose,
}) => {
  const [query, setQuery] = useState('');
  const [fileResults, setFileResults] = useState<SearchResultItem[]>([]);
  const [searching, setSearching] = useState(false);
  const [selectedIdx, setSelectedIdx] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  const actions = useMemo<PaletteAction[]>(
    () => [
      {
        id: 'nav-folders',
        label: 'Ir para Pastas',
        hint: 'Sincronização e pastas conectadas',
        icon: <FolderSync size={15} />,
        run: () => onNavigate('folders'),
      },
      {
        id: 'nav-graph',
        label: 'Ir para Grafo & Branches',
        hint: 'Diagrama ERD e Merge Requests',
        icon: <GitBranch size={15} />,
        run: () => onNavigate('graph'),
      },
      {
        id: 'nav-stream',
        label: 'Ir para Streaming & Jogos',
        hint: 'Servidor HTTP/WebDAV, PS2 e emuladores',
        icon: <Radio size={15} />,
        run: () => onNavigate('stream'),
      },
      {
        id: 'nav-tools',
        label: 'Ir para Ferramentas',
        hint: 'Busca, duplicados, cofre AES-256, quarentena e diagnóstico',
        icon: <Wrench size={15} />,
        run: () => onNavigate('tools'),
      },
      {
        id: 'nav-services',
        label: 'Ir para Serviços',
        hint: 'Google Drive, GitHub, S3, WebDAV, Rclone e Webhooks',
        icon: <Layers size={15} />,
        run: () => onNavigate('services'),
      },
      {
        id: 'nav-devices',
        label: 'Ir para Meus Dispositivos',
        hint: 'Computadores e remetentes aprovados',
        icon: <Users size={15} />,
        run: () => onNavigate('devices'),
      },
      {
        id: 'nav-activity',
        label: 'Ir para Atividade',
        hint: 'Histórico recente e arquivos bloqueados',
        icon: <Activity size={15} />,
        run: () => onNavigate('activity'),
      },
      {
        id: 'nav-settings',
        label: 'Ir para Configurações',
        hint: 'Perfil de memória, banda, quiet hours e conta',
        icon: <Settings size={15} />,
        run: () => onNavigate('settings'),
      },
      {
        id: 'action-sync-all',
        label: 'Sincronizar todas as pastas agora',
        hint: `${snapshot.folders.length} pasta(s) configurada(s)`,
        icon: <RefreshCw size={15} />,
        run: () => onSyncAll(),
      },
      {
        id: 'action-game-mode',
        label: snapshot.settings.gameMode
          ? 'Desativar Modo Jogo / Foco'
          : 'Ativar Modo Jogo / Foco',
        hint: snapshot.settings.gameMode
          ? 'Retomar sincronização automática em segundo plano'
          : 'Pausar sync em background enquanto joga',
        icon: <Gamepad2 size={15} />,
        run: () => onToggleGameMode(),
      },
    ],
    [onNavigate, onSyncAll, onToggleGameMode, snapshot.folders.length, snapshot.settings.gameMode],
  );

  const filteredActions = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return actions;
    return actions.filter(
      (a) => a.label.toLowerCase().includes(q) || a.hint.toLowerCase().includes(q),
    );
  }, [actions, query]);

  useEffect(() => {
    const q = query.trim();
    if (q.length < 2 || typeof client.searchFiles !== 'function') {
      setFileResults([]);
      return;
    }
    let cancelled = false;
    const timer = setTimeout(async () => {
      setSearching(true);
      try {
        const res = await client.searchFiles({ q });
        if (!cancelled) setFileResults(Array.isArray(res) ? res.slice(0, 6) : []);
      } catch {
        if (!cancelled) setFileResults([]);
      } finally {
        if (!cancelled) setSearching(false);
      }
    }, 180);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [client, query]);

  const totalItems = filteredActions.length + fileResults.length;

  useEffect(() => {
    setSelectedIdx(0);
  }, [query, totalItems]);

  const executeAt = (index: number) => {
    if (index < filteredActions.length) {
      const act = filteredActions[index];
      onClose();
      void act.run();
      return;
    }
    const fileItem = fileResults[index - filteredActions.length];
    if (fileItem) {
      onClose();
      if (fileItem.localPath && window.driveSyncDesktop?.openPathInExplorer) {
        void window.driveSyncDesktop.openPathInExplorer(fileItem.localPath);
      } else {
        onNavigate('tools');
      }
    }
  };

  return (
    <div
      className="cmd-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="Paleta de comandos"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="cmd-dialog"
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            onClose();
          } else if (e.key === 'ArrowDown' && totalItems > 0) {
            e.preventDefault();
            setSelectedIdx((i) => (i + 1) % totalItems);
          } else if (e.key === 'ArrowUp' && totalItems > 0) {
            e.preventDefault();
            setSelectedIdx((i) => (i - 1 + totalItems) % totalItems);
          } else if (e.key === 'Enter' && totalItems > 0) {
            e.preventDefault();
            executeAt(selectedIdx);
          }
        }}
      >
        <div className="cmd-input-wrap">
          <Search size={16} color="var(--text-muted)" />
          <input
            ref={inputRef}
            className="cmd-input"
            placeholder="Digite um comando, página ou nome de arquivo..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <span className="kbd">Esc</span>
        </div>

        <div className="cmd-list">
          {filteredActions.length > 0 && (
            <>
              <div className="cmd-group-label">Comandos e navegação</div>
              {filteredActions.map((act, idx) => (
                <button
                  key={act.id}
                  type="button"
                  className={`cmd-item ${selectedIdx === idx ? 'selected' : ''}`}
                  onMouseEnter={() => setSelectedIdx(idx)}
                  onClick={() => executeAt(idx)}
                >
                  <span className="row-inline">
                    {act.icon}
                    <span>{act.label}</span>
                  </span>
                  <span className="cmd-item-sub">{act.hint}</span>
                </button>
              ))}
            </>
          )}

          {query.trim().length >= 2 && (
            <>
              <div className="cmd-group-label">
                Arquivos {searching ? '(buscando...)' : `(${fileResults.length})`}
              </div>
              {fileResults.map((file, idx) => {
                const flatIdx = filteredActions.length + idx;
                return (
                  <button
                    key={`${file.folderId}:${file.relativePath}`}
                    type="button"
                    className={`cmd-item ${selectedIdx === flatIdx ? 'selected' : ''}`}
                    onMouseEnter={() => setSelectedIdx(flatIdx)}
                    onClick={() => executeAt(flatIdx)}
                  >
                    <span style={{ minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis' }}>
                      <strong>{file.name}</strong>{' '}
                      <span className="cmd-item-sub">— {file.folderName}</span>
                    </span>
                    <span className="cmd-item-sub tabular-nums">
                      {formatBytes(file.sizeBytes)}
                    </span>
                  </button>
                );
              })}
              {!searching && fileResults.length === 0 && (
                <div style={{ padding: '8px 10px', fontSize: 12.5, color: 'var(--text-muted)' }}>
                  Nenhum arquivo encontrado para "{query.trim()}".
                </div>
              )}
            </>
          )}

          {totalItems === 0 && !searching && (
            <div style={{ padding: '16px 10px', textAlign: 'center', color: 'var(--text-muted)' }}>
              Nenhum comando correspondente.
            </div>
          )}
        </div>

        <div className="cmd-footer">
          <span>Use ↑ ↓ para selecionar e Enter para executar</span>
          <span>Ctrl+K</span>
        </div>
      </div>
    </div>
  );
};
