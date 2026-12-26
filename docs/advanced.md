# Advanced settings

Open **C** then **Enter** and press **S** to create `~/.llamatty/server.json`. On Windows the folder is `%USERPROFILE%\.llamatty`. Start from [the default profile](server.example.json). Edit the file with a text editor. Stop any managed server, open **C** again, then press **R**. The TUI checks fields and values before applying edits. Start a local server with **3**. Never use a configuration from an untrusted source.

## Connecting to a server

The `address` field accepts a host and port or a base URL. A trailing `/v1` is optional. The TUI adds endpoint paths itself. Use a server that provides `/health` and `/v1/models`. On an external server **2** lists model IDs. To choose one at startup, set `model_id` to an exact ID.

```json
{
  "address": "https://llama.example.org:443",
  "use_api_key": true,
  "model_id": "my-chat-model"
}
```

Set `LLAMATTY_API_KEY` in the environment of the TUI before enabling `use_api_key`. The client sends a bearer token to the configured endpoint, including during health checks. Keep credentials out of JSON, use a trusted destination and protect the transport with HTTPS. Remote addresses enable client mode. Process controls remain on the host running the server.

For a managed server the default binding is loopback. To listen on all IPv4 interfaces, keep `address` at `http://127.0.0.1:8080`, set `listen_host` to `0.0.0.0` and enable `use_api_key`. IPv6 uses `http://[::1]:8080` and `::`. This exposes a plain HTTP listener to reachable machines. Restrict access with a firewall and use only a trusted network. Every start requires **Y** confirmation. Restore `listen_host` to `""` for local use.

## Local inference

The UI edits `context`, `threads`, `gpu_layers`, `cache_type_k`, `cache_type_v`, `flash_attention` and `mode`. CPU threads default to automatic selection at 0. GPU layers use strings such as `"auto"`, `"all"` or `"0"`. The backend must support your GPU. To keep the KV cache in system memory, set `kv_offload` to false. Quantized caches depend on the architecture and backend. For example, try the following fields in the default profile.

```json
{
  "cache_type_k": "q8_0",
  "cache_type_v": "q8_0",
  "flash_attention": "on",
  "kv_offload": true
}
```

- **LoRA** accepts an array of absolute file paths, e.g. `"lora": ["/models/adapter.gguf"]`. Choose adapters compatible with the loaded base model. The TUI passes them to `--lora` at startup.
- **Media** uses `"mmproj": "/models/mmproj.gguf"` for a compatible multimodal model. For Windows paths use forward slashes or escaped backslashes. In chat type `/attach path`, press Enter, then send a message. The request uses `image_url`, `input_audio` or `input_video`. Accepted extensions are PNG, JPEG, WebP, WAV, MP3, FLAC, OGG, MP4, WebM and MOV. Decoding depends on the backend, build and model.
- **Multiple models** use `"mode": "router"`, `"max_models": 2` and one GGUF folder. The first `--models-dir` is the default. Use `--model` or select a GGUF with **2** before starting to serve its parent directory. Start the router with **3**, then choose an API model with **2**. The router loads models on demand and can keep several resident as memory allows. The TUI operates one active conversation at a time. Avoid global LoRA, mmproj and MCP paths in this mode. See the [upstream directory layout](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md#using-multiple-models).

## Embeddings and reranking

Choose a matching dedicated GGUF, select the mode, start the server and open **1**. Each request uses only the current input.

| Mode | Input | Result |
| --- | --- | --- |
| `embeddings` | One piece of text | Vector size and up to 12 values. Use `/v1/embeddings` for the whole vector |
| `rerank` | Query on the first line, then a document on each following line. Use Ctrl+J | Documents sorted by relevance from `/v1/rerank` |

## Function calling and MCP

Use `tools` for OpenAI-style function definitions. A compatible model may suggest a call. The TUI shows the name and arguments for review. It does not execute calls, pass results back or run an agent loop.

```json
{
  "tools": [
    {
      "type": "function",
      "function": {
        "name": "lookup_book",
        "description": "Look up a book by title",
        "parameters": {
          "type": "object",
          "properties": {"title": {"type": "string"}},
          "required": ["title"]
        }
      }
    }
  ]
}
```

For server-side MCP configuration set `mcp_config` to the absolute path of a trusted [llama-server MCP configuration](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md#mcp-servers). This passes `--mcp-servers-config` to llama-server. The server may launch programs while discovering tools, so the TUI requests confirmation before starting it. The TUI has no standalone MCP client. It does not import server-side MCP tools into chat. Only use MCP software you trust.
