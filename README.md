# BlueFunda AI

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/bluefunda/bluefunda-ai.svg)](https://pkg.go.dev/github.com/bluefunda/bluefunda-ai)
[![Release](https://img.shields.io/github/v/release/bluefunda/bluefunda-ai)](https://github.com/bluefunda/bluefunda-ai/releases)
[![CI](https://github.com/bluefunda/bluefunda-ai/actions/workflows/ci.yml/badge.svg)](https://github.com/bluefunda/bluefunda-ai/actions/workflows/ci.yml)

**`bai` is an AI pair programmer that lives in your terminal.**

Ask it to fix a test, refactor a package, or explain a codebase — it reads and writes your files, runs shell commands, and works the problem turn by turn until it's done. No browser, no copy-paste, no leaving the terminal.

```bash
curl -fsSL https://bluefunda.com/ai/install.sh | sh
bai login
bai "add table-driven tests for the parser package"
```

That's the whole setup. The installer picks the right binary for your OS, verifies the checksum, and drops `bai` on your `PATH`. After `bai login`, you're working.

---

## Why bai

- **It does the work, not just the talking.** bai edits files and runs commands in your project. You review and approve; it executes.
- **Stays in your flow.** It's a terminal tool. It fits next to git, your editor, and your shell — and into CI.
- **You stay in control.** Every tool call is yours to approve. Use `--auto` when you trust the task, `--worktree` to keep changes isolated, `--print` for a dry run.
- **Tuned for real work.** `--fast` for quick answers, `--think` for hard problems, and automatic context compaction so long sessions don't fall over.
- **Extensible.** Connect tools via MCP (Model Context Protocol), work on SAP ABAP systems with `bai abap`, and manage BlueRequests change requests with `bai requests`.
- **Embeddable.** Drop the agentic loop straight into your own Go programs with the [SDK](#embed-it-go-sdk).

---

## Everyday use

```bash
bai                                   # open an interactive session
bai "why is the build failing?"       # start with a prompt
bai --fast "rename this variable"     # quick, low-latency model
bai --think "design a retry strategy" # extended reasoning for hard problems
bai -m opus "untangle this race"      # Opus: strongest, slowest model
bai --auto "add godoc to all exports" # auto-approve tool calls
bai --worktree "try a risky refactor" # run in an isolated git worktree
bai -c                                # resume your most recent session
bai --remote "add tests for x.go"     # a normal session, also saved to the server (see Remote sessions)
bai teleport <id>                     # continue a saved session anywhere
```

Inside a session, type `/` for slash commands — `/model` to switch models, `/clear` to reset, `/help` for the rest. `Enter` sends, `Ctrl+C` interrupts the current turn (or quits when idle), `Ctrl+D` quits.

Notes to keep across sessions:

- `/remember <text>` adds a dated bullet to `~/.bai/memory.md` (all projects).
- `/remember --project <text>` adds it to `.bai/memory.md` at the repo root.
- `/memory` shows both files' paths and contents, plus the agent's memory entries.

Both files are loaded at the start of every session (the newest 4 KB of each), next to `AGENTS.md` / `.bai/context.md`. A note saved with `/remember` also reaches the running session from its next request on.

### Long tasks in the background: `/agent`

For work that takes long or should go on without you — raising test coverage,
refreshing docs across repos, the same change in many repos — type `/agent`
in a session followed by what you want, in plain words. bai works out the
repos and the kind of job, says what it will start, **asks you to approve**,
and runs it on BlueFunda's servers: you can close the laptop. Each repo gets
a branch and a **pull request** to review and merge; bai shows a notice when
the run ends.

```text
cd ~/src/my-service && bai
> /agent raise unit-test coverage to 90%
> /agent refresh README.md and AGENTS.md
> /agent status

cd ~/src && bai                      # a folder with several repos
> /agent update README and AGENTS.md in api, web and worker
```

Typing without `/agent` keeps working locally, on your machine. One-time
setup: connect your GitHub account with `bai github connect` (or in the CAI
app); runs act as you, on repos you can push to.

From the shell (e.g. in scripts):

```bash
bai agent run --docs                  # README/AGENTS.md for this folder's repo
bai agent run --coverage 90           # tests in rounds until 90% coverage
bai agent run --docs --repo api --repo web   # several repos (folders or owner/name)
bai agent list                        # your runs
bai agent status <id> --watch         # progress per repo, then the PR link
bai agent cancel <id>
```

### Remote sessions: `bai --remote` and `bai teleport`

`bai --remote` is a normal `bai` session on your machine — same tools, same
files, TUI or `-p` — that also saves itself to the server after every turn.
Continue it later on any machine with `bai teleport <id>`. Nothing runs on
the server.

```bash
bai --remote "add tests for merge.go"   # prints: Remote session <id> — continue anywhere: bai teleport <id>
bai --remote                            # an interactive session, saved the same way
bai sessions --remote                   # your saved sessions (and background agent runs)
bai teleport <id>                       # continue it here, from any folder
bai sessions --remote --rm <id>         # delete a saved session
```

- **Saving:** after each turn the conversation, model, repo (its GitHub
  origin), branch, folder and machine are saved, plus whether the branch had
  unpushed commits or uncommitted changes. Already in a normal session? Type
  `/remote` to start saving from there. Upload never blocks the session; a
  failure is shown once and the session stays saved locally.
- **Privacy:** saved sessions are per user and kept 30 days after the last
  save. System context isn't uploaded, results of reading secret files
  (`.env`, `*.pem`, `*.key`, `id_rsa*`, `credentials*`) are replaced, and big
  tool outputs are trimmed.
- **Teleport** finds where to continue: the current folder if it is the
  session's repo (or the session had no repo); otherwise a clone nearby (the
  current folder's parent and children, `~`, `~/src`, `~/code`, `~/projects`,
  `~/dev`, `~/bluefunda`) — it asks first — or a path you give, or it clones
  the repo when you just press Enter. It checks out the session's branch when
  origin has it (refusing uncommitted changes) and opens the conversation where
  it left off; later turns keep saving under the same id. `--chat=false` only
  checks the branch out.
- **Code changes travel through git.** The server keeps the conversation, not
  your files: teleport warns when the other machine had unpushed commits or
  uncommitted changes, so push them there first.
- Teleport also takes a background agent run's id (`bai agent run`): run it
  in a clone of the run's repo to check out its branch and continue from it.

Want the server to do the work instead? `bai agent run "…"` opens a pull
request; `bai agent run --no-pr "…"` pushes a branch only (continue it with
`bai teleport <id>`). Both need `bai github connect` once.

**Scrolling and copying:** scroll the conversation with the mouse wheel, `PgUp`/`PgDn`, or arrow keys. To copy text, hold **Shift** while clicking and dragging — this hands selection back to the terminal when mouse-scroll mode is active.

Scaffold project-level config and conventions once:

```bash
bai init        # creates .bai/ for the current project
```

---

## What's in the box

| Command | What it does |
|---------|--------------|
| `bai [prompt]` | Interactive agentic session with file + shell access |
| `bai login` / `logout` | Sign in / out via browser (OAuth device flow) |
| `bai doctor` | Check configuration and connectivity |
| `bai init` | Scaffold `.bai/` config for a project |
| `bai sessions` | List past sessions; resume with `-c` or `--resume`. `--remote` lists saved remote sessions and agent runs (`--rm <id>` deletes one) |
| `bai --remote ["prompt"]` | A normal session that is also saved to the server after every turn |
| `bai teleport <id>` | Continue a saved session (or a background agent run) on any machine |
| `bai agent` | Background agent runs from the shell: `run`, `list`, `status`, `cancel` |
| `bai github connect` | Connect your GitHub account (needed for remote and background runs) |
| `bai chat` | Manage named chat sessions (list, start, history, title, stop) |
| `bai model list` | List available LLM models |
| `bai mcp` | Connect and manage MCP tool integrations |
| `bai plugins` | Manage plugins |
| `bai billing` | View subscription and plans |
| `bai abap` | SAP ABAP: systems, search, deploy, unit tests, and the ABAP agent (same as the [abaper](abaper/) CLI) |
| `bai requests` | BlueRequests change and release management: change requests, events, A4H sessions, and an MCP server for Claude Code (`bai requests mcp`); uses your `bai login` |
| `bai update` | Update bai to the latest release |
| `bai completion` | Generate shell completions (bash, zsh, fish, PowerShell) |

Useful flags: `--model`, `--fast`, `--think`, `--auto`, `--auto-apply`, `--max-turns`, `--max-budget-usd`, `--dir`, `--add-dir` (repeatable), `--image` (repeatable), `--worktree`, `-c`/`--continue`, `--resume`, `--print`, `--no-tools`, `--remote`, `-o/--output {table,json,quiet}`.

**Images.** Send screenshots and diagrams with a message: press **Ctrl+V**, or **Cmd+V** on macOS (or type `/paste`), to attach the image on the clipboard; it shows as a pill like `▣ image.png  1638×578` in a row above your text (hover a pill and click its × to remove that image, or press Backspace at the start of the input to remove the last one), or mention a file as `@shot.png`, or pass `--image shot.png`. On Linux, pasting needs `wl-paste` (Wayland) or `xclip` (X11). Up to 5 images per message; images over 5 MB are shrunk to fit. The model must be able to read images; on `auto` the request goes to one that can.

### BlueRequests in Claude Code (MCP)

`bai requests mcp` runs BlueRequests as an MCP server over stdio, acting as the user signed in with `bai login`.
It needs nothing else running locally:

```bash
bai login
claude mcp add bluerequests -- bai requests mcp
```

Tools: `list_change_requests`, `get_change_request`, `create_change_request`, `update_change_request`,
`set_change_request_stage`, `list_comments`, `add_comment`, `update_comment`, `list_project_repos`,
`create_issue`, `link_pull_request`, `get_current_user`, and `a4h_session_status` / `_start` / `_extend`.
`create_change_request` also opens the CR's GitHub issue in the project's bound repo (`repo` picks one when
the project has several; `no_issue` skips it). Tools that remove data (`delete_change_request`, `delete_comment`,
`a4h_session_terminate`) are only offered with `--allow-delete`:
`claude mcp add bluerequests -- bai requests mcp --allow-delete`.

---

## Embed it (Go SDK)

Run the full bai agentic loop in-process — no `bai` binary, no subprocess. Bring your own tools.

```go
import "github.com/bluefunda/bluefunda-ai/sdk/agent"

runner := agent.New(agent.Options{
    Model:    "auto",
    MaxTurns: 5,
    OnEvent: func(ev agent.Event) {
        switch ev.Type {
        case "text":     fmt.Print(ev.Text)
        case "tool_use": fmt.Printf("[tool: %s]\n", ev.ToolName)
        case "result":   fmt.Printf("\n--- done (%s) ---\n", ev.StopReason)
        }
    },
})
defer runner.Close()

runner.WithSystemPrompt("You are a concise Go assistant.")
err := runner.Run(ctx, "summarize this repository")
```

Register your own tools via `OnToolCall`, and fall back to `agent.DefaultExecute` for the built-in file and shell ops. The SDK reads credentials from `~/.bai/config.yaml` (written by `bai login`). For cross-language use, the subprocess-based `sdk.Client` is also available.

---

## Install

**macOS / Linux (one-liner)** — installs to `/usr/local/bin` or `~/.local/bin`, verifies SHA256:

```bash
curl -fsSL https://bluefunda.com/ai/install.sh | sh
```

**Homebrew (macOS)**

```bash
brew tap bluefunda/tap && brew install bai
```

**Scoop (Windows)**

```powershell
scoop bucket add bluefunda https://github.com/bluefunda/scoop-bucket
scoop install bluefunda/bai
```

**Debian / Ubuntu** — replace `amd64` with `arm64` as needed:

```bash
curl -sL https://github.com/bluefunda/bluefunda-ai/releases/latest/download/bai_linux_amd64.deb -o bai.deb
sudo dpkg -i bai.deb
```

**RHEL / Fedora / Rocky**

```bash
curl -sL https://github.com/bluefunda/bluefunda-ai/releases/latest/download/bai_linux_amd64.rpm -o bai.rpm
sudo rpm -i bai.rpm
```

**From source** (Go 1.26+)

```bash
go install github.com/bluefunda/bluefunda-ai/cmd/bai@latest
```

Or grab a binary from [Releases](https://github.com/bluefunda/bluefunda-ai/releases).

---

## Configuration

`bai` reads `~/.bai/config.yaml`:

```yaml
gateway: api.bluefunda.com          # API gateway
endpoint: grpc.bluefunda.com:443    # BFF gRPC address
domain: your-tenant.bluefunda.com   # tenant domain
defaults:
  model: auto                       # default model
  output: table                     # default output format
escalation:
  model: opus                       # stronger model to switch to when attempts keep failing (the default)
  enabled: true                     # false turns the automatic switch off
```

**Stronger model after repeated failures.** In an interactive session, when
you say the result still doesn't work twice in a row ("still not working",
"same error", ...) or a turn ends because tool calls kept failing, `bai`
switches the session to the `escalation.model` once and says so. It never
does this when you picked the model with `--model` or `/model`. Set it per
project under `escalation:` in `.bai/settings.yaml`, with
`bai config set escalation.enabled false`, or with
`BAI_ESCALATION_MODEL=off`.

| Environment variable | Description |
|----------------------|-------------|
| `BAI_ACCESS_TOKEN` | Bearer token — skips `bai login` in CI/CD |
| `BAI_GATEWAY` | Override the gateway URL |
| `BAI_BFF` | Override the BFF gRPC address |
| `BAI_MODEL` | Override the default model |
| `BAI_INSTALL_DIR` | Custom install directory for `install.sh` |

### Several repos in one session

Start `bai` in a parent folder (such as `~/src`, with many repos below it) or add repos to a session with `--add-dir <path>` (repeatable). The session overview lists each repo with its branch and changes, and the file tools may work in every added directory. Added directories can also go in a project's `.bai/settings.yaml` (paths relative to that project):

```yaml
additional_dirs:
  - ../shared-lib
  - ../infra
```

An added directory's `.bai/context.md` or `AGENTS.md` is loaded too (first 4 KB); for child repos of a parent folder the overview only names the file, so the agent reads it when it works there.

---

## Development

**Prerequisites:** Go 1.26+, `protoc` (+ `protoc-gen-go`, `protoc-gen-go-grpc`) for proto regen, [goreleaser](https://goreleaser.com/) for releases.

```bash
make build      # build bai and bin/abaper
make test       # tests with race detector
make vet        # go vet
make fmt        # format
make proto      # regenerate protobuf
make snapshot   # release snapshot via goreleaser
```

```
cmd/bai/          bai entry point
abaper/           abaper binary (ABAPer brand) — see abaper/AGENTS.md
internal/
  auth/           OAuth2 device flow (RFC 8628)
  cmd/            Cobra command definitions
  config/         Config loader (~/.bai/config.yaml)
  grpc/           gRPC connection + interceptors
  abap/           SAP ABAP domain (bai abap, abaper)
  requests/       BlueRequests domain (bai requests)
  tools/          Agentic tool implementations
  ui/             Output formatting + Bubble Tea TUI
sdk/agent/        Embeddable in-process agent SDK
api/proto/        Protobuf definitions + generated code
```

Releases are automated via [Release Please](https://github.com/googleapis/release-please) and [GoReleaser](https://goreleaser.com/): merge a `feat:` or `fix:` commit to `main`, then merge the release PR to publish. See [CHANGELOG.md](CHANGELOG.md).

---

## More

- **Contributing:** [CONTRIBUTING.md](CONTRIBUTING.md)
- **Security:** report vulnerabilities via [SECURITY.md](SECURITY.md)
- **SAP / ABAP developers:** see [abaper](abaper/) — the same agent, specialized for ABAP
- **ABAPer in Claude Code:** [abaper-mcp](https://github.com/bluefunda/abaper-mcp) — see [setup](abaper/README.md#abaper-in-claude-code-mcp)
- **Change and release management:** `bai requests` — BlueRequests change requests, events and A4H sessions

## License

Apache 2.0 — see [LICENSE](LICENSE). Copyright © BlueFunda, Inc.
