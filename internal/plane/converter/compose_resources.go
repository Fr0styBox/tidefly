package converter

import (
	"cmp"
	"fmt"
	"strconv"

	"github.com/docker/go-units"
	"gopkg.in/yaml.v3"

	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

type composeAmounts struct {
	Memory composeBytes `yaml:"memory"`
	CPUs   composeCPUs  `yaml:"cpus"`
}

// composeBytes reads sizes like "512m", where m is 1024 * 1024.
type composeBytes int64

func (b *composeBytes) UnmarshalYAML(n *yaml.Node) error {
	size, err := units.RAMInBytes(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: memory: %w", n.Line, err)
	}
	*b = composeBytes(size)
	return nil
}

// composeCPUs is a number of cores, written as a number or a string.
type composeCPUs float64

func (c *composeCPUs) UnmarshalYAML(n *yaml.Node) error {
	cores, err := strconv.ParseFloat(n.Value, 64)
	if err != nil {
		return fmt.Errorf("line %d: cpus: %w", n.Line, err)
	}
	*c = composeCPUs(cores)
	return nil
}

// composeResources reads the limits of a service; deploy.resources wins over
// the short keys.
func composeResources(s composeService) *manifest.ResourceSpec {
	limits, reserved := s.Deploy.Resources.Limits, s.Deploy.Resources.Reservations
	spec := manifest.ResourceSpec{
		MemoryLimit: byteCount(cmp.Or(limits.Memory, s.MemLimit)),
		CPULimit:    cores(cmp.Or(limits.CPUs, s.CPUs)),
		Memory:      byteCount(cmp.Or(reserved.Memory, s.MemReservation)),
		CPU:         cores(reserved.CPUs),
	}
	if spec == (manifest.ResourceSpec{}) {
		return nil
	}
	return &spec
}

func byteCount(b composeBytes) string {
	if b <= 0 {
		return ""
	}
	return strconv.FormatInt(int64(b), 10)
}

func cores(c composeCPUs) string {
	if c <= 0 {
		return ""
	}
	return strconv.FormatFloat(float64(c), 'g', -1, 64)
}
