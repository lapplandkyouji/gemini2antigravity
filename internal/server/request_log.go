package server

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

// DebugRequestLogger records the gateway contract Antigravity actually uses.
// Enable it only while capturing a new client version: AGY_DEBUG_REQUESTS=1.
// AGY_DEBUG_BODY_DIR writes each POST body to a numbered file for schema
// inspection; the log keeps a 4 KB preview either way.
func DebugRequestLogger(log *zap.Logger) fiber.Handler {
	var sequence atomic.Uint64
	return func(c fiber.Ctx) error {
		if os.Getenv("AGY_DEBUG_REQUESTS") != "1" {
			return c.Next()
		}
		body := c.Body()
		preview := string(body)
		if len(preview) > 4000 {
			preview = preview[:4000] + "...[truncated]"
		}
		log.Info("gateway request",
			zap.String("method", c.Method()),
			zap.String("path", c.Path()),
			zap.String("query", string(c.Request().URI().QueryString())),
			zap.String("content_type", c.Get(fiber.HeaderContentType)),
			zap.String("user_agent", c.Get(fiber.HeaderUserAgent)),
			zap.Bool("has_goog_api_key", strings.TrimSpace(c.Get("x-goog-api-key")) != ""),
			zap.Bool("has_authorization", strings.TrimSpace(c.Get(fiber.HeaderAuthorization)) != ""),
			zap.Int("body_bytes", len(body)),
			zap.String("body", preview),
		)
		if dir := strings.TrimSpace(os.Getenv("AGY_DEBUG_BODY_DIR")); dir != "" && len(body) > 0 {
			if err := os.MkdirAll(dir, 0o700); err == nil {
				name := strings.NewReplacer("/", "_", ":", "_", "?", "_").Replace(c.Path())
				file := filepath.Join(dir, name+"-"+uintString(sequence.Add(1))+".json")
				if err := os.WriteFile(file, body, 0o600); err != nil {
					log.Warn("could not write debug body", zap.Error(err), zap.String("file", file))
				}
			}
		}
		return c.Next()
	}
}

func uintString(v uint64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = digits[v%10]
		v /= 10
	}
	return string(buf[i:])
}
