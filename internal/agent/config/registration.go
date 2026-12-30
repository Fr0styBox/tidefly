package config

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// A container keeps the environment it was created with, so a token that was
// used comes back with every restart.

func (c *Config) registrationFile() string {
	return filepath.Join(c.CertDir(), "registration")
}

func (c *Config) tokenHash() string {
	sum := sha256.Sum256([]byte(c.Plane.Token))
	return hex.EncodeToString(sum[:])
}

// SaveRegistration notes which token made the agent the worker it is.
func (c *Config) SaveRegistration(workerID string) error {
	return os.WriteFile(c.registrationFile(), []byte(c.tokenHash()+"\n"+workerID+"\n"), 0o600)
}

// Registration returns the worker the agent already is, unless a token it has
// not used yet asks for a new registration.
func (c *Config) Registration() (workerID string, ok bool) {
	if !c.IsRegistered() {
		return "", false
	}
	data, err := os.ReadFile(c.registrationFile())
	if err != nil {
		return "", false
	}
	hash, id, _ := strings.Cut(strings.TrimSpace(string(data)), "\n")
	if c.Plane.Token != "" && hash != c.tokenHash() {
		return "", false
	}
	return id, id != ""
}
