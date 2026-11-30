# DESIGN.md — Sistema Visual DriveSync (Anthropic Frontend Design + Impeccable)

## Direção Estética
Precisão de instrumento de engenharia industrial com clareza imediata para uso diário.
- **App Desktop / Nativo / Mobile (`Operate Mode`):** familiaridade contida, hierarquia limpa, densidade útil, alto contraste (≥ 4.5:1), zero ruído decorativo. O azul cobalto (`#2563EB` claro / `#3B82F6` escuro) aparece apenas em ações primárias, estado ativo e indicadores de progresso — nunca como decoração gratuita.
- **Diagrama de Branches (`Grafo & Branches`):** linguagem visual dedicada estilo **Luna Modeler / ERD** em superfície grafite `#14161A` com nós-tabela estruturados (`#2B2E34`), arestas Bézier nítidas e inspetor lateral `#23262C`.
- **Site Institucional (`docs/` — `Persuade Mode`, Monólito de Engenharia Industrial):** linguagem físico-editorial inspirada na linhagem de design industrial suíço-escandinavo (Braun, Polestar, Teenage Engineering, Apple hardware craft). Alterna superfícies minerais diurnas (`#F5F6F8` e `#FFFFFF`) com divisores arquiteturais de `1px solid #D8DDE6` contra um chassi **Carbon Matte** (`#111317`) reservado ao Laboratório de Streaming 3D e ao Rodapé. Abre no primeiro viewport com um **objeto 3D PBR interativo real (`DriveSync Core 3D`)** em alumínio fresado, grafite anodizado e vidro ótico (Three.js + `RoomEnvironment` IBL + `ACESFilmicToneMapping`), complementado por um **Volume 3D de 32 setores** sincronizado em tempo real com o simulador HTTP Byte-Range 206 / Span Coalescing.

## Tokens de Cor

### Site Institucional (`docs/` — Mineral Light + Carbon Matte Chassis)
- `--paper`: `#F5F6F8` (fundo mineral frio de estúdio industrial)
- `--paper-alt`: `#ECEFF3` (trilhas de medidores, scrollbar track e hover secundário)
- `--surface`: `#FFFFFF` (planos elevados de especificação e matriz de downloads)
- `--rule`: `#D8DDE6` (`--rule-strong`: `#B9C2D1` — fronteiras estruturais 1px)
- `--ink`: `#111318` (contraste > 17:1 sobre `--paper`)
- `--ink-secondary`: `#434C5C` (`--ink-muted`: `#525D70`, ambos ≥ 6.4:1)
- `--cobalt`: `#1D4ED8` (`--cobalt-hover`: `#1E40AF`, `--cobalt-soft`: `#E8EFFE` — único acento de marca, 6.7:1 com `#FFFFFF`)
- `--ok`: `#047857` | `--warn`: `#9A3412` | `--danger`: `#B91C1C` (estados funcionais reais)
- `--chassis`: `#111317` (`--chassis-surface`: `#181B22`, `--chassis-raised`: `#1F232C`, `--chassis-rule`: `#2B303C`)
- `--chassis-ink`: `#F2F4F8` (`--chassis-secondary`: `#BCC4D3`, `--chassis-cobalt`: `#60A5FA`, `--chassis-ok`: `#34D399`, `--chassis-warn`: `#FBBF24`)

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
- **Site Institucional (`docs/` — Self-Hosted Variable WOFF2 em `docs/assets/fonts/`):**
  - `--font-sans`: `Schibsted Grotesk` (pesos variáveis `400–900`, `latin` + `latin-ext` completo para pt-BR). Display em peso `700`, tracking `-0.036em`, `line-height: 1.03`, `text-wrap: balance`. Corpo em `16px` (`1rem`), `line-height: 1.62`, medida máxima `52–64ch`, `text-wrap: pretty`.
  - `--font-mono`: `Chivo Mono` (pesos variáveis `300–700`, `latin` + `latin-ext`), usada exclusivamente para comandos CLI, bytes, endpoints HTTP 206, versões e telemetria tabular (`font-variant-numeric: tabular-nums`).
- **App (`Operate`):** família sans-serif limpa do sistema com escala fixa compacta (`12px` / `13.5px` / `15.5px` / `20px`) e `font-variant-numeric: tabular-nums` em métricas e tamanhos.

## Objetos 3D & Performance (`docs/assets/scene3d.js`)
- Bundle ESM tree-shaken local via Three.js (`512 KB` minificado, ~130 KB gzipado, zero dependência de CDN externo).
- Iluminação procedural de estúdio via `RoomEnvironment` + `PMREMGenerator` + `ACESFilmicToneMapping` + `SRGBColorSpace` e `preserveDrawingBuffer: true`.
- **Hero (`DriveSync Core 3D`):** hardware modular de 3 camadas (alumínio escovado com serigrafia gravada, núcleo grafite `drivesyncd` com aletas e janela de safira, base com 16 células de cache L1/LRU), arraste 360° com inércia física, vista explodida e articulação sincronizada aos 3 modos reais do motor.
- **Laboratório de Streaming (`Block Volume 3D`):** 32 setores chanfrados clicáveis via `Raycaster`, sincronizados 1:1 com a grade acessível por teclado e simulação de Span Coalescing HTTP/2.
- **Disciplina de GPU/Bateria:** pausa automática fora da viewport (`IntersectionObserver`) e em abas ocultas (`visibilitychange`), suporte integral a `prefers-reduced-motion` (render estático sob demanda) e fallback esquemático imediato no HTML para LCP sem bloqueio.

## Regras Inegociáveis (Craft Floor — Impeccable + Anthropic Design)
1. **Zero traços de template de IA:** sem fundo azul-marinho com grade pontilhada, sem `box-shadow` colorido brilhante (`dark-glow`), sem gradient text, sem kickers/eyebrows em ALL CAPS acima de títulos, sem parede de cards arredondados idênticos e sem hero-metric template de 4 números soltos.
2. **Tipografia fora dos clichês:** fontes autorais self-hosted (`Schibsted Grotesk` + `Chivo Mono`), piso mínimo de `13px` em metadados e `16px` no corpo.
3. **Sem emojis como ícones de interface:** apenas SVG vetorial com traço consistente (`2px` stroke).
4. **Contraste rigoroso:** ≥ 4.5:1 em todo texto e controles, `:focus-visible` nítido adaptado ao fundo claro e ao chassi escuro, `::selection`, `caret-color` e scrollbars tematizados na paleta.
5. **Verificação contínua:** `impeccable detect --json` em **0 findings**, `impeccable first-viewport` verde em `1440×900` e `390×844`, e `npm run version:check` sempre passando.
