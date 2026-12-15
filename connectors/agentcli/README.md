# OpenCode and Pi ConnectOps

`connectops-agent-opencode` and `connectops-agent-pi` provide one-turn Workflow Agent sessions. Use the `opencode-prompt` or `pi-prompt` operation for tool-free prompts. The corresponding `-exec` operations enable workspace tools in a fresh writable container workspace.

Build `./cmd/connectops-agent` for the configured execution host and build `connectors/agentcli/Dockerfile` on that host. Both declarations use the same binary and image. Set `spec.config.binary` to the binary path and `spec.config.chrootImage` to the installed image reference. Set `spec.remote.provider` if execution is on a machine Provider. Register each ConnectorOps and its matching ConnectorScheme.

A Workflow Agent selects a Provider through `spec.defaultProvider`. Assign the Provider's `spec.connector` to its ConnectorOps and its `spec.auth.secret.source` to a secret reference. The supplied declarations use `bearer`. With this scheme, the Provider needs a raw API key, a trusted OpenAI-compatible HTTPS `spec.config.baseUrl`, and a model ID in `spec.config.defaultModel` or on the Workflow node. For native CLI credentials, change `spec.config.agentAuthScheme` on the ConnectorOps and `spec.auth.scheme` on its Provider to `opencode-auth-file` or `pi-auth-file` as appropriate and reference that CLI's JSON authorization file.

Each invocation has a separate, ephemeral home and workspace. Execute operations accept the existing `gitCredentials` and `kubeconfig` Provider credential files. Include `kubectl` in your worker image if the workflow needs it. Repository checkout and persistence of workspace files require separate workflow steps.
