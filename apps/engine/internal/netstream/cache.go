package netstream

import (
	"container/list"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBlockSize       int64 = 1 << 20   // 1 MiB por bloco
	DefaultCacheMaxSize    int64 = 512 << 20 // 512 MiB em disco (L2)
	MinCacheMaxSize        int64 = 16 << 20
	DefaultRAMCacheMaxSize int64 = 16 << 20 // 16 MiB em RAM quente (L1) para latência < 0.1 ms sem I/O de disco
)

type diskWriteJob struct {
	fileID   string
	blockIdx int64
	data     []byte
}

type cacheEntry struct {
	key    string
	ramKey ramBlockKey
	path   string
	size   int64
}

type ramBlockKey struct {
	fileID   string
	blockIdx int64
}

type ramCacheEntry struct {
	key  ramBlockKey
	data []byte
	size int64
}

// BlockCache implementa um cache híbrido de 2 níveis:
// - L1 em RAM quente com chave struct zero-allocation (ramBlockKey -> sem SHA-256/GC no fast-path, < 0.05 ms);
// - L2 persistido em disco (LRU de 16-4096 MiB) para reaproveitamento entre sessões em streaming direto /cloud/.
type BlockCache struct {
	mu        sync.Mutex
	dir       string
	blockSize int64
	maxBytes  int64
	curBytes  int64
	hits      int64
	misses    int64
	ll        *list.List
	entries   map[string]*list.Element

	// L1 Hot RAM LRU (compartilhado somente-leitura entre múltiplos jogadores, zero alocação por hit)
	ramMaxBytes int64
	ramCurBytes int64
	ramHits     int64
	ramLL       *list.List
	ramEntries  map[ramBlockKey]*list.Element

	// Fila assíncrona limitada para escrita L2 em disco sem bloquear a entrega do bloco ao jogo
	asyncWrites chan diskWriteJob
}

func NewBlockCache(dir string, maxBytes int64, blockSize int64) (*BlockCache, error) {
	if blockSize <= 0 {
		blockSize = DefaultBlockSize
	}
	if maxBytes <= 0 {
		maxBytes = DefaultCacheMaxSize
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	ramMax := DefaultRAMCacheMaxSize
	if ramMax > maxBytes {
		ramMax = maxBytes
	}
	bc := &BlockCache{
		dir:         dir,
		blockSize:   blockSize,
		maxBytes:    maxBytes,
		ll:          list.New(),
		entries:     make(map[string]*list.Element),
		ramMaxBytes: ramMax,
		ramLL:       list.New(),
		ramEntries:  make(map[ramBlockKey]*list.Element),
		asyncWrites: make(chan diskWriteJob, 24),
	}
	bc.scanExistingLocked()
	bc.evictLocked()
	go bc.diskWriteWorker()
	return bc, nil
}

func (c *BlockCache) diskWriteWorker() {
	for job := range c.asyncWrites {
		_ = c.Put(job.fileID, job.blockIdx, job.data)
	}
}

// PutAsync coloca imediatamente o bloco no cache L1 em RAM (< 0.05 ms, zero alocação/SHA-256, zero bloqueio de disco)
// e enfileira a persistência L2 em background. Se a fila estiver cheia, mantém em RAM sem atrasar o jogo.
func (c *BlockCache) PutAsync(fileID string, blockIdx int64, data []byte) {
	if len(data) == 0 {
		return
	}
	rk := ramBlockKey{fileID: fileID, blockIdx: blockIdx}
	c.mu.Lock()
	c.putRAMLocked(rk, data)
	c.mu.Unlock()

	select {
	case c.asyncWrites <- diskWriteJob{fileID: fileID, blockIdx: blockIdx, data: data}:
	default:
		// Fila de disco saturada (ex.: eMMC ocupado): mantém no L1 RAM e evita stall no jogo.
	}
}

// PutRAMOnly armazena o bloco apenas no cache quente L1 em RAM (< 0.05 ms, ZERO SHA-256, ZERO escrita em disco).
// Ideal para servir WebDAV ao rclone VFS (--vfs-cache-mode full), que já persiste o cache no disco,
// eliminando 100% da dupla escrita em SSD/eMMC durante telas de loading.
func (c *BlockCache) PutRAMOnly(fileID string, blockIdx int64, data []byte) {
	if len(data) == 0 {
		return
	}
	rk := ramBlockKey{fileID: fileID, blockIdx: blockIdx}
	c.mu.Lock()
	c.putRAMLocked(rk, data)
	c.mu.Unlock()
}

func (c *BlockCache) BlockSize() int64 {
	return c.blockSize
}

func blockKey(fileID string, blockIdx int64) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", fileID, blockIdx)))
	return hex.EncodeToString(sum[:16])
}

func (c *BlockCache) scanExistingLocked() {
	dirEntries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type diskItem struct {
		key     string
		path    string
		size    int64
		modTime time.Time
	}
	var found []diskItem
	for _, de := range dirEntries {
		if de.IsDir() || !strings.HasSuffix(de.Name(), ".blk") {
			continue
		}
		info, err := de.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		key := strings.TrimSuffix(de.Name(), ".blk")
		found = append(found, diskItem{
			key:     key,
			path:    filepath.Join(c.dir, de.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	// Mais antigos primeiro na cauda (Back) e mais recentes na frente (Front)
	sort.Slice(found, func(i, j int) bool {
		return found[i].modTime.Before(found[j].modTime)
	})
	for _, it := range found {
		el := c.ll.PushFront(&cacheEntry{
			key:  it.key,
			path: it.path,
			size: it.size,
		})
		c.entries[it.key] = el
		c.curBytes += it.size
	}
}

// Has verifica rapidamente se o bloco já existe em L1 (RAM, zero alocação) ou L2 (disco) sem contar hit/miss.
func (c *BlockCache) Has(fileID string, blockIdx int64) bool {
	rk := ramBlockKey{fileID: fileID, blockIdx: blockIdx}
	c.mu.Lock()
	if _, ok := c.ramEntries[rk]; ok {
		c.mu.Unlock()
		return true
	}
	hasDiskEntries := len(c.entries) > 0
	c.mu.Unlock()
	if !hasDiskEntries {
		return false
	}
	key := blockKey(fileID, blockIdx)
	c.mu.Lock()
	_, ok := c.entries[key]
	c.mu.Unlock()
	return ok
}

func (c *BlockCache) putRAMLocked(rk ramBlockKey, data []byte) {
	if c.ramMaxBytes <= 0 || len(data) == 0 || int64(len(data)) > c.ramMaxBytes {
		return
	}
	sz := int64(len(data))
	if existing, ok := c.ramEntries[rk]; ok {
		ent := existing.Value.(*ramCacheEntry)
		c.ramCurBytes -= ent.size
		ent.data = data
		ent.size = sz
		c.ramCurBytes += sz
		c.ramLL.MoveToFront(existing)
	} else {
		el := c.ramLL.PushFront(&ramCacheEntry{
			key:  rk,
			data: data,
			size: sz,
		})
		c.ramEntries[rk] = el
		c.ramCurBytes += sz
	}
	c.evictRAMLocked()
}

func (c *BlockCache) evictRAMLocked() {
	for c.ramCurBytes > c.ramMaxBytes && c.ramLL.Len() > 0 {
		tail := c.ramLL.Back()
		if tail == nil {
			break
		}
		ent := tail.Value.(*ramCacheEntry)
		c.ramLL.Remove(tail)
		delete(c.ramEntries, ent.key)
		c.ramCurBytes -= ent.size
		if c.ramCurBytes < 0 {
			c.ramCurBytes = 0
		}
	}
}

func (c *BlockCache) removeRAMLocked(rk ramBlockKey) {
	if rk.fileID == "" {
		return
	}
	if el, ok := c.ramEntries[rk]; ok {
		ent := el.Value.(*ramCacheEntry)
		c.ramLL.Remove(el)
		delete(c.ramEntries, rk)
		c.ramCurBytes -= ent.size
		if c.ramCurBytes < 0 {
			c.ramCurBytes = 0
		}
	}
}

func (c *BlockCache) Get(fileID string, blockIdx int64) ([]byte, bool) {
	rk := ramBlockKey{fileID: fileID, blockIdx: blockIdx}

	c.mu.Lock()
	// 1) Fast-path L1: RAM quente (< 0.05 ms, ZERO SHA-256, ZERO alocação, ZERO syscall)
	if ramEl, ok := c.ramEntries[rk]; ok {
		ent := ramEl.Value.(*ramCacheEntry)
		c.ramLL.MoveToFront(ramEl)
		c.ramHits++
		c.hits++
		data := ent.data
		c.mu.Unlock()
		return data, true
	}
	hasDiskEntries := len(c.entries) > 0
	if !hasDiskEntries {
		c.misses++
		c.mu.Unlock()
		return nil, false
	}
	c.mu.Unlock()

	// 2) L2: Disco persistente (só calcula SHA-256 quando realmente há itens L2 em disco)
	key := blockKey(fileID, blockIdx)
	c.mu.Lock()
	el, ok := c.entries[key]
	if !ok {
		c.misses++
		c.mu.Unlock()
		return nil, false
	}
	ent := el.Value.(*cacheEntry)
	ent.ramKey = rk
	path := ent.path
	c.ll.MoveToFront(el)
	c.mu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		c.mu.Lock()
		if curEl, stillThere := c.entries[key]; stillThere {
			c.removeElementLocked(curEl, false)
		}
		c.misses++
		c.mu.Unlock()
		return nil, false
	}

	c.mu.Lock()
	c.hits++
	c.putRAMLocked(rk, data)
	c.mu.Unlock()
	return data, true
}

func (c *BlockCache) Put(fileID string, blockIdx int64, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	rk := ramBlockKey{fileID: fileID, blockIdx: blockIdx}
	key := blockKey(fileID, blockIdx)
	dstPath := filepath.Join(c.dir, key+".blk")
	tmpPath := fmt.Sprintf("%s.%d.tmp", dstPath, time.Now().UnixNano())

	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	sz := int64(len(data))
	c.mu.Lock()
	defer c.mu.Unlock()

	if existing, ok := c.entries[key]; ok {
		ent := existing.Value.(*cacheEntry)
		c.curBytes -= ent.size
		ent.size = sz
		ent.path = dstPath
		ent.ramKey = rk
		c.curBytes += sz
		c.ll.MoveToFront(existing)
	} else {
		el := c.ll.PushFront(&cacheEntry{
			key:    key,
			ramKey: rk,
			path:   dstPath,
			size:   sz,
		})
		c.entries[key] = el
		c.curBytes += sz
	}

	// Promove imediatamente para L1 RAM para os próximos jogadores receberem em < 0.05 ms
	c.putRAMLocked(rk, data)
	c.evictLocked()
	return nil
}

func (c *BlockCache) removeElementLocked(el *list.Element, deleteFile bool) {
	ent := el.Value.(*cacheEntry)
	c.ll.Remove(el)
	delete(c.entries, ent.key)
	c.removeRAMLocked(ent.ramKey)
	c.curBytes -= ent.size
	if c.curBytes < 0 {
		c.curBytes = 0
	}
	if deleteFile {
		_ = os.Remove(ent.path)
	}
}

func (c *BlockCache) evictLocked() {
	for c.curBytes > c.maxBytes && c.ll.Len() > 0 {
		tail := c.ll.Back()
		if tail == nil {
			break
		}
		c.removeElementLocked(tail, true)
	}
}

func (c *BlockCache) SetMaxBytes(maxBytes int64) {
	if maxBytes <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxBytes = maxBytes
	c.evictLocked()
}

// SetRAMMaxBytes ajusta dinamicamente o tamanho do cache L1 em RAM conforme o perfil de hardware
// (independente do teto L2 de disco, permitindo 160-640 MiB de RAM quente em PCs de 8-32 GB).
func (c *BlockCache) SetRAMMaxBytes(maxBytes int64) {
	if maxBytes < 0 {
		maxBytes = 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ramMaxBytes = maxBytes
	c.evictRAMLocked()
}

func (c *BlockCache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for el := c.ll.Front(); el != nil; {
		next := el.Next()
		c.removeElementLocked(el, true)
		el = next
	}
	c.curBytes = 0
	c.hits = 0
	c.misses = 0

	c.ramLL.Init()
	c.ramEntries = make(map[ramBlockKey]*list.Element)
	c.ramCurBytes = 0
	c.ramHits = 0

	// Remove quaisquer arquivos residuais (.blk ou .tmp)
	if items, err := os.ReadDir(c.dir); err == nil {
		for _, de := range items {
			if !de.IsDir() {
				_ = os.Remove(filepath.Join(c.dir, de.Name()))
			}
		}
	}
	return nil
}

func (c *BlockCache) Stats() (hits, misses, curBytes, maxBytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hits, c.misses, c.curBytes, c.maxBytes
}

func (c *BlockCache) RAMStats() (ramHits, ramCurBytes, ramMaxBytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ramHits, c.ramCurBytes, c.ramMaxBytes
}
