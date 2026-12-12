package providers

import (
	"errors"
	"fmt"
	"strings"
)

// geminiDeeperModelID is the routing identity observed for Gemini Web's
// "Deeper analysis" (Neon) picker entry. The account can still list the entry
// while Google refuses every request to it, so this identity is used to turn a
// canned failure into a clear, non-retryable error.
const geminiDeeperModelID = "e6fa609c3fa255c0"

// ModelUnavailableError reports a model that the signed-in account can see in
// the Gemini Web picker but cannot actually use. Retrying it only burns quota
// and hides the real cause from the client.
type ModelUnavailableError struct {
	Model string
}

func (e *ModelUnavailableError) Error() string {
	if strings.TrimSpace(e.Model) == "" {
		return "this Gemini model is not available for this account; choose Auto or Everyday help instead"
	}
	return fmt.Sprintf("%s is not available for this Gemini account; choose Auto or Everyday help instead", e.Model)
}

// IsModelUnavailable reports whether err means the signed-in account cannot use
// the selected model at all. Controllers expose it as HTTP 403.
func IsModelUnavailable(err error) bool {
	var unavailable *ModelUnavailableError
	return errors.As(err, &unavailable)
}

// isDeeperAnalysisModel recognises Gemini Web's Neon/Deeper analysis entry.
// The display name is localised, so prefer the protocol's internal family name
// and keep the public aliases as a fallback.
func isDeeperAnalysisModel(model geminiModel) bool {
	internal := strings.ToLower(strings.TrimSpace(model.InternalName))
	if internal == "neon" || strings.HasPrefix(internal, "neon") {
		return true
	}
	if model.ModelID == geminiDeeperModelID {
		return true
	}
	for _, name := range append([]string{model.ID}, model.Aliases...) {
		lower := strings.ToLower(strings.TrimSpace(name))
		if strings.Contains(lower, "deeper-analysis") || strings.Contains(lower, "phan-tich-sau") || strings.Contains(lower, "neon") {
			return true
		}
	}
	return false
}

// newModelUnavailableError builds the client-facing message. "Neon4p0" is the
// internal build label; clients know the feature as "Neon".
func newModelUnavailableError(model geminiModel) *ModelUnavailableError {
	display := strings.TrimSpace(model.DisplayName)
	if display == "" {
		display = strings.TrimSpace(model.ID)
	}
	family := strings.TrimSpace(model.InternalName)
	if strings.EqualFold(family, "Neon4p0") {
		family = "Neon"
	}
	if family != "" && !strings.EqualFold(display, family) {
		display = fmt.Sprintf("%s (%s)", display, family)
	}
	return &ModelUnavailableError{Model: display}
}
