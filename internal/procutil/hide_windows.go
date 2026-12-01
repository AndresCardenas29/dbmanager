//go:build windows

// Package procutil agrupa utilidades para lanzar procesos sin mostrar ventanas de consola.
package procutil

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// HideWindow evita que Windows cree una consola visible para el subproceso.
func HideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
