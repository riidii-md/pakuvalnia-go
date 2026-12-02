//go:build integration

package snapshot

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
)

func fixtureRepo(t *testing.T) (string, manifest.ManifestV1) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"go.mod": "module example.com/fixture\n\ngo 1.26.0\n", "main.go": "package main\nimport (\"fmt\";\"os\")\nvar version = \"dev\"\nfunc main(){if os.Getenv(\"GITHUB_TOKEN\")!=\"\" {os.Exit(4)};fmt.Println(\"fixture \"+version)}\n"}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-C", root}, args...)...)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture Git: %v %s", err, output)
		}
	}
	git("init", "--initial-branch=main")
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-m", "fixture")
	m := manifest.ManifestV1{Schema: 1, Project: manifest.Project{Name: "fixture", Description: "Fixture", Homepage: "https://github.com/riidii-md/fixture", License: "MIT", Maintainer: "Fixture"}, Build: manifest.Build{Profile: "cli-v1", Main: ".", Binary: "fixture"}, Version: manifest.VersionPolicy{Variable: "main.version", Value: "semantic", Probe: manifest.Probe{Args: []string{"--version"}, Expect: "fixture {version}"}}}
	return root, m
}

func TestRealSnapshot(t *testing.T) {
	root, m := fixtureRepo(t)
	gr := os.Getenv("PAKUVALNIA_TEST_GORELEASER")
	if gr == "" {
		gr = "goreleaser"
	}
	syft := os.Getenv("PAKUVALNIA_TEST_SYFT")
	if syft == "" {
		syft = "syft"
	}
	t.Setenv("GITHUB_TOKEN", "pakuvalnia-sentinel-not-a-credential")
	var previous []byte
	for _, name := range []string{"first", "second"} {
		output := filepath.Join(t.TempDir(), name)
		if debug := os.Getenv("PAKUVALNIA_TEST_OUTPUT"); debug != "" {
			output = filepath.Join(debug, name)
		}
		result, err := Run(context.Background(), Options{Root: root, Output: output, Repository: "riidii-md/fixture", Tag: "v1.2.3", Manifest: m, GoReleaser: gr, Syft: syft})
		if err != nil {
			t.Fatalf("%#v", err)
		}
		if len(result.Inventory.Artifacts) != 14 || result.Probe.Output != "fixture 1.2.3" {
			t.Fatalf("wrong snapshot: %+v", result)
		}
		data, err := os.ReadFile(filepath.Join(output, "inventory.json"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "pakuvalnia-sentinel") {
			t.Fatal("secret in inventory")
		}
		for _, a := range result.Inventory.Artifacts {
			bytes, err := os.ReadFile(filepath.Join(output, a.Name))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(bytes), "pakuvalnia-sentinel") {
				t.Fatalf("sentinel leaked into %s", a.Name)
			}
		}
		if previous != nil && string(previous) != string(data) {
			t.Fatalf("snapshot inventory is not reproducible:\n%s\n%s", previous, data)
		}
		previous = data
		if _, err := Run(context.Background(), Options{Root: root, Output: output, Repository: "riidii-md/fixture", Tag: "v1.2.3", Manifest: m, GoReleaser: gr, Syft: syft}); err == nil {
			t.Fatal("overwrote existing output")
		}
	}
	var inventory map[string]any
	if err := json.Unmarshal(previous, &inventory); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "unexpected"), []byte("dirty"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), Options{Root: root, Output: filepath.Join(t.TempDir(), "dirty"), Repository: "riidii-md/fixture", Tag: "v1.2.3", Manifest: m, GoReleaser: gr, Syft: syft}); err == nil {
		t.Fatal("accepted dirty consumer")
	}
}
