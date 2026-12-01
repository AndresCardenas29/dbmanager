package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestVersions(t *testing.T) {
	newer := [][2]string{{"1.2.0", "1.1.9"}, {"v1.10.0", "1.9.0"}, {"1.0.1", "v1.0.0"}, {"1.0.0", "1.0.0-rc1"}, {"2.0.0", "1.99.99"}}
	for _, c := range newer {
		if !IsNewer(c[0], c[1]) {
			t.Errorf("%s debería ser mayor que %s", c[0], c[1])
		}
	}
	notNewer := [][2]string{{"1.0.0", "1.0.0"}, {"1.0.0", "1.0.1"}, {"1.1.5", "dev"}, {"1.1.5", ""}, {"1.1.5", "0.0.0-dev"}, {"basura", "1.0.0"}, {"1.0.0-rc1", "1.0.0"}}
	for _, c := range notNewer {
		if IsNewer(c[0], c[1]) {
			t.Errorf("%s no debería ser mayor que %s", c[0], c[1])
		}
	}
	if !IsDev("dev") || !IsDev("0.0.0-dev") || IsDev("v1.2.3") {
		t.Error("IsDev")
	}
	if NormalizeVersion(" v1.2.3 ") != "1.2.3" {
		t.Error("NormalizeVersion")
	}
}

func TestParseSums(t *testing.T) {
	h1 := strings.Repeat("a", 64)
	h2 := strings.Repeat("B", 64)
	m, err := ParseSums(strings.NewReader(h1 + "  a.zip\n" + h2 + " *b file.exe\n\n# c\nzz  bad\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m["a.zip"] != h1 || m["b file.exe"] != strings.ToLower(h2) || len(m) != 2 {
		t.Fatalf("%v", m)
	}
	if _, err := ParseSums(strings.NewReader("nada")); err == nil {
		t.Fatal("debía fallar")
	}
}

func TestSafeJoin(t *testing.T) {
	bad := []string{"../x", "a/../../x", "/etc/passwd", "..\\x", "C:\\x", "C:/x", "", "a/..", "\\abs"}
	for _, n := range bad {
		if _, err := safeJoin("/tmp/dest", n); err == nil {
			t.Errorf("%q debía rechazarse", n)
		}
	}
	if p, err := safeJoin("/tmp/dest", "a/b.txt"); err != nil || p != filepath.Join("/tmp/dest", "a", "b.txt") {
		t.Errorf("%v %v", p, err)
	}
}

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
	return p
}

func tarGzBytes(t *testing.T, entries []tar.Header, bodies []string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for i, h := range entries {
		h := h
		h.Size = int64(len(bodies[i]))
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(bodies[i]))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestExtractZip(t *testing.T) {
	dest := t.TempDir()
	if err := ExtractZip(makeZip(t, map[string]string{"andres-tools.app/Contents/MacOS/andres-tools": "bin"}), dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "andres-tools.app/Contents/MacOS/andres-tools")); string(b) != "bin" {
		t.Fatal("contenido")
	}
	evil := t.TempDir()
	if err := ExtractZip(makeZip(t, map[string]string{"../evil.txt": "x"}), filepath.Join(evil, "d")); err == nil {
		t.Fatal("zip slip no detectado")
	}
	if _, err := os.Stat(filepath.Join(evil, "evil.txt")); err == nil {
		t.Fatal("se escribió fuera del destino")
	}
}

func TestExtractTarGz(t *testing.T) {
	good := tarGzBytes(t, []tar.Header{{Name: "andres-tools", Mode: 0o755, Typeflag: tar.TypeReg}}, []string{"bin"})
	src := filepath.Join(t.TempDir(), "a.tar.gz")
	os.WriteFile(src, good, 0o600)
	dest := t.TempDir()
	if err := ExtractTarGz(src, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "andres-tools")); string(b) != "bin" {
		t.Fatal("contenido")
	}
	for name, h := range map[string]tar.Header{
		"slip":    {Name: "../../evil", Mode: 0o644, Typeflag: tar.TypeReg},
		"abs":     {Name: "/tmp/evil", Mode: 0o644, Typeflag: tar.TypeReg},
		"symlink": {Name: "l", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink},
	} {
		os.WriteFile(src, tarGzBytes(t, []tar.Header{h}, []string{"x"}), 0o600)
		if err := ExtractTarGz(src, t.TempDir()); err == nil {
			t.Errorf("%s no detectado", name)
		}
	}
}

func TestReplaceFile(t *testing.T) {
	for _, renameOld := range []bool{false, true} {
		dir := t.TempDir()
		target := filepath.Join(dir, "andres-tools")
		os.WriteFile(target, []byte("old"), 0o755)
		newF := filepath.Join(t.TempDir(), "new")
		os.WriteFile(newF, []byte("new"), 0o600)
		if err := ReplaceFile(newF, target, renameOld); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(target); string(b) != "new" {
			t.Fatal("no se reemplazó")
		}
		if runtime.GOOS != "windows" {
			if st, _ := os.Stat(target); st.Mode().Perm() != 0o755 {
				t.Fatalf("permisos %v", st.Mode().Perm())
			}
		}
		_, errOld := os.Stat(target + ".old")
		if renameOld != (errOld == nil) {
			t.Fatalf("renameOld=%v .old existe=%v", renameOld, errOld == nil)
		}
		if _, err := os.Stat(target + ".new"); err == nil {
			t.Fatal("quedó el temporal")
		}
		CleanupOld(target)
		if _, err := os.Stat(target + ".old"); err == nil {
			t.Fatal("CleanupOld no borró .old")
		}
	}
}

func TestReplaceBundle(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "andres-tools.app")
	os.MkdirAll(filepath.Join(app, "Contents/MacOS"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents/MacOS/andres-tools"), []byte("old"), 0o755)
	stage := filepath.Join(dir, ".andres-tools-update-1")
	os.MkdirAll(filepath.Join(stage, "andres-tools.app/Contents/MacOS"), 0o755)
	os.WriteFile(filepath.Join(stage, "andres-tools.app/Contents/MacOS/andres-tools"), []byte("new"), 0o755)
	if err := ReplaceBundle(filepath.Join(stage, "andres-tools.app"), app); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(app, "Contents/MacOS/andres-tools")); string(b) != "new" {
		t.Fatal("no se reemplazó")
	}
	if _, err := os.Stat(app + ".old"); err == nil {
		t.Fatal("quedó .old")
	}
	// Si el nuevo no existe, el viejo se restaura.
	if err := ReplaceBundle(filepath.Join(dir, "noexiste.app"), app); err == nil {
		t.Fatal("debía fallar")
	}
	if b, _ := os.ReadFile(filepath.Join(app, "Contents/MacOS/andres-tools")); string(b) != "new" {
		t.Fatal("no se restauró")
	}
}

func TestPlanFor(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "andres-tools")
	os.WriteFile(exe, nil, 0o755)
	p := PlanFor("linux", "amd64", exe)
	if !p.CanInstall || p.AssetName != AssetLinuxTarGz || p.Mode != ModeLinuxBinary {
		t.Fatalf("%+v", p)
	}
	if PlanFor("linux", "arm64", exe).CanInstall {
		t.Fatal("arm64 no soportado")
	}
	if p := PlanFor("windows", "amd64", exe); p.Mode != ModeWindowsPortable || p.AssetName != AssetWindowsExe {
		t.Fatalf("%+v", p)
	}
	if p := PlanFor("windows", "amd64", filepath.Join(dir, "noexiste", "a.exe")); p.Mode != ModeWindowsPortable || p.AssetName != AssetWindowsExe || !p.CanInstall || !p.Elevate || p.Note != "Windows pedirá permiso de administrador para reemplazar la app." {
		t.Fatalf("%+v", p)
	}
	if PlanFor("darwin", "arm64", exe).CanInstall {
		t.Fatal("fuera de .app no debe poder instalar")
	}
	app := filepath.Join(dir, "andres-tools.app", "Contents", "MacOS")
	os.MkdirAll(app, 0o755)
	dexe := filepath.Join(app, "andres-tools")
	os.WriteFile(dexe, nil, 0o755)
	// PlanFor resuelve symlinks (macOS: /var -> /private/var; Windows: nombres cortos 8.3), así que se compara con la ruta resuelta.
	wantApp, err := filepath.EvalSymlinks(filepath.Join(dir, "andres-tools.app"))
	if err != nil {
		t.Fatal(err)
	}
	if p := PlanFor("darwin", "arm64", dexe); !p.CanInstall || p.AppPath != wantApp || p.AssetName != AssetDarwinZip {
		t.Fatalf("%+v", p)
	}
}

// fakeGitHub sirve una release con los assets dados y devuelve el cliente apuntando a ella.
func fakeGitHub(t *testing.T, assets map[string][]byte, sums string) (*Client, Release) {
	t.Helper()
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/dl/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/dl/")
		if name == SumsAssetName {
			w.Write([]byte(sums))
			return
		}
		b, ok := assets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	})
	mux.HandleFunc("/repos/"+Repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "andres-tools-updater" {
			http.Error(w, "ua", 400)
			return
		}
		rel := Release{TagName: "v9.9.9", Name: "Andres Tools v9.9.9", HTMLURL: "https://x/y"}
		for n, b := range assets {
			rel.Assets = append(rel.Assets, Asset{Name: n, Size: int64(len(b)), BrowserDownloadURL: srv.URL + "/dl/" + n})
		}
		rel.Assets = append(rel.Assets, Asset{Name: SumsAssetName, BrowserDownloadURL: srv.URL + "/dl/" + SumsAssetName})
		json.NewEncoder(w).Encode(rel)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := &Client{BaseURL: srv.URL}
	rel, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c, rel
}

func sumsFor(assets map[string][]byte) string {
	var sb strings.Builder
	for n, b := range assets {
		h := sha256.Sum256(b)
		fmt.Fprintf(&sb, "%s  %s\n", hex.EncodeToString(h[:]), n)
	}
	return sb.String()
}

func TestLatestErrors(t *testing.T) {
	for code, want := range map[int]string{403: "limitó", 429: "limitó", 404: "ninguna versión", 500: "500"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		_, err := (&Client{BaseURL: srv.URL}).Latest(context.Background())
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", code, err)
		}
	}
}

func TestPrepareLinuxAndHashMismatch(t *testing.T) {
	tgz := tarGzBytes(t, []tar.Header{{Name: "andres-tools", Mode: 0o755, Typeflag: tar.TypeReg}}, []string{"NEWBIN"})
	assets := map[string][]byte{AssetLinuxTarGz: tgz}
	c, rel := fakeGitHub(t, assets, sumsFor(assets))
	if rel.Version() != "9.9.9" {
		t.Fatal(rel.Version())
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "andres-tools")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	plan := PlanFor("linux", "amd64", exe)
	var last int
	st, err := c.Prepare(context.Background(), rel, plan, func(p int, _ string) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cleanup()
	if last < 90 {
		t.Fatalf("progreso final %d", last)
	}
	if err := st.Apply(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "NEWBIN" {
		t.Fatalf("contenido %q", b)
	}

	// Hash que no coincide: no se prepara nada.
	c2, rel2 := fakeGitHub(t, assets, strings.Repeat("0", 64)+"  "+AssetLinuxTarGz+"\n")
	if _, err := c2.Prepare(context.Background(), rel2, plan, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("esperaba error de hash: %v", err)
	}
	// Sin SHA256SUMS en la release.
	rel2.Assets = rel2.Assets[:0]
	rel2.Assets = append(rel2.Assets, Asset{Name: AssetLinuxTarGz, BrowserDownloadURL: "http://x"})
	if _, err := c2.Prepare(context.Background(), rel2, plan, nil); err == nil || !strings.Contains(err.Error(), SumsAssetName) {
		t.Fatalf("esperaba error por falta de sumas: %v", err)
	}
	// Asset ausente.
	rel3 := Release{Assets: []Asset{{Name: SumsAssetName}}}
	if _, err := c.Prepare(context.Background(), rel3, plan, nil); err == nil {
		t.Fatal("esperaba error por asset ausente")
	}
}

func TestPrepareDarwin(t *testing.T) {
	zp := makeZip(t, map[string]string{"andres-tools.app/Contents/MacOS/andres-tools": "NEW"})
	zb, _ := os.ReadFile(zp)
	assets := map[string][]byte{AssetDarwinZip: zb}
	c, rel := fakeGitHub(t, assets, sumsFor(assets))
	dir := t.TempDir()
	app := filepath.Join(dir, "andres-tools.app")
	os.MkdirAll(filepath.Join(app, "Contents/MacOS"), 0o755)
	exe := filepath.Join(app, "Contents/MacOS/andres-tools")
	os.WriteFile(exe, []byte("OLD"), 0o755)
	st, err := c.Prepare(context.Background(), rel, PlanFor("darwin", "arm64", exe), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cleanup()
	if err := st.Apply(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "NEW" {
		t.Fatalf("%q", b)
	}
}

func TestApplyHelper(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "new.exe")
	dst := filepath.Join(dir, "app.exe")
	os.WriteFile(src, []byte("NEW"), 0o755)
	os.WriteFile(dst, []byte("OLD"), 0o755)
	os.WriteFile(dst+".old", []byte("STALE"), 0o755)
	if err := ApplyHelper(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "NEW" {
		t.Fatalf("dst=%q", b)
	}
	if b, _ := os.ReadFile(dst + ".old"); string(b) != "OLD" {
		t.Fatalf("old=%q", b)
	}
	if err := verifySameFile(src, dst); err != nil {
		t.Fatal(err)
	}
}

func TestApplyHelperMissingDst(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "new.exe")
	os.WriteFile(src, []byte("NEW"), 0o755)
	if err := applyHelper(src, filepath.Join(dir, "nada.exe"), 2, time.Millisecond); err == nil {
		t.Fatal("se esperaba error con destino inexistente")
	}
}

func TestApplyHelperKeepsDstOnFailure(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "app.exe")
	os.WriteFile(dst, []byte("OLD"), 0o755)
	if err := applyHelper(filepath.Join(dir, "falta.exe"), dst, 2, time.Millisecond); err == nil {
		t.Fatal("se esperaba error con origen inexistente")
	}
	if b, _ := os.ReadFile(dst); string(b) != "OLD" {
		t.Fatalf("dst alterado: %q", b)
	}
	if _, err := os.Stat(dst + ".new"); err == nil {
		t.Fatal("quedó .new")
	}
}

func TestVerifySameFileDetectsOld(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.WriteFile(a, []byte("NEW"), 0o644)
	os.WriteFile(b, []byte("OLD"), 0o644)
	if err := verifySameFile(a, b); err == nil {
		t.Fatal("debía detectar que sigue la versión vieja")
	}
}

func TestApplyHelperRejectsBadDst(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "new.exe")
	os.WriteFile(src, []byte("NEW"), 0o755)
	txt := filepath.Join(dir, "datos.txt")
	os.WriteFile(txt, []byte("X"), 0o644)
	for _, dst := range []string{txt, "app.exe", dir + ".exe", src} {
		if err := ApplyHelper(src, dst); err == nil {
			t.Fatalf("debía rechazar %q", dst)
		}
	}
	if b, _ := os.ReadFile(txt); string(b) != "X" {
		t.Fatal("alteró el archivo")
	}
}
