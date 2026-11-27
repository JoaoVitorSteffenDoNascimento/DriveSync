package tools

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var vaultMagic = []byte{'D', 'S', 'V', '1'}

const (
	vaultSaltSize      = 16
	vaultNonceSize     = 12
	vaultChunkSize     = 64 * 1024 // 64 KiB por chunk para baixo uso de RAM em arquivos grandes
	vaultPBKDF2Iters   = 100000
	vaultKeyLen        = 32 // AES-256
	vaultMaxChunkFrame = 4 << 20
)

// deriveVaultKey implementa PBKDF2-HMAC-SHA256 (RFC 2898) em Go puro com 100.000 iterações.
func deriveVaultKey(passphrase string, salt []byte, iterations, keyLen int) []byte {
	prf := hmac.New(sha256.New, []byte(passphrase))
	hashLen := prf.Size()
	numBlocks := (keyLen + hashLen - 1) / hashLen

	var buf [4]byte
	dk := make([]byte, 0, numBlocks*hashLen)
	u := make([]byte, hashLen)
	t := make([]byte, hashLen)

	for block := 1; block <= numBlocks; block++ {
		prf.Reset()
		_, _ = prf.Write(salt)
		binary.BigEndian.PutUint32(buf[:], uint32(block))
		_, _ = prf.Write(buf[:])
		u = prf.Sum(u[:0])
		copy(t, u)

		for i := 1; i < iterations; i++ {
			prf.Reset()
			_, _ = prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

func makeChunkNonce(baseNonce []byte, chunkIdx uint64) []byte {
	nonce := make([]byte, vaultNonceSize)
	copy(nonce, baseNonce)
	var idxBytes [8]byte
	binary.BigEndian.PutUint64(idxBytes[:], chunkIdx)
	for i := 0; i < 8; i++ {
		nonce[vaultNonceSize-8+i] ^= idxBytes[i]
	}
	return nonce
}

func makeChunkAAD(chunkIdx uint64, isFinal bool) []byte {
	var aad [4 + 8 + 1]byte
	copy(aad[0:4], vaultMagic)
	binary.BigEndian.PutUint64(aad[4:12], chunkIdx)
	if isFinal {
		aad[12] = 1
	}
	return aad[:]
}

// VaultEncryptFile cifra srcPath em streaming AES-256-GCM (chunks autenticados de 64 KiB)
// usando chave derivada por PBKDF2-HMAC-SHA256 (100.000 iterações) + salt aleatório de 16 bytes.
func VaultEncryptFile(srcPath, dstPath, passphrase string) (string, int64, error) {
	if strings.TrimSpace(passphrase) == "" {
		return "", 0, errors.New("informe uma senha para cifrar o arquivo no Cofre E2E")
	}
	srcClean := filepath.Clean(strings.TrimSpace(srcPath))
	if srcClean == "" || srcClean == "." {
		return "", 0, errors.New("caminho de origem inválido")
	}
	if strings.TrimSpace(dstPath) == "" {
		dstPath = srcClean + ".dsvault"
	}
	dstClean := filepath.Clean(dstPath)
	if srcClean == dstClean {
		return "", 0, errors.New("o arquivo de destino deve ser diferente do arquivo de origem")
	}

	in, err := os.Open(srcClean)
	if err != nil {
		return "", 0, err
	}
	defer in.Close()

	st, err := in.Stat()
	if err != nil {
		return "", 0, err
	}
	if st.IsDir() {
		return "", 0, errors.New("selecione um arquivo regular, não um diretório")
	}

	if err := os.MkdirAll(filepath.Dir(dstClean), 0o755); err != nil {
		return "", 0, err
	}
	tmpPath := dstClean + ".dsvault.tmp"
	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	cleanup := true
	defer func() {
		_ = out.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	salt := make([]byte, vaultSaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", 0, err
	}
	baseNonce := make([]byte, vaultNonceSize)
	if _, err := io.ReadFull(rand.Reader, baseNonce); err != nil {
		return "", 0, err
	}

	key := deriveVaultKey(passphrase, salt, vaultPBKDF2Iters, vaultKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", 0, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", 0, err
	}

	// Header: MAGIC(4) + SALT(16) + BASENONCE(12) + CHUNKSIZE(4) = 36 bytes
	var header [4 + vaultSaltSize + vaultNonceSize + 4]byte
	copy(header[0:4], vaultMagic)
	copy(header[4:4+vaultSaltSize], salt)
	copy(header[4+vaultSaltSize:4+vaultSaltSize+vaultNonceSize], baseNonce)
	binary.BigEndian.PutUint32(header[4+vaultSaltSize+vaultNonceSize:], uint32(vaultChunkSize))
	if _, err := out.Write(header[:]); err != nil {
		return "", 0, err
	}

	plainBuf := make([]byte, vaultChunkSize)
	var lenBuf [4]byte
	var chunkIdx uint64
	var writtenBytes int64 = int64(len(header))

	for {
		n, readErr := io.ReadFull(in, plainBuf)
		isFinal := errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF)
		if readErr != nil && !isFinal {
			return "", 0, readErr
		}
		// Mesmo para arquivos vazios (0 bytes), escrevemos um chunk final autenticado
		if n == 0 && chunkIdx > 0 && errors.Is(readErr, io.EOF) {
			break
		}

		// Se lemos um bloco cheio sem EOF, checa se ainda há mais bytes adiante
		if !isFinal {
			var peek [1]byte
			pn, pErr := in.Read(peek[:])
			if pn == 0 && errors.Is(pErr, io.EOF) {
				isFinal = true
			} else if pn == 1 {
				// Volta 1 byte no arquivo de entrada para o próximo chunk
				if _, sErr := in.Seek(-1, io.SeekCurrent); sErr != nil {
					return "", 0, sErr
				}
			} else if pErr != nil {
				return "", 0, pErr
			}
		}

		nonce := makeChunkNonce(baseNonce, chunkIdx)
		aad := makeChunkAAD(chunkIdx, isFinal)
		sealed := gcm.Seal(nil, nonce, plainBuf[:n], aad)

		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(sealed)))
		if _, err := out.Write(lenBuf[:]); err != nil {
			return "", 0, err
		}
		if _, err := out.Write(sealed); err != nil {
			return "", 0, err
		}
		writtenBytes += 4 + int64(len(sealed))
		chunkIdx++
		if isFinal {
			break
		}
	}

	if err := out.Close(); err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmpPath, dstClean); err != nil {
		return "", 0, err
	}
	cleanup = false
	return dstClean, writtenBytes, nil
}

// VaultDecryptFile decifra um arquivo no formato DSV1 gerado por VaultEncryptFile.
// Falha com erro claro se a senha estiver incorreta ou se o arquivo tiver sido adulterado/truncado.
func VaultDecryptFile(srcPath, dstPath, passphrase string) (string, int64, error) {
	if strings.TrimSpace(passphrase) == "" {
		return "", 0, errors.New("informe a senha para decifrar o arquivo do Cofre E2E")
	}
	srcClean := filepath.Clean(strings.TrimSpace(srcPath))
	if srcClean == "" || srcClean == "." {
		return "", 0, errors.New("caminho do arquivo cifrado inválido")
	}
	if strings.TrimSpace(dstPath) == "" {
		if strings.HasSuffix(srcClean, ".dsvault") {
			dstPath = strings.TrimSuffix(srcClean, ".dsvault")
		} else {
			dstPath = srcClean + ".decrypted"
		}
	}
	dstClean := filepath.Clean(dstPath)
	if srcClean == dstClean {
		return "", 0, errors.New("o arquivo de destino deve ser diferente do arquivo de origem")
	}

	in, err := os.Open(srcClean)
	if err != nil {
		return "", 0, err
	}
	defer in.Close()

	var header [4 + vaultSaltSize + vaultNonceSize + 4]byte
	if _, err := io.ReadFull(in, header[:]); err != nil {
		return "", 0, errors.New("arquivo inválido ou truncado (cabeçalho DSV1 ausente)")
	}
	if !bytes.Equal(header[0:4], vaultMagic) {
		return "", 0, errors.New("formato não reconhecido (esperado cabeçalho mágico DSV1)")
	}

	salt := header[4 : 4+vaultSaltSize]
	baseNonce := header[4+vaultSaltSize : 4+vaultSaltSize+vaultNonceSize]
	chunkSize := binary.BigEndian.Uint32(header[4+vaultSaltSize+vaultNonceSize:])
	if chunkSize == 0 || chunkSize > vaultMaxChunkFrame {
		return "", 0, errors.New("tamanho de bloco DSV1 inválido")
	}

	key := deriveVaultKey(passphrase, salt, vaultPBKDF2Iters, vaultKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", 0, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", 0, err
	}

	if err := os.MkdirAll(filepath.Dir(dstClean), 0o755); err != nil {
		return "", 0, err
	}
	tmpPath := dstClean + ".dsdec.tmp"
	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", 0, err
	}
	cleanup := true
	defer func() {
		_ = out.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	var lenBuf [4]byte
	var chunkIdx uint64
	var totalWritten int64
	sawFinal := false

	for {
		_, err := io.ReadFull(in, lenBuf[:])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", 0, errors.New("arquivo cifrado truncado inesperadamente")
		}
		frameLen := binary.BigEndian.Uint32(lenBuf[:])
		if frameLen < uint32(gcm.Overhead()) || frameLen > chunkSize+uint32(gcm.Overhead())+64 {
			return "", 0, errors.New("tamanho de frame cifrado inválido")
		}

		frame := make([]byte, frameLen)
		if _, err := io.ReadFull(in, frame); err != nil {
			return "", 0, errors.New("bloco cifrado incompleto")
		}

		// Verifica se este é o último frame do arquivo
		var peek [1]byte
		pn, pErr := in.Read(peek[:])
		isFinal := pn == 0 && errors.Is(pErr, io.EOF)
		if pn == 1 {
			if _, sErr := in.Seek(-1, io.SeekCurrent); sErr != nil {
				return "", 0, sErr
			}
		} else if pErr != nil && !errors.Is(pErr, io.EOF) {
			return "", 0, pErr
		}

		nonce := makeChunkNonce(baseNonce, chunkIdx)
		aad := makeChunkAAD(chunkIdx, isFinal)
		plain, decErr := gcm.Open(nil, nonce, frame, aad)
		if decErr != nil {
			return "", 0, fmt.Errorf("falha na descriptografia (senha incorreta ou arquivo adulterado)")
		}
		if len(plain) > 0 {
			if _, err := out.Write(plain); err != nil {
				return "", 0, err
			}
			totalWritten += int64(len(plain))
		}
		chunkIdx++
		if isFinal {
			sawFinal = true
			break
		}
	}

	if !sawFinal {
		return "", 0, errors.New("arquivo cifrado incompleto (marcador final ausente)")
	}
	if err := out.Close(); err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmpPath, dstClean); err != nil {
		return "", 0, err
	}
	cleanup = false
	return dstClean, totalWritten, nil
}
