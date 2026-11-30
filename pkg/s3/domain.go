package s3

import (
	"mime/multipart"
	"time"
)

type FileUpload struct {
	ID           string                 `json:"id" bson:"_id"`
	OriginalName string                 `json:"originalName" bson:"originalName"`
	ContentType  string                 `json:"contentType" bson:"contentType"`
	Size         int64                  `json:"size" bson:"size"`
	S3Key        string                 `json:"s3Key" bson:"s3Key"`
	S3Bucket     string                 `json:"s3Bucket" bson:"s3Bucket"`
	Status       FileStatus             `json:"status" bson:"status"`
	ProcessedAt  *time.Time             `json:"processedAt,omitempty" bson:"processedAt,omitempty"`
	CreatedAt    time.Time              `json:"createdAt" bson:"createdAt"`
	UpdatedAt    time.Time              `json:"updatedAt" bson:"updatedAt"`
	Metadata     map[string]interface{} `json:"metadata,omitempty" bson:"metadata,omitempty"`
}

type FileStatus string

const (
	StatusUploading  FileStatus = "uploading"
	StatusUploaded   FileStatus = "uploaded"
	StatusProcessing FileStatus = "processing"
	StatusProcessed  FileStatus = "processed"
	StatusFailed     FileStatus = "failed"
)

type FileUploadRequest struct {
	File     *multipart.FileHeader `form:"file" binding:"required"`
	Metadata map[string]string     `form:"metadata"`
}

type FileUploadResponse struct {
	ID       string `json:"id"`
	S3Key    string `json:"s3Key"`
	S3Bucket string `json:"s3Bucket"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

type FileValidationConfig struct {
	MaxFileSize       int64
	AllowedMimeTypes  []string
	AllowedExtensions []string
}

var DefaultValidationConfig = FileValidationConfig{
	MaxFileSize: 10 * 1024 * 1024, // 10MB
	AllowedMimeTypes: []string{
		"image/jpeg",
		"image/png",
		"image/gif",
		"application/pdf",
		"text/csv",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", // xlsx
		"application/vnd.ms-excel", // xls
	},
	AllowedExtensions: []string{
		".jpg", ".jpeg", ".png", ".gif",
		".pdf", ".csv", ".xlsx", ".xls",
	},
}
