// Package service holds the knowledge service's use cases. It orchestrates the
// domain, the MongoDB repositories (source of truth), the Neo4j graph
// (published knowledge only) and object storage. Business rules live in the
// domain; this package decides what to load, what to check and what to save.
package service

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"rel/knowledge/repository"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_event_publisher.go --package=service --self_package=rel/knowledge/service BaseEventPublisher

// BaseEventPublisher publishes domain events (the structs in
// knowledge/domain/events.go) to other services. Delivery is at least once:
// consumers must tolerate repeats.
//
// The event parameter is interface{} rather than any because the pegomock
// version in use cannot generate mocks for the any alias.
type BaseEventPublisher interface {
	Publish(ctx lib.CustomContext, event interface{}) lib.CustomError
}

// Deps is everything the knowledge services need. Services take only the
// fields they use.
type Deps struct {
	Cards     repository.BaseCardRepository
	Decks     repository.BaseDeckRepository
	Tracks    repository.BaseTrackRepository
	Relations repository.BaseRelationRepository
	Tags      repository.BaseTagRepository
	Assets    repository.BaseMediaAssetRepository
	Audio     repository.BaseCardAudioRepository
	Files     repository.BaseMediaFileStore
	Graph     repository.BaseGraphRepository
	Tx        repository.BaseTransactionManager
	Events    BaseEventPublisher
	// Now returns the current time; NewID returns a new unique id.
	Now   func() time.Time
	NewID func() string
}

// DefaultClock and DefaultIDs are the production Now and NewID.
func DefaultClock() time.Time { return time.Now() }
func DefaultIDs() string      { return uuid.NewString() }

// ValidationResult is the outcome of an automated readiness check. Errors
// block submission; ClosureGaps are warnings.
type ValidationResult struct {
	Errors      []string
	ClosureGaps []ClosureGap
}

// ClosureGap mirrors domain.ClosureGap so callers need not import the domain
// for this one type.
type ClosureGap struct {
	CardID        string
	MissingCardID string
}

func (r *ValidationResult) OK() bool { return len(r.Errors) == 0 }

// actor returns the calling user's id from the request context.
func actor(ctx lib.CustomContext) (string, lib.CustomError) {
	id, cerr := ctx.GetUserID(ctx)
	if cerr.IsNotEmpty() {
		return "", cerr
	}
	if id == "" {
		return "", lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidUser, "user id is empty")
	}
	return id, lib.EmptyCustomError()
}

func invalid(ctx lib.CustomContext, msg string) lib.CustomError {
	return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeInvalidRequest, msg)
}

func forbidden(ctx lib.CustomContext, msg string) lib.CustomError {
	return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeForbidden, msg)
}

// conflict is used when the request is valid but the current state does not
// allow it (e.g. editing a version that is in review).
func conflict(ctx lib.CustomContext, msg string) lib.CustomError {
	return lib.NewCustomErrorWithError(ctx, lib.ErrorCodeUnprocessableEntity, msg)
}

// notReady turns a failed validation into an InvalidRequest error.
func notReady(ctx lib.CustomContext, what string, result *ValidationResult) lib.CustomError {
	return invalid(ctx, what+" is not ready for review: "+strings.Join(result.Errors, "; "))
}
