//go:build windows

package netstream

import (
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// detectTotalRAMMB consulta GlobalMemoryStatusEx diretamente via kernel32.dll (zero subprocessos, < 0.05 ms).
func detectTotalRAMMB() int64 {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	proc := k32.NewProc("GlobalMemoryStatusEx")
	var ms memoryStatusEx
	ms.Length = uint32(unsafe.Sizeof(ms))
	r1, _, _ := proc.Call(uintptr(unsafe.Pointer(&ms)))
	if r1 != 0 && ms.TotalPhys > 0 {
		return int64(ms.TotalPhys / (1024 * 1024))
	}
	return 8192
}
