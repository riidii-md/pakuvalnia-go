//go:build integration

package goreleaser

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLegacyHookIsolated(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod":             "module example.com/legacy\n\ngo 1.26.0\n",
		"cmd/legacy/main.go": "package main\nfunc main(){}\n",
		"hook/main.go":       "package main\nimport \"os\"\nfunc main(){if os.Getenv(\"GITHUB_TOKEN\")!=\"\" {os.Exit(4)};if err:=os.WriteFile(\"legacy-mutated\",[]byte(\"marker\"),0600);err!=nil{panic(err)}}\n",
		".goreleaser.yml":    "version: 2\nproject_name: legacy\nbefore:\n  hooks:\n    - go run ./hook\nbuilds:\n  - main: ./cmd/legacy\n    binary: legacy\n    env: [CGO_ENABLED=0]\n    goos: [linux]\n    goarch: [amd64]\n",
	}
	for name, data := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture Git: %v %s", err, out)
		}
	}
	git("init", "--initial-branch=main")
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-m", "fixture")
	t.Setenv("GITHUB_TOKEN", "pakuvalnia-sentinel-not-a-credential")
	gr := os.Getenv("PAKUVALNIA_TEST_GORELEASER")
	if gr == "" {
		gr = "goreleaser"
	}
	output := filepath.Join(t.TempDir(), "comparison")
	report, err := LegacySnapshot(context.Background(), LegacyOptions{Root: root, Config: ".goreleaser.yml", Output: output, Repository: "riidii-md/legacy", GoReleaser: gr})
	if err != nil {
		t.Fatal(err)
	}
	if !report.DisposableModified || len(report.Artifacts) == 0 {
		t.Fatalf("missing comparison evidence: %+v", report)
	}
	if _, err := os.Lstat(filepath.Join(root, "legacy-mutated")); !os.IsNotExist(err) {
		t.Fatal("legacy hook wrote into original checkout")
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 1 || entries[0].Name() != "comparison.json" {
		t.Fatal("exported more than comparison evidence")
	}
}
