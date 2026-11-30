//go:build !windows

package netstream

import (
	"os/exec"
	"runtime"
)

// buildLowPriorityRcloneCmd inicia o rclone com nice leve (+2) em Linux/macOS (preservando o PID via execvp)
// para que a CPU dê preferência aos frames e input do jogo sem frear o I/O de disco do cache VFS.
func buildLowPriorityRcloneCmd(rcloneBin string, args []string) *exec.Cmd {
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		if niceBin, err := exec.LookPath("nice"); err == nil {
			niceArgs := append([]string{"-n", "2", rcloneBin}, args...)
			return exec.Command(niceBin, niceArgs...)
		}
	}
	return exec.Command(rcloneBin, args...)
}
