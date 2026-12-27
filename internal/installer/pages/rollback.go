package pages

import (
	"context"
	"os"
	"os/exec"
)

// RollbackArgs takes a failed run down again. Volumes hold the database and the
// certificates, so they go only if this run is the one that made them.
func RollbackArgs(cf, envFile string, keepData bool) []string {
	args := []string{cmdCompose, "-f", cf, flagEnvFile, envFile, "--profile", svcCrowdSec, "down", "--remove-orphans"}
	if !keepData {
		args = append(args, "--volumes")
	}
	return args
}

// hasData reports whether an installation was there before this run.
func hasData(cfg SetupConfig, envFile string) bool {
	if _, err := os.Stat(envFile); err == nil {
		return true
	}
	volume := "tidefly_postgres_data"
	if cfg.Environment == EnvDevelopmentLocal {
		volume += "_dev"
	}
	rt := cfg.Runtime
	if rt == "" {
		rt = "docker"
	}
	return exec.CommandContext(context.Background(), rt, "volume", "inspect", volume).Run() == nil
}
