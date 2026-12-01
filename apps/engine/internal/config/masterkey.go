package config

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const masterKeyLen = 32

var masterKeyMu sync.Mutex

// LoadOrCreateMasterKey carrega ou cria atomicamente a chave mestra AES-256 (.vault.key)
// no dataDir informado, evitando condições de corrida entre módulos concorrentes.
func LoadOrCreateMasterKey(dataDir string) ([]byte, error) {
	if dataDir == "" {
		return nil, errors.New("dataDir vazio para chave mestra")
	}

	masterKeyMu.Lock()
	defer masterKeyMu.Unlock()

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}

	keyPath := filepath.Join(dataDir, ".vault.key")
	if raw, err := os.ReadFile(keyPath); err == nil && len(raw) == masterKeyLen {
		out := make([]byte, masterKeyLen)
		copy(out, raw)
		return out, nil
	}

	key := make([]byte, masterKeyLen)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_, writeErr := f.Write(key)
		closeErr := f.Close()
		if writeErr != nil {
			_ = os.Remove(keyPath)
			return nil, writeErr
		}
		if closeErr != nil {
			_ = os.Remove(keyPath)
			return nil, closeErr
		}
		return key, nil
	}

	if os.IsExist(err) {
		if raw, rErr := os.ReadFile(keyPath); rErr == nil && len(raw) == masterKeyLen {
			out := make([]byte, masterKeyLen)
			copy(out, raw)
			return out, nil
		}
		// Arquivo existente porém corrompido/tamanho inválido: substitui atomicamente via temp + rename.
		tmp, tmpErr := os.CreateTemp(dataDir, ".vault.key.tmp-*")
		if tmpErr != nil {
			return nil, tmpErr
		}
		tmpName := tmp.Name()
		_ = tmp.Chmod(0o600)
		if _, wErr := tmp.Write(key); wErr != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return nil, wErr
		}
		if cErr := tmp.Close(); cErr != nil {
			_ = os.Remove(tmpName)
			return nil, cErr
		}
		if renErr := os.Rename(tmpName, keyPath); renErr != nil {
			_ = os.Remove(tmpName)
			return nil, renErr
		}
		return key, nil
	}

	return nil, err
}
