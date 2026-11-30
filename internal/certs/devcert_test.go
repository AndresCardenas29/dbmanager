package certs

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func readCerts(t *testing.T, path string) []*x509.Certificate {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []*x509.Certificate
	for {
		var b *pem.Block
		b, data = pem.Decode(data)
		if b == nil {
			break
		}
		c, err := x509.ParseCertificate(b.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

func fileOf(res DevCertResult, kind string) string {
	for _, f := range res.Files {
		if f.Kind == kind {
			return f.Path
		}
	}
	return ""
}

func TestGenerateDevWithCA(t *testing.T) {
	for _, kt := range []string{"ecdsa-p256", "rsa-2048"} {
		t.Run(kt, func(t *testing.T) {
			dir := t.TempDir()
			res, err := GenerateDev(context.Background(), DevCertRequest{CommonName: "miapp.local", SANs: []string{"api.local", "10.1.2.3"},
				KeyType: kt, WithCA: true, OutputDir: dir, Password: "secreto1"})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Files) != 6 || res.CA == nil {
				t.Fatalf("archivos=%d ca=%v", len(res.Files), res.CA)
			}
			for _, f := range res.Files {
				if _, err := os.Stat(f.Path); err != nil {
					t.Fatalf("falta %s: %v", f.Kind, err)
				}
			}
			if !res.Verification.OK {
				t.Fatalf("verificación: %+v", res.Verification.Checks)
			}
			leaf := readCerts(t, fileOf(res, "cert"))[0]
			ca := readCerts(t, fileOf(res, "caCert"))[0]
			pool := x509.NewCertPool()
			pool.AddCert(ca)
			if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "api.local", KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
				t.Fatal(err)
			}
			if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "10.1.2.3"}); err != nil {
				t.Fatal(err)
			}
			if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "miapp.local"}); err != nil {
				t.Fatalf("el CN debe estar en los SANs: %v", err)
			}
			if leaf.IsCA || !ca.IsCA || !ca.MaxPathLenZero {
				t.Fatal("restricciones básicas incorrectas")
			}
			if len(readCerts(t, fileOf(res, "fullchain"))) != 2 {
				t.Fatal("fullchain debe tener hoja y CA")
			}
			if runtime.GOOS != "windows" {
				for _, k := range []string{"key", "caKey"} {
					st, _ := os.Stat(fileOf(res, k))
					if st.Mode().Perm() != 0o600 {
						t.Fatalf("%s con permisos %v", k, st.Mode().Perm())
					}
				}
			}
		})
	}
}

func TestGenerateDevSelfSignedDefaults(t *testing.T) {
	dir := t.TempDir()
	res, err := GenerateDev(context.Background(), DevCertRequest{OutputDir: dir, Password: "secreto1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 || res.CA != nil {
		t.Fatalf("archivos=%d", len(res.Files))
	}
	if filepath.Base(fileOf(res, "p12")) != "localhost.p12" {
		t.Fatal(fileOf(res, "p12"))
	}
	leaf := readCerts(t, fileOf(res, "cert"))[0]
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	for _, n := range []string{"localhost", "127.0.0.1", "::1"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: n}); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
	}
	if !res.Verification.OK {
		t.Fatalf("%+v", res.Verification.Checks)
	}
}

func TestGenerateDevOverwrite(t *testing.T) {
	dir := t.TempDir()
	req := DevCertRequest{OutputDir: dir, Password: "secreto1"}
	if _, err := GenerateDev(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "localhost.key"))
	_, err := GenerateDev(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "localhost.") {
		t.Fatalf("esperaba error con el archivo: %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, "localhost.key"))
	if string(before) != string(after) {
		t.Fatal("se sobrescribió sin Overwrite")
	}
	req.Overwrite = true
	if _, err := GenerateDev(context.Background(), req); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateDevValidation(t *testing.T) {
	dir := t.TempDir()
	cases := []DevCertRequest{
		{OutputDir: dir, Password: "abc"},
		{OutputDir: dir, Password: "secreto1", ValidDays: 900},
		{OutputDir: dir, Password: "secreto1", KeyType: "dsa"},
		{OutputDir: filepath.Join(dir, "noexiste"), Password: "secreto1"},
		{OutputDir: dir, Password: "secreto1", SANs: []string{"a b"}},
		{Password: "secreto1"},
	}
	for i, c := range cases {
		if _, err := GenerateDev(context.Background(), c); err == nil {
			t.Fatalf("caso %d debía fallar", i)
		}
	}
	if SanitizeBaseName("*.mi/app") != "wildcard.mi_app" {
		t.Fatal(SanitizeBaseName("*.mi/app"))
	}
}
