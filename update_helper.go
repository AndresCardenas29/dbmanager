package main

import (
	"os"
	"path/filepath"
	"strings"

	"dbmanager/internal/updater"
)

// parseApplyUpdateArgs reconoce "--apply-update <destino> <archivo resultado>" (modo ayudante de la
// actualización en Windows, lanzado con permisos de administrador por la propia app).
func parseApplyUpdateArgs(args []string) (dst, result string, ok bool) {
	if len(args) == 4 && args[1] == "--apply-update" && args[2] != "" && args[3] != "" {
		return args[2], args[3], true
	}
	return "", "", false
}

// runApplyUpdate reemplaza dst por una copia de este mismo ejecutable y escribe "ok" o el error en result.
// Sin ventana, sin Wails y sin base de datos. Devuelve el código de salida.
func runApplyUpdate(dst, result string) int {
	// El archivo de resultado lo crea la app con un nombre fijo; no se escribe en ningún otro sitio.
	if !strings.EqualFold(filepath.Base(result), "apply-result.txt") {
		return 2
	}
	self, err := os.Executable()
	if err == nil {
		err = updater.ApplyHelper(self, dst)
	}
	if err != nil {
		_ = os.WriteFile(result, []byte(err.Error()), 0o644)
		return 1
	}
	_ = os.WriteFile(result, []byte("ok"), 0o644)
	return 0
}
