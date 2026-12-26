# uforge-worker-protocol

The versioned wire protocol between [The Citadel](https://github.com/uForge-dev/uforge)
(the uForge control plane) and Golem worker implementations
(reference: [uforge-worker-docker](https://github.com/uForge-dev/uforge-worker-docker)).

Think of it as the **contract every Golem speaks**: how a worker
checks out a branch, streams what the coding harness is doing, asks
the operator a question, and receives steering back — without either
side knowing the other's internals.

## The shape of it

```mermaid
flowchart LR
    subgraph citadel["The Citadel (uforge)"]
        C["Control plane<br/>decides everything"]
    end
    subgraph proto["uforge-worker-protocol (this repo)"]
        P["Frames · env contract<br/>ProtocolVersion"]
    end
    subgraph workers["Worker implementations"]
        W1["uforge-worker-docker<br/>(reference Docker worker)"]
        W2["future: Kubernetes · ECS · third-party"]
    end
    C -->|"imports"| P
    W1 -->|"imports"| P
    W2 -->|"imports"| P
    C <-->|"WebSocket frames"| W1
    C <-->|"WebSocket frames"| W2
```

- **The Citadel decides; the worker executes.** Scheduling, state,
  credentials, and every operator surface live Citadel-side. The
  worker checks out, supervises the harness, and reports.
- **Neither side imports the other.** Both depend on this module
  (pinned in `go.mod`). A new worker implementation is a new repo
  that imports this contract — no Citadel changes needed.
- **Additive tolerance.** Unknown frame types are rejected, unknown
  env vars ignored. Compatibility is governed by semantic
  versioning (`ProtocolVersion`): MAJOR = breaking, MINOR =
  additive, PATCH = docs only.

## What's in the contract

- **Frames** — flat JSON over the Golem WebSocket: `LOG`,
  `TOOL_START`/`TOOL_END`, `TURN_START`/`TURN_END`,
  `INPUT_REQUIRED`, `COMPLETED`, `ERROR` (worker → Citadel) and
  `STEER_INPUT`, `INTERRUPT`, `ABORT` (Citadel → worker), with
  encode/decode and validation.
- **Session env** — the canonical `UFORGE_*` variables injected at
  exec time (`SessionEnvNames`), plus the `SCRYFORGE_*` legacy
  mirror helper.
- **Tool-policy wire types** — `PolicyRule` and the allow/ask/deny
  actions carried by `UFORGE_TOOL_POLICIES_JSON`.
- **`ProtocolVersion`** — semantic version, currently **0.0.1** (pre-1.0: breaking design changes expected; see [`docs/VERSIONING.md`](./docs/VERSIONING.md)).

## Documentation

| Document | What it covers |
| --- | --- |
| [`docs/PROTOCOL.md`](./docs/PROTOCOL.md) | Principles, transport, lifecycle, versioning summary |
| [`docs/FRAMES.md`](./docs/FRAMES.md) | Every frame type, direction, and field |
| [`docs/ENVIRONMENT.md`](./docs/ENVIRONMENT.md) | Every session env var and worker subcommand |
| [`docs/VERSIONING.md`](./docs/VERSIONING.md) | Bump rules, compatibility obligations, changelog |

The runtime integration narrative (mounts, injection, credentials,
failure modes) lives in
[`uforge-worker-docker/docs/INTEGRATION.md`](https://github.com/uForge-dev/uforge-worker-docker/blob/main/docs/INTEGRATION.md).

## Usage

```go
import "github.com/uForge-dev/uforge-worker-protocol"

frame := protocol.Frame{Type: protocol.LogEvent, QuestID: id, Timestamp: ts, Line: "hi"}
data, err := protocol.EncodeFrame(frame)
```

## Development

```bash
make test   # go test ./...
make vet    # go vet ./...
```

Consumers pin this module in `go.mod` at a released version
(`v0.0.1`+; a temporary `replace` to a sibling checkout is for
protocol development only). A Citadel release
that changes the protocol notes the minimum protocol version in its
release notes.

## How to release a new version

**Automated (recommended):** Actions → *Release* → *Run workflow* →
pick the bump type (`patch` / `minor` / `major`). The workflow bumps
`ProtocolVersion`, adds a dated changelog heading, commits, tags
`vX.Y.Z`, pushes, and creates the GitHub Release. Afterwards, fill
in the changelog entry it left as a TODO.

**Manual:**

1. Make the wire change and sync the docs (see the checklist in
   [`AGENTS.md`](./AGENTS.md)).
2. Bump `ProtocolVersion` in `protocol.go` (MAJOR = breaking,
   MINOR = additive, PATCH = docs-only) and add a changelog entry
   in [`docs/VERSIONING.md`](./docs/VERSIONING.md).
3. Verify locally: `make test && make vet`.
4. Commit, then tag and push — the tag must match the constant
   (the release workflow enforces this):

   ```bash
   git tag v0.0.2   # must equal ProtocolVersion, with the v prefix
   git push origin main v0.0.2
   ```

5. The [release workflow](./.github/workflows/release.yml) validates
   the tag, runs the tests, and creates a GitHub Release.
6. Bump the pin in consumers (`uforge`, `uforge-worker-docker`):
   `go get github.com/uForge-dev/uforge-worker-protocol@v0.0.2`,
   then `go mod tidy` and run their tests.
