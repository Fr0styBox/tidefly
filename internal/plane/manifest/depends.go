package manifest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// The conditions of Compose a service can wait for.
const (
	DependsStarted   = "service_started"
	DependsHealthy   = "service_healthy"
	DependsCompleted = "service_completed_successfully"
)

// ErrDependency starts the error of a service that was held back.
var ErrDependency = errors.New("waiting for a dependency")

// Dependency is a service of the same project that has to be there first.
// It may be written as its name alone.
type Dependency struct {
	Name      string `json:"name" yaml:"name"`
	Condition string `json:"condition,omitempty" yaml:"condition,omitempty"`
	// Optional starts the service also when the dependency cannot be met.
	Optional bool `json:"optional,omitempty" yaml:"optional,omitempty"`
}

var dependencyFields = []string{"name", "condition", "optional"}

// UnmarshalJSON accepts a name or an object.
func (d *Dependency) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &d.Name) == nil {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for key := range fields {
		if !slices.Contains(dependencyFields, key) {
			return fmt.Errorf("dependsOn: unknown field %q", key)
		}
	}
	type plain Dependency
	return json.Unmarshal(data, (*plain)(d))
}

// UnmarshalYAML accepts a name or a mapping.
func (d *Dependency) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&d.Name)
	}
	// The decoder does not check the fields below a custom type.
	for i := 0; n.Kind == yaml.MappingNode && i < len(n.Content); i += 2 {
		if !slices.Contains(dependencyFields, n.Content[i].Value) {
			return fmt.Errorf("line %d: dependsOn: unknown field %q", n.Content[i].Line, n.Content[i].Value)
		}
	}
	type plain Dependency
	return n.Decode((*plain)(d))
}

// Schema describes both ways to write a dependency.
func (Dependency) Schema(huma.Registry) *huma.Schema {
	name := &huma.Schema{Type: huma.TypeString}
	return &huma.Schema{OneOf: []*huma.Schema{name, {
		Type:     huma.TypeObject,
		Required: []string{"name"},
		Properties: map[string]*huma.Schema{
			"name":      name,
			"condition": {Type: huma.TypeString, Enum: []any{DependsStarted, DependsHealthy, DependsCompleted}},
			"optional":  {Type: huma.TypeBoolean},
		},
		AdditionalProperties: false,
	}}}
}

// Order returns the indexes of a stack's manifests so that each comes after the
// ones it depends on.
func Order(manifests []*ServiceManifest) ([]int, error) {
	index := make(map[string]int, len(manifests))
	for i, m := range manifests {
		index[m.Metadata.Name] = i
	}
	order := make([]int, 0, len(manifests))
	const visiting, done = 1, 2
	state := make([]int, len(manifests))
	var visit func(int) error
	visit = func(i int) error {
		switch state[i] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("%w: %q depends on itself", ErrInvalidManifest, manifests[i].Metadata.Name)
		}
		state[i] = visiting
		for _, d := range manifests[i].Spec.DependsOn {
			// A name from outside the stack is checked when the service starts.
			if j, ok := index[d.Name]; ok {
				if err := visit(j); err != nil {
					return err
				}
			}
		}
		state[i] = done
		order = append(order, i)
		return nil
	}
	for i := range manifests {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// Required are the dependencies a service cannot start without.
func Required(deps []Dependency) []Dependency {
	return slices.DeleteFunc(slices.Clone(deps), func(d Dependency) bool { return d.Optional })
}

// CheckDependencies returns nil when the dependencies let a service start.
// wait tells whether the answer may change by itself soon.
func CheckDependencies(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, deps []Dependency,
) (wait bool, err error) {
	for _, d := range deps {
		wait, reason, err := checkDependency(ctx, db, rt, projectID, d)
		if err != nil {
			return false, err
		}
		if reason != "" && (wait || !d.Optional) {
			return wait, fmt.Errorf("%w: %s %s", ErrDependency, d.Name, reason)
		}
	}
	return false, nil
}

// checkDependency returns why d is not met, empty if it is.
func checkDependency(
	ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string, d Dependency,
) (wait bool, reason string, err error) {
	var svc models.Service
	found := db.WithContext(ctx).Limit(1).
		Find(&svc, "name = ? AND project_id = ? AND manifest_service = ?", d.Name, projectID, true)
	if found.Error != nil {
		return false, "", fmt.Errorf("find dependency %q: %w", d.Name, found.Error)
	}
	if found.RowsAffected == 0 {
		return false, "does not exist", nil
	}
	containers, err := rt.ListContainers(ctx, true)
	if err != nil {
		return false, "", fmt.Errorf("list containers: %w", err)
	}
	reason, wait = "has no container", svc.Status != models.ServiceStatusFailed
	for _, c := range containers {
		if c.Labels["tidefly.service"] != svc.Name || c.Status == runtime.StatusCreated {
			continue
		}
		if d.Condition == "" || d.Condition == DependsStarted {
			return false, "", nil
		}
		details, err := rt.GetContainer(ctx, c.ID)
		if err != nil {
			return false, "", fmt.Errorf("inspect dependency %q: %w", d.Name, err)
		}
		if d.Condition == DependsCompleted {
			switch {
			case c.Status != runtime.StatusExited:
				reason, wait = "has not finished", true
			case details.ExitCode != 0:
				reason, wait = fmt.Sprintf("failed with exit code %d", details.ExitCode), false
			default:
				return false, "", nil
			}
			continue
		}
		switch {
		case details.Health == "":
			reason, wait = "has no healthcheck", false
		case c.Status != runtime.StatusRunning:
			reason, wait = "is not running", true
		case details.Health == "healthy":
			return false, "", nil
		case details.Health == "unhealthy":
			reason, wait = "is unhealthy", false
		default:
			reason, wait = "is not healthy yet", true
		}
	}
	return wait, reason, nil
}
