# pakuvalnia-go
Reusable packaging and release automation for Go tools

## Status

Local validation, deterministic planning, and secretless snapshot packaging are
implemented for one CGO-disabled Go binary on Linux, macOS, and Windows
(amd64 and arm64). Snapshots include verified archives, source, checksums,
SBOMs, and a local version probe. GitHub publication, Homebrew/Scoop, and
native package lifecycle verification remain later slices.

Reusable validation/compatibility and CI files are included. Public adoption is
gated on the initial protected source tag and hosted canary; see
[consumer setup](docs/consumer-setup.md).

No GoReleaser Pro subscription is needed. The planned packaging adapter uses
GoReleaser OSS; Pakuvalnia owns the manifest and release policy.

## Try the foundation

Requires Go 1.26 or newer; the engine's pinned build toolchain is Go 1.27.4.

```sh
go run ./cmd/pakuvalnia versions
go run ./cmd/pakuvalnia validate --root testdata/consumers/minimal
go test ./...
go test -race ./...
go vet ./...
```

See [manifest v1](docs/manifest-v1.md), [the editor schema](schemas/pakuvalnia-v1.schema.json),
the [snapshot guide](docs/snapshots.md), and [next-step priorities](TODO.md). All Go packages are internal; the product
contract is the CLI and, when implemented, reusable GitHub workflows.
