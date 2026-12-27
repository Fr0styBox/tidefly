package converter

import (
	"maps"
	"slices"
	"strings"
)

var webPorts = []composePort{80, 443, 8080, 3000}

// webService picks the service a stack's domain points at: one with a usual web
// port, else the first that publishes a port.
func webService(services map[string]composeService) string {
	names := slices.Sorted(maps.Keys(services))
	for _, port := range webPorts {
		for _, name := range names {
			if slices.Contains(services[name].Ports, port) {
				return name
			}
		}
	}
	for _, name := range names {
		if firstContainerPort(services[name].Ports) > 0 {
			return name
		}
	}
	return ""
}

// stackNetwork is the network the services of one stack find each other on.
func stackNetwork(projectID, stack string) string {
	return "tidefly_stack_" + projectID[:min(8, len(projectID))] + "_" + stack
}

// restartPolicy maps a Compose restart value to the manifest's.
func restartPolicy(compose string) string {
	switch policy, _, _ := strings.Cut(compose, ":"); policy {
	case "no":
		return "never"
	case "on-failure":
		return "on-failure"
	default:
		return "always"
	}
}
