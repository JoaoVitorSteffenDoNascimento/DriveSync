"""Painéis estendidos da UI nativa GTK3 do DriveSync:
- Streaming de Rede & Jogos (HTTP Byte-Range, WebDAV, Cache LRU, Emuladores, QR Code)
- Gamer Live, Perfis de Jogadores com Saves Isolados, Snapshots, Kit Pendrive Portátil e Catálogo Livre
- Ferramentas (Busca, Duplicados MD5, Espaço, Quarentena, Cofre AES-256, Integridade/.drivesyncignore, Tags, Diagnóstico & Backup)
- Serviços Externos Multi-Nuvem, Rclone, Interfaces LAN/Tailscale e Webhooks
- Paleta de Comandos (Ctrl+K)
"""

from __future__ import annotations

import json
import re
import shutil
import subprocess
import threading
import urllib.parse
import urllib.request
import webbrowser
from pathlib import Path
from typing import Any, Callable

import gi

gi.require_version("Gdk", "3.0")
gi.require_version("GdkPixbuf", "2.0")
gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, GdkPixbuf, Gio, GLib, Gtk, Pango

from daemon_client import format_bytes
from icons import make_icon, make_icon_button, make_svg_image, svg_to_pixbuf

LARGE_LIBRARY_MAX_BYTES = 32 * 1024 * 1024 * 1024

PLAYER_AVATAR_COLORS: list[tuple[str, str]] = [
    ("#3b82f6", "Azul"),
    ("#10b981", "Verde Esmeralda"),
    ("#8b5cf6", "Roxo"),
    ("#f59e0b", "Âmbar"),
    ("#ec4899", "Rosa"),
    ("#06b6d4", "Ciano"),
    ("#ef4444", "Vermelho"),
]


def _open_external_url(url: str) -> bool:
    """Abre um link oficial externo no navegador padrão do sistema."""
    clean = (url or "").strip()
    if not (clean.startswith("https://") or clean.startswith("http://")):
        return False
    try:
        Gio.AppInfo.launch_default_for_uri(clean, None)
        return True
    except Exception:
        try:
            return bool(webbrowser.open(clean))
        except Exception:
            return False


def _sanitize_hex_color(raw: str | None, default: str = "#3b82f6") -> str:
    val = (raw or "").strip()
    return val if re.fullmatch(r"#[0-9a-fA-F]{6}", val) else default


def _render_avatar_dot_pixbuf(color_hex: str | None, size: int = 12) -> Any:
    """Renderiza um círculo SVG colorido leve em GdkPixbuf para perfis de jogadores."""
    col = _sanitize_hex_color(color_hex)
    svg = (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{size}" height="{size}" viewBox="0 0 16 16">'
        f'<circle cx="8" cy="8" r="6.5" fill="{col}"/>'
        "</svg>"
    )
    return svg_to_pixbuf(svg, size=size)


def _make_avatar_dot(color_hex: str | None, size: int = 12) -> Gtk.Image:
    """Cria um indicador circular colorido leve para perfis de jogadores."""
    pb = _render_avatar_dot_pixbuf(color_hex, size=size)
    img = Gtk.Image.new_from_pixbuf(pb) if pb is not None else make_icon("users", size, _sanitize_hex_color(color_hex))
    img.set_valign(Gtk.Align.CENTER)
    return img


def _pick_folder_dialog(parent: Gtk.Window, title: str) -> str | None:
    dlg = Gtk.FileChooserDialog(
        title=title,
        transient_for=parent,
        action=Gtk.FileChooserAction.SELECT_FOLDER,
    )
    dlg.set_modal(True)
    dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Selecionar", Gtk.ResponseType.OK)
    resp = dlg.run()
    chosen = dlg.get_filename() if resp == Gtk.ResponseType.OK else None
    dlg.destroy()
    return chosen


def _clear_box(box: Gtk.Box) -> None:
    for child in list(box.get_children()):
        box.remove(child)
        child.destroy()


def _make_badge(text: str, style: str = "badge-muted") -> Gtk.Label:
    lbl = Gtk.Label(label=text)
    lbl.get_style_context().add_class(style)
    return lbl


def _open_path_in_fm(target: str) -> None:
    if not target:
        return
    p = Path(target)
    path_to_open = str(p.parent) if p.is_file() else str(p)
    for fm in ("dolphin", "thunar", "nautilus", "nemo", "pcmanfm", "pcmanfm-qt", "caja", "xdg-open"):
        if shutil.which(fm):
            subprocess.Popen([fm, path_to_open], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            return


def _format_uptime(seconds: int | float | None) -> str:
    sec = max(0, int(seconds or 0))
    days, rem = divmod(sec, 86400)
    hours, rem = divmod(rem, 3600)
    mins, secs = divmod(rem, 60)
    if days > 0:
        return f"{days}d {hours}h {mins}m"
    if hours > 0:
        return f"{hours}h {mins}m {secs}s"
    if mins > 0:
        return f"{mins}m {secs}s"
    return f"{secs}s"


def _make_copy_row(win: Any, label_text: str, value_text: str, icon_name: str = "terminal") -> Gtk.Box:
    row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    row.get_style_context().add_class("list-row")
    row.pack_start(make_icon(icon_name, 15, win._icon_muted), False, False, 0)

    col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
    lbl = Gtk.Label(label=label_text, xalign=0)
    lbl.get_style_context().add_class("muted")
    val = Gtk.Label(label=value_text, xalign=0)
    val.set_selectable(True)
    val.set_line_wrap(True)
    val.set_line_wrap_mode(Pango.WrapMode.CHAR)
    val.get_style_context().add_class("mono-code")
    col.pack_start(lbl, False, False, 0)
    col.pack_start(val, False, False, 0)
    row.pack_start(col, True, True, 0)

    btn = make_icon_button("Copiar", "copy", win._icon_text, 13, "btn")
    btn.set_valign(Gtk.Align.CENTER)
    btn.connect("clicked", lambda _w, v=value_text: win._copy_clipboard(v))
    row.pack_start(btn, False, False, 0)
    return row


def _make_metric_tile(title: str, value: str, subtitle: str = "") -> Gtk.Box:
    tile = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
    tile.get_style_context().add_class("metric-box")
    t_lbl = Gtk.Label(label=title, xalign=0)
    t_lbl.get_style_context().add_class("muted")
    v_lbl = Gtk.Label(label=value, xalign=0)
    v_lbl.get_style_context().add_class("metric-value")
    tile.pack_start(t_lbl, False, False, 0)
    tile.pack_start(v_lbl, False, False, 0)
    if subtitle:
        s_lbl = Gtk.Label(label=subtitle, xalign=0)
        s_lbl.get_style_context().add_class("muted")
        s_lbl.set_ellipsize(Pango.EllipsizeMode.END)
        tile.pack_start(s_lbl, False, False, 0)
    return tile


def _pick_file_dialog(parent: Gtk.Window, title: str, save: bool = False, default_name: str = "") -> str | None:
    action = Gtk.FileChooserAction.SAVE if save else Gtk.FileChooserAction.OPEN
    dlg = Gtk.FileChooserDialog(title=title, transient_for=parent, action=action)
    dlg.set_modal(True)
    dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Salvar" if save else "Selecionar", Gtk.ResponseType.OK)
    if save:
        dlg.set_do_overwrite_confirmation(True)
        if default_name:
            dlg.set_current_name(default_name)
    resp = dlg.run()
    chosen = dlg.get_filename() if resp == Gtk.ResponseType.OK else None
    dlg.destroy()
    return chosen


def _confirm_action(parent: Gtk.Window, title: str, secondary: str) -> bool:
    dlg = Gtk.MessageDialog(
        transient_for=parent,
        modal=True,
        message_type=Gtk.MessageType.WARNING,
        buttons=Gtk.ButtonsType.YES_NO,
        text=title,
    )
    dlg.format_secondary_text(secondary)
    resp = dlg.run()
    dlg.destroy()
    return resp == Gtk.ResponseType.YES


# ============================================================================
# 1A. ABA JOGOS — BIBLIOTECA ESTILO NETFLIX / EPIC GAMES (1 CLIQUE NA CAPA)
# ============================================================================

GAMES_SUBTABS: list[tuple[str, str, str]] = [
    ("library", "Biblioteca", "gamepad"),
    ("gamer", "Perfis, Saves & Pendrive", "users"),
]

_PLATFORM_POSTER_PALETTE: list[tuple[str, tuple[str, str, str]]] = [
    ("pc", ("#0F172A", "#0284C7", "PC")),
    ("doom", ("#450A0A", "#DC2626", "DOOM")),
    ("switch", ("#4C0519", "#E11D48", "SWITCH")),
    ("3ds", ("#1E1B4B", "#6366F1", "3DS")),
    ("nds", ("#0C4A6E", "#0EA5E9", "NDS")),
    ("game boy", ("#1E1B4B", "#818CF8", "GBA")),
    ("playstation 3", ("#0F172A", "#3B82F6", "PS3")),
    ("playstation 2", ("#172554", "#2563EB", "PS2")),
    ("playstation 1", ("#1E293B", "#60A5FA", "PS1")),
    ("psp", ("#111827", "#64748B", "PSP")),
    ("gamecube", ("#2E1065", "#9333EA", "GC/WII")),
]


_COVER_CACHE_DIR = Path.home() / ".cache" / "drivesync" / "game-covers"
_COVER_INFLIGHT: set[str] = set()
_COVER_FAILED: set[str] = set()
_POSTER_W = 160
_POSTER_H = 236

_KNOWN_OPEN_COVER_URLS: dict[str, list[str]] = {
    "freedoom phase 1": [
        "https://raw.githubusercontent.com/freedoom/freedoom/master/graphics/titlepic/titlepic.png",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2280/library_600x900.jpg",
    ],
    "freedoom phase 2": [
        "https://raw.githubusercontent.com/freedoom/freedoom/master/graphics/titlepic/freedm_titlepic.png",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2300/library_600x900.jpg",
    ],
    "freedoom": [
        "https://raw.githubusercontent.com/freedoom/freedoom/master/graphics/titlepic/titlepic.png",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2280/library_600x900.jpg",
    ],
    "openlara": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/2478970/library_600x900.jpg",
    ],
    "cpymo": [
        "https://raw.githubusercontent.com/Strrationalism/CPyMO/main/cpymo-backends/sdl2/pymo-icon-switch.jpg",
        "https://raw.githubusercontent.com/Strrationalism/CPyMO/main/cpymo-backends/3ds/banner.png",
    ],
    "craftus": [
        "https://raw.githubusercontent.com/RSDuck/craftus_reloaded/master/icon/craftusreloaded.png",
    ],
    "ee core": [
        "https://raw.githubusercontent.com/ps2homebrew/Open-PS2-Loader/master/gfx/cover.png",
        "https://raw.githubusercontent.com/ps2homebrew/Open-PS2-Loader/master/gfx/logo.png",
    ],
    "2048": [
        "https://upload.wikimedia.org/wikipedia/commons/thumb/1/18/2048_logo.svg/512px-2048_logo.svg.png",
    ],
    "fallout 1": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/38400/library_600x900_2x.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/38400/library_600x900.jpg",
    ],
    "counter strike 1.6": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/10/library_600x900_2x.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/10/library_600x900.jpg",
    ],
    "counter-strike 1.6": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/10/library_600x900_2x.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/10/library_600x900.jpg",
    ],
    "cs 1.6": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/10/library_600x900_2x.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/10/library_600x900.jpg",
    ],
    "grand theft auto san andreas": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/12120/library_600x900_2x.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/12120/library_600x900.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/1547000/library_600x900.jpg",
    ],
    "gta san andreas": [
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/12120/library_600x900_2x.jpg",
        "https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/12120/library_600x900.jpg",
    ],
    "shadow of the colossus": [
        "https://upload.wikimedia.org/wikipedia/en/f/f8/Shadow_of_the_Colossus_%282005%29_cover.jpg",
    ],
    "demons souls": [
        "https://upload.wikimedia.org/wikipedia/en/9/91/Demon%27s_Souls_Cover.jpg",
    ],
    "demon's souls": [
        "https://upload.wikimedia.org/wikipedia/en/9/91/Demon%27s_Souls_Cover.jpg",
    ],
}


def _polish_display_title(raw: str) -> str:
    """Limpa tags de região (USA)/(EUR)/(Rev 1) e aplica grafia oficial para títulos conhecidos."""
    s = re.sub(r"[-_]+", " ", raw)
    s = re.sub(
        r"\s*\((?:USA|EUR|Europe|Japan|JPN|World|Brazil|BR|Rev\s*\d+|v\d+(?:\.\d+)*|En(?:,[A-Za-z]{2})+)\)\s*",
        " ",
        s,
        flags=re.IGNORECASE,
    )
    s = re.sub(r"\s+", " ", s).strip()
    if s.lower() == "demons souls":
        return "Demon's Souls"
    return s


def _clean_game_title(name: str, rel_path: str = "") -> str:
    """Deriva um título limpo de exibição (usa a pasta do jogo para PC .exe e PS3 EBOOT.BIN)."""
    ext = Path(name).suffix.lower()
    low_name = name.lower()
    if rel_path:
        parts = [p for p in rel_path.replace("\\", "/").split("/") if p]
        low_parts = [p.lower() for p in parts]
        # Jogos de PS3 em pasta (ex.: Biblioteca/PS3/Demons Souls (USA)/PS3_GAME/USRDIR/EBOOT.BIN)
        if low_name == "eboot.bin" or "ps3_game" in low_parts:
            if "ps3_game" in low_parts:
                ps3_idx = low_parts.index("ps3_game")
                if ps3_idx > 0 and low_parts[ps3_idx - 1] not in ("ps3", "biblioteca"):
                    return _polish_display_title(parts[ps3_idx - 1])
            for idx, seg in enumerate(low_parts):
                if seg == "ps3" and idx + 1 < len(parts) - 1:
                    return _polish_display_title(parts[idx + 1])
        if ext == ".exe":
            for idx, seg in enumerate(low_parts):
                if seg in ("pc", "windows") and idx + 1 < len(parts) - 1:
                    return _polish_display_title(parts[idx + 1])
            if len(parts) >= 2 and low_parts[-2] not in (
                "pc", "windows", "biblioteca", "gamedata", "bin", "binaries", "win64", "win32",
            ):
                return _polish_display_title(parts[-2])
    stem = Path(name).stem
    for suffix in ("-Homebrew", "_Homebrew", "-homebrew", "_homebrew"):
        if stem.endswith(suffix):
            stem = stem[: -len(suffix)]
    cleaned = _polish_display_title(stem)
    return cleaned or name


def _poster_palette_for_platform(platform: str) -> tuple[str, str, str]:
    low = (platform or "").lower()
    for key, pal in _PLATFORM_POSTER_PALETTE:
        if key in low:
            return pal
    return ("#1E293B", "#3B82F6", "JOGO")


def _slugify_cover_key(title: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", title.lower()).strip("-") or "game"


def _load_pixbuf_cover(path: Path) -> Any:
    """Carrega a capa em 2:3 (_POSTER_W x _POSTER_H) usando aspect-fill + center-crop sem distorcer."""
    try:
        src = GdkPixbuf.Pixbuf.new_from_file(str(path))
        if src is None:
            return None
        sw, sh = src.get_width(), src.get_height()
        if sw <= 0 or sh <= 0:
            return None
        scale = max(_POSTER_W / sw, _POSTER_H / sh)
        nw = max(_POSTER_W, int(round(sw * scale)))
        nh = max(_POSTER_H, int(round(sh * scale)))
        scaled = src.scale_simple(nw, nh, GdkPixbuf.InterpType.BILINEAR)
        if scaled is None:
            return GdkPixbuf.Pixbuf.new_from_file_at_scale(str(path), _POSTER_W, _POSTER_H, False)
        ox = max(0, (nw - _POSTER_W) // 2)
        oy = max(0, (nh - _POSTER_H) // 2)
        cw = min(_POSTER_W, nw - ox)
        ch = min(_POSTER_H, nh - oy)
        return scaled.new_subpixbuf(ox, oy, cw, ch)
    except Exception:
        return None


def _render_svg_rect_pixbuf(svg: str, width: int, height: int) -> Any:
    try:
        loader = GdkPixbuf.PixbufLoader.new_with_type("svg")
        loader.set_size(width, height)
        loader.write(svg.encode("utf-8"))
        loader.close()
        return loader.get_pixbuf()
    except Exception:
        return None


def _render_fallback_poster_pixbuf(title: str, platform: str) -> Any:
    """Poster vertical 2:3 limpo (sem título duplicado e sem iniciais gigantes) usado enquanto a capa real carrega."""
    bg_hex, accent_hex, short_plat = _poster_palette_for_platform(platform)
    esc_plat = GLib.markup_escape_text(short_plat)
    svg = (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{_POSTER_W}" height="{_POSTER_H}" '
        f'viewBox="0 0 {_POSTER_W} {_POSTER_H}">'
        '<defs>'
        '<linearGradient id="g" x1="0" y1="0" x2="0.8" y2="1">'
        f'<stop offset="0%" stop-color="{accent_hex}" stop-opacity="0.32"/>'
        f'<stop offset="100%" stop-color="{bg_hex}" stop-opacity="1"/>'
        '</linearGradient>'
        '</defs>'
        f'<rect width="{_POSTER_W}" height="{_POSTER_H}" rx="10" fill="{bg_hex}"/>'
        f'<rect width="{_POSTER_W}" height="{_POSTER_H}" rx="10" fill="url(#g)"/>'
        f'<rect x="0" y="0" width="{_POSTER_W}" height="4" fill="{accent_hex}"/>'
        '<g transform="translate(56, 86)" fill="none" stroke="#E2E8F0" stroke-opacity="0.35" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">'
        '<rect x="4" y="12" width="40" height="24" rx="8"/>'
        '<path d="M14 24h8M18 20v8M32 22h.01M36 26h.01"/>'
        '</g>'
        f'<rect x="12" y="{_POSTER_H - 34}" width="{max(44, len(short_plat)*8 + 16)}" height="22" rx="11" fill="#0B1120" fill-opacity="0.72"/>'
        f'<text x="20" y="{_POSTER_H - 19}" fill="#E2E8F0" font-family="sans-serif" font-size="10.5" font-weight="700">{esc_plat}</text>'
        '</svg>'
    )
    return _render_svg_rect_pixbuf(svg, _POSTER_W, _POSTER_H)


def _find_cached_or_local_cover(title: str, local_path: str = "") -> Path | None:
    if local_path:
        parent = Path(local_path).parent
        for base_dir in (parent, parent.parent):
            for cname in ("cover.png", "cover.jpg", "cover.jpeg", "poster.png", "poster.jpg", "folder.jpg"):
                cand = base_dir / cname
                if cand.is_file():
                    return cand
    slug = _slugify_cover_key(title)
    for ext in (".jpg", ".png", ".webp"):
        cand = _COVER_CACHE_DIR / f"{slug}{ext}"
        if cand.is_file() and cand.stat().st_size > 1024:
            return cand
    return None


def _save_verified_cover_bytes(slug: str, data: bytes, url_hint: str = "") -> Path | None:
    if len(data) < 512:
        return None
    ext = ".jpg"
    low_u = url_hint.lower().split("?", 1)[0]
    if low_u.endswith(".png") or data[:8] == b"\x89PNG\r\n\x1a\n":
        ext = ".png"
    elif low_u.endswith(".webp") or data[:4] == b"RIFF":
        ext = ".webp"
    dest = _COVER_CACHE_DIR / f"{slug}{ext}"
    tmp = _COVER_CACHE_DIR / f".{slug}.tmp{ext}"
    try:
        tmp.write_bytes(data)
        if _load_pixbuf_cover(tmp) is None:
            tmp.unlink(missing_ok=True)
            return None
        tmp.replace(dest)
        return dest
    except Exception:
        tmp.unlink(missing_ok=True)
        return None


def _clean_cover_search_term(title: str) -> str:
    s = re.sub(r"\([^)]*\)|\[[^\]]*\]", " ", title.lower())
    s = re.sub(
        r"\b(for nintendo switch|nintendo switch|classic|homebrew|reloaded|special edition|"
        r"ds|3ds|gba|nds|psp|ps1|ps2|ps3|switch|wii|pc|opti|lite|usa|eur|jpn|rev\s*\d+|v\d+(\.\d+)*)\b",
        " ",
        s,
    )
    s = re.sub(r"\s+", " ", s).strip()
    return s or title.strip()


def _download_cover_art_sync(title: str) -> Path | None:
    """Busca capa oficial (open-source/homebrew, Steam 600x900 ou Wikipedia) e salva no cache local."""
    slug = _slugify_cover_key(title)
    _COVER_CACHE_DIR.mkdir(parents=True, exist_ok=True)
    ua = {"User-Agent": "DriveSync/0.8 (https://github.com/drivesync; contact@drivesync.local)"}

    # 1) Jogos open-source / homebrews conhecidos (match mais específico primeiro)
    low = title.lower()
    for kw in sorted(_KNOWN_OPEN_COVER_URLS.keys(), key=len, reverse=True):
        if kw in low:
            for url in _KNOWN_OPEN_COVER_URLS[kw]:
                try:
                    req = urllib.request.Request(url, headers=ua)
                    with urllib.request.urlopen(req, timeout=8) as r:
                        data = r.read()
                    saved = _save_verified_cover_bytes(slug, data, url)
                    if saved is not None:
                        return saved
                except Exception:
                    continue

    # 2) Busca capa vertical oficial na Steam Store (sem API key)
    search_term = _clean_cover_search_term(title)
    try:
        q = urllib.parse.quote(search_term)
        items: list[dict[str, Any]] = []
        for lang_qs in ("l=portuguese&cc=BR", "l=english&cc=US"):
            try:
                req = urllib.request.Request(
                    f"https://store.steampowered.com/api/storesearch/?term={q}&{lang_qs}",
                    headers=ua,
                )
                with urllib.request.urlopen(req, timeout=8) as r:
                    payload = json.loads(r.read().decode("utf-8", errors="replace"))
                items = payload.get("items") or []
                if items:
                    break
            except Exception:
                continue
        # Ignora soundtracks/OST/artbooks/DLCs/assinaturas para sempre pegar a capa real do jogo
        picked = next(
            (
                it for it in items
                if not any(
                    bad in str(it.get("name") or "").lower()
                    for bad in (
                        "soundtrack", " ost", "artbook", "demo", "dlc", "season pass",
                        "1st", "membership", "subscription", "starter pack", "upgrade",
                    )
                )
            ),
            items[0] if items else None,
        )
        if picked:
            appid = picked.get("id")
            urls = []
            if appid:
                urls.append(f"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/{appid}/library_600x900_2x.jpg")
                urls.append(f"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/{appid}/library_600x900.jpg")
                urls.append(f"https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/{appid}/header.jpg")
            if picked.get("tiny_image"):
                urls.append(str(picked["tiny_image"]))
            for u in urls:
                try:
                    with urllib.request.urlopen(urllib.request.Request(u, headers=ua), timeout=8) as r2:
                        img_bytes = r2.read()
                    saved = _save_verified_cover_bytes(slug, img_bytes, u)
                    if saved is not None:
                        return saved
                except Exception:
                    continue
    except Exception:
        pass

    # 3) Fallback automático via Wikipedia REST API (jogos exclusivos de consoles não listados na Steam)
    try:
        for wiki_q in (f"{search_term} video game", search_term):
            q = urllib.parse.quote(wiki_q)
            req = urllib.request.Request(
                f"https://en.wikipedia.org/w/api.php?action=opensearch&search={q}&limit=3&format=json",
                headers=ua,
            )
            with urllib.request.urlopen(req, timeout=8) as r:
                arr = json.loads(r.read().decode("utf-8", errors="replace"))
            titles = arr[1] if isinstance(arr, list) and len(arr) > 1 and isinstance(arr[1], list) else []
            for wt in titles:
                sum_url = "https://en.wikipedia.org/api/rest_v1/page/summary/" + urllib.parse.quote(str(wt).replace(" ", "_"))
                try:
                    with urllib.request.urlopen(urllib.request.Request(sum_url, headers=ua), timeout=8) as r2:
                        summary = json.loads(r2.read().decode("utf-8", errors="replace"))
                    img_url = (summary.get("originalimage") or summary.get("thumbnail") or {}).get("source")
                    if not img_url or str(img_url).lower().endswith(".svg"):
                        continue
                    with urllib.request.urlopen(urllib.request.Request(str(img_url), headers=ua), timeout=8) as r3:
                        img_bytes = r3.read()
                    saved = _save_verified_cover_bytes(slug, img_bytes, str(img_url))
                    if saved is not None:
                        return saved
                except Exception:
                    continue
    except Exception:
        pass
    return None


def _ensure_cover_art_async(title: str, img_widget: Gtk.Image) -> None:
    slug = _slugify_cover_key(title)
    if slug in _COVER_INFLIGHT or slug in _COVER_FAILED:
        return
    _COVER_INFLIGHT.add(slug)

    def _worker() -> None:
        try:
            saved = _download_cover_art_sync(title)
            if saved:
                pb = _load_pixbuf_cover(saved)
                if pb is not None:
                    def _apply() -> bool:
                        if img_widget.get_parent():
                            img_widget.set_from_pixbuf(pb)
                        return False
                    GLib.idle_add(_apply)
                    return
            _COVER_FAILED.add(slug)
        finally:
            _COVER_INFLIGHT.discard(slug)

    threading.Thread(target=_worker, daemon=True).start()


def render_games_panel(win: Any, box: Gtk.Box) -> None:
    """Renderiza a aba dedicada de Jogos com grade de capas estilo Netflix/Epic Games."""
    _clear_box(box)
    if not hasattr(win, "_games_subtab"):
        win._games_subtab = "library"

    hdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=12)
    hleft = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
    title_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    title_row.pack_start(make_icon("gamepad", 22, win._icon_primary), False, False, 0)
    t_lbl = Gtk.Label(label="Jogos", xalign=0)
    t_lbl.get_style_context().add_class("page-title")
    title_row.pack_start(t_lbl, False, False, 0)
    hleft.pack_start(title_row, False, False, 0)
    sub = Gtk.Label(
        label="Clique em qualquer capa para jogar na hora — direto da nuvem ou do computador.",
        xalign=0,
    )
    sub.get_style_context().add_class("page-subtitle")
    sub.set_line_wrap(True)
    hleft.pack_start(sub, False, False, 0)
    hdr.pack_start(hleft, True, True, 0)

    reload_ref: list[Callable[[], None]] = [lambda: None]

    # Botão para tornar a biblioteca de jogos acessível a qualquer pessoa que logar no DriveSync
    share_pub_btn = make_icon_button("Compartilhar biblioteca", "globe", win._icon_text, 14, "btn")
    share_pub_btn.set_valign(Gtk.Align.CENTER)
    share_pub_btn.set_tooltip_text("Libera a pasta Jogos DriveSync para qualquer pessoa que logar no DriveSync (somente leitura)")

    def _on_share_public_games(_w: Any) -> None:
        folders = win.snapshot.get("folders") or []
        game_folder = next(
            (f for f in folders if "jogo" in str(f.get("name") or "").lower() or f.get("allowLargeFiles")),
            folders[0] if folders else None,
        )
        if not game_folder:
            win._show_notice("Conecte primeiro uma pasta de jogos na aba Pastas.", is_error=True)
            return
        fid = str(game_folder.get("id") or "")
        fname = str(game_folder.get("name") or "Jogos DriveSync")
        share_code = str(game_folder.get("shareCode") or "")
        win._show_notice(f"Liberando '{fname}' para qualquer pessoa que logar no DriveSync...")

        def _done(_res: Any) -> None:
            if share_code:
                win._copy_clipboard(share_code)
            win._show_notice(
                f"'{fname}' agora está pública (leitura) para qualquer pessoa que logar no DriveSync!"
                + (f" Código copiado: {share_code}" if share_code else "")
            )

        win._run_bg(
            lambda: win.client.share_folder(fid, "anyone", "reader"),
            _done,
            lambda err: win._show_notice(err, is_error=True),
        )

    share_pub_btn.connect("clicked", _on_share_public_games)
    hdr.pack_start(share_pub_btn, False, False, 0)

    refresh_btn = make_icon_button("Atualizar", "refresh", win._icon_text, 14, "btn")
    refresh_btn.set_valign(Gtk.Align.CENTER)
    refresh_btn.connect("clicked", lambda _w: reload_ref[0]())
    hdr.pack_start(refresh_btn, False, False, 0)
    box.pack_start(hdr, False, False, 0)

    tab_bar = Gtk.FlowBox()
    tab_bar.set_selection_mode(Gtk.SelectionMode.NONE)
    tab_bar.set_column_spacing(6)
    tab_bar.set_row_spacing(6)
    tab_bar.set_max_children_per_line(4)

    sub_content_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
    tab_btns: dict[str, tuple[Gtk.Button, Gtk.Box, str]] = {}

    def _select_subtab(key: str) -> None:
        win._games_subtab = key
        for k, (b, ic_holder, ic_name) in tab_btns.items():
            ctx = b.get_style_context()
            ctx.remove_class("subtab-btn")
            ctx.remove_class("active")
            ctx.add_class("subtab-btn")
            if k == key:
                ctx.add_class("active")
            _clear_box(ic_holder)
            ic_holder.pack_start(make_icon(ic_name, 14, win._icon_primary if k == key else win._icon_muted), False, False, 0)
            ic_holder.show_all()
        _clear_box(sub_content_box)
        if key == "gamer":
            reload_ref[0] = _render_gamer_live_subtab(win, sub_content_box)
        else:
            reload_ref[0] = _render_games_grid_subtab(win, sub_content_box)
        sub_content_box.show_all()

    for key, label, icon_name in GAMES_SUBTABS:
        active = win._games_subtab == key
        b = Gtk.Button()
        b.get_style_context().add_class("subtab-btn")
        if active:
            b.get_style_context().add_class("active")
        brow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=7)
        brow.set_halign(Gtk.Align.CENTER)
        ic_holder = Gtk.Box()
        ic_holder.pack_start(make_icon(icon_name, 14, win._icon_primary if active else win._icon_muted), False, False, 0)
        brow.pack_start(ic_holder, False, False, 0)
        brow.pack_start(Gtk.Label(label=label), False, False, 0)
        b.add(brow)
        b.connect("clicked", lambda _w, k=key: _select_subtab(k))
        tab_btns[key] = (b, ic_holder, icon_name)
        tab_bar.add(b)

    box.pack_start(tab_bar, False, False, 0)
    box.pack_start(sub_content_box, True, True, 0)
    box.show_all()

    _select_subtab(win._games_subtab if win._games_subtab in ("library", "gamer") else "library")


def _open_game_details_dialog(
    win: Any,
    title: str,
    plat: str,
    item: dict[str, Any],
    on_play: Callable[[dict[str, Any]], None],
    on_cover_updated: Callable[[], None],
) -> None:
    """Modal completo estilo Epic Games / GOG Galaxy / Heroic com capa HD, sinopse, requisitos e compatibilidade."""
    dlg = Gtk.Dialog(
        title=f"{title} — Detalhes & Compatibilidade",
        transient_for=win,
        flags=Gtk.DialogFlags.MODAL | Gtk.DialogFlags.DESTROY_WITH_PARENT,
    )
    dlg.set_default_size(680, 480)
    content = dlg.get_content_area()
    content.set_border_width(16)
    content.set_spacing(14)

    top_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=16)
    cached_cover = _find_cached_or_local_cover(title, str(item.get("localPath") or ""))
    pb = _load_pixbuf_cover(cached_cover) if cached_cover else _render_fallback_poster_pixbuf(title, plat)
    cover_img = Gtk.Image.new_from_pixbuf(pb) if pb is not None else Gtk.Image()
    cover_img.set_valign(Gtk.Align.START)
    top_row.pack_start(cover_img, False, False, 0)

    info_col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    title_lbl = Gtk.Label(xalign=0)
    title_lbl.set_markup(f"<span size='x-large' weight='bold'>{GLib.markup_escape_text(title)}</span>")
    title_lbl.set_line_wrap(True)
    info_col.pack_start(title_lbl, False, False, 0)

    sub_lbl = Gtk.Label(label=f"{plat}  •  {format_bytes(item.get('sizeBytes'))}", xalign=0)
    sub_lbl.get_style_context().add_class("muted")
    info_col.pack_start(sub_lbl, False, False, 0)

    compat_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    compat_box.get_style_context().add_class("panel-inset")
    compat_lbl = Gtk.Label(label="Analisando requisitos e compatibilidade com a GPU/CPU deste PC...", xalign=0)
    compat_lbl.set_line_wrap(True)
    compat_box.pack_start(compat_lbl, False, False, 0)
    info_col.pack_start(compat_box, False, False, 0)

    summary_lbl = Gtk.Label(label="Carregando sinopse e requisitos oficiais...", xalign=0)
    summary_lbl.set_line_wrap(True)
    summary_lbl.set_max_width_chars(56)
    info_col.pack_start(summary_lbl, False, False, 0)

    req_lbl = Gtk.Label(label="", xalign=0)
    req_lbl.get_style_context().add_class("muted")
    req_lbl.set_line_wrap(True)
    req_lbl.set_max_width_chars(56)
    info_col.pack_start(req_lbl, False, False, 0)

    top_row.pack_start(info_col, True, True, 0)

    scroll = Gtk.ScrolledWindow()
    scroll.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
    scroll.set_min_content_height(320)
    scroll.add(top_row)
    content.pack_start(scroll, True, True, 0)

    btn_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    play_btn = make_icon_button("Jogar agora", "play", "#FFFFFF", 14, "btn-primary")
    play_btn.connect("clicked", lambda _w: (dlg.destroy(), on_play(item)))
    btn_row.pack_start(play_btn, False, False, 0)

    refresh_btn = make_icon_button("Atualizar capa e requisitos", "refresh", win._icon_text, 13, "btn")
    btn_row.pack_start(refresh_btn, False, False, 0)

    close_btn = Gtk.Button(label="Fechar")
    close_btn.get_style_context().add_class("btn")
    close_btn.connect("clicked", lambda _w: dlg.destroy())
    btn_row.pack_end(close_btn, False, False, 0)
    content.pack_start(btn_row, False, False, 0)

    def _apply_meta(meta: dict[str, Any]) -> None:
        if not dlg.get_visible():
            return
        dev = str(meta.get("developer") or "").strip()
        rel = str(meta.get("releaseDate") or "").strip()
        genres = meta.get("genres") or []
        parts = [plat, format_bytes(item.get("sizeBytes"))]
        if dev:
            parts.append(dev)
        if rel:
            parts.append(rel)
        if genres:
            parts.append(", ".join(str(g) for g in genres[:3]))
        sub_lbl.set_text("  •  ".join(parts))

        comp = meta.get("compatibility") or {}
        c_label = str(comp.get("label") or "Compatível")
        c_reason = str(comp.get("reason") or "")
        c_backend = str(comp.get("recommendedBackend") or "Automático")
        tier = str(comp.get("tier") or "optimal")
        color = "#10B981" if tier == "optimal" else ("#3B82F6" if tier == "playable" else ("#F59E0B" if tier == "heavy" else "#EF4444"))
        compat_lbl.set_markup(
            f"<span foreground='{color}' weight='bold'>{GLib.markup_escape_text(c_label)}</span>"
            f"  •  Backend automático: <b>{GLib.markup_escape_text(c_backend)}</b>\n"
            f"<span size='small'>{GLib.markup_escape_text(c_reason)}</span>"
        )

        summ = str(meta.get("summary") or "").strip()
        summary_lbl.set_text(summ if summ else "Jogo pronto para rodar direto pela nuvem com overlay gravável de saves.")

        min_txt = str(meta.get("minRequirementsText") or "").strip()
        rec_txt = str(meta.get("recRequirementsText") or "").strip()
        lines = []
        if min_txt:
            lines.append(f"Requisitos mínimos: {min_txt}")
        if rec_txt:
            lines.append(f"Recomendados: {rec_txt}")
        req_lbl.set_text("\n\n".join(lines))

        cov_local = str(meta.get("coverLocalPath") or "").strip()
        if cov_local and Path(cov_local).is_file():
            npb = _load_pixbuf_cover(Path(cov_local))
            if npb is not None:
                cover_img.set_from_pixbuf(npb)

    def _fetch(force: bool = False) -> None:
        win._run_bg(
            lambda: win.client.get_game_metadata(title, plat, refresh=force),
            lambda m: (_apply_meta(m), on_cover_updated() if force else None),
            lambda err: compat_lbl.set_text(f"Não foi possível consultar a API de jogos agora ({err})."),
        )

    refresh_btn.connect("clicked", lambda _w: _fetch(force=True))
    dlg.show_all()
    _fetch(force=False)


def _render_games_grid_subtab(win: Any, box: Gtk.Box) -> Callable[[], None]:
    """Grade de capas clicáveis estilo Netflix / Epic Games / Heroic com diagnóstico GPU/CPU e 1-clique 100% nuvem."""
    if not hasattr(win, "_games_platform_filter"):
        win._games_platform_filter = "all"

    # Barra de hardware detectado (GPU, Vulkan/OpenGL, CPU, AVX2, RAM, perfil)
    hw_bar = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
    hw_bar.get_style_context().add_class("panel-inset")
    hw_icon = make_icon("cpu", 15, win._icon_primary)
    hw_bar.pack_start(hw_icon, False, False, 0)
    hw_lbl = Gtk.Label(label="Detectando GPU (Vulkan/OpenGL), CPU e RAM deste computador...", xalign=0)
    hw_lbl.get_style_context().add_class("muted")
    hw_lbl.set_ellipsize(Pango.EllipsizeMode.END)
    hw_bar.pack_start(hw_lbl, True, True, 0)
    box.pack_start(hw_bar, False, False, 0)

    def _load_hw() -> None:
        def _apply_hw(snap: dict[str, Any]) -> None:
            if not hw_lbl.get_parent():
                return
            gpu = snap.get("gpu") or {}
            cpu = snap.get("cpu") or {}
            prof = snap.get("profile") or {}
            summary = str(gpu.get("summary") or "").strip()
            extras = []
            if gpu.get("isHybridGpu") and gpu.get("dedicatedVendor"):
                extras.append(f"PRIME {str(gpu.get('dedicatedVendor')).upper()}")
            if cpu.get("hasAvx2"):
                extras.append("AVX2")
            if gpu.get("hasGameMode"):
                extras.append("GameMode")
            tier = str(prof.get("tier") or "").replace("_", " ").title()
            if tier:
                extras.append(f"Perfil {tier}")
            txt = summary or "Hardware pronto"
            if extras:
                txt += "  •  " + " · ".join(extras)
            hw_lbl.set_text(txt)

        cached_hw = getattr(win, "_hardware_profile_cache", None)
        if isinstance(cached_hw, dict) and cached_hw:
            _apply_hw(cached_hw)
            return

        def _cache_and_apply(snap: dict[str, Any]) -> None:
            if isinstance(snap, dict) and snap:
                win._hardware_profile_cache = snap
            _apply_hw(snap)

        win._run_bg(
            lambda: win.client.get_hardware_profile(),
            _cache_and_apply,
            lambda _err: hw_lbl.set_text("Hardware detectado automaticamente pelo motor local."),
        )

    _load_hw()

    toolbar = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    search_entry = Gtk.Entry()
    search_entry.set_placeholder_text("Buscar jogo ou console...")
    search_entry.set_width_chars(24)
    toolbar.pack_start(search_entry, False, False, 0)

    count_lbl = Gtk.Label(label="", xalign=0)
    count_lbl.get_style_context().add_class("muted")
    toolbar.pack_start(count_lbl, True, True, 0)

    cloud_all_holder = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    toolbar.pack_end(cloud_all_holder, False, False, 0)
    box.pack_start(toolbar, False, False, 0)

    platform_chips_box = Gtk.FlowBox()
    platform_chips_box.set_selection_mode(Gtk.SelectionMode.NONE)
    platform_chips_box.set_column_spacing(6)
    platform_chips_box.set_row_spacing(6)
    platform_chips_box.set_max_children_per_line(10)
    box.pack_start(platform_chips_box, False, False, 0)

    grid_box = Gtk.FlowBox()
    grid_box.set_selection_mode(Gtk.SelectionMode.NONE)
    grid_box.set_homogeneous(True)
    grid_box.set_column_spacing(14)
    grid_box.set_row_spacing(16)
    grid_box.set_min_children_per_line(1)
    grid_box.set_max_children_per_line(5)
    grid_box.set_valign(Gtk.Align.START)
    box.pack_start(grid_box, True, True, 0)

    loaded_games_ref: list[list[dict[str, Any]]] = [[]]

    def _play_game(item: dict[str, Any]) -> None:
        fid = str(item.get("folderId") or "")
        rel = str(item.get("relativePath") or "")
        title = _clean_game_title(str(item.get("name") or "Jogo"), rel)
        cloud_only = bool(item.get("cloudAvailable")) and not bool(item.get("localAvailable"))
        win._show_notice(
            f"Iniciando '{title}' 100% direto da nuvem..." if cloud_only else f"Iniciando '{title}'..."
        )
        win._run_bg(
            lambda: win.client.play_stream_item(fid, rel),
            lambda res: win._show_notice(str(res.get("message") or f"'{title}' aberto com sucesso.")),
            lambda err: win._show_notice(err, is_error=True),
        )

    def _make_one_cloud_only(item: dict[str, Any]) -> None:
        fid = str(item.get("folderId") or "")
        rel = str(item.get("relativePath") or "")
        title = _clean_game_title(str(item.get("name") or "Jogo"), rel)
        if not _confirm_action(
            win,
            f"Deixar '{title}' 100% na nuvem?",
            "A cópia local será removida para liberar espaço no PC, mantendo o jogo salvo no Google Drive pronto para jogar em 1 clique.",
        ):
            return
        win._run_bg(
            lambda: win.client.set_stream_file_cloud_only(fid, rel),
            lambda res: (
                win._show_notice(f"'{title}' agora está 100% na nuvem ({format_bytes(res.get('freedBytes'))} liberados)."),
                _load_games(),
            ),
            lambda err: win._show_notice(err, is_error=True),
        )

    def _make_all_cloud_only(cands: list[dict[str, Any]]) -> None:
        if not cands:
            return
        if not _confirm_action(
            win,
            f"Deixar {len(cands)} jogo(s) 100% na nuvem?",
            "As cópias locais serão removidas para liberar espaço, mantendo todos os jogos prontos para abrir direto do Google Drive.",
        ):
            return

        def _worker() -> dict[str, Any]:
            freed = 0
            for it in cands:
                res = win.client.set_stream_file_cloud_only(
                    str(it.get("folderId") or ""),
                    str(it.get("relativePath") or ""),
                )
                freed += int(res.get("freedBytes") or 0)
            return {"count": len(cands), "freed": freed}

        win._run_bg(
            _worker,
            lambda r: (
                win._show_notice(f"{r['count']} jogo(s) agora estão 100% na nuvem ({format_bytes(r['freed'])} liberados)."),
                _load_games(),
            ),
            lambda err: win._show_notice(err, is_error=True),
        )

    def _clear_flowbox(fb: Gtk.FlowBox) -> None:
        for ch in list(fb.get_children()):
            fb.remove(ch)
            ch.destroy()

    def _render_grid(items: list[dict[str, Any]], store_raw: bool = True) -> None:
        if store_raw:
            loaded_games_ref[0] = items
        if not grid_box.get_parent():
            return

        _clear_box(cloud_all_holder)
        both_items = [it for it in items if bool(it.get("localAvailable")) and bool(it.get("cloudAvailable"))]
        if len(both_items) >= 1:
            b_all = make_icon_button(f"Todos 100% Nuvem ({len(both_items)})", "cloud", win._icon_text, 13, "btn")
            b_all.connect("clicked", lambda _w, c=both_items: _make_all_cloud_only(c))
            cloud_all_holder.pack_start(b_all, False, False, 0)
            cloud_all_holder.show_all()

        # Chips de plataforma dinâmicos
        platforms = sorted({str(it.get("platformLabel") or "Outro") for it in items})
        if win._games_platform_filter != "all" and win._games_platform_filter not in platforms:
            win._games_platform_filter = "all"
        _clear_flowbox(platform_chips_box)
        for pkey, plbl in [("all", f"Todos ({len(items)})")] + [(p, p) for p in platforms]:
            btn = Gtk.Button(label=plbl)
            btn.get_style_context().add_class("btn-primary" if win._games_platform_filter == pkey else "btn")

            def _pick(_w: Any, target_p: str = pkey) -> None:
                win._games_platform_filter = target_p
                _render_grid(loaded_games_ref[0], store_raw=False)

            btn.connect("clicked", _pick)
            platform_chips_box.add(btn)
        platform_chips_box.show_all()

        q = search_entry.get_text().strip().lower()
        filtered = []
        for it in items:
            plat = str(it.get("platformLabel") or "Outro")
            if win._games_platform_filter != "all" and plat != win._games_platform_filter:
                continue
            title = _clean_game_title(str(it.get("name") or ""), str(it.get("relativePath") or ""))
            if q and not (
                q in title.lower()
                or q in str(it.get("name") or "").lower()
                or q in plat.lower()
                or q in str(it.get("recommendedEmulator") or "").lower()
            ):
                continue
            filtered.append((title, plat, it))

        count_lbl.set_text(f"{len(filtered)} jogo(s) na biblioteca")
        _clear_flowbox(grid_box)

        if not filtered:
            empty = Gtk.Label(
                label="Nenhum jogo encontrado neste filtro. Adicione jogos em ~/Jogos-DriveSync/Biblioteca/ ou limpe a busca.",
                xalign=0,
            )
            empty.get_style_context().add_class("muted")
            empty.set_line_wrap(True)
            grid_box.add(empty)
            grid_box.show_all()
            return

        for title, plat, it in filtered[:120]:
            is_cloud_only = bool(it.get("cloudAvailable")) and not bool(it.get("localAvailable"))
            is_both = bool(it.get("localAvailable")) and bool(it.get("cloudAvailable"))

            card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
            card.get_style_context().add_class("game-poster-card")

            poster_btn = Gtk.Button()
            poster_btn.get_style_context().add_class("game-poster-btn")
            poster_btn.set_relief(Gtk.ReliefStyle.NONE)
            poster_btn.set_tooltip_text(
                f"Clique para jogar {title} ({plat}) — {str(it.get('recommendedEmulator') or '').split(' (')[0]}"
            )

            p_inner = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
            overlay = Gtk.Overlay()
            cached_cover = _find_cached_or_local_cover(title, str(it.get("localPath") or ""))
            pb = _load_pixbuf_cover(cached_cover) if cached_cover else _render_fallback_poster_pixbuf(title, plat)
            img = Gtk.Image.new_from_pixbuf(pb) if pb is not None else Gtk.Image()
            img.set_halign(Gtk.Align.CENTER)
            overlay.add(img)
            if not cached_cover:
                _ensure_cover_art_async(title, img)

            badge_text = "100% Nuvem" if is_cloud_only else ("Local + Nuvem" if is_both else "Local")
            badge_cls = "badge-syncing" if is_cloud_only else "badge-ok"
            st_badge = _make_badge(badge_text, badge_cls)
            st_badge.set_halign(Gtk.Align.END)
            st_badge.set_valign(Gtk.Align.START)
            st_badge.set_margin_top(8)
            st_badge.set_margin_end(8)
            overlay.add_overlay(st_badge)
            p_inner.pack_start(overlay, False, False, 0)

            t_lbl = Gtk.Label(xalign=0)
            t_lbl.set_markup(f"<b>{GLib.markup_escape_text(title)}</b>")
            t_lbl.set_ellipsize(Pango.EllipsizeMode.END)
            t_lbl.set_max_width_chars(19)
            p_inner.pack_start(t_lbl, False, False, 0)

            meta_lbl = Gtk.Label(label=f"{plat}  •  {format_bytes(it.get('sizeBytes'))}", xalign=0)
            meta_lbl.get_style_context().add_class("muted")
            meta_lbl.set_ellipsize(Pango.EllipsizeMode.END)
            meta_lbl.set_max_width_chars(22)
            p_inner.pack_start(meta_lbl, False, False, 0)

            poster_btn.add(p_inner)
            poster_btn.connect("clicked", lambda _w, item_ref=it: _play_game(item_ref))
            card.pack_start(poster_btn, True, True, 0)

            card_actions = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=4)
            b_det = make_icon_button("Detalhes", "info", win._icon_text, 12, "btn")
            b_det.set_tooltip_text("Ver sinopse, requisitos mínimos e compatibilidade com este PC")
            b_det.connect(
                "clicked",
                lambda _w, t_ref=title, p_ref=plat, item_ref=it: _open_game_details_dialog(
                    win, t_ref, p_ref, item_ref, _play_game, _load_games
                ),
            )
            card_actions.pack_start(b_det, True, True, 0)
            if is_both:
                b_cloud = make_icon_button("Só Nuvem", "cloud", win._icon_text, 12, "btn")
                b_cloud.connect("clicked", lambda _w, item_ref=it: _make_one_cloud_only(item_ref))
                card_actions.pack_start(b_cloud, True, True, 0)
            card.pack_start(card_actions, False, False, 0)

            grid_box.add(card)
        grid_box.show_all()

    def _load_games() -> None:
        win._run_bg(
            lambda: win.client.list_stream_files("", "game_iso"),
            lambda items: _render_grid(items if isinstance(items, list) else []),
            lambda err: win._show_notice(err, is_error=True),
        )

    search_entry.connect("changed", lambda _e: _render_grid(loaded_games_ref[0], store_raw=False))
    _load_games()
    return _load_games


# ============================================================================
# 1B. ABA STREAMING DE REDE & MÍDIA (VÍDEOS, ÁUDIO, WEBDAV, LAN & EMULADORES)
# ============================================================================

STREAM_SUBTABS: list[tuple[str, str, str]] = [
    ("streaming", "Mídia & Servidor LAN", "radio"),
]


def render_stream_panel(win: Any, box: Gtk.Box) -> None:
    """Renderiza a aba dedicada de Streaming de Rede (Vídeos, Áudio, WebDAV, LAN, QR Code e Emuladores)."""
    _clear_box(box)
    win._stream_subtab = "streaming"

    hdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=12)
    hleft = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
    title_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    title_row.pack_start(make_icon("radio", 22, win._icon_primary), False, False, 0)
    t_lbl = Gtk.Label(label="Streaming de Rede & Mídia", xalign=0)
    t_lbl.get_style_context().add_class("page-title")
    title_row.pack_start(t_lbl, False, False, 0)
    hleft.pack_start(title_row, False, False, 0)
    sub = Gtk.Label(
        label="Transmita vídeos, áudio e pastas pela rede LAN via HTTP Byte-Range 206, WebDAV e QR Code.",
        xalign=0,
    )
    sub.get_style_context().add_class("page-subtitle")
    sub.set_line_wrap(True)
    hleft.pack_start(sub, False, False, 0)
    hdr.pack_start(hleft, True, True, 0)

    reload_ref: list[Callable[[], None]] = [lambda: None]
    refresh_btn = make_icon_button("Atualizar", "refresh", win._icon_text, 14, "btn")
    refresh_btn.set_valign(Gtk.Align.CENTER)
    refresh_btn.connect("clicked", lambda _w: reload_ref[0]())
    hdr.pack_start(refresh_btn, False, False, 0)
    box.pack_start(hdr, False, False, 0)

    sub_content_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
    win._stream_category = "video"
    reload_ref[0] = _render_streaming_classic_subtab(win, sub_content_box)
    box.pack_start(sub_content_box, True, True, 0)
    box.show_all()


def _render_streaming_classic_subtab(win: Any, box: Gtk.Box) -> Callable[[], None]:
    """Renderiza a Biblioteca de Jogos em 1 clique no topo e configurações técnicas recolhidas abaixo."""
    st = win.snapshot.get("settings") or {}
    if not hasattr(win, "_stream_category"):
        win._stream_category = "game_iso"
    if not hasattr(win, "_stream_folder_filter"):
        win._stream_folder_filter = ""
    if not hasattr(win, "_stream_emulators_cache"):
        win._stream_emulators_cache = []

    # 1. BIBLIOTECA DE JOGOS (DIRETO NO TOPO — 1 CLIQUE PARA JOGAR)
    files_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    files_card.get_style_context().add_class("card")

    fhead = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    fhead.pack_start(make_icon("gamepad", 18, win._icon_primary), False, False, 0)
    ft_lbl = Gtk.Label(label="Seus Jogos na Biblioteca", xalign=0)
    ft_lbl.get_style_context().add_class("card-title")
    fhead.pack_start(ft_lbl, True, True, 0)

    search_entry = Gtk.Entry()
    search_entry.set_placeholder_text("Buscar jogo ou console...")
    search_entry.set_width_chars(22)
    fhead.pack_start(search_entry, False, False, 0)

    folder_combo = Gtk.ComboBoxText()
    folder_combo.append("", "Todas as pastas")
    for f in (win.snapshot.get("folders") or []):
        folder_combo.append(str(f.get("id") or ""), str(f.get("name") or "Pasta"))
    folder_combo.set_active_id(win._stream_folder_filter or "")
    fhead.pack_start(folder_combo, False, False, 0)
    files_card.pack_start(fhead, False, False, 0)

    # Filtros compactos de categoria (Jogos vem selecionado por padrão)
    filter_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    cat_buttons: dict[str, Gtk.Button] = {}
    for cat_key, cat_lbl, cat_ic in [
        ("game_iso", "Jogos", "gamepad"),
        ("video", "Vídeos", "tv"),
        ("audio", "Áudio", "radio"),
        ("all", "Tudo", "files"),
    ]:
        b = make_icon_button(
            cat_lbl,
            cat_ic,
            "#ffffff" if win._stream_category == cat_key else win._icon_text,
            14,
            "btn-primary" if win._stream_category == cat_key else "btn",
        )
        cat_buttons[cat_key] = b
        filter_row.pack_start(b, False, False, 0)
    cloud_all_holder = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    filter_row.pack_end(cloud_all_holder, False, False, 0)
    files_card.pack_start(filter_row, False, False, 0)

    files_list_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    files_card.pack_start(files_list_box, False, False, 0)
    box.pack_start(files_card, False, False, 0)

    # 2. CONFIGURAÇÕES AVANÇADAS RECOLHIDAS POR PADRÃO (SEM POLUIR A BIBLIOTECA)
    adv_expander = Gtk.Expander(label="Configurações avançadas (Servidor LAN, WebDAV, Cache e Emuladores)")
    adv_expander.set_expanded(False)
    adv_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
    adv_box.set_margin_top(10)

    # Painel de Controle do Servidor
    ctrl_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
    ctrl_card.get_style_context().add_class("card")

    ctrl_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    ctrl_head.pack_start(make_icon("radio", 18, win._icon_primary), False, False, 0)
    ct_lbl = Gtk.Label(label="Servidor HTTP Byte-Range & WebDAV", xalign=0)
    ct_lbl.get_style_context().add_class("card-title")
    ctrl_head.pack_start(ct_lbl, True, True, 0)
    status_badge_holder = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    status_badge_holder.pack_start(_make_badge("Carregando...", "badge-muted"), False, False, 0)
    ctrl_head.pack_start(status_badge_holder, False, False, 0)
    ctrl_card.pack_start(ctrl_head, False, False, 0)

    # Controles (Porta, Expor LAN, PIN, Cache Max MB)
    grid = Gtk.Grid()
    grid.set_column_spacing(12)
    grid.set_row_spacing(8)

    port_spin = Gtk.SpinButton.new_with_range(1024, 65535, 1)
    port_spin.set_value(float(st.get("streamPort") or 47832))

    cache_spin = Gtk.SpinButton.new_with_range(32, 4096, 32)
    cache_spin.set_value(float(st.get("streamCacheMaxMb") or 256))

    pin_entry = Gtk.Entry()
    pin_entry.set_visibility(False)
    pin_entry.set_placeholder_text("Sem PIN (opcional)")
    if st.get("streamPin"):
        pin_entry.set_text(str(st.get("streamPin")))

    lan_chk = Gtk.CheckButton(label="Expor na rede LAN (0.0.0.0 — celular, Smart TV, PS2 OPL)")
    lan_chk.set_active(bool(st.get("streamBindLan", False)))

    grid.attach(Gtk.Label(label="Porta TCP:", xalign=0), 0, 0, 1, 1)
    grid.attach(port_spin, 1, 0, 1, 1)
    grid.attach(Gtk.Label(label="Cache LRU máximo (MB):", xalign=0), 2, 0, 1, 1)
    grid.attach(cache_spin, 3, 0, 1, 1)
    grid.attach(Gtk.Label(label="PIN de acesso:", xalign=0), 0, 1, 1, 1)
    grid.attach(pin_entry, 1, 1, 1, 1)
    grid.attach(lan_chk, 2, 1, 2, 1)
    ctrl_card.pack_start(grid, False, False, 0)

    # Botões de ação do servidor
    ctrl_actions = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    start_btn = make_icon_button("Iniciar streaming", "play", "#ffffff", 14, "btn-primary")
    stop_btn = make_icon_button("Parar servidor", "pause", "#f87171", 14, "btn-danger")
    clear_cache_btn = make_icon_button("Limpar cache", "trash", win._icon_text, 14, "btn")
    ctrl_actions.pack_start(start_btn, False, False, 0)
    ctrl_actions.pack_start(stop_btn, False, False, 0)
    ctrl_actions.pack_start(clear_cache_btn, False, False, 0)
    ctrl_card.pack_start(ctrl_actions, False, False, 0)

    # Área de métricas ao vivo + URLs + comandos de montagem
    stats_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    ctrl_card.pack_start(stats_box, False, False, 0)
    adv_box.pack_start(ctrl_card, False, False, 0)

    # Seção de Emuladores, Players & Guia PS2 OPL na LAN
    emu_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    emu_card.get_style_context().add_class("card")
    ehead = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    ehead.pack_start(make_icon("terminal", 18, win._icon_primary), False, False, 0)
    et_lbl = Gtk.Label(label="Emuladores, Players & Guia PS2 OPL na LAN", xalign=0)
    et_lbl.get_style_context().add_class("card-title")
    ehead.pack_start(et_lbl, True, True, 0)
    emu_card.pack_start(ehead, False, False, 0)

    emu_list_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    emu_card.pack_start(emu_list_box, False, False, 0)
    adv_box.pack_start(emu_card, False, False, 0)

    adv_expander.add(adv_box)
    box.pack_start(adv_expander, False, False, 0)

    guide_holder: dict[str, str] = {}

    def _render_status(data: dict[str, Any]) -> None:
        if not stats_box.get_parent():
            return
        _clear_box(status_badge_holder)
        running = bool(data.get("running"))
        status_badge_holder.pack_start(
            _make_badge("Ativo" if running else "Parado", "badge-ok" if running else "badge-muted"),
            False,
            False,
            0,
        )
        if data.get("hasPin"):
            status_badge_holder.pack_start(_make_badge("PIN ativo", "badge-syncing"), False, False, 0)
        if data.get("bindLan") and running:
            status_badge_holder.pack_start(_make_badge("LAN exposta", "badge-warning"), False, False, 0)
        status_badge_holder.show_all()

        stop_btn.set_sensitive(running)
        if data.get("port"):
            port_spin.set_value(float(data["port"]))
        lan_chk.set_active(bool(data.get("bindLan", False)))

        _clear_box(stats_box)
        hits = int(data.get("cacheHits") or 0)
        misses = int(data.get("cacheMisses") or 0)
        total_req = hits + misses
        hit_rate = (hits / total_req * 100.0) if total_req > 0 else 0.0

        ram_hits = int(data.get("ramCacheHits") or 0)
        ram_bytes = int(data.get("ramCacheBytes") or 0)
        coalesced = int(data.get("coalescedWaits") or 0)
        avg_lat = int(data.get("avgCloudLatencyMs") or 0)

        metrics = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        metrics.set_homogeneous(True)
        metrics.pack_start(
            _make_metric_tile(
                "Bytes servidos",
                format_bytes(data.get("bytesServed")),
                f"{int(data.get('activeStreams') or 0)} stream(s) · {coalesced} dedup LAN",
            ),
            True,
            True,
            0,
        )
        metrics.pack_start(
            _make_metric_tile(
                "Requisições Range 206",
                str(int(data.get("rangeRequests") or 0)),
                f"Prefetch: {int(data.get('prefetchCount') or 0)} bloco(s)",
            ),
            True,
            True,
            0,
        )
        metrics.pack_start(
            _make_metric_tile(
                "Cache Hit Rate",
                f"{hit_rate:.1f}%".replace(".", ","),
                f"L1 RAM: {ram_hits} hits ({format_bytes(ram_bytes)})",
            ),
            True,
            True,
            0,
        )
        metrics.pack_start(
            _make_metric_tile(
                "Latência Nuvem / Disco",
                f"{avg_lat} ms" if avg_lat > 0 else format_bytes(data.get("cacheBytes")),
                f"L2 Disco: {format_bytes(data.get('cacheBytes'))} / {format_bytes(data.get('cacheMaxBytes'))}",
            ),
            True,
            True,
            0,
        )
        stats_box.pack_start(metrics, False, False, 0)

        if data.get("baseUrl"):
            stats_box.pack_start(_make_copy_row(win, "URL Local (HTTP Byte-Range)", str(data["baseUrl"]), "globe"), False, False, 0)
        for idx, lu in enumerate(data.get("lanUrls") or []):
            stats_box.pack_start(_make_copy_row(win, f"URL na Rede LAN #{idx + 1}", str(lu), "wifi"), False, False, 0)
        if data.get("webdavUrl"):
            stats_box.pack_start(_make_copy_row(win, "URL WebDAV Local", str(data["webdavUrl"]), "hard-drive"), False, False, 0)
        for idx, ld in enumerate(data.get("lanWebdavUrls") or []):
            stats_box.pack_start(_make_copy_row(win, f"URL WebDAV na LAN #{idx + 1}", str(ld), "wifi"), False, False, 0)

        mounts = data.get("mountCommands") or {}
        if mounts:
            guide_holder.update({k: str(v) for k, v in mounts.items()})
            exp = Gtk.Expander(label="Comandos de montagem rápida (Linux GIO / Rclone, Windows, macOS)")
            exp_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
            exp_box.set_margin_top(6)
            for key, caption in [
                ("linux_gio", "Linux — GIO / GVFS (sem root)"),
                ("linux_rclone", "Linux — Rclone Mount (ideal para ISOs PS2 de 4 GB)"),
                ("windows_webdav", "Windows — Mapear unidade WebDAV (Z:)"),
                ("macos_finder", "macOS — Finder (Cmd+K)"),
            ]:
                if mounts.get(key):
                    exp_box.pack_start(_make_copy_row(win, caption, str(mounts[key]), "terminal"), False, False, 0)
            exp.add(exp_box)
            stats_box.pack_start(exp, False, False, 0)

        stats_box.show_all()

    def _do_play_one_click(item: dict[str, Any]) -> None:
        fid = str(item.get("folderId") or "")
        rel = str(item.get("relativePath") or "")
        name = str(item.get("name") or "arquivo")
        cloud_only = bool(item.get("cloudAvailable")) and not bool(item.get("localAvailable"))
        if cloud_only:
            win._show_notice(f"Abrindo '{name}' 100% direto da nuvem...")
        else:
            win._show_notice(f"Abrindo '{name}'...")
        win._run_bg(
            lambda: win.client.play_stream_item(fid, rel),
            lambda res: (
                win._show_notice(str(res.get("message") or f"'{name}' iniciado com sucesso.")),
                _load_status(),
            ),
            lambda err: win._show_notice(err, is_error=True),
        )

    def _do_make_cloud_only(item: dict[str, Any]) -> None:
        fid = str(item.get("folderId") or "")
        rel = str(item.get("relativePath") or "")
        name = str(item.get("name") or "arquivo")
        if not _confirm_action(
            win,
            f"Deixar '{name}' 100% na nuvem?",
            "A cópia do disco local será removida para liberar espaço, mas o jogo continua salvo no Google Drive e pode ser jogado em 1 clique direto da nuvem.",
        ):
            return
        win._run_bg(
            lambda: win.client.set_stream_file_cloud_only(fid, rel),
            lambda res: (
                win._show_notice(
                    f"'{name}' agora está 100% na nuvem ({format_bytes(res.get('freedBytes'))} liberados no PC). Clique em Jogar para rodar direto do Drive."
                ),
                _load_files(),
            ),
            lambda err: win._show_notice(err, is_error=True),
        )

    def _do_make_all_cloud_only(candidates: list[dict[str, Any]]) -> None:
        if not candidates:
            return
        total_sz = sum(int(it.get("sizeBytes") or 0) for it in candidates)
        if not _confirm_action(
            win,
            f"Deixar {len(candidates)} jogo(s) 100% na nuvem?",
            f"As cópias locais ({format_bytes(total_sz)}) serão removidas para liberar espaço no PC, mantendo tudo seguro no Google Drive pronto para jogar em 1 clique.",
        ):
            return

        def _worker() -> dict[str, Any]:
            ok_count = 0
            freed = 0
            for it in candidates:
                res = win.client.set_stream_file_cloud_only(
                    str(it.get("folderId") or ""),
                    str(it.get("relativePath") or ""),
                )
                ok_count += 1
                freed += int(res.get("freedBytes") or 0)
            return {"count": ok_count, "freed": freed}

        win._run_bg(
            _worker,
            lambda r: (
                win._show_notice(
                    f"{r['count']} item(ns) agora estão 100% na nuvem ({format_bytes(r['freed'])} liberados no PC)."
                ),
                _load_files(),
            ),
            lambda err: win._show_notice(err, is_error=True),
        )

    loaded_items_ref: list[list[dict[str, Any]]] = [[]]

    def _render_files(items: list[dict[str, Any]], store_raw: bool = True) -> None:
        if store_raw:
            loaded_items_ref[0] = items
        if not files_list_box.get_parent():
            return
        _clear_box(cloud_all_holder)
        both_items = [
            it for it in items
            if bool(it.get("localAvailable")) and bool(it.get("cloudAvailable"))
        ]
        if len(both_items) >= 2:
            b_all_cloud = make_icon_button(
                f"Todos 100% Nuvem ({len(both_items)})",
                "cloud",
                win._icon_text,
                13,
                "btn",
            )
            b_all_cloud.set_tooltip_text(
                "Remove as cópias locais de todos os itens já sincronizados e deixa tudo rodando 100% da nuvem"
            )
            b_all_cloud.connect("clicked", lambda _w, c=both_items: _do_make_all_cloud_only(c))
            cloud_all_holder.pack_start(b_all_cloud, False, False, 0)
            cloud_all_holder.show_all()
        q = search_entry.get_text().strip().lower()
        filtered = items
        if q:
            filtered = [
                it for it in items
                if q in str(it.get("name") or "").lower()
                or q in str(it.get("platformLabel") or "").lower()
                or q in str(it.get("folderName") or "").lower()
                or q in str(it.get("recommendedEmulator") or "").lower()
            ]
        _clear_box(files_list_box)
        if not filtered:
            empty = Gtk.Label(
                label="Nenhum jogo encontrado neste filtro. Adicione jogos na sua pasta sincronizada ou limpe a busca acima.",
                xalign=0,
            )
            empty.get_style_context().add_class("muted")
            empty.set_line_wrap(True)
            files_list_box.pack_start(empty, False, False, 6)
            files_list_box.show_all()
            return

        for item in filtered[:120]:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=12)
            row.get_style_context().add_class("list-row")

            cat = str(item.get("category") or "other")
            ic_name = {"game_iso": "gamepad", "video": "tv", "audio": "radio"}.get(cat, "files")
            is_cloud_only = bool(item.get("cloudAvailable")) and not bool(item.get("localAvailable"))
            is_both = bool(item.get("localAvailable")) and bool(item.get("cloudAvailable"))

            # Área principal clicável: clicar em cima do jogo já inicia direto em 1 clique!
            click_box = Gtk.EventBox()
            click_box.set_visible_window(False)
            click_inner = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            click_inner.pack_start(make_icon(ic_name, 20, win._icon_primary), False, False, 0)

            info = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
            top = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            nm = Gtk.Label(xalign=0)
            nm.set_markup(f"<b>{GLib.markup_escape_text(str(item.get('name') or ''))}</b>")
            nm.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
            top.pack_start(nm, False, False, 0)
            plat = str(item.get("platformLabel") or "")
            if plat:
                top.pack_start(_make_badge(plat, "badge-muted"), False, False, 0)
            top.pack_start(_make_badge(format_bytes(item.get("sizeBytes")), "badge-muted"), False, False, 0)
            if is_cloud_only:
                top.pack_start(_make_badge("100% Nuvem", "badge-syncing"), False, False, 0)
            elif is_both:
                top.pack_start(_make_badge("Local + Nuvem", "badge-ok"), False, False, 0)
            elif item.get("localAvailable"):
                top.pack_start(_make_badge("Local", "badge-ok"), False, False, 0)
            info.pack_start(top, False, False, 0)

            folder_name = str(item.get("folderName") or "Pasta")
            rec_emu = str(item.get("recommendedEmulator") or "")
            sub_parts = [f"Pasta: {folder_name}"]
            if rec_emu:
                sub_parts.append(f"Abre com {rec_emu.split(' (')[0]}")
            sub_lbl = Gtk.Label(label="  •  ".join(sub_parts), xalign=0)
            sub_lbl.get_style_context().add_class("muted")
            sub_lbl.set_ellipsize(Pango.EllipsizeMode.END)
            info.pack_start(sub_lbl, False, False, 0)

            click_inner.pack_start(info, True, True, 0)
            click_box.add(click_inner)
            click_box.set_tooltip_text("Clique para abrir este item agora")
            click_box.connect(
                "button-press-event",
                lambda _w, ev, it=item: (_do_play_one_click(it), True)[1] if ev.button == 1 else False,
            )
            row.pack_start(click_box, True, True, 0)

            acts = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            acts.set_valign(Gtk.Align.CENTER)

            play_lbl = "Jogar" if cat == "game_iso" else ("Assistir" if cat == "video" else ("Ouvir" if cat == "audio" else "Abrir"))
            b_play = make_icon_button(play_lbl, "play", "#ffffff", 13, "btn-primary")
            b_play.connect("clicked", lambda _w, it=item: _do_play_one_click(it))
            acts.pack_start(b_play, False, False, 0)

            if is_both:
                b_cloud = make_icon_button("Só Nuvem", "cloud", win._icon_text, 13, "btn")
                b_cloud.set_tooltip_text("Libera o espaço local e deixa o jogo 100% no Google Drive")
                b_cloud.connect("clicked", lambda _w, it=item: _do_make_cloud_only(it))
                acts.pack_start(b_cloud, False, False, 0)

            if item.get("localAvailable"):
                b_qr = make_icon_button("QR", "qr-code", win._icon_text, 13, "btn")
                b_qr.set_tooltip_text("Compartilhar na rede LAN com QR Code")
                b_qr.connect("clicked", lambda _w, it=item: _open_share_qr_modal(win, it))
                acts.pack_start(b_qr, False, False, 0)

            row.pack_start(acts, False, False, 0)
            files_list_box.pack_start(row, False, False, 0)
        files_list_box.show_all()

    def _render_emulators(emus: list[dict[str, Any]]) -> None:
        win._stream_emulators_cache = emus
        if not emu_list_box.get_parent():
            return
        _clear_box(emu_list_box)
        for e in emus:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            row.get_style_context().add_class("list-row")
            cat = str(e.get("category") or "emulator")
            ic = "gamepad" if cat == "emulator" else ("tv" if cat == "player" else "hard-drive")
            row.pack_start(make_icon(ic, 16, win._icon_primary if e.get("installed") else win._icon_muted), False, False, 0)

            col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            nm = Gtk.Label(xalign=0)
            nm.set_markup(f"<b>{GLib.markup_escape_text(str(e.get('name') or ''))}</b>")
            l1.pack_start(nm, False, False, 0)
            l1.pack_start(
                _make_badge("Instalado" if e.get("installed") else "Não detectado", "badge-ok" if e.get("installed") else "badge-muted"),
                False,
                False,
                0,
            )
            exts = " ".join(e.get("extensions") or [])
            if exts:
                el = Gtk.Label(label=exts, xalign=0)
                el.get_style_context().add_class("muted")
                l1.pack_start(el, False, False, 0)
            col.pack_start(l1, False, False, 0)
            if e.get("guide"):
                gl = Gtk.Label(label=str(e["guide"]), xalign=0)
                gl.get_style_context().add_class("muted")
                gl.set_line_wrap(True)
                col.pack_start(gl, False, False, 0)
            row.pack_start(col, True, True, 0)

            sample = str(e.get("sampleCommand") or "")
            if sample:
                bc = make_icon_button("Copiar comando", "copy", win._icon_text, 13, "btn")
                bc.set_valign(Gtk.Align.CENTER)
                bc.connect("clicked", lambda _w, cmd=sample: win._copy_clipboard(cmd))
                row.pack_start(bc, False, False, 0)
            emu_list_box.pack_start(row, False, False, 0)

        # Guia PS2 OPL / PCSX2 na LAN
        opl_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
        opl_box.get_style_context().add_class("folder-path-pill")
        opl_box.set_margin_top(8)
        opl_t = Gtk.Label(xalign=0)
        opl_t.set_markup("<b>Guia rápido: PCSX2 e PS2 OPL na LAN</b>")
        opl_box.pack_start(opl_t, False, False, 0)
        pcsx2_txt = guide_holder.get("pcsx2_guide") or (
            "1) Inicie o servidor de streaming acima e monte o WebDAV com rclone/GIO. "
            "2) Aponte o diretório montado na Lista de Jogos do PCSX2. "
            "3) Use Prefetch 2 MiB nos jogos da nuvem para boot instantâneo."
        )
        opl_txt = guide_holder.get("ps2_opl_lan") or (
            "Para console PlayStation 2 físico com OPL via cabo Ethernet: ative 'Expor na rede LAN', "
            "compartilhe sua pasta local sincronizada via SMB (DVD/*.iso, CD/*.iso) ou monte o WebDAV em um roteador/Raspberry Pi."
        )
        g1 = Gtk.Label(label=pcsx2_txt, xalign=0)
        g1.set_line_wrap(True)
        g1.get_style_context().add_class("muted")
        g2 = Gtk.Label(label=opl_txt, xalign=0)
        g2.set_line_wrap(True)
        g2.get_style_context().add_class("muted")
        opl_box.pack_start(g1, False, False, 0)
        opl_box.pack_start(g2, False, False, 0)
        emu_list_box.pack_start(opl_box, False, False, 0)
        emu_list_box.show_all()

    def _do_prefetch(file_id: str, file_name: str) -> None:
        win._show_notice(f"Carregando cabeçalho (2 MiB) de {file_name} no cache...")
        win._run_bg(
            lambda: win.client.prefetch_stream_file(file_id, 2 * 1024 * 1024),
            lambda res: (
                win._show_notice(
                    f"Prefetch concluído: {res.get('blocksLoaded', 0)} bloco(s) ({format_bytes(res.get('bytesLoaded'))}) prontos no cache."
                ),
                _load_status(),
            ),
        )

    def _load_status() -> None:
        win._run_bg(win.client.get_stream_status, _render_status)

    def _load_files() -> None:
        fid = win._stream_folder_filter or ""
        cat = win._stream_category or "all"
        win._run_bg(lambda: win.client.list_stream_files(fid, cat), _render_files)

    def _load_emulators() -> None:
        win._run_bg(win.client.list_stream_emulators, _render_emulators)

    def _reload_all() -> None:
        _load_status()
        _load_files()
        _load_emulators()

    def _on_start(_b: Gtk.Button) -> None:
        port = int(port_spin.get_value())
        bind_lan = lan_chk.get_active()
        pin = pin_entry.get_text().strip()
        cache_mb = int(cache_spin.get_value())
        win._run_bg(
            lambda: win.client.start_stream(port=port, bind_lan=bind_lan, pin=pin, cache_max_mb=cache_mb),
            lambda res: (
                _render_status(res),
                _load_files(),
                _load_emulators(),
                win._show_notice(f"Servidor de streaming ativo na porta {res.get('port')}."),
            ),
        )

    def _on_stop(_b: Gtk.Button) -> None:
        win._run_bg(
            win.client.stop_stream,
            lambda res: (_render_status(res), win._show_notice("Servidor de streaming parado.")),
        )

    def _on_clear_cache(_b: Gtk.Button) -> None:
        win._run_bg(
            win.client.clear_stream_cache,
            lambda res: (_render_status(res), win._show_notice("Cache de blocos de streaming limpo.")),
        )

    def _set_cat(cat_key: str) -> None:
        win._stream_category = cat_key
        for k, btn in cat_buttons.items():
            ctx = btn.get_style_context()
            ctx.remove_class("btn")
            ctx.remove_class("btn-primary")
            ctx.add_class("btn-primary" if k == cat_key else "btn")
        _load_files()

    for ck, btn in cat_buttons.items():
        btn.connect("clicked", lambda _w, k=ck: _set_cat(k))

    search_entry.connect("changed", lambda _e: _render_files(loaded_items_ref[0], store_raw=False))
    folder_combo.connect(
        "changed",
        lambda cb: (setattr(win, "_stream_folder_filter", cb.get_active_id() or ""), _load_files()),
    )
    start_btn.connect("clicked", _on_start)
    stop_btn.connect("clicked", _on_stop)
    clear_cache_btn.connect("clicked", _on_clear_cache)

    box.show_all()
    _reload_all()
    return _reload_all


def _render_gamer_live_subtab(win: Any, box: Gtk.Box) -> Callable[[], None]:
    """Renderiza Gamer Live (até 32 GB), Perfis com Saves Isolados, Snapshots, Kit Pendrive e Catálogo Livre."""
    state: dict[str, Any] = {
        "overview": {},
        "activePlayerId": "",
    }

    # --- Card 1: Biblioteca Jogos (até 32 GB) ---
    lib_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    lib_card.get_style_context().add_class("card")

    lib_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    lib_head.pack_start(make_icon("hard-drive", 18, win._icon_primary), False, False, 0)
    lib_title = Gtk.Label(label="Biblioteca Jogos (até 32 GB)", xalign=0)
    lib_title.get_style_context().add_class("card-title")
    lib_head.pack_start(lib_title, True, True, 0)
    lib_badges = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    lib_badges.pack_start(_make_badge("Carregando...", "badge-muted"), False, False, 0)
    lib_head.pack_start(lib_badges, False, False, 0)
    lib_card.pack_start(lib_head, False, False, 0)

    lib_summary_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    lib_card.pack_start(lib_summary_box, False, False, 0)

    lib_grid = Gtk.Grid()
    lib_grid.set_column_spacing(10)
    lib_grid.set_row_spacing(8)

    base_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    base_entry = Gtk.Entry()
    base_entry.set_placeholder_text("Pasta base (vazio = padrão do usuário)")
    base_entry.set_hexpand(True)
    b_pick_base = make_icon_button("Escolher...", "folder-open", win._icon_text, 13, "btn")

    def _on_pick_base(_b: Gtk.Button) -> None:
        chosen = _pick_folder_dialog(win, "Escolher pasta base para a Biblioteca Jogos")
        if chosen:
            base_entry.set_text(chosen)

    b_pick_base.connect("clicked", _on_pick_base)
    base_row.pack_start(base_entry, True, True, 0)
    base_row.pack_start(b_pick_base, False, False, 0)

    folder_name_entry = Gtk.Entry()
    folder_name_entry.set_text("Jogos")
    folder_name_entry.set_placeholder_text("Ex.: Jogos")

    init_player_entry = Gtk.Entry()
    init_player_entry.set_placeholder_text("Jogador inicial (ex.: Jogador 1)")

    register_chk = Gtk.CheckButton(label="Registrar pasta no DriveSync com limite até 32 GB")
    register_chk.set_active(True)

    lib_grid.attach(Gtk.Label(label="Pasta base:", xalign=0), 0, 0, 1, 1)
    lib_grid.attach(base_row, 1, 0, 3, 1)
    lib_grid.attach(Gtk.Label(label="Nome da pasta:", xalign=0), 0, 1, 1, 1)
    lib_grid.attach(folder_name_entry, 1, 1, 1, 1)
    lib_grid.attach(Gtk.Label(label="Jogador inicial:", xalign=0), 2, 1, 1, 1)
    lib_grid.attach(init_player_entry, 3, 1, 1, 1)
    lib_grid.attach(register_chk, 0, 2, 4, 1)
    lib_card.pack_start(lib_grid, False, False, 0)

    lib_actions = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    init_btn = make_icon_button("Inicializar Biblioteca Jogos", "hard-drive", "#ffffff", 14, "btn-primary")
    open_lib_btn = make_icon_button("Abrir pasta da biblioteca", "folder-open", win._icon_text, 14, "btn")
    open_lib_btn.set_sensitive(False)
    lib_actions.pack_start(init_btn, False, False, 0)
    lib_actions.pack_start(open_lib_btn, False, False, 0)
    lib_card.pack_start(lib_actions, False, False, 0)
    box.pack_start(lib_card, False, False, 0)

    # --- Card 2: Perfis de Jogadores (Saves Isolados) ---
    prof_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    prof_card.get_style_context().add_class("card")

    prof_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    prof_head.pack_start(make_icon("users", 18, win._icon_primary), False, False, 0)
    prof_title = Gtk.Label(label="Perfis de Jogadores (Saves Isolados)", xalign=0)
    prof_title.get_style_context().add_class("card-title")
    prof_head.pack_start(prof_title, True, True, 0)
    active_prof_badge_box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    prof_head.pack_start(active_prof_badge_box, False, False, 0)
    prof_card.pack_start(prof_head, False, False, 0)

    prof_hint = Gtk.Label(
        label="Cada perfil mantém seus saves separados em Saves/<slug>/ sem misturar progresso entre jogadores.",
        xalign=0,
    )
    prof_hint.get_style_context().add_class("muted")
    prof_hint.set_line_wrap(True)
    prof_card.pack_start(prof_hint, False, False, 0)

    profiles_list_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
    prof_card.pack_start(profiles_list_box, False, False, 0)

    add_prof_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    new_prof_entry = Gtk.Entry()
    new_prof_entry.set_placeholder_text("Nome do novo jogador (ex.: Maria, Lucas, Convidado)")
    color_combo = Gtk.ComboBoxText()
    for hex_c, c_lbl in PLAYER_AVATAR_COLORS:
        color_combo.append(hex_c, c_lbl)
    color_combo.set_active(0)
    add_prof_btn = make_icon_button("Criar Perfil", "user-plus", "#ffffff", 14, "btn-primary")
    add_prof_row.pack_start(new_prof_entry, True, True, 0)
    add_prof_row.pack_start(color_combo, False, False, 0)
    add_prof_row.pack_start(add_prof_btn, False, False, 0)
    prof_card.pack_start(add_prof_row, False, False, 0)
    box.pack_start(prof_card, False, False, 0)

    # --- Card 3: Snapshots de Save ---
    snap_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    snap_card.get_style_context().add_class("card")

    snap_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    snap_head.pack_start(make_icon("history", 18, win._icon_primary), False, False, 0)
    snap_title = Gtk.Label(label="Snapshots de Save", xalign=0)
    snap_title.get_style_context().add_class("card-title")
    snap_head.pack_start(snap_title, True, True, 0)
    snap_player_badge_box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    snap_head.pack_start(snap_player_badge_box, False, False, 0)
    snap_card.pack_start(snap_head, False, False, 0)

    snap_hint = Gtk.Label(
        label="Crie pontos de restauração datados dos saves do jogador ativo. Ao restaurar, um backup automático 'pre-restore' é criado antes.",
        xalign=0,
    )
    snap_hint.get_style_context().add_class("muted")
    snap_hint.set_line_wrap(True)
    snap_card.pack_start(snap_hint, False, False, 0)

    snap_create_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    snap_label_entry = Gtk.Entry()
    snap_label_entry.set_placeholder_text("Rótulo opcional (ex.: Antes do chefe, Capítulo 4)")
    snap_create_btn = make_icon_button("Criar Snapshot", "save", "#ffffff", 14, "btn-primary")
    snap_create_row.pack_start(snap_label_entry, True, True, 0)
    snap_create_row.pack_start(snap_create_btn, False, False, 0)
    snap_card.pack_start(snap_create_row, False, False, 0)

    snaps_list_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
    snap_card.pack_start(snaps_list_box, False, False, 0)
    box.pack_start(snap_card, False, False, 0)

    # --- Card 4: Kit Pendrive Portátil (sem root/admin) ---
    usb_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    usb_card.get_style_context().add_class("card")

    usb_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    usb_head.pack_start(make_icon("usb", 18, win._icon_primary), False, False, 0)
    usb_title = Gtk.Label(label="Kit Pendrive Portátil (sem root/admin)", xalign=0)
    usb_title.get_style_context().add_class("card-title")
    usb_head.pack_start(usb_title, True, True, 0)
    usb_card.pack_start(usb_head, False, False, 0)

    usb_sub = Gtk.Label(
        label="Gera manifesto, scripts portáteis Linux/Windows sem privilégios de administrador e cópia opcional da biblioteca inicial (seed/) e saves.",
        xalign=0,
    )
    usb_sub.get_style_context().add_class("muted")
    usb_sub.set_line_wrap(True)
    usb_card.pack_start(usb_sub, False, False, 0)

    usb_grid = Gtk.Grid()
    usb_grid.set_column_spacing(10)
    usb_grid.set_row_spacing(8)

    usb_target_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    usb_target_entry = Gtk.Entry()
    usb_target_entry.set_placeholder_text("Ex.: /run/media/usuario/PENDRIVE/DriveSync-Kit")
    usb_target_entry.set_hexpand(True)
    usb_pick_btn = make_icon_button("Escolher pasta...", "folder-open", win._icon_text, 13, "btn")

    def _on_pick_usb_dir(_b: Gtk.Button) -> None:
        chosen = _pick_folder_dialog(win, "Escolher pasta de destino para o Kit Pendrive")
        if chosen:
            usb_target_entry.set_text(chosen)

    usb_pick_btn.connect("clicked", _on_pick_usb_dir)
    usb_target_row.pack_start(usb_target_entry, True, True, 0)
    usb_target_row.pack_start(usb_pick_btn, False, False, 0)

    usb_lib_entry = Gtk.Entry()
    usb_lib_entry.set_placeholder_text("Nome da biblioteca (padrão: Jogos)")

    usb_share_entry = Gtk.Entry()
    usb_share_entry.set_placeholder_text("Código DS1 / DS-XXXX-XXXX ou link https://drive.google.com/... (opcional)")

    usb_max_gb_spin = Gtk.SpinButton.new_with_range(0, 32, 1)
    usb_max_gb_spin.set_value(4)
    usb_max_gb_spin.set_tooltip_text("Limite máximo da cópia seed/ em GB (0 = usar padrão do motor)")

    usb_grid.attach(Gtk.Label(label="Pasta de destino:", xalign=0), 0, 0, 1, 1)
    usb_grid.attach(usb_target_row, 1, 0, 3, 1)
    usb_grid.attach(Gtk.Label(label="Código / Link Drive:", xalign=0), 0, 1, 1, 1)
    usb_grid.attach(usb_share_entry, 1, 1, 3, 1)
    usb_grid.attach(Gtk.Label(label="Nome da biblioteca:", xalign=0), 0, 2, 1, 1)
    usb_grid.attach(usb_lib_entry, 1, 2, 1, 1)
    usb_grid.attach(Gtk.Label(label="Limite seed (GB):", xalign=0), 2, 2, 1, 1)
    usb_grid.attach(usb_max_gb_spin, 3, 2, 1, 1)
    usb_card.pack_start(usb_grid, False, False, 0)

    usb_opts_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=16)
    usb_seed_chk = Gtk.CheckButton(label="Incluir cópia inicial (seed/)")
    usb_seed_chk.set_active(True)
    usb_saves_chk = Gtk.CheckButton(label="Incluir saves")
    usb_saves_chk.set_active(True)
    usb_opts_row.pack_start(usb_seed_chk, False, False, 0)
    usb_opts_row.pack_start(usb_saves_chk, False, False, 0)
    usb_card.pack_start(usb_opts_row, False, False, 0)

    usb_build_btn = make_icon_button("Gerar Kit Pendrive", "usb", "#ffffff", 14, "btn-primary")
    usb_build_btn.set_halign(Gtk.Align.START)
    usb_card.pack_start(usb_build_btn, False, False, 0)

    usb_result_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    usb_card.pack_start(usb_result_box, False, False, 0)
    box.pack_start(usb_card, False, False, 0)

    # --- Card 5: Catálogo Gratuito/Open-Source & Emuladores Oficiais ---
    cat_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    cat_card.get_style_context().add_class("card")

    cat_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    cat_head.pack_start(make_icon("book-open", 18, win._icon_primary), False, False, 0)
    cat_title = Gtk.Label(label="Catálogo Gratuito/Open-Source & Emuladores Oficiais", xalign=0)
    cat_title.get_style_context().add_class("card-title")
    cat_head.pack_start(cat_title, True, True, 0)
    cat_count_box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    cat_head.pack_start(cat_count_box, False, False, 0)
    cat_card.pack_start(cat_head, False, False, 0)

    cat_note = Gtk.Label(
        label="Apenas jogos 100% gratuitos, livres/open-source e emuladores portáteis oficiais de código aberto com links diretos para seus projetos originais.",
        xalign=0,
    )
    cat_note.get_style_context().add_class("muted")
    cat_note.set_line_wrap(True)
    cat_card.pack_start(cat_note, False, False, 0)

    catalog_body_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    cat_card.pack_start(catalog_body_box, False, False, 0)
    box.pack_start(cat_card, False, False, 0)

    # --- Funções de renderização e comunicação assíncrona ---

    def _render_snapshots(snaps: list[dict[str, Any]]) -> None:
        if not snaps_list_box.get_parent():
            return
        _clear_box(snaps_list_box)
        active_pid = str(state.get("activePlayerId") or "")
        if not active_pid:
            msg = Gtk.Label(
                label="Inicialize a Biblioteca Jogos e ative um perfil de jogador para criar ou restaurar snapshots de save.",
                xalign=0,
            )
            msg.get_style_context().add_class("muted")
            msg.set_line_wrap(True)
            snaps_list_box.pack_start(msg, False, False, 4)
            snaps_list_box.show_all()
            return

        if not snaps:
            msg = Gtk.Label(
                label="Nenhum snapshot criado ainda para o jogador ativo. Use o botão acima para salvar um ponto de restauração.",
                xalign=0,
            )
            msg.get_style_context().add_class("muted")
            msg.set_line_wrap(True)
            snaps_list_box.pack_start(msg, False, False, 4)
            snaps_list_box.show_all()
            return

        for sn in snaps:
            sid = str(sn.get("id") or "")
            label_txt = str(sn.get("label") or sid or "Snapshot")
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            row.get_style_context().add_class("list-row")
            row.pack_start(make_icon("archive", 16, win._icon_primary), False, False, 0)

            col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            nl = Gtk.Label(xalign=0)
            nl.set_markup(f"<b>{GLib.markup_escape_text(label_txt)}</b>")
            l1.pack_start(nl, False, False, 0)
            l1.pack_start(
                _make_badge(
                    f"{int(sn.get('fileCount') or 0)} arq.  •  {format_bytes(sn.get('totalBytes'))}",
                    "badge-muted",
                ),
                False,
                False,
                0,
            )
            col.pack_start(l1, False, False, 0)

            meta = f"ID: {sid}  •  Criado em: {sn.get('createdAt') or '-'}"
            ml = Gtk.Label(label=meta, xalign=0)
            ml.get_style_context().add_class("muted")
            ml.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
            col.pack_start(ml, False, False, 0)
            row.pack_start(col, True, True, 0)

            b_restore = make_icon_button("Restaurar", "rotate-ccw", win._icon_text, 13, "btn")
            b_restore.set_valign(Gtk.Align.CENTER)

            def _on_restore(_w: Gtk.Button, pid: str = active_pid, snap_id: str = sid, lbl: str = label_txt) -> None:
                ok = _confirm_action(
                    win,
                    f"Restaurar snapshot '{lbl}'?",
                    "Os saves atuais do jogador ativo serão substituídos por este snapshot. "
                    "Um backup automático 'pre-restore' será criado antes da restauração para sua segurança.",
                )
                if not ok:
                    return
                win._show_notice(f"Restaurando snapshot '{lbl}'...")
                win._run_bg(
                    lambda: win.client.restore_gamer_save_snapshot(pid, snap_id),
                    lambda res: (
                        win._show_notice(
                            f"Snapshot restaurado ({int(res.get('restoredFiles') or 0)} arquivo(s)). "
                            f"Backup pre-restore criado: {res.get('backupSnapshotId') or '-'}."
                        ),
                        _load_overview(),
                    ),
                )

            b_restore.connect("clicked", _on_restore)
            row.pack_start(b_restore, False, False, 0)
            snaps_list_box.pack_start(row, False, False, 0)
        snaps_list_box.show_all()

    def _load_snapshots(player_id: str) -> None:
        if not player_id:
            _render_snapshots([])
            return
        win._run_bg(lambda: win.client.list_gamer_save_snapshots(player_id), _render_snapshots)

    def _render_usb_result(res: dict[str, Any]) -> None:
        if not usb_result_box.get_parent():
            return
        _clear_box(usb_result_box)

        kit_path = str(res.get("kitPath") or "")
        manifest_path = str(res.get("manifestPath") or "")
        scripts = res.get("scriptsCreated") or []
        binaries = res.get("binariesCopied") or []
        seed_count = int(res.get("seedFilesCopied") or 0)
        seed_bytes = int(res.get("seedBytesCopied") or 0)
        seed_skipped = int(res.get("seedSkippedCount") or 0)
        warns = res.get("warnings") or []

        panel = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
        panel.get_style_context().add_class("folder-path-pill")

        ptop = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        ptop.pack_start(make_icon("check", 16, win._icon_primary), False, False, 0)
        pt = Gtk.Label(xalign=0)
        pt.set_markup("<b>Kit Pendrive gerado com sucesso</b>")
        ptop.pack_start(pt, True, True, 0)
        if kit_path:
            b_open_kit = make_icon_button("Abrir pasta do Kit", "folder-open", win._icon_text, 13, "btn")
            b_open_kit.connect("clicked", lambda _w, p=kit_path: _open_path_in_fm(p))
            ptop.pack_start(b_open_kit, False, False, 0)
        panel.pack_start(ptop, False, False, 0)

        metrics = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
        metrics.set_homogeneous(True)
        metrics.pack_start(_make_metric_tile("Scripts criados", str(len(scripts))), True, True, 0)
        metrics.pack_start(_make_metric_tile("Binários copiados", str(len(binaries))), True, True, 0)
        metrics.pack_start(
            _make_metric_tile(
                "Arquivos seed/",
                str(seed_count),
                f"{format_bytes(seed_bytes)}" + (f" ({seed_skipped} ignorado(s))" if seed_skipped > 0 else ""),
            ),
            True,
            True,
            0,
        )
        panel.pack_start(metrics, False, False, 0)

        if kit_path:
            panel.pack_start(_make_copy_row(win, "Caminho do Kit (kitPath)", kit_path, "usb"), False, False, 0)
        if manifest_path:
            panel.pack_start(_make_copy_row(win, "Manifesto (manifestPath)", manifest_path, "files"), False, False, 0)
        if scripts:
            sl = Gtk.Label(label=f"Scripts criados: {', '.join(str(s) for s in scripts)}", xalign=0)
            sl.get_style_context().add_class("muted")
            sl.set_line_wrap(True)
            panel.pack_start(sl, False, False, 0)
        if binaries:
            bl = Gtk.Label(label=f"Binários copiados: {', '.join(str(b) for b in binaries)}", xalign=0)
            bl.get_style_context().add_class("muted")
            bl.set_line_wrap(True)
            panel.pack_start(bl, False, False, 0)

        if warns:
            wb = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
            wb.get_style_context().add_class("alert-banner")
            wt = Gtk.Label(xalign=0)
            wt.set_markup(f"<b>Avisos ({len(warns)})</b>")
            wb.pack_start(wt, False, False, 0)
            for w_txt in warns:
                wl = Gtk.Label(label=f"• {w_txt}", xalign=0)
                wl.set_line_wrap(True)
                wb.pack_start(wl, False, False, 0)
            panel.pack_start(wb, False, False, 0)

        usb_result_box.pack_start(panel, False, False, 0)
        usb_result_box.show_all()

    def _render_catalog(free_games: list[dict[str, Any]], emulators: list[dict[str, Any]]) -> None:
        if not catalog_body_box.get_parent():
            return
        _clear_box(cat_count_box)
        cat_count_box.pack_start(_make_badge(f"{len(free_games)} jogos livres", "badge-ok"), False, False, 0)
        cat_count_box.pack_start(_make_badge(f"{len(emulators)} emuladores oficiais", "badge-syncing"), False, False, 0)
        cat_count_box.show_all()

        _clear_box(catalog_body_box)

        # Sub-seção Jogos 100% Gratuitos e Open-Source
        g_hdr = Gtk.Label(xalign=0)
        g_hdr.set_markup(f"<b>Jogos 100% Gratuitos e Open-Source ({len(free_games)})</b>")
        catalog_body_box.pack_start(g_hdr, False, False, 0)

        if not free_games:
            gl = Gtk.Label(label="Nenhum item retornado pelo catálogo oficial.", xalign=0)
            gl.get_style_context().add_class("muted")
            catalog_body_box.pack_start(gl, False, False, 0)
        else:
            for item in free_games:
                row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
                row.get_style_context().add_class("list-row")
                row.pack_start(make_icon("gamepad", 16, win._icon_primary), False, False, 0)

                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nm = Gtk.Label(xalign=0)
                nm.set_markup(f"<b>{GLib.markup_escape_text(str(item.get('name') or ''))}</b>")
                l1.pack_start(nm, False, False, 0)
                if item.get("genre"):
                    l1.pack_start(_make_badge(str(item["genre"]), "badge-muted"), False, False, 0)
                if item.get("license"):
                    l1.pack_start(_make_badge(str(item["license"]), "badge-ok"), False, False, 0)
                if item.get("approxSize"):
                    l1.pack_start(_make_badge(str(item["approxSize"]), "badge-muted"), False, False, 0)
                col.pack_start(l1, False, False, 0)

                desc = str(item.get("description") or "")
                plats = ", ".join(str(p) for p in (item.get("platforms") or []))
                meta = f"{desc}  ({plats})" if plats else desc
                dl = Gtk.Label(label=meta, xalign=0)
                dl.get_style_context().add_class("muted")
                dl.set_line_wrap(True)
                col.pack_start(dl, False, False, 0)
                row.pack_start(col, True, True, 0)

                acts = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                acts.set_valign(Gtk.Align.CENTER)
                off_url = str(item.get("officialUrl") or "")
                dl_url = str(item.get("downloadUrl") or "")
                if off_url:
                    b_site = make_icon_button("Site Oficial", "external-link", win._icon_text, 13, "btn")
                    b_site.connect("clicked", lambda _w, u=off_url: _open_external_url(u))
                    acts.pack_start(b_site, False, False, 0)
                if dl_url and dl_url != off_url:
                    b_dl = make_icon_button("Download", "download", "#ffffff", 13, "btn-primary")
                    b_dl.connect("clicked", lambda _w, u=dl_url: _open_external_url(u))
                    acts.pack_start(b_dl, False, False, 0)
                row.pack_start(acts, False, False, 0)
                catalog_body_box.pack_start(row, False, False, 0)

        # Sub-seção Emuladores Oficiais Open-Source
        e_hdr = Gtk.Label(xalign=0)
        e_hdr.set_margin_top(8)
        e_hdr.set_markup(f"<b>Emuladores Portáteis Oficiais Open-Source ({len(emulators)})</b>")
        catalog_body_box.pack_start(e_hdr, False, False, 0)

        if not emulators:
            el = Gtk.Label(label="Nenhum emulador retornado pelo catálogo oficial.", xalign=0)
            el.get_style_context().add_class("muted")
            catalog_body_box.pack_start(el, False, False, 0)
        else:
            for emu in emulators:
                row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
                row.get_style_context().add_class("list-row")
                row.pack_start(make_icon("terminal", 16, win._icon_primary), False, False, 0)

                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nm = Gtk.Label(xalign=0)
                nm.set_markup(f"<b>{GLib.markup_escape_text(str(emu.get('name') or ''))}</b>")
                l1.pack_start(nm, False, False, 0)
                if emu.get("systems"):
                    l1.pack_start(_make_badge(str(emu["systems"]), "badge-syncing"), False, False, 0)
                if emu.get("license"):
                    l1.pack_start(_make_badge(str(emu["license"]), "badge-ok"), False, False, 0)
                col.pack_start(l1, False, False, 0)

                desc = str(emu.get("description") or "")
                plats = ", ".join(str(p) for p in (emu.get("platforms") or []))
                dl = Gtk.Label(label=f"{desc}  ({plats})" if plats else desc, xalign=0)
                dl.get_style_context().add_class("muted")
                dl.set_line_wrap(True)
                col.pack_start(dl, False, False, 0)

                tip = str(emu.get("portableTip") or "")
                if tip:
                    tl = Gtk.Label(label=f"Dica portátil: {tip}", xalign=0)
                    tl.get_style_context().add_class("muted")
                    tl.set_line_wrap(True)
                    col.pack_start(tl, False, False, 0)

                row.pack_start(col, True, True, 0)

                off_url = str(emu.get("officialUrl") or "")
                if off_url:
                    b_off = make_icon_button("Site Oficial", "external-link", win._icon_text, 13, "btn")
                    b_off.set_valign(Gtk.Align.CENTER)
                    b_off.connect("clicked", lambda _w, u=off_url: _open_external_url(u))
                    row.pack_start(b_off, False, False, 0)
                catalog_body_box.pack_start(row, False, False, 0)

        catalog_body_box.show_all()

    def _render_overview(ov: dict[str, Any]) -> None:
        if not lib_summary_box.get_parent():
            return
        state["overview"] = ov or {}
        initialized = bool(ov.get("initialized"))
        lib_path = str(ov.get("libraryPath") or "")
        max_bytes = int(ov.get("maxFileBytes") or LARGE_LIBRARY_MAX_BYTES)
        allow_large = bool(ov.get("allowLargeFiles"))
        profiles = ov.get("profiles") or []
        lib_files = ov.get("libraryFiles") or []
        active_pid = str(ov.get("activePlayerId") or "")
        active_pname = str(ov.get("activePlayerName") or "")
        state["activePlayerId"] = active_pid

        # Badges da biblioteca
        _clear_box(lib_badges)
        lib_badges.pack_start(
            _make_badge("Inicializada" if initialized else "Não inicializada", "badge-ok" if initialized else "badge-warning"),
            False,
            False,
            0,
        )
        if allow_large:
            lib_badges.pack_start(_make_badge("Até 32 GB", "badge-syncing"), False, False, 0)
        lib_badges.show_all()

        # Resumo da biblioteca
        _clear_box(lib_summary_box)
        metrics = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
        metrics.set_homogeneous(True)
        metrics.pack_start(
            _make_metric_tile("Status", "Pronta" if initialized else "Pendente", Path(lib_path).name if lib_path else ""),
            True,
            True,
            0,
        )
        metrics.pack_start(
            _make_metric_tile("Limite por arquivo", format_bytes(max_bytes), "Biblioteca Grande" if allow_large else "Padrão"),
            True,
            True,
            0,
        )
        metrics.pack_start(_make_metric_tile("Perfis de jogadores", str(len(profiles)), active_pname or "Nenhum ativo"), True, True, 0)
        metrics.pack_start(_make_metric_tile("Arquivos em Biblioteca/", str(len(lib_files))), True, True, 0)
        lib_summary_box.pack_start(metrics, False, False, 0)

        if lib_path:
            lib_summary_box.pack_start(_make_copy_row(win, "Caminho da Biblioteca Jogos (libraryPath)", lib_path, "folder-open"), False, False, 0)
            if not base_entry.get_text().strip():
                parent_dir = str(Path(lib_path).parent)
                if parent_dir:
                    base_entry.set_text(parent_dir)
                folder_name_entry.set_text(Path(lib_path).name or "Jogos")
            if not usb_lib_entry.get_text().strip():
                usb_lib_entry.set_text(Path(lib_path).name or "Jogos")

        if lib_files:
            exp = Gtk.Expander(label=f"Ver arquivos detectados em Biblioteca/ ({len(lib_files)})")
            exp_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            exp_box.set_margin_top(6)
            for lf in lib_files[:40]:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                r.pack_start(make_icon("disc", 14, win._icon_muted), False, False, 0)
                lbl = Gtk.Label(label=str(lf.get("relativePath") or lf.get("name") or ""), xalign=0)
                lbl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                r.pack_start(lbl, True, True, 0)
                r.pack_start(_make_badge(format_bytes(lf.get("sizeBytes")), "badge-muted"), False, False, 0)
                exp_box.pack_start(r, False, False, 0)
            exp.add(exp_box)
            lib_summary_box.pack_start(exp, False, False, 0)

        lib_summary_box.show_all()
        open_lib_btn.set_sensitive(bool(lib_path))

        # Badges do jogador ativo (cards 2 e 3)
        _clear_box(active_prof_badge_box)
        _clear_box(snap_player_badge_box)
        if active_pname:
            active_prof_badge_box.pack_start(_make_badge(f"Ativo: {active_pname}", "badge-ok"), False, False, 0)
            snap_player_badge_box.pack_start(_make_badge(f"Jogador ativo: {active_pname}", "badge-ok"), False, False, 0)
        else:
            active_prof_badge_box.pack_start(_make_badge("Nenhum perfil ativo", "badge-muted"), False, False, 0)
            snap_player_badge_box.pack_start(_make_badge("Sem jogador ativo", "badge-muted"), False, False, 0)
        active_prof_badge_box.show_all()
        snap_player_badge_box.show_all()

        # Lista de Perfis de Jogadores
        _clear_box(profiles_list_box)
        if not profiles:
            ep = Gtk.Label(
                label="Nenhum perfil criado ainda. Inicialize a Biblioteca Jogos ou crie um perfil abaixo.",
                xalign=0,
            )
            ep.get_style_context().add_class("muted")
            ep.set_line_wrap(True)
            profiles_list_box.pack_start(ep, False, False, 4)
        else:
            for prof in profiles:
                pid = str(prof.get("id") or "")
                pname = str(prof.get("name") or "Jogador")
                slug = str(prof.get("slug") or "")
                save_path = str(prof.get("savePath") or "")
                is_active = bool(prof.get("active")) or (pid != "" and pid == active_pid)

                row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
                row.get_style_context().add_class("list-row")
                row.pack_start(_make_avatar_dot(prof.get("avatarColor"), 12), False, False, 0)

                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nl = Gtk.Label(xalign=0)
                nl.set_markup(f"<b>{GLib.markup_escape_text(pname)}</b>")
                l1.pack_start(nl, False, False, 0)
                if is_active:
                    l1.pack_start(_make_badge("Ativo", "badge-ok"), False, False, 0)
                l1.pack_start(
                    _make_badge(
                        f"{int(prof.get('fileCount') or 0)} arq.  •  {format_bytes(prof.get('totalBytes'))}",
                        "badge-muted",
                    ),
                    False,
                    False,
                    0,
                )
                col.pack_start(l1, False, False, 0)

                rel_save = f"Saves/{slug}/" if slug else "Saves/"
                sub_txt = f"{rel_save}  •  {save_path}" if save_path else rel_save
                sl = Gtk.Label(label=sub_txt, xalign=0)
                sl.get_style_context().add_class("muted")
                sl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                col.pack_start(sl, False, False, 0)
                row.pack_start(col, True, True, 0)

                acts = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                acts.set_valign(Gtk.Align.CENTER)
                if save_path:
                    b_open = make_icon_button("Saves", "folder-open", win._icon_text, 13, "btn")
                    b_open.connect("clicked", lambda _w, sp=save_path: _open_path_in_fm(sp))
                    acts.pack_start(b_open, False, False, 0)

                b_act = make_icon_button("Ativar", "check", "#ffffff" if not is_active else win._icon_muted, 13, "btn-primary" if not is_active else "btn")
                b_act.set_sensitive(not is_active)
                b_act.connect(
                    "clicked",
                    lambda _w, target_id=pid, nm_p=pname: win._run_bg(
                        lambda: win.client.activate_gamer_profile(target_id),
                        lambda _: (win._show_notice(f"Perfil '{nm_p}' ativado."), _load_overview()),
                    ),
                )
                acts.pack_start(b_act, False, False, 0)

                b_rm = make_icon_button("Remover", "trash", "#f87171", 13, "btn-danger")

                def _on_rm(_w: Gtk.Button, target_id: str = pid, nm_p: str = pname, r_save: str = rel_save) -> None:
                    ok = _confirm_action(
                        win,
                        f"Remover perfil '{nm_p}'?",
                        f"O perfil será removido da lista, mas os arquivos de save em {r_save} serão preservados no disco.",
                    )
                    if not ok:
                        return
                    win._run_bg(
                        lambda: win.client.delete_gamer_profile(target_id, delete_files=False),
                        lambda _: (win._show_notice(f"Perfil '{nm_p}' removido (arquivos preservados)."), _load_overview()),
                    )

                b_rm.connect("clicked", _on_rm)
                acts.pack_start(b_rm, False, False, 0)
                row.pack_start(acts, False, False, 0)
                profiles_list_box.pack_start(row, False, False, 0)
        profiles_list_box.show_all()

        snap_create_btn.set_sensitive(bool(active_pid))
        _load_snapshots(active_pid)
        _render_catalog(ov.get("freeGames") or [], ov.get("officialEmulators") or [])

    def _load_overview() -> None:
        win._run_bg(win.client.get_gamer_overview, _render_overview)

    # --- Handlers dos botões ---

    def _on_open_lib(_b: Gtk.Button) -> None:
        lp = str((state.get("overview") or {}).get("libraryPath") or "")
        if lp:
            _open_path_in_fm(lp)

    def _on_init_library(_b: Gtk.Button) -> None:
        reg = bool(register_chk.get_active())
        payload: dict[str, Any] = {
            "registerFolder": reg,
            "kind": "personal",
            "direction": "bidirectional",
        }
        bp = base_entry.get_text().strip()
        if bp:
            payload["basePath"] = bp
        fn = folder_name_entry.get_text().strip()
        if fn:
            payload["folderName"] = fn
        pn = init_player_entry.get_text().strip()
        if pn:
            payload["playerName"] = pn
        if reg:
            payload["maxFileBytes"] = LARGE_LIBRARY_MAX_BYTES

        init_btn.set_sensitive(False)
        win._show_notice("Inicializando Biblioteca Jogos...")

        def _done(res: dict[str, Any]) -> None:
            if init_btn.get_parent():
                init_btn.set_sensitive(True)
            _render_overview(res)
            win._show_notice(f"Biblioteca Jogos inicializada em {res.get('libraryPath') or 'diretório padrão'}.")
            win._refresh_async()

        def _err(msg: str) -> None:
            if init_btn.get_parent():
                init_btn.set_sensitive(True)
            win._show_notice(msg, is_error=True)

        win._run_bg(lambda: win.client.init_gamer_library(payload), _done, _err)

    def _on_create_profile(*_args: Any) -> None:
        name = new_prof_entry.get_text().strip()
        if not name:
            win._show_notice("Informe o nome do novo jogador.", is_error=True)
            return
        color = color_combo.get_active_id() or "#3b82f6"
        add_prof_btn.set_sensitive(False)

        def _done(prof: dict[str, Any]) -> None:
            if add_prof_btn.get_parent():
                add_prof_btn.set_sensitive(True)
                new_prof_entry.set_text("")
            win._show_notice(f"Perfil '{prof.get('name') or name}' criado.")
            _load_overview()

        def _err(msg: str) -> None:
            if add_prof_btn.get_parent():
                add_prof_btn.set_sensitive(True)
            win._show_notice(msg, is_error=True)

        win._run_bg(lambda: win.client.create_gamer_profile(name, color), _done, _err)

    def _on_create_snapshot(*_args: Any) -> None:
        active_pid = str(state.get("activePlayerId") or "")
        if not active_pid:
            win._show_notice("Ative um perfil de jogador antes de criar um snapshot.", is_error=True)
            return
        label = snap_label_entry.get_text().strip()
        snap_create_btn.set_sensitive(False)
        win._show_notice("Criando snapshot de save...")

        def _done(sn: dict[str, Any]) -> None:
            if snap_create_btn.get_parent():
                snap_create_btn.set_sensitive(True)
                snap_label_entry.set_text("")
            win._show_notice(
                f"Snapshot criado ({int(sn.get('fileCount') or 0)} arquivo(s), {format_bytes(sn.get('totalBytes'))})."
            )
            _load_snapshots(active_pid)

        def _err(msg: str) -> None:
            if snap_create_btn.get_parent():
                snap_create_btn.set_sensitive(True)
            win._show_notice(msg, is_error=True)

        win._run_bg(lambda: win.client.create_gamer_save_snapshot(active_pid, label), _done, _err)

    def _on_build_usb_kit(_b: Gtk.Button) -> None:
        target_dir = usb_target_entry.get_text().strip()
        if not target_dir:
            win._show_notice("Escolha uma pasta de destino para gerar o Kit Pendrive.", is_error=True)
            return
        payload: dict[str, Any] = {
            "targetDir": target_dir,
            "includeSeed": bool(usb_seed_chk.get_active()),
            "includeSaves": bool(usb_saves_chk.get_active()),
            "includeEmulators": True,
            "includeFirmwareBios": True,
            "includeCovers": True,
            "includeNativeUI": True,
        }
        lib_name = usb_lib_entry.get_text().strip()
        if lib_name:
            payload["libraryName"] = lib_name
        code_or_link = usb_share_entry.get_text().strip()
        if code_or_link:
            if code_or_link.startswith("http://") or code_or_link.startswith("https://"):
                payload["driveLink"] = code_or_link
            else:
                payload["shareCode"] = code_or_link
        max_gb = int(usb_max_gb_spin.get_value())
        if max_gb > 0:
            payload["maxSeedBytes"] = max_gb * 1024 * 1024 * 1024

        usb_build_btn.set_sensitive(False)
        _clear_box(usb_result_box)
        usb_result_box.pack_start(Gtk.Label(label="Gerando Kit Pendrive em segundo plano...", xalign=0), False, False, 4)
        usb_result_box.show_all()
        win._show_notice("Gerando Kit Pendrive portátil em segundo plano...")

        def _done(res: dict[str, Any]) -> None:
            if usb_build_btn.get_parent():
                usb_build_btn.set_sensitive(True)
            _render_usb_result(res)
            win._show_notice(f"Kit Pendrive gerado em {res.get('kitPath') or target_dir}.")

        def _err(msg: str) -> None:
            if usb_build_btn.get_parent():
                usb_build_btn.set_sensitive(True)
            if usb_result_box.get_parent():
                _clear_box(usb_result_box)
            win._show_notice(msg, is_error=True)

        win._run_bg(lambda: win.client.build_gamer_usb_kit(payload), _done, _err)

    open_lib_btn.connect("clicked", _on_open_lib)
    init_btn.connect("clicked", _on_init_library)
    add_prof_btn.connect("clicked", _on_create_profile)
    new_prof_entry.connect("activate", _on_create_profile)
    snap_create_btn.connect("clicked", _on_create_snapshot)
    snap_label_entry.connect("activate", _on_create_snapshot)
    usb_build_btn.connect("clicked", _on_build_usb_kit)

    box.show_all()
    _load_overview()
    return _load_overview


def _open_launch_dialog(win: Any, item: dict[str, Any], emulators: list[dict[str, Any]]) -> None:
    installed = [e for e in emulators if e.get("installed") and e.get("category") in ("emulator", "player")]
    if not installed:
        win._show_notice(
            "Nenhum emulador ou player (PCSX2, DuckStation, Dolphin, PPSSPP, RetroArch, MPV, VLC) foi detectado no PATH.",
            is_error=True,
        )
        return

    ext = str(item.get("extension") or "").lower()
    # Ordena compatíveis por extensão primeiro
    installed.sort(key=lambda e: (0 if ext in [x.lower() for x in (e.get("extensions") or [])] else 1, str(e.get("name") or "")))

    dlg = Gtk.Dialog(title=f"Abrir {item.get('name', '')}", transient_for=win, modal=True)
    dlg.set_default_size(480, 240)
    dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Abrir agora", Gtk.ResponseType.OK)
    area = dlg.get_content_area()
    area.set_spacing(10)
    area.set_margin_start(18)
    area.set_margin_end(18)
    area.set_margin_top(14)

    area.pack_start(Gtk.Label(label="Escolha o emulador ou player instalado:", xalign=0), False, False, 0)
    combo = Gtk.ComboBoxText()
    for e in installed:
        compat = " (compatível)" if ext and ext in [x.lower() for x in (e.get("extensions") or [])] else ""
        combo.append(str(e["id"]), f"{e.get('name')}{compat}")
    combo.set_active(0)
    area.pack_start(combo, False, False, 0)

    target_entry = Gtk.Entry()
    default_target = str(item.get("localPath") or item.get("streamUrl") or "")
    target_entry.set_text(default_target)

    def _sync_target(_cb: Gtk.ComboBoxText) -> None:
        eid = combo.get_active_id() or ""
        chosen = next((x for x in installed if x.get("id") == eid), None)
        if chosen and chosen.get("category") == "player" and item.get("streamUrl"):
            target_entry.set_text(str(item["streamUrl"]))
        elif item.get("localPath"):
            target_entry.set_text(str(item["localPath"]))
        elif item.get("streamUrl"):
            target_entry.set_text(str(item["streamUrl"]))

    combo.connect("changed", _sync_target)
    _sync_target(combo)

    area.pack_start(Gtk.Label(label="Alvo (caminho local ou URL HTTP Byte-Range):", xalign=0), False, False, 0)
    area.pack_start(target_entry, False, False, 0)
    dlg.show_all()

    if dlg.run() == Gtk.ResponseType.OK:
        eid = combo.get_active_id() or ""
        target = target_entry.get_text().strip()
        if eid and target:
            win._run_bg(
                lambda: win.client.launch_stream_emulator(eid, target),
                lambda _: win._show_notice(f"Iniciado em '{eid}' com sucesso."),
            )
    dlg.destroy()


def _open_share_qr_modal(win: Any, item: dict[str, Any]) -> None:
    folder_id = str(item.get("folderId") or "")
    rel_path = str(item.get("relativePath") or "")
    if not folder_id or not rel_path:
        win._show_notice("Arquivo inválido para gerar link temporário.", is_error=True)
        return

    dlg = Gtk.Dialog(title=f"Link & QR Code — {item.get('name', '')}", transient_for=win, modal=True)
    dlg.set_default_size(460, 440)
    dlg.add_button("Fechar", Gtk.ResponseType.CLOSE)
    area = dlg.get_content_area()
    area.set_spacing(10)
    area.set_margin_start(18)
    area.set_margin_end(18)
    area.set_margin_top(14)

    body_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    body_box.pack_start(Gtk.Label(label="Gerando link temporário e QR Code SVG...", xalign=0), False, False, 0)
    area.pack_start(body_box, True, True, 0)

    def _on_link(res: dict[str, Any]) -> None:
        if not body_box.get_parent():
            return
        _clear_box(body_box)
        qr_svg = str(res.get("qrSvg") or "")
        qr_frame = Gtk.Box(orientation=Gtk.Orientation.VERTICAL)
        qr_frame.set_halign(Gtk.Align.CENTER)
        qr_frame.get_style_context().add_class("qr-frame")
        qr_frame.pack_start(make_svg_image(qr_svg, 210), False, False, 0)
        body_box.pack_start(qr_frame, False, False, 0)

        exp_lbl = Gtk.Label(
            label=f"Expira em: {res.get('expiresAt') or '60 min'}  •  Escaneie na mesma rede Wi-Fi/LAN.",
            xalign=0.5,
        )
        exp_lbl.get_style_context().add_class("muted")
        body_box.pack_start(exp_lbl, False, False, 0)

        lan_url = str(res.get("lanUrl") or "")
        local_url = str(res.get("url") or "")
        if lan_url:
            body_box.pack_start(_make_copy_row(win, "Link na Rede LAN (celular / TV)", lan_url, "wifi"), False, False, 0)
        if local_url:
            body_box.pack_start(_make_copy_row(win, "Link Local (127.0.0.1)", local_url, "globe"), False, False, 0)
        body_box.show_all()

    win._run_bg(
        lambda: win.client.create_stream_share_link(folder_id, rel_path, 60),
        _on_link,
        lambda err: (
            _clear_box(body_box),
            body_box.pack_start(Gtk.Label(label=f"Erro ao gerar link: {err}", xalign=0), False, False, 0),
            body_box.show_all(),
        ),
    )

    dlg.show_all()
    dlg.run()
    dlg.destroy()


# ============================================================================
# 2. ABA FERRAMENTAS (8 SUB-ABAS)
# ============================================================================


TOOLS_SUBTABS: list[tuple[str, str, str]] = [
    ("search", "Busca", "search"),
    ("duplicates", "Duplicados", "copy-check"),
    ("storage", "Espaço", "hard-drive"),
    ("quarantine", "Quarentena", "archive"),
    ("vault", "Cofre AES-256", "shield"),
    ("integrity", "Integridade & Ignore", "key"),
    ("tags", "Tags", "tag"),
    ("diagnostics", "Diagnóstico & Backup", "cpu"),
]


def render_tools_panel(win: Any, box: Gtk.Box) -> None:
    """Renderiza a aba Ferramentas com 8 sub-abas horizontais conectadas ao daemon Go."""
    _clear_box(box)
    if not hasattr(win, "_tools_subtab"):
        win._tools_subtab = "search"

    hdr = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
    trow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    trow.pack_start(make_icon("wrench", 21, win._icon_primary), False, False, 0)
    t = Gtk.Label(label="Ferramentas & Manutenção", xalign=0)
    t.get_style_context().add_class("page-title")
    trow.pack_start(t, False, False, 0)
    hdr.pack_start(trow, False, False, 0)
    sub = Gtk.Label(
        label="Busca global, limpeza de duplicados MD5, análise de espaço, quarentena, cofre AES-256-GCM e diagnóstico.",
        xalign=0,
    )
    sub.get_style_context().add_class("page-subtitle")
    sub.set_line_wrap(True)
    hdr.pack_start(sub, False, False, 0)
    box.pack_start(hdr, False, False, 0)

    # Barra horizontal de sub-abas (FlowBox para caber sem estourar 840px)
    tab_bar = Gtk.FlowBox()
    tab_bar.set_selection_mode(Gtk.SelectionMode.NONE)
    tab_bar.set_column_spacing(6)
    tab_bar.set_row_spacing(6)
    tab_bar.set_max_children_per_line(8)

    content_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)

    tab_btns: dict[str, Gtk.Button] = {}

    def _select_subtab(key: str) -> None:
        win._tools_subtab = key
        for k, b in tab_btns.items():
            ctx = b.get_style_context()
            ctx.remove_class("subtab-btn")
            ctx.remove_class("active")
            ctx.add_class("subtab-btn")
            if k == key:
                ctx.add_class("active")
        _render_active_tool_subtab(win, content_box, key)

    for key, label, icon_name in TOOLS_SUBTABS:
        active = win._tools_subtab == key
        b = make_icon_button(label, icon_name, win._icon_primary if active else win._icon_muted, 14, "subtab-btn")
        if active:
            b.get_style_context().add_class("active")
        b.connect("clicked", lambda _w, k=key: _select_subtab(k))
        tab_btns[key] = b
        tab_bar.add(b)

    box.pack_start(tab_bar, False, False, 0)
    box.pack_start(content_box, True, True, 0)
    box.show_all()

    _render_active_tool_subtab(win, content_box, win._tools_subtab)


def _render_active_tool_subtab(win: Any, box: Gtk.Box, key: str) -> None:
    _clear_box(box)
    if key == "search":
        _render_tool_search(win, box)
    elif key == "duplicates":
        _render_tool_duplicates(win, box)
    elif key == "storage":
        _render_tool_storage(win, box)
    elif key == "quarantine":
        _render_tool_quarantine(win, box)
    elif key == "vault":
        _render_tool_vault(win, box)
    elif key == "integrity":
        _render_tool_integrity(win, box)
    elif key == "tags":
        _render_tool_tags(win, box)
    elif key == "diagnostics":
        _render_tool_diagnostics(win, box)
    box.show_all()


def _render_tool_search(win: Any, box: Gtk.Box) -> None:
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.get_style_context().add_class("card")

    row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    q_entry = Gtk.Entry()
    q_entry.set_placeholder_text("Buscar por nome ou caminho em todas as pastas...")
    initial_q = getattr(win, "_pending_search_query", "")
    if initial_q:
        q_entry.set_text(initial_q)
        win._pending_search_query = ""

    ext_entry = Gtk.Entry()
    ext_entry.set_placeholder_text("Extensão (ex.: .iso)")
    ext_entry.set_width_chars(14)

    min_mb = Gtk.SpinButton.new_with_range(0, 4096, 1)
    min_mb.set_tooltip_text("Tamanho mínimo em MB")

    btn = make_icon_button("Buscar", "search", "#ffffff", 14, "btn-primary")
    row.pack_start(q_entry, True, True, 0)
    row.pack_start(ext_entry, False, False, 0)
    row.pack_start(Gtk.Label(label="Min MB:"), False, False, 0)
    row.pack_start(min_mb, False, False, 0)
    row.pack_start(btn, False, False, 0)
    card.pack_start(row, False, False, 0)

    res_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
    card.pack_start(res_box, False, False, 0)
    box.pack_start(card, False, False, 0)

    def _run_search(*_args: Any) -> None:
        q = q_entry.get_text().strip()
        ext = ext_entry.get_text().strip()
        min_bytes = int(min_mb.get_value()) * 1024 * 1024
        _clear_box(res_box)
        res_box.pack_start(Gtk.Label(label="Buscando arquivos...", xalign=0), False, False, 4)
        res_box.show_all()

        def _on_res(items: list[dict[str, Any]]) -> None:
            if not res_box.get_parent():
                return
            _clear_box(res_box)
            summary = Gtk.Label(label=f"{len(items)} resultado(s) encontrado(s).", xalign=0)
            summary.get_style_context().add_class("muted")
            res_box.pack_start(summary, False, False, 4)
            for it in items[:150]:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                r.pack_start(make_icon("files", 15, win._icon_muted), False, False, 0)
                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nm = Gtk.Label(xalign=0)
                nm.set_markup(f"<b>{GLib.markup_escape_text(str(it.get('name') or ''))}</b>")
                l1.pack_start(nm, False, False, 0)
                l1.pack_start(_make_badge(format_bytes(it.get("sizeBytes")), "badge-muted"), False, False, 0)
                src = str(it.get("source") or "local")
                src_map = {"both": ("Local + Nuvem", "badge-ok"), "synced": ("Nuvem", "badge-syncing")}
                stxt, scls = src_map.get(src, ("Local", "badge-muted"))
                l1.pack_start(_make_badge(stxt, scls), False, False, 0)
                col.pack_start(l1, False, False, 0)
                pl = Gtk.Label(label=f"{it.get('folderName', '')}  •  {it.get('relativePath', '')}", xalign=0)
                pl.get_style_context().add_class("muted")
                pl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                col.pack_start(pl, False, False, 0)
                r.pack_start(col, True, True, 0)
                lp = str(it.get("localPath") or "")
                if lp:
                    bo = make_icon_button("Abrir local", "folder-open", win._icon_text, 13, "btn")
                    bo.set_valign(Gtk.Align.CENTER)
                    bo.connect("clicked", lambda _w, p=lp: _open_path_in_fm(p))
                    r.pack_start(bo, False, False, 0)
                res_box.pack_start(r, False, False, 0)
            res_box.show_all()

        win._run_bg(lambda: win.client.search_files(q, ext, min_bytes), _on_res)

    btn.connect("clicked", _run_search)
    q_entry.connect("activate", _run_search)
    ext_entry.connect("activate", _run_search)
    if initial_q:
        _run_search()


def _render_tool_duplicates(win: Any, box: Gtk.Box) -> None:
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.get_style_context().add_class("card")

    top = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    tl = Gtk.Label(label="Detector de Duplicados por MD5", xalign=0)
    tl.get_style_context().add_class("card-title")
    top.pack_start(tl, True, True, 0)
    scan_btn = make_icon_button("Escanear duplicados", "copy-check", "#ffffff", 14, "btn-primary")
    top.pack_start(scan_btn, False, False, 0)
    card.pack_start(top, False, False, 0)

    out_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
    hint = Gtk.Label(label="Clique em 'Escanear duplicados' para encontrar arquivos idênticos entre todas as pastas conectadas.", xalign=0)
    hint.get_style_context().add_class("muted")
    hint.set_line_wrap(True)
    out_box.pack_start(hint, False, False, 0)
    card.pack_start(out_box, False, False, 0)
    box.pack_start(card, False, False, 0)

    def _scan(_b: Gtk.Button) -> None:
        _clear_box(out_box)
        out_box.pack_start(Gtk.Label(label="Calculando assinaturas MD5...", xalign=0), False, False, 4)
        out_box.show_all()

        def _on_res(data: dict[str, Any]) -> None:
            if not out_box.get_parent():
                return
            _clear_box(out_box)
            groups = data.get("groups") or []
            recl = int(data.get("totalReclaimableBytes") or 0)
            sum_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            sum_row.pack_start(_make_metric_tile("Grupos duplicados", str(len(groups))), True, True, 0)
            sum_row.pack_start(_make_metric_tile("Espaço recuperável", format_bytes(recl)), True, True, 0)
            out_box.pack_start(sum_row, False, False, 4)

            if not groups:
                ok = Gtk.Label(label="Nenhum arquivo duplicado encontrado.", xalign=0)
                ok.get_style_context().add_class("muted")
                out_box.pack_start(ok, False, False, 4)
            for grp in groups[:80]:
                grow = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
                grow.get_style_context().add_class("list-row")
                gh = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                hl = Gtk.Label(xalign=0)
                md5_short = str(grp.get("md5") or "")[:12]
                hl.set_markup(
                    f"<b>{grp.get('count', 0)} cópias</b>  •  {format_bytes(grp.get('sizeBytes'))} cada  •  "
                    f"MD5 <tt>{GLib.markup_escape_text(md5_short)}</tt>"
                )
                gh.pack_start(hl, True, True, 0)
                gh.pack_start(_make_badge(f"Recuperável: {format_bytes(grp.get('reclaimableBytes'))}", "badge-warning"), False, False, 0)
                grow.pack_start(gh, False, False, 0)
                for f in (grp.get("files") or []):
                    frow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                    fl = Gtk.Label(label=f"{f.get('folderName', '')} / {f.get('relativePath', '')}", xalign=0)
                    fl.get_style_context().add_class("muted")
                    fl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                    frow.pack_start(fl, True, True, 0)
                    lp = str(f.get("localPath") or "")
                    if lp:
                        bo = make_icon_button("Abrir", "folder-open", win._icon_text, 12, "btn")
                        bo.connect("clicked", lambda _w, p=lp: _open_path_in_fm(p))
                        frow.pack_start(bo, False, False, 0)
                    grow.pack_start(frow, False, False, 0)
                out_box.pack_start(grow, False, False, 0)
            out_box.show_all()

        win._run_bg(win.client.find_duplicates, _on_res)

    scan_btn.connect("clicked", _scan)


def _render_tool_storage(win: Any, box: Gtk.Box) -> None:
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.get_style_context().add_class("card")

    top = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    tl = Gtk.Label(label="Análise de Espaço em Disco", xalign=0)
    tl.get_style_context().add_class("card-title")
    top.pack_start(tl, True, True, 0)
    btn = make_icon_button("Analisar espaço", "hard-drive", "#ffffff", 14, "btn-primary")
    top.pack_start(btn, False, False, 0)
    card.pack_start(top, False, False, 0)

    out_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.pack_start(out_box, False, False, 0)
    box.pack_start(card, False, False, 0)

    def _run(*_args: Any) -> None:
        _clear_box(out_box)
        out_box.pack_start(Gtk.Label(label="Analisando pastas conectadas...", xalign=0), False, False, 4)
        out_box.show_all()

        def _on_res(data: dict[str, Any]) -> None:
            if not out_box.get_parent():
                return
            _clear_box(out_box)
            total_b = int(data.get("totalBytes") or 0)
            total_f = int(data.get("totalFiles") or 0)

            mrow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            mrow.pack_start(_make_metric_tile("Total ocupado", format_bytes(total_b)), True, True, 0)
            mrow.pack_start(_make_metric_tile("Arquivos analisados", str(total_f)), True, True, 0)
            out_box.pack_start(mrow, False, False, 0)

            by_folder = data.get("byFolder") or []
            if by_folder:
                out_box.pack_start(Gtk.Label(label="Por pasta conectada", xalign=0), False, False, 2)
                for fs in by_folder:
                    fb = int(fs.get("totalBytes") or 0)
                    frac = (fb / total_b) if total_b > 0 else 0.0
                    r = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
                    r.get_style_context().add_class("list-row")
                    h = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                    h.pack_start(Gtk.Label(label=f"{fs.get('folderName', '')} ({fs.get('fileCount', 0)} arq.)", xalign=0), True, True, 0)
                    h.pack_start(_make_badge(format_bytes(fb), "badge-muted"), False, False, 0)
                    r.pack_start(h, False, False, 0)
                    pb = Gtk.ProgressBar()
                    pb.set_fraction(max(0.0, min(1.0, frac)))
                    r.pack_start(pb, False, False, 0)
                    out_box.pack_start(r, False, False, 0)

            by_cat = data.get("byCategory") or []
            if by_cat:
                out_box.pack_start(Gtk.Label(label="Por categoria de arquivo", xalign=0), False, False, 4)
                for cs in by_cat:
                    cb = int(cs.get("totalBytes") or 0)
                    frac = (cb / total_b) if total_b > 0 else 0.0
                    r = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=3)
                    r.get_style_context().add_class("list-row")
                    h = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                    h.pack_start(Gtk.Label(label=f"{cs.get('category', '')} ({cs.get('fileCount', 0)} arq.)", xalign=0), True, True, 0)
                    h.pack_start(_make_badge(f"{format_bytes(cb)} ({frac * 100:.1f}%)", "badge-muted"), False, False, 0)
                    r.pack_start(h, False, False, 0)
                    pb = Gtk.ProgressBar()
                    pb.set_fraction(max(0.0, min(1.0, frac)))
                    r.pack_start(pb, False, False, 0)
                    out_box.pack_start(r, False, False, 0)

            largest = data.get("largestFiles") or []
            if largest:
                out_box.pack_start(Gtk.Label(label="Maiores arquivos", xalign=0), False, False, 4)
                for lf in largest[:25]:
                    r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                    r.get_style_context().add_class("list-row")
                    lbl = Gtk.Label(
                        label=f"{lf.get('folderName', '')} / {lf.get('relativePath', '')}",
                        xalign=0,
                    )
                    lbl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                    r.pack_start(lbl, True, True, 0)
                    r.pack_start(_make_badge(format_bytes(lf.get("sizeBytes")), "badge-warning"), False, False, 0)
                    lp = str(lf.get("localPath") or "")
                    if lp:
                        bo = make_icon_button("Abrir", "folder-open", win._icon_text, 12, "btn")
                        bo.connect("clicked", lambda _w, p=lp: _open_path_in_fm(p))
                        r.pack_start(bo, False, False, 0)
                    out_box.pack_start(r, False, False, 0)
            out_box.show_all()

        win._run_bg(win.client.analyze_storage, _on_res)

    btn.connect("clicked", _run)
    _run()


def _render_tool_quarantine(win: Any, box: Gtk.Box) -> None:
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.get_style_context().add_class("card")

    top = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    tl = Gtk.Label(label="Quarentena Segura (.DriveSync-Quarentena)", xalign=0)
    tl.get_style_context().add_class("card-title")
    top.pack_start(tl, True, True, 0)
    b_ref = make_icon_button("Atualizar", "refresh", win._icon_text, 14, "btn")
    b_purge_all = make_icon_button("Esvaziar quarentena", "trash", "#f87171", 14, "btn-danger")
    top.pack_start(b_ref, False, False, 0)
    top.pack_start(b_purge_all, False, False, 0)
    card.pack_start(top, False, False, 0)

    list_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    card.pack_start(list_box, False, False, 0)
    box.pack_start(card, False, False, 0)

    def _load(*_args: Any) -> None:
        def _on_res(items: list[dict[str, Any]]) -> None:
            if not list_box.get_parent():
                return
            _clear_box(list_box)
            b_purge_all.set_sensitive(len(items) > 0)
            if not items:
                el = Gtk.Label(label="Nenhum arquivo em quarentena no momento.", xalign=0)
                el.get_style_context().add_class("muted")
                list_box.pack_start(el, False, False, 4)
                list_box.show_all()
                return
            for it in items:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                nm = Gtk.Label(xalign=0)
                nm.set_markup(
                    f"<b>{GLib.markup_escape_text(str(it.get('fileName') or ''))}</b>  "
                    f"({format_bytes(it.get('sizeBytes'))})"
                )
                col.pack_start(nm, False, False, 0)
                sub = Gtk.Label(
                    label=f"{it.get('folderName', '')}  •  Original: {it.get('originalRelPath', '')}",
                    xalign=0,
                )
                sub.get_style_context().add_class("muted")
                sub.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                col.pack_start(sub, False, False, 0)
                r.pack_start(col, True, True, 0)

                fid = str(it.get("folderId") or "")
                qrel = str(it.get("quarantineRelPath") or "")
                b_rest = make_icon_button("Restaurar", "rotate-ccw", "#ffffff", 13, "btn-primary")
                b_rest.connect(
                    "clicked",
                    lambda _w, f=fid, q=qrel: win._run_bg(
                        lambda: win.client.restore_quarantine(f, q),
                        lambda res: (win._show_notice(f"Restaurado em: {res.get('restoredPath')}"), _load()),
                    ),
                )
                b_del = make_icon_button("Excluir", "trash", "#f87171", 13, "btn-danger")
                b_del.connect(
                    "clicked",
                    lambda _w, f=fid, q=qrel: (
                        _confirm_action(win, "Excluir item da quarentena?", "Esta ação remove o arquivo permanentemente do disco.")
                        and win._run_bg(
                            lambda: win.client.purge_quarantine(f, q),
                            lambda res: (
                                win._show_notice(f"Removido ({format_bytes(res.get('freedBytes'))} liberados)."),
                                _load(),
                            ),
                        )
                    ),
                )
                r.pack_start(b_rest, False, False, 0)
                r.pack_start(b_del, False, False, 0)
                list_box.pack_start(r, False, False, 0)
            list_box.show_all()

        win._run_bg(win.client.list_quarantine, _on_res)

    def _purge_all(_b: Gtk.Button) -> None:
        if _confirm_action(win, "Esvaziar toda a quarentena?", "Todos os arquivos em .DriveSync-Quarentena serão removidos permanentemente."):
            win._run_bg(
                lambda: win.client.purge_quarantine(),
                lambda res: (
                    win._show_notice(
                        f"Quarentena limpa: {res.get('removedCount', 0)} arquivo(s), {format_bytes(res.get('freedBytes'))} liberados."
                    ),
                    _load(),
                ),
            )

    b_ref.connect("clicked", _load)
    b_purge_all.connect("clicked", _purge_all)
    _load()


def _render_tool_vault(win: Any, box: Gtk.Box) -> None:
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.get_style_context().add_class("card")

    head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    head.pack_start(make_icon("shield", 18, win._icon_primary), False, False, 0)
    tl = Gtk.Label(label="Cofre E2E (Criptografia AES-256-GCM)", xalign=0)
    tl.get_style_context().add_class("card-title")
    head.pack_start(tl, True, True, 0)
    card.pack_start(head, False, False, 0)

    desc = Gtk.Label(
        label="Criptografe arquivos sensíveis em formato .dsvault antes de enviar para a nuvem, ou descriptografe localmente usando sua senha.",
        xalign=0,
    )
    desc.get_style_context().add_class("muted")
    desc.set_line_wrap(True)
    card.pack_start(desc, False, False, 0)

    src_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
    src_entry = Gtk.Entry()
    src_entry.set_placeholder_text("/caminho/do/arquivo (ou arquivo .dsvault)")
    src_row.pack_start(src_entry, True, True, 0)
    b_pick = make_icon_button("Escolher arquivo...", "folder-open", win._icon_text, 14, "btn")
    b_pick.connect("clicked", lambda _w: (p := _pick_file_dialog(win, "Escolher arquivo para o Cofre AES-256")) and src_entry.set_text(p))
    src_row.pack_start(b_pick, False, False, 0)

    pass_entry = Gtk.Entry()
    pass_entry.set_visibility(False)
    pass_entry.set_placeholder_text("Senha forte do cofre (mínimo recomendado: 10+ caracteres)")

    dest_entry = Gtk.Entry()
    dest_entry.set_placeholder_text("Destino opcional (deixe vazio para gerar ao lado do original)")

    for lbl_txt, widget in [
        ("Arquivo de origem:", src_row),
        ("Senha de criptografia:", pass_entry),
        ("Caminho de saída (opcional):", dest_entry),
    ]:
        card.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
        card.pack_start(widget, False, False, 0)

    result_box = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)

    def _show_vault_result(action_lbl: str, res: dict[str, Any]) -> None:
        out_p = str(res.get("outputPath") or "")
        sz = format_bytes(res.get("sizeBytes"))
        win._show_notice(f"{action_lbl}: {out_p} ({sz})")
        _clear_box(result_box)
        rl = Gtk.Label(label=f"Arquivo gerado: {out_p} ({sz})", xalign=0)
        rl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
        result_box.pack_start(rl, True, True, 0)
        if out_p:
            bo = make_icon_button("Abrir pasta", "folder-open", win._icon_text, 13, "btn")
            bo.connect("clicked", lambda _w, p=out_p: _open_path_in_fm(p))
            result_box.pack_start(bo, False, False, 0)
        result_box.show_all()

    def _run_vault(encrypt: bool) -> None:
        src = src_entry.get_text().strip()
        pw = pass_entry.get_text()
        dst = dest_entry.get_text().strip()
        if not src or not pw:
            win._show_notice("Escolha um arquivo e informe a senha do cofre.", is_error=True)
            return
        if encrypt:
            win._run_bg(
                lambda: win.client.vault_encrypt(src, pw, dst),
                lambda res: _show_vault_result("Arquivo criptografado", res),
            )
        else:
            win._run_bg(
                lambda: win.client.vault_decrypt(src, pw, dst),
                lambda res: _show_vault_result("Arquivo descriptografado", res),
            )

    btn_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    b_enc = make_icon_button("Criptografar (.dsvault)", "lock", "#ffffff", 14, "btn-primary")
    b_enc.connect("clicked", lambda _w: _run_vault(True))
    b_dec = make_icon_button("Descriptografar arquivo", "key", win._icon_text, 14, "btn")
    b_dec.connect("clicked", lambda _w: _run_vault(False))
    btn_row.pack_start(b_enc, False, False, 0)
    btn_row.pack_start(b_dec, False, False, 0)
    card.pack_start(btn_row, False, False, 2)
    card.pack_start(result_box, False, False, 0)
    box.pack_start(card, False, False, 0)


def _render_tool_integrity(win: Any, box: Gtk.Box) -> None:
    folders = win.snapshot.get("folders") or []
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=12)
    card.get_style_context().add_class("card")

    if not folders:
        card.pack_start(Gtk.Label(label="Conecte ao menos uma pasta para auditar integridade MD5 ou editar .drivesyncignore.", xalign=0), False, False, 0)
        box.pack_start(card, False, False, 0)
        return

    sel_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    sel_row.pack_start(Gtk.Label(label="Pasta:", xalign=0), False, False, 0)
    fcombo = Gtk.ComboBoxText()
    for f in folders:
        fcombo.append(str(f["id"]), str(f.get("name") or f["id"]))
    fcombo.set_active(0)
    sel_row.pack_start(fcombo, True, True, 0)
    b_verify = make_icon_button("Verificar integridade MD5", "shield", "#ffffff", 14, "btn-primary")
    sel_row.pack_start(b_verify, False, False, 0)
    card.pack_start(sel_row, False, False, 0)

    verify_out = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
    card.pack_start(verify_out, False, False, 0)

    # Editor .drivesyncignore
    ign_head = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    ign_lbl = Gtk.Label(label="Regras de exclusão (.drivesyncignore)", xalign=0)
    ign_lbl.get_style_context().add_class("card-title")
    ign_head.pack_start(ign_lbl, True, True, 0)
    b_reload_ign = make_icon_button("Recarregar", "refresh", win._icon_text, 13, "btn")
    b_save_ign = make_icon_button("Salvar .drivesyncignore", "check", "#ffffff", 13, "btn-primary")
    ign_head.pack_start(b_reload_ign, False, False, 0)
    ign_head.pack_start(b_save_ign, False, False, 0)
    card.pack_start(ign_head, False, False, 4)

    sc = Gtk.ScrolledWindow()
    sc.set_min_content_height(150)
    sc.set_policy(Gtk.PolicyType.AUTOMATIC, Gtk.PolicyType.AUTOMATIC)
    tv = Gtk.TextView()
    tv.set_monospace(True)
    tv.get_style_context().add_class("mono-code")
    sc.add(tv)
    card.pack_start(sc, False, False, 0)
    box.pack_start(card, False, False, 0)

    def _load_ignore(*_args: Any) -> None:
        fid = fcombo.get_active_id() or ""
        if not fid:
            return
        win._run_bg(
            lambda: win.client.get_folder_ignore(fid),
            lambda res: tv.get_buffer().set_text(str(res.get("content") or "")),
        )

    def _save_ignore(_b: Gtk.Button) -> None:
        fid = fcombo.get_active_id() or ""
        if not fid:
            return
        buf = tv.get_buffer()
        content = buf.get_text(buf.get_start_iter(), buf.get_end_iter(), True)
        win._run_bg(
            lambda: win.client.save_folder_ignore(fid, content),
            lambda _: win._show_notice("Regras .drivesyncignore salvas com sucesso!"),
        )

    def _run_verify(_b: Gtk.Button) -> None:
        fid = fcombo.get_active_id() or ""
        if not fid:
            return
        _clear_box(verify_out)
        verify_out.pack_start(Gtk.Label(label="Verificando hashes MD5 da pasta...", xalign=0), False, False, 4)
        verify_out.show_all()

        def _on_res(res: dict[str, Any]) -> None:
            if not verify_out.get_parent():
                return
            _clear_box(verify_out)
            mrow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
            mrow.set_homogeneous(True)
            mrow.pack_start(_make_metric_tile("Verificados", str(res.get("checkedCount", 0))), True, True, 0)
            mrow.pack_start(_make_metric_tile("Íntegros", str(res.get("okCount", 0))), True, True, 0)
            mrow.pack_start(_make_metric_tile("Modificados", str(res.get("modifiedCount", 0))), True, True, 0)
            mrow.pack_start(_make_metric_tile("Ausentes / Corrompidos", f"{res.get('missingCount', 0)} / {res.get('corruptedCount', 0)}"), True, True, 0)
            verify_out.pack_start(mrow, False, False, 0)

            issues = res.get("issues") or []
            if not issues:
                ok = Gtk.Label(label="Todos os arquivos verificados estão íntegros.", xalign=0)
                ok.get_style_context().add_class("muted")
                verify_out.pack_start(ok, False, False, 2)
            for iss in issues[:60]:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                st_str = str(iss.get("status") or "modified")
                bcls = {"corrupted": "badge-error", "missing": "badge-error", "modified": "badge-warning"}.get(st_str, "badge-muted")
                r.pack_start(_make_badge(st_str, bcls), False, False, 0)
                lbl = Gtk.Label(label=f"{iss.get('relativePath', '')} — {iss.get('detail', '')}", xalign=0)
                lbl.set_line_wrap(True)
                r.pack_start(lbl, True, True, 0)
                verify_out.pack_start(r, False, False, 0)
            verify_out.show_all()

        win._run_bg(lambda: win.client.verify_folder_integrity(fid), _on_res)

    fcombo.connect("changed", _load_ignore)
    b_reload_ign.connect("clicked", _load_ignore)
    b_save_ign.connect("clicked", _save_ignore)
    b_verify.connect("clicked", _run_verify)
    _load_ignore()


def _render_tool_tags(win: Any, box: Gtk.Box) -> None:
    folders = win.snapshot.get("folders") or []
    card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    card.get_style_context().add_class("card")

    tl = Gtk.Label(label="Tags & Favoritos (Pins)", xalign=0)
    tl.get_style_context().add_class("card-title")
    card.pack_start(tl, False, False, 0)

    grid = Gtk.Grid()
    grid.set_column_spacing(8)
    grid.set_row_spacing(8)

    fcombo = Gtk.ComboBoxText()
    for f in folders:
        fcombo.append(str(f["id"]), str(f.get("name") or f["id"]))
    if folders:
        fcombo.set_active(0)

    path_entry = Gtk.Entry()
    path_entry.set_placeholder_text("Caminho relativo (ex.: jogos/GT4.iso ou vazio para pasta)")
    tag_entry = Gtk.Entry()
    tag_entry.set_placeholder_text("Tag (ex.: ps2, trabalho, importante)")
    note_entry = Gtk.Entry()
    note_entry.set_placeholder_text("Nota opcional")
    pin_chk = Gtk.CheckButton(label="Fixar como favorito (Pin)")
    pin_chk.set_active(True)
    b_add = make_icon_button("Salvar tag", "tag", "#ffffff", 14, "btn-primary")

    grid.attach(Gtk.Label(label="Pasta:", xalign=0), 0, 0, 1, 1)
    grid.attach(fcombo, 1, 0, 1, 1)
    grid.attach(Gtk.Label(label="Caminho:", xalign=0), 2, 0, 1, 1)
    grid.attach(path_entry, 3, 0, 1, 1)
    grid.attach(Gtk.Label(label="Tag:", xalign=0), 0, 1, 1, 1)
    grid.attach(tag_entry, 1, 1, 1, 1)
    grid.attach(Gtk.Label(label="Nota:", xalign=0), 2, 1, 1, 1)
    grid.attach(note_entry, 3, 1, 1, 1)
    grid.attach(pin_chk, 0, 2, 2, 1)
    grid.attach(b_add, 3, 2, 1, 1)
    card.pack_start(grid, False, False, 0)

    list_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    card.pack_start(list_box, False, False, 0)
    box.pack_start(card, False, False, 0)

    folders_map = {str(f["id"]): str(f.get("name") or f["id"]) for f in folders}

    def _load_tags() -> None:
        def _on_res(items: list[dict[str, Any]]) -> None:
            if not list_box.get_parent():
                return
            _clear_box(list_box)
            if not items:
                el = Gtk.Label(label="Nenhuma tag ou favorito salvo ainda.", xalign=0)
                el.get_style_context().add_class("muted")
                list_box.pack_start(el, False, False, 4)
                list_box.show_all()
                return
            for item in items:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                r.pack_start(
                    make_icon("star" if item.get("pinned") else "tag", 15, win._icon_primary if item.get("pinned") else win._icon_muted),
                    False,
                    False,
                    0,
                )
                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                top = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                fname = folders_map.get(str(item.get("folderId") or ""), str(item.get("folderId") or ""))
                rp = str(item.get("relativePath") or "(pasta inteira)")
                nm = Gtk.Label(xalign=0)
                nm.set_markup(f"<b>{GLib.markup_escape_text(fname)}</b> / {GLib.markup_escape_text(rp)}")
                top.pack_start(nm, False, False, 0)
                if item.get("tag"):
                    top.pack_start(_make_badge(str(item["tag"]), "badge-syncing"), False, False, 0)
                if item.get("pinned"):
                    top.pack_start(_make_badge("Favorito", "badge-ok"), False, False, 0)
                col.pack_start(top, False, False, 0)
                if item.get("note"):
                    nl = Gtk.Label(label=str(item["note"]), xalign=0)
                    nl.get_style_context().add_class("muted")
                    col.pack_start(nl, False, False, 0)
                r.pack_start(col, True, True, 0)

                tid = str(item.get("id") or "")
                b_rm = make_icon_button("Remover", "trash", "#f87171", 13, "btn-danger")
                b_rm.connect(
                    "clicked",
                    lambda _w, i=tid: win._run_bg(
                        lambda: win.client.delete_tag(i),
                        lambda _: (win._show_notice("Tag removida."), _load_tags()),
                    ),
                )
                r.pack_start(b_rm, False, False, 0)
                list_box.pack_start(r, False, False, 0)
            list_box.show_all()

        win._run_bg(win.client.list_tags, _on_res)

    def _add_tag(_b: Gtk.Button) -> None:
        fid = fcombo.get_active_id() or ""
        if not fid:
            win._show_notice("Conecte uma pasta antes de criar tags.", is_error=True)
            return
        payload = {
            "folderId": fid,
            "relativePath": path_entry.get_text().strip(),
            "tag": tag_entry.get_text().strip(),
            "note": note_entry.get_text().strip(),
            "pinned": pin_chk.get_active(),
        }
        win._run_bg(
            lambda: win.client.save_tag(payload),
            lambda _: (
                tag_entry.set_text(""),
                note_entry.set_text(""),
                win._show_notice("Tag salva!"),
                _load_tags(),
            ),
        )

    b_add.connect("clicked", _add_tag)
    _load_tags()


def _render_tool_diagnostics(win: Any, box: Gtk.Box) -> None:
    dcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    dcard.get_style_context().add_class("card")

    top = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    top.pack_start(make_icon("cpu", 18, win._icon_primary), False, False, 0)
    tl = Gtk.Label(label="Diagnóstico ao Vivo (RAM, Runtime Go & SQLite)", xalign=0)
    tl.get_style_context().add_class("card-title")
    top.pack_start(tl, True, True, 0)
    b_ref = make_icon_button("Atualizar", "refresh", win._icon_text, 14, "btn")
    b_compact = make_icon_button("Compactar banco SQLite", "database", "#ffffff", 14, "btn-primary")
    top.pack_start(b_ref, False, False, 0)
    top.pack_start(b_compact, False, False, 0)
    dcard.pack_start(top, False, False, 0)

    diag_box = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    dcard.pack_start(diag_box, False, False, 0)
    box.pack_start(dcard, False, False, 0)

    # Backup & Restauração JSON
    bcard = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    bcard.get_style_context().add_class("card")
    bhead = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    bhead.pack_start(make_icon("download", 18, win._icon_primary), False, False, 0)
    bt = Gtk.Label(label="Backup & Restauração de Configurações (JSON sem segredos)", xalign=0)
    bt.get_style_context().add_class("card-title")
    bhead.pack_start(bt, True, True, 0)
    bcard.pack_start(bhead, False, False, 0)

    bdesc = Gtk.Label(
        label="Exporte pastas, preferências, webhooks e tags em um arquivo JSON portátil para migrar ou restaurar rapidamente.",
        xalign=0,
    )
    bdesc.get_style_context().add_class("muted")
    bdesc.set_line_wrap(True)
    bcard.pack_start(bdesc, False, False, 0)

    brow = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    b_exp = make_icon_button("Exportar backup JSON", "download", "#ffffff", 14, "btn-primary")
    b_imp = make_icon_button("Importar backup JSON", "upload", win._icon_text, 14, "btn")
    brow.pack_start(b_exp, False, False, 0)
    brow.pack_start(b_imp, False, False, 0)
    bcard.pack_start(brow, False, False, 0)
    box.pack_start(bcard, False, False, 0)

    def _load_diag(*_args: Any) -> None:
        def _on_res(d: dict[str, Any]) -> None:
            if not diag_box.get_parent():
                return
            _clear_box(diag_box)

            r1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            r1.set_homogeneous(True)
            r1.pack_start(_make_metric_tile("RAM do Daemon (RSS)", format_bytes(d.get("rssBytes")), f"Heap Go: {format_bytes(d.get('heapAllocBytes'))}"), True, True, 0)
            r1.pack_start(_make_metric_tile("Banco SQLite", format_bytes(d.get("sqliteBytes")), f"{d.get('foldersCount', 0)} pasta(s)"), True, True, 0)
            r1.pack_start(_make_metric_tile("Perfil de Memória", str(d.get("memoryProfile") or "ultra_light"), f"Modo Jogo: {'ON' if d.get('gameMode') else 'OFF'}"), True, True, 0)
            r1.pack_start(_make_metric_tile("Uptime", _format_uptime(d.get("uptimeSeconds")), f"Goroutines: {d.get('numGoroutines', 0)} • CPUs: {d.get('numCpu', 0)}"), True, True, 0)
            diag_box.pack_start(r1, False, False, 0)

            info = Gtk.Label(
                label=(
                    f"Versão daemon: v{d.get('version', '')} ({d.get('os', '')}/{d.get('arch', '')}, {d.get('goVersion', '')})\n"
                    f"SQLite: {d.get('sqlitePath', '')}\n"
                    f"Cache de streaming: {format_bytes(d.get('streamCacheBytes'))}  •  "
                    f"Streaming: {'Ativo' if d.get('streamRunning') else 'Parado'}  •  "
                    f"Quiet Hours: {'Ativo' if d.get('quietHoursActive') else 'Inativo'}"
                ),
                xalign=0,
            )
            info.get_style_context().add_class("muted")
            info.set_line_wrap(True)
            info.set_selectable(True)
            diag_box.pack_start(info, False, False, 2)
            diag_box.show_all()

        win._run_bg(win.client.get_diagnostics, _on_res)

    def _compact(_b: Gtk.Button) -> None:
        win._run_bg(
            win.client.compact_database,
            lambda res: (
                win._show_notice(
                    f"Banco SQLite compactado: {format_bytes(res.get('beforeBytes'))} -> {format_bytes(res.get('afterBytes'))} "
                    f"({format_bytes(res.get('savedBytes'))} economizados)."
                ),
                _load_diag(),
            ),
        )

    def _do_export(_b: Gtk.Button) -> None:
        dest = _pick_file_dialog(win, "Salvar backup de configurações", save=True, default_name="drivesync-backup.json")
        if not dest:
            return
        win._run_bg(
            win.client.export_backup,
            lambda data: (
                Path(dest).write_text(json.dumps(data, indent=2, ensure_ascii=False), encoding="utf-8"),
                win._show_notice(f"Backup exportado com sucesso para {dest}"),
            ),
        )

    def _do_import(_b: Gtk.Button) -> None:
        src = _pick_file_dialog(win, "Escolher arquivo JSON de backup", save=False)
        if not src:
            return
        try:
            payload = json.loads(Path(src).read_text(encoding="utf-8"))
        except Exception as exc:
            win._show_notice(f"Falha ao ler JSON de backup: {exc}", is_error=True)
            return
        win._run_bg(
            lambda: win.client.import_backup(payload),
            lambda res: (
                win._show_notice(f"Backup importado com sucesso: {res.get('imported', {})}"),
                win._refresh_async(),
            ),
        )

    b_ref.connect("clicked", _load_diag)
    b_compact.connect("clicked", _compact)
    b_exp.connect("clicked", _do_export)
    b_imp.connect("clicked", _do_import)
    _load_diag()


# ============================================================================
# 3. SEÇÃO ESTENDIDA DA ABA SERVIÇOS (Multi-Nuvem, Rclone, Rede/Tailscale, Webhooks)
# ============================================================================

PROVIDER_LABELS: dict[str, str] = {
    "gitlab": "GitLab",
    "s3": "S3 / Cloudflare R2 / MinIO / B2",
    "webdav": "WebDAV / Nextcloud / ownCloud",
    "dropbox": "Dropbox",
    "onedrive": "Microsoft OneDrive",
    "sftp_lan": "SFTP / Servidor LAN",
}


def render_external_services_section(win: Any, box: Gtk.Box) -> None:
    """Adiciona Conectores Multi-Nuvem, Rclone, Interfaces LAN/Tailscale e Webhooks na aba Serviços."""
    # 1) Conectores Multi-Nuvem
    ext_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    ext_card.get_style_context().add_class("card")

    ehdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    ehdr.pack_start(make_icon("globe", 18, win._icon_primary), False, False, 0)
    et = Gtk.Label(label="Conectores Multi-Nuvem (GitLab, S3/R2/MinIO/B2, WebDAV, Dropbox, OneDrive, SFTP)", xalign=0)
    et.get_style_context().add_class("card-title")
    et.set_line_wrap(True)
    ehdr.pack_start(et, True, True, 0)
    b_add_ext = make_icon_button("Adicionar conector", "plus", "#ffffff", 14, "btn-primary")
    ehdr.pack_start(b_add_ext, False, False, 0)
    ext_card.pack_start(ehdr, False, False, 0)

    ext_list = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    ext_card.pack_start(ext_list, False, False, 0)
    box.pack_start(ext_card, False, False, 0)

    # 2) Remotes Rclone detectados
    rc_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    rc_card.get_style_context().add_class("card")
    rhdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    rhdr.pack_start(make_icon("terminal", 18, win._icon_primary), False, False, 0)
    rt = Gtk.Label(label="Remotes Rclone Detectados", xalign=0)
    rt.get_style_context().add_class("card-title")
    rhdr.pack_start(rt, True, True, 0)
    rc_card.pack_start(rhdr, False, False, 0)
    rc_list = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    rc_card.pack_start(rc_list, False, False, 0)
    box.pack_start(rc_card, False, False, 0)

    # 3) Interfaces de Rede LAN & Tailscale Mesh
    net_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    net_card.get_style_context().add_class("card")
    nhdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    nhdr.pack_start(make_icon("wifi", 18, win._icon_primary), False, False, 0)
    nt = Gtk.Label(label="Interfaces de Rede Local (LAN) & Mesh VPN (Tailscale / ZeroTier)", xalign=0)
    nt.get_style_context().add_class("card-title")
    nhdr.pack_start(nt, True, True, 0)
    net_card.pack_start(nhdr, False, False, 0)
    net_list = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    net_card.pack_start(net_list, False, False, 0)
    box.pack_start(net_card, False, False, 0)

    # 4) Webhooks (Discord, Slack, Telegram, Custom)
    wh_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=10)
    wh_card.get_style_context().add_class("card")
    whdr = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    whdr.pack_start(make_icon("bell", 18, win._icon_primary), False, False, 0)
    wt = Gtk.Label(label="Webhooks & Notificações (Discord, Slack, Telegram, Custom)", xalign=0)
    wt.get_style_context().add_class("card-title")
    whdr.pack_start(wt, True, True, 0)
    b_add_wh = make_icon_button("Adicionar webhook", "plus", "#ffffff", 14, "btn-primary")
    whdr.pack_start(b_add_wh, False, False, 0)
    wh_card.pack_start(whdr, False, False, 0)
    wh_list = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=4)
    wh_card.pack_start(wh_list, False, False, 0)
    box.pack_start(wh_card, False, False, 0)

    def _load_external() -> None:
        def _on_res(items: list[dict[str, Any]]) -> None:
            if not ext_list.get_parent():
                return
            _clear_box(ext_list)
            if not items:
                el = Gtk.Label(
                    label="Nenhum conector externo configurado ainda. Clique em 'Adicionar conector' para integrar S3, WebDAV/Nextcloud, GitLab, Dropbox, OneDrive ou SFTP.",
                    xalign=0,
                )
                el.get_style_context().add_class("muted")
                el.set_line_wrap(True)
                ext_list.pack_start(el, False, False, 4)
                ext_list.show_all()
                return
            for svc in items:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nm = Gtk.Label(xalign=0)
                nm.set_markup(f"<b>{GLib.markup_escape_text(str(svc.get('name') or ''))}</b>")
                l1.pack_start(nm, False, False, 0)
                prov = str(svc.get("provider") or "")
                l1.pack_start(_make_badge(PROVIDER_LABELS.get(prov, prov.upper()), "badge-muted"), False, False, 0)
                if svc.get("lastTestedAt"):
                    l1.pack_start(
                        _make_badge("OK" if svc.get("lastTestOk") else "Falha", "badge-ok" if svc.get("lastTestOk") else "badge-error"),
                        False,
                        False,
                        0,
                    )
                col.pack_start(l1, False, False, 0)

                details = [x for x in [svc.get("endpoint"), svc.get("bucket"), svc.get("username"), svc.get("lastTestMsg")] if x]
                dl = Gtk.Label(label="  •  ".join(str(x) for x in details) or "Configurado com credenciais cifradas", xalign=0)
                dl.get_style_context().add_class("muted")
                dl.set_ellipsize(Pango.EllipsizeMode.END)
                col.pack_start(dl, False, False, 0)
                r.pack_start(col, True, True, 0)

                sid = str(svc.get("id") or "")
                b_test = make_icon_button("Testar conexão", "zap", win._icon_text, 13, "btn")
                b_test.connect(
                    "clicked",
                    lambda _w, s=svc: win._run_bg(
                        lambda: win.client.test_external_service({"id": s.get("id"), "provider": s.get("provider")}),
                        lambda res: (
                            win._show_notice(
                                f"[{res.get('provider')}] {res.get('message')} ({res.get('latencyMs', 0)} ms)",
                                is_error=not bool(res.get("ok")),
                            ),
                            _load_external(),
                        ),
                    ),
                )
                b_rm = make_icon_button("Remover", "trash", "#f87171", 13, "btn-danger")
                b_rm.connect(
                    "clicked",
                    lambda _w, i=sid: win._run_bg(
                        lambda: win.client.delete_external_service(i),
                        lambda _: (win._show_notice("Conector removido."), _load_external()),
                    ),
                )
                r.pack_start(b_test, False, False, 0)
                r.pack_start(b_rm, False, False, 0)
                ext_list.pack_start(r, False, False, 0)
            ext_list.show_all()

        win._run_bg(win.client.list_external_services, _on_res)

    def _load_rclone() -> None:
        def _on_res(data: dict[str, Any]) -> None:
            if not rc_list.get_parent():
                return
            _clear_box(rc_list)
            conf_path = str(data.get("configPath") or "")
            remotes = data.get("remotes") or []
            if conf_path:
                pl = Gtk.Label(label=f"Configuração: {conf_path}", xalign=0)
                pl.get_style_context().add_class("muted")
                rc_list.pack_start(pl, False, False, 2)
            if not remotes:
                el = Gtk.Label(label="Nenhum remote encontrado em rclone.conf.", xalign=0)
                el.get_style_context().add_class("muted")
                rc_list.pack_start(el, False, False, 2)
            for rem in remotes:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                rname = str(rem.get("name") or "")
                rtype = str(rem.get("type") or "")
                nl = Gtk.Label(xalign=0)
                nl.set_markup(f"<b>{GLib.markup_escape_text(rname)}:</b>")
                r.pack_start(nl, False, False, 0)
                r.pack_start(_make_badge(rtype, "badge-syncing"), False, False, 0)
                r.pack_start(Gtk.Box(), True, True, 0)
                if rtype.lower() == "drive":
                    bi = make_icon_button("Importar conta Google", "cloud", win._icon_text, 13, "btn")
                    bi.connect(
                        "clicked",
                        lambda _w, rn=rname: win._run_bg(
                            lambda: win.client.import_rclone(rn),
                            lambda _: (win._show_notice(f"Remote '{rn}' importado!"), win._refresh_async()),
                        ),
                    )
                    r.pack_start(bi, False, False, 0)
                rc_list.pack_start(r, False, False, 0)
            rc_list.show_all()

        win._run_bg(win.client.list_rclone_remotes, _on_res)

    def _load_network() -> None:
        def _on_res(data: dict[str, Any]) -> None:
            if not net_list.get_parent():
                return
            _clear_box(net_list)
            ifaces = data.get("interfaces") or []
            if not ifaces:
                el = Gtk.Label(label="Nenhuma interface LAN ou VPN detectada.", xalign=0)
                el.get_style_context().add_class("muted")
                net_list.pack_start(el, False, False, 2)
            for nic in ifaces:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                ip = str(nic.get("ip") or "")
                kind = str(nic.get("kind") or "lan")
                is_mesh = bool(nic.get("isMesh"))
                lbl = Gtk.Label(xalign=0)
                lbl.set_markup(f"<b>{GLib.markup_escape_text(str(nic.get('name') or ''))}</b>  •  <tt>{GLib.markup_escape_text(ip)}</tt>")
                r.pack_start(lbl, True, True, 0)
                r.pack_start(_make_badge(f"{kind.upper()} Mesh" if is_mesh else kind.upper(), "badge-syncing" if is_mesh else "badge-ok"), False, False, 0)
                bc = make_icon_button("Copiar IP", "copy", win._icon_text, 12, "btn")
                bc.connect("clicked", lambda _w, v=ip: win._copy_clipboard(v))
                r.pack_start(bc, False, False, 0)
                net_list.pack_start(r, False, False, 0)
            net_list.show_all()

        win._run_bg(win.client.list_network_interfaces, _on_res)

    def _load_webhooks() -> None:
        def _on_res(items: list[dict[str, Any]]) -> None:
            if not wh_list.get_parent():
                return
            _clear_box(wh_list)
            if not items:
                el = Gtk.Label(label="Nenhum webhook configurado. Receba alertas de sync, conflitos e MRs no Discord, Slack ou Telegram.", xalign=0)
                el.get_style_context().add_class("muted")
                el.set_line_wrap(True)
                wh_list.pack_start(el, False, False, 4)
                wh_list.show_all()
                return
            for wh in items:
                r = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
                r.get_style_context().add_class("list-row")
                col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
                l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
                nm = Gtk.Label(xalign=0)
                nm.set_markup(f"<b>{GLib.markup_escape_text(str(wh.get('name') or 'Webhook'))}</b>")
                l1.pack_start(nm, False, False, 0)
                l1.pack_start(_make_badge(str(wh.get("provider") or "custom").upper(), "badge-muted"), False, False, 0)
                col.pack_start(l1, False, False, 0)
                evs = ", ".join(wh.get("events") or ["todos"])
                ul = Gtk.Label(label=f"{wh.get('url', '')}  •  Eventos: {evs}", xalign=0)
                ul.get_style_context().add_class("muted")
                ul.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                col.pack_start(ul, False, False, 0)
                r.pack_start(col, True, True, 0)

                wid = str(wh.get("id") or "")
                b_test = make_icon_button("Testar", "zap", win._icon_text, 13, "btn")
                b_test.connect(
                    "clicked",
                    lambda _w, w_obj=wh: win._run_bg(
                        lambda: win.client.test_webhook(w_obj),
                        lambda _: win._show_notice(f"Webhook '{w_obj.get('name')}' disparado com sucesso!"),
                    ),
                )
                b_rm = make_icon_button("Remover", "trash", "#f87171", 13, "btn-danger")
                b_rm.connect(
                    "clicked",
                    lambda _w, i=wid: win._run_bg(
                        lambda: win.client.delete_webhook(i),
                        lambda _: (win._show_notice("Webhook removido."), _load_webhooks()),
                    ),
                )
                r.pack_start(b_test, False, False, 0)
                r.pack_start(b_rm, False, False, 0)
                wh_list.pack_start(r, False, False, 0)
            wh_list.show_all()

        win._run_bg(win.client.list_webhooks, _on_res)

    b_add_ext.connect("clicked", lambda _w: _open_add_external_service_dialog(win, _load_external))
    b_add_wh.connect("clicked", lambda _w: _open_add_webhook_dialog(win, _load_webhooks))

    _load_external()
    _load_rclone()
    _load_network()
    _load_webhooks()


def _open_add_external_service_dialog(win: Any, on_saved: Callable[[], None]) -> None:
    dlg = Gtk.Dialog(title="Adicionar Conector Multi-Nuvem", transient_for=win, modal=True)
    dlg.set_default_size(520, 440)
    dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Salvar conector", Gtk.ResponseType.OK)
    area = dlg.get_content_area()
    area.set_spacing(8)
    area.set_margin_start(18)
    area.set_margin_end(18)
    area.set_margin_top(14)

    prov_combo = Gtk.ComboBoxText()
    for key, label in PROVIDER_LABELS.items():
        prov_combo.append(key, label)
    prov_combo.set_active_id("s3")

    name_entry = Gtk.Entry()
    name_entry.set_placeholder_text("Ex.: Cloudflare R2, Nextcloud Casa, GitLab Trabalho")
    endpoint_entry = Gtk.Entry()
    endpoint_entry.set_placeholder_text("URL / Host (ex.: https://s3.amazonaws.com ou 192.168.1.50)")
    region_entry = Gtk.Entry()
    region_entry.set_placeholder_text("Região (ex.: auto, us-east-1)")
    bucket_entry = Gtk.Entry()
    bucket_entry.set_placeholder_text("Bucket (para S3 / R2 / MinIO / B2)")
    user_entry = Gtk.Entry()
    user_entry.set_placeholder_text("Usuário (para WebDAV / SFTP)")
    ak_entry = Gtk.Entry()
    ak_entry.set_placeholder_text("Access Key ID (para S3)")
    secret_entry = Gtk.Entry()
    secret_entry.set_visibility(False)
    secret_entry.set_placeholder_text("Token / Senha / Secret Access Key")
    port_spin = Gtk.SpinButton.new_with_range(0, 65535, 1)
    port_spin.set_value(22)

    for lbl_txt, widget in [
        ("Provedor:", prov_combo),
        ("Nome de exibição:", name_entry),
        ("Endpoint / URL / Host:", endpoint_entry),
        ("Região (S3):", region_entry),
        ("Bucket (S3):", bucket_entry),
        ("Usuário (WebDAV / SFTP):", user_entry),
        ("Access Key (S3):", ak_entry),
        ("Token / Senha / Secret Key:", secret_entry),
        ("Porta (SFTP, padrão 22):", port_spin),
    ]:
        area.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
        area.pack_start(widget, False, False, 0)

    dlg.show_all()
    if dlg.run() == Gtk.ResponseType.OK:
        prov = prov_combo.get_active_id() or "s3"
        payload: dict[str, Any] = {
            "provider": prov,
            "name": name_entry.get_text().strip() or PROVIDER_LABELS.get(prov, prov),
            "endpoint": endpoint_entry.get_text().strip(),
            "region": region_entry.get_text().strip(),
            "bucket": bucket_entry.get_text().strip(),
            "username": user_entry.get_text().strip(),
            "accessKey": ak_entry.get_text().strip(),
            "secret": secret_entry.get_text().strip(),
            "enabled": True,
        }
        if prov == "sftp_lan":
            payload["port"] = int(port_spin.get_value())
        win._run_bg(
            lambda: win.client.save_external_service(payload),
            lambda _: (win._show_notice("Conector salvo (credenciais cifradas em AES-256-GCM)."), on_saved()),
        )
    dlg.destroy()


def _open_add_webhook_dialog(win: Any, on_saved: Callable[[], None]) -> None:
    dlg = Gtk.Dialog(title="Adicionar Webhook", transient_for=win, modal=True)
    dlg.set_default_size(490, 320)
    dlg.add_buttons("Cancelar", Gtk.ResponseType.CANCEL, "Salvar webhook", Gtk.ResponseType.OK)
    area = dlg.get_content_area()
    area.set_spacing(8)
    area.set_margin_start(18)
    area.set_margin_end(18)
    area.set_margin_top(14)

    prov_combo = Gtk.ComboBoxText()
    prov_combo.append("discord", "Discord")
    prov_combo.append("slack", "Slack")
    prov_combo.append("telegram", "Telegram Bot")
    prov_combo.append("custom", "Webhook HTTP Custom (JSON)")
    prov_combo.set_active_id("discord")

    name_entry = Gtk.Entry()
    name_entry.set_placeholder_text("Ex.: Alertas DriveSync no Discord")
    url_entry = Gtk.Entry()
    url_entry.set_placeholder_text("https://discord.com/api/webhooks/... ou URL da API Telegram")
    chat_entry = Gtk.Entry()
    chat_entry.set_placeholder_text("Chat ID (somente para Telegram)")

    for lbl_txt, widget in [
        ("Plataforma:", prov_combo),
        ("Nome:", name_entry),
        ("URL do Webhook / Bot:", url_entry),
        ("Chat ID (Telegram opcional):", chat_entry),
    ]:
        area.pack_start(Gtk.Label(label=lbl_txt, xalign=0), False, False, 0)
        area.pack_start(widget, False, False, 0)

    dlg.show_all()
    if dlg.run() == Gtk.ResponseType.OK:
        url = url_entry.get_text().strip()
        if url:
            payload = {
                "provider": prov_combo.get_active_id() or "discord",
                "name": name_entry.get_text().strip() or "Webhook DriveSync",
                "url": url,
                "chatId": chat_entry.get_text().strip(),
                "events": ["sync", "conflict", "merge", "error"],
                "enabled": True,
            }
            win._run_bg(
                lambda: win.client.save_webhook(payload),
                lambda _: (win._show_notice("Webhook salvo!"), on_saved()),
            )
    dlg.destroy()


# ============================================================================
# 4. PALETA DE COMANDOS (Ctrl+K)
# ============================================================================


def open_command_palette(win: Any) -> None:
    """Abre a Paleta de Comandos rápida (Ctrl+K) com filtro instantâneo."""
    dlg = Gtk.Dialog(title="Paleta de Comandos", transient_for=win, modal=True)
    dlg.set_default_size(560, 420)
    area = dlg.get_content_area()
    area.set_spacing(10)
    area.set_margin_start(14)
    area.set_margin_end(14)
    area.set_margin_top(12)
    area.set_margin_bottom(12)

    search_row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=8)
    search_row.pack_start(make_icon("search", 16, win._icon_primary), False, False, 0)
    entry = Gtk.Entry()
    entry.set_placeholder_text("Ir para aba, executar ação ou digitar termo para buscar arquivos...")
    search_row.pack_start(entry, True, True, 0)
    area.pack_start(search_row, False, False, 0)

    sc = Gtk.ScrolledWindow()
    sc.set_policy(Gtk.PolicyType.NEVER, Gtk.PolicyType.AUTOMATIC)
    listbox = Gtk.ListBox()
    listbox.set_selection_mode(Gtk.SelectionMode.SINGLE)
    sc.add(listbox)
    area.pack_start(sc, True, True, 0)

    game_on = bool((win.snapshot.get("settings") or {}).get("gameMode", False))

    def _jump_tool(subtab: str) -> None:
        win._tools_subtab = subtab
        win._switch_tab("tools")

    actions: list[tuple[str, str, str, Callable[[], None]]] = [
        ("Ir para Pastas", "folders sync pasta", "folder-sync", lambda: win._switch_tab("folders")),
        ("Ir para Grafo & Branches", "grafo branch commit merge erd", "git-branch", lambda: win._switch_tab("graph")),
        ("Ir para Streaming & Jogos", "stream ps2 iso webdav emulador pcsx2 qr", "gamepad", lambda: (setattr(win, "_stream_subtab", "streaming"), win._switch_tab("stream"))),
        ("Ir para Gamer Live, Saves & Pendrive", "gamer live saves perfil snapshot pendrive usb 32gb catalogo livre", "usb", lambda: (setattr(win, "_stream_subtab", "gamer"), win._switch_tab("stream"))),
        ("Ir para Ferramentas", "tools busca duplicados espaco cofre", "wrench", lambda: win._switch_tab("tools")),
        ("Ir para Serviços & Integrações", "servicos github s3 rclone tailscale webhook", "layers", lambda: win._switch_tab("services")),
        ("Ir para Meus Dispositivos", "dispositivos remetentes pessoas", "users", lambda: win._switch_tab("devices")),
        ("Ir para Atividade & Bloqueios", "atividade historico 4gb", "activity", lambda: win._switch_tab("activity")),
        ("Ir para Configurações", "configuracoes banda quiet hours memoria", "settings", lambda: win._switch_tab("settings")),
        ("Sincronizar todas as pastas agora", "sync all atualizar tudo", "refresh", win._handle_refresh_all),
        (
            "Desativar Modo Jogo" if game_on else "Ativar Modo Jogo",
            "game mode jogo pausar",
            "gamepad",
            win._toggle_game_mode,
        ),
        (
            "Iniciar servidor de Streaming",
            "stream start webdav",
            "play",
            lambda: (
                win._switch_tab("stream"),
                win._run_bg(
                    lambda: win.client.start_stream(),
                    lambda res: (win._show_notice(f"Streaming iniciado na porta {res.get('port')}."), win._render_current_tab()),
                ),
            ),
        ),
        ("Abrir Busca Global de Arquivos", "search buscar encontrar", "search", lambda: _jump_tool("search")),
        ("Escanear Duplicados MD5", "duplicates duplicados md5", "copy-check", lambda: _jump_tool("duplicates")),
        ("Analisar Espaço em Disco", "storage espaco disco", "hard-drive", lambda: _jump_tool("storage")),
        ("Abrir Quarentena", "quarantine quarentena restaurar", "archive", lambda: _jump_tool("quarantine")),
        ("Abrir Cofre AES-256-GCM", "vault cofre criptografar", "shield", lambda: _jump_tool("vault")),
        ("Integridade MD5 & .drivesyncignore", "verify ignore md5", "key", lambda: _jump_tool("integrity")),
        ("Abrir Tags & Favoritos", "tags pins favoritos", "tag", lambda: _jump_tool("tags")),
        ("Diagnóstico ao vivo & Backup JSON", "diagnostics ram sqlite backup", "cpu", lambda: _jump_tool("diagnostics")),
        ("Compactar banco SQLite agora", "compact vacuum sqlite", "database", lambda: win._run_bg(win.client.compact_database, lambda r: win._show_notice(f"SQLite compactado ({format_bytes(r.get('savedBytes'))} economizados)."))),
        ("Conectar nova pasta", "conectar nova pasta wizard", "plus", win._open_connect_folder_wizard),
        ("Alternar tema Claro / Escuro", "tema dark light", "moon", lambda: win._toggle_theme(None)),
    ]

    row_callbacks: dict[Gtk.ListBoxRow, Callable[[], None]] = {}

    def _populate(query: str) -> None:
        for child in list(listbox.get_children()):
            listbox.remove(child)
            child.destroy()
        row_callbacks.clear()

        q = query.strip().lower()
        for title, keywords, icon_name, cb in actions:
            if not q or q in title.lower() or q in keywords:
                lbr = Gtk.ListBoxRow()
                h = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
                h.set_margin_top(6)
                h.set_margin_bottom(6)
                h.set_margin_start(8)
                h.set_margin_end(8)
                h.pack_start(make_icon(icon_name, 15, win._icon_primary), False, False, 0)
                h.pack_start(Gtk.Label(label=title, xalign=0), True, True, 0)
                lbr.add(h)
                listbox.add(lbr)
                row_callbacks[lbr] = cb

        if len(q) >= 2:
            lbr = Gtk.ListBoxRow()
            h = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            h.set_margin_top(6)
            h.set_margin_bottom(6)
            h.set_margin_start(8)
            h.set_margin_end(8)
            h.pack_start(make_icon("search", 15, win._icon_primary), False, False, 0)
            h.pack_start(Gtk.Label(label=f'Buscar "{query.strip()}" em todas as pastas conectadas', xalign=0), True, True, 0)
            lbr.add(h)
            listbox.add(lbr)
            term = query.strip()

            def _do_file_search(t: str = term) -> None:
                win._pending_search_query = t
                win._tools_subtab = "search"
                win._switch_tab("tools")

            row_callbacks[lbr] = _do_file_search

        listbox.show_all()
        first = listbox.get_row_at_index(0)
        if first is not None:
            listbox.select_row(first)

    def _execute_selected(*_args: Any) -> None:
        row = listbox.get_selected_row()
        cb = row_callbacks.get(row) if row is not None else None
        dlg.destroy()
        if cb:
            cb()

    def _on_key(_w: Gtk.Widget, ev: Gdk.EventKey) -> bool:
        if ev.keyval == Gdk.KEY_Escape:
            dlg.destroy()
            return True
        if ev.keyval in (Gdk.KEY_Down, Gdk.KEY_Up):
            cur = listbox.get_selected_row()
            idx = cur.get_index() if cur is not None else 0
            nxt = listbox.get_row_at_index(idx + (1 if ev.keyval == Gdk.KEY_Down else -1))
            if nxt is not None:
                listbox.select_row(nxt)
            return True
        return False

    entry.connect("changed", lambda e: _populate(e.get_text()))
    entry.connect("activate", _execute_selected)
    listbox.connect("row-activated", lambda _lb, _row: _execute_selected())
    dlg.connect("key-press-event", _on_key)

    _populate("")
    dlg.show_all()
    entry.grab_focus()
    dlg.run()
    if dlg.get_visible():
        dlg.destroy()


def render_emulators_panel(win: Any, box: Gtk.Box) -> None:
    """Aba dedicada e leve de Emuladores & BIOS para a edição IFCloud (Jogos Plug & Play)."""
    import subprocess as _sp

    _clear_box(box)

    header = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
    t_col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
    t = Gtk.Label(label="Emuladores & BIOS", xalign=0)
    t.get_style_context().add_class("page-title")
    sub = Gtk.Label(
        label="Emuladores portáteis pré-configurados no disco local, prontos para rodar jogos em 1 clique.",
        xalign=0,
    )
    sub.get_style_context().add_class("page-subtitle")
    sub.set_line_wrap(True)
    t_col.pack_start(t, False, False, 0)
    t_col.pack_start(sub, False, False, 0)
    header.pack_start(t_col, True, True, 0)

    refresh_btn = make_icon_button("Atualizar", "refresh-cw", win._icon_text, 14, "btn")
    refresh_btn.set_valign(Gtk.Align.CENTER)
    header.pack_start(refresh_btn, False, False, 0)
    box.pack_start(header, False, False, 0)

    # Card de status de BIOS / Firmwares configurados
    fw_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    fw_card.get_style_context().add_class("card")
    fw_title = Gtk.Label(xalign=0)
    fw_title.set_markup("<b>Status de BIOS e Firmwares</b>")
    fw_card.pack_start(fw_title, False, False, 0)

    home = Path.home()
    ps2_bios_dir = home / ".config" / "PCSX2" / "bios"
    ps1_bios_dir = home / ".local" / "share" / "duckstation" / "bios"
    ryu_keys = home / ".config" / "Ryujinx" / "system" / "prod.keys"
    rpcs3_flash = home / ".config" / "rpcs3" / "dev_flash"

    def _has_files(p: Path) -> bool:
        return p.is_dir() and any(p.iterdir())

    fw_checks = [
        ("PS2 (PCSX2 BIOS)", _has_files(ps2_bios_dir)),
        ("PS1 (DuckStation BIOS)", _has_files(ps1_bios_dir)),
        ("Switch (Ryujinx Keys)", ryu_keys.is_file()),
        ("PS3 (RPCS3 Firmware)", _has_files(rpcs3_flash)),
    ]
    fw_row = Gtk.FlowBox()
    fw_row.set_selection_mode(Gtk.SelectionMode.NONE)
    fw_row.set_max_children_per_line(4)
    fw_row.set_column_spacing(8)
    fw_row.set_row_spacing(6)
    for label_txt, ok in fw_checks:
        pill = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
        pill.get_style_context().add_class("folder-path-pill")
        pill.pack_start(Gtk.Label(label=label_txt, xalign=0), False, False, 0)
        pill.pack_start(
            _make_badge("Pronto" if ok else "Pendente", "badge-ok" if ok else "badge-muted"),
            False,
            False,
            0,
        )
        fw_row.add(pill)
    fw_card.pack_start(fw_row, False, False, 0)
    box.pack_start(fw_card, False, False, 0)

    # Lista de emuladores detectados pelo daemon
    list_card = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=8)
    list_card.get_style_context().add_class("card")
    l_hdr = Gtk.Label(xalign=0)
    l_hdr.set_markup("<b>Emuladores Detectados</b>")
    list_card.pack_start(l_hdr, False, False, 0)

    emu_list = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=6)
    emu_list.pack_start(Gtk.Label(label="Carregando emuladores...", xalign=0), False, False, 0)
    list_card.pack_start(emu_list, False, False, 0)
    box.pack_start(list_card, False, False, 0)

    def _open_emu(emu_path: str, emu_name: str) -> None:
        try:
            _sp.Popen(
                [emu_path],
                stdin=_sp.DEVNULL,
                stdout=_sp.DEVNULL,
                stderr=_sp.DEVNULL,
                start_new_session=True,
            )
            win._show_notice(f"Abrindo {emu_name}...")
        except Exception as err:
            win._show_notice(f"Não foi possível abrir {emu_name}: {err}", is_error=True)

    def _populate(emus: list[dict[str, Any]]) -> None:
        if emus:
            win._stream_emulators_cache = emus
        if not emu_list.get_parent():
            return
        _clear_box(emu_list)
        filtered = [e for e in (emus or []) if str(e.get("category") or "emulator") == "emulator"]
        if not filtered:
            filtered = emus or []
        installed_count = sum(1 for e in filtered if e.get("installed"))
        l_hdr.set_markup(f"<b>Emuladores Detectados ({installed_count}/{len(filtered)} prontos)</b>")

        for e in filtered:
            row = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=10)
            row.get_style_context().add_class("list-row")
            is_ok = bool(e.get("installed"))
            row.pack_start(
                make_icon("gamepad", 16, win._icon_primary if is_ok else win._icon_muted),
                False,
                False,
                0,
            )
            col = Gtk.Box(orientation=Gtk.Orientation.VERTICAL, spacing=2)
            l1 = Gtk.Box(orientation=Gtk.Orientation.HORIZONTAL, spacing=6)
            nm = Gtk.Label(xalign=0)
            nm.set_markup(f"<b>{GLib.markup_escape_text(str(e.get('name') or ''))}</b>")
            l1.pack_start(nm, False, False, 0)
            l1.pack_start(
                _make_badge("Pronto" if is_ok else "Não instalado", "badge-ok" if is_ok else "badge-muted"),
                False,
                False,
                0,
            )
            exts = " ".join(e.get("extensions") or [])
            if exts:
                el = Gtk.Label(label=exts, xalign=0)
                el.get_style_context().add_class("muted")
                l1.pack_start(el, False, False, 0)
            col.pack_start(l1, False, False, 0)

            epath = str(e.get("path") or "")
            if epath:
                pl = Gtk.Label(label=epath, xalign=0)
                pl.get_style_context().add_class("muted")
                pl.set_ellipsize(Pango.EllipsizeMode.MIDDLE)
                col.pack_start(pl, False, False, 0)
            row.pack_start(col, True, True, 0)

            if is_ok and epath and Path(epath).exists():
                b_open = make_icon_button("Abrir", "play", "#ffffff", 13, "btn-primary")
                b_open.set_valign(Gtk.Align.CENTER)
                b_open.connect("clicked", lambda _w, p=epath, n=str(e.get("name") or "Emulador"): _open_emu(p, n))
                row.pack_start(b_open, False, False, 0)
            emu_list.pack_start(row, False, False, 0)

        emu_list.show_all()

    def _reload(_w: Any = None) -> None:
        win._run_bg(win.client.list_stream_emulators, _populate)

    refresh_btn.connect("clicked", _reload)
    cached_emus = getattr(win, "_stream_emulators_cache", None)
    if cached_emus:
        _populate(cached_emus)
    else:
        _reload()
    box.show_all()
