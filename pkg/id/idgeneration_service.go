package id

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"sync"

	"github.com/xxhizors/rel/pkg/lib"
	"github.com/xxhizors/rel/pkg/mongo"
)

const (
	alphanumeric = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	numeric      = "0123456789"
	alpha        = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// IdGenerationService provides ID generation capabilities
// Applications should register their own ID types using RegisterIdType
type IdGenerationService struct {
	db             mongo.BaseMongoDB
	idTypePrefixes map[IdType]IdTypePrefix
	mu             sync.RWMutex
}

// NewIdGenerationServiceWithTypes creates a new ID generation service with pre-registered types
// This is useful for initializing the service with application-specific ID types
func NewIdGenerationService(db mongo.BaseMongoDB, types map[IdType]IdTypePrefix) *IdGenerationService {
	svc := &IdGenerationService{
		db:             db,
		idTypePrefixes: make(map[IdType]IdTypePrefix),
	}
	for idType, prefix := range types {
		svc.idTypePrefixes[idType] = prefix
	}
	return svc
}

func (i *IdGenerationService) GenerateAlphaNumericId(ctx lib.CustomContext, size int) (string, lib.CustomError) {
	return i.generateRandomString(ctx, size, alphanumeric)
}

// GenerateAlphaNumbericId is deprecated, use GenerateAlphaNumericId instead
// Deprecated: This function has a typo in the name. Use GenerateAlphaNumericId instead.
func (i *IdGenerationService) GenerateAlphaNumbericId(ctx lib.CustomContext, size int) (string, lib.CustomError) {
	return i.GenerateAlphaNumericId(ctx, size)
}

func (i *IdGenerationService) GenerateNumericId(ctx lib.CustomContext, size int) (string, lib.CustomError) {
	return i.generateRandomString(ctx, size, numeric)
}

func (i *IdGenerationService) GenerateAlphaId(ctx lib.CustomContext, size int) (string, lib.CustomError) {
	return i.generateRandomString(ctx, size, alpha)
}

func (i *IdGenerationService) GenerateUniqueNumericValue(ctx lib.CustomContext, idType IdType) (string, lib.CustomError) {
	i.mu.RLock()
	prefix, exists := i.idTypePrefixes[idType]
	i.mu.RUnlock()

	if !exists {
		return "", lib.NewCustomError(ctx, lib.ErrorCodeIdGenerationError, fmt.Errorf("id type %s not registered; use RegisterIdType to register it first", idType))
	}

	seq, err := i.db.IncrementAndGet(ctx.Ctx, "counters", idType.String())
	if err != nil {
		return "", lib.NewCustomError(ctx, lib.ErrorCodeIdGenerationError, err)
	}

	return fmt.Sprintf("%s%d", prefix, seq), lib.CustomError{}
}

func (i *IdGenerationService) generateRandomString(ctx lib.CustomContext, size int, charset string) (string, lib.CustomError) {
	var builder strings.Builder
	charsetLength := big.NewInt(int64(len(charset)))

	for j := 0; j < size; j++ {
		randomIndex, err := rand.Int(rand.Reader, charsetLength)
		if err != nil {
			return "", lib.NewCustomError(ctx, lib.ErrorCodeIdGenerationError, err)
		}
		builder.WriteByte(charset[randomIndex.Int64()])
	}

	return builder.String(), lib.CustomError{}
}
