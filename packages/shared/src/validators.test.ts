import { describe, expect, it } from 'vitest';
import {
  APP_VERSION,
  LARGE_LIBRARY_MAX_UPLOAD_BYTES,
  MAX_UPLOAD_BYTES,
  computeAndroidVersionCode,
  formatBytes,
  formatStoragePath,
  isFolderUploadWithinLimit,
  isNewerVersionAvailable,
  isSenderAllowed,
  isUploadWithinLimit,
  normalizeSemVer,
  compareSemVer,
  parseFolderCodeOrLink,
  parseGitHubReleaseForPlatform,
  validateCreateFolderInput,
} from './index.js';
import type { SenderPolicy } from './types.js';

describe('regras compartilhadas DriveSync', () => {
  it('impõe teto de 4 GiB para uploads', () => {
    expect(isUploadWithinLimit(0)).toBe(true);
    expect(isUploadWithinLimit(MAX_UPLOAD_BYTES)).toBe(true);
    expect(isUploadWithinLimit(MAX_UPLOAD_BYTES + 1)).toBe(false);
    expect(isUploadWithinLimit(-1)).toBe(false);
  });

  it('valida limite por pasta: 4 GiB padrão e até 32 GiB com allowLargeFiles', () => {
    expect(LARGE_LIBRARY_MAX_UPLOAD_BYTES).toBe(32 * 1024 * 1024 * 1024);

    // Padrão (allowLargeFiles desativado): mantém teto rígido de 4 GiB
    expect(isFolderUploadWithinLimit(0)).toBe(true);
    expect(isFolderUploadWithinLimit(MAX_UPLOAD_BYTES)).toBe(true);
    expect(isFolderUploadWithinLimit(MAX_UPLOAD_BYTES + 1)).toBe(false);
    expect(isFolderUploadWithinLimit(MAX_UPLOAD_BYTES + 1, false, LARGE_LIBRARY_MAX_UPLOAD_BYTES)).toBe(
      false,
    );

    // Modo Biblioteca Grande (allowLargeFiles: true): aceita até 32 GiB
    expect(isFolderUploadWithinLimit(MAX_UPLOAD_BYTES + 1, true)).toBe(true);
    expect(isFolderUploadWithinLimit(LARGE_LIBRARY_MAX_UPLOAD_BYTES, true)).toBe(true);
    expect(isFolderUploadWithinLimit(LARGE_LIBRARY_MAX_UPLOAD_BYTES + 1, true)).toBe(false);
    expect(
      isFolderUploadWithinLimit(LARGE_LIBRARY_MAX_UPLOAD_BYTES + 1, true, 64 * 1024 * 1024 * 1024),
    ).toBe(false);

    // Limite personalizado menor por pasta continua respeitado
    const custom10GiB = 10 * 1024 * 1024 * 1024;
    expect(isFolderUploadWithinLimit(custom10GiB, true, custom10GiB)).toBe(true);
    expect(isFolderUploadWithinLimit(custom10GiB + 1, true, custom10GiB)).toBe(false);

    // Valores inválidos são rejeitados
    expect(isFolderUploadWithinLimit(-1, true)).toBe(false);
    expect(isFolderUploadWithinLimit(Number.NaN, true)).toBe(false);
    expect(isFolderUploadWithinLimit(1024, true, -10)).toBe(false);
  });

  it('formata tamanhos em português com vírgula decimal', () => {
    expect(formatBytes(500)).toBe('500 B');
    expect(formatBytes(1024 * 1024 * 2.5)).toBe('2,50 MB');
    expect(formatBytes(MAX_UPLOAD_BYTES)).toBe('4,00 GB');
  });

  it('filtra remetentes em blocklist (aceita João, bloqueia Luiz)', () => {
    const policy: SenderPolicy = {
      mode: 'blocklist',
      unknownSenderAction: 'block',
      rules: [
        { email: 'joao@gmail.com', allowed: true },
        { email: 'luiz@gmail.com', allowed: false },
      ],
    };

    expect(isSenderAllowed('JOAO@gmail.com', policy)).toBe(true);
    expect(isSenderAllowed('luiz@gmail.com', policy)).toBe(false);
    expect(isSenderAllowed('maria@gmail.com', policy)).toBe(true);
    expect(isSenderAllowed('', policy)).toBe(false);
  });

  it('filtra remetentes em allowlist estrita', () => {
    const policy: SenderPolicy = {
      mode: 'allowlist',
      unknownSenderAction: 'block',
      rules: [
        { email: 'joao@gmail.com', allowed: true },
        { email: 'luiz@gmail.com', allowed: false },
      ],
    };

    expect(isSenderAllowed('joao@gmail.com', policy)).toBe(true);
    expect(isSenderAllowed('luiz@gmail.com', policy)).toBe(false);
    expect(isSenderAllowed('desconhecido@gmail.com', policy)).toBe(false);
  });

  it('valida campos mínimos ao criar pasta conectada', () => {
    const errs = validateCreateFolderInput({
      name: '',
      localPath: '',
      remoteFolderId: '',
      remoteFolderName: '',
      kind: 'master',
      direction: 'receive_only',
      onRemoteDelete: 'keep_local',
      onLocalDelete: 'ignore',
      senderPolicy: {
        mode: 'all',
        unknownSenderAction: 'allow',
        rules: [],
      },
    });
    expect(errs).toHaveLength(3);
  });

  it('interpreta código completo DS1, link do Drive e código curto', () => {
    expect(parseFolderCodeOrLink('DS1.1AbCdEfGhIjK99.ds-4829-kp7m')).toEqual({
      kind: 'full_code',
      folderId: '1AbCdEfGhIjK99',
      shortCode: 'DS-4829-KP7M',
    });
    expect(
      parseFolderCodeOrLink('https://drive.google.com/drive/folders/1AbCdEfGhIjK99?usp=sharing'),
    ).toEqual({
      kind: 'drive_link',
      folderId: '1AbCdEfGhIjK99',
    });
    expect(parseFolderCodeOrLink('ds-4829-kp7m')).toEqual({
      kind: 'short_code',
      shortCode: 'DS-4829-KP7M',
    });
    expect(parseFolderCodeOrLink('abc')).toEqual({ kind: 'invalid' });
  });

  it('mantém versão SemVer 2.0.0 e calcula versionCode compatível com Google Play Store', () => {
    expect(APP_VERSION).toMatch(/^\d+\.\d+\.\d+$/);
    expect(computeAndroidVersionCode('0.2.0')).toBe(200);
    expect(computeAndroidVersionCode('1.2.3')).toBe(10203);
    expect(computeAndroidVersionCode(APP_VERSION)).toBeGreaterThanOrEqual(200);
  });

  it('formata URIs SAF do Android e caminhos de PC (Linux, macOS, Windows) de forma limpa', () => {
    expect(
      formatStoragePath(
        'content://com.android.externalstorage.documents/tree/primary%3ATeste%20DriveSync/document/primary%3ATeste%20DriveSync%2FTeste',
      ),
    ).toBe('Memória interna/Teste DriveSync/Teste');
    expect(formatStoragePath('/home/brendha/Master')).toBe('~/Master');
    expect(formatStoragePath('/Users/joao/Docs')).toBe('~/Docs');
    expect(formatStoragePath('/Users/joao')).toBe('~');
    expect(formatStoragePath('C:\\Users\\joao\\Documents')).toBe('~\\Documents');
    expect(formatStoragePath('')).toBe('Não definida');
  });

  it('compara versões SemVer e seleciona o instalador correto por plataforma (incluindo macOS .dmg)', () => {
    expect(normalizeSemVer('v0.5.0')).toBe('0.5.0');
    expect(compareSemVer('0.5.0', '0.4.0')).toBeGreaterThan(0);
    expect(isNewerVersionAvailable('0.4.0', 'v0.5.0')).toBe(true);
    expect(isNewerVersionAvailable('0.5.0', 'v0.5.0')).toBe(false);
    expect(isNewerVersionAvailable('0.5.0', 'v0.4.0')).toBe(false);

    const releasePayload = {
      tag_name: 'v0.5.0',
      html_url: 'https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/tag/v0.5.0',
      published_at: '2026-11-18T04:00:00Z',
      assets: [
        {
          name: 'DriveSync-Android.apk',
          browser_download_url: 'https://example.com/DriveSync-Android.apk',
          size: 4880235,
        },
        {
          name: 'DriveSync-Portable-Windows-x64.exe',
          browser_download_url: 'https://example.com/DriveSync-Portable-Windows-x64.exe',
          size: 94112000,
        },
        {
          name: 'DriveSync-Setup-Windows-x64.exe',
          browser_download_url: 'https://example.com/DriveSync-Setup-Windows-x64.exe',
          size: 97908415,
        },
        {
          name: 'DriveSync-Linux-x64.AppImage',
          browser_download_url: 'https://example.com/DriveSync-Linux-x64.AppImage',
          size: 122358540,
        },
        {
          name: 'DriveSync-macOS-arm64.dmg',
          browser_download_url: 'https://example.com/DriveSync-macOS-arm64.dmg',
          size: 108451200,
        },
      ],
    };

    const parsed = parseGitHubReleaseForPlatform(releasePayload, '0.4.0', 'android');
    expect(parsed.hasUpdate).toBe(true);
    expect(parsed.latestVersion).toBe('0.5.0');
    expect(parsed.assetName).toBe('DriveSync-Android.apk');
    expect(parsed.downloadUrl).toBe('https://example.com/DriveSync-Android.apk');

    const parsedWin = parseGitHubReleaseForPlatform(releasePayload, '0.4.0', 'windows');
    expect(parsedWin.hasUpdate).toBe(true);
    expect(parsedWin.assetName).toBe('DriveSync-Setup-Windows-x64.exe');
    expect(parsedWin.downloadUrl).toBe('https://example.com/DriveSync-Setup-Windows-x64.exe');

    const parsedMac = parseGitHubReleaseForPlatform(releasePayload, '0.4.0', 'macos');
    expect(parsedMac.hasUpdate).toBe(true);
    expect(parsedMac.latestVersion).toBe('0.5.0');
    expect(parsedMac.assetName).toBe('DriveSync-macOS-arm64.dmg');
    expect(parsedMac.downloadUrl).toBe('https://example.com/DriveSync-macOS-arm64.dmg');
    expect(parsedMac.assetSizeBytes).toBe(108451200);

    const parsedMacFallback = parseGitHubReleaseForPlatform(
      { tag_name: 'v0.9.0', assets: [] },
      '0.8.0',
      'macos',
    );
    expect(parsedMacFallback.hasUpdate).toBe(true);
    expect(parsedMacFallback.assetName).toBe('DriveSync-macOS-arm64.dmg');
    expect(parsedMacFallback.downloadUrl).toMatch(/\/DriveSync-macOS-arm64\.dmg$/);
  });
});
