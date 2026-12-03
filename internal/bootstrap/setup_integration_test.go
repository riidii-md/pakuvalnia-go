//go:build integration

package bootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRealBootstrap(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var client *http.Client
	if directory := os.Getenv("PAKUVALNIA_TEST_TOOLS_DIRECTORY"); directory != "" {
		client = &http.Client{Transport: transport(func(request *http.Request) (*http.Response, error) {
			name := path.Base(request.URL.Path)
			tool := "syft"
			if strings.HasPrefix(name, "goreleaser_") {
				tool = "goreleaser"
			}
			file, err := os.Open(filepath.Join(directory, tool, name))
			if err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: 200, Body: file, Header: make(http.Header), ContentLength: -1}, nil
		})}
	}
	directory, err := Setup(context.Background(), root, t.TempDir(), "dev", client)
	if err != nil {
		t.Fatal(err)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	command := exec.Command(filepath.Join(directory, "pakuvalnia"+suffix), "versions")
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	var versions map[string]string
	if json.Unmarshal(output, &versions) != nil || versions["pakuvalnia"] != "dev" || versions["goreleaser"] != "2.18.2" || versions["syft"] != "1.52.0" {
		t.Fatalf("installed identity differs: %s", output)
	}
	for _, tool := range []string{"goreleaser", "syft", "pakuvalnia-credential-check", "pakuvalnia-legacy-snapshot"} {
		if info, err := os.Stat(filepath.Join(directory, tool+suffix)); err != nil || !info.Mode().IsRegular() {
			t.Fatalf("missing installed %s", tool)
		}
	}
}
