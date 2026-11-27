#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

INSTALL_DIR="$HOME/Applications/DriveSync"
ENGINE_DEST="$INSTALL_DIR/bin/drivesyncd"
INSTALL_BIN="$HOME/.local/bin/drivesync"
UNINSTALL_BIN="$HOME/.local/bin/drivesync-uninstall"
LAUNCH_AGENT_DIR="$HOME/Library/LaunchAgents"
LAUNCH_AGENT_PLIST="$LAUNCH_AGENT_DIR/com.drivesync.daemon.plist"
LOG_DIR="$HOME/Library/Logs/DriveSync"
DATA_DIR="$HOME/Library/Application Support/DriveSync"

RAW_ARCH="$(uname -m)"
case "$RAW_ARCH" in
  arm64|aarch64)
    MAC_GOARCH="arm64"
    MAC_BIN_SUBDIR="mac-arm64"
    ;;
  x86_64|amd64)
    MAC_GOARCH="amd64"
    MAC_BIN_SUBDIR="mac-x64"
    ;;
  *)
    echo "ERRO: Arquitetura macOS não suportada: $RAW_ARCH" >&2
    exit 1
    ;;
esac

if ! command -v go >/dev/null 2>&1; then
  echo "ERRO: Go não encontrado no PATH. Instale com 'brew install go'." >&2
  exit 1
fi

echo "[1/4] Compilando motor drivesyncd para macOS (darwin/$MAC_GOARCH)..."
bash "$REPO_ROOT/packaging/scripts/build-engine.sh" "darwin-$MAC_GOARCH"

BUILT_ENGINE="$REPO_ROOT/apps/desktop/resources/bin/$MAC_BIN_SUBDIR/drivesyncd"
if [[ ! -f "$BUILT_ENGINE" ]]; then
  BUILT_ENGINE="$REPO_ROOT/apps/desktop/resources/bin/mac/drivesyncd"
fi

echo "[2/4] Instalando arquivos em $INSTALL_DIR e CLI em $INSTALL_BIN..."
if [[ "$(uname -s)" == "Darwin" ]] && [[ -f "$LAUNCH_AGENT_PLIST" ]]; then
  launchctl unload "$LAUNCH_AGENT_PLIST" >/dev/null 2>&1 || true
fi
pkill -TERM -f "$HOME/Applications/DriveSync/bin/[d]rivesyncd" >/dev/null 2>&1 || true
sleep 0.4

mkdir -p "$INSTALL_DIR/bin" "$INSTALL_DIR/build" "$(dirname "$INSTALL_BIN")" "$LAUNCH_AGENT_DIR" "$LOG_DIR" "$DATA_DIR"
cp "$BUILT_ENGINE" "$ENGINE_DEST"
chmod +x "$ENGINE_DEST"
if [[ -f "$REPO_ROOT/apps/desktop/build/icon.png" ]]; then
  cp "$REPO_ROOT/apps/desktop/build/icon.png" "$INSTALL_DIR/build/icon.png"
fi

# Opcionalmente copia bundle Electron se o usuário já compilou a UI desktop
if [[ -d "$REPO_ROOT/apps/desktop/dist" && -d "$REPO_ROOT/apps/desktop/dist-electron" ]]; then
  rm -rf "$INSTALL_DIR/dist" "$INSTALL_DIR/dist-electron"
  cp -r "$REPO_ROOT/apps/desktop/dist" "$INSTALL_DIR/"
  cp -r "$REPO_ROOT/apps/desktop/dist-electron" "$INSTALL_DIR/"
  cp "$REPO_ROOT/apps/desktop/package.json" "$INSTALL_DIR/"
fi

cat > "$UNINSTALL_BIN" <<EOF
#!/usr/bin/env bash
set -euo pipefail
PURGE_DATA=0
for arg in "\$@"; do
  case "\$arg" in
    --purge|--purge-data) PURGE_DATA=1 ;;
  esac
done
if [[ "\$(uname -s)" == "Darwin" ]] && [[ -f "$LAUNCH_AGENT_PLIST" ]]; then
  launchctl unload "$LAUNCH_AGENT_PLIST" >/dev/null 2>&1 || true
fi
pkill -TERM -f "$HOME/Applications/DriveSync/bin/[d]rivesyncd" >/dev/null 2>&1 || true
rm -f "$LAUNCH_AGENT_PLIST" "$INSTALL_BIN" "$UNINSTALL_BIN"
rm -rf "$INSTALL_DIR" "$HOME/Applications/DriveSync.app"
if [[ "\$PURGE_DATA" -eq 1 ]]; then
  rm -rf "$DATA_DIR" "$LOG_DIR"
fi
echo "DriveSync removido com sucesso do macOS (suas pastas sincronizadas permanecem intactas)."
EOF
chmod +x "$UNINSTALL_BIN"

cat > "$INSTALL_BIN" <<EOF
#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$INSTALL_DIR"
ENGINE_BIN="$ENGINE_DEST"
PLIST_PATH="$LAUNCH_AGENT_PLIST"
STATE_FILE="\${DRIVESYNC_DATA_DIR:-$DATA_DIR}/daemon.json"

export DRIVESYNC_ENGINE_BIN="\$ENGINE_BIN"
export GOMEMLIMIT="\${GOMEMLIMIT:-48MiB}"
export GOGC="\${GOGC:-30}"

case "\${1:-}" in
  --uninstall|--uninstall-cli)
    exec "$UNINSTALL_BIN"
    ;;
  --purge-cli)
    exec "$UNINSTALL_BIN" --purge
    ;;
  --daemon)
    exec "\$ENGINE_BIN" --port 0 --auto-token
    ;;
  --status)
    if [[ -f "\$STATE_FILE" ]]; then
      cat "\$STATE_FILE"
      echo
    else
      echo "DriveSync daemon não está em execução (arquivo de estado ausente)."
    fi
    exit 0
    ;;
  --stop)
    if [[ "\$(uname -s)" == "Darwin" ]] && [[ -f "\$PLIST_PATH" ]]; then
      launchctl unload "\$PLIST_PATH" >/dev/null 2>&1 || true
    fi
    pkill -TERM -f "$HOME/Applications/DriveSync/bin/[d]rivesyncd" >/dev/null 2>&1 || true
    echo "Motor DriveSync encerrado."
    exit 0
    ;;
esac

if [[ -d "/Applications/DriveSync.app" ]]; then
  open -a "/Applications/DriveSync.app" --args "\$@"
  exit 0
fi

if [[ -d "$HOME/Applications/DriveSync.app" ]]; then
  open -a "$HOME/Applications/DriveSync.app" --args "\$@"
  exit 0
fi

if command -v electron >/dev/null 2>&1 && [[ -f "\$APP_DIR/package.json" ]]; then
  exec electron "\$APP_DIR" "\$@"
fi

echo "Iniciando motor drivesyncd em segundo plano (GOMEMLIMIT=\$GOMEMLIMIT)..."
if [[ "\$(uname -s)" == "Darwin" ]] && [[ -f "\$PLIST_PATH" ]]; then
  launchctl load -w "\$PLIST_PATH" >/dev/null 2>&1 || true
  echo "LaunchAgent ativo: \$PLIST_PATH"
else
  nohup "\$ENGINE_BIN" --port 0 --auto-token </dev/null >/dev/null 2>&1 &
fi
EOF
chmod +x "$INSTALL_BIN"

echo "[3/4] Criando LaunchAgent leve em $LAUNCH_AGENT_PLIST (GOMEMLIMIT=48MiB, < 25 MiB RAM típico)..."
cat > "$LAUNCH_AGENT_PLIST" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
  <dict>
    <key>Label</key>
    <string>com.drivesync.daemon</string>
    <key>ProgramArguments</key>
    <array>
      <string>$ENGINE_DEST</string>
      <string>--port</string>
      <string>0</string>
      <string>--auto-token</string>
    </array>
    <key>EnvironmentVariables</key>
    <dict>
      <key>GOMEMLIMIT</key>
      <string>48MiB</string>
      <key>GOGC</key>
      <string>30</string>
    </dict>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <dict>
      <key>SuccessfulExit</key>
      <false/>
    </dict>
    <key>ProcessType</key>
    <string>Background</string>
    <key>LowPriorityIO</key>
    <true/>
    <key>StandardOutPath</key>
    <string>$LOG_DIR/daemon.out.log</string>
    <key>StandardErrorPath</key>
    <string>$LOG_DIR/daemon.err.log</string>
  </dict>
</plist>
EOF

echo "[4/4] Ativando serviço em segundo plano..."
if [[ "$(uname -s)" == "Darwin" ]]; then
  launchctl load -w "$LAUNCH_AGENT_PLIST" >/dev/null 2>&1 || true
else
  echo "  (Aviso: executado fora do macOS — LaunchAgent salvo, mas launchctl não foi invocado.)"
fi

echo
echo "Instalação local do DriveSync no macOS concluída!"
echo "  Motor instalado: $ENGINE_DEST (darwin/$MAC_GOARCH)"
echo "  CLI:             $INSTALL_BIN"
echo "  Desinstalador:   $UNINSTALL_BIN"
echo "  LaunchAgent:     $LAUNCH_AGENT_PLIST (GOMEMLIMIT=48MiB, < 25 MiB RAM em repouso)"
echo
if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
  echo "Dica: adicione ~/.local/bin ao seu PATH (~/.zshrc):"
  echo "  export PATH=\"\$HOME/.local/bin:\$PATH\""
  echo
fi
echo "Streaming de jogos/vídeos via WebDAV no Finder (macOS):"
echo "  1. Ative o servidor de Streaming no DriveSync (porta padrão 8787)."
echo "  2. No Finder, pressione Cmd+K (Ir -> Conectar ao Servidor)."
echo "  3. Informe: http://127.0.0.1:8787/webdav/"
echo "     (ou http://<IP-LOCAL>:8787/webdav/ a partir de outro Mac na rede)."
echo "  4. Se tiver definido PIN no DriveSync, conecte como usuário 'drivesync' e use o PIN como senha."
echo "  5. O volume montado aparecerá no Finder pronto para VLC, IINA, PCSX2 e outros emuladores."
