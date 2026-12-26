# LlamaTTY 0.4.2

### Qwen2.5-Coder 7B compatibility

- Fixed an `invalid shard count` error when selecting or starting a complete, single-file GGUF with `split.count = 0`. You can reuse the existing model file.
- The model picker recognizes the tested `qwen2` architecture. Qwen2.5-Coder 7B Instruct Q4_K_M was verified on an Apple Silicon Mac.
- Added regression tests for model selection and server startup checks. Files with missing tensors, inconsistent shard numbers or truncated weights still fail validation.

[English guide](https://github.com/03kira03/llamatty/blob/v0.4.2/README.md) · [Русское руководство](https://github.com/03kira03/llamatty/blob/v0.4.2/docs/guide.ru.md)

### Download and run

Choose `macos-arm64` for Apple Silicon, `macos-amd64` for Intel Macs, or the Linux or Windows archive for your CPU. The unsigned archives support macOS 13+, Windows 10 and 11, and Linux. Compare the download with `SHA256SUMS`.

Extract the archive and run `./llamatty` or `.\llamatty.exe` in PowerShell. Use **9** for llama-server setup, **2** to select a GGUF, **3** to start and **1** to open chat once the API shows Ready. Only local GGUF weights are supported. Ollama templates and adapter layers are not imported.

The matching source and Go dependencies are in `llamatty-0.4.2-source.zip`. LlamaTTY is licensed under AGPL-3.0-only.

## LlamaTTY 0.4.1

### Model library fixes

- A partial Hugging Face snapshot no longer hides a complete model that shares its first shard. Opening a split model by path keeps the selected snapshot.
- Choosing a GGUF before starting the router serves that file's folder and keeps the rest of the library intact.
- Adding or unlinking folders in separate LlamaTTY windows preserves the other window's changes.
- A managed single-model server can load split files with matching uppercase or mixed-case extensions such as `.GGUF`. Temporary links let llama.cpp read the original weights without copying them.

The API model picker now explains how to return to local files when another server is using the port. See the [Russian guide](https://github.com/03kira03/llamatty/blob/v0.4.1/docs/guide.ru.md).

### Download and run

Choose `macos-arm64` for Apple Silicon, `macos-amd64` for Intel Macs, or the Linux or Windows archive for your CPU. The unsigned archives support macOS 13+, Windows 10 and 11, and Linux. Compare the download with `SHA256SUMS`.

Extract the archive and run `./llamatty` or `.\llamatty.exe` in PowerShell. Use **9** for llama-server setup, **2** to select a GGUF, **3** to start and **1** to open chat once the API shows Ready. Only local GGUF weights are supported. Ollama templates and adapter layers are not imported.

The matching source and Go dependencies are in `llamatty-0.4.1-source.zip`. LlamaTTY is licensed under AGPL-3.0-only.

## LlamaTTY 0.4.0

### One local GGUF library

- Browse GGUF files from Ollama, LM Studio and Hugging Face in the same picker. LlamaTTY reads the original files without copying weights or starting the other apps.
- Press **2 → Enter → F → A** to add a folder and its subfolders. Press **D → Y** to unlink a saved folder while keeping its files. **Esc** returns to the picker and **R** rescans.
- Repeat `--models-dir` for multiple drives. Multiple paths to the same file appear once. For split GGUFs select the first shard.
- The [Russian guide](https://github.com/03kira03/llamatty/blob/v0.4.0/docs/guide.ru.md) now includes the same ASCII menu as the English README. Both guides ship in the archives.

### Download and run

Choose `macos-arm64` for Apple Silicon, `macos-amd64` for Intel Macs, or the Linux or Windows archive for your CPU. The unsigned archives support macOS 13+, Windows 10 and 11, and Linux. Compare the download with `SHA256SUMS`.

Extract the archive and run `./llamatty` or `.\llamatty.exe` in PowerShell. Use **9** for llama-server setup, **2** to select a GGUF, **3** to start and **1** to open chat once the API shows Ready. Only local GGUF weights are supported. Ollama templates and adapter layers are not imported.

The matching source and Go dependencies are in `llamatty-0.4.0-source.zip`. LlamaTTY is licensed under AGPL-3.0-only.

## LlamaTTY 0.3.0

LlamaTTY runs local GGUF chats in a terminal. Choose a model, start llama-server and open chat from one menu.

### What's new

- Highlight a GGUF to see its architecture, parameter count, quantization, trained context, chat template, file size and total system RAM.
- Catch malformed files and missing shards before starting or restarting the server. Warnings let you try unfamiliar architectures.
- Every release now runs chat tests with SmolLM2, Qwen3 and Gemma 3. See the [compatibility table](https://github.com/03kira03/llamatty/blob/v0.3.0/README.md#model-compatibility) for tested configurations and limits.

### Download and run

Choose the archive for your OS and CPU. Apple silicon Macs use `macos-arm64`, Intel Macs use `macos-amd64`, and most Windows and Linux PCs use `amd64`. Builds target macOS 13+, Windows 10 and 11, and Linux. The archives are unsigned. Check your download against `SHA256SUMS`.

Extract the archive and run `./llamatty` in a terminal or `.\llamatty.exe` in PowerShell. The setup menu can locate or install llama-server. Supply your own GGUF model. Choose **2** to inspect it, **3** to start the local server and **1** to open chat once the API is ready.

The matching `llamatty-0.3.0-source.zip` includes the Go dependencies and build script. LlamaTTY is licensed under AGPL-3.0-only.

## LlamaTTY 0.2.0

- Run `llamatty` to open the redesigned terminal menu. Existing llama-tui profiles remain available.
- Discover a local llama-server on startup or install a verified engine with confirmation.
- Navigate the English interface with ASCII artwork, keyboard controls and a compact 80 × 24 layout.
- Tune generation, thinking and a session-only system prompt without restarting inference.
- Configure server address, CPU, GPU, cache precision and server mode. Use server.json for adapters, projectors, tool definitions, server-side MCP and router settings.
- Select an API model, attach local media to compatible chat requests and use dedicated embedding and reranking models.
- Display process RSS and token usage when available.

The default endpoint remains local and starting the engine is a manual action. Function calls are shown for review. No autonomous tool execution is included.
