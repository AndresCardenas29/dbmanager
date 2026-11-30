package main

import (
	"context"
	"errors"
	"os"
	goruntime "runtime"
	"sync"
	"time"

	"dbmanager/internal/updater"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// appVersion se sobreescribe en CI con -ldflags "-X main.appVersion=1.2.3". "dev" = compilación local.
var appVersion = "dev"

const (
	settingUpdateCheckOnStartup = "updateCheckOnStartup"
	eventUpdateProgress         = "update:progress"
)

// updateState agrupa el estado y los puntos de inyección del actualizador.
type updateState struct {
	startOnce sync.Once
	startInfo UpdateInfo
	startErr  error

	installMu sync.Mutex // evita dos instalaciones simultáneas
	initMu    sync.Mutex // protege la inicialización perezosa de abajo

	// Inyectables en pruebas; los valores por defecto se rellenan en state().
	client   *updater.Client
	exePath  func() (string, error)
	goos     string
	goarch   string
	version  string
	relaunch func(*updater.Staged) error
	quit     func()
}

func (a *App) updState() *updateState {
	u := &a.upd
	u.initMu.Lock()
	defer u.initMu.Unlock()
	if u.client == nil {
		u.client = updater.NewClient()
	}
	if u.exePath == nil {
		u.exePath = os.Executable
	}
	if u.goos == "" {
		u.goos, u.goarch = goruntime.GOOS, goruntime.GOARCH
	}
	if u.version == "" {
		u.version = appVersion
	}
	if u.relaunch == nil {
		u.relaunch = func(s *updater.Staged) error { return s.Relaunch() }
	}
	if u.quit == nil {
		u.quit = func() {
			if a.ctx != nil {
				wruntime.Quit(a.ctx)
			}
		}
	}
	return u
}

func (a *App) baseCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// cleanupOldUpdates borra restos de actualizaciones anteriores. No usa red.
func cleanupOldUpdates() {
	if exe, err := os.Executable(); err == nil {
		updater.CleanupOld(exe)
	}
}

// GetAppVersion devuelve la versión de la aplicación ("dev" en compilaciones locales).
func (a *App) GetAppVersion() string { return appVersion }

// GetUpdateSettings devuelve los ajustes del actualizador (por defecto, buscar al iniciar).
func (a *App) GetUpdateSettings() (UpdateSettings, error) {
	st, err := a.db()
	if err != nil {
		return UpdateSettings{}, err
	}
	v, err := st.GetSetting(settingUpdateCheckOnStartup)
	if err != nil {
		return UpdateSettings{}, err
	}
	return UpdateSettings{CheckOnStartup: v != "false"}, nil
}

// SetUpdateCheckOnStartup activa o desactiva la búsqueda de actualizaciones al abrir la app.
func (a *App) SetUpdateCheckOnStartup(enabled bool) error {
	st, err := a.db()
	if err != nil {
		return err
	}
	v := "false"
	if enabled {
		v = "true"
	}
	return st.SetSetting(settingUpdateCheckOnStartup, v)
}

// StartupUpdateCheck la llama el frontend una vez al montar. Consulta GitHub como máximo una vez por
// proceso; las llamadas repetidas devuelven el resultado guardado. No consulta si el ajuste está
// desactivado o si la versión es "dev".
func (a *App) StartupUpdateCheck() (UpdateInfo, error) {
	u := a.updState()
	u.startOnce.Do(func() {
		u.startInfo = UpdateInfo{CurrentVersion: u.version}
		if updater.IsDev(u.version) {
			return
		}
		s, err := a.GetUpdateSettings()
		if err != nil || !s.CheckOnStartup {
			return
		}
		u.startInfo, u.startErr = a.checkUpdate(a.baseCtx())
	})
	return u.startInfo, u.startErr
}

// CheckForUpdate consulta GitHub a demanda (botón "Buscar actualización").
func (a *App) CheckForUpdate() (UpdateInfo, error) {
	return a.checkUpdate(a.baseCtx())
}

func (a *App) checkUpdate(ctx context.Context) (UpdateInfo, error) {
	u := a.updState()
	rel, err := u.client.Latest(ctx)
	if err != nil {
		return UpdateInfo{CurrentVersion: u.version}, err
	}
	exe, _ := u.exePath()
	return buildUpdateInfo(u.version, rel, updater.PlanFor(u.goos, u.goarch, exe)), nil
}

// buildUpdateInfo es la parte pura de la consulta (sin red ni sistema), cubierta por pruebas.
func buildUpdateInfo(current string, rel updater.Release, plan updater.Plan) UpdateInfo {
	info := UpdateInfo{
		CurrentVersion: current,
		LatestVersion:  rel.Version(),
		Available:      updater.IsNewer(rel.Version(), current),
		ReleaseName:    rel.Name,
		ReleaseNotes:   rel.Body,
		ReleaseURL:     rel.HTMLURL,
		PublishedAt:    rel.PublishedAt,
		AssetName:      plan.AssetName,
		Checked:        true,
		InstallNote:    plan.Note,
	}
	if a, ok := rel.FindAsset(plan.AssetName); ok {
		info.AssetSize = a.Size
	}
	switch {
	case updater.IsDev(current):
		info.InstallNote = "Esta es una compilación de desarrollo: no se actualiza automáticamente."
	case !plan.CanInstall:
		// plan.Note ya explica el motivo
	case !hasAsset(rel, plan.AssetName):
		info.InstallNote = "La release no incluye el archivo para este sistema."
	case !hasAsset(rel, updater.SumsAssetName):
		info.InstallNote = "La release no incluye " + updater.SumsAssetName + "; no se puede verificar la descarga."
	default:
		info.CanInstall = true
	}
	return info
}

func hasAsset(rel updater.Release, name string) bool {
	_, ok := rel.FindAsset(name)
	return ok
}

func (a *App) emitUpdate(requestID string, percent int, msg string, done, isErr bool) {
	if a.emit != nil {
		a.emit(eventUpdateProgress, ProgressEvent{RequestID: requestID, Percent: percent, Message: msg, Done: done, Error: isErr})
	}
}

// InstallUpdate descarga la última release, verifica su SHA-256, la aplica y relanza la app
// (cerrando la actual). Ante cualquier error antes de aplicar no toca la instalación actual.
// Emite el progreso en el evento "update:progress" (ProgressEvent con requestId).
func (a *App) InstallUpdate(requestID string) (err error) {
	u := a.updState()
	if !u.installMu.TryLock() {
		return errors.New("ya hay una actualización en curso")
	}
	defer u.installMu.Unlock()
	defer func() {
		if err != nil {
			a.emitUpdate(requestID, 0, err.Error(), true, true)
		}
	}()

	if updater.IsDev(u.version) {
		return errors.New("esta es una compilación de desarrollo: no se actualiza automáticamente")
	}
	a.emitUpdate(requestID, 0, "Buscando la última versión…", false, false)
	ctx, cancel := context.WithTimeout(a.baseCtx(), 30*time.Minute)
	defer cancel()
	rel, err := u.client.Latest(ctx)
	if err != nil {
		return err
	}
	if !updater.IsNewer(rel.Version(), u.version) {
		return errors.New("ya tienes la última versión instalada")
	}
	exe, err := u.exePath()
	if err != nil {
		return errors.New("no se pudo determinar la ubicación de la aplicación: " + err.Error())
	}
	plan := updater.PlanFor(u.goos, u.goarch, exe)
	staged, err := u.client.Prepare(ctx, rel, plan, func(p int, msg string) { a.emitUpdate(requestID, p, msg, false, false) })
	if err != nil {
		return err
	}
	// El instalador de Windows se ejecuta desde su carpeta temporal después de cerrar la app: no se borra.
	if plan.Mode != updater.ModeWindowsInstaller {
		defer staged.Cleanup()
	}
	a.emitUpdate(requestID, 95, "Instalando…", false, false)
	if err := staged.Apply(); err != nil {
		return err
	}
	if err := u.relaunch(staged); err != nil {
		return errors.New("la actualización se instaló, pero no se pudo reabrir la aplicación; ábrela manualmente (" + err.Error() + ")")
	}
	a.emitUpdate(requestID, 100, "Actualización instalada. Reiniciando…", true, false)
	go func() {
		time.Sleep(700 * time.Millisecond) // deja salir el evento final hacia la interfaz
		u.quit()
	}()
	return nil
}
