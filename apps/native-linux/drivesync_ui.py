#!/usr/bin/env python3
"""DriveSync Desktop Nativo (GTK3 + Cairo) — Design fiel ao app.css / Luna Modeler, < 85 MiB RAM."""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import threading
import urllib.request
from pathlib import Path
from typing import Any, Callable

import gi

gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, Gio, GLib, Gtk, Pango

SCRIPT_DIR = Path(__file__).resolve().parent
if str(SCRIPT_DIR) not in sys.path:
    sys.path.insert(0, str(SCRIPT_DIR))

from daemon_client import (  # noqa: E402
    DaemonClient,
    ensure_daemon_running,
    format_bytes,
    normalize_email,
    read_daemon_version,
    stop_background_daemon,
)
from graph_canvas import BRANCH_SWATCHES, BranchGraphCanvas  # noqa: E402
from icons import make_brand_logo, make_icon, make_icon_button  # noqa: E402
from panels_extended import (  # noqa: E402
    open_command_palette,
    render_emulators_panel,
    render_external_services_section,
    render_games_panel,
    render_stream_panel,
    render_tools_panel,
)

APP_VERSION = "0.8.0"
LARGE_LIBRARY_MAX_BYTES = 32 * 1024 * 1024 * 1024
DOWNLOAD_SITE_URL = "https://joaovitorsteffendonascimento.github.io/DriveSync/"
RELEASES_API_URL = "https://api.github.com/repos/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest"
RELEASES_PAGE_URL = "https://github.com/JoaoVitorSteffenDoNascimento/DriveSync/releases/latest"


def _build_css(dark: bool) -> bytes:
    if dark:
        p = {
            "bg": "#0f141c",
            "surface": "#171e29",
            "surface_muted": "#1f2836",
            "border": "#283344",
            "text": "#f1f5f9",
            "text_muted": "#94a3b8",
            "primary": "#3b82f6",
            "primary_hover": "#2563eb",
            "primary_soft": "rgba(59, 130, 246, 0.16)",
            "success": "#4ade80",
            "success_soft": "rgba(34, 197, 94, 0.16)",
            "warning": "#fbbf24",
            "warning_soft": "rgba(245, 158, 11, 0.16)",
            "danger": "#f87171",
            "danger_soft": "rgba(239, 68, 68, 0.16)",
            "shadow": "0 4px 16px rgba(0, 0, 0, 0.35)",
        }
    else:
        p = {
            "bg": "#f6f8fb",
            "surface": "#ffffff",
            "surface_muted": "#eef2f8",
            "border": "#dce3ee",
            "text": "#0f172a",
            "text_muted": "#475569",
            "primary": "#2563eb",
            "primary_hover": "#1d4ed8",
            "primary_soft": "#eff6ff",
            "success": "#15803d",
            "success_soft": "#dcfce7",
            "warning": "#b45309",
            "warning_soft": "#fef3c7",
            "danger": "#b91c1c",
            "danger_soft": "#fee2e2",
            "shadow": "0 2px 10px rgba(15, 23, 42, 0.06)",
        }

    css = f"""
window, dialog {{
  background-color: {p['bg']};
  color: {p['text']};
  font-family: Inter, Roboto, Cantarell, Sans;
  font-size: 13.5px;
}}
.sidebar {{
  background-color: {p['surface']};
  border-right: 1px solid {p['border']};
  padding: 18px 14px;
}}
.brand-title {{ font-size: 16px; font-weight: 700; color: {p['text']}; }}
.brand-sub {{ font-size: 11px; color: {p['text_muted']}; }}
.nav-btn {{
  background-image: none;
  background-color: transparent;
  border: none;
  box-shadow: none;
  border-radius: 10px;
  padding: 9px 12px;
  color: {p['text_muted']};
  font-weight: 500;
}}
.nav-btn:hover {{
  background-color: {p['surface_muted']};
  color: {p['text']};
}}
.nav-btn.active {{
  background-color: {p['primary_soft']};
  color: {p['primary']};
  font-weight: 700;
}}
.nav-badge {{
  background-color: {p['warning_soft']};
  color: {p['warning']};
  border-radius: 999px;
  padding: 1px 8px;
  font-size: 11px;
  font-weight: 700;
}}
.sidebar-footer {{
  background-color: {p['surface_muted']};
  border-radius: 10px;
  padding: 12px;
  font-size: 12px;
  color: {p['text_muted']};
}}
.topbar {{
  background-color: {p['surface']};
  border-bottom: 1px solid {p['border']};
  padding: 12px 22px;
}}
.account-pill {{
  background-image: none;
  background-color: {p['surface_muted']};
  border: 1px solid {p['border']};
  border-radius: 999px;
  padding: 6px 13px;
  color: {p['text']};
  font-size: 13px;
  font-weight: 500;
  box-shadow: none;
}}
.account-pill:hover {{
  border-color: {p['primary']};
}}
.dot-ok {{
  background-color: #22c55e;
  border-radius: 999px;
  min-width: 8px;
  min-height: 8px;
}}
.dot-warn {{
  background-color: #f59e0b;
  border-radius: 999px;
  min-width: 8px;
  min-height: 8px;
}}
.page-title {{ font-size: 20px; font-weight: 700; color: {p['text']}; }}
.page-subtitle {{ font-size: 13px; color: {p['text_muted']}; }}
.card {{
  background-color: {p['surface']};
  border: 1px solid {p['border']};
  border-radius: 12px;
  padding: 18px;
  box-shadow: {p['shadow']};
}}
.card-accent {{
  background-color: {p['surface']};
  border: 1px solid {p['primary']};
  border-radius: 12px;
  padding: 18px;
  box-shadow: {p['shadow']};
}}
.card-title {{ font-size: 15.5px; font-weight: 700; color: {p['text']}; }}
.muted {{ color: {p['text_muted']}; font-size: 12.5px; }}
.folder-path-pill {{
  background-color: {p['surface_muted']};
  border-radius: 9px;
  padding: 8px 12px;
  color: {p['text']};
  font-size: 12.5px;
}}
.alert-banner {{
  background-color: {p['warning_soft']};
  border: 1px solid rgba(245, 158, 11, 0.42);
  border-radius: 12px;
  padding: 12px 16px;
  color: {p['warning']};
}}
.alert-info {{
  background-color: {p['primary_soft']};
  border: 1px solid {p['primary']};
  border-radius: 10px;
  padding: 9px 14px;
  color: {p['primary']};
}}
.alert-error {{
  background-color: {p['danger_soft']};
  border: 1px solid rgba(239, 68, 68, 0.45);
  border-radius: 10px;
  padding: 9px 14px;
  color: {p['danger']};
}}
.badge-ok {{ background-color: {p['success_soft']}; color: {p['success']}; border-radius: 999px; padding: 3px 10px; font-size: 11.5px; font-weight: 700; }}
.badge-syncing {{ background-color: {p['primary_soft']}; color: {p['primary']}; border-radius: 999px; padding: 3px 10px; font-size: 11.5px; font-weight: 700; }}
.badge-warning {{ background-color: {p['warning_soft']}; color: {p['warning']}; border-radius: 999px; padding: 3px 10px; font-size: 11.5px; font-weight: 700; }}
.badge-error {{ background-color: {p['danger_soft']}; color: {p['danger']}; border-radius: 999px; padding: 3px 10px; font-size: 11.5px; font-weight: 700; }}
.badge-muted {{ background-color: {p['surface_muted']}; color: {p['text_muted']}; border-radius: 999px; padding: 3px 10px; font-size: 11.5px; font-weight: 600; }}
.btn {{
  background-image: none;
  background-color: {p['surface']};
  border: 1px solid {p['border']};
  border-radius: 9px;
  padding: 7px 13px;
  color: {p['text']};
  font-weight: 600;
  font-size: 12.8px;
  box-shadow: none;
}}
.btn:hover {{ background-color: {p['surface_muted']}; }}
.btn-primary {{
  background-image: none;
  background-color: {p['primary']};
  border: 1px solid {p['primary']};
  border-radius: 9px;
  padding: 7px 14px;
  color: #ffffff;
  font-weight: 600;
  font-size: 12.8px;
  box-shadow: none;
}}
.btn-primary:hover {{ background-color: {p['primary_hover']}; }}
.btn-danger {{
  background-image: none;
  background-color: transparent;
  border: 1px solid rgba(239, 68, 68, 0.42);
  border-radius: 9px;
  padding: 7px 13px;
  color: {p['danger']};
  font-weight: 600;
  font-size: 12.8px;
  box-shadow: none;
}}
.btn-danger:hover {{ background-color: {p['danger_soft']}; }}
.list-row {{
  padding: 10px 0;
  border-bottom: 1px solid {p['border']};
}}
.game-poster-card {{
  background-color: {p['surface']};
  border: 1px solid {p['border']};
  border-radius: 12px;
  padding: 10px;
}}
.game-poster-card:hover {{
  border-color: {p['primary']};
}}
.game-poster-btn {{
  background-image: none;
  background-color: transparent;
  border: none;
  padding: 0;
  box-shadow: none;
}}
progressbar trough {{
  min-height: 7px;
  border-radius: 999px;
  background-color: {p['surface_muted']};
}}
progressbar progress {{
  min-height: 7px;
  border-radius: 999px;
  background-color: {p['primary']};
}}
entry, spinbutton, combobox button {{
  background-image: none;
  background-color: {p['bg']};
  color: {p['text']};
  border: 1px solid {p['border']};
  border-radius: 8px;
  padding: 6px 10px;
}}

/* Estilo Luna Modeler fiel para a aba Grafo & Branches */
.lm-toolbar {{
  background-color: #23262c;
  border-bottom: 1px solid #32363f;
  padding: 6px 12px;
}}
.lm-tool-btn {{
  background-image: none;
  background-color: transparent;
  border: 1px solid transparent;
  border-radius: 6px;
  padding: 5px 10px;
  color: #cfd4de;
  font-size: 11.5px;
  font-weight: 600;
  box-shadow: none;
}}
.lm-tool-btn:hover {{
  background-color: #30343d;
  border-color: #424754;
  color: #ffffff;
}}
.lm-tool-primary {{
  background-image: none;
  background-color: rgba(109, 74, 255, 0.24);
  border: 1px solid rgba(109, 74, 255, 0.58);
  border-radius: 6px;
  padding: 5px 11px;
  color: #e4dcff;
  font-size: 11.5px;
  font-weight: 600;
  box-shadow: none;
}}
.lm-tool-primary:hover {{
  background-color: rgba(109, 74, 255, 0.40);
  color: #ffffff;
}}
.lm-inspector {{
  background-color: #23262c;
  border-left: 1px solid #343842;
  color: #e6e8ec;
}}
.lm-inspector-head {{
  background-color: #1f2228;
  border-bottom: 1px solid #32363f;
  padding: 10px 14px;
  font-size: 11px;
  font-weight: 700;
  color: #a1a8b5;
}}
.lm-inspector-section {{
  padding: 12px 14px;
  border-bottom: 1px solid #30343d;
}}
.lm-section-title {{
  font-size: 10.5px;
  font-weight: 700;
  color: #8f98a8;
}}
.lm-swatch {{
  background-image: none;
  border-radius: 5px;
  min-width: 24px;
  min-height: 22px;
  padding: 0;
  border: 2px solid transparent;
  box-shadow: none;
}}
.game-mode-btn {{
  background-image: none;
  background-color: {p['surface']};
  border: 1px solid {p['border']};
  border-radius: 9px;
  padding: 6px 12px;
  color: {p['text']};
  font-weight: 600;
  font-size: 12.5px;
  box-shadow: none;
}}
.game-mode-btn:hover {{ background-color: {p['surface_muted']}; }}
.game-mode-btn.active {{
  background-color: {p['warning_soft']};
  border-color: {p['warning']};
  color: {p['warning']};
  font-weight: 700;
}}
.subtab-btn {{
  background-image: none;
  background-color: {p['surface']};
  border: 1px solid {p['border']};
  border-radius: 9px;
  padding: 6px 12px;
  color: {p['text_muted']};
  font-weight: 600;
  font-size: 12.5px;
  box-shadow: none;
}}
.subtab-btn:hover {{
  background-color: {p['surface_muted']};
  color: {p['text']};
}}
.subtab-btn.active {{
  background-color: {p['primary_soft']};
  border-color: {p['primary']};
  color: {p['primary']};
  font-weight: 700;
}}
.metric-box {{
  background-color: {p['surface_muted']};
  border: 1px solid {p['border']};
  border-radius: 10px;
  padding: 10px 12px;
}}
.metric-value {{
  font-size: 16px;
  font-weight: 700;
  color: {p['text']};
}}
.mono-code {{
  font-family: "JetBrains Mono", Monospace;
  font-size: 12px;
}}
.qr-frame {{
  background-color: #ffffff;
  border: 1px solid {p['border']};
  border-radius: 12px;
  padding: 12px;
}}
textview, textview text {{
  background-color: {p['bg']};
  color: {p['text']};
}}
button:focus, entry:focus {{
  outline-color: {p['primary']};
}}
"""
    return css.encode("utf-8")


def _open_url_safe(url: str) -> None:
    if not (url.startswith("https://") or url.startswith("http://127.0.0.1") or url.startswith("http://localhost")):
        return
    subprocess.Popen(["xdg-open", url], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def _open_path_in_fm(target: str) -> None:
    if not target:
        return
    path_to_open = str(Path(target).parent) if Path(target).is_file() else target
    for fm in ("dolphin", "thunar", "nautilus", "nemo", "pcmanfm", "pcmanfm-qt", "caja", "xdg-open"):
        if shutil.which(fm):
            subprocess.Popen([fm, path_to_open], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            return


def _apply_autostart_linux(enabled: bool) -> None:
    cfg_home = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config")
    autostart_dir = cfg_home / "autostart"
    desktop_file = autostart_dir / "drivesync.desktop"
    if not enabled:
        desktop_file.unlink(missing_ok=True)
        return
    autostart_dir.mkdir(parents=True, exist_ok=True)
    launcher = os.environ.get("DRIVESYNC_LAUNCHER") or str(Path.home() / ".local/bin/drivesync")
    desktop_file.write_text(
        "\n".join(
            [
                "[Desktop Entry]",
                "Type=Application",
                "Name=DriveSync",
                "Comment=Sincronização simples com Google Drive",
                f'Exec="{launcher}" --minimized',
                "Icon=drivesync",
                "Terminal=false",
                "X-GNOME-Autostart-enabled=true",
                "",
            ]
        ),
        encoding="utf-8",
    )


def _semver_tuple(raw: str) -> tuple[int, int, int]:
    cleaned = (raw or "").strip().lstrip("vV").split("-", 1)[0]
    parts = cleaned.split(".")
    try:
        return (int(parts[0]), int(parts[1]), int(parts[2]))
    except Exception:
        return (0, 0, 0)


def _format_storage_path(raw: str) -> str:
    if not raw:
        return ""
    home = str(Path.home())
    if raw.startswith(home):
        return "~" + raw[len(home) :]
    return raw


def _clear_box(box: Gtk.Box) -> None:
    for child in list(box.get_children()):
        box.remove(child)
        child.destroy()


def _make_badge(text: str, style: str = "badge-muted") -> Gtk.Label:
    lbl = Gtk.Label(label=text)
    lbl.get_style_context().add_class(style)
    return lbl


def _status_badge(folder: dict[str, Any], rt: dict[str, Any] | None) -> Gtk.Label:
    if folder.get("paused"):
        return _make_badge("Pausado", "badge-muted")
    st = (rt or {}).get("status", "idle")
    mapping = {
        "ok": ("Sincronizado", "badge-ok"),
        "syncing": ("Sincronizando", "badge-syncing"),
        "warning": ("Atenção", "badge-warning"),
        "error": ("Erro", "badge-error"),
        "paused": ("Pausado", "badge-muted"),
    }
    txt, cls = mapping.get(st, ("Aguardando", "badge-muted"))
    return _make_badge(txt, cls)


class DriveSyncWindow(Gtk.ApplicationWindow):
    def __init__(self, app: Gtk.Application, client: DaemonClient, css_provider: Gtk.CssProvider, dark: bool) -> None:
        self._edition = os.environ.get("DRIVESYNC_EDITION", "").strip().lower()
        self._is_ifcloud = self._edition == "ifcloud"
        self._app_name = os.environ.get("DRIVESYNC_APP_NAME", "").strip() or ("IFCloud" if self._is_ifcloud else "DriveSync")
        win_title = f"{self._app_name} — Jogos" if self._is_ifcloud else self._app_name
        super().__init__(application=app, title=win_title)
        self.client = client
        self._css_provider = css_provider
        self._dark = dark
        self.app_version = read_daemon_version(APP_VERSION)
        self.snapshot: dict[str, Any] = {}
        self.current_tab = "games" if self._is_ifcloud else "folders"
        self.activity_filter = "all"
        self.graph_folder_id: str | None = None
        self.graph_data: dict[str, Any] | None = None
        self.update_info: dict[str, Any] | None = None
        self._dirty_timeout_id: int | None = None
        self._zoom_lbl: Gtk.Label | None = None
        self._tools_subtab = "search"
        self._stream_subtab = "streaming"
        self._stream_category = "game_iso"
        self._stream_folder_filter = ""
        self._stream_emulators_cache: list[dict[str, Any]] = []
        self._hardware_profile_cache: dict[str, Any] | None = None
        self._rendered_tabs: set[str] = set()
        self._pending_search_query = ""

        self.set_default_size(1100, 720)
        self.set_size_request(860, 580)
        icon_candidates = []
        env_icon = os.environ.get("DRIVESYNC_ICON", "").strip()
        if env_icon:
            icon_candidates.append(Path(env_icon))
        icon_candidates.extend([
            SCRIPT_DIR.parent / "build/icon.png",
            Path.home() / ".local/share/drivesync/app/build/icon.png",
            SCRIPT_DIR.parent / "desktop/build/icon.png",
        ])
        for ic in icon_candidates:
            if ic.is_file():
                try:
                    self.set_icon_from_file(str(ic))
                    break
                except Exception:
                    pass

        self._build_layout()
        self.connect("delete-event", self._on_delete_event)
        self.connect("key-press-event", self._on_key_press)

        self._ws_stop = self.client.start_ws_listener(self._on_ws_event)
        self._refresh_async()
        self._check_updates_async(manual=False)

    @property
    def _icon_muted(self) -> str:
        return "#94a3b8" if self._dark else "#475569"

    @property
    def _icon_primary(self) -> str:
        return "#3b82f6" if self._dark else "#2563eb"

    @property
    def _icon_text(self) -> str:
        return "#e2e8f0" if self._dark else "#0f172a"

    def _toggle_theme(self, _btn: Gtk.Button | None = None) -> None:
        self._dark = not self._dark
        self._css_provider.load_from_data(_build_css(self._dark))
        self._update_nav_icons()
        self._update_game_mode_button()
        self._render_current_tab()

    def _on_key_press(self, _widget: Gtk.Widget, event: Gdk.EventKey) -> bool:
        ctrl = bool(event.state & Gdk.ModifierType.CONTROL_MASK)
        if ctrl and event.keyval in (Gdk.KEY_k, Gdk.KEY_K):
            open_command_palette(self)
            return True
        return False

    def _toggle_game_mode(self) -> None:
        st = self.snapshot.get("settings") or {}
        target = not bool(st.get("gameMode", False))
        self._run_bg(
            lambda: self.client.set_game_mode(target),
            lambda saved: (
                self.snapshot.setdefault("settings", {}).update(saved or {"gameMode": target}),
                self._update_game_mode_button(),
                self._show_notice(
                    "Modo Jogo ativado — sincronizações pesadas pausadas." if target else "Modo Jogo desativado."
                ),
            ),
        )

    def _update_game_mode_button(self) -> None:
        if not hasattr(self, "game_mode_btn"):
            return
        active = bool((self.snapshot.get("settings") or {}).get("gameMode", False))
        ctx = self.game_mode_btn.get_style_context()
        if active:
            ctx.add_class("active")
        else:
            ctx.remove_class("active")
        icon_col = ("#fbbf24" if self._dark else "#b45309") if active else self._icon_muted
        _clear_box(self.game_mode_icon_box)
        self.game_mode_icon_box.pack_start(make_icon("gamepad", 15, icon_col), False, False, 0)
        self.game_mode_icon_box.show_all()
        self.game_mode_lbl.set_text("Modo Jogo: ON" if active else "Modo Jogo")

    # --- Threading & Dialog Helpers ---

    def _run_bg(
        self,
        fn: Callable[[], Any],
        on_ok: Callable[[Any], None] | None = None,
        on_err: Callable[[str], None] | None = None,
    ) -> None:
        def _worker() -> None:
            try:
                res = fn()
            except Exception as exc:
                msg = str(exc)
                if on_err:
                    GLib.idle_add(on_err, msg)
                else:
                    GLib.idle_add(self._show_notice, msg, True)
                return
            if on_ok:
                GLib.idle_add(on_ok, res)

        threading.Thread(target=_worker, daemon=True).start()

    def _show_notice(self, msg: str, is_error: bool = False) -> bool:
        ctx = self.notice_box.get_style_context()
        ctx.remove_class("alert-info")
        ctx.remove_class("alert-error")
        ctx.add_class("alert-error" if is_error else "alert-info")
        self.notice_lbl.set_text(msg)
        for child in self.notice_box.get_children():
            child.show_all()
        self.notice_box.show()
        return False

    def _copy_clipboard(self, text: str) -> None:
        cb = Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD)
        cb.set_text(text, -1)
        self._show_notice("Copiado para a área de transferência.")

    def _pick_folder(self, title: str = "Escolher pasta no computador") -> str | None:
        dlg = Gtk.FileChooserDialog(title=title, transient_for=self, action=Gtk.FileChooserAction.SELECT_FOLDER)
        dlg.set_modal(True)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Selecionar", Gtk.ResponseType.OK)
        resp = dlg.run()
        chosen = dlg.get_filename() if resp == Gtk.ResponseType.OK else None
        dlg.destroy()
        return chosen

    def _pick_paths(self, folders: bool = False) -> list[str]:
        action = Gtk.FileChooserAction.SELECT_FOLDER if folders else Gtk.FileChooserAction.OPEN
        title = "Escolher pastas para adicionar" if folders else "Escolher arquivos para adicionar"
        dlg = Gtk.FileChooserDialog(title=title, transient_for=self, action=action)
        dlg.set_modal(True)
        dlg.set_select_multiple(True)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Adicionar", Gtk.ResponseType.OK)
        resp = dlg.run()
        paths = list(dlg.get_filenames()) if resp == Gtk.ResponseType.OK else []
        dlg.destroy()
        return paths

    # --- Layout Principal (idêntico ao App.tsx + app.css) ---

    def _build_layout(self) -> None:
        root = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL)
        self.add(root)

        # Sidebar 224px
        sidebar = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        sidebar.set_size_request(224, -1)
        sidebar.get_style_context().add_class("sidebar")
        root.pack_start(sidebar, False, False, 0)

        # Brand com logo azul 34x34
        brand = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        brand.set_margin_start(6)
        brand.set_margin_bottom(14)
        brand.pack_start(make_brand_logo(34, "#2563eb"), False, False, 0)
        btxt = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=1)
        btxt.set_valign(Gtk.Align.CENTER)
        t_lbl = Gtk.Label(label=self._app_name, xalign=0)
        t_lbl.get_style_context().add_class("brand-title")
        sub_txt = f"Jogos Plug & Play • v{self.app_version}" if self._is_ifcloud else f"Simples e seguro • v{self.app_version}"
        s_lbl = Gtk.Label(label=sub_txt, xalign=0)
        s_lbl.get_style_context().add_class("brand-sub")
        btxt.pack_start(t_lbl, False, False, 0)
        btxt.pack_start(s_lbl, False, False, 0)
        brand.pack_start(btxt, True, True, 0)
        sidebar.pack_start(brand, False, False, 0)

        self.nav_buttons: dict[str, Gtk.Button] = {}
        self.nav_icon_boxes: dict[str, tuple[Gtk.Box, str, str]] = {}
        self.nav_activity_badge = Gtk.Label(label="")
        self.nav_activity_badge.get_style_context().add_class("nav-badge")
        self.nav_activity_badge.set_no_show_all(True)

        if self._is_ifcloud:
            nav_items = [
                ("games", "Jogos", "gamepad"),
                ("emulators", "Emuladores", "cpu"),
                ("settings", "Configurações", "settings"),
            ]
        else:
            nav_items = [
                ("folders", "Pastas", "folder-sync"),
                ("graph", "Grafo & Branches", "git-branch"),
                ("games", "Jogos", "gamepad"),
                ("stream", "Streaming", "radio"),
                ("tools", "Ferramentas", "wrench"),
                ("services", "Serviços", "layers"),
                ("devices", "Meus Dispositivos", "users"),
                ("activity", "Atividade", "activity"),
                ("settings", "Configurações", "settings"),
            ]
        for key, label, icon_name in nav_items:
            btn = Gtk.Button()
            btn.get_style_context().add_class("nav-btn")
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            icon_holder = Gtk.Box()
            icon_holder.pack_start(make_icon(icon_name, 17, self._icon_muted), False, False, 0)
            row.pack_start(icon_holder, False, False, 0)
            lbl = Gtk.Label(label=label, xalign=0)
            row.pack_start(lbl, True, True, 0)
            if key == "activity":
                row.pack_end(self.nav_activity_badge, False, False, 0)
            btn.add(row)
            btn.connect("clicked", self._on_nav_click, key)
            sidebar.pack_start(btn, False, False, 0)
            self.nav_buttons[key] = btn
            self.nav_icon_boxes[key] = (icon_holder, icon_name, label)

        sidebar.pack_start(Gtk.Box(), True, True, 0)

        footer_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
        footer_box.get_style_context().add_class("sidebar-footer")
        self.sidebar_limit_lbl = Gtk.Label(xalign=0)
        self.sidebar_limit_lbl.set_markup("<b>Limite de upload:</b> 4,00 GB")
        self.sidebar_devs_lbl = Gtk.Label(label="Meus dispositivos: 0", xalign=0)
        footer_box.pack_start(self.sidebar_limit_lbl, False, False, 0)
        footer_box.pack_start(self.sidebar_devs_lbl, False, False, 0)
        sidebar.pack_start(footer_box, False, False, 0)

        # Área Principal
        main_col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
        root.pack_start(main_col, True, True, 0)

        # Topbar idêntica ao App.tsx + ações rápidas (Ctrl+K e Modo Jogo)
        topbar = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        topbar.get_style_context().add_class("topbar")
        self.device_lbl = Gtk.Label(xalign=0)
        self.device_lbl.set_markup("Dispositivo: <b>Linux</b>")
        self.device_lbl.get_style_context().add_class("muted")
        topbar.pack_start(self.device_lbl, True, True, 0)

        # Paleta de Comandos (Ctrl+K) — oculta no modo leve IFCloud
        if not self._is_ifcloud:
            cmd_btn = Gtk.Button()
            cmd_btn.set_tooltip_text("Abrir Paleta de Comandos (Ctrl+K)")
            cmd_btn.get_style_context().add_class("btn")
            cmd_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            self.cmd_icon_box = Gtk.Box()
            self.cmd_icon_box.pack_start(make_icon("search", 14, self._icon_muted), False, False, 0)
            cmd_row.pack_start(self.cmd_icon_box, False, False, 0)
            cmd_row.pack_start(Gtk.Label(label="Comandos (Ctrl+K)"), False, False, 0)
            cmd_btn.add(cmd_row)
            cmd_btn.connect("clicked", lambda _b: open_command_palette(self))
            topbar.pack_start(cmd_btn, False, False, 0)
        else:
            self.cmd_icon_box = Gtk.Box()

        # Toggle rápido de Modo Jogo
        self.game_mode_btn = Gtk.Button()
        self.game_mode_btn.set_tooltip_text("Pausar sincronizações pesadas enquanto joga")
        self.game_mode_btn.get_style_context().add_class("game-mode-btn")
        gm_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
        self.game_mode_icon_box = Gtk.Box()
        self.game_mode_icon_box.pack_start(make_icon("gamepad", 15, self._icon_muted), False, False, 0)
        self.game_mode_lbl = Gtk.Label(label="Modo Jogo")
        gm_row.pack_start(self.game_mode_icon_box, False, False, 0)
        gm_row.pack_start(self.game_mode_lbl, False, False, 0)
        self.game_mode_btn.add(gm_row)
        self.game_mode_btn.connect("clicked", lambda _b: self._toggle_game_mode())
        topbar.pack_start(self.game_mode_btn, False, False, 0)

        theme_btn = Gtk.Button()
        theme_btn.set_tooltip_text("Alternar tema Claro / Escuro")
        theme_btn.get_style_context().add_class("btn")
        self.theme_icon_box = Gtk.Box()
        self.theme_icon_box.pack_start(make_icon("sun" if self._dark else "moon", 15, self._icon_muted), False, False, 0)
        theme_btn.add(self.theme_icon_box)
        theme_btn.connect("clicked", self._toggle_theme)
        topbar.pack_start(theme_btn, False, False, 0)

        # Pílula de conta (no IFCloud, sem login Google Drive — apenas indicador de biblioteca pública ativa)
        self.account_btn = Gtk.Button()
        self.account_btn.get_style_context().add_class("account-pill")
        acc_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        self.account_dot = Gtk.Box()
        self.account_dot.set_valign(Gtk.Align.CENTER)
        if self._is_ifcloud:
            self.account_dot.get_style_context().add_class("dot-ok")
            self.account_lbl = Gtk.Label(label="IFCloud • Sem Login")
            self.account_btn.set_sensitive(False)
        else:
            self.account_dot.get_style_context().add_class("dot-warn")
            self.account_lbl = Gtk.Label(label="Conectar Google Drive")
            self.account_btn.connect("clicked", lambda _b: self._open_google_dialog())
        acc_row.pack_start(self.account_dot, False, False, 0)
        acc_row.pack_start(self.account_lbl, False, False, 0)
        self.account_btn.add(acc_row)
        topbar.pack_start(self.account_btn, False, False, 0)
        main_col.pack_start(topbar, False, False, 0)

        # Notice bar fechável
        self.notice_box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        self.notice_box.set_margin_start(22)
        self.notice_box.set_margin_end(22)
        self.notice_box.set_margin_top(10)
        self.notice_box.set_no_show_all(True)
        self.notice_lbl = Gtk.Label(label="", xalign=0)
        self.notice_lbl.set_line_wrap(True)
        self.notice_box.pack_start(self.notice_lbl, True, True, 0)
        close_n = Gtk.Button(label="Fechar")
        close_n.get_style_context().add_class("btn")
        close_n.connect("clicked", lambda _b: self.notice_box.set_visible(False))
        self.notice_box.pack_start(close_n, False, False, 0)
        main_col.pack_start(self.notice_box, False, False, 0)

        # Banner de atualização disponível
        self.update_banner = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=12)
        self.update_banner.get_style_context().add_class("card-accent")
        self.update_banner.set_margin_start(22)
        self.update_banner.set_margin_end(22)
        self.update_banner.set_margin_top(12)
        self.update_banner.set_no_show_all(True)
        self.update_banner_lbl = Gtk.Label(label="", xalign=0)
        self.update_banner.pack_start(self.update_banner_lbl, True, True, 0)
        upd_btn = make_icon_button("Atualizar agora", "cloud-download", "#ffffff", 15, "btn-primary")
        upd_btn.connect("clicked", lambda _b: self._install_update())
        self.update_banner.pack_start(upd_btn, False, False, 0)
        main_col.pack_start(self.update_banner, False, False, 0)

        # Stack de páginas (no IFCloud instancia apenas Jogos, Emuladores e Configurações para máxima leveza)
        self.stack = Gtk.Stack()
        self.stack.set_transition_type(Gtk.StackTransitionType.NONE)
        main_col.pack_start(self.stack, True, True, 0)

        if self._is_ifcloud:
            self.games_box = self._wrap_scrolled("games")
            self.emulators_box = self._wrap_scrolled("emulators")
            self.settings_box = self._wrap_scrolled("settings")
        else:
            self.folders_box = self._wrap_scrolled("folders")
            self._build_graph_page()
            self.games_box = self._wrap_scrolled("games")
            self.emulators_box = self._wrap_scrolled("emulators")
            self.stream_box = self._wrap_scrolled("stream")
            self.tools_box = self._wrap_scrolled("tools")
            self.services_box = self._wrap_scrolled("services")
            self.devices_box = self._wrap_scrolled("devices")
            self.activity_box = self._wrap_scrolled("activity")
            self.settings_box = self._wrap_scrolled("settings")

        self._switch_tab("games" if self._is_ifcloud else "folders")

    def _wrap_scrolled(self, name: str) -> Gtk.Box:
        sc = Gtk.ScrolledWindow()
        sc.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        outer = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
        outer.set_halign(Gtk.Align.FILL)
        box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=14)
        box.set_margin_top(22)
        box.set_margin_bottom(24)
        box.set_margin_start(24)
        box.set_margin_end(24)
        outer.pack_start(box, False, False, 0)
        sc.add(outer)
        self.stack.add_named(sc, name)
        return box

    def _update_nav_icons(self) -> None:
        _clear_box(self.theme_icon_box)
        self.theme_icon_box.pack_start(make_icon("sun" if self._dark else "moon", 15, self._icon_muted), False, False, 0)
        self.theme_icon_box.show_all()
        if hasattr(self, "cmd_icon_box"):
            _clear_box(self.cmd_icon_box)
            self.cmd_icon_box.pack_start(make_icon("search", 14, self._icon_muted), False, False, 0)
            self.cmd_icon_box.show_all()
        for key, (holder, icon_name, _lbl) in self.nav_icon_boxes.items():
            _clear_box(holder)
            col = self._icon_primary if key == self.current_tab else self._icon_muted
            holder.pack_start(make_icon(icon_name, 17, col), False, False, 0)
            holder.show_all()

    def _on_nav_click(self, _btn: Gtk.Button, key: str) -> None:
        self._switch_tab(key)

    def _switch_tab(self, key: str) -> None:
        self.current_tab = key
        for k, b in self.nav_buttons.items():
            ctx = b.get_style_context()
            if k == key:
                ctx.add_class("active")
            else:
                ctx.remove_class("active")
        self._update_nav_icons()
        self.stack.set_visible_child_name(key)
        self._render_current_tab()

    # --- WebSocket & Snapshot ---

    def _on_ws_event(self, ev: dict[str, Any]) -> None:
        ev_type = ev.get("type")
        payload = ev.get("payload")
        if ev_type == "folder_runtime" and isinstance(payload, dict):
            def _apply_rt() -> bool:
                fid = payload.get("folderId")
                if fid and isinstance(self.snapshot, dict):
                    self.snapshot.setdefault("runtime", {})[fid] = payload
                    if self.current_tab == "folders":
                        self._render_folders()
                return False
            GLib.idle_add(_apply_rt)
        elif ev_type == "auth_result":
            GLib.idle_add(self._refresh_async)
        elif ev_type == "snapshot_dirty":
            GLib.idle_add(self._schedule_refresh)

    def _schedule_refresh(self) -> bool:
        if self._dirty_timeout_id is not None:
            return False

        def _fire() -> bool:
            self._dirty_timeout_id = None
            self._refresh_async()
            return False

        self._dirty_timeout_id = GLib.timeout_add(250, _fire)
        return False

    def _refresh_async(self) -> None:
        self._run_bg(self.client.get_snapshot, self._on_snapshot)

    def _on_snapshot(self, snap: dict[str, Any]) -> None:
        self.snapshot = snap or {}
        st = self.snapshot.get("settings") or {}
        acc = self.snapshot.get("account") or {}
        dev_name = GLib.markup_escape_text(str(st.get("deviceName") or "Linux"))
        self.device_lbl.set_markup(f"Dispositivo: <b>{dev_name}</b>")

        dot_ctx = self.account_dot.get_style_context()
        dot_ctx.remove_class("dot-ok")
        dot_ctx.remove_class("dot-warn")
        if self._is_ifcloud:
            dot_ctx.add_class("dot-ok")
            self.account_lbl.set_text("IFCloud • Sem Login")
        elif acc.get("connected"):
            dot_ctx.add_class("dot-ok")
            self.account_lbl.set_text(str(acc.get("email") or "Google Drive conectado"))
        else:
            dot_ctx.add_class("dot-warn")
            self.account_lbl.set_text("Conectar Google Drive")

        blocked_4gb = sum(
            1 for b in (self.snapshot.get("blockedFiles") or []) if b.get("reason") == "exceeds_4gb"
        )
        if blocked_4gb > 0 and not self._is_ifcloud:
            self.nav_activity_badge.set_text(str(blocked_4gb))
            self.nav_activity_badge.set_visible(True)
        else:
            self.nav_activity_badge.set_visible(False)

        if self._is_ifcloud:
            self.sidebar_limit_lbl.set_markup("<b>Modo:</b> Jogos Plug &amp; Play")
            self.sidebar_devs_lbl.set_text("Nuvem pública ativa")
        else:
            my_email = normalize_email(acc.get("email"))
            devs = {
                d.get("deviceId")
                for d in (self.snapshot.get("devices") or [])
                if (d.get("isCurrentDevice") or (my_email and normalize_email(d.get("accountEmail")) == my_email))
            }
            self.sidebar_limit_lbl.set_markup(
                f"<b>Limite de upload:</b> {format_bytes(st.get('maxUploadBytes') or 4294967296)}"
            )
            self.sidebar_devs_lbl.set_text(f"Meus dispositivos: {len(devs)}")
        self._update_game_mode_button()
        # Evita destruir e piscar Jogos, Emuladores e Configurações a cada evento snapshot_dirty em background
        if self.current_tab in ("games", "emulators", "settings") and self.current_tab in self._rendered_tabs:
            return
        self._render_current_tab()

    def _render_current_tab(self) -> None:
        if not self.snapshot:
            return
        self._rendered_tabs.add(self.current_tab)
        if self.current_tab == "folders" and not self._is_ifcloud:
            self._render_folders()
        elif self.current_tab == "graph" and not self._is_ifcloud:
            self._refresh_graph_tab()
        elif self.current_tab == "games":
            render_games_panel(self, self.games_box)
        elif self.current_tab == "emulators":
            render_emulators_panel(self, self.emulators_box)
        elif self.current_tab == "stream" and not self._is_ifcloud:
            render_stream_panel(self, self.stream_box)
        elif self.current_tab == "tools" and not self._is_ifcloud:
            render_tools_panel(self, self.tools_box)
        elif self.current_tab == "services" and not self._is_ifcloud:
            self._render_services()
        elif self.current_tab == "devices" and not self._is_ifcloud:
            self._render_devices()
        elif self.current_tab == "activity" and not self._is_ifcloud:
            self._render_activity()
        elif self.current_tab == "settings":
            self._render_settings()

    # --- Aba 1: Pastas (fiel ao FoldersPage.tsx) ---

    def _render_folders(self) -> None:
        _clear_box(self.folders_box)
        acc = self.snapshot.get("account") or {}
        connected = bool(acc.get("connected"))

        # Page header
        hdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=12)
        hleft = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
        t = Gtk.Label(label="Suas Pastas Conectadas", xalign=0)
        t.get_style_context().add_class("page-title")
        sub = Gtk.Label(
            label="Escolha pastas do PC para espelhar com seu Google Drive ou um Drive Master da equipe.",
            xalign=0,
        )
        sub.get_style_context().add_class("page-subtitle")
        sub.set_line_wrap(True)
        hleft.pack_start(t, False, False, 0)
        hleft.pack_start(sub, False, False, 0)
        hdr.pack_start(hleft, True, True, 0)

        hright = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        hright.set_valign(Gtk.Align.CENTER)
        if connected:
            ref_btn = make_icon_button("Atualizar", "refresh", self._icon_text, 15, "btn")
            ref_btn.connect("clicked", lambda _b: self._handle_refresh_all())
            hright.pack_start(ref_btn, False, False, 0)

        add_btn = make_icon_button("Conectar Pasta", "plus", "#ffffff", 15, "btn-primary")
        add_btn.connect("clicked", lambda _b: self._open_connect_folder_wizard() if connected else self._open_google_dialog())
        hright.pack_start(add_btn, False, False, 0)
        hdr.pack_start(hright, False, False, 0)
        self.folders_box.pack_start(hdr, False, False, 0)

        # Alerta global de arquivos > 4 GB
        blocked_4gb = [b for b in (self.snapshot.get("blockedFiles") or []) if b.get("reason") == "exceeds_4gb"]
        if blocked_4gb:
            ab = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            ab.get_style_context().add_class("alert-banner")
            ab.pack_start(make_icon("alert", 18, "#fbbf24" if self._dark else "#b45309"), False, False, 0)
            ex = blocked_4gb[0]
            albl = Gtk.Label(xalign=0)
            albl.set_line_wrap(True)
            albl.set_markup(
                f"<b>{len(blocked_4gb)}</b> arquivo(s) não enviado(s) porque ultrapassam o limite máximo de <b>4 GB</b> "
                f"(ex.: {GLib.markup_escape_text(str(ex.get('relativePath') or ''))} — {format_bytes(ex.get('fileSizeBytes'))})."
            )
            ab.pack_start(albl, True, True, 0)
            dbtn = Gtk.Button(label="Ver detalhes")
            dbtn.get_style_context().add_class("btn")
            dbtn.connect("clicked", lambda _b: self._open_activity_blocked())
            ab.pack_start(dbtn, False, False, 0)
            self.folders_box.pack_start(ab, False, False, 0)

        # Passo 1: se desconectado
        if not connected:
            ec = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
            ec.get_style_context().add_class("card")
            et = Gtk.Label(label="Passo 1: Conecte sua conta Google Drive")
            et.get_style_context().add_class("card-title")
            es = Gtk.Label(
                label="Para escolher uma pasta do computador e sincronizar com o Drive Pessoal ou Drive Master, conecte sua conta Google primeiro."
            )
            es.get_style_context().add_class("muted")
            es.set_line_wrap(True)
            es.set_justify(Gtk.Justification.CENTER)
            eb = make_icon_button("Conectar Google Drive", "cloud", "#ffffff", 16, "btn-primary")
            eb.set_halign(Gtk.Align.CENTER)
            eb.connect("clicked", lambda _b: self._open_google_dialog())
            ec.pack_start(et, False, False, 4)
            ec.pack_start(es, False, False, 2)
            ec.pack_start(eb, False, False, 6)
            self.folders_box.pack_start(ec, False, False, 0)

        # Pastas descobertas em outros dispositivos
        discovered = self.snapshot.get("discoveredFolders") or []
        if connected and discovered:
            dcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
            dcard.get_style_context().add_class("card-accent")
            dtop = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            dtop.pack_start(make_icon("cloud-download", 18, self._icon_primary), False, False, 0)
            dt = Gtk.Label(label=f"Pastas da sua conta em outros dispositivos ({len(discovered)})", xalign=0)
            dt.get_style_context().add_class("card-title")
            dtop.pack_start(dt, True, True, 0)
            b_all = make_icon_button("Escolher onde salvar todas", "folder-open", "#ffffff", 14, "btn-primary")
            b_all.connect("clicked", lambda _b, items=discovered: self._connect_discovered(items))
            dtop.pack_start(b_all, False, False, 0)
            dcard.pack_start(dtop, False, False, 0)

            for item in discovered:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                left = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                nline = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nl = Gtk.Label(xalign=0)
                nl.set_markup(f"<b>{GLib.markup_escape_text(str(item.get('remoteFolderName') or ''))}</b>")
                nline.pack_start(nl, False, False, 0)
                nline.pack_start(
                    _make_badge("Drive Master" if item.get("kind") == "master" else "Pessoal", "badge-muted"),
                    False,
                    False,
                    0,
                )
                left.pack_start(nline, False, False, 0)
                dnames = item.get("deviceNames") or []
                sub_t = f"Conectada em: {', '.join(dnames)}" if dnames else (f"Dono: {item.get('ownerEmail')}" if item.get("ownerEmail") else "Disponível na conta Google")
                sl = Gtk.Label(label=sub_t, xalign=0)
                sl.get_style_context().add_class("muted")
                left.pack_start(sl, False, False, 0)
                r.pack_start(left, True, True, 0)
                b_one = make_icon_button("Escolher onde salvar", "folder-open", self._icon_text, 14, "btn")
                b_one.connect("clicked", lambda _w, it=item: self._connect_discovered([it]))
                r.pack_start(b_one, False, False, 0)
                dcard.pack_start(r, False, False, 0)
            self.folders_box.pack_start(dcard, False, False, 0)

        folders = self.snapshot.get("folders") or []
        runtime_map = self.snapshot.get("runtime") or {}
        if connected and not folders:
            empty = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
            empty.get_style_context().add_class("card")
            et = Gtk.Label(label="Nenhuma pasta conectada ainda")
            et.get_style_context().add_class("card-title")
            es = Gtk.Label(
                label="Clique em + Conectar Pasta para escolher uma pasta neste computador e vincular a um Drive Pessoal ou Drive Master."
            )
            es.get_style_context().add_class("muted")
            es.set_line_wrap(True)
            es.set_justify(Gtk.Justification.CENTER)
            eb = make_icon_button("Conectar primeira pasta", "plus", "#ffffff", 15, "btn-primary")
            eb.set_halign(Gtk.Align.CENTER)
            eb.connect("clicked", lambda _b: self._open_connect_folder_wizard())
            empty.pack_start(et, False, False, 4)
            empty.pack_start(es, False, False, 2)
            empty.pack_start(eb, False, False, 6)
            self.folders_box.pack_start(empty, False, False, 0)
        else:
            for folder in folders:
                rt = runtime_map.get(folder["id"]) or {}
                self.folders_box.pack_start(self._build_folder_card(folder, rt), False, False, 0)

        self.folders_box.show_all()

    def _build_folder_card(self, folder: dict[str, Any], rt: dict[str, Any]) -> Gtk.Box:
        card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        card.get_style_context().add_class("card")

        # Cabeçalho do card
        head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        left = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        left.pack_start(
            make_icon("crown" if folder.get("kind") == "master" else "lock", 18, self._icon_primary),
            False,
            False,
            0,
        )
        name_lbl = Gtk.Label(label=str(folder.get("name") or "Pasta"), xalign=0)
        name_lbl.get_style_context().add_class("card-title")
        left.pack_start(name_lbl, False, False, 0)
        left.pack_start(
            _make_badge("Drive Master" if folder.get("kind") == "master" else "Pessoal", "badge-muted"),
            False,
            False,
            0,
        )
        if folder.get("usageMode") == "project":
            left.pack_start(_make_badge("Projeto", "badge-syncing"), False, False, 0)
        if folder.get("allowLargeFiles"):
            left.pack_start(_make_badge("Até 32 GB", "badge-syncing"), False, False, 0)
        target = folder.get("syncTarget") or "drive"
        gh_full = (folder.get("github") or {}).get("fullName") or ""
        if target in ("drive_and_github", "github") or gh_full:
            left.pack_start(
                _make_badge("Drive + GitHub" if target == "drive_and_github" else "GitHub + Local", "badge-ok"),
                False,
                False,
                0,
            )
        head.pack_start(left, True, True, 0)
        head.pack_start(_status_badge(folder, rt), False, False, 0)
        card.pack_start(head, False, False, 0)

        # Pílula de caminhos (.folder-path-pill)
        pill = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        pill.get_style_context().add_class("folder-path-pill")
        parts = [f"<b>PC:</b> {GLib.markup_escape_text(_format_storage_path(str(folder.get('localPath') or '')))}"]
        if folder.get("remoteFolderName"):
            parts.append(f"<b>Drive:</b> {GLib.markup_escape_text(str(folder.get('remoteFolderName')))}")
        if gh_full:
            parts.append(f"<b>GitHub:</b> {GLib.markup_escape_text(str(gh_full))}")
        path_lbl = Gtk.Label(xalign=0)
        path_lbl.set_markup("  ↔  ".join(parts))
        path_lbl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
        pill.pack_start(path_lbl, True, True, 0)
        card.pack_start(pill, False, False, 0)

        # Resumo & progresso
        msg = rt.get("message") or "Aguardando sincronização"
        if rt.get("currentFile"):
            pct = rt.get("progressPercent")
            pct_s = f" ({pct}%)" if pct is not None else ""
            act_s = "Enviando" if rt.get("currentAction") == "upload" else "Baixando"
            msg = f"{act_s}: {rt['currentFile']}{pct_s}"
        synced_n = int(rt.get("syncedFilesCount") or 0)
        kept_n = int(rt.get("keptLocalCount") or 0)
        branch = folder.get("activeBranch") or "main"
        del_txt = "Mantém no PC se apagar no Drive" if folder.get("onRemoteDelete") == "keep_local" else "Quarentena"
        summary = Gtk.Label(
            label=f"{msg}  •  branch: {branch}  •  {synced_n} arq. sincronizado(s)  •  {kept_n} preservado(s)  •  {del_txt}",
            xalign=0,
        )
        summary.get_style_context().add_class("muted")
        summary.set_line_wrap(True)
        card.pack_start(summary, False, False, 0)

        if rt.get("status") == "syncing":
            pbar = Gtk.ProgressBar()
            pct = rt.get("progressPercent")
            if pct is not None:
                pbar.set_fraction(max(0.02, min(1.0, float(pct) / 100.0)))
            else:
                pbar.set_fraction(0.35)
            card.pack_start(pbar, False, False, 0)

        # Ações com ícones Lucide
        actions = Gtk.FlowBox()
        actions.set_selection_mode(Gtk.SelectionMode.NONE)
        actions.set_column_spacing(8)
        actions.set_row_spacing(8)
        actions.set_max_children_per_line(9)

        def add_act(label: str, icon_name: str, cb: Callable[[], None], cls: str = "btn", ic_col: str | None = None) -> None:
            col = ic_col or ("#ffffff" if cls == "btn-primary" else ("#f87171" if cls == "btn-danger" else self._icon_text))
            b = make_icon_button(label, icon_name, col, 14, cls)
            b.connect("clicked", lambda _w: cb())
            actions.add(b)

        fid = folder["id"]
        add_act("Sincronizar", "refresh", lambda: self._run_bg(lambda: self.client.sync_now(fid), lambda _: self._show_notice("Sincronização iniciada.")), "btn-primary")
        if gh_full or target in ("github", "drive_and_github"):
            add_act("Sync Unificado", "zap", lambda: self._do_unified_sync(fid))
        add_act("Abrir pasta", "folder-open", lambda: _open_path_in_fm(str(folder.get("localPath") or "")))
        add_act("Arquivos", "files", lambda: self._open_file_browser(folder))
        add_act("Grafo", "git-branch", lambda: self._open_graph_for(fid))
        if folder.get("remoteFolderId"):
            add_act("Compartilhar", "share", lambda: self._open_share_dialog(folder))
        add_act("Opções", "sliders", lambda: self._open_folder_settings(folder))
        add_act("Retomar" if folder.get("paused") else "Pausar", "play" if folder.get("paused") else "pause", lambda: self._toggle_pause(folder))
        add_act("Remover", "trash", lambda: self._confirm_delete_folder(folder), "btn-danger")

        card.pack_start(actions, False, False, 0)
        return card

    def _handle_refresh_all(self) -> None:
        self._show_notice("Atualizando pastas e buscando novidades na conta...")
        def _do() -> None:
            try:
                self.client.discover_account_folders()
            except Exception:
                pass
            self.client.sync_all()
        self._run_bg(_do, lambda _: self._refresh_async())

    def _open_activity_blocked(self) -> None:
        self.activity_filter = "exceeds_4gb"
        self._switch_tab("activity")

    def _open_graph_for(self, folder_id: str) -> None:
        self.graph_folder_id = folder_id
        self._switch_tab("graph")

    def _toggle_pause(self, folder: dict[str, Any]) -> None:
        updated = dict(folder)
        updated["paused"] = not bool(folder.get("paused"))
        self._run_bg(lambda: self.client.update_folder(updated), lambda _: self._refresh_async())

    def _confirm_delete_folder(self, folder: dict[str, Any]) -> None:
        dlg = Gtk.MessageDialog(
            transient_for=self,
            modal=True,
            message_type=Gtk.MessageType.WARNING,
            buttons=Gtk.ButtonsType.YES_NO,
            text=f"Desconectar '{folder.get('name')}'?",
        )
        dlg.format_secondary_text("Os arquivos locais e no Google Drive não serão apagados.")
        resp = dlg.run()
        dlg.destroy()
        if resp == Gtk.ResponseType.YES:
            self._run_bg(lambda: self.client.delete_folder(folder["id"]), lambda _: self._refresh_async())

    def _do_unified_sync(self, folder_id: str) -> None:
        self._show_notice("Executando sincronização unificada (Local + Drive + GitHub)...")
        self._run_bg(
            lambda: self.client.sync_unified(folder_id),
            lambda res: (
                self._show_notice(
                    f"Sync Unificado: Drive={res.get('driveStatus')} • GitHub={res.get('githubStatus')}"
                ),
                self._refresh_async(),
            ),
        )

    def _connect_discovered(self, items: list[dict[str, Any]]) -> None:
        base = self._pick_folder("Escolher pasta local onde salvar")
        if not base:
            return
        self._run_bg(
            lambda: self.client.sync_discovered_folders(base, items),
            lambda _: (self._show_notice("Pasta(s) conectada(s) e sincronização iniciada!"), self._refresh_async()),
        )

    # --- Aba 2: Grafo & Branches (estilo Luna Modeler / ERD fiel ao branch-graph.css) ---

    def _build_graph_page(self) -> None:
        outer = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=0)

        # Toolbar superior estilo Luna Modeler (#23262c)
        bar = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
        bar.get_style_context().add_class("lm-toolbar")

        self.graph_folder_combo = Gtk.ComboBoxText()
        self.graph_folder_combo.connect("changed", self._on_graph_folder_changed)
        bar.pack_start(self.graph_folder_combo, False, False, 0)

        def lm_btn(label: str, icon: str, cb: Callable[[], None], primary: bool = False) -> Gtk.Button:
            b = make_icon_button(label, icon, "#e4dcff" if primary else "#cfd4de", 14, "lm-tool-primary" if primary else "lm-tool-btn")
            b.connect("clicked", lambda _w: cb())
            return b

        bar.pack_start(lm_btn("Nova Branch", "git-branch", self._dialog_new_branch), False, False, 0)
        bar.pack_start(lm_btn("Checkout", "check", self._dialog_checkout_branch), False, False, 0)
        bar.pack_start(lm_btn("Commit", "git-commit", self._dialog_new_commit, primary=True), False, False, 0)
        bar.pack_start(lm_btn("Merge Request", "git-merge", self._dialog_new_mr), False, False, 0)

        bar.pack_start(Gtk.Box(), True, True, 0)

        bar.pack_start(lm_btn("", "zoom-out", lambda: self._change_zoom(-0.12)), False, False, 0)
        self._zoom_lbl = Gtk.Label(label="100%")
        self._zoom_lbl.set_margin_start(2)
        self._zoom_lbl.set_margin_end(2)
        bar.pack_start(self._zoom_lbl, False, False, 0)
        bar.pack_start(lm_btn("", "zoom-in", lambda: self._change_zoom(0.12)), False, False, 0)
        bar.pack_start(lm_btn("Reset", "maximize", self._reset_zoom), False, False, 0)
        bar.pack_start(lm_btn("Atualizar", "refresh", self._load_selected_graph), False, False, 0)
        outer.pack_start(bar, False, False, 0)

        # Workspace: Canvas Cairo + Inspetor Direito (#23262c, 304px)
        ws = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=0)
        self.graph_canvas = BranchGraphCanvas(self._on_graph_select)
        ws.pack_start(self.graph_canvas, True, True, 0)

        inspector_wrap = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=0)
        inspector_wrap.set_size_request(304, -1)
        inspector_wrap.get_style_context().add_class("lm-inspector")

        self.inspector_head_lbl = Gtk.Label(label="DETALHES DO DIAGRAMA", xalign=0)
        self.inspector_head_lbl.get_style_context().add_class("lm-inspector-head")
        inspector_wrap.pack_start(self.inspector_head_lbl, False, False, 0)

        sc_detail = Gtk.ScrolledWindow()
        sc_detail.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
        self.graph_detail_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=0)
        sc_detail.add(self.graph_detail_box)
        inspector_wrap.pack_start(sc_detail, True, True, 0)

        ws.pack_start(inspector_wrap, False, False, 0)
        outer.pack_start(ws, True, True, 0)
        self.stack.add_named(outer, "graph")

    def _change_zoom(self, delta: float) -> None:
        z = self.graph_canvas.zoom_by(delta)
        if self._zoom_lbl:
            self._zoom_lbl.set_text(f"{int(round(z * 100))}%")

    def _reset_zoom(self) -> None:
        z = self.graph_canvas.reset_view()
        if self._zoom_lbl:
            self._zoom_lbl.set_text(f"{int(round(z * 100))}%")

    def _refresh_graph_tab(self) -> None:
        folders = self.snapshot.get("folders") or []
        self.graph_folder_combo.handler_block_by_func(self._on_graph_folder_changed)
        self.graph_folder_combo.remove_all()
        selected_idx = 0
        for idx, f in enumerate(folders):
            self.graph_folder_combo.append(f["id"], f"{f.get('name')} ({f.get('activeBranch') or 'main'})")
            if f["id"] == self.graph_folder_id:
                selected_idx = idx
        if folders:
            self.graph_folder_combo.set_active(selected_idx)
            self.graph_folder_id = folders[selected_idx]["id"]
        else:
            self.graph_folder_id = None
        self.graph_folder_combo.handler_unblock_by_func(self._on_graph_folder_changed)
        self._load_selected_graph()

    def _on_graph_folder_changed(self, combo: Gtk.ComboBoxText) -> None:
        self.graph_folder_id = combo.get_active_id()
        self._load_selected_graph()

    def _load_selected_graph(self) -> None:
        if not self.graph_folder_id:
            self.graph_data = None
            self.graph_canvas.set_graph(None)
            self._render_graph_summary()
            return
        fid = self.graph_folder_id
        self._run_bg(lambda: self.client.get_folder_graph(fid), self._on_graph_loaded)

    def _on_graph_loaded(self, data: dict[str, Any]) -> None:
        self.graph_data = data
        self.graph_canvas.set_graph(data)
        self._render_graph_summary()

    def _inspector_section(self, title: str) -> Gtk.Box:
        sec = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
        sec.get_style_context().add_class("lm-inspector-section")
        tl = Gtk.Label(label=title.upper(), xalign=0)
        tl.get_style_context().add_class("lm-section-title")
        sec.pack_start(tl, False, False, 0)
        return sec

    def _render_graph_summary(self) -> None:
        _clear_box(self.graph_detail_box)
        self.inspector_head_lbl.set_text("DETALHES DO DIAGRAMA")
        sec = self._inspector_section("Visão Geral")
        if not self.graph_data:
            lbl = Gtk.Label(label="Conecte uma pasta para inspecionar branches, commits e votações de merge.", xalign=0)
            lbl.set_line_wrap(True)
            sec.pack_start(lbl, False, False, 0)
        else:
            branches = self.graph_data.get("branches") or []
            commits = self.graph_data.get("commits") or []
            mrs = self.graph_data.get("mergeRequests") or []
            min_v = self.graph_data.get("minMainVotes") or 3
            lbl = Gtk.Label(
                label=(
                    f"Branches: {len(branches)}\n"
                    f"Commits: {len(commits)}\n"
                    f"Merge Requests: {len(mrs)}\n"
                    f"Regra Main: ≥ {min_v} votos únicos\n\n"
                    "• Arraste qualquer card de branch ou MR para reorganizar.\n"
                    "• Role o mouse para zoom e arraste o fundo para mover.\n"
                    "• Clique em uma branch, commit ou MR para detalhes e ações."
                ),
                xalign=0,
            )
            lbl.set_line_wrap(True)
            sec.pack_start(lbl, False, False, 0)
        self.graph_detail_box.pack_start(sec, False, False, 0)
        self.graph_detail_box.show_all()

    def _on_graph_select(self, kind: str, item: dict[str, Any]) -> None:
        _clear_box(self.graph_detail_box)

        if kind == "branch":
            name = str(item.get("name", ""))
            self.inspector_head_lbl.set_text("DETALHES DA BRANCH")
            sec = self._inspector_section(name)
            info = Gtk.Label(
                label=(
                    f"Tipo: {item.get('kind')}\n"
                    f"Base: {item.get('baseBranch') or '-'}\n"
                    f"Arquivos: {item.get('fileCount') or 0}\n"
                    f"Dono: {item.get('ownerName') or item.get('ownerEmail') or '-'}"
                ),
                xalign=0,
            )
            info.set_line_wrap(True)
            sec.pack_start(info, False, False, 0)
            b_co = make_icon_button(f"Ativar '{name}' (Checkout)", "check", "#ffffff", 14, "btn-primary")
            b_co.connect(
                "clicked",
                lambda _w: self._run_bg(
                    lambda: self.client.checkout_branch(self.graph_folder_id or "", name),
                    lambda _: (self._show_notice(f"Branch '{name}' ativada."), self._refresh_async()),
                ),
            )
            sec.pack_start(b_co, False, False, 0)
            self.graph_detail_box.pack_start(sec, False, False, 0)

            # Seletor de cor da branch (igual aos swatches do BranchGraphPage!)
            csec = self._inspector_section("Cor da Branch")
            sbox = Gtk.FlowBox()
            sbox.set_selection_mode(Gtk.SelectionMode.NONE)
            sbox.set_max_children_per_line(8)
            sbox.set_column_spacing(6)
            sbox.set_row_spacing(6)
            for hex_col in BRANCH_SWATCHES:
                sw = Gtk.Button()
                sw.get_style_context().add_class("lm-swatch")
                prov = Gtk.CssProvider()
                border = "#ffffff" if str(item.get("color") or "").lower() == hex_col else "transparent"
                prov.load_from_data(f"button {{ background-color: {hex_col}; border-color: {border}; }}".encode())
                sw.get_style_context().add_provider(prov, Gtk.STYLE_PROVIDER_PRIORITY_USER)
                sw.connect(
                    "clicked",
                    lambda _w, c=hex_col: self._run_bg(
                        lambda: self.client.update_branch_color(self.graph_folder_id or "", name, c),
                        lambda _: self._load_selected_graph(),
                    ),
                )
                sbox.add(sw)
            csec.pack_start(sbox, False, False, 0)
            self.graph_detail_box.pack_start(csec, False, False, 0)

        elif kind == "commit":
            self.inspector_head_lbl.set_text("DETALHES DO COMMIT")
            sec = self._inspector_section(f"Commit {str(item.get('id', ''))[:8]}")
            changes = item.get("changes") or []
            chg_lines = "\n".join(f"• [{c.get('action')}] {c.get('relativePath')}" for c in changes[:25])
            info = Gtk.Label(
                label=(
                    f"Mensagem: {item.get('message')}\n"
                    f"Branch: {item.get('branch')}\n"
                    f"Autor: {item.get('authorName') or item.get('authorEmail') or '-'}\n"
                    f"Dispositivo: {item.get('deviceName') or '-'}\n\n"
                    f"Alterações ({len(changes)}):\n{chg_lines or 'Nenhuma'}"
                ),
                xalign=0,
            )
            info.set_line_wrap(True)
            sec.pack_start(info, False, False, 0)
            self.graph_detail_box.pack_start(sec, False, False, 0)

        elif kind == "mr":
            mr_id = str(item.get("id", ""))
            self.inspector_head_lbl.set_text("DETALHES DO MERGE")
            sec = self._inspector_section(str(item.get("title") or "Merge Request"))
            votes_txt = "\n".join(
                f"• {v.get('voterName') or v.get('voterEmail')}: {v.get('decision')}"
                for v in (item.get("votes") or [])
            )
            info = Gtk.Label(
                label=(
                    f"Rota: {item.get('sourceBranch')} → {item.get('targetBranch')}\n"
                    f"Status: {item.get('status')}\n"
                    f"Votos: {item.get('approvalCount', 0)}/{item.get('requiredVotes', 1)}\n\n"
                    f"Votos registrados:\n{votes_txt or 'Nenhum voto ainda'}"
                ),
                xalign=0,
            )
            info.set_line_wrap(True)
            sec.pack_start(info, False, False, 0)

            if item.get("status") in ("open", "approved"):
                b_ok = make_icon_button("Aprovar (Votar a favor)", "check", "#ffffff", 14, "btn-primary")
                b_ok.connect(
                    "clicked",
                    lambda _w: self._run_bg(
                        lambda: self.client.vote_merge_request(self.graph_folder_id or "", mr_id, "approve"),
                        lambda _: (self._show_notice("Voto de aprovação registrado."), self._load_selected_graph()),
                    ),
                )
                sec.pack_start(b_ok, False, False, 0)

                b_rej = make_icon_button("Rejeitar", "trash", "#f87171", 14, "btn-danger")
                b_rej.connect(
                    "clicked",
                    lambda _w: self._run_bg(
                        lambda: self.client.vote_merge_request(self.graph_folder_id or "", mr_id, "reject"),
                        lambda _: (self._show_notice("Voto de rejeição registrado."), self._load_selected_graph()),
                    ),
                )
                sec.pack_start(b_rej, False, False, 0)

                b_exec = make_icon_button("Executar Merge (Manter ambos)", "git-merge", "#e2e8f0", 14, "btn")
                b_exec.connect(
                    "clicked",
                    lambda _w: self._run_bg(
                        lambda: self.client.execute_merge_request(self.graph_folder_id or "", mr_id, "keep_both"),
                        lambda _: (self._show_notice("Merge executado!"), self._load_selected_graph()),
                    ),
                )
                sec.pack_start(b_exec, False, False, 0)
            self.graph_detail_box.pack_start(sec, False, False, 0)

        self.graph_detail_box.show_all()

    def _prompt_text(self, title: str, label: str, default: str = "") -> str | None:
        dlg = Gtk.Dialog(title=title, transient_for=self, modal=True)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Confirmar", Gtk.ResponseType.OK)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(16)
        box.set_margin_end(16)
        box.set_margin_top(14)
        box.pack_start(Gtk.Label(label=label, xalign=0), False, False, 0)
        entry = Gtk.Entry()
        entry.set_text(default)
        entry.set_activates_default(True)
        box.pack_start(entry, False, False, 0)
        dlg.set_default_response(Gtk.ResponseType.OK)
        dlg.show_all()
        resp = dlg.run()
        val = entry.get_text().strip() if resp == Gtk.ResponseType.OK else None
        dlg.destroy()
        return val if val else None

    def _dialog_new_branch(self) -> None:
        if not self.graph_folder_id:
            return
        name = self._prompt_text("Nova Branch", "Nome da nova branch:")
        if name:
            self._run_bg(
                lambda: self.client.create_branch(self.graph_folder_id or "", name),
                lambda _: (self._show_notice(f"Branch '{name}' criada."), self._load_selected_graph()),
            )

    def _dialog_checkout_branch(self) -> None:
        if not self.graph_folder_id or not self.graph_data:
            return
        branches = [str(b.get("name", "")) for b in (self.graph_data.get("branches") or [])]
        if not branches:
            return
        dlg = Gtk.Dialog(title="Trocar Branch (Checkout)", transient_for=self, modal=True)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Ativar", Gtk.ResponseType.OK)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(16)
        box.set_margin_end(16)
        box.set_margin_top(14)
        combo = Gtk.ComboBoxText()
        for b in branches:
            combo.append_text(b)
        combo.set_active(0)
        box.pack_start(Gtk.Label(label="Selecione a branch:", xalign=0), False, False, 0)
        box.pack_start(combo, False, False, 0)
        dlg.show_all()
        resp = dlg.run()
        chosen = combo.get_active_text() if resp == Gtk.ResponseType.OK else None
        dlg.destroy()
        if chosen:
            self._run_bg(
                lambda: self.client.checkout_branch(self.graph_folder_id or "", chosen),
                lambda _: (self._show_notice(f"Branch '{chosen}' ativada."), self._refresh_async()),
            )

    def _dialog_new_commit(self) -> None:
        if not self.graph_folder_id:
            return
        msg = self._prompt_text("Criar Commit / Snapshot", "Mensagem do commit:", "Atualização de arquivos")
        if msg:
            self._run_bg(
                lambda: self.client.create_commit(self.graph_folder_id or "", msg),
                lambda _: (self._show_notice("Commit criado!"), self._load_selected_graph()),
            )

    def _dialog_new_mr(self) -> None:
        if not self.graph_folder_id or not self.graph_data:
            return
        branches = [str(b.get("name", "")) for b in (self.graph_data.get("branches") or [])]
        if len(branches) < 2:
            self._show_notice("Crie ao menos 2 branches antes de abrir um Merge Request.", is_error=True)
            return
        dlg = Gtk.Dialog(title="Novo Merge Request", transient_for=self, modal=True)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Criar MR", Gtk.ResponseType.OK)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(16)
        box.set_margin_end(16)
        box.set_margin_top(14)
        src = Gtk.ComboBoxText()
        dst = Gtk.ComboBoxText()
        for b in branches:
            src.append_text(b)
            dst.append_text(b)
        src.set_active(1)
        dst.set_active(0)
        title_entry = Gtk.Entry()
        title_entry.set_placeholder_text("Título opcional do Merge Request")
        box.pack_start(Gtk.Label(label="Branch de origem:", xalign=0), False, False, 0)
        box.pack_start(src, False, False, 0)
        box.pack_start(Gtk.Label(label="Branch de destino:", xalign=0), False, False, 0)
        box.pack_start(dst, False, False, 0)
        box.pack_start(Gtk.Label(label="Título:", xalign=0), False, False, 0)
        box.pack_start(title_entry, False, False, 0)
        dlg.show_all()
        if dlg.run() == Gtk.ResponseType.OK:
            s_val, d_val, t_val = src.get_active_text() or "", dst.get_active_text() or "", title_entry.get_text().strip()
            self._run_bg(
                lambda: self.client.create_merge_request(self.graph_folder_id or "", s_val, d_val, t_val),
                lambda _: (self._show_notice("Merge Request criado!"), self._load_selected_graph()),
            )
        dlg.destroy()

    # --- Aba 3: Serviços ---

    def _render_services(self) -> None:
        _clear_box(self.services_box)
        t = Gtk.Label(label="Serviços & Integrações", xalign=0)
        t.get_style_context().add_class("page-title")
        sub = Gtk.Label(
            label="Hub multi-nuvem: Google Drive, GitHub, GitLab, S3/R2/MinIO/B2, WebDAV/Nextcloud, Dropbox, OneDrive, SFTP, Rclone, LAN/Tailscale e Webhooks.",
            xalign=0,
        )
        sub.get_style_context().add_class("page-subtitle")
        sub.set_line_wrap(True)
        self.services_box.pack_start(t, False, False, 0)
        self.services_box.pack_start(sub, False, False, 0)

        acc = self.snapshot.get("account") or {}
        gh = self.snapshot.get("github") or {}

        gcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        gcard.get_style_context().add_class("card")
        ghdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        ghdr.pack_start(make_icon("cloud", 18, self._icon_primary), False, False, 0)
        glbl = Gtk.Label(label="Google Drive", xalign=0)
        glbl.get_style_context().add_class("card-title")
        ghdr.pack_start(glbl, True, True, 0)
        ghdr.pack_start(_make_badge("Conectado" if acc.get("connected") else "Desconectado", "badge-ok" if acc.get("connected") else "badge-warning"), False, False, 0)
        gcard.pack_start(ghdr, False, False, 0)
        gcard.pack_start(Gtk.Label(label=acc.get("email") or "Nenhuma conta Google Drive conectada.", xalign=0), False, False, 0)
        gbtn = make_icon_button("Gerenciar conta Google Drive", "settings", "#ffffff", 14, "btn-primary")
        gbtn.set_halign(Gtk.Align.START)
        gbtn.connect("clicked", lambda _b: self._open_google_dialog())
        gcard.pack_start(gbtn, False, False, 0)
        self.services_box.pack_start(gcard, False, False, 0)

        ghcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        ghcard.get_style_context().add_class("card")
        hhdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        hhdr.pack_start(make_icon("git-branch", 18, self._icon_primary), False, False, 0)
        hlbl = Gtk.Label(label="GitHub + Branches (Proteção automática .gitignore)", xalign=0)
        hlbl.get_style_context().add_class("card-title")
        hhdr.pack_start(hlbl, True, True, 0)
        hhdr.pack_start(_make_badge("Conectado" if gh.get("connected") else "Desconectado", "badge-ok" if gh.get("connected") else "badge-muted"), False, False, 0)
        ghcard.pack_start(hhdr, False, False, 0)

        if gh.get("connected"):
            ghcard.pack_start(
                Gtk.Label(label=f"Conta: @{gh.get('login', '')} ({gh.get('email') or gh.get('authSource') or ''})", xalign=0),
                False,
                False,
                0,
            )
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            b_new = make_icon_button("Criar Repositório GitHub", "plus", "#ffffff", 14, "btn-primary")
            b_new.connect("clicked", lambda _b: self._dialog_create_github_repo())
            row.pack_start(b_new, False, False, 0)
            b_disc = make_icon_button("Desconectar GitHub", "trash", "#f87171", 14, "btn-danger")
            b_disc.connect("clicked", lambda _b: self._run_bg(self.client.disconnect_github, lambda _: self._refresh_async()))
            row.pack_start(b_disc, False, False, 0)
            ghcard.pack_start(row, False, False, 0)
        else:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            if gh.get("hasGhCli"):
                b_cli = make_icon_button("Conectar via gh CLI", "zap", "#ffffff", 14, "btn-primary")
                b_cli.connect(
                    "clicked",
                    lambda _b: self._run_bg(
                        lambda: self.client.connect_github(use_gh_cli=True),
                        lambda _: (self._show_notice("GitHub conectado via gh CLI!"), self._refresh_async()),
                    ),
                )
                row.pack_start(b_cli, False, False, 0)
            b_pat = make_icon_button("Conectar com Token (PAT)", "lock", self._icon_text, 14, "btn")
            b_pat.connect("clicked", lambda _b: self._dialog_connect_github_pat())
            row.pack_start(b_pat, False, False, 0)
            ghcard.pack_start(row, False, False, 0)

        self.services_box.pack_start(ghcard, False, False, 0)
        render_external_services_section(self, self.services_box)
        self.services_box.show_all()

    def _dialog_connect_github_pat(self) -> None:
        tok = self._prompt_text("Conectar GitHub", "Cole seu GitHub Personal Access Token (ghp_...):")
        if tok:
            self._run_bg(
                lambda: self.client.connect_github(token=tok),
                lambda _: (self._show_notice("GitHub conectado!"), self._refresh_async()),
            )

    def _dialog_create_github_repo(self) -> None:
        name = self._prompt_text("Criar Repositório GitHub", "Nome do novo repositório (privado):")
        if name:
            self._run_bg(
                lambda: self.client.create_github_repo(name=name, private=True),
                lambda repo: self._show_notice(f"Repositório criado: {repo.get('fullName')}"),
            )

    # --- Aba 4: Meus Dispositivos & Pessoas ---

    def _render_devices(self) -> None:
        _clear_box(self.devices_box)
        t = Gtk.Label(label="Meus Dispositivos & Pessoas", xalign=0)
        t.get_style_context().add_class("page-title")
        sub = Gtk.Label(label="Veja os dispositivos conectados à sua conta e controle quem pode enviar arquivos no Drive Master.", xalign=0)
        sub.get_style_context().add_class("page-subtitle")
        sub.set_line_wrap(True)
        self.devices_box.pack_start(t, False, False, 0)
        self.devices_box.pack_start(sub, False, False, 0)

        acc = self.snapshot.get("account") or {}
        my_email = normalize_email(acc.get("email"))
        devices = [
            d
            for d in (self.snapshot.get("devices") or [])
            if (d.get("isCurrentDevice") or (my_email and normalize_email(d.get("accountEmail")) == my_email))
        ]

        dcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        dcard.get_style_context().add_class("card")
        dt = Gtk.Label(label=f"Meus dispositivos conectados ({len(devices)})", xalign=0)
        dt.get_style_context().add_class("card-title")
        dcard.pack_start(dt, False, False, 4)
        if not devices:
            dcard.pack_start(Gtk.Label(label="Nenhum dispositivo registrado ainda.", xalign=0), False, False, 0)
        for d in devices:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            row.get_style_context().add_class("list-row")
            left = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            nm = Gtk.Label(xalign=0)
            nm.set_markup(f"<b>{GLib.markup_escape_text(str(d.get('deviceName') or ''))}</b>")
            l1.pack_start(nm, False, False, 0)
            if d.get("isCurrentDevice"):
                l1.pack_start(_make_badge("Este dispositivo", "badge-ok"), False, False, 0)
            left.pack_start(l1, False, False, 0)
            sl = Gtk.Label(label=f"{d.get('platform')} {d.get('arch')}  •  v{d.get('appVersion')}", xalign=0)
            sl.get_style_context().add_class("muted")
            left.pack_start(sl, False, False, 0)
            row.pack_start(left, True, True, 0)
            if not d.get("isCurrentDevice"):
                b_rm = make_icon_button("Esquecer", "trash", "#f87171", 13, "btn-danger")
                b_rm.connect(
                    "clicked",
                    lambda _w, fid=d.get("folderId", ""), did=d.get("deviceId", ""): self._run_bg(
                        lambda: self.client.forget_device(fid, did), lambda _: self._refresh_async()
                    ),
                )
                row.pack_start(b_rm, False, False, 0)
            dcard.pack_start(row, False, False, 0)
        self.devices_box.pack_start(dcard, False, False, 0)

        senders = self.snapshot.get("knownSenders") or []
        folders_by_id = {f["id"]: f for f in (self.snapshot.get("folders") or [])}
        scard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        scard.get_style_context().add_class("card")
        st = Gtk.Label(label=f"Pessoas detectadas no Drive Master ({len(senders)})", xalign=0)
        st.get_style_context().add_class("card-title")
        scard.pack_start(st, False, False, 4)
        if not senders:
            scard.pack_start(Gtk.Label(label="Nenhum remetente detectado em pastas Master.", xalign=0), False, False, 0)
        for s in senders:
            fid = s.get("folderId", "")
            folder = folders_by_id.get(fid)
            email = normalize_email(s.get("email"))
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            row.get_style_context().add_class("list-row")
            fname = folder.get("name") if folder else fid
            row.pack_start(
                Gtk.Label(label=f"{s.get('displayName') or email} ({email})  •  {fname}", xalign=0),
                True,
                True,
                0,
            )
            if folder:
                policy = folder.get("senderPolicy") or {}
                rules = policy.get("rules") or []
                rule = next((r for r in rules if normalize_email(r.get("email")) == email), None)
                currently_blocked = rule is not None and not rule.get("allowed", True)
                b_tog = Gtk.Button(label="Permitir" if currently_blocked else "Bloquear")
                b_tog.get_style_context().add_class("btn-primary" if currently_blocked else "btn-danger")
                b_tog.connect(
                    "clicked",
                    lambda _w, fl=folder, em=email, dn=s.get("displayName", ""), allow=currently_blocked: self._set_sender_rule(
                        fl, em, dn, allow
                    ),
                )
                row.pack_start(b_tog, False, False, 0)
            scard.pack_start(row, False, False, 0)
        self.devices_box.pack_start(scard, False, False, 0)
        self.devices_box.show_all()

    def _set_sender_rule(self, folder: dict[str, Any], email: str, display_name: str, allowed: bool) -> None:
        updated = json.loads(json.dumps(folder))
        policy = updated.setdefault("senderPolicy", {"mode": "blocklist", "unknownSenderAction": "allow", "rules": []})
        if policy.get("mode") == "all" and not allowed:
            policy["mode"] = "blocklist"
        rules = [r for r in (policy.get("rules") or []) if normalize_email(r.get("email")) != email]
        rules.append({"email": email, "displayName": display_name, "allowed": allowed})
        policy["rules"] = rules
        self._run_bg(lambda: self.client.update_folder(updated), lambda _: self._refresh_async())

    # --- Aba 5: Atividade ---

    def _render_activity(self) -> None:
        _clear_box(self.activity_box)
        hdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        t = Gtk.Label(label="Atividade & Bloqueios", xalign=0)
        t.get_style_context().add_class("page-title")
        hdr.pack_start(t, True, True, 0)
        for key, lbl in [("all", "Histórico"), ("exceeds_4gb", "Acima de 4 GB"), ("sender_blocked", "Bloqueados por remetente")]:
            b = Gtk.Button(label=lbl)
            b.get_style_context().add_class("btn-primary" if self.activity_filter == key else "btn")
            b.connect("clicked", lambda _w, k=key: (setattr(self, "activity_filter", k), self._render_activity()))
            hdr.pack_start(b, False, False, 0)
        self.activity_box.pack_start(hdr, False, False, 0)

        card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
        card.get_style_context().add_class("card")
        if self.activity_filter == "all":
            events = (self.snapshot.get("recentActivity") or [])[:80]
            if not events:
                card.pack_start(Gtk.Label(label="Nenhuma atividade registrada ainda.", xalign=0), False, False, 0)
            for ev in events:
                lvl = ev.get("level", "info")
                badge_cls = {"success": "badge-ok", "warning": "badge-warning", "error": "badge-error"}.get(lvl, "badge-muted")
                row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
                row.get_style_context().add_class("list-row")
                row.pack_start(_make_badge(str(ev.get("kind") or "info"), badge_cls), False, False, 0)
                lbl = Gtk.Label(label=f"[{ev.get('folderName', '')}] {ev.get('message', '')}", xalign=0)
                lbl.set_line_wrap(True)
                row.pack_start(lbl, True, True, 0)
                card.pack_start(row, False, False, 0)
        else:
            blocked = [b for b in (self.snapshot.get("blockedFiles") or []) if b.get("reason") == self.activity_filter]
            if not blocked:
                card.pack_start(Gtk.Label(label="Nenhum arquivo bloqueado nesta categoria.", xalign=0), False, False, 0)
            for bf in blocked:
                row = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
                row.get_style_context().add_class("list-row")
                hl = Gtk.Label(xalign=0)
                hl.set_markup(
                    f"<b>{GLib.markup_escape_text(str(bf.get('relativePath') or ''))}</b>  "
                    f"({format_bytes(bf.get('fileSizeBytes'))})  •  {GLib.markup_escape_text(str(bf.get('folderName') or ''))}"
                )
                row.pack_start(hl, False, False, 0)
                sub = Gtk.Label(label=str(bf.get("detail") or ""), xalign=0)
                sub.get_style_context().add_class("muted")
                row.pack_start(sub, False, False, 0)
                card.pack_start(row, False, False, 0)

        self.activity_box.pack_start(card, False, False, 0)
        self.activity_box.show_all()

    # --- Aba 6: Configurações ---

    def _render_settings(self) -> None:
        _clear_box(self.settings_box)
        st = self.snapshot.get("settings") or {}

        if self._is_ifcloud:
            t = Gtk.Label(label="Configurações do IFCloud", xalign=0)
            t.get_style_context().add_class("page-title")
            sub = Gtk.Label(
                label="Configurações leves focadas em desempenho, jogos e cache local (sem conta Google Drive).",
                xalign=0,
            )
            sub.get_style_context().add_class("page-subtitle")
            self.settings_box.pack_start(t, False, False, 0)
            self.settings_box.pack_start(sub, False, False, 0)

            card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
            card.get_style_context().add_class("card")

            name_entry = Gtk.Entry()
            name_entry.set_text(str(st.get("deviceName") or ""))

            mem_combo = Gtk.ComboBoxText()
            mem_combo.append("ultra_light", "Ultra-leve (mínimo de RAM — recomendado)")
            mem_combo.append("balanced", "Balanceado (equilíbrio RAM/velocidade)")
            mem_combo.append("performance", "Desempenho (máxima velocidade de cache)")
            mem_combo.set_active_id(str(st.get("memoryProfile") or "ultra_light"))

            chk_game = Gtk.CheckButton(label="Modo Jogo (prioridade máxima para emuladores e jogos)")
            chk_game.set_active(bool(st.get("gameMode", False)))

            for lbl_txt, widget in [
                ("Nome deste PC:", name_entry),
                ("Perfil de Memória:", mem_combo),
            ]:
                card.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
                card.pack_start(widget, False, False, 0)
            card.pack_start(chk_game, False, False, 0)

            games_dir = os.environ.get("IFCLOUD_GAMES_ROOT", "")
            data_dir = os.environ.get("DRIVESYNC_DATA_DIR", "")
            info_lbl = Gtk.Label(xalign=0)
            info_lbl.set_markup(
                f"<span size='small'><b>Pasta local de jogos:</b> {GLib.markup_escape_text(games_dir or 'Automática')}\n"
                f"<b>Dados locais:</b> {GLib.markup_escape_text(data_dir or 'Automático')}</span>"
            )
            info_lbl.get_style_context().add_class("muted")
            card.pack_start(info_lbl, False, False, 4)

            btn_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            save_btn = make_icon_button("Salvar", "check", "#ffffff", 14, "btn-primary")
            clear_btn = make_icon_button("Limpar cache de jogos", "trash", self._icon_text, 14, "btn")

            def _save_ifcloud(_b: Any) -> None:
                payload = {
                    "deviceName": name_entry.get_text().strip() or "IFCloud PC",
                    "memoryProfile": mem_combo.get_active_id() or "ultra_light",
                    "gameMode": chk_game.get_active(),
                }
                self._run_bg(
                    lambda: self.client.update_settings(payload),
                    lambda _r: (self._show_notice("Configurações do IFCloud salvas."), self._refresh_async()),
                )

            def _clear_cache(_b: Any) -> None:
                self._run_bg(
                    self.client.clear_stream_cache,
                    lambda _r: self._show_notice("Cache local de streaming limpo com sucesso."),
                )

            save_btn.connect("clicked", _save_ifcloud)
            clear_btn.connect("clicked", _clear_cache)
            btn_row.pack_start(save_btn, False, False, 0)
            btn_row.pack_start(clear_btn, False, False, 0)
            card.pack_start(btn_row, False, False, 4)

            self.settings_box.pack_start(card, False, False, 0)
            self.settings_box.show_all()
            return

        t = Gtk.Label(label="Configurações", xalign=0)
        t.get_style_context().add_class("page-title")
        sub = Gtk.Label(label="Ajuste nome do dispositivo, sincronização em segundo plano, atualizações e desinstalação.", xalign=0)
        sub.get_style_context().add_class("page-subtitle")
        self.settings_box.pack_start(t, False, False, 0)
        self.settings_box.pack_start(sub, False, False, 0)

        card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        card.get_style_context().add_class("card")

        name_entry = Gtk.Entry()
        name_entry.set_text(str(st.get("deviceName") or ""))
        poll_spin = Gtk.SpinButton.new_with_range(5, 3600, 5)
        poll_spin.set_value(float(st.get("pollIntervalSeconds") or 15))

        del_combo = Gtk.ComboBoxText()
        del_combo.append("keep_local", "Preservar no PC quando apagar no Drive (recomendado)")
        del_combo.append("mirror_trash", "Mover para Quarentena local")
        del_combo.set_active_id(str(st.get("defaultOnRemoteDelete") or "keep_local"))

        mem_combo = Gtk.ComboBoxText()
        mem_combo.append("ultra_light", "Ultra-leve (mínimo de RAM — recomendado para hardware modesto)")
        mem_combo.append("balanced", "Balanceado (equilíbrio entre RAM e velocidade)")
        mem_combo.append("performance", "Desempenho (máxima taxa de sincronização)")
        mem_combo.set_active_id(str(st.get("memoryProfile") or "ultra_light"))

        chk_game = Gtk.CheckButton(label="Modo Jogo (pausa sincronizações pesadas enquanto você joga)")
        chk_game.set_active(bool(st.get("gameMode", False)))

        bw_grid = Gtk.Grid()
        bw_grid.set_column_spacing(12)
        bw_grid.set_row_spacing(6)
        up_spin = Gtk.SpinButton.new_with_range(0, 1000000, 128)
        up_spin.set_value(float(st.get("maxUploadKbps") or 0))
        dn_spin = Gtk.SpinButton.new_with_range(0, 1000000, 128)
        dn_spin.set_value(float(st.get("maxDownloadKbps") or 0))
        bw_grid.attach(Gtk.Label(label="Upload máx. (KB/s, 0 = ilimitado):", xalign=0), 0, 0, 1, 1)
        bw_grid.attach(up_spin, 1, 0, 1, 1)
        bw_grid.attach(Gtk.Label(label="Download máx. (KB/s, 0 = ilimitado):", xalign=0), 2, 0, 1, 1)
        bw_grid.attach(dn_spin, 3, 0, 1, 1)

        qh_grid = Gtk.Grid()
        qh_grid.set_column_spacing(12)
        qh_grid.set_row_spacing(6)
        qh_start = Gtk.Entry()
        qh_start.set_placeholder_text("Ex.: 23:00 (vazio = desativado)")
        qh_start.set_text(str(st.get("quietHoursStart") or ""))
        qh_end = Gtk.Entry()
        qh_end.set_placeholder_text("Ex.: 07:00")
        qh_end.set_text(str(st.get("quietHoursEnd") or ""))
        qh_grid.attach(Gtk.Label(label="Horário Silencioso — Início (HH:MM):", xalign=0), 0, 0, 1, 1)
        qh_grid.attach(qh_start, 1, 0, 1, 1)
        qh_grid.attach(Gtk.Label(label="Fim (HH:MM):", xalign=0), 2, 0, 1, 1)
        qh_grid.attach(qh_end, 3, 0, 1, 1)

        chk_tray = Gtk.CheckButton(label="Minimizar para a bandeja ao fechar (fecha a janela e mantém ~29 MiB na bandeja)")
        chk_tray.set_active(bool(st.get("minimizeToTray", True)))
        chk_boot = Gtk.CheckButton(label="Iniciar automaticamente com o sistema (modo bandeja ultra-leve)")
        chk_boot.set_active(bool(st.get("startOnBoot", False)))
        chk_waybar = Gtk.CheckButton(label="Atualizar ponte Waybar (nuvem-status.json)")
        chk_waybar.set_active(bool(st.get("enableWaybarBridge", True)))

        for lbl_txt, widget in [
            ("Nome deste dispositivo:", name_entry),
            ("Intervalo de checagem no Drive (segundos):", poll_spin),
            ("Política padrão de exclusão remota:", del_combo),
            ("Perfil de Memória do daemon:", mem_combo),
            ("Limitador de Banda:", bw_grid),
            ("Horário Silencioso (Quiet Hours):", qh_grid),
        ]:
            card.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
            card.pack_start(widget, False, False, 0)

        card.pack_start(chk_game, False, False, 0)
        card.pack_start(chk_tray, False, False, 0)
        card.pack_start(chk_boot, False, False, 0)
        card.pack_start(chk_waybar, False, False, 0)
        lim_lbl = Gtk.Label(xalign=0)
        lim_lbl.set_markup(f"<b>Trava rígida de upload:</b> {format_bytes(st.get('maxUploadBytes') or 4294967296)}")
        card.pack_start(lim_lbl, False, False, 2)

        def _save_settings(_b: Gtk.Button) -> None:
            new_st = dict(st)
            new_st["deviceName"] = name_entry.get_text().strip() or st.get("deviceName", "Linux")
            new_st["pollIntervalSeconds"] = int(poll_spin.get_value())
            new_st["defaultOnRemoteDelete"] = del_combo.get_active_id() or "keep_local"
            mem_prof = mem_combo.get_active_id() or "ultra_light"
            new_st["memoryProfile"] = mem_prof
            new_st["gameMode"] = chk_game.get_active()
            new_st["maxUploadKbps"] = int(up_spin.get_value())
            new_st["maxDownloadKbps"] = int(dn_spin.get_value())
            new_st["quietHoursStart"] = qh_start.get_text().strip()
            new_st["quietHoursEnd"] = qh_end.get_text().strip()
            new_st["minimizeToTray"] = chk_tray.get_active()
            new_st["startOnBoot"] = chk_boot.get_active()
            new_st["enableWaybarBridge"] = chk_waybar.get_active()
            _apply_autostart_linux(bool(new_st["startOnBoot"]))

            def _apply_all() -> dict[str, Any]:
                saved = self.client.update_settings(new_st)
                try:
                    self.client.set_memory_profile(mem_prof)
                except Exception:
                    pass
                return saved

            self._run_bg(
                _apply_all,
                lambda _: (self._show_notice("Configurações salvas e aplicadas!"), self._refresh_async()),
            )

        save_btn = make_icon_button("Salvar configurações", "check", "#ffffff", 15, "btn-primary")
        save_btn.set_halign(Gtk.Align.START)
        save_btn.connect("clicked", _save_settings)
        card.pack_start(save_btn, False, False, 0)
        self.settings_box.pack_start(card, False, False, 0)

        ucard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
        ucard.get_style_context().add_class("card")
        ut = Gtk.Label(label=f"Atualização do Aplicativo & Compartilhamento (v{self.app_version})", xalign=0)
        ut.get_style_context().add_class("card-title")
        ucard.pack_start(ut, False, False, 0)
        urow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        b_chk = make_icon_button("Verificar atualizações", "refresh", self._icon_text, 14, "btn")
        b_chk.connect("clicked", lambda _b: self._check_updates_async(manual=True))
        urow.pack_start(b_chk, False, False, 0)
        b_share = make_icon_button("Copiar link de download", "copy", self._icon_text, 14, "btn")
        b_share.connect("clicked", lambda _b: self._copy_clipboard(DOWNLOAD_SITE_URL))
        urow.pack_start(b_share, False, False, 0)
        b_rel = make_icon_button("GitHub Releases", "cloud-download", self._icon_text, 14, "btn")
        b_rel.connect("clicked", lambda _b: _open_url_safe(RELEASES_PAGE_URL))
        urow.pack_start(b_rel, False, False, 0)
        ucard.pack_start(urow, False, False, 0)
        self.settings_box.pack_start(ucard, False, False, 0)

        xcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
        xcard.get_style_context().add_class("card")
        xt = Gtk.Label(label="Desinstalar DriveSync", xalign=0)
        xt.get_style_context().add_class("card-title")
        xcard.pack_start(xt, False, False, 0)
        xsub = Gtk.Label(label="Suas pastas sincronizadas no computador e no Google Drive permanecem intactas.", xalign=0)
        xsub.get_style_context().add_class("muted")
        xcard.pack_start(xsub, False, False, 0)
        b_un = make_icon_button("Desinstalar aplicativo", "trash", "#f87171", 14, "btn-danger")
        b_un.set_halign(Gtk.Align.START)
        b_un.connect("clicked", lambda _b: self._confirm_uninstall())
        xcard.pack_start(b_un, False, False, 0)
        self.settings_box.pack_start(xcard, False, False, 0)
        self.settings_box.show_all()

    # --- Modais ---

    def _open_google_dialog(self) -> None:
        acc = self.snapshot.get("account") or {}
        dlg = Gtk.Dialog(title="Conta Google Drive", transient_for=self, modal=True)
        dlg.set_default_size(460, 240)
        dlg.add_button("Fechar", Gtk.ResponseType.CLOSE)
        box = dlg.get_content_area()
        box.set_spacing(10)
        box.set_margin_start(18)
        box.set_margin_end(18)
        box.set_margin_top(14)

        status_txt = f"Conectado como {acc.get('email')}" if acc.get("connected") else "Nenhuma conta conectada."
        box.pack_start(Gtk.Label(label=status_txt, xalign=0), False, False, 0)

        b_oauth = make_icon_button("Entrar com Google pelo navegador", "cloud", "#ffffff", 15, "btn-primary")
        b_oauth.connect(
            "clicked",
            lambda _w: self._run_bg(
                self.client.start_oauth,
                lambda res: (
                    _open_url_safe(str(res.get("authUrl") or "")),
                    self._show_notice("Conclua o login no navegador..."),
                ),
            ),
        )
        box.pack_start(b_oauth, False, False, 0)

        b_rc = make_icon_button("Importar conta do rclone (gdrive:)", "refresh", self._icon_text, 14, "btn")
        b_rc.connect(
            "clicked",
            lambda _w: self._run_bg(
                lambda: self.client.import_rclone("gdrive"),
                lambda _: (self._show_notice("Conta importada do rclone!"), self._refresh_async(), dlg.destroy()),
            ),
        )
        box.pack_start(b_rc, False, False, 0)

        b_json = make_icon_button("Carregar credentials.json (OAuth próprio)", "files", self._icon_text, 14, "btn")

        def _load_json(_w: Gtk.Button) -> None:
            fd = Gtk.FileChooserDialog(title="Escolher credentials.json", transient_for=dlg, action=Gtk.FileChooserAction.OPEN)
            fd.set_modal(True)
            fd.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Abrir", Gtk.ResponseType.OK)
            if fd.run() == Gtk.ResponseType.OK:
                fn = fd.get_filename()
                if fn:
                    raw = Path(fn).read_bytes()
                    self._run_bg(
                        lambda: self.client.upload_google_json(raw),
                        lambda _: (self._show_notice("Credenciais OAuth salvas!"), self._refresh_async()),
                    )
            fd.destroy()

        b_json.connect("clicked", _load_json)
        box.pack_start(b_json, False, False, 0)

        if acc.get("connected"):
            b_disc = make_icon_button("Desconectar conta Google", "trash", "#f87171", 14, "btn-danger")
            b_disc.connect(
                "clicked",
                lambda _w: self._run_bg(
                    self.client.disconnect_google,
                    lambda _: (self._show_notice("Conta desconectada."), self._refresh_async(), dlg.destroy()),
                ),
            )
            box.pack_start(b_disc, False, False, 0)

        dlg.show_all()
        dlg.run()
        dlg.destroy()

    def _open_connect_folder_wizard(self) -> None:
        dlg = Gtk.Dialog(title="Conectar Nova Pasta", transient_for=self, modal=True)
        dlg.set_default_size(580, 495)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Conectar", Gtk.ResponseType.OK)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(18)
        box.set_margin_end(18)
        box.set_margin_top(14)

        name_entry = Gtk.Entry()
        name_entry.set_placeholder_text("Ex.: Documentos ou Projeto Equipe")

        local_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
        local_entry = Gtk.Entry()
        local_entry.set_placeholder_text("/home/usuario/MinhaPasta")
        local_row.pack_start(local_entry, True, True, 0)
        b_pick = make_icon_button("Escolher...", "folder-open", self._icon_text, 14, "btn")
        b_pick.connect("clicked", lambda _w: self._fill_folder_entry(local_entry, name_entry))
        local_row.pack_start(b_pick, False, False, 0)

        code_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
        code_entry = Gtk.Entry()
        code_entry.set_placeholder_text("Código DS1..., DS-XXXX-XXXX ou link do Drive")
        code_row.pack_start(code_entry, True, True, 0)

        remote_id_entry = Gtk.Entry()
        remote_id_entry.set_placeholder_text("ID da pasta remota (ou resolva pelo código/criar nova)")
        remote_name_entry = Gtk.Entry()
        remote_name_entry.set_placeholder_text("Nome da pasta no Drive")

        def _resolve(_w: Gtk.Button) -> None:
            raw = code_entry.get_text().strip()
            if not raw:
                return
            self._run_bg(
                lambda: self.client.resolve_code(raw),
                lambda res: (
                    remote_id_entry.set_text(str(res.get("remoteFolderId") or "")),
                    remote_name_entry.set_text(str(res.get("remoteFolderName") or "")),
                    name_entry.set_text(name_entry.get_text() or str(res.get("remoteFolderName") or "")),
                    self._show_notice(f"Pasta resolvida: {res.get('remoteFolderName')}"),
                ),
            )

        b_res = Gtk.Button(label="Resolver código")
        b_res.get_style_context().add_class("btn")
        b_res.connect("clicked", _resolve)
        code_row.pack_start(b_res, False, False, 0)

        def _create_remote(_w: Gtk.Button) -> None:
            nm = remote_name_entry.get_text().strip() or name_entry.get_text().strip()
            if not nm:
                self._show_notice("Informe um nome para criar a pasta no Google Drive.", is_error=True)
                return
            self._run_bg(
                lambda: self.client.create_drive_folder(nm, "root"),
                lambda res: (
                    remote_id_entry.set_text(str(res.get("id") or "")),
                    remote_name_entry.set_text(str(res.get("name") or nm)),
                    self._show_notice(f"Pasta '{res.get('name')}' criada no Drive!"),
                ),
            )

        b_new_rem = make_icon_button("Criar pasta nova na raiz do Drive", "plus", self._icon_text, 14, "btn")
        b_new_rem.connect("clicked", _create_remote)

        kind_combo = Gtk.ComboBoxText()
        kind_combo.append("personal", "Pessoal (seus dispositivos)")
        kind_combo.append("master", "Drive Master (compartilhado com filtro de remetentes)")
        kind_combo.set_active_id("personal")

        dir_combo = Gtk.ComboBoxText()
        dir_combo.append("bidirectional", "Bidirecional (envia e recebe)")
        dir_combo.append("receive_only", "Somente receber")
        dir_combo.set_active_id("bidirectional")

        large_chk = Gtk.CheckButton(
            label="Modo Biblioteca Grande (permitir arquivos de até 32 GB e .iso/.chd/.7z)"
        )
        large_chk.set_active(False)

        for lbl_txt, widget in [
            ("Nome da conexão:", name_entry),
            ("Pasta local no computador:", local_row),
            ("Entrar por código DS1 / link (opcional):", code_row),
            ("Nome da pasta no Google Drive:", remote_name_entry),
            ("ID da pasta no Google Drive:", remote_id_entry),
        ]:
            box.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
            box.pack_start(widget, False, False, 0)
        box.pack_start(b_new_rem, False, False, 0)
        box.pack_start(Gtk.Label(label="Tipo:", xalign=0), False, False, 0)
        box.pack_start(kind_combo, False, False, 0)
        box.pack_start(Gtk.Label(label="Direção:", xalign=0), False, False, 0)
        box.pack_start(dir_combo, False, False, 0)
        box.pack_start(large_chk, False, False, 4)

        dlg.show_all()
        if dlg.run() == Gtk.ResponseType.OK:
            st = self.snapshot.get("settings") or {}
            allow_large = bool(large_chk.get_active())
            payload: dict[str, Any] = {
                "name": name_entry.get_text().strip() or Path(local_entry.get_text().strip()).name,
                "localPath": local_entry.get_text().strip(),
                "remoteFolderId": remote_id_entry.get_text().strip(),
                "remoteFolderName": remote_name_entry.get_text().strip() or name_entry.get_text().strip(),
                "kind": kind_combo.get_active_id() or "personal",
                "direction": dir_combo.get_active_id() or "bidirectional",
                "onRemoteDelete": st.get("defaultOnRemoteDelete") or "keep_local",
                "onLocalDelete": "ignore",
                "senderPolicy": {"mode": "all", "unknownSenderAction": "allow", "rules": []},
                "allowLargeFiles": allow_large,
            }
            if allow_large:
                payload["maxFileBytes"] = LARGE_LIBRARY_MAX_BYTES
            self._run_bg(
                lambda: self.client.create_folder(payload),
                lambda _: (self._show_notice("Pasta conectada!"), self._refresh_async()),
            )
        dlg.destroy()

    def _fill_folder_entry(self, entry: Gtk.Entry, name_entry: Gtk.Entry) -> None:
        p = self._pick_folder("Escolher pasta local")
        if p:
            entry.set_text(p)
            if not name_entry.get_text().strip():
                name_entry.set_text(Path(p).name)

    def _open_file_browser(self, folder: dict[str, Any]) -> None:
        fid = folder["id"]
        subpath = [""]

        dlg = Gtk.Dialog(title=f"Arquivos — {folder.get('name')}", transient_for=self, modal=True)
        dlg.set_default_size(680, 480)
        dlg.add_button("Fechar", Gtk.ResponseType.CLOSE)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(16)
        box.set_margin_end(16)
        box.set_margin_top(12)

        bar = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
        path_lbl = Gtk.Label(label="/", xalign=0)
        bar.pack_start(path_lbl, True, True, 0)

        b_up = make_icon_button("Subir", "arrow-up", self._icon_text, 14, "btn")
        b_add_f = make_icon_button("Arquivos", "plus", self._icon_text, 14, "btn")
        b_add_d = make_icon_button("Pasta", "folder-open", self._icon_text, 14, "btn")
        b_mkdir = make_icon_button("Subpasta", "plus", self._icon_text, 14, "btn")
        for b in (b_up, b_add_f, b_add_d, b_mkdir):
            bar.pack_start(b, False, False, 0)
        box.pack_start(bar, False, False, 0)

        sc = Gtk.ScrolledWindow()
        items_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        sc.add(items_box)
        box.pack_start(sc, True, True, 0)

        def _load() -> None:
            cur = subpath[0]
            path_lbl.set_text("/" + cur if cur else "/")

            def _render(res: dict[str, Any]) -> None:
                _clear_box(items_box)
                for it in res.get("items") or []:
                    is_dir = bool(it.get("isDir"))
                    size_s = "" if is_dir else f"  ({format_bytes(it.get('sizeBytes'))})"
                    status_s = f"  [{it.get('syncStatus')}]" if it.get("syncStatus") else ""
                    btn = Gtk.Button()
                    btn.get_style_context().add_class("btn")
                    r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                    r.pack_start(make_icon("folder-open" if is_dir else "files", 15, self._icon_primary if is_dir else self._icon_muted), False, False, 0)
                    r.pack_start(Gtk.Label(label=f"{it.get('name')}{size_s}{status_s}", xalign=0), True, True, 0)
                    btn.add(r)
                    if is_dir:
                        btn.connect("clicked", lambda _w, rp=it.get("relativePath", ""): (subpath.__setitem__(0, rp), _load()))
                    else:
                        full = str(Path(folder.get("localPath", "")) / str(it.get("relativePath", "")))
                        btn.connect("clicked", lambda _w, fp=full: _open_path_in_fm(fp))
                    items_box.pack_start(btn, False, False, 0)
                items_box.show_all()

            self._run_bg(lambda: self.client.list_folder_contents(fid, cur), _render)

        b_up.connect("clicked", lambda _w: (subpath.__setitem__(0, str(Path(subpath[0]).parent) if "/" in subpath[0] else ""), _load()))
        b_add_f.connect(
            "clicked",
            lambda _w: (
                (ps := self._pick_paths(folders=False))
                and self._run_bg(lambda: self.client.import_local_paths(fid, subpath[0], ps), lambda _: _load())
            ),
        )
        b_add_d.connect(
            "clicked",
            lambda _w: (
                (ps := self._pick_paths(folders=True))
                and self._run_bg(lambda: self.client.import_local_paths(fid, subpath[0], ps), lambda _: _load())
            ),
        )
        b_mkdir.connect(
            "clicked",
            lambda _w: (
                (nm := self._prompt_text("Nova Subpasta", "Nome da subpasta:"))
                and self._run_bg(lambda: self.client.create_subfolder(fid, subpath[0], nm), lambda _: _load())
            ),
        )

        dlg.show_all()
        _load()
        dlg.run()
        dlg.destroy()

    def _open_share_dialog(self, folder: dict[str, Any]) -> None:
        fid = folder["id"]
        dlg = Gtk.Dialog(title=f"Compartilhar — {folder.get('name')}", transient_for=self, modal=True)
        dlg.set_default_size(520, 320)
        dlg.add_button("Fechar", Gtk.ResponseType.CLOSE)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(18)
        box.set_margin_end(18)
        box.set_margin_top(14)

        code_lbl = Gtk.Label(label="Gerando código de convite...", xalign=0)
        code_lbl.set_selectable(True)
        code_lbl.set_line_wrap(True)
        box.pack_start(code_lbl, False, False, 0)

        copy_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        invite_holder: dict[str, Any] = {}
        b_cp_full = make_icon_button("Copiar Código DS1", "copy", "#ffffff", 14, "btn-primary")
        b_cp_full.connect("clicked", lambda _w: self._copy_clipboard(str(invite_holder.get("fullCode") or "")))
        b_cp_short = make_icon_button("Copiar Código Curto", "copy", self._icon_text, 14, "btn")
        b_cp_short.connect("clicked", lambda _w: self._copy_clipboard(str(invite_holder.get("shortCode") or "")))
        copy_row.pack_start(b_cp_full, False, False, 0)
        copy_row.pack_start(b_cp_short, False, False, 0)
        box.pack_start(copy_row, False, False, 0)

        box.pack_start(Gtk.Label(label="Convidar pessoa por e-mail no Google Drive:", xalign=0), False, False, 6)
        email_entry = Gtk.Entry()
        email_entry.set_placeholder_text("pessoa@gmail.com")
        role_combo = Gtk.ComboBoxText()
        role_combo.append("writer", "Editor (pode enviar e receber)")
        role_combo.append("reader", "Leitor (somente baixar)")
        role_combo.set_active_id("writer")
        box.pack_start(email_entry, False, False, 0)
        box.pack_start(role_combo, False, False, 0)

        b_inv = make_icon_button("Compartilhar pasta com este e-mail", "share", "#ffffff", 14, "btn-primary")
        b_inv.connect(
            "clicked",
            lambda _w: self._run_bg(
                lambda: self.client.share_folder(fid, "user", role_combo.get_active_id() or "writer", email_entry.get_text().strip()),
                lambda _: self._show_notice("Permissão concedida no Google Drive!"),
            ),
        )
        box.pack_start(b_inv, False, False, 0)

        def _on_inv(inv: dict[str, Any]) -> None:
            invite_holder.update(inv or {})
            code_lbl.set_text(
                f"Código curto: {inv.get('shortCode')}\nCódigo completo: {inv.get('fullCode')}\nLink: {inv.get('driveUrl')}"
            )

        self._run_bg(lambda: self.client.generate_invite(fid), _on_inv)
        dlg.show_all()
        dlg.run()
        dlg.destroy()

    def _open_folder_settings(self, folder: dict[str, Any]) -> None:
        dlg = Gtk.Dialog(title=f"Opções — {folder.get('name')}", transient_for=self, modal=True)
        dlg.set_default_size(520, 425)
        dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Salvar", Gtk.ResponseType.OK)
        box = dlg.get_content_area()
        box.set_spacing(8)
        box.set_margin_start(18)
        box.set_margin_end(18)
        box.set_margin_top(14)

        name_entry = Gtk.Entry()
        name_entry.set_text(str(folder.get("name") or ""))

        dir_combo = Gtk.ComboBoxText()
        dir_combo.append("bidirectional", "Bidirecional")
        dir_combo.append("receive_only", "Somente receber")
        dir_combo.set_active_id(str(folder.get("direction") or "bidirectional"))

        rdel_combo = Gtk.ComboBoxText()
        rdel_combo.append("keep_local", "Preservar no PC (keep_local)")
        rdel_combo.append("mirror_trash", "Mover para Quarentena local")
        rdel_combo.set_active_id(str(folder.get("onRemoteDelete") or "keep_local"))

        ldel_combo = Gtk.ComboBoxText()
        ldel_combo.append("ignore", "Não apagar no Drive")
        ldel_combo.append("trash_remote", "Mover para lixeira do Drive")
        ldel_combo.set_active_id(str(folder.get("onLocalDelete") or "ignore"))

        sp = folder.get("senderPolicy") or {}
        sp_combo = Gtk.ComboBoxText()
        sp_combo.append("all", "Receber de todos")
        sp_combo.append("blocklist", "Bloquear apenas remetentes escolhidos")
        sp_combo.append("allowlist", "Somente remetentes aprovados")
        sp_combo.set_active_id(str(sp.get("mode") or "all"))

        large_chk = Gtk.CheckButton(
            label="Modo Biblioteca Grande (permitir arquivos de até 32 GB e .iso/.chd/.7z)"
        )
        large_chk.set_active(bool(folder.get("allowLargeFiles", False)))

        for lbl_txt, widget in [
            ("Nome:", name_entry),
            ("Direção:", dir_combo),
            ("Se apagar no Google Drive:", rdel_combo),
            ("Se apagar neste computador:", ldel_combo),
            ("Filtro de remetentes:", sp_combo),
        ]:
            box.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
            box.pack_start(widget, False, False, 0)
        box.pack_start(large_chk, False, False, 4)

        dlg.show_all()
        if dlg.run() == Gtk.ResponseType.OK:
            updated = json.loads(json.dumps(folder))
            updated["name"] = name_entry.get_text().strip() or folder.get("name")
            updated["direction"] = dir_combo.get_active_id() or "bidirectional"
            updated["onRemoteDelete"] = rdel_combo.get_active_id() or "keep_local"
            updated["onLocalDelete"] = ldel_combo.get_active_id() or "ignore"
            updated.setdefault("senderPolicy", {})["mode"] = sp_combo.get_active_id() or "all"
            allow_large = bool(large_chk.get_active())
            updated["allowLargeFiles"] = allow_large
            if allow_large:
                updated["maxFileBytes"] = LARGE_LIBRARY_MAX_BYTES
            else:
                updated.pop("maxFileBytes", None)
            self._run_bg(
                lambda: self.client.update_folder(updated),
                lambda _: (self._show_notice("Opções salvas!"), self._refresh_async()),
            )
        dlg.destroy()

    # --- Atualizações e Desinstalação ---

    def _check_updates_async(self, manual: bool = False) -> None:
        def _fetch() -> dict[str, Any]:
            req = urllib.request.Request(
                RELEASES_API_URL,
                headers={"Accept": "application/vnd.github+json", "User-Agent": f"DriveSync-Native/{self.app_version}"},
            )
            with urllib.request.urlopen(req, timeout=10.0) as resp:
                return json.loads(resp.read().decode("utf-8", errors="replace"))

        def _on_ok(payload: dict[str, Any]) -> None:
            latest = str(payload.get("tag_name") or "").lstrip("vV")
            has_upd = _semver_tuple(latest) > _semver_tuple(self.app_version)
            self.update_info = {"latest": latest, "hasUpdate": has_upd, "url": payload.get("html_url") or RELEASES_PAGE_URL}
            if has_upd:
                self.update_banner_lbl.set_markup(
                    f"<b>Nova atualização disponível: v{GLib.markup_escape_text(latest)}</b>  (versão instalada: v{GLib.markup_escape_text(self.app_version)})"
                )
                self.update_banner.set_visible(True)
                self.update_banner.show_all()
            elif manual:
                self._show_notice(f"Você já está na versão mais recente (v{self.app_version}).")

        self._run_bg(_fetch, _on_ok, (lambda m: self._show_notice(m, True)) if manual else (lambda _m: None))

    def _install_update(self) -> None:
        repo = Path.home() / "Projetos/DriveSync/packaging/scripts/install-local-linux.sh"
        if repo.is_file():
            subprocess.Popen(["bash", str(repo)], start_new_session=True)
            self._show_notice("Atualização local iniciada em segundo plano.")
            return
        _open_url_safe(str((self.update_info or {}).get("url") or RELEASES_PAGE_URL))

    def _confirm_uninstall(self) -> None:
        dlg = Gtk.MessageDialog(
            transient_for=self,
            modal=True,
            message_type=Gtk.MessageType.WARNING,
            buttons=Gtk.ButtonsType.NONE,
            text="Desinstalar o DriveSync?",
        )
        dlg.format_secondary_text("Suas pastas sincronizadas permanecem intactas.")
        dlg.add_button("Cancelar", Gtk.ResponseType.CANCEL)
        dlg.add_button("Desinstalar (manter config)", 1)
        dlg.add_button("Desinstalar e apagar config", 2)
        resp = dlg.run()
        dlg.destroy()
        if resp in (1, 2):
            un_bin = Path.home() / ".local/bin/drivesync-uninstall"
            args = [str(un_bin)] + (["--purge"] if resp == 2 else [])
            if un_bin.is_file():
                subprocess.Popen(args, start_new_session=True)
            stop_background_daemon()
            self.get_application().quit()

    def _on_delete_event(self, _widget: Gtk.Widget, _event: Gdk.Event) -> bool:
        self._ws_stop.set()
        st = self.snapshot.get("settings") or {}
        if not bool(st.get("minimizeToTray", True)):
            stop_background_daemon()
        return False


class DriveSyncApp(Gtk.Application):
    def __init__(self) -> None:
        super().__init__(application_id="com.drivesync.native", flags=Gio.ApplicationFlags.FLAGS_NONE)
        self._win: DriveSyncWindow | None = None

    def do_activate(self) -> None:
        if self._win is not None:
            self._win.present()
            return

        gtk_settings = Gtk.Settings.get_default()
        prefer_dark = bool(gtk_settings.get_property("gtk-application-prefer-dark-theme")) if gtk_settings else True
        theme_name = str(gtk_settings.get_property("gtk-theme-name") or "").lower() if gtk_settings else ""
        is_dark = prefer_dark or ("dark" in theme_name)

        css = Gtk.CssProvider()
        css.load_from_data(_build_css(is_dark))
        Gtk.StyleContext.add_provider_for_screen(
            Gdk.Screen.get_default(), css, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION
        )

        st = ensure_daemon_running()
        client = DaemonClient(int(st["port"]), str(st.get("token") or ""))
        self._win = DriveSyncWindow(self, client, css, is_dark)
        self._win.show_all()


def main() -> int:
    app = DriveSyncApp()
    return app.run(sys.argv)


if __name__ == "__main__":
    raise SystemExit(main())
