package converter_test

import (
	"archive/tar"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/podman"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.Symlink(target, name); err != nil {
		t.Fatal(err)
	}
}

// entries reads a context into the content of its files and the targets of its
// links.
func entries(t *testing.T, r io.Reader) map[string]string {
	t.Helper()
	got := map[string]string{}
	for tr := tar.NewReader(r); ; {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		got[header.Name] = string(content)
		if header.Typeflag == tar.TypeSymlink {
			got[header.Name] = "-> " + header.Linkname
		}
	}
}

func TestContextKeepsLinksAsLinks(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret")
	write(t, outside, "not part of the repository")
	repo := t.TempDir()
	write(t, filepath.Join(repo, "Dockerfile"), "FROM alpine\n")
	write(t, filepath.Join(repo, "app", "main.go"), "package main")
	write(t, filepath.Join(repo, ".git", "config"), "token")
	link(t, "app/main.go", filepath.Join(repo, "inside"))
	link(t, outside, filepath.Join(repo, "outside"))

	buf, err := converter.PackContext(repo, "Dockerfile", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Dockerfile":  "FROM alpine\n",
		"app/main.go": "package main",
		"inside":      "-> app/main.go",
		"outside":     "-> " + outside,
	}
	got := entries(t, buf)
	if len(got) != len(want) {
		t.Errorf("entries: %v", got)
	}
	for name, content := range want {
		if got[name] != content {
			t.Errorf("%s: %q, want %q", name, got[name], content)
		}
	}
}

func TestContextStaysInTheRepository(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "file")
	write(t, outside, "FROM alpine\n")
	repo := t.TempDir()
	link(t, outside, filepath.Join(repo, "Dockerfile"))

	for _, name := range []string{"Dockerfile", "../" + filepath.Base(filepath.Dir(outside)) + "/file"} {
		if _, err := converter.PackContext(repo, name, 1<<20); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

func TestContextHasALimit(t *testing.T) {
	repo := t.TempDir()
	write(t, filepath.Join(repo, "big"), strings.Repeat("x", 1<<20))
	if _, err := converter.PackContext(repo, "Dockerfile", 1<<20); err == nil {
		t.Error("a context over the limit is accepted")
	}
}

func TestPodmanContextNamesRegistries(t *testing.T) {
	repo := t.TempDir()
	write(t, filepath.Join(repo, "build", "Dockerfile"), "FROM alpine AS base\nFROM base\n")
	write(t, filepath.Join(repo, "Dockerfile"), "FROM alpine\n")
	buf, err := converter.PackContext(repo, "build/Dockerfile", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	qualified := podman.QualifyContext(buf, "./build/Dockerfile")
	defer func() { _ = qualified.Close() }()
	got := entries(t, qualified)
	if want := "FROM docker.io/library/alpine AS base\nFROM base\n"; got["build/Dockerfile"] != want {
		t.Errorf("build file: %q, want %q", got["build/Dockerfile"], want)
	}
	// Only the file the build uses changes.
	if got["Dockerfile"] != "FROM alpine\n" {
		t.Errorf("other file: %q", got["Dockerfile"])
	}
}
