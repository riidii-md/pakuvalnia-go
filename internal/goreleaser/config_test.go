package goreleaser

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
	"github.com/riidii-md/pakuvalnia-go/internal/releaseplan"
	"go.yaml.in/yaml/v3"
)

func examplePlan() releaseplan.ReleasePlan {
	return releaseplan.ReleasePlan{Project: manifest.Project{Name: "fixture"}, Build: manifest.Build{Profile: "cli-v1", Main: ".", Binary: "fixture"}, Source: releaseplan.SourceIdentity{Repository: "riidii-md/fixture", Tag: "v1.2.3"}, Version: releaseplan.Version{Tag: "v1.2.3", Value: "1.2.3", Variable: "main.version"}}
}

func TestRender(t *testing.T) {
	p := examplePlan()
	a, err := RenderGoReleaser(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_TOKEN", "must-not-appear")
	t.Setenv("LANG", "uk_UA.UTF-8")
	b, err := RenderGoReleaser(p)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("nondeterministic renderer: %v", err)
	}
	want, err := os.ReadFile("testdata/config.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, want) {
		t.Fatalf("config changed:\n%s", a)
	}
	var config Config
	decoder := yaml.NewDecoder(bytes.NewReader(a))
	decoder.KnownFields(true)
	if err := decoder.Decode(&config); err != nil {
		t.Fatal(err)
	}
	if len(config.Builds) != 1 || len(config.Builds[0].Goos) != 3 || len(config.Builds[0].Goarch) != 2 || !config.Release.Draft || !config.Source.Enabled {
		t.Fatalf("wrong policy: %+v", config)
	}
	if strings.Contains(string(a), "must-not-appear") {
		t.Fatal("inherited environment")
	}
	if !strings.Contains(string(a), "syft-json=$document") {
		t.Fatal("missing Syft JSON format")
	}
}

func TestTagVersionInjection(t *testing.T) {
	p := examplePlan()
	p.Version.Value = "v1.2.3"
	data, err := RenderGoReleaser(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "main.version=v1.2.3") || !strings.Contains(string(data), "version_template: 1.2.3") {
		t.Fatal(string(data))
	}
}
