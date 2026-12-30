// Package protocol defines the versioned wire contract between The
// Citadel (uForge control plane) and Golem worker implementations.
//
// This module is the single shared dependency of both sides: the
// Citadel (github.com/uForge-dev/uforge) and every worker
// implementation (reference: github.com/uForge-dev/uforge-worker-docker)
// import it. Neither side imports the other. Compatibility is
// governed by ProtocolVersion below plus additive tolerance:
// unknown frame types are rejected, unknown env vars ignored.
//
// See docs/INTEGRATION.md in the uforge-worker-docker repo for the
// full contract narrative.
package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	MaxFrameSize = 1 << 20

	LogEvent           = "LOG"
	PromptSentEvent    = "PROMPT_SENT"
	InputRequiredEvent = "INPUT_REQUIRED"
	ArtifactEvent      = "ARTIFACT"
	PRReadyEvent       = "PR_READY"
	CompletedEvent     = "COMPLETED"
	ErrorEvent         = "ERROR"
	// HeraldMessageEvent is a manual operator/agent message relayed verbatim
	// to every Herald (Scrying Pool included) instead of being summarized.
	HeraldMessageEvent = "HERALD_MESSAGE"
	// ToolStartEvent / ToolEndEvent are the structured tool-call telemetry
	// pair: a harness emits TOOL_START when a tool begins executing and
	// TOOL_END when it finishes, correlated by ToolCallID. The Scrying
	// Pool renders them as collapsible tool-call cards ("Read `file`
	// (L10–45)", "Edited `file` (+12 / -4)", "Ran `go test` · exit 0")
	// instead of scraping terminal stdout.
	ToolStartEvent = "TOOL_START"
	ToolEndEvent   = "TOOL_END"
	// TurnStartEvent / TurnEndEvent bracket one agent turn (one operator
	// prompt and everything it triggered) with elapsed time and token
	// usage when the harness reports it.
	TurnStartEvent = "TURN_START"
	TurnEndEvent   = "TURN_END"
	// StartingEvent announces a session-start phase (see StartingPhase*):
	// the Citadel emits it before spinning up the Golem, before starting
	// the harness, and once the prompt is delivered and the model reply
	// is awaited, so the Scrying Pool can show what is being waited on
	// instead of a bare "Working…" during the slowest part of a start.
	StartingEvent = "STARTING"
	// Verification gate outcomes (Citadel-emitted, plan 01): the
	// Citadel runs per-project gate commands after each turn and
	// announces the result as one of these frames. Summaries only —
	// output tails stay in the store's verification_runs.
	VerificationPassedEvent  = "VERIFICATION_PASSED"
	VerificationFailedEvent  = "VERIFICATION_FAILED"
	VerificationSkippedEvent = "VERIFICATION_SKIPPED"
	// PR feedback outcomes (Citadel-emitted, plan 04): the poller
	// ingests new failing checks / review comments on a published
	// Quest's PR and announces them as one of these frames.
	// Summaries only — full items stay in the store's pr_feedback.
	PRFeedbackEvent = "PR_FEEDBACK"
	// TriggerFiredEvent (Citadel-emitted, plan 08): a schedule/webhook
	// trigger created this Quest. Summary only — the trigger row and
	// quests.trigger_id carry the durable record.
	TriggerFiredEvent = "TRIGGER_FIRED"
	// ToolPolicyAskEvent / ToolPolicyDenyEvent (Citadel/shim-emitted,
	// plan 09): a per-project tool policy matched a tool call. The ask
	// variant pauses the Quest at AWAITING_ORACLE (options Allow once /
	// Deny); the deny variant fails the tool call immediately. Both
	// are audit records in the event log.
	ToolPolicyAskEvent  = "TOOL_POLICY_ASK"
	ToolPolicyDenyEvent = "TOOL_POLICY_DENY"
	// ReadOnlyViolationEvent (Citadel-emitted, plan 13): a read-only
	// Quest's worktree was dirty at turn end — the harness ignored
	// tool filtering. The changes are discarded, never committed.
	ReadOnlyViolationEvent = "READ_ONLY_VIOLATION"
	// ReadOnlyPromotedEvent (Citadel-emitted, plan 13): a read-only
	// Quest was promoted to read-write in place.
	ReadOnlyPromotedEvent = "READ_ONLY_PROMOTED"
	// TurnSettledEvent / TurnRestartedEvent (Citadel-emitted,
	// dangling-turn watchdog): the watchdog paused a silently-settled
	// or hung turn (TURN_SETTLED, with a following INPUT_REQUIRED),
	// or push-started a hung turn with a fixed continuation prompt
	// (TURN_RESTARTED). Summaries only — the durable record is the
	// event payload plus the watchdog.* audit rows.
	TurnSettledEvent   = "TURN_SETTLED"
	TurnRestartedEvent = "TURN_RESTARTED"

	SteerInputCommand = "STEER_INPUT"
	InterruptCommand  = "INTERRUPT"
	AbortCommand      = "ABORT"

	// Presence (plan 14): Pool-only frames, never persisted and
	// never sent to a Golem. VIEWING is client→server heartbeat;
	// PRESENCE is server→client fan-out on change.
	ViewingFrameType  = "VIEWING"
	PresenceFrameType = "PRESENCE"
	// Citadel-emitted co-steering events (plan 14), persisted and
	// fanned out like other summary frames.
	SteerQueuedEvent       = "STEER_QUEUED"
	QuestOwnerChangedEvent = "QUEST_OWNER_CHANGED"

	// Steer modes (plan 14): interrupt (default, today's behavior)
	// vs queue (deliver at the next pause boundary).
	SteerModeInterrupt = "interrupt"
	SteerModeQueue     = "queue"

	FrameTypeLog                 = LogEvent
	FrameTypePromptSent          = PromptSentEvent
	FrameTypeInputRequired       = InputRequiredEvent
	FrameTypeArtifact            = ArtifactEvent
	FrameTypePRReady             = PRReadyEvent
	FrameTypeCompleted           = CompletedEvent
	FrameTypeError               = ErrorEvent
	FrameTypeHeraldMessage       = HeraldMessageEvent
	FrameTypeToolStart           = ToolStartEvent
	FrameTypeToolEnd             = ToolEndEvent
	FrameTypeTurnStart           = TurnStartEvent
	FrameTypeTurnEnd             = TurnEndEvent
	FrameTypeStarting            = StartingEvent
	FrameTypeVerificationPassed  = VerificationPassedEvent
	FrameTypeVerificationFailed  = VerificationFailedEvent
	FrameTypeVerificationSkipped = VerificationSkippedEvent
	FrameTypePRFeedback          = PRFeedbackEvent
	FrameTypeTriggerFired        = TriggerFiredEvent
	FrameTypeToolPolicyAsk       = ToolPolicyAskEvent
	FrameTypeToolPolicyDeny      = ToolPolicyDenyEvent
	FrameTypeReadOnlyViolation   = ReadOnlyViolationEvent
	FrameTypeReadOnlyPromoted    = ReadOnlyPromotedEvent
	FrameTypeTurnSettled         = TurnSettledEvent
	FrameTypeTurnRestarted       = TurnRestartedEvent
	FrameTypeSteerInput          = SteerInputCommand
	FrameTypeInterrupt           = InterruptCommand
	FrameTypeAbort               = AbortCommand

	CommandSteerInput = SteerInputCommand
	CommandInterrupt  = InterruptCommand
	CommandAbort      = AbortCommand
)

// ProtocolVersion is the wire-protocol revision, following semantic
// versioning (MAJOR.MINOR.PATCH):
//
//   - MAJOR: breaking changes (removed/renamed frame types or fields,
//     removed/renamed env vars, changed field semantics).
//   - MINOR: additive changes (new frame types, new optional fields,
//     new env vars) — backward compatible by tolerance (unknown types
//     rejected, unknown vars ignored).
//   - PATCH: documentation/clarification only, no wire change.
//
// The module version (git tag vMAJOR.MINOR.PATCH) and this constant
// move together: a release bumps the tag and, when the wire changes,
// this constant. See docs/VERSIONING.md. Plan 31 in the uForge repo
// adds HELLO identity + negotiation on top of this version.
const ProtocolVersion = "0.1.0"

// ProtocolMajor returns the MAJOR component of ProtocolVersion — the
// compatibility boundary negotiation compares (plan 31).
func ProtocolMajor() int {
	major, _, _ := strings.Cut(ProtocolVersion, ".")
	n, _ := strconv.Atoi(major)
	return n
}

// Session env var names (the Citadel -> worker exec-time contract).
// Every UFORGE_* session variable is mirrored as SCRYFORGE_* for
// pre-rename workers; workers prefer UFORGE_* (see EnvOrLegacy).
const (
	EnvCitadelWSURL       = "UFORGE_CITADEL_WS_URL"
	EnvGolemToken         = "UFORGE_GOLEM_TOKEN"
	EnvQuestID            = "UFORGE_QUEST_ID"
	EnvRepositoryID       = "UFORGE_REPOSITORY_ID"
	EnvRepositoryURL      = "UFORGE_REPOSITORY_URL"
	EnvBranch             = "UFORGE_BRANCH"
	EnvPrompt             = "UFORGE_PROMPT"
	EnvWorkspace          = "UFORGE_WORKSPACE"
	EnvStateDir           = "UFORGE_STATE_DIR"
	EnvBaseCommit         = "UFORGE_BASE_COMMIT"
	EnvBaseBranch         = "UFORGE_BASE_BRANCH"
	EnvParentWorkspace    = "UFORGE_PARENT_WORKSPACE"
	EnvHarnessCommand     = "UFORGE_HARNESS_COMMAND"
	EnvHarnessArgs        = "UFORGE_HARNESS_ARGS"
	EnvHarness            = "UFORGE_HARNESS"
	EnvModel              = "UFORGE_MODEL"
	EnvModelProvider      = "UFORGE_MODEL_PROVIDER"
	EnvModelProviderID    = "UFORGE_MODEL_PROVIDER_ID"
	EnvTools              = "UFORGE_TOOLS"
	EnvToolsJSON          = "UFORGE_TOOLS_JSON"
	EnvSystemPrompt       = "UFORGE_SYSTEM_PROMPT"
	EnvReadOnly           = "UFORGE_READ_ONLY"
	EnvToolPoliciesJSON   = "UFORGE_TOOL_POLICIES_JSON"
	EnvIdleTimeoutMinutes = "UFORGE_IDLE_TIMEOUT_MINUTES"
	EnvLogLevel           = "UFORGE_LOG_LEVEL"
)

// SessionEnvNames is the canonical list of session env vars (see above).
var SessionEnvNames = []string{
	EnvCitadelWSURL, EnvGolemToken, EnvQuestID, EnvRepositoryID,
	EnvRepositoryURL, EnvBranch, EnvPrompt, EnvWorkspace, EnvStateDir,
	EnvBaseCommit, EnvBaseBranch, EnvParentWorkspace, EnvHarnessCommand,
	EnvHarnessArgs, EnvHarness, EnvModel, EnvModelProvider,
	EnvModelProviderID, EnvTools, EnvToolsJSON, EnvSystemPrompt,
	EnvReadOnly, EnvToolPoliciesJSON, EnvIdleTimeoutMinutes, EnvLogLevel,
}

// LegacyEnvName maps a UFORGE_* name to its pre-rename SCRYFORGE_* mirror.
func LegacyEnvName(name string) string {
	return "SCRYFORGE_" + strings.TrimPrefix(name, "UFORGE_")
}

var (
	ErrMalformedFrame  = errors.New("malformed Harness frame")
	ErrUnknownType     = errors.New("unknown Harness frame type")
	ErrInvalidQuest    = errors.New("invalid Quest identity")
	ErrInvalidArtifact = errors.New("invalid artifact reference")
	ErrSessionStopped  = errors.New("harness session stopped")
)

// Shim hides harness-specific process behavior from The Citadel.
type Shim interface {
	Start(context.Context, StartRequest) (Session, error)
	SendSteering(context.Context, string, string) error
	// InterruptTurn stops the current turn without ending the session: the
	// harness stays alive and can accept new steering input afterwards
	// (VSCode Chat "stop" semantics). Interrupt (below) remains the
	// session-ending abort used when a Quest is banished.
	InterruptTurn(context.Context, string) error
	Interrupt(context.Context, string) error
}

type StartRequest struct {
	QuestID string
	Prompt  string
	Branch  string
	// Command, Args, Environment, and WorkDir describe a real harness
	// process for LocalShim to run on the Citadel host (the local Golem
	// runtime). MockShim ignores them. Environment carries the resolved
	// harness/model-provider values (including transient credentials);
	// it is injected into the process environment and never persisted.
	Command     string
	Args        []string
	Environment map[string]string
	WorkDir     string
	// RepositoryID and RepositoryURL are exposed to the process as
	// UFORGE_REPOSITORY_ID / UFORGE_REPOSITORY_URL.
	RepositoryID  string
	RepositoryURL string
	// StateDir is the Quest-scoped harness state directory (outside the
	// worktree, so checkpoint commits never include harness state). Real
	// harnesses persist their session files here: the omp adapter keeps
	// its `--session-dir` under it, so a resumed or forked Quest (whose
	// state directory was copied from its parent) restores the same
	// harness conversation. Empty means the adapter picks a default
	// location. MockShim ignores it.
	StateDir string
	// Tools is the enabled Tools-registry names for this session
	// (Runtime settings → Tools), resolved by the Relay at exec time.
	// Adapters translate it to their native mechanism (omp: --tools;
	// generic harnesses: UFORGE_TOOLS env, also set from
	// Environment). MockShim uses it to gate its `todo` keyword.
	// Empty means no registry tools were offered.
	Tools []string
	// ReadOnly marks a read-only ("plan") session (plans 13/09): the
	// Relay intersects Tools with the read-only allowlist before
	// injection, and adapters must not let an explicit profile
	// --tools punch through it. Checkpointing is suppressed
	// Citadel-side (and in the Docker worker via UFORGE_READ_ONLY).
	ReadOnly bool
	// Policies is the project's ordered tool-policy rules
	// (allow|ask|deny, plan 09), resolved by the Relay at exec time
	// and also carried in Environment as UFORGE_TOOL_POLICIES_JSON.
	// Shims evaluate them at the tool-call boundary: deny fails the
	// call, ask pauses as INPUT_REQUIRED.
	Policies []PolicyRule
	// ActorUserID/ActorName attribute the initial prompt (plan 14):
	// the creator at session start, the steerer on resume. Shims
	// stamp them on PROMPT_SENT frames.
	ActorUserID string
	ActorName   string
}

// ToolsEnvName is the session environment variable carrying the
// comma-separated enabled tool names (see StartRequest.Tools).
const ToolsEnvName = "UFORGE_TOOLS"

// ToolsJSONEnvName carries the full enabled tool definitions as JSON
// (name/kind/description/command) for harnesses that materialize
// command tools themselves.
const ToolsJSONEnvName = "UFORGE_TOOLS_JSON"

// SystemPromptEnvName carries the operator's Citadel-wide system
// prompt addition (Runtime settings → System prompt, Markdown) into
// every harness session. Adapters translate it to their native
// mechanism (omp: --append-system-prompt); generic harnesses read
// the env directly.
const SystemPromptEnvName = "UFORGE_SYSTEM_PROMPT"

type Session interface {
	Events() <-chan Event
	Stop(context.Context) error
}

// Frame is the normalized JSON frame exchanged by Harness and The Citadel.
// Fields not applicable to a frame type are omitted from JSON.
type Frame struct {
	Type      string `json:"type"`
	QuestID   string `json:"quest_id"`
	Timestamp string `json:"ts"`

	Stream   string   `json:"stream,omitempty"`
	Line     string   `json:"line,omitempty"`
	Prompt   string   `json:"prompt,omitempty"`
	Question string   `json:"question,omitempty"`
	Options  []string `json:"options,omitempty"`
	// PauseReason classifies an INPUT_REQUIRED pause (see
	// PauseReason*): empty means the agent itself asked a question
	// (a dialog, a tool-policy ask, or a plain-text question); the
	// watchdog values mean the Citadel paused the Quest because the
	// turn ended or stalled without the agent asking anything, so
	// Question carries the agent's closing text, not a question;
	// harness_killed means the harness process died (e.g. OOM-killed
	// at the container memory cap) and the Citadel paused the Quest
	// for resume instead of failing it, so Question carries the
	// harness's exit message, not a question.
	PauseReason string `json:"pause_reason,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Path        string `json:"path,omitempty"`
	Caption     string `json:"caption,omitempty"`
	PRURL       string `json:"pr_url,omitempty"`
	Summary     string `json:"summary,omitempty"`
	// Phase carries the session-start phase on STARTING frames (see
	// StartingPhase*); empty on every other frame type.
	Phase string `json:"phase,omitempty"`
	// CheckpointCommit optionally reports the Git commit the harness
	// checkpointed before pausing (external Golems commit inside their own
	// worktree and report the SHA here on INPUT_REQUIRED).
	CheckpointCommit string `json:"checkpoint_commit,omitempty"`
	Message          string `json:"message,omitempty"`
	Input            string `json:"input,omitempty"`
	Reason           string `json:"reason,omitempty"`
	// ActorUserID / ActorName attribute operator-action frames
	// (plan 14) so the Pool feed and Heralds can render "Alice
	// steered: …" live; persisted events carry actor_user_id
	// separately. Empty for system/agent frames.
	ActorUserID string `json:"actor_user_id,omitempty"`
	ActorName   string `json:"actor_name,omitempty"`
	// SteerMode is "interrupt"|"queue" on STEER_INPUT frames
	// (plan 14); empty means interrupt.
	SteerMode string `json:"steer_mode,omitempty"`
	// Commit is the review-point SHA on VIEWING frames (plan 14).
	Commit string `json:"commit,omitempty"`
	// Viewers carries the presence roster on PRESENCE frames.
	Viewers []PresenceViewer `json:"viewers,omitempty"`
	// Structured tool-call / turn telemetry (TOOL_START, TOOL_END,
	// TURN_START, TURN_END frames). SessionID is the harness-native
	// session identifier (e.g. the omp session UUID); TurnID correlates
	// the tool calls of one agent turn.
	SessionID    string        `json:"session_id,omitempty"`
	TurnID       string        `json:"turn_id,omitempty"`
	ToolCallID   string        `json:"tool_call_id,omitempty"`
	ToolName     string        `json:"tool_name,omitempty"`
	ToolKind     string        `json:"tool_kind,omitempty"`
	ToolStatus   string        `json:"tool_status,omitempty"`
	ToolSummary  string        `json:"tool_summary,omitempty"`
	TurnStatus   string        `json:"turn_status,omitempty"`
	DurationMs   int64         `json:"duration_ms,omitempty"`
	InputTokens  int64         `json:"input_tokens,omitempty"`
	OutputTokens int64         `json:"output_tokens,omitempty"`
	ToolMetadata *ToolMetadata `json:"tool_metadata,omitempty"`
	Payload      any           `json:"payload,omitempty"`
}

// PresenceViewer is one entry of a PRESENCE roster (plan 14).
type PresenceViewer struct {
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	Role        string `json:"role,omitempty"`
	Since       string `json:"since"`
	ReviewSHA   string `json:"review_sha,omitempty"`
	LastSteer   string `json:"last_steer,omitempty"`
	SteeringNow bool   `json:"steering_now,omitempty"`
}

// ToolMetadata is the typed, kind-specific payload of a TOOL_START /
// TOOL_END frame. Only the fields relevant to the frame's ToolKind are
// populated: read carries path + line range, search carries the query,
// edit/write carry the path (line counts are filled in by The Citadel
// from authoritative Git diff stats, never from model prose), and
// exec/git carry the command and its outcome. ArgsPreview /
// ResultPreview are bounded previews for the UI's expandable detail;
// unstructured tools surface through them as a collapsible exec/text
// block instead of brittle terminal scraping.
type ToolMetadata struct {
	Path          string   `json:"path,omitempty"`
	StartLine     int      `json:"start_line,omitempty"`
	EndLine       int      `json:"end_line,omitempty"`
	TotalLines    int      `json:"total_lines,omitempty"`
	LinesRead     int      `json:"lines_read,omitempty"`
	Query         string   `json:"query,omitempty"`
	MatchCount    *int     `json:"match_count,omitempty"`
	FilesMatched  []string `json:"files_matched,omitempty"`
	LinesAdded    *int     `json:"lines_added,omitempty"`
	LinesRemoved  *int     `json:"lines_removed,omitempty"`
	Command       string   `json:"command,omitempty"`
	Cwd           string   `json:"cwd,omitempty"`
	ExitCode      *int     `json:"exit_code,omitempty"`
	StdoutPreview string   `json:"stdout_preview,omitempty"`
	StderrPreview string   `json:"stderr_preview,omitempty"`
	ArgsPreview   string   `json:"args_preview,omitempty"`
	ResultPreview string   `json:"result_preview,omitempty"`
	// Todos carries the structured task list for todo-kind tool
	// calls (omp's todo tool): the full list state after the call,
	// so the Scrying Pool can render a persistent VS Code-style
	// task list instead of raw JSON args.
	Todos []TodoItem `json:"todos,omitempty"`
}

// TodoItem is one entry of a todo-kind tool call's task list.
type TodoItem struct {
	Text   string `json:"text"`
	Status string `json:"status,omitempty"` // not-started | in-progress | completed | abandoned
}

// ToolKindTodo is the kind for todo-list tools (the VS Code-style
// task list): TOOL_START/TOOL_END frames carry the rendered list in
// ToolSummary / ToolMetadata.ResultPreview.
const ToolKindTodo = "todo"

// Tool kinds for TOOL_START / TOOL_END frames.
const (
	ToolKindRead   = "read"
	ToolKindSearch = "search"
	ToolKindEdit   = "edit"
	ToolKindWrite  = "write"
	ToolKindExec   = "exec"
	ToolKindGit    = "git"
	ToolKindOther  = "other"
)

// Tool statuses for TOOL_START (running) and TOOL_END frames.
const (
	ToolStatusRunning   = "running"
	ToolStatusCompleted = "completed"
	ToolStatusFailed    = "failed"
)

// Turn statuses for TURN_START (working) and TURN_END frames.
const (
	TurnStatusWorking   = "working"
	TurnStatusCompleted = "completed"
	TurnStatusStopped   = "stopped"
	TurnStatusFailed    = "failed"
)

// Pause reasons carried by INPUT_REQUIRED frames (Frame.PauseReason):
// why the Quest paused at AWAITING_ORACLE. Empty means the agent
// asked (dialog / tool-policy ask / plain-text question). The
// watchdog values mean the agent asked nothing: its turn settled
// silently (it considers itself done) or stalled and automatic
// restarts were exhausted — the frame's Question then carries the
// agent's last text as context, and clients must not present it as
// a question the agent posed. harness_killed means the harness
// process itself died (e.g. SIGKILL from the container memory cap)
// and the Citadel paused the Quest for resume instead of failing
// it — the frame's Question carries the harness exit message.
const (
	PauseReasonTurnSettled   = "turn_settled"
	PauseReasonTurnStalled   = "turn_stalled"
	PauseReasonHarnessKilled = "harness_killed"
)

// Session-start phases carried by STARTING frames, in start order: the
// Golem workload is being ensured (image build / clone / container
// start), then the harness process is being spawned inside it, then the
// prompt has been delivered and the harness/model reply is awaited.
const (
	StartingPhaseGolem   = "golem"
	StartingPhaseHarness = "harness"
	StartingPhaseModel   = "model"
)

// Event is the normalized event delivered through Session.Events.
type Event = Frame

// Typed payload forms are useful to adapters and tests.
type LogPayload struct {
	Stream string `json:"stream"`
	Line   string `json:"line"`
}
type PromptPayload struct {
	Prompt string `json:"prompt"`
}
type InputRequiredPayload struct {
	Question         string   `json:"question"`
	Options          []string `json:"options,omitempty"`
	PauseReason      string   `json:"pause_reason,omitempty"`
	CheckpointCommit string   `json:"checkpoint_commit,omitempty"`
}
type ArtifactPayload struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Caption string `json:"caption,omitempty"`
}
type PRReadyPayload struct {
	PRURL   string `json:"pr_url"`
	Summary string `json:"summary"`
}
type CompletedPayload struct {
	Summary string `json:"summary"`
}
type ErrorPayload struct {
	Message string `json:"message"`
}
type HeraldMessagePayload struct {
	Message string `json:"message"`
}
type SteerInputPayload struct {
	Input string `json:"input"`
}
type AbortPayload struct {
	Reason string `json:"reason"`
}
type InterruptPayload struct {
	Reason string `json:"reason,omitempty"`
}
type ToolPayload struct {
	SessionID    string        `json:"session_id,omitempty"`
	TurnID       string        `json:"turn_id,omitempty"`
	ToolCallID   string        `json:"tool_call_id"`
	ToolName     string        `json:"tool_name,omitempty"`
	ToolKind     string        `json:"tool_kind,omitempty"`
	ToolStatus   string        `json:"tool_status,omitempty"`
	ToolSummary  string        `json:"tool_summary,omitempty"`
	DurationMs   int64         `json:"duration_ms,omitempty"`
	ToolMetadata *ToolMetadata `json:"tool_metadata,omitempty"`
}
type TurnPayload struct {
	SessionID    string `json:"session_id,omitempty"`
	TurnID       string `json:"turn_id"`
	TurnStatus   string `json:"turn_status,omitempty"`
	DurationMs   int64  `json:"duration_ms,omitempty"`
	InputTokens  int64  `json:"input_tokens,omitempty"`
	OutputTokens int64  `json:"output_tokens,omitempty"`
}
type StartingPayload struct {
	Phase string `json:"phase"`
}

func normalizePayload(frame Frame) (Frame, error) {
	if frame.Payload == nil {
		return frame, nil
	}
	payload, err := json.Marshal(frame.Payload)
	if err != nil {
		return Frame{}, fmt.Errorf("%w: malformed payload", ErrMalformedFrame)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return Frame{}, fmt.Errorf("%w: malformed payload", ErrMalformedFrame)
	}
	merged, err := json.Marshal(fields)
	if err != nil {
		return Frame{}, fmt.Errorf("%w: malformed payload", ErrMalformedFrame)
	}
	decoder := json.NewDecoder(strings.NewReader(string(merged)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&frame); err != nil {
		return Frame{}, fmt.Errorf("%w: malformed payload: %v", ErrMalformedFrame, err)
	}
	frame.Payload = nil
	return frame, nil
}

// EncodeFrame validates and JSON encodes one protocol frame.
func EncodeFrame(frame Frame) ([]byte, error) {
	var err error
	frame, err = normalizePayload(frame)
	if err != nil {
		return nil, err
	}
	if frame.Timestamp == "" {
		frame.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if err := frame.Validate(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(frame)
	if err != nil {
		return nil, fmt.Errorf("encode Harness frame: %w", err)
	}
	if len(b) > MaxFrameSize {
		return nil, fmt.Errorf("%w: frame exceeds %d bytes", ErrMalformedFrame, MaxFrameSize)
	}
	return b, nil
}

// EncodeEvent is retained as a descriptive alias for EncodeFrame.
func EncodeEvent(event Event) ([]byte, error) { return EncodeFrame(event) }

// DecodeFrame validates and decodes a JSON protocol frame.
func DecodeFrame(data []byte) (Frame, error) {
	if len(data) == 0 || len(data) > MaxFrameSize {
		return Frame{}, fmt.Errorf("%w: frame size must be between 1 and %d bytes", ErrMalformedFrame, MaxFrameSize)
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err != nil {
		return Frame{}, fmt.Errorf("%w: invalid JSON: %v", ErrMalformedFrame, err)
	}
	if payload, ok := envelope["payload"]; ok {
		var flat map[string]json.RawMessage
		if err := json.Unmarshal(payload, &flat); err != nil {
			return Frame{}, fmt.Errorf("%w: malformed payload", ErrMalformedFrame)
		}
		for k, v := range flat {
			envelope[k] = v
		}
		delete(envelope, "payload")
		flattened, err := json.Marshal(envelope)
		if err != nil {
			return Frame{}, fmt.Errorf("%w: malformed payload", ErrMalformedFrame)
		}
		data = flattened
	}

	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	var frame Frame
	if err := decoder.Decode(&frame); err != nil {
		if strings.Contains(err.Error(), "unknown field") {
			return Frame{}, fmt.Errorf("%w: %v", ErrMalformedFrame, err)
		}
		return Frame{}, fmt.Errorf("%w: %v", ErrMalformedFrame, err)
	}
	if err := frame.Validate(); err != nil {
		return Frame{}, err
	}
	frame.Payload = typedPayload(frame)
	return frame, nil
}

func typedPayload(frame Frame) any {
	switch frame.Type {
	case LogEvent:
		return LogPayload{Stream: frame.Stream, Line: frame.Line}
	case PromptSentEvent:
		return PromptPayload{Prompt: frame.Prompt}
	case InputRequiredEvent:
		return InputRequiredPayload{Question: frame.Question, Options: frame.Options, PauseReason: frame.PauseReason, CheckpointCommit: frame.CheckpointCommit}
	case ArtifactEvent:
		return ArtifactPayload{Kind: frame.Kind, Path: frame.Path, Caption: frame.Caption}
	case PRReadyEvent:
		return PRReadyPayload{PRURL: frame.PRURL, Summary: frame.Summary}
	case CompletedEvent:
		return CompletedPayload{Summary: frame.Summary}
	case ErrorEvent:
		return ErrorPayload{Message: frame.Message}
	case HeraldMessageEvent:
		return HeraldMessagePayload{Message: frame.Message}
	case ToolStartEvent, ToolEndEvent:
		return ToolPayload{SessionID: frame.SessionID, TurnID: frame.TurnID, ToolCallID: frame.ToolCallID, ToolName: frame.ToolName, ToolKind: frame.ToolKind, ToolStatus: frame.ToolStatus, ToolSummary: frame.ToolSummary, DurationMs: frame.DurationMs, ToolMetadata: frame.ToolMetadata}
	case TurnStartEvent, TurnEndEvent:
		return TurnPayload{SessionID: frame.SessionID, TurnID: frame.TurnID, TurnStatus: frame.TurnStatus, DurationMs: frame.DurationMs, InputTokens: frame.InputTokens, OutputTokens: frame.OutputTokens}
	case StartingEvent:
		return StartingPayload{Phase: frame.Phase}
	case SteerInputCommand:
		return SteerInputPayload{Input: frame.Input}
	case InterruptCommand:
		return InterruptPayload{Reason: frame.Reason}
	case AbortCommand:
		return AbortPayload{Reason: frame.Reason}
	default:
		return nil
	}
}

func DecodeEvent(data []byte) (Event, error) { return DecodeFrame(data) }

func (f Frame) Validate() error {
	if strings.TrimSpace(f.QuestID) == "" {
		return fmt.Errorf("%w: quest_id is required", ErrInvalidQuest)
	}
	if f.Timestamp == "" {
		return fmt.Errorf("%w: ts is required", ErrMalformedFrame)
	}
	if _, err := time.Parse(time.RFC3339Nano, f.Timestamp); err != nil {
		return fmt.Errorf("%w: ts must be RFC3339: %v", ErrMalformedFrame, err)
	}

	switch f.Type {
	case LogEvent:
		if f.Stream != "stdout" && f.Stream != "stderr" && f.Stream != "event" {
			return fmt.Errorf("%w: LOG stream is required", ErrMalformedFrame)
		}
		if strings.TrimSpace(f.Line) == "" {
			return fmt.Errorf("%w: LOG line is required", ErrMalformedFrame)
		}
	case PromptSentEvent:
		if strings.TrimSpace(f.Prompt) == "" {
			return fmt.Errorf("%w: PROMPT_SENT prompt is required", ErrMalformedFrame)
		}
	case InputRequiredEvent:
		if strings.TrimSpace(f.Question) == "" {
			return fmt.Errorf("%w: INPUT_REQUIRED question is required", ErrMalformedFrame)
		}
	case ArtifactEvent:
		if f.Kind != "screenshot" && f.Kind != "diff" && f.Kind != "log" {
			return fmt.Errorf("%w: ARTIFACT kind is invalid", ErrMalformedFrame)
		}
		if err := ValidateArtifactRef(f.Path); err != nil {
			return err
		}
	case PRReadyEvent:
		if !validURL(f.PRURL) {
			return fmt.Errorf("%w: PR_READY pr_url is invalid", ErrMalformedFrame)
		}
		if strings.TrimSpace(f.Summary) == "" {
			return fmt.Errorf("%w: PR_READY summary is required", ErrMalformedFrame)
		}
	case CompletedEvent:
		if strings.TrimSpace(f.Summary) == "" {
			return fmt.Errorf("%w: COMPLETED summary is required", ErrMalformedFrame)
		}
	case ErrorEvent:
		if strings.TrimSpace(f.Message) == "" {
			return fmt.Errorf("%w: ERROR message is required", ErrMalformedFrame)
		}
	case HeraldMessageEvent:
		if strings.TrimSpace(f.Message) == "" {
			return fmt.Errorf("%w: HERALD_MESSAGE message is required", ErrMalformedFrame)
		}
	case ToolStartEvent:
		if strings.TrimSpace(f.ToolCallID) == "" {
			return fmt.Errorf("%w: TOOL_START tool_call_id is required", ErrMalformedFrame)
		}
		if err := validateToolKind(f.ToolKind); err != nil {
			return err
		}
		if f.ToolStatus != "" && f.ToolStatus != ToolStatusRunning {
			return fmt.Errorf("%w: TOOL_START tool_status must be %q", ErrMalformedFrame, ToolStatusRunning)
		}
	case ToolEndEvent:
		if strings.TrimSpace(f.ToolCallID) == "" {
			return fmt.Errorf("%w: TOOL_END tool_call_id is required", ErrMalformedFrame)
		}
		if err := validateToolKind(f.ToolKind); err != nil {
			return err
		}
		if f.ToolStatus != ToolStatusCompleted && f.ToolStatus != ToolStatusFailed {
			return fmt.Errorf("%w: TOOL_END tool_status must be %q or %q", ErrMalformedFrame, ToolStatusCompleted, ToolStatusFailed)
		}
	case TurnStartEvent:
		if strings.TrimSpace(f.TurnID) == "" {
			return fmt.Errorf("%w: TURN_START turn_id is required", ErrMalformedFrame)
		}
		if f.TurnStatus != "" && f.TurnStatus != TurnStatusWorking {
			return fmt.Errorf("%w: TURN_START turn_status must be %q", ErrMalformedFrame, TurnStatusWorking)
		}
	case TurnEndEvent:
		if strings.TrimSpace(f.TurnID) == "" {
			return fmt.Errorf("%w: TURN_END turn_id is required", ErrMalformedFrame)
		}
		switch f.TurnStatus {
		case TurnStatusCompleted, TurnStatusStopped, TurnStatusFailed:
		default:
			return fmt.Errorf("%w: TURN_END turn_status is invalid", ErrMalformedFrame)
		}
	case VerificationPassedEvent, VerificationFailedEvent, VerificationSkippedEvent, PRFeedbackEvent, TriggerFiredEvent,
		ToolPolicyAskEvent, ToolPolicyDenyEvent, ReadOnlyViolationEvent, ReadOnlyPromotedEvent,
		TurnSettledEvent, TurnRestartedEvent, SteerQueuedEvent, QuestOwnerChangedEvent:
		// Citadel/shim-emitted gate/feedback/policy summaries; no
		// per-type fields required (tool-policy frames carry the
		// usual tool identity fields when present).
	case StartingEvent:
		switch f.Phase {
		case StartingPhaseGolem, StartingPhaseHarness, StartingPhaseModel:
		default:
			return fmt.Errorf("%w: STARTING phase is invalid", ErrMalformedFrame)
		}
	case SteerInputCommand:
		if strings.TrimSpace(f.Input) == "" {
			return fmt.Errorf("%w: STEER_INPUT input is required", ErrMalformedFrame)
		}
		switch f.SteerMode {
		case "", SteerModeInterrupt, SteerModeQueue:
		default:
			return fmt.Errorf("%w: STEER_INPUT steer_mode %q is invalid", ErrMalformedFrame, f.SteerMode)
		}
	case ViewingFrameType:
		// Heartbeat: quest_id + ts only; commit is optional.
	case PresenceFrameType:
		// Server-emitted roster; viewers may be empty (nobody watching).
	case InterruptCommand:
		// Reason is optional: interrupting a turn needs no justification.
	case AbortCommand:
		if strings.TrimSpace(f.Reason) == "" {
			return fmt.Errorf("%w: ABORT reason is required", ErrMalformedFrame)
		}
	default:
		return fmt.Errorf("%w: %q", ErrUnknownType, f.Type)
	}
	return nil
}

func validURL(raw string) bool {
	return strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://")
}

func validateToolKind(kind string) error {
	switch kind {
	case ToolKindRead, ToolKindSearch, ToolKindEdit, ToolKindWrite, ToolKindExec, ToolKindGit, ToolKindTodo, ToolKindOther:
		return nil
	default:
		return fmt.Errorf("%w: tool_kind %q is invalid", ErrMalformedFrame, kind)
	}
}

// ValidateArtifactRef rejects arbitrary local paths. Artifact references must
// be Citadel-issued URIs or published HTTP(S) URLs.
func ValidateArtifactRef(ref string) error {
	if strings.TrimSpace(ref) == "" {
		return fmt.Errorf("%w: reference is required", ErrInvalidArtifact)
	}
	if strings.Contains(ref, "\\") || strings.Contains(ref, "..") {
		return fmt.Errorf("%w: local or traversal path is not allowed", ErrInvalidArtifact)
	}
	if strings.HasPrefix(ref, "artifact://") || strings.HasPrefix(ref, "state://") || strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "http://") {
		return nil
	}
	return fmt.Errorf("%w: use artifact://, state://, or HTTP(S)", ErrInvalidArtifact)
}

// Tool policy actions and rules (wire form of UFORGE_TOOL_POLICIES_JSON).
// Enforcement lives in each side's harness implementation; the rule
// shape is protocol.
const (
	ToolPolicyAllow = "allow"
	ToolPolicyAsk   = "ask"
	ToolPolicyDeny  = "deny"
)

// PolicyRule is one ordered tool-policy rule as delivered to a shim.
type PolicyRule struct {
	MatchKind string `json:"match_kind,omitempty"`
	MatchName string `json:"match_name,omitempty"`
	Action    string `json:"action"`
	Position  int    `json:"position"`
}
