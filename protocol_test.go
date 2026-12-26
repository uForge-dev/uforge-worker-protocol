package protocol

import (
	"testing"
)

func testTimestamp() string { return "2026-12-04T11:51:56Z" }

func intPtr(v int) *int { return &v }

func TestFrameEncodeDecode(t *testing.T) {
	t.Parallel()
	frames := []Frame{
		{Type: LogEvent, QuestID: "q1", Timestamp: testTimestamp(), Stream: "stdout", Line: "building"},
		{Type: PromptSentEvent, QuestID: "q1", Timestamp: testTimestamp(), Prompt: "Fix the bug"},
		{Type: InputRequiredEvent, QuestID: "q1", Timestamp: testTimestamp(), Question: "Which approach?", Options: []string{"a", "b"}},
		{Type: ArtifactEvent, QuestID: "q1", Timestamp: testTimestamp(), Kind: "screenshot", Path: "artifact://q1/screenshot.png", Caption: "UI"},
		{Type: PRReadyEvent, QuestID: "q1", Timestamp: testTimestamp(), PRURL: "https://github.com/example/repo/pull/1", Summary: "Ready"},
		{Type: CompletedEvent, QuestID: "q1", Timestamp: testTimestamp(), Summary: "Done"},
		{Type: ErrorEvent, QuestID: "q1", Timestamp: testTimestamp(), Message: "failed"},
		{Type: SteerInputCommand, QuestID: "q1", Timestamp: testTimestamp(), Input: "continue"},
		{Type: AbortCommand, QuestID: "q1", Timestamp: testTimestamp(), Reason: "operator stop"},
		{Type: ToolStartEvent, QuestID: "q1", Timestamp: testTimestamp(), SessionID: "s1", TurnID: "t1", ToolCallID: "c1", ToolName: "read", ToolKind: ToolKindRead, ToolStatus: ToolStatusRunning, ToolSummary: "Read src/main.go", ToolMetadata: &ToolMetadata{Path: "src/main.go", StartLine: 10, EndLine: 45, LinesRead: 36}},
		{Type: ToolEndEvent, QuestID: "q1", Timestamp: testTimestamp(), SessionID: "s1", TurnID: "t1", ToolCallID: "c1", ToolName: "bash", ToolKind: ToolKindExec, ToolStatus: ToolStatusCompleted, ToolSummary: "Ran go test ./...", DurationMs: 1400, ToolMetadata: &ToolMetadata{Command: "go test ./...", ExitCode: intPtr(0), StdoutPreview: "ok"}},
		{Type: ToolEndEvent, QuestID: "q1", Timestamp: testTimestamp(), ToolCallID: "c9", ToolName: "todo", ToolKind: ToolKindTodo, ToolStatus: ToolStatusCompleted, ToolSummary: "Todo init (1/2 done)", ToolMetadata: &ToolMetadata{Todos: []TodoItem{{Text: "Write config", Status: "completed"}, {Text: "Add tests", Status: "not-started"}}}},
		{Type: TurnStartEvent, QuestID: "q1", Timestamp: testTimestamp(), SessionID: "s1", TurnID: "t1", TurnStatus: TurnStatusWorking},
		{Type: TurnEndEvent, QuestID: "q1", Timestamp: testTimestamp(), SessionID: "s1", TurnID: "t1", TurnStatus: TurnStatusCompleted, DurationMs: 12000, InputTokens: 800, OutputTokens: 300},
	}

	for _, frame := range frames {
		t.Run(frame.Type, func(t *testing.T) {
			encoded, err := EncodeFrame(frame)
			if err != nil {
				t.Fatalf("EncodeFrame: %v", err)
			}
			decoded, err := DecodeFrame(encoded)
			if err != nil {
				t.Fatalf("DecodeFrame: %v", err)
			}
			if decoded.Type != frame.Type || decoded.QuestID != frame.QuestID {
				t.Fatalf("round trip mismatch: %#v", decoded)
			}
		})
	}
}

func TestDecodeRejectsRequiredFieldsAndUnknownTypes(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, raw string }{
		{"unknown", `{"type":"NOPE","quest_id":"q1","ts":"2026-12-04T11:51:56Z"}`},
		{"missing quest", `{"type":"ERROR","ts":"2026-12-04T11:51:56Z","message":"bad"}`},
		{"bad timestamp", `{"type":"ERROR","quest_id":"q1","ts":"yesterday","message":"bad"}`},
		{"missing payload", `{"type":"INPUT_REQUIRED","quest_id":"q1","ts":"2026-12-04T11:51:56Z"}`},
		{"malformed payload", `{"type":"LOG","quest_id":"q1","ts":"2026-12-04T11:51:56Z","stream":"bad","line":"x"}`},
		{"unknown field", `{"type":"ERROR","quest_id":"q1","ts":"2026-12-04T11:51:56Z","message":"bad","extra":true}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeFrame([]byte(tc.raw)); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestTypedPayloadEncoding(t *testing.T) {
	t.Parallel()
	frame := Frame{
		Type: LogEvent, QuestID: "q1", Timestamp: testTimestamp(),
		Payload: LogPayload{Stream: "stdout", Line: "building"},
	}
	encoded, err := EncodeFrame(frame)
	if err != nil {
		t.Fatalf("EncodeFrame typed payload: %v", err)
	}
	decoded, err := DecodeFrame(encoded)
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if decoded.Line != "building" {
		t.Fatalf("typed payload was not normalized: %#v", decoded)
	}
}

func TestToolFrameValidation(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, raw string }{
		{"tool start missing id", `{"type":"TOOL_START","quest_id":"q1","ts":"2026-12-04T11:51:56Z","tool_kind":"read"}`},
		{"tool start bad kind", `{"type":"TOOL_START","quest_id":"q1","ts":"2026-12-04T11:51:56Z","tool_call_id":"c1","tool_kind":"bogus"}`},
		{"tool end running status", `{"type":"TOOL_END","quest_id":"q1","ts":"2026-12-04T11:51:56Z","tool_call_id":"c1","tool_kind":"exec","tool_status":"running"}`},
		{"turn end missing status", `{"type":"TURN_END","quest_id":"q1","ts":"2026-12-04T11:51:56Z","turn_id":"t1"}`},
		{"turn start missing id", `{"type":"TURN_START","quest_id":"q1","ts":"2026-12-04T11:51:56Z"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeFrame([]byte(tc.raw)); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	// Typed payload form round-trips through the flattened envelope.
	frame := Frame{Type: ToolEndEvent, QuestID: "q1", Timestamp: testTimestamp(), ToolCallID: "c1", ToolKind: ToolKindEdit, ToolStatus: ToolStatusCompleted, Payload: ToolPayload{ToolCallID: "c1", ToolKind: ToolKindEdit, ToolStatus: ToolStatusCompleted, ToolMetadata: &ToolMetadata{Path: "a.go"}}}
	encoded, err := EncodeFrame(frame)
	if err != nil {
		t.Fatalf("EncodeFrame typed tool payload: %v", err)
	}
	decoded, err := DecodeFrame(encoded)
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if decoded.ToolMetadata == nil || decoded.ToolMetadata.Path != "a.go" {
		t.Fatalf("typed tool payload not normalized: %#v", decoded)
	}
}

func TestArtifactRefValidation(t *testing.T) {
	t.Parallel()
	for _, ref := range []string{"/tmp/a.png", "../a.png", `C:\\a.png`, "relative.png"} {
		if err := ValidateArtifactRef(ref); err == nil {
			t.Fatalf("accepted unsafe artifact %q", ref)
		}
	}
	for _, ref := range []string{"artifact://q1/a.png", "https://example.com/a.png", "state://q1/session.json"} {
		if err := ValidateArtifactRef(ref); err != nil {
			t.Fatalf("rejected artifact %q: %v", ref, err)
		}
	}
}
