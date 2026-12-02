package artifact

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestGzipTrailerBeyondTarEOF(t *testing.T) {
	for _, scenario := range []struct {
		name     string
		trailing int
		corrupt  bool
		allowed  bool
	}{
		{"normal-padding", 10240, false, true},
		{"bad-crc", 0, true, false},
		{"oversized-tail-with-bad-crc", maxEntryBytes + 2, true, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "fixture.tar.gz")
			file, err := os.Create(filename)
			if err != nil {
				t.Fatal(err)
			}
			compressed := gzip.NewWriter(file)
			writer := tar.NewWriter(compressed)
			if err := writer.WriteHeader(&tar.Header{Name: "LICENSE", Mode: 0644, Typeflag: tar.TypeReg, Size: 1}); err != nil {
				t.Fatal(err)
			}
			if _, err := writer.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			zeros := make([]byte, 1024*1024)
			for remaining := scenario.trailing; remaining > 0; {
				n := min(remaining, len(zeros))
				if _, err := compressed.Write(zeros[:n]); err != nil {
					t.Fatal(err)
				}
				remaining -= n
			}
			if err := compressed.Close(); err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			if scenario.corrupt {
				data, err := os.ReadFile(filename)
				if err != nil {
					t.Fatal(err)
				}
				data[len(data)-8] ^= 0xff
				if err := os.WriteFile(filename, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			err = walkArchive(filename, "tar.gz", func(e entry) error {
				if e.name != "LICENSE" || !bytes.Equal(e.data, []byte("x")) {
					t.Fatal("wrong archive content")
				}
				return nil
			})
			if (err == nil) != scenario.allowed {
				t.Fatalf("gzip trailer acceptance differs: %v", err)
			}
		})
	}
}
