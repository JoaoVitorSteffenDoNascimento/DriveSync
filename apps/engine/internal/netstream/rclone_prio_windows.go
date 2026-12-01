//go:build windows

package netstream

import (
	"os/exec"
	"syscall"
)

const (
	winCreateNoWindow           = 0x08000000
	winBelowNormalPriorityClass = 0x00004000
)

// buildLowPriorityRcloneCmd executa o rclone.exe oculto (CREATE_NO_WINDOW) e com prioridade
// BELOW_NORMAL_PRIORITY_CLASS no Windows, impedindo janela preta de CMD e garantindo prioridade
// máxima de CPU para o jogo em execução (menor input lag).
func buildLowPriorityRcloneCmd(rcloneBin string, args []string) *exec.Cmd {
	cmd := exec.Command(rcloneBin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow | winBelowNormalPriorityClass,
	}
	return cmd
}
