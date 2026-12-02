//go:build ignore

package main

import (
	"encoding/json"
	"fmt"
	"go/format"
	"os"
)

func main() {
	data, err := os.ReadFile("../../toolchain/versions.json")
	if err != nil {
		panic(err)
	}
	var pins struct {
		Engine struct {
			SourceTag string `json:"source_tag"`
		}
		Go         struct{ Version string }
		GoReleaser struct{ Version string }
		Syft       struct{ Version string }
	}
	if err := json.Unmarshal(data, &pins); err != nil {
		panic(err)
	}
	source := fmt.Sprintf("// Code generated from toolchain/versions.json by go generate; DO NOT EDIT.\npackage toolchain\nconst SourceTag=%q\nconst GoVersion=%q\nconst GoReleaserVersion=%q\nconst SyftVersion=%q\n", pins.Engine.SourceTag, pins.Go.Version, pins.GoReleaser.Version, pins.Syft.Version)
	formatted, err := format.Source([]byte(source))
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("versions_generated.go", formatted, 0644); err != nil {
		panic(err)
	}
}
