"""Canvas interativo em Cairo estilo Luna Modeler / ERD (fiel ao BranchGraphPage.tsx)."""

from __future__ import annotations

import math
from typing import Any, Callable

import cairo
import gi

gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, Gtk

NODE_W = 286.0
MR_W = 224.0
MR_H = 82.0

KIND_DEFAULT_HEX: dict[str, str] = {
    "main": "#2563eb",
    "personal": "#16a34a",
    "collaborative": "#7c3aed",
    "feature": "#0891b2",
    "conflict": "#dc2626",
}

KIND_LABELS: dict[str, str] = {
    "main": "MAIN",
    "personal": "PESSOAL",
    "collaborative": "COLAB",
    "feature": "BRANCH",
    "conflict": "CONFLITO",
}

BRANCH_SWATCHES = [
    "#2563eb",
    "#16a34a",
    "#7c3aed",
    "#d97706",
    "#db2777",
    "#0891b2",
    "#dc2626",
    "#4f46e5",
]


def hex_to_rgb(raw: str | None, fallback: str = "#2563eb") -> tuple[float, float, float]:
    s = (raw or fallback).strip().lstrip("#")
    if len(s) != 6:
        s = fallback.lstrip("#")
    try:
        return (int(s[0:2], 16) / 255.0, int(s[2:4], 16) / 255.0, int(s[4:6], 16) / 255.0)
    except ValueError:
        return (0.15, 0.39, 0.92)


class BranchGraphCanvas(Gtk.DrawingArea):
    """Diagrama interativo estilo Luna Modeler ERD: nós arrastáveis, zoom, pan e cliques."""

    def __init__(self, on_select: Callable[[str, dict[str, Any]], None]) -> None:
        super().__init__()
        self._on_select = on_select
        self._graph: dict[str, Any] | None = None
        self._selected_kind = ""
        self._selected_id = ""
        self._zoom = 1.0
        self._pan_x = 0.0
        self._pan_y = 0.0

        # Posições customizadas (arrastáveis pelo usuário)
        self._positions: dict[str, tuple[float, float]] = {}
        self._hit_targets: list[tuple[float, float, float, float, str, str, dict[str, Any]]] = []

        # Estado de arraste (nó ou pan do fundo)
        self._drag_key: str | None = None
        self._drag_start_x = 0.0
        self._drag_start_y = 0.0
        self._drag_orig_x = 0.0
        self._drag_orig_y = 0.0
        self._panning = False

        self.add_events(
            Gdk.EventMask.BUTTON_PRESS_MASK
            | Gdk.EventMask.BUTTON_RELEASE_MASK
            | Gdk.EventMask.POINTER_MOTION_MASK
            | Gdk.EventMask.SCROLL_MASK
        )
        self.connect("draw", self._on_draw)
        self.connect("button-press-event", self._on_press)
        self.connect("button-release-event", self._on_release)
        self.connect("motion-notify-event", self._on_motion)
        self.connect("scroll-event", self._on_scroll)
        self.set_size_request(700, 480)

    def set_graph(self, graph: dict[str, Any] | None, reset_layout: bool = False) -> None:
        prev_fid = (self._graph or {}).get("folder", {}).get("id")
        next_fid = (graph or {}).get("folder", {}).get("id")
        self._graph = graph
        if reset_layout or prev_fid != next_fid:
            self._positions.clear()
            self._pan_x = 0.0
            self._pan_y = 0.0
            self._zoom = 1.0
        self._ensure_layout()
        self.queue_draw()

    def set_zoom(self, zoom: float) -> float:
        self._zoom = max(0.55, min(1.65, zoom))
        self.queue_draw()
        return self._zoom

    def zoom_by(self, delta: float) -> float:
        return self.set_zoom(self._zoom + delta)

    def reset_view(self) -> float:
        self._positions.clear()
        self._pan_x = 0.0
        self._pan_y = 0.0
        self._zoom = 1.0
        self._ensure_layout()
        self.queue_draw()
        return self._zoom

    def _ensure_layout(self) -> None:
        if not self._graph:
            return
        branches = self._sorted_branches()
        mrs = list(self._graph.get("mergeRequests") or [])

        # Coluna 0: main | Coluna 1: pessoais | Coluna 2: colaborativas/feature/conflict
        col_buckets: dict[int, list[dict[str, Any]]] = {0: [], 1: [], 2: []}
        for br in branches:
            k = str(br.get("kind") or "feature")
            if k == "main":
                col_buckets[0].append(br)
            elif k == "personal":
                col_buckets[1].append(br)
            else:
                col_buckets[2].append(br)

        col_x = {0: 42.0, 1: 400.0, 2: 758.0}
        for col_idx, items in col_buckets.items():
            y = 112.0
            for br in items:
                key = f"branch:{br.get('name', '')}"
                if key not in self._positions:
                    self._positions[key] = (col_x[col_idx], y)
                y += self._branch_card_height(br) + 34.0

        # Merge requests posicionados entre as colunas / faixa inferior organizada
        mr_x = 400.0 if not col_buckets[2] else 1108.0
        mr_y = 112.0
        if not col_buckets[1] and not col_buckets[2]:
            mr_x = 400.0
        for mr in mrs:
            key = f"mr:{mr.get('id', '')}"
            if key not in self._positions:
                self._positions[key] = (mr_x, mr_y)
            mr_y += MR_H + 26.0

    def _sorted_branches(self) -> list[dict[str, Any]]:
        branches = list((self._graph or {}).get("branches") or [])
        order = {"main": 0, "personal": 1, "collaborative": 2, "feature": 3, "conflict": 4}
        branches.sort(key=lambda b: (order.get(str(b.get("kind") or ""), 5), str(b.get("name") or "").lower()))
        return branches

    def _commits_for_branch(self, branch_name: str) -> list[dict[str, Any]]:
        commits = [c for c in ((self._graph or {}).get("commits") or []) if c.get("branch") == branch_name]
        commits.sort(key=lambda c: str(c.get("createdAt") or ""), reverse=True)
        return commits

    def _branch_card_height(self, br: dict[str, Any]) -> float:
        commits = self._commits_for_branch(str(br.get("name", "")))
        rows = 1 + min(4, len(commits))  # 1 linha HEAD + até 4 commits recentes
        if len(commits) == 0:
            rows = 2
        return 32.0 + rows * 25.0 + 26.0

    def _screen_to_world(self, sx: float, sy: float) -> tuple[float, float]:
        return ((sx - self._pan_x) / self._zoom, (sy - self._pan_y) / self._zoom)

    def _on_press(self, _widget: Gtk.Widget, event: Gdk.EventButton) -> bool:
        if event.button != 1:
            return False
        wx, wy = self._screen_to_world(event.x, event.y)
        for rx, ry, rw, rh, kind, key, item in reversed(self._hit_targets):
            if rx <= wx <= rx + rw and ry <= wy <= ry + rh:
                self._selected_kind = kind
                self._selected_id = str(item.get("id") or item.get("name") or "")
                self._on_select(kind, item)
                if key in self._positions:
                    self._drag_key = key
                    self._drag_start_x, self._drag_start_y = wx, wy
                    self._drag_orig_x, self._drag_orig_y = self._positions[key]
                self.queue_draw()
                return True

        # Pan ao arrastar no fundo
        self._panning = True
        self._drag_start_x, self._drag_start_y = event.x, event.y
        self._drag_orig_x, self._drag_orig_y = self._pan_x, self._pan_y
        return True

    def _on_motion(self, _widget: Gtk.Widget, event: Gdk.EventMotion) -> bool:
        if self._drag_key is not None:
            wx, wy = self._screen_to_world(event.x, event.y)
            nx = max(12.0, self._drag_orig_x + (wx - self._drag_start_x))
            ny = max(72.0, self._drag_orig_y + (wy - self._drag_start_y))
            self._positions[self._drag_key] = (nx, ny)
            self.queue_draw()
            return True
        if self._panning:
            self._pan_x = self._drag_orig_x + (event.x - self._drag_start_x)
            self._pan_y = self._drag_orig_y + (event.y - self._drag_start_y)
            self.queue_draw()
            return True
        return False

    def _on_release(self, _widget: Gtk.Widget, _event: Gdk.EventButton) -> bool:
        self._drag_key = None
        self._panning = False
        return True

    def _on_scroll(self, _widget: Gtk.Widget, event: Gdk.EventScroll) -> bool:
        if event.direction == Gdk.ScrollDirection.UP:
            self.zoom_by(0.08)
            return True
        if event.direction == Gdk.ScrollDirection.DOWN:
            self.zoom_by(-0.08)
            return True
        return False

    @staticmethod
    def _rounded_rect(cr: cairo.Context, x: float, y: float, w: float, h: float, r: float) -> None:
        cr.new_sub_path()
        cr.arc(x + w - r, y + r, r, -math.pi / 2, 0)
        cr.arc(x + w - r, y + h - r, r, 0, math.pi / 2)
        cr.arc(x + r, y + h - r, r, math.pi / 2, math.pi)
        cr.arc(x + r, y + r, r, math.pi, 3 * math.pi / 2)
        cr.close_path()

    @staticmethod
    def _top_rounded_rect(cr: cairo.Context, x: float, y: float, w: float, h: float, r: float) -> None:
        cr.new_sub_path()
        cr.arc(x + w - r, y + r, r, -math.pi / 2, 0)
        cr.line_to(x + w, y + h)
        cr.line_to(x, y + h)
        cr.arc(x + r, y + r, r, math.pi, 3 * math.pi / 2)
        cr.close_path()

    @staticmethod
    def _truncate(text: str, max_chars: int) -> str:
        return text if len(text) <= max_chars else text[: max_chars - 1] + "…"

    def _draw_bezier_edge(
        self,
        cr: cairo.Context,
        x1: float,
        y1: float,
        x2: float,
        y2: float,
        color: tuple[float, float, float],
        dashed: bool = False,
    ) -> None:
        cr.save()
        cr.set_source_rgba(color[0], color[1], color[2], 0.82)
        cr.set_line_width(2.0)
        if dashed:
            cr.set_dash([6.0, 4.0])
        dx = max(48.0, abs(x2 - x1) * 0.45)
        c1x = x1 + dx if x2 >= x1 else x1 - dx
        c2x = x2 - dx if x2 >= x1 else x2 + dx
        cr.move_to(x1, y1)
        cr.curve_to(c1x, y1, c2x, y2, x2, y2)
        cr.stroke()

        # Seta na ponta
        cr.set_dash([])
        ang = math.atan2(y2 - y1, x2 - c2x) if abs(x2 - c2x) > 1 else 0.0
        arrow = 7.0
        cr.move_to(x2, y2)
        cr.line_to(x2 - arrow * math.cos(ang - 0.42), y2 - arrow * math.sin(ang - 0.42))
        cr.line_to(x2 - arrow * math.cos(ang + 0.42), y2 - arrow * math.sin(ang + 0.42))
        cr.close_path()
        cr.fill()
        cr.restore()

    def _on_draw(self, _widget: Gtk.Widget, cr: cairo.Context) -> bool:
        alloc = self.get_allocation()
        w, h = float(alloc.width), float(alloc.height)
        self._hit_targets = []

        # Fundo #14161a + grade de pontos 22px (idêntico ao .lm-canvas-wrap)
        cr.set_source_rgb(0.078, 0.086, 0.102)
        cr.rectangle(0, 0, w, h)
        cr.fill()

        step = max(14, int(22 * self._zoom))
        ox = int(self._pan_x) % step
        oy = int(self._pan_y) % step
        cr.set_source_rgba(1.0, 1.0, 1.0, 0.06)
        for gx in range(ox, int(w), step):
            for gy in range(oy, int(h), step):
                cr.arc(gx, gy, 1.0, 0, 2 * math.pi)
                cr.fill()

        if not self._graph:
            cr.set_source_rgba(0.75, 0.80, 0.88, 0.85)
            cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_NORMAL)
            cr.set_font_size(14)
            cr.move_to(32, 68)
            cr.show_text("Selecione ou conecte uma pasta para visualizar o Branch & Commit Diagram.")
            return False

        self._ensure_layout()
        branches = self._sorted_branches()
        mrs = list(self._graph.get("mergeRequests") or [])
        folder = self._graph.get("folder") or {}
        active_branch = str(folder.get("activeBranch") or "main")

        # Transformação do mundo (pan + zoom)
        cr.save()
        cr.translate(self._pan_x, self._pan_y)
        cr.scale(self._zoom, self._zoom)

        # 1) Arestas baseBranch -> branch
        branch_dims: dict[str, tuple[float, float, float]] = {}
        for br in branches:
            name = str(br.get("name", ""))
            bx, by = self._positions.get(f"branch:{name}", (42.0, 112.0))
            bh = self._branch_card_height(br)
            branch_dims[name] = (bx, by, bh)

        for br in branches:
            name = str(br.get("name", ""))
            base = str(br.get("baseBranch") or "")
            if base and base in branch_dims and name in branch_dims and base != name:
                x1, y1, h1 = branch_dims[base]
                x2, y2, h2 = branch_dims[name]
                col = hex_to_rgb(br.get("color"), KIND_DEFAULT_HEX.get(str(br.get("kind")), "#3b82f6"))
                start_x = x1 + NODE_W if x2 >= x1 else x1
                end_x = x2 if x2 >= x1 else x2 + NODE_W
                self._draw_bezier_edge(cr, start_x, y1 + 36.0, end_x, y2 + 36.0, col, dashed=False)

        # 2) Arestas dos Merge Requests (source -> MR -> target)
        for mr in mrs:
            mid = str(mr.get("id", ""))
            mx, my = self._positions.get(f"mr:{mid}", (758.0, 112.0))
            src = str(mr.get("sourceBranch") or "")
            dst = str(mr.get("targetBranch") or "")
            mr_col = {
                "merged": (0.13, 0.77, 0.37),
                "rejected": (0.97, 0.44, 0.44),
            }.get(str(mr.get("status") or "open"), (0.49, 0.56, 0.98))

            if src in branch_dims:
                sx, sy, sh = branch_dims[src]
                self._draw_bezier_edge(cr, sx + NODE_W, sy + sh * 0.5, mx, my + MR_H * 0.5, mr_col, dashed=True)
            if dst in branch_dims:
                dx, dy, dh = branch_dims[dst]
                self._draw_bezier_edge(cr, mx, my + MR_H * 0.7, dx + NODE_W, dy + dh * 0.65, mr_col, dashed=True)

        # 3) Nós de Branch (estilo Tabela PostgreSQL do Luna Modeler)
        for br in branches:
            name = str(br.get("name", ""))
            kind = str(br.get("kind") or "feature")
            bx, by, bh = branch_dims[name]
            is_sel = self._selected_kind == "branch" and self._selected_id == name
            is_active = name == active_branch
            col = hex_to_rgb(br.get("color"), KIND_DEFAULT_HEX.get(kind, "#2563eb"))
            commits = self._commits_for_branch(name)

            # Sombra profunda
            self._rounded_rect(cr, bx + 2, by + 6, NODE_W, bh, 6.0)
            cr.set_source_rgba(0, 0, 0, 0.42)
            cr.fill()

            # Corpo #2b2e34
            self._rounded_rect(cr, bx, by, NODE_W, bh, 5.0)
            cr.set_source_rgb(0.169, 0.180, 0.204)
            cr.fill()

            # Cabeçalho colorido
            self._top_rounded_rect(cr, bx, by, NODE_W, 30.0, 5.0)
            cr.set_source_rgb(col[0], col[1], col[2])
            cr.fill()

            # Título do cabeçalho + pill do tipo
            cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_BOLD)
            cr.set_font_size(12.2)
            cr.set_source_rgb(1.0, 1.0, 1.0)
            cr.move_to(bx + 10, by + 19.5)
            cr.show_text(self._truncate(name, 24))

            k_lbl = KIND_LABELS.get(kind, "BRANCH")
            kw = len(k_lbl) * 6.4 + 12.0
            self._rounded_rect(cr, bx + NODE_W - kw - 8, by + 6, kw, 18.0, 3.0)
            cr.set_source_rgba(0, 0, 0, 0.34)
            cr.fill()
            cr.set_font_size(9.2)
            cr.set_source_rgb(1.0, 1.0, 1.0)
            cr.move_to(bx + NODE_W - kw - 2, by + 18.5)
            cr.show_text(k_lbl)

            # Linha 1 (HEAD estilo PK dourado sutil)
            ry = by + 30.0
            cr.set_source_rgba(0.98, 0.80, 0.08, 0.07)
            cr.rectangle(bx + 1, ry, NODE_W - 2, 25.0)
            cr.fill()
            cr.set_source_rgba(1, 1, 1, 0.06)
            cr.set_line_width(1.0)
            cr.move_to(bx, ry)
            cr.line_to(bx + NODE_W, ry)
            cr.stroke()

            cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_BOLD)
            cr.set_font_size(11.0)
            cr.set_source_rgb(0.98, 0.80, 0.20)
            cr.move_to(bx + 10, ry + 16.5)
            cr.show_text("PK")
            cr.set_source_rgb(0.97, 0.98, 0.99)
            head_hash = str(br.get("headCommitId") or "sem commit")[:8]
            cr.move_to(bx + 34, ry + 16.5)
            cr.show_text(f"HEAD ({head_hash})")
            if is_active:
                self._rounded_rect(cr, bx + NODE_W - 56, ry + 4.5, 48, 16, 3)
                cr.set_source_rgba(0.13, 0.77, 0.37, 0.26)
                cr.fill()
                cr.set_font_size(9.2)
                cr.set_source_rgb(0.53, 0.94, 0.67)
                cr.move_to(bx + NODE_W - 49, ry + 15.5)
                cr.show_text("ATIVA")
            ry += 25.0

            # Linhas de commits recentes (clicáveis individualmente!)
            shown_commits = commits[:4]
            if not shown_commits:
                cr.select_font_face("Sans", cairo.FONT_SLANT_ITALIC, cairo.FONT_WEIGHT_NORMAL)
                cr.set_font_size(10.8)
                cr.set_source_rgba(0.62, 0.66, 0.74, 0.85)
                cr.move_to(bx + 12, ry + 16.5)
                cr.show_text("Nenhum commit nesta branch")
                ry += 25.0
            else:
                for c_idx, cm in enumerate(shown_commits):
                    cid = str(cm.get("id", ""))
                    cm_sel = self._selected_kind == "commit" and self._selected_id == cid
                    if cm_sel:
                        cr.set_source_rgba(0.23, 0.51, 0.96, 0.28)
                        cr.rectangle(bx + 1, ry, NODE_W - 2, 25.0)
                        cr.fill()
                    elif c_idx % 2 == 1:
                        cr.set_source_rgba(1, 1, 1, 0.025)
                        cr.rectangle(bx + 1, ry, NODE_W - 2, 25.0)
                        cr.fill()
                    cr.set_source_rgba(1, 1, 1, 0.05)
                    cr.move_to(bx, ry)
                    cr.line_to(bx + NODE_W, ry)
                    cr.stroke()

                    cr.set_source_rgb(col[0], col[1], col[2])
                    cr.arc(bx + 15, ry + 12.5, 3.2, 0, 2 * math.pi)
                    cr.fill()

                    cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_NORMAL)
                    cr.set_font_size(11.0)
                    cr.set_source_rgb(0.84, 0.86, 0.90)
                    cr.move_to(bx + 26, ry + 16.5)
                    cr.show_text(self._truncate(str(cm.get("message") or "Commit"), 24))

                    cr.select_font_face("Monospace", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_NORMAL)
                    cr.set_font_size(9.8)
                    cr.set_source_rgb(0.60, 0.64, 0.70)
                    cr.move_to(bx + NODE_W - 60, ry + 16.5)
                    cr.show_text(cid[:7])

                    self._hit_targets.append((bx, ry, NODE_W, 25.0, "commit", f"branch:{name}", cm))
                    ry += 25.0

            # Rodapé da tabela (#23262c)
            cr.set_source_rgb(0.137, 0.149, 0.173)
            cr.rectangle(bx + 1, ry, NODE_W - 2, 25.0)
            cr.fill()
            cr.set_source_rgb(0.227, 0.243, 0.282)
            cr.move_to(bx, ry)
            cr.line_to(bx + NODE_W, ry)
            cr.stroke()
            cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_NORMAL)
            cr.set_font_size(10.0)
            cr.set_source_rgb(0.61, 0.64, 0.69)
            fcount = int(br.get("fileCount") or 0)
            owner = str(br.get("ownerName") or ", ".join(br.get("memberNames") or []) or "equipe")
            cr.move_to(bx + 10, ry + 16.0)
            cr.show_text(self._truncate(f"{fcount} arq.  •  {len(commits)} commit(s)  •  {owner}", 38))

            # Borda externa do card (destacada branca se selecionada)
            self._rounded_rect(cr, bx, by, NODE_W, bh, 5.0)
            if is_sel:
                cr.set_source_rgb(1.0, 1.0, 1.0)
                cr.set_line_width(2.0)
            else:
                cr.set_source_rgb(0.282, 0.302, 0.341)
                cr.set_line_width(1.1)
            cr.stroke()

            # Hit target do cabeçalho/rodapé da branch (inserido antes dos commits para commits terem prioridade)
            self._hit_targets.insert(0, (bx, by, NODE_W, bh, "branch", f"branch:{name}", br))

        # 4) Nós de Merge Request (estilo blocos 'view' azuis/roxos do Luna Modeler)
        for mr in mrs:
            mid = str(mr.get("id", ""))
            mx, my = self._positions.get(f"mr:{mid}", (758.0, 112.0))
            status = str(mr.get("status") or "open")
            is_sel = self._selected_kind == "mr" and self._selected_id == mid

            bg_col, bd_col = {
                "merged": ((0.078, 0.325, 0.176), (0.133, 0.773, 0.369)),
                "rejected": ((0.498, 0.114, 0.114), (0.973, 0.443, 0.443)),
            }.get(status, ((0.247, 0.294, 0.722), (0.420, 0.471, 0.941)))

            self._rounded_rect(cr, mx + 2, my + 5, MR_W, MR_H, 5.0)
            cr.set_source_rgba(0, 0, 0, 0.42)
            cr.fill()

            self._rounded_rect(cr, mx, my, MR_W, MR_H, 5.0)
            cr.set_source_rgb(*bg_col)
            cr.fill()

            self._top_rounded_rect(cr, mx, my, MR_W, 22.0, 5.0)
            cr.set_source_rgba(0, 0, 0, 0.25)
            cr.fill()

            cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_BOLD)
            cr.set_font_size(9.4)
            cr.set_source_rgb(0.88, 0.91, 1.0)
            cr.move_to(mx + 8, my + 14.5)
            cr.show_text(f"MERGE REQUEST  •  {status.upper()}")

            cr.set_font_size(11.8)
            cr.set_source_rgb(1.0, 1.0, 1.0)
            cr.move_to(mx + 9, my + 40.0)
            cr.show_text(self._truncate(str(mr.get("title") or "Merge"), 26))

            cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_NORMAL)
            cr.set_font_size(10.2)
            cr.set_source_rgba(0.88, 0.91, 1.0, 0.92)
            cr.move_to(mx + 9, my + 57.0)
            cr.show_text(self._truncate(f"{mr.get('sourceBranch')} → {mr.get('targetBranch')}", 28))

            cr.set_font_size(10.5)
            cr.set_source_rgb(1.0, 1.0, 1.0)
            cr.move_to(mx + 9, my + 73.0)
            cr.show_text(f"Votos: {mr.get('approvalCount', 0)}/{mr.get('requiredVotes', 1)}")

            self._rounded_rect(cr, mx, my, MR_W, MR_H, 5.0)
            cr.set_source_rgb(*( (1.0, 1.0, 1.0) if is_sel else bd_col ))
            cr.set_line_width(2.0 if is_sel else 1.2)
            cr.stroke()

            self._hit_targets.append((mx, my, MR_W, MR_H, "mr", f"mr:{mid}", mr))

        cr.restore()

        # 5) Cabeçalho flutuante fixo (idêntico ao .lm-canvas-header)
        proj = self._graph.get("project") or {}
        min_v = int(self._graph.get("minMainVotes") or 3)
        proj_txt = str(proj.get("summary") or "Pasta sincronizada")
        pill1 = self._truncate(proj_txt, 38)
        pill2 = f"Main exige ≥ {min_v} votos únicos"
        hdr_w = max(310.0, len(pill1) * 6.5 + len(pill2) * 6.2 + 64.0)

        self._rounded_rect(cr, 16.0, 12.0, min(hdr_w, w - 32.0), 58.0, 8.0)
        cr.set_source_rgba(0.078, 0.086, 0.102, 0.88)
        cr.fill_preserve()
        cr.set_source_rgba(1.0, 1.0, 1.0, 0.09)
        cr.set_line_width(1.0)
        cr.stroke()

        cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_BOLD)
        cr.set_font_size(14.5)
        cr.set_source_rgb(0.95, 0.96, 0.97)
        cr.move_to(28.0, 33.0)
        cr.show_text(f"Branch & Commit Diagram — {folder.get('name', '')}")

        # Pílula verde do projeto
        p1_w = len(pill1) * 6.2 + 18.0
        self._rounded_rect(cr, 28.0, 42.0, p1_w, 20.0, 10.0)
        if proj.get("isProject"):
            cr.set_source_rgba(0.06, 0.73, 0.51, 0.18)
            cr.fill_preserve()
            cr.set_source_rgba(0.06, 0.73, 0.51, 0.45)
        else:
            cr.set_source_rgba(0.58, 0.64, 0.72, 0.15)
            cr.fill_preserve()
            cr.set_source_rgba(0.58, 0.64, 0.72, 0.35)
        cr.set_line_width(1.0)
        cr.stroke()
        cr.select_font_face("Sans", cairo.FONT_SLANT_NORMAL, cairo.FONT_WEIGHT_BOLD)
        cr.set_font_size(10.2)
        cr.set_source_rgb(*( (0.43, 0.91, 0.72) if proj.get("isProject") else (0.80, 0.84, 0.88) ))
        cr.move_to(37.0, 55.5)
        cr.show_text(pill1)

        # Pílula roxa de segurança
        p2_x = 28.0 + p1_w + 8.0
        p2_w = len(pill2) * 6.0 + 18.0
        if p2_x + p2_w < w - 20.0:
            self._rounded_rect(cr, p2_x, 42.0, p2_w, 20.0, 10.0)
            cr.set_source_rgba(0.43, 0.29, 1.0, 0.20)
            cr.fill_preserve()
            cr.set_source_rgba(0.43, 0.29, 1.0, 0.48)
            cr.stroke()
            cr.set_source_rgb(0.77, 0.71, 0.99)
            cr.move_to(p2_x + 9.0, 55.5)
            cr.show_text(pill2)

        return False
