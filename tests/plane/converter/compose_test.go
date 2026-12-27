package converter_test

import (
	"context"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/converter"
)

const compose = `
services:
  web:
    image: nginx:alpine
    ports:
      - "8080:80"
    environment:
      MODE: production
    volumes:
      - data:/var/lib/data
  db:
    image: postgres:17
`

func TestConvertCompose(t *testing.T) {
	res, err := converter.New().Convert(context.Background(), converter.ConvertInput{
		ComposeYAML: compose,
		StackName:   "shop",
		Expose:      true,
		Domain:      "shop.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]int{}
	for _, m := range res.Manifests {
		port := 0
		if m.Spec.Expose != nil {
			port = m.Spec.Expose.Port
		}
		got[m.Metadata.Name] = port
	}

	if len(got) != 2 || got["shop-web"] != 80 || got["shop-db"] != 0 {
		t.Fatalf("services and ports = %v", got)
	}
}
