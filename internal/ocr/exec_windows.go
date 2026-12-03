//go:build windows

package ocr

import (
	"os/exec"
	"syscall"
)

// hideWindow stops a console window from flashing up when tesseract runs.
func hideWindow(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
