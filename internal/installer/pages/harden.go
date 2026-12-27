package pages

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

const (
	pkgFail2ban = "fail2ban"

	distroDebian    = "debian"
	distroUbuntu    = "ubuntu"
	distroFedora    = "fedora"
	distroRHEL      = "rhel"
	distroCentOS    = "centos"
	distroRocky     = "rocky"
	distroAlmaLinux = "almalinux"
	distroArch      = "arch"
)

func stepInstallFail2ban() error {
	if runtime.GOOS != OSLinux {
		return fmt.Errorf("Fail2ban install is only supported on Linux")
	}

	ctx := context.Background()
	distro := detectLinuxDistro()

	var installCmd []string
	switch distro {
	case distroDebian, distroUbuntu:
		_ = runCmd(ctx, "apt-get", "update", "-qq")
		installCmd = []string{"apt-get", "install", "-y", "-qq", pkgFail2ban}
	case distroFedora, distroRHEL, distroCentOS, distroRocky, distroAlmaLinux:
		installCmd = []string{"dnf", "install", "-y", pkgFail2ban}
	case distroArch:
		installCmd = []string{"pacman", "-Sy", "--noconfirm", pkgFail2ban}
	default:
		return fmt.Errorf("unsupported distro for %s: %s", pkgFail2ban, distro)
	}

	if err := runCmd(ctx, installCmd[0], installCmd[1:]...); err != nil {
		return fmt.Errorf("%s install: %w", pkgFail2ban, err)
	}

	jailLocal := `[DEFAULT]
bantime  = 1h
findtime = 10m
maxretry = 5
backend  = systemd

[sshd]
enabled = true
port    = ssh
logpath = %(sshd_log)s
maxretry = 3
`
	if err := os.WriteFile("/etc/fail2ban/jail.local", []byte(jailLocal), 0o644); err != nil {
		return fmt.Errorf("%s jail.local: %w", pkgFail2ban, err)
	}

	if err := runCmd(ctx, "systemctl", "enable", "--now", pkgFail2ban); err != nil {
		return fmt.Errorf("%s start: %w", pkgFail2ban, err)
	}

	return nil
}

func runCmd(ctx context.Context, name string, args ...string) error {
	var buf strings.Builder
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", strings.TrimSpace(buf.String()), err)
	}
	return nil
}

func detectLinuxDistro() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "unknown"
	}
	content := strings.ToLower(string(data))
	switch {
	case strings.Contains(content, distroUbuntu):
		return distroUbuntu
	case strings.Contains(content, distroDebian):
		return distroDebian
	case strings.Contains(content, distroFedora):
		return distroFedora
	case strings.Contains(content, distroRHEL), strings.Contains(content, "red hat"):
		return distroRHEL
	case strings.Contains(content, distroCentOS):
		return distroCentOS
	case strings.Contains(content, distroRocky):
		return distroRocky
	case strings.Contains(content, distroAlmaLinux):
		return distroAlmaLinux
	case strings.Contains(content, distroArch):
		return distroArch
	default:
		return "unknown"
	}
}
