# Getting Started

This guide walks you through installing Aviary, starting the server, and creating your first agent.

## Prerequisites

- **macOS or Linux** — native support. **Windows** — supported via WSL2 or natively with Go 1.22+.
- A model provider API key (Anthropic, OpenAI, Gemini, or GitHub Copilot) _or_ an account eligible for OAuth login. Gemini OAuth (Google sign-in, `google-gemini/*` models) needs a Gemini Code Assist **Enterprise** account; with a personal Google account, use a Gemini API key (`google/*` models) or the `agy` CLI.

## Install

### macOS / Linux

#### Homebrew

```bash
brew tap lsegal/aviary https://github.com/lsegal/aviary
brew install aviary
```

This tap works with Homebrew on macOS and Linux.

#### Manual (cURL)

```bash
curl -fsSL https://github.com/lsegal/aviary/releases/latest/download/install.sh | sh
```

The install script is published with every release. It downloads the latest release binary for your OS and architecture, verifies it against the release's `checksums.txt`, installs it to `~/.local/bin/`, adds that directory to your `PATH`, and then runs `aviary install-skills` to install Aviary's `gh-*` skills (this step needs Node.js for `npx`). Re-running it upgrades in place. Pass `--skip-skills` (`curl -fsSL https://github.com/lsegal/aviary/releases/latest/download/install.sh | sh -s -- --skip-skills`) or set `AVIARY_SKIP_SKILLS=1` to skip the skills, and `--version <tag>` or `AVIARY_VERSION` to install a specific release.

### Windows

#### Scoop

```powershell
scoop bucket add aviary https://github.com/lsegal/aviary
scoop install aviary/aviary
```

Scoop installs Aviary into Scoop's managed package directory and shims `aviary.exe` onto your `PATH`.

#### Manual (PowerShell)

```powershell
irm https://github.com/lsegal/aviary/releases/latest/download/install.ps1 | iex
```

The install script is published with every release. It downloads and verifies the latest release binary, installs it to `~/.local/bin/`, adds that directory to your `PATH`, and then runs `aviary install-skills`. Set `$env:AVIARY_SKIP_SKILLS = 1` to skip the skills, or `$env:AVIARY_VERSION` to install a specific release.

### Docker

```bash
mkdir -p ~/.config/aviary
docker run --rm -it \
  -p 16677:16677 \
  -p 1455:1455 \
  -p 45289:45289 \
  -v ~/.config/aviary:/home/bot/.config/aviary \
  ghcr.io/lsegal/aviary:latest
```

The image runs `aviary serve` by default. The bind mount keeps your config, TLS certs, and login token on the host in `~/.config/aviary/`. Without a mount, they live in a Docker volume for the container.

The container serves HTTPS by default. On first start it generates a self-signed certificate unique to that container in `~/.config/aviary/certs/` (in the mounted directory or volume) and reuses it on later starts; the image itself contains no key. The certificate covers `localhost`, `127.0.0.1`, and `::1`. Add the names you reach the container by, such as the host's LAN address, with `AVIARY_CONFIG_SERVER_TLS_SANS`:

```bash
docker run --rm -it \
  -p 16677:16677 \
  -e AVIARY_CONFIG_SERVER_TLS_SANS=aviary.lan,192.168.1.20 \
  -v ~/.config/aviary:/home/bot/.config/aviary \
  ghcr.io/lsegal/aviary:latest
```

To serve your own certificate, mount it and set its paths:

```bash
  -v /path/to/certs:/certs:ro \
  -e AVIARY_CONFIG_SERVER_TLS_CERT=/certs/cert.pem \
  -e AVIARY_CONFIG_SERVER_TLS_KEY=/certs/key.pem \
```

Behind a reverse proxy that terminates TLS, serve plain HTTP with `-e AVIARY_CONFIG_SERVER_NO_TLS=true`. The image's healthcheck checks `/api/health` over HTTPS or HTTP, so it passes in both modes. See [TLS Certificates](/guide/operations#tls-certificates) for all TLS settings and how to trust the certificate.

The Docker image also bundles a working Chrome/Chromium browser, so Aviary can run browser tasks in headless mode out of the box.

[Voice message transcription](./voice.md) works out of the box too: the image includes whisper.cpp's `whisper-cli`, `ffmpeg`, and the whisper `base.en` model, so nothing is installed or downloaded at runtime.

::: tip
`-p 1455:1455` is only needed for OpenAI Codex OAuth, and `-p 45289:45289` is only needed for Gemini OAuth, which needs a Gemini Code Assist Enterprise account. If you are using API keys or other providers, you can omit those extra port mappings.
:::

### Binary Release

Download the latest release for your platform from the [Releases page](https://github.com/lsegal/aviary/releases), place the binary in your `$PATH`, and make it executable.

### Go Install

```bash
go install github.com/lsegal/aviary/cmd/aviary@latest
```

## Start the Server

```bash
aviary serve
```

The server starts on `https://localhost:16677` by default. It generates a self-signed TLS certificate on first run and stores it in `~/.config/aviary/certs/`; see [TLS Certificates](/guide/operations#tls-certificates). The port and TLS settings can be changed in `aviary.yaml` — see the [Configuration guide](/guide/configuration).

If you are using Docker, the `docker run` command above already starts the server. To run CLI commands against the same config directory, override the container command:

```bash
docker run --rm -it \
  -v ~/.config/aviary:/home/bot/.config/aviary \
  ghcr.io/lsegal/aviary:latest \
  aviary configure
```

Verify the server is running:

```bash
aviary service status
```

## Open the Control Panel

Navigate to `https://localhost:16677` in your browser. Accept the self-signed certificate warning (it is local-only and generated fresh per installation).

The login screen asks for an **access token**. The token is stored at:

```
~/.config/aviary/token
```

Copy the token from that file and paste it into the login field.

## Store a Provider Credential

Before creating an agent you need at least one provider credential.

**Option 1 — Interactive wizard (recommended)**

```bash
aviary configure providers
```

Select a provider, then choose between API key entry or OAuth sign-in (GitHub Copilot offers a Personal Access Token or GitHub's device flow). Sign-in runs the same flow as `aviary auth login <provider>`: it shows the sign-in URL (or device code) in the terminal, opens your browser where it can, and stores a refreshable token. The wizard stores the credential and updates `aviary.yaml` automatically.

**Option 2 — Control panel**

1. In the control panel, open the gear menu at the bottom left of the sidebar, choose **Settings**, then the **Providers & Authentication** tab.
2. Click **Log in with Anthropic** (or the provider of your choice).
3. Complete the sign-in flow in the browser tab that opens.
4. Return to the control panel — the provider should show as connected.

**Option 3 — CLI directly**

```bash
aviary auth set anthropic:default sk-ant-...
```

Then reference the credential in `aviary.yaml` using the `auth:<key>` format:

```yaml
models:
  providers:
    anthropic:
      auth: auth:anthropic:default
```

Credentials stored via OAuth use the name `<provider>:oauth`; those set manually use whatever name you give them (e.g. `anthropic:default`). The `auth:` prefix in the YAML value tells Aviary to look up the credential by name rather than treating the string as a literal key.

## Create Your First Agent

**Option 1 — Interactive wizard**

```bash
aviary configure agents
```

Choose **Add agent**, enter a name and model, and save. The wizard writes the agent to `aviary.yaml` immediately.

Renaming an agent there moves its data directory (`agents/<name>/`, with its memory, chats and notes) to the new name, as the control panel does. Pressing `d` on an agent asks for confirmation first; Space toggles **Delete session data and files**, which is off by default, so the agent's data stays on disk unless you turn it on.

**Option 2 — Control panel**

Until you have configured an agent of your own, the control panel opens the setup wizard first, whichever page you land on. The built-in Code Loop agent (`projects`) does not count. **Skip for now** on the first screen opens the control panel without an agent for the rest of the browser session.

1. **Pick a provider.** Choose Anthropic, OpenAI, Google (Gemini), GitHub Copilot, Meta (Muse), vLLM, or Ollama, then click **Continue**. A provider whose credential is already stored, such as an OAuth sign-in or an API key, shows **signed in** or **key set**. Picking it skips the credentials step and goes straight to step 3, with that provider's default model filled in.
2. **Connect credentials.** Sign in with the provider, where it offers sign-in, or paste an API key, then click **Continue**. Sign-in flows end with **I've authorized - Continue** instead.
   - **vLLM and Ollama** ask for a **Base URI** instead of a required key. It is pre-filled with the local default (`http://127.0.0.1:8000` for vLLM, `http://127.0.0.1:11434` for Ollama) or with the `base_uri` already in `aviary.yaml`. Aviary uses the server's OpenAI-compatible API and appends `/v1` when needed. When the field loses focus, or when you click the **Test endpoint** check button beside it, the wizard lists `/v1/models` on that endpoint and shows whether it connected. The bearer token below it is optional.
     - **Continue**, and Enter in either field, stays disabled while the endpoint check is running or after it fails. If the endpoint was not just verified, the wizard checks it again before saving. When that check fails, nothing is written to `aviary.yaml`, a working `base_uri` already there is kept, and the error stays on screen.
     - Editing the **Base URI** clears the agent model that was filled in from the old endpoint. The next successful check fills in a model from the new endpoint.
     - When the provider already has an `auth` reference in `models.providers.<id>.auth`, the **API Key** field shows a note such as "Key set (auth:ollama:default). Leave blank to keep it." Leaving the API key / bearer token blank keeps that reference; typing a new key replaces it.
3. **Create your first agent.** Enter the **Agent name**, choose a **Model**, and optionally add **Fallbacks**, which Aviary tries in order when the primary model is unavailable. For vLLM and Ollama, the model list holds the models discovered from the endpoint; **Refresh models** fetches it again. Click **Create agent**. This saves the agent to `aviary.yaml`; there is no separate save.
4. **You're all set!** Choose **Start chatting** to open the new agent's chat, or **Explore settings** to open its settings, where you can add tasks and channels.

The wizard accepts only names made of lowercase letters, numbers, and hyphens, such as `assistant` or `my-agent-2`, and rejects a name that another agent already uses. Agents created elsewhere, in `aviary.yaml` or the agent settings, only need a non-empty, unique name without `/`. An agent named `projects` replaces the built-in Code Loop agent behind the board's prompt chat, so pick another name unless you mean to replace it.

**Option 3 — Edit `aviary.yaml` directly**

```yaml
models:
  providers:
    anthropic:
      auth: auth:anthropic:default
  defaults:
    model: anthropic/claude-sonnet-4-6

agents:
  - name: assistant
    memory: private
```

The server picks up config changes automatically — no restart needed.

## Start a Chat Session

1. Open **Chat** in the control panel.
2. Select your agent from the agent tabs.
3. Type a message and press Enter.

The agent responds in real time. Sessions are persisted automatically; they appear in the session list the next time you open the chat.

If you want to talk to the agent over Slack, Discord, or Signal instead of the built-in chat view, skip ahead to the [Channels guide](/guide/channels).

## Connect via MCP

Any MCP-compatible client can connect directly to the Aviary server:

- **Endpoint:** `https://localhost:16677/mcp`
- **Auth:** Bearer token from `~/.config/aviary/token`

In Claude Code, add a remote MCP server pointing to that endpoint. Once connected, `agent_run` and the full tool catalog are available to the LLM.

## Next Steps

- [Configuration](/guide/configuration) — full `aviary.yaml` reference walkthrough
- [Channels](/guide/channels) — skip here for Slack, Discord, and Signal setup
- [Security & Permissions](/guide/security-permissions) — hardening guidance for agents, the server, and the host machine
- [Scheduled Tasks](/guide/scheduled-tasks) — automate recurring agent work
- [MCP Tool Reference](/reference/mcp/) — all available tools
