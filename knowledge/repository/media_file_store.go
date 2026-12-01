package repository

import (
	"errors"
	"fmt"
	"time"

	"rel/pkg/lib"
	"rel/pkg/s3"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_media_file_store.go --package=repository --self_package=rel/knowledge/repository BaseMediaFileStore

// ErrCodeStorageError is returned when object storage fails.
const ErrCodeStorageError lib.ErrorCode = "StorageError"

// UploadSpec is what an upload URL is bound to: storage refuses a file with a
// different content type, size or SHA-256.
type UploadSpec struct {
	ContentType string
	SizeBytes   int64
	SHA256Hex   string
}

// UploadTarget tells the client how to upload: an HTTP PUT of the file to URL,
// sending Headers, before ExpiresAt (Unix seconds).
type UploadTarget struct {
	URL       string
	Headers   map[string]string
	ExpiresAt int64
}

// StoredFile is what storage knows about an uploaded file.
type StoredFile struct {
	SizeBytes   int64
	ContentType string
}

// AssetStorageKey is where a media asset's file is stored.
func AssetStorageKey(assetID string) string {
	return "assets/" + assetID
}

// BaseMediaFileStore holds media asset files in object storage.
type BaseMediaFileStore interface {
	// CreateUpload returns a presigned upload for key, bound to spec and valid
	// for ttl.
	CreateUpload(ctx lib.CustomContext, key string, spec *UploadSpec, ttl time.Duration) (*UploadTarget, lib.CustomError)
	// Stat returns NotFound if no file has been uploaded at key.
	Stat(ctx lib.CustomContext, key string) (*StoredFile, lib.CustomError)
	// DownloadURL returns a presigned URL readers' browsers can fetch key
	// from, valid for ttl.
	DownloadURL(ctx lib.CustomContext, key string, ttl time.Duration) (string, lib.CustomError)
}

type S3MediaFileStore struct {
	s3 s3.BaseS3
	// public signs download URLs: the same storage reached at the address
	// readers' browsers use (e.g. a CDN or tunnel). Defaults to s3.
	public s3.BaseS3
	now    func() time.Time
}

func NewS3MediaFileStore(client s3.BaseS3, now func() time.Time) *S3MediaFileStore {
	return &S3MediaFileStore{s3: client, public: client, now: now}
}

// WithPublicClient returns a copy that signs download URLs with public, a
// client for the same bucket at the address browsers reach.
func (f *S3MediaFileStore) WithPublicClient(public s3.BaseS3) *S3MediaFileStore {
	c := *f
	c.public = public
	return &c
}

func (f *S3MediaFileStore) DownloadURL(ctx lib.CustomContext, key string, ttl time.Duration) (string, lib.CustomError) {
	url, err := f.public.GetPresignedDownloadURL(ctx.Ctx, key, ttl)
	if err != nil {
		return "", lib.NewCustomError(ctx, ErrCodeStorageError, fmt.Errorf("download url for %s: %w", key, err))
	}
	return url, lib.EmptyCustomError()
}

func (f *S3MediaFileStore) CreateUpload(ctx lib.CustomContext, key string, spec *UploadSpec, ttl time.Duration) (*UploadTarget, lib.CustomError) {
	upload, err := f.s3.GetPresignedUploadURLWithChecks(ctx.Ctx, key, &s3.UploadCheck{
		ContentType: spec.ContentType,
		SizeBytes:   spec.SizeBytes,
		SHA256Hex:   spec.SHA256Hex,
	}, ttl)
	if err != nil {
		return nil, lib.NewCustomError(ctx, ErrCodeStorageError, fmt.Errorf("create upload for %s: %w", key, err))
	}
	return &UploadTarget{URL: upload.URL, Headers: upload.Headers, ExpiresAt: f.now().Add(ttl).Unix()}, lib.EmptyCustomError()
}

func (f *S3MediaFileStore) Stat(ctx lib.CustomContext, key string) (*StoredFile, lib.CustomError) {
	info, err := f.s3.HeadFile(ctx.Ctx, key)
	if errors.Is(err, s3.ErrFileNotFound) {
		return nil, lib.NewCustomErrorWithError(ctx, lib.ErrorCodeNotFound, "file "+key+" not found")
	}
	if err != nil {
		return nil, lib.NewCustomError(ctx, ErrCodeStorageError, err)
	}
	return &StoredFile{SizeBytes: info.SizeBytes, ContentType: info.ContentType}, lib.EmptyCustomError()
}
