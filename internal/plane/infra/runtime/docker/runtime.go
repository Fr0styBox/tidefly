// Package docker implements the Runtime interface using the Docker Engine API.
package docker

import (
	"fmt"

	"github.com/docker/docker/client"
	"gorm.io/gorm"
)

type Runtime struct {
	client *client.Client
	db     *gorm.DB // optional — nil for plain runtime without DB
}

func New(socketPath string, db *gorm.DB) (*Runtime, error) {
	opts := []client.Opt{client.WithAPIVersionNegotiation()}
	if socketPath != "" {
		opts = append(opts, client.WithHost("unix://"+socketPath))
	} else {
		opts = append(opts, client.FromEnv)
	}
	c, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	return &Runtime{client: c, db: db}, nil
}
