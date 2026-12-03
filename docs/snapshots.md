# Local snapshots

The snapshot command builds one CGO-disabled Go CLI for Linux, macOS, and Windows on amd64 and arm64. It never publishes a release or creates a Git tag.

## Prerequisites

- Install Go with a toolchain compatible with the consumer go.mod.
- Use the exact GoReleaser OSS and Syft versions in [toolchain/versions.json](../toolchain/versions.json). That file contains the official release-archive SHA-256 values for all six hosts. The CLI rejects other tool versions.
- Commit the consumer manifest and all source files. The consumer root must be a clean Git checkout, including untracked files. Nested module/monorepo release roots remain outside schema1.
- Select a new output directory. The command never replaces an existing file, directory, or symlink at that path.

```sh
go run ./cmd/pakuvalnia snapshot \
  --root /path/to/your-go-tool \
  --repository owner/repository \
  --tag v0.1.0 \
  --output /path/to/new-snapshot-directory
```

The tag selects a preview version only. It does not need to exist, and it is not created. Source identity always uses the checkout's actual HEAD commit. Use `--goreleaser /path/to/goreleaser` and `--syft /path/to/syft` to select verified installations outside PATH. The Syft executable must retain its standard filename, syft or syft.exe.

## Outputs and checks

Successful output contains six executable archives, six Syft JSON SBOMs, a source archive, checksums.txt, and inventory.json. Unix archives use tar.gz; Windows archives use zip and contain an .exe. LICENSE and README.md are optional, fixed archive additions. No consumer hook or raw GoReleaser configuration is accepted.

The engine checks file names, the complete matrix, ELF/Mach-O/PE architecture and Go target metadata, CGO0, Unix executable modes, archive paths and file types, SBOM source digests, and checksums. It rejects archive links, devices, duplicates, unexpected files, and incomplete outputs. Archive limits are 10,000 entries, 128MiB per entry, and 512MiB total uncompressed content. SBOM reads are bounded at32MiB.

The engine runs the binary for the current host and compares its version output with the manifest probe. Other targets receive static format/architecture checks here; six hosted native probes are a later publication gate. Build metadata does not reliably retain linker flags with -trimpath, so it is not used as proof of the injected version.

The build uses a disposable checkout. Child tools receive an environment allowlist and a fresh home, not caller tokens or user tool profiles. SBOM enrichment is disabled. Syft includes package-owned file metadata; the archive verifier independently checks every archive entry. This avoids temporary scan-root paths in SBOM output and produces reproducible inventories in the fixture proof. This is process/configuration isolation, not an operating-system sandbox for arbitrary consumer code.

The engine rechecks source cleanliness and artifact digests after the local probe. Export opens regular files through a contained directory and verifies the copied size and SHA-256 against the inventory. On failure, it retains a private temporary workspace and returns its path as a diagnostic hint. Do not upload that entire workspace as a public CI artifact. On success, it removes the private workspace after copying verified output.

On Linux and macOS, command completion and cancellation terminate ordinary descendants in the command's process group. Windows cancellation terminates the direct process. These controls do not prevent deliberate session escape or provide host isolation; hosted validation uses fresh disposable jobs.

Linux package formats are not silently ignored: until package lifecycle support is implemented, a nonempty packages.formats selection stops the snapshot. Channel selections do not publish anything in snapshot mode.

## Verification

```sh
go test ./...
go test -race ./...
go vet ./...
go test -tags=integration ./internal/snapshot -run TestRealSnapshot -count=1 -v
```

The integration command requires the pinned tools on PATH. For another installation, set PAKUVALNIA_TEST_GORELEASER and PAKUVALNIA_TEST_SYFT to their executable paths. It creates a synthetic Git consumer, builds all six targets twice, compares full inventories, probes the local binary, checks a sentinel token is absent, and rejects dirty source or output replacement. It does not contact the GitHub release API or publish artifacts.
