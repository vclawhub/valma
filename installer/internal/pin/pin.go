// Package pin carries the release-pinned manifest: the exact Alma build and
// magpie version this installer reproduces, plus the gateway/API endpoints.
// The manifest is embedded at build time — a tagged binary is immutable.
package pin

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed pin.json
var raw []byte

type Alma struct {
	Version             string `json:"version"`
	DmgURL              string `json:"dmg_url"`
	DmgURLFallback      string `json:"dmg_url_fallback_prefix"`
	SHA256              string `json:"sha256"`
	Size                int64  `json:"size"`
	AppName             string `json:"app_name"`
	BundleID            string `json:"bundle_id"`
}

type Magpie struct {
	Version      string `json:"version"`
	InstallerURL string `json:"installer_url"`
	Model        string `json:"model"`
}

type Gateway struct {
	Base   string `json:"base"`
	Models string `json:"models"`
	Web    string `json:"web"`
}

type Manifest struct {
	ValmaVersion string  `json:"valma_version"`
	Alma         Alma    `json:"alma"`
	Magpie       Magpie  `json:"magpie"`
	Gateway      Gateway `json:"gateway"`
	AlmaAPI      string  `json:"alma_api"`
}

// V parses the embedded manifest. It fails only on a corrupted build.
func V() (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("embedded pin.json: %w", err)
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
