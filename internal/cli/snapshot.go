package cli

import (
	"context"
	"encoding/json"
	"flag"
	"io"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
	"github.com/riidii-md/pakuvalnia-go/internal/snapshot"
)

func snapshotCommand(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("snapshot", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "clean consumer Git checkout root")
	file := flags.String("manifest", ".pakuvalnia.yml", "checkout-relative manifest")
	output := flags.String("output", "dist", "new output directory; never overwritten")
	repo := flags.String("repository", "", "owner/repository identity")
	tag := flags.String("tag", "v0.0.0", "preview version; no tag is created")
	gr := flags.String("goreleaser", "goreleaser", "pinned GoReleaser executable")
	syft := flags.String("syft", "syft", "pinned Syft executable named syft or syft.exe")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return manifest.Invalid("arguments", "invalid snapshot arguments")
	}
	resolvedRoot, m, err := loadManifest(*root, *file)
	if err != nil {
		return err
	}
	result, err := snapshot.Run(ctx, snapshot.Options{Root: resolvedRoot, Output: *output, Repository: *repo, Tag: *tag, Manifest: m, GoReleaser: *gr, Syft: *syft})
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
