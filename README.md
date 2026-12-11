# Aviary: the AI Agent Nest

<p align="center"><img src="web/public/logo.png" alt="Aviary logo" width="200" /></p>

<p align="center">
  <a href="https://github.com/lsegal/aviary/releases"><img src="https://img.shields.io/github/v/release/lsegal/aviary?display_name=tag&sort=semver" alt="Release" /></a>
  <a href="https://github.com/lsegal/aviary/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/lsegal/aviary/ci.yml?branch=main&label=tests" alt="Tests" /></a>
  <a href="https://qlty.sh/gh/lsegal/projects/aviary"><img src="https://qlty.sh/gh/lsegal/projects/aviary/coverage.svg" alt="Code Coverage" /></a>
  <a href="https://qlty.sh/gh/lsegal/projects/aviary"><img src="https://qlty.sh/gh/lsegal/projects/aviary/maintainability.svg" alt="Maintainability" /></a>
  <a href="https://github.com/lsegal/aviary/blob/main/LICENSE"><img src="https://img.shields.io/github/license/lsegal/aviary" alt="License" /></a>
</p>

Aviary is where your AI agents live. Hook them up to Slack, Signal, or Discord. Talk by text or voice, give them recurring jobs, turn a chat into a workflow, and let them get on with it. You can run the whole thing from your terminal or a browser tab.

[Website](https://aviary.bot) | Docs: [Getting Started](https://aviary.bot/guide/getting-started) · [Configuration](https://aviary.bot/guide/configuration) · [CLI Reference](https://aviary.bot/reference/cli) · [MCP Tools](https://aviary.bot/reference/mcp/)

---

## Install

### macOS / Linux

#### Homebrew

```shell
brew tap lsegal/aviary https://github.com/lsegal/aviary
brew install aviary
```

The tap works with Homebrew on both macOS and Linux.

#### Manual (cURL)

```shell
curl -fsSL https://github.com/lsegal/aviary/releases/latest/download/install.sh | sh
```

Every release ships this install script. It grabs the latest release binary for your OS and architecture, verifies it against the release's `checksums.txt`, installs it to `~/.local/bin/`, adds that directory to your `PATH`, and then runs `aviary install-skills` to install Aviary's `gh-*` skills (that step needs Node.js for `npx`). Run it again any time to upgrade in place. Don't want the skills? Pass `--skip-skills` (`curl -fsSL https://github.com/lsegal/aviary/releases/latest/download/install.sh | sh -s -- --skip-skills`) or set `AVIARY_SKIP_SKILLS=1`. Use `--version <tag>` or `AVIARY_VERSION` if you want a specific release.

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

Every release ships this install script too. It downloads and verifies the latest release binary, installs it to `~/.local/bin/`, adds that directory to your `PATH`, and then runs `aviary install-skills`. Set `$env:AVIARY_SKIP_SKILLS = 1` to skip the skills, or `$env:AVIARY_VERSION` to install a specific release.

### Docker

```shell
mkdir -p ~/.config/aviary
docker run --rm -it \
  -p 16677:16677 \
  -p 1455:1455 \
  -p 45289:45289 \
  -v ~/.config/aviary:/home/bot/.config/aviary \
  ghcr.io/lsegal/aviary:latest
```

The image runs `aviary serve` by default. With the bind mount above, Aviary keeps its config, TLS certs, and login token in `~/.config/aviary/` on your host.

The Docker image comes with a working Chrome/Chromium browser, so browser tasks just run headless. There's nothing extra to set up.

[Voice message transcription](https://aviary.bot/guide/voice) works in Docker right away, too. The image bundles whisper.cpp's `whisper-cli`, `ffmpeg`, and the whisper `base.en` model, so nothing gets installed or downloaded at runtime.

> Tip: you only need `-p 1455:1455` for OpenAI Codex OAuth and `-p 45289:45289` for Gemini OAuth. Using API keys or other providers? Leave those two port mappings out.

### Binary Release

Grab the latest release for your OS from the [Releases page](https://github.com/lsegal/aviary/releases), drop the binary somewhere on your `$PATH`, and make it executable.

### Go Install

```shell
go install github.com/lsegal/aviary/cmd/aviary@latest
```

---

## Quick Start

```shell
# Start the server
aviary serve

# Set up a provider credential and create your first agent
aviary configure

# Chat with an agent
aviary agent run assistant "Hello!"
```

Then open the control panel at `https://localhost:16677` and log in with the token from `~/.config/aviary/token`.

On Docker? Run one-off CLI commands against the same mounted config directory by overriding the container command:

```shell
docker run --rm -it \
  -v ~/.config/aviary:/home/bot/.config/aviary \
  ghcr.io/lsegal/aviary:latest \
  aviary configure
```

Want the full walkthrough? See the [Getting Started guide](https://aviary.bot/guide/getting-started).

---

## Documentation

| | |
|---|---|
| [Getting Started](https://aviary.bot/guide/getting-started) | Install, first agent, first chat |
| [Configuration](https://aviary.bot/guide/configuration) | `aviary.yaml` walkthrough — providers, agents, channels, tasks |
| [Scheduled Tasks](https://aviary.bot/guide/scheduled-tasks) | Cron and file-watch tasks |
| [Code Loop](https://aviary.bot/guide/projects) | Watch GitHub issues and fix them with CLI providers |
| [Control Panel](https://aviary.bot/guide/control-panel) | Web UI overview |
| [CLI Reference](https://aviary.bot/reference/cli) | All commands and flags |
| [Config Reference](https://aviary.bot/reference/config) | Full `aviary.yaml` schema |
| [MCP Tools](https://aviary.bot/reference/mcp/) | All available MCP tools |

---

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).
