package gemini

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/gemini/dto"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"
	"github.com/lapplandkyouji/gemini2antigravity/internal/usage"

	"go.uber.org/zap"
)

func TestStreamContentFinalChunkCarriesUsage(t *testing.T) {
	usage := &dto.UsageMetadata{PromptTokenCount: 3, CandidatesTokenCount: 1, TotalTokenCount: 4}
	resp := &dto.GeminiGenerateResponse{
		Candidates: []dto.Candidate{{
			Content:      dto.Content{Role: "model", Parts: []dto.Part{{Text: "Hi"}}},
			FinishReason: "STOP",
		}},
		UsageMetadata: usage,
	}
	var chunks []dto.GeminiGenerateResponse
	err := (&GeminiService{log: zap.NewNop()}).streamContent(context.Background(), resp, func(chunk dto.GeminiGenerateResponse) bool {
		chunks = append(chunks, chunk)
		return true
	})
	if err != nil {
		t.Fatal(err)
	}

	last := chunks[len(chunks)-1]
	if last.Candidates[0].FinishReason != "STOP" {
		t.Fatalf("last chunk is not the STOP chunk: %+v", last)
	}
	if last.UsageMetadata == nil || *last.UsageMetadata != *usage {
		t.Fatalf("final chunk usageMetadata = %+v, want %+v", last.UsageMetadata, usage)
	}
}

func TestGenerationOptionsVariantOverridesThinkingBudget(t *testing.T) {
	req := dto.GeminiGenerateRequest{
		GenerationConfig: &dto.GenerationConfig{
			ThinkingConfig: &dto.ThinkingConfig{ThinkingBudget: 4096},
		},
	}
	opts := generationOptions("gemini-deeper-analysis-effort-low-web", req, nil)
	config := &providers.GenerateConfig{}
	for _, opt := range opts {
		opt(config)
	}
	if config.Model != "gemini-deeper-analysis-web" || config.ThinkingLevel != "low" {
		t.Fatalf("variant options = %#v, want the base model at low effort", config)
	}

	opts = generationOptions("gemini-deeper-analysis-web", req, nil)
	config = &providers.GenerateConfig{}
	for _, opt := range opts {
		opt(config)
	}
	if config.ThinkingLevel != "medium" {
		t.Fatalf("base request effort = %q, want the 4096 budget mapped to medium", config.ThinkingLevel)
	}
}

func TestResponseUsagePrefersUpstreamThoughtTokens(t *testing.T) {
	response := &providers.Response{
		Text:          "answer",
		ReasoningText: "a much longer thought summary that would estimate higher",
		Usage: &providers.UsageMetadata{
			PromptTokens: 11, CompletionTokens: 7, ThoughtTokens: 5, TotalTokens: 18,
		},
	}
	got := responseUsage(response, "prompt")
	if got.PromptTokenCount != 11 || got.CandidatesTokenCount != 7 || got.ThoughtsTokenCount != 5 || got.TotalTokenCount != 18 {
		t.Fatalf("responseUsage = %+v, want upstream 11/7/5/18", got)
	}
}

type recordingUsageStore struct {
	entries []usage.Entry
}

func (r *recordingUsageStore) Record(entry usage.Entry) error {
	r.entries = append(r.entries, entry)
	return nil
}

func TestRecordUsageIncludesVariantEffortAndToolAttempts(t *testing.T) {
	recorder := &recordingUsageStore{}
	service := &GeminiService{log: zap.NewNop(), usage: recorder}
	response := &providers.Response{
		Text: "ok",
		Usage: &providers.UsageMetadata{
			PromptTokens: 3, CompletionTokens: 2, ThoughtTokens: 1, TotalTokens: 6,
		},
	}
	service.recordUsage(time.Now(), true, "prompt", response, nil, []providers.GenerateOption{
		providers.WithModel("gemini-deeper-analysis-effort-high-web"),
	})
	service.recordUsage(time.Now(), false, "prompt", nil, errors.New("upstream failed"), []providers.GenerateOption{
		providers.WithModel("gemini-deeper-analysis-effort-high-web"),
	})
	if len(recorder.entries) != 2 {
		t.Fatalf("entries = %#v, want one entry per attempt", recorder.entries)
	}
	okEntry := recorder.entries[0]
	if okEntry.Model != "gemini-deeper-analysis-web" || okEntry.Effort != "high" || !okEntry.Stream || okEntry.Status != "ok" {
		t.Fatalf("ok entry = %#v", okEntry)
	}
	if okEntry.PromptTokens != 3 || okEntry.CompletionTokens != 2 || okEntry.ThoughtTokens != 1 || okEntry.TotalTokens != 6 {
		t.Fatalf("ok entry tokens = %#v", okEntry)
	}
	errEntry := recorder.entries[1]
	if errEntry.Status != "error" || errEntry.Stream || errEntry.Effort != "high" {
		t.Fatalf("error entry = %#v", errEntry)
	}
}
