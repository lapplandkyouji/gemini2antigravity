package providers

import (
	"encoding/json"
	"strings"
	"testing"
)

func mockFrame(payload any) string {
	encoded, _ := json.Marshal(payload)
	line, _ := json.Marshal([]any{[]any{"wrb.fr", nil, string(encoded)}})
	return string(line) + "\n"
}

func mockReasoningFrame(label string) string {
	return mockFrame([]any{nil, "mock-conversation", map[string]any{
		"7":  []any{nil, nil, nil, nil, nil, []any{label}},
		"44": true,
	}})
}

func mockTextFrame(text string) string {
	return mockFrame([]any{nil, "mock-conversation", nil, nil, []any{
		[]any{"mock-choice", []any{text}},
	}})
}

func mockEndFrame() string {
	return `[["e",4,null,null,241]]` + "\n"
}

func TestParseResponseAcceptsMockFrames(t *testing.T) {
	var raw strings.Builder
	raw.WriteString(mockReasoningFrame("Reading the request"))
	raw.WriteString(mockTextFrame("Mock answer t"))
	raw.WriteString(mockTextFrame("Mock answer to: Hello mock"))
	raw.WriteString(mockEndFrame())

	client := &Client{}
	resp, err := client.parseResponse(raw.String())
	if err != nil {
		t.Fatalf("parseResponse: %v\n%s", err, raw.String())
	}
	if resp.Text != "Mock answer to: Hello mock" {
		t.Fatalf("text = %q", resp.Text)
	}
	if resp.ReasoningText != "Reading the request" {
		t.Fatalf("reasoning = %q", resp.ReasoningText)
	}
}

func TestStreamParserEmitsDeltas(t *testing.T) {
	var events []StreamEvent
	parser := &streamDeltaParser{onEvent: func(ev StreamEvent) error {
		events = append(events, ev)
		return nil
	}}

	chunks := mockReasoningFrame("Reading the request") + mockTextFrame("Hello") + mockTextFrame("Hello world")
	if err := parser.feed([]byte(chunks)); err != nil {
		t.Fatal(err)
	}
	if err := parser.flush(); err != nil {
		t.Fatal(err)
	}

	var text, reasoning string
	for _, ev := range events {
		text += ev.TextDelta
		reasoning += ev.ReasoningDelta
	}
	if text != "Hello world" {
		t.Fatalf("text deltas = %q", text)
	}
	if strings.TrimSpace(reasoning) != "Reading the request" {
		t.Fatalf("reasoning deltas = %q", reasoning)
	}
}

func TestCumulativeDeltaHandlesRevision(t *testing.T) {
	if got := cumulativeDelta("Hello", "Hello world"); got != " world" {
		t.Fatalf("prefix delta = %q", got)
	}
	if got := cumulativeDelta("Hello world", "Hello"); got != "" {
		t.Fatalf("revision delta = %q", got)
	}
	if got := cumulativeDelta("", "abc"); got != "abc" {
		t.Fatalf("initial delta = %q", got)
	}
}

func TestStreamSinkHoldsCannedPrefixUntilItDiverges(t *testing.T) {
	var text string
	sink := newStreamSink(func(ev StreamEvent) error {
		text += ev.TextDelta
		return nil
	}, defaultErrorReplies)

	sink.feed([]byte(mockTextFrame("I")))
	if text != "" {
		t.Fatalf("a possible canned reply prefix was emitted early: %q", text)
	}
	sink.feed([]byte(mockTextFrame("I think this is an answer")))
	if text != "I think this is an answer" {
		t.Fatalf("held text was not flushed exactly once: %q", text)
	}
}

func TestStreamSinkSuppressesCannedReply(t *testing.T) {
	var text string
	sink := newStreamSink(func(ev StreamEvent) error {
		text += ev.TextDelta
		return nil
	}, defaultErrorReplies)

	reply := defaultErrorReplies[0]
	sink.feed([]byte(mockTextFrame(reply) + mockEndFrame()))
	if text != "" {
		t.Fatalf("canned reply reached the client: %q", text)
	}
	if sink.emittedText {
		t.Fatal("canned reply must not block a retry")
	}
	if sink.pendingText != reply {
		t.Fatalf("pending text = %q, want %q", sink.pendingText, reply)
	}

	sink.resetAttempt()
	sink.feed([]byte(mockTextFrame("Recovered answer")))
	if text != "Recovered answer" {
		t.Fatalf("retry text = %q", text)
	}
	if !sink.emittedText {
		t.Fatal("real text must be marked as emitted")
	}
}

func TestStreamSinkFlushesHeldTextOnFinish(t *testing.T) {
	var text string
	sink := newStreamSink(func(ev StreamEvent) error {
		text += ev.TextDelta
		return nil
	}, defaultErrorReplies)

	sink.feed([]byte(mockTextFrame("I seem")))
	if text != "" {
		t.Fatalf("prefix emitted too early: %q", text)
	}
	if err := sink.finish(&Response{Text: "I seem"}); err != nil {
		t.Fatal(err)
	}
	if text != "I seem" {
		t.Fatalf("finish did not flush the held text: %q", text)
	}
}

func TestStreamSinkSuppressedTextDoesNotBlockRetry(t *testing.T) {
	var text string
	sink := newStreamSink(func(ev StreamEvent) error {
		text += ev.TextDelta
		return nil
	}, defaultErrorReplies)
	sink.suppressText = true

	sink.feed([]byte(mockTextFrame("partial tool bridge answer")))
	if err := sink.finish(&Response{Text: "partial tool bridge answer"}); err != nil {
		t.Fatal(err)
	}
	if text != "" {
		t.Fatalf("suppressed text reached the client: %q", text)
	}
	if sink.emittedText {
		t.Fatal("suppressed text must not block a retry")
	}
}
