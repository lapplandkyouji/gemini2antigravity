package modules

import (
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/admin"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/claude"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/gemini"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/openai"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules/providers"
	"github.com/lapplandkyouji/gemini2antigravity/internal/usage"
	"go.uber.org/fx"
)

var Module = fx.Options(
	gemini.Module,
	claude.Module,
	openai.Module,
	providers.Module,
	admin.Module,
	usage.Module,
)
