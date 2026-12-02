package snapshot

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"

	"github.com/riidii-md/pakuvalnia-go/internal/artifact"
	"github.com/riidii-md/pakuvalnia-go/internal/execx"
	"github.com/riidii-md/pakuvalnia-go/internal/goreleaser"
	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
	"github.com/riidii-md/pakuvalnia-go/internal/releaseplan"
)

type Options struct {
	Root       string
	Output     string
	Repository string
	Tag        string
	Manifest   manifest.ManifestV1
	GoReleaser string
	Syft       string
}
type Probe struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Output string `json:"output"`
}
type Result struct {
	Plan      releaseplan.ReleasePlan `json:"plan"`
	Inventory artifact.Inventory      `json:"inventory"`
	Probe     Probe                   `json:"probe"`
	Output    string                  `json:"output"`
}

func failure(field, message, work string) error {
	d := &manifest.Diagnostic{Code: "snapshot_failed", Field: field, Message: message}
	if work != "" {
		d.Hint = "Private diagnostic scratch directory: " + work
	}
	return d
}

func executable(value, fallback string) (string, error) {
	if value == "" {
		value = fallback
	}
	file, err := exec.LookPath(value)
	if err != nil {
		return "", failure("tools."+fallback, "required tool is not available", "")
	}
	file, err = filepath.Abs(file)
	if err != nil {
		return "", failure("tools."+fallback, "cannot resolve executable", "")
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", failure("tools."+fallback, "tool must be a regular executable", "")
	}
	return file, nil
}

func Run(ctx context.Context, options Options) (result Result, returnErr error) {
	if err := manifest.Validate(options.Manifest); err != nil {
		return result, err
	}
	root, err := filepath.EvalSymlinks(options.Root)
	if err != nil {
		return result, failure("root", "cannot resolve checkout", "")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return result, failure("root", "cannot resolve checkout", "")
	}
	output, err := filepath.Abs(options.Output)
	if err != nil {
		return result, failure("output", "cannot resolve output directory", "")
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		return result, failure("output", "output must not already exist", "")
	}
	gr, err := executable(options.GoReleaser, "goreleaser")
	if err != nil {
		return result, err
	}
	syft, err := executable(options.Syft, "syft")
	if err != nil {
		return result, err
	}
	if base := strings.ToLower(filepath.Base(syft)); base != "syft" && base != "syft.exe" {
		return result, failure("tools.syft", "executable must be named syft or syft.exe", "")
	}
	work, err := os.MkdirTemp("", "pakuvalnia-snapshot-")
	if err != nil {
		return result, failure("scratch", "cannot create private workspace", "")
	}
	work, err = filepath.EvalSymlinks(work)
	if err != nil {
		return result, failure("scratch", "cannot resolve private workspace", "")
	}
	success := false
	defer func() {
		if success {
			_ = os.RemoveAll(work)
		} else {
			var diagnostic *manifest.Diagnostic
			if errors.As(returnErr, &diagnostic) && diagnostic.Hint == "" {
				diagnostic.Hint = "Private diagnostic scratch directory: " + work
			}
		}
	}()
	home := filepath.Join(work, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		return result, failure("scratch", "cannot create private home", work)
	}
	env := execx.Environment(home, []string{filepath.Dir(syft)})
	run := func(dir, path string, args ...string) (execx.Result, error) {
		result, err := execx.Run(ctx, execx.Command{Path: path, Args: args, Dir: dir, Env: env, Timeout: 15 * time.Minute})
		if err != nil {
			_ = os.WriteFile(filepath.Join(work, "last-tool.log"), []byte(result.Stdout+"\n"+result.Stderr), 0600)
		}
		return result, err
	}
	git := func(dir string, args ...string) (string, error) {
		prefix := []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + filepath.Join(home, "no-hooks")}
		r, err := run(dir, "git", append(prefix, args...)...)
		return strings.TrimSpace(r.Stdout), err
	}
	top, err := git(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return result, failure("source", "consumer must be a Git checkout", work)
	}
	top, err = filepath.EvalSymlinks(top)
	if err != nil || top != root {
		return result, failure("source", "consumer root must be the Git checkout root", work)
	}
	commit, err := git(root, "rev-parse", "HEAD")
	if err != nil {
		return result, failure("source", "cannot resolve committed source", work)
	}
	status, err := git(root, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil || status != "" {
		return result, failure("source", "consumer checkout must be clean, including untracked files", work)
	}
	if options.Tag == "" {
		options.Tag = "v0.0.0"
	}
	plan, err := releaseplan.Resolve(ctx, root, options.Manifest, releaseplan.RepositoryFacts{Repository: options.Repository, Commit: commit, Tag: options.Tag})
	if err != nil {
		return result, err
	}
	if len(plan.Packages) > 0 {
		return result, failure("packages", "Linux package snapshots require the later package-lifecycle implementation", work)
	}
	version, err := run(home, gr, "--version")
	if err != nil {
		return result, failure("tools.goreleaser", "cannot identify GoReleaser", work)
	}
	matched := false
	for _, line := range strings.Split(version.Stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "GitVersion:" && strings.TrimPrefix(fields[1], "v") == plan.Toolchain.GoReleaser {
			matched = true
		}
	}
	if !matched {
		return result, failure("tools.goreleaser", "GoReleaser does not match the central exact pin", work)
	}
	version, err = run(home, syft, "version", "-o", "json")
	if err != nil {
		return result, failure("tools.syft", "cannot identify Syft", work)
	}
	var syftVersion struct {
		Application string `json:"application"`
		Version     string `json:"version"`
	}
	if json.Unmarshal([]byte(version.Stdout), &syftVersion) != nil || syftVersion.Application != "syft" || syftVersion.Version != plan.Toolchain.Syft {
		return result, failure("tools.syft", "Syft does not match the central exact pin", work)
	}
	source := filepath.Join(work, "source")
	if _, err := git(work, "clone", "--local", "--no-hardlinks", "--no-checkout", "--", root, source); err != nil {
		return result, failure("source", "cannot create disposable checkout", work)
	}
	if _, err := git(source, "checkout", "--detach", commit); err != nil {
		return result, failure("source", "cannot check out exact source commit", work)
	}
	if _, err := git(source, "remote", "set-url", "origin", "https://github.com/"+plan.Source.Repository+".git"); err != nil {
		return result, failure("source", "cannot set credential-free source identity", work)
	}
	config, err := goreleaser.RenderGoReleaser(plan)
	if err != nil {
		return result, failure("config", "cannot render managed configuration", work)
	}
	if err := os.WriteFile(filepath.Join(work, "goreleaser.yml"), config, 0600); err != nil {
		return result, failure("config", "cannot write managed configuration", work)
	}
	if err := os.WriteFile(filepath.Join(work, "syft.yml"), []byte(goreleaser.SyftConfig), 0600); err != nil {
		return result, failure("config", "cannot write managed SBOM configuration", work)
	}
	if _, err := run(source, gr, "check", "--config", "../goreleaser.yml"); err != nil {
		return result, failure("config", "pinned GoReleaser rejected managed configuration", work)
	}
	if _, err := run(source, gr, "release", "--config", "../goreleaser.yml", "--snapshot", "--skip=before,publish,announce,validate", "--parallelism", "2", "--timeout", "15m"); err != nil {
		return result, failure("build", "snapshot build failed; no publication was attempted", work)
	}
	dist := filepath.Join(work, "dist")
	inventory, err := artifact.VerifyLocal(ctx, plan, dist)
	if err != nil {
		return result, err
	}
	if len(inventory.NativeBinary) == 0 {
		return result, failure("probe", "this host is not in the managed target matrix", work)
	}
	probeName := "probe"
	if runtime.GOOS == "windows" {
		probeName += ".exe"
	}
	probePath := filepath.Join(home, probeName)
	if err := os.WriteFile(probePath, inventory.NativeBinary, 0700); err != nil {
		return result, failure("probe", "cannot prepare native probe", work)
	}
	probe, err := execx.Run(ctx, execx.Command{Path: probePath, Args: plan.Version.Args, Dir: home, Env: env, Timeout: 5 * time.Second})
	actual := strings.TrimSuffix(strings.TrimSuffix(probe.Stdout, "\n"), "\r")
	if err != nil || actual != plan.Version.Expected {
		return result, failure("probe", "native version probe did not match expected output", work)
	}
	check, err := artifact.VerifyLocal(ctx, plan, dist)
	if err != nil {
		return result, err
	}
	if !reflect.DeepEqual(inventory.Artifacts, check.Artifacts) {
		return result, failure("artifacts", "artifacts changed during native probe", work)
	}
	for _, dir := range []string{source, root} {
		status, err := git(dir, "status", "--porcelain=v1", "--untracked-files=all")
		if err != nil || status != "" {
			return result, failure("source", "source changed during build or probe", work)
		}
		current, err := git(dir, "rev-parse", "HEAD")
		if err != nil || current != commit {
			return result, failure("source", "source commit changed during build or probe", work)
		}
	}
	if err := os.Mkdir(output, 0755); err != nil {
		return result, failure("output", "cannot create new output directory", work)
	}
	destination, err := os.OpenRoot(output)
	if err != nil {
		return result, failure("output", "cannot open new output directory", work)
	}
	defer destination.Close()
	verified, err := os.OpenRoot(dist)
	if err != nil {
		return result, failure("output", "cannot open verified artifact directory", work)
	}
	defer verified.Close()
	for _, item := range inventory.Artifacts {
		if err := copyArtifact(verified, destination, item); err != nil {
			return result, failure("output", "artifact export failed integrity checks; partial output retained", work)
		}
	}
	file, err := destination.OpenFile("inventory.json", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return result, failure("output", "cannot create output inventory", work)
	}
	encodeErr := json.NewEncoder(file).Encode(inventory)
	closeErr := file.Close()
	if encodeErr != nil || closeErr != nil {
		return result, failure("output", "cannot write output inventory", work)
	}
	inventory.NativeBinary = nil
	result = Result{Plan: plan, Inventory: inventory, Probe: Probe{OS: runtime.GOOS, Arch: runtime.GOARCH, Output: actual}, Output: output}
	success = true
	return result, nil
}
