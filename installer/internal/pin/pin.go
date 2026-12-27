// Package pin carries the release-pinned manifest: the exact Alma build and
// magpie version this installer reproduces, plus the gateway/API endpoints.
// The manifest is embedded at build time — a tagged binary is immutable.
// pin.json is a generated copy of the single source at the repo root
// (../../pin.json); refresh it with scripts/sync-contracts.sh. The root file
// carries both the recipe schema (components[], guardrails, status) and the
// install rows under "install"; V() tolerates either shape, so older tags
// that embedded only the installer schema still parse (zero values).
package pin

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed pin.json
var raw []byte

type almaInstall struct {
	Version        string `json:"version"`
	DmgURL         string `json:"dmg_url"`
	DmgURLFallback string `json:"dmg_url_fallback_prefix"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	AppName        string `json:"app_name"`
	BundleID       string `json:"bundle_id"`
}

type magpieInstall struct {
	InstallerURL   string `json:"installer_url"`
	InstallerURLFB string `json:"installer_url_fallback"`
	Model          string `json:"model"`
}

type gatewayInstall struct {
	Base   string `json:"base"`
	Models string `json:"models"`
	Web    string `json:"web"`
}

type install struct {
	Alma    almaInstall    `json:"alma"`
	Magpie  magpieInstall  `json:"magpie"`
	Gateway gatewayInstall `json:"gateway"`
	AlmaAPI string         `json:"alma_api"`
	Model   string         `json:"model"`
}

type component struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type Manifest struct {
	ValmaVersion string  `json:"valma_version"`
	Alma         Alma    `json:"-"`
	Magpie       Magpie  `json:"-"`
	Gateway      Gateway `json:"-"`
	AlmaAPI      string  `json:"-"`
}

type Alma struct {
	Version        string `json:"version"`
	DmgURL         string `json:"dmg_url"`
	DmgURLFallback string `json:"dmg_url_fallback_prefix"`
	SHA256         string `json:"sha256"`
	Size           int64  `json:"size"`
	AppName        string `json:"app_name"`
	BundleID       string `json:"bundle_id"`
}

type Magpie struct {
	Version        string `json:"version"`
	InstallerURL   string `json:"installer_url"`
	InstallerURLFB string `json:"installer_url_fallback"`
	Model          string `json:"model"`
}

type Gateway struct {
	Base   string `json:"base"`
	Models string `json:"models"`
	Web    string `json:"web"`
}

// V parses the embedded manifest. It fails only on a corrupted build.
func V() (Manifest, error) {
	var f struct {
		ValmaVersion string      `json:"valma_version"`
		Install      install     `json:"install"`
		Components   []component `json:"components"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return Manifest{}, fmt.Errorf("embedded pin.json: %w", err)
	}
	m := Manifest{
		ValmaVersion: f.ValmaVersion,
		Alma: Alma{
			DmgURL:         f.Install.Alma.DmgURL,
			DmgURLFallback: f.Install.Alma.DmgURLFallback,
			SHA256:         f.Install.Alma.SHA256,
			Size:           f.Install.Alma.Size,
			AppName:        f.Install.Alma.AppName,
			BundleID:       f.Install.Alma.BundleID,
		},
		Magpie: Magpie{
			InstallerURL:   f.Install.Magpie.InstallerURL,
			InstallerURLFB: f.Install.Magpie.InstallerURLFB,
			Model:          f.Install.Model,
		},
		Gateway: Gateway(f.Install.Gateway),
		AlmaAPI: f.Install.AlmaAPI,
	}
	for _, c := range f.Components {
		switch c.Name {
		case "alma":
			if m.Alma.Version == "" {
				m.Alma.Version = c.Version
			}
		case "magpie":
			m.Magpie.Version = c.Version
		}
	}
	return m, nil
}

// MustV is for the thin CLI shell: a broken embedded manifest is a build bug,
// so panicking is correct there. Library callers should use V().
func MustV() Manifest {
	m, err := V()
	if err != nil {
		panic(err)
	}
	return m
}
