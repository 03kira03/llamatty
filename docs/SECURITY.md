# Reporting a security issue

Use **Security → Report a vulnerability** on GitHub if private reporting is enabled. Otherwise, open an issue requesting a private contact channel without including sensitive details. Include the affected version, operating system and terminal in your private report. Redact personal paths, prompts, model output and credentials.

## Local trust boundary

Use a trusted `llama-server` executable, its libraries and a model from a trusted source. The UI can send a conversation to a server already listening on the configured endpoint. Check the server identity before attaching files. The default managed API is unauthenticated and bound to loopback. Keep the default unless you have configured a trusted endpoint. For remote requests use HTTPS. The optional LAN listener speaks plain HTTP.

The TUI does not execute generated text or allow the model to request files. The user selects attachments explicitly with `/read`, `/glob` and `/attach`. Review glob patterns and symlinks before sending. The terminal, operating system and backend may independently retain data.

Treat server.json and referenced MCP files as trusted configuration. They can direct requests to another machine or launch third-party programs. Review them before starting the server. Function-call suggestions displayed in the chat do not run automatically.

The optional installer checks pinned GitHub releases against the byte counts and SHA-256 digests in `internal/engine/install.go`. Homebrew handles packages on Intel Macs. Manual engine selection trusts the file you choose.
