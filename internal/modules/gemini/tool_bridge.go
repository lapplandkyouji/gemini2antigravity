package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/lapplandkyouji/gemini2antigravity/internal/commons/utils"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/gemini/dto"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"

	"go.uber.org/zap"
)

const maxToolBridgeAttempts = 2

// ErrInvalidToolCall reports a bridge reply that tried to call a tool but whose
// call cannot be used. The caller may retry the whole turn at a higher level.
var ErrInvalidToolCall = errors.New("invalid tool call")

type toolBridgePayload struct {
	Status    string           `json:"status"`
	ToolCalls []toolBridgeCall `json:"tool_calls"`
	Content   string           `json:"content"`
}

type toolBridgeCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// toolCallsKey matches the "tool_calls" key of a bridge reply.
var toolCallsKey = regexp.MustCompile(`"tool_calls"\s*:`)

// generateToolBridge asks Gemini for a bridge reply and retries, with a note
// about what was wrong, while the reply has no usable tool call. It never
// fabricates a call: when every attempt fails it returns ErrInvalidToolCall.
func (s *GeminiService) generateToolBridge(ctx context.Context, req dto.GeminiGenerateRequest, prompt string, opts []providers.GenerateOption) (*providers.Response, []dto.FunctionCall, string, error) {
	attemptPrompt := prompt
	var lastErr error
	for attempt := 1; attempt <= maxToolBridgeAttempts; attempt++ {
		response, err := s.generate(ctx, attemptPrompt, opts...)
		if err != nil {
			return nil, nil, "", err
		}

		calls, content, err := s.parseToolBridgeOutput(req, response.Text)
		if err == nil && requiresToolCall(req) && len(calls) == 0 {
			err = errors.New("the reply contained no tool call")
		}
		if err == nil {
			return response, calls, content, nil
		}

		lastErr = err
		s.log.Warn("Gemini returned an unusable tool call",
			zap.Int("attempt", attempt), zap.Int("max_attempts", maxToolBridgeAttempts),
			zap.Error(err))
		s.log.Debug("Unusable tool bridge reply", zap.String("text", response.Text))
		attemptPrompt = toolBridgeRepairPrompt(prompt, err)
	}
	return nil, nil, "", fmt.Errorf("%w after %d attempts: %v", ErrInvalidToolCall, maxToolBridgeAttempts, lastErr)
}

// repairToolBridge spends one extra request on a streamed reply that ended with
// an unusable call. The streamed reasoning is already on the wire, so only the
// repaired response is returned.
func (s *GeminiService) repairToolBridge(ctx context.Context, req dto.GeminiGenerateRequest, prompt string, opts []providers.GenerateOption, cause error) (*providers.Response, []dto.FunctionCall, string, error) {
	response, err := s.generate(ctx, toolBridgeRepairPrompt(prompt, cause), opts...)
	if err != nil {
		return nil, nil, "", err
	}
	calls, content, err := s.parseToolBridgeOutput(req, response.Text)
	if err == nil && requiresToolCall(req) && len(calls) == 0 {
		err = errors.New("the reply contained no tool call")
	}
	if err != nil {
		s.log.Warn("Gemini still returned an unusable tool call after one repair",
			zap.Error(err), zap.String("text", response.Text))
		return nil, nil, "", fmt.Errorf("%w after one repair: %v", ErrInvalidToolCall, err)
	}
	return response, calls, content, nil
}

func toolBridgeRepairPrompt(prompt string, cause error) string {
	return prompt + "\n\nYour previous reply could not be used: " + cause.Error() +
		". Reply again with one JSON object only, matching the output schema above, and set every required argument."
}

func requiresToolCall(req dto.GeminiGenerateRequest) bool {
	return req.FunctionCallingMode() == "ANY"
}

// parseToolBridgeOutput extracts function calls from a tool-bridge reply. A
// reply that is not bridge JSON is returned as plain assistant text. An error
// means the model tried to call a tool but the call cannot be used (unknown
// tool, malformed or incomplete arguments), so it must not reach the client.
func (s *GeminiService) parseToolBridgeOutput(req dto.GeminiGenerateRequest, text string) ([]dto.FunctionCall, string, error) {
	text = utils.StripAutoLinkedURLs(text)
	cleaned := utils.StripCodeFence(text)
	if cleaned == "" {
		return nil, "", nil
	}

	payload, ok := decodeToolBridgePayload(cleaned)
	if !ok {
		// An attempted tool call that is not valid JSON must not reach the
		// client as assistant text: the caller retries instead.
		if toolCallsKey.MatchString(cleaned) {
			return nil, "", fmt.Errorf("the tool call is not valid JSON (%v); inside JSON strings write a double quote as \\\" and a backslash as \\\\", toolBridgeJSONError(cleaned))
		}
		return nil, strings.TrimSpace(text), nil
	}

	schemas := make(map[string]json.RawMessage)
	for _, tool := range req.Tools {
		for _, fn := range tool.FunctionDeclarations {
			// Only declared tools that tool_config allows may reach the client.
			if !req.DeclaresFunction(fn.Name) || !req.AllowsFunction(fn.Name) {
				continue
			}
			schemas[fn.Name] = fn.Parameters
		}
	}

	calls := make([]dto.FunctionCall, 0, len(payload.ToolCalls))
	for _, tc := range payload.ToolCalls {
		name := strings.TrimSpace(tc.Name)
		if name == "" {
			continue
		}
		schema, allowed := schemas[name]
		if !allowed {
			return nil, "", fmt.Errorf("unknown or disallowed tool %q", name)
		}

		args, err := normalizeToolArguments(tc.Arguments)
		if err != nil {
			return nil, "", fmt.Errorf("tool %q: %w", name, err)
		}
		if err := checkRequiredToolArguments(schema, args); err != nil {
			return nil, "", fmt.Errorf("tool %q: %w", name, err)
		}
		calls = append(calls, dto.FunctionCall{Name: name, Args: json.RawMessage(args)})
	}
	if len(payload.ToolCalls) > 0 && len(calls) == 0 {
		return nil, "", errors.New("no tool call named one of the requested tools")
	}
	if payload.Status == "call" && len(calls) == 0 {
		return nil, "", errors.New("the reply said it would call a tool but listed none")
	}

	content := strings.TrimSpace(payload.Content)
	if content == "" && len(calls) == 0 && strings.TrimSpace(payload.Status) == "" {
		content = strings.TrimSpace(text)
	}
	return calls, content, nil
}

// toolBridgeJSONError describes why the JSON object in text does not decode.
func toolBridgeJSONError(text string) error {
	obj := utils.ExtractFirstJSONObject(text)
	if obj == "" {
		return errors.New("unterminated JSON object")
	}
	var v any
	if err := json.Unmarshal([]byte(utils.EscapeJSONStringControlChars(obj)), &v); err != nil {
		return err
	}
	return errors.New("unexpected JSON shape")
}

// decodeToolBridgePayload finds the bridge JSON in a reply. It tolerates prose
// around the JSON (including stray braces) and raw newlines inside JSON
// strings, which Gemini often writes for multi-line argument values.
func decodeToolBridgePayload(text string) (toolBridgePayload, bool) {
	if payload, ok := unmarshalToolBridgePayload(text); ok {
		return payload, true
	}

	for start := strings.Index(text, "{"); start >= 0; {
		if obj := utils.ExtractFirstJSONObject(text[start:]); obj != "" {
			if payload, ok := unmarshalToolBridgePayload(obj); ok {
				return payload, true
			}
		}
		next := strings.Index(text[start+1:], "{")
		if next < 0 {
			break
		}
		start += next + 1
	}
	return toolBridgePayload{}, false
}

// unmarshalToolBridgePayload decodes text as bridge JSON. Objects without
// tool_calls or content (such as a nested argument object) are rejected.
func unmarshalToolBridgePayload(text string) (toolBridgePayload, bool) {
	var payload toolBridgePayload
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		payload = toolBridgePayload{}
		if err := json.Unmarshal([]byte(utils.EscapeJSONStringControlChars(text)), &payload); err != nil {
			return toolBridgePayload{}, false
		}
	}
	if len(payload.ToolCalls) == 0 && strings.TrimSpace(payload.Content) == "" && strings.TrimSpace(payload.Status) == "" {
		return toolBridgePayload{}, false
	}
	return payload, true
}

// normalizeToolArguments returns tool-call arguments as a compact JSON object.
// Missing arguments mean an empty object; anything that is not a JSON object
// is an error instead of being replaced with "{}".
func normalizeToolArguments(raw json.RawMessage) (string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "{}", nil
	}

	// Some replies encode the arguments as a JSON string.
	if strings.HasPrefix(trimmed, "\"") {
		var asString string
		if err := json.Unmarshal([]byte(trimmed), &asString); err != nil {
			return "", fmt.Errorf("arguments are not valid JSON: %w", err)
		}
		trimmed = strings.TrimSpace(asString)
		if trimmed == "" {
			return "{}", nil
		}
	}

	if !strings.HasPrefix(trimmed, "{") {
		return "", errors.New("arguments must be a JSON object")
	}
	if !json.Valid([]byte(trimmed)) {
		trimmed = utils.EscapeJSONStringControlChars(trimmed)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, []byte(trimmed)); err != nil {
		return "", fmt.Errorf("arguments are not valid JSON: %w", err)
	}
	return compact.String(), nil
}

// toolSchema is the part of a JSON Schema needed to find missing arguments.
type toolSchema struct {
	Properties map[string]toolSchema `json:"properties"`
	Required   []string              `json:"required"`
}

// checkRequiredToolArguments reports the first required property that args
// leaves out, including those of nested objects. It is not a full JSON Schema
// validator: schemas it cannot read are not checked.
func checkRequiredToolArguments(schema json.RawMessage, args string) error {
	if len(schema) == 0 {
		return nil
	}
	var parsed toolSchema
	if err := json.Unmarshal(schema, &parsed); err != nil {
		return nil
	}
	return missingToolRequired(parsed, json.RawMessage(args), "")
}

func missingToolRequired(schema toolSchema, value json.RawMessage, path string) error {
	if len(schema.Required) == 0 && len(schema.Properties) == 0 {
		return nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(value, &obj); err != nil {
		return nil
	}
	for _, key := range schema.Required {
		if _, ok := obj[key]; !ok {
			return fmt.Errorf("missing required argument %q", path+key)
		}
	}
	for key, sub := range schema.Properties {
		if v, ok := obj[key]; ok {
			if err := missingToolRequired(sub, v, path+key+"."); err != nil {
				return err
			}
		}
	}
	return nil
}
