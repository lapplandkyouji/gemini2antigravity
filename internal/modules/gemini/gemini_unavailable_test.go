package gemini

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"

	"github.com/gofiber/fiber/v3"
)

func geminiStatusFor(t *testing.T, err error) int {
	t.Helper()
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error { return geminiModelError(c, err) })
	resp, testErr := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if testErr != nil {
		t.Fatalf("app.Test: %v", testErr)
	}
	return resp.StatusCode
}

func TestGeminiModelErrorUnavailableModelIs403(t *testing.T) {
	err := &providers.ModelUnavailableError{Model: "Deeper analysis (Neon)"}
	if got := geminiStatusFor(t, err); got != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", got)
	}
}

func TestGeminiModelErrorUnknownModelStays400(t *testing.T) {
	err := &providers.ModelSelectionError{Message: "unsupported Gemini model"}
	if got := geminiStatusFor(t, err); got != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", got)
	}
}
