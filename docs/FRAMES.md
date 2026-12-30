# Frame catalog

Every frame type in the protocol, its direction, and the fields it
carries. Source of truth: `protocol.go` (`Frame` struct, type
constants, `*Payload` structs). Keep this table in sync with the
code in the same change (see `AGENTS.md`).

## Required on every frame

| Field | JSON | Meaning |
| --- | --- | --- |
| `Type` | `type` | Frame type (below) |
| `QuestID` | `quest_id` | Owning Quest; frames with a mismatched ID are dropped |
| `Timestamp` | `ts` | RFC3339 timestamp |

## Worker → Citadel (events)

| Type | Constant | Carries | Meaning |
| --- | --- | --- | --- |
| `LOG` | `LogEvent` | `stream`, `line` | One line of harness output (stdout/stderr) |
| `PROMPT_SENT` | `PromptSentEvent` | `prompt`, `actor_user_id`, `actor_name` | The prompt delivered to the harness, attributed to its sender |
| `INPUT_REQUIRED` | `InputRequiredEvent` | `question`, `options`, `pause_reason`, `checkpoint_commit` | The agent asked something (or a tool-policy ask); the Quest pauses. `pause_reason` empty = agent asked; `turn_settled`/`turn_stalled` = watchdog pause (agent asked nothing); `harness_killed` = the harness process died (e.g. OOM-killed) and the Citadel paused the Quest for resume instead of failing it |
| `ARTIFACT` | `ArtifactEvent` | `kind`, `path`, `caption` | A produced artifact (`artifact://`, `state://`, or `http(s)://` only) |
| `PR_READY` | `PRReadyEvent` | `pr_url`, `summary` | The harness considers the work ready to publish |
| `COMPLETED` | `CompletedEvent` | `summary` | Harness finished cleanly |
| `ERROR` | `ErrorEvent` | `message` | Harness/session failed |
| `HERALD_MESSAGE` | `HeraldMessageEvent` | `message` | Manual operator/agent message relayed verbatim to every Herald |
| `TOOL_START` | `ToolStartEvent` | `tool_call_id`, `tool_name`, `tool_kind`, `tool_status`, `tool_summary`, `tool_metadata`, `session_id`, `turn_id` | A tool call began |
| `TOOL_END` | `ToolEndEvent` | same as `TOOL_START` + `duration_ms` | A tool call finished |
| `TURN_START` | `TurnStartEvent` | `turn_id`, `turn_status`, `session_id` | An agent turn began |
| `TURN_END` | `TurnEndEvent` | `turn_id`, `turn_status`, `duration_ms`, `input_tokens`, `output_tokens`, `session_id` | An agent turn ended, with usage when reported |

## Citadel → Worker (commands)

| Type | Constant | Carries | Meaning |
| --- | --- | --- | --- |
| `STEER_INPUT` | `SteerInputCommand` | `input`, `steer_mode`, `actor_user_id`, `actor_name` | Operator input: answers a dialog or steers mid-turn. `steer_mode` = `interrupt` (default) or `queue` |
| `INTERRUPT` | `InterruptCommand` | `reason` | Stop the current turn only; the session lives |
| `ABORT` | `AbortCommand` | `reason` | End the session (banish) |

## Citadel-only (never sent to a Golem)

These types exist in the protocol enum because the Citadel's event
log and the Scrying Pool share the `Frame` shape. Workers must not
emit them; the Citadel never sends them over the Golem socket.

| Type | Constant | Meaning |
| --- | --- | --- |
| `STARTING` | `StartingEvent` | Session-start phase (`phase`: `golem` → `harness` → `model`) |
| `VERIFICATION_PASSED` / `VERIFICATION_FAILED` / `VERIFICATION_SKIPPED` | `Verification*Event` | Per-project gate outcomes (plan 01) |
| `PR_FEEDBACK` | `PRFeedbackEvent` | New failing checks / review comments on a published PR (plan 04) |
| `TRIGGER_FIRED` | `TriggerFiredEvent` | A schedule/webhook trigger created the Quest (plan 08) |
| `TOOL_POLICY_ASK` / `TOOL_POLICY_DENY` | `ToolPolicyAskEvent` / `ToolPolicyDenyEvent` | Tool-policy audit records (plan 09); enforcement is worker-side |
| `READ_ONLY_VIOLATION` | `ReadOnlyViolationEvent` | Dirty tree in a read-only session — discarded, never committed (plan 13) |
| `READ_ONLY_PROMOTED` | `ReadOnlyPromotedEvent` | Read-only Quest promoted to read-write in place (plan 13) |
| `TURN_SETTLED` / `TURN_RESTARTED` | `TurnSettledEvent` / `TurnRestartedEvent` | Dangling-turn watchdog outcomes |
| `STEER_QUEUED` | `SteerQueuedEvent` | Queued steering awaiting the next pause boundary (plan 14) |
| `QUEST_OWNER_CHANGED` | `QuestOwnerChangedEvent` | Ownership changed (plan 14) |
| `VIEWING` / `PRESENCE` | `ViewingFrameType` / `PresenceFrameType` | Pool-only presence heartbeat / roster (plan 14); never persisted, never sent to a Golem |

## Shared fields

| Field | JSON | Used by |
| --- | --- | --- |
| `PauseReason` | `pause_reason` | `INPUT_REQUIRED` — `""` (agent asked), `turn_settled`, `turn_stalled`, `harness_killed` |
| `Phase` | `phase` | `STARTING` — `golem`, `harness`, `model` |
| `CheckpointCommit` | `checkpoint_commit` | `INPUT_REQUIRED` — SHA the harness checkpointed before pausing |
| `ActorUserID` / `ActorName` | `actor_user_id` / `actor_name` | Operator-action frames (`PROMPT_SENT`, `STEER_INPUT`) for attribution |
| `SteerMode` | `steer_mode` | `STEER_INPUT` — `interrupt` (default) or `queue` |
| `Commit` | `commit` | `VIEWING` — review-point SHA |
| `Viewers` | `viewers` | `PRESENCE` — roster of `PresenceViewer` |
| `SessionID` | `session_id` | `TOOL_*` / `TURN_*` — harness-native session ID |
| `TurnID` | `turn_id` | `TOOL_*` / `TURN_*` — correlates tool calls to a turn |
| `ToolCallID` | `tool_call_id` | `TOOL_START`/`TOOL_END` pair correlation |
| `ToolName` / `ToolKind` / `ToolStatus` / `ToolSummary` | `tool_name` / `tool_kind` / `tool_status` / `tool_summary` | Tool telemetry; kinds: `read`, `search`, `edit`, `write`, `exec`, `git`, `todo`, `other`; statuses: `running`, `completed`, `failed` |
| `TurnStatus` | `turn_status` | `TURN_*` — `working`, `completed`, `stopped`, `failed` |
| `DurationMs` | `duration_ms` | `TOOL_END`, `TURN_END` |
| `InputTokens` / `OutputTokens` | `input_tokens` / `output_tokens` | `TURN_END` — when the harness reports usage |
| `ToolMetadata` | `tool_metadata` | `TOOL_*` — typed per-kind detail (`ToolMetadata` struct); for `todo`-kind calls, `todos` carries the full post-call task list (`TodoItem` entries: `text` + `status` — `not-started`, `in-progress`, `completed`, or `abandoned`) |
| `Payload` | `payload` | Typed payload forms (`*Payload` structs) for adapters/tests |

## Typed payloads

Convenience structs mirroring the flat fields (`LogPayload`,
`PromptPayload`, `InputRequiredPayload`, `ArtifactPayload`,
`PRReadyPayload`, `CompletedPayload`, `ErrorPayload`,
`HeraldMessagePayload`, `SteerInputPayload`, `AbortPayload`,
`InterruptPayload`, `ToolPayload`, `TurnPayload`,
`StartingPayload`). `EncodeFrame`/`DecodeFrame` normalize between
the flat form and the typed form; `Event` is an alias for `Frame`.
