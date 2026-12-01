package s3

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"rel/pkg/log"
)

type S3Service struct {
	client    *s3.Client
	bucket    string
	validator *FileValidator
}

// Ensure S3Service implements BaseS3 interface
var _ BaseS3 = (*S3Service)(nil)

func NewS3Service(cfg S3Config) (*S3Service, error) {
	var awsConfig aws.Config
	var err error

	if cfg.EndpointURL != "" {
		// For LocalStack or custom S3-compatible endpoint
		awsConfig, err = config.LoadDefaultConfig(context.Background(),
			config.WithRegion(cfg.Region),
			config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "test", "")),
		)
	} else {
		// For AWS cloud
		awsConfig, err = config.LoadDefaultConfig(context.Background(),
			config.WithRegion(cfg.Region),
		)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	var client *s3.Client
	if cfg.EndpointURL != "" {
		// For LocalStack or custom S3-compatible endpoint
		client = s3.NewFromConfig(awsConfig, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(cfg.EndpointURL)
			o.UsePathStyle = true // Required for LocalStack
		})
	} else {
		client = s3.NewFromConfig(awsConfig)
	}
	validator := NewFileValidator(cfg.ValidationConfig)

	return &S3Service{
		client:    client,
		bucket:    cfg.Bucket,
		validator: validator,
	}, nil
}

func (s *S3Service) UploadFile(ctx context.Context, fileHeader *multipart.FileHeader, prefix string) (*FileUpload, error) {
	if err := s.validator.ValidateFile(ctx, fileHeader); err != nil {
		return nil, fmt.Errorf("file validation failed: %w", err)
	}

	file, err := fileHeader.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close file", zap.Error(closeErr))
		}
	}()

	fileID := uuid.New().String()
	s3Key := s.GenerateS3Key(prefix, fileID, fileHeader.Filename)

	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil {
		return nil, fmt.Errorf("failed to read file header: %w", err)
	}
	contentType := DetectMimeType(buffer[:n])

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("failed to reset file pointer: %w", err)
	}

	input := &s3.PutObjectInput{
		Bucket:               aws.String(s.bucket),
		Key:                  aws.String(s3Key),
		Body:                 file,
		ContentType:          aws.String(contentType),
		ServerSideEncryption: types.ServerSideEncryptionAes256,
	}

	_, err = s.client.PutObject(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to upload to S3: %w", err)
	}

	now := time.Now()
	fileUpload := &FileUpload{
		ID:           fileID,
		OriginalName: fileHeader.Filename,
		ContentType:  contentType,
		Size:         fileHeader.Size,
		S3Key:        s3Key,
		S3Bucket:     s.bucket,
		Status:       StatusUploaded,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	return fileUpload, nil
}

// UploadBytes uploads raw bytes directly to S3 under the given key and returns the S3 URI.
func (s *S3Service) UploadBytes(ctx context.Context, key string, data []byte, contentType string) (string, error) {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:               aws.String(s.bucket),
		Key:                  aws.String(key),
		Body:                 bytes.NewReader(data),
		ContentType:          aws.String(contentType),
		ServerSideEncryption: types.ServerSideEncryptionAes256,
	})
	if err != nil {
		return "", fmt.Errorf("s3 upload failed: %w", err)
	}
	return fmt.Sprintf("s3://%s/%s", s.bucket, key), nil
}

func (s *S3Service) DownloadFile(ctx context.Context, s3Key string) (io.ReadCloser, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s3Key),
	}

	result, err := s.client.GetObject(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to download from S3: %w", err)
	}

	return result.Body, nil
}

func (s *S3Service) DeleteFile(ctx context.Context, s3Key string) error {
	input := &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s3Key),
	}

	_, err := s.client.DeleteObject(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to delete from S3: %w", err)
	}

	return nil
}

func (s *S3Service) GetPresignedDownloadURL(ctx context.Context, s3Key string, expiration time.Duration) (string, error) {
	presignClient := s3.NewPresignClient(s.client)

	request, err := presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s3Key),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expiration
	})

	if err != nil {
		return "", fmt.Errorf("failed to generate presigned download URL: %w", err)
	}

	return request.URL, nil
}

// ErrFileNotFound is returned by HeadFile when no file exists at the key.
var ErrFileNotFound = errors.New("file not found")

func (s *S3Service) GetPresignedUploadURLWithChecks(ctx context.Context, s3Key string, check *UploadCheck, expiration time.Duration) (*PresignedUpload, error) {
	if check == nil {
		return nil, errors.New("upload check is required")
	}
	sum, err := hex.DecodeString(check.SHA256Hex)
	if err != nil || len(sum) != sha256.Size {
		return nil, fmt.Errorf("invalid sha256 %q", check.SHA256Hex)
	}
	presignClient := s3.NewPresignClient(s.client)
	request, err := presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:            aws.String(s.bucket),
		Key:               aws.String(s3Key),
		ContentType:       aws.String(check.ContentType),
		ContentLength:     aws.Int64(check.SizeBytes),
		ChecksumAlgorithm: types.ChecksumAlgorithmSha256,
		ChecksumSHA256:    aws.String(base64.StdEncoding.EncodeToString(sum)),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expiration
	})
	if err != nil {
		return nil, fmt.Errorf("failed to generate presigned upload URL: %w", err)
	}
	headers := make(map[string]string, len(request.SignedHeader))
	for name, values := range request.SignedHeader {
		// Host and Content-Length are set by the HTTP client itself.
		if strings.EqualFold(name, "Host") || strings.EqualFold(name, "Content-Length") || len(values) == 0 {
			continue
		}
		headers[name] = values[0]
	}
	return &PresignedUpload{URL: request.URL, Headers: headers}, nil
}

func (s *S3Service) HeadFile(ctx context.Context, s3Key string) (*FileInfo, error) {
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket:       aws.String(s.bucket),
		Key:          aws.String(s3Key),
		ChecksumMode: types.ChecksumModeEnabled,
	})
	if err != nil {
		var notFound *types.NotFound
		var apiErr smithy.APIError
		if errors.As(err, &notFound) || (errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NotFound" || apiErr.ErrorCode() == "NoSuchKey")) {
			return nil, ErrFileNotFound
		}
		return nil, fmt.Errorf("failed to head %s: %w", s3Key, err)
	}
	return &FileInfo{
		SizeBytes:      aws.ToInt64(out.ContentLength),
		ContentType:    aws.ToString(out.ContentType),
		ChecksumSHA256: aws.ToString(out.ChecksumSHA256),
	}, nil
}

func (s *S3Service) GetPresignedUploadURL(ctx context.Context, s3Key string, expiration time.Duration) (string, error) {
	presignClient := s3.NewPresignClient(s.client)

	request, err := presignClient.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s3Key),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = expiration
	})
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned upload URL: %w", err)
	}

	return request.URL, nil
}

func (s *S3Service) GetS3URI(s3Key string) string {
	return (&url.URL{
		Scheme: "s3",
		Host:   s.bucket,
		Path:   "/" + strings.TrimPrefix(s3Key, "/"),
	}).String()
}

func (s *S3Service) ParseS3URI(s3URI string) (bucket string, objectKey string, err error) {
	return ParseS3URI(s3URI)
}

func ParseS3URI(s3URI string) (bucket string, objectKey string, err error) {
	parsedURI, err := url.Parse(s3URI)
	if err != nil {
		return "", "", fmt.Errorf("invalid S3 URI: %w", err)
	}
	if parsedURI.Scheme != "s3" || parsedURI.Host == "" {
		return "", "", fmt.Errorf("invalid S3 URI: expected s3://bucket/key")
	}

	objectKey = strings.TrimPrefix(parsedURI.Path, "/")
	if objectKey == "" {
		return "", "", fmt.Errorf("invalid S3 URI: object key is required")
	}

	return parsedURI.Host, objectKey, nil
}

func (s *S3Service) GenerateS3Key(prefix, fileID, originalName string) string {
	timestamp := time.Now().Format("2006/01/02")
	originalName = filepath.Base(strings.ReplaceAll(originalName, "\\", "/"))
	extension := filepath.Ext(originalName)
	nameWithoutExt := strings.TrimSuffix(originalName, extension)
	cleanName := strings.ReplaceAll(strings.ToLower(nameWithoutExt), " ", "_")

	if prefix == "" {
		return fmt.Sprintf("%s/%s_%s%s", timestamp, fileID, cleanName, extension)
	}

	return fmt.Sprintf("%s/%s/%s_%s%s", prefix, timestamp, fileID, cleanName, extension)
}
