package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/riverqueue/river"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// dependencyWait is how long a deploy waits for dependencies to get ready.
const dependencyWait = 5 * time.Minute

type DeployWorker struct {
	river.WorkerDefaults[DeployArgs]
	h *ServiceWorkers
}

// Timeout leaves room for an image build.
func (w *DeployWorker) Timeout(*river.Job[DeployArgs]) time.Duration { return buildTimeout }

func (w *DeployWorker) Work(ctx context.Context, job *river.Job[DeployArgs]) error {
	p := job.Args
	w.h.log.Info("jobs", fmt.Sprintf("service deploy started: id=%s", p.ServiceID))

	var svc models.Service
	if err := w.h.db.First(&svc, "id = ?", p.ServiceID).Error; err != nil {
		return fmt.Errorf("service %q not found: %w", p.ServiceID, err)
	}

	token, err := GitToken(w.h.db, w.h.secrets, svc.GitIntegrationID)
	if err != nil {
		w.h.markFailed(&svc, err)
		return err
	}

	conv := converter.New()
	result, err := conv.Convert(ctx, converter.ConvertInput{
		ManifestJSON: p.ManifestJSON,
		Image:        p.Image,
		ComposeYAML:  p.ComposeYAML,
		Dockerfile:   p.Dockerfile,
		GitURL:       p.GitURL,
		Name:         p.Name,
		StackName:    p.StackName,
		ProjectID:    p.ProjectID,
		Domain:       p.Domain,
		Port:         p.Port,
		Expose:       p.Expose,
		Branch:       p.Branch,
		GitToken:     token,
		Replicas:     p.Replicas,
		Strategy:     p.Strategy,
	})
	if err != nil {
		w.h.markFailed(&svc, err)
		if errors.Is(err, manifest.ErrInvalidManifest) {
			return river.JobCancel(err)
		}
		return fmt.Errorf("convert: %w", err)
	}
	order, err := manifest.Order(result.Manifests)
	if err != nil {
		w.h.markFailed(&svc, err)
		return river.JobCancel(err)
	}
	services, err := StackServices(ctx, w.h.db, w.h.rt, svc, result.Manifests)
	if err != nil {
		w.h.markFailed(&svc, err)
		return err
	}

	// One failing service does not hold back the others of its stack.
	var failed []error
	// All waiting of one job shares the time, which stays below its timeout.
	deadline := time.Now().Add(dependencyWait)
	for _, i := range order {
		raw := result.Manifests[i]
		// A retry leaves alone what already runs or has run to its end.
		if s := services[i].Status; s != models.ServiceStatusRunning && s != models.ServiceStatusStopped {
			failed = append(failed, w.deploy(ctx, &services[i], raw, result, deadline))
		}
	}
	return errors.Join(failed...)
}

// deploy brings one service of a conversion result up.
func (w *DeployWorker) deploy(
	ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest, result *converter.Result, deadline time.Time,
) error {
	resolved, err := manifest.Resolve(raw)
	if err != nil {
		w.h.markFailed(svc, err)
		return fmt.Errorf("resolve manifest: %w", err)
	}

	if resolved.Name != "" && svc.Name != resolved.Name {
		if err := w.h.claimName(ctx, svc, resolved.Name); err != nil {
			w.h.markFailed(svc, err)
			return river.JobCancel(err)
		}
	}
	public := resolved.Exposed || svc.ProjectID == ""
	if err := manifest.CheckName(ctx, w.h.db, w.h.rt, svc, public); err != nil {
		w.h.markFailed(svc, err)
		return cancelRefusal(err)
	}
	if err := manifest.CheckKeys(ctx, w.h.db, resolved.Link, public); err != nil {
		w.h.markFailed(svc, err)
		return cancelRefusal(err)
	}
	if err := manifest.ClaimDomain(ctx, w.h.db, svc.ID, raw.Spec.Expose.Host()); err != nil {
		w.h.markFailed(svc, err)
		return cancelRefusal(err)
	}
	err = CheckVolumes(ctx, w.h.db, w.h.rt, svc.ProjectID, resolved.Container.Volumes)
	if err == nil {
		err = ClaimVolumes(ctx, w.h.db, svc.ProjectID, resolved.Container.Volumes)
	}
	if err != nil {
		w.h.markFailed(svc, err)
		return cancelRefusal(err)
	}

	// Decide placement before doing any actual work — a worker deploy
	// skips local network/volume/build setup entirely, those are the
	// worker's own responsibility.
	// The services of a stack share a network, so they stay on this node.
	workerID := ""
	// So do services with dependencies, which are looked up here.
	if resolved.Link == nil && len(resolved.DependsOn) == 0 {
		workerID = w.h.selectWorkerForDeploy(ctx, resolved, result.BuildRequired)
	}

	if workerID != "" {
		if err := w.deployToWorker(ctx, svc, raw, resolved, workerID); err != nil {
			w.h.markFailed(svc, err)
			return err
		}
		w.h.log.Info("jobs", fmt.Sprintf("service deploy complete: id=%s name=%s worker=%s", svc.ID, svc.Name, workerID))
		return nil
	}

	primaryNet, err := manifest.Network(ctx, w.h.db, w.h.rt, svc.ProjectID)
	if err != nil {
		w.h.markFailed(svc, err)
		return err
	}

	if result.BuildRequired {
		w.h.log.Info("jobs", fmt.Sprintf("building image %q for service %q", result.BuildTag, svc.Name))
		if err := w.h.buildImage(ctx, result); err != nil {
			w.h.markFailed(svc, err)
			return fmt.Errorf("build image: %w", err)
		}
	}

	for _, v := range resolved.Container.Volumes {
		if err := w.h.rt.CreateVolume(ctx, v.Name); err != nil {
			w.h.markFailed(svc, err)
			return fmt.Errorf("create volume %q: %w", v.Name, err)
		}
	}

	if err := w.awaitDependencies(ctx, svc.ProjectID, resolved.DependsOn, deadline); err != nil {
		// Saved as far as the reconciler needs it to start the service later.
		rawJSON, _ := json.Marshal(raw)
		w.h.db.Model(&models.Service{}).Where("id = ?", svc.ID).Updates(map[string]any{
			"name": svc.Name, colManifest: string(rawJSON), colPublicURL: raw.Spec.Expose.URL(),
		})
		w.h.markFailed(svc, err)
		if errors.Is(err, manifest.ErrDependency) {
			return nil // the reconciler takes over
		}
		return err
	}

	isPodman := w.h.rt.Type() == runtime.RuntimePodman
	spec := manifest.Container(svc, resolved, svc.Name, primaryNet, isPodman)

	if err := w.h.rt.CreateContainer(ctx, spec); err != nil {
		w.h.markFailed(svc, err)
		return cancelRefusal(fmt.Errorf("create container: %w", err))
	}

	// Traefik picks up the route automatically via HTTP Provider — no explicit registration needed.
	publicURL := raw.Spec.Expose.URL()

	rawJSON, _ := json.Marshal(raw)
	w.h.db.Model(&models.Service{}).Where("id = ?", svc.ID).Updates(map[string]any{
		"name":       svc.Name,
		"status":     models.ServiceStatusRunning,
		colManifest:  string(rawJSON),
		colPublicURL: publicURL,
		colLastError: "",
	})

	w.h.finishDeploy(ctx, svc, publicURL, svc.ID.String())
	w.h.log.Info("jobs", fmt.Sprintf("service deploy complete: id=%s name=%s", svc.ID, svc.Name))
	return nil
}

// deployToWorker handles the initial placement path for a service the
// scheduler picked a worker for. Mirrors the local path's end state
// (status=running, manifest_json persisted, public_url set) but the
// container itself is created by the agent, not the local runtime.
func (w *DeployWorker) deployToWorker(
	ctx context.Context, svc *models.Service, raw *manifest.ServiceManifest,
	resolved *manifest.ResolvedManifest, workerID string,
) error {
	res, err := w.h.agentClient.Deploy(ctx, workerID, manifest.ToCmdDeploy(svc, resolved, 0))
	if err != nil {
		return fmt.Errorf("worker deploy: %w", err)
	}

	publicURL := raw.Spec.Expose.URL()

	rawJSON, _ := json.Marshal(raw)
	updates := map[string]any{
		"name":       svc.Name,
		"status":     models.ServiceStatusRunning,
		colManifest:  string(rawJSON),
		colPublicURL: publicURL,
		colLastError: "",
		"worker_id":  workerID,
	}
	if res.AssignedPort > 0 {
		updates["assigned_port"] = res.AssignedPort
	}
	w.h.db.Model(&models.Service{}).Where("id = ?", svc.ID).Updates(updates)

	w.h.finishDeploy(ctx, svc, publicURL, svc.ID.String())
	return nil
}

// awaitDependencies waits until the dependencies let a service start.
func (w *DeployWorker) awaitDependencies(
	ctx context.Context, projectID string, deps []manifest.Dependency, deadline time.Time,
) error {
	for {
		wait, err := manifest.CheckDependencies(ctx, w.h.db, w.h.rt, projectID, deps)
		if err == nil || !wait {
			return err
		}
		if time.Now().After(deadline) {
			_, err = manifest.CheckDependencies(ctx, w.h.db, w.h.rt, projectID, manifest.Required(deps))
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
