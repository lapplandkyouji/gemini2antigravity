package providers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func deeperAnalysisTestModel() geminiModel {
	return geminiModel{
		ModelInfo:     ModelInfo{ID: "gemini-deeper-analysis-web", DisplayName: "Deeper analysis"},
		ModelID:       geminiDeeperModelID,
		Capacity:      2,
		CapacityField: 12,
		ModelNumber:   3,
		InternalName:  "Neon4p0",
		Aliases:       []string{"neon", "deeper-analysis"},
	}
}

// A canned reply from Deeper analysis means the account cannot use the Neon
// route. It must not be retried like an ordinary transient failure, and the
// "conversation is too long" hint would be wrong.
func TestGenerateContentDeeperAnalysisFailsFast(t *testing.T) {
	attempts := 0
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = generationTestTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(mockTextFrame(defaultErrorReplies[0]) + mockEndFrame())),
			Request:    r,
		}, nil
	})

	client := &Client{
		at:           "test-token",
		cookieHeader: "session=test-cookie",
		cachedModels: []geminiModel{deeperAnalysisTestModel()},
		language:     "en",
		log:          zap.NewNop(),
		maxRetries:   3,
		errorReplies: defaultErrorReplies,
	}
	_, err := client.GenerateContent(context.Background(), "Hello", WithModel("gemini-deeper-analysis-web"))
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if !IsModelUnavailable(err) {
		t.Fatalf("error = %v, want ModelUnavailableError", err)
	}
	if !strings.Contains(err.Error(), "Deeper analysis (Neon)") || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("error %q does not name the unavailable model", err)
	}
	if strings.Contains(err.Error(), "conversation is very long") {
		t.Fatalf("error %q still suggests a long conversation", err)
	}
	var unavailable *ModelUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("errors.As ModelUnavailableError failed for %T", err)
	}
}

// The streaming path holds the first text until it can no longer be a canned
// reply. A Deeper-analysis failure must end empty and clearly, not leak the
// canned text to the client.
func TestGenerateContentStreamDeeperAnalysisDoesNotEmitCannedReply(t *testing.T) {
	attempts := 0
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = generationTestTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(mockTextFrame(defaultErrorReplies[0]) + mockEndFrame())),
			Request:    r,
		}, nil
	})

	client := &Client{
		at:           "test-token",
		cookieHeader: "session=test-cookie",
		cachedModels: []geminiModel{deeperAnalysisTestModel()},
		language:     "en",
		log:          zap.NewNop(),
		maxRetries:   3,
		errorReplies: defaultErrorReplies,
	}
	var text strings.Builder
	_, err := client.GenerateContentStream(context.Background(), "Hello", func(ev StreamEvent) error {
		text.WriteString(ev.TextDelta)
		return nil
	}, WithModel("gemini-deeper-analysis-web"))
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if text.Len() != 0 {
		t.Fatalf("streamed text = %q, want no canned reply", text.String())
	}
	if !IsModelUnavailable(err) {
		t.Fatalf("error = %v, want ModelUnavailableError", err)
	}
}

func TestParseGeminiModelsKeepsInternalName(t *testing.T) {
	neon := modelRPCEntry(geminiDeeperModelID, "Neon", "Deeper analysis", 3)
	neon[8], neon[16] = "Neon4p0", "Neon4p0"
	models, err := parseGeminiModels([]byte(modelRPCFixture(t, 1000, nil, nil, neon)))
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].InternalName != "Neon4p0" {
		t.Fatalf("models = %#v, want InternalName Neon4p0", models)
	}
	if !isDeeperAnalysisModel(models[0]) {
		t.Fatal("parsed Neon entry was not recognised as Deeper analysis")
	}
}

func TestIsDeeperAnalysisModelLocalisedFallbacks(t *testing.T) {
	for _, model := range []geminiModel{
		{ModelInfo: ModelInfo{ID: "gemini-deeper-analysis-web"}},
		{ModelInfo: ModelInfo{ID: "gemini-phan-tich-sau-hon-web"}},
		{ModelInfo: ModelInfo{ID: "gemini-neon-web"}},
		{ModelID: geminiDeeperModelID},
	} {
		if !isDeeperAnalysisModel(model) {
			t.Errorf("model %#v was not recognised as Deeper analysis", model)
		}
	}
	if isDeeperAnalysisModel(geminiModel{ModelInfo: ModelInfo{ID: "gemini-auto-web"}}) {
		t.Fatal("Auto must not be treated as Deeper analysis")
	}
}
