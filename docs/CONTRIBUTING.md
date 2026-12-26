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

After a UI change, regenerate the ASCII menu in both the README and the Russian guide and the color previews from the simulated 80 × 24 terminal. Run this command from the repository root and review the diff.

```sh
go test ./internal/tui -run '^TestReadmeMenu$' -count=1 -update-previews
```

### Real GGUF generation

Open **Actions → GGUF smoke test → Run workflow** and choose Ubuntu, macOS or Windows. Each manual run starts three independent CPU jobs on the selected OS. An error in one job leaves the other two running. Release tags run the same checks on Ubuntu. Branch pushes and pull requests run offline fixture tests only.

For all three cases on a supported platform, use a POSIX shell.

```sh
LLAMATTY_GGUF_SMOKE=1 go test -count=1 -v -timeout=16m -run '^TestGGUFChat$' ./internal/tui
```

For just one model, set `LLAMATTY_GGUF_CASE` to `smollm2`, `qwen3` or `gemma3` in the same command.

```sh
LLAMATTY_GGUF_CASE=qwen3 LLAMATTY_GGUF_SMOKE=1 go test -count=1 -v -timeout=8m -run '^TestGGUFChat$' ./internal/tui
```

The [three pinned GGUFs](../README.md#model-compatibility) total about 795 MB plus the engine archive. The tests arrange the downloaded SmolLM2, Qwen3 and Gemma 3 files in temporary LM Studio, Ollama and Hugging Face layouts respectively. The picker must discover the model through that source before generation. The test verifies file lengths and SHA-256 digests and keeps downloads in temporary directories. It checks each architecture and embedded template, selects the file in a simulated terminal, starts a loopback server and requires nonempty streamed assistant output. It then verifies chat cleanup and server shutdown. This measures basic text generation only. No local user model or chat history is uploaded.

When changing the matrix, keep the case IDs in `.github/workflows/gguf.yml` and `internal/tui/gguf_live_test.go` in sync. Record the exact file and runner used for new results in the README.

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

The script compiles macOS builds with cgo and Linux and Windows builds with cgo disabled. Each binary archive includes the README, Russian guide, menu preview, license and attribution notices. The matching source ZIP includes the Go dependencies and build script. Generated files stay in `dist/`.

## GitHub releases

Review the version in `internal/tui/cli.go` and the current section of `docs/CHANGELOG.md` before tagging. **Pushing a matching version tag such as `v0.3.0` authorizes automatic publication.** Regular branch pushes, pull requests and manual test runs cannot publish releases.

The tag workflow tests macOS, Linux and Windows and runs all three GGUF chat cases. The macOS test runner also builds the six portable archives, source ZIP and `SHA256SUMS`. Only the publish job has write access. It waits for every test, checks the tag and checksums, creates a draft and compares each uploaded file with the build output before making the release public.

If a test fails, inspect the logs and retry transient failures in Actions. If a draft exists after an upload error, review it before retrying. Do not move a released tag or commit model files or server binaries.
