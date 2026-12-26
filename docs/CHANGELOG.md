# LlamaTTY 0.3.0

LlamaTTY runs local GGUF chats in a terminal. Choose a model, start llama-server and open chat from one menu.

### What's new

- Highlight a GGUF to see its architecture, parameter count, quantization, trained context, chat template, file size and total system RAM.
- Catch malformed files and missing shards before starting or restarting the server. Warnings let you try unfamiliar architectures.
- Run the optional GitHub Actions chat tests with SmolLM2, Qwen3 and Gemma 3. See the [compatibility table](https://github.com/03kira03/llamatty/blob/v0.3.0/README.md#model-compatibility) for tested configurations and limits.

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
