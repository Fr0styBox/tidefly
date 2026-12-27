package pages

import (
	"bufio"
	"os"
	"strings"
)

const (
	svcCrowdSec = "crowdsec"
	// Older installers wrote CROWDSEC_ENABLED for a CrowdSec on the host, which
	// Traefik cannot reach. The new name keeps the bouncer off for them.
	envCrowdSec     = "CROWDSEC_BOUNCER"
	envCrowdSecKey  = "CROWDSEC_API_KEY"
	envComposeProfs = "COMPOSE_PROFILES"
)

// EnableCrowdSec turns on the CrowdSec service of the compose file. An existing
// key stays: CrowdSec does not replace a bouncer it already knows.
func EnableCrowdSec(envFile string) error {
	key := envValue(envFile, envCrowdSecKey)
	if key == "" {
		var err error
		if key, err = randomHex(32); err != nil {
			return err
		}
	}
	return writeEnvVars(envFile, map[string]string{
		envCrowdSec:     "true",
		envCrowdSecKey:  key,
		envComposeProfs: svcCrowdSec,
	})
}

func envValue(path, name string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()

	for s := bufio.NewScanner(f); s.Scan(); {
		if value, ok := strings.CutPrefix(s.Text(), name+"="); ok {
			return value
		}
	}
	return ""
}
