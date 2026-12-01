package main

import (
	"fmt"

	"go.uber.org/zap"

	"rel/pkg/lib"
	"rel/pkg/log"
)

// LogEventPublisher logs domain events. It stands in for the in-process event
// bus until a consuming service (Review, Learning) exists.
type LogEventPublisher struct{}

func (LogEventPublisher) Publish(ctx lib.CustomContext, event interface{}) lib.CustomError {
	log.InfoWithContext(ctx.Ctx, "domain event", zap.String("type", fmt.Sprintf("%T", event)), zap.Any("event", event))
	return lib.EmptyCustomError()
}
