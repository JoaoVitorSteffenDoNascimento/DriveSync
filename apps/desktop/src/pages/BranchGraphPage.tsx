import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Code2,
  FolderOpen,
  GitBranch,
  GitCommitHorizontal,
  GitMerge,
  GitPullRequest,
  KeyRound,
  LayoutGrid,
  Lock,
  Monitor,
  Plus,
  RefreshCw,
  ShieldCheck,
  SlidersHorizontal,
  ThumbsDown,
  ThumbsUp,
  Users,
  Zap,
  ZoomIn,
  ZoomOut,
} from 'lucide-react';
import type {
  DaemonSnapshot,
  DeviceRegistration,
  FolderBranch,
  FolderCommit,
  FolderGraphResponse,
  MergeRequest,
} from '@drivesync/shared';
import type { DaemonClient } from '../api/daemonClient';
import '../styles/branch-graph.css';

interface BranchGraphPageProps {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  initialFolderId?: string;
  onRefreshSnapshot: () => Promise<void>;
}

type LineMode = 'curved' | 'orthogonal' | 'straight';

interface NodePos {
  x: number;
  y: number;
}

const BG_SWATCHES = [
  '#14161a', '#1b1f27', '#0f172a', '#18181b', '#1e1b2e', '#112222', '#231f20', '#0a0c10',
  '#2c2f36', '#3a3f4b', '#1f2937', '#1e293b', '#2e1065', '#064e3b', '#451a03', '#3b0764',
  '#f8fafc', '#e2e8f0', '#cbd5e1', '#94a3b8', '#fde68a', '#fed7aa', '#bbf7d0', '#bfdbfe',
];

const LINE_SWATCHES = [
  '#b8c1d1', '#60a5fa', '#38bdf8', '#22d3ee', '#34d399', '#a3e635', '#facc15', '#fb923c',
  '#f87171', '#f472b6', '#c084fc', '#818cf8', '#6d4aff', '#00a2e8', '#10b981', '#e67e22',
  '#ffffff', '#94a3b8', '#64748b', '#475569', '#ef4444', '#eab308', '#14b8a6', '#8b5cf6',
];

const BRANCH_COLORS = [
  '#6d4aff', '#00a2e8', '#10b981', '#e67e22', '#3b82f6', '#ec4899', '#8b5cf6', '#14b8a6',
  '#ef4444', '#f59e0b', '#06b6d4', '#6366f1', '#22c55e', '#d946ef', '#0ea5e9', '#84cc16',
];

const NODE_WIDTH = 286;
const MR_WIDTH = 214;

function defaultBranchHeaderColor(b: FolderBranch): string {
  if (b.color && /^#[0-9a-fA-F]{6}$/.test(b.color)) return b.color;
  switch (b.kind) {
    case 'main':
      return '#6d4aff';
    case 'personal':
      return '#00a2e8';
    case 'collaborative':
      return '#10b981';
    case 'conflict':
      return '#e67e22';
    default:
      return '#3b82f6';
  }
}

function branchKindLabel(b: FolderBranch): string {
  switch (b.kind) {
    case 'main':
      return 'MAIN';
    case 'personal':
      return 'PESSOAL';
    case 'collaborative':
      return 'CONJUNTA';
    case 'conflict':
      return 'CONFLITO';
    default:
      return 'BRANCH';
  }
}

function formatShortTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' });
}

function computeAutoLayout(
  branches: FolderBranch[],
  mergeRequests: MergeRequest[],
): Record<string, NodePos> {
  const positions: Record<string, NodePos> = {};

  const mainBranch = branches.find((b) => b.name === 'main' || b.kind === 'main');
  const personalBranches = branches.filter((b) => b.kind === 'personal');
  const collabAndOther = branches.filter(
    (b) => b !== mainBranch && b.kind !== 'personal',
  );

  // Coluna esquerda: branches pessoais de cada usuário (estilo actor / payment / customer no Luna Modeler)
  personalBranches.forEach((b, idx) => {
    positions[`br:${b.name}`] = {
      x: 42 + (idx % 2 === 1 ? 18 : 0),
      y: 120 + idx * 235,
    };
  });

  // Coluna central: main destacada no topo/centro (estilo 'film' roxo no Luna Modeler)
  if (mainBranch) {
    const centerY = personalBranches.length > 1 ? 140 : 120;
    positions[`br:${mainBranch.name}`] = {
      x: 465,
      y: centerY,
    };
  }

  // Coluna direita: branches colaborativas (ex.: João + Luiz), feature e conflitos
  collabAndOther.forEach((b, idx) => {
    positions[`br:${b.name}`] = {
      x: 865,
      y: 120 + idx * 235,
    };
  });

  // Blocos compactos de Merge Requests (estilo 'view' azul/roxo abaixo e entre os nós)
  mergeRequests.forEach((mr, idx) => {
    const col = idx % 2;
    const row = Math.floor(idx / 2);
    positions[`mr:${mr.id}`] = {
      x: 445 + col * 245,
      y: 430 + row * 120,
    };
  });

  return positions;
}

function buildEdgePath(
  from: { x: number; y: number },
  to: { x: number; y: number },
  mode: LineMode,
): string {
  if (mode === 'straight') {
    return `M ${from.x} ${from.y} L ${to.x} ${to.y}`;
  }
  if (mode === 'orthogonal') {
    const midX = (from.x + to.x) / 2;
    return `M ${from.x} ${from.y} L ${midX} ${from.y} L ${midX} ${to.y} L ${to.x} ${to.y}`;
  }
  const dx = Math.max(60, Math.abs(to.x - from.x) * 0.48);
  const c1x = from.x <= to.x ? from.x + dx : from.x - dx;
  const c2x = from.x <= to.x ? to.x - dx : to.x + dx;
  return `M ${from.x} ${from.y} C ${c1x} ${from.y}, ${c2x} ${to.y}, ${to.x} ${to.y}`;
}

function getAnchorPoints(
  srcPos: NodePos,
  srcW: number,
  srcH: number,
  dstPos: NodePos,
  dstW: number,
  dstH: number,
): { from: { x: number; y: number }; to: { x: number; y: number } } {
  const srcCx = srcPos.x + srcW / 2;
  const srcCy = srcPos.y + srcH / 2;
  const dstCx = dstPos.x + dstW / 2;
  const dstCy = dstPos.y + dstH / 2;

  if (Math.abs(dstCx - srcCx) >= Math.abs(dstCy - srcCy) * 0.55) {
    if (srcCx <= dstCx) {
      return {
        from: { x: srcPos.x + srcW, y: srcCy },
        to: { x: dstPos.x, y: dstCy },
      };
    }
    return {
      from: { x: srcPos.x, y: srcCy },
      to: { x: dstPos.x + dstW, y: dstCy },
    };
  }
  if (srcCy <= dstCy) {
    return {
      from: { x: srcCx, y: srcPos.y + srcH },
      to: { x: dstCx, y: dstPos.y },
    };
  }
  return {
    from: { x: srcCx, y: srcPos.y },
    to: { x: dstCx, y: dstPos.y + dstH },
  };
}

export const BranchGraphPage: React.FC<BranchGraphPageProps> = ({
  client,
  snapshot,
  initialFolderId,
  onRefreshSnapshot,
}) => {
  const folders = snapshot.folders;
  const [selectedFolderId, setSelectedFolderId] = useState<string>(
    initialFolderId || folders[0]?.id || '',
  );
  const [graph, setGraph] = useState<FolderGraphResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [infoMsg, setInfoMsg] = useState<string | null>(null);

  // Aparência estilo Luna Modeler
  const [canvasBg, setCanvasBg] = useState('#14161a');
  const [edgeColor, setEdgeColor] = useState('#b8c1d1');
  const [lineMode, setLineMode] = useState<LineMode>('curved');
  const [showDetailedRows, setShowDetailedRows] = useState(true);
  const [showInspector, setShowInspector] = useState(true);
  const [zoom, setZoom] = useState(1);

  // Seleção e posições arrastáveis dos cards
  const [selectedNode, setSelectedNode] = useState<
    { kind: 'branch'; name: string } | { kind: 'mr'; id: string } | null
  >(null);
  const [positions, setPositions] = useState<Record<string, NodePos>>({});
  const dragRef = useRef<{
    key: string;
    startX: number;
    startY: number;
    origX: number;
    origY: number;
  } | null>(null);

  // Modais rápidos
  const [showNewBranchModal, setShowNewBranchModal] = useState(false);
  const [newBranchName, setNewBranchName] = useState('');
  const [newBranchBase, setNewBranchBase] = useState('main');

  const [showCommitModal, setShowCommitModal] = useState(false);
  const [commitMessage, setCommitMessage] = useState('');
  const [commitTargetBranch, setCommitTargetBranch] = useState('');

  const [showMRModal, setShowMRModal] = useState(false);
  const [mrSourceBranch, setMrSourceBranch] = useState('');
  const [mrTargetBranch, setMrTargetBranch] = useState('main');
  const [mrTitle, setMrTitle] = useState('');
  const [mrDescription, setMrDescription] = useState('');

  useEffect(() => {
    if (initialFolderId && folders.some((f) => f.id === initialFolderId)) {
      setSelectedFolderId(initialFolderId);
    } else if (!selectedFolderId && folders.length > 0) {
      setSelectedFolderId(folders[0].id);
    }
  }, [initialFolderId, folders, selectedFolderId]);

  const loadGraph = useCallback(async () => {
    if (!selectedFolderId) {
      setGraph(null);
      return;
    }
    setLoading(true);
    setErrorMsg(null);
    try {
      const data = await client.getFolderGraph(selectedFolderId);
      setGraph(data);
      setPositions((prev) => {
        const auto = computeAutoLayout(data.branches, data.mergeRequests);
        const merged: Record<string, NodePos> = {};
        for (const [k, pos] of Object.entries(auto)) {
          merged[k] = prev[k] ?? pos;
        }
        return merged;
      });
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, [client, selectedFolderId]);

  useEffect(() => {
    void loadGraph();
  }, [loadGraph, snapshot.recentActivity.length, snapshot.devices.length]);

  const handleAutoLayout = () => {
    if (!graph) return;
    setPositions(computeAutoLayout(graph.branches, graph.mergeRequests));
  };

  const handlePointerDownNode = (e: React.PointerEvent, key: string) => {
    if (e.button !== 0) return;
    const cur = positions[key] ?? { x: 80, y: 120 };
    dragRef.current = {
      key,
      startX: e.clientX,
      startY: e.clientY,
      origX: cur.x,
      origY: cur.y,
    };
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  };

  const handlePointerMoveNode = (e: React.PointerEvent) => {
    const drag = dragRef.current;
    if (!drag) return;
    const dx = (e.clientX - drag.startX) / zoom;
    const dy = (e.clientY - drag.startY) / zoom;
    setPositions((prev) => ({
      ...prev,
      [drag.key]: {
        x: Math.max(16, Math.round(drag.origX + dx)),
        y: Math.max(76, Math.round(drag.origY + dy)),
      },
    }));
  };

  const handlePointerUpNode = () => {
    dragRef.current = null;
  };

  const commitsByBranch = useMemo(() => {
    const map: Record<string, FolderCommit[]> = {};
    for (const c of graph?.commits ?? []) {
      if (!map[c.branch]) map[c.branch] = [];
      map[c.branch].push(c);
    }
    return map;
  }, [graph]);

  const devicesByEmail = useMemo(() => {
    const map: Record<string, DeviceRegistration[]> = {};
    for (const d of graph?.devices ?? []) {
      const em = (d.accountEmail || '').trim().toLowerCase();
      if (!em) continue;
      if (!map[em]) map[em] = [];
      map[em].push(d);
    }
    return map;
  }, [graph]);

  const myPersonalBranch = useMemo(() => {
    if (!graph) return null;
    const me = (graph.currentUserEmail || '').toLowerCase();
    return (
      graph.branches.find(
        (b) => b.kind === 'personal' && (b.ownerEmail || '').toLowerCase() === me,
      ) ?? null
    );
  }, [graph]);

  const selectedBranchObj = useMemo(() => {
    if (!graph || selectedNode?.kind !== 'branch') return null;
    return graph.branches.find((b) => b.name === selectedNode.name) ?? null;
  }, [graph, selectedNode]);

  const selectedMRObj = useMemo(() => {
    if (!graph || selectedNode?.kind !== 'mr') return null;
    return graph.mergeRequests.find((m) => m.id === selectedNode.id) ?? null;
  }, [graph, selectedNode]);

  const canEditSelectedBranch = useMemo(() => {
    if (!graph || !selectedBranchObj) return false;
    const me = (graph.currentUserEmail || '').toLowerCase();
    if (selectedBranchObj.kind === 'personal') {
      return !selectedBranchObj.ownerEmail || selectedBranchObj.ownerEmail.toLowerCase() === me;
    }
    if (selectedBranchObj.kind === 'collaborative') {
      const members = (selectedBranchObj.members ?? []).map((m) => m.toLowerCase());
      return members.length === 0 || members.includes(me);
    }
    return true;
  }, [graph, selectedBranchObj]);

  const stageSize = useMemo(() => {
    let maxX = 1200;
    let maxY = 720;
    for (const pos of Object.values(positions)) {
      maxX = Math.max(maxX, pos.x + 360);
      maxY = Math.max(maxY, pos.y + 300);
    }
    return { width: maxX, height: maxY };
  }, [positions]);

  const edges = useMemo(() => {
    if (!graph) return [];
    const list: Array<{
      id: string;
      fromKey: string;
      toKey: string;
      fromW: number;
      fromH: number;
      toW: number;
      toH: number;
      dashed?: boolean;
      highlight?: string;
      label?: string;
    }> = [];

    const estimateBranchH = (b: FolderBranch) => {
      const commits = commitsByBranch[b.name] ?? [];
      const visible = showDetailedRows ? Math.min(commits.length, 4) : 0;
      return 86 + visible * 27;
    };

    // Conexões entre branches (baseBranch -> branch)
    for (const b of graph.branches) {
      if (b.name === 'main') continue;
      const base = b.baseBranch && graph.branches.some((x) => x.name === b.baseBranch)
        ? b.baseBranch
        : 'main';
      if (base === b.name) continue;
      const baseObj = graph.branches.find((x) => x.name === base);
      if (!baseObj) continue;
      list.push({
        id: `base-${base}-${b.name}`,
        fromKey: `br:${base}`,
        toKey: `br:${b.name}`,
        fromW: NODE_WIDTH,
        fromH: estimateBranchH(baseObj),
        toW: NODE_WIDTH,
        toH: estimateBranchH(b),
        label: b.kind === 'collaborative' ? 'merge conjunta' : b.kind === 'conflict' ? 'conflito' : undefined,
        highlight: b.kind === 'conflict' ? '#f59e0b' : undefined,
      });
    }

    // Conexões de Merge Requests (origem -> MR -> destino)
    for (const mr of graph.mergeRequests) {
      const srcObj = graph.branches.find((x) => x.name === mr.sourceBranch);
      const dstObj = graph.branches.find((x) => x.name === mr.targetBranch);
      const mrColor =
        mr.status === 'merged' ? '#22c55e' : mr.status === 'rejected' ? '#f87171' : '#818cf8';
      if (srcObj) {
        list.push({
          id: `mr-in-${mr.id}`,
          fromKey: `br:${srcObj.name}`,
          toKey: `mr:${mr.id}`,
          fromW: NODE_WIDTH,
          fromH: estimateBranchH(srcObj),
          toW: MR_WIDTH,
          toH: 76,
          dashed: mr.status === 'open',
          highlight: mrColor,
        });
      }
      if (dstObj) {
        list.push({
          id: `mr-out-${mr.id}`,
          fromKey: `mr:${mr.id}`,
          toKey: `br:${dstObj.name}`,
          fromW: MR_WIDTH,
          fromH: 76,
          toW: NODE_WIDTH,
          toH: estimateBranchH(dstObj),
          dashed: mr.status === 'open',
          highlight: mrColor,
          label: `${mr.approvalCount}/${mr.requiredVotes} votos`,
        });
      }
    }

    return list;
  }, [graph, commitsByBranch, showDetailedRows]);

  const runAction = async (fn: () => Promise<void>, successMessage?: string) => {
    setBusy(true);
    setErrorMsg(null);
    setInfoMsg(null);
    try {
      await fn();
      if (successMessage) setInfoMsg(successMessage);
      await loadGraph();
      await onRefreshSnapshot();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const openProposeMergeModal = (source?: string, target?: string) => {
    const defaultSrc =
      source ||
      myPersonalBranch?.name ||
      selectedBranchObj?.name ||
      graph?.branches.find((b) => b.name !== 'main')?.name ||
      'main';
    const defaultTarget =
      target ||
      (defaultSrc === 'main'
        ? graph?.branches.find((b) => b.name !== 'main')?.name || 'main'
        : 'main');
    setMrSourceBranch(defaultSrc);
    setMrTargetBranch(defaultTarget);
    setMrTitle('');
    setMrDescription('');
    setShowMRModal(true);
  };

  const openCommitModalFor = (branchName?: string) => {
    setCommitTargetBranch(
      branchName || myPersonalBranch?.name || graph?.folder.activeBranch || 'main',
    );
    setCommitMessage('');
    setShowCommitModal(true);
  };

  if (folders.length === 0) {
    return (
      <div className="content">
        <div className="card">
          <h2 style={{ marginTop: 0 }}>Grafo de Branches & Commits</h2>
          <p style={{ color: 'var(--text-muted)' }}>
            Conecte pelo menos uma pasta na aba <strong>Pastas</strong> para visualizar o diagrama de
            branches, commits, PCs conectados e votações de merge.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="lm-shell">
      {/* Toolbar superior estilo Luna Modeler */}
      <div className="lm-toolbar">
        <div className="lm-tool-group">
          <button
            type="button"
            className="lm-tool-btn"
            disabled={loading || busy}
            onClick={() =>
              void runAction(async () => {
                await client.syncNow(selectedFolderId);
              }, 'Sincronização disparada e diagrama atualizado.')
            }
          >
            <RefreshCw size={16} />
            <span>Atualizar</span>
          </button>

          {(graph?.folder.syncTarget === 'drive_and_github' ||
            graph?.folder.syncTarget === 'github') && (
            <button
              type="button"
              className="lm-tool-btn primary"
              disabled={loading || busy}
              onClick={() =>
                void runAction(async () => {
                  const res = await client.syncUnified(selectedFolderId, { pushGitHub: true });
                  if (res.error) throw new Error(res.error);
                }, 'Local + Drive + GitHub sincronizados em 1 clique!')
              }
            >
              <Zap size={16} />
              <span>Sync Tudo</span>
            </button>
          )}

          <button
            type="button"
            className="lm-tool-btn"
            disabled={!graph || busy}
            onClick={() => openCommitModalFor(selectedBranchObj?.name)}
          >
            <GitCommitHorizontal size={16} />
            <span>Commit</span>
          </button>

          <button
            type="button"
            className="lm-tool-btn"
            disabled={!graph || busy}
            onClick={() => {
              setNewBranchName('');
              setNewBranchBase(selectedBranchObj?.name || 'main');
              setShowNewBranchModal(true);
            }}
          >
            <GitBranch size={16} />
            <span>Nova Branch</span>
          </button>

          <button
            type="button"
            className="lm-tool-btn primary"
            disabled={!graph || busy || (graph?.branches.length ?? 0) < 2}
            onClick={() => openProposeMergeModal()}
          >
            <GitPullRequest size={16} />
            <span>Propor Merge</span>
          </button>
        </div>

        <div className="lm-tool-group">
          <button
            type="button"
            className="lm-tool-btn"
            disabled={!myPersonalBranch?.personalPath}
            title={myPersonalBranch?.personalPath || 'Pasta pessoal criada automaticamente'}
            onClick={() => {
              if (myPersonalBranch?.personalPath) {
                void window.driveSyncDesktop?.openPathInExplorer(myPersonalBranch.personalPath);
              }
            }}
          >
            <FolderOpen size={16} />
            <span>Pasta Pessoal</span>
          </button>

          <button
            type="button"
            className="lm-tool-btn"
            onClick={handleAutoLayout}
          >
            <LayoutGrid size={16} />
            <span>Auto-Layout</span>
          </button>

          <button
            type="button"
            className={`lm-tool-btn ${lineMode === 'curved' ? 'active' : ''}`}
            onClick={() =>
              setLineMode((prev) =>
                prev === 'curved' ? 'orthogonal' : prev === 'orthogonal' ? 'straight' : 'curved',
              )
            }
          >
            <GitMerge size={16} />
            <span>
              {lineMode === 'curved' ? 'Curvas' : lineMode === 'orthogonal' ? 'Ortogonal' : 'Retas'}
            </span>
          </button>
        </div>

        <div className="lm-tool-group">
          <button
            type="button"
            className="lm-tool-btn"
            onClick={() => setZoom((z) => Math.max(0.65, Number((z - 0.1).toFixed(2))))}
          >
            <ZoomOut size={16} />
            <span>Zoom -</span>
          </button>
          <button
            type="button"
            className="lm-tool-btn"
            onClick={() => setZoom(1)}
          >
            <span style={{ fontWeight: 700, fontSize: 12 }}>{Math.round(zoom * 100)}%</span>
            <span>Reset</span>
          </button>
          <button
            type="button"
            className="lm-tool-btn"
            onClick={() => setZoom((z) => Math.min(1.4, Number((z + 0.1).toFixed(2))))}
          >
            <ZoomIn size={16} />
            <span>Zoom +</span>
          </button>
          <button
            type="button"
            className={`lm-tool-btn ${showInspector ? 'active' : ''}`}
            onClick={() => setShowInspector((s) => !s)}
          >
            <SlidersHorizontal size={16} />
            <span>Detalhes</span>
          </button>
        </div>
      </div>

      {/* Área Principal: Canvas + Inspector Direito */}
      <div className="lm-workspace">
        <div
          className="lm-canvas-wrap"
          style={{ backgroundColor: canvasBg }}
          onClick={(e) => {
            if (e.target === e.currentTarget) setSelectedNode(null);
          }}
        >
          {/* Cabeçalho flutuante do diagrama (estilo "PostgreSQL - Entity Relationship Diagram") */}
          <div className="lm-canvas-header">
            <div className="lm-canvas-title">
              <GitBranch size={17} color="#a78bfa" />
              <span>
                DriveSync — {graph?.folder.name || 'Carregando...'} (Branch & Commit Diagram)
              </span>
            </div>
            <div className="lm-canvas-badges">
              {graph?.project.isProject ? (
                <span className="lm-pill lm-pill-project">
                  <Code2 size={12} /> {graph.project.summary}
                </span>
              ) : (
                <span className="lm-pill lm-pill-files">
                  {graph?.project.summary || 'Analisando pasta...'}
                </span>
              )}
              <span className="lm-pill lm-pill-security">
                <ShieldCheck size={12} /> Main exige ≥ {graph?.minMainVotes ?? 3} votos únicos
              </span>
              <span className="lm-pill lm-pill-files">
                <Users size={12} /> {graph?.branches.length ?? 0} branch(es) •{' '}
                {graph?.commits.length ?? 0} commit(s) • {graph?.devices.length ?? 0} PC(s)
              </span>
            </div>
          </div>

          <div
            className="lm-stage"
            style={{
              width: stageSize.width,
              height: stageSize.height,
              transform: `scale(${zoom})`,
            }}
            onClick={(e) => {
              if (e.target === e.currentTarget) setSelectedNode(null);
            }}
          >
            {/* Camada SVG de curvas e relações entre branches e Merge Requests */}
            <svg className="lm-edges-svg" width={stageSize.width} height={stageSize.height}>
              <defs>
                <marker
                  id="lm-arrow"
                  viewBox="0 0 10 10"
                  refX="8"
                  refY="5"
                  markerWidth="6"
                  markerHeight="6"
                  orient="auto-start-reverse"
                >
                  <path d="M 0 1 L 9 5 L 0 9 z" fill={edgeColor} />
                </marker>
                <marker
                  id="lm-dot"
                  viewBox="0 0 8 8"
                  refX="4"
                  refY="4"
                  markerWidth="5"
                  markerHeight="5"
                >
                  <circle cx="4" cy="4" r="3" fill={edgeColor} />
                </marker>
              </defs>

              {edges.map((edge) => {
                const srcPos = positions[edge.fromKey];
                const dstPos = positions[edge.toKey];
                if (!srcPos || !dstPos) return null;
                const { from, to } = getAnchorPoints(
                  srcPos,
                  edge.fromW,
                  edge.fromH,
                  dstPos,
                  edge.toW,
                  edge.toH,
                );
                const d = buildEdgePath(from, to, lineMode);
                const stroke = edge.highlight || edgeColor;
                const midX = (from.x + to.x) / 2;
                const midY = (from.y + to.y) / 2;

                return (
                  <g key={edge.id}>
                    <path
                      d={d}
                      fill="none"
                      stroke={stroke}
                      strokeWidth={edge.dashed ? 2 : 1.7}
                      strokeDasharray={edge.dashed ? '6 4' : undefined}
                      markerStart="url(#lm-dot)"
                      markerEnd="url(#lm-arrow)"
                      opacity={0.88}
                    />
                    {edge.label && (
                      <g transform={`translate(${midX}, ${midY})`}>
                        <rect
                          x={-44}
                          y={-10}
                          width={88}
                          height={20}
                          rx={4}
                          fill="#1b1e25"
                          stroke={stroke}
                          strokeWidth={1}
                        />
                        <text
                          textAnchor="middle"
                          dominantBaseline="middle"
                          fill="#e5e7eb"
                          fontSize={10}
                          fontWeight={600}
                        >
                          {edge.label}
                        </text>
                      </g>
                    )}
                  </g>
                );
              })}
            </svg>

            {/* Cards de Branches estilo Tabela PostgreSQL (Luna Modeler) */}
            {(graph?.branches ?? []).map((br) => {
              const key = `br:${br.name}`;
              const pos = positions[key] ?? { x: 80, y: 120 };
              const headerBg = defaultBranchHeaderColor(br);
              const brCommits = commitsByBranch[br.name] ?? [];
              const visibleCommits = showDetailedRows ? brCommits.slice(0, 4) : [];
              const ownerEmailNorm = (br.ownerEmail || '').toLowerCase();
              const userDevices = ownerEmailNorm ? devicesByEmail[ownerEmailNorm] ?? [] : [];
              const isSelected = selectedNode?.kind === 'branch' && selectedNode.name === br.name;
              const isActiveBranch =
                (graph?.folder.activeBranch || 'main') === br.name;
              const isReadOnlyForMe =
                br.kind === 'personal' &&
                ownerEmailNorm !== '' &&
                ownerEmailNorm !== (graph?.currentUserEmail || '').toLowerCase();

              return (
                <div
                  key={key}
                  className={`lm-node ${isSelected ? 'selected' : ''}`}
                  style={{ left: pos.x, top: pos.y }}
                  onClick={(e) => {
                    e.stopPropagation();
                    setSelectedNode({ kind: 'branch', name: br.name });
                  }}
                >
                  <div
                    className="lm-node-header"
                    style={{ background: headerBg }}
                    onPointerDown={(e) => handlePointerDownNode(e, key)}
                    onPointerMove={handlePointerMoveNode}
                    onPointerUp={handlePointerUpNode}
                  >
                    <span className="lm-node-title">
                      <GitBranch size={14} />
                      <span>{br.name}</span>
                    </span>
                    <span className="lm-node-kind">
                      {isActiveBranch ? 'ATIVA • ' : ''}
                      {branchKindLabel(br)}
                    </span>
                  </div>

                  <div className="lm-node-body">
                    {/* Linha 1: Chave / Dono / Dispositivo estilo PK do PostgreSQL */}
                    <div className="lm-row lm-row-pk">
                      {br.kind === 'main' ? (
                        <ShieldCheck size={13} color="#c4b5fd" />
                      ) : isReadOnlyForMe ? (
                        <Lock size={13} color="#fbbf24" />
                      ) : (
                        <KeyRound size={13} color="#facc15" />
                      )}
                      <span className="lm-row-label">
                        {br.kind === 'main'
                          ? 'Branch principal (≥3 votos)'
                          : br.kind === 'collaborative'
                            ? (br.memberNames ?? []).join(' + ') || br.name
                            : `${br.ownerName || br.name}${
                                userDevices[0] ? ` • ${userDevices[0].deviceName}` : ''
                              }`}
                      </span>
                      <span className="lm-row-meta">
                        {userDevices[0] && (
                          <span className="lm-nn lm-nn-online">{userDevices[0].status}</span>
                        )}
                        <span className="lm-nn">{br.fileCount ?? 0} arq</span>
                      </span>
                    </div>

                    {/* Linhas de commits estilo colunas da tabela SQL */}
                    {showDetailedRows && visibleCommits.length === 0 && (
                      <div className="lm-row">
                        <GitCommitHorizontal size={12} color="#64748b" />
                        <span className="lm-row-label" style={{ color: '#8f98a8' }}>
                          Sem commits registrados ainda
                        </span>
                        <span className="lm-row-meta">IDLE</span>
                      </div>
                    )}

                    {visibleCommits.map((c) => {
                      const isMerge = c.changes.some((ch) => ch.action === 'merge');
                      const isConflict = c.changes.some((ch) => ch.action === 'conflict');
                      return (
                        <div key={c.id} className="lm-row" title={`${c.id}: ${c.message}`}>
                          <GitCommitHorizontal
                            size={12}
                            color={isConflict ? '#f59e0b' : isMerge ? '#c084fc' : '#38bdf8'}
                          />
                          <span className="lm-row-label">
                            <span style={{ color: '#93c5fd', marginRight: 5 }}>
                              #{c.id.slice(0, 6)}
                            </span>
                            {c.message}
                          </span>
                          <span className="lm-row-meta">
                            {c.isProjectEdit && <span className="lm-nn lm-nn-proj">PROJ</span>}
                            {isMerge && <span className="lm-nn lm-nn-merge">MRG</span>}
                            {isConflict && <span className="lm-nn lm-nn-warn">CNF</span>}
                            <span>{formatShortTime(c.createdAt)}</span>
                          </span>
                        </div>
                      );
                    })}
                  </div>

                  <div className="lm-node-footer">
                    <span>
                      {br.kind === 'personal' && br.syncedWithMainAt
                        ? '✓ Pasta pessoal intacta • Sync main'
                        : br.headCommitId
                          ? `HEAD #${br.headCommitId.slice(0, 7)}`
                          : 'Aguardando commit'}
                    </span>
                    <span>{brCommits.length} commit(s)</span>
                  </div>
                </div>
              );
            })}

            {/* Nós compactos de Merge Requests / Votação (estilo blocos 'view' do Luna Modeler) */}
            {(graph?.mergeRequests ?? []).map((mr) => {
              const key = `mr:${mr.id}`;
              const pos = positions[key] ?? { x: 460, y: 440 };
              const isSelected = selectedNode?.kind === 'mr' && selectedNode.id === mr.id;
              return (
                <div
                  key={key}
                  className={`lm-mr-node ${mr.status} ${isSelected ? 'selected' : ''}`}
                  style={{ left: pos.x, top: pos.y }}
                  onClick={(e) => {
                    e.stopPropagation();
                    setSelectedNode({ kind: 'mr', id: mr.id });
                  }}
                >
                  <div
                    className="lm-mr-top"
                    onPointerDown={(e) => handlePointerDownNode(e, key)}
                    onPointerMove={handlePointerMoveNode}
                    onPointerUp={handlePointerUpNode}
                  >
                    <span>{mr.kind === 'to_main' ? 'VOTAÇÃO MAIN' : 'MERGE CONJUNTO'}</span>
                    <span>{mr.status.toUpperCase()}</span>
                  </div>
                  <div className="lm-mr-body">
                    <div className="lm-mr-title">
                      {mr.sourceBranch} → {mr.resultBranchName}
                    </div>
                    <div className="lm-mr-votes">
                      <span>
                        Votos: <strong>{mr.approvalCount}/{mr.requiredVotes}</strong>
                      </span>
                      {mr.conflictFiles.length > 0 ? (
                        <span style={{ color: '#fde68a' }}>
                          ⚠ {mr.conflictFiles.length} conflito(s)
                        </span>
                      ) : (
                        <span style={{ color: '#bbf7d0' }}>✓ Sem conflitos</span>
                      )}
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        {/* Painel Lateral Direito — DETALHES DO DIAGRAMA (igual ao Luna Modeler) */}
        {showInspector && (
          <aside className="lm-inspector">
            <div className="lm-inspector-head">
              <span>
                {selectedBranchObj
                  ? `BRANCH: ${selectedBranchObj.name}`
                  : selectedMRObj
                    ? 'DETALHES DO MERGE'
                    : 'DETALHES DO DIAGRAMA'}
              </span>
              {selectedNode && (
                <button
                  type="button"
                  className="lm-btn"
                  style={{ padding: '2px 7px', fontSize: 10.5 }}
                  onClick={() => setSelectedNode(null)}
                >
                  Diagrama
                </button>
              )}
            </div>

            {errorMsg && <div className="lm-banner-error">{errorMsg}</div>}
            {infoMsg && <div className="lm-banner-ok">{infoMsg}</div>}

            {/* Modo 1: Detalhes gerais do Diagrama (idêntico ao Luna Modeler) */}
            {!selectedBranchObj && !selectedMRObj && (
              <>
                <div className="lm-inspector-section">
                  <div className="lm-section-title">DIAGRAMA</div>
                  <div className="lm-field">
                    <label>Pasta sincronizada</label>
                    <input className="lm-input" readOnly value={graph?.folder.name || ''} />
                  </div>
                  <div className="lm-field">
                    <label>Detecção automática</label>
                    <input
                      className="lm-input"
                      readOnly
                      value={graph?.project.summary || 'Analisando...'}
                    />
                  </div>
                  {graph?.project.markers && graph.project.markers.length > 0 && (
                    <div style={{ fontSize: 11, color: '#86efac' }}>
                      Marcadores: {graph.project.markers.slice(0, 6).join(', ')}
                    </div>
                  )}
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Cor de fundo (Background)</div>
                  <div className="lm-color-grid">
                    {BG_SWATCHES.map((c) => (
                      <button
                        key={c}
                        type="button"
                        className={`lm-swatch ${canvasBg === c ? 'active' : ''}`}
                        style={{ backgroundColor: c }}
                        title={c}
                        onClick={() => setCanvasBg(c)}
                      />
                    ))}
                  </div>
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Cor das relações (Linhas)</div>
                  <div className="lm-color-grid">
                    {LINE_SWATCHES.map((c) => (
                      <button
                        key={c}
                        type="button"
                        className={`lm-swatch ${edgeColor === c ? 'active' : ''}`}
                        style={{ backgroundColor: c }}
                        title={c}
                        onClick={() => setEdgeColor(c)}
                      />
                    ))}
                  </div>
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Modo das linhas</div>
                  <select
                    className="lm-select"
                    value={lineMode}
                    onChange={(e) => setLineMode(e.target.value as LineMode)}
                  >
                    <option value="curved">Curvas suaves (Bezier)</option>
                    <option value="orthogonal">Ortogonal (90°)</option>
                    <option value="straight">Retas diretas</option>
                  </select>

                  <label className="lm-toggle-row">
                    <input
                      type="checkbox"
                      checked={showDetailedRows}
                      onChange={(e) => setShowDetailedRows(e.target.checked)}
                    />
                    <span>Exibir commits e PCs nos cards</span>
                  </label>
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Regras de Segurança & Governança</div>
                  <div style={{ fontSize: 11.5, color: '#b4bccb', display: 'grid', gap: 6 }}>
                    <div>
                      • <strong>Pasta pessoal isolada:</strong> somente o dono altera a própria branch.
                    </div>
                    <div>
                      • <strong>Merge entre 2 pessoas:</strong> com aceite, cria branch conjunta (ex.:{' '}
                      <code>João + Luiz</code>).
                    </div>
                    <div>
                      • <strong>Proteção da main:</strong> sempre exige votação de pelo menos{' '}
                      <strong>{graph?.minMainVotes ?? 3} pessoas distintas</strong> (1 voto por conta Google).
                    </div>
                    <div>
                      • <strong>Sem perda de dados:</strong> ao mergear, sua pasta pessoal não é
                      desfeita — apenas sincronizada com a <code>main</code>.
                    </div>
                  </div>
                </div>
              </>
            )}

            {/* Modo 2: Detalhes da Branch selecionada */}
            {selectedBranchObj && (
              <>
                <div className="lm-inspector-section">
                  <div className="lm-section-title">Informações da Branch</div>
                  <div style={{ display: 'grid', gap: 5, fontSize: 12 }}>
                    <div>
                      <strong>Tipo:</strong> {branchKindLabel(selectedBranchObj)}
                    </div>
                    {selectedBranchObj.ownerName && (
                      <div>
                        <strong>Dono:</strong> {selectedBranchObj.ownerName} (
                        {selectedBranchObj.ownerEmail})
                      </div>
                    )}
                    {selectedBranchObj.memberNames && selectedBranchObj.memberNames.length > 1 && (
                      <div>
                        <strong>Participantes:</strong> {selectedBranchObj.memberNames.join(' + ')}
                      </div>
                    )}
                    {selectedBranchObj.personalPath && (
                      <div style={{ wordBreak: 'break-all', fontSize: 11, color: '#9ca3af' }}>
                        <strong>Pasta local:</strong> {selectedBranchObj.personalPath}
                      </div>
                    )}
                    {!canEditSelectedBranch && (
                      <div className="lm-banner-error" style={{ margin: 0 }}>
                        <Lock size={12} style={{ verticalAlign: 'middle', marginRight: 5 }} />
                        Somente o dono pode alterar esta branch pessoal. Você pode propor um merge com ela!
                      </div>
                    )}
                  </div>

                  {/* PCs conectados do dono */}
                  {selectedBranchObj.ownerEmail && (
                    <div style={{ marginTop: 6 }}>
                      <div className="lm-section-title" style={{ marginBottom: 4 }}>
                        PCs deste usuário
                      </div>
                      {(devicesByEmail[selectedBranchObj.ownerEmail.toLowerCase()] ?? []).length ===
                      0 ? (
                        <div style={{ fontSize: 11, color: '#8f98a8' }}>
                          Nenhum PC ativo reportado recentemente.
                        </div>
                      ) : (
                        (devicesByEmail[selectedBranchObj.ownerEmail.toLowerCase()] ?? []).map(
                          (dev) => (
                            <div
                              key={dev.deviceId}
                              style={{
                                display: 'flex',
                                alignItems: 'center',
                                justifyContent: 'space-between',
                                fontSize: 11.5,
                                padding: '4px 7px',
                                borderRadius: 5,
                                background: '#1a1d23',
                                marginBottom: 4,
                              }}
                            >
                              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                                <Monitor size={12} /> {dev.deviceName}
                              </span>
                              <span className="lm-nn lm-nn-online">{dev.status}</span>
                            </div>
                          ),
                        )
                      )}
                    </div>
                  )}
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Cor da Branch</div>
                  <div className="lm-color-grid">
                    {BRANCH_COLORS.map((c) => (
                      <button
                        key={c}
                        type="button"
                        className={`lm-swatch ${
                          defaultBranchHeaderColor(selectedBranchObj) === c ? 'active' : ''
                        }`}
                        style={{ backgroundColor: c }}
                        onClick={() =>
                          void runAction(async () => {
                            await client.updateBranchColor(
                              selectedFolderId,
                              selectedBranchObj.name,
                              c,
                            );
                          })
                        }
                      />
                    ))}
                  </div>
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Ações</div>
                  <div style={{ display: 'grid', gap: 7 }}>
                    {canEditSelectedBranch && (
                      <button
                        type="button"
                        className="lm-btn"
                        disabled={busy}
                        onClick={() =>
                          void runAction(async () => {
                            await client.checkoutBranch(selectedFolderId, selectedBranchObj.name);
                          }, `Branch ativa alterada para '${selectedBranchObj.name}'.`)
                        }
                      >
                        <GitBranch size={14} /> Usar esta branch (Checkout)
                      </button>
                    )}

                    {canEditSelectedBranch && (
                      <button
                        type="button"
                        className="lm-btn"
                        disabled={busy}
                        onClick={() => openCommitModalFor(selectedBranchObj.name)}
                      >
                        <GitCommitHorizontal size={14} /> Novo Commit nesta branch
                      </button>
                    )}

                    {selectedBranchObj.personalPath && (
                      <button
                        type="button"
                        className="lm-btn"
                        onClick={() =>
                          void window.driveSyncDesktop?.openPathInExplorer(
                            selectedBranchObj.personalPath!,
                          )
                        }
                      >
                        <FolderOpen size={14} /> Abrir pasta pessoal no PC
                      </button>
                    )}

                    {selectedBranchObj.name !== 'main' && canEditSelectedBranch && (
                      <button
                        type="button"
                        className="lm-btn lm-btn-primary"
                        disabled={busy}
                        onClick={() => openProposeMergeModal(selectedBranchObj.name, 'main')}
                      >
                        <GitPullRequest size={14} /> Propor Merge para main (≥3 votos)
                      </button>
                    )}

                    {selectedBranchObj.kind === 'personal' &&
                      !canEditSelectedBranch &&
                      myPersonalBranch && (
                        <button
                          type="button"
                          className="lm-btn lm-btn-primary"
                          disabled={busy}
                          onClick={() =>
                            openProposeMergeModal(myPersonalBranch.name, selectedBranchObj.name)
                          }
                        >
                          <Users size={14} /> Propor Merge ({myPersonalBranch.name} +{' '}
                          {selectedBranchObj.name})
                        </button>
                      )}
                  </div>
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">
                    Histórico de Commits ({(commitsByBranch[selectedBranchObj.name] ?? []).length})
                  </div>
                  <div className="lm-commit-list">
                    {(commitsByBranch[selectedBranchObj.name] ?? []).length === 0 ? (
                      <div style={{ fontSize: 11.5, color: '#8f98a8' }}>
                        Nenhum commit ainda nesta branch.
                      </div>
                    ) : (
                      (commitsByBranch[selectedBranchObj.name] ?? []).map((c) => (
                        <div key={c.id} className="lm-commit-item">
                          <div style={{ display: 'flex', justifyContent: 'space-between', gap: 6 }}>
                            <span className="lm-commit-hash">#{c.id}</span>
                            <span style={{ fontSize: 10.5, color: '#8f98a8' }}>
                              {formatShortTime(c.createdAt)}
                            </span>
                          </div>
                          <div style={{ fontSize: 12, fontWeight: 600 }}>{c.message}</div>
                          <div style={{ fontSize: 10.5, color: '#9ca3af' }}>
                            {c.authorName || c.authorEmail || 'Sistema'}
                            {c.deviceName ? ` • ${c.deviceName}` : ''}
                            {c.isProjectEdit && c.projectTag ? ` • Projeto (${c.projectTag})` : ''}
                          </div>
                          {c.changes.length > 0 && (
                            <div style={{ fontSize: 10.5, color: '#7dd3fc' }}>
                              {c.changes.length} arquivo(s):{' '}
                              {c.changes
                                .slice(0, 3)
                                .map((ch) => ch.relativePath)
                                .join(', ')}
                            </div>
                          )}
                        </div>
                      ))
                    )}
                  </div>
                </div>
              </>
            )}

            {/* Modo 3: Detalhes do Merge Request e Votação */}
            {selectedMRObj && (
              <>
                <div className="lm-inspector-section">
                  <div className="lm-section-title">Proposta de Merge</div>
                  <div style={{ fontWeight: 700, fontSize: 13 }}>{selectedMRObj.title}</div>
                  <div style={{ fontSize: 11.5, color: '#cbd5e1' }}>
                    <code>{selectedMRObj.sourceBranch}</code> +{' '}
                    <code>{selectedMRObj.targetBranch}</code> →{' '}
                    <strong style={{ color: '#a78bfa' }}>{selectedMRObj.resultBranchName}</strong>
                  </div>
                  <div style={{ fontSize: 11.5, color: '#9ca3af' }}>
                    Autor: {selectedMRObj.authorName} • Status:{' '}
                    <strong>{selectedMRObj.status.toUpperCase()}</strong>
                  </div>
                  {selectedMRObj.description && (
                    <div style={{ fontSize: 11.5, color: '#d1d5db' }}>
                      {selectedMRObj.description}
                    </div>
                  )}
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">Verificação de Conflitos</div>
                  {selectedMRObj.conflictFiles.length === 0 ? (
                    <div
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: 6,
                        fontSize: 12,
                        color: '#86efac',
                      }}
                    >
                      <CheckCircle2 size={14} /> Nenhum conflito detectado entre as pastas.
                    </div>
                  ) : (
                    <div style={{ display: 'grid', gap: 5 }}>
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 6,
                          fontSize: 12,
                          color: '#fde68a',
                        }}
                      >
                        <AlertTriangle size={14} /> {selectedMRObj.conflictFiles.length} arquivo(s)
                        com edição nos dois lados (preservados sem sobrescrever):
                      </div>
                      {selectedMRObj.conflictFiles.map((cf) => (
                        <code key={cf} style={{ fontSize: 11, color: '#fcd34d' }}>
                          • {cf}
                        </code>
                      ))}
                    </div>
                  )}
                </div>

                <div className="lm-inspector-section">
                  <div className="lm-section-title">
                    Votação ({selectedMRObj.approvalCount} / {selectedMRObj.requiredVotes}{' '}
                    obrigatórios)
                  </div>
                  <div className="lm-vote-bar">
                    <div
                      className="lm-vote-fill"
                      style={{
                        width: `${Math.min(
                          100,
                          Math.round(
                            (selectedMRObj.approvalCount / Math.max(1, selectedMRObj.requiredVotes)) *
                              100,
                          ),
                        )}%`,
                      }}
                    />
                  </div>
                  <div style={{ display: 'grid', gap: 5, marginTop: 4 }}>
                    {selectedMRObj.votes.map((v) => (
                      <div
                        key={v.voterEmail}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          fontSize: 11.5,
                          padding: '5px 8px',
                          borderRadius: 5,
                          background: '#1a1d23',
                        }}
                      >
                        <span>{v.voterName || v.voterEmail}</span>
                        <span
                          className={`lm-nn ${
                            v.decision === 'approve' ? 'lm-nn-online' : 'lm-nn-warn'
                          }`}
                        >
                          {v.decision === 'approve' ? 'APROVOU' : 'RECUSOU'}
                        </span>
                      </div>
                    ))}
                  </div>

                  {selectedMRObj.status !== 'merged' && (
                    <div style={{ display: 'grid', gap: 7, marginTop: 8 }}>
                      <button
                        type="button"
                        className="lm-btn lm-btn-success"
                        disabled={busy}
                        onClick={() =>
                          void runAction(async () => {
                            await client.voteMergeRequest(selectedFolderId, selectedMRObj.id, {
                              decision: 'approve',
                              autoExecute: true,
                            });
                          }, 'Voto de aprovação registrado!')
                        }
                      >
                        <ThumbsUp size={14} /> Aprovar (Votar a favor)
                      </button>

                      <button
                        type="button"
                        className="lm-btn lm-btn-danger"
                        disabled={busy}
                        onClick={() =>
                          void runAction(async () => {
                            await client.voteMergeRequest(selectedFolderId, selectedMRObj.id, {
                              decision: 'reject',
                              autoExecute: false,
                            });
                          }, 'Voto de recusa registrado.')
                        }
                      >
                        <ThumbsDown size={14} /> Recusar Merge
                      </button>

                      <button
                        type="button"
                        className="lm-btn lm-btn-primary"
                        disabled={busy || selectedMRObj.approvalCount < selectedMRObj.requiredVotes}
                        onClick={() =>
                          void runAction(async () => {
                            await client.executeMergeRequest(
                              selectedFolderId,
                              selectedMRObj.id,
                              'keep_both',
                            );
                          }, 'Merge concluído com sucesso! Pastas pessoais preservadas.')
                        }
                      >
                        <GitMerge size={14} /> Concluir Merge Agora
                      </button>
                    </div>
                  )}
                </div>
              </>
            )}
          </aside>
        )}
      </div>

      {/* Barra Inferior estilo Luna Modeler (MAIN DIAGRAM | OUTRA PASTA + Nova Branch) */}
      <div className="lm-bottom-bar">
        {folders.map((f) => (
          <button
            key={f.id}
            type="button"
            className={`lm-diagram-tab ${f.id === selectedFolderId ? 'active' : ''}`}
            onClick={() => {
              setSelectedFolderId(f.id);
              setSelectedNode(null);
            }}
          >
            <GitBranch size={12} />
            <span>{f.name}</span>
          </button>
        ))}

        <button
          type="button"
          className="lm-diagram-tab"
          style={{ marginLeft: 'auto', borderRight: 'none', borderLeft: '1px solid #2e323b' }}
          onClick={() => {
            setNewBranchName('');
            setNewBranchBase('main');
            setShowNewBranchModal(true);
          }}
        >
          <Plus size={12} /> Nova Branch
        </button>
      </div>

      {/* Modal: Nova Branch */}
      {showNewBranchModal && (
        <div className="lm-modal-backdrop" onClick={() => setShowNewBranchModal(false)}>
          <div className="lm-modal" onClick={(e) => e.stopPropagation()}>
            <h3>
              <GitBranch size={17} color="#a78bfa" /> Criar Nova Branch
            </h3>
            <div className="lm-field">
              <label>Nome da branch (ex.: feature/login ou rascunho)</label>
              <input
                className="lm-input"
                autoFocus
                placeholder="feature/minha-alteracao"
                value={newBranchName}
                onChange={(e) => setNewBranchName(e.target.value)}
              />
            </div>
            <div className="lm-field">
              <label>Criar a partir de</label>
              <select
                className="lm-select"
                value={newBranchBase}
                onChange={(e) => setNewBranchBase(e.target.value)}
              >
                {(graph?.branches ?? []).map((b) => (
                  <option key={b.name} value={b.name}>
                    {b.name}
                  </option>
                ))}
              </select>
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button
                type="button"
                className="lm-btn"
                onClick={() => setShowNewBranchModal(false)}
              >
                Cancelar
              </button>
              <button
                type="button"
                className="lm-btn lm-btn-primary"
                disabled={!newBranchName.trim() || busy}
                onClick={() => {
                  const name = newBranchName.trim();
                  setShowNewBranchModal(false);
                  void runAction(async () => {
                    await client.createBranch(selectedFolderId, name, newBranchBase);
                  }, `Branch '${name}' criada!`);
                }}
              >
                Criar Branch
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Modal: Novo Commit */}
      {showCommitModal && (
        <div className="lm-modal-backdrop" onClick={() => setShowCommitModal(false)}>
          <div className="lm-modal" onClick={(e) => e.stopPropagation()}>
            <h3>
              <GitCommitHorizontal size={17} color="#38bdf8" /> Registrar Commit
            </h3>
            <div className="lm-field">
              <label>Branch de destino</label>
              <select
                className="lm-select"
                value={commitTargetBranch}
                onChange={(e) => setCommitTargetBranch(e.target.value)}
              >
                {(graph?.branches ?? []).map((b) => (
                  <option key={b.name} value={b.name}>
                    {b.name} ({branchKindLabel(b)})
                  </option>
                ))}
              </select>
            </div>
            <div className="lm-field">
              <label>Mensagem do commit</label>
              <input
                className="lm-input"
                autoFocus
                placeholder="Ex.: Atualiza telas do projeto e corrige layout"
                value={commitMessage}
                onChange={(e) => setCommitMessage(e.target.value)}
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="lm-btn" onClick={() => setShowCommitModal(false)}>
                Cancelar
              </button>
              <button
                type="button"
                className="lm-btn lm-btn-primary"
                disabled={!commitMessage.trim() || busy}
                onClick={() => {
                  const msg = commitMessage.trim();
                  const br = commitTargetBranch;
                  setShowCommitModal(false);
                  void runAction(async () => {
                    await client.createCommit(selectedFolderId, msg, br);
                  }, `Commit salvo na branch '${br}'!`);
                }}
              >
                Salvar Commit
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Modal: Propor Merge (João + Luiz ou Subir para Main com >= 3 votos) */}
      {showMRModal && (
        <div className="lm-modal-backdrop" onClick={() => setShowMRModal(false)}>
          <div className="lm-modal" onClick={(e) => e.stopPropagation()}>
            <h3>
              <GitPullRequest size={17} color="#a78bfa" /> Propor Merge de Branches
            </h3>
            <div style={{ fontSize: 11.5, color: '#cbd5e1', lineHeight: 1.45 }}>
              • Merge com outra pessoa: se ela aceitar, cria automaticamente a branch conjunta (ex.:{' '}
              <strong>João + Luiz</strong>).
              <br />• Merge para <strong>main</strong>: exige aprovação de pelo menos{' '}
              <strong>{graph?.minMainVotes ?? 3} pessoas distintas</strong>. Sua pasta pessoal nunca
              é desfeita!
            </div>
            <div className="lm-field">
              <label>Sua branch (origem)</label>
              <select
                className="lm-select"
                value={mrSourceBranch}
                onChange={(e) => setMrSourceBranch(e.target.value)}
              >
                {(graph?.branches ?? []).map((b) => (
                  <option key={b.name} value={b.name}>
                    {b.name} ({branchKindLabel(b)})
                  </option>
                ))}
              </select>
            </div>
            <div className="lm-field">
              <label>Mesclar com (destino)</label>
              <select
                className="lm-select"
                value={mrTargetBranch}
                onChange={(e) => setMrTargetBranch(e.target.value)}
              >
                {(graph?.branches ?? [])
                  .filter((b) => b.name !== mrSourceBranch)
                  .map((b) => (
                    <option key={b.name} value={b.name}>
                      {b.name} ({branchKindLabel(b)})
                    </option>
                  ))}
              </select>
            </div>
            <div className="lm-field">
              <label>Título da proposta (opcional)</label>
              <input
                className="lm-input"
                placeholder="Gerado automaticamente se deixar vazio"
                value={mrTitle}
                onChange={(e) => setMrTitle(e.target.value)}
              />
            </div>
            <div className="lm-field">
              <label>Observações (opcional)</label>
              <input
                className="lm-input"
                placeholder="Descreva o que foi alterado..."
                value={mrDescription}
                onChange={(e) => setMrDescription(e.target.value)}
              />
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="lm-btn" onClick={() => setShowMRModal(false)}>
                Cancelar
              </button>
              <button
                type="button"
                className="lm-btn lm-btn-primary"
                disabled={!mrSourceBranch || !mrTargetBranch || mrSourceBranch === mrTargetBranch || busy}
                onClick={() => {
                  const payload = {
                    sourceBranch: mrSourceBranch,
                    targetBranch: mrTargetBranch,
                    title: mrTitle.trim() || undefined,
                    description: mrDescription.trim() || undefined,
                  };
                  setShowMRModal(false);
                  void runAction(async () => {
                    const created = await client.createMergeRequest(selectedFolderId, payload);
                    setSelectedNode({ kind: 'mr', id: created.id });
                  }, 'Proposta de merge criada e sincronizada!');
                }}
              >
                Abrir Proposta
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
