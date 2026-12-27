# AGENTS.md — uforge-worker-protocol

> The versioned wire protocol between The Citadel (`uForge-dev/uforge`)
> and Golem worker implementations (reference:
> `uForge-dev/uforge-worker-docker`). This module is the single shared
> contract; neither side imports the other.

Read `README.md` and `docs/PROTOCOL.md` before writing code.

## Non-negotiable: documentation stays in sync at all times

This repo's product is a **contract**, and a contract nobody can read
is worthless. The Go code is the machine-readable source of truth;
the docs in `README.md` and `docs/` are the human-readable source of
truth. **They must never disagree.** A change that alters the wire
surface without updating the docs in the same commit is incomplete —
treat it as a bug, not a style issue.

### The sync checklist (every change)

Before committing any change that touches the protocol surface,
verify each item that applies:

- [ ] **New/renamed/removed frame type** → `docs/FRAMES.md` catalog
      updated (type, direction, fields, meaning).
- [ ] **New/renamed/removed frame field** → `docs/FRAMES.md` shared
      fields table + the type's row updated.
- [ ] **New/renamed/removed env var** → `docs/ENVIRONMENT.md` table
      updated; `SessionEnvNames` in `protocol.go` updated to match.
- [ ] **New/changed subcommand** → `docs/ENVIRONMENT.md` subcommand
      table updated.
- [ ] **Breaking change** → `ProtocolVersion` MAJOR bumped in
      `protocol.go` AND a `docs/VERSIONING.md` changelog entry added.
- [ ] **Additive change** → `ProtocolVersion` MINOR bumped +
      changelog entry in `docs/VERSIONING.md`.
- [ ] **Docs-only change** → PATCH bump (or fold into the next
      release's changelog entry).
- [ ] **Transport/lifecycle change** → `docs/PROTOCOL.md` updated.
- [ ] **Cross-repo impact** → matching sections of
      `uforge-worker-docker/docs/INTEGRATION.md` (and uforge's
      `docs/GOLEMS.md` where relevant) updated in the same change set.
- [ ] **README accuracy** → if the change alters what the contract
      *is* (new surface area, new principles), `README.md` updated.

### How to verify sync

- `grep` the changed identifier across `docs/` — every name in the
  code should appear in the docs, and every name in the docs should
  exist in the code.
- `make test && make vet` green (tests cover frame validation; doc
  accuracy is on you — there is no automated doc checker yet).

## Rules

- **This module is the contract.** Frame types, frame fields, session
  env names, and `PolicyRule` shapes defined here are the wire
  protocol. Changing them affects both consumers — treat every change
  as cross-repo.
- **Versioning:** semantic versioning — MAJOR for breaking wire
  changes, MINOR for additive, PATCH for docs-only. The git tag
  (`vMAJOR.MINOR.PATCH`) and `ProtocolVersion` move together. Never
  rename/remove without checking all consumers. See
  `docs/VERSIONING.md`.
- **No implementation here.** Adapters (mock/local/omp), checkout,
  watchdog, and credential handling live in the consumer repos. This
  module stays dependency-free (standard library only).
- **SCM-agnostic — no provider-specific surface.** The protocol
  describes the Citadel↔Golem session only; it must stay neutral
  about source-control providers (GitHub, GitLab, Bitbucket, …) and
  CI systems. Do not add frame types, fields, or env vars named for
  a specific SCM/CI (e.g. no `GITHUB_ACTIONS`, `PR_FEEDBACK`-style
  provider events beyond the generic `PR_READY`/`pr_url` already
  here, no workflow-run/check-run shapes). Provider-specific
  bookkeeping — PR feedback polling, GitHub Actions runs, review
  publishing — lives Citadel-side in the consumer repo
  (`uForge-dev/uforge`, `internal/pool/`), using Citadel-local
  event-type literals where a frame-shaped summary is needed; it
  never crosses the Golem socket. If a future worker genuinely
  needs SCM/CI data at exec time, generalize it provider-neutrally
  (e.g. a generic `pr_url`) rather than naming a provider.
- **Audience split:** `README.md` is human-readable and concise;
  detail lives in `docs/`. `AGENTS.md` (this file) is agent-readable
  and detailed. Keep both current — see the sync checklist above.
- **Commit readiness:** `make test` and `make vet` green, docs synced
  (checklist above), final diff inspected before committing.
