#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
ENGINE_DIR="$REPO_ROOT/apps/engine"
OUT_DESKTOP_BIN="$REPO_ROOT/apps/desktop/resources/bin"
OUT_ENGINE_BIN="$ENGINE_DIR/bin"

TARGET="${1:-current}"

mkdir -p "$OUT_DESKTOP_BIN" "$OUT_ENGINE_BIN"

sync_webui_dist() {
  local desktop_dist="$REPO_ROOT/apps/desktop/dist"
  local webui_dist="$ENGINE_DIR/internal/api/webui/dist"
  if [[ -f "$desktop_dist/index.html" ]]; then
    echo "[build-engine] Sincronizando webui/dist a partir de apps/desktop/dist..."
    rm -rf "$webui_dist"
    mkdir -p "$webui_dist"
    cp -R "$desktop_dist/." "$webui_dist/"
  elif [[ ! -f "$webui_dist/index.html" ]]; then
    echo "[build-engine] Criando placeholder mínimo em internal/api/webui/dist..."
    mkdir -p "$webui_dist"
    cat > "$webui_dist/index.html" <<'HTML'
<!doctype html><html><meta charset="utf-8"><title>IFCloud</title><body>Motor ativo.</body></html>
HTML
  fi
}

sync_webui_dist

build_target() {
  local goos="$1"
  local goarch="$2"
  local ext=""
  if [[ "$goos" == "windows" ]]; then
    ext=".exe"
  fi
  local ldflags="-s -w"
  if [[ -n "${DRIVESYNC_GOOGLE_CLIENT_ID:-}" ]]; then
    ldflags="$ldflags -X 'github.com/brendha/drivesync/engine/internal/drive.BuildGoogleClientID=${DRIVESYNC_GOOGLE_CLIENT_ID}'"
  fi
  if [[ -n "${DRIVESYNC_GOOGLE_CLIENT_SECRET:-}" ]]; then
    ldflags="$ldflags -X 'github.com/brendha/drivesync/engine/internal/drive.BuildGoogleClientSecret=${DRIVESYNC_GOOGLE_CLIENT_SECRET}'"
  fi

  local os_subdir="linux"
  if [[ "$goos" == "windows" ]]; then
    os_subdir="win"
  elif [[ "$goos" == "darwin" ]]; then
    os_subdir="mac"
  fi
  mkdir -p "$OUT_DESKTOP_BIN/$os_subdir"

  local host_os host_arch
  host_os="$(go env GOOS)"
  host_arch="$(go env GOARCH)"

  for cmd in drivesyncd ifcloudd; do
    local bin_name="${cmd}${ext}"
    echo "[build-engine] Compilando $goos/$goarch -> $bin_name"
    (
      cd "$ENGINE_DIR"
      GOOS="$goos" GOARCH="$goarch" CGO_ENABLED=0 \
        go build -buildvcs=false -trimpath -ldflags="$ldflags" -o "$OUT_ENGINE_BIN/${goos}-${goarch}-${bin_name}" "./cmd/${cmd}"
    )

    cp "$OUT_ENGINE_BIN/${goos}-${goarch}-${bin_name}" "$OUT_DESKTOP_BIN/$os_subdir/$bin_name"
    if [[ "$goos" == "darwin" ]]; then
      local mac_arch_dir="mac-arm64"
      if [[ "$goarch" == "amd64" ]]; then
        mac_arch_dir="mac-x64"
      fi
      mkdir -p "$OUT_DESKTOP_BIN/$mac_arch_dir"
      cp "$OUT_ENGINE_BIN/${goos}-${goarch}-${bin_name}" "$OUT_DESKTOP_BIN/$mac_arch_dir/$bin_name"
      chmod +x "$OUT_DESKTOP_BIN/$mac_arch_dir/$bin_name"
    fi

    if [[ "$TARGET" != "all" ]] || [[ "$goos" == "$host_os" && "$goarch" == "$host_arch" ]]; then
      cp "$OUT_ENGINE_BIN/${goos}-${goarch}-${bin_name}" "$OUT_ENGINE_BIN/$bin_name"
      if [[ "$goos" != "windows" ]]; then
        chmod +x "$OUT_ENGINE_BIN/$bin_name"
      fi
    fi

    if [[ "$goos" != "windows" ]]; then
      chmod +x "$OUT_DESKTOP_BIN/$os_subdir/$bin_name"
    fi
  done
}

finalize_macos_default_bin() {
  mkdir -p "$OUT_DESKTOP_BIN/mac"
  local host_os host_arch
  host_os="$(go env GOOS)"
  host_arch="$(go env GOARCH)"

  for cmd in drivesyncd ifcloudd; do
    local arm_bin="$OUT_DESKTOP_BIN/mac-arm64/${cmd}"
    local x64_bin="$OUT_DESKTOP_BIN/mac-x64/${cmd}"
    local default_bin="$OUT_DESKTOP_BIN/mac/${cmd}"

    if [[ -f "$arm_bin" && -f "$x64_bin" ]] && command -v lipo >/dev/null 2>&1; then
      echo "[build-engine] Gerando binário universal macOS (arm64 + x86_64) via lipo -> ${cmd}"
      lipo -create -output "$default_bin" "$arm_bin" "$x64_bin"
      chmod +x "$default_bin"
      continue
    fi

    if [[ "$host_os" == "darwin" && "$host_arch" == "amd64" && -f "$x64_bin" ]]; then
      cp "$x64_bin" "$default_bin"
    elif [[ -f "$arm_bin" ]]; then
      cp "$arm_bin" "$default_bin"
    elif [[ -f "$x64_bin" ]]; then
      cp "$x64_bin" "$default_bin"
    fi
    if [[ -f "$default_bin" ]]; then
      chmod +x "$default_bin"
    fi
  done
}

case "$TARGET" in
  current)
    HOST_OS="$(go env GOOS)"
    HOST_ARCH="$(go env GOARCH)"
    build_target "$HOST_OS" "$HOST_ARCH"
    ;;
  linux)
    build_target linux amd64
    ;;
  linux-arm64)
    build_target linux arm64
    ;;
  windows)
    build_target windows amd64
    ;;
  darwin-arm64)
    build_target darwin arm64
    ;;
  darwin-amd64)
    build_target darwin amd64
    ;;
  macos)
    build_target darwin arm64
    build_target darwin amd64
    finalize_macos_default_bin
    ;;
  all)
    build_target linux amd64
    build_target windows amd64
    build_target darwin arm64
    build_target darwin amd64
    finalize_macos_default_bin
    ;;
  *)
    echo "Uso: $0 [current|linux|linux-arm64|windows|darwin-arm64|darwin-amd64|macos|all]" >&2
    exit 2
    ;;
esac
