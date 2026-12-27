package pages

const envProviderToken = "TRAEFIK_PROVIDER_TOKEN"

// EnsureProviderToken gives Traefik and the plane the token that guards the
// routes. An installation that has one keeps it.
func EnsureProviderToken(envFile string) error {
	if envValue(envFile, envProviderToken) != "" {
		return nil
	}
	token, err := randomHex(32)
	if err != nil {
		return err
	}
	return writeEnvVars(envFile, map[string]string{envProviderToken: token})
}
