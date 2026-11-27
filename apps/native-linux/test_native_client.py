"""Testes unitários rápidos para o cliente nativo GTK3 do DriveSync (daemon_client, icons e format_bytes)."""

from __future__ import annotations

import http.server
import json
import os
import sys
import tempfile
import threading
import unittest
import urllib.parse
import warnings
from pathlib import Path
from typing import Any

SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

from daemon_client import DaemonClient, format_bytes, normalize_email, read_daemon_version  # noqa: E402
from drivesync_ui import _build_css  # noqa: E402
from icons import _SVG_PATHS, render_icon_pixbuf, svg_to_pixbuf  # noqa: E402


class _MockDaemonHandler(http.server.BaseHTTPRequestHandler):
    recorded: list[tuple[str, str, str, Any]] = []

    def log_message(self, format: str, *args: Any) -> None:  # noqa: A002
        return

    def _handle(self, method: str) -> None:
        token = self.headers.get("X-DriveSync-Token", "")
        if token != "secret-test-token":
            self.send_response(401)
            self.end_headers()
            self.wfile.write(b'{"error":"unauthorized"}')
            return

        length = int(self.headers.get("Content-Length") or 0)
        raw = self.rfile.read(length) if length > 0 else b""
        body: Any = json.loads(raw.decode("utf-8")) if raw else None
        parsed = urllib.parse.urlsplit(self.path)
        self.__class__.recorded.append((method, parsed.path, parsed.query, body))

        resp: Any = {"ok": True, "path": parsed.path}
        if parsed.path in (
            "/api/services/external",
            "/api/webhooks",
            "/api/stream/files",
            "/api/stream/emulators",
            "/api/search",
            "/api/quarantine",
            "/api/tags",
        ) and method == "GET":
            resp = [{"id": "item-1", "name": "demo"}]
        elif parsed.path == "/api/services/rclone":
            resp = {"configPath": "/tmp/rclone.conf", "remotes": [{"name": "gdrive", "type": "drive"}]}
        elif parsed.path == "/api/services/network":
            resp = {"interfaces": [{"name": "tailscale0", "ip": "100.64.0.10", "kind": "tailscale", "isMesh": True}]}
        elif parsed.path == "/api/stream/share-link":
            resp = {
                "token": "abc",
                "url": "http://127.0.0.1:47832/share/abc",
                "lanUrl": "http://192.168.1.50:47832/share/abc",
                "expiresAt": "2026-11-27T05:00:00Z",
                "qrSvg": '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"><rect width="29" height="29" fill="#ffffff"/><path fill="#111827" d="M4,4h1v1h-1z"/></svg>',
            }
        elif parsed.path == "/api/tools/duplicates":
            resp = {"groups": [], "totalReclaimableBytes": 0}
        elif parsed.path == "/api/diagnostics":
            resp = {"version": "0.9.0", "rssBytes": 20971520, "sqliteBytes": 131072}
        elif parsed.path in ("/api/gamer/overview", "/api/gamer/init"):
            resp = {
                "initialized": True,
                "libraryPath": "/tmp/Jogos",
                "folderId": "folder-gamer-1",
                "maxFileBytes": 32 * 1024 * 1024 * 1024,
                "allowLargeFiles": True,
                "activePlayerId": "player-1",
                "activePlayerName": "Jogador 1",
                "profiles": [
                    {
                        "id": "player-1",
                        "name": "Jogador 1",
                        "slug": "jogador-1",
                        "avatarColor": "#3b82f6",
                        "savePath": "/tmp/Jogos/Saves/jogador-1",
                        "fileCount": 4,
                        "totalBytes": 16384,
                        "active": True,
                        "createdAt": "2026-11-27T10:00:00Z",
                    }
                ],
                "libraryFiles": [],
                "freeGames": [
                    {
                        "id": "supertuxkart",
                        "name": "SuperTuxKart",
                        "genre": "Corrida Arcade",
                        "license": "GPLv3",
                        "approxSize": "~700 MB",
                        "platforms": ["Linux", "Windows"],
                        "description": "Corrida kart 3D open-source.",
                        "officialUrl": "https://supertuxkart.net",
                        "downloadUrl": "https://supertuxkart.net/Download",
                    }
                ],
                "officialEmulators": [
                    {
                        "id": "retroarch",
                        "name": "RetroArch",
                        "systems": "Multi-sistema",
                        "license": "GPLv3",
                        "platforms": ["Linux", "Windows"],
                        "description": "Frontend open-source portátil.",
                        "officialUrl": "https://www.retroarch.com",
                        "portableTip": "Aponte Saves para Saves/<slug>/.",
                    }
                ],
            }
        elif parsed.path == "/api/gamer/profiles" and method == "GET":
            resp = [
                {
                    "id": "player-1",
                    "name": "Jogador 1",
                    "slug": "jogador-1",
                    "avatarColor": "#3b82f6",
                    "savePath": "/tmp/Jogos/Saves/jogador-1",
                    "fileCount": 4,
                    "totalBytes": 16384,
                    "active": True,
                    "createdAt": "2026-11-27T10:00:00Z",
                }
            ]
        elif parsed.path == "/api/gamer/profiles" and method == "POST":
            resp = {
                "id": "player-2",
                "name": (body or {}).get("name", "Maria"),
                "slug": "maria",
                "avatarColor": (body or {}).get("avatarColor", "#10b981"),
                "savePath": "/tmp/Jogos/Saves/maria",
                "fileCount": 0,
                "totalBytes": 0,
                "active": False,
                "createdAt": "2026-11-27T10:05:00Z",
            }
        elif parsed.path == "/api/gamer/profiles" and method == "DELETE":
            resp = {"deleted": True}
        elif parsed.path == "/api/gamer/profiles/activate" and method == "POST":
            pid = (body or {}).get("playerId", "player-2")
            resp = {
                "activePlayerId": pid,
                "profile": {"id": pid, "name": "Maria", "slug": "maria", "active": True},
            }
        elif parsed.path == "/api/gamer/saves/snapshots" and method == "GET":
            resp = [
                {
                    "id": "snap-1",
                    "playerId": "player-2",
                    "playerName": "Maria",
                    "label": "Antes do chefe",
                    "fileCount": 3,
                    "totalBytes": 8192,
                    "createdAt": "2026-11-27T10:10:00Z",
                    "path": "/tmp/Jogos/Saves/.snapshots/maria/snap-1",
                }
            ]
        elif parsed.path == "/api/gamer/saves/snapshot" and method == "POST":
            resp = {
                "id": "snap-1",
                "playerId": (body or {}).get("playerId", "player-2"),
                "playerName": "Maria",
                "label": (body or {}).get("label", ""),
                "fileCount": 3,
                "totalBytes": 8192,
                "createdAt": "2026-11-27T10:10:00Z",
                "path": "/tmp/Jogos/Saves/.snapshots/maria/snap-1",
            }
        elif parsed.path == "/api/gamer/saves/restore" and method == "POST":
            resp = {"restoredFiles": 3, "backupSnapshotId": "pre-restore-1"}
        elif parsed.path == "/api/gamer/usb-kit/build" and method == "POST":
            resp = {
                "kitPath": "/tmp/pendrive/DriveSync-Kit",
                "manifestPath": "/tmp/pendrive/DriveSync-Kit/kit-manifest.json",
                "scriptsCreated": ["iniciar-linux.sh", "iniciar-windows.bat"],
                "binariesCopied": ["drivesyncd"],
                "seedFilesCopied": 2,
                "seedBytesCopied": 1048576,
                "seedSkippedCount": 0,
                "warnings": [],
                "createdAt": "2026-11-27T10:15:00Z",
            }

        payload = json.dumps(resp).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self) -> None:
        self._handle("GET")

    def do_POST(self) -> None:
        self._handle("POST")

    def do_PUT(self) -> None:
        self._handle("PUT")

    def do_DELETE(self) -> None:
        self._handle("DELETE")


class NativeClientTests(unittest.TestCase):
    server: http.server.ThreadingHTTPServer
    thread: threading.Thread
    client: DaemonClient

    @classmethod
    def setUpClass(cls) -> None:
        cls.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _MockDaemonHandler)
        port = cls.server.server_address[1]
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()
        cls.client = DaemonClient(port, "secret-test-token")

    @classmethod
    def tearDownClass(cls) -> None:
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self) -> None:
        _MockDaemonHandler.recorded.clear()

    def test_format_bytes_and_email(self) -> None:
        self.assertEqual(format_bytes(0), "0 B")
        self.assertEqual(format_bytes(512), "512 B")
        self.assertEqual(format_bytes(1024), "1,00 KB")
        self.assertEqual(format_bytes(4 * 1024 * 1024 * 1024), "4,00 GB")
        self.assertEqual(normalize_email("  User@Example.COM "), "user@example.com")

    def test_read_daemon_version_from_state_file(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            old = os.environ.get("DRIVESYNC_DATA_DIR")
            os.environ["DRIVESYNC_DATA_DIR"] = tmp
            try:
                (Path(tmp) / "daemon.json").write_text(
                    json.dumps({"pid": 1234, "port": 9999, "token": "t", "version": "0.9.1"}),
                    encoding="utf-8",
                )
                self.assertEqual(read_daemon_version("0.8.0"), "0.9.1")
            finally:
                if old is None:
                    os.environ.pop("DRIVESYNC_DATA_DIR", None)
                else:
                    os.environ["DRIVESYNC_DATA_DIR"] = old

    def test_external_services_and_webhooks_routes(self) -> None:
        self.assertEqual(len(self.client.list_external_services()), 1)
        self.client.save_external_service({"provider": "s3", "name": "R2"})
        self.client.test_external_service({"id": "svc-1", "provider": "s3"})
        self.client.delete_external_service("svc-1")

        rc = self.client.list_rclone_remotes()
        self.assertEqual(rc["remotes"][0]["name"], "gdrive")
        net = self.client.list_network_interfaces()
        self.assertTrue(net["interfaces"][0]["isMesh"])

        self.assertEqual(len(self.client.list_webhooks()), 1)
        self.client.save_webhook({"provider": "discord", "url": "https://example.invalid/wh"})
        self.client.test_webhook({"provider": "discord", "url": "https://example.invalid/wh"})
        self.client.delete_webhook("wh-1")

        paths = [(m, p, q) for m, p, q, _ in _MockDaemonHandler.recorded]
        self.assertIn(("GET", "/api/services/external", ""), paths)
        self.assertIn(("POST", "/api/services/external", ""), paths)
        self.assertIn(("POST", "/api/services/external/test", ""), paths)
        self.assertIn(("DELETE", "/api/services/external", "id=svc-1"), paths)
        self.assertIn(("GET", "/api/services/rclone", ""), paths)
        self.assertIn(("GET", "/api/services/network", ""), paths)
        self.assertIn(("DELETE", "/api/webhooks", "id=wh-1"), paths)

    def test_streaming_routes(self) -> None:
        self.client.get_stream_status()
        self.client.start_stream(port=47832, bind_lan=True, pin="1234", cache_max_mb=512)
        self.client.list_stream_files(folder_id="f1", category="game_iso")
        self.client.prefetch_stream_file("drive-file-1", 2 * 1024 * 1024)
        link = self.client.create_stream_share_link("f1", "games/gt4.iso", 60)
        self.assertIn("<svg", link["qrSvg"])
        self.client.list_stream_emulators()
        self.client.launch_stream_emulator("pcsx2", "/tmp/gt4.iso")
        self.client.play_stream_item("f1", "Biblioteca/GBA/Celeste.gba")
        self.client.set_stream_file_cloud_only("f1", "Biblioteca/GBA/Celeste.gba")
        self.client.clear_stream_cache()
        self.client.stop_stream()

        paths = [(m, p) for m, p, _, _ in _MockDaemonHandler.recorded]
        for expected in [
            ("GET", "/api/stream/status"),
            ("POST", "/api/stream/start"),
            ("GET", "/api/stream/files"),
            ("POST", "/api/stream/prefetch"),
            ("POST", "/api/stream/share-link"),
            ("GET", "/api/stream/emulators"),
            ("POST", "/api/stream/launch"),
            ("POST", "/api/stream/play"),
            ("POST", "/api/stream/cloud-only"),
            ("POST", "/api/stream/cache/clear"),
            ("POST", "/api/stream/stop"),
        ]:
            self.assertIn(expected, paths)

    def test_tools_vault_tags_backup_diagnostics_and_settings_routes(self) -> None:
        self.client.search_files(query="ps2", ext=".iso", min_size=1024)
        self.client.find_duplicates()
        self.client.analyze_storage()
        self.client.list_quarantine()
        self.client.restore_quarantine("f1", "old.iso")
        self.client.purge_quarantine("f1", "old.iso")
        self.client.vault_encrypt("/tmp/a.txt", "strong-pass")
        self.client.vault_decrypt("/tmp/a.txt.dsvault", "strong-pass")
        self.client.get_folder_ignore("f1")
        self.client.save_folder_ignore("f1", "*.tmp\n")
        self.client.verify_folder_integrity("f1")
        self.client.list_tags()
        self.client.save_tag({"folderId": "f1", "relativePath": "a.iso", "tag": "ps2", "pinned": True})
        self.client.delete_tag("tag-1")
        self.client.export_backup()
        self.client.import_backup({"version": "0.8.0"})
        diag = self.client.get_diagnostics()
        self.assertEqual(diag["version"], "0.9.0")
        self.client.compact_database()
        self.client.set_game_mode(True)
        self.client.set_memory_profile("ultra_light")

        paths = [(m, p) for m, p, _, _ in _MockDaemonHandler.recorded]
        for expected in [
            ("GET", "/api/search"),
            ("GET", "/api/tools/duplicates"),
            ("GET", "/api/tools/storage"),
            ("GET", "/api/quarantine"),
            ("POST", "/api/quarantine/restore"),
            ("DELETE", "/api/quarantine"),
            ("POST", "/api/vault/encrypt"),
            ("POST", "/api/vault/decrypt"),
            ("GET", "/api/folders/f1/ignore"),
            ("PUT", "/api/folders/f1/ignore"),
            ("POST", "/api/folders/f1/verify"),
            ("GET", "/api/tags"),
            ("POST", "/api/tags"),
            ("DELETE", "/api/tags"),
            ("GET", "/api/backup/export"),
            ("POST", "/api/backup/import"),
            ("GET", "/api/diagnostics"),
            ("POST", "/api/diagnostics/compact-db"),
            ("POST", "/api/settings/game-mode"),
            ("POST", "/api/settings/memory-profile"),
        ]:
            self.assertIn(expected, paths)

    def test_svg_to_pixbuf_and_icons_zero_deprecations(self) -> None:
        qr_svg = (
            '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29" shape-rendering="crispEdges">'
            '<rect width="29" height="29" fill="#ffffff"/>'
            '<path fill="#111827" d="M4,4h1v1h-1zM6,4h1v1h-1z"/>'
            "</svg>"
        )
        with warnings.catch_warnings(record=True) as caught:
            warnings.simplefilter("always", DeprecationWarning)
            pb = svg_to_pixbuf(qr_svg, size=180)
            self.assertIsNotNone(pb)
            assert pb is not None
            self.assertEqual(pb.get_width(), 180)
            self.assertEqual(pb.get_height(), 180)
            self.assertIsNone(svg_to_pixbuf("", size=64))

            for required_icon in (
                "gamepad",
                "tv",
                "radio",
                "shield",
                "key",
                "search",
                "database",
                "hard-drive",
                "archive",
                "tag",
                "terminal",
                "wifi",
                "bell",
                "cpu",
                "download",
                "upload",
                "qr-code",
                "wrench",
                "usb",
                "save",
                "history",
                "user-plus",
                "book-open",
            ):
                self.assertIn(required_icon, _SVG_PATHS)
                icon_pb = render_icon_pixbuf(required_icon, 16, "#3b82f6")
                self.assertIsNotNone(icon_pb)
                assert icon_pb is not None
                self.assertEqual(icon_pb.get_width(), 16)
                self.assertEqual(icon_pb.get_height(), 16)

            dep_warnings = [w for w in caught if issubclass(w.category, DeprecationWarning)]
            self.assertEqual(dep_warnings, [], f"DeprecationWarnings encontrados: {dep_warnings}")

    def test_gamer_live_routes(self) -> None:
        max_32gb = 32 * 1024 * 1024 * 1024
        ov = self.client.get_gamer_overview()
        self.assertTrue(ov["initialized"])
        self.assertEqual(ov["maxFileBytes"], max_32gb)
        self.assertTrue(ov["allowLargeFiles"])

        init_res = self.client.init_gamer_library(
            {
                "basePath": "/tmp",
                "folderName": "Jogos",
                "playerName": "Jogador 1",
                "registerFolder": True,
                "kind": "personal",
                "direction": "bidirectional",
                "maxFileBytes": max_32gb,
            }
        )
        self.assertEqual(init_res["libraryPath"], "/tmp/Jogos")

        profs = self.client.list_gamer_profiles()
        self.assertEqual(len(profs), 1)
        created = self.client.create_gamer_profile("Maria", "#10b981")
        self.assertEqual(created["id"], "player-2")
        self.assertEqual(created["avatarColor"], "#10b981")

        act = self.client.activate_gamer_profile("player-2")
        self.assertEqual(act["activePlayerId"], "player-2")

        snap = self.client.create_gamer_save_snapshot("player-2", "Antes do chefe")
        self.assertEqual(snap["id"], "snap-1")
        snaps = self.client.list_gamer_save_snapshots("player-2")
        self.assertEqual(len(snaps), 1)
        snaps_all = self.client.list_gamer_save_snapshots()
        self.assertEqual(len(snaps_all), 1)

        restored = self.client.restore_gamer_save_snapshot("player-2", "snap-1")
        self.assertEqual(restored["restoredFiles"], 3)
        self.assertEqual(restored["backupSnapshotId"], "pre-restore-1")

        usb = self.client.build_gamer_usb_kit(
            {
                "targetDir": "/tmp/pendrive",
                "libraryName": "Jogos",
                "shareCode": "DS-1234-ABCD",
                "includeSeed": True,
                "includeSaves": True,
                "maxSeedBytes": 4 * 1024 * 1024 * 1024,
            }
        )
        self.assertEqual(usb["seedFilesCopied"], 2)
        self.assertIn("iniciar-linux.sh", usb["scriptsCreated"])

        deleted = self.client.delete_gamer_profile("player-2", delete_files=False)
        self.assertTrue(deleted["deleted"])

        recorded_summary = [(m, p, q) for m, p, q, _ in _MockDaemonHandler.recorded]
        for expected in [
            ("GET", "/api/gamer/overview", ""),
            ("POST", "/api/gamer/init", ""),
            ("GET", "/api/gamer/profiles", ""),
            ("POST", "/api/gamer/profiles", ""),
            ("POST", "/api/gamer/profiles/activate", ""),
            ("POST", "/api/gamer/saves/snapshot", ""),
            ("GET", "/api/gamer/saves/snapshots", "playerId=player-2"),
            ("GET", "/api/gamer/saves/snapshots", ""),
            ("POST", "/api/gamer/saves/restore", ""),
            ("POST", "/api/gamer/usb-kit/build", ""),
            ("DELETE", "/api/gamer/profiles", "id=player-2&deleteFiles=false"),
        ]:
            self.assertIn(expected, recorded_summary)

        # Verifica payloads enviados nas rotas críticas
        bodies_by_route = {(m, p): b for m, p, _, b in _MockDaemonHandler.recorded}
        self.assertEqual(bodies_by_route[("POST", "/api/gamer/init")]["maxFileBytes"], max_32gb)
        self.assertEqual(bodies_by_route[("POST", "/api/gamer/profiles")]["name"], "Maria")
        self.assertEqual(bodies_by_route[("POST", "/api/gamer/profiles/activate")]["playerId"], "player-2")
        self.assertEqual(bodies_by_route[("POST", "/api/gamer/saves/snapshot")]["label"], "Antes do chefe")
        self.assertEqual(bodies_by_route[("POST", "/api/gamer/saves/restore")]["snapshotId"], "snap-1")
        self.assertTrue(bodies_by_route[("POST", "/api/gamer/usb-kit/build")]["includeSeed"])

    def test_import_panels_and_ui_zero_deprecations(self) -> None:
        import importlib

        with warnings.catch_warnings(record=True) as caught:
            warnings.simplefilter("always", DeprecationWarning)
            import drivesync_ui
            import panels_extended

            importlib.reload(panels_extended)
            importlib.reload(drivesync_ui)

            self.assertTrue(callable(panels_extended.render_stream_panel))
            self.assertEqual(drivesync_ui.LARGE_LIBRARY_MAX_BYTES, 32 * 1024 * 1024 * 1024)
            self.assertEqual(panels_extended.LARGE_LIBRARY_MAX_BYTES, 32 * 1024 * 1024 * 1024)
            self.assertEqual(panels_extended._sanitize_hex_color("#10b981"), "#10b981")
            self.assertEqual(panels_extended._sanitize_hex_color("invalid"), "#3b82f6")
            dot_pb = panels_extended._render_avatar_dot_pixbuf("#10b981", 12)
            self.assertIsNotNone(dot_pb)
            assert dot_pb is not None
            self.assertEqual(dot_pb.get_width(), 12)
            self.assertEqual(dot_pb.get_height(), 12)

            dep_warnings = [w for w in caught if issubclass(w.category, DeprecationWarning)]
            self.assertEqual(dep_warnings, [], f"DeprecationWarnings ao importar UI: {dep_warnings}")

    def test_gtk3_css_parses_without_errors(self) -> None:
        import gi

        gi.require_version("Gtk", "3.0")
        from gi.repository import Gtk

        for dark in (False, True):
            errors: list[str] = []
            provider = Gtk.CssProvider()
            provider.connect("parsing-error", lambda _p, _s, err: errors.append(str(err)))
            provider.load_from_data(_build_css(dark))
            self.assertEqual(errors, [], f"Erros de CSS GTK3 (dark={dark}): {errors}")


if __name__ == "__main__":
    unittest.main()
