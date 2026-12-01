package s3

import (
	"context"
	"io"
	"mime/multipart"
	"time"
)

// BaseS3 defines the interface for S3 operations.
type BaseS3 interface {
	UploadFile(ctx context.Context, fileHeader *multipart.FileHeader, prefix string) (*FileUpload, error)
	UploadBytes(ctx context.Context, key string, data []byte, contentType string) (string, error)
	DownloadFile(ctx context.Context, s3Key string) (io.ReadCloser, error)
	DeleteFile(ctx context.Context, s3Key string) error
	GetPresignedDownloadURL(ctx context.Context, s3Key string, expiration time.Duration) (string, error)
	GetPresignedUploadURL(ctx context.Context, s3Key string, expiration time.Duration) (string, error)
	// GetPresignedUploadURLWithChecks presigns a PUT that only succeeds for a
	// file with exactly this content type, size and SHA-256.
	GetPresignedUploadURLWithChecks(ctx context.Context, s3Key string, check *UploadCheck, expiration time.Duration) (*PresignedUpload, error)
	// HeadFile returns a stored file's metadata without downloading it, or
	// ErrFileNotFound.
	HeadFile(ctx context.Context, s3Key string) (*FileInfo, error)
	GetS3URI(s3Key string) string
	GenerateS3Key(prefix, fileID, originalName string) string
	ParseS3URI(s3URI string) (bucket string, objectKey string, err error)
}

// S3Config holds configuration for S3 connection.
type S3Config struct {
	Region           string
	Bucket           string
	EndpointURL      string // For LocalStack
	ValidationConfig FileValidationConfig
}
