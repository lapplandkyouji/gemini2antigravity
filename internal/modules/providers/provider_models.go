package providers

// ModelInfo contains basic information about an AI model
type ModelInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	Created     int64  `json:"created"`
	OwnedBy     string `json:"owned_by"`
	Provider    string `json:"provider"` // "gemini", "claude", etc.
	// ThinkingLevels lists the reasoning levels the signed-in account can pick
	// for this model. A nil value means the catalog did not report them; an
	// empty slice means the model has no selectable thinking level.
	ThinkingLevels []string `json:"thinking_levels,omitempty"`
}
