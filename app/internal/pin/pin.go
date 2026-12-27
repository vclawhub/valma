// Package pin exposes the release-pinned version contract for the Valma app.
// pin.json is a generated copy of the single source at the repo root
// (../pin.json); refresh it with scripts/sync-contracts.sh — go:embed cannot
// reference parent directories.
package pin

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed pin.json
var rawPin []byte

type component struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type almaInstall struct {
	DmgURL string `json:"dmg_url"`
	SHA256 string `json:"sha256"`
}

type magpieInstall struct {
	InstallerURL string `json:"installer_url"`
}

type gatewayInstall struct {
	Base string `json:"base"`
	Web  string `json:"web"`
}

type install struct {
	Alma    almaInstall    `json:"alma"`
	Magpie  magpieInstall  `json:"magpie"`
	Gateway gatewayInstall `json:"gateway"`
	AlmaAPI string         `json:"alma_api"`
	Model   string         `json:"model"`
}

type pinFile struct {
	ValmaVersion string      `json:"valma_version"`
	Model        string      `json:"model"`
	Install      install     `json:"install"`
	Components   []component `json:"components"`
}

func parsePin() (pinFile, error) {
	var p pinFile
	if err := json.Unmarshal(rawPin, &p); err != nil {
		return pinFile{}, fmt.Errorf("embedded pin.json: %w", err)
	}
	return p, nil
}

func componentVersion(p pinFile, name string) string {
	for _, c := range p.Components {
		if c.Name == name {
			return c.Version
		}
	}
	return ""
}

// ValmaVersion returns the pinned Valma version, falling back to "0.1.0"
// while the source pin.json does not yet carry a valma_version field.
func ValmaVersion() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	if p.ValmaVersion == "" {
		return "0.1.0"
	}
	return p.ValmaVersion
}

// AlmaVersion returns the pinned upstream Alma build version.
func AlmaVersion() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return componentVersion(p, "alma")
}

// MagpieVersion returns the pinned magpie (magpied gateway) version.
func MagpieVersion() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return componentVersion(p, "magpie")
}

// Model returns the default wired model id, defaulting to
// "zhipu/glm-5.3-flash" while the source pin.json does not yet carry a
// model field. It now prefers the install.model row of the merged schema.
func Model() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	if p.Install.Model != "" {
		return p.Install.Model
	}
	if p.Model == "" {
		return "zhipu/glm-5.3-flash"
	}
	return p.Model
}

// DmgURL returns the pinned Alma DMG download URL (install.alma.dmg_url).
func DmgURL() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return p.Install.Alma.DmgURL
}

// DmgSHA256 returns the pinned Alma DMG sha256 (install.alma.sha256).
func DmgSHA256() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return p.Install.Alma.SHA256
}

// GatewayBase returns the pinned magpied gateway base URL
// (install.gateway.base).
func GatewayBase() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return p.Install.Gateway.Base
}

// GatewayWeb returns the pinned magpie web UI base URL (install.gateway.web).
func GatewayWeb() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return p.Install.Gateway.Web
}

// AlmaAPI returns the pinned Alma local API endpoint (install.alma_api).
func AlmaAPI() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return p.Install.AlmaAPI
}

// InstallerURL returns the pinned magpie install.sh URL
// (install.magpie.installer_url).
func InstallerURL() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	return p.Install.Magpie.InstallerURL
}
