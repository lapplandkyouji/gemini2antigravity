package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// A streaming canned reply must never reach the client, because the generate
// loop only retries while no real text has been emitted.
func TestGenerateContentStreamRetriesCannedReplyWithoutEmittingIt(t *testing.T) {
	attempts := 0

	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	http.DefaultTransport = generationTestTransport(func(r *http.Request) (*http.Response, error) {
		attempts++
		body := mockTextFrame("Recovered answer") + mockEndFrame()
		if attempts == 1 {
			body = mockTextFrame(defaultErrorReplies[0]) + mockEndFrame()
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})

	client := &Client{
		at:           "test-token",
		cookieHeader: "session=test-cookie",
		cachedModels: generationTestModels(),
		language:     "en",
		log:          zap.NewNop(),
		maxRetries:   3,
		errorReplies: defaultErrorReplies,
	}

	var text string
	response, err := client.GenerateContentStream(context.Background(), "Hello", func(ev StreamEvent) error {
		text += ev.TextDelta
		return nil
	}, WithModel("gemini-flash"))
	if err != nil {
		t.Fatalf("GenerateContentStream: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if text != "Recovered answer" {
		t.Fatalf("streamed text = %q, want only the recovered answer", text)
	}
	if response == nil || response.Text != "Recovered answer" {
		t.Fatalf("response = %#v", response)
	}
}
