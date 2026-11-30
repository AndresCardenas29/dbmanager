package main

import (
	"context"
	"time"

	"dbmanager/internal/certs"
	"dbmanager/internal/store"
)

// GenerateDevCertificate crea un certificado de pruebas (autofirmado o firmado por una CA de desarrollo)
// con llave, certificado y .p12 en la carpeta indicada. Guarda una entrada en el historial.
func (a *App) GenerateDevCertificate(req DevCertRequest) (DevCertResult, error) {
	st, err := a.db()
	if err != nil {
		return DevCertResult{}, err
	}
	ctx, cancel := context.WithTimeout(a.baseCtx(), 2*time.Minute)
	defer cancel()
	res, err := certs.GenerateDev(ctx, certs.DevCertRequest{CommonName: req.CommonName, SANs: req.SANs, Organization: req.Organization,
		ValidDays: req.ValidDays, KeyType: req.KeyType, WithCA: req.WithCA, OutputDir: req.OutputDir, BaseName: req.BaseName,
		Alias: req.Alias, Password: req.Password, Overwrite: req.Overwrite})
	if err != nil {
		a.logOp(0, "gen-dev-cert", req.OutputDir, err)
		return DevCertResult{}, err
	}
	out := DevCertResult{Files: make([]GeneratedFile, 0, len(res.Files)), Verification: toVerification(res.Verification), Warnings: res.Warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	p12 := ""
	for _, f := range res.Files {
		out.Files = append(out.Files, GeneratedFile{Kind: f.Kind, Path: f.Path})
		if f.Kind == "p12" {
			p12 = f.Path
		}
	}
	out.Certificate = summaries([]certs.Summary{res.Leaf})[0]
	if res.CA != nil {
		ca := summaries([]certs.Summary{*res.CA})[0]
		out.CA = &ca
	}
	alias := req.Alias
	if alias == "" {
		alias = res.Verification.Alias
	}
	st.AddCertHistory(store.CertHistory{Alias: alias, CommonName: res.Leaf.CommonName, NotAfter: fmtTime(res.Leaf.NotAfter), OutputPath: p12,
		ChainLength: res.Verification.ChainLength, Verified: res.Verification.OK}) // nunca se guardan contraseñas
	a.logOp(0, "gen-dev-cert", p12, nil)
	return out, nil
}
