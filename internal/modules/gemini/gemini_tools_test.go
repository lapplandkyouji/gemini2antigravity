package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/gemini/dto"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"

	"go.uber.org/zap"
)

const weatherTools = `"tools":[{"functionDeclarations":[
	{"name":"get_weather","parameters":{"type":"OBJECT","properties":{"city":{"type":"STRING"}}}},
	{"name":"get_time","parameters":{"type":"OBJECT","properties":{"city":{"type":"STRING"}}}}]}]`

// fakeGeminiReply answers prompts with reply, or with replies in order when it
// is set, and records the prompts.
type fakeGeminiReply struct {
	reply   string
	replies []string
	prompts []string
}

func (f *fakeGeminiReply) generate(_ context.Context, prompt string, _ ...providers.GenerateOption) (*providers.Response, error) {
	index := len(f.prompts)
	f.prompts = append(f.prompts, prompt)
	reply := f.reply
	if len(f.replies) > 0 {
		if index >= len(f.replies) {
			index = len(f.replies) - 1
		}
		reply = f.replies[index]
	}
	return &providers.Response{Text: reply}, nil
}

func toolTestService(fake *fakeGeminiReply) *GeminiService {
	return &GeminiService{log: zap.NewNop(), generate: fake.generate}
}

func decodeGenerateRequest(t *testing.T, body string) dto.GeminiGenerateRequest {
	t.Helper()
	var req dto.GeminiGenerateRequest
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	return req
}

func TestGenerateContentCompletesAToolCycle(t *testing.T) {
	// Round 1: the model asks for the tool.
	fake := &fakeGeminiReply{reply: `{"status":"call","tool_calls":[{"name":"get_weather","arguments":{"city":"Hanoi"}}]}`}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"What is the weather in Hanoi?"}]}],`+weatherTools+`}`)
	resp, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if err != nil {
		t.Fatal(err)
	}
	candidate := resp.Candidates[0]
	if candidate.FinishReason != "STOP" || len(candidate.Content.Parts) != 1 || candidate.Content.Parts[0].FunctionCall == nil {
		t.Fatalf("round 1 candidate = %+v, want one functionCall part and STOP", candidate)
	}
	raw, _ := json.Marshal(resp)
	if !strings.Contains(string(raw), `"functionCall":{"name":"get_weather","args":{"city":"Hanoi"}}`) {
		t.Fatalf("round 1 response = %s, want a camelCase functionCall", raw)
	}

	// Round 2: the client sends the call and its result back.
	fake = &fakeGeminiReply{reply: `{"status":"text","content":"It is 31°C and sunny in Hanoi."}`}
	req = decodeGenerateRequest(t, `{"contents":[
		{"role":"user","parts":[{"text":"What is the weather in Hanoi?"}]},
		{"role":"model","parts":[{"functionCall":{"name":"get_weather","args":{"city":"Hanoi"}}}]},
		{"role":"user","parts":[{"functionResponse":{"name":"get_weather","response":{"temp_c":31,"sky":"sunny"}}}]}
	],`+weatherTools+`}`)
	resp, err = toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if err != nil {
		t.Fatal(err)
	}
	prompt := fake.prompts[0]
	for _, want := range []string{
		`Model: [Call Tool: get_weather with Input: {"city":"Hanoi"}]`,
		`User: [Tool Result for get_weather]: {"temp_c":31,"sky":"sunny"}`,
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("round 2 prompt lacks %q:\n%s", want, prompt)
		}
	}
	if got := resp.Candidates[0].Content.Parts[0].Text; got != "It is 31°C and sunny in Hanoi." {
		t.Fatalf("round 2 text = %q, want the final answer", got)
	}
}

func TestGenerateContentAppliesToolConfig(t *testing.T) {
	question := `"contents":[{"role":"user","parts":[{"text":"What is the weather in Hanoi?"}]}],`

	t.Run("NONE offers no tools", func(t *testing.T) {
		fake := &fakeGeminiReply{reply: "It is sunny."}
		req := decodeGenerateRequest(t, `{`+question+weatherTools+`,"toolConfig":{"functionCallingConfig":{"mode":"NONE"}}}`)
		resp, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(fake.prompts[0], "Available tools") {
			t.Fatalf("mode NONE prompt still offers tools:\n%s", fake.prompts[0])
		}
		if got := resp.Candidates[0].Content.Parts[0].Text; got != "It is sunny." {
			t.Fatalf("text = %q, want the plain reply", got)
		}
	})

	t.Run("ANY requires a call", func(t *testing.T) {
		fake := &fakeGeminiReply{reply: `{"status":"call","tool_calls":[{"name":"get_weather","arguments":{}}]}`}
		req := decodeGenerateRequest(t, `{`+question+weatherTools+`,"toolConfig":{"functionCallingConfig":{"mode":"ANY"}}}`)
		if _, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(fake.prompts[0], "You must return at least one tool call") {
			t.Fatalf("mode ANY prompt does not require a call:\n%s", fake.prompts[0])
		}
	})

	t.Run("allowedFunctionNames restricts the tools", func(t *testing.T) {
		fake := &fakeGeminiReply{replies: []string{
			`{"status":"call","tool_calls":[{"name":"get_weather","arguments":{"city":"Hanoi"}}]}`,
			`{"status":"call","tool_calls":[{"name":"get_time","arguments":{"city":"Hanoi"}}]}`,
		}}
		req := decodeGenerateRequest(t, `{`+question+weatherTools+
			`,"toolConfig":{"functionCallingConfig":{"mode":"ANY","allowedFunctionNames":["get_time"]}}}`)
		resp, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(fake.prompts[0], "name: get_weather") || !strings.Contains(fake.prompts[0], "name: get_time") {
			t.Fatalf("prompt must list only get_time:\n%s", fake.prompts[0])
		}
		if len(fake.prompts) != 2 {
			t.Fatalf("attempts = %d, want 2 (disallowed call then retry)", len(fake.prompts))
		}
		if !strings.Contains(fake.prompts[1], `unknown or disallowed tool "get_weather"`) {
			t.Fatalf("retry prompt lacks the disallowed-tool feedback:\n%s", fake.prompts[1])
		}
		part := resp.Candidates[0].Content.Parts[0]
		if part.FunctionCall == nil || part.FunctionCall.Name != "get_time" {
			t.Fatalf("part = %+v, want a get_time call", part)
		}
	})

	t.Run("undeclared tools are rejected", func(t *testing.T) {
		fake := &fakeGeminiReply{reply: `{"status":"call","tool_calls":[{"name":"delete_files","arguments":{}}]}`}
		req := decodeGenerateRequest(t, `{`+question+weatherTools+`}`)
		_, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
		if !errors.Is(err, ErrInvalidToolCall) {
			t.Fatalf("err = %v, want ErrInvalidToolCall", err)
		}
		if len(fake.prompts) != maxToolBridgeAttempts {
			t.Fatalf("attempts = %d, want %d", len(fake.prompts), maxToolBridgeAttempts)
		}
		if !strings.Contains(fake.prompts[1], `unknown or disallowed tool "delete_files"`) {
			t.Fatalf("retry prompt lacks the undeclared-tool feedback:\n%s", fake.prompts[1])
		}
	})
}

const requiredTools = `"tools":[{"functionDeclarations":[
	{"name":"read_file","parameters":{"type":"OBJECT","properties":{"path":{"type":"STRING"}},"required":["path"]}}]}]`

func TestGenerateContentRetriesWhenARequiredArgumentIsMissing(t *testing.T) {
	fake := &fakeGeminiReply{replies: []string{
		`{"status":"call","tool_calls":[{"name":"read_file","arguments":{}}]}`,
		`{"status":"call","tool_calls":[{"name":"read_file","arguments":{"path":"core.md"}}]}`,
	}}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"Read core.md"}]}],`+requiredTools+`}`)
	resp, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.prompts) != 2 {
		t.Fatalf("attempts = %d, want 2", len(fake.prompts))
	}
	if !strings.Contains(fake.prompts[1], `missing required argument "path"`) {
		t.Fatalf("retry prompt lacks the missing-argument feedback:\n%s", fake.prompts[1])
	}
	call := resp.Candidates[0].Content.Parts[0].FunctionCall
	if call == nil || call.Name != "read_file" || string(call.Args) != `{"path":"core.md"}` {
		t.Fatalf("call = %+v, want read_file with a path", call)
	}
}

func TestGenerateContentAcceptsStringifiedArguments(t *testing.T) {
	fake := &fakeGeminiReply{reply: `{"status":"call","tool_calls":[{"name":"read_file","arguments":"{\"path\":\"core.md\"}"}]}`}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"Read core.md"}]}],`+requiredTools+`}`)
	resp, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.prompts) != 1 {
		t.Fatalf("attempts = %d, want 1", len(fake.prompts))
	}
	call := resp.Candidates[0].Content.Parts[0].FunctionCall
	if call == nil || string(call.Args) != `{"path":"core.md"}` {
		t.Fatalf("call = %+v, want normalized arguments", call)
	}
}

func TestGenerateContentRejectsNonObjectArguments(t *testing.T) {
	fake := &fakeGeminiReply{reply: `{"status":"call","tool_calls":[{"name":"read_file","arguments":["core.md"]}]}`}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"Read core.md"}]}],`+requiredTools+`}`)
	_, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if !errors.Is(err, ErrInvalidToolCall) {
		t.Fatalf("err = %v, want ErrInvalidToolCall", err)
	}
	if len(fake.prompts) != maxToolBridgeAttempts {
		t.Fatalf("attempts = %d, want %d", len(fake.prompts), maxToolBridgeAttempts)
	}
	if !strings.Contains(fake.prompts[1], "arguments must be a JSON object") {
		t.Fatalf("retry prompt lacks the argument-shape feedback:\n%s", fake.prompts[1])
	}
}

func TestGenerateContentRequiresACallInANYMode(t *testing.T) {
	fake := &fakeGeminiReply{reply: `{"status":"text","content":"I would rather not call a tool."}`}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"Read core.md"}]}],`+requiredTools+
		`,"toolConfig":{"functionCallingConfig":{"mode":"ANY"}}}`)
	_, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if !errors.Is(err, ErrInvalidToolCall) {
		t.Fatalf("err = %v, want ErrInvalidToolCall", err)
	}
	if len(fake.prompts) != maxToolBridgeAttempts {
		t.Fatalf("attempts = %d, want %d", len(fake.prompts), maxToolBridgeAttempts)
	}
	if !strings.Contains(fake.prompts[1], "the reply contained no tool call") {
		t.Fatalf("retry prompt lacks the missing-call feedback:\n%s", fake.prompts[1])
	}
}

func TestGenerateContentDoesNotLeakAnEmptyBridgeTextReply(t *testing.T) {
	fake := &fakeGeminiReply{reply: `{"status":"text","content":""}`}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"Say nothing."}]}],`+requiredTools+`}`)
	resp, err := toolTestService(fake).GenerateContent(context.Background(), "gemini-3.6-flash", req)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.prompts) != 1 {
		t.Fatalf("attempts = %d, want 1", len(fake.prompts))
	}
	for _, part := range resp.Candidates[0].Content.Parts {
		if part.Text != "" {
			t.Fatalf("empty bridge text leaked as %q", part.Text)
		}
	}
}

func TestGenerateContentStreamRepairsAnUnusableToolCall(t *testing.T) {
	var repairPrompts, streamPrompts []string
	service := &GeminiService{
		log: zap.NewNop(),
		generate: func(_ context.Context, prompt string, _ ...providers.GenerateOption) (*providers.Response, error) {
			repairPrompts = append(repairPrompts, prompt)
			return &providers.Response{Text: `{"status":"call","tool_calls":[{"name":"read_file","arguments":{"path":"core.md"}}]}`}, nil
		},
		generateStream: func(_ context.Context, prompt string, onEvent func(providers.StreamEvent) error, _ ...providers.GenerateOption) (*providers.Response, error) {
			streamPrompts = append(streamPrompts, prompt)
			if err := onEvent(providers.StreamEvent{ReasoningDelta: "Planning a tool call"}); err != nil {
				return nil, err
			}
			return &providers.Response{
				Text:          `{"status":"call","tool_calls":[{"name":"read_file","arguments":{}}]}`,
				ReasoningText: "Planning a tool call",
			}, nil
		},
	}
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"Read core.md"}]}],`+requiredTools+`}`)

	var parts []dto.Part
	err := service.GenerateContentStream(context.Background(), "gemini-3.6-flash", req, func(resp dto.GeminiGenerateResponse) bool {
		parts = append(parts, resp.Candidates[0].Content.Parts...)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(streamPrompts) != 1 || len(repairPrompts) != 1 {
		t.Fatalf("streams=%d repairs=%d, want one each", len(streamPrompts), len(repairPrompts))
	}
	if !strings.Contains(repairPrompts[0], `missing required argument "path"`) {
		t.Fatalf("repair prompt lacks the missing-argument feedback:\n%s", repairPrompts[0])
	}
	var reasoning string
	var call *dto.FunctionCall
	for i := range parts {
		if parts[i].Thought {
			reasoning += parts[i].Text
		}
		if parts[i].FunctionCall != nil {
			call = parts[i].FunctionCall
		}
	}
	if reasoning != "Planning a tool call" {
		t.Fatalf("reasoning = %q, want the streamed thought", reasoning)
	}
	if call == nil || call.Name != "read_file" || string(call.Args) != `{"path":"core.md"}` {
		t.Fatalf("call = %+v, want the repaired read_file call", call)
	}
}

func TestParseToolBridgeOutputFindsJSONAfterDraftBlocks(t *testing.T) {
	// Gemini sometimes drafts a Python block and its imagined output inside the
	// reply text, then appends the bridge JSON. The drafts must not hide the
	// JSON, and only the content field may reach the client.
	req := decodeGenerateRequest(t, `{"contents":[{"role":"user","parts":[{"text":"What is 23 times 17?"}]}],`+weatherTools+`}`)
	text := "```python\nprint(f\"answer={23 * 17}\")\n```\n\n```text\nanswer=391\n```\n\n" +
		`{"status":"text","content":"23 times 17 is 391."}`

	calls, content, err := toolTestService(nil).parseToolBridgeOutput(req, text)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("calls = %+v, want none", calls)
	}
	if content != "23 times 17 is 391." {
		t.Fatalf("content = %q, want the bridge content without the drafts", content)
	}
}
