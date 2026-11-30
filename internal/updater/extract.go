package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxExtractTotal = 2 << 30 // 2 GiB en total
	maxExtractFile  = 1 << 30 // 1 GiB por archivo
)

// safeJoin une dest con el nombre de una entrada de archivo rechazando rutas absolutas,
// con ".." o con letra de unidad (zip slip).
func safeJoin(dest, name string) (string, error) {
	n := strings.ReplaceAll(name, "\\", "/")
	if n == "" || strings.HasPrefix(n, "/") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" || (len(n) > 1 && n[1] == ':') {
		return "", fmt.Errorf("ruta no permitida en el archivo comprimido: %q", name)
	}
	for _, part := range strings.Split(n, "/") {
		if part == ".." {
			return "", fmt.Errorf("ruta no permitida en el archivo comprimido: %q", name)
		}
	}
	target := filepath.Join(dest, filepath.FromSlash(n))
	cleanDest := filepath.Clean(dest)
	if target != cleanDest && !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
		return "", fmt.Errorf("ruta no permitida en el archivo comprimido: %q", name)
	}
	return target, nil
}

func writeLimited(target string, r io.Reader, mode os.FileMode, total *int64) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o200)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxExtractFile+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	*total += n
	if n > maxExtractFile || *total > maxExtractTotal {
		return errors.New("el archivo comprimido es demasiado grande")
	}
	return os.Chmod(target, mode)
}

// ExtractZip descomprime src en dest. Rechaza rutas inseguras y enlaces simbólicos.
func ExtractZip(src, dest string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("no se pudo abrir el zip: %w", err)
	}
	defer zr.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	var total int64
	for _, f := range zr.File {
		target, err := safeJoin(dest, f.Name)
		if err != nil {
			return err
		}
		mode := f.Mode()
		switch {
		case mode&os.ModeSymlink != 0:
			return fmt.Errorf("el zip contiene un enlace simbólico no permitido: %q", f.Name)
		case f.FileInfo().IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		default:
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = writeLimited(target, rc, mode.Perm()|0o400, &total)
			rc.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ExtractTarGz descomprime un .tar.gz en dest. Rechaza rutas inseguras, enlaces y archivos especiales.
func ExtractTarGz(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("no se pudo abrir el tar.gz: %w", err)
	}
	defer gz.Close()
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("tar.gz dañado: %w", err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		target, err := safeJoin(dest, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeLimited(target, tr, os.FileMode(h.Mode).Perm()|0o400, &total); err != nil {
				return err
			}
		default:
			return fmt.Errorf("el tar.gz contiene una entrada no permitida (%q)", h.Name)
		}
	}
}
