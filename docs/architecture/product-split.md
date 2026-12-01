# Separação de Produtos — DriveSync vs. IFCloud

Conforme decisão arquitetural **ADR-006**, **DriveSync** e **IFCloud** passam a ser tratados como **dois aplicativos distintos**, cada qual com identidade, requisitos, modelo de ameaças e empacotamento próprios.

---

## 1. Comparativo de Escopo

| Dimensão | **DriveSync** (Padrão Original) | **IFCloud** (Aplicativo Distinto) |
|---|---|---|
| **Propósito central** | Sincronização local-first com **Google Drive + GitHub**, VCS colaborativo e Cofre `.dsvault` | Biblioteca de jogos e mídia **100% na nuvem**, streaming Byte-Range/WebDAV, emuladores e Kit Pendrive |
| **Autenticação de nuvem** | OAuth 2.0 Google Drive + GitHub PAT cifrados localmente | Sem login Google Drive obrigatório (usa índice público `PublicDriveClient` / pasta local) |
| **Interface Desktop** | Abas completas: Pastas, Atividades, Grafo/VCS, Dispositivos & Pessoas, Serviços (GitHub + conectores), Cofre/Ferramentas, Configurações | UI simplificada de 3 abas: **Jogos**, **Emuladores** e **Configurações** |
| **Módulos Go principais** | `syncer`, `watcher`, `presence`, `drive/{oauth,client}`, `github`, `tools`, `db`, `api` | `netstream` (`server`, `cache`, `cloud_play`, `emulators`, `hardware_profile`), `drive/public`, `gamer` |
| **Superfície de rede** | API local estritamente em `127.0.0.1` com token obrigatório | API local autenticada em `127.0.0.1` + servidor NetStream/WebDAV em `0.0.0.0:47832` (por padrão sem PIN) |
| **Artefatos de entrega** | Instaladores Desktop `DriveSync` (Linux/Win/macOS) + UI Nativa Linux GTK3 | Executáveis `IFCloud` (Linux/Win/macOS) + `IFCloud-USB-Kit.zip` |

---

## 2. Aviso de Segurança Específico do IFCloud (`0.0.0.0:47832`)

Por decisão explícita de usabilidade para redes domésticas e escolares (e compatibilidade com clientes como `mount_webdav` nativo do macOS sem cabeçalho customizado), o aplicativo distinto **IFCloud** mantém o servidor `NetStream` ouvindo na rede local (`0.0.0.0:47832`) sem PIN por padrão:

- **O que fica acessível na mesma rede Wi-Fi/LAN:** rotas somente leitura `/files/`, `/cloud/` e `/dav/` servidas pelo servidor de streaming.
- **Proteção recomendada em redes públicas/compartilhadas:** configurar um PIN (`X-DriveSync-Pin`) ou restringir o servidor para loopback local (`127.0.0.1`) nas configurações quando não estiver compartilhando com outros dispositivos na LAN.
- **Invariante inviolável (Lote 2):** comandos de execução de processo (`/api/stream/launch`) e criptografia (`/api/vault/*`) **nunca** são expostos na porta `47832` do NetStream — permanecem restritos à API local autenticada em `127.0.0.1` com proteção anti-CSRF e confinamento de diretórios.

---

## 3. Roteiro de Desacoplamento Físico (Lote 3 da Fase 6)

1. **Engine / CLI (`apps/engine`):** isolar perfil de inicialização e entrypoints distintos (`drivesyncd` sem auto-indexação pública IFCloud nem bind LAN aberto por padrão; `ifcloudd` ou modo dedicado explícito para o app IFCloud).
2. **Frontend & Electron (`apps/desktop`):** restaurar a inicialização padrão do `DriveSync` para o fluxo Google Drive + GitHub e criar configuração/build dedicado para empacotar o app **IFCloud** de forma independente.
3. **Empacotamento e Releases (`.github/workflows/release.yml`, `packaging/`):** garantir geração clara e separada dos instaladores **DriveSync** e do pacote **IFCloud** / `IFCloud-USB-Kit.zip`.
