package main

import (
	"github.com/lapplandkyouji/gemini2antigravity/internal/commons/configs"
	"github.com/lapplandkyouji/gemini2antigravity/internal/modules"
	"github.com/lapplandkyouji/gemini2antigravity/internal/server"
	"github.com/lapplandkyouji/gemini2antigravity/pkg/logger"

	"go.uber.org/fx"
	"go.uber.org/zap"
)

func main() {
	fx.New(
		fx.Provide(
			configs.New,
			func(cfg *configs.Config) (*zap.Logger, error) {
				return logger.New(cfg.LogLevel)
			},
		),
		server.Module,
		modules.Module,
		fx.NopLogger,
	).Run()
}
