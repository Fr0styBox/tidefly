package agent

import (
	"github.com/docker/docker/api/types/mount"

	agentpb "github.com/codifystudios/tidefly/internal/proto"
)

func volumeMounts(volumes []*agentpb.VolumeMount) []mount.Mount {
	mounts := make([]mount.Mount, 0, len(volumes))
	for _, v := range volumes {
		mounts = append(mounts, mount.Mount{
			Type:     mount.TypeVolume,
			Source:   v.Source,
			Target:   v.Target,
			ReadOnly: v.ReadOnly,
		})
	}
	return mounts
}
