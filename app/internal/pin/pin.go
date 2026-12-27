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

type pinFile struct {
	ValmaVersion string      `json:"valma_version"`
	Model        string      `json:"model"`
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
// model field.
func Model() string {
	p, err := parsePin()
	if err != nil {
		panic(err)
	}
	if p.Model == "" {
		return "zhipu/glm-5.3-flash"
	}
	return p.Model
}
