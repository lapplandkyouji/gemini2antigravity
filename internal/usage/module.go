package usage

import "go.uber.org/fx"

// Module provides the process-wide usage store.
var Module = fx.Options(
	fx.Provide(NewStore),
)
