package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"dbmanager/internal/updater"
)

func TestBuildUpdateInfo(t *testing.T) {
	rel := updater.Release{TagName: "v1.3.0", Name: "N", Body: "notas", HTMLURL: "u", Assets: []updater.Asset{
		{Name: updater.AssetLinuxTarGz, Size: 42}, {Name: updater.SumsAssetName}}}
	plan := updater.Plan{AssetName: updater.AssetLinuxTarGz, CanInstall: true}
	i := buildUpdateInfo("1.2.0", rel, plan)
	if !i.Available || !i.CanInstall || !i.Checked || i.LatestVersion != "1.3.0" || i.AssetSize != 42 {
		t.Fatalf("%+v", i)
	}
	if i := buildUpdateInfo("1.3.0", rel, plan); i.Available {
		t.Fatal("misma versión")
	}
	if i := buildUpdateInfo("dev", rel, plan); i.Available || i.CanInstall || i.InstallNote == "" {
		t.Fatalf("dev: %+v", i)
	}
	noSums := rel
	noSums.Assets = rel.Assets[:1]
	if i := buildUpdateInfo("1.2.0", noSums, plan); i.CanInstall || i.InstallNote == "" {
		t.Fatalf("sin sumas: %+v", i)
	}
	if i := buildUpdateInfo("1.2.0", rel, updater.Plan{Note: "sin permiso"}); i.CanInstall || i.InstallNote != "sin permiso" {
		t.Fatalf("sin plan: %+v", i)
	}
}

func TestUpdateSettings(t *testing.T) {
	a, _ := newTestApp(t)
	s, err := a.GetUpdateSettings()
	if err != nil || !s.CheckOnStartup {
		t.Fatalf("por defecto debe estar activado: %+v %v", s, err)
	}
	if err := a.SetUpdateCheckOnStartup(false); err != nil {
		t.Fatal(err)
	}
	if s, _ := a.GetUpdateSettings(); s.CheckOnStartup {
		t.Fatal("debía quedar desactivado")
	}
	if err := a.SetUpdateCheckOnStartup(true); err != nil {
		t.Fatal(err)
	}
	if s, _ := a.GetUpdateSettings(); !s.CheckOnStartup {
		t.Fatal("debía quedar activado")
	}
	if a.GetAppVersion() != appVersion {
		t.Fatal("versión")
	}
}

type fakeRelease struct {
	srv   *httptest.Server
	hits  atomic.Int32
	asset []byte
}

func newFakeRelease(t *testing.T, version string) *fakeRelease {
	t.Helper()
	fr := &fakeRelease{}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "andres-tools", Mode: 0o755, Size: 6, Typeflag: tar.TypeReg})
	tw.Write([]byte("NEWBIN"))
	tw.Close()
	gz.Close()
	fr.asset = buf.Bytes()
	h := sha256.Sum256(fr.asset)
	sums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(h[:]), updater.AssetLinuxTarGz)
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/"+updater.Repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		fr.hits.Add(1)
		json.NewEncoder(w).Encode(updater.Release{TagName: "v" + version, Name: "R", Assets: []updater.Asset{
			{Name: updater.AssetLinuxTarGz, Size: int64(len(fr.asset)), BrowserDownloadURL: fr.srv.URL + "/dl/a"},
			{Name: updater.SumsAssetName, BrowserDownloadURL: fr.srv.URL + "/dl/sums"}}})
	})
	mux.HandleFunc("/dl/a", func(w http.ResponseWriter, r *http.Request) { w.Write(fr.asset) })
	mux.HandleFunc("/dl/sums", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(sums)) })
	fr.srv = httptest.NewServer(mux)
	t.Cleanup(fr.srv.Close)
	return fr
}

func TestStartupUpdateCheckOnce(t *testing.T) {
	a, _ := newTestApp(t)
	fr := newFakeRelease(t, "9.0.0")
	u := a.updState()
	u.client = &updater.Client{BaseURL: fr.srv.URL}
	u.version, u.goos, u.goarch = "1.0.0", "linux", "amd64"
	u.exePath = func() (string, error) { return filepath.Join(t.TempDir(), "andres-tools"), nil }
	for i := 0; i < 3; i++ {
		info, err := a.StartupUpdateCheck()
		if err != nil || !info.Available || !info.Checked {
			t.Fatalf("%+v %v", info, err)
		}
	}
	if fr.hits.Load() != 1 {
		t.Fatalf("debe consultar una sola vez, fueron %d", fr.hits.Load())
	}
	if _, err := a.CheckForUpdate(); err != nil || fr.hits.Load() != 2 {
		t.Fatal("CheckForUpdate debe consultar a demanda")
	}
}

func TestStartupUpdateCheckSkips(t *testing.T) {
	// Ajuste desactivado.
	a, _ := newTestApp(t)
	fr := newFakeRelease(t, "9.0.0")
	u := a.updState()
	u.client = &updater.Client{BaseURL: fr.srv.URL}
	u.version = "1.0.0"
	a.SetUpdateCheckOnStartup(false)
	info, err := a.StartupUpdateCheck()
	if err != nil || info.Checked || info.CurrentVersion != "1.0.0" || fr.hits.Load() != 0 {
		t.Fatalf("%+v %v hits=%d", info, err, fr.hits.Load())
	}
	// Versión dev.
	b, _ := newTestApp(t)
	ub := b.updState()
	ub.client = &updater.Client{BaseURL: fr.srv.URL}
	ub.version = "dev"
	if info, err := b.StartupUpdateCheck(); err != nil || info.Checked || fr.hits.Load() != 0 {
		t.Fatalf("dev: %+v %v", info, err)
	}
}

func TestInstallUpdate(t *testing.T) {
	a, _ := newTestApp(t)
	fr := newFakeRelease(t, "9.0.0")
	var mu sync.Mutex
	var evs []ProgressEvent
	a.emit = func(ev string, d any) {
		if ev == "update:progress" {
			mu.Lock()
			evs = append(evs, d.(ProgressEvent))
			mu.Unlock()
		}
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "andres-tools")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	u := a.updState()
	u.client = &updater.Client{BaseURL: fr.srv.URL}
	u.version, u.goos, u.goarch = "1.0.0", "linux", "amd64"
	u.exePath = func() (string, error) { return exe, nil }
	relaunched := false
	u.relaunch = func(*updater.Staged) error { relaunched = true; return nil }
	quit := make(chan struct{})
	u.quit = func() { close(quit) }
	if err := a.InstallUpdate("req-1"); err != nil {
		t.Fatal(err)
	}
	<-quit
	if b, _ := os.ReadFile(exe); string(b) != "NEWBIN" || !relaunched {
		t.Fatalf("contenido=%q relanzado=%v", b, relaunched)
	}
	mu.Lock()
	defer mu.Unlock()
	last := evs[len(evs)-1]
	if last.RequestID != "req-1" || !last.Done || last.Error || last.Percent != 100 {
		t.Fatalf("último evento: %+v", last)
	}
}

func TestInstallUpdateRejects(t *testing.T) {
	a, _ := newTestApp(t)
	fr := newFakeRelease(t, "1.0.0")
	u := a.updState()
	u.client = &updater.Client{BaseURL: fr.srv.URL}
	u.goos, u.goarch = "linux", "amd64"
	u.version = "dev"
	if err := a.InstallUpdate("x"); err == nil {
		t.Fatal("dev no debe instalar")
	}
	u.version = "1.0.0"
	if err := a.InstallUpdate("x"); err == nil || !strings.Contains(err.Error(), "última versión") {
		t.Fatalf("misma versión: %v", err)
	}
	// Doble instalación simultánea.
	u.installMu.Lock()
	err := a.InstallUpdate("x")
	u.installMu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "en curso") {
		t.Fatalf("esperaba rechazo por instalación en curso: %v", err)
	}
}

func TestGenerateDevCertificateApp(t *testing.T) {
	a, _ := newTestApp(t)
	dir := t.TempDir()
	res, err := a.GenerateDevCertificate(DevCertRequest{OutputDir: dir, Password: "secreto1", WithCA: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 6 || res.CA == nil || !res.Verification.OK || res.Certificate.CommonName != "localhost" {
		t.Fatalf("%+v", res)
	}
	h, _ := a.ListCertificateHistory(10)
	if len(h) != 1 || h[0].CommonName != "localhost" {
		t.Fatalf("historial: %+v", h)
	}
	if _, err := a.GenerateDevCertificate(DevCertRequest{OutputDir: dir, Password: "secreto1", WithCA: true}); err == nil {
		t.Fatal("no debe sobrescribir")
	}
	b, _ := json.Marshal(res)
	if !strings.Contains(string(b), `"ca":{`) || !strings.Contains(string(b), `"files":[`) {
		t.Fatalf("json: %s", b)
	}
}
