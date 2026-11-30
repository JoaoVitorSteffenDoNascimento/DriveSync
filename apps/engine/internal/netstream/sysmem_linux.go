//go:build linux

package netstream

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// detectTotalRAMMB lê MemTotal em /proc/meminfo no Linux (zero subprocessos, < 0.05 ms).
func detectTotalRAMMB() int64 {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 4096
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				if kb, err := strconv.ParseInt(fields[1], 10, 64); err == nil && kb > 0 {
					return kb / 1024
				}
			}
			break
		}
	}
	return 4096
}
