package lib

import (
	"errors"
	"fmt"

	"github.com/xxhizors/rel/pkg/log"
	"go.uber.org/zap"
)

type ErrorCode string

func (e ErrorCode) String() string {
	return string(e)
}

const (
	ErrorCodeInvalidRequest      ErrorCode = "InvalidRequest"
	ErrorCodeInvalidUser         ErrorCode = "InvalidUser"
	ErrorCodeUnauthorized        ErrorCode = "Unauthorized"
	ErrorCodeForbidden           ErrorCode = "Forbidden"
	ErrorCodeInternalServerError ErrorCode = "InternalServerError"
	ErrorCodeBadRequest          ErrorCode = "BadRequest"
	ErrorCodeUnprocessableEntity ErrorCode = "UnprocessableEntity"
	ErrorCodeTooManyRequests     ErrorCode = "TooManyRequests"
	ErrorCodeServiceUnavailable  ErrorCode = "ServiceUnavailable"
	ErrorCodeSearchError         ErrorCode = "SearchError"
	ErrorCodeLockError           ErrorCode = "LockError"
	ErrorCodeRedisLockError      ErrorCode = "RedisLockError"
	ErrorCodeIdGenerationError   ErrorCode = "IdGenerationError"
	ErrorCodeMarshalError        ErrorCode = "MarshalError"
	ErrorCodeUnmarshalError      ErrorCode = "UnmarshalError"
	ErrorCodeNotFound            ErrorCode = "NotFound"
)

type CustomError struct {
	Code  ErrorCode `json:"code"`
	Error error     `json:"message"`
}

func NewCustomError(ctx CustomContext, code ErrorCode, err error, fields ...zap.Field) CustomError {
	errorMsg := fmt.Sprintf("%s: %s", code, err.Error())
	log.ErrorWithContextSkip(ctx.Ctx, errorMsg, 1, fields...)
	return CustomError{Code: code, Error: err}
}

// creates a CustomError with context information (trace ID, user ID)
func NewCustomErrorWithError(ctx CustomContext, code ErrorCode, err string, fields ...zap.Field) CustomError {
	errorMsg := fmt.Sprintf("%s: %s", code, err)
	log.ErrorWithContextSkip(ctx.Ctx, errorMsg, 1, fields...)
	return CustomError{Code: code, Error: errors.New(err)}
}

func EmptyCustomError() CustomError {
	return CustomError{}
}

func (e CustomError) IsEmpty() bool {
	return e.Error == nil
}

func (e CustomError) IsNotEmpty() bool {
	return e.Error != nil
}
