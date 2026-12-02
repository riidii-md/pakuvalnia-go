package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/riidii-md/pakuvalnia-go/internal/execx"
	"github.com/riidii-md/pakuvalnia-go/internal/toolchain"
)

func Setup(ctx context.Context, root, parent, version string, client *http.Client) (string, error) {
	if version != "dev" && version != toolchain.SourceTag {
		return "", errors.New("engine version does not match the fixed source tag")
	}
	file, err := os.Open(filepath.Join(root, "toolchain", "versions.json"))
	if err != nil {
		return "", errors.New("cannot open central toolchain manifest")
	}
	pins, err := toolchain.Load(file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return "", errors.New("invalid central toolchain manifest")
	}
	destination, err := os.MkdirTemp(parent, "pakuvalnia-bin-")
	if err != nil {
		return "", errors.New("cannot create private tool installation")
	}
	platform := runtime.GOOS + "_" + runtime.GOARCH
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, entry := range []struct {
		name string
		tool toolchain.Tool
	}{{"goreleaser", pins.GoReleaser}, {"syft", pins.Syft}} {
		asset, ok := entry.tool.Platforms[platform]
		if !ok {
			return "", errors.New("host platform is not supported")
		}
		source := "https://github.com/" + entry.tool.Repository + "/releases/download/v" + entry.tool.Version + "/" + asset.Asset
		if err := downloadTool(ctx, client, source, asset.SHA256, filepath.Join(destination, entry.name+suffix), entry.name+suffix); err != nil {
			return "", err
		}
	}
	home, err := os.MkdirTemp(parent, "pakuvalnia-bootstrap-home-")
	if err != nil {
		return "", errors.New("cannot create private bootstrap home")
	}
	defer os.RemoveAll(home)
	env := append(execx.Environment(home, nil), "CGO_ENABLED=0")
	_, err = execx.Run(ctx, execx.Command{Path: "go", Args: []string{"build", "-trimpath", "-ldflags", "-s -w -X github.com/riidii-md/pakuvalnia-go/internal/cli.Version=" + version, "-o", filepath.Join(destination, "pakuvalnia"+suffix), "./cmd/pakuvalnia"}, Dir: root, Env: env, Timeout: 10 * time.Minute})
	if err != nil {
		return "", errors.New("engine build failed during tool bootstrap")
	}
	_, err = execx.Run(ctx, execx.Command{Path: "go", Args: []string{"build", "-trimpath", "-o", filepath.Join(destination, "pakuvalnia-credential-check"+suffix), "./.github/scripts/check_credentials.go"}, Dir: root, Env: env, Timeout: 5 * time.Minute})
	if err != nil {
		return "", errors.New("credential-audit helper build failed")
	}
	_, err = execx.Run(ctx, execx.Command{Path: "go", Args: []string{"build", "-trimpath", "-o", filepath.Join(destination, "pakuvalnia-legacy-snapshot"+suffix), "./.github/scripts/legacy_snapshot.go"}, Dir: root, Env: env, Timeout: 5 * time.Minute})
	if err != nil {
		return "", errors.New("legacy comparison helper build failed")
	}
	return destination, nil
}
