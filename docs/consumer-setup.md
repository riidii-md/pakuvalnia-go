# Reusable validation and compatibility

The repository now includes a composite setup action, managed snapshot workflow, isolated legacy comparison workflow, and own-repository CI. These paths have local parser, lint, credential-audit, bootstrap, and fixture evidence. Hosted workflow acceptance is still pending.

## Source-ref prerequisite

The initial candidate source tag is v0.1.0. It has not been created or published by this implementation session. Do not copy the adoption example into a production consumer until that exact protected source tag exists and its hosted canary passes.

Each public reusable workflow references setup-pakuvalnia at the same exact source tag. Setup rejects main/latest and moving refs. Own-repository CI can use the local composite action at its checked-out candidate commit; the resulting engine identifies itself as dev. This is development bootstrap, not proof of tagged public consumption.

The setup action builds the engine from that exact source and installs GoReleaser/Syft after verifying release archives against toolchain/versions.json. It compiles the credential-audit and legacy-comparison helpers at the same time. The consumer Go setup then uses its own go.mod independently of the engine SDK.

## Managed validation

Commit a valid .pakuvalnia.yml in the consumer root. Use [the caller example](consumer-validation.example.yml) after the source-ref prerequisite passes.

validate.yml accepts an optional ref, manifest path, and preview-tag. It checks out full source history with persisted credentials disabled. It audits Git configuration/includes, known credential files, SSH configuration and runner temporary credential files before consumer execution. The engine then runs the [six-platform snapshot](snapshots.md).

The workflow has contents:read only. It has no release, deployment, package-channel, or signing authority. Caller input goes through quoted environment variables, not shell-source interpolation. It uploads only verified snapshot output, with overwrite disabled and seven-day retention.

## Legacy comparison

compatibility.yml accepts an optional ref and contained legacy config path. After the same credential audit, it clones the exact source commit into a disposable workspace. It scopes dist to that workspace and invokes the pinned GoReleaser in snapshot mode with publication explicitly skipped. It does not enable a legacy config in managed release mode.

Legacy before hooks may change the disposable copy. The helper checks that the original source remains clean and keeps its commit identity. It exports only comparison.json: source/config identities, observed artifact names/types/sizes/digests, and whether the disposable source changed. It never uploads the disposable source, raw tool logs, or raw legacy release assets.

The fixed Tatami-shaped legacy fixture still runs with the pinned engine, but upstream reports its omitted version marker and deprecated archives.format field. Compatibility does not silently rewrite those properties or claim they pass the strict managed renderer check. Before hooks such as go mod tidy are permitted only in this isolated comparison path.

These are process/configuration and workspace controls, not an operating-system sandbox for arbitrary hooks. Use only fresh GitHub-hosted jobs without secrets. Self-hosted or credential-bearing compatibility execution is not part of the accepted profile.

## Verification and pins

Own CI runs unit/race/vet/format/generated-pin checks on Ubuntu, macOS, and Windows. A Linux fixture job exercises the real pinned bootstrap, credential audit, and reproducible six-target snapshots. Hosted jobs have not yet run for this candidate branch.

Third-party actions use immutable commit SHAs, verified against official releases on2026-12-01: checkout v7.0.1, setup-go v7.1.0, upload-artifact v7.0.2. Their Node24 runtime requires current GitHub-hosted runners.

Local workflow lint used actionlint v1.7.12. The static Go audit also checks read-only permissions, full-history/credential-free checkout, SHA-pinned external actions, matching engine source tags, and the absence of expression interpolation inside run scripts.

Update toolchain/versions.json first, then run go generate ./internal/toolchain. Update the literal engine SDK/source refs in action/workflow files and run all pin audits. Do not move exact source tags to update a pin.
