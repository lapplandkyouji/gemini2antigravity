package gemini

import (
	"context"

	"github.com/lapplandkyouji/gemini2antigravity/internal/commons/configs"
	"github.com/lapplandkyouji/gemini2antigravity/internal/server"
	"github.com/lapplandkyouji/gemini2antigravity/internal/usage"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/fx"
)

var Module = fx.Options(
	fx.Provide(NewGeminiService),
	fx.Provide(NewGeminiController),
	fx.Invoke(RegisterRoutes),
	fx.Invoke(func(service *GeminiService, store *usage.Store) {
		service.SetUsageRecorder(store)
	}),
)

func RegisterRoutes(lc fx.Lifecycle, app *fiber.App, c *GeminiController, guard server.Guard, cfg *configs.Config) {
	lc.Append(fx.Hook{
		OnStop: func(context.Context) error {
			c.Close()
			return nil
		},
	})

	// Gemini routes (prefixed with /gemini)
	geminiGroup := app.Group("/gemini")
	geminiV1 := geminiGroup.Group("/v1beta", guard...)
	c.Register(geminiV1)

	// Antigravity's genai wire protocol uses the bare Gemini REST paths.
	gatewayGuard := make(server.Guard, 0, len(guard)+1)
	gatewayGuard = append(gatewayGuard, guard...)
	gatewayGuard = append(gatewayGuard, server.GatewayAuth(cfg))
	rootV1 := app.Group("/v1beta", gatewayGuard...)
	c.Register(rootV1)
}
