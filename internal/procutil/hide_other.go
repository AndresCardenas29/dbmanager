//go:build !windows

// Package procutil agrupa utilidades para lanzar procesos sin mostrar ventanas de consola.
package procutil

import "os/exec"

// HideWindow no hace nada fuera de Windows.
func HideWindow(cmd *exec.Cmd) {}
