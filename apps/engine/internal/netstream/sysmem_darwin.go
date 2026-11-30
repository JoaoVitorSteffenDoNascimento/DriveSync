//go:build darwin

package netstream

import (
	"os/exec"
	"strconv"
	"strings"
)

// detectTotalRAMMB lê hw.memsize no macOS.
func detectTotalRAMMB() int64 {
	out, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.memsize").Output()
	if err == nil {
		if bytesVal, pErr := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); pErr == nil && bytesVal > 0 {
			return bytesVal / (1024 * 1024)
		}
	}
	return 8192
}
