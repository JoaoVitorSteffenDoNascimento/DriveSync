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
	DefaultRAMCacheMaxSize int64 = 8 << 20 // 8 MiB em RAM quente (L1) para latência < 0.1 ms em multi-jogador
)

type cacheEntry struct {
	key  string
	path string
	size int64
}

type ramCacheEntry struct {
	key  string
	data []byte
	size int64
}

// BlockCache implementa um cache híbrido de 2 níveis:
// - L1 em RAM quente (pequeno LRU configurável, ex.: 4-16 MiB) para servir vários jogadores em < 0.1 ms sem I/O de disco;
// - L2 persistido em disco (LRU de 16-4096 MiB) para reaproveitamento entre sessões sem estourar o orçamento de RAM.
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

	// L1 Hot RAM LRU (compartilhado somente-leitura entre múltiplos jogadores)
	ramMaxBytes int64
	ramCurBytes int64
	ramHits     int64
	ramLL       *list.List
	ramEntries  map[string]*list.Element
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
		ramEntries:  make(map[string]*list.Element),
	}
	bc.scanExistingLocked()
	bc.evictLocked()
	return bc, nil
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

// Has verifica rapidamente se o bloco já existe em L1 (RAM) ou L2 (disco) sem contar hit/miss.
func (c *BlockCache) Has(fileID string, blockIdx int64) bool {
	key := blockKey(fileID, blockIdx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.ramEntries[key]; ok {
		return true
	}
	_, ok := c.entries[key]
	return ok
}

func (c *BlockCache) putRAMLocked(key string, data []byte) {
	if c.ramMaxBytes <= 0 || len(data) == 0 || int64(len(data)) > c.ramMaxBytes {
		return
	}
	sz := int64(len(data))
	if existing, ok := c.ramEntries[key]; ok {
		ent := existing.Value.(*ramCacheEntry)
		c.ramCurBytes -= ent.size
		ent.data = data
		ent.size = sz
		c.ramCurBytes += sz
		c.ramLL.MoveToFront(existing)
	} else {
		el := c.ramLL.PushFront(&ramCacheEntry{
			key:  key,
			data: data,
			size: sz,
		})
		c.ramEntries[key] = el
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

func (c *BlockCache) removeRAMLocked(key string) {
	if el, ok := c.ramEntries[key]; ok {
		ent := el.Value.(*ramCacheEntry)
		c.ramLL.Remove(el)
		delete(c.ramEntries, key)
		c.ramCurBytes -= ent.size
		if c.ramCurBytes < 0 {
			c.ramCurBytes = 0
		}
	}
}

func (c *BlockCache) Get(fileID string, blockIdx int64) ([]byte, bool) {
	key := blockKey(fileID, blockIdx)

	c.mu.Lock()
	// 1) Fast-path L1: RAM quente (< 0.1 ms, zero syscall de disco)
	if ramEl, ok := c.ramEntries[key]; ok {
		ent := ramEl.Value.(*ramCacheEntry)
		c.ramLL.MoveToFront(ramEl)
		if diskEl, dOk := c.entries[key]; dOk {
			c.ll.MoveToFront(diskEl)
		}
		c.ramHits++
		c.hits++
		data := ent.data
		c.mu.Unlock()
		return data, true
	}

	// 2) L2: Disco persistente
	el, ok := c.entries[key]
	if !ok {
		c.misses++
		c.mu.Unlock()
		return nil, false
	}
	ent := el.Value.(*cacheEntry)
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
	c.putRAMLocked(key, data)
	c.mu.Unlock()
	return data, true
}

func (c *BlockCache) Put(fileID string, blockIdx int64, data []byte) error {
	if len(data) == 0 {
		return nil
	}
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
		c.curBytes += sz
		c.ll.MoveToFront(existing)
	} else {
		el := c.ll.PushFront(&cacheEntry{
			key:  key,
			path: dstPath,
			size: sz,
		})
		c.entries[key] = el
		c.curBytes += sz
	}

	// Promove imediatamente para L1 RAM para os próximos jogadores receberem em < 0.1 ms
	c.putRAMLocked(key, data)
	c.evictLocked()
	return nil
}

func (c *BlockCache) removeElementLocked(el *list.Element, deleteFile bool) {
	ent := el.Value.(*cacheEntry)
	c.ll.Remove(el)
	delete(c.entries, ent.key)
	c.removeRAMLocked(ent.key)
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
	if c.ramMaxBytes > maxBytes {
		c.ramMaxBytes = maxBytes
		c.evictRAMLocked()
	}
	c.evictLocked()
}

// SetRAMMaxBytes ajusta dinamicamente o tamanho do cache L1 em RAM conforme o perfil de memória.
func (c *BlockCache) SetRAMMaxBytes(maxBytes int64) {
	if maxBytes < 0 {
		maxBytes = 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if maxBytes > c.maxBytes && c.maxBytes > 0 {
		maxBytes = c.maxBytes
	}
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
	c.ramEntries = make(map[string]*list.Element)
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
