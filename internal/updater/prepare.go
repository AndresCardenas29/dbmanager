package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Prepare descarga el asset del plan, verifica su SHA-256 contra SHA256SUMS.txt y lo extrae.
// No modifica la instalación actual. progress recibe porcentaje (0-100) y un mensaje.
func (c *Client) Prepare(ctx context.Context, rel Release, plan Plan, progress func(percent int, msg string)) (*Staged, error) {
	if progress == nil {
		progress = func(int, string) {}
	}
	if !plan.CanInstall {
		return nil, errors.New("esta instalación no se puede actualizar automáticamente: " + plan.Note)
	}
	asset, ok := rel.FindAsset(plan.AssetName)
	if !ok {
		return nil, errNoAsset
	}
	progress(1, "Obteniendo sumas de verificación…")
	sums, err := c.FetchSums(ctx, rel)
	if err != nil {
		return nil, err
	}
	want, ok := sums[asset.Name]
	if !ok {
		return nil, fmt.Errorf("%s no lista %s; no se puede verificar la descarga", SumsAssetName, asset.Name)
	}

	work, err := os.MkdirTemp("", "andres-tools-update-")
	if err != nil {
		return nil, err
	}
	st := &Staged{Plan: plan, cleanup: []string{work}}
	fail := func(err error) (*Staged, error) { st.Cleanup(); return nil, err }

	dl := filepath.Join(work, asset.Name)
	got, err := c.Download(ctx, asset.BrowserDownloadURL, dl, func(done, total int64) {
		if total <= 0 {
			total = asset.Size
		}
		pct := 2
		if total > 0 {
			pct = 2 + int(float64(done)/float64(total)*83)
		}
		if pct > 85 {
			pct = 85
		}
		progress(pct, fmt.Sprintf("Descargando… %.1f / %.1f MB", float64(done)/1e6, float64(total)/1e6))
	})
	if err != nil {
		return fail(err)
	}
	if !strings.EqualFold(got, want) {
		return fail(errors.New("la descarga no coincide con la suma SHA-256 publicada; se canceló la actualización"))
	}
	progress(88, "Verificado. Preparando…")

	switch plan.Mode {
	case ModeWindowsPortable, ModeWindowsInstaller:
		st.Path = dl
	case ModeLinuxBinary:
		out := filepath.Join(work, "extract")
		if err := ExtractTarGz(dl, out); err != nil {
			return fail(err)
		}
		bin := filepath.Join(out, "andres-tools")
		if fi, err := os.Stat(bin); err != nil || !fi.Mode().IsRegular() {
			return fail(errors.New("el paquete no contiene el ejecutable andres-tools"))
		}
		st.Path = bin
	case ModeDarwinApp:
		// Se extrae junto al .app para que el reemplazo sea un renombrado en el mismo volumen.
		stage, err := os.MkdirTemp(filepath.Dir(plan.AppPath), ".andres-tools-update-")
		if err != nil {
			return fail(err)
		}
		st.cleanup = append(st.cleanup, stage)
		if err := ExtractZip(dl, stage); err != nil {
			return fail(err)
		}
		app := filepath.Join(stage, "andres-tools.app")
		if fi, err := os.Stat(filepath.Join(app, "Contents", "MacOS")); err != nil || !fi.IsDir() {
			return fail(errors.New("el paquete no contiene andres-tools.app"))
		}
		st.Path = app
	default:
		return fail(errors.New("modo de instalación desconocido"))
	}
	progress(92, "Listo para instalar.")
	return st, nil
}
