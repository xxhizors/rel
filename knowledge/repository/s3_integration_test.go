//go:build integration

// Integration tests against S3-compatible storage (docker compose up -d s3 s3-init).
// Override with REL_S3_ENDPOINT and REL_S3_BUCKET.

package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"

	"rel/pkg/lib"
	"rel/pkg/s3"
)

func newTestFileStore(t *testing.T) (*S3MediaFileStore, lib.CustomContext) {
	t.Helper()
	endpoint := os.Getenv("REL_S3_ENDPOINT")
	if endpoint == "" {
		endpoint = "http://localhost:8333"
	}
	bucket := os.Getenv("REL_S3_BUCKET")
	if bucket == "" {
		bucket = "rel-media"
	}
	client, err := s3.NewS3Service(s3.S3Config{Region: "us-east-1", Bucket: bucket, EndpointURL: endpoint})
	if err != nil {
		t.Fatalf("s3 client: %v", err)
	}
	return NewS3MediaFileStore(client, time.Now), lib.NewCustomContext(context.Background())
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// put uploads body to target and returns the HTTP status.
func put(t *testing.T, target *UploadTarget, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, target.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	for k, v := range target.Headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestMediaFileStore(t *testing.T) {
	store, ctx := newTestFileStore(t)
	key := AssetStorageKey(fmt.Sprintf("test-%d", time.Now().UnixNano()))
	file := []byte("\x89PNG pretend image bytes")
	spec := &UploadSpec{ContentType: "image/png", SizeBytes: int64(len(file)), SHA256Hex: sha256Hex(file)}

	_, cerr := store.Stat(ctx, key)
	requireCode(t, cerr, lib.ErrorCodeNotFound)

	target, cerr := store.CreateUpload(ctx, key, spec, 5*time.Minute)
	requireOK(t, cerr)
	if target.URL == "" || target.ExpiresAt <= time.Now().Unix() {
		t.Fatalf("bad upload target: %+v", target)
	}

	t.Run("a file of a different size is refused", func(t *testing.T) {
		if status := put(t, target, append(file, 'x')); status < 400 {
			t.Fatalf("status = %d, want an error", status)
		}
	})

	t.Run("the declared file uploads and can be found", func(t *testing.T) {
		if status := put(t, target, file); status != http.StatusOK {
			t.Fatalf("status = %d, want 200", status)
		}
		got, cerr := store.Stat(ctx, key)
		requireOK(t, cerr)
		if got.SizeBytes != spec.SizeBytes || got.ContentType != spec.ContentType {
			t.Fatalf("stored file = %+v, want size %d type %s", got, spec.SizeBytes, spec.ContentType)
		}
	})
}

// TestMediaFileStoreChecksum checks that storage rejects a file whose content
// differs from the declared SHA-256 (same size). AWS S3 enforces this; the
// local SeaweedFS does not, so the test only runs with
// REL_S3_VERIFIES_CHECKSUM=true (AWS, or CI against real S3).
func TestMediaFileStoreChecksum(t *testing.T) {
	if os.Getenv("REL_S3_VERIFIES_CHECKSUM") != "true" {
		t.Skip("storage does not verify SHA-256 checksums; set REL_S3_VERIFIES_CHECKSUM=true to run against AWS S3")
	}
	store, ctx := newTestFileStore(t)
	key := AssetStorageKey(fmt.Sprintf("test-sum-%d", time.Now().UnixNano()))
	file := []byte("declared content")
	other := []byte("tampered content")
	target, cerr := store.CreateUpload(ctx, key, &UploadSpec{ContentType: "image/png", SizeBytes: int64(len(file)), SHA256Hex: sha256Hex(file)}, time.Minute)
	requireOK(t, cerr)
	if status := put(t, target, other); status < 400 {
		t.Fatalf("storage accepted content that does not match the declared SHA-256 (status %d)", status)
	}
}
