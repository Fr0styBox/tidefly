package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// lock keeps the jobs that write the manifest of one service apart. The service
// has to be read after it.
func (h *ServiceWorkers) lock(serviceID string) (unlock func()) {
	m, _ := h.locks.LoadOrStore(serviceID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// rollout replaces the containers of a service with what resolved describes,
// by the strategy of the service.
func (h *ServiceWorkers) rollout(ctx context.Context, svc *models.Service, resolved *manifest.ResolvedManifest) error {
	rt, err := h.runtimeOf(ctx, svc)
	if err != nil {
		return err
	}
	// The volume may have been assigned to another project since.
	err = CheckVolumes(ctx, h.db, rt, svc.ProjectID, resolved.Container.Volumes)
	if err == nil {
		err = ClaimVolumes(ctx, h.db, svc.ProjectID, resolved.Container.Volumes)
	}
	if err != nil {
		return err
	}
	if resolved.Build != nil {
		if err := h.rebuild(ctx, rt, svc, resolved.Build); err != nil {
			return err
		}
	}

	network, err := manifest.Network(ctx, h.db, rt, svc.ProjectID)
	if err != nil {
		return err
	}
	if resolved.Scaling.Strategy == "blue-green" {
		return deployBlueGreen(ctx, h, rt, svc, resolved)
	}
	if err := manifest.Free(ctx, h.db, rt, svc, svc.Name); err != nil {
		return err
	}
	spec := manifest.Container(svc, resolved, svc.Name, network, rt.Type() == runtime.RuntimePodman)
	// Fetched first: a bad image leaves the running container alone.
	if err := rt.PullImage(ctx, spec.Image); err != nil {
		return err
	}
	if err := h.removeContainers(ctx, rt, svc); err != nil {
		return err
	}
	if err := rt.CreateContainer(ctx, spec); err != nil {
		return fmt.Errorf("create container: %w", err)
	}
	return manifest.RefreshPorts(ctx, h.db, rt, svc)
}

func (h *ServiceWorkers) rebuild(
	ctx context.Context, rt runtime.Runtime, svc *models.Service, build *manifest.ResolvedBuild,
) error {
	result := &converter.Result{BuildRequired: true, BuildTag: build.Tag}
	if build.IsGit {
		token, err := GitToken(h.db, h.secrets, svc.GitIntegrationID)
		if err != nil {
			return err
		}
		tar, err := converter.BuildGitContext(build.GitURL, build.Branch, token)
		if err != nil {
			return fmt.Errorf("git clone: %w", err)
		}
		result.BuildContext, result.DockerfilePath = tar, build.DockerfilePath
	} else {
		result.InlineDockerfile = build.DockerfileInline
	}
	if err := h.buildImage(ctx, rt, result); err != nil {
		return fmt.Errorf("rebuild image: %w", err)
	}
	return nil
}

// releaseDomain gives up a domain claimed for a change that did not happen.
func (h *ServiceWorkers) releaseDomain(ctx context.Context, serviceID uuid.UUID, keep string) {
	if err := manifest.ReleaseDomains(context.WithoutCancel(ctx), h.db, serviceID, keep); err != nil {
		h.log.Warnw("jobs", "release domains", "service", serviceID, "error", err)
	}
}

// service loads the service of a job. One that was deleted cancels the job.
func (h *ServiceWorkers) service(id string) (models.Service, error) {
	var svc models.Service
	err := h.db.First(&svc, "id = ?", id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return svc, river.JobCancel(fmt.Errorf("service %q is gone: %w", id, err))
	case err != nil:
		return svc, fmt.Errorf("load service %q: %w", id, err)
	}
	return svc, nil
}

// refresh fetches what the registry has under the image name now.
func (h *ServiceWorkers) refresh(ctx context.Context, svc *models.Service, image string) error {
	rt, err := h.runtimeOf(ctx, svc)
	if err != nil {
		return err
	}
	return rt.RefreshImage(ctx, image)
}
