package main

// UpdateInfo describe el resultado de consultar si hay una versión nueva.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"` // sin "v"
	Available      bool   `json:"available"`     // latest > current
	ReleaseName    string `json:"releaseName"`
	ReleaseNotes   string `json:"releaseNotes"` // body de la release (markdown, puede ser largo)
	ReleaseURL     string `json:"releaseUrl"`   // html_url
	PublishedAt    string `json:"publishedAt"`  // RFC3339
	AssetName      string `json:"assetName"`
	AssetSize      int64  `json:"assetSize"`
	CanInstall     bool   `json:"canInstall"`  // false si versión "dev", sin asset para este SO, etc.
	InstallNote    string `json:"installNote"` // por qué no se puede instalar, o aviso
	Checked        bool   `json:"checked"`     // true si de verdad se consultó GitHub
}

// UpdateSettings son los ajustes del actualizador.
type UpdateSettings struct {
	CheckOnStartup bool `json:"checkOnStartup"`
}
