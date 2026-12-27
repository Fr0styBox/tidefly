package manifest

import (
	"encoding/json"
	"fmt"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
)

// createName returns the name a new service is stored under: the one of its
// manifest, which the deploy would rename it to anyway, else the one asked for.
// A stack is stored under its own name until its services are known.
func createName(input DeployInput) (string, error) {
	name := input.Name
	if input.ManifestJSON != "" {
		var m struct {
			Metadata Metadata `json:"metadata"`
		}
		if err := json.Unmarshal([]byte(input.ManifestJSON), &m); err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalidManifest, err)
		}
		name = m.Metadata.Name
	}
	if name == "" {
		return "", fmt.Errorf("%w: name is required", ErrInvalidManifest)
	}
	if !hosts.ValidName(name) {
		return "", fmt.Errorf("%w: name may only have letters, digits, - and _", ErrInvalidManifest)
	}
	return name, nil
}
