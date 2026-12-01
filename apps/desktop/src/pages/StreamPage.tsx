import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  ArchiveRestore,
  BookOpen,
  Check,
  Cloud,
  Copy,
  Disc,
  Download,
  ExternalLink,
  Film,
  FolderOpen,
  Gamepad2,
  HardDrive,
  History,
  Link2,
  Music,
  Play,
  Plus,
  QrCode,
  Radio,
  RefreshCw,
  Search,
  Shield,
  Square,
  Terminal,
  Trash2,
  Usb,
  UserCheck,
  Users,
  Zap,
} from 'lucide-react';
import type {
  DaemonSnapshot,
  FreeGameItem,
  GamerInitInput,
  GamerLibraryFile,
  GamerOverview,
  OfficialEmulatorItem,
  PlayerProfile,
  SaveSnapshot,
  UsbKitRequest,
  UsbKitResult,
} from '@drivesync/shared';
import { formatBytes, LARGE_LIBRARY_MAX_UPLOAD_BYTES } from '@drivesync/shared';
import type {
  DaemonClient,
  EmulatorInfo,
  StreamFileItem,
  StreamShareLink,
  StreamStatus,
} from '../api/daemonClient';

interface StreamPageProps {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  onRefreshSnapshot: () => Promise<void>;
  mode?: 'games' | 'stream';
  isIFCloud?: boolean;
}

function polishDisplayTitle(raw: string): string {
  const cleaned = raw
    .replace(/[-_]+/g, ' ')
    .replace(/\s*\((?:USA|EUR|Europe|Japan|JPN|World|Brazil|BR|Rev\s*\d+|v\d+(?:\.\d+)*|En(?:,[A-Za-z]{2})+)\)\s*/gi, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  if (cleaned.toLowerCase() === 'demons souls') {
    return "Demon's Souls";
  }
  return cleaned;
}

function cleanGameTitle(name: string, relPath = ''): string {
  const lower = name.toLowerCase();
  if (relPath) {
    const parts = relPath.replace(/\\/g, '/').split('/').filter(Boolean);
    const lowParts = parts.map((p) => p.toLowerCase());
    if (lower === 'eboot.bin' || lowParts.includes('ps3_game')) {
      const ps3GameIdx = lowParts.indexOf('ps3_game');
      if (ps3GameIdx > 0 && !['ps3', 'biblioteca'].includes(lowParts[ps3GameIdx - 1])) {
        return polishDisplayTitle(parts[ps3GameIdx - 1]);
      }
      const ps3Idx = lowParts.indexOf('ps3');
      if (ps3Idx >= 0 && ps3Idx + 1 < parts.length - 1) {
        return polishDisplayTitle(parts[ps3Idx + 1]);
      }
    }
    if (lower.endsWith('.exe')) {
      const pcIdx = lowParts.findIndex((p) => p === 'pc' || p === 'windows');
      if (pcIdx >= 0 && pcIdx + 1 < parts.length - 1) {
        return polishDisplayTitle(parts[pcIdx + 1]);
      }
      if (
        parts.length >= 2 &&
        !['pc', 'windows', 'biblioteca', 'gamedata', 'bin', 'binaries', 'win64', 'win32'].includes(
          lowParts[parts.length - 2],
        )
      ) {
        return polishDisplayTitle(parts[parts.length - 2]);
      }
    }
  }
  const stem = name.replace(/\.[^.]+$/, '').replace(/[-_]homebrew$/i, '');
  return polishDisplayTitle(stem) || name;
}

function posterPalette(platform: string): { bg: string; accent: string; tag: string } {
  const low = (platform || '').toLowerCase();
  if (low.includes('pc')) return { bg: '#0F172A', accent: '#0284C7', tag: 'PC' };
  if (low.includes('doom')) return { bg: '#450A0A', accent: '#DC2626', tag: 'DOOM' };
  if (low.includes('switch')) return { bg: '#4C0519', accent: '#E11D48', tag: 'SWITCH' };
  if (low.includes('3ds')) return { bg: '#1E1B4B', accent: '#6366F1', tag: '3DS' };
  if (low.includes('nds')) return { bg: '#0C4A6E', accent: '#0EA5E9', tag: 'NDS' };
  if (low.includes('game boy')) return { bg: '#1E1B4B', accent: '#818CF8', tag: 'GBA' };
  if (low.includes('playstation 3')) return { bg: '#0F172A', accent: '#3B82F6', tag: 'PS3' };
  if (low.includes('playstation 2')) return { bg: '#172554', accent: '#2563EB', tag: 'PS2' };
  if (low.includes('playstation 1')) return { bg: '#1E293B', accent: '#60A5FA', tag: 'PS1' };
  if (low.includes('psp')) return { bg: '#111827', accent: '#64748B', tag: 'PSP' };
  if (low.includes('gamecube')) return { bg: '#2E1065', accent: '#9333EA', tag: 'GC/WII' };
  return { bg: '#1E293B', accent: '#3B82F6', tag: 'JOGO' };
}

type StreamSectionTab = 'streaming' | 'gamer';
type CategoryFilter = 'all' | 'game_iso' | 'video' | 'audio';
type CatalogFilter = 'all' | 'games' | 'emulators';

const PROFILE_COLOR_PRESETS = [
  { hex: '#2563EB', label: 'Azul cobalto' },
  { hex: '#15803D', label: 'Verde esmeralda' },
  { hex: '#7C3AED', label: 'Violeta' },
  { hex: '#D97706', label: 'Âmbar' },
  { hex: '#DC2626', label: 'Vermelho' },
  { hex: '#0891B2', label: 'Ciano' },
];

function categoryLabel(cat: string): string {
  switch (cat) {
    case 'game_iso':
      return 'Jogo / ISO';
    case 'video':
      return 'Vídeo';
    case 'audio':
      return 'Áudio';
    case 'archive':
      return 'Arquivo';
    default:
      return 'Outro';
  }
}

function buildQrDataUri(svg: string): string {
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
}

function formatDateBr(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('pt-BR');
}

function openExternalLink(url: string): void {
  if (!url) return;
  if (window.driveSyncDesktop?.openExternalUrl) {
    void window.driveSyncDesktop.openExternalUrl(url);
    return;
  }
  window.open(url, '_blank', 'noopener,noreferrer');
}

export const StreamPage: React.FC<StreamPageProps> = ({
  client,
  snapshot,
  onRefreshSnapshot,
  mode = 'games',
  isIFCloud = false,
}) => {
  const isGamesMode = mode === 'games';
  const [activeTab, setActiveTab] = useState<StreamSectionTab>('streaming');

  const [status, setStatus] = useState<StreamStatus | null>(null);
  const [files, setFiles] = useState<StreamFileItem[]>([]);
  const [emulators, setEmulators] = useState<EmulatorInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [port, setPort] = useState<number>(snapshot.settings.streamPort || 47832);
  const [bindLan, setBindLan] = useState<boolean>(Boolean(snapshot.settings.streamBindLan));
  const [pin, setPin] = useState<string>(snapshot.settings.streamPin || '');
  const [cacheMaxMb, setCacheMaxMb] = useState<number>(snapshot.settings.streamCacheMaxMb || 256);

  const [category, setCategory] = useState<CategoryFilter>(isGamesMode ? 'game_iso' : 'all');
  const [platformFilter, setPlatformFilter] = useState<string>('all');
  const [folderFilter, setFolderFilter] = useState<string>('');
  const [librarySearch, setLibrarySearch] = useState<string>('');
  const [selectedEmulatorId, setSelectedEmulatorId] = useState<string>('');
  const [shareLink, setShareLink] = useState<StreamShareLink | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  // Estado do Modo Gamer Live, Perfis, Snapshots, Kit Pendrive e Catálogo Livre
  const [gamerOverview, setGamerOverview] = useState<GamerOverview | null>(null);
  const [gamerLoading, setGamerLoading] = useState(false);
  const [gamerBusy, setGamerBusy] = useState(false);

  const [initBasePath, setInitBasePath] = useState('');
  const [initPlayerName, setInitPlayerName] = useState('');
  const [initRegisterFolder, setInitRegisterFolder] = useState(true);

  const [newProfileName, setNewProfileName] = useState('');
  const [newProfileColor, setNewProfileColor] = useState(PROFILE_COLOR_PRESETS[0].hex);

  const [snapshotPlayerId, setSnapshotPlayerId] = useState('');
  const [snapshots, setSnapshots] = useState<SaveSnapshot[]>([]);
  const [snapshotLabel, setSnapshotLabel] = useState('');

  const [usbTargetDir, setUsbTargetDir] = useState('');
  const [usbShareInput, setUsbShareInput] = useState('');
  const [usbIncludeSeed, setUsbIncludeSeed] = useState(true);
  const [usbIncludeSaves, setUsbIncludeSaves] = useState(true);
  const [usbResult, setUsbResult] = useState<UsbKitResult | null>(null);

  const [catalogSearch, setCatalogSearch] = useState('');
  const [catalogFilter, setCatalogFilter] = useState<CatalogFilter>('all');

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [st, list, emus] = await Promise.all([
        client.getStreamStatus(),
        client.listStreamFiles({
          folderId: folderFilter || undefined,
          category: category === 'all' ? undefined : category,
        }),
        client.listStreamEmulators(),
      ]);
      setStatus(st);
      setFiles(Array.isArray(list) ? list : []);
      const emuList = Array.isArray(emus) ? emus : [];
      setEmulators(emuList);
      if (st.port > 0) setPort(st.port);
      setBindLan(st.bindLan);
      if (st.cacheMaxBytes > 0) {
        setCacheMaxMb(Math.max(16, Math.round(st.cacheMaxBytes / (1024 * 1024))));
      }
      setSelectedEmulatorId((prev) => {
        if (prev) return prev;
        const firstInstalled = emuList.find(
          (e) => e.installed && (e.category === 'emulator' || e.category === 'player'),
        );
        return firstInstalled?.id ?? emuList[0]?.id ?? '';
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, [client, folderFilter, category]);

  const loadGamerSnapshots = useCallback(
    async (playerId?: string) => {
      if (typeof client.listGamerSaveSnapshots !== 'function') return;
      try {
        const list = await client.listGamerSaveSnapshots(playerId || undefined);
        setSnapshots(Array.isArray(list) ? list : []);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      }
    },
    [client],
  );

  const loadGamerOverview = useCallback(
    async (preferredPlayerId?: string) => {
      if (typeof client.getGamerOverview !== 'function') return;
      setGamerLoading(true);
      setError(null);
      try {
        const ov = await client.getGamerOverview();
        setGamerOverview(ov);
        const profiles = Array.isArray(ov.profiles) ? ov.profiles : [];
        const resolvedPlayerId =
          preferredPlayerId ||
          (snapshotPlayerId && profiles.some((p) => p.id === snapshotPlayerId)
            ? snapshotPlayerId
            : '') ||
          ov.activePlayerId ||
          profiles[0]?.id ||
          '';
        setSnapshotPlayerId(resolvedPlayerId);
        if (resolvedPlayerId) {
          await loadGamerSnapshots(resolvedPlayerId);
        } else {
          setSnapshots([]);
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setGamerLoading(false);
      }
    },
    [client, loadGamerSnapshots, snapshotPlayerId],
  );

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useEffect(() => {
    if (activeTab === 'gamer' && !gamerOverview) {
      void loadGamerOverview();
    }
  }, [activeTab, gamerOverview, loadGamerOverview]);

  const handleCopy = async (key: string, value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedKey(key);
      setTimeout(() => setCopiedKey((cur) => (cur === key ? null : cur)), 2000);
    } catch {
      setError('Não foi possível copiar para a área de transferência.');
    }
  };

  const handleStart = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const st = await client.startStream({
        port,
        bindLan,
        pin: pin.trim(),
        cacheMaxMb,
      });
      setStatus(st);
      setNotice(
        `Servidor de streaming ativo na porta ${st.port}${st.bindLan ? ' (exposto na LAN)' : ' (somente local)'}.`,
      );
      await Promise.all([loadAll(), onRefreshSnapshot()]);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleStop = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const st = await client.stopStream();
      setStatus(st);
      setShareLink(null);
      setNotice('Servidor de streaming encerrado.');
      await onRefreshSnapshot();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleClearCache = async () => {
    setBusy(true);
    setError(null);
    try {
      const st = await client.clearStreamCache();
      setStatus(st);
      setNotice('Cache LRU de blocos limpo.');
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handlePrefetch = async (item: StreamFileItem) => {
    const fileId = item.remoteFileId || `${item.folderId}/${item.relativePath}`;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await client.prefetchStreamFile(fileId, item.sizeBytes);
      setNotice(
        `Cabeçalho pré-aquecido para "${item.name}": ${res.blocksLoaded} bloco(s) (${formatBytes(res.bytesLoaded)}).`,
      );
      const st = await client.getStreamStatus();
      setStatus(st);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleShareLan = async (item: StreamFileItem) => {
    setBusy(true);
    setError(null);
    try {
      const link = await client.createStreamShareLink({
        folderId: item.folderId,
        relativePath: item.relativePath,
        ttlMinutes: 60,
      });
      setShareLink(link);
      setNotice(`Link temporário gerado para "${item.name}" (expira em 60 min).`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleLaunch = async (item: StreamFileItem) => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      if (typeof client.playStreamItem === 'function') {
        const res = await client.playStreamItem({
          folderId: item.folderId,
          relativePath: item.relativePath,
        });
        setNotice(res.message || `"${item.name}" aberto com sucesso.`);
        const st = await client.getStreamStatus();
        setStatus(st);
        return;
      }
      const emu = emulators.find((e) => e.id === selectedEmulatorId);
      if (!emu) {
        setError('Nenhum emulador ou player compatível foi detectado neste PC.');
        return;
      }
      const target =
        emu.category === 'player'
          ? item.streamUrl || item.localPath || ''
          : item.localPath || item.streamUrl || '';
      if (!target) {
        setError('Arquivo não disponível localmente nem via URL de streaming.');
        return;
      }
      await client.launchStreamEmulator(emu.id, target);
      setNotice(`${emu.name} iniciado com "${item.name}".`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleMakeCloudOnly = async (item: StreamFileItem) => {
    if (typeof client.setStreamFileCloudOnly !== 'function') return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await client.setStreamFileCloudOnly(item.folderId, item.relativePath);
      setNotice(
        `"${item.name}" agora está 100% na nuvem (${formatBytes(res.freedBytes)} liberados no PC). Clique em Jogar para rodar direto do Google Drive.`,
      );
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const syncedLocalFiles = useMemo(
    () => files.filter((item) => item.localAvailable && item.cloudAvailable),
    [files],
  );

  const handleMakeAllCloudOnly = async () => {
    if (typeof client.setStreamFileCloudOnly !== 'function' || syncedLocalFiles.length === 0) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      let okCount = 0;
      let freed = 0;
      for (const item of syncedLocalFiles) {
        const res = await client.setStreamFileCloudOnly(item.folderId, item.relativePath);
        okCount += 1;
        freed += res.freedBytes || 0;
      }
      setNotice(
        `${okCount} item(ns) agora estão 100% na nuvem (${formatBytes(freed)} liberados no PC). Clique em qualquer jogo para rodar direto do Drive.`,
      );
      await loadAll();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const handleSharePublicLibrary = async () => {
    const gameFolder =
      snapshot.folders.find(
        (f) => f.name.toLowerCase().includes('jogo') || Boolean(f.allowLargeFiles),
      ) ?? snapshot.folders[0];
    if (!gameFolder) {
      setError('Conecte primeiro uma pasta de jogos na aba Pastas.');
      return;
    }
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await client.shareFolder(gameFolder.id, { accessType: 'anyone', role: 'reader' });
      const code = gameFolder.shareCode || '';
      if (code && navigator.clipboard) {
        await navigator.clipboard.writeText(code).catch(() => {});
      }
      setNotice(
        `"${gameFolder.name}" agora está disponível (leitura) para qualquer pessoa que logar no DriveSync!${code ? ` Código copiado: ${code}` : ''}`,
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  // --- Ações Gamer Live ---

  const handlePickGamerBasePath = async () => {
    if (!window.driveSyncDesktop?.selectLocalFolder) return;
    const chosen = await window.driveSyncDesktop.selectLocalFolder();
    if (chosen) setInitBasePath(chosen);
  };

  const handlePickUsbTargetDir = async () => {
    if (!window.driveSyncDesktop?.selectLocalFolder) return;
    const chosen = await window.driveSyncDesktop.selectLocalFolder();
    if (chosen) setUsbTargetDir(chosen);
  };

  const handleInitGamerLibrary = async (e: React.FormEvent) => {
    e.preventDefault();
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      const payload: GamerInitInput = {
        registerFolder: initRegisterFolder,
        maxFileBytes: initRegisterFolder ? LARGE_LIBRARY_MAX_UPLOAD_BYTES : undefined,
      };
      if (initBasePath.trim()) payload.basePath = initBasePath.trim();
      if (initPlayerName.trim()) payload.playerName = initPlayerName.trim();

      const ov = await client.initGamerLibrary(payload);
      setGamerOverview(ov);
      const nextPlayerId = ov.activePlayerId || ov.profiles?.[0]?.id || '';
      setSnapshotPlayerId(nextPlayerId);
      if (nextPlayerId) {
        await loadGamerSnapshots(nextPlayerId);
      }
      setNotice(
        `Biblioteca Jogos pronta em "${ov.libraryPath}"${
          ov.allowLargeFiles ? ' com limite expandido de até 32 GB por arquivo.' : '.'
        }`,
      );
      if (initRegisterFolder) {
        await onRefreshSnapshot();
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const handleCreateProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = newProfileName.trim();
    if (!trimmed) {
      setError('Informe o nome do jogador para criar o perfil.');
      return;
    }
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      const created = await client.createGamerProfile(trimmed, newProfileColor);
      setNewProfileName('');
      setNotice(
        `Perfil "${created.name}" criado com pasta de saves isolada em Saves/${created.slug}/.`,
      );
      await loadGamerOverview(snapshotPlayerId || created.id);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const handleActivateProfile = async (profile: PlayerProfile) => {
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await client.activateGamerProfile(profile.id);
      setSnapshotPlayerId(res.activePlayerId);
      setNotice(
        `Perfil "${res.profile.name}" ativado. Os saves serão gravados exclusivamente em Saves/${res.profile.slug}/.`,
      );
      await loadGamerOverview(res.activePlayerId);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const handleDeleteProfile = async (profile: PlayerProfile) => {
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      await client.deleteGamerProfile(profile.id, false);
      setNotice(
        `Perfil "${profile.name}" removido da lista. Os arquivos em Saves/${profile.slug}/ foram preservados no disco.`,
      );
      await loadGamerOverview(snapshotPlayerId === profile.id ? '' : snapshotPlayerId);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const handleChangeSnapshotPlayer = async (playerId: string) => {
    setSnapshotPlayerId(playerId);
    await loadGamerSnapshots(playerId);
  };

  const handleCreateSnapshot = async (e: React.FormEvent) => {
    e.preventDefault();
    const targetPlayerId =
      snapshotPlayerId || gamerOverview?.activePlayerId || gamerOverview?.profiles?.[0]?.id || '';
    if (!targetPlayerId) {
      setError('Crie ou selecione um perfil de jogador antes de gerar um snapshot.');
      return;
    }
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      const created = await client.createGamerSaveSnapshot(
        targetPlayerId,
        snapshotLabel.trim() || undefined,
      );
      setSnapshotLabel('');
      setNotice(
        `Snapshot "${created.label || created.id}" salvo (${created.fileCount} arquivo(s), ${formatBytes(created.totalBytes)}).`,
      );
      await loadGamerSnapshots(targetPlayerId);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const handleRestoreSnapshot = async (snap: SaveSnapshot) => {
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      const res = await client.restoreGamerSaveSnapshot(snap.playerId, snap.id);
      setNotice(
        `Snapshot restaurado (${res.restoredFiles} arquivo(s)). Backup automático pre-restore criado: ${res.backupSnapshotId}.`,
      );
      await loadGamerOverview(snap.playerId);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const handleBuildUsbKit = async (e: React.FormEvent) => {
    e.preventDefault();
    const targetDir = usbTargetDir.trim();
    if (!targetDir) {
      setError('Informe ou selecione a pasta de destino do pendrive.');
      return;
    }
    setGamerBusy(true);
    setError(null);
    setNotice(null);
    try {
      const shareTrimmed = usbShareInput.trim();
      const isLink = /^https?:\/\//i.test(shareTrimmed) || shareTrimmed.includes('drive.google.com');
      const req: UsbKitRequest = {
        targetDir,
        includeSeed: usbIncludeSeed,
        includeSaves: usbIncludeSaves,
      };
      if (shareTrimmed) {
        if (isLink) {
          req.driveLink = shareTrimmed;
        } else {
          req.shareCode = shareTrimmed;
        }
      }
      const res = await client.buildGamerUsbKit(req);
      setUsbResult(res);
      setNotice(
        `Kit Pendrive Portátil gerado em "${res.kitPath}" (${res.scriptsCreated.length} script(s), ${res.seedFilesCopied} arquivo(s) de seed).`,
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setGamerBusy(false);
    }
  };

  const cacheHitRate = useMemo(() => {
    if (!status) return 0;
    const total = status.cacheHits + status.cacheMisses;
    if (total === 0) return 0;
    return Math.round((status.cacheHits / total) * 100);
  }, [status]);

  const availablePlatforms = useMemo(
    () =>
      Array.from(
        new Set(files.map((item) => item.platformLabel || categoryLabel(item.category))),
      ).sort(),
    [files],
  );

  const filteredFiles = useMemo(() => {
    const q = librarySearch.trim().toLowerCase();
    return files.filter((item) => {
      const plat = item.platformLabel || categoryLabel(item.category);
      if (isGamesMode && platformFilter !== 'all' && plat !== platformFilter) {
        return false;
      }
      if (!q) return true;
      const title = cleanGameTitle(item.name, item.relativePath).toLowerCase();
      return (
        title.includes(q) ||
        item.name.toLowerCase().includes(q) ||
        plat.toLowerCase().includes(q) ||
        item.folderName.toLowerCase().includes(q) ||
        (item.recommendedEmulator ?? '').toLowerCase().includes(q)
      );
    });
  }, [files, librarySearch, isGamesMode, platformFilter]);

  const runnableEmulators = useMemo(
    () => emulators.filter((e) => e.category === 'emulator' || e.category === 'player'),
    [emulators],
  );

  const mountEntries = useMemo(() => {
    const cmds = status?.mountCommands ?? {};
    return [
      { key: 'linux_gio', label: 'Linux (GIO / Gerenciador de arquivos)', value: cmds.linux_gio },
      { key: 'linux_rclone', label: 'Linux (Rclone disco virtual VFS)', value: cmds.linux_rclone },
      { key: 'windows_webdav', label: 'Windows (Unidade Z: via WebDAV)', value: cmds.windows_webdav },
      { key: 'macos_finder', label: 'macOS (Finder Cmd+K)', value: cmds.macos_finder },
    ].filter((e) => Boolean(e.value));
  }, [status]);

  const gamerProfiles: PlayerProfile[] = useMemo(
    () => (Array.isArray(gamerOverview?.profiles) ? gamerOverview.profiles : []),
    [gamerOverview],
  );

  const gamerLibraryFiles: GamerLibraryFile[] = useMemo(
    () => (Array.isArray(gamerOverview?.libraryFiles) ? gamerOverview.libraryFiles : []),
    [gamerOverview],
  );

  const filteredFreeGames: FreeGameItem[] = useMemo(() => {
    const items = Array.isArray(gamerOverview?.freeGames) ? gamerOverview.freeGames : [];
    const q = catalogSearch.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (g) =>
        g.name.toLowerCase().includes(q) ||
        g.genre.toLowerCase().includes(q) ||
        g.license.toLowerCase().includes(q) ||
        g.description.toLowerCase().includes(q) ||
        g.platforms.some((p) => p.toLowerCase().includes(q)),
    );
  }, [gamerOverview, catalogSearch]);

  const filteredOfficialEmulators: OfficialEmulatorItem[] = useMemo(() => {
    const items = Array.isArray(gamerOverview?.officialEmulators)
      ? gamerOverview.officialEmulators
      : [];
    const q = catalogSearch.trim().toLowerCase();
    if (!q) return items;
    return items.filter(
      (e) =>
        e.name.toLowerCase().includes(q) ||
        e.systems.toLowerCase().includes(q) ||
        e.license.toLowerCase().includes(q) ||
        e.description.toLowerCase().includes(q) ||
        (e.portableTip ?? '').toLowerCase().includes(q) ||
        e.platforms.some((p) => p.toLowerCase().includes(q)),
    );
  }, [gamerOverview, catalogSearch]);

  const effectiveLimitLabel = useMemo(() => {
    if (!gamerOverview) return '4 GB';
    if (
      gamerOverview.allowLargeFiles ||
      gamerOverview.maxFileBytes >= LARGE_LIBRARY_MAX_UPLOAD_BYTES
    ) {
      return '32 GB';
    }
    return '4 GB';
  }, [gamerOverview]);

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">
            {isGamesMode ? 'Jogos' : 'Streaming de Rede & Mídia'}
          </h1>
          <p className="page-subtitle">
            {isGamesMode
              ? 'Clique em qualquer capa para jogar na hora — direto da nuvem ou do computador.'
              : 'Transmita vídeos, áudio e pastas pela rede via HTTP Byte-Range 206, WebDAV e QR Code.'}
          </p>
        </div>
        <div className="row-inline">
          {isGamesMode && !isIFCloud && (
            <button
              type="button"
              className="btn btn-sm"
              disabled={busy}
              title="Libera a pasta de jogos para qualquer pessoa que logar no DriveSync (somente leitura)"
              onClick={() => void handleSharePublicLibrary()}
            >
              <Link2 size={14} /> Compartilhar biblioteca
            </button>
          )}
          {!isIFCloud && (
            <span className={`badge ${status?.running ? 'badge-ok' : 'badge-muted'}`}>
              <Radio size={13} />
              {status?.running ? `Ativo :${status.port}` : 'Servidor parado'}
            </span>
          )}
          <button
            type="button"
            className="btn btn-sm"
            disabled={loading || busy || gamerLoading || gamerBusy}
            onClick={() => {
              if (activeTab === 'gamer') {
                void loadGamerOverview();
              } else {
                void loadAll();
              }
            }}
          >
            <RefreshCw size={14} /> Atualizar
          </button>
        </div>
      </div>

      {/* Sub-abas principais */}
      <div
        className="subtabs"
        role="tablist"
        aria-label="Seções de Streaming de Rede e Modo Gamer Live"
      >
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'streaming'}
          className={`subtab-btn ${activeTab === 'streaming' ? 'active' : ''}`}
          onClick={() => setActiveTab('streaming')}
        >
          <Radio size={15} /> {isIFCloud ? 'Biblioteca de Jogos' : 'Streaming & Emuladores'}
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'gamer'}
          className={`subtab-btn ${activeTab === 'gamer' ? 'active' : ''}`}
          onClick={() => setActiveTab('gamer')}
        >
          <Gamepad2 size={15} /> Gamer Live, Saves & Pendrive
        </button>
      </div>

      {error && <div className="alert-banner alert-error">{error}</div>}
      {notice && <div className="alert-banner alert-ok">{notice}</div>}

      {activeTab === 'streaming' ? (
        <>
          {/* 1. Biblioteca de Jogos em 1 clique — direto no topo, sem configuração manual */}
          <div className="card">
            <div className="page-header" style={{ marginBottom: 12 }}>
              <div>
                <h2 className="section-heading tabular-nums">
                  Biblioteca de Jogos ({files.length})
                </h2>
                <p className="page-subtitle">
                  Clique em qualquer jogo para abrir direto — inclusive 100% na nuvem, sem precisar
                  configurar nada.
                </p>
              </div>
              <div className="row-wrap">
                <input
                  type="search"
                  aria-label="Buscar jogo ou console"
                  className="input"
                  style={{ width: 'auto', minWidth: 190 }}
                  placeholder="Buscar jogo ou console..."
                  value={librarySearch}
                  onChange={(e) => setLibrarySearch(e.target.value)}
                />
                <select
                  aria-label="Filtrar por pasta"
                  className="select"
                  style={{ width: 'auto', minWidth: 170 }}
                  value={folderFilter}
                  onChange={(e) => setFolderFilter(e.target.value)}
                >
                  <option value="">Todas as pastas</option>
                  {snapshot.folders.map((f) => (
                    <option key={f.id} value={f.id}>
                      {f.name}
                    </option>
                  ))}
                </select>
                {syncedLocalFiles.length >= 2 && (
                  <button
                    type="button"
                    className="btn btn-sm"
                    disabled={busy}
                    title="Remove as cópias locais de todos os itens já sincronizados e deixa tudo rodando 100% da nuvem"
                    onClick={() => void handleMakeAllCloudOnly()}
                  >
                    <Cloud size={14} /> Todos 100% Nuvem ({syncedLocalFiles.length})
                  </button>
                )}
              </div>
            </div>

            <div className="subtabs" role="tablist" aria-label="Filtro de categoria de streaming">
              {(
                [
                  { id: 'game_iso', label: 'Jogos', icon: <Gamepad2 size={14} /> },
                  { id: 'video', label: 'Vídeos', icon: <Film size={14} /> },
                  { id: 'audio', label: 'Áudio', icon: <Music size={14} /> },
                  { id: 'all', label: 'Tudo', icon: <Radio size={14} /> },
                ] as Array<{ id: CategoryFilter; label: string; icon: React.ReactNode }>
              ).map((item) => (
                <button
                  key={item.id}
                  type="button"
                  role="tab"
                  aria-selected={category === item.id}
                  className={`subtab-btn ${category === item.id ? 'active' : ''}`}
                  onClick={() => setCategory(item.id)}
                >
                  {item.icon} {item.label}
                </button>
              ))}
            </div>

            {shareLink && (
              <div className="qr-panel">
                {shareLink.qrSvg && (
                  <div className="qr-frame">
                    <img
                      src={buildQrDataUri(shareLink.qrSvg)}
                      alt={`QR Code de compartilhamento para ${shareLink.fileName}`}
                      className="qr-image"
                    />
                  </div>
                )}
                <div style={{ flex: 1, minWidth: 220 }}>
                  <div className="row-inline" style={{ marginBottom: 6 }}>
                    <QrCode size={16} color="var(--primary)" />
                    <strong>Link LAN pronto: {shareLink.fileName}</strong>
                  </div>
                  <div style={{ fontSize: 12.5, color: 'var(--text-muted)', marginBottom: 8 }}>
                    Escaneie no celular, Steam Deck ou TV na mesma rede. Expira em:{' '}
                    <span className="tabular-nums">
                      {new Date(shareLink.expiresAt).toLocaleString('pt-BR')}
                    </span>
                  </div>
                  <div className="command-row" style={{ marginBottom: 8 }}>
                    <code className="command-code">{shareLink.lanUrl || shareLink.url}</code>
                    <button
                      type="button"
                      className="btn btn-sm"
                      onClick={() => void handleCopy('shareLink', shareLink.lanUrl || shareLink.url)}
                    >
                      {copiedKey === 'shareLink' ? <Check size={13} /> : <Copy size={13} />}
                      {copiedKey === 'shareLink' ? 'Copiado' : 'Copiar link'}
                    </button>
                  </div>
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => setShareLink(null)}
                  >
                    Ocultar QR Code
                  </button>
                </div>
              </div>
            )}

            {loading ? (
              <div className="empty-state">Carregando biblioteca...</div>
            ) : filteredFiles.length === 0 ? (
              <div className="empty-state">
                Nenhum jogo encontrado neste filtro. Adicione jogos em uma pasta sincronizada ou
                limpe a busca acima.
              </div>
            ) : isGamesMode && category === 'game_iso' ? (
              <>
                {availablePlatforms.length > 1 && (
                  <div className="row-wrap" style={{ gap: 6, marginBottom: 14 }}>
                    <button
                      type="button"
                      className={`btn btn-sm ${platformFilter === 'all' ? 'btn-primary' : ''}`}
                      onClick={() => setPlatformFilter('all')}
                    >
                      Todos ({files.length})
                    </button>
                    {availablePlatforms.map((plat) => (
                      <button
                        key={plat}
                        type="button"
                        className={`btn btn-sm ${platformFilter === plat ? 'btn-primary' : ''}`}
                        onClick={() => setPlatformFilter(plat)}
                      >
                        {plat}
                      </button>
                    ))}
                  </div>
                )}
                <div
                  style={{
                    display: 'grid',
                    gridTemplateColumns: 'repeat(auto-fill, minmax(168px, 1fr))',
                    gap: 16,
                  }}
                >
                  {filteredFiles.map((item) => {
                    const isCloudOnly = !item.localAvailable && item.cloudAvailable;
                    const isBoth = item.localAvailable && item.cloudAvailable;
                    const title = cleanGameTitle(item.name, item.relativePath);
                    const plat = item.platformLabel || categoryLabel(item.category);
                    const pal = posterPalette(plat);
                    const initials =
                      title
                        .split(/\s+/)
                        .slice(0, 2)
                        .map((w) => w[0]?.toUpperCase() ?? '')
                        .join('') || 'JG';
                    return (
                      <div
                        key={`${item.folderId}:${item.relativePath}`}
                        style={{
                          display: 'flex',
                          flexDirection: 'column',
                          gap: 8,
                          background: 'var(--surface)',
                          border: '1px solid var(--border)',
                          borderRadius: 12,
                          padding: 10,
                        }}
                      >
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => void handleLaunch(item)}
                          title={`Clique para jogar ${title}`}
                          style={{
                            border: 'none',
                            padding: 0,
                            background: 'transparent',
                            textAlign: 'left',
                            cursor: 'pointer',
                            color: 'inherit',
                          }}
                        >
                          <div
                            style={{
                              position: 'relative',
                              aspectRatio: '3 / 4',
                              borderRadius: 8,
                              overflow: 'hidden',
                              background: pal.bg,
                              borderTop: `4px solid ${pal.accent}`,
                              display: 'flex',
                              flexDirection: 'column',
                              justifyContent: 'space-between',
                              padding: 10,
                            }}
                          >
                            <div className="row-inline" style={{ justifyContent: 'space-between' }}>
                              <span
                                style={{
                                  fontSize: 10.5,
                                  fontWeight: 700,
                                  color: '#E2E8F0',
                                  background: 'rgba(15,23,42,0.75)',
                                  padding: '2px 8px',
                                  borderRadius: 999,
                                }}
                              >
                                {pal.tag}
                              </span>
                              <span
                                style={{
                                  fontSize: 10,
                                  fontWeight: 700,
                                  color: '#FFFFFF',
                                  background: isCloudOnly ? '#0284C7' : '#15803D',
                                  padding: '2px 7px',
                                  borderRadius: 999,
                                }}
                              >
                                {isCloudOnly ? '100% Nuvem' : isBoth ? 'Local + Nuvem' : 'Local'}
                              </span>
                            </div>
                            <div
                              style={{
                                textAlign: 'center',
                                fontSize: 44,
                                fontWeight: 800,
                                color: 'rgba(255,255,255,0.16)',
                                userSelect: 'none',
                              }}
                            >
                              {initials}
                            </div>
                            <div
                              style={{
                                background: 'rgba(11,17,32,0.82)',
                                margin: -10,
                                padding: '8px 10px',
                              }}
                            >
                              <div
                                style={{
                                  color: '#F8FAFC',
                                  fontWeight: 700,
                                  fontSize: 13.5,
                                  lineHeight: 1.25,
                                  overflow: 'hidden',
                                  textOverflow: 'ellipsis',
                                  whiteSpace: 'nowrap',
                                }}
                              >
                                {title}
                              </div>
                            </div>
                          </div>
                          <div style={{ marginTop: 8 }}>
                            <div
                              style={{
                                fontWeight: 700,
                                fontSize: 13.5,
                                overflow: 'hidden',
                                textOverflow: 'ellipsis',
                                whiteSpace: 'nowrap',
                              }}
                            >
                              {title}
                            </div>
                            <div
                              className="tabular-nums"
                              style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}
                            >
                              {plat} · {formatBytes(item.sizeBytes)}
                            </div>
                            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                              Pasta: {item.folderName}
                            </div>
                          </div>
                        </button>
                        {isBoth && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={busy}
                            onClick={() => void handleMakeCloudOnly(item)}
                          >
                            <Cloud size={13} /> Só Nuvem
                          </button>
                        )}
                      </div>
                    );
                  })}
                </div>
              </>
            ) : (
              <div style={{ maxHeight: 420, overflowY: 'auto' }}>
                {filteredFiles.map((item) => {
                  const isCloudOnly = !item.localAvailable && item.cloudAvailable;
                  const isBoth = item.localAvailable && item.cloudAvailable;
                  const playLabel =
                    item.category === 'game_iso'
                      ? 'Jogar'
                      : item.category === 'video'
                        ? 'Assistir'
                        : item.category === 'audio'
                          ? 'Ouvir'
                          : 'Abrir';
                  return (
                    <div key={`${item.folderId}:${item.relativePath}`} className="list-row">
                      <div
                        role="button"
                        tabIndex={0}
                        style={{ minWidth: 0, flex: 1, cursor: 'pointer' }}
                        onClick={() => void handleLaunch(item)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter' || e.key === ' ') {
                            e.preventDefault();
                            void handleLaunch(item);
                          }
                        }}
                      >
                        <div className="row-wrap" style={{ gap: 6 }}>
                          <Disc size={15} color="var(--primary)" />
                          <strong style={{ wordBreak: 'break-word' }}>{item.name}</strong>
                          <span className="badge badge-muted">
                            {item.platformLabel || categoryLabel(item.category)}
                          </span>
                          <span className="badge badge-muted tabular-nums">
                            {formatBytes(item.sizeBytes)}
                          </span>
                          {isCloudOnly && <span className="badge badge-syncing">100% Nuvem</span>}
                          {isBoth && <span className="badge badge-ok">Local + Nuvem</span>}
                          {item.localAvailable && !item.cloudAvailable && (
                            <span className="badge badge-ok">Local</span>
                          )}
                        </div>
                        <div style={{ fontSize: 12.5, color: 'var(--text-muted)', marginTop: 3 }}>
                          Pasta: {item.folderName}
                          {item.recommendedEmulator
                            ? ` · Abre com ${item.recommendedEmulator.split(' (')[0]}`
                            : ''}
                        </div>
                      </div>

                      <div className="row-wrap">
                        <button
                          type="button"
                          className="btn btn-sm btn-primary"
                          disabled={busy}
                          onClick={() => void handleLaunch(item)}
                        >
                          <Play size={13} /> {playLabel}
                        </button>
                        {isBoth && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={busy}
                            title="Remove apenas a cópia local e mantém 100% no Google Drive"
                            onClick={() => void handleMakeCloudOnly(item)}
                          >
                            <Cloud size={13} /> Só Nuvem
                          </button>
                        )}
                        {item.localAvailable && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            disabled={busy}
                            onClick={() => void handleShareLan(item)}
                          >
                            <Link2 size={13} /> Compartilhar LAN
                          </button>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* 2. Configurações avançadas recolhidas por padrão (Servidor LAN, WebDAV, Cache e Emuladores) */}
          {!isIFCloud && (
          <details className="card">
            <summary
              style={{
                cursor: 'pointer',
                fontWeight: 600,
                fontSize: 14,
                userSelect: 'none',
              }}
            >
              Configurações avançadas — Servidor LAN, WebDAV, Cache e Emuladores
            </summary>

            <div style={{ marginTop: 14, display: 'grid', gap: 14 }}>
              {/* Telemetria em tempo real */}
              {status && (
                <div className="metrics-strip">
                  <div className="metric-cell">
                    <span className="metric-label">Bytes servidos</span>
                    <span className="metric-value">{formatBytes(status.bytesServed)}</span>
                    <span className="metric-hint">{status.activeStreams} stream(s) ativo(s)</span>
                  </div>
                  <div className="metric-cell">
                    <span className="metric-label">Requisições Range 206</span>
                    <span className="metric-value">{status.rangeRequests}</span>
                    <span className="metric-hint">Leitura aleatória de ISOs e seek</span>
                  </div>
                  <div className="metric-cell">
                    <span className="metric-label">Cache Hit Rate</span>
                    <span className="metric-value">{cacheHitRate}%</span>
                    <span className="metric-hint">
                      {status.cacheHits} hits ({status.ramCacheHits ?? 0} em RAM L1) ·{' '}
                      {status.coalescedWaits ?? 0} dedup LAN
                    </span>
                  </div>
                  <div className="metric-cell">
                    <span className="metric-label">Latência Nuvem & Cache</span>
                    <span className="metric-value">
                      {status.avgCloudLatencyMs
                        ? `${status.avgCloudLatencyMs} ms`
                        : formatBytes(status.cacheBytes)}
                    </span>
                    <span className="metric-hint">
                      L1 RAM: {formatBytes(status.ramCacheBytes ?? 0)} · L2 Disco:{' '}
                      {formatBytes(status.cacheBytes)} /{' '}
                      {formatBytes(status.cacheMaxBytes || cacheMaxMb * 1024 * 1024)}
                    </span>
                  </div>
                </div>
              )}

              {/* Controle do servidor */}
              <form className="panel-inset" onSubmit={handleStart}>
                <div className="page-header" style={{ marginBottom: 12 }}>
                  <div>
                    <h2 className="section-heading">Controle do Servidor HTTP / WebDAV</h2>
                    <p className="page-subtitle">
                      Configure porta, acesso na rede local (LAN), PIN opcional e limite de disco do
                      cache LRU.
                    </p>
                  </div>
                  <div className="row-inline">
                    <button
                      type="button"
                      className="btn btn-sm"
                      disabled={busy}
                      onClick={() => void handleClearCache()}
                    >
                      <Trash2 size={14} /> Limpar Cache
                    </button>
                    {status?.running ? (
                      <button
                        type="button"
                        className="btn btn-sm btn-danger"
                        disabled={busy}
                        onClick={() => void handleStop()}
                      >
                        <Square size={14} /> Parar streaming
                      </button>
                    ) : null}
                    <button type="submit" className="btn btn-primary btn-sm" disabled={busy}>
                      <Play size={14} />{' '}
                      {status?.running ? 'Aplicar e reiniciar' : 'Iniciar streaming'}
                    </button>
                  </div>
                </div>

                <div className="form-grid-3">
                  <div className="form-group" style={{ marginBottom: 0 }}>
                    <label className="form-label" htmlFor="stream-port">
                      Porta TCP
                    </label>
                    <input
                      id="stream-port"
                      type="number"
                      min={1024}
                      max={65535}
                      className="input tabular-nums"
                      value={port}
                      onChange={(e) => setPort(Number(e.target.value) || 47832)}
                    />
                  </div>

                  <div className="form-group" style={{ marginBottom: 0 }}>
                    <label className="form-label" htmlFor="stream-cache-mb">
                      Teto do cache LRU (MB)
                    </label>
                    <input
                      id="stream-cache-mb"
                      type="number"
                      min={16}
                      max={4096}
                      className="input tabular-nums"
                      value={cacheMaxMb}
                      onChange={(e) => setCacheMaxMb(Math.max(16, Number(e.target.value) || 256))}
                    />
                  </div>

                  <div className="form-group" style={{ marginBottom: 0 }}>
                    <label className="form-label" htmlFor="stream-pin">
                      PIN de acesso (opcional)
                    </label>
                    <input
                      id="stream-pin"
                      type="password"
                      className="input"
                      placeholder={status?.hasPin ? 'PIN ativo — digite para alterar' : 'Sem PIN'}
                      value={pin}
                      onChange={(e) => setPin(e.target.value)}
                    />
                  </div>
                </div>

                <div className="row-wrap" style={{ marginTop: 12, justifyContent: 'space-between' }}>
                  <label className="row-inline" style={{ cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={bindLan}
                      onChange={(e) => setBindLan(e.target.checked)}
                    />
                    <span>Expor na rede local (LAN / Tailscale) para celular, TV e PS2 OPL</span>
                  </label>
                  {status?.running && (
                    <span className="row-inline" style={{ fontSize: 12.5, color: 'var(--text-muted)' }}>
                      <Shield size={14} />
                      {status.hasPin ? 'Protegido por PIN' : 'Acesso aberto na rede selecionada'}
                    </span>
                  )}
                </div>

                {status?.running && (
                  <div style={{ marginTop: 14 }}>
                    <div className="row-wrap" style={{ justifyContent: 'space-between', marginBottom: 6 }}>
                      <strong style={{ fontSize: 13 }}>Endereços ativos</strong>
                      <span className="mono" style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                        WebDAV: {status.webdavUrl}
                      </span>
                    </div>
                    <div style={{ display: 'grid', gap: 6 }}>
                      <div className="command-row">
                        <span className="command-code">{status.baseUrl}</span>
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => void handleCopy('baseUrl', status.baseUrl)}
                        >
                          {copiedKey === 'baseUrl' ? <Check size={13} /> : <Copy size={13} />}
                          {copiedKey === 'baseUrl' ? 'Copiado' : 'Copiar'}
                        </button>
                      </div>
                      {(status.lanUrls ?? []).map((url) => (
                        <div key={url} className="command-row">
                          <span className="command-code">{url}</span>
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => void handleCopy(url, url)}
                          >
                            {copiedKey === url ? <Check size={13} /> : <Copy size={13} />}
                            {copiedKey === url ? 'Copiado' : 'Copiar LAN'}
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </form>

              {/* Painel de montagem WebDAV */}
              {mountEntries.length > 0 && (
                <div className="panel-inset">
                  <div className="row-inline" style={{ marginBottom: 10 }}>
                    <HardDrive size={18} color="var(--primary)" />
                    <h2 className="section-heading" style={{ margin: 0 }}>
                      Montagem como Disco de Rede (WebDAV)
                    </h2>
                  </div>
                  <p className="page-subtitle" style={{ marginBottom: 12 }}>
                    Comandos manuais opcionais para montar as pastas do DriveSync como unidade de
                    rede em outro dispositivo.
                  </p>
                  <div style={{ display: 'grid', gap: 10 }}>
                    {mountEntries.map((entry) => (
                      <div key={entry.key}>
                        <div style={{ fontSize: 12.5, fontWeight: 600, marginBottom: 4 }}>
                          {entry.label}
                        </div>
                        <div className="command-row">
                          <code className="command-code">{entry.value}</code>
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => void handleCopy(entry.key, entry.value)}
                          >
                            {copiedKey === entry.key ? <Check size={13} /> : <Copy size={13} />}
                            {copiedKey === entry.key ? 'Copiado' : 'Copiar'}
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              )}

              {/* Emuladores, Players & Guia PS2/OPL */}
              <div className="panel-inset">
                <div className="row-inline" style={{ marginBottom: 10 }}>
                  <Gamepad2 size={18} color="var(--primary)" />
                  <h2 className="section-heading" style={{ margin: 0 }}>
                    Emuladores, Players & Guia PS2 / OPL na LAN
                  </h2>
                </div>

                {status?.mountCommands?.pcsx2_guide && (
                  <div style={{ marginBottom: 12, fontSize: 13 }}>
                    <div style={{ fontWeight: 600, marginBottom: 4 }}>Guia rápido PCSX2 & PS2 OPL</div>
                    <div style={{ color: 'var(--text-muted)' }}>
                      {status.mountCommands.pcsx2_guide}
                    </div>
                    {status.mountCommands.ps2_opl_lan && (
                      <div style={{ color: 'var(--text-muted)', marginTop: 6 }}>
                        {status.mountCommands.ps2_opl_lan}
                      </div>
                    )}
                  </div>
                )}

                <div>
                  {emulators.map((emu) => (
                    <div key={emu.id} className="list-row" style={{ alignItems: 'flex-start' }}>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div className="row-wrap" style={{ gap: 8 }}>
                          <Terminal
                            size={15}
                            color={emu.installed ? 'var(--success)' : 'var(--text-muted)'}
                          />
                          <strong>{emu.name}</strong>
                          <span className={`badge ${emu.installed ? 'badge-ok' : 'badge-muted'}`}>
                            {emu.installed ? 'Detectado' : 'Não instalado'}
                          </span>
                          <span className="badge badge-muted">{emu.extensions.join(', ')}</span>
                        </div>
                        {emu.guide && (
                          <div style={{ fontSize: 12.5, color: 'var(--text-muted)', marginTop: 4 }}>
                            {emu.guide}
                          </div>
                        )}
                        {emu.sampleCommand && (
                          <div className="command-row" style={{ marginTop: 6 }}>
                            <code className="command-code">{emu.sampleCommand}</code>
                            <button
                              type="button"
                              className="btn btn-sm"
                              onClick={() => void handleCopy(`emu-${emu.id}`, emu.sampleCommand!)}
                            >
                              {copiedKey === `emu-${emu.id}` ? <Check size={13} /> : <Copy size={13} />}
                              {copiedKey === `emu-${emu.id}` ? 'Copiado' : 'Copiar'}
                            </button>
                          </div>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </details>
          )}
        </>
      ) : (
        /* Aba Gamer Live, Saves & Pendrive */
        <div>
          {gamerLoading && !gamerOverview ? (
            <div className="card empty-state">Carregando painel Gamer Live...</div>
          ) : (
            <>
              {/* Card 1 — Biblioteca Jogos (Modo até 32 GB) */}
              <div className="card">
                <div className="page-header" style={{ marginBottom: 12 }}>
                  <div>
                    <div className="row-wrap" style={{ gap: 8 }}>
                      <HardDrive size={18} color="var(--primary)" />
                      <h2 className="section-heading" style={{ margin: 0 }}>
                        Biblioteca Jogos (Modo até 32 GB)
                      </h2>
                      <span
                        className={`badge ${gamerOverview?.initialized ? 'badge-ok' : 'badge-muted'}`}
                      >
                        {gamerOverview?.initialized ? 'Inicializada' : 'Não inicializada'}
                      </span>
                      <span
                        className={`badge tabular-nums ${
                          effectiveLimitLabel === '32 GB' ? 'badge-syncing' : 'badge-muted'
                        }`}
                      >
                        Limite efetivo: {effectiveLimitLabel}
                      </span>
                    </div>
                    <p className="page-subtitle">
                      Organize jogos portáteis, imagens de disco (.iso/.chd/.7z) e saves em uma
                      estrutura dedicada pronta para sincronização em blocos até 32 GB.
                    </p>
                  </div>
                  {gamerOverview?.libraryPath && window.driveSyncDesktop?.openPathInExplorer && (
                    <button
                      type="button"
                      className="btn btn-sm"
                      onClick={() =>
                        void window.driveSyncDesktop?.openPathInExplorer(gamerOverview.libraryPath)
                      }
                    >
                      <FolderOpen size={14} /> Abrir pasta
                    </button>
                  )}
                </div>

                {gamerOverview && (
                  <div className="panel-inset" style={{ marginBottom: 14 }}>
                    <div className="row-wrap" style={{ justifyContent: 'space-between', gap: 12 }}>
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                          Caminho da Biblioteca Jogos
                        </div>
                        <div className="mono" style={{ fontSize: 12.5, wordBreak: 'break-all' }}>
                          {gamerOverview.libraryPath || 'Ainda não definida'}
                        </div>
                      </div>
                      <div className="row-wrap tabular-nums" style={{ gap: 14, fontSize: 12.5 }}>
                        <span>
                          <strong>{gamerLibraryFiles.length}</strong> arquivo(s) em Biblioteca/
                        </span>
                        <span>
                          <strong>{gamerProfiles.length}</strong> perfil(is)
                        </span>
                        <span>
                          Teto:{' '}
                          <strong>
                            {gamerOverview.maxFileBytes > 0
                              ? formatBytes(gamerOverview.maxFileBytes)
                              : effectiveLimitLabel}
                          </strong>
                        </span>
                      </div>
                    </div>
                  </div>
                )}

                <form onSubmit={handleInitGamerLibrary}>
                  <div className="form-grid-2">
                    <div className="form-group" style={{ marginBottom: 0 }}>
                      <label className="form-label" htmlFor="gamer-base-path">
                        Pasta base da biblioteca (opcional)
                      </label>
                      <div className="row-inline">
                        <input
                          id="gamer-base-path"
                          className="input"
                          placeholder={gamerOverview?.libraryPath || 'Usa a pasta padrão Jogos'}
                          value={initBasePath}
                          onChange={(e) => setInitBasePath(e.target.value)}
                        />
                        {window.driveSyncDesktop?.selectLocalFolder && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => void handlePickGamerBasePath()}
                          >
                            <FolderOpen size={14} /> Escolher
                          </button>
                        )}
                      </div>
                    </div>

                    <div className="form-group" style={{ marginBottom: 0 }}>
                      <label className="form-label" htmlFor="gamer-initial-player">
                        Nome do jogador inicial (opcional)
                      </label>
                      <input
                        id="gamer-initial-player"
                        className="input"
                        placeholder="Ex.: Jogador 1"
                        value={initPlayerName}
                        onChange={(e) => setInitPlayerName(e.target.value)}
                      />
                    </div>
                  </div>

                  <div
                    className="row-wrap"
                    style={{ marginTop: 12, justifyContent: 'space-between', alignItems: 'center' }}
                  >
                    <label className="checkbox-row" htmlFor="gamer-register-folder">
                      <input
                        id="gamer-register-folder"
                        type="checkbox"
                        checked={initRegisterFolder}
                        onChange={(e) => setInitRegisterFolder(e.target.checked)}
                      />
                      <span>Registrar pasta no DriveSync com limite até 32 GB</span>
                    </label>

                    <button type="submit" className="btn btn-primary btn-sm" disabled={gamerBusy}>
                      <HardDrive size={14} />
                      {gamerOverview?.initialized
                        ? 'Atualizar Biblioteca Jogos'
                        : 'Inicializar Biblioteca Jogos'}
                    </button>
                  </div>
                </form>

                <div className="gamer-subhead tabular-nums">
                  Arquivos detectados em Biblioteca/ ({gamerLibraryFiles.length})
                </div>

                {gamerLibraryFiles.length === 0 ? (
                  <div className="panel-inset" style={{ fontSize: 12.5, color: 'var(--text-muted)' }}>
                    Nenhum arquivo detectado em <code className="mono">Biblioteca/</code> ainda.
                    Adicione seus jogos livres, pacotes portáteis ou imagens de disco nessa pasta.
                  </div>
                ) : (
                  <div style={{ maxHeight: 240, overflowY: 'auto' }}>
                    {gamerLibraryFiles.map((file) => (
                      <div key={file.relativePath} className="list-row">
                        <div style={{ minWidth: 0, flex: 1 }}>
                          <div className="row-wrap" style={{ gap: 6 }}>
                            <Disc size={14} color="var(--primary)" />
                            <strong style={{ wordBreak: 'break-word' }}>{file.name}</strong>
                            {file.extension && (
                              <span className="badge badge-muted">{file.extension}</span>
                            )}
                            <span className="badge badge-muted tabular-nums">
                              {formatBytes(file.sizeBytes)}
                            </span>
                          </div>
                          <div
                            className="mono"
                            style={{ fontSize: 11.5, color: 'var(--text-muted)', marginTop: 2 }}
                          >
                            {file.relativePath}
                          </div>
                        </div>
                        <span
                          className="tabular-nums"
                          style={{ fontSize: 12, color: 'var(--text-muted)', whiteSpace: 'nowrap' }}
                        >
                          {formatDateBr(file.modifiedAt)}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Card 2 — Perfis de Jogadores (Saves Isolados) */}
              <div className="card">
                <div className="row-inline" style={{ marginBottom: 4 }}>
                  <Users size={18} color="var(--primary)" />
                  <h2 className="section-heading" style={{ margin: 0 }}>
                    Perfis de Jogadores (Saves Isolados)
                  </h2>
                </div>
                <p className="page-subtitle" style={{ marginBottom: 14 }}>
                  Cada pessoa usa seu próprio perfil com diretório dedicado em{' '}
                  <code className="mono">Saves/&lt;perfil&gt;/</code>, sem nunca sobrescrever o
                  progresso de outro jogador no mesmo computador ou pendrive.
                </p>

                {gamerProfiles.length === 0 ? (
                  <div
                    className="panel-inset"
                    style={{ marginBottom: 14, fontSize: 12.5, color: 'var(--text-muted)' }}
                  >
                    Nenhum perfil de jogador criado ainda. Inicialize a Biblioteca Jogos ou crie o
                    primeiro perfil abaixo.
                  </div>
                ) : (
                  <div style={{ marginBottom: 14 }}>
                    {gamerProfiles.map((profile) => {
                      const isActive =
                        profile.active || profile.id === gamerOverview?.activePlayerId;
                      return (
                        <div key={profile.id} className="list-row">
                          <div className="row-inline" style={{ gap: 11, minWidth: 0, flex: 1 }}>
                            <span
                              className="avatar-swatch"
                              style={{ backgroundColor: profile.avatarColor || '#2563EB' }}
                              aria-hidden="true"
                            />
                            <div style={{ minWidth: 0, flex: 1 }}>
                              <div className="row-wrap" style={{ gap: 6 }}>
                                <strong>{profile.name}</strong>
                                {isActive && (
                                  <span className="badge badge-ok">
                                    <UserCheck size={12} /> Ativo
                                  </span>
                                )}
                                <span className="badge badge-muted tabular-nums">
                                  {profile.fileCount} arquivo(s)
                                </span>
                                <span className="badge badge-muted tabular-nums">
                                  {formatBytes(profile.totalBytes)}
                                </span>
                              </div>
                              <div
                                className="mono"
                                style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}
                                title={profile.savePath}
                              >
                                Saves/{profile.slug}/
                              </div>
                            </div>
                          </div>

                          <div className="row-wrap">
                            {!isActive && (
                              <button
                                type="button"
                                className="btn btn-primary btn-sm"
                                disabled={gamerBusy}
                                onClick={() => void handleActivateProfile(profile)}
                              >
                                <Check size={13} /> Ativar
                              </button>
                            )}
                            <button
                              type="button"
                              className="btn btn-sm btn-danger"
                              disabled={gamerBusy}
                              title="Remove o perfil preservando os arquivos de save no disco"
                              onClick={() => void handleDeleteProfile(profile)}
                            >
                              <Trash2 size={13} /> Remover
                            </button>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                )}

                <form className="panel-inset" onSubmit={handleCreateProfile}>
                  <div style={{ fontWeight: 600, fontSize: 13, marginBottom: 8 }}>
                    Criar novo perfil de jogador
                  </div>
                  <div className="row-wrap" style={{ gap: 12, alignItems: 'center' }}>
                    <input
                      id="gamer-new-profile-name"
                      aria-label="Nome do novo perfil de jogador"
                      className="input"
                      style={{ flex: 1, minWidth: 190 }}
                      placeholder="Nome do jogador (ex.: Ana, Lucas)"
                      value={newProfileName}
                      onChange={(e) => setNewProfileName(e.target.value)}
                    />
                    <div
                      className="color-swatch-picker"
                      role="group"
                      aria-label="Cor do avatar do jogador"
                    >
                      {PROFILE_COLOR_PRESETS.map((preset) => (
                        <button
                          key={preset.hex}
                          type="button"
                          aria-label={`Cor ${preset.label}`}
                          aria-pressed={newProfileColor === preset.hex}
                          className={`color-swatch-btn ${
                            newProfileColor === preset.hex ? 'selected' : ''
                          }`}
                          style={{ backgroundColor: preset.hex }}
                          onClick={() => setNewProfileColor(preset.hex)}
                        />
                      ))}
                    </div>
                    <button type="submit" className="btn btn-primary btn-sm" disabled={gamerBusy}>
                      <Plus size={14} /> Criar perfil
                    </button>
                  </div>
                </form>
              </div>

              {/* Card 3 — Snapshots de Save (Backup e Restauração) */}
              <div className="card">
                <div className="page-header" style={{ marginBottom: 10 }}>
                  <div>
                    <div className="row-inline" style={{ marginBottom: 4 }}>
                      <History size={18} color="var(--primary)" />
                      <h2 className="section-heading" style={{ margin: 0 }}>
                        Snapshots de Save (Backup e Restauração)
                      </h2>
                    </div>
                    <p className="page-subtitle">
                      Crie pontos de restauração datados antes de testar mods ou fases difíceis. Um
                      backup automático <code className="mono">pre-restore</code> é gerado antes de
                      qualquer restauração.
                    </p>
                  </div>

                  {gamerProfiles.length > 0 && (
                    <select
                      aria-label="Selecionar perfil para snapshots"
                      className="select"
                      style={{ width: 'auto', minWidth: 180 }}
                      value={snapshotPlayerId}
                      onChange={(e) => void handleChangeSnapshotPlayer(e.target.value)}
                    >
                      {gamerProfiles.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                          {p.active || p.id === gamerOverview?.activePlayerId ? ' (Ativo)' : ''}
                        </option>
                      ))}
                    </select>
                  )}
                </div>

                <form
                  className="row-wrap"
                  style={{ marginBottom: 12 }}
                  onSubmit={handleCreateSnapshot}
                >
                  <input
                    id="gamer-snapshot-label"
                    aria-label="Rótulo opcional do snapshot"
                    className="input"
                    style={{ flex: 1, minWidth: 220 }}
                    placeholder="Rótulo opcional (ex.: Antes do chefe final)"
                    value={snapshotLabel}
                    onChange={(e) => setSnapshotLabel(e.target.value)}
                  />
                  <button
                    type="submit"
                    className="btn btn-primary btn-sm"
                    disabled={gamerBusy || gamerProfiles.length === 0}
                  >
                    <History size={14} /> Criar snapshot
                  </button>
                </form>

                {snapshots.length === 0 ? (
                  <div className="panel-inset" style={{ fontSize: 12.5, color: 'var(--text-muted)' }}>
                    Nenhum snapshot salvo para este perfil ainda. Clique em{' '}
                    <strong>Criar snapshot</strong> para registrar uma cópia datada dos saves.
                  </div>
                ) : (
                  <div>
                    {snapshots.map((snap) => (
                      <div key={snap.id} className="list-row">
                        <div style={{ minWidth: 0, flex: 1 }}>
                          <div className="row-wrap" style={{ gap: 6 }}>
                            <strong>{snap.label || snap.id}</strong>
                            <span className="badge badge-muted tabular-nums">
                              {snap.fileCount} arquivo(s)
                            </span>
                            <span className="badge badge-muted tabular-nums">
                              {formatBytes(snap.totalBytes)}
                            </span>
                          </div>
                          <div
                            className="tabular-nums"
                            style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}
                          >
                            {snap.playerName} • {formatDateBr(snap.createdAt)}
                          </div>
                        </div>

                        <button
                          type="button"
                          className="btn btn-sm"
                          disabled={gamerBusy}
                          title="Cria backup automático pre-restore antes de restaurar este snapshot"
                          onClick={() => void handleRestoreSnapshot(snap)}
                        >
                          <ArchiveRestore size={14} /> Restaurar
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              {/* Card 4 — Gerador de Kit Pendrive Portátil (Plug & Play sem admin) */}
              <div className="card">
                <div className="row-inline" style={{ marginBottom: 4 }}>
                  <Usb size={18} color="var(--primary)" />
                  <h2 className="section-heading" style={{ margin: 0 }}>
                    Gerador de Kit Pendrive Portátil (Plug & Play sem admin)
                  </h2>
                </div>
                <p className="page-subtitle" style={{ marginBottom: 14 }}>
                  Prepare um pendrive pronto para levar sua Biblioteca Jogos e saves para outros PCs
                  com inicialização portátil sem precisar de instalação ou permissões de
                  administrador.
                </p>

                <form onSubmit={handleBuildUsbKit}>
                  <div className="form-grid-2">
                    <div className="form-group" style={{ marginBottom: 0 }}>
                      <label className="form-label" htmlFor="gamer-usb-target">
                        Pasta do Pendrive
                      </label>
                      <div className="row-inline">
                        <input
                          id="gamer-usb-target"
                          className="input"
                          placeholder="Ex.: /media/PENDRIVE ou E:\\DriveSync-USB"
                          value={usbTargetDir}
                          onChange={(e) => setUsbTargetDir(e.target.value)}
                        />
                        {window.driveSyncDesktop?.selectLocalFolder && (
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => void handlePickUsbTargetDir()}
                          >
                            <FolderOpen size={14} /> Escolher
                          </button>
                        )}
                      </div>
                    </div>

                    <div className="form-group" style={{ marginBottom: 0 }}>
                      <label className="form-label" htmlFor="gamer-usb-share">
                        Código de compartilhamento / link do Drive (opcional)
                      </label>
                      <input
                        id="gamer-usb-share"
                        className="input"
                        placeholder="DS1..., DS-XXXX-XXXX ou https://drive.google.com/..."
                        value={usbShareInput}
                        onChange={(e) => setUsbShareInput(e.target.value)}
                      />
                    </div>
                  </div>

                  <div
                    className="row-wrap"
                    style={{ marginTop: 12, justifyContent: 'space-between', alignItems: 'center' }}
                  >
                    <div className="row-wrap" style={{ gap: 16 }}>
                      <label className="checkbox-row" htmlFor="gamer-usb-seed">
                        <input
                          id="gamer-usb-seed"
                          type="checkbox"
                          checked={usbIncludeSeed}
                          onChange={(e) => setUsbIncludeSeed(e.target.checked)}
                        />
                        <span>
                          Incluir cópia inicial da pasta Jogos (<code className="mono">seed/</code>)
                        </span>
                      </label>

                      <label className="checkbox-row" htmlFor="gamer-usb-saves">
                        <input
                          id="gamer-usb-saves"
                          type="checkbox"
                          checked={usbIncludeSaves}
                          onChange={(e) => setUsbIncludeSaves(e.target.checked)}
                        />
                        <span>Incluir saves no pendrive</span>
                      </label>
                    </div>

                    <button type="submit" className="btn btn-primary btn-sm" disabled={gamerBusy}>
                      <Usb size={14} /> Gerar Kit Pendrive
                    </button>
                  </div>
                </form>

                {usbResult && (
                  <div className="panel-inset" style={{ marginTop: 14 }}>
                    <div
                      className="row-wrap"
                      style={{ justifyContent: 'space-between', marginBottom: 8 }}
                    >
                      <strong>Kit gerado com sucesso</strong>
                      <span className="tabular-nums" style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                        {formatDateBr(usbResult.createdAt)}
                      </span>
                    </div>
                    <div className="command-row" style={{ marginBottom: 10 }}>
                      <code className="command-code">{usbResult.kitPath}</code>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => void handleCopy('usb-kit-path', usbResult.kitPath)}
                      >
                        {copiedKey === 'usb-kit-path' ? <Check size={13} /> : <Copy size={13} />}
                        {copiedKey === 'usb-kit-path' ? 'Copiado' : 'Copiar'}
                      </button>
                    </div>
                    <div className="row-wrap tabular-nums" style={{ gap: 14, fontSize: 12.5 }}>
                      <span>
                        Scripts criados: <strong>{usbResult.scriptsCreated.length}</strong>
                        {usbResult.scriptsCreated.length > 0
                          ? ` (${usbResult.scriptsCreated.join(', ')})`
                          : ''}
                      </span>
                      <span>
                        Binários copiados: <strong>{usbResult.binariesCopied.length}</strong>
                        {usbResult.binariesCopied.length > 0
                          ? ` (${usbResult.binariesCopied.join(', ')})`
                          : ''}
                      </span>
                      <span>
                        Arquivos seed copiados: <strong>{usbResult.seedFilesCopied}</strong> (
                        {formatBytes(usbResult.seedBytesCopied)})
                      </span>
                    </div>
                    {usbResult.warnings && usbResult.warnings.length > 0 && (
                      <div style={{ marginTop: 10 }}>
                        {usbResult.warnings.map((warn, idx) => (
                          <div
                            key={idx}
                            style={{ fontSize: 12.5, color: 'var(--warning)', marginTop: 3 }}
                          >
                            Aviso: {warn}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>

              {/* Card 5 — Catálogo Gratuito & Open-Source + Emuladores Oficiais */}
              <div className="card">
                <div className="page-header" style={{ marginBottom: 12 }}>
                  <div>
                    <div className="row-inline" style={{ marginBottom: 4 }}>
                      <BookOpen size={18} color="var(--primary)" />
                      <h2 className="section-heading" style={{ margin: 0 }}>
                        Catálogo Gratuito & Open-Source + Emuladores Oficiais
                      </h2>
                    </div>
                    <p className="page-subtitle">
                      Seleção curada apenas de jogos 100% gratuitos, livres e open-source, além de
                      emuladores oficiais mantidos pelas próprias equipes de desenvolvimento.
                    </p>
                  </div>
                </div>

                <div className="row-wrap" style={{ marginBottom: 12, gap: 10 }}>
                  <div className="row-inline" style={{ flex: 1, minWidth: 220 }}>
                    <Search size={15} color="var(--text-muted)" />
                    <input
                      id="gamer-catalog-search"
                      aria-label="Buscar no catálogo gratuito e emuladores oficiais"
                      className="input"
                      placeholder="Buscar por nome, gênero, sistema, licença ou plataforma..."
                      value={catalogSearch}
                      onChange={(e) => setCatalogSearch(e.target.value)}
                    />
                  </div>
                  <div className="row-wrap" role="group" aria-label="Filtrar tipo do catálogo">
                    {(
                      [
                        { id: 'all', label: 'Todos' },
                        {
                          id: 'games',
                          label: `Jogos Gratuitos (${filteredFreeGames.length})`,
                        },
                        {
                          id: 'emulators',
                          label: `Emuladores Oficiais (${filteredOfficialEmulators.length})`,
                        },
                      ] as Array<{ id: CatalogFilter; label: string }>
                    ).map((opt) => (
                      <button
                        key={opt.id}
                        type="button"
                        className={`btn btn-sm tabular-nums ${
                          catalogFilter === opt.id ? 'btn-primary' : ''
                        }`}
                        onClick={() => setCatalogFilter(opt.id)}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>

                {(catalogFilter === 'all' || catalogFilter === 'games') && (
                  <div>
                    <div className="gamer-subhead tabular-nums">
                      Jogos Gratuitos & Open-Source ({filteredFreeGames.length})
                    </div>
                    {filteredFreeGames.length === 0 ? (
                      <div
                        className="panel-inset"
                        style={{ fontSize: 12.5, color: 'var(--text-muted)' }}
                      >
                        Nenhum jogo encontrado para o termo informado.
                      </div>
                    ) : (
                      <div className="catalog-list">
                        {filteredFreeGames.map((game) => (
                          <div
                            key={game.id}
                            className="list-row"
                            style={{ alignItems: 'flex-start' }}
                          >
                            <div style={{ minWidth: 0, flex: 1 }}>
                              <div className="row-wrap" style={{ gap: 6 }}>
                                <strong>{game.name}</strong>
                                <span className="badge badge-muted">{game.genre}</span>
                                <span className="badge badge-ok">{game.license}</span>
                                <span className="badge badge-muted tabular-nums">
                                  {game.approxSize}
                                </span>
                              </div>
                              <div
                                style={{
                                  fontSize: 12.5,
                                  color: 'var(--text-muted)',
                                  marginTop: 4,
                                }}
                              >
                                {game.description}
                              </div>
                              <div
                                style={{
                                  fontSize: 11.5,
                                  color: 'var(--text-muted)',
                                  marginTop: 4,
                                }}
                              >
                                Plataformas: {game.platforms.join(' · ')}
                              </div>
                            </div>

                            <div className="row-wrap">
                              {game.officialUrl && (
                                <button
                                  type="button"
                                  className="btn btn-sm"
                                  onClick={() => openExternalLink(game.officialUrl)}
                                >
                                  <ExternalLink size={13} /> Site oficial
                                </button>
                              )}
                              {game.downloadUrl && game.downloadUrl !== game.officialUrl && (
                                <button
                                  type="button"
                                  className="btn btn-primary btn-sm"
                                  onClick={() => openExternalLink(game.downloadUrl!)}
                                >
                                  <Download size={13} /> Download oficial
                                </button>
                              )}
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                {(catalogFilter === 'all' || catalogFilter === 'emulators') && (
                  <div style={{ marginTop: catalogFilter === 'all' ? 16 : 0 }}>
                    <div className="gamer-subhead tabular-nums">
                      Emuladores Oficiais ({filteredOfficialEmulators.length})
                    </div>
                    {filteredOfficialEmulators.length === 0 ? (
                      <div
                        className="panel-inset"
                        style={{ fontSize: 12.5, color: 'var(--text-muted)' }}
                      >
                        Nenhum emulador oficial encontrado para o termo informado.
                      </div>
                    ) : (
                      <div className="catalog-list">
                        {filteredOfficialEmulators.map((emu) => (
                          <div
                            key={emu.id}
                            className="list-row"
                            style={{ alignItems: 'flex-start' }}
                          >
                            <div style={{ minWidth: 0, flex: 1 }}>
                              <div className="row-wrap" style={{ gap: 6 }}>
                                <Terminal size={14} color="var(--primary)" />
                                <strong>{emu.name}</strong>
                                <span className="badge badge-muted">{emu.systems}</span>
                                <span className="badge badge-ok">{emu.license}</span>
                              </div>
                              <div
                                style={{
                                  fontSize: 12.5,
                                  color: 'var(--text-muted)',
                                  marginTop: 4,
                                }}
                              >
                                {emu.description}
                              </div>
                              {emu.portableTip && (
                                <div
                                  style={{
                                    fontSize: 12,
                                    color: 'var(--primary)',
                                    marginTop: 4,
                                  }}
                                >
                                  Modo portátil: {emu.portableTip}
                                </div>
                              )}
                              <div
                                style={{
                                  fontSize: 11.5,
                                  color: 'var(--text-muted)',
                                  marginTop: 3,
                                }}
                              >
                                Plataformas: {emu.platforms.join(' · ')}
                              </div>
                            </div>

                            {emu.officialUrl && (
                              <button
                                type="button"
                                className="btn btn-sm"
                                onClick={() => openExternalLink(emu.officialUrl)}
                              >
                                <ExternalLink size={13} /> Site oficial
                              </button>
                            )}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
};
