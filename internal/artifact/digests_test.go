package artifact

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
)

func TestChecksums(t *testing.T) {
	root := t.TempDir()
	files, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	artifacts := []Artifact{{Name: "one.tar.gz", Kind: "Archive", SHA256: a}, {Name: "two.sbom.json", Kind: "SBOM", SHA256: b}, {Name: "checksums.txt", Kind: "Checksum"}}
	valid := a + "  one.tar.gz\n" + b + "  two.sbom.json\n"
	for _, input := range []string{valid, "", a + "  one.tar.gz\n", valid + a + "  one.tar.gz\n", valid + a + "  extra\n", b + "  one.tar.gz\n" + b + "  two.sbom.json\n"} {
		if err := os.WriteFile(filepath.Join(root, "checksums.txt"), []byte(input), 0644); err != nil {
			t.Fatal(err)
		}
		if err := verifyChecksums(files, artifacts); (err == nil) != (input == valid) {
			t.Fatalf("checksum acceptance differs: %v", err)
		}
	}
}

func TestSBOMBinding(t *testing.T) {
	root := t.TempDir()
	files, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	payload := []byte("archive bytes")
	digest := sha256.Sum256(payload)
	if err := os.WriteFile(filepath.Join(root, "fixture.tar.gz"), payload, 0644); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"valid", "digest", "tool", "source", "shape"} {
		sha := hex.EncodeToString(digest[:])
		tool, source := "syft", "fixture.tar.gz"
		var artifacts any = []any{}
		switch change {
		case "digest":
			sha = strings.Repeat("0", 64)
		case "tool":
			tool = "not-syft"
		case "source":
			source = "different.tar.gz"
		case "shape":
			artifacts = map[string]any{}
		}
		doc := map[string]any{"descriptor": map[string]any{"name": tool, "version": "1.52.0"}, "source": map[string]any{"name": source, "metadata": map[string]any{"digests": []any{map[string]any{"algorithm": "sha256", "value": sha}}}}, "artifacts": artifacts}
		data, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "fixture.sbom.json"), data, 0644); err != nil {
			t.Fatal(err)
		}
		if err := verifySBOM(files, "fixture.sbom.json", "fixture.tar.gz", "1.52.0"); (err == nil) != (change == "valid") {
			t.Fatalf("SBOM binding acceptance differs for %s: %v", change, err)
		}
	}
}

func TestArchiveModeAndDuplicates(t *testing.T) {
	target := testPlan().Targets[0]
	file := tarFile(t, []*tar.Header{{Name: "fixture", Typeflag: tar.TypeReg, Mode: 0644}}, []string{"binary"})
	_, err := inspectArchive(file, target, testPlan())
	var d *manifest.Diagnostic
	if !errors.As(err, &d) || d.Field != "archive.mode" {
		t.Fatalf("missing executable mode was not rejected: %v", err)
	}
	file = tarFile(t, []*tar.Header{{Name: "LICENSE", Typeflag: tar.TypeReg, Mode: 0644}, {Name: "LICENSE", Typeflag: tar.TypeReg, Mode: 0644}}, []string{"one", "two"})
	_, err = inspectArchive(file, target, testPlan())
	if !errors.As(err, &d) || d.Field != "archive.entry" {
		t.Fatalf("duplicate archive entry was not rejected: %v", err)
	}
}
