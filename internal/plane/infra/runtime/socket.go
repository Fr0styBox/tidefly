package runtime

import (
	"os"
	"strconv"
)

// DefaultPodmanSocket is where Podman listens for the current user.
func DefaultPodmanSocket() string {
	if os.Getuid() == 0 {
		return "/run/podman/podman.sock"
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = "/run/user/" + strconv.Itoa(os.Getuid())
	}
	return dir + "/podman/podman.sock"
}
