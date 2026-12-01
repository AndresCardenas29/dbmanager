package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dbmanager/internal/procutil"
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

// Apply instala la versión preparada. En Windows, si la carpeta no es escribible, ejecuta el exe nuevo
// como ayudante elevado (UAC) que hace el reemplazo. Tras instalar en Windows verifica que el destino
// quedó con el contenido descargado; si no, devuelve error.
func (s *Staged) Apply() error {
	switch s.Plan.Mode {
	case ModeLinuxBinary:
		return ReplaceFile(s.Path, s.Plan.ExePath, false)
	case ModeWindowsPortable:
		if s.Plan.Elevate {
			result := filepath.Join(filepath.Dir(s.Path), "apply-result.txt")
			if err := runElevatedHelper(s.Path, s.Plan.ExePath, result); err != nil {
				return err
			}
		} else if err := ReplaceFile(s.Path, s.Plan.ExePath, true); err != nil {
			return err
		}
		return verifySameFile(s.Path, s.Plan.ExePath)
	case ModeDarwinApp:
		return ReplaceBundle(s.Path, s.Plan.AppPath)
	}
	return errors.New("modo de instalación desconocido")
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// verifySameFile comprueba que dst tiene exactamente el contenido de src.
func verifySameFile(src, dst string) error {
	want, err := fileSHA256(src)
	if err != nil {
		return err
	}
	got, err := fileSHA256(dst)
	if err != nil {
		return fmt.Errorf("no se pudo verificar la app actualizada: %w", err)
	}
	if got != want {
		return errors.New("la app no se actualizó: el ejecutable instalado sigue siendo la versión anterior")
	}
	return nil
}

// ApplyHelper es lo que hace el modo ayudante "--apply-update": reemplaza dst (que debe existir) por una
// copia de src, apartando el actual a dst+".old", con reintentos breves por si un antivirus bloquea el
// archivo. Si falla, dst queda como estaba.
func ApplyHelper(src, dst string) error {
	if err := validateHelperDst(src, dst); err != nil {
		return err
	}
	return applyHelper(src, dst, 20, 500*time.Millisecond)
}

// validateHelperDst limita lo que el ayudante (que corre con permisos elevados) puede sobrescribir:
// una ruta absoluta a un .exe existente, regular (no enlace) y distinto del origen.
func validateHelperDst(src, dst string) error {
	if !filepath.IsAbs(dst) || !strings.EqualFold(filepath.Ext(dst), ".exe") {
		return fmt.Errorf("destino no válido para actualizar: %s", dst)
	}
	fi, err := os.Lstat(dst)
	if err != nil {
		return fmt.Errorf("no se encontró la app a actualizar (%s): %w", dst, err)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("destino no válido para actualizar: %s", dst)
	}
	if filepath.Clean(src) == filepath.Clean(dst) {
		return errors.New("el origen y el destino de la actualización son el mismo archivo")
	}
	return nil
}

func applyHelper(src, dst string, attempts int, delay time.Duration) error {
	if _, err := os.Stat(dst); err != nil {
		return fmt.Errorf("no se encontró la app a actualizar (%s): %w", dst, err)
	}
	os.Remove(dst + ".old")
	var err error
	for i := 0; i < attempts; i++ {
		if err = ReplaceFile(src, dst, true); err == nil {
			return nil
		}
		if i < attempts-1 {
			time.Sleep(delay)
		}
	}
	return err
}

// Relaunch lanza la versión nueva sin esperar. Debe llamarse tras Apply. Se ejecuta siempre con los
// permisos de la app actual (sin elevar).
func (s *Staged) Relaunch() error {
	var cmd *exec.Cmd
	switch s.Plan.Mode {
	case ModeDarwinApp:
		cmd = exec.Command("open", "-n", s.Plan.AppPath)
	default:
		cmd = exec.Command(s.Plan.ExePath)
		cmd.Dir = filepath.Dir(s.Plan.ExePath)
	}
	procutil.HideWindow(cmd)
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
	for _, suf := range []string{".old", ".new"} {
		os.Remove(exePath + suf)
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
