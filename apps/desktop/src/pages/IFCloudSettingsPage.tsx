import React, { useState } from 'react';
import { Check, Trash2 } from 'lucide-react';
import type { DaemonSnapshot, MemoryProfile } from '@drivesync/shared';
import type { DaemonClient } from '../api/daemonClient';
import type { EditionInfo } from '../types/global';

interface Props {
  client: DaemonClient;
  snapshot: DaemonSnapshot;
  edition: EditionInfo | null;
  onRefresh: () => Promise<void> | void;
}

/** Configurações leves do IFCloud (mesmas do app nativo Linux): sem conta Google Drive. */
export const IFCloudSettingsPage: React.FC<Props> = ({ client, snapshot, edition, onRefresh }) => {
  const st = snapshot.settings;
  const [deviceName, setDeviceName] = useState(st.deviceName || '');
  const [memoryProfile, setMemoryProfile] = useState<MemoryProfile>(
    (st.memoryProfile as MemoryProfile) || ('ultra_light' as MemoryProfile),
  );
  const [gameMode, setGameMode] = useState(Boolean(st.gameMode));
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<{ text: string; error?: boolean } | null>(null);

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setNotice(null);
    try {
      await client.updateSettings({
        ...st,
        deviceName: deviceName.trim() || 'IFCloud PC',
        memoryProfile,
        gameMode,
      });
      setNotice({ text: 'Configurações do IFCloud salvas.' });
      await onRefresh();
    } catch (err) {
      setNotice({ text: err instanceof Error ? err.message : String(err), error: true });
    } finally {
      setBusy(false);
    }
  };

  const clearCache = async () => {
    setBusy(true);
    setNotice(null);
    try {
      await client.clearStreamCache();
      setNotice({ text: 'Cache local de streaming limpo com sucesso.' });
    } catch (err) {
      setNotice({ text: err instanceof Error ? err.message : String(err), error: true });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="page-header">
        <div>
          <h1 className="page-title">Configurações do {edition?.appName || 'IFCloud'}</h1>
          <p className="page-subtitle">
            Configurações leves focadas em desempenho, jogos e cache local (sem conta Google Drive).
          </p>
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

      <form className="card" onSubmit={(e) => void save(e)}>
        <div className="form-group">
          <label className="form-label" htmlFor="ifc-device-name">
            Nome deste PC:
          </label>
          <input
            id="ifc-device-name"
            className="input"
            value={deviceName}
            onChange={(e) => setDeviceName(e.target.value)}
          />
        </div>

        <div className="form-group">
          <label className="form-label" htmlFor="ifc-mem-profile">
            Perfil de Memória:
          </label>
          <select
            id="ifc-mem-profile"
            className="select"
            value={memoryProfile}
            onChange={(e) => setMemoryProfile(e.target.value as MemoryProfile)}
          >
            <option value="ultra_light">Ultra-leve (mínimo de RAM — recomendado)</option>
            <option value="balanced">Balanceado (equilíbrio RAM/velocidade)</option>
            <option value="performance">Desempenho (máxima velocidade de cache)</option>
          </select>
        </div>

        <label className="row-inline" style={{ cursor: 'pointer', marginBottom: 12 }}>
          <input type="checkbox" checked={gameMode} onChange={(e) => setGameMode(e.target.checked)} />
          Modo Jogo (prioridade máxima para emuladores e jogos)
        </label>

        <div style={{ fontSize: 12, color: 'var(--text-muted)', marginBottom: 14, lineHeight: 1.6 }}>
          <div>
            <strong>Pasta local de jogos:</strong> {edition?.gamesRoot || 'Automática'}
          </div>
          <div>
            <strong>Dados locais:</strong> {edition?.dataDir || 'Automático'}
          </div>
        </div>

        <div className="row-inline" style={{ gap: 8 }}>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            <Check size={14} /> Salvar
          </button>
          <button type="button" className="btn" disabled={busy} onClick={() => void clearCache()}>
            <Trash2 size={14} /> Limpar cache de jogos
          </button>
        </div>
      </form>
    </div>
  );
};
