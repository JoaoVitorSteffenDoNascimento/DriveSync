package netstream

import (
	"runtime"
	"runtime/debug"
	"strings"
)

// HardwareProfile define o orçamento auto-adaptativo de RAM, paralelismo de rede,
// read-ahead, cache VFS do rclone e prefetch para diferentes classes de PCs
// (desde notebooks de 2 núcleos / 4 GB até desktops de 4-6+ núcleos / 8-16+ GB RAM).
type HardwareProfile struct {
	Tier       string `json:"tier"` // ultra_low | mid_gamer | high_gamer | enthusiast
	CPUCores   int    `json:"cpuCores"`
	TotalRAMMB int64  `json:"totalRamMb"`

	// Runtime Go (GC suave sem pausas durante o jogo)
	GoMemLimitMB int64
	GOGC         int

	// Cache L1 em RAM do servidor de streaming (latência < 0.05 ms)
	RAMCacheBytes int64

	// Streaming de blocos sob demanda (corta tempo de telas de loading)
	RangeBatchMaxBlocks int   // blocos baixados em paralelo por requisição Range HTTP
	SpanFetchBlocks     int64 // blocos contíguos coalescidos numa ÚNICA requisição HTTP ao Google Drive (2/4/8 MiB)
	ReadAheadInit       int64 // blocos pré-carregados no início de sequência
	ReadAheadMid        int64 // blocos em leitura sequencial moderada
	ReadAheadMax        int64 // blocos em leitura sequencial sustentada (telas de loading grandes)
	PrefetchSemSlots    int   // teto de goroutines simultâneas de read-ahead

	// Montagem VFS rclone (Linux FUSE / Windows WinFsp / macOS macFUSE)
	RcloneCacheMaxSize string
	RcloneMinFreeSpace string
	RcloneBufferSize   string
	RcloneChunkSize    string
	RcloneChunkLimit   string
	RcloneTransfers    int
	RcloneUseMmap      bool

	// Prefetch Boot-First + TOC headers em segundo plano (com Demand-First Yield)
	GamePrefetchWorkers int
	GamePrefetchMaxMB   int64
}

// DetectHardwareProfile inspeciona CPU e RAM reais do computador atual e retorna o perfil ideal.
func DetectHardwareProfile() HardwareProfile {
	return SelectHardwareProfile(runtime.NumCPU(), detectTotalRAMMB(), "auto")
}

// SelectHardwareProfile calcula o perfil ótimo para (cores, totalRAMMB) respeitando
// eventuais preferências do usuário ("auto", "ultra_light", "balanced", "performance"),
// sempre protegendo PCs de pouca memória contra OOM/swap thrashing.
func SelectHardwareProfile(cores int, totalRAMMB int64, userPref string) HardwareProfile {
	if cores <= 0 {
		cores = 2
	}
	if totalRAMMB <= 0 {
		totalRAMMB = 4096
	}

	// 1) Determina o tier natural pelo hardware real
	tier := "ultra_low"
	switch {
	case totalRAMMB >= 22528 && cores >= 8:
		tier = "enthusiast"
	case totalRAMMB >= 12288 && cores >= 6:
		tier = "high_gamer"
	case totalRAMMB >= 6144 && cores >= 4:
		tier = "mid_gamer"
	default:
		// PC de entrada: 1-2 cores ou <= 5 GB RAM (ex.: 4 GB / 3.6 GiB)
		tier = "ultra_low"
	}

	// 2) Aplica preferência manual do usuário sem permitir estourar a RAM física do PC
	switch strings.ToLower(strings.TrimSpace(userPref)) {
	case "ultra_light", "ultra_low":
		tier = "ultra_low"
	case "balanced", "mid_gamer":
		if totalRAMMB >= 6144 {
			tier = "mid_gamer"
		} else {
			tier = "ultra_low"
		}
	case "performance", "high_gamer":
		if totalRAMMB >= 22528 && cores >= 8 {
			tier = "enthusiast"
		} else if totalRAMMB >= 10240 {
			tier = "high_gamer"
		} else if totalRAMMB >= 6144 {
			tier = "mid_gamer"
		} else {
			tier = "ultra_low"
		}
	}

	return buildHardwareProfile(tier, cores, totalRAMMB)
}

func buildHardwareProfile(tier string, cores int, totalRAMMB int64) HardwareProfile {
	var p HardwareProfile
	switch tier {
	case "enthusiast":
		p = HardwareProfile{
			Tier:                "enthusiast",
			GoMemLimitMB:        1280,
			GOGC:                150,
			RAMCacheBytes:       640 << 20, // 640 MiB L1 RAM
			RangeBatchMaxBlocks: 24,
			SpanFetchBlocks:     8, // 8 MiB por chamada HTTP/2 ao Drive (3 requests = 24 MiB!)
			ReadAheadInit:       6,
			ReadAheadMid:        12,
			ReadAheadMax:        24,
			PrefetchSemSlots:    64,
			RcloneCacheMaxSize:  "48G",
			RcloneMinFreeSpace:  "10G",
			RcloneBufferSize:    "64M",
			RcloneChunkSize:     "8M",
			RcloneChunkLimit:    "128M",
			RcloneTransfers:     64,
			RcloneUseMmap:       true,
			GamePrefetchWorkers: 16,
			GamePrefetchMaxMB:   1200,
		}
	case "high_gamer":
		// Alvo principal: 6+ núcleos e 16 GB RAM
		p = HardwareProfile{
			Tier:                "high_gamer",
			GoMemLimitMB:        768,
			GOGC:                120,
			RAMCacheBytes:       384 << 20, // 384 MiB L1 RAM
			RangeBatchMaxBlocks: 16,
			SpanFetchBlocks:     4, // 4 MiB por chamada HTTP/2 ao Drive (4 requests = 16 MiB!)
			ReadAheadInit:       4,
			ReadAheadMid:        8,
			ReadAheadMax:        16,
			PrefetchSemSlots:    40,
			RcloneCacheMaxSize:  "32G",
			RcloneMinFreeSpace:  "8G",
			RcloneBufferSize:    "64M",
			RcloneChunkSize:     "8M",
			RcloneChunkLimit:    "128M",
			RcloneTransfers:     48,
			RcloneUseMmap:       true,
			GamePrefetchWorkers: 12,
			GamePrefetchMaxMB:   800,
		}
	case "mid_gamer":
		// Alvo principal: 4 núcleos e 8 GB RAM
		p = HardwareProfile{
			Tier:                "mid_gamer",
			GoMemLimitMB:        384,
			GOGC:                100,
			RAMCacheBytes:       160 << 20, // 160 MiB L1 RAM
			RangeBatchMaxBlocks: 8,
			SpanFetchBlocks:     4, // 4 MiB por chamada HTTP/2 ao Drive (2 requests = 8 MiB!)
			ReadAheadInit:       3,
			ReadAheadMid:        6,
			ReadAheadMax:        10,
			PrefetchSemSlots:    24,
			RcloneCacheMaxSize:  "16G",
			RcloneMinFreeSpace:  "6G",
			RcloneBufferSize:    "32M",
			RcloneChunkSize:     "4M",
			RcloneChunkLimit:    "64M",
			RcloneTransfers:     32,
			RcloneUseMmap:       true,
			GamePrefetchWorkers: 8,
			GamePrefetchMaxMB:   450,
		}
	default:
		// Entrada: 2 núcleos / <= 4 GB RAM (ex.: notebooks 3.6-4 GB com ZRAM)
		p = HardwareProfile{
			Tier:                "ultra_low",
			GoMemLimitMB:        112,
			GOGC:                60,
			RAMCacheBytes:       24 << 20, // 24 MiB L1 RAM (seguro em 3.6 GB RAM)
			RangeBatchMaxBlocks: 4,
			SpanFetchBlocks:     2, // 2 MiB por chamada HTTP/2 ao Drive (corta 50% do overhead OAuth/RTT)
			ReadAheadInit:       2,
			ReadAheadMid:        4,
			ReadAheadMax:        6,
			PrefetchSemSlots:    12,
			RcloneCacheMaxSize:  "8G",
			RcloneMinFreeSpace:  "5G",
			RcloneBufferSize:    "8M",
			RcloneChunkSize:     "2M",
			RcloneChunkLimit:    "32M",
			RcloneTransfers:     16,
			RcloneUseMmap:       false,
			GamePrefetchWorkers: 4,
			GamePrefetchMaxMB:   220,
		}
	}

	p.CPUCores = cores
	p.TotalRAMMB = totalRAMMB
	return p
}

// ApplyRuntimeTuning aplica GoMemLimitMB e GOGC do perfil ao runtime Go.
func (p HardwareProfile) ApplyRuntimeTuning() {
	if p.GoMemLimitMB > 0 {
		debug.SetMemoryLimit(p.GoMemLimitMB << 20)
	}
	if p.GOGC > 0 {
		debug.SetGCPercent(p.GOGC)
	}
}
