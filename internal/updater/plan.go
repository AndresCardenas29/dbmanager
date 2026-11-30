package updater

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Modos de instalación.
const (
	ModeLinuxBinary      = "linux-binary"
	ModeDarwinApp        = "darwin-app"
	ModeWindowsPortable  = "windows-portable"
	ModeWindowsInstaller = "windows-installer"
)

// Nombres de los assets que produce el CI.
const (
	AssetWindowsExe       = "andres-tools-windows-amd64.exe"
	AssetWindowsInstaller = "andres-tools-windows-amd64-installer.exe"
	AssetDarwinZip        = "andres-tools-macos-universal.zip"
	AssetLinuxTarGz       = "andres-tools-linux-amd64.tar.gz"
)

// Plan describe cómo se actualizaría esta instalación.
type Plan struct {
	Mode       string
	AssetName  string
	Note       string // aviso o motivo por el que no se puede instalar
	CanInstall bool
	ExePath    string // ejecutable en uso (symlinks resueltos)
	AppPath    string // darwin: ruta del .app
}

// DirWritable indica si se puede crear un archivo en dir.
func DirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".andres-tools-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}

// AppBundleFromExe devuelve la ruta del .app que contiene al ejecutable (macOS).
func AppBundleFromExe(exe string) (string, bool) {
	dir := filepath.Dir(exe)
	for i := 0; i < 6 && dir != "/" && dir != "." && dir != filepath.Dir(dir); i++ {
		if strings.HasSuffix(dir, ".app") {
			return dir, true
		}
		dir = filepath.Dir(dir)
	}
	return "", false
}

// PlanFor decide el asset y el modo de instalación según el sistema y la ubicación del ejecutable.
func PlanFor(goos, goarch, exePath string) Plan {
	p := Plan{ExePath: exePath}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		p.ExePath = resolved
	}
	if goos != "darwin" && goarch != "amd64" {
		p.Note = fmt.Sprintf("No hay actualización automática para %s/%s.", goos, goarch)
		return p
	}
	switch goos {
	case "linux":
		p.Mode, p.AssetName = ModeLinuxBinary, AssetLinuxTarGz
		if !DirWritable(filepath.Dir(p.ExePath)) {
			p.Note = "No hay permiso de escritura en " + filepath.Dir(p.ExePath) + "; actualiza manualmente."
			return p
		}
		p.CanInstall = true
	case "darwin":
		p.Mode, p.AssetName = ModeDarwinApp, AssetDarwinZip
		app, ok := AppBundleFromExe(p.ExePath)
		if !ok {
			p.Note = "La app no se está ejecutando desde un paquete .app; actualiza manualmente."
			return p
		}
		p.AppPath = app
		if !DirWritable(filepath.Dir(app)) {
			p.Note = "No hay permiso de escritura en " + filepath.Dir(app) + "; actualiza manualmente."
			return p
		}
		p.CanInstall = true
	case "windows":
		if DirWritable(filepath.Dir(p.ExePath)) {
			p.Mode, p.AssetName = ModeWindowsPortable, AssetWindowsExe
		} else {
			p.Mode, p.AssetName = ModeWindowsInstaller, AssetWindowsInstaller
			p.Note = "Se ejecutará el instalador y Windows pedirá permisos de administrador."
		}
		p.CanInstall = true
	default:
		p.Note = "Este sistema no tiene actualización automática."
	}
	return p
}

// Staged es una actualización descargada, verificada y lista para aplicar.
type Staged struct {
	Plan    Plan
	Path    string // linux/windows: ejecutable nuevo; darwin: .app nuevo; instalador: el instalador
	cleanup []string
}

// Cleanup borra los temporales.
func (s *Staged) Cleanup() {
	for _, p := range s.cleanup {
		os.RemoveAll(p)
	}
}

var errNoAsset = errors.New("la release no incluye el archivo para este sistema")
