package pin

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed gates.json
var rawGates []byte

// Gate is one doctor gate from docs/gates.json (single source of truth,
// synced by scripts/sync-contracts.sh). Check and FixHint are shell
// fragments evaluated by wizard.sh doctor.
type Gate struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Check   string `json:"check"`
	FixHint string `json:"fix_hint"`
}

type gatesFile struct {
	Gates []Gate `json:"gates"`
}

// Gates returns the parsed doctor gates in file order.
func Gates() ([]Gate, error) {
	var g gatesFile
	if err := json.Unmarshal(rawGates, &g); err != nil {
		return nil, fmt.Errorf("embedded gates.json: %w", err)
	}
	return g.Gates, nil
}
