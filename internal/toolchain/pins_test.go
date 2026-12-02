package toolchain

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	f, err := os.Open("../../toolchain/versions.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pins, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []Tool{pins.GoReleaser, pins.Syft} {
		if len(tool.Platforms) != 6 {
			t.Fatal("tool matrix must contain six platforms")
		}
		for _, os := range []string{"darwin", "linux", "windows"} {
			for _, arch := range []string{"amd64", "arm64"} {
				download := tool.Platforms[os+"_"+arch]
				digest, err := hex.DecodeString(download.SHA256)
				if err != nil || len(digest) != 32 || download.Asset == "" || strings.ContainsAny(download.Asset, "/\\") {
					t.Fatalf("invalid download for %s/%s", os, arch)
				}
			}
		}
	}
	for _, input := range []string{"{}", "{", `{"schema":2}`, `{"schema":1,"unknown":true}`} {
		if _, err := Load(strings.NewReader(input)); err == nil {
			t.Fatal("accepted invalid pins")
		}
	}
}
