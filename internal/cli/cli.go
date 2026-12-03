package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
	"github.com/riidii-md/pakuvalnia-go/internal/releaseplan"
	"github.com/riidii-md/pakuvalnia-go/internal/toolchain"
)

var Version = "dev"

func Run(args []string, out, stderr io.Writer) int {
	return RunContext(context.Background(), args, out, stderr)
}

func RunContext(ctx context.Context, args []string, out, stderr io.Writer) int {
	fail := func(err error) int {
		var d *manifest.Diagnostic
		if !errors.As(err, &d) {
			d = &manifest.Diagnostic{Code: "operation_failed", Field: "", Message: "operation could not be completed"}
		}
		_ = json.NewEncoder(stderr).Encode(d)
		return 1
	}
	if len(args) == 0 {
		return fail(manifest.Invalid("command", "expected validate, snapshot, or versions"))
	}
	if args[0] == "versions" {
		if len(args) != 1 {
			return fail(manifest.Invalid("arguments", "versions accepts no arguments"))
		}
		if err := json.NewEncoder(out).Encode(map[string]string{"pakuvalnia": Version, "go": toolchain.GoVersion, "goreleaser": toolchain.GoReleaserVersion, "syft": toolchain.SyftVersion}); err != nil {
			return fail(err)
		}
		return 0
	}
	if args[0] == "snapshot" {
		if err := snapshotCommand(ctx, args[1:], out); err != nil {
			return fail(err)
		}
		return 0
	}
	if args[0] != "validate" {
		return fail(manifest.Invalid("command", "expected validate, snapshot, or versions"))
	}
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "consumer checkout")
	file := flags.String("manifest", ".pakuvalnia.yml", "checkout-relative manifest")
	tag := flags.String("tag", "", "exact vX.Y.Z tag; enables normalized plan output")
	repo := flags.String("repository", "", "owner/repository")
	commit := flags.String("commit", "", "full source commit")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return fail(manifest.Invalid("arguments", "invalid validate arguments"))
	}
	resolvedRoot, m, err := loadManifest(*root, *file)
	if err != nil {
		return fail(err)
	}
	var result any = m
	if *tag != "" || *repo != "" || *commit != "" {
		result, err = releaseplan.Resolve(ctx, resolvedRoot, m, releaseplan.RepositoryFacts{Repository: *repo, Commit: *commit, Tag: *tag})
		if err != nil {
			return fail(err)
		}
	} else {
		// Local validation checks filesystem/module facts without claiming release authorization.
		_, err = releaseplan.Resolve(ctx, resolvedRoot, m, releaseplan.RepositoryFacts{Repository: "local/validation", Commit: strings.Repeat("0", 40), Tag: "v0.0.0"})
		if err != nil {
			return fail(err)
		}
	}
	if err = json.NewEncoder(out).Encode(result); err != nil {
		return fail(err)
	}
	return 0
}
