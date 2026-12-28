package converter

import (
	"fmt"
	"maps"
	"slices"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

// parseComposeDependsOn reads the list or map form and names the services as
// their manifests do.
func parseComposeDependsOn(raw any, services map[string]composeService, stack string) ([]manifest.Dependency, error) {
	wanted := map[string]manifest.Dependency{}
	switch v := raw.(type) {
	case []any:
		for _, item := range v {
			if name, ok := item.(string); ok {
				wanted[name] = manifest.Dependency{}
			}
		}
	case map[string]any:
		for name, value := range v {
			options, _ := value.(map[string]any)
			condition, _ := options["condition"].(string)
			required, set := options["required"].(bool)
			wanted[name] = manifest.Dependency{Condition: condition, Optional: set && !required}
		}
	}
	var result []manifest.Dependency
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		if _, ok := services[name]; !ok {
			return nil, fmt.Errorf("depends_on: no service %q", name)
		}
		d := wanted[name]
		d.Name = dnsName(stack + "-" + name)
		result = append(result, d)
	}
	return result, nil
}

// runOnce keeps a service that others wait to finish from being restarted,
// unless the file says how to restart it.
func runOnce(manifests []*manifest.ServiceManifest, services map[string]composeService, stack string) {
	finishes := map[string]bool{}
	for _, m := range manifests {
		for _, d := range m.Spec.DependsOn {
			finishes[d.Name] = finishes[d.Name] || d.Condition == manifest.DependsCompleted
		}
	}
	for name, service := range services {
		if service.Restart != "" || !finishes[dnsName(stack+"-"+name)] {
			continue
		}
		for _, m := range manifests {
			if m.Metadata.Name == dnsName(stack+"-"+name) {
				m.Spec.Scaling.Restart = "never"
			}
		}
	}
}
