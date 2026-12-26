# LlamaTTY 0.2.0

- Run `llamatty` to open the redesigned terminal menu. Existing llama-tui profiles remain available.
- Discover a local llama-server on startup or install a verified engine with confirmation.
- Navigate the English interface with ASCII artwork, keyboard controls and a compact 80 × 24 layout.
- Tune generation, thinking and a session-only system prompt without restarting inference.
- Configure server address, CPU, GPU, cache precision and server mode. Use server.json for adapters, projectors, tool definitions, server-side MCP and router settings.
- Select an API model, attach local media to compatible chat requests and use dedicated embedding and reranking models.
- Display process RSS and token usage when available.

The default endpoint remains local and starting the engine is a manual action. Function calls are shown for review. No autonomous tool execution is included.

Portable builds target macOS, Windows 10 and 11, and Linux on x64 and ARM64. Verify the archive using SHA256SUMS. The accompanying source package `llamatty-0.2.0-source.zip` includes the Go dependencies and build script. Licensed under AGPL-3.0-only.
