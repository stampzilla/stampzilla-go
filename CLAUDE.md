# CLAUDE.md

Home automation in Go and React. It's made of standalone programs called nodes (`nodes/stampzilla-*`). Each node reports its devices' state to the server node (`nodes/stampzilla-server`), which has the web UI, rules, schedules and metrics. `docs/README.md` describes the architecture. The module is `github.com/stampzilla/stampzilla-go/v2`, and this is a public repo.

## Layout

- `cmd/stampzilla`: the CLI users install with. It handles `install`, `update`, `self-update`, starting and stopping nodes, and backups (`backup.go`). It uses `pkg/installer`, which downloads release binaries (`pkg/installer/binary`) or builds from source (`pkg/installer/source`), and runs nodes as the `stampzilla` user.
- `cmd/build`: builds the release binaries into `dist/` (see Releases).
- `pkg/node`: the client library every node uses to connect to the server (mDNS discovery, websocket, config). `nodes/stampzilla-example` is a minimal node to copy from. Device models are in `nodes/stampzilla-server/models/devices`.
- `nodes/stampzilla-server/web`: the React UI (Vite). It is embedded in the server with statik (`nodes/stampzilla-server/statik`). After a UI change, run `go generate` in `nodes/stampzilla-server`, which runs `npm run build` and `statik`, and commit the regenerated `statik/` along with the change. The Makefile's `build-ui` target (gulp, `public/`) is stale.
- `nodes/stampzilla-updater` is not used by any installation, so leave it out of compatibility analysis for release or installer changes. Keep the node, though: automatic updates may be revisited, so don't propose deleting it.

## Building and testing

- `make test` runs `go test` for every package except `stampzilla-telldus`, which needs the telldus-core headers. CI runs `make cover`. `hooks/pre-commit` (installed with `hooks/install-hooks`) runs `make test`.
- `stampzilla-linux` uses cgo and links against ALSA, so it needs `libasound2-dev`.

## Releases

- Pushing a `v*` tag runs `.github/workflows/release.yml`. It runs `go run ./cmd/build` and creates a GitHub release with the binaries, a `checksum` file and generated notes.
- Only nodes with a `RELEASE` file are built. The file is JSON (`{"cgo": bool, "arch": [...]}`), and the default archs are linux amd64, arm and arm64. Node binaries are gzipped (`<node>-linux-<arch>.gz`).
- The CLI (`stampzilla-linux-<arch>`) is not compressed, because older `self-update` versions and the README's install command download it by that name. Keep the asset names stable.
- The `stampzilla` CLI (`install`, `update`, `self-update`) is the only consumer of the release binaries. Users run a CLI older than the release they install (README says to `self-update` first), so a change to how binaries are published must keep working with the previous CLI, or else be noted in README.md.

## Workflow

- Every change goes through a PR from a `feature/...` or `bugfix/...` branch into `master`. A ruleset on `master` requires the `test` check, so pushing directly is rejected.
- Commit subjects are short and imperative (e.g. `Support node@version in stampzilla install and update`), with a body that explains why.
