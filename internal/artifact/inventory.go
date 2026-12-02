package artifact

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/riidii-md/pakuvalnia-go/internal/releaseplan"
)

type Artifact struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	OS     string `json:"os,omitempty"`
	Arch   string `json:"arch,omitempty"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type Inventory struct {
	Schema       int                        `json:"schema"`
	Source       releaseplan.SourceIdentity `json:"source"`
	Artifacts    []Artifact                 `json:"artifacts"`
	NativeBinary []byte                     `json:"-"`
}
type upstreamArtifact struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Type  string `json:"type"`
	OS    string `json:"goos"`
	Arch  string `json:"goarch"`
	Extra struct {
		Checksum string `json:"Checksum"`
	} `json:"extra"`
}

func readBounded(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, invalid("artifacts", "missing, oversized, or nonregular artifact")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, invalid("artifacts", "cannot read contained artifact")
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, invalid("artifacts", "artifact must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, invalid("artifacts", "artifact exceeds read limit")
	}
	return data, nil
}

func relativeArtifactPath(dist, value string) (string, error) {
	var rel string
	if filepath.IsAbs(value) {
		var err error
		rel, err = filepath.Rel(dist, filepath.Clean(value))
		if err != nil {
			return "", invalid("artifacts.path", "invalid artifact path")
		}
	} else {
		prefix := "../" + filepath.Base(dist) + "/"
		if !strings.HasPrefix(filepath.ToSlash(value), prefix) {
			return "", invalid("artifacts.path", "unexpected artifact path")
		}
		rel = filepath.FromSlash(strings.TrimPrefix(filepath.ToSlash(value), prefix))
	}
	if !safeName(filepath.ToSlash(rel)) {
		return "", invalid("artifacts.path", "artifact escapes output directory")
	}
	return rel, nil
}

func VerifyLocal(ctx context.Context, plan releaseplan.ReleasePlan, dist string) (Inventory, error) {
	inventory := Inventory{Schema: 1, Source: plan.Source}
	dist, err := filepath.EvalSymlinks(dist)
	if err != nil {
		return inventory, invalid("artifacts", "cannot resolve output directory")
	}
	dist, err = filepath.Abs(dist)
	if err != nil {
		return inventory, invalid("artifacts", "invalid output directory")
	}
	root, err := os.OpenRoot(dist)
	if err != nil {
		return inventory, invalid("artifacts", "cannot open output directory")
	}
	defer root.Close()
	data, err := readBounded(root, "artifacts.json", 4*1024*1024)
	if err != nil {
		return inventory, err
	}
	var rows []upstreamArtifact
	if json.Unmarshal(data, &rows) != nil || len(rows) > 256 {
		return inventory, invalid("artifacts", "invalid GoReleaser inventory")
	}
	type expected struct {
		kind   string
		target releaseplan.Target
	}
	want := map[string]expected{}
	base := plan.Project.Name + "_" + strings.TrimPrefix(plan.Version.Tag, "v")
	for _, target := range plan.Targets {
		name := base + "_" + target.OS + "_" + target.Arch + "." + target.Format
		want[name] = expected{"Archive", target}
		want[name+".sbom.json"] = expected{"SBOM", target}
	}
	want[base+"_source.tar.gz"] = expected{kind: "Source"}
	want["checksums.txt"] = expected{kind: "Checksum"}
	seen := map[string]bool{}
	paths := map[string]bool{"artifacts.json": true, "config.yaml": true}
	targets := map[string]bool{}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return inventory, err
		}
		rel, err := relativeArtifactPath(dist, row.Path)
		if err != nil {
			return inventory, err
		}
		if filepath.Base(rel) != row.Name || paths[filepath.ToSlash(rel)] {
			return inventory, invalid("artifacts", "duplicate or inconsistent artifact path")
		}
		paths[filepath.ToSlash(rel)] = true
		info, err := root.Stat(rel)
		if err != nil || !info.Mode().IsRegular() {
			return inventory, invalid("artifacts", "artifact must be a contained regular file")
		}
		if row.Type == "Metadata" {
			if row.Name != "metadata.json" || rel != "metadata.json" {
				return inventory, invalid("artifacts", "unexpected metadata")
			}
			continue
		}
		if row.Type == "Binary" {
			key := row.OS + "/" + row.Arch
			name := plan.Build.Binary
			if row.OS == "windows" {
				name += ".exe"
			}
			if targets[key] || row.Name != name || filepath.Dir(rel) == "." {
				return inventory, invalid("artifacts", "duplicate or unexpected intermediate binary")
			}
			valid := false
			for _, target := range plan.Targets {
				if target.OS == row.OS && target.Arch == row.Arch {
					valid = true
				}
			}
			if !valid {
				return inventory, invalid("artifacts", "unexpected intermediate binary target")
			}
			targets[key] = true
			continue
		}
		expected, ok := want[row.Name]
		if !ok || expected.kind != row.Type || seen[row.Name] || rel != row.Name {
			return inventory, invalid("artifacts", "unexpected, duplicated, or mistyped output")
		}
		seen[row.Name] = true
		if info.Size() > 512*1024*1024 {
			return inventory, invalid("artifacts", "artifact exceeds size limit")
		}
		f, err := root.Open(rel)
		if err != nil {
			return inventory, invalid("artifacts", "cannot open contained artifact")
		}
		hash := sha256.New()
		n, hashErr := io.Copy(hash, io.LimitReader(f, 512*1024*1024+1))
		closeErr := f.Close()
		if hashErr != nil || closeErr != nil || n != info.Size() {
			return inventory, invalid("artifacts", "artifact changed while reading")
		}
		digest := hex.EncodeToString(hash.Sum(nil))
		if row.Type != "Checksum" && row.Extra.Checksum != "sha256:"+digest {
			return inventory, invalid("artifacts.digest", "GoReleaser digest differs from local bytes")
		}
		full := filepath.Join(dist, rel)
		switch row.Type {
		case "Archive":
			if row.OS != expected.target.OS || row.Arch != expected.target.Arch {
				return inventory, invalid("artifacts", "archive target differs from name")
			}
			binary, err := inspectArchive(full, expected.target, plan)
			if err != nil {
				return inventory, err
			}
			if row.OS == runtime.GOOS && row.Arch == runtime.GOARCH {
				inventory.NativeBinary = binary
			}
		case "Source":
			if err := inspectSource(full, plan); err != nil {
				return inventory, err
			}
		case "SBOM":
			if err := verifySBOM(root, rel, strings.TrimSuffix(row.Name, ".sbom.json"), plan.Toolchain.Syft); err != nil {
				return inventory, err
			}
		}
		inventory.Artifacts = append(inventory.Artifacts, Artifact{Name: row.Name, Kind: row.Type, OS: expected.target.OS, Arch: expected.target.Arch, Size: n, SHA256: digest})
	}
	if len(seen) != len(want) || len(targets) != len(plan.Targets) {
		return inventory, invalid("artifacts", "incomplete archive, SBOM, source, checksum, or binary matrix")
	}
	if err := verifyChecksums(root, inventory.Artifacts); err != nil {
		return inventory, err
	}
	err = filepath.WalkDir(dist, func(filename string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return invalid("artifacts", "cannot enumerate output")
		}
		if filename == dist {
			return nil
		}
		rel, err := filepath.Rel(dist, filename)
		if err != nil {
			return invalid("artifacts.path", "invalid output path")
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			for known := range paths {
				if strings.HasPrefix(known, rel+"/") {
					return nil
				}
			}
			return invalid("artifacts", "unexpected output directory")
		}
		if !paths[rel] || !d.Type().IsRegular() {
			return invalid("artifacts", "unlisted or nonregular output file")
		}
		return nil
	})
	if err != nil {
		return inventory, err
	}
	sort.Slice(inventory.Artifacts, func(i, j int) bool { return inventory.Artifacts[i].Name < inventory.Artifacts[j].Name })
	return inventory, nil
}

func verifySBOM(root *os.Root, name, archive, version string) error {
	data, err := readBounded(root, name, 32*1024*1024)
	if err != nil {
		return err
	}
	var doc struct {
		Descriptor struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"descriptor"`
		Source struct {
			Name     string `json:"name"`
			Metadata struct {
				Digests []struct {
					Algorithm string `json:"algorithm"`
					Value     string `json:"value"`
				} `json:"digests"`
			} `json:"metadata"`
		} `json:"source"`
		Artifacts []json.RawMessage `json:"artifacts"`
	}
	if json.Unmarshal(data, &doc) != nil || doc.Descriptor.Name != "syft" || doc.Descriptor.Version != version || doc.Source.Name != archive || doc.Artifacts == nil {
		return invalid("sbom", "invalid or mismatched Syft document")
	}
	f, err := root.Open(archive)
	if err != nil {
		return invalid("sbom", "missing SBOM source archive")
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, io.LimitReader(f, 512*1024*1024+1)); err != nil {
		return invalid("sbom", "cannot hash SBOM source")
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	matched := false
	for _, d := range doc.Source.Metadata.Digests {
		if d.Algorithm == "sha256" && d.Value == digest {
			matched = true
		}
	}
	if !matched {
		return invalid("sbom", "SBOM source digest does not match archive")
	}
	return nil
}

func verifyChecksums(root *os.Root, artifacts []Artifact) error {
	data, err := readBounded(root, "checksums.txt", 1024*1024)
	if err != nil {
		return err
	}
	want := map[string]string{}
	for _, a := range artifacts {
		if a.Kind != "Checksum" {
			want[a.Name] = a.SHA256
		}
	}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		digest, name, ok := strings.Cut(scanner.Text(), "  ")
		if !ok || len(digest) != 64 || seen[name] || want[name] != digest {
			return invalid("checksums", "invalid, duplicate, extra, or mismatched checksum")
		}
		seen[name] = true
	}
	if scanner.Err() != nil || len(seen) != len(want) {
		return invalid("checksums", "checksum inventory is incomplete")
	}
	return nil
}
