# Environment contract

The Citadel injects these variables into the worker at exec time.
Canonical names live in `protocol.go` (`SessionEnvNames`); every
`UFORGE_*` variable is mirrored as `SCRYFORGE_*` for pre-rename
workers, and workers prefer `UFORGE_*` (`LegacyEnvName`).

## Session env (per-exec, transient)

| Variable | Set by | Worker reads it for |
| --- | --- | --- |
| `UFORGE_CITADEL_WS_URL` | Citadel | WebSocket endpoint (required) |
| `UFORGE_GOLEM_TOKEN` | Citadel | WebSocket auth — short-lived, Quest-bound (required) |
| `UFORGE_QUEST_ID` | Citadel | Quest identity (also `--quest` argv) |
| `UFORGE_BRANCH` | Citadel | Quest branch (also `--branch` argv) |
| `UFORGE_REPOSITORY_ID` | Citadel | Project identity |
| `UFORGE_REPOSITORY_URL` | Citadel | Clone/fetch source |
| `UFORGE_PROMPT` | Citadel | Initial harness prompt |
| `UFORGE_WORKSPACE` | Citadel | Per-Quest checkout directory |
| `UFORGE_STATE_DIR` | Citadel | Harness state directory (outside the checkout) |
| `UFORGE_BASE_COMMIT` | Citadel | Fork/checkpoint base resolution |
| `UFORGE_BASE_BRANCH` | Citadel | Base branch for diffs/checkout |
| `UFORGE_PARENT_WORKSPACE` | Citadel | Fork source checkout (legacy migration) |
| `UFORGE_HARNESS_COMMAND` | Citadel (harness profile) | Harness command to supervise |
| `UFORGE_HARNESS_ARGS` | Citadel (harness profile) | Harness args |
| `UFORGE_HARNESS` | Citadel (harness profile) | Legacy harness name |
| `UFORGE_MODEL` | Citadel (model provider) | Model selection passthrough |
| `UFORGE_MODEL_PROVIDER` | Citadel (model provider) | Provider passthrough |
| `UFORGE_MODEL_PROVIDER_ID` | Citadel (model provider) | Provider identity |
| `UFORGE_TOOLS` | Citadel (Tools registry + Sigil Profile) | Enabled tool names for the session |
| `UFORGE_TOOLS_JSON` | Citadel (Tools registry) | Full tool definitions (name/kind/description/command) |
| `UFORGE_SYSTEM_PROMPT` | Citadel (composed layers) | System-prompt addition |
| `UFORGE_READ_ONLY` | Citadel | Read-only (plan) mode marker |
| `UFORGE_TOOL_POLICIES_JSON` | Citadel (Sigil Profile) | Tool-policy rules (`PolicyRule` list), enforced worker-side |
| `UFORGE_IDLE_TIMEOUT_MINUTES` | Citadel (container-level) | In-container watchdog timeout (0 = disabled) |
| `UFORGE_LOG_LEVEL` | Citadel/operator | Worker log verbosity |

## Adjacent variables (not protocol-owned, but part of the exec env)

These ride the same exec env but are owned by other contracts
(Citadel credential resolution, harness profiles). Listed here so
the full exec surface is visible in one place:

| Variable | Owner | Notes |
| --- | --- | --- |
| `GH_TOKEN` / `GITHUB_TOKEN` | Citadel | Worker's own initial checkout only — **never forwarded to the harness** |
| `GH_CONFIG_DIR` | Citadel | `gh` config dir for interactive logins inside the image |
| `GIT_AUTHOR_*` / `GIT_COMMITTER_*` | Citadel (`ghauth`) | Commit identity forwarded to the harness (identity only, no credential) |
| Model-provider credential (e.g. `ANTHROPIC_API_KEY`) | Citadel | Forwarded to the harness process only; never persisted or logged |

## Container-level env (at creation)

Stamped by the Citadel on the container (project identity only, no
per-session secrets): `UFORGE_REPOSITORY_ID`,
`UFORGE_REPOSITORY_URL`, `UFORGE_BASE_BRANCH`,
`UFORGE_WORKSPACE=/workspace`, `UFORGE_STATE_DIR=/uforge-state`,
`UFORGE_IDLE_TIMEOUT_MINUTES` — plus `SCRYFORGE_*` mirrors.

## Subcommands

The Citadel invokes exactly three worker subcommands:

| Subcommand | Invoked by | Purpose |
| --- | --- | --- |
| `uforge-golem session --quest <id> --branch <branch>` | Citadel, per session | Checkout + WebSocket bridge + harness supervision |
| `uforge-golem watchdog` | Citadel, detached exec at container creation | Idle-timeout enforcement inside the container |
| `uforge-golem supervise [wrapped...]` | Container entrypoint (PID 1) | Wraps the image's own entrypoint/cmd; exits on SIGTERM |

`docker exec` never runs the raw harness — sessions always go
through `session`.
