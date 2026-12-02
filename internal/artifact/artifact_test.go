package artifact

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
	"github.com/riidii-md/pakuvalnia-go/internal/releaseplan"
)

func testPlan() releaseplan.ReleasePlan {
	p := releaseplan.ReleasePlan{Project: manifest.Project{Name: "fixture"}, Build: manifest.Build{Binary: "fixture", Main: "."}, Source: releaseplan.SourceIdentity{Commit: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}, Version: releaseplan.Version{Tag: "v1.2.3", Value: "1.2.3", Variable: "main.version"}, Toolchain: releaseplan.Toolchain{Syft: "1.52.0"}}
	for _, o := range []string{"linux", "darwin", "windows"} {
		for _, a := range []string{"amd64", "arm64"} {
			f := "tar.gz"
			if o == "windows" {
				f = "zip"
			}
			p.Targets = append(p.Targets, releaseplan.Target{OS: o, Arch: a, Format: f})
		}
	}
	return p
}

func tarFile(t *testing.T, headers []*tar.Header, contents []string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "archive.tar.gz")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	g := gzip.NewWriter(f)
	w := tar.NewWriter(g)
	for i, h := range headers {
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(contents[i]))
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := w.Write([]byte(contents[i])); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestUnsafeTarEntries(t *testing.T) {
	for _, name := range []string{"../escape", "/absolute", "a/../../escape", `C:\escape`} {
		t.Run(name, func(t *testing.T) {
			file := tarFile(t, []*tar.Header{{Name: name, Typeflag: tar.TypeReg, Mode: 0755}}, []string{"binary"})
			_, err := inspectArchive(file, releaseplan.Target{OS: "linux", Arch: "amd64", Format: "tar.gz"}, testPlan())
			var d *manifest.Diagnostic
			if !errors.As(err, &d) || d.Field != "archive.path" {
				t.Fatalf("expected unsafe-path rejection, got %v", err)
			}
		})
	}
	for _, kind := range []byte{tar.TypeSymlink, tar.TypeLink, tar.TypeChar} {
		t.Run(string(kind), func(t *testing.T) {
			file := tarFile(t, []*tar.Header{{Name: "fixture", Typeflag: kind, Linkname: "outside"}}, []string{""})
			_, err := inspectArchive(file, releaseplan.Target{OS: "linux", Arch: "amd64", Format: "tar.gz"}, testPlan())
			var d *manifest.Diagnostic
			if !errors.As(err, &d) || d.Field != "archive.entry" {
				t.Fatalf("expected link/device rejection: %v", err)
			}
		})
	}
}

func TestUnsafeZipEntry(t *testing.T) {
	file := filepath.Join(t.TempDir(), "archive.zip")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	entry, err := w.Create("../escape.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = entry.Write([]byte("binary"))
	_ = w.Close()
	_ = f.Close()
	_, err = inspectArchive(file, releaseplan.Target{OS: "windows", Arch: "amd64", Format: "zip"}, testPlan())
	var d *manifest.Diagnostic
	if !errors.As(err, &d) || d.Field != "archive.path" {
		t.Fatalf("expected zip path rejection: %v", err)
	}
}

func TestSourceArchive(t *testing.T) {
	file := tarFile(t, []*tar.Header{{Name: "fixture_1.2.3/go.mod", Typeflag: tar.TypeReg, Mode: 0644}, {Name: "fixture_1.2.3/main.go", Typeflag: tar.TypeReg, Mode: 0644}}, []string{"module example.com/fixture\n", "package main\n"})
	if err := inspectSource(file, testPlan()); err != nil {
		t.Fatal(err)
	}
	file = tarFile(t, []*tar.Header{{Name: "outside/go.mod", Typeflag: tar.TypeReg, Mode: 0644}}, []string{"module example.com/fixture\n"})
	if err := inspectSource(file, testPlan()); err == nil {
		t.Fatal("accepted wrong source prefix")
	}
}

func TestMissingInventory(t *testing.T) {
	dist := t.TempDir()
	if _, err := VerifyLocal(context.Background(), testPlan(), dist); err == nil {
		t.Fatal("accepted missing inventory")
	}
	if err := os.WriteFile(filepath.Join(dist, "artifacts.json"), []byte("[]"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyLocal(context.Background(), testPlan(), dist); err == nil {
		t.Fatal("accepted empty matrix")
	}
	rows := []map[string]string{{"name": "fixture.tar.gz", "path": "/outside/fixture.tar.gz", "type": "Archive"}}
	data, _ := json.Marshal(rows)
	if err := os.WriteFile(filepath.Join(dist, "artifacts.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyLocal(context.Background(), testPlan(), dist); err == nil {
		t.Fatal("accepted external artifact")
	}
}
