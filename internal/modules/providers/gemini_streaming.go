package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"gemini-web-to-api/internal/commons/utils"
)

// StreamEvent is one incremental update from a Gemini Web generation. Text and
// reasoning deltas are already de-duplicated against earlier frames; Done is
// emitted once, after the final response has been parsed.
type StreamEvent struct {
	TextDelta      string
	ReasoningDelta string
	Done           bool
	Model          string
	ModelID        string
	RequestedModel string
	ConversationID string
	ResponseID     string
	Usage          *UsageMetadata
}

// GenerateContentStream is GenerateContent with incremental text and thought
// summary callbacks. The final *Response is the same object GenerateContent
// would return, so callers can keep using its cleaned text and metadata.
func (c *Client) GenerateContentStream(ctx context.Context, prompt string, onEvent func(StreamEvent) error, options ...GenerateOption) (*Response, error) {
	return c.generateContentWithSink(ctx, prompt, nil, newStreamSink(onEvent), options...)
}

// streamSink bridges Gemini Web's raw chunk callback to parsed StreamEvents.
// It also remembers whether anything was emitted: once the client has seen a
// delta, retrying the request would duplicate output, so the caller surfaces the
// error instead.
type streamSink struct {
	onEvent  func(StreamEvent) error
	parser   *streamDeltaParser
	emitted  bool
	err      error
	cancel   context.CancelFunc
	finished bool
}

func newStreamSink(onEvent func(StreamEvent) error) *streamSink {
	s := &streamSink{onEvent: onEvent}
	s.resetAttempt()
	return s
}

func (s *streamSink) resetAttempt() {
	s.parser = &streamDeltaParser{onEvent: s.emit}
	s.finished = false
}

func (s *streamSink) emit(ev StreamEvent) error {
	if s.onEvent == nil {
		return nil
	}
	if ev.TextDelta != "" || ev.ReasoningDelta != "" {
		s.emitted = true
	}
	if err := s.onEvent(ev); err != nil {
		s.err = err
		if s.cancel != nil {
			s.cancel()
		}
		return err
	}
	return nil
}

func (s *streamSink) feed(chunk []byte) {
	if s.err != nil {
		return
	}
	if err := s.parser.feed(chunk); err != nil {
		s.err = err
	}
}

// finish flushes any trailing frame and reconciles the parsed deltas with the
// authoritative response from parseResponse. The reconciliation matters when a
// final frame repeats or slightly changes the cumulative text.
func (s *streamSink) finish(resp *Response) error {
	if s.err != nil {
		return s.err
	}
	if s.finished {
		return nil
	}
	s.finished = true
	if err := s.parser.flush(); err != nil {
		return err
	}
	if resp == nil {
		return s.emit(StreamEvent{Done: true})
	}

	if delta := cumulativeDelta(s.parser.text, resp.Text); delta != "" {
		s.parser.text = resp.Text
		if err := s.parser.emit(StreamEvent{TextDelta: delta}); err != nil {
			return err
		}
	}

	finalReasoning := strings.TrimSpace(resp.ReasoningText)
	emittedReasoning := strings.TrimSpace(s.parser.reasoning)
	if finalReasoning != "" && finalReasoning != emittedReasoning {
		rest := finalReasoning
		if strings.HasPrefix(finalReasoning, emittedReasoning) {
			rest = strings.TrimPrefix(finalReasoning[len(emittedReasoning):], "\n")
		}
		if rest != "" {
			if emittedReasoning != "" && !strings.HasPrefix(finalReasoning, emittedReasoning) {
				rest = "\n" + rest
			}
			s.parser.reasoning = finalReasoning
			if err := s.parser.emit(StreamEvent{ReasoningDelta: rest}); err != nil {
				return err
			}
		}
	}

	return s.emit(StreamEvent{
		Done:           true,
		Model:          resp.Model,
		ModelID:        resp.ModelID,
		RequestedModel: resp.RequestedModel,
		ConversationID: resp.ConversationID,
		ResponseID:     resp.ResponseID,
		Usage:          resp.Usage,
	})
}

// streamDeltaParser turns Gemini Web's cumulative StreamGenerate frames into
// deltas. Gemini repeats the full current answer on candidate frames and emits
// thinking status labels on separate small frames; both are de-duplicated here.
type streamDeltaParser struct {
	buf       []byte
	text      string
	reasoning string
	lastLabel string
	onEvent   func(StreamEvent) error
}

func (p *streamDeltaParser) emit(ev StreamEvent) error {
	if p.onEvent == nil {
		return nil
	}
	return p.onEvent(ev)
}

func (p *streamDeltaParser) feed(chunk []byte) error {
	p.buf = append(p.buf, chunk...)
	for {
		nl := bytes.IndexByte(p.buf, '\n')
		if nl < 0 {
			return nil
		}
		line := p.buf[:nl]
		p.buf = p.buf[nl+1:]
		if err := p.processLine(line); err != nil {
			return err
		}
	}
}

func (p *streamDeltaParser) flush() error {
	if len(p.buf) == 0 {
		return nil
	}
	line := p.buf
	p.buf = nil
	return p.processLine(line)
}

func (p *streamDeltaParser) processLine(raw []byte) error {
	line := strings.TrimSpace(string(raw))
	if line == "" {
		return nil
	}
	line = strings.TrimPrefix(line, ")]}'")
	if !strings.HasPrefix(line, "[") {
		return nil
	}

	var root []interface{}
	if err := json.Unmarshal([]byte(line), &root); err != nil {
		return nil
	}
	for _, item := range root {
		arr, ok := item.([]interface{})
		if !ok || len(arr) < 3 {
			continue
		}
		if tag, _ := arr[0].(string); tag == "e" {
			continue
		}
		payloadStr, ok := arr[2].(string)
		if !ok {
			continue
		}
		var payload []interface{}
		if err := json.Unmarshal([]byte(payloadStr), &payload); err != nil {
			continue
		}

		if label := extractReasoningLabel(payload); label != "" {
			if err := p.addLabel(label); err != nil {
				return err
			}
		}
		if text, ok := extractStreamText(payload); ok {
			clean := utils.StripCitationArtifacts(text)
			if _, withoutMarkers := utils.ExtractThinkingAndText(clean); withoutMarkers != clean {
				clean = withoutMarkers
			}
			if delta := cumulativeDelta(p.text, clean); delta != "" {
				p.text = clean
				if err := p.emit(StreamEvent{TextDelta: delta}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (p *streamDeltaParser) addLabel(label string) error {
	label = strings.TrimSpace(label)
	if label == "" || label == p.lastLabel {
		return nil
	}
	p.lastLabel = label
	if p.reasoning != "" {
		p.reasoning += "\n"
	}
	p.reasoning += label
	return p.emit(StreamEvent{ReasoningDelta: label + "\n"})
}

// extractStreamText mirrors the candidate text extraction in parseResponse.
func extractStreamText(payload []interface{}) (string, bool) {
	if len(payload) > 4 {
		if candidates, ok := payload[4].([]interface{}); ok && len(candidates) > 0 {
			if first, ok := candidates[0].([]interface{}); ok && len(first) >= 2 {
				if parts, ok := first[1].([]interface{}); ok && len(parts) > 0 {
					if text, ok := parts[0].(string); ok {
						return text, true
					}
				}
			}
		}
	}
	if len(payload) > 2 && len(payload) < 5 {
		if fields, ok := payload[2].(map[string]interface{}); ok {
			if parts, ok := fields["7"].([]interface{}); ok && len(parts) > 0 {
				if text, ok := parts[0].(string); ok {
					return text, true
				}
			}
		}
	}
	return "", false
}

// cumulativeDelta returns the part of next that previous does not already
// contain. Gemini normally sends cumulative text, so this is a prefix diff.
func cumulativeDelta(previous, next string) string {
	if next == "" || next == previous {
		return ""
	}
	if strings.HasPrefix(next, previous) {
		return next[len(previous):]
	}
	// A revision, or the first frame after a retry. Keep the common UTF-8
	// prefix so a replaced answer is not echoed from the beginning twice.
	n := 0
	for n < len(previous) && n < len(next) && previous[n] == next[n] {
		n++
	}
	for n > 0 && n < len(next) && !utf8RuneStart(next[n]) {
		n--
	}
	return next[n:]
}

func utf8RuneStart(b byte) bool {
	return b&0xC0 != 0x80
}
