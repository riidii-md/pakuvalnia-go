package goreleaser

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/riidii-md/pakuvalnia-go/internal/execx"
	"github.com/riidii-md/pakuvalnia-go/internal/toolchain"
	"go.yaml.in/yaml/v3"
)

type LegacyOptions struct {
	Root       string
	Config     string
	Output     string
	Repository string
	GoReleaser string
}
type LegacyArtifact struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type LegacyReport struct {
	Schema             int              `json:"schema"`
	Mode               string           `json:"mode"`
	Commit             string           `json:"commit"`
	GoReleaser         string           `json:"goreleaser"`
	ConfigSHA256       string           `json:"config_sha256"`
	DisposableModified bool             `json:"disposable_modified"`
	Artifacts          []LegacyArtifact `json:"artifacts"`
}

func LegacySnapshot(ctx context.Context, options LegacyOptions) (LegacyReport, error) {
	report := LegacyReport{Schema: 1, Mode: "isolated-legacy-comparison", GoReleaser: toolchain.GoReleaserVersion}
	if filepath.IsAbs(options.Config) || strings.ContainsAny(options.Config, "\\:") {
		return report, errors.New("legacy config must be a contained relative file")
	}
	for _, part := range strings.Split(options.Config, "/") {
		if part == ".." {
			return report, errors.New("legacy config parent traversal is not supported")
		}
	}
	if _, err := os.Lstat(options.Output); !os.IsNotExist(err) {
		return report, errors.New("comparison output must not already exist")
	}
	root, err := filepath.Abs(options.Root)
	if err != nil {
		return report, errors.New("cannot resolve legacy checkout")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return report, errors.New("cannot resolve legacy checkout")
	}
	work, err := os.MkdirTemp("", "pakuvalnia-legacy-")
	if err != nil {
		return report, errors.New("cannot create isolated comparison workspace")
	}
	defer os.RemoveAll(work)
	work, err = filepath.EvalSymlinks(work)
	if err != nil {
		return report, errors.New("cannot resolve isolated comparison workspace")
	}
	home := filepath.Join(work, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		return report, err
	}
	env := execx.Environment(home, nil)
	git := func(dir string, args ...string) (string, error) {
		prefix := []string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + filepath.Join(home, "no-hooks")}
		r, err := execx.Run(ctx, execx.Command{Path: "git", Args: append(prefix, args...), Dir: dir, Env: env, Timeout: time.Minute})
		return strings.TrimSpace(r.Stdout), err
	}
	status, err := git(root, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil || status != "" {
		return report, errors.New("legacy consumer must be a clean Git checkout")
	}
	commit, err := git(root, "rev-parse", "HEAD")
	if err != nil {
		return report, errors.New("cannot identify legacy source")
	}
	report.Commit = commit
	gr := options.GoReleaser
	if gr == "" {
		gr = "goreleaser"
	}
	gr, err = exec.LookPath(gr)
	if err != nil {
		return report, errors.New("pinned GoReleaser is unavailable")
	}
	gr, err = filepath.Abs(gr)
	if err != nil {
		return report, errors.New("cannot resolve pinned GoReleaser")
	}
	version, err := execx.Run(ctx, execx.Command{Path: gr, Args: []string{"--version"}, Dir: home, Env: env, Timeout: 10 * time.Second})
	matched := false
	for _, line := range strings.Split(version.Stdout, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "GitVersion:" && fields[1] == toolchain.GoReleaserVersion {
			matched = true
		}
	}
	if err != nil || !matched {
		return report, errors.New("legacy comparison requires the central exact GoReleaser pin")
	}
	source := filepath.Join(work, "source")
	if _, err := git(work, "clone", "--local", "--no-hardlinks", "--no-checkout", "--", root, source); err != nil {
		return report, errors.New("cannot create legacy disposable checkout")
	}
	if _, err := git(source, "checkout", "--detach", commit); err != nil {
		return report, errors.New("cannot check out legacy source")
	}
	if options.Repository != "" {
		if !regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`).MatchString(options.Repository) {
			return report, errors.New("invalid legacy repository identity")
		}
		if _, err := git(source, "remote", "set-url", "origin", "https://github.com/"+options.Repository+".git"); err != nil {
			return report, errors.New("cannot set credential-free comparison identity")
		}
	}
	checkout, err := os.OpenRoot(source)
	if err != nil {
		return report, errors.New("cannot open disposable checkout")
	}
	defer checkout.Close()
	file, err := checkout.Open(options.Config)
	if err != nil {
		return report, errors.New("cannot open contained legacy config")
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		_ = file.Close()
		return report, errors.New("legacy config must be a bounded regular file")
	}
	config, readErr := io.ReadAll(io.LimitReader(file, 1024*1024+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil || len(config) > 1024*1024 {
		return report, errors.New("cannot read legacy config")
	}
	digest := sha256.Sum256(config)
	report.ConfigSHA256 = hex.EncodeToString(digest[:])
	var document yaml.Node
	if yaml.Unmarshal(config, &document) != nil || len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return report, errors.New("legacy config must be a YAML mapping")
	}
	mapping := document.Content[0]
	found := false
	for i := 0; i < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "dist" {
			mapping.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "../dist"}
			found = true
		}
	}
	if !found {
		mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "dist"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "../dist"})
	}
	var rendered bytes.Buffer
	encoder := yaml.NewEncoder(&rendered)
	if err := encoder.Encode(&document); err != nil {
		return report, errors.New("cannot scope legacy output")
	}
	if err := encoder.Close(); err != nil {
		return report, errors.New("cannot scope legacy output")
	}
	if err := os.WriteFile(filepath.Join(work, "legacy.yml"), rendered.Bytes(), 0600); err != nil {
		return report, errors.New("cannot prepare legacy config")
	}
	// Legacy hooks may mutate this copy. Snapshot and explicit publisher skips are
	// mandatory; this path never contributes assets or authority to a core release.
	_, err = execx.Run(ctx, execx.Command{Path: gr, Args: []string{"release", "--config", "../legacy.yml", "--snapshot", "--skip=publish,announce,validate", "--parallelism", "2", "--timeout", "15m"}, Dir: source, Env: env, Timeout: 15 * time.Minute})
	if err != nil {
		return report, errors.New("isolated legacy snapshot failed; no publication was attempted")
	}
	status, err = git(root, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil || status != "" {
		return report, errors.New("original source changed during legacy comparison")
	}
	current, err := git(root, "rev-parse", "HEAD")
	if err != nil || current != commit {
		return report, errors.New("original source identity changed")
	}
	status, err = git(source, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return report, errors.New("cannot inspect disposable source changes")
	}
	report.DisposableModified = status != ""
	dist := filepath.Join(work, "dist")
	outputRoot, err := os.OpenRoot(dist)
	if err != nil {
		return report, errors.New("cannot read comparison output")
	}
	defer outputRoot.Close()
	info, err = outputRoot.Stat("artifacts.json")
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4*1024*1024 {
		return report, errors.New("missing or oversized legacy inventory")
	}
	inventoryFile, err := outputRoot.Open("artifacts.json")
	if err != nil {
		return report, errors.New("cannot read contained legacy inventory")
	}
	data, readErr := io.ReadAll(io.LimitReader(inventoryFile, 4*1024*1024+1))
	closeErr = inventoryFile.Close()
	if readErr != nil || closeErr != nil || len(data) > 4*1024*1024 {
		return report, errors.New("missing or oversized legacy inventory")
	}
	var items []struct {
		Name string `json:"name"`
		Path string `json:"path"`
		Type string `json:"type"`
	}
	if json.Unmarshal(data, &items) != nil || len(items) > 256 {
		return report, errors.New("invalid legacy inventory")
	}
	seen := map[string]bool{}
	validName := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)
	for _, item := range items {
		if item.Type == "Binary" || item.Type == "Metadata" {
			continue
		}
		if item.Type != "Archive" && item.Type != "Source" && item.Type != "SBOM" && item.Type != "Checksum" {
			return report, errors.New("unsupported legacy comparison artifact")
		}
		if !validName.MatchString(item.Name) || seen[item.Name] {
			return report, errors.New("unsafe or duplicate comparison artifact name")
		}
		seen[item.Name] = true
		if filepath.ToSlash(item.Path) != "../dist/"+item.Name {
			return report, errors.New("legacy artifact is outside scoped distribution directory")
		}
		info, err := outputRoot.Stat(item.Name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 512*1024*1024 {
			return report, errors.New("unsafe comparison artifact")
		}
		file, err := outputRoot.Open(item.Name)
		if err != nil {
			return report, errors.New("cannot read contained comparison artifact")
		}
		info, err = file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 512*1024*1024 {
			_ = file.Close()
			return report, errors.New("unsafe comparison artifact")
		}
		hash := sha256.New()
		size, copyErr := io.Copy(hash, io.LimitReader(file, 512*1024*1024+1))
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil || size != info.Size() {
			return report, errors.New("cannot digest comparison artifact")
		}
		report.Artifacts = append(report.Artifacts, LegacyArtifact{Name: item.Name, Kind: item.Type, Size: size, SHA256: hex.EncodeToString(hash.Sum(nil))})
	}
	if len(report.Artifacts) == 0 {
		return report, errors.New("legacy comparison generated no artifacts")
	}
	sort.Slice(report.Artifacts, func(i, j int) bool { return report.Artifacts[i].Name < report.Artifacts[j].Name })
	if err := os.Mkdir(options.Output, 0700); err != nil {
		return report, errors.New("cannot create new comparison evidence directory")
	}
	output, err := os.OpenFile(filepath.Join(options.Output, "comparison.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return report, errors.New("cannot create comparison evidence")
	}
	encodeErr := json.NewEncoder(output).Encode(report)
	closeErr = output.Close()
	if encodeErr != nil || closeErr != nil {
		return report, errors.New("cannot write comparison evidence")
	}
	return report, nil
}
