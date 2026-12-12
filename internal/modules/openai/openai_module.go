package openai

import (
	"github.com/lapplandkyouji/gemini2antigravity/internal/commons/configs"
	"github.com/lapplandkyouji/gemini2antigravity/internal/server"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/fx"
)

var Module = fx.Options(
	fx.Provide(NewOpenAIService),
	fx.Provide(NewOpenAIController),
	fx.Invoke(RegisterRoutes),
)

func RegisterRoutes(app *fiber.App, c *OpenAIController, guard server.Guard, cfg *configs.Config) {
	// OpenAI routes (prefixed with /openai)
	openaiGroup := app.Group("/openai")
	openaiV1 := openaiGroup.Group("/v1", guard...)
	c.Register(openaiV1)

	// Antigravity's optional openai wire protocol uses the bare paths.
	gatewayGuard := make(server.Guard, 0, len(guard)+1)
	gatewayGuard = append(gatewayGuard, guard...)
	gatewayGuard = append(gatewayGuard, server.GatewayAuth(cfg))
	rootV1 := app.Group("/v1", gatewayGuard...)
	c.Register(rootV1)
}
