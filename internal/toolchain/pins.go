package toolchain

//go:generate go run ../../toolchain/generate.go

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

type Download struct {
	Asset  string `json:"asset"`
	SHA256 string `json:"sha256"`
}
type Tool struct {
	Version    string              `json:"version"`
	Repository string              `json:"repository"`
	Platforms  map[string]Download `json:"platforms"`
}
type Pins struct {
	Schema int `json:"schema"`
	Engine struct {
		SourceTag string `json:"source_tag"`
	} `json:"engine"`
	Go struct {
		Version string `json:"version"`
		Minimum string `json:"minimum"`
	} `json:"go"`
	GoReleaser Tool `json:"goreleaser"`
	Syft       Tool `json:"syft"`
}

func Load(r io.Reader) (Pins, error) {
	var pins Pins
	data, err := io.ReadAll(io.LimitReader(r, 64*1024+1))
	if err != nil || len(data) > 64*1024 {
		return pins, errors.New("toolchain manifest exceeds read limit")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&pins); err != nil {
		return pins, errors.New("invalid toolchain manifest")
	}
	var extra any
	if d.Decode(&extra) != io.EOF || pins.Schema != 1 || pins.Engine.SourceTag != SourceTag || pins.Go.Version != GoVersion || pins.GoReleaser.Version != GoReleaserVersion || pins.Syft.Version != SyftVersion || pins.GoReleaser.Repository != "goreleaser/goreleaser" || pins.Syft.Repository != "anchore/syft" {
		return pins, errors.New("toolchain manifest differs from generated pins")
	}
	return pins, nil
}
