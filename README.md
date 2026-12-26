# LlamaTTY

[Руководство на русском](docs/guide.ru.md)

A keyboard-driven terminal interface for [llama.cpp](https://github.com/ggml-org/llama.cpp) on macOS, Linux and Windows. Choose a GGUF model, start the server and chat. Return to the menu to clear the conversation and keep the model loaded.

<!-- menu:start -->
```text
       /| /|     +        __    __    ___    __  ______    _____________  __
      / '  |  .          / /   / /   /   |  /  |/  /   |  /_  __/_  __/\ \/ /
     ( o   |      ,     / /   / /   / /| | / /|_/ / /| |   / /   / /    \  /
      `--. `~~~~~'/    / /___/ /___/ ___ |/ /  / / ___ |  / /   / /     / /
         | .---. |    /_____/_____/_/  |_/_/  /_/_/  |_| /_/   /_/     /_/
         |_|   |_|    v0.4.2   /   llama.cpp found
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
3. Open **2 → Enter** to browse the [model library](#model-library). LlamaTTY finds local GGUFs from Ollama, LM Studio and Hugging Face. Press **F → A** to add a folder, or **O** to open one file. The TUI never downloads a model.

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

If a trusted local `llama-server` is already listening at `127.0.0.1:8080`, just run `./llamatty` or `.\llamatty.exe`. Use `--port` to change the port. The menu detects a compatible server through `/health` and `/v1/models` and labels it **External**. You can chat immediately. In this mode **2** lists API models and **4** cannot stop the external process. To see local files, stop the server where you launched it and press **6**, then **2**. You can also use a free port. To use a different address, type **C** and press **Enter**, or run `llamatty --address http://127.0.0.1:8081`. Remote hosts and HTTPS endpoints are client-only. The TUI expects a llama-server API with a health check, model list and the endpoints for the selected mode.

## Model library

LlamaTTY searches local folders in the background on startup and when you open **2 → Enter**. The [model picker](docs/compatibility.svg) shows the source, the model name and the selected folder. Press **R** to rescan after a download. The server opens the original file in place. The other applications can stay closed.

| Source | Locations and formats |
| --- | --- |
| Local | `~/.llamatty/models` by default, plus saved folders and their subfolders |
| [Ollama](https://docs.ollama.com/faq#where-are-models-stored) | `OLLAMA_MODELS` or `~/.ollama/models`, also the Linux service directory `/usr/share/ollama/.ollama/models` by default. Local manifests supply names such as `qwen3:4b`. Only GGUF model layers are used |
| [LM Studio](https://lmstudio.ai/docs/app/advanced/import-model) | `~/.lmstudio/models` and the older `~/.cache/lm-studio/models` |
| [Hugging Face](https://huggingface.co/docs/huggingface_hub/guides/manage-cache) | GGUF snapshots in `~/.cache/huggingface/hub`. Honors `HF_HUB_CACHE`, `HUGGINGFACE_HUB_CACHE`, `HF_HOME` and `XDG_CACHE_HOME` in that order |

**Manage folders.** Stop a managed single-model server first. Open **2 → Enter → F**, press **A**, paste a folder path and press **Enter**. Repeat for other drives or custom caches. For a relocated Ollama store, add the parent of `manifests` and `blobs`. To unlink a saved folder, select it and press **D → Y**. Press **Esc** to refresh the picker. LlamaTTY saves paths in `folders.json` in your profile. Each edit applies to the latest list, even with multiple windows open. If another window is writing, retry the edit. Unlinking never deletes files. A file may still be visible through another root.

For one session you can supply multiple search roots on the command line.

```sh
./llamatty --models-dir "$HOME/Models" --models-dir "/Volumes/SSD/LLMs"
```

Search includes nested directories, links to files and links used as search roots. Directory links inside a tree are skipped to avoid cycles. Links to the same single-file model appear once. Split models keep separate entries for each snapshot because the other shards can differ. Select the first shard and keep the extension consistent across all parts. For uppercase extensions such as `.GGUF`, a managed single-model server uses temporary links when necessary. Ollama templates, settings and adapters are not imported. Cloud-only models, MLX weights and Safetensors require another runtime or conversion.

## Model compatibility

Open **2** and move the highlight with the arrow keys. The [GGUF compatibility panel](docs/compatibility.svg) reads the file on disk without starting a server or loading weights into the model runtime. Press **Enter** to select the highlighted model. For a file outside the list, press **O**, paste its path, press **Enter** to inspect and **Enter** again to select. Press **R** to rescan after replacing a file.

| Model tested | GGUF architecture | Quantization | Size | Local chat on macOS ARM64 | GitHub Actions case |
| --- | --- | --- | ---: | --- | --- |
| [SmolLM2 135M Instruct](https://huggingface.co/lmstudio-community/SmolLM2-135M-Instruct-GGUF/blob/04f7f8a05a8e4bc208e88d11e8c9122be36c2f9b/SmolLM2-135M-Instruct-Q8_0.gguf) | `llama` | Q8_0 | 138 MiB | Passed | `smollm2` |
| [Qwen3 0.6B](https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/blob/50968a4468ef4233ed78cd7c3de230dd1d61a56b/Qwen3-0.6B-Q4_K_M.gguf) | `qwen3` | Q4_K_M | 378 MiB | Passed | `qwen3` |
| [Gemma 3 270M IT](https://huggingface.co/unsloth/gemma-3-270m-it-GGUF/blob/c90975dbd40c0c7b275fefaae758c3415c906238/gemma-3-270m-it-Q4_K_M.gguf) | `gemma3` | Q4_K_M | 241 MiB | Passed | `gemma3` |
| [Qwen2.5-Coder 7B Instruct](https://huggingface.co/Qwen/Qwen2.5-Coder-7B-Instruct-GGUF/blob/13fb94bfda8c8cf22497dc57b78f391a9acb426a/qwen2.5-coder-7b-instruct-q4_k_m.gguf) | `qwen2` | Q4_K_M | 4.36 GiB | Passed | Local only |
| Huihui Qwen3 14B Abliterated v2 | `qwen3` | Q6_K | 11.3 GiB | Passed with a template warning | Local only |

The first three files produced streamed chat output on macOS ARM64 and [Ubuntu x64](https://github.com/03kira03/llamatty/actions/runs/51961909833) with llama-server **b13368**, two CPU threads, zero GPU layers and a 512-token context. Qwen2.5-Coder 7B used a 2048-token context and Huihui Qwen3 14B used an 8192-token context, both with automatic GPU offload. Results apply to these files and settings. Release tags run the [three-model workflow](docs/CONTRIBUTING.md#real-gguf-generation) automatically. You can also run it under **Actions**. It checks generation without scoring answer quality.

- **File checks passed** means the little-endian GGUF v2/v3 headers and tensor descriptors passed the local checks. The panel shows parameter count, quantization, file size, configured and trained context lengths, embedded chat template, total system RAM and configured GPU layers.
- **Review** flags an untested chat architecture, an unknown layout, a missing template, a context above the training length or weights at least as large as system RAM. You can still select the model. The backend may supply a fallback chat template. Leave room for the KV cache and other applications. Total RAM does not measure free memory or VRAM.
- **Cannot use this file** blocks invalid headers, detected truncation, adapters, projectors and incomplete split models. Select the first shard (`-00001-of-00002.gguf`) with all parts in the same folder. The server worker repeats file checks before starting or restarting a managed single-model server.

Some standalone GGUFs, including the Qwen2.5-Coder 7B file above, declare `split.count = 0`. LlamaTTY accepts an unnumbered file with a zero shard index when the declared total matches the number of tensors in the file.

Only a real load and request establish whether a particular llama.cpp build and device can run the model. External APIs and running routers expose model IDs without local file checks. Embeddings, reranking, vision, audio and tool use require their own compatible models and are outside the chat test.

## Controls

| Menu | Action |
| --- | --- |
| `1` or `chat` | Open chat on the running server |
| `2` or `models` | Choose a GGUF. **F** manages folders, **O** opens a file and **R** rescans |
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
| `--models-dir` | Repeatable. Replaces `LLAMATTY_MODELS` or the default `~/.llamatty/models`. Separate environment paths with `:` on macOS/Linux or `;` on Windows |
| `--model` | Select one file and use its parent directory. Otherwise the first discovered GGUF is selected |
| `--ctx` | Configured context size, initially 8192 tokens |
| `--address` | Configured API address, initially `http://127.0.0.1:8080` |
| `--port` | Override the port in the API address |
| `--version` | Show version and target architecture |
| `--license` | Print the license and attribution without opening the TUI |

Saved folders and automatic sources are included alongside the command-line roots. The llama.cpp router serves one folder. It defaults to the first `--models-dir` or the parent of `--model`. Choose a GGUF with **2** before starting to serve its folder instead. Use chat mode for extensionless Ollama blobs. With a running router or external server, **2** displays API model IDs. Use `--help` for current options.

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

On Windows use `go build -trimpath -o llamatty.exe .`. Default tests use simulated terminals, synthetic headers and a local test server. No model download or GPU is required. For real CPU generation, run the optional [GGUF smoke test](docs/CONTRIBUTING.md#real-gguf-generation).

## Project layout

| Path | Purpose |
| --- | --- |
| `main.go` | Command entry point and embedded license |
| `internal/tui/` | Terminal screens, keyboard handling, preferences and API requests |
| `internal/engine/` | Server discovery, installation, process control and GGUF inspection |
| `internal/testgguf/` | Synthetic files for offline compatibility checks |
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
