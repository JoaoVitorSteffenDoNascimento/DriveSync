import React, { act } from 'react';
import { createRoot } from 'react-dom/client';
import { describe, expect, it, vi } from 'vitest';
import {
  LARGE_LIBRARY_MAX_UPLOAD_BYTES,
  MAX_UPLOAD_BYTES,
  type DaemonSnapshot,
  type GamerOverview,
  type PlayerProfile,
  type SaveSnapshot,
} from '@drivesync/shared';
import type { DaemonClient } from './api/daemonClient';
import { App } from './App';

async function waitForText(container: HTMLElement, text: string, timeoutMs = 2000) {
  const start = Date.now();
  while (!container.textContent?.includes(text)) {
    if (Date.now() - start > timeoutMs) break;
    await act(async () => {
      await new Promise((r) => setTimeout(r, 25));
    });
  }
}

function createMockClient(snapshot: DaemonSnapshot): DaemonClient {
  return {
    getSnapshot: vi.fn().mockResolvedValue(snapshot),
    connectWebSocket: vi.fn().mockReturnValue(() => {}),
    updateSyncFolder: vi.fn().mockResolvedValue(snapshot.folders[0]),
    syncNow: vi.fn().mockResolvedValue({ started: true }),
    forgetDevice: vi.fn().mockResolvedValue({ deleted: true }),
    discoverAccountFolders: vi.fn().mockResolvedValue(snapshot.discoveredFolders ?? []),
    syncDiscoveredFolders: vi.fn().mockResolvedValue(snapshot.folders),
    listFolderContents: vi.fn().mockResolvedValue({
      folderId: snapshot.folders[0].id,
      folderName: snapshot.folders[0].name,
      localPath: snapshot.folders[0].localPath,
      subpath: '',
      items: [
        {
          name: 'relatorio.pdf',
          relativePath: 'relatorio.pdf',
          isDir: false,
          sizeBytes: 1024,
          modifiedAt: '2026-11-17T12:00:00Z',
          exceeds4gb: false,
          syncStatus: 'sending',
          senderName: 'João',
          senderEmail: 'joao@gmail.com',
        },
      ],
    }),
    getFolderGraph: vi.fn().mockResolvedValue({
      folder: snapshot.folders[0],
      project: {
        isProject: true,
        projectKind: 'Node.js / TypeScript',
        markers: ['package.json', 'tsconfig.json'],
        summary: 'Projeto detectado (Node.js / TypeScript)',
      },
      branches: [
        {
          folderId: snapshot.folders[0].id,
          name: 'main',
          kind: 'main',
          headCommitId: 'a1b2c3d4e5',
          fileCount: 10,
          createdAt: '2026-11-17T12:00:00Z',
          updatedAt: '2026-11-17T12:05:00Z',
        },
        {
          folderId: snapshot.folders[0].id,
          name: 'Brendha',
          kind: 'personal',
          baseBranch: 'main',
          ownerEmail: 'brendha@gmail.com',
          ownerName: 'Brendha',
          members: ['brendha@gmail.com'],
          memberNames: ['Brendha'],
          personalPath: '/home/brendha/Master - Pessoal (Brendha)',
          syncedWithMainAt: '2026-11-17T12:05:00Z',
          fileCount: 4,
          createdAt: '2026-11-17T12:00:00Z',
          updatedAt: '2026-11-17T12:05:00Z',
        },
        {
          folderId: snapshot.folders[0].id,
          name: 'João + Luiz',
          kind: 'collaborative',
          baseBranch: 'main',
          members: ['joao@gmail.com', 'luiz@gmail.com'],
          memberNames: ['João', 'Luiz'],
          fileCount: 6,
          createdAt: '2026-11-17T12:02:00Z',
          updatedAt: '2026-11-17T12:05:00Z',
        },
      ],
      commits: [
        {
          id: 'a1b2c3d4e5',
          folderId: snapshot.folders[0].id,
          branch: 'main',
          message: 'Atualização inicial do projeto',
          authorEmail: 'brendha@gmail.com',
          authorName: 'Brendha',
          deviceName: 'Arch Desktop',
          isProjectEdit: true,
          projectTag: 'Node.js / TypeScript',
          changes: [{ relativePath: 'package.json', action: 'add' }],
          createdAt: '2026-11-17T12:05:00Z',
        },
      ],
      mergeRequests: [
        {
          id: 'mr-12345678',
          folderId: snapshot.folders[0].id,
          sourceBranch: 'João + Luiz',
          targetBranch: 'main',
          resultBranchName: 'main',
          kind: 'to_main',
          title: "Subir 'João + Luiz' para main",
          authorEmail: 'joao@gmail.com',
          authorName: 'João',
          requiredVotes: 3,
          status: 'open',
          votes: [
            {
              mergeRequestId: 'mr-12345678',
              voterEmail: 'joao@gmail.com',
              voterName: 'João',
              decision: 'approve',
              votedAt: '2026-11-17T12:03:00Z',
            },
            {
              mergeRequestId: 'mr-12345678',
              voterEmail: 'luiz@gmail.com',
              voterName: 'Luiz',
              decision: 'approve',
              votedAt: '2026-11-17T12:04:00Z',
            },
          ],
          approvalCount: 2,
          rejectCount: 0,
          conflictFiles: [],
          createdAt: '2026-11-17T12:03:00Z',
          updatedAt: '2026-11-17T12:04:00Z',
        },
      ],
      devices: snapshot.devices,
      knownMembers: snapshot.knownSenders,
      minMainVotes: 3,
      currentUserEmail: 'brendha@gmail.com',
      currentUserName: 'Brendha',
    }),
    voteMergeRequest: vi.fn().mockResolvedValue({ status: 'merged', approvalCount: 3 }),
    getGitHubStatus: vi.fn().mockResolvedValue({ connected: false, authSource: 'none', hasGhCli: true, hasGitCli: true }),
    listGitHubRepos: vi.fn().mockResolvedValue([]),
    syncUnified: vi.fn().mockResolvedValue({
      folderId: snapshot.folders[0].id,
      syncTarget: 'drive_and_github',
      branch: 'main',
      localStatus: 'ok',
      driveStatus: 'ok',
      githubStatus: 'ok',
      steps: ['Drive OK', 'GitHub OK'],
    }),
    // Novos endpoints do motor Go (Serviços, Webhooks, Rclone, Rede)
    listExternalServices: vi.fn().mockResolvedValue([
      {
        id: 'ext-s3-1',
        provider: 's3',
        name: 'MinIO Casa',
        endpoint: 'http://192.168.1.50:9000',
        bucket: 'drivesync-backup',
        hasSecret: true,
        enabled: true,
        lastTestOk: true,
        lastTestMsg: 'Bucket acessível',
        lastTestedAt: '2026-11-27T01:00:00Z',
      },
    ]),
    saveExternalService: vi.fn().mockResolvedValue({
      id: 'ext-new',
      provider: 's3',
      name: 'Cloudflare R2',
      hasSecret: true,
      enabled: true,
    }),
    deleteExternalService: vi.fn().mockResolvedValue({ deleted: true }),
    testExternalService: vi.fn().mockResolvedValue({
      ok: true,
      provider: 's3',
      message: 'Conexão S3 verificada',
      latencyMs: 24,
    }),
    listRcloneRemotes: vi.fn().mockResolvedValue({
      configPath: '/home/brendha/.config/rclone/rclone.conf',
      remotes: [{ name: 'gdrive', type: 'drive', scope: 'drive' }],
    }),
    listNetworkInterfaces: vi.fn().mockResolvedValue({
      interfaces: [
        { name: 'eth0', ip: '192.168.1.42', kind: 'lan', isMesh: false },
        { name: 'tailscale0', ip: '100.88.12.5', kind: 'tailscale', isMesh: true },
      ],
    }),
    listWebhooks: vi.fn().mockResolvedValue([
      {
        id: 'wh-1',
        name: 'Discord Equipe',
        provider: 'discord',
        url: 'https://discord.com/api/webhooks/123/abc',
        events: ['sync_complete', 'error'],
        enabled: true,
      },
    ]),
    saveWebhook: vi.fn().mockResolvedValue({
      id: 'wh-2',
      name: 'Slack Ops',
      provider: 'slack',
      url: 'https://hooks.slack.com/services/a/b/c',
      events: ['sync_complete'],
      enabled: true,
    }),
    deleteWebhook: vi.fn().mockResolvedValue({ deleted: true }),
    testWebhook: vi.fn().mockResolvedValue({ ok: true }),
    // Streaming & Emuladores
    getStreamStatus: vi.fn().mockResolvedValue({
      running: true,
      port: 47832,
      bindLan: true,
      hasPin: false,
      baseUrl: 'http://127.0.0.1:47832',
      lanUrls: ['http://192.168.1.42:47832'],
      webdavUrl: 'http://127.0.0.1:47832/dav/',
      lanWebdavUrls: ['http://192.168.1.42:47832/dav/'],
      bytesServed: 42 * 1024 * 1024,
      rangeRequests: 128,
      cacheHits: 90,
      cacheMisses: 10,
      cacheBytes: 18 * 1024 * 1024,
      cacheMaxBytes: 256 * 1024 * 1024,
      activeStreams: 1,
      mountCommands: {
        linux_gio: 'gio mount "dav://127.0.0.1:47832/dav/"',
        linux_rclone: 'rclone mount :webdav: ~/DriveSync-Stream --webdav-url "http://127.0.0.1:47832/dav/"',
        windows_webdav: 'net use Z: "http://192.168.1.42:47832/dav/"',
        macos_finder: 'open "http://127.0.0.1:47832/dav/"',
        pcsx2_guide: 'Monte via WebDAV e abra a ISO PS2 no PCSX2.',
        ps2_opl_lan: 'PS2 OPL na LAN: 192.168.1.42:47832',
      },
    }),
    startStream: vi.fn().mockResolvedValue({
      running: true,
      port: 47832,
      bindLan: true,
      hasPin: false,
      baseUrl: 'http://127.0.0.1:47832',
      lanUrls: ['http://192.168.1.42:47832'],
      webdavUrl: 'http://127.0.0.1:47832/dav/',
      bytesServed: 0,
      rangeRequests: 0,
      cacheHits: 0,
      cacheMisses: 0,
      cacheBytes: 0,
      cacheMaxBytes: 256 * 1024 * 1024,
      activeStreams: 0,
    }),
    stopStream: vi.fn().mockResolvedValue({
      running: false,
      port: 47832,
      bindLan: false,
      hasPin: false,
      baseUrl: 'http://127.0.0.1:47832',
      lanUrls: [],
      webdavUrl: 'http://127.0.0.1:47832/dav/',
      bytesServed: 0,
      rangeRequests: 0,
      cacheHits: 0,
      cacheMisses: 0,
      cacheBytes: 0,
      cacheMaxBytes: 256 * 1024 * 1024,
      activeStreams: 0,
    }),
    listStreamFiles: vi.fn().mockResolvedValue([
      {
        folderId: 'master-1',
        folderName: 'Drive Master Equipe',
        name: 'ShadowOfTheColossus.iso',
        relativePath: 'PS2/ShadowOfTheColossus.iso',
        extension: '.iso',
        category: 'game_iso',
        sizeBytes: 2_400_000_000,
        localAvailable: true,
        cloudAvailable: true,
        remoteFileId: 'drive-iso-1',
        localPath: '/home/brendha/Master/PS2/ShadowOfTheColossus.iso',
        streamUrl: 'http://127.0.0.1:47832/files/master-1/PS2/ShadowOfTheColossus.iso',
        webdavUrl: 'http://127.0.0.1:47832/dav/master-1/PS2/ShadowOfTheColossus.iso',
      },
    ]),
    prefetchStreamFile: vi.fn().mockResolvedValue({
      fileId: 'drive-iso-1',
      blocksLoaded: 2,
      bytesLoaded: 2 * 1024 * 1024,
    }),
    createStreamShareLink: vi.fn().mockResolvedValue({
      token: 'tok-abc123',
      folderId: 'master-1',
      relativePath: 'PS2/ShadowOfTheColossus.iso',
      fileName: 'ShadowOfTheColossus.iso',
      url: 'http://127.0.0.1:47832/share/tok-abc123',
      lanUrl: 'http://192.168.1.42:47832/share/tok-abc123',
      expiresAt: '2026-11-27T04:00:00Z',
      qrSvg: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 21 21"><rect width="21" height="21" fill="#fff"/></svg>',
    }),
    listStreamEmulators: vi.fn().mockResolvedValue([
      {
        id: 'pcsx2',
        name: 'PCSX2 (PlayStation 2)',
        binary: 'pcsx2-qt',
        path: '/usr/bin/pcsx2-qt',
        installed: true,
        category: 'emulator',
        extensions: ['.iso', '.chd'],
        guide: 'Monte via WebDAV e abra o .iso/.chd no PCSX2.',
        sampleCommand: 'pcsx2-qt ~/DriveSync-Stream/PS2/jogo.iso',
      },
    ]),
    launchStreamEmulator: vi.fn().mockResolvedValue({ launched: true }),
    playStreamItem: vi.fn().mockResolvedValue({
      launched: true,
      mode: 'cloud_fuse',
      cloudOnly: true,
      emulatorId: 'pcsx2',
      emulatorName: 'PCSX2 (PlayStation 2)',
      folderId: 'master-1',
      folderName: 'Pasta Equipe',
      fileName: 'ShadowOfTheColossus.iso',
      target: '/tmp/cloud-drive/master-1/PS2/ShadowOfTheColossus.iso',
      message: 'PCSX2 aberto 100% na nuvem — ShadowOfTheColossus.iso',
    }),
    setStreamFileCloudOnly: vi.fn().mockResolvedValue({
      folderId: 'master-1',
      relativePath: 'PS2/ShadowOfTheColossus.iso',
      remoteFileId: 'drive-iso-1',
      freedBytes: 2_400_000_000,
      cloudOnly: true,
    }),
    clearStreamCache: vi.fn().mockResolvedValue({
      running: true,
      port: 47832,
      bindLan: true,
      hasPin: false,
      baseUrl: 'http://127.0.0.1:47832',
      lanUrls: ['http://192.168.1.42:47832'],
      webdavUrl: 'http://127.0.0.1:47832/dav/',
      bytesServed: 42 * 1024 * 1024,
      rangeRequests: 128,
      cacheHits: 0,
      cacheMisses: 0,
      cacheBytes: 0,
      cacheMaxBytes: 256 * 1024 * 1024,
      activeStreams: 0,
    }),
    // Modo Gamer Live, Perfis de Jogadores, Snapshots & Kit Pendrive
    getGamerOverview: vi.fn().mockResolvedValue({
      initialized: true,
      libraryPath: '/home/brendha/Jogos',
      folderId: 'jogos-1',
      maxFileBytes: LARGE_LIBRARY_MAX_UPLOAD_BYTES,
      allowLargeFiles: true,
      activePlayerId: 'player-brendha',
      activePlayerName: 'Brendha',
      profiles: [
        {
          id: 'player-brendha',
          name: 'Brendha',
          slug: 'brendha',
          avatarColor: '#2563EB',
          savePath: '/home/brendha/Jogos/Saves/brendha',
          fileCount: 5,
          totalBytes: 4 * 1024 * 1024,
          active: true,
          createdAt: '2026-11-27T01:00:00Z',
        },
        {
          id: 'player-lucas',
          name: 'Lucas',
          slug: 'lucas',
          avatarColor: '#15803D',
          savePath: '/home/brendha/Jogos/Saves/lucas',
          fileCount: 2,
          totalBytes: 1024 * 1024,
          active: false,
          createdAt: '2026-11-27T02:00:00Z',
        },
      ],
      libraryFiles: [
        {
          name: 'SuperTuxKart-portable.7z',
          relativePath: 'Biblioteca/SuperTuxKart-portable.7z',
          extension: '.7z',
          sizeBytes: 680 * 1024 * 1024,
          modifiedAt: '2026-11-27T03:00:00Z',
        },
      ],
      freeGames: [
        {
          id: 'supertuxkart',
          name: 'SuperTuxKart',
          genre: 'Corrida',
          license: 'GPLv3 (Open-Source)',
          approxSize: '680 MB',
          platforms: ['windows', 'linux', 'macos', 'android'],
          description: 'Corrida arcade 3D gratuita e open-source com suporte a multiplayer local.',
          officialUrl: 'https://supertuxkart.net/',
          downloadUrl: 'https://supertuxkart.net/Download',
        },
        {
          id: '0ad',
          name: '0 A.D.',
          genre: 'Estratégia (RTS)',
          license: 'GPLv2+ (Open-Source)',
          approxSize: '1,4 GB',
          platforms: ['windows', 'linux', 'macos'],
          description: 'Jogo de estratégia em tempo real histórico 100% livre e gratuito.',
          officialUrl: 'https://play0ad.com/',
        },
      ],
      officialEmulators: [
        {
          id: 'pcsx2',
          name: 'PCSX2',
          systems: 'PlayStation 2',
          license: 'GPLv3',
          platforms: ['windows', 'linux', 'macos'],
          description: 'Emulador oficial de PlayStation 2 com modo portátil via arquivo portable.ini.',
          officialUrl: 'https://pcsx2.net/',
          portableTip: 'Crie um arquivo vazio portable.ini na pasta do executável.',
        },
        {
          id: 'retroarch',
          name: 'RetroArch',
          systems: 'Multi-sistema (libretro)',
          license: 'GPLv3',
          platforms: ['windows', 'linux', 'macos', 'android'],
          description: 'Frontend oficial multi-sistema com gerenciamento centralizado de saves.',
          officialUrl: 'https://www.retroarch.com/',
          portableTip: 'Aponte o diretório de saves para Saves/<seu-perfil>/.',
        },
      ],
    } satisfies GamerOverview),
    initGamerLibrary: vi.fn().mockResolvedValue({
      initialized: true,
      libraryPath: '/home/brendha/Jogos',
      folderId: 'jogos-1',
      maxFileBytes: LARGE_LIBRARY_MAX_UPLOAD_BYTES,
      allowLargeFiles: true,
      activePlayerId: 'player-brendha',
      activePlayerName: 'Brendha',
      profiles: [],
      libraryFiles: [],
      freeGames: [],
      officialEmulators: [],
    } satisfies GamerOverview),
    listGamerProfiles: vi.fn().mockResolvedValue([]),
    createGamerProfile: vi.fn().mockImplementation(async (name: string, avatarColor = '#2563EB') => ({
      id: `player-${name.toLowerCase()}`,
      name,
      slug: name.toLowerCase(),
      avatarColor,
      savePath: `/home/brendha/Jogos/Saves/${name.toLowerCase()}`,
      fileCount: 0,
      totalBytes: 0,
      active: false,
      createdAt: '2026-11-27T04:00:00Z',
    } satisfies PlayerProfile)),
    deleteGamerProfile: vi.fn().mockResolvedValue({ deleted: true }),
    activateGamerProfile: vi.fn().mockImplementation(async (playerId: string) => ({
      activePlayerId: playerId,
      profile: {
        id: playerId,
        name: playerId === 'player-lucas' ? 'Lucas' : 'Brendha',
        slug: playerId === 'player-lucas' ? 'lucas' : 'brendha',
        avatarColor: '#15803D',
        savePath: `/home/brendha/Jogos/Saves/${playerId === 'player-lucas' ? 'lucas' : 'brendha'}`,
        fileCount: 2,
        totalBytes: 1024 * 1024,
        active: true,
        createdAt: '2026-11-27T02:00:00Z',
      },
    })),
    listGamerSaveSnapshots: vi.fn().mockResolvedValue([
      {
        id: 'snap-20261127-1',
        playerId: 'player-brendha',
        playerName: 'Brendha',
        label: 'Antes da fase final',
        fileCount: 5,
        totalBytes: 4 * 1024 * 1024,
        createdAt: '2026-11-27T03:30:00Z',
        path: '/home/brendha/Jogos/Saves/brendha/.snapshots/snap-20261127-1',
      },
    ] satisfies SaveSnapshot[]),
    createGamerSaveSnapshot: vi.fn().mockImplementation(async (playerId: string, label?: string) => ({
      id: 'snap-20261127-2',
      playerId,
      playerName: 'Brendha',
      label: label || 'Snapshot manual',
      fileCount: 5,
      totalBytes: 4 * 1024 * 1024,
      createdAt: '2026-11-27T04:10:00Z',
      path: '/home/brendha/Jogos/Saves/brendha/.snapshots/snap-20261127-2',
    } satisfies SaveSnapshot)),
    restoreGamerSaveSnapshot: vi.fn().mockResolvedValue({
      restoredFiles: 5,
      backupSnapshotId: 'pre-restore-20261127',
    }),
    buildGamerUsbKit: vi.fn().mockResolvedValue({
      kitPath: '/media/PENDRIVE/DriveSync-Gamer-Kit',
      manifestPath: '/media/PENDRIVE/DriveSync-Gamer-Kit/kit-manifest.json',
      scriptsCreated: ['Iniciar-DriveSync-Gamer.bat', 'iniciar-drivesync-gamer.sh'],
      binariesCopied: ['drivesync-daemon'],
      seedFilesCopied: 3,
      seedBytesCopied: 12 * 1024 * 1024,
      warnings: ['Binário Windows não encontrado localmente; baixe na página de Releases.'],
      createdAt: '2026-11-27T04:15:00Z',
    }),
    // Ferramentas, Cofre, Quarentena, Busca, Ignore, Integridade, Tags, Backup & Diagnóstico
    searchFiles: vi.fn().mockResolvedValue([
      {
        folderId: 'master-1',
        folderName: 'Drive Master Equipe',
        name: 'relatorio-2026.pdf',
        relativePath: 'docs/relatorio-2026.pdf',
        localPath: '/home/brendha/Master/docs/relatorio-2026.pdf',
        extension: '.pdf',
        sizeBytes: 512_000,
        source: 'both',
      },
    ]),
    findDuplicates: vi.fn().mockResolvedValue({ groups: [], totalReclaimableBytes: 0 }),
    analyzeStorage: vi.fn().mockResolvedValue({
      totalBytes: 2_500_000_000,
      totalFiles: 12,
      byFolder: [
        {
          folderId: 'master-1',
          folderName: 'Drive Master Equipe',
          localPath: '/home/brendha/Master',
          fileCount: 12,
          totalBytes: 2_500_000_000,
        },
      ],
      byCategory: [{ category: 'Jogos/ISOs', fileCount: 1, totalBytes: 2_400_000_000 }],
      largestFiles: [],
    }),
    listQuarantine: vi.fn().mockResolvedValue([]),
    restoreQuarantine: vi.fn().mockResolvedValue({ restoredPath: 'restaurado.txt' }),
    purgeQuarantine: vi.fn().mockResolvedValue({ removedCount: 0, freedBytes: 0 }),
    vaultEncrypt: vi.fn().mockResolvedValue({ outputPath: '/tmp/doc.pdf.dsvault', sizeBytes: 4096 }),
    vaultDecrypt: vi.fn().mockResolvedValue({ outputPath: '/tmp/doc.pdf', sizeBytes: 4000 }),
    getFolderIgnore: vi.fn().mockResolvedValue({ folderId: 'master-1', content: '*.tmp\n' }),
    saveFolderIgnore: vi.fn().mockResolvedValue({ saved: true }),
    verifyFolderIntegrity: vi.fn().mockResolvedValue({
      folderId: 'master-1',
      folderName: 'Drive Master Equipe',
      checkedCount: 10,
      okCount: 10,
      modifiedCount: 0,
      missingCount: 0,
      corruptedCount: 0,
      untrackedCount: 0,
      issues: [],
      verifiedAt: '2026-11-27T01:00:00Z',
    }),
    listTags: vi.fn().mockResolvedValue([]),
    saveTag: vi.fn().mockResolvedValue({
      id: 'tag-1',
      folderId: 'master-1',
      relativePath: 'docs/relatorio-2026.pdf',
      tag: 'importante',
      pinned: true,
    }),
    deleteTag: vi.fn().mockResolvedValue({ deleted: true }),
    exportBackup: vi.fn().mockResolvedValue({
      version: '0.8.0',
      exportedAt: '2026-11-27T01:00:00Z',
      settings: snapshot.settings,
      folders: snapshot.folders,
      webhooks: [],
      tags: [],
    }),
    importBackup: vi.fn().mockResolvedValue({ imported: { folders: 1, webhooks: 0, tags: 0 } }),
    getDiagnostics: vi.fn().mockResolvedValue({
      version: '0.8.0',
      os: 'linux',
      arch: 'amd64',
      goVersion: 'go1.24.0',
      uptimeSeconds: 3720,
      startedAt: '2026-11-27T00:00:00Z',
      memoryProfile: 'ultra_light',
      gameMode: false,
      quietHoursActive: false,
      heapAllocBytes: 9 * 1024 * 1024,
      heapSysBytes: 18 * 1024 * 1024,
      totalAllocBytes: 40 * 1024 * 1024,
      rssBytes: 22 * 1024 * 1024,
      numGoroutines: 18,
      numCpu: 8,
      sqlitePath: '/home/brendha/.local/share/drivesync/drivesync.db',
      sqliteBytes: 512 * 1024,
      streamCacheBytes: 18 * 1024 * 1024,
      streamRunning: true,
      foldersCount: 1,
      lanInterfaces: [{ name: 'eth0', ip: '192.168.1.42', kind: 'lan', isMesh: false }],
    }),
    compactDatabase: vi.fn().mockResolvedValue({
      beforeBytes: 512 * 1024,
      afterBytes: 256 * 1024,
      savedBytes: 256 * 1024,
    }),
    setGameMode: vi.fn().mockImplementation(async (enabled: boolean) => ({
      ...snapshot.settings,
      gameMode: enabled,
    })),
    setMemoryProfile: vi.fn().mockImplementation(async (profile: string) => ({
      ...snapshot.settings,
      memoryProfile: profile,
    })),
  } as unknown as DaemonClient;
}

const sampleSnapshot: DaemonSnapshot = {
  account: {
    connected: true,
    email: 'brendha@gmail.com',
    displayName: 'Brendha',
    authSource: 'oauth_pkce',
    hasCustomOAuthClient: true,
  },
  settings: {
    deviceId: 'dev-arch',
    deviceName: 'Arch Desktop',
    maxUploadBytes: MAX_UPLOAD_BYTES,
    pollIntervalSeconds: 45,
    startOnBoot: false,
    minimizeToTray: true,
    enableWaybarBridge: true,
    defaultOnRemoteDelete: 'keep_local',
    memoryProfile: 'ultra_light',
    gameMode: false,
  },
  folders: [
    {
      id: 'master-1',
      name: 'Drive Master Equipe',
      localPath: '/home/brendha/Master',
      remoteFolderId: 'gdrive-master-id',
      remoteFolderName: 'Master-Equipe',
      kind: 'master',
      direction: 'bidirectional',
      onRemoteDelete: 'keep_local',
      onLocalDelete: 'ignore',
      senderPolicy: {
        mode: 'blocklist',
        unknownSenderAction: 'block',
        rules: [
          { email: 'joao@gmail.com', displayName: 'João', allowed: true },
          { email: 'luiz@gmail.com', displayName: 'Luiz', allowed: false },
        ],
      },
      paused: false,
      createdAt: '2026-11-17T12:00:00Z',
    },
  ],
  runtime: {
    'master-1': {
      folderId: 'master-1',
      status: 'warning',
      message: 'Sincronizado (1 arquivo acima de 4 GB bloqueado)',
      blocked4gbCount: 1,
      ignoredSenderCount: 1,
      keptLocalCount: 2,
      syncedFilesCount: 10,
    },
  },
  devices: [
    {
      deviceId: 'dev-arch',
      deviceName: 'Arch Desktop',
      platform: 'linux',
      arch: 'amd64',
      appVersion: '0.1.0',
      accountEmail: 'brendha@gmail.com',
      syncMode: 'bidirectional',
      folderId: 'master-1',
      status: 'online',
      lastSeenAt: '2026-11-17T12:05:00Z',
      isCurrentDevice: true,
    },
    {
      deviceId: 'dev-win11',
      deviceName: 'Notebook Windows 11',
      platform: 'windows',
      arch: 'amd64',
      appVersion: '0.8.0',
      accountEmail: 'brendha@gmail.com',
      syncMode: 'bidirectional',
      folderId: 'master-1',
      status: 'online',
      lastSeenAt: '2026-11-17T12:04:00Z',
    },
    {
      deviceId: 'dev-other-user',
      deviceName: 'PC Secreto de Terceiro',
      platform: 'linux',
      arch: 'amd64',
      appVersion: '0.8.0',
      accountEmail: 'joao@gmail.com',
      syncMode: 'receive_only',
      folderId: 'master-1',
      status: 'online',
      lastSeenAt: '2026-11-17T12:03:00Z',
    },
  ],
  knownSenders: [
    { folderId: 'master-1', email: 'joao@gmail.com', displayName: 'João', lastSeenAt: '2026-11-17T12:00:00Z' },
    { folderId: 'master-1', email: 'luiz@gmail.com', displayName: 'Luiz', lastSeenAt: '2026-11-17T12:00:00Z' },
  ],
  blockedFiles: [
    {
      id: 1,
      folderId: 'master-1',
      folderName: 'Drive Master Equipe',
      relativePath: 'video-bruto.mkv',
      localPath: '/home/brendha/Master/video-bruto.mkv',
      fileSizeBytes: 5 * 1024 * 1024 * 1024,
      reason: 'exceeds_4gb',
      detail: 'Excede o limite de 4 GB por upload.',
      detectedAt: '2026-11-17T12:05:00Z',
    },
  ],
  recentActivity: [],
  discoveredFolders: [
    {
      remoteFolderId: 'gdrive-celular-1',
      remoteFolderName: 'Fotos Celular',
      kind: 'personal',
      shortCode: 'DS-CEL1-2026',
      ownerEmail: 'brendha@gmail.com',
      ownerName: 'Brendha',
      canWrite: true,
      deviceNames: ['Galaxy S24'],
      onRemoteDelete: 'keep_local',
      onLocalDelete: 'ignore',
      direction: 'bidirectional',
    },
  ],
};

describe('App UI DriveSync', () => {
  it('renderiza pasta Master, alerta de 4 GB, dispositivos e alternância de remetentes', async () => {
    (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const mockClient = createMockClient(sampleSnapshot);

    await act(async () => {
      root.render(<App overrideClient={mockClient} />);
    });

    expect(container.textContent).toContain('Drive Master Equipe');
    expect(container.textContent).toContain('Pastas da sua conta em outros dispositivos (1)');
    expect(container.textContent).toContain('Fotos Celular');
    expect(container.textContent).toContain('Escolher onde salvar todas');
    expect(container.textContent).toContain('video-bruto.mkv');
    expect(container.textContent).toContain('4 GB');

    // Abre a pasta dentro do próprio app para visualizar e adicionar arquivos
    const openBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
      b.textContent?.includes('Abrir pasta'),
    );
    expect(openBtn).toBeDefined();
    await act(async () => {
      openBtn!.click();
    });
    expect(container.textContent).toContain('Adicionar Arquivos');
    expect(container.textContent).toContain('relatorio.pdf');
    expect(container.textContent).toContain('Enviando agora...');
    expect(container.textContent).toContain('Enviado por: João');

    const closeModalBtn = container.querySelector<HTMLButtonElement>('button[aria-label="Fechar"]');
    await act(async () => {
      closeModalBtn?.click();
    });

    // Navega para Dispositivos & Pessoas
    const navButtons = Array.from(container.querySelectorAll<HTMLButtonElement>('button.nav-btn'));
    const devicesBtn = navButtons.find((b) => b.textContent?.includes('Dispositivos'));
    expect(devicesBtn).toBeDefined();

    await act(async () => {
      devicesBtn!.click();
    });
    await waitForText(container, 'Notebook Windows 11');

    expect(container.textContent).toContain('Notebook Windows 11');
    expect(container.textContent).not.toContain('PC Secreto de Terceiro');
    expect(container.textContent).toContain('João');
    expect(container.textContent).toContain('Luiz');

    // Navega para Serviços e valida conectores Google Drive + GitHub + proteção .gitignore + Hub Multi-Nuvem
    const servicesBtn = navButtons.find((b) => b.textContent?.includes('Serviços'));
    expect(servicesBtn).toBeDefined();
    await act(async () => {
      servicesBtn!.click();
    });
    await waitForText(container, 'Serviços & Integrações');
    await waitForText(container, 'MinIO Casa');
    expect(container.textContent).toContain('Serviços & Integrações');
    expect(container.textContent).toContain('GitHub + Branches');
    expect(container.textContent).toContain('Proteção automática .gitignore');
    expect(container.textContent).toContain('Conectores Multi-Nuvem');
    expect(container.textContent).toContain('MinIO Casa');
    expect(container.textContent).toContain('Remotes Rclone detectados');
    expect(container.textContent).toContain('Tailscale Mesh');
    expect(container.textContent).toContain('Discord Equipe');

    // Navega para Configurações e confirma card de atualização + Perfil de Memória + Quiet Hours
    const settingsBtn = navButtons.find((b) => b.textContent?.includes('Configurações'));
    expect(settingsBtn).toBeDefined();
    await act(async () => {
      settingsBtn!.click();
    });
    await waitForText(container, 'Atualização do Aplicativo');
    expect(container.textContent).toContain('Atualização do Aplicativo');
    expect(container.textContent).toContain('Verificar atualizações');
    expect(container.textContent).toContain('Perfil de Memória & Modo Jogo');
    expect(container.textContent).toContain('Ultra-Leve');
    expect(container.textContent).toContain('Limitador de Banda');

    await act(async () => {
      root.unmount();
    });
    container.remove();
  });

  it('avisa quando há atualização disponível e inicia atualização em 1 clique', async () => {
    (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const mockClient = createMockClient(sampleSnapshot);
    const installUpdate = vi.fn().mockResolvedValue({
      started: true,
      mode: 'appimage_relaunch',
      detail: 'Reiniciando...',
    });
    const uninstallApp = vi.fn().mockResolvedValue({
      started: true,
      detail: 'Desinstalação iniciada.',
    });

    window.driveSyncDesktop = {
      getDaemonConnection: vi.fn(),
      selectLocalFolder: vi.fn(),
      selectFilesToAdd: vi.fn(),
      selectFoldersToAdd: vi.fn(),
      getDroppedFilePaths: vi.fn(() => []),
      openExternalUrl: vi.fn(),
      openPathInExplorer: vi.fn(),
      setAutoStart: vi.fn(),
      getPlatformInfo: () => ({ platform: 'linux', arch: 'x64' }),
      checkForUpdates: vi.fn().mockResolvedValue({
        currentVersion: '0.4.0',
        latestVersion: '0.5.0',
        hasUpdate: true,
        releaseUrl: 'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/tag/v0.5.0',
        downloadUrl: 'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/download/v0.5.0/DriveSync-Linux-x64.AppImage',
        assetName: 'DriveSync-Linux-x64.AppImage',
        assetSizeBytes: 122358540,
        checkedAt: '2026-11-18T04:00:00Z',
      }),
      installUpdate,
      onUpdateAvailable: () => () => {},
      uninstallApp,
    };

    try {
      await act(async () => {
        root.render(<App overrideClient={mockClient} />);
      });
      await act(async () => {});

      expect(container.textContent).toContain('Nova atualização disponível: v0.5.0');
      const updateBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Atualizar agora'),
      );
      expect(updateBtn).toBeDefined();
      await act(async () => {
        updateBtn!.click();
      });
      expect(installUpdate).toHaveBeenCalledWith(
        'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/download/v0.5.0/DriveSync-Linux-x64.AppImage',
      );

      // Abre Configurações e valida o fluxo de desinstalação com confirmação
      const settingsBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button.nav-btn')).find((b) =>
        b.textContent?.includes('Configurações'),
      );
      await act(async () => {
        settingsBtn!.click();
      });
      await waitForText(container, 'Desinstalar DriveSync');
      expect(container.textContent).toContain('Desinstalar DriveSync');
      const uninstallBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Desinstalar aplicativo'),
      );
      expect(uninstallBtn).toBeDefined();
      await act(async () => {
        uninstallBtn!.click();
      });
      const confirmBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Confirmar desinstalação'),
      );
      expect(confirmBtn).toBeDefined();
      await act(async () => {
        confirmBtn!.click();
      });
      expect(uninstallApp).toHaveBeenCalledWith({ purgeData: false });
    } finally {
      delete window.driveSyncDesktop;
      await act(async () => {
        root.unmount();
      });
      container.remove();
    }
  });

  it('exibe painel gráfico de branches, commits, projeto detectado e votação de merge (≥3 votos)', async () => {
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const mockClient = createMockClient(sampleSnapshot);

    try {
      await act(async () => {
        root.render(<App overrideClient={mockClient} />);
      });
      await act(async () => {});

      const graphBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button.nav-btn')).find((b) =>
        b.textContent?.includes('Grafo & Branches'),
      );
      expect(graphBtn).toBeDefined();
      await act(async () => {
        graphBtn!.click();
      });
      await waitForText(container, 'Branch & Commit Diagram');

      expect(container.textContent).toContain('Branch & Commit Diagram');
      expect(container.textContent).toContain('Projeto detectado (Node.js / TypeScript)');
      expect(container.textContent).toContain('João + Luiz');
      expect(container.textContent).toContain('Main exige ≥ 3 votos únicos');
      expect(container.textContent).toContain('Votos: 2/3');

      // Seleciona o Merge Request no canvas e registra 3º voto de aprovação
      const mrCard = container.querySelector<HTMLElement>('.lm-mr-node');
      expect(mrCard).toBeDefined();
      await act(async () => {
        mrCard!.click();
      });
      expect(container.textContent).toContain('DETALHES DO MERGE');
      const approveBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Aprovar (Votar a favor)'),
      );
      expect(approveBtn).toBeDefined();
      await act(async () => {
        approveBtn!.click();
      });
      expect(mockClient.voteMergeRequest).toHaveBeenCalledWith('master-1', 'mr-12345678', {
        decision: 'approve',
        autoExecute: true,
      });
    } finally {
      await act(async () => {
        root.unmount();
      });
      container.remove();
    }
  });

  it('mantém DriveSync focado em Google Drive + GitHub (sem Jogos/Streaming), navega em Ferramentas (Diagnóstico RAM) e Paleta Ctrl+K', async () => {
    (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const mockClient = createMockClient(sampleSnapshot);

    try {
      await act(async () => {
        root.render(<App overrideClient={mockClient} />);
      });
      await act(async () => {});

      const navLabels = Array.from(container.querySelectorAll<HTMLButtonElement>('aside button.nav-btn')).map(
        (b) => b.textContent?.replace(/\d+$/, '').trim(),
      );
      expect(navLabels).toEqual([
        'Pastas',
        'Grafo & Branches',
        'Ferramentas',
        'Serviços',
        'Meus Dispositivos',
        'Atividade',
        'Configurações',
      ]);
      expect(navLabels).not.toContain('Jogos');
      expect(navLabels).not.toContain('Streaming');

      // 1. Ferramentas -> Diagnóstico & Backup -> Compactar banco SQLite
      const toolsBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button.nav-btn')).find((b) =>
        b.textContent?.includes('Ferramentas'),
      );
      expect(toolsBtn).toBeDefined();
      await act(async () => {
        toolsBtn!.click();
      });
      await waitForText(container, 'Ferramentas & Segurança');
      expect(container.textContent).toContain('Cofre AES-256');
      expect(container.textContent).toContain('Quarentena');

      const diagSubTab = Array.from(container.querySelectorAll<HTMLButtonElement>('button.subtab-btn')).find((b) =>
        b.textContent?.includes('Diagnóstico & Backup'),
      );
      expect(diagSubTab).toBeDefined();
      await act(async () => {
        diagSubTab!.click();
      });
      await waitForText(container, 'Diagnóstico de RAM & Motor Go');
      expect(container.textContent).toContain('18 goroutines');

      const compactBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Compactar banco SQLite'),
      );
      expect(compactBtn).toBeDefined();
      await act(async () => {
        compactBtn!.click();
      });
      expect(mockClient.compactDatabase).toHaveBeenCalledTimes(1);

      // 2. Paleta de Comandos via atalho Ctrl+K -> aciona sincronização geral
      await act(async () => {
        window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }));
      });
      await waitForText(container, 'Comandos e navegação');
      expect(container.textContent).toContain('Sincronizar todas as pastas agora');
      expect(container.textContent).not.toContain('Ir para Streaming & Jogos');

      const syncAllAction = Array.from(container.querySelectorAll<HTMLButtonElement>('button.cmd-item')).find((b) =>
        b.textContent?.includes('Sincronizar todas as pastas agora'),
      );
      expect(syncAllAction).toBeDefined();
      await act(async () => {
        syncAllAction!.click();
      });
      expect(mockClient.syncNow).toHaveBeenCalledTimes(1);
    } finally {
      await act(async () => {
        root.unmount();
      });
      container.remove();
    }
  });

  it('opera Modo Gamer Live e toggle Biblioteca Grande 32 GB (IFCloud Jogos + Opções DriveSync)', async () => {
    (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const mockClient = createMockClient(sampleSnapshot);
    const prevBridge = window.driveSyncDesktop;

    const setInputValue = (el: HTMLInputElement, value: string) => {
      const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set;
      setter?.call(el, value);
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
    };

    try {
      // 1. Toggle Modo Biblioteca Grande (32 GB) nas Opções da pasta no DriveSync
      await act(async () => {
        root.render(<App overrideClient={mockClient} />);
      });
      await act(async () => {});

      const optionsBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
        b.textContent?.includes('Opções'),
      );
      expect(optionsBtn).toBeDefined();
      await act(async () => {
        optionsBtn!.click();
      });
      await waitForText(container, 'Modo Biblioteca Grande');
      const largeToggle = container.querySelector<HTMLInputElement>('#folder-allow-large-files');
      expect(largeToggle).not.toBeNull();
      expect(largeToggle?.checked).toBe(false);

      await act(async () => {
        largeToggle!.click();
      });
      expect(largeToggle?.checked).toBe(true);

      const saveFolderBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('button')).find(
        (b) => b.textContent?.trim() === 'Salvar',
      );
      expect(saveFolderBtn).toBeDefined();
      await act(async () => {
        saveFolderBtn!.click();
      });
      expect(mockClient.updateSyncFolder).toHaveBeenCalledWith(
        expect.objectContaining({
          id: 'master-1',
          allowLargeFiles: true,
          maxFileBytes: LARGE_LIBRARY_MAX_UPLOAD_BYTES,
        }),
      );

      // 2. No aplicativo distinto IFCloud: opera aba Jogos -> Gamer Live, Saves & Pendrive
      window.driveSyncDesktop = {
        getDaemonConnection: vi.fn(),
        selectLocalFolder: vi.fn(),
        selectFilesToAdd: vi.fn(),
        selectFoldersToAdd: vi.fn(),
        getDroppedFilePaths: vi.fn(() => []),
        openExternalUrl: vi.fn(),
        openPathInExplorer: vi.fn(),
        setAutoStart: vi.fn(),
        getPlatformInfo: () => ({ platform: 'linux', arch: 'x64' }),
        checkForUpdates: vi.fn(),
        installUpdate: vi.fn(),
        onUpdateAvailable: () => () => {},
        uninstallApp: vi.fn(),
        getEditionInfo: vi.fn().mockResolvedValue({
          edition: 'ifcloud',
          appName: 'IFCloud',
          gamesRoot: '/local/Jogos',
          dataDir: '/local/data',
          playerName: 'brendha',
        }),
      };

      const ifcloudContainer = document.createElement('div');
      document.body.appendChild(ifcloudContainer);
      const ifcloudRoot = createRoot(ifcloudContainer);
      try {
        await act(async () => {
          ifcloudRoot.render(<App overrideClient={mockClient} />);
        });
        await waitForText(ifcloudContainer, 'IFCloud • Sem Login');
        await waitForText(ifcloudContainer, 'Gamer Live, Saves & Pendrive');

        const gamerTab = Array.from(ifcloudContainer.querySelectorAll<HTMLButtonElement>('button[role="tab"]')).find(
          (b) => b.textContent?.includes('Gamer Live, Saves & Pendrive'),
        );
        expect(gamerTab).toBeDefined();
        await act(async () => {
          gamerTab!.click();
        });
        await waitForText(ifcloudContainer, 'Biblioteca Jogos (Modo até 32 GB)');
        await waitForText(ifcloudContainer, 'SuperTuxKart-portable.7z');

        expect(ifcloudContainer.textContent).toContain('Limite efetivo: 32 GB');
        expect(ifcloudContainer.textContent).toContain('Saves/brendha/');
        expect(ifcloudContainer.textContent).toContain('Saves/lucas/');
        expect(ifcloudContainer.textContent).toContain('Antes da fase final');
        expect(ifcloudContainer.textContent).toContain('SuperTuxKart');
        expect(ifcloudContainer.textContent).toContain('0 A.D.');
        expect(ifcloudContainer.textContent).toContain('RetroArch');

        // 3. Ativar perfil Lucas
        const activateBtn = Array.from(ifcloudContainer.querySelectorAll<HTMLButtonElement>('button')).find(
          (b) => b.textContent?.trim() === 'Ativar',
        );
        expect(activateBtn).toBeDefined();
        await act(async () => {
          activateBtn!.click();
        });
        expect(mockClient.activateGamerProfile).toHaveBeenCalledWith('player-lucas');

        // 4. Criar novo perfil Sofia
        const newProfileInput = ifcloudContainer.querySelector<HTMLInputElement>('#gamer-new-profile-name');
        expect(newProfileInput).not.toBeNull();
        await act(async () => {
          setInputValue(newProfileInput!, 'Sofia');
        });
        const createProfileBtn = Array.from(ifcloudContainer.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
          b.textContent?.includes('Criar perfil'),
        );
        expect(createProfileBtn).toBeDefined();
        await act(async () => {
          createProfileBtn!.click();
        });
        expect(mockClient.createGamerProfile).toHaveBeenCalledWith('Sofia', '#2563EB');

        // 5. Criar e restaurar snapshot de save
        const snapInput = ifcloudContainer.querySelector<HTMLInputElement>('#gamer-snapshot-label');
        expect(snapInput).not.toBeNull();
        await act(async () => {
          setInputValue(snapInput!, 'Checkpoint Arena');
        });
        const createSnapBtn = Array.from(ifcloudContainer.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
          b.textContent?.includes('Criar snapshot'),
        );
        expect(createSnapBtn).toBeDefined();
        await act(async () => {
          createSnapBtn!.click();
        });
        expect(mockClient.createGamerSaveSnapshot).toHaveBeenCalledWith(
          expect.any(String),
          'Checkpoint Arena',
        );

        const restoreSnapBtn = Array.from(ifcloudContainer.querySelectorAll<HTMLButtonElement>('button')).find(
          (b) => b.textContent?.trim() === 'Restaurar',
        );
        expect(restoreSnapBtn).toBeDefined();
        await act(async () => {
          restoreSnapBtn!.click();
        });
        expect(mockClient.restoreGamerSaveSnapshot).toHaveBeenCalledWith(
          'player-brendha',
          'snap-20261127-1',
        );
        await waitForText(ifcloudContainer, 'pre-restore-20261127');

        // 6. Gerar Kit Pendrive Portátil
        const usbTargetInput = ifcloudContainer.querySelector<HTMLInputElement>('#gamer-usb-target');
        const usbShareInput = ifcloudContainer.querySelector<HTMLInputElement>('#gamer-usb-share');
        expect(usbTargetInput).not.toBeNull();
        expect(usbShareInput).not.toBeNull();
        await act(async () => {
          setInputValue(usbTargetInput!, '/media/PENDRIVE');
          setInputValue(usbShareInput!, 'DS-JOGO-2026');
        });
        const buildKitBtn = Array.from(ifcloudContainer.querySelectorAll<HTMLButtonElement>('button')).find((b) =>
          b.textContent?.includes('Gerar Kit Pendrive'),
        );
        expect(buildKitBtn).toBeDefined();
        await act(async () => {
          buildKitBtn!.click();
        });
        expect(mockClient.buildGamerUsbKit).toHaveBeenCalledWith({
          targetDir: '/media/PENDRIVE',
          shareCode: 'DS-JOGO-2026',
          includeSeed: true,
          includeSaves: true,
        });
        await waitForText(ifcloudContainer, '/media/PENDRIVE/DriveSync-Gamer-Kit');
        expect(ifcloudContainer.textContent).toContain('Iniciar-DriveSync-Gamer.bat');
        expect(ifcloudContainer.textContent).toContain('drivesync-daemon');

        // 7. Filtro rápido do catálogo gratuito
        const catalogSearchInput = ifcloudContainer.querySelector<HTMLInputElement>('#gamer-catalog-search');
        expect(catalogSearchInput).not.toBeNull();
        await act(async () => {
          setInputValue(catalogSearchInput!, '0 A.D.');
        });
        expect(ifcloudContainer.textContent).toContain('0 A.D.');
        expect(ifcloudContainer.textContent).not.toContain('Corrida arcade 3D gratuita');
      } finally {
        await act(async () => {
          ifcloudRoot.unmount();
        });
        ifcloudContainer.remove();
      }
    } finally {
      if (prevBridge) {
        window.driveSyncDesktop = prevBridge;
      } else {
        delete window.driveSyncDesktop;
      }
      await act(async () => {
        root.unmount();
      });
      container.remove();
    }
  });

  it('renderiza modo IFCloud simplificado (Jogos, Emuladores e Configurações) sem login e sem atualização', async () => {
    (globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;
    const container = document.createElement('div');
    document.body.appendChild(container);
    const root = createRoot(container);
    const mockClient = createMockClient(sampleSnapshot);
    const checkForUpdates = vi.fn();
    const launchProgram = vi.fn().mockResolvedValue({ launched: true });
    const prevBridge = window.driveSyncDesktop;

    window.driveSyncDesktop = {
      getDaemonConnection: vi.fn(),
      selectLocalFolder: vi.fn(),
      selectFilesToAdd: vi.fn(),
      selectFoldersToAdd: vi.fn(),
      getDroppedFilePaths: vi.fn(() => []),
      openExternalUrl: vi.fn(),
      openPathInExplorer: vi.fn(),
      setAutoStart: vi.fn(),
      getPlatformInfo: () => ({ platform: 'win32', arch: 'x64' }),
      checkForUpdates,
      installUpdate: vi.fn(),
      onUpdateAvailable: () => () => {},
      uninstallApp: vi.fn(),
      getEditionInfo: vi.fn().mockResolvedValue({
        edition: 'ifcloud',
        appName: 'IFCloud',
        gamesRoot: '/local/Jogos',
        dataDir: '/local/data',
        playerName: 'jogador',
      }),
      getFirmwareStatus: vi.fn().mockResolvedValue([
        { label: 'PS2 (PCSX2 BIOS)', ready: true },
        { label: 'PS1 (DuckStation BIOS)', ready: false },
        { label: 'Switch (Ryujinx Keys)', ready: true },
        { label: 'PS3 (RPCS3 Firmware)', ready: false },
      ]),
      launchProgram,
    };

    try {
      await act(async () => {
        root.render(<App overrideClient={mockClient} />);
      });
      await waitForText(container, 'IFCloud • Sem Login');
      await waitForText(container, 'Biblioteca de Jogos');

      const navButtons = Array.from(container.querySelectorAll<HTMLButtonElement>('aside .nav-btn')).map(
        (b) => b.textContent?.trim(),
      );
      expect(navButtons).toEqual(['Jogos', 'Emuladores', 'Configurações']);
      expect(container.textContent).not.toContain('Grafo & Branches');
      expect(container.textContent).not.toContain('Ferramentas');
      expect(container.textContent).not.toContain('Serviços');
      expect(container.textContent).not.toContain('Meus Dispositivos');
      expect(container.textContent).not.toContain('Comandos');
      expect(container.textContent).not.toContain('Conectar Google Drive');
      expect(container.textContent).not.toContain('Compartilhar biblioteca');
      expect(container.textContent).not.toContain('Configurações avançadas — Servidor LAN');
      expect(checkForUpdates).not.toHaveBeenCalled();

      const emusBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('aside .nav-btn')).find(
        (b) => b.textContent?.trim() === 'Emuladores',
      );
      expect(emusBtn).toBeDefined();
      await act(async () => {
        emusBtn!.click();
      });
      await waitForText(container, 'Emuladores & BIOS');
      expect(container.textContent).toContain('PS2 (PCSX2 BIOS)');
      expect(container.textContent).toContain('Switch (Ryujinx Keys)');

      const settingsBtn = Array.from(container.querySelectorAll<HTMLButtonElement>('aside .nav-btn')).find(
        (b) => b.textContent?.trim() === 'Configurações',
      );
      expect(settingsBtn).toBeDefined();
      await act(async () => {
        settingsBtn!.click();
      });
      await waitForText(container, 'Configurações do IFCloud');
      expect(container.textContent).toContain('/local/Jogos');
    } finally {
      if (prevBridge) {
        window.driveSyncDesktop = prevBridge;
      } else {
        delete window.driveSyncDesktop;
      }
      await act(async () => {
        root.unmount();
      });
      container.remove();
    }
  });
});
