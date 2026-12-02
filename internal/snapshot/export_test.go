package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/riidii-md/pakuvalnia-go/internal/artifact"
)

func TestExportArtifactMatchesInventory(t *testing.T) {
	for _, scenario := range []string{"valid", "changed", "grown", "external-symlink", "directory", "existing-output"} {
		t.Run(scenario, func(t *testing.T) {
			sourceDir, destinationDir := t.TempDir(), t.TempDir()
			data := []byte("verified bytes")
			digest := sha256.Sum256(data)
			item := artifact.Artifact{Name: "archive.zip", Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:])}
			filename := filepath.Join(sourceDir, item.Name)
			if err := os.WriteFile(filename, data, 0644); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "changed":
				if err := os.WriteFile(filename, []byte("modified bytes"), 0644); err != nil {
					t.Fatal(err)
				}
			case "grown":
				if err := os.WriteFile(filename, append(data, 'x'), 0644); err != nil {
					t.Fatal(err)
				}
			case "external-symlink", "directory":
				if err := os.Remove(filename); err != nil {
					t.Fatal(err)
				}
				if scenario == "directory" {
					if err := os.Mkdir(filename, 0755); err != nil {
						t.Fatal(err)
					}
				} else {
					outside := filepath.Join(t.TempDir(), "outside")
					if err := os.WriteFile(outside, data, 0644); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(outside, filename); err != nil {
						if runtime.GOOS == "windows" {
							t.Skip("symlink privilege unavailable")
						}
						t.Fatal(err)
					}
				}
			case "existing-output":
				if err := os.WriteFile(filepath.Join(destinationDir, item.Name), []byte("keep"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			source, err := os.OpenRoot(sourceDir)
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			destination, err := os.OpenRoot(destinationDir)
			if err != nil {
				t.Fatal(err)
			}
			defer destination.Close()
			err = copyArtifact(source, destination, item)
			if (err == nil) != (scenario == "valid") {
				t.Fatalf("export acceptance differs: %v", err)
			}
			if scenario == "valid" || scenario == "existing-output" {
				want := string(data)
				if scenario == "existing-output" {
					want = "keep"
				}
				actual, err := os.ReadFile(filepath.Join(destinationDir, item.Name))
				if err != nil || string(actual) != want {
					t.Fatalf("incorrect exported bytes: %v", err)
				}
			}
		})
	}
}
