"""Cliente HTTP + WebSocket RFC 6455 leve (zero dependências externas) para o drivesyncd."""

from __future__ import annotations

import base64
import json
import os
import signal
import socket
import struct
import subprocess
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any, Callable


def default_data_dir() -> Path:
    env = os.environ.get("DRIVESYNC_DATA_DIR", "").strip()
    if env:
        return Path(env)
    xdg = os.environ.get("XDG_CONFIG_HOME", "").strip()
    base = Path(xdg) if xdg else Path.home() / ".config"
    return base / "DriveSync"


def daemon_state_path() -> Path:
    return default_data_dir() / "daemon.json"


def format_bytes(size: int | float | None) -> str:
    n = float(size or 0)
    if n < 1024:
        return f"{int(n)} B"
    for unit in ("KB", "MB", "GB", "TB"):
        n /= 1024.0
        if n < 1024.0 or unit == "TB":
            return f"{n:.2f} {unit}".replace(".", ",")
    return "0 B"


def normalize_email(email: str | None) -> str:
    return (email or "").strip().lower()


def is_pid_alive(pid: int) -> bool:
    if pid <= 0:
        return False
    try:
        os.kill(pid, 0)
        return True
    except PermissionError:
        return True
    except OSError:
        return False


def read_daemon_state() -> dict[str, Any] | None:
    p = daemon_state_path()
    if not p.exists():
        return None
    try:
        data = json.loads(p.read_text("utf-8"))
        if int(data.get("pid", 0)) > 0 and int(data.get("port", 0)) > 0:
            return data
    except Exception:
        return None
    return None


def read_daemon_version(default: str = "0.8.0") -> str:
    st = read_daemon_state()
    if st and str(st.get("version") or "").strip():
        return str(st["version"]).strip()
    return default


def probe_daemon(port: int, timeout: float = 1.5) -> bool:
    try:
        req = urllib.request.Request(f"http://127.0.0.1:{port}/health", method="GET")
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return 200 <= resp.status < 300
    except Exception:
        return False


def resolve_engine_bin() -> str | None:
    candidates = [
        os.environ.get("DRIVESYNC_ENGINE_BIN", ""),
        str(Path.home() / ".local/share/drivesync/app/bin/drivesyncd"),
        str(Path(__file__).resolve().parents[1] / "engine/bin/drivesyncd"),
        str(Path(__file__).resolve().parents[1] / "desktop/resources/bin/linux/drivesyncd"),
    ]
    for c in candidates:
        if c and Path(c).is_file():
            return c
    return None


def ensure_daemon_running() -> dict[str, Any]:
    st = read_daemon_state()
    if st and is_pid_alive(int(st["pid"])) and probe_daemon(int(st["port"])):
        return st

    engine = resolve_engine_bin()
    if not engine:
        raise RuntimeError("Motor drivesyncd não encontrado.")

    env = os.environ.copy()
    env.setdefault("GOMEMLIMIT", "48MiB")
    env.setdefault("GOGC", "30")
    subprocess.Popen(
        [engine, "--port", "0", "--auto-token"],
        stdin=subprocess.DEVNULL,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        start_new_session=True,
        env=env,
    )

    deadline = time.monotonic() + 12.0
    while time.monotonic() < deadline:
        st = read_daemon_state()
        if st and is_pid_alive(int(st["pid"])) and probe_daemon(int(st["port"])):
            return st
        time.sleep(0.15)
    raise RuntimeError("Tempo limite ao iniciar o motor drivesyncd.")


def stop_background_daemon() -> None:
    st = read_daemon_state()
    if st and is_pid_alive(int(st["pid"])):
        try:
            os.kill(int(st["pid"]), signal.SIGTERM)
        except OSError:
            pass
    try:
        subprocess.run(
            ["pkill", "-TERM", "-f", "drivesync-tray"],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            check=False,
        )
    except Exception:
        pass


class DaemonClient:
    """Cliente HTTP + WebSocket local leve para a API do drivesyncd."""

    def __init__(self, port: int, token: str = "") -> None:
        self.port = int(port)
        self.token = token or ""
        self.base_url = f"http://127.0.0.1:{self.port}"

    def _reload_daemon_endpoint(self) -> bool:
        st = read_daemon_state()
        if not st:
            return False
        new_port = int(st.get("port", 0))
        new_token = str(st.get("token") or "")
        if new_port > 0 and (new_port != self.port or new_token != self.token):
            self.port = new_port
            self.token = new_token
            self.base_url = f"http://127.0.0.1:{self.port}"
            return True
        return False

    def request(
        self,
        path: str,
        method: str = "GET",
        body: Any | None = None,
        raw_body: bytes | None = None,
        timeout: float = 30.0,
    ) -> Any:
        data: bytes | None = None
        if raw_body is not None:
            data = raw_body
        elif body is not None:
            data = json.dumps(body).encode("utf-8")

        for attempt in range(2):
            url = f"{self.base_url}{path}"
            headers = {
                "X-DriveSync-Token": self.token,
                "Accept": "application/json",
            }
            if data is not None:
                headers["Content-Type"] = "application/json"

            req = urllib.request.Request(url, data=data, headers=headers, method=method)
            try:
                with urllib.request.urlopen(req, timeout=timeout) as resp:
                    raw = resp.read().decode("utf-8", errors="replace").strip()
                    return json.loads(raw) if raw else {}
            except urllib.error.HTTPError as exc:
                if exc.code == 401 and attempt == 0 and self._reload_daemon_endpoint():
                    continue
                err_body = exc.read().decode("utf-8", errors="replace")
                msg = f"Erro HTTP {exc.code}"
                try:
                    parsed = json.loads(err_body)
                    if isinstance(parsed, dict) and parsed.get("error"):
                        msg = str(parsed["error"])
                except Exception:
                    if err_body.strip():
                        msg = err_body.strip()
                raise RuntimeError(msg) from exc
            except (urllib.error.URLError, OSError) as exc:
                if attempt == 0 and self._reload_daemon_endpoint():
                    continue
                raise RuntimeError(f"Sem conexão com o motor drivesyncd ({exc}). Tente clicar em Atualizar.") from exc

    # --- Endpoints do Daemon ---

    def get_snapshot(self) -> dict[str, Any]:
        return self.request("/api/snapshot")

    def sync_all(self) -> dict[str, Any]:
        return self.request("/api/sync-all", method="POST")

    def sync_now(self, folder_id: str) -> dict[str, Any]:
        return self.request(f"/api/folders/{urllib.parse.quote(folder_id, safe='')}/sync", method="POST")

    def sync_unified(self, folder_id: str, commit_message: str = "", push_github: bool = True) -> dict[str, Any]:
        payload: dict[str, Any] = {"pushGitHub": push_github}
        if commit_message.strip():
            payload["commitMessage"] = commit_message.strip()
        return self.request(
            f"/api/folders/{urllib.parse.quote(folder_id, safe='')}/sync-unified",
            method="POST",
            body=payload,
            timeout=120.0,
        )

    def create_folder(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/folders", method="POST", body=payload)

    def update_folder(self, folder: dict[str, Any]) -> dict[str, Any]:
        fid = urllib.parse.quote(folder["id"], safe="")
        return self.request(f"/api/folders/{fid}", method="PUT", body=folder)

    def delete_folder(self, folder_id: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}", method="DELETE")

    def list_folder_contents(self, folder_id: str, subpath: str = "") -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        q = urllib.parse.urlencode({"subpath": subpath})
        return self.request(f"/api/folders/{fid}/files?{q}")

    def create_subfolder(self, folder_id: str, subpath: str, name: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/mkdir", method="POST", body={"subpath": subpath, "name": name})

    def import_local_paths(self, folder_id: str, subpath: str, paths: list[str]) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(
            f"/api/folders/{fid}/import-paths",
            method="POST",
            body={"subpath": subpath, "paths": paths},
            timeout=120.0,
        )

    def generate_invite(self, folder_id: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/invite", method="POST")

    def share_folder(self, folder_id: str, access_type: str, role: str, email: str = "") -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(
            f"/api/folders/{fid}/share",
            method="POST",
            body={"accessType": access_type, "role": role, "email": email},
        )

    def resend_kept_file(self, folder_id: str, relative_path: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/resend", method="POST", body={"relativePath": relative_path})

    def list_drive_folders(self, parent_id: str = "root", shared: bool = False) -> list[dict[str, Any]]:
        q = urllib.parse.urlencode({"parentId": parent_id, "shared": "true" if shared else "false"})
        return self.request(f"/api/drive/folders?{q}")

    def create_drive_folder(self, name: str, parent_id: str = "root") -> dict[str, Any]:
        return self.request("/api/drive/folders", method="POST", body={"name": name, "parentId": parent_id})

    def resolve_code(self, code_or_link: str) -> dict[str, Any]:
        return self.request("/api/drive/resolve-code", method="POST", body={"codeOrLink": code_or_link})

    def discover_account_folders(self) -> list[dict[str, Any]]:
        return self.request("/api/account/folders")

    def sync_discovered_folders(self, base_path: str, folders: list[dict[str, Any]]) -> list[dict[str, Any]]:
        return self.request(
            "/api/account/sync-discovered",
            method="POST",
            body={"basePath": base_path, "folders": folders},
        )

    def start_oauth(self) -> dict[str, Any]:
        return self.request("/api/auth/oauth/start", method="POST")

    def cancel_oauth(self) -> dict[str, Any]:
        return self.request("/api/auth/oauth/cancel", method="POST")

    def import_rclone(self, remote_name: str = "gdrive") -> dict[str, Any]:
        return self.request("/api/auth/import-rclone", method="POST", body={"remoteName": remote_name})

    def upload_google_json(self, raw_json: bytes) -> dict[str, Any]:
        return self.request("/api/auth/oauth/google-json", method="POST", raw_body=raw_json)

    def disconnect_google(self) -> dict[str, Any]:
        return self.request("/api/auth/disconnect", method="POST")

    def update_settings(self, settings: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/settings", method="PUT", body=settings)

    def forget_device(self, folder_id: str, device_id: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        did = urllib.parse.quote(device_id, safe="")
        return self.request(f"/api/devices/{fid}/{did}", method="DELETE")

    # --- VCS / Branches / Merge Requests ---

    def get_folder_graph(self, folder_id: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/graph")

    def create_branch(self, folder_id: str, name: str, base_branch: str = "") -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        body: dict[str, Any] = {"name": name}
        if base_branch:
            body["baseBranch"] = base_branch
        return self.request(f"/api/folders/{fid}/branches", method="POST", body=body)

    def update_branch_color(self, folder_id: str, branch: str, color: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(
            f"/api/folders/{fid}/branches/color",
            method="POST",
            body={"branch": branch, "color": color},
        )

    def checkout_branch(self, folder_id: str, branch: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/checkout", method="POST", body={"branch": branch})

    def create_commit(self, folder_id: str, message: str, branch: str = "") -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        body: dict[str, Any] = {"message": message}
        if branch:
            body["branch"] = branch
        return self.request(f"/api/folders/{fid}/commits", method="POST", body=body)

    def create_merge_request(
        self, folder_id: str, source_branch: str, target_branch: str, title: str = ""
    ) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        body: dict[str, Any] = {"sourceBranch": source_branch, "targetBranch": target_branch}
        if title:
            body["title"] = title
        return self.request(f"/api/folders/{fid}/merge-requests", method="POST", body=body)

    def vote_merge_request(
        self, folder_id: str, mr_id: str, decision: str, comment: str = "", auto_execute: bool = True
    ) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        mid = urllib.parse.quote(mr_id, safe="")
        return self.request(
            f"/api/folders/{fid}/merge-requests/{mid}/vote",
            method="POST",
            body={"decision": decision, "comment": comment, "autoExecute": auto_execute},
        )

    def execute_merge_request(self, folder_id: str, mr_id: str, strategy: str = "keep_both") -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        mid = urllib.parse.quote(mr_id, safe="")
        return self.request(
            f"/api/folders/{fid}/merge-requests/{mid}/execute",
            method="POST",
            body={"strategy": strategy},
        )

    # --- GitHub ---

    def connect_github(self, token: str = "", use_gh_cli: bool = False) -> dict[str, Any]:
        return self.request("/api/github/connect", method="POST", body={"token": token, "useGhCli": use_gh_cli})

    def disconnect_github(self) -> dict[str, Any]:
        return self.request("/api/github/disconnect", method="POST")

    def list_github_repos(self) -> list[dict[str, Any]]:
        return self.request("/api/github/repos")

    def create_github_repo(self, name: str, description: str = "", private: bool = True) -> dict[str, Any]:
        return self.request(
            "/api/github/repos",
            method="POST",
            body={"name": name, "description": description, "private": private},
        )

    # --- Serviços Externos, Rclone, Rede & Webhooks ---

    def list_external_services(self) -> list[dict[str, Any]]:
        res = self.request("/api/services/external")
        return res if isinstance(res, list) else []

    def save_external_service(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/services/external", method="POST", body=payload)

    def delete_external_service(self, service_id: str) -> dict[str, Any]:
        q = urllib.parse.urlencode({"id": service_id})
        return self.request(f"/api/services/external?{q}", method="DELETE")

    def test_external_service(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/services/external/test", method="POST", body=payload, timeout=30.0)

    def list_rclone_remotes(self) -> dict[str, Any]:
        res = self.request("/api/services/rclone")
        return res if isinstance(res, dict) else {"configPath": "", "remotes": []}

    def list_network_interfaces(self) -> dict[str, Any]:
        res = self.request("/api/services/network")
        return res if isinstance(res, dict) else {"interfaces": []}

    def list_webhooks(self) -> list[dict[str, Any]]:
        res = self.request("/api/webhooks")
        return res if isinstance(res, list) else []

    def save_webhook(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/webhooks", method="POST", body=payload)

    def delete_webhook(self, webhook_id: str) -> dict[str, Any]:
        q = urllib.parse.urlencode({"id": webhook_id})
        return self.request(f"/api/webhooks?{q}", method="DELETE")

    def test_webhook(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/webhooks/test", method="POST", body=payload, timeout=20.0)

    # --- Streaming de Rede, Jogos, WebDAV & Emuladores ---

    def get_stream_status(self) -> dict[str, Any]:
        res = self.request("/api/stream/status")
        return res if isinstance(res, dict) else {}

    def start_stream(
        self,
        port: int | None = None,
        bind_lan: bool | None = None,
        pin: str | None = None,
        cache_max_mb: int | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {}
        if port is not None:
            body["port"] = int(port)
        if bind_lan is not None:
            body["bindLan"] = bool(bind_lan)
        if pin is not None:
            body["pin"] = str(pin)
        if cache_max_mb is not None:
            body["cacheMaxMb"] = int(cache_max_mb)
        return self.request("/api/stream/start", method="POST", body=body)

    def stop_stream(self) -> dict[str, Any]:
        return self.request("/api/stream/stop", method="POST")

    def list_stream_files(self, folder_id: str = "", category: str = "all") -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if folder_id:
            params["folderId"] = folder_id
        if category:
            params["category"] = category
        qs = f"?{urllib.parse.urlencode(params)}" if params else ""
        res = self.request(f"/api/stream/files{qs}")
        return res if isinstance(res, list) else []

    def prefetch_stream_file(self, file_id: str, size_bytes: int = 2 * 1024 * 1024) -> dict[str, Any]:
        return self.request(
            "/api/stream/prefetch",
            method="POST",
            body={"fileId": file_id, "sizeBytes": int(size_bytes)},
            timeout=120.0,
        )

    def create_stream_share_link(
        self, folder_id: str, relative_path: str, ttl_minutes: int = 60
    ) -> dict[str, Any]:
        return self.request(
            "/api/stream/share-link",
            method="POST",
            body={"folderId": folder_id, "relativePath": relative_path, "ttlMinutes": int(ttl_minutes)},
        )

    def list_stream_emulators(self) -> list[dict[str, Any]]:
        res = self.request("/api/stream/emulators")
        return res if isinstance(res, list) else []

    def launch_stream_emulator(self, emulator_id: str, target: str) -> dict[str, Any]:
        return self.request(
            "/api/stream/launch",
            method="POST",
            body={"emulatorId": emulator_id, "target": target},
        )

    def play_stream_item(
        self,
        folder_id: str,
        relative_path: str,
        emulator_id: str = "",
        prefer_cloud: bool = False,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "folderId": folder_id,
            "relativePath": relative_path,
        }
        if emulator_id:
            body["emulatorId"] = emulator_id
        if prefer_cloud:
            body["preferCloud"] = True
        return self.request("/api/stream/play", method="POST", body=body, timeout=120.0)

    def set_stream_file_cloud_only(self, folder_id: str, relative_path: str) -> dict[str, Any]:
        return self.request(
            "/api/stream/cloud-only",
            method="POST",
            body={"folderId": folder_id, "relativePath": relative_path},
            timeout=30.0,
        )

    def clear_stream_cache(self) -> dict[str, Any]:
        return self.request("/api/stream/cache/clear", method="POST")

    def get_hardware_profile(self) -> dict[str, Any]:
        res = self.request("/api/hardware/profile")
        return res if isinstance(res, dict) else {}

    def get_game_metadata(self, title: str, platform: str = "", refresh: bool = False) -> dict[str, Any]:
        qs = urllib.parse.urlencode({
            "title": title,
            "platform": platform,
            "refresh": "1" if refresh else "0",
        })
        res = self.request(f"/api/games/metadata?{qs}", timeout=20.0)
        return res if isinstance(res, dict) else {}

    # --- Gamer Live, Perfis de Jogadores, Saves Isolados & Kit Pendrive ---

    def get_gamer_overview(self) -> dict[str, Any]:
        res = self.request("/api/gamer/overview")
        return res if isinstance(res, dict) else {}

    def init_gamer_library(self, payload: dict[str, Any]) -> dict[str, Any]:
        res = self.request("/api/gamer/init", method="POST", body=payload, timeout=60.0)
        return res if isinstance(res, dict) else {}

    def list_gamer_profiles(self) -> list[dict[str, Any]]:
        res = self.request("/api/gamer/profiles")
        return res if isinstance(res, list) else []

    def create_gamer_profile(self, name: str, avatar_color: str | None = None) -> dict[str, Any]:
        body: dict[str, Any] = {"name": name}
        if avatar_color:
            body["avatarColor"] = avatar_color
        res = self.request("/api/gamer/profiles", method="POST", body=body)
        return res if isinstance(res, dict) else {}

    def delete_gamer_profile(self, player_id: str, delete_files: bool = False) -> dict[str, Any]:
        q = urllib.parse.urlencode({"id": player_id, "deleteFiles": "true" if delete_files else "false"})
        res = self.request(f"/api/gamer/profiles?{q}", method="DELETE")
        return res if isinstance(res, dict) else {}

    def activate_gamer_profile(self, player_id: str) -> dict[str, Any]:
        res = self.request("/api/gamer/profiles/activate", method="POST", body={"playerId": player_id})
        return res if isinstance(res, dict) else {}

    def list_gamer_save_snapshots(self, player_id: str | None = None) -> list[dict[str, Any]]:
        qs = f"?{urllib.parse.urlencode({'playerId': player_id})}" if player_id else ""
        res = self.request(f"/api/gamer/saves/snapshots{qs}")
        return res if isinstance(res, list) else []

    def create_gamer_save_snapshot(self, player_id: str, label: str = "") -> dict[str, Any]:
        body: dict[str, Any] = {"playerId": player_id}
        if label and label.strip():
            body["label"] = label.strip()
        res = self.request("/api/gamer/saves/snapshot", method="POST", body=body, timeout=120.0)
        return res if isinstance(res, dict) else {}

    def restore_gamer_save_snapshot(self, player_id: str, snapshot_id: str) -> dict[str, Any]:
        res = self.request(
            "/api/gamer/saves/restore",
            method="POST",
            body={"playerId": player_id, "snapshotId": snapshot_id},
            timeout=120.0,
        )
        return res if isinstance(res, dict) else {}

    def build_gamer_usb_kit(self, payload: dict[str, Any]) -> dict[str, Any]:
        res = self.request("/api/gamer/usb-kit/build", method="POST", body=payload, timeout=300.0)
        return res if isinstance(res, dict) else {}

    # --- Busca, Ferramentas, Quarentena, Cofre AES-256, Ignore, Integridade, Tags, Backup & Diagnóstico ---

    def search_files(self, query: str = "", ext: str = "", min_size: int = 0) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if query:
            params["q"] = query
        if ext:
            params["ext"] = ext
        if min_size and int(min_size) > 0:
            params["minSize"] = str(int(min_size))
        qs = f"?{urllib.parse.urlencode(params)}" if params else ""
        res = self.request(f"/api/search{qs}", timeout=60.0)
        return res if isinstance(res, list) else []

    def find_duplicates(self) -> dict[str, Any]:
        res = self.request("/api/tools/duplicates", timeout=120.0)
        return res if isinstance(res, dict) else {"groups": [], "totalReclaimableBytes": 0}

    def analyze_storage(self) -> dict[str, Any]:
        res = self.request("/api/tools/storage", timeout=120.0)
        return res if isinstance(res, dict) else {}

    def list_quarantine(self) -> list[dict[str, Any]]:
        res = self.request("/api/quarantine")
        return res if isinstance(res, list) else []

    def restore_quarantine(self, folder_id: str, quarantine_rel_path: str) -> dict[str, Any]:
        return self.request(
            "/api/quarantine/restore",
            method="POST",
            body={"folderId": folder_id, "quarantineRelPath": quarantine_rel_path},
        )

    def purge_quarantine(self, folder_id: str = "", quarantine_rel_path: str = "") -> dict[str, Any]:
        params: dict[str, str] = {}
        if folder_id:
            params["folderId"] = folder_id
        if quarantine_rel_path:
            params["quarantineRelPath"] = quarantine_rel_path
        qs = f"?{urllib.parse.urlencode(params)}" if params else ""
        return self.request(f"/api/quarantine{qs}", method="DELETE")

    def vault_encrypt(self, source_path: str, passphrase: str, dest_path: str = "") -> dict[str, Any]:
        body: dict[str, Any] = {"sourcePath": source_path, "passphrase": passphrase}
        if dest_path:
            body["destPath"] = dest_path
        return self.request("/api/vault/encrypt", method="POST", body=body, timeout=180.0)

    def vault_decrypt(self, source_path: str, passphrase: str, dest_path: str = "") -> dict[str, Any]:
        body: dict[str, Any] = {"sourcePath": source_path, "passphrase": passphrase}
        if dest_path:
            body["destPath"] = dest_path
        return self.request("/api/vault/decrypt", method="POST", body=body, timeout=180.0)

    def get_folder_ignore(self, folder_id: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/ignore")

    def save_folder_ignore(self, folder_id: str, content: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/ignore", method="PUT", body={"content": content})

    def verify_folder_integrity(self, folder_id: str) -> dict[str, Any]:
        fid = urllib.parse.quote(folder_id, safe="")
        return self.request(f"/api/folders/{fid}/verify", method="POST", timeout=180.0)

    def list_tags(self, folder_id: str = "") -> list[dict[str, Any]]:
        qs = f"?{urllib.parse.urlencode({'folderId': folder_id})}" if folder_id else ""
        res = self.request(f"/api/tags{qs}")
        return res if isinstance(res, list) else []

    def save_tag(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/tags", method="POST", body=payload)

    def delete_tag(self, tag_id: str) -> dict[str, Any]:
        q = urllib.parse.urlencode({"id": tag_id})
        return self.request(f"/api/tags?{q}", method="DELETE")

    def export_backup(self) -> dict[str, Any]:
        return self.request("/api/backup/export")

    def import_backup(self, payload: dict[str, Any]) -> dict[str, Any]:
        return self.request("/api/backup/import", method="POST", body=payload)

    def get_diagnostics(self) -> dict[str, Any]:
        return self.request("/api/diagnostics")

    def compact_database(self) -> dict[str, Any]:
        return self.request("/api/diagnostics/compact-db", method="POST", timeout=120.0)

    def set_game_mode(self, enabled: bool) -> dict[str, Any]:
        return self.request("/api/settings/game-mode", method="POST", body={"enabled": bool(enabled)})

    def set_memory_profile(self, profile: str) -> dict[str, Any]:
        return self.request("/api/settings/memory-profile", method="POST", body={"profile": str(profile)})

    # --- WebSocket RFC 6455 em socket puro (sem dependências) ---

    def start_ws_listener(self, on_event: Callable[[dict[str, Any]], None]) -> threading.Event:
        stop_ev = threading.Event()

        def _recv_exact(sock: socket.socket, n: int) -> bytes:
            buf = bytearray()
            while len(buf) < n:
                chunk = sock.recv(n - len(buf))
                if not chunk:
                    raise EOFError("ws closed")
                buf.extend(chunk)
            return bytes(buf)

        def _run() -> None:
            delay = 2.0
            while not stop_ev.is_set():
                sock: socket.socket | None = None
                try:
                    sock = socket.create_connection(("127.0.0.1", self.port), timeout=5.0)
                    key = base64.b64encode(os.urandom(16)).decode("ascii")
                    qs = urllib.parse.urlencode({"token": self.token}) if self.token else ""
                    target = f"/ws?{qs}" if qs else "/ws"
                    req = (
                        f"GET {target} HTTP/1.1\r\n"
                        f"Host: 127.0.0.1:{self.port}\r\n"
                        f"Origin: http://127.0.0.1:{self.port}\r\n"
                        "Upgrade: websocket\r\n"
                        "Connection: Upgrade\r\n"
                        f"Sec-WebSocket-Key: {key}\r\n"
                        "Sec-WebSocket-Version: 13\r\n\r\n"
                    )
                    sock.sendall(req.encode("ascii"))
                    hdr = bytearray()
                    while b"\r\n\r\n" not in hdr:
                        part = sock.recv(1024)
                        if not part:
                            raise EOFError("handshake closed")
                        hdr.extend(part)
                        if len(hdr) > 16384:
                            raise RuntimeError("handshake header too large")
                    if b" 101 " not in hdr.split(b"\r\n", 1)[0]:
                        raise RuntimeError("ws upgrade failed")

                    delay = 2.0
                    sock.settimeout(2.0)
                    # Se vieram bytes além do header, preserva-os
                    extra = bytes(hdr.split(b"\r\n\r\n", 1)[1])
                    pending = bytearray(extra)

                    def read_n(n: int) -> bytes:
                        while len(pending) < n:
                            if stop_ev.is_set():
                                raise EOFError("stopped")
                            try:
                                chunk = sock.recv(max(4096, n - len(pending)))
                            except socket.timeout:
                                continue
                            if not chunk:
                                raise EOFError("closed")
                            pending.extend(chunk)
                        out = bytes(pending[:n])
                        del pending[:n]
                        return out

                    while not stop_ev.is_set():
                        b1, b2 = read_n(2)
                        opcode = b1 & 0x0F
                        masked = (b2 & 0x80) != 0
                        length = b2 & 0x7F
                        if length == 126:
                            length = struct.unpack("!H", read_n(2))[0]
                        elif length == 127:
                            length = struct.unpack("!Q", read_n(8))[0]
                        mask_key = read_n(4) if masked else b""
                        payload = read_n(length) if length else b""
                        if masked and payload:
                            payload = bytes(b ^ mask_key[i % 4] for i, b in enumerate(payload))
                        if opcode == 0x8:  # close
                            break
                        if opcode == 0x9:  # ping -> pong
                            pong_mask = os.urandom(4)
                            masked_p = bytes(b ^ pong_mask[i % 4] for i, b in enumerate(payload))
                            sock.sendall(bytes([0x8A, 0x80 | len(masked_p)]) + pong_mask + masked_p)
                            continue
                        if opcode == 0x1 and payload:  # text frame
                            try:
                                parsed = json.loads(payload.decode("utf-8", errors="replace"))
                                if isinstance(parsed, dict):
                                    on_event(parsed)
                            except Exception:
                                pass
                except Exception:
                    pass
                finally:
                    if sock:
                        try:
                            sock.close()
                        except Exception:
                            pass
                if stop_ev.wait(delay):
                    break
                delay = min(delay * 2.0, 10.0)

        t = threading.Thread(target=_run, name="drivesync-ws", daemon=True)
        t.start()
        return stop_ev
