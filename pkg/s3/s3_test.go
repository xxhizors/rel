package s3

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestS3Service(bucket string) *S3Service {
	client := s3.New(s3.Options{
		Region:      "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "secret", ""),
	})
	return &S3Service{
		client: client,
		bucket: bucket,
	}
}

func TestGetPresignedUploadURL(t *testing.T) {
	svc := newTestS3Service("test-bucket")

	rawURL, err := svc.GetPresignedUploadURL(context.Background(), "uploads/2026/07/29/file.txt", 15*time.Minute)
	require.NoError(t, err)
	require.NotEmpty(t, rawURL)

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	assert.Contains(t, parsed.Host, "test-bucket")
	assert.Contains(t, parsed.Path, "uploads/2026/07/29/file.txt")

	q := parsed.Query()
	assert.Equal(t, "900", q.Get("X-Amz-Expires"))
	assert.NotEmpty(t, q.Get("X-Amz-Signature"))
	assert.NotEmpty(t, q.Get("X-Amz-Credential"))
}

func TestGetPresignedDownloadURL(t *testing.T) {
	svc := newTestS3Service("test-bucket")

	rawURL, err := svc.GetPresignedDownloadURL(context.Background(), "support-jobs/job-id/users.csv", 15*time.Minute)
	require.NoError(t, err)
	require.NotEmpty(t, rawURL)

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	assert.Contains(t, parsed.Host, "test-bucket")
	assert.Contains(t, parsed.Path, "support-jobs/job-id/users.csv")

	q := parsed.Query()
	assert.Equal(t, "900", q.Get("X-Amz-Expires"))
	assert.NotEmpty(t, q.Get("X-Amz-Signature"))
	assert.NotEmpty(t, q.Get("X-Amz-Credential"))
}

func TestGetPresignedUploadURL_DiffersFromDownloadURL(t *testing.T) {
	svc := newTestS3Service("test-bucket")
	ctx := context.Background()
	key := "uploads/file.txt"

	uploadURL, err := svc.GetPresignedUploadURL(ctx, key, 5*time.Minute)
	require.NoError(t, err)

	downloadURL, err := svc.GetPresignedDownloadURL(ctx, key, 5*time.Minute)
	require.NoError(t, err)

	// PUT vs GET presigning must produce different signatures since the
	// HTTP method is part of the signed canonical request.
	uploadSig := mustParseQuery(t, uploadURL).Get("X-Amz-Signature")
	downloadSig := mustParseQuery(t, downloadURL).Get("X-Amz-Signature")
	assert.NotEqual(t, uploadSig, downloadSig)
}

func TestGenerateS3Key(t *testing.T) {
	service := &S3Service{}

	key := service.GenerateS3Key("support-jobs/promo-coins", "job-id", `..\Users List.csv`)

	require.True(t, strings.HasPrefix(key, "support-jobs/promo-coins/"))
	require.True(t, strings.HasSuffix(key, "/job-id_users_list.csv"))
}

func TestS3URI(t *testing.T) {
	service := &S3Service{bucket: "job-uploads"}

	s3URI := service.GetS3URI("support-jobs/promo_coins/users.csv")
	bucket, objectKey, err := ParseS3URI(s3URI)

	require.NoError(t, err)
	require.Equal(t, "s3://job-uploads/support-jobs/promo_coins/users.csv", s3URI)
	require.Equal(t, "job-uploads", bucket)
	require.Equal(t, "support-jobs/promo_coins/users.csv", objectKey)
}

func TestParseS3URIRejectsInvalidURI(t *testing.T) {
	_, _, err := ParseS3URI("https://job-uploads.s3.amazonaws.com/users.csv")

	require.Error(t, err)
}

func mustParseQuery(t *testing.T, rawURL string) url.Values {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)
	return parsed.Query()
}
