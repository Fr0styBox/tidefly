package traefik_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/infra/traefik"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/config"
)

func TestDeployedServicesKeepTheirRoute(t *testing.T) {
	db := open(t)
	const url = "https://web.example.com"
	for name, c := range map[string]struct {
		status      models.ServiceStatus
		url, worker string
		routed      bool
	}{
		"running":             {status: models.ServiceStatusRunning, routed: true},
		"redeploying":         {status: models.ServiceStatusDeploying, url: url, routed: true},
		"redeploy failed":     {status: models.ServiceStatusFailed, url: url, routed: true},
		"first deploy":        {status: models.ServiceStatusDeploying},
		"first deploy failed": {status: models.ServiceStatusFailed},
		"stopped":             {status: models.ServiceStatusStopped, url: url},
		"failed on a worker":  {status: models.ServiceStatusFailed, url: url, worker: uuid.NewString()},
	} {
		svc := &models.Service{
			ID: uuid.New(), Name: "r" + uuid.NewString(), ManifestService: true,
			Status: c.status, PublicURL: c.url, WorkerID: c.worker,
			ManifestJSON: `{"spec":{"expose":{"domain":"web.example.com","port":80}}}`,
		}
		if err := db.Create(svc).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(svc) })
		cfg, err := traefik.NewProvider(db, config.TraefikConfig{}, false).Generate(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if _, routed := cfg.HTTP.Routers[svc.Name]; routed != c.routed {
			t.Errorf("%s: routed = %v", name, routed)
		}
	}
}
