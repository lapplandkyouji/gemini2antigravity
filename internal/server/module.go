package server

import (
	"go.uber.org/fx"
)

var Module = fx.Options(
	fx.Provide(NewApp),
	fx.Provide(NewInferenceGuard),
	fx.Invoke(RegisterFiberLifecycle),
	fx.Invoke(RegisterUsageRoutes),
)
