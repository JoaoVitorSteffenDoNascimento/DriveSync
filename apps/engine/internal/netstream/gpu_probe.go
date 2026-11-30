package netstream

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CPUFeatures descreve o processador e instruções vetorizadas relevantes para jogos e emuladores (ex.: RPCS3/AVX2).
type CPUFeatures struct {
	Model    string `json:"model"`
	Cores    int    `json:"cores"`
	Arch     string `json:"arch"`
	HasAVX   bool   `json:"hasAvx"`
	HasAVX2  bool   `json:"hasAvx2"`
	HasSSE42 bool   `json:"hasSse42"`
	HasAESNI bool   `json:"hasAesNi"`
}

// GPUCapabilities descreve GPU(s), APIs gráficas suportadas (Vulkan/OpenGL/DX/Metal) e recursos de desempenho do SO.
type GPUCapabilities struct {
	PrimaryVendor      string  `json:"primaryVendor"` // nvidia | amd | intel | apple | software | unknown
	PrimaryName        string  `json:"primaryName"`
	HasDedicatedGPU    bool    `json:"hasDedicatedGpu"`
	DedicatedVendor    string  `json:"dedicatedVendor,omitempty"`
	DedicatedName      string  `json:"dedicatedName,omitempty"`
	IsHybridGPU        bool    `json:"isHybridGpu"`
	VRAMMB             int64   `json:"vramMb"`
	HasVulkan          bool    `json:"hasVulkan"`
	VulkanVersion      string  `json:"vulkanVersion,omitempty"`
	VulkanMajorMinor   float64 `json:"vulkanMajorMinor"`
	HasOpenGL          bool    `json:"hasOpenGl"`
	OpenGLVersion      string  `json:"openGlVersion,omitempty"`
	HasDirectX11       bool    `json:"hasDirectX11"`
	HasMetal           bool    `json:"hasMetal"`
	IsSoftwareRenderer bool    `json:"isSoftwareRenderer"`
	SupportsFsync      bool    `json:"supportsFsync"`
	HasGameMode        bool    `json:"hasGameMode"`
	RecommendedBackend string  `json:"recommendedBackend"` // vulkan | opengl | d3d11 | metal | software
	RecommendedWineD3D string  `json:"recommendedWineD3d"` // vulkan | gl
	Summary            string  `json:"summary"`
}

// SystemHardwareSnapshot combina HardwareProfile (RAM/streaming), CPUFeatures e GPUCapabilities.
type SystemHardwareSnapshot struct {
	Profile HardwareProfile `json:"profile"`
	CPU     CPUFeatures     `json:"cpu"`
	GPU     GPUCapabilities `json:"gpu"`
	OS      string          `json:"os"`
}

var (
	sysProbeOnce sync.Once
	sysProbeCPU  CPUFeatures
	sysProbeGPU  GPUCapabilities
)

// DetectSystemHardware retorna a detecção completa (em cache) de CPU, RAM, GPU, Vulkan, OpenGL e perfil de streaming.
func DetectSystemHardware(userPref string) SystemHardwareSnapshot {
	sysProbeOnce.Do(func() {
		sysProbeCPU = probeCPUFeatures()
		sysProbeGPU = probeGPUCapabilities()
	})
	prof := SelectHardwareProfile(runtime.NumCPU(), detectTotalRAMMB(), userPref)
	gpu := sysProbeGPU
	gpu.Summary = buildHardwareSummary(prof, sysProbeCPU, gpu)
	return SystemHardwareSnapshot{
		Profile: prof,
		CPU:     sysProbeCPU,
		GPU:     gpu,
		OS:      runtime.GOOS,
	}
}

// DetectGPUCapabilities retorna apenas as capacidades de GPU/APIs gráficas em cache.
func DetectGPUCapabilities() GPUCapabilities {
	return DetectSystemHardware("auto").GPU
}

func buildHardwareSummary(prof HardwareProfile, cpu CPUFeatures, gpu GPUCapabilities) string {
	gpuLabel := gpu.PrimaryName
	if gpu.HasDedicatedGPU && gpu.DedicatedName != "" {
		gpuLabel = gpu.DedicatedName
	}
	if gpuLabel == "" {
		gpuLabel = "GPU padrão"
	}
	if len(gpuLabel) > 42 {
		gpuLabel = strings.TrimSpace(gpuLabel[:42]) + "…"
	}
	apiLabel := strings.ToUpper(gpu.RecommendedBackend)
	if gpu.HasVulkan && gpu.VulkanVersion != "" {
		apiLabel = "Vulkan " + shortVersion(gpu.VulkanVersion)
	} else if gpu.HasOpenGL && gpu.OpenGLVersion != "" {
		apiLabel = "OpenGL " + shortVersion(gpu.OpenGLVersion)
	} else if gpu.HasMetal {
		apiLabel = "Metal"
	}
	ramGB := float64(prof.TotalRAMMB) / 1024.0
	return fmt.Sprintf("%s · %s · %dc / %.0f GB", gpuLabel, apiLabel, cpu.Cores, ramGB)
}

func shortVersion(v string) string {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) >= 2 {
		return parts[0] + "." + parts[1]
	}
	return v
}

func runQuickCmd(timeout time.Duration, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	return string(out)
}

func probeCPUFeatures() CPUFeatures {
	f := CPUFeatures{
		Cores: runtime.NumCPU(),
		Arch:  runtime.GOARCH,
	}
	switch runtime.GOOS {
	case "linux":
		if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			text := string(data)
			for _, line := range strings.Split(text, "\n") {
				low := strings.ToLower(strings.TrimSpace(line))
				if f.Model == "" && strings.HasPrefix(low, "model name") {
					if idx := strings.Index(line, ":"); idx >= 0 {
						f.Model = strings.TrimSpace(line[idx+1:])
					}
				}
				if strings.HasPrefix(low, "flags") || strings.HasPrefix(low, "features") {
					if idx := strings.Index(line, ":"); idx >= 0 {
						flags := " " + strings.ToLower(line[idx+1:]) + " "
						if strings.Contains(flags, " avx2 ") {
							f.HasAVX2 = true
							f.HasAVX = true
						}
						if strings.Contains(flags, " avx ") {
							f.HasAVX = true
						}
						if strings.Contains(flags, " sse4_2 ") {
							f.HasSSE42 = true
						}
						if strings.Contains(flags, " aes ") {
							f.HasAESNI = true
						}
					}
					break
				}
			}
		}
	case "darwin":
		f.Model = strings.TrimSpace(runQuickCmd(2*time.Second, "sysctl", "-n", "machdep.cpu.brand_string"))
		feats := strings.ToLower(runQuickCmd(2*time.Second, "sysctl", "-n", "machdep.cpu.features", "machdep.cpu.leaf7_features"))
		f.HasAVX = strings.Contains(feats, "avx1.0") || strings.Contains(feats, "avx2")
		f.HasAVX2 = strings.Contains(feats, "avx2")
		f.HasSSE42 = strings.Contains(feats, "sse4.2")
		f.HasAESNI = strings.Contains(feats, "aes")
	case "windows":
		out := runQuickCmd(3*time.Second, "powershell", "-NoProfile", "-Command",
			"(Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty Name)")
		f.Model = strings.TrimSpace(out)
		// CPUs x64 modernas no Windows geralmente suportam SSE4.2+; inferimos conservadoramente pelo nome
		lowM := strings.ToLower(f.Model)
		if strings.Contains(lowM, "ryzen") || strings.Contains(lowM, "core") || strings.Contains(lowM, "xeon") {
			f.HasSSE42 = true
			if !strings.Contains(lowM, "celeron") && !strings.Contains(lowM, "pentium") {
				f.HasAVX = true
				f.HasAVX2 = true
			}
		}
	}
	if f.Model == "" {
		f.Model = fmt.Sprintf("CPU %s (%d núcleos)", runtime.GOARCH, f.Cores)
	}
	return f
}

func classifyGPUVendor(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "llvmpipe") || strings.Contains(low, "softpipe") || strings.Contains(low, "swiftshader") || strings.Contains(low, "basic render"):
		return "software"
	case strings.Contains(low, "nvidia") || strings.Contains(low, "geforce") || strings.Contains(low, "rtx") || strings.Contains(low, "gtx") || strings.Contains(low, "quadro"):
		return "nvidia"
	case strings.Contains(low, "amd") || strings.Contains(low, "radeon") || strings.Contains(low, "ati "):
		return "amd"
	case strings.Contains(low, "intel") || strings.Contains(low, "uhd graphics") || strings.Contains(low, "iris") || strings.Contains(low, "hd graphics"):
		return "intel"
	case strings.Contains(low, "apple"):
		return "apple"
	default:
		return "unknown"
	}
}

func isDedicatedGPUName(vendor, name string) bool {
	if vendor == "nvidia" {
		return true
	}
	if vendor == "amd" {
		low := strings.ToLower(name)
		// APUs integradas Ryzen Vega / Radeon Graphics integradas não são discretas
		if strings.Contains(low, "rx ") || strings.Contains(low, "r9 ") || strings.Contains(low, "r7 ") ||
			strings.Contains(low, "fury") || strings.Contains(low, "navi") || strings.Contains(low, "pro w") {
			return true
		}
	}
	return false
}

func parseVersionFloat(v string) float64 {
	parts := strings.Split(strings.TrimSpace(v), ".")
	if len(parts) == 0 {
		return 0
	}
	maj, err1 := strconv.Atoi(parts[0])
	if err1 != nil {
		return 0
	}
	min := 0
	if len(parts) >= 2 {
		min, _ = strconv.Atoi(parts[1])
	}
	return float64(maj) + float64(min)/10.0
}

func probeLinuxKernelSupportsFsync() bool {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	rel := strings.TrimSpace(string(data))
	re := regexp.MustCompile(`^(\d+)\.(\d+)`)
	m := re.FindStringSubmatch(rel)
	if len(m) != 3 {
		return false
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return maj > 5 || (maj == 5 && min >= 16)
}

func probeGPUCapabilities() GPUCapabilities {
	g := GPUCapabilities{
		PrimaryVendor: "unknown",
	}

	switch runtime.GOOS {
	case "linux":
		probeLinuxGPU(&g)
	case "windows":
		probeWindowsGPU(&g)
	case "darwin":
		probeDarwinGPU(&g)
	}

	// Decide o backend gráfico recomendado conforme capacidades reais
	switch {
	case g.IsSoftwareRenderer:
		g.RecommendedBackend = "software"
		g.RecommendedWineD3D = "gl"
	case runtime.GOOS == "darwin" && g.HasMetal:
		g.RecommendedBackend = "metal"
		g.RecommendedWineD3D = "vulkan"
	case runtime.GOOS == "windows" && g.HasDirectX11:
		if g.HasVulkan && g.VulkanMajorMinor >= 1.2 {
			g.RecommendedBackend = "vulkan"
		} else {
			g.RecommendedBackend = "d3d11"
		}
		g.RecommendedWineD3D = "vulkan"
	case g.HasVulkan && g.VulkanMajorMinor >= 1.2 && (g.HasDedicatedGPU || g.VulkanMajorMinor >= 1.3):
		g.RecommendedBackend = "vulkan"
		g.RecommendedWineD3D = "vulkan"
	case g.HasOpenGL:
		g.RecommendedBackend = "opengl"
		g.RecommendedWineD3D = "gl"
	case g.HasVulkan:
		g.RecommendedBackend = "vulkan"
		g.RecommendedWineD3D = "vulkan"
	default:
		g.RecommendedBackend = "opengl"
		g.RecommendedWineD3D = "gl"
	}

	return g
}

func probeLinuxGPU(g *GPUCapabilities) {
	g.SupportsFsync = probeLinuxKernelSupportsFsync()
	if _, err := exec.LookPath("gamemoderun"); err == nil {
		g.HasGameMode = true
	}

	// 1) Lista GPUs via lspci
	var gpuNames []string
	if out := runQuickCmd(2*time.Second, "lspci"); out != "" {
		for _, line := range strings.Split(out, "\n") {
			low := strings.ToLower(line)
			if strings.Contains(low, "vga compatible controller") ||
				strings.Contains(low, "3d controller") ||
				strings.Contains(low, "display controller") {
				if idx := strings.Index(line, ":"); idx >= 0 {
					rest := line[idx+1:]
					if idx2 := strings.Index(rest, ":"); idx2 >= 0 {
						name := strings.TrimSpace(rest[idx2+1:])
						name = regexp.MustCompile(`\s*\(rev [^)]+\)`).ReplaceAllString(name, "")
						if name != "" {
							gpuNames = append(gpuNames, name)
						}
					}
				}
			}
		}
	}

	hasIntegrated := false
	for _, name := range gpuNames {
		v := classifyGPUVendor(name)
		if isDedicatedGPUName(v, name) {
			g.HasDedicatedGPU = true
			g.DedicatedVendor = v
			g.DedicatedName = name
			if g.PrimaryName == "" {
				g.PrimaryName = name
				g.PrimaryVendor = v
			}
		} else {
			if v == "intel" || v == "amd" {
				hasIntegrated = true
			}
			if g.PrimaryName == "" {
				g.PrimaryName = name
				g.PrimaryVendor = v
			}
		}
	}
	if g.HasDedicatedGPU && hasIntegrated {
		g.IsHybridGPU = true
	}

	// 2) VRAM via sysfs (AMD) ou nvidia-smi (NVIDIA)
	if g.DedicatedVendor == "nvidia" || g.PrimaryVendor == "nvidia" {
		if out := runQuickCmd(2*time.Second, "nvidia-smi", "--query-gpu=memory.total", "--format=csv,noheader,nounits"); out != "" {
			if mb, err := strconv.ParseInt(strings.TrimSpace(strings.Split(out, "\n")[0]), 10, 64); err == nil && mb > 0 {
				g.VRAMMB = mb
			}
		}
	}
	if g.VRAMMB == 0 {
		matches, _ := filepath.Glob("/sys/class/drm/card*/device/mem_info_vram_total")
		for _, m := range matches {
			if b, err := os.ReadFile(m); err == nil {
				if bytesVal, err2 := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64); err2 == nil && bytesVal > 0 {
					mb := bytesVal / (1024 * 1024)
					if mb > g.VRAMMB {
						g.VRAMMB = mb
					}
				}
			}
		}
	}

	// 3) Vulkan real via vulkaninfo --summary
	if _, err := exec.LookPath("vulkaninfo"); err == nil {
		if out := runQuickCmd(3*time.Second, "vulkaninfo", "--summary"); out != "" {
			reVer := regexp.MustCompile(`apiVersion\s*=\s*([0-9]+\.[0-9]+(?:\.[0-9]+)?)`)
			reDev := regexp.MustCompile(`deviceName\s*=\s*(.+)`)
			reType := regexp.MustCompile(`deviceType\s*=\s*(\S+)`)

			blocks := strings.Split(out, "GPU")
			bestVer := 0.0
			for _, blk := range blocks {
				mVer := reVer.FindStringSubmatch(blk)
				if len(mVer) < 2 {
					continue
				}
				devName := ""
				if mDev := reDev.FindStringSubmatch(blk); len(mDev) >= 2 {
					devName = strings.TrimSpace(mDev[1])
				}
				devType := ""
				if mType := reType.FindStringSubmatch(blk); len(mType) >= 2 {
					devType = strings.TrimSpace(mType[1])
				}
				if strings.Contains(strings.ToLower(devName), "llvmpipe") || strings.Contains(devType, "CPU") {
					continue
				}
				vf := parseVersionFloat(mVer[1])
				if vf > bestVer {
					bestVer = vf
					g.HasVulkan = true
					g.VulkanVersion = mVer[1]
					g.VulkanMajorMinor = vf
				}
				if g.PrimaryName == "" && devName != "" {
					g.PrimaryName = devName
					g.PrimaryVendor = classifyGPUVendor(devName)
				}
			}
		}
	}
	// Fallback leve se vulkaninfo não estiver instalado mas existir driver ICD real em /usr/share/vulkan/icd.d
	if !g.HasVulkan {
		icds, _ := filepath.Glob("/usr/share/vulkan/icd.d/*.json")
		for _, icd := range icds {
			low := strings.ToLower(filepath.Base(icd))
			if strings.Contains(low, "lvp") || strings.Contains(low, "swiftshader") {
				continue
			}
			if (g.PrimaryVendor == "intel" && strings.Contains(low, "intel")) ||
				((g.PrimaryVendor == "amd" || g.DedicatedVendor == "amd") && (strings.Contains(low, "radeon") || strings.Contains(low, "amd"))) ||
				((g.PrimaryVendor == "nvidia" || g.DedicatedVendor == "nvidia") && strings.Contains(low, "nvidia")) {
				g.HasVulkan = true
				g.VulkanVersion = "1.3"
				g.VulkanMajorMinor = 1.3
				break
			}
		}
	}

	// 4) OpenGL via glxinfo -B (se instalado)
	if _, err := exec.LookPath("glxinfo"); err == nil {
		if out := runQuickCmd(2*time.Second, "glxinfo", "-B"); out != "" {
			reGL := regexp.MustCompile(`OpenGL (?:core profile )?version string:\s*([0-9]+\.[0-9]+)`)
			reRend := regexp.MustCompile(`OpenGL renderer string:\s*(.+)`)
			if m := reGL.FindStringSubmatch(out); len(m) >= 2 {
				g.HasOpenGL = true
				g.OpenGLVersion = m[1]
			}
			if m := reRend.FindStringSubmatch(out); len(m) >= 2 {
				rend := strings.TrimSpace(m[1])
				if classifyGPUVendor(rend) == "software" && !g.HasDedicatedGPU && g.PrimaryVendor == "unknown" {
					g.IsSoftwareRenderer = true
					g.PrimaryVendor = "software"
					g.PrimaryName = rend
				}
			}
		}
	}
	if !g.HasOpenGL && g.PrimaryVendor != "unknown" && !g.IsSoftwareRenderer {
		// Drivers Mesa/NVIDIA modernos no Linux suportam OpenGL 4.5/4.6
		g.HasOpenGL = true
		g.OpenGLVersion = "4.6"
	}

	// Estimativa conservadora de VRAM compartilhada para GPU integrada sem sysfs dedicado
	if g.VRAMMB == 0 && !g.HasDedicatedGPU {
		ramMB := detectTotalRAMMB()
		if ramMB > 0 {
			g.VRAMMB = ramMB / 4
			if g.VRAMMB > 2048 {
				g.VRAMMB = 2048
			}
		}
	}
}

func probeWindowsGPU(g *GPUCapabilities) {
	g.HasDirectX11 = true
	g.HasOpenGL = true
	g.OpenGLVersion = "4.6"
	out := runQuickCmd(3*time.Second, "powershell", "-NoProfile", "-Command",
		"Get-CimInstance Win32_VideoController | ForEach-Object { \"$($_.Name)|$($_.AdapterRAM)\" }")
	hasIntegrated := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		name := strings.TrimSpace(parts[0])
		if name == "" {
			continue
		}
		var vramMB int64
		if len(parts) == 2 {
			if b, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64); err == nil && b > 0 {
				vramMB = b / (1024 * 1024)
			}
		}
		v := classifyGPUVendor(name)
		if v == "software" {
			if g.PrimaryName == "" {
				g.IsSoftwareRenderer = true
				g.PrimaryVendor = "software"
				g.PrimaryName = name
			}
			continue
		}
		if vramMB > g.VRAMMB {
			g.VRAMMB = vramMB
		}
		if isDedicatedGPUName(v, name) {
			g.HasDedicatedGPU = true
			g.DedicatedVendor = v
			g.DedicatedName = name
			g.HasVulkan = true
			g.VulkanVersion = "1.3"
			g.VulkanMajorMinor = 1.3
			if g.PrimaryName == "" || g.IsSoftwareRenderer {
				g.PrimaryName = name
				g.PrimaryVendor = v
				g.IsSoftwareRenderer = false
			}
		} else {
			hasIntegrated = true
			if g.PrimaryName == "" || g.IsSoftwareRenderer {
				g.PrimaryName = name
				g.PrimaryVendor = v
				g.IsSoftwareRenderer = false
			}
			if v == "intel" || v == "amd" {
				g.HasVulkan = true
				g.VulkanVersion = "1.2"
				g.VulkanMajorMinor = 1.2
			}
		}
	}
	if g.HasDedicatedGPU && hasIntegrated {
		g.IsHybridGPU = true
	}
}

func probeDarwinGPU(g *GPUCapabilities) {
	g.HasMetal = true
	g.HasOpenGL = true
	g.OpenGLVersion = "4.1"
	out := runQuickCmd(3*time.Second, "system_profiler", "SPDisplaysDataType")
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "Chipset Model:") {
			name := strings.TrimSpace(strings.TrimPrefix(trim, "Chipset Model:"))
			if name != "" {
				g.PrimaryName = name
				g.PrimaryVendor = classifyGPUVendor(name)
				if g.PrimaryVendor == "apple" {
					g.HasDedicatedGPU = true
					g.HasVulkan = true // MoltenVK
					g.VulkanVersion = "1.2"
					g.VulkanMajorMinor = 1.2
				}
			}
		}
	}
	if g.PrimaryName == "" {
		g.PrimaryName = "Apple Metal GPU"
		g.PrimaryVendor = "apple"
	}
}
