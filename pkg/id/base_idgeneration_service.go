package id

import "github.com/xxhizors/rel/pkg/lib"

// IdType represents a type of ID that can be generated
type IdType string

func (i IdType) String() string {
	return string(i)
}

// IdTypePrefix represents the prefix for an ID type
type IdTypePrefix string

func (i IdTypePrefix) String() string {
	return string(i)
}

// BaseIdGenerationService defines the interface for ID generation
type BaseIdGenerationService interface {
	// GenerateAlphaNumericId generates a random alphanumeric string of the given size
	GenerateAlphaNumericId(ctx lib.CustomContext, size int) (string, lib.CustomError)

	// GenerateNumericId generates a random numeric string of the given size
	GenerateNumericId(ctx lib.CustomContext, size int) (string, lib.CustomError)

	// GenerateAlphaId generates a random alphabetic string of the given size
	GenerateAlphaId(ctx lib.CustomContext, size int) (string, lib.CustomError)

	// GenerateUniqueNumericValue generates a unique sequential ID with the configured prefix
	GenerateUniqueNumericValue(ctx lib.CustomContext, idType IdType) (string, lib.CustomError)
}
