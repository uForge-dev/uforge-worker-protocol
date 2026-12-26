# The uForge Golem Protocol — Reference

The wire contract between **The Citadel** (the uForge control plane)
and **Golem worker implementations** (the reference one lives in
[`uforge-worker-docker`](https://github.com/uForge-dev/uforge-worker-docker);
future implementations — Kubernetes, ECS, third-party — speak the
same protocol).

This document is the human-readable reference. The Go module
(`protocol.go`) is the machine-readable source of truth; where the
two disagree, the code wins and this document must be fixed in the
same change (see `AGENTS.md`, "Documentation sync").

## Principles

1. **One contract, two implementations.** The Citadel and every
   worker import this module. Neither imports the other.
2. **Decisions Citadel-side, execution worker-side.** The worker
   executes what the Citadel injects and reports what the harness
   did. It never decides what work to do.
3. **Additive tolerance.** Unknown frame types are rejected;
   unknown env vars are ignored; missing optional fields default.
   Compatibility is behavioral, governed by `ProtocolVersion`.
4. **No secrets on the wire beyond the session.** The only
   credential in the protocol itself is the short-lived,
   Quest-bound Golem token. Model/GitHub credentials ride the
   exec-time environment (§4), never frames.

## Transport

- **WebSocket**, Citadel endpoint `/ws/golem/<quest_id>`.
- The worker connects **outbound** to the Citadel (the Golem joins
  the Citadel's network, or reaches it via `host.docker.internal`
  for host-run Citadels). The Citadel never dials into the Golem;
  control flows over `docker exec` plus this socket.
- **Auth:** short-lived bearer token issued by the Citadel per
  session (`UFORGE_GOLEM_TOKEN`, §4), presented on connect, revoked
  when the session ends.
- **Limits:** frames capped at 1 MiB (`MaxFrameSize`) on both sides.
  The Citadel pings every 25s with a 60s read deadline.

## Frames

Flat JSON (`Frame` in `protocol.go`). Required on every frame:
`type`, `quest_id`, `ts` (RFC3339). Fields not applicable to a type
are omitted. Validated at the boundary on both sides
(`Frame.Validate` / `DecodeFrame`); malformed frames are rejected
(the Citadel replies with a synthetic `ERROR` frame and keeps the
connection). Artifact paths are restricted to `artifact://`,
`state://`, or `http(s)://` (`ValidateArtifactRef`).

The full catalog — every type, its direction, and its fields — is in
[`FRAMES.md`](./FRAMES.md).

### Session lifecycle over the wire

1. Citadel execs the worker with env (§4) → worker checks out the
   branch, connects, starts the harness.
2. Worker streams `LOG` / `TOOL_*` / `TURN_*` frames; harness
   ask-dialogs become `INPUT_REQUIRED` (the Quest pauses).
3. Operator input arrives as `STEER_INPUT` (answers the dialog or
   steers mid-turn); `INTERRUPT` stops the current turn only;
   `ABORT` ends the session.
4. Harness exit → `COMPLETED` or `ERROR`. The Citadel checkpoints,
   runs verification gates, and transitions the Quest — the worker
   takes no part in any of that.

## Environment contract

The Citadel injects a fixed set of `UFORGE_*` variables at exec time
(canonical list: `SessionEnvNames` in `protocol.go`; every variable
is mirrored as `SCRYFORGE_*` for pre-rename workers, and workers
prefer `UFORGE_*`). The full table — who sets each variable and what
the worker reads it for — is in [`ENVIRONMENT.md`](./ENVIRONMENT.md).

The worker is invoked with exactly three subcommands:
`session --quest <id> --branch <branch>`, `watchdog`, and
`supervise [wrapped...]`. `docker exec` never runs the raw harness.

## Versioning

`ProtocolVersion` (semantic version in `protocol.go`, currently **0.0.1**):

- **MAJOR bump** on breaking changes: removed/renamed frame types
  or fields, removed/renamed env vars.
- **MINOR bump** for additive changes: new frame types, new
  optional fields, new env vars.
- **PATCH bump** for documentation-only changes.
- Consumers pin this module in `go.mod`. A Citadel release that
  changes the protocol notes the minimum `ProtocolVersion` in its
  release notes.

See [`VERSIONING.md`](./VERSIONING.md) for the compatibility rules
and the changelog.

## What is *not* in the protocol

Deliberately out of scope here (owned by the consumer repos):

- Container lifecycle, volumes, networks (Citadel Docker runtime).
- Harness adapters — omp RPC translation, plain-child supervision
  (worker implementation).
- Credential custody and resolution (Citadel; the worker only
  receives transient exec env).
- The idle-timeout heartbeat file and mount-point layout
  (runtime contract, documented in
  [`uforge-worker-docker/docs/INTEGRATION.md`](https://github.com/uForge-dev/uforge-worker-docker/blob/main/docs/INTEGRATION.md)).
