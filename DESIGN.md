# DESIGN.md — Sistema Visual DriveSync (Anthropic Frontend Design + Impeccable)

## Direção Estética
Precisão de ferramenta de engenharia com clareza imediata para uso diário.
- **App Desktop / Nativo / Mobile (`Operate Mode`):** familiaridade contida, hierarquia limpa, densidade útil, alto contraste (≥ 4.5:1), zero ruído decorativo. O azul cobalto (`#2563EB` claro / `#3B82F6` escuro) aparece apenas em ações primárias, estado ativo e indicadores de progresso — nunca como decoração gratuita.
- **Diagrama de Branches (`Grafo & Branches`):** linguagem visual dedicada estilo **Luna Modeler / ERD** em superfície grafite `#14161A` com nós-tabela estruturados (`#2B2E34`), arestas Bézier nítidas e inspetor lateral `#23262C`.
- **Site Institucional (`docs/` — `Persuade Mode`):** arquitetura editorial técnica em ardósia profunda (`#0B101B`) com acento cobalto (`#2563EB`) e esmeralda operacional (`#10B981`), demonstrando o produto em funcionamento real (streaming de rede, medição real de RAM, multi-nuvem e downloads para Windows, Linux, macOS e Android).

## Tokens de Cor
### Modo Claro (App)
- `--bg`: `#F6F8FB`
- `--surface`: `#FFFFFF`
- `--surface-muted`: `#EEF2F8`
- `--border`: `#DCE3EE`
- `--text`: `#0F172A`
- `--text-muted`: `#475569`
- `--primary`: `#2563EB` (`--primary-hover`: `#1D4ED8`, `--primary-soft`: `#EFF6FF`)
- `--success`: `#15803D` (`--success-soft`: `#DCFCE7`)
- `--warning`: `#B45309` (`--warning-soft`: `#FEF3C7`)
- `--danger`: `#B91C1C` (`--danger-soft`: `#FEE2E2`)

### Modo Escuro (App)
- `--bg`: `#0F141C`
- `--surface`: `#171E29`
- `--surface-muted`: `#1F2836`
- `--border`: `#283344`
- `--text`: `#F1F5F9`
- `--text-muted`: `#94A3B8`
- `--primary`: `#3B82F6` (`--primary-hover`: `#2563EB`, `--primary-soft`: `rgba(59, 130, 246, 0.16)`)
- `--success`: `#4ADE80` (`--success-soft`: `rgba(34, 197, 94, 0.16)`)
- `--warning`: `#FBBF24` (`--warning-soft`: `rgba(245, 158, 11, 0.16)`)
- `--danger`: `#F87171` (`--danger-soft`: `rgba(239, 68, 68, 0.16)`)

## Tipografia
- **App (`Operate`):** uma única família sans-serif legível (`Plus Jakarta Sans`, `Inter`, sistema) com escala fixa compacta (`12px` / `13.5px` / `15.5px` / `20px`) e `font-variant-numeric: tabular-nums` em tamanhos de arquivo, porcentagens, portas e métricas de RAM.
- **Site (`Persuade`):** `Space Grotesk` para títulos de alto impacto (tracking `-0.03em`) + `Plus Jakarta Sans` para leitura fluida (medida 65–75ch) + `JetBrains Mono` exclusivamente para comandos, endpoints e medidas técnicas.

## Regras Inegociáveis (Craft Floor — Impeccable + Anthropic Design)
1. **Sem kickers/eyebrows em ALL CAPS acima de títulos** — o título carrega seu próprio peso.
2. **Sem gradient text** — ênfase vem de peso, escala e contraste.
3. **Sem emojis como ícones de interface** — usar apenas ícones vetoriais SVG com traço consistente (`2px` stroke, estilo Lucide).
4. **Sem cards aninhados nem paredes de cards idênticos** — usar listas estruturadas com divisores sutis, painéis dedicados e hierarquia clara.
5. **Contraste rigoroso** (≥ 4.5:1 no texto, ≥ 3:1 em títulos/elementos grandes), foco de teclado visível (`focus-visible`), `prefers-reduced-motion` respeitado e scrollbars/selection estilizados na paleta.
6. **Movimento com propósito** (150–220ms apenas em transições de estado reais; zero animações decorativas contínuas em telas de operação).
