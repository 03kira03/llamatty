# LlamaTTY

A keyboard-driven terminal interface for [llama.cpp](https://github.com/ggml-org/llama.cpp) on macOS, Linux and Windows. Choose a GGUF model, start the server and chat. Return to the menu to clear the conversation and keep the model loaded.

<!-- menu:start -->
```text
       /| /|     +        __    __    ___    __  ______    _____________  __
      / '  |  .          / /   / /   /   |  /  |/  /   |  /_  __/_  __/\ \/ /
     ( o   |      ,     / /   / /   / /| | / /|_/ / /| |   / /   / /    \  /
      `--. `~~~~~'/    / /___/ /___/ ___ |/ /  / / ___ |  / /   / /     / /
         | .---. |    /_____/_____/_/  |_/_/  /_/_/  |_| /_/   /_/     /_/
         |_|   |_|    v0.2.0   /   llama.cpp found
 +- Local / Context 8192 ------------------------------------ 127.0.0.1:8080 -+
 |  Model    Qwen3-14B-Q6_K.gguf                                              |
 |  Server   Running / PID 4312                                               |
 |  API      Ready / HTTP 200                                                 |
 +- Menu ---------------------------------------------------- RSS 11834 MiB --+
 |  > [1]  Open chat                                                   chat   |
 |    [2]  Choose GGUF model                                         models   |
 |    [3]  Start API server                                           start   |
 |    [4]  Stop API server                                             stop   |
 |    [5]  Restart API server                                       restart   |
 |    [6]  Check server status                                       status   |
 |    [7]  View server log                                              log   |
 |    [8]  Generation settings                                     settings   |
 |    [9]  Engine setup                                              engine   |
 |    [0]  Stop server and exit                                        quit   |
 +----------------------------------------------------------------------------+

  Up/Down Select   Enter Open   [C] Server settings   >
```
<!-- menu:end -->

[Color preview](docs/menu.svg) · [Engine setup](docs/setup.svg) · [Generation](docs/generation.svg) · [Server settings](docs/server.svg) · [Advanced configuration](docs/advanced.md)

## Quick start

1. Extract the **LlamaTTY** archive for your system from this repository's GitHub Releases, or [build it from source](#build-from-source).
2. Run `llamatty` from the extracted directory. It looks for **llama-server**, the executable built by llama.cpp. If no engine or compatible running API is found, the [setup screen](docs/setup.svg) offers an installation, a file or directory picker, a rescan and a way to skip.
3. Put a local **GGUF** chat model in `~/.llamatty/models` or select one with **2** then **O**. The TUI never downloads a model.

| System | Archive suffix |
| --- | --- |
| Windows 10 or 11, x64 | `windows-amd64.zip` |
| Windows on ARM64 | `windows-arm64.zip` |
| Linux, x64 or ARM64 | `linux-amd64.tar.gz` or `linux-arm64.tar.gz` |
| macOS 13+, Apple silicon or Intel | `macos-arm64.tar.gz` or `macos-amd64.tar.gz` |

Open a terminal in the extracted directory and run the command for your system.

**macOS and Linux**

```sh
./llamatty
```

**Windows PowerShell**

```powershell
.\llamatty.exe
```

Press **2** then **Enter** to choose a model, **3** then **Enter** to start the server, and **1** then **Enter** once the API shows **Ready**. Arrow keys and **Enter** work throughout the menu. Use a UTF-8 terminal, preferably at least 80 × 24. Windows Terminal is recommended on Windows.

### Engine setup

**9** opens setup again. Discovery checks a saved executable, the TUI directory, its private engine folder, PATH, the user bin folder, common llama.cpp build directories and platform install locations. A manual selection is saved in `~/.llamatty/server-path`. Set `--server` to override discovery. Keep the executable and its libraries together.

On Apple silicon, Windows x64/ARM64 and Linux x64/ARM64, select Install, check the source and size, then press **Y**. The installer fetches [llama.cpp b13368](https://github.com/ggml-org/llama.cpp/releases/tag/b13368) over HTTPS. It verifies the archive size and SHA-256, extracts the server and libraries into a temporary directory, tests the executable and installs it under `~/.llamatty/engine`. Press **Esc** to cancel. The Linux packages target Ubuntu and the Windows packages use CPU inference. Choose a custom build for other platforms or GPU backends. On Intel Macs, installation uses an existing Homebrew installation and its own package checks.

### Run with an existing server

If a trusted local `llama-server` is already listening at `127.0.0.1:8080`, just run `./llamatty` or `.\llamatty.exe`. Use `--port` to change the port. The menu detects a compatible server through `/health` and `/v1/models` and labels it **External**. You can chat immediately. Manage that process from its original terminal. To use a different address, type **C** and press **Enter**, or run `llamatty --address http://127.0.0.1:8081`. Remote hosts and HTTPS endpoints are client-only. The TUI expects a llama-server API with a health check, model list and the endpoints for the selected mode.

## Controls

| Menu | Action |
| --- | --- |
| `1` or `chat` | Open chat on the running server |
| `2` or `models` | Choose a GGUF. Press **O** for a path or **R** to rescan |
| `3` / `4` / `5` | Start / stop / restart a managed server |
| `6` or `status` | Refresh process and API status |
| `7` or `log` | View the managed server's log. **Esc** returns to the menu |
| `8` or `settings` | [Generation settings](docs/generation.svg) |
| `9` or `engine` | Find, select or install llama-server |
| `C` or `config` | [Server settings](docs/server.svg), API address and JSON reload |
| `0` or `quit` | Stop a managed server and exit |

Stop a single-model server before changing GGUF files. With a running router or external API, **2** selects a model ID for the next request. Opening a chat never starts a server automatically.

| In chat | Action |
| --- | --- |
| **Enter** | Send |
| **Shift+Enter** or **Ctrl+J** | Insert a line break. Use **Ctrl+J** when the terminal sends Shift+Enter as Enter |
| **↑ ↓**, **PgUp PgDn**, mouse wheel | Scroll messages with the header and editor fixed |
| **Home / End** on empty input | Jump to the start / follow the latest reply |
| `/` | Show commands, select with **↑ ↓** and confirm with **Enter** |
| **Ctrl+C** during generation | Cancel the current reply |
| **Esc** | Stop generation, clear the draft, or return to the menu when input is empty |

Use `/regen` to retry the last answer, `/history` to scroll to the first message, `/clear` to discard the conversation, and `/back` or `/exit` to leave chat. The commands `/read notes.txt` and `/glob docs/*.md` attach UTF-8 text to the next message. Paths are relative to the directory you started in. Each selection accepts up to 16 files, with a combined pending attachment limit of 64 KiB.

Use `/attach path` for local images, audio and video. Send a message to include pending files. The TUI retains up to 16 MiB of media per chat and sends it as data URLs. The server and model must support the media type. For example, a text-only Qwen3 model cannot interpret an image.

## Settings

- **8 + Enter** opens generation settings. Use Up/Down to select, Left/Right for small changes and Enter for a precise value. **S** applies and saves. **R** restores draft defaults and **Esc** cancels. Set temperature, Top P, Top K, Min P, repeat penalty, token limit, seed, thinking and a system prompt. The system prompt lasts until you quit the TUI or reset it. Other saved values go to `~/.llamatty/generation.json` and apply on the next request without a restart.
- Thinking depends on the chat template. For models named Huihui Qwen3-14B, the client also appends `/think` or `/no_think` to the outgoing prompt unless it already ends with one. This handles GGUF templates that ignore the thinking flag.
- **C + Enter** opens the API address, context size, CPU threads, GPU layers, KV cache precision, Flash Attention and server mode. Stop a managed server before applying these changes. **S** writes `~/.llamatty/server.json`. Edit that file for [advanced features](docs/advanced.md), then use **C + Enter** and **R** to reload. [Example JSON](docs/server.example.json) contains the defaults.
- The menu reports resident memory (RSS) for a single managed process when available. It excludes separate GPU memory. After a reply the TUI shows the total tokens reported by the API and, for local chat, the configured context capacity.

## Configuration

New installations use `~/.llamatty`. If you already have `~/.llama-tui` and the new folder is absent, LlamaTTY reuses the existing profile, including models and server settings. The previous `LLAMA_TUI_` variables for models, server and API key still work when their `LLAMATTY_` equivalents are unset.

| Flag | Default |
| --- | --- |
| `--server` | `LLAMATTY_SERVER` or automatic discovery |
| `--models-dir` | `LLAMATTY_MODELS` or `~/.llamatty/models` under your home directory |
| `--model` | Select one file and use its parent directory. Otherwise the first discovered GGUF is selected |
| `--ctx` | Configured context size, initially 8192 tokens |
| `--address` | Configured API address, initially `http://127.0.0.1:8080` |
| `--port` | Override the port in the API address |
| `--version` | Show version and target architecture |
| `--license` | Print the license and attribution without opening the TUI |

Model discovery scans one directory. For a split model, select the first shard. Use `--help` for current options.

## Local data and network

- By default the TUI contacts only `127.0.0.1`. Engine discovery is local. Installation requires confirmation and internet access. API requests bypass HTTP proxies and decline redirects. If you choose a remote URL, health checks, model queries, chat and attachments go to that host. A managed server runs with offline mode enabled, one slot, the web UI disabled, and agent mode disabled.
- Messages stay in memory while chat is open. The client sends the current conversation and any attachments to the local API for each reply. Leaving chat drops the conversation and draft. The TUI keeps up to 64 KiB of managed server output in memory and writes no chat or log files.
- Only use a trusted backend and port. Other local programs can access the default unauthenticated API. LAN binding requires a key and confirmation. MCP configuration can start third-party processes. The TUI cannot control a separate server's logging, caches, or network activity. Closing chat does not securely erase process memory.
- The portable archives contain the TUI, documentation and license notices. The optional engine installer runs inside the TUI. Supply your own models. The archives have SHA-256 checksums and no publisher signature.

## Troubleshooting

- **No model listed** — open the picker and press **O** to paste the full path to a `.gguf` file.
- **Server exited** — open **7** for the error. Check library paths, model memory requirements and available context. For a smaller context, try `--ctx 2048`.
- **Unknown server flag** — update llama.cpp. Managed mode uses `--offline`, `--no-webui`, `--no-agent`, `--reasoning off` and `--cors-origins localhost`. Alternatively, run your compatible server separately and use external mode.
- **Port occupied** — choose a free port with `--port 8081`. External mode expects an unauthenticated, single-model API supporting streamed `/v1/chat/completions`.
- **Keyboard shortcuts** — some terminals intercept modified keys. Use **Ctrl+J** for line breaks and **PgUp / PgDn** for scrolling.

## Build from source

Use Go 1.24 or newer. macOS builds with cgo use the Apple command line tools for native Shift+Enter detection.

```sh
go mod download
go test ./...
go build -trimpath -o llamatty .
```

On Windows use `go build -trimpath -o llamatty.exe .`. Default tests use simulated terminals and a local test server. No GGUF or GPU is required. To check a full chat request with a small model, run the optional [GGUF smoke test](docs/CONTRIBUTING.md#real-gguf-generation).

## Project layout

| Path | Purpose |
| --- | --- |
| `main.go` | Command entry point and embedded license |
| `internal/tui/` | Terminal screens, keyboard handling, preferences and API requests |
| `internal/engine/` | Server discovery, installation, process control and GGUF selection |
| `internal/profile/` | Profile paths, environment variables and settings storage |
| `internal/attachment/` | Local text files and media attachments |
| `docs/` | Guides, examples, release notes and previews |
| `scripts/` | Release packaging |
| `.github/workflows/` | Automated builds and tests |

[Contributing](docs/CONTRIBUTING.md) · [Release notes](docs/CHANGELOG.md) · [Security](docs/SECURITY.md)

## License

Copyright (c) 2026 LlamaTTY contributors. You may redistribute and modify LlamaTTY under the [GNU Affero General Public License, version 3 only](LICENSE) (`AGPL-3.0-only`). It comes without warranty. Run `llamatty --license` to read the terms.

The matching source archive, `llamatty-<version>-source.zip`, is available alongside the binaries in each release. It includes the Go dependencies and build script. To build offline with Go installed, extract the archive, enter its top-level directory and run `go build -mod=vendor -trimpath .`.

See [NOTICE](docs/NOTICE) for upstream attribution and `THIRD_PARTY_NOTICES.txt` in the release archives for dependency licenses. The separate [llama.cpp](https://github.com/ggml-org/llama.cpp) backend and GGUF models retain their own licenses.
