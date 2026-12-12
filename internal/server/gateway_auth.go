package server

import (
	"strings"

	"github.com/lapplandkyouji/gemini2antigravity/internal/commons/configs"

	"github.com/gofiber/fiber/v3"
)

// GatewayAuth optionally protects the Antigravity gateway routes with the same
// API key written into ~/.gemini/config/config.json. An empty key disables the
// check, which is the default for a loopback-only bridge.
func GatewayAuth(cfg *configs.Config) fiber.Handler {
	return func(c fiber.Ctx) error {
		if cfg == nil || strings.TrimSpace(cfg.Gateway.APIKey) == "" {
			return c.Next()
		}
		key := strings.TrimSpace(c.Get("x-goog-api-key"))
		if key == "" {
			key = strings.TrimSpace(c.Get("x-api-key"))
		}
		if key == "" {
			auth := strings.TrimSpace(c.Get(fiber.HeaderAuthorization))
			if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
				key = strings.TrimSpace(auth[7:])
			}
		}
		if key != cfg.Gateway.APIKey {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    401,
					"message": "invalid gateway API key",
					"status":  "UNAUTHENTICATED",
				},
			})
		}
		return c.Next()
	}
}
