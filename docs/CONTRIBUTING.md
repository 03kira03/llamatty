# Contributing to LlamaTTY

Project contributions are licensed under [GNU AGPL version 3 only](../LICENSE) (`AGPL-3.0-only`). Preserve applicable third-party notices when contributing code.

Keep the interface keyboard accessible. Check the layout at 80 × 24 and at the minimum size of 38 × 16. Include the operating system, terminal and steps to reproduce when reporting a bug. Remove file paths, chat text and credentials from any examples.

## Development

Use Go 1.24 or newer. The test suite creates local HTTP listeners, runs a temporary server process and exercises the interface through tcell's simulated screen.

```sh
go mod download
go mod verify
go vet ./...
go test -count=1 ./...
go build -trimpath .
```

Format changed Go files with `gofmt`. Where supported, run `go test -race ./...`. Default tests do not require a model. To download and verify all pinned upstream archives in temporary directories, opt in with `LLAMATTY_VERIFY_RELEASES=1 go test -timeout 6m -run '^TestUpstreamArchives$' ./internal/engine`. Recheck every digest and test each supported platform when updating the engine build.

After a UI change, regenerate the README's ASCII menu and the color previews from the simulated 80 × 24 terminal. Run this command from the repository root and review the diff.

```sh
go test ./internal/tui -run '^TestReadmeMenu$' -count=1 -update-previews
```

### Real GGUF generation

On GitHub, open **Actions → GGUF smoke test → Run workflow** and select one runner. The default is Ubuntu. This workflow only runs on request. For a local run on a supported platform, use the following command in a POSIX shell.

```sh
LLAMATTY_GGUF_SMOKE=1 go test -count=1 -v -timeout=8m -run '^TestGGUFChat$' ./internal/tui
```

The test downloads the pinned llama-server archive and [SmolLM2-135M-Instruct Q8_0](https://huggingface.co/lmstudio-community/SmolLM2-135M-Instruct-GGUF/blob/04f7f8a05a8e4bc208e88d11e8c9122be36c2f9b/SmolLM2-135M-Instruct-Q8_0.gguf) (145 MB). It checks both SHA-256 digests and uses temporary directories. The simulated terminal starts a real server on loopback with two CPU threads, opens chat, checks for a nonempty streamed reply, clears the chat and stops the server. It checks the inference path without grading the model's answer.

### Manual checks

Open a UTF-8 terminal with a trusted llama-server and a GGUF available. Check the following before a release.

1. Choose **Open chat** before starting the server. Confirm that it stays stopped.
2. Select a model whose path contains a space. Start it, check status, open chat and send a multiline prompt.
3. Scroll up during a reply, cancel it, and try `/regen`. Return to the menu, reopen chat and check for a blank conversation and the same PID.
4. Restart the server. Open the log, return with Esc and quit. Verify that the process is gone and the terminal contents are restored.
5. Connect to a separately started server. Verify it remains running after exit.
6. Check first launch without an executable. Cancel at the confirmation step. Verify discovery, manual selection, address changes, generation settings and JSON reload.

## Packaging

On macOS with the Apple command line tools, Go and Python 3.9+, run the following from the repository root.

```sh
python3 scripts/release.py
(cd dist && shasum -a 256 -c SHA256SUMS)
```

The script compiles macOS builds with cgo and Linux and Windows builds with cgo disabled. Each binary archive includes the README, menu preview, license and attribution notices. The matching source ZIP includes the Go dependencies and build script. Generated files stay in `dist/`.

## GitHub releases

Maintain the version in `internal/tui/cli.go` and update `docs/CHANGELOG.md` before tagging. Push a matching tag such as `v0.2.0` to run the test matrix and create a draft release using [GitHub CLI](https://cli.github.com/manual/gh_release_create). Review the six binary archives, matching source ZIP, SHA-256 manifest and release notes before publishing. Distribute the source ZIP alongside the binaries. Branch pushes and pull requests run the tests only. Never commit model files or server binaries.
