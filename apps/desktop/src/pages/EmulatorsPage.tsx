import React, { useCallback, useEffect, useState } from 'react';
import { Cpu, Gamepad2, Play, RefreshCw } from 'lucide-react';
import type { DaemonClient, EmulatorInfo } from '../api/daemonClient';

interface Props {
  client: DaemonClient;
}

interface FirmwareCheck {
  label: string;
  ready: boolean;
}

let emulatorsCache: EmulatorInfo[] | null = null;

/** Aba leve de Emuladores & BIOS da edição IFCloud (mesma do app nativo Linux). */
export const EmulatorsPage: React.FC<Props> = ({ client }) => {
  const [emus, setEmus] = useState<EmulatorInfo[]>(emulatorsCache ?? []);
  const [firmware, setFirmware] = useState<FirmwareCheck[]>([]);
  const [loading, setLoading] = useState(!emulatorsCache);
  const [notice, setNotice] = useState<{ text: string; error?: boolean } | null>(null);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      const [list, fw] = await Promise.all([
        client.listStreamEmulators(),
        window.driveSyncDesktop?.getFirmwareStatus?.() ?? Promise.resolve([] as FirmwareCheck[]),
      ]);
      emulatorsCache = list;
      setEmus(list);
      setFirmware(fw);
    } catch (err) {
      setNotice({ text: err instanceof Error ? err.message : String(err), error: true });
    } finally {
      setLoading(false);
    }
  }, [client]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const openEmu = async (emu: EmulatorInfo) => {
    if (!emu.path) return;
    try {
      if (window.driveSyncDesktop?.launchProgram) {
        await window.driveSyncDesktop.launchProgram(emu.path);
      } else {
        await window.driveSyncDesktop?.openPathInExplorer(emu.path);
      }
      setNotice({ text: `Abrindo ${emu.name}...` });
    } catch (err) {
      setNotice({
        text: `Não foi possível abrir ${emu.name}: ${err instanceof Error ? err.message : String(err)}`,
        error: true,
      });
    }
  };

  let filtered = emus.filter((e) => (e.category || 'emulator') === 'emulator');
  if (filtered.length === 0) filtered = emus;
  const installedCount = filtered.filter((e) => e.installed).length;

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Emuladores &amp; BIOS</h1>
          <p className="page-subtitle">
            Emuladores portáteis pré-configurados no disco local, prontos para rodar jogos em 1 clique.
          </p>
        </div>
        <div className="row-inline">
          <button type="button" className="btn btn-sm" disabled={loading} onClick={() => void reload()}>
            <RefreshCw size={14} /> Atualizar
          </button>
        </div>
      </div>

      {notice && (
        <div
          className="card"
          style={{
            borderColor: notice.error ? 'var(--danger)' : 'var(--primary)',
            marginBottom: 14,
            fontSize: 13,
          }}
        >
          {notice.text}
        </div>
      )}

      <div className="card">
        <strong style={{ display: 'block', marginBottom: 10 }}>Status de BIOS e Firmwares</strong>
        <div className="row-inline" style={{ flexWrap: 'wrap', gap: 8 }}>
          {(firmware.length
            ? firmware
            : [
                { label: 'PS2 (PCSX2 BIOS)', ready: false },
                { label: 'PS1 (DuckStation BIOS)', ready: false },
                { label: 'Switch (Ryujinx Keys)', ready: false },
                { label: 'PS3 (RPCS3 Firmware)', ready: false },
              ]
          ).map((fw) => (
            <span key={fw.label} className="folder-path-pill row-inline" style={{ gap: 6 }}>
              {fw.label}
              <span className={`badge ${fw.ready ? 'badge-ok' : 'badge-muted'}`}>
                {fw.ready ? 'Pronto' : 'Pendente'}
              </span>
            </span>
          ))}
        </div>
      </div>

      <div className="card">
        <strong style={{ display: 'block', marginBottom: 10 }}>
          Emuladores Detectados{emus.length ? ` (${installedCount}/${filtered.length} prontos)` : ''}
        </strong>
        {loading && emus.length === 0 ? (
          <div className="empty-state">Carregando emuladores...</div>
        ) : filtered.length === 0 ? (
          <div className="empty-state">Nenhum emulador detectado neste computador.</div>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
            {filtered.map((e) => (
              <div
                key={e.id}
                className="list-row row-inline"
                style={{ justifyContent: 'space-between', gap: 10, padding: '8px 4px' }}
              >
                <div className="row-inline" style={{ gap: 10, minWidth: 0, flex: 1 }}>
                  <Gamepad2
                    size={16}
                    color={e.installed ? 'var(--primary)' : 'var(--text-muted)'}
                    style={{ flexShrink: 0 }}
                  />
                  <div style={{ minWidth: 0 }}>
                    <div className="row-inline" style={{ gap: 6, flexWrap: 'wrap' }}>
                      <strong>{e.name}</strong>
                      <span className={`badge ${e.installed ? 'badge-ok' : 'badge-muted'}`}>
                        {e.installed ? 'Pronto' : 'Não instalado'}
                      </span>
                      {e.extensions?.length ? (
                        <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                          {e.extensions.join(' ')}
                        </span>
                      ) : null}
                    </div>
                    {e.path && (
                      <div
                        style={{
                          fontSize: 12,
                          color: 'var(--text-muted)',
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          whiteSpace: 'nowrap',
                        }}
                        title={e.path}
                      >
                        {e.path}
                      </div>
                    )}
                  </div>
                </div>
                {e.installed && e.path && (
                  <button type="button" className="btn btn-primary btn-sm" onClick={() => void openEmu(e)}>
                    <Play size={13} /> Abrir
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      <p style={{ fontSize: 12, color: 'var(--text-muted)' }} className="row-inline">
        <Cpu size={13} /> Emuladores copiados para a pasta Emuladores-Portateis do kit são detectados automaticamente.
      </p>
    </div>
  );
};
