package github

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

const kvGitHubCreds = "github_credentials_v1"

var (
	githubRepoURLRegex  = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)
	githubFullNameRegex = regexp.MustCompile(`^([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)$`)
	repoNameSafeRegex   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
)

type storedGitHubAuth struct {
	Token      string `json:"token"`
	Login      string `json:"login"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	AvatarURL  string `json:"avatarUrl"`
	AuthSource string `json:"authSource"` // pat | gh_cli
}

type Manager struct {
	mu         sync.Mutex
	store      *db.Store
	dataDir    string
	apiBaseURL string
	httpClient *http.Client
}

func NewManager(store *db.Store, dataDir string) *Manager {
	return &Manager{
		store:      store,
		dataDir:    dataDir,
		apiBaseURL: "https://api.github.com",
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (m *Manager) loadOrCreateMasterKey() ([]byte, error) {
	keyPath := filepath.Join(m.dataDir, ".vault.key")
	raw, err := os.ReadFile(keyPath)
	if err == nil && len(raw) == 32 {
		return raw, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(m.dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, key, 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func (m *Manager) seal(plain []byte) ([]byte, error) {
	key, err := m.loadOrCreateMasterKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func (m *Manager) open(sealed []byte) ([]byte, error) {
	key, err := m.loadOrCreateMasterKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(sealed) < ns {
		return nil, errors.New("credenciais GitHub corrompidas")
	}
	return gcm.Open(nil, sealed[:ns], sealed[ns:], nil)
}

func (m *Manager) saveAuth(sa storedGitHubAuth) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, err := json.Marshal(sa)
	if err != nil {
		return err
	}
	enc, err := m.seal(raw)
	if err != nil {
		return err
	}
	return m.store.SetKV(kvGitHubCreds, enc)
}

func (m *Manager) loadAuth() (storedGitHubAuth, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	enc, ok, err := m.store.GetKV(kvGitHubCreds)
	if err != nil || !ok {
		return storedGitHubAuth{}, ok, err
	}
	plain, err := m.open(enc)
	if err != nil {
		return storedGitHubAuth{}, false, err
	}
	var sa storedGitHubAuth
	if err := json.Unmarshal(plain, &sa); err != nil {
		return storedGitHubAuth{}, false, err
	}
	return sa, true, nil
}

func hasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (m *Manager) Status() config.GitHubAccountInfo {
	info := config.GitHubAccountInfo{
		Connected:  false,
		AuthSource: "none",
		HasGHCLI:   hasCommand("gh"),
		HasGitCLI:  hasCommand("git"),
	}
	if sa, ok, err := m.loadAuth(); err == nil && ok && sa.Token != "" {
		info.Connected = true
		info.Login = sa.Login
		info.Name = sa.Name
		info.Email = sa.Email
		info.AvatarURL = sa.AvatarURL
		info.AuthSource = sa.AuthSource
	}
	return info
}

func (m *Manager) Disconnect() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.store.DeleteKV(kvGitHubCreds)
}

func (m *Manager) ghAPI(ctx context.Context, token, method, path string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.apiBaseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "DriveSync/"+config.AppVersion)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return errors.New("token do GitHub inválido ou expirado")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errPayload struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(respBytes, &errPayload)
		if errPayload.Message != "" {
			return fmt.Errorf("GitHub API HTTP %d: %s", resp.StatusCode, errPayload.Message)
		}
		return fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

// ConnectWithToken valida um Personal Access Token (PAT) ou token vindo do `gh auth token`.
func (m *Manager) ConnectWithToken(ctx context.Context, rawToken string, source string) (config.GitHubAccountInfo, error) {
	token := strings.TrimSpace(rawToken)
	if token == "" {
		return config.GitHubAccountInfo{}, errors.New("informe um Personal Access Token (PAT) do GitHub")
	}
	if source == "" {
		source = "pat"
	}
	var user struct {
		Login     string `json:"login"`
		Name      string `json:"name"`
		Email     string `json:"email"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := m.ghAPI(ctx, token, http.MethodGet, "/user", nil, &user); err != nil {
		return config.GitHubAccountInfo{}, err
	}
	if user.Login == "" {
		return config.GitHubAccountInfo{}, errors.New("não foi possível identificar a conta GitHub")
	}
	sa := storedGitHubAuth{
		Token:      token,
		Login:      user.Login,
		Name:       strings.TrimSpace(user.Name),
		Email:      config.NormalizeEmail(user.Email),
		AvatarURL:  user.AvatarURL,
		AuthSource: source,
	}
	if err := m.saveAuth(sa); err != nil {
		return config.GitHubAccountInfo{}, err
	}
	return m.Status(), nil
}

// ConnectFromGHCLI importa automaticamente o token do GitHub CLI (`gh auth token`), se autenticado.
func (m *Manager) ConnectFromGHCLI(ctx context.Context) (config.GitHubAccountInfo, error) {
	if !hasCommand("gh") {
		return config.GitHubAccountInfo{}, errors.New("GitHub CLI ('gh') não está instalado neste computador; use um Personal Access Token (PAT)")
	}
	cmd := exec.CommandContext(ctx, "gh", "auth", "token")
	out, err := cmd.Output()
	if err != nil {
		return config.GitHubAccountInfo{}, errors.New("GitHub CLI não está autenticado (rode 'gh auth login' ou cole um token PAT)")
	}
	tok := strings.TrimSpace(string(out))
	if tok == "" {
		return config.GitHubAccountInfo{}, errors.New("nenhum token retornado pelo GitHub CLI")
	}
	return m.ConnectWithToken(ctx, tok, "gh_cli")
}

func (m *Manager) ListRepos(ctx context.Context) ([]config.GitHubRepoItem, error) {
	sa, ok, err := m.loadAuth()
	if err != nil || !ok || sa.Token == "" {
		return nil, errors.New("conecte sua conta GitHub primeiro")
	}
	var rawRepos []struct {
		ID            int64  `json:"id"`
		Name          string `json:"name"`
		FullName      string `json:"full_name"`
		Private       bool   `json:"private"`
		DefaultBranch string `json:"default_branch"`
		CloneURL      string `json:"clone_url"`
		HTMLURL       string `json:"html_url"`
		Description   string `json:"description"`
		UpdatedAt     string `json:"updated_at"`
		Owner         struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	if err := m.ghAPI(ctx, sa.Token, http.MethodGet, "/user/repos?per_page=100&sort=updated&affiliation=owner,collaborator,organization_member", nil, &rawRepos); err != nil {
		return nil, err
	}
	out := make([]config.GitHubRepoItem, 0, len(rawRepos))
	for _, r := range rawRepos {
		branch := r.DefaultBranch
		if branch == "" {
			branch = config.DefaultBranchName
		}
		out = append(out, config.GitHubRepoItem{
			ID:            r.ID,
			Name:          r.Name,
			FullName:      r.FullName,
			Owner:         r.Owner.Login,
			Private:       r.Private,
			DefaultBranch: branch,
			CloneURL:      r.CloneURL,
			HTMLURL:       r.HTMLURL,
			Description:   r.Description,
			UpdatedAt:     r.UpdatedAt,
		})
	}
	return out, nil
}

func (m *Manager) CreateRepo(ctx context.Context, name, description string, isPrivate bool) (config.GitHubRepoItem, error) {
	cleanName := strings.TrimSpace(name)
	if !repoNameSafeRegex.MatchString(cleanName) {
		return config.GitHubRepoItem{}, errors.New("nome de repositório inválido (use apenas letras, números, '-', '_' e '.')")
	}
	sa, ok, err := m.loadAuth()
	if err != nil || !ok || sa.Token == "" {
		return config.GitHubRepoItem{}, errors.New("conecte sua conta GitHub primeiro")
	}
	var created struct {
		ID            int64  `json:"id"`
		Name          string `json:"name"`
		FullName      string `json:"full_name"`
		Private       bool   `json:"private"`
		DefaultBranch string `json:"default_branch"`
		CloneURL      string `json:"clone_url"`
		HTMLURL       string `json:"html_url"`
		Description   string `json:"description"`
		UpdatedAt     string `json:"updated_at"`
		Owner         struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	payload := map[string]any{
		"name":        cleanName,
		"description": strings.TrimSpace(description),
		"private":     isPrivate,
		"auto_init":   false,
	}
	if err := m.ghAPI(ctx, sa.Token, http.MethodPost, "/user/repos", payload, &created); err != nil {
		return config.GitHubRepoItem{}, err
	}
	defBr := created.DefaultBranch
	if defBr == "" {
		defBr = config.DefaultBranchName
	}
	return config.GitHubRepoItem{
		ID:            created.ID,
		Name:          created.Name,
		FullName:      created.FullName,
		Owner:         created.Owner.Login,
		Private:       created.Private,
		DefaultBranch: defBr,
		CloneURL:      created.CloneURL,
		HTMLURL:       created.HTMLURL,
		Description:   created.Description,
		UpdatedAt:     created.UpdatedAt,
	}, nil
}

// NormalizeRepoLink valida e padroniza o link de repositório GitHub (somente https://github.com/owner/repo.git).
func NormalizeRepoLink(in *config.GitHubRepoLink) (*config.GitHubRepoLink, error) {
	if in == nil {
		return nil, errors.New("configuração do GitHub ausente")
	}
	var owner, repo string
	if rawURL := strings.TrimSpace(in.CloneURL); rawURL != "" {
		if m := githubRepoURLRegex.FindStringSubmatch(rawURL); len(m) == 3 {
			owner, repo = m[1], m[2]
		} else {
			return nil, errors.New("URL de repositório GitHub inválida (esperado https://github.com/usuario/repositorio)")
		}
	} else if full := strings.TrimSpace(in.FullName); full != "" {
		if m := githubFullNameRegex.FindStringSubmatch(full); len(m) == 3 {
			owner, repo = m[1], m[2]
		} else {
			return nil, errors.New("informe o repositório no formato usuario/repositorio")
		}
	} else if strings.TrimSpace(in.Owner) != "" && strings.TrimSpace(in.Repo) != "" {
		owner = strings.TrimSpace(in.Owner)
		repo = strings.TrimSpace(in.Repo)
	} else {
		return nil, errors.New("selecione ou informe um repositório do GitHub")
	}

	if !repoNameSafeRegex.MatchString(owner) || !repoNameSafeRegex.MatchString(repo) {
		return nil, errors.New("owner ou nome de repositório GitHub inválido")
	}

	branch := strings.TrimSpace(in.Branch)
	if branch == "" {
		branch = config.DefaultBranchName
	}
	// Para branches do Git, substitui espaços por '-' se necessário
	if strings.Contains(branch, " ") {
		branch = strings.ReplaceAll(branch, " ", "-")
	}

	return &config.GitHubRepoLink{
		Owner:        owner,
		Repo:         repo,
		FullName:     owner + "/" + repo,
		CloneURL:     fmt.Sprintf("https://github.com/%s/%s.git", owner, repo),
		HTMLURL:      fmt.Sprintf("https://github.com/%s/%s", owner, repo),
		Branch:       branch,
		Private:      in.Private,
		AutoCommit:   in.AutoCommit,
		LastPushedAt: in.LastPushedAt,
	}, nil
}

// ensureSafeGitignore protege contra vazamento acidental de segredos e arquivos internos do DriveSync no GitHub.
func ensureSafeGitignore(localDir string) {
	giPath := filepath.Join(localDir, ".gitignore")
	existing := ""
	if raw, err := os.ReadFile(giPath); err == nil {
		existing = string(raw)
	}
	requiredRules := []string{
		".drivesync/",
		".DriveSync-Quarentena/",
		"*.drivesync.part",
		".vault.key",
		".env",
		".env.*",
		"*.pem",
		"*.key",
		"node_modules/",
	}
	var toAdd []string
	for _, rule := range requiredRules {
		if !strings.Contains(existing, rule) {
			toAdd = append(toAdd, rule)
		}
	}
	if len(toAdd) == 0 {
		return
	}
	var buf strings.Builder
	buf.WriteString(existing)
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		buf.WriteString("\n")
	}
	buf.WriteString("\n# DriveSync — Proteção automática contra vazamento de segredos e metadados\n")
	for _, r := range toAdd {
		buf.WriteString(r + "\n")
	}
	_ = os.WriteFile(giPath, []byte(buf.String()), 0o644)
}

func (m *Manager) runGit(ctx context.Context, dir string, token string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if token != "" {
		// Passa credencial exclusivamente via header HTTP em memória (nunca grava no .git/config nem expõe em ps aux!)
		basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
		env = append(env,
			"GIT_CONFIG_COUNT=1",
			"GIT_CONFIG_KEY_0=http.https://github.com/.extraheader",
			"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic "+basic,
		)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// SyncLocalWithGitHub sincroniza a pasta local com o GitHub (init seguro, .gitignore, pull --rebase seguro, commit e push).
func (m *Manager) SyncLocalWithGitHub(
	ctx context.Context,
	folder config.SyncFolderConfig,
	account config.AccountInfo,
	commitMessage string,
	pushRemote bool,
) (commitHash string, pushed bool, conflictCreated bool, steps []string, err error) {
	if !hasCommand("git") {
		return "", false, false, nil, errors.New("comando 'git' não encontrado neste computador")
	}
	if folder.GitHub == nil {
		return "", false, false, nil, errors.New("esta pasta não possui repositório GitHub vinculado")
	}
	link, normErr := NormalizeRepoLink(folder.GitHub)
	if normErr != nil {
		return "", false, false, nil, normErr
	}

	token := ""
	ghUser := ""
	ghEmail := ""
	if sa, ok, loadErr := m.loadAuth(); loadErr == nil && ok {
		token = sa.Token
		ghUser = config.FirstNonEmpty(sa.Name, sa.Login)
		ghEmail = sa.Email
	}
	if token == "" {
		return "", false, false, nil, errors.New("conecte sua conta GitHub em Serviços para sincronizar com o repositório")
	}

	branch := link.Branch
	if branch == "" {
		branch = config.DefaultBranchName
	}

	// 1. Garante repositório Git local e .gitignore seguro
	if _, statErr := os.Stat(filepath.Join(folder.LocalPath, ".git")); os.IsNotExist(statErr) {
		if out, initErr := m.runGit(ctx, folder.LocalPath, "", "init", "-b", branch); initErr != nil {
			// Fallback para versões antigas de git sem -b
			if _, init2Err := m.runGit(ctx, folder.LocalPath, "", "init"); init2Err != nil {
				return "", false, false, steps, fmt.Errorf("git init falhou: %s", out)
			}
			_, _ = m.runGit(ctx, folder.LocalPath, "", "checkout", "-B", branch)
		}
		steps = append(steps, fmt.Sprintf("Repositório Git local inicializado na branch '%s'", branch))
	}

	ensureSafeGitignore(folder.LocalPath)

	// Garante user.name e user.email locais caso não configurados no Git do PC
	if nameOut, _ := m.runGit(ctx, folder.LocalPath, "", "config", "user.name"); nameOut == "" {
		authorName := config.FirstNonEmpty(ghUser, account.DisplayName, "DriveSync User")
		_, _ = m.runGit(ctx, folder.LocalPath, "", "config", "user.name", authorName)
	}
	if emailOut, _ := m.runGit(ctx, folder.LocalPath, "", "config", "user.email"); emailOut == "" {
		authorEmail := config.FirstNonEmpty(ghEmail, account.Email, "drivesync@users.noreply.github.com")
		_, _ = m.runGit(ctx, folder.LocalPath, "", "config", "user.email", authorEmail)
	}

	// 2. Configura origin apontando estritamente para a URL HTTPS limpa (sem token no .git/config!)
	if existingOrigin, originErr := m.runGit(ctx, folder.LocalPath, "", "remote", "get-url", "origin"); originErr != nil || existingOrigin == "" {
		if out, addErr := m.runGit(ctx, folder.LocalPath, "", "remote", "add", "origin", link.CloneURL); addErr != nil {
			return "", false, false, steps, fmt.Errorf("erro ao configurar origin: %s", out)
		}
	} else if existingOrigin != link.CloneURL {
		_, _ = m.runGit(ctx, folder.LocalPath, "", "remote", "set-url", "origin", link.CloneURL)
	}
	steps = append(steps, fmt.Sprintf("Conectado ao GitHub (%s)", link.FullName))

	// 3. Commit de alterações pendentes antes de puxar (com proteção .gitignore)
	if statusOut, _ := m.runGit(ctx, folder.LocalPath, "", "status", "--porcelain"); statusOut != "" {
		_, _ = m.runGit(ctx, folder.LocalPath, "", "add", "-A")
		msg := strings.TrimSpace(commitMessage)
		if msg == "" {
			msg = fmt.Sprintf("DriveSync sync (%s)", time.Now().Format("2006-01-02 15:04"))
		}
		if out, cErr := m.runGit(ctx, folder.LocalPath, "", "commit", "-m", msg); cErr != nil {
			if !strings.Contains(strings.ToLower(out), "nothing to commit") {
				return "", false, false, steps, fmt.Errorf("git commit falhou: %s", out)
			}
		} else {
			steps = append(steps, fmt.Sprintf("Commit local criado: %s", msg))
		}
	}

	// 4. Fetch + Pull rebase seguro (aborta rebase e cria branch de conflito se divergir!)
	if _, fetchErr := m.runGit(ctx, folder.LocalPath, token, "fetch", "origin", "--prune"); fetchErr == nil {
		if _, refErr := m.runGit(ctx, folder.LocalPath, "", "rev-parse", "--verify", "origin/"+branch); refErr == nil {
			if pullOut, pullErr := m.runGit(ctx, folder.LocalPath, token, "pull", "--rebase", "--autostash", "origin", branch); pullErr != nil {
				_, _ = m.runGit(ctx, folder.LocalPath, "", "rebase", "--abort")
				conflictBranch := fmt.Sprintf("conflict/github-%s", time.Now().Format("20060102-150405"))
				_, _ = m.runGit(ctx, folder.LocalPath, "", "checkout", "-b", conflictBranch)
				conflictCreated = true
				steps = append(steps, fmt.Sprintf("Conflito detectado com GitHub: alterações preservadas na branch '%s' (%s)", conflictBranch, pullOut))
				branch = conflictBranch
			} else {
				steps = append(steps, fmt.Sprintf("Sincronizado (pull --rebase) com origin/%s", branch))
			}
		}
	}

	hashOut, _ := m.runGit(ctx, folder.LocalPath, "", "rev-parse", "--short=10", "HEAD")
	commitHash = strings.TrimSpace(hashOut)

	// 5. Push para GitHub (se solicitado e houver ao menos 1 commit)
	if pushRemote && commitHash != "" {
		if pushOut, pushErr := m.runGit(ctx, folder.LocalPath, token, "push", "-u", "origin", "HEAD:"+branch); pushErr != nil {
			return commitHash, false, conflictCreated, steps, fmt.Errorf("git push para GitHub falhou: %s", pushOut)
		}
		pushed = true
		steps = append(steps, fmt.Sprintf("Enviado (push) para GitHub: %s (%s)", link.FullName, branch))
	}

	return commitHash, pushed, conflictCreated, steps, nil
}
