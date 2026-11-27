package syncer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brendha/drivesync/engine/internal/config"
	"github.com/brendha/drivesync/engine/internal/db"
)

func TestPathTraversalBlockedOnRemoteDownload(t *testing.T) {
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "brendha@gmail.com", DisplayName: "Brendha"})
	localDir := filepath.Join(tmp, "sync-folder")
	_ = os.MkdirAll(localDir, 0o755)

	folder := config.SyncFolderConfig{
		ID:               "f-sec",
		Name:             "Master",
		LocalPath:        localDir,
		RemoteFolderID:   "remote-sec",
		RemoteFolderName: "Master",
		Kind:             config.FolderKindMaster,
		Direction:        config.DirectionBidirectional,
		OnRemoteDelete:   config.RemoteDeleteKeepLocal,
		OnLocalDelete:    config.LocalDeleteIgnore,
		SenderPolicy:     config.SenderPolicy{Mode: config.SenderModeAll, UnknownSenderAction: "allow"},
	}
	_ = store.UpsertFolder(folder)

	md := newMockDrive()
	md.addRemoteFile("../escaped.txt", []byte("pwn!"), "atacante@example.com", "Atacante")

	sy := New(store, md, nil)
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatalf("SyncFolder retornou erro inesperado: %v", err)
	}

	if _, err := os.Stat(filepath.Join(tmp, "escaped.txt")); !os.IsNotExist(err) {
		t.Fatalf("VULNERABILIDADE: arquivo fora da pasta sincronizada foi criado!")
	}
}

func TestProjectDetectionAndGovernanceFlow(t *testing.T) {
	tmp := t.TempDir()
	store, err := db.Open(filepath.Join(tmp, "vcs.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "joao@gmail.com", DisplayName: "João Silva"})
	localDir := filepath.Join(tmp, "DriveMaster")
	_ = os.MkdirAll(localDir, 0o755)
	_ = os.WriteFile(filepath.Join(localDir, "package.json"), []byte(`{"name":"demo"}`), 0o644)
	_ = os.WriteFile(filepath.Join(localDir, "index.ts"), []byte("console.log('v1')"), 0o644)

	folder := config.SyncFolderConfig{
		ID:               "f-vcs",
		Name:             "Drive Master",
		LocalPath:        localDir,
		RemoteFolderID:   "remote-vcs",
		RemoteFolderName: "Drive Master",
		Kind:             config.FolderKindMaster,
		Direction:        config.DirectionBidirectional,
		OnRemoteDelete:   config.RemoteDeleteKeepLocal,
		OnLocalDelete:    config.LocalDeleteIgnore,
		SenderPolicy:     config.SenderPolicy{Mode: config.SenderModeAll, UnknownSenderAction: "allow"},
	}
	_ = store.UpsertFolder(folder)

	md := newMockDrive()
	sy := New(store, md, nil)

	// 1. Sync inicial gera main + branch pessoal do João + detecção de projeto
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatalf("SyncFolder falhou: %v", err)
	}
	graph, err := sy.GetFolderGraph(context.Background(), folder.ID)
	if err != nil {
		t.Fatalf("GetFolderGraph falhou: %v", err)
	}
	if !graph.Project.IsProject || !strings.Contains(graph.Project.ProjectKind, "Node.js") {
		t.Fatalf("esperava projeto Node.js detectado, obtido: %+v", graph.Project)
	}

	joaoBr, okJoao, _ := store.GetBranch(folder.ID, "João")
	if !okJoao || joaoBr.Kind != config.BranchKindPersonal || joaoBr.PersonalPath == "" {
		t.Fatalf("esperava branch pessoal 'João' com PersonalPath, obtido ok=%v br=%+v", okJoao, joaoBr)
	}
	_ = os.WriteFile(filepath.Join(joaoBr.PersonalPath, "feature.ts"), []byte("export const a = 1;"), 0o644)
	if _, err := sy.CreateManualCommit(context.Background(), folder.ID, "Feature do João", "João"); err != nil {
		t.Fatalf("commit pessoal do João falhou: %v", err)
	}

	// 2. Ownership enforcement: Luiz NÃO pode commitar na branch pessoal do João!
	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "luiz@gmail.com", DisplayName: "Luiz Costa"})
	luizBr, createdLuiz := sy.EnsureUserPersonalBranch(context.Background(), md, folder, config.DefaultSettings(), config.AccountInfo{Email: "luiz@gmail.com", DisplayName: "Luiz Costa"})
	if !createdLuiz || luizBr.Name != "Luiz" {
		t.Fatalf("esperava branch pessoal 'Luiz', obtido: %+v", luizBr)
	}
	if _, err := sy.CreateManualCommit(context.Background(), folder.ID, "Tentativa indevida", "João"); err == nil {
		t.Fatalf("SEGURANÇA: Luiz conseguiu commitar na branch pessoal do João!")
	}
	_ = os.WriteFile(filepath.Join(luizBr.PersonalPath, "luiz.ts"), []byte("export const b = 2;"), 0o644)

	// 3. Pair merge: João propõe merge com Luiz -> Luiz aceita -> cria branch "João + Luiz" preservando pastas pessoais!
	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "joao@gmail.com", DisplayName: "João Silva"})
	pairMR, err := sy.CreateMergeRequest(context.Background(), folder.ID, "João", "Luiz", "", "Trabalhar juntos")
	if err != nil {
		t.Fatalf("CreateMergeRequest pair falhou: %v", err)
	}
	if pairMR.ResultBranchName != "João + Luiz" {
		t.Fatalf("esperava resultBranchName 'João + Luiz', obtido %q", pairMR.ResultBranchName)
	}

	// Luiz aceita -> executa automaticamente e cria "João + Luiz"
	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "luiz@gmail.com", DisplayName: "Luiz Costa"})
	pairMR, err = sy.VoteMergeRequest(context.Background(), folder.ID, pairMR.ID, "", "", "approve", "Bora!", true)
	if err != nil || pairMR.Status != "merged" {
		t.Fatalf("esperava pairMR merged após aceite do Luiz, status=%q err=%v", pairMR.Status, err)
	}
	collabBr, okCollab, _ := store.GetBranch(folder.ID, "João + Luiz")
	if !okCollab || collabBr.Kind != config.BranchKindCollaborative {
		t.Fatalf("esperava branch colaborativa 'João + Luiz' criada, ok=%v br=%+v", okCollab, collabBr)
	}
	// Verifica que a pasta pessoal do João NÃO foi desfeita!
	if _, err := os.Stat(filepath.Join(joaoBr.PersonalPath, "feature.ts")); err != nil {
		t.Fatalf("pasta pessoal do João não deveria ser desfeita após merge: %v", err)
	}

	// 4. Regra dos >= 3 votos para subir para 'main' em pasta compartilhada!
	// 4a) Merge direto para main sem votação deve ser BLOQUEADO
	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "joao@gmail.com", DisplayName: "João Silva"})
	if _, err := sy.MergeBranch(context.Background(), folder.ID, "João", "keep_both"); err == nil {
		t.Fatalf("SEGURANÇA: merge direto para main sem 3 votos deveria ser bloqueado!")
	}

	// 4b) Proposta para main começa com 1/3 voto (João) -> tentar executar falha
	mainMR, err := sy.CreateMergeRequest(context.Background(), folder.ID, "João", "main", "Subir feature para main", "")
	if err != nil || mainMR.RequiredVotes < 3 || mainMR.ApprovalCount != 1 {
		t.Fatalf("esperava mainMR com requiredVotes>=3 e 1 voto, obtido: %+v err=%v", mainMR, err)
	}
	if _, err := sy.ExecuteMergeRequest(context.Background(), folder.ID, mainMR.ID, "keep_both"); err == nil {
		t.Fatalf("SEGURANÇA: executou merge na main com apenas 1 voto!")
	}

	// 4c) Voto duplicado do João NÃO deve contar como 2º voto!
	mainMR, _ = sy.VoteMergeRequest(context.Background(), folder.ID, mainMR.ID, "", "", "approve", "Tentando votar 2x", false)
	if mainMR.ApprovalCount != 1 {
		t.Fatalf("SEGURANÇA: voto duplicado do mesmo e-mail aumentou contagem para %d!", mainMR.ApprovalCount)
	}

	// 4d) 2º voto (Luiz) -> ainda insuficiente (2/3)
	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "luiz@gmail.com", DisplayName: "Luiz Costa"})
	mainMR, err = sy.VoteMergeRequest(context.Background(), folder.ID, mainMR.ID, "", "", "approve", "Aprovado por Luiz", true)
	if err != nil || mainMR.ApprovalCount != 2 || mainMR.Status == "merged" {
		t.Fatalf("com 2/3 votos ainda não deveria mergear na main: %+v err=%v", mainMR, err)
	}

	// 4e) 3º voto (Brendha) -> atinge 3/3 votos -> MERGE EXECUTADO na main e pasta pessoal preservada + sincronizada!
	_ = store.SaveAccount(config.AccountInfo{Connected: true, Email: "brendha@gmail.com", DisplayName: "Brendha"})
	mainMR, err = sy.VoteMergeRequest(context.Background(), folder.ID, mainMR.ID, "", "", "approve", "Aprovado pela Brendha", true)
	if err != nil || mainMR.ApprovalCount != 3 || mainMR.Status != "merged" {
		t.Fatalf("com 3/3 votos deveria concluir merge na main: %+v err=%v", mainMR, err)
	}
	// Verifica que feature.ts foi promovido para main e index.ts sincronizado de volta para pasta pessoal do João
	if _, err := os.Stat(filepath.Join(localDir, "feature.ts")); err != nil {
		t.Fatalf("esperava feature.ts promovido na main: %v", err)
	}
	if _, err := os.Stat(filepath.Join(joaoBr.PersonalPath, "index.ts")); err != nil {
		t.Fatalf("esperava pasta pessoal do João sincronizada com arquivos da main: %v", err)
	}

	// 5. Conflito automático cria branch conflict/...
	_ = os.WriteFile(filepath.Join(localDir, "index.ts"), []byte("versao-local-conflitante"), 0o644)
	for _, obj := range md.filesByID {
		if obj.entry.RelativePath == "index.ts" {
			obj.entry.MD5 = "remotehashdiferente"
			obj.entry.ModTime = time.Now().Add(2 * time.Minute)
			obj.content = []byte("versao-remota-outro-user")
		}
	}
	if err := sy.SyncFolder(context.Background(), folder.ID); err != nil {
		t.Fatalf("SyncFolder com conflito falhou: %v", err)
	}
	branches, _ := store.ListBranches(folder.ID)
	foundConflictBranch := false
	for _, b := range branches {
		if b.IsConflict && strings.HasPrefix(b.Name, "conflict/") {
			foundConflictBranch = true
			break
		}
	}
	if !foundConflictBranch {
		t.Fatalf("esperava branch de conflito criada automaticamente, branches=%+v", branches)
	}
}
