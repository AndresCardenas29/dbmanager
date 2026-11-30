package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	// DefaultBaseURL es la API pública de GitHub.
	DefaultBaseURL = "https://api.github.com"
	// Repo es el repositorio que publica las releases.
	Repo = "AndresCardenas29/dbmanager"
	// SumsAssetName es el asset con los hashes SHA-256 (formato sha256sum).
	SumsAssetName = "SHA256SUMS.txt"

	userAgent = "andres-tools-updater"
)

// Asset es un archivo adjunto de una release.
type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Release es la parte de la respuesta de GitHub que se usa.
type Release struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	Body        string  `json:"body"`
	HTMLURL     string  `json:"html_url"`
	PublishedAt string  `json:"published_at"`
	Draft       bool    `json:"draft"`
	Prerelease  bool    `json:"prerelease"`
	Assets      []Asset `json:"assets"`
}

// Version devuelve la versión de la release sin "v".
func (r Release) Version() string { return NormalizeVersion(r.TagName) }

// FindAsset busca un asset por nombre exacto.
func (r Release) FindAsset(name string) (Asset, bool) {
	for _, a := range r.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// Client habla con GitHub. BaseURL es inyectable para pruebas.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// NewClient crea un cliente contra la API real de GitHub.
func NewClient() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) httpc() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Latest consulta la última release publicada.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	var rel Release
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return rel, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.httpc().Do(req)
	if err != nil {
		return rel, fmt.Errorf("no se pudo consultar GitHub: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return rel, errors.New("GitHub limitó las consultas; inténtalo más tarde")
	case resp.StatusCode == http.StatusNotFound:
		return rel, errors.New("todavía no hay ninguna versión publicada")
	case resp.StatusCode != http.StatusOK:
		return rel, fmt.Errorf("GitHub respondió con el estado %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return rel, fmt.Errorf("respuesta de GitHub no válida: %w", err)
	}
	if rel.TagName == "" {
		return rel, errors.New("la release no tiene etiqueta de versión")
	}
	return rel, nil
}

// ParseSums lee un SHA256SUMS.txt (`<hex>  <nombre>` o `<hex> *<nombre>`).
func ParseSums(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		name := strings.TrimPrefix(strings.TrimSpace(line[len(fields[0]):]), "*")
		out[name] = sum
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("el archivo de sumas SHA-256 está vacío o no es válido")
	}
	return out, nil
}

// FetchSums descarga y parsea el asset SHA256SUMS.txt de la release.
func (c *Client) FetchSums(ctx context.Context, rel Release) (map[string]string, error) {
	a, ok := rel.FindAsset(SumsAssetName)
	if !ok {
		return nil, errors.New("la release no incluye " + SumsAssetName + "; no se puede verificar la descarga")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.BrowserDownloadURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.httpc().Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo descargar %s: %w", SumsAssetName, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("no se pudo descargar %s (estado %d)", SumsAssetName, resp.StatusCode)
	}
	return ParseSums(io.LimitReader(resp.Body, 1<<20))
}

// Download descarga url a dest y devuelve su SHA-256 (hex). progress recibe (bytes leídos, total; total puede ser 0).
func (c *Client) Download(ctx context.Context, url, dest string, progress func(done, total int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	// Sin timeout global: la descarga puede ser grande; la cancela el contexto.
	hc := *c.httpc()
	hc.Timeout = 0
	resp, err := hc.Do(req)
	if err != nil {
		return "", fmt.Errorf("no se pudo descargar la actualización: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("la descarga falló (estado %d)", resp.StatusCode)
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	pr := &progressReader{r: resp.Body, total: resp.ContentLength, cb: progress}
	_, err = io.Copy(io.MultiWriter(f, h), pr)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dest)
		return "", fmt.Errorf("la descarga se interrumpió: %w", err)
	}
	if pr.total > 0 && pr.done != pr.total {
		os.Remove(dest)
		return "", errors.New("la descarga quedó incompleta")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type progressReader struct {
	r           io.Reader
	done, total int64
	cb          func(done, total int64)
	last        time.Time
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.cb != nil && (time.Since(p.last) > 100*time.Millisecond || err == io.EOF) {
		p.last = time.Now()
		p.cb(p.done, p.total)
	}
	return n, err
}

// SHA256File calcula el SHA-256 (hex) de un archivo.
func SHA256File(path string) (string, error) {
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
