#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

usage() {
  cat <<'EOF'
IFCloud (DriveSync) — Gerador de Kit Pendrive Plug & Play (Foco em Jogos)

Uso:
  bash packaging/scripts/build-usb-kit.sh [opções] <destino-ou-pendrive> [caminho-seed-jogos]

Argumentos:
  <destino-ou-pendrive>  Pasta ou ponto de montagem do pendrive onde será criado
                         o diretório IFCloud-USB-Kit/ (ex.: /mnt/pendrive).
  [caminho-seed-jogos]   Opcional. Pasta local de jogos/emuladores/saves que será
                         copiada para seed/Jogos/ dentro do kit portátil.

Opções:
  --no-build                 Não tenta compilar binários Go automaticamente; usa apenas
                             os binários já existentes no repositório.
  --edition <ifcloud|drivesync>
                             Edição do kit (padrão: ifcloud).
  --public-folder-id <ID>    ID da pasta pública de jogos no Google Drive acessada sem login
                             (padrão: 1yVrG16xj8cmRhofsM6IyVbt4Jtl9ssYV).
  -h, --help                 Exibe esta ajuda.

Exemplos:
  bash packaging/scripts/build-usb-kit.sh /run/media/usuario/DRIVESYNC
  bash packaging/scripts/build-usb-kit.sh /mnt/pendrive ~/Jogos-DriveSync
EOF
}

NO_BUILD=0
EDITION="ifcloud"
PUBLIC_FOLDER_ID="${IFCLOUD_PUBLIC_FOLDER_ID:-1yVrG16xj8cmRhofsM6IyVbt4Jtl9ssYV}"
POSITIONAL=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-build)
      NO_BUILD=1
      shift
      ;;
    --edition)
      EDITION="${2:-ifcloud}"
      shift 2
      ;;
    --public-folder-id)
      PUBLIC_FOLDER_ID="${2:-}"
      shift 2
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

EDITION_LOWER="$(printf '%s' "$EDITION" | tr '[:upper:]' '[:lower:]')"
if [[ "$EDITION_LOWER" == "drivesync" ]]; then
  APP_BRAND="DriveSync"
  APP_SLUG="drivesync"
  KIT_FOLDER_NAME="DriveSync-USB-Kit"
else
  EDITION_LOWER="ifcloud"
  APP_BRAND="IFCloud"
  APP_SLUG="ifcloud"
  KIT_FOLDER_NAME="IFCloud-USB-Kit"
fi

mkdir -p "$TARGET_ROOT"
TARGET_ABS="$(cd "$TARGET_ROOT" && pwd)"
KIT_DIR="$TARGET_ABS/$KIT_FOLDER_NAME"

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

echo "[1/5] Criando estrutura do Kit Pendrive ($APP_BRAND) em: $KIT_DIR"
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

if [[ "$EDITION_LOWER" != "ifcloud" ]]; then
  WIN_SETUP_EXE="$(resolve_first_existing \
    "$REPO_ROOT/apps/desktop/release/DriveSync-Setup-Windows-x64.exe" || true)"
  if [[ -n "$WIN_SETUP_EXE" ]]; then
    copy_bin_if_exists "$WIN_SETUP_EXE" "$KIT_DIR/bin/windows/DriveSync-Setup-Windows-x64.exe" "bin/windows/DriveSync-Setup-Windows-x64.exe"
  fi
fi

if copy_bin_if_exists "$LINUX_ENGINE" "$KIT_DIR/bin/linux/drivesyncd" "bin/linux/drivesyncd"; then
  chmod +x "$KIT_DIR/bin/linux/drivesyncd" 2>/dev/null || true
else
  echo "  Aviso: drivesyncd (Linux) não encontrado."
fi

if copy_bin_if_exists "$REPO_ROOT/apps/native-linux/bin/drivesync-tray" "$KIT_DIR/bin/linux/drivesync-tray" "bin/linux/drivesync-tray"; then
  chmod +x "$KIT_DIR/bin/linux/drivesync-tray" 2>/dev/null || true
fi

for py_file in daemon_client.py icons.py graph_canvas.py panels_extended.py drivesync_ui.py; do
  if [[ -f "$REPO_ROOT/apps/native-linux/$py_file" ]]; then
    cp -f "$REPO_ROOT/apps/native-linux/$py_file" "$KIT_DIR/bin/linux/native/$py_file"
  fi
done
if [[ -f "$KIT_DIR/bin/linux/native/drivesync_ui.py" ]]; then
  chmod +x "$KIT_DIR/bin/linux/native/drivesync_ui.py" 2>/dev/null || true
fi

if [[ -f "$REPO_ROOT/apps/desktop/build/icon.png" ]]; then
  cp -f "$REPO_ROOT/apps/desktop/build/icon.png" "$KIT_DIR/bin/linux/icon.png"
  cp -f "$REPO_ROOT/apps/desktop/build/icon.png" "$KIT_DIR/bin/macos/icon.png"
fi

LINUX_APPIMAGE="$(resolve_first_existing \
  "$REPO_ROOT/apps/desktop/release/DriveSync-Linux-x64.AppImage" || true)"
if [[ -n "$LINUX_APPIMAGE" ]]; then
  copy_bin_if_exists "$LINUX_APPIMAGE" "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" "bin/linux/DriveSync-Linux-x64.AppImage"
  chmod +x "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" 2>/dev/null || true
fi

if copy_bin_if_exists "$MAC_ENGINE" "$KIT_DIR/bin/macos/drivesyncd" "bin/macos/drivesyncd"; then
  chmod +x "$KIT_DIR/bin/macos/drivesyncd" 2>/dev/null || true
else
  echo "  Aviso: drivesyncd (macOS) não encontrado."
fi
if copy_bin_if_exists "$MAC_ARM64_ENGINE" "$KIT_DIR/bin/macos/drivesyncd-arm64" "bin/macos/drivesyncd-arm64"; then
  chmod +x "$KIT_DIR/bin/macos/drivesyncd-arm64" 2>/dev/null || true
fi
if copy_bin_if_exists "$MAC_X64_ENGINE" "$KIT_DIR/bin/macos/drivesyncd-x64" "bin/macos/drivesyncd-x64"; then
  chmod +x "$KIT_DIR/bin/macos/drivesyncd-x64" 2>/dev/null || true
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

if [[ -f "$REPO_ROOT/packaging/ifcloud-catalog.json.gz" ]]; then
  cp -f "$REPO_ROOT/packaging/ifcloud-catalog.json.gz" "$KIT_DIR/seed/ifcloud-catalog.json.gz"
fi

echo "[4/5] Gerando scripts plug & play ($APP_BRAND) com detecção de disco local..."

# 4.1 Windows sem admin (instalar-neste-pc.bat com quebras de linha CRLF)
awk 'BEGIN{ORS="\r\n"} {print}' > "$KIT_DIR/instalar-neste-pc.bat" <<EOF
@echo off
setlocal enabledelayedexpansion
chcp 65001 >nul 2>&1

set "KIT_DIR=%~dp0"
if "%KIT_DIR:~-1%"=="\\" set "KIT_DIR=%KIT_DIR:~0,-1%"
set "KIT_DRIVE=%~d0"
set "APP_BRAND=$APP_BRAND"
set "APP_EDITION=$EDITION_LOWER"
set "PUBLIC_FOLDER_ID=$PUBLIC_FOLDER_ID"

echo ================================================================
echo  %APP_BRAND% - Plug ^& Play Jogos para Windows (Sem Administrador)
echo ================================================================
echo.
set "PLAYER_NAME=%USERNAME%"
set /p "INPUT_PLAYER=Nome do jogador neste PC [%PLAYER_NAME%]: "
if not "%INPUT_PLAYER%"=="" set "PLAYER_NAME=%INPUT_PLAYER%"

set "PLAYER_SAFE=%PLAYER_NAME: =_%"
set "PLAYER_SAFE=%PLAYER_SAFE:/=_%"
set "PLAYER_SAFE=%PLAYER_SAFE:\=_%"

echo.
echo [1/4] Detectando disco local fisico (fora da rede e fora do perfil do usuario)...
set "INSTALL_ROOT="
for /f "usebackq delims=" %%D in (\`powershell -NoProfile -ExecutionPolicy Bypass -Command ^
  "\$kitDrive = '%KIT_DRIVE%'; \$sysDrive = \$env:SystemDrive; " ^
  "\$disks = Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' | Where-Object { \$_.DeviceID -ne \$kitDrive -and \$_.FreeSpace -gt 524288000 } | Sort-Object @{Expression={\$_.DeviceID -eq \$sysDrive}}, @{Expression={-\$_.FreeSpace}}; " ^
  "foreach (\$d in \$disks) { " ^
  "  \$cand = Join-Path (\$d.DeviceID + '\\') '%APP_BRAND%'; " ^
  "  try { New-Item -ItemType Directory -Force -Path \$cand | Out-Null; \$t = Join-Path \$cand '.write_test'; [IO.File]::WriteAllText(\$t,'ok'); Remove-Item -Force \$t; Write-Output \$cand; break } catch {} " ^
  "}"\`) do (
  if not defined INSTALL_ROOT set "INSTALL_ROOT=%%D"
)

if not defined INSTALL_ROOT (
  if exist "%ProgramData%" (
    mkdir "%ProgramData%\\%APP_BRAND%" >nul 2>&1
    echo ok > "%ProgramData%\\%APP_BRAND%\\.write_test" 2>nul && (
      del /q "%ProgramData%\\%APP_BRAND%\\.write_test" >nul 2>&1
      set "INSTALL_ROOT=%ProgramData%\\%APP_BRAND%"
    )
  )
)
if not defined INSTALL_ROOT set "INSTALL_ROOT=%LOCALAPPDATA%\\%APP_BRAND%"

set "BIN_DIR=%INSTALL_ROOT%\\bin"
set "DATA_DIR=%INSTALL_ROOT%\\data"
set "GAMES_ROOT=%INSTALL_ROOT%\\Jogos"

echo   Disco local escolhido: %INSTALL_ROOT%
if not exist "%BIN_DIR%" mkdir "%BIN_DIR%"
if not exist "%DATA_DIR%" mkdir "%DATA_DIR%"
if not exist "%GAMES_ROOT%\\Biblioteca" mkdir "%GAMES_ROOT%\\Biblioteca"
if not exist "%GAMES_ROOT%\\Saves\\%PLAYER_SAFE%" mkdir "%GAMES_ROOT%\\Saves\\%PLAYER_SAFE%"
if not exist "%GAMES_ROOT%\\Emuladores-Portateis" mkdir "%GAMES_ROOT%\\Emuladores-Portateis"
if not exist "%GAMES_ROOT%\\Freeware-OpenSource" mkdir "%GAMES_ROOT%\\Freeware-OpenSource"

echo [2/4] Copiando binarios do %APP_BRAND% para o disco local...
if exist "%KIT_DIR%\\bin\\windows\\drivesyncd.exe" (
  copy /Y "%KIT_DIR%\\bin\\windows\\drivesyncd.exe" "%BIN_DIR%\\drivesyncd.exe" >nul
)
if exist "%KIT_DIR%\\bin\\windows\\DriveSync-Portable-Windows-x64.exe" (
  copy /Y "%KIT_DIR%\\bin\\windows\\DriveSync-Portable-Windows-x64.exe" "%INSTALL_ROOT%\\IFCloud-Portable-Windows-x64.exe" >nul
)
if exist "%KIT_DIR%\\seed\\ifcloud-catalog.json.gz" (
  copy /Y "%KIT_DIR%\\seed\\ifcloud-catalog.json.gz" "%INSTALL_ROOT%\\ifcloud-catalog.json.gz" >nul
)

echo [3/4] Copiando biblioteca seed via USB (sem sobrescrever saves existentes)...
if exist "%KIT_DIR%\\seed\\Jogos\\Biblioteca" (
  robocopy "%KIT_DIR%\\seed\\Jogos\\Biblioteca" "%GAMES_ROOT%\\Biblioteca" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)
if exist "%KIT_DIR%\\seed\\Jogos\\Emuladores-Portateis" (
  robocopy "%KIT_DIR%\\seed\\Jogos\\Emuladores-Portateis" "%GAMES_ROOT%\\Emuladores-Portateis" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
  dir /b "%KIT_DIR%\\seed\\Jogos\\Emuladores-Portateis" 2>nul | findstr . >nul && (
    if not exist "%INSTALL_ROOT%\\emulators" mkdir "%INSTALL_ROOT%\\emulators"
    robocopy "%KIT_DIR%\\seed\\Jogos\\Emuladores-Portateis" "%INSTALL_ROOT%\\emulators" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
  )
)
if exist "%KIT_DIR%\\seed\\Jogos\\Freeware-OpenSource" (
  robocopy "%KIT_DIR%\\seed\\Jogos\\Freeware-OpenSource" "%GAMES_ROOT%\\Freeware-OpenSource" /E /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)
if exist "%KIT_DIR%\\seed\\Jogos\\Saves" (
  robocopy "%KIT_DIR%\\seed\\Jogos\\Saves" "%GAMES_ROOT%\\Saves" /E /XC /XN /XO /NFL /NDL /NJH /NJS /NC /NS >nul
)

echo [4/4] Criando iniciador local (%APP_BRAND%) e atalho na Area de Trabalho...
(
  echo @echo off
  echo setlocal
  echo set "DRIVESYNC_EDITION=%APP_EDITION%"
  echo set "DRIVESYNC_APP_NAME=%APP_BRAND%"
  echo set "DRIVESYNC_DATA_DIR=%DATA_DIR%"
  echo set "DRIVESYNC_ENGINE_BIN=%BIN_DIR%\\drivesyncd.exe"
  echo set "IFCLOUD_PUBLIC_FOLDER_ID=%PUBLIC_FOLDER_ID%"
  echo set "IFCLOUD_GAMES_ROOT=%GAMES_ROOT%"
  echo set "IFCLOUD_PLAYER_NAME=%PLAYER_SAFE%"
  echo set "IFCLOUD_CATALOG_PATH=%INSTALL_ROOT%\\ifcloud-catalog.json.gz"
  echo set "GOMEMLIMIT=96MiB"
  echo set "GOGC=30"
  echo if exist "%INSTALL_ROOT%\\IFCloud-Portable-Windows-x64.exe" ^(
  echo   start "" /D "%INSTALL_ROOT%" "%INSTALL_ROOT%\\IFCloud-Portable-Windows-x64.exe"
  echo ^) else ^(
  echo   start "" /B /D "%INSTALL_ROOT%" "%BIN_DIR%\\drivesyncd.exe" --data-dir "%DATA_DIR%" --port 0 --auto-token
  echo ^)
) > "%INSTALL_ROOT%\\iniciar-%APP_BRAND%.bat"

powershell -NoProfile -ExecutionPolicy Bypass -Command "\$ws = New-Object -ComObject WScript.Shell; \$sc = \$ws.CreateShortcut('%USERPROFILE%\\Desktop\\%APP_BRAND%.lnk'); \$sc.TargetPath = '%INSTALL_ROOT%\\iniciar-%APP_BRAND%.bat'; \$sc.WorkingDirectory = '%INSTALL_ROOT%'; \$sc.Description = '%APP_BRAND% - Jogos Plug and Play sem login Google Drive'; \$sc.Save()" >nul 2>&1

call "%INSTALL_ROOT%\\iniciar-%APP_BRAND%.bat"

echo.
echo ================================================================
echo  %APP_BRAND% instalado no disco local! Voce ja pode remover o pendrive.
echo ================================================================
echo  Pasta local:    %INSTALL_ROOT%
echo  Biblioteca:     %GAMES_ROOT%\\Biblioteca
echo  Seu perfil:     %GAMES_ROOT%\\Saves\\%PLAYER_SAFE%
echo  Nuvem publica:  Ativa sem login Google Drive (%PUBLIC_FOLDER_ID%)
echo.
pause
EOF

# 4.2 Linux sem root (instalar-neste-pc.sh) com detecção de disco local não-rede fora do $HOME
cat > "$KIT_DIR/instalar-neste-pc.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail

KIT_DIR="\$(cd "\$(dirname "\${BASH_SOURCE[0]}")" && pwd)"
APP_BRAND="$APP_BRAND"
APP_SLUG="$APP_SLUG"
APP_EDITION="$EDITION_LOWER"
PUBLIC_FOLDER_ID="$PUBLIC_FOLDER_ID"
EOF

cat >> "$KIT_DIR/instalar-neste-pc.sh" <<'EOF'

PLAYER_NAME="${1:-${USER:-jogador}}"
CUSTOM_INSTALL_ROOT="${2:-${IFCLOUD_INSTALL_DIR:-}}"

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

is_network_or_virtual_fstype() {
  case "$1" in
    nfs|nfs4|cifs|smb3|smbfs|sshfs|fuse.sshfs|fuse.rclone|davfs|fuse.davfs2|glusterfs|ceph|afpfs|ncpfs|lustre|9p|proc|sysfs|devtmpfs|devpts|cgroup|cgroup2|pstore|securityfs|debugfs|tracefs|configfs|fusectl|mqueue|hugetlbfs|autofs|binfmt_misc|squashfs|overlay|ramfs|fuse.portal|fuse.gvfsd-fuse|efivarfs|bpf)
      return 0
      ;;
    *)
      return 1
      ;;
  esac
}

get_mount_fstype() {
  local target="$1"
  df -PT "$target" 2>/dev/null | awk 'NR==2 {print $2}'
}

get_mount_device() {
  local target="$1"
  df -P "$target" 2>/dev/null | awk 'NR==2 {print $1}'
}

get_avail_kb() {
  local target="$1"
  df -Pk "$target" 2>/dev/null | awk 'NR==2 {print $4}'
}

can_write_dir() {
  local dir="$1"
  mkdir -p "$dir" 2>/dev/null || return 1
  local probe="$dir/.ifcloud_write_test_$$"
  if ( : > "$probe" ) 2>/dev/null; then
    rm -f "$probe" 2>/dev/null || true
    return 0
  fi
  return 1
}

detect_local_disk_install_root() {
  if [[ -n "$CUSTOM_INSTALL_ROOT" ]]; then
    echo "$CUSTOM_INSTALL_ROOT"
    return 0
  fi

  local kit_dev best_dir="" best_kb=0
  kit_dev="$(get_mount_device "$KIT_DIR" || true)"
  local home_real
  home_real="$(cd "$HOME" 2>/dev/null && pwd -P || echo "$HOME")"

  # 1) Procura discos/partições locais secundárias (NÃO rede, NÃO pendrive, fora do $HOME)
  while read -r dev mnt fstype opts _ _; do
    mnt="${mnt//\\040/ }"
    [[ -z "$mnt" || "$mnt" == "/" || "$mnt" == "/boot"* || "$mnt" == "/efi"* || "$mnt" == "/snap"* ]] && continue
    [[ "$dev" == "$kit_dev" ]] && continue
    [[ "$mnt" == "$home_real"* ]] && continue
    is_network_or_virtual_fstype "$fstype" && continue
    [[ "$fstype" == "tmpfs" ]] && continue
    [[ ",$opts," == *",ro,"* ]] && continue

    # Prioriza pontos típicos de discos locais/dados/partições
    case "$mnt" in
      /mnt/*|/media/*|/run/media/*|/data*|/dados*|/jogos*|/srv/*|/home/shared*|/var/lib/*|/opt*)
        ;;
      *)
        continue
        ;;
    esac

    local avail_kb
    avail_kb="$(get_avail_kb "$mnt" || echo 0)"
    [[ "$avail_kb" -lt 262144 ]] && continue # mínimo 256 MB livres

    local candidate="$mnt/$APP_BRAND"
    if can_write_dir "$candidate"; then
      if [[ "$avail_kb" -gt "$best_kb" ]]; then
        best_kb="$avail_kb"
        best_dir="$candidate"
      fi
    fi
  done < /proc/mounts

  if [[ -n "$best_dir" ]]; then
    echo "$best_dir"
    return 0
  fi

  # 2) Fora do diretório do usuário ($HOME), no disco local do sistema
  for base in "/opt/$APP_BRAND" "/var/tmp/$APP_BRAND" "/tmp/$APP_BRAND"; do
    local parent
    parent="$(dirname "$base")"
    [[ -d "$parent" ]] || continue
    local pfs
    pfs="$(get_mount_fstype "$parent" || true)"
    is_network_or_virtual_fstype "$pfs" && continue
    local avail_kb
    avail_kb="$(get_avail_kb "$parent" || echo 0)"
    [[ "$avail_kb" -lt 131072 ]] && continue
    if can_write_dir "$base"; then
      echo "$base"
      return 0
    fi
  done

  # 3) Último fallback: dentro do $HOME apenas se não for rede (ou se tudo fora falhou)
  local fallback="${XDG_DATA_HOME:-$HOME/.local/share}/$APP_SLUG"
  echo "$fallback"
}

echo "================================================================"
echo " $APP_BRAND — Instalador Plug & Play de Jogos (Sem Root)"
echo "================================================================"
echo "[1/4] Detectando disco local (fora da rede e fora do usuário)..."
INSTALL_ROOT="$(detect_local_disk_install_root)"
INSTALL_FS="$(get_mount_fstype "$(dirname "$INSTALL_ROOT")" 2>/dev/null || echo "local")"
INSTALL_APP_DIR="$INSTALL_ROOT/app"
DATA_DIR="$INSTALL_ROOT/data"
GAMES_ROOT="$INSTALL_ROOT/Jogos"
INSTALL_BIN="$INSTALL_ROOT/$APP_SLUG"
ICON_FILE="$INSTALL_APP_DIR/build/icon.png"

echo "  Disco escolhido: $INSTALL_ROOT (fs: $INSTALL_FS)"

mkdir -p \
  "$INSTALL_APP_DIR/bin" \
  "$INSTALL_APP_DIR/native" \
  "$INSTALL_APP_DIR/build" \
  "$DATA_DIR" \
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
  cp -f "$KIT_DIR/bin/linux/icon.png" "$ICON_FILE"
fi
if [[ -f "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" ]]; then
  cp -f "$KIT_DIR/bin/linux/DriveSync-Linux-x64.AppImage" "$INSTALL_APP_DIR/DriveSync-Linux-x64.AppImage"
  chmod +x "$INSTALL_APP_DIR/DriveSync-Linux-x64.AppImage"
fi

echo "[3/4] Copiando biblioteca seed via USB sem sobrescrever saves locais..."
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

# Copia emuladores portáteis para $INSTALL_APP_DIR/emulators (detectados automaticamente pelo motor)
if [[ -d "$KIT_DIR/seed/Jogos/Emuladores-Portateis" ]] && [[ -n "$(ls -A "$KIT_DIR/seed/Jogos/Emuladores-Portateis" 2>/dev/null || true)" ]]; then
  echo "  Instalando emuladores portáteis em $INSTALL_APP_DIR/emulators..."
  mkdir -p "$INSTALL_APP_DIR/emulators"
  copy_tree_safe "$KIT_DIR/seed/Jogos/Emuladores-Portateis" "$INSTALL_APP_DIR/emulators" 0
  chmod +x "$INSTALL_APP_DIR/emulators/"*.AppImage "$INSTALL_APP_DIR/emulators/rclone" 2>/dev/null || true
fi

if [[ -f "$KIT_DIR/seed/ifcloud-catalog.json.gz" ]]; then
  cp -f "$KIT_DIR/seed/ifcloud-catalog.json.gz" "$INSTALL_APP_DIR/ifcloud-catalog.json.gz"
fi

# Restaura configs/BIOS/firmwares portáteis (se presentes no pendrive) sem sobrescrever existentes
if [[ -d "$KIT_DIR/seed/Emuladores-Config" ]]; then
  echo "  Restaurando configurações, BIOS e firmwares dos emuladores..."
  if [[ -d "$KIT_DIR/seed/Emuladores-Config/config" ]]; then
    mkdir -p "${XDG_CONFIG_HOME:-$HOME/.config}" 2>/dev/null || true
    copy_tree_safe "$KIT_DIR/seed/Emuladores-Config/config" "${XDG_CONFIG_HOME:-$HOME/.config}" 1 2>/dev/null || true
  fi
  if [[ -d "$KIT_DIR/seed/Emuladores-Config/share" ]]; then
    mkdir -p "${XDG_DATA_HOME:-$HOME/.local/share}" 2>/dev/null || true
    copy_tree_safe "$KIT_DIR/seed/Emuladores-Config/share" "${XDG_DATA_HOME:-$HOME/.local/share}" 1 2>/dev/null || true
  fi
fi

echo "[4/4] Criando iniciador $APP_BRAND ($INSTALL_BIN) e atalhos..."
cat > "$INSTALL_BIN" <<LAUNCHER_EOF
#!/usr/bin/env bash
set -euo pipefail

INSTALL_ROOT="$INSTALL_ROOT"
APP_DIR="$INSTALL_APP_DIR"
ENGINE_BIN="\$APP_DIR/bin/drivesyncd"
TRAY_BIN="\$APP_DIR/bin/drivesync-tray"
UI_SCRIPT="\$APP_DIR/native/drivesync_ui.py"
APPIMAGE_BIN="\$APP_DIR/DriveSync-Linux-x64.AppImage"

export DRIVESYNC_EDITION="$APP_EDITION"
export DRIVESYNC_APP_NAME="$APP_BRAND"
export DRIVESYNC_DATA_DIR="\${DRIVESYNC_DATA_DIR:-$DATA_DIR}"
export DRIVESYNC_ENGINE_BIN="\$ENGINE_BIN"
export DRIVESYNC_LAUNCHER="$INSTALL_BIN"
export DRIVESYNC_ICON="$ICON_FILE"
export IFCLOUD_PUBLIC_FOLDER_ID="\${IFCLOUD_PUBLIC_FOLDER_ID:-$PUBLIC_FOLDER_ID}"
export IFCLOUD_GAMES_ROOT="\${IFCLOUD_GAMES_ROOT:-$GAMES_ROOT}"
export IFCLOUD_PLAYER_NAME="\${IFCLOUD_PLAYER_NAME:-$PLAYER_SAFE}"
export IFCLOUD_CATALOG_PATH="\${IFCLOUD_CATALOG_PATH:-\$APP_DIR/ifcloud-catalog.json.gz}"
export WINEPREFIX="\${WINEPREFIX:-$INSTALL_ROOT/wineprefix}"
export GOMEMLIMIT="\${GOMEMLIMIT:-96MiB}"
export GOGC="\${GOGC:-30}"

STATE_FILE="\$DRIVESYNC_DATA_DIR/daemon.json"

is_daemon_alive() {
  [ -f "\$STATE_FILE" ] || return 1
  local pid
  pid="\$(sed -n 's/.*"pid"[[:space:]]*:[[:space:]]*\\([0-9][0-9]*\\).*/\\1/p' "\$STATE_FILE" | head -n1)"
  [ -n "\$pid" ] && kill -0 "\$pid" 2>/dev/null
}

start_daemon_if_needed() {
  if [[ -x "\$ENGINE_BIN" ]] && ! is_daemon_alive; then
    nohup "\$ENGINE_BIN" --data-dir "\$DRIVESYNC_DATA_DIR" --port 0 --auto-token </dev/null >/dev/null 2>&1 &
    for _ in \$(seq 1 40); do
      is_daemon_alive && break
      sleep 0.1
    done
  fi
}

start_tray_if_needed() {
  if [[ -x "\$TRAY_BIN" ]] && ! pgrep -f "\$APP_DIR/bin/[d]rivesync-tray" >/dev/null 2>&1; then
    nohup "\$TRAY_BIN" </dev/null >/dev/null 2>&1 &
  fi
}

if [[ "\${1:-}" == "--status" ]]; then
  if is_daemon_alive; then
    echo "$APP_BRAND ativo (\$STATE_FILE)"
    cat "\$STATE_FILE"
    exit 0
  else
    echo "$APP_BRAND parado"
    exit 1
  fi
fi

start_daemon_if_needed
start_tray_if_needed

if [[ "\${1:-}" == "--daemon" || "\${1:-}" == "--tray" || "\${1:-}" == "--minimized" ]]; then
  exit 0
fi

if [[ -f "\$UI_SCRIPT" ]] && python3 -c "import gi; gi.require_version('Gtk', '3.0'); from gi.repository import Gtk" >/dev/null 2>&1; then
  exec python3 "\$UI_SCRIPT" "\$@"
fi

if [[ -x "\$APPIMAGE_BIN" ]]; then
  exec "\$APPIMAGE_BIN" "\$@"
fi

echo "Motor $APP_BRAND ativo em segundo plano (\$ENGINE_BIN)."
LAUNCHER_EOF
chmod +x "$INSTALL_BIN"

# Cria symlink e atalhos opcionais se o $HOME permitir escrita (sem falhar se o $HOME for restrito/rede)
USER_BIN_DIR="$HOME/.local/bin"
if mkdir -p "$USER_BIN_DIR" 2>/dev/null; then
  ln -sf "$INSTALL_BIN" "$USER_BIN_DIR/$APP_SLUG" 2>/dev/null || true
fi

XDG_DATA_ROOT="${XDG_DATA_HOME:-$HOME/.local/share}"
DESKTOP_FILE="$XDG_DATA_ROOT/applications/$APP_SLUG.desktop"
if mkdir -p "$(dirname "$DESKTOP_FILE")" 2>/dev/null; then
  cat > "$DESKTOP_FILE" <<DESKTOP_EOF
[Desktop Entry]
Type=Application
Name=$APP_BRAND
GenericName=Jogos Plug & Play na Nuvem
Comment=Biblioteca de jogos plug & play sem login no Google Drive com saves isolados por jogador
Exec=$INSTALL_BIN %U
Icon=$ICON_FILE
Terminal=false
Categories=Game;Network;Utility;
StartupNotify=true
DESKTOP_EOF
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "$(dirname "$DESKTOP_FILE")" >/dev/null 2>&1 || true
  fi
fi

for desk_dir in "$HOME/Desktop" "$HOME/Área de Trabalho"; do
  if [[ -d "$desk_dir" && -w "$desk_dir" && -f "$DESKTOP_FILE" ]]; then
    cp -f "$DESKTOP_FILE" "$desk_dir/$APP_BRAND.desktop" 2>/dev/null || true
    chmod +x "$desk_dir/$APP_BRAND.desktop" 2>/dev/null || true
  fi
done

# Inicia o motor local sem travar o ponto de montagem do pendrive (a menos que IFCLOUD_NO_AUTOSTART=1)
if [[ "${IFCLOUD_NO_AUTOSTART:-0}" != "1" ]]; then
  (
    cd "$INSTALL_ROOT"
    "$INSTALL_BIN" --daemon >/dev/null 2>&1 || true
  )
fi

echo
echo "================================================================"
echo " $APP_BRAND instalado em disco local! Já pode retirar o pendrive."
echo "================================================================"
echo "  Pasta local:    $INSTALL_ROOT"
echo "  Executável:     $INSTALL_BIN"
echo "  Biblioteca:     $GAMES_ROOT/Biblioteca"
echo "  Saves isolados: $GAMES_ROOT/Saves/$PLAYER_SAFE"
echo "  Nuvem pública:  Ativa sem login Google Drive ($PUBLIC_FOLDER_ID)"
echo "  Para abrir:     $INSTALL_BIN"
EOF
chmod +x "$KIT_DIR/instalar-neste-pc.sh" 2>/dev/null || true

# 4.3 macOS sem sudo (instalar-neste-mac.sh)
cat > "$KIT_DIR/instalar-neste-mac.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail

KIT_DIR="\$(cd "\$(dirname "\${BASH_SOURCE[0]}")" && pwd)"
APP_BRAND="$APP_BRAND"
APP_SLUG="$APP_SLUG"
APP_EDITION="$EDITION_LOWER"
PUBLIC_FOLDER_ID="$PUBLIC_FOLDER_ID"
EOF

cat >> "$KIT_DIR/instalar-neste-mac.sh" <<'EOF'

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

INSTALL_DIR="/Users/Shared/$APP_BRAND"
if ! mkdir -p "$INSTALL_DIR" 2>/dev/null || [[ ! -w "$INSTALL_DIR" ]]; then
  INSTALL_DIR="$HOME/Applications/$APP_BRAND"
fi

ENGINE_DEST="$INSTALL_DIR/bin/drivesyncd"
DATA_DIR="$INSTALL_DIR/data"
GAMES_ROOT="$INSTALL_DIR/Jogos"
INSTALL_BIN="$INSTALL_DIR/$APP_SLUG"

RAW_ARCH="$(uname -m)"
MAC_ENGINE_SRC="$KIT_DIR/bin/macos/drivesyncd"
MAC_APP_ZIP=""
case "$RAW_ARCH" in
  arm64|aarch64)
    [[ -f "$KIT_DIR/bin/macos/drivesyncd-arm64" ]] && MAC_ENGINE_SRC="$KIT_DIR/bin/macos/drivesyncd-arm64"
    if [[ -f "$KIT_DIR/bin/macos/DriveSync-macOS-arm64.zip" ]]; then
      MAC_APP_ZIP="$KIT_DIR/bin/macos/DriveSync-macOS-arm64.zip"
    elif [[ -f "$KIT_DIR/bin/macos/DriveSync-macOS-x64.zip" ]]; then
      MAC_APP_ZIP="$KIT_DIR/bin/macos/DriveSync-macOS-x64.zip"
    fi
    ;;
  x86_64|amd64)
    [[ -f "$KIT_DIR/bin/macos/drivesyncd-x64" ]] && MAC_ENGINE_SRC="$KIT_DIR/bin/macos/drivesyncd-x64"
    if [[ -f "$KIT_DIR/bin/macos/DriveSync-macOS-x64.zip" ]]; then
      MAC_APP_ZIP="$KIT_DIR/bin/macos/DriveSync-macOS-x64.zip"
    elif [[ -f "$KIT_DIR/bin/macos/DriveSync-macOS-arm64.zip" ]]; then
      MAC_APP_ZIP="$KIT_DIR/bin/macos/DriveSync-macOS-arm64.zip"
    fi
    ;;
esac

echo "[1/4] Preparando pastas locais em $INSTALL_DIR..."
mkdir -p \
  "$INSTALL_DIR/bin" \
  "$INSTALL_DIR/app" \
  "$INSTALL_DIR/build" \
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
if [[ -f "$KIT_DIR/seed/ifcloud-catalog.json.gz" ]]; then
  cp -f "$KIT_DIR/seed/ifcloud-catalog.json.gz" "$INSTALL_DIR/ifcloud-catalog.json.gz"
fi

APP_EXEC=""
if [[ -n "$MAC_APP_ZIP" && -f "$MAC_APP_ZIP" ]]; then
  echo "  Extraindo interface desktop ($APP_BRAND) para $INSTALL_DIR/app..."
  rm -rf "$INSTALL_DIR/app"
  mkdir -p "$INSTALL_DIR/app"
  if command -v ditto >/dev/null 2>&1; then
    ditto -xk "$MAC_APP_ZIP" "$INSTALL_DIR/app"
  elif command -v unzip >/dev/null 2>&1; then
    unzip -oq "$MAC_APP_ZIP" -d "$INSTALL_DIR/app"
  fi
  if command -v xattr >/dev/null 2>&1; then
    xattr -dr com.apple.quarantine "$INSTALL_DIR/app" 2>/dev/null || true
  fi
  if [[ -x "$INSTALL_DIR/app/DriveSync.app/Contents/MacOS/DriveSync" ]]; then
    APP_EXEC="$INSTALL_DIR/app/DriveSync.app/Contents/MacOS/DriveSync"
  else
    APP_EXEC="$(find "$INSTALL_DIR/app" -maxdepth 4 -type f -path "*.app/Contents/MacOS/*" 2>/dev/null | head -n1 || true)"
  fi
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

# Copia emuladores portáteis para $INSTALL_DIR/emulators (detectados automaticamente pelo motor)
if [[ -d "$KIT_DIR/seed/Jogos/Emuladores-Portateis" ]] && [[ -n "$(ls -A "$KIT_DIR/seed/Jogos/Emuladores-Portateis" 2>/dev/null || true)" ]]; then
  echo "  Instalando emuladores portáteis em $INSTALL_DIR/emulators..."
  mkdir -p "$INSTALL_DIR/emulators"
  copy_tree_safe "$KIT_DIR/seed/Jogos/Emuladores-Portateis" "$INSTALL_DIR/emulators" 0
fi

echo "[4/4] Configurando iniciador $APP_BRAND..."
cat > "$INSTALL_BIN" <<LAUNCHER_EOF
#!/usr/bin/env bash
set -euo pipefail
export DRIVESYNC_EDITION="$APP_EDITION"
export DRIVESYNC_APP_NAME="$APP_BRAND"
export DRIVESYNC_DATA_DIR="\${DRIVESYNC_DATA_DIR:-$DATA_DIR}"
export DRIVESYNC_ENGINE_BIN="$ENGINE_DEST"
export IFCLOUD_PUBLIC_FOLDER_ID="\${IFCLOUD_PUBLIC_FOLDER_ID:-$PUBLIC_FOLDER_ID}"
export IFCLOUD_GAMES_ROOT="\${IFCLOUD_GAMES_ROOT:-$GAMES_ROOT}"
export IFCLOUD_PLAYER_NAME="\${IFCLOUD_PLAYER_NAME:-$PLAYER_SAFE}"
export IFCLOUD_CATALOG_PATH="\${IFCLOUD_CATALOG_PATH:-$INSTALL_DIR/ifcloud-catalog.json.gz}"
export GOMEMLIMIT="\${GOMEMLIMIT:-96MiB}"
export GOGC="\${GOGC:-30}"
if [[ "\${1:-}" != "--daemon" && -n "$APP_EXEC" && -x "$APP_EXEC" ]]; then
  exec "$APP_EXEC" "\$@"
fi
exec "$ENGINE_DEST" --data-dir "\$DRIVESYNC_DATA_DIR" --port 0 --auto-token
LAUNCHER_EOF
chmod +x "$INSTALL_BIN"

APP_WRAPPER="$INSTALL_DIR/$APP_BRAND.app"
mkdir -p "$APP_WRAPPER/Contents/MacOS" "$APP_WRAPPER/Contents/Resources"
cat > "$APP_WRAPPER/Contents/Info.plist" <<PLIST_EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key>
  <string>$APP_BRAND</string>
  <key>CFBundleIdentifier</key>
  <string>com.drivesync.$APP_SLUG</string>
  <key>CFBundleName</key>
  <string>$APP_BRAND</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>1.0</string>
  <key>LSMinimumSystemVersion</key>
  <string>11.0</string>
</dict>
</plist>
PLIST_EOF
cat > "$APP_WRAPPER/Contents/MacOS/$APP_BRAND" <<WRAP_EOF
#!/usr/bin/env bash
exec "$INSTALL_BIN" "\$@"
WRAP_EOF
chmod +x "$APP_WRAPPER/Contents/MacOS/$APP_BRAND"

for shortcut_dir in "$HOME/Desktop" "$HOME/Applications"; do
  if [[ -d "$shortcut_dir" && -w "$shortcut_dir" ]]; then
    rm -rf "$shortcut_dir/$APP_BRAND.app" 2>/dev/null || true
    cp -R "$APP_WRAPPER" "$shortcut_dir/$APP_BRAND.app" 2>/dev/null || true
  fi
done

if [[ "${IFCLOUD_NO_AUTOSTART:-0}" != "1" ]]; then
  nohup "$INSTALL_BIN" </dev/null >/dev/null 2>&1 &
fi

echo
echo "Instalação local do $APP_BRAND no macOS concluída! Você já pode ejetar o pendrive."
echo "  Pasta local:    $INSTALL_DIR"
echo "  Aplicativo:     $APP_WRAPPER"
echo "  Executável:     $INSTALL_BIN"
echo "  Biblioteca:     $GAMES_ROOT/Biblioteca"
echo "  Saves isolados: $GAMES_ROOT/Saves/$PLAYER_SAFE"
EOF
chmod +x "$KIT_DIR/instalar-neste-mac.sh" 2>/dev/null || true

echo "[5/5] Gravando guia LEIA-ME.txt e manifesto do kit..."
cat > "$KIT_DIR/LEIA-ME.txt" <<EOF
$APP_BRAND v$APP_VERSION — Kit Pendrive Plug & Play (Jogos)
================================================================

Como instalar em qualquer PC sem permissão de administrador/root/sudo:
  - Windows 10/11: execute "instalar-neste-pc.bat" (duplo clique)
  - Linux x86_64:  execute "bash instalar-neste-pc.sh"
  - macOS:         execute "bash instalar-neste-mac.sh"

Nos 3 sistemas (Windows, Linux e macOS), o $APP_BRAND abre a mesma
interface simplificada focada apenas em Jogos, Emuladores e Configurações,
sem exigir login no Google Drive.

O que o $APP_BRAND faz automaticamente:
  1. Detecta um disco LOCAL físico que NÃO seja rede e instala FORA da pasta
     do usuário (ideal para PCs de laboratório/escola com home em rede).
  2. Acessa a biblioteca pública de jogos na nuvem SEM precisar de login
     no Google Drive (streaming direto sob demanda + cache local).
  3. Copia a biblioteca seed/Jogos/ do pendrive sem sobrescrever saves.
  4. Cria saves isolados por jogador em <DiscoLocal>/$APP_BRAND/Jogos/Saves/<Jogador>/.
  5. Roda 100% do disco local, liberando o pendrive imediatamente após a instalação.

Estrutura do Kit:
  - bin/windows/                 -> Motor drivesyncd.exe e app portátil ($APP_BRAND)
  - bin/linux/                   -> Motor drivesyncd (estático), bandeja e UI nativa GTK3 ($APP_BRAND)
  - bin/macos/                   -> Motor drivesyncd e app portátil ($APP_BRAND) (Apple Silicon e Intel)
  - seed/Jogos/Biblioteca/       -> Jogos offline prontos para cópia rápida
  - seed/Jogos/Saves/            -> Saves isolados por jogador
  - seed/Jogos/Emuladores-Portateis/ -> Emuladores portáteis
  - seed/Jogos/Freeware-OpenSource/  -> Jogos gratuitos e open-source
EOF

cat > "$KIT_DIR/seed/Jogos/README.txt" <<EOF
$APP_BRAND — Estrutura de Jogos Plug & Play
=====================================

- Biblioteca/             -> ISOs, ROMs e jogos de PC/console (até 32 GiB por arquivo).
- Saves/<Jogador>/        -> Pasta de progresso isolada por perfil de jogador.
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
  "name": "$KIT_FOLDER_NAME",
  "brand": "$APP_BRAND",
  "edition": "$EDITION_LOWER",
  "version": "$APP_VERSION",
  "generatedAt": "$GENERATED_AT",
  "publicGamesFolderId": "$PUBLIC_FOLDER_ID",
  "requiresGoogleLogin": false,
  "localDiskAutoDetect": true,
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
echo "Kit Pendrive $APP_BRAND gerado com sucesso!"
echo "  Destino:   $KIT_DIR"
echo "  Binários:  ${#COPIED_BINARIES[@]} arquivo(s) copiado(s)"
echo "  Nuvem:     Pasta pública sem login ($PUBLIC_FOLDER_ID)"
echo "  Seed USB:  $SEED_COPIED"
echo "  Scripts:   instalar-neste-pc.bat | instalar-neste-pc.sh | instalar-neste-mac.sh"
