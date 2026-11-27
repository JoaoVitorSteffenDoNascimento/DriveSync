#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

usage() {
  cat <<'EOF'
DriveSync — Gerador de Kit Pendrive Portátil (Modo Gamer Live)

Uso:
  bash packaging/scripts/build-usb-kit.sh [--no-build] <destino-ou-pendrive> [caminho-seed-jogos]

Argumentos:
  <destino-ou-pendrive>  Pasta ou ponto de montagem do pendrive onde será criado
                         o diretório DriveSync-USB-Kit/ (ex.: /mnt/pendrive).
  [caminho-seed-jogos]   Opcional. Pasta local de jogos/emuladores/saves que será
                         copiada para seed/Jogos/ dentro do kit portátil.

Opções:
  --no-build             Não tenta compilar binários Go automaticamente; usa apenas
                         os binários já existentes no repositório.
  -h, --help             Exibe esta ajuda.

Exemplos:
  bash packaging/scripts/build-usb-kit.sh /mnt/pendrive
  bash packaging/scripts/build-usb-kit.sh /media/usuario/USB-64GB ~/DriveSync/Jogos
EOF
}

NO_BUILD=0
POSITIONAL=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-build)
      NO_BUILD=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    --)
      shift
      while [[ $# -gt 0 ]]; do
        POSITIONAL+=("$1")
        shift
      done
      ;;
    -*)
      echo "ERRO: Opção desconhecida: $1" >&2
      echo >&2
      usage >&2
      exit 2
      ;;
    *)
      POSITIONAL+=("$1")
      shift
      ;;
  esac
done

if [[ ${#POSITIONAL[@]} -lt 1 || ${#POSITIONAL[@]} -gt 2 ]]; then
  echo "ERRO: Informe o destino do pendrive/pasta (e opcionalmente o caminho de seed de jogos)." >&2
  echo >&2
  usage >&2
  exit 2
fi

TARGET_ROOT="${POSITIONAL[0]}"
SEED_SOURCE="${POSITIONAL[1]:-}"

if [[ -n "$SEED_SOURCE" && ! -d "$SEED_SOURCE" ]]; then
  echo "ERRO: Diretório de seed de jogos não encontrado: $SEED_SOURCE" >&2
  exit 1
fi

mkdir -p "$TARGET_ROOT"
TARGET_ABS="$(cd "$TARGET_ROOT" && pwd)"
KIT_DIR="$TARGET_ABS/DriveSync-USB-Kit"

APP_VERSION="0.8.0"
if [[ -f "$REPO_ROOT/package.json" ]]; then
  PARSED_VER="$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$REPO_ROOT/package.json" | head -n1)"
  if [[ -n "$PARSED_VER" ]]; then
    APP_VERSION="$PARSED_VER"
  fi
fi

resolve_first_existing() {
  local candidate
  for candidate in "$@"; do
    if [[ -f "$candidate" ]]; then
      echo "$candidate"
      return 0
    fi
  done
  return 1
}

WIN_ENGINE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/resources/bin/win/drivesyncd.exe" \
  "$REPO_ROOT/apps/engine/bin/windows-amd64-drivesyncd.exe" \
  "$REPO_ROOT/apps/engine/bin/drivesyncd.exe" || true)"

LINUX_ENGINE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/resources/bin/linux/drivesyncd" \
  "$REPO_ROOT/apps/engine/bin/linux-amd64-drivesyncd" \
  "$REPO_ROOT/apps/engine/bin/drivesyncd" || true)"

MAC_ENGINE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/resources/bin/mac/drivesyncd" \
  "$REPO_ROOT/apps/desktop/resources/bin/mac-arm64/drivesyncd" \
  "$REPO_ROOT/apps/engine/bin/darwin-arm64-drivesyncd" || true)"

MAC_ARM64_ENGINE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/resources/bin/mac-arm64/drivesyncd" \
  "$REPO_ROOT/apps/engine/bin/darwin-arm64-drivesyncd" || true)"

MAC_X64_ENGINE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/resources/bin/mac-x64/drivesyncd" \
  "$REPO_ROOT/apps/engine/bin/darwin-amd64-drivesyncd" || true)"

if [[ "$NO_BUILD" -eq 0 ]] && [[ -z "$WIN_ENGINE" || -z "$LINUX_ENGINE" || -z "$MAC_ENGINE" ]]; then
  if command -v go >/dev/null 2>&1 && [[ -f "$REPO_ROOT/packaging/scripts/build-engine.sh" ]]; then
    echo "[build-usb-kit] Binários do motor incompletos; compilando todos os alvos via build-engine.sh..."
    bash "$REPO_ROOT/packaging/scripts/build-engine.sh" all
    WIN_ENGINE="$(resolve_first_existing \
      "$REPO_ROOT/apps/desktop/resources/bin/win/drivesyncd.exe" \
      "$REPO_ROOT/apps/engine/bin/windows-amd64-drivesyncd.exe" || true)"
    LINUX_ENGINE="$(resolve_first_existing \
      "$REPO_ROOT/apps/desktop/resources/bin/linux/drivesyncd" \
      "$REPO_ROOT/apps/engine/bin/linux-amd64-drivesyncd" || true)"
    MAC_ENGINE="$(resolve_first_existing \
      "$REPO_ROOT/apps/desktop/resources/bin/mac/drivesyncd" \
      "$REPO_ROOT/apps/desktop/resources/bin/mac-arm64/drivesyncd" || true)"
    MAC_ARM64_ENGINE="$(resolve_first_existing \
      "$REPO_ROOT/apps/desktop/resources/bin/mac-arm64/drivesyncd" \
      "$REPO_ROOT/apps/engine/bin/darwin-arm64-drivesyncd" || true)"
    MAC_X64_ENGINE="$(resolve_first_existing \
      "$REPO_ROOT/apps/desktop/resources/bin/mac-x64/drivesyncd" \
      "$REPO_ROOT/apps/engine/bin/darwin-amd64-drivesyncd" || true)"
  else
    echo "[build-usb-kit] Aviso: Go indisponível para compilação automática; copiando binários já existentes."
  fi
fi

echo "[1/5] Criando estrutura do Kit Pendrive em: $KIT_DIR"
mkdir -p \
  "$KIT_DIR/bin/windows" \
  "$KIT_DIR/bin/linux/native" \
  "$KIT_DIR/bin/macos" \
  "$KIT_DIR/seed/Jogos/Biblioteca" \
  "$KIT_DIR/seed/Jogos/Saves" \
  "$KIT_DIR/seed/Jogos/Emuladores-Portateis" \
  "$KIT_DIR/seed/Jogos/Freeware-OpenSource"

COPIED_BINARIES=()

copy_bin_if_exists() {
  local src="$1"
  local dst="$2"
  local label="$3"
  if [[ -n "$src" && -f "$src" ]]; then
    cp -f "$src" "$dst"
    COPIED_BINARIES+=("$label")
    return 0
  fi
  return 1
}

echo "[2/5] Copiando binários compilados (Windows, Linux e macOS)..."
if copy_bin_if_exists "$WIN_ENGINE" "$KIT_DIR/bin/windows/drivesyncd.exe" "bin/windows/drivesyncd.exe"; then
  :
else
  echo "  Aviso: drivesyncd.exe não encontrado."
fi

WIN_PORTABLE_EXE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/release/DriveSync-Portable-Windows-x64.exe" || true)"
if [[ -n "$WIN_PORTABLE_EXE" ]]; then
  copy_bin_if_exists "$WIN_PORTABLE_EXE" "$KIT_DIR/bin/windows/DriveSync-Portable-Windows-x64.exe" "bin/windows/DriveSync-Portable-Windows-x64.exe"
fi

WIN_SETUP_EXE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/release/DriveSync-Setup-Windows-x64.exe" || true)"
if [[ -n "$WIN_SETUP_EXE" ]]; then
  copy_bin_if_exists "$WIN_SETUP_EXE" "$KIT_DIR/bin/windows/DriveSync-Setup-Windows-x64.exe" "bin/windows/DriveSync-Setup-Windows-x64.exe"
fi

if copy_bin_if_exists "$LINUX_ENGINE" "$KIT_DIR/bin/linux/drivesyncd" "bin/linux/drivesyncd"; then
  chmod +x "$KIT_DIR/bin/linux/drivesyncd"
else
  echo "  Aviso: drivesyncd (Linux) não encontrado."
fi

if copy_bin_if_exists "$REPO_ROOT/apps/native-linux/bin/drivesync-tray" "$KIT_DIR/bin/linux/drivesync-tray" "bin/linux/drivesync-tray"; then
  chmod +x "$KIT_DIR/bin/linux/drivesync-tray"
fi

for py_file in daemon_client.py icons.py graph_canvas.py panels_extended.py drivesync_ui.py; do
  if [[ -f "$REPO_ROOT/apps/native-linux/$py_file" ]]; then
    cp -f "$REPO_ROOT/apps/native-linux/$py_file" "$KIT_DIR/bin/linux/native/$py_file"
  fi
done
if [[ -f "$KIT_DIR/bin/linux/native/drivesync_ui.py" ]]; then
  chmod +x "$KIT_DIR/bin/linux/native/drivesync_ui.py"
fi

if [[ -f "$REPO_ROOT/apps/desktop/build/icon.png" ]]; then
  cp -f "$REPO_ROOT/apps/desktop/build/icon.png" "$KIT_DIR/bin/linux/icon.png"
  cp -f "$REPO_ROOT/apps/desktop/build/icon.png" "$KIT_DIR/bin/macos/icon.png"
fi

LINUX_APPIMAGE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/release/DriveSync-Linux-x64.AppImage" || true)"
if [[ -n "$LINUX_APPIMAGE" ]]; then
  copy_bin_if_exists "$LINUX_APPIMAGE" "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" "bin/linux/DriveSync-Linux-x64.AppImage"
  chmod +x "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage"
fi

if copy_bin_if_exists "$MAC_ENGINE" "$KIT_DIR/bin/macos/drivesyncd" "bin/macos/drivesyncd"; then
  chmod +x "$KIT_DIR/bin/macos/drivesyncd"
else
  echo "  Aviso: drivesyncd (macOS) não encontrado."
fi
if copy_bin_if_exists "$MAC_ARM64_ENGINE" "$KIT_DIR/bin/macos/drivesyncd-arm64" "bin/macos/drivesyncd-arm64"; then
  chmod +x "$KIT_DIR/bin/macos/drivesyncd-arm64"
fi
if copy_bin_if_exists "$MAC_X64_ENGINE" "$KIT_DIR/bin/macos/drivesyncd-x64" "bin/macos/drivesyncd-x64"; then
  chmod +x "$KIT_DIR/bin/macos/drivesyncd-x64"
fi

for mac_pkg in \
  "$REPO_ROOT/apps/desktop/release/DriveSync-macOS-arm64.zip" \
  "$REPO_ROOT/apps/desktop/release/DriveSync-macOS-x64.zip"; do
  if [[ -f "$mac_pkg" ]]; then
    pkg_name="$(basename "$mac_pkg")"
    copy_bin_if_exists "$mac_pkg" "$KIT_DIR/bin/macos/$pkg_name" "bin/macos/$pkg_name"
  fi
done

SEED_COPIED=false
if [[ -n "$SEED_SOURCE" ]]; then
  echo "[3/5] Copiando biblioteca seed de jogos a partir de: $SEED_SOURCE"
  if [[ -d "$SEED_SOURCE/Biblioteca" || -d "$SEED_SOURCE/Saves" || -d "$SEED_SOURCE/Emuladores-Portateis" || -d "$SEED_SOURCE/Freeware-OpenSource" ]]; then
    for subdir in Biblioteca Saves Emuladores-Portateis Freeware-OpenSource; do
      if [[ -d "$SEED_SOURCE/$subdir" ]]; then
        cp -R "$SEED_SOURCE/$subdir/." "$KIT_DIR/seed/Jogos/$subdir/"
      fi
    done
  else
    cp -R "$SEED_SOURCE/." "$KIT_DIR/seed/Jogos/Biblioteca/"
  fi
  SEED_COPIED=true
else
  echo "[3/5] Nenhum diretório seed informado; estrutura vazia pronta em seed/Jogos/."
fi

echo "[4/5] Gerando scripts plug & play sem admin/root/sudo..."

# 4.1 Windows sem admin (instalar-neste-pc.bat com quebras de linha CRLF)
awk 'BEGIN{ORS="\r\n"} {print}' > "$KIT_DIR/instalar-neste-pc.bat" <<'EOF'
@echo off
setlocal enabledelayedexpansion
chcp 65001 >nul 2>&1

set "KIT_DIR=%~dp0"
if "%KIT_DIR:~-1%"=="\" set "KIT_DIR=%KIT_DIR:~0,-1%"

set "INSTALL_DIR=%LOCALAPPDATA%\DriveSync"
set "BIN_DIR=%INSTALL_DIR%\bin"
set "GAMES_ROOT=%USERPROFILE%\DriveSync\Jogos"

echo ================================================================
echo  DriveSync - Instalador Portatil Windows (Sem Administrador)
echo ================================================================
echo.
set "PLAYER_NAME=%USERNAME%"
set /p "INPUT_PLAYER=Nome do jogador neste PC [%PLAYER_NAME%]: "
if not "%INPUT_PLAYER%"=="" set "PLAYER_NAME=%INPUT_PLAYER%"

set "PLAYER_SAFE=%PLAYER_NAME: =_%"
set "PLAYER_SAFE=%PLAYER_SAFE:/=_%"
set "PLAYER_SAFE=%PLAYER_SAFE:\=_%"

echo.
echo [1/4] Preparando pasta local do usuario em "%INSTALL_DIR%"...
if not exist "%BIN_DIR%" mkdir "%BIN_DIR%"
if not exist "%GAMES_ROOT%\Biblioteca" mkdir "%GAMES_ROOT%\Biblioteca"
if not exist "%GAMES_ROOT%\Saves\%PLAYER_SAFE%" mkdir "%GAMES_ROOT%\Saves\%PLAYER_SAFE%"
if not exist "%GAMES_ROOT%\Emuladores-Portateis" mkdir "%GAMES_ROOT%\Emuladores-Portateis"
if not exist "%GAMES_ROOT%\Freeware-OpenSource" mkdir "%GAMES_ROOT%\Freeware-OpenSource"

echo [2/4] Copiando binarios do DriveSync para o disco local (sem exigir UAC)...
if exist "%KIT_DIR%\bin\windows\drivesyncd.exe" (
  copy /Y "%KIT_DIR%\bin\windows\drivesyncd.exe" "%BIN_DIR%\drivesyncd.exe" >nul
)
set "LAUNCH_TARGET=%BIN_DIR%\drivesyncd.exe"
set "LAUNCH_ARGS=--port 0 --auto-token"

if exist "%KIT_DIR%\bin\windows\DriveSync-Portable-Windows-x64.exe" (
  copy /Y "%KIT_DIR%\bin\windows\DriveSync-Portable-Windows-x64.exe" "%INSTALL_DIR%\DriveSync-Portable-Windows-x64.exe" >nul
  set "LAUNCH_TARGET=%INSTALL_DIR%\DriveSync-Portable-Windows-x64.exe"
  set "LAUNCH_ARGS="
)

echo [3/4] Copiando biblioteca seed via USB (sem baixar tudo de novo)...
if exist "%KIT_DIR%\seed\Jogos\Biblioteca" (
  robocopy "%KIT_DIR%\seed\Jogos\Biblioteca" "%GAMES_ROOT%\Biblioteca" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)
if exist "%KIT_DIR%\seed\Jogos\Emuladores-Portateis" (
  robocopy "%KIT_DIR%\seed\Jogos\Emuladores-Portateis" "%GAMES_ROOT%\Emuladores-Portateis" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)
if exist "%KIT_DIR%\seed\Jogos\Freeware-OpenSource" (
  robocopy "%KIT_DIR%\seed\Jogos\Freeware-OpenSource" "%GAMES_ROOT%\Freeware-OpenSource" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)
if exist "%KIT_DIR%\seed\Jogos\Saves" (
  rem Copia apenas saves ausentes para nunca sobrescrever progresso local existente
  robocopy "%KIT_DIR%\seed\Jogos\Saves" "%GAMES_ROOT%\Saves" /E /XC /XN /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)

echo [4/4] Criando atalho na Area de Trabalho e iniciando no disco local...
powershell -NoProfile -ExecutionPolicy Bypass -Command "$ws = New-Object -ComObject WScript.Shell; $sc = $ws.CreateShortcut('%USERPROFILE%\Desktop\DriveSync.lnk'); $sc.TargetPath = '%LAUNCH_TARGET%'; $sc.WorkingDirectory = '%INSTALL_DIR%'; $sc.Description = 'DriveSync Portatil (Modo Gamer Live)'; $sc.Save()" >nul 2>&1

if exist "%INSTALL_DIR%\DriveSync-Portable-Windows-x64.exe" (
  start "" /D "%INSTALL_DIR%" "%INSTALL_DIR%\DriveSync-Portable-Windows-x64.exe"
) else if exist "%BIN_DIR%\drivesyncd.exe" (
  start "" /B /D "%INSTALL_DIR%" "%BIN_DIR%\drivesyncd.exe" --port 0 --auto-token
)

echo.
echo ================================================================
echo  Instalacao concluida! Voce ja pode remover o pendrive com
echo  seguranca e levar para o proximo PC.
echo ================================================================
echo  App local:      %INSTALL_DIR%
echo  Biblioteca:     %GAMES_ROOT%\Biblioteca
echo  Seu perfil:     %GAMES_ROOT%\Saves\%PLAYER_SAFE%
echo.
pause
EOF

# 4.2 Linux sem root (instalar-neste-pc.sh)
cat > "$KIT_DIR/instalar-neste-pc.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

KIT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

XDG_DATA_ROOT="${XDG_DATA_HOME:-$HOME/.local/share}"
INSTALL_APP_DIR="$XDG_DATA_ROOT/drivesync/app"
INSTALL_BIN="$HOME/.local/bin/drivesync"
DESKTOP_FILE="$XDG_DATA_ROOT/applications/drivesync.desktop"
ICON_FILE="$XDG_DATA_ROOT/icons/hicolor/512x512/apps/drivesync.png"
GAMES_ROOT="$HOME/DriveSync/Jogos"

PLAYER_NAME="${1:-${USER:-jogador}}"
if [[ -z "${1:-}" && -t 0 ]]; then
  read -r -p "Nome do jogador neste PC [$PLAYER_NAME]: " INPUT_PLAYER || true
  if [[ -n "${INPUT_PLAYER:-}" ]]; then
    PLAYER_NAME="$INPUT_PLAYER"
  fi
fi
PLAYER_SAFE="$(printf '%s' "$PLAYER_NAME" | tr ' /\\:' '____')"
if [[ -z "$PLAYER_SAFE" ]]; then
  PLAYER_SAFE="jogador"
fi

echo "[1/4] Preparando pastas locais (sem root) em $INSTALL_APP_DIR..."
mkdir -p \
  "$INSTALL_APP_DIR/bin" \
  "$INSTALL_APP_DIR/native" \
  "$INSTALL_APP_DIR/build" \
  "$(dirname "$INSTALL_BIN")" \
  "$(dirname "$DESKTOP_FILE")" \
  "$(dirname "$ICON_FILE")" \
  "$GAMES_ROOT/Biblioteca" \
  "$GAMES_ROOT/Saves/$PLAYER_SAFE" \
  "$GAMES_ROOT/Emuladores-Portateis" \
  "$GAMES_ROOT/Freeware-OpenSource"

echo "[2/4] Copiando binários do pendrive para o disco local..."
if [[ -f "$KIT_DIR/bin/linux/drivesyncd" ]]; then
  cp -f "$KIT_DIR/bin/linux/drivesyncd" "$INSTALL_APP_DIR/bin/drivesyncd"
  chmod +x "$INSTALL_APP_DIR/bin/drivesyncd"
fi
if [[ -f "$KIT_DIR/bin/linux/drivesync-tray" ]]; then
  cp -f "$KIT_DIR/bin/linux/drivesync-tray" "$INSTALL_APP_DIR/bin/drivesync-tray"
  chmod +x "$INSTALL_APP_DIR/bin/drivesync-tray"
fi
if [[ -d "$KIT_DIR/bin/linux/native" ]]; then
  cp -R "$KIT_DIR/bin/linux/native/." "$INSTALL_APP_DIR/native/"
  if [[ -f "$INSTALL_APP_DIR/native/drivesync_ui.py" ]]; then
    chmod +x "$INSTALL_APP_DIR/native/drivesync_ui.py"
  fi
fi
if [[ -f "$KIT_DIR/bin/linux/icon.png" ]]; then
  cp -f "$KIT_DIR/bin/linux/icon.png" "$INSTALL_APP_DIR/build/icon.png"
  cp -f "$KIT_DIR/bin/linux/icon.png" "$ICON_FILE"
fi
if [[ -f "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" ]]; then
  cp -f "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" "$INSTALL_APP_DIR/DriveSync-Linux-x64.AppImage"
  chmod +x "$INSTALL_APP_DIR/DriveSync-Linux-x64.AppImage"
fi

echo "[3/4] Copiando seed de jogos via USB sem sobrescrever saves locais..."
copy_tree_safe() {
  local src="$1"
  local dst="$2"
  local preserve_existing="$3"
  [[ -d "$src" ]] || return 0
  if command -v rsync >/dev/null 2>&1; then
    if [[ "$preserve_existing" == "1" ]]; then
      rsync -a --ignore-existing "$src/" "$dst/"
    else
      rsync -a --update "$src/" "$dst/"
    fi
  else
    if [[ "$preserve_existing" == "1" ]]; then
      cp -Rn "$src/." "$dst/" 2>/dev/null || cp -R "$src/." "$dst/"
    else
      cp -Ru "$src/." "$dst/" 2>/dev/null || cp -R "$src/." "$dst/"
    fi
  fi
}

copy_tree_safe "$KIT_DIR/seed/Jogos/Biblioteca" "$GAMES_ROOT/Biblioteca" 0
copy_tree_safe "$KIT_DIR/seed/Jogos/Emuladores-Portateis" "$GAMES_ROOT/Emuladores-Portateis" 0
copy_tree_safe "$KIT_DIR/seed/Jogos/Freeware-OpenSource" "$GAMES_ROOT/Freeware-OpenSource" 0
copy_tree_safe "$KIT_DIR/seed/Jogos/Saves" "$GAMES_ROOT/Saves" 1

echo "[4/4] Criando comando local ($INSTALL_BIN) e atalho do menu..."
cat > "$INSTALL_BIN" <<LAUNCHER_EOF
#!/usr/bin/env bash
set -euo pipefail

APP_DIR="$INSTALL_APP_DIR"
ENGINE_BIN="\$APP_DIR/bin/drivesyncd"
TRAY_BIN="\$APP_DIR/bin/drivesync-tray"
UI_SCRIPT="\$APP_DIR/native/drivesync_ui.py"
APPIMAGE_BIN="\$APP_DIR/DriveSync-Linux-x64.AppImage"
STATE_FILE="\${DRIVESYNC_DATA_DIR:-\${XDG_CONFIG_HOME:-\$HOME/.config}/DriveSync}/daemon.json"

export DRIVESYNC_ENGINE_BIN="\$ENGINE_BIN"
export DRIVESYNC_LAUNCHER="$INSTALL_BIN"
export DRIVESYNC_ICON="$ICON_FILE"
export GOMEMLIMIT="\${GOMEMLIMIT:-48MiB}"
export GOGC="\${GOGC:-30}"

is_daemon_alive() {
  [ -f "\$STATE_FILE" ] || return 1
  local pid
  pid="\$(sed -n 's/.*"pid"[[:space:]]*:[[:space:]]*\\([0-9][0-9]*\\).*/\\1/p' "\$STATE_FILE" | head -n1)"
  [ -n "\$pid" ] && kill -0 "\$pid" 2>/dev/null
}

if [[ -x "\$ENGINE_BIN" ]] && ! is_daemon_alive; then
  nohup "\$ENGINE_BIN" --port 0 --auto-token </dev/null >/dev/null 2>&1 &
  for _ in \$(seq 1 30); do
    is_daemon_alive && break
    sleep 0.1
  done
fi

if [[ "\${1:-}" == "--daemon" || "\${1:-}" == "--tray" || "\${1:-}" == "--minimized" ]]; then
  if [[ -x "\$TRAY_BIN" ]] && ! pgrep -f "/.local/share/drivesync/app/bin/[d]rivesync-tray" >/dev/null 2>&1; then
    nohup "\$TRAY_BIN" </dev/null >/dev/null 2>&1 &
  fi
  exit 0
fi

if [[ -f "\$UI_SCRIPT" ]] && python3 -c "import gi; gi.require_version('Gtk', '3.0'); from gi.repository import Gtk" >/dev/null 2>&1; then
  exec python3 "\$UI_SCRIPT" "\$@"
fi

if [[ -x "\$APPIMAGE_BIN" ]]; then
  exec "\$APPIMAGE_BIN" "\$@"
fi

echo "Motor DriveSync ativo em segundo plano (\$ENGINE_BIN)."
LAUNCHER_EOF
chmod +x "$INSTALL_BIN"

cat > "$DESKTOP_FILE" <<DESKTOP_EOF
[Desktop Entry]
Type=Application
Name=DriveSync
GenericName=Sincronizador Multi-Nuvem e Modo Gamer Live
Comment=Sincronização, streaming WebDAV e biblioteca portátil com saves por jogador
Exec=$INSTALL_BIN %U
Icon=$ICON_FILE
Terminal=false
Categories=Network;FileTransfer;Utility;
StartupNotify=true
DESKTOP_EOF

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$(dirname "$DESKTOP_FILE")" >/dev/null 2>&1 || true
fi

# Inicia o motor local sem travar o ponto de montagem do pendrive
(
  cd "$HOME"
  "$INSTALL_BIN" --daemon >/dev/null 2>&1 || true
)

echo
echo "Instalação local concluída (sem root)! Você já pode desmontar e retirar o pendrive."
echo "  Comando:       $INSTALL_BIN"
echo "  Biblioteca:    $GAMES_ROOT/Biblioteca"
echo "  Saves isolados:$GAMES_ROOT/Saves/$PLAYER_SAFE"
EOF
chmod +x "$KIT_DIR/instalar-neste-pc.sh"

# 4.3 macOS sem sudo (instalar-neste-mac.sh)
cat > "$KIT_DIR/instalar-neste-mac.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

KIT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

INSTALL_DIR="$HOME/Applications/DriveSync"
ENGINE_DEST="$INSTALL_DIR/bin/drivesyncd"
INSTALL_BIN="$HOME/.local/bin/drivesync"
LAUNCH_AGENT_DIR="$HOME/Library/LaunchAgents"
LAUNCH_AGENT_PLIST="$LAUNCH_AGENT_DIR/com.drivesync.daemon.plist"
LOG_DIR="$HOME/Library/Logs/DriveSync"
DATA_DIR="$HOME/Library/Application Support/DriveSync"
GAMES_ROOT="$HOME/DriveSync/Jogos"

PLAYER_NAME="${1:-${USER:-jogador}}"
if [[ -z "${1:-}" && -t 0 ]]; then
  read -r -p "Nome do jogador neste Mac [$PLAYER_NAME]: " INPUT_PLAYER || true
  if [[ -n "${INPUT_PLAYER:-}" ]]; then
    PLAYER_NAME="$INPUT_PLAYER"
  fi
fi
PLAYER_SAFE="$(printf '%s' "$PLAYER_NAME" | tr ' /\\:' '____')"
if [[ -z "$PLAYER_SAFE" ]]; then
  PLAYER_SAFE="jogador"
fi

RAW_ARCH="$(uname -m)"
MAC_ENGINE_SRC="$KIT_DIR/bin/macos/drivesyncd"
case "$RAW_ARCH" in
  arm64|aarch64)
    if [[ -f "$KIT_DIR/bin/macos/drivesyncd-arm64" ]]; then
      MAC_ENGINE_SRC="$KIT_DIR/bin/macos/drivesyncd-arm64"
    fi
    ;;
  x86_64|amd64)
    if [[ -f "$KIT_DIR/bin/macos/drivesyncd-x64" ]]; then
      MAC_ENGINE_SRC="$KIT_DIR/bin/macos/drivesyncd-x64"
    fi
    ;;
esac

echo "[1/4] Preparando pastas do usuário (sem sudo) em $INSTALL_DIR..."
mkdir -p \
  "$INSTALL_DIR/bin" \
  "$INSTALL_DIR/build" \
  "$(dirname "$INSTALL_BIN")" \
  "$LAUNCH_AGENT_DIR" \
  "$LOG_DIR" \
  "$DATA_DIR" \
  "$GAMES_ROOT/Biblioteca" \
  "$GAMES_ROOT/Saves/$PLAYER_SAFE" \
  "$GAMES_ROOT/Emuladores-Portateis" \
  "$GAMES_ROOT/Freeware-OpenSource"

echo "[2/4] Copiando binários para $INSTALL_DIR..."
if [[ -f "$MAC_ENGINE_SRC" ]]; then
  cp -f "$MAC_ENGINE_SRC" "$ENGINE_DEST"
  chmod +x "$ENGINE_DEST"
fi
if [[ -f "$KIT_DIR/bin/macos/icon.png" ]]; then
  cp -f "$KIT_DIR/bin/macos/icon.png" "$INSTALL_DIR/build/icon.png"
fi

echo "[3/4] Copiando seed de jogos via USB sem sobrescrever saves locais..."
copy_tree_safe() {
  local src="$1"
  local dst="$2"
  local preserve_existing="$3"
  [[ -d "$src" ]] || return 0
  if command -v rsync >/dev/null 2>&1; then
    if [[ "$preserve_existing" == "1" ]]; then
      rsync -a --ignore-existing "$src/" "$dst/"
    else
      rsync -a --update "$src/" "$dst/"
    fi
  else
    cp -Rn "$src/." "$dst/" 2>/dev/null || cp -R "$src/." "$dst/"
  fi
}

copy_tree_safe "$KIT_DIR/seed/Jogos/Biblioteca" "$GAMES_ROOT/Biblioteca" 0
copy_tree_safe "$KIT_DIR/seed/Jogos/Emuladores-Portateis" "$GAMES_ROOT/Emuladores-Portateis" 0
copy_tree_safe "$KIT_DIR/seed/Jogos/Freeware-OpenSource" "$GAMES_ROOT/Freeware-OpenSource" 0
copy_tree_safe "$KIT_DIR/seed/Jogos/Saves" "$GAMES_ROOT/Saves" 1

echo "[4/4] Configurando launcher CLI e LaunchAgent leve do usuário..."
cat > "$INSTALL_BIN" <<LAUNCHER_EOF
#!/usr/bin/env bash
set -euo pipefail
ENGINE_BIN="$ENGINE_DEST"
export GOMEMLIMIT="\${GOMEMLIMIT:-48MiB}"
export GOGC="\${GOGC:-30}"
if [[ -d "/Applications/DriveSync.app" ]]; then
  open -a "/Applications/DriveSync.app" --args "\$@"
  exit 0
fi
if [[ -d "$HOME/Applications/DriveSync.app" ]]; then
  open -a "$HOME/Applications/DriveSync.app" --args "\$@"
  exit 0
fi
exec "\$ENGINE_BIN" --port 0 --auto-token
LAUNCHER_EOF
chmod +x "$INSTALL_BIN"

cat > "$LAUNCH_AGENT_PLIST" <<PLIST_EOF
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
    <key>StandardOutPath</key>
    <string>$LOG_DIR/daemon.out.log</string>
    <key>StandardErrorPath</key>
    <string>$LOG_DIR/daemon.err.log</string>
  </dict>
</plist>
PLIST_EOF

if [[ "$(uname -s)" == "Darwin" ]]; then
  launchctl unload "$LAUNCH_AGENT_PLIST" >/dev/null 2>&1 || true
  launchctl load -w "$LAUNCH_AGENT_PLIST" >/dev/null 2>&1 || true
fi

echo
echo "Instalação local no macOS concluída (sem sudo)! Você já pode ejetar o pendrive."
echo "  Motor local:    $ENGINE_DEST"
echo "  CLI:            $INSTALL_BIN"
echo "  Biblioteca:     $GAMES_ROOT/Biblioteca"
echo "  Saves isolados: $GAMES_ROOT/Saves/$PLAYER_SAFE"
EOF
chmod +x "$KIT_DIR/instalar-neste-mac.sh"

echo "[5/5] Gravando guia LEIA-ME.txt e manifesto do kit..."
cat > "$KIT_DIR/LEIA-ME.txt" <<EOF
DriveSync v$APP_VERSION — Kit Pendrive Portátil (Modo Gamer Live)
================================================================

Como instalar em qualquer PC sem permissão de administrador/root/sudo:
  - Windows 10/11: execute "instalar-neste-pc.bat" (duplo clique)
  - Linux x86_64:  execute "bash instalar-neste-pc.sh"
  - macOS:         execute "bash instalar-neste-mac.sh"

O que o script faz automaticamente:
  1. Instala o DriveSync na pasta do usuário (sem UAC/sudo/root).
  2. Copia a biblioteca de seed/Jogos/ do pendrive para o disco local,
     evitando baixar gigabytes pela internet.
  3. Cria a pasta isolada de saves do jogador em:
     ~/DriveSync/Jogos/Saves/<Jogador>/
     (nunca sobrescrevendo saves de outros participantes).
  4. Inicia o aplicativo/motor direto do disco local, liberando o
     pendrive imediatamente para você desconectar e usar no próximo PC.

Estrutura do Kit:
  - bin/windows/                 -> Motor drivesyncd.exe e DriveSync-Portable-Windows-x64.exe
  - bin/linux/                   -> Motor drivesyncd, bandeja leve e UI nativa GTK3
  - bin/macos/                   -> Motor drivesyncd (Apple Silicon e Intel)
  - seed/Jogos/Biblioteca/       -> Biblioteca compartilhada (suporte até 32 GiB/arquivo)
  - seed/Jogos/Saves/            -> Saves isolados por jogador e snapshots
  - seed/Jogos/Emuladores-Portateis/ -> Emuladores oficiais portáteis
  - seed/Jogos/Freeware-OpenSource/  -> Jogos gratuitos e open-source
EOF

cat > "$KIT_DIR/seed/Jogos/README.txt" <<'EOF'
DriveSync — Estrutura Modo Gamer Live
=====================================

- Biblioteca/             -> ISOs, ROMs e bibliotecas grandes (até 32 GiB por arquivo com Modo Biblioteca Grande ativo).
- Saves/<Jogador>/        -> Pasta de progresso isolada por perfil de jogador + snapshots automáticos.
- Emuladores-Portateis/   -> Emuladores oficiais configurados em modo portátil.
- Freeware-OpenSource/    -> Jogos 100% gratuitos e open-source.
EOF

GENERATED_AT="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
BINARIES_JSON=""
for item in "${COPIED_BINARIES[@]}"; do
  if [[ -n "$BINARIES_JSON" ]]; then
    BINARIES_JSON+=", "
  fi
  BINARIES_JSON+="\"$item\""
done

cat > "$KIT_DIR/kit-manifest.json" <<EOF
{
  "name": "DriveSync-USB-Kit",
  "version": "$APP_VERSION",
  "generatedAt": "$GENERATED_AT",
  "seedCopied": $SEED_COPIED,
  "allowLargeFilesMaxGiB": 32,
  "installScripts": {
    "windows": "instalar-neste-pc.bat",
    "linux": "instalar-neste-pc.sh",
    "macos": "instalar-neste-mac.sh"
  },
  "copiedBinaries": [$BINARIES_JSON],
  "seedSubdirs": [
    "seed/Jogos/Biblioteca",
    "seed/Jogos/Saves",
    "seed/Jogos/Emuladores-Portateis",
    "seed/Jogos/Freeware-OpenSource"
  ]
}
EOF

echo
echo "Kit Pendrive Portátil gerado com sucesso!"
echo "  Destino:   $KIT_DIR"
echo "  Binários:  ${#COPIED_BINARIES[@]} arquivo(s) copiado(s)"
echo "  Seed USB:  $SEED_COPIED"
echo "  Scripts:   instalar-neste-pc.bat | instalar-neste-pc.sh | instalar-neste-mac.sh"
