package manifest_test

import (
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/codifystudios/tidefly/internal/plane/converter"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
)

var update = flag.Bool("update", false, "rewrite examples/tidefly.schema.json")

const examples = "../../../examples/"

func TestExamplesDeploy(t *testing.T) {
	files, err := filepath.Glob(examples + "*.yaml")
	if err != nil || len(files) < 5 {
		t.Fatalf("found %d examples: %v", len(files), err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		normalized, err := manifest.Normalize(data)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		var all []*manifest.ServiceManifest
		if strings.Contains(normalized, `"kind":"stack"`) {
			result, err := converter.New().Convert(context.Background(),
				converter.ConvertInput{ManifestJSON: normalized, ProjectID: "p"})
			if err != nil {
				t.Errorf("%s: %v", file, err)
				continue
			}
			all = result.Manifests
		} else {
			var m manifest.ServiceManifest
			if err := json.Unmarshal([]byte(normalized), &m); err != nil {
				t.Fatal(err)
			}
			all = append(all, &m)
		}
		for _, s := range all {
			if _, err := manifest.Resolve(s); err != nil {
				t.Errorf("%s: %v", file, err)
			}
		}
	}
}

// The schema is what editors complete tidefly.yaml with.
func TestSchemaIsCurrent(t *testing.T) {
	registry := huma.NewMapRegistry("#/$defs/", huma.DefaultSchemaNamer)
	kinds := []*huma.Schema{
		registry.Schema(reflect.TypeFor[manifest.ServiceManifest](), true, ""),
		registry.Schema(reflect.TypeFor[manifest.StackManifest](), true, ""),
	}
	want, err := json.MarshalIndent(map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"title":   "tidefly.yaml",
		"oneOf":   kinds,
		"$defs":   registry.Map(),
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	file := examples + "tidefly.schema.json"
	if *update {
		if err := os.WriteFile(file, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil || string(got) != string(want) {
		t.Errorf("%s is stale, run: go test ./tests/plane/manifest -run Schema -update", file)
	}
}

func TestManifestsAreReadStrictly(t *testing.T) {
	const head = "apiVersion: tidefly/v1\nkind: service\nmetadata: {name: a}\n"
	got, err := manifest.Normalize([]byte(head + "spec: {container: {image: a, env: [{name: PORT, value: 5432}, {name: D, value: 2026-01-01}]}}\n"))
	if err != nil || !strings.Contains(got, `"5432"`) || !strings.Contains(got, `"2026-01-01"`) {
		t.Errorf("scalars = %s %v", got, err)
	}
	for name, text := range map[string]string{
		"unknown field":      head + "spec: {container: {image: a, ports: [80]}}\n",
		"unknown JSON field": `{"apiVersion":"tidefly/v1","kind":"service","spec":{"ports":1}}`,
		"link":               head + "spec: {container: {image: a}, link: {network: n}}\n",
		"link in JSON":       `{"apiVersion":"tidefly/v1","kind":"service","spec":{"link":{}}}`,
		"secret":             head + "spec: {container: {image: a, env: [{name: P, secret: db/password}]}}\n",
		"second document":    head + "---\n" + head,
		"trailing JSON":      `{"apiVersion":"tidefly/v1","kind":"service"}{}`,
		"version":            "kind: service\n",
		"kind":               "apiVersion: tidefly/v1\nkind: cron\n",
	} {
		if _, err := manifest.Normalize([]byte(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
