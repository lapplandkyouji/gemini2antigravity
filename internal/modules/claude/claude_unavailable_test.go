package claude

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"

	"github.com/gofiber/fiber/v3"
)

func claudeStatusFor(t *testing.T, err error) int {
	t.Helper()
	app := fiber.New()
	app.Get("/", func(c fiber.Ctx) error { return claudeValidationError(c, err) })
	resp, testErr := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if testErr != nil {
		t.Fatalf("app.Test: %v", testErr)
	}
	return resp.StatusCode
}

func TestClaudeValidationUnavailableModelIs403(t *testing.T) {
	err := &providers.ModelUnavailableError{Model: "Deeper analysis (Neon)"}
	if got := claudeStatusFor(t, err); got != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", got)
	}
}

func TestClaudeValidationUnknownModelStays400(t *testing.T) {
	err := &providers.ModelSelectionError{Message: "unsupported Gemini model"}
	if got := claudeStatusFor(t, err); got != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", got)
	}
}
