package certs

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Tipos de llave admitidos por GenerateDev.
const (
	KeyECDSAP256 = "ecdsa-p256"
	KeyRSA2048   = "rsa-2048"
	KeyRSA4096   = "rsa-4096"
)

// DevCertRequest son los parámetros del certificado genérico de pruebas.
type DevCertRequest struct {
	CommonName   string
	SANs         []string
	Organization string
	ValidDays    int
	KeyType      string
	WithCA       bool
	OutputDir    string
	BaseName     string
	Alias        string
	Password     string
	Overwrite    bool
}

// GeneratedFile es un archivo escrito. Kind: key | cert | fullchain | caCert | caKey | p12.
type GeneratedFile struct {
	Kind string
	Path string
}

// DevCertResult es el resultado de GenerateDev.
type DevCertResult struct {
	Files        []GeneratedFile
	Leaf         Summary
	CA           *Summary
	Verification Verification
	Warnings     []string
}

// DevCertMaxDays es la validez máxima permitida.
const DevCertMaxDays = 825

// normalizeDev aplica valores por defecto y valida la solicitud.
func normalizeDev(req DevCertRequest) (DevCertRequest, []net.IP, []string, error) {
	req.CommonName = strings.TrimSpace(req.CommonName)
	if req.CommonName == "" {
		req.CommonName = "localhost"
	}
	req.Organization = strings.TrimSpace(req.Organization)
	if req.Organization == "" {
		req.Organization = "Andres Tools Dev"
	}
	if req.ValidDays == 0 {
		req.ValidDays = 365
	}
	if req.ValidDays < 1 || req.ValidDays > DevCertMaxDays {
		return req, nil, nil, fmt.Errorf("la validez debe estar entre 1 y %d días", DevCertMaxDays)
	}
	switch req.KeyType {
	case "":
		req.KeyType = KeyECDSAP256
	case KeyECDSAP256, KeyRSA2048, KeyRSA4096:
	default:
		return req, nil, nil, errors.New("tipo de llave inválido: use ecdsa-p256, rsa-2048 o rsa-4096")
	}
	if strings.TrimSpace(req.OutputDir) == "" {
		return req, nil, nil, errors.New("indique la carpeta de salida")
	}
	st, err := os.Stat(req.OutputDir)
	if err != nil || !st.IsDir() {
		return req, nil, nil, fmt.Errorf("la carpeta de salida no existe: %s", req.OutputDir)
	}
	if len([]rune(req.Password)) < MinPasswordLen {
		return req, nil, nil, fmt.Errorf("la contraseña del .p12 debe tener al menos %d caracteres (requisito de keytool)", MinPasswordLen)
	}
	req.BaseName = SanitizeBaseName(req.BaseName)
	if req.BaseName == "" {
		req.BaseName = SanitizeBaseName(req.CommonName)
	}
	if req.BaseName == "" {
		req.BaseName = "certificado"
	}
	req.Alias = strings.TrimSpace(req.Alias)
	if req.Alias == "" {
		req.Alias = req.BaseName
	}
	if err := ValidateAlias(req.Alias); err != nil {
		return req, nil, nil, err
	}

	raw := req.SANs
	if len(raw) == 0 {
		raw = []string{"localhost", "127.0.0.1", "::1"}
	}
	raw = append(append([]string{}, raw...), req.CommonName) // el CN siempre va en los SANs
	var ips []net.IP
	var dns []string
	seen := map[string]bool{}
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if ip := net.ParseIP(s); ip != nil {
			if seen[ip.String()] {
				continue
			}
			seen[ip.String()] = true
			ips = append(ips, ip)
			continue
		}
		if strings.ContainsAny(s, " \t/\\,;:@") {
			return req, nil, nil, fmt.Errorf("SAN inválido: «%s» (use un nombre DNS o una dirección IP)", s)
		}
		key := strings.ToLower(s)
		if seen[key] {
			continue
		}
		seen[key] = true
		dns = append(dns, s)
	}
	return req, ips, dns, nil
}

// SanitizeBaseName deja solo caracteres seguros para un nombre de archivo.
func SanitizeBaseName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "*.", "wildcard.")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), ".")
}

func genDevKey(keyType string) (crypto.Signer, error) {
	switch keyType {
	case KeyRSA2048:
		return rsa.GenerateKey(rand.Reader, 2048)
	case KeyRSA4096:
		return rsa.GenerateKey(rand.Reader, 4096)
	default:
		return ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
}

func randSerial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

func pemKey(k crypto.Signer) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

func pemEncodeCert(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func writeSecret(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("no se pudo escribir %s: %w", path, err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o600) // por si el archivo ya existía con otros permisos
	}
	return nil
}

func writePublic(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("no se pudo escribir %s: %w", path, err)
	}
	return nil
}

// GenerateDev crea un certificado de pruebas (autofirmado o firmado por una CA de desarrollo),
// escribe llave, certificado y .p12 en OutputDir y verifica el .p12 con Build.
func GenerateDev(ctx context.Context, req DevCertRequest) (DevCertResult, error) {
	var res DevCertResult
	req, ips, dns, err := normalizeDev(req)
	if err != nil {
		return res, err
	}
	dir := req.OutputDir
	p := func(suffix string) string { return filepath.Join(dir, req.BaseName+suffix) }
	keyP, crtP, p12P := p(".key"), p(".crt"), p(".p12")
	caCrtP, caKeyP, fullP := p("-ca.crt"), p("-ca.key"), p("-fullchain.crt")
	planned := []string{keyP, crtP, p12P}
	if req.WithCA {
		planned = append(planned, caCrtP, caKeyP, fullP)
	}
	if !req.Overwrite {
		for _, f := range planned {
			if _, err := os.Lstat(f); err == nil {
				return res, fmt.Errorf("el archivo ya existe: %s (elija otro nombre o confirme que desea reemplazarlo)", f)
			}
		}
	}

	now := time.Now()
	notBefore := now.Add(-5 * time.Minute)
	notAfter := now.Add(time.Duration(req.ValidDays) * 24 * time.Hour)

	leafKey, err := genDevKey(req.KeyType)
	if err != nil {
		return res, fmt.Errorf("no se pudo generar la llave: %w", err)
	}
	leafKU := x509.KeyUsageDigitalSignature
	if _, ok := leafKey.(*rsa.PrivateKey); ok {
		leafKU |= x509.KeyUsageKeyEncipherment
	}
	serial, err := randSerial()
	if err != nil {
		return res, err
	}
	leafTpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: req.CommonName, Organization: []string{req.Organization}},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              leafKU,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		DNSNames:              dns,
		IPAddresses:           ips,
	}

	var caCert *x509.Certificate
	var caKey crypto.Signer
	var leafDER []byte
	if !req.WithCA {
		// Go (y Build) solo reconocen como autofirmado un certificado que puede firmarse a sí mismo:
		// requiere CA=true con KeyUsageCertSign. Con CA=false no se podría verificar la cadena.
		leafTpl.IsCA = true
		leafTpl.MaxPathLen = 0
		leafTpl.MaxPathLenZero = true
		leafTpl.KeyUsage |= x509.KeyUsageCertSign
	}
	if req.WithCA {
		caKey, err = genDevKey(req.KeyType)
		if err != nil {
			return res, fmt.Errorf("no se pudo generar la llave de la CA: %w", err)
		}
		caSerial, err := randSerial()
		if err != nil {
			return res, err
		}
		caTpl := &x509.Certificate{
			SerialNumber:          caSerial,
			Subject:               pkix.Name{CommonName: req.Organization + " Root CA", Organization: []string{req.Organization}},
			NotBefore:             notBefore,
			NotAfter:              notAfter.Add(365 * 24 * time.Hour),
			KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
			BasicConstraintsValid: true,
			IsCA:                  true,
			MaxPathLen:            0,
			MaxPathLenZero:        true,
		}
		caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, caKey.Public(), caKey)
		if err != nil {
			return res, fmt.Errorf("no se pudo crear la CA: %w", err)
		}
		if caCert, err = x509.ParseCertificate(caDER); err != nil {
			return res, err
		}
		leafDER, err = x509.CreateCertificate(rand.Reader, leafTpl, caCert, leafKey.Public(), caKey)
		if err != nil {
			return res, fmt.Errorf("no se pudo firmar el certificado: %w", err)
		}
	} else {
		leafDER, err = x509.CreateCertificate(rand.Reader, leafTpl, leafTpl, leafKey.Public(), leafKey)
		if err != nil {
			return res, fmt.Errorf("no se pudo crear el certificado: %w", err)
		}
	}
	leaf, err := x509.ParseCertificate(leafDER)
	if err != nil {
		return res, err
	}

	keyPEM, err := pemKey(leafKey)
	if err != nil {
		return res, err
	}
	// Si algo falla a partir de aquí, se borran los archivos ya escritos para no dejar un juego incompleto.
	complete := false
	defer func() {
		if !complete {
			for _, f := range res.Files {
				_ = os.Remove(f.Path)
			}
			res.Files = nil
		}
	}()
	if err := writeSecret(keyP, keyPEM); err != nil {
		return res, err
	}
	res.Files = append(res.Files, GeneratedFile{"key", keyP})
	if err := writePublic(crtP, pemEncodeCert(leafDER)); err != nil {
		return res, err
	}
	res.Files = append(res.Files, GeneratedFile{"cert", crtP})

	buildReq := BuildRequest{PrivateKeyPath: keyP, CertPath: crtP, Alias: req.Alias, Password: req.Password,
		OutputPath: p12P, Format: "modern", Overwrite: req.Overwrite}
	if req.WithCA {
		caKeyPEM, err := pemKey(caKey)
		if err != nil {
			return res, err
		}
		if err := writePublic(caCrtP, pemEncodeCert(caCert.Raw)); err != nil {
			return res, err
		}
		res.Files = append(res.Files, GeneratedFile{"caCert", caCrtP})
		if err := writeSecret(caKeyP, caKeyPEM); err != nil {
			return res, err
		}
		res.Files = append(res.Files, GeneratedFile{"caKey", caKeyP})
		full := append(pemEncodeCert(leafDER), pemEncodeCert(caCert.Raw)...)
		if err := writePublic(fullP, full); err != nil {
			return res, err
		}
		res.Files = append(res.Files, GeneratedFile{"fullchain", fullP})
		buildReq.RootPath = caCrtP
		cs := Summarize(caCert)
		res.CA = &cs
	}
	br, err := Build(ctx, buildReq)
	if err != nil {
		return res, fmt.Errorf("no se pudo generar el .p12: %w", err)
	}
	res.Files = append(res.Files, GeneratedFile{"p12", p12P})
	res.Leaf = Summarize(leaf)
	res.Verification = br.Verification
	res.Warnings = append(res.Warnings, br.Warnings...)
	if req.WithCA {
		res.Warnings = append(res.Warnings, "Para que el navegador o el sistema confíen en este certificado, instale "+filepath.Base(caCrtP)+" como autoridad raíz de confianza. Es solo para desarrollo: no la use en producción.")
	} else {
		res.Warnings = append(res.Warnings, "Certificado autofirmado: los clientes no confiarán en él salvo que lo importen manualmente. Es solo para pruebas. Si un cliente lo rechaza por ser CA, genere con la opción de CA de desarrollo.")
	}
	complete = true
	return res, nil
}
