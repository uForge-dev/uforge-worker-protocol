# Versioning & compatibility

## Semantic versioning

This module follows [Semantic Versioning](https://semver.org/):
`MAJOR.MINOR.PATCH`, carried both as the git tag (`v0.0.1`) and as
the `ProtocolVersion` constant in `protocol.go`. The two move
together — a release bumps the tag and, when the wire changes, the
constant.

| Component | Bump when | Examples |
| --- | --- | --- |
| **MAJOR** | Breaking wire changes | Removed/renamed frame type or field; removed/renamed env var; changed field semantics |
| **MINOR** | Additive wire changes (backward compatible) | New frame type; new optional field; new env var |
| **PATCH** | No wire change | Documentation fixes, clarifications, test-only changes |

Pre-1.0 (`0.x.y`): **we are here.** The protocol starts at `0.0.1`
and breaking design changes are expected for a while — the contract
is still being shaped (plan 31's negotiation, plan 32's execution
boundary, plan 34's generalization). Per semver §4, anything may
change at any time in `0.x.y`; consumers pin an exact version and
upgrade deliberately. We graduate to `1.0.0` when the wire surface
is declared stable.

## Why semver (not an integer)

Multiple worker implementations will speak this protocol (the
reference Docker worker, the Citadel's in-process local runtime, and
future Kubernetes/ECS/third-party workers). Semver gives each
consumer a precise compatibility statement:

- A worker built against `0.2.x` works with any Citadel speaking
  `0.x` (additive tolerance: unknown types rejected, unknown vars
  ignored, missing optionals defaulted).
- A `1.0.0` bump (when we get there) is the signal that old workers
  must be rebuilt — plan 31's `HELLO` negotiation compares
  `ProtocolMajor()` and fails fast with both versions named instead
  of degrading silently.
- In `0.x.y`, MINOR bumps may break (semver §4); treat every
  `0.x` upgrade as a deliberate review, not an automatic one.

## Compatibility obligations

- **Old worker + new Citadel:** the Citadel must tolerate missing
  optional fields and absent env vars (defaults everywhere).
- **New worker + old Citadel:** the worker must not emit frame types
  the old Citadel does not know, and must not require env vars the
  old Citadel does not set.
- **Renames** follow the `SCRYFORGE_*` mirror pattern: set both
  names for one transition period, prefer the new name on read.
- **Consumers pin** this module in `go.mod` at a released version
  (`v0.x.y`). A temporary `replace` to a sibling checkout is for
  protocol development only — never commit one. A Citadel release that
  changes the protocol notes the minimum `ProtocolVersion` in its
  release notes.

## Release process

**Automated:** run the *Release* workflow manually (Actions →
*Release* → *Run workflow*, pick `patch`/`minor`/`major`). It bumps
`ProtocolVersion`, prepends a dated changelog heading (fill in the
TODO it leaves), commits as `github-actions[bot]`, tags
`vMAJOR.MINOR.PATCH`, pushes, and creates the GitHub Release.

**Manual:**

1. Make the wire change + docs sync (see `AGENTS.md` checklist).
2. Bump `ProtocolVersion` per the table above; add the changelog
   entry.
3. Tag `vMAJOR.MINOR.PATCH` (must match the constant), push — the
   release workflow validates and publishes.
4. Bump the pin in `uforge` and `uforge-worker-docker` (`go get` +
   `go mod tidy`), verify tests on both sides.

## Changelog

### 0.1.0 (2026-12-30)

Additive: new `PauseReasonHarnessKilled` (`harness_killed`) value for
`INPUT_REQUIRED` frames — the Citadel pauses a Quest whose harness
process died (e.g. SIGKILL from the container memory cap) for resume
instead of failing it, and tags the pause so clients can say so.
Consumers that switch on `pause_reason` should tolerate the new value
(treat unknown non-empty values like the watchdog pauses: the agent
asked nothing).

### 0.0.3 (2026-12-28)

Documentation clarification: `TodoItem.Status` may also be
`abandoned` (omp's `drop` op), and `tool_metadata.todos` on
todo-kind frames carries the full post-call task list. No wire
shape change — the field and its existing values are unchanged;
consumers that switch on status should tolerate `abandoned`.

### 0.0.2 (2026-12-26)

<!-- TODO: describe this release -->


### 0.0.1 (2026-12-26)

Initial extraction from the uForge monorepo's `internal/harness`
package. Frame types, payloads, validation, session env names,
`PolicyRule`, and `ProtocolVersion` moved verbatim; both the Citadel
and `uforge-worker-docker` now depend on this module. No wire
changes. Starts at `0.0.1` (pre-1.0): breaking design changes are
expected while the contract is being shaped (plans 31/32/34).
