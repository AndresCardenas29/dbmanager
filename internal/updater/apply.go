package updater

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Todo lo que modifica el sistema (reemplazar ejecutables, relanzar) vive en este archivo.

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

// ReplaceFile reemplaza target por newPath. Copia primero a un temporal junto a target (mismo volumen).
// Si renameOld es true (Windows: no se puede sobrescribir un exe en uso), el actual se renombra a
// target+".old" y se restaura si algo falla. Si algo falla, target queda intacto.
func ReplaceFile(newPath, target string, renameOld bool) error {
	tmp := target + ".new"
	os.Remove(tmp)
	if err := copyFile(newPath, tmp, 0o755); err != nil {
		return fmt.Errorf("no se pudo escribir la nueva versión junto al ejecutable: %w", err)
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	if !renameOld {
		if err := os.Rename(tmp, target); err != nil {
			os.Remove(tmp)
			return fmt.Errorf("no se pudo reemplazar el ejecutable: %w", err)
		}
		return nil
	}
	old := target + ".old"
	os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("no se pudo apartar el ejecutable actual: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Rename(old, target) // restaurar
		os.Remove(tmp)
		return fmt.Errorf("no se pudo colocar la nueva versión: %w", err)
	}
	return nil
}

// ReplaceBundle reemplaza el .app (macOS): el viejo pasa a .old, el nuevo ocupa su sitio y el viejo se borra.
// newApp debe estar en el mismo volumen que appPath.
func ReplaceBundle(newApp, appPath string) error {
	old := appPath + ".old"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(appPath, old); err != nil {
		return fmt.Errorf("no se pudo apartar la app actual: %w", err)
	}
	if err := os.Rename(newApp, appPath); err != nil {
		_ = os.Rename(old, appPath) // restaurar
		return fmt.Errorf("no se pudo colocar la nueva versión: %w", err)
	}
	_ = os.RemoveAll(old)
	return nil
}

// Apply instala la versión preparada. Para el instalador de Windows no hace nada (lo ejecuta Relaunch).
func (s *Staged) Apply() error {
	switch s.Plan.Mode {
	case ModeLinuxBinary:
		return ReplaceFile(s.Path, s.Plan.ExePath, false)
	case ModeWindowsPortable:
		return ReplaceFile(s.Path, s.Plan.ExePath, true)
	case ModeDarwinApp:
		return ReplaceBundle(s.Path, s.Plan.AppPath)
	case ModeWindowsInstaller:
		return nil
	}
	return errors.New("modo de instalación desconocido")
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// Relaunch lanza la versión nueva (o el instalador) sin esperar. Debe llamarse tras Apply.
func (s *Staged) Relaunch() error {
	var cmd *exec.Cmd
	switch s.Plan.Mode {
	case ModeDarwinApp:
		cmd = exec.Command("open", "-n", s.Plan.AppPath)
	case ModeWindowsInstaller:
		// Se espera 2 s a que esta app cierre, se ejecuta el instalador silencioso con elevación (UAC)
		// y después se abre la app (aunque se cancele el UAC, para no dejar al usuario sin app).
		script := "Start-Sleep -Seconds 2; try { Start-Process -FilePath " + psQuote(s.Path) +
			" -ArgumentList '/S' -Verb RunAs -Wait } catch {}; Start-Process -FilePath " + psQuote(s.Plan.ExePath)
		cmd = exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	default:
		cmd = exec.Command(s.Plan.ExePath)
		cmd.Dir = filepath.Dir(s.Plan.ExePath)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("no se pudo relanzar la aplicación: %w", err)
	}
	_ = cmd.Process.Release()
	return nil
}

// CleanupOld borra restos de actualizaciones anteriores (*.old, *.new, temporales) junto al ejecutable
// o al .app. No usa red. Los errores se ignoran.
func CleanupOld(exePath string) {
	if exePath == "" {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	base := filepath.Base(exePath)
	dir := filepath.Dir(exePath)
	for _, suf := range []string{".old", ".new"} {
		os.Remove(exePath + suf)
	}
	if runtime.GOOS == "windows" {
		if m, _ := filepath.Glob(filepath.Join(dir, strings.TrimSuffix(base, filepath.Ext(base))+"*.old")); m != nil {
			for _, f := range m {
				os.Remove(f)
			}
		}
	}
	if app, ok := AppBundleFromExe(exePath); ok {
		os.RemoveAll(app + ".old")
		if m, _ := filepath.Glob(filepath.Join(filepath.Dir(app), ".andres-tools-update-*")); m != nil {
			for _, f := range m {
				os.RemoveAll(f)
			}
		}
	}
}
