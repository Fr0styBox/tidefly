package manifest

import "github.com/codifystudios/tidefly/internal/plane/infra/runtime"

// ── Service Manifest ──────────────────────────────────────────────────────────

// ServiceManifest is the top-level Tidefly service definition.
type ServiceManifest struct {
	APIVersion string      `json:"apiVersion" yaml:"apiVersion" enum:"tidefly/v1"`
	Kind       string      `json:"kind" yaml:"kind" enum:"service"`
	Metadata   Metadata    `json:"metadata" yaml:"metadata"`
	Spec       ServiceSpec `json:"spec" yaml:"spec"`
}

// ── Stack Manifest ────────────────────────────────────────────────────────────

type StackManifest struct {
	APIVersion string    `json:"apiVersion" yaml:"apiVersion" enum:"tidefly/v1"`
	Kind       string    `json:"kind" yaml:"kind" enum:"stack"`
	Metadata   Metadata  `json:"metadata" yaml:"metadata"`
	Spec       StackSpec `json:"spec" yaml:"spec"`
}

type StackSpec struct {
	Compose string `json:"compose" yaml:"compose"`
	Domain  string `json:"domain,omitempty" yaml:"domain,omitempty"`
	Expose  bool   `json:"expose,omitempty" yaml:"expose,omitempty"`
}

type Metadata struct {
	Name      string            `json:"name" yaml:"name"`
	Namespace string            `json:"namespace,omitempty" yaml:"namespace,omitempty" doc:"Not in effect yet."`
	Labels    map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
}

type ServiceSpec struct {
	Container   ContainerSpec    `json:"container" yaml:"container"`
	Expose      *ExposeSpec      `json:"expose,omitempty" yaml:"expose,omitempty"`
	Health      *HealthSpec      `json:"health,omitempty" yaml:"health,omitempty"`
	Scaling     *ScalingSpec     `json:"scaling,omitempty" yaml:"scaling,omitempty"`
	DependsOn   []string         `json:"dependsOn,omitempty" yaml:"dependsOn,omitempty"`
	Alerts      *AlertSpec       `json:"alerts,omitempty" yaml:"alerts,omitempty" doc:"Not in effect yet."`
	Maintenance *MaintenanceSpec `json:"maintenance,omitempty" yaml:"maintenance,omitempty" doc:"Not in effect yet."`
	// Link is set by the Compose import; user manifests cannot set it.
	Link *runtime.NetworkLink `json:"link,omitempty" yaml:"-" hidden:"true"`
}

type ContainerSpec struct {
	Image     string        `json:"image,omitempty" yaml:"image,omitempty"`
	Command   []string      `json:"command,omitempty" yaml:"command,omitempty"`
	Build     *BuildSpec    `json:"build,omitempty" yaml:"build,omitempty"`
	Env       []EnvVar      `json:"env,omitempty" yaml:"env,omitempty"`
	Volumes   []VolumeSpec  `json:"volumes,omitempty" yaml:"volumes,omitempty"`
	Resources *ResourceSpec `json:"resources,omitempty" yaml:"resources,omitempty" doc:"Applied to services on workers only."`
}

type BuildSpec struct {
	Context          string            `json:"context,omitempty" yaml:"context,omitempty"`
	Dockerfile       string            `json:"dockerfile,omitempty" yaml:"dockerfile,omitempty"`
	DockerfileInline string            `json:"dockerfileInline,omitempty" yaml:"dockerfileInline,omitempty"`
	Target           string            `json:"target,omitempty" yaml:"target,omitempty" doc:"Not in effect yet."`
	BuildArgs        map[string]string `json:"args,omitempty" yaml:"args,omitempty" doc:"Not in effect yet."`
}

func (b *BuildSpec) IsGitContext() bool {
	return len(b.Context) > 6 && b.Context[:6] == "git://"
}

func (b *BuildSpec) GitURL() (url, branch string) {
	raw := b.Context[6:]
	parts := splitLast(raw, "#")
	return "https://" + parts[0], parts[1]
}

func splitLast(s, sep string) [2]string {
	idx := len(s)
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == sep[0] {
			idx = i
			break
		}
	}
	if idx == len(s) {
		return [2]string{s, "main"}
	}
	return [2]string{s[:idx], s[idx+1:]}
}

type EnvVar struct {
	Name   string `json:"name" yaml:"name"`
	Value  string `json:"value,omitempty" yaml:"value,omitempty"`
	Secret string `json:"secret,omitempty" yaml:"secret,omitempty" doc:"Not in effect yet."`
}

type VolumeSpec struct {
	Name      string `json:"name" yaml:"name"`
	MountPath string `json:"mountPath" yaml:"mountPath"`
	ReadOnly  bool   `json:"readOnly,omitempty" yaml:"readOnly,omitempty"`
}

type ResourceSpec struct {
	Memory      string `json:"memory,omitempty" yaml:"memory,omitempty"`
	CPU         string `json:"cpu,omitempty" yaml:"cpu,omitempty"`
	MemoryLimit string `json:"memoryLimit,omitempty" yaml:"memoryLimit,omitempty"`
	CPULimit    string `json:"cpuLimit,omitempty" yaml:"cpuLimit,omitempty"`
}

type ExposeSpec struct {
	Port   int    `json:"port,omitempty" yaml:"port,omitempty"`
	Domain string `json:"domain,omitempty" yaml:"domain,omitempty"`
	TLS    bool   `json:"tls,omitempty" yaml:"tls,omitempty"`
	WWW    bool   `json:"www,omitempty" yaml:"www,omitempty"`
}

// HealthSpec defines how a service's health is checked.
// Without Test, HTTP or TCP the healthcheck of the image applies, if it has one.
type HealthSpec struct {
	// Test is a raw Docker-style healthcheck command, e.g. ["CMD", "wget", "-qO-", "http://localhost/"].
	// When set, HTTP and TCP are ignored.
	Test []string `json:"test,omitempty" yaml:"test,omitempty"`

	// HTTP is the path to check via HTTP GET, e.g. "/health".
	HTTP string `json:"http,omitempty" yaml:"http,omitempty"`

	// TCP performs a TCP connection check on the exposed port.
	TCP bool `json:"tcp,omitempty" yaml:"tcp,omitempty"`

	// FromImage keeps the healthcheck of the image instead of adding one.
	FromImage bool `json:"fromImage,omitempty" yaml:"fromImage,omitempty"`

	Interval     string `json:"interval,omitempty" yaml:"interval,omitempty"`
	Timeout      string `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	Retries      int    `json:"retries,omitempty" yaml:"retries,omitempty"`
	StartupGrace string `json:"startupGrace,omitempty" yaml:"startupGrace,omitempty"`

	// StartPeriod is an alias for StartupGrace for Docker Compose compatibility.
	StartPeriod string `json:"startPeriod,omitempty" yaml:"startPeriod,omitempty"`
}

type ScalingSpec struct {
	Replicas     int              `json:"replicas,omitempty" yaml:"replicas,omitempty"`
	Restart      string           `json:"restart,omitempty" yaml:"restart,omitempty"`
	RestartDelay string           `json:"restartDelay,omitempty" yaml:"restartDelay,omitempty" doc:"Not in effect yet."`
	MaxRestarts  int              `json:"maxRestarts,omitempty" yaml:"maxRestarts,omitempty" doc:"Not in effect yet."`
	Strategy     string           `json:"strategy,omitempty" yaml:"strategy,omitempty"`
	Autoscaling  *AutoscalingSpec `json:"autoscaling,omitempty" yaml:"autoscaling,omitempty"`
}

type AutoscalingSpec struct {
	Enabled bool   `json:"enabled" yaml:"enabled"`
	Metric  string `json:"metric,omitempty" yaml:"metric,omitempty"`
	Target  int    `json:"target,omitempty" yaml:"target,omitempty"`
	Min     int    `json:"min,omitempty" yaml:"min,omitempty"`
	Max     int    `json:"max,omitempty" yaml:"max,omitempty"`
}

type AlertSpec struct {
	OnCrash  bool   `json:"onCrash,omitempty" yaml:"onCrash,omitempty"`
	OnDeploy bool   `json:"onDeploy,omitempty" yaml:"onDeploy,omitempty"`
	Webhook  string `json:"webhook,omitempty" yaml:"webhook,omitempty"`
}

type MaintenanceSpec struct {
	RestartCron string `json:"restartCron,omitempty" yaml:"restartCron,omitempty"`
}
