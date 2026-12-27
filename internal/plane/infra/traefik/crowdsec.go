package traefik

const (
	crowdSecMiddleware = "tidefly-crowdsec"
	crowdSecPlugin     = "crowdsec-bouncer-traefik-plugin"
	crowdSecHost       = "tidefly_crowdsec:8080"
)

func (p *Provider) crowdSec() bool {
	return p.cfg.CrowdSecEnabled && p.cfg.CrowdSecAPIKey != ""
}

func (p *Provider) addCrowdSec(cfg *TraefikConfig) {
	if !p.crowdSec() {
		return
	}
	cfg.HTTP.Middlewares[crowdSecMiddleware] = Middleware{Plugin: map[string]any{
		crowdSecPlugin: map[string]any{
			"enabled":          true,
			"crowdsecMode":     "stream",
			"crowdsecLapiHost": crowdSecHost,
			"crowdsecLapiKey":  p.cfg.CrowdSecAPIKey,
			// An outage of CrowdSec must not take every site down.
			"updateMaxFailure": -1,
		},
	}}
}

// chain is the middleware list of a route: banned clients are turned away first.
func (p *Provider) chain(middlewares ...string) []string {
	if p.crowdSec() {
		return append([]string{crowdSecMiddleware}, middlewares...)
	}
	return middlewares
}
