#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

INSTALL_APP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/drivesync/app"
INSTALL_BIN="$HOME/.local/bin/drivesync"
UNINSTALL_BIN="$HOME/.local/bin/drivesync-uninstall"
DESKTOP_FILE="${XDG_DATA_HOME:-$HOME/.local/share}/applications/drivesync.desktop"
ICON_FILE="${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/512x512/apps/drivesync.png"
XDG_DATA_ROOT="${XDG_DATA_HOME:-$HOME/.local/share}"
XDG_CFG_ROOT="${XDG_CONFIG_HOME:-$HOME/.config}"

HAS_NATIVE_TRAY=0
if command -v gcc >/dev/null 2>&1 && pkg-config --exists gtk+-3.0 appindicator3-0.1 2>/dev/null; then
  HAS_NATIVE_TRAY=1
fi
HAS_NATIVE_UI=0
if python3 -c "import gi; gi.require_version('Gtk', '3.0'); from gi.repository import Gtk" >/dev/null 2>&1; then
  HAS_NATIVE_UI=1
fi
HAS_ELECTRON=0
if command -v electron >/dev/null 2>&1; then
  HAS_ELECTRON=1
fi

if [ "$HAS_NATIVE_UI" -eq 0 ] && [ "$HAS_ELECTRON" -eq 0 ]; then
  echo "ERRO: Instale GTK3/PyGObject (python-gobject gtk3) ou electron para executar a interface." >&2
  exit 1
fi

echo "[1/5] Compilando motor drivesyncd (Linux)..."
bash "$REPO_ROOT/packaging/scripts/build-engine.sh" current

echo "[2/5] Compilando bandeja nativa C ultra-leve..."
mkdir -p "$REPO_ROOT/apps/native-linux/bin"
if [ "$HAS_NATIVE_TRAY" -eq 1 ]; then
  gcc -O2 -Wall -Wextra \
    "$REPO_ROOT/apps/native-linux/tray.c" \
    -o "$REPO_ROOT/apps/native-linux/bin/drivesync-tray" \
    $(pkg-config --cflags --libs gtk+-3.0 appindicator3-0.1)
fi

if [ "$HAS_ELECTRON" -eq 1 ]; then
  echo "[3/5] Compilando bundles Electron/Web (fallback opcional --electron)..."
  (
    cd "$REPO_ROOT"
    npm run build --workspace=@drivesync/shared
    npm run build --workspace=@drivesync/desktop
  )
else
  echo "[3/5] Electron não instalado; usando apenas modo nativo GTK3 ultra-leve."
fi

echo "[4/5] Instalando arquivos em $INSTALL_APP_DIR..."
pkill -TERM -f "drivesync_ui\\.py" >/dev/null 2>&1 || true
pkill -TERM -f "/.local/share/drivesync/app/bin/[d]rivesync-tray" >/dev/null 2>&1 || true
pkill -TERM -f "/.local/share/drivesync/app/bin/[d]rivesyncd" >/dev/null 2>&1 || true
pkill -TERM -f "electron.*\\.local/share/drivesync/[a]pp" >/dev/null 2>&1 || true
sleep 0.6
rm -rf "$INSTALL_APP_DIR"
mkdir -p "$INSTALL_APP_DIR/bin" "$INSTALL_APP_DIR/build" "$INSTALL_APP_DIR/native" "$(dirname "$INSTALL_BIN")" "$(dirname "$DESKTOP_FILE")" "$(dirname "$ICON_FILE")"

cp "$REPO_ROOT/apps/desktop/build/icon.png" "$INSTALL_APP_DIR/build/icon.png"
cp "$REPO_ROOT/apps/desktop/resources/bin/linux/drivesyncd" "$INSTALL_APP_DIR/bin/drivesyncd"
chmod +x "$INSTALL_APP_DIR/bin/drivesyncd"

if [ "$HAS_NATIVE_TRAY" -eq 1 ]; then
  cp "$REPO_ROOT/apps/native-linux/bin/drivesync-tray" "$INSTALL_APP_DIR/bin/drivesync-tray"
  chmod +x "$INSTALL_APP_DIR/bin/drivesync-tray"
fi

cp "$REPO_ROOT/apps/native-linux/daemon_client.py" "$INSTALL_APP_DIR/native/daemon_client.py"
cp "$REPO_ROOT/apps/native-linux/icons.py" "$INSTALL_APP_DIR/native/icons.py"
cp "$REPO_ROOT/apps/native-linux/graph_canvas.py" "$INSTALL_APP_DIR/native/graph_canvas.py"
cp "$REPO_ROOT/apps/native-linux/panels_extended.py" "$INSTALL_APP_DIR/native/panels_extended.py"
cp "$REPO_ROOT/apps/native-linux/drivesync_ui.py" "$INSTALL_APP_DIR/native/drivesync_ui.py"
chmod +x "$INSTALL_APP_DIR/native/drivesync_ui.py"

if [ "$HAS_ELECTRON" -eq 1 ] && [ -d "$REPO_ROOT/apps/desktop/dist" ]; then
  cp -r "$REPO_ROOT/apps/desktop/dist" "$INSTALL_APP_DIR/"
  cp -r "$REPO_ROOT/apps/desktop/dist-electron" "$INSTALL_APP_DIR/"
  cp "$REPO_ROOT/apps/desktop/package.json" "$INSTALL_APP_DIR/"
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
pkill -TERM -f "drivesync_ui\\.py" >/dev/null 2>&1 || true
pkill -TERM -f "/.local/share/drivesync/app/bin/[d]rivesync-tray" >/dev/null 2>&1 || true
pkill -TERM -f "/.local/share/drivesync/app/bin/[d]rivesyncd" >/dev/null 2>&1 || true
pkill -TERM -f "/.local/share/drivesync/[a]pp" >/dev/null 2>&1 || true
rm -rf "$XDG_DATA_ROOT/drivesync"
rm -f "$INSTALL_BIN" "$UNINSTALL_BIN" "$DESKTOP_FILE" "$ICON_FILE" "$XDG_CFG_ROOT/autostart/drivesync.desktop"
if [ "\$PURGE_DATA" -eq 1 ]; then
  rm -rf "$XDG_CFG_ROOT/DriveSync"
fi
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$XDG_DATA_ROOT/applications" >/dev/null 2>&1 || true
fi
if command -v notify-send >/dev/null 2>&1; then
  notify-send "DriveSync desinstalado" "O aplicativo foi removido. Suas pastas sincronizadas permanecem intactas." >/dev/null 2>&1 || true
fi
echo "DriveSync removido com sucesso (suas pastas sincronizadas permanecem intactas)."
EOF
chmod +x "$UNINSTALL_BIN"

cat > "$INSTALL_BIN" <<EOF
#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$INSTALL_APP_DIR"
ENGINE_BIN="\$APP_DIR/bin/drivesyncd"
TRAY_BIN="\$APP_DIR/bin/drivesync-tray"
UI_SCRIPT="\$APP_DIR/native/drivesync_ui.py"
STATE_FILE="\${DRIVESYNC_DATA_DIR:-\${XDG_CONFIG_HOME:-\$HOME/.config}/DriveSync}/daemon.json"
ICON_PATH="$ICON_FILE"

export DRIVESYNC_ENGINE_BIN="\$ENGINE_BIN"
export DRIVESYNC_LAUNCHER="$INSTALL_BIN"
export DRIVESYNC_ICON="\$ICON_PATH"
export GOMEMLIMIT="\${GOMEMLIMIT:-48MiB}"
export GOGC="\${GOGC:-30}"

MODE="window"
for arg in "\$@"; do
  case "\$arg" in
    --uninstall|--uninstall-cli) exec "$UNINSTALL_BIN" ;;
    --purge-cli) exec "$UNINSTALL_BIN" --purge ;;
    --minimized|--tray) MODE="tray" ;;
    --window) MODE="window" ;;
    --electron) MODE="electron" ;;
  esac
done

if [ "\$MODE" = "electron" ]; then
  exec electron --ozone-platform-hint=auto --class=DriveSync "\$APP_DIR" "\$@"
fi

is_daemon_alive() {
  [ -f "\$STATE_FILE" ] || return 1
  local pid
  pid="\$(sed -n 's/.*"pid"[[:space:]]*:[[:space:]]*\\([0-9][0-9]*\\).*/\\1/p' "\$STATE_FILE" | head -n1)"
  [ -n "\$pid" ] && kill -0 "\$pid" 2>/dev/null
}

start_daemon_if_needed() {
  if ! is_daemon_alive; then
    nohup "\$ENGINE_BIN" --port 0 --auto-token </dev/null >/dev/null 2>&1 &
    for _ in \$(seq 1 40); do
      is_daemon_alive && break
      sleep 0.1
    done
  fi
}

start_tray_if_needed() {
  if [ -x "\$TRAY_BIN" ] && ! pgrep -f "/.local/share/drivesync/app/bin/[d]rivesync-tray" >/dev/null 2>&1; then
    nohup "\$TRAY_BIN" </dev/null >/dev/null 2>&1 &
  fi
}

start_daemon_if_needed
start_tray_if_needed

if [ "\$MODE" = "tray" ]; then
  exit 0
fi

if [ -f "\$UI_SCRIPT" ] && python3 -c "import gi; gi.require_version('Gtk', '3.0'); from gi.repository import Gtk" >/dev/null 2>&1; then
  exec python3 "\$UI_SCRIPT"
fi

exec electron --ozone-platform-hint=auto --class=DriveSync "\$APP_DIR" "\$@"
EOF
chmod +x "$INSTALL_BIN"

echo "[5/5] Registrando ícone e atalho do menu ($DESKTOP_FILE)..."
cp "$REPO_ROOT/apps/desktop/build/icon.png" "$ICON_FILE"
cat > "$DESKTOP_FILE" <<EOF
[Desktop Entry]
Type=Application
Name=DriveSync
GenericName=Sincronizador Google Drive
Comment=Sincronização simples com Google Drive, modo Master e trava de 4 GB (Nativo Ultra-Leve)
Exec=$INSTALL_BIN %U
Icon=$ICON_FILE
Terminal=false
Categories=Network;FileTransfer;Utility;
StartupWMClass=drivesync_ui.py
StartupNotify=true
Actions=Uninstall;

[Desktop Action Uninstall]
Name=Desinstalar DriveSync
Exec=$INSTALL_BIN --uninstall
Icon=user-trash
EOF

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$(dirname "$DESKTOP_FILE")" >/dev/null 2>&1 || true
fi

echo "Instalação concluída (Modo Nativo Ultra-Leve GTK3 + Go)!"
echo "  Executável:    $INSTALL_BIN"
echo "  Desinstalador: $UNINSTALL_BIN"
echo "  Atalho:        $DESKTOP_FILE"
echo "  Bandeja leve:  drivesync --minimized"
echo "  Janela nativa: drivesync"
