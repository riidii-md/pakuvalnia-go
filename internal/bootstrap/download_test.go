package bootstrap

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVerifiedDownload(t *testing.T) {
	var archive bytes.Buffer
	g := gzip.NewWriter(&archive)
	w := tar.NewWriter(g)
	if err := w.WriteHeader(&tar.Header{Name: "syft", Mode: 0755, Size: 4, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("tool"))
	_ = w.Close()
	_ = g.Close()
	digest := sha256.Sum256(archive.Bytes())
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" {
			t.Fatal("credential on public download")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(archive.Bytes())), Header: make(http.Header)}, nil
	})}
	for _, valid := range []bool{true, false} {
		expected := hex.EncodeToString(digest[:])
		if !valid {
			expected = "0000000000000000000000000000000000000000000000000000000000000000"
		}
		destination := filepath.Join(t.TempDir(), "syft")
		err := downloadTool(context.Background(), client, "https://github.com/anchore/syft/releases/download/v1.52.0/syft.tar.gz", expected, destination, "syft")
		if valid {
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(destination)
			if err != nil || string(data) != "tool" {
				t.Fatalf("wrong installed bytes: %v", err)
			}
			if err := downloadTool(context.Background(), client, "https://github.com/anchore/syft/releases/download/v1.52.0/syft.tar.gz", expected, destination, "syft"); err == nil {
				t.Fatal("overwrote installed tool")
			}
		} else {
			if err == nil {
				t.Fatal("accepted checksum mismatch")
			}
			if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatal("created unverified executable")
			}
		}
	}
}

func TestDownloadFailures(t *testing.T) {
	for _, status := range []int{404, 429, 500} {
		client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(nil)), Header: make(http.Header)}, nil
		})}
		if err := downloadTool(context.Background(), client, "https://github.com/owner/repo/releases/download/v1.0.0/tool.tar.gz", strings.Repeat("0", 64), filepath.Join(t.TempDir(), "tool"), "tool"); err == nil {
			t.Fatal("accepted failed download")
		}
	}
}

func TestWindowsZipDownload(t *testing.T) {
	for _, scenario := range []string{"regular", "symlink", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			var archive bytes.Buffer
			writer := zip.NewWriter(&archive)
			name := "syft.exe"
			mode := os.FileMode(0755)
			if scenario == "symlink" {
				mode |= os.ModeSymlink
			}
			if scenario == "missing" {
				name = "nested/syft.exe"
			}
			header := &zip.FileHeader{Name: name, Method: zip.Deflate}
			header.SetMode(mode)
			entry, err := writer.CreateHeader(header)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte("windows tool")); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			digest := sha256.Sum256(archive.Bytes())
			client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(archive.Bytes())), Header: make(http.Header)}, nil
			})}
			destination := filepath.Join(t.TempDir(), "syft.exe")
			err = downloadTool(context.Background(), client, "https://github.com/anchore/syft/releases/download/v1.52.0/syft.zip", hex.EncodeToString(digest[:]), destination, "syft.exe")
			if scenario == "regular" {
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(destination)
				if err != nil || string(data) != "windows tool" {
					t.Fatalf("incorrect ZIP executable: %v", err)
				}
			} else {
				if err == nil {
					t.Fatal("accepted archive without a regular root executable")
				}
				if _, err := os.Lstat(destination); !os.IsNotExist(err) {
					t.Fatal("created invalid executable")
				}
			}
		})
	}
}
