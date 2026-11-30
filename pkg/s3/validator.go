package s3

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"path/filepath"
	"strings"

	"github.com/xxhizors/rel/pkg/log"
	"go.uber.org/zap"
)

var (
	ErrFileTooLarge     = errors.New("file size exceeds maximum allowed")
	ErrInvalidMimeType  = errors.New("file type not allowed")
	ErrInvalidExtension = errors.New("file extension not allowed")
	ErrEmptyFile        = errors.New("file is empty")
	ErrMimeTypeMismatch = errors.New("file extension doesn't match content type")
)

type FileValidator struct {
	config FileValidationConfig
}

func NewFileValidator(config FileValidationConfig) *FileValidator {
	return &FileValidator{config: config}
}

func (v *FileValidator) ValidateFile(ctx context.Context, fileHeader *multipart.FileHeader) error {
	if fileHeader.Size == 0 {
		return ErrEmptyFile
	}

	if fileHeader.Size > v.config.MaxFileSize {
		return fmt.Errorf("%w: file size %d exceeds limit %d", ErrFileTooLarge, fileHeader.Size, v.config.MaxFileSize)
	}

	file, err := fileHeader.Open()
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			log.ErrorWithContext(ctx, "failed to close file", zap.Error(closeErr))
		}
	}()

	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil {
		return fmt.Errorf("failed to read file header: %w", err)
	}

	detectedMimeType := DetectMimeType(buffer[:n])
	if !v.isMimeTypeAllowed(detectedMimeType) {
		return fmt.Errorf("%w: detected type %s", ErrInvalidMimeType, detectedMimeType)
	}

	extension := strings.ToLower(filepath.Ext(fileHeader.Filename))
	if !v.isExtensionAllowed(extension) {
		return fmt.Errorf("%w: %s", ErrInvalidExtension, extension)
	}

	if !v.isMimeTypeExtensionMatch(detectedMimeType, extension) {
		return fmt.Errorf("%w: type %s doesn't match extension %s", ErrMimeTypeMismatch, detectedMimeType, extension)
	}

	return nil
}

func (v *FileValidator) isMimeTypeAllowed(mimeType string) bool {
	for _, allowed := range v.config.AllowedMimeTypes {
		if allowed == mimeType {
			return true
		}
	}
	return false
}

func (v *FileValidator) isExtensionAllowed(ext string) bool {
	for _, allowed := range v.config.AllowedExtensions {
		if allowed == ext {
			return true
		}
	}
	return false
}

func (v *FileValidator) isMimeTypeExtensionMatch(mimeType, extension string) bool {
	mimeExtMap := map[string][]string{
		"image/jpeg":      {".jpg", ".jpeg"},
		"image/png":       {".png"},
		"image/gif":       {".gif"},
		"application/pdf": {".pdf"},
		"text/csv":        {".csv"},
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": {".xlsx"},
		"application/vnd.ms-excel": {".xls"},
	}

	allowedExts, exists := mimeExtMap[mimeType]
	if !exists {
		return false
	}

	for _, ext := range allowedExts {
		if ext == extension {
			return true
		}
	}
	return false
}

func DetectMimeType(data []byte) string {
	if len(data) >= 4 {
		// PDF
		if string(data[:4]) == "%PDF" {
			return "application/pdf"
		}
	}

	if len(data) >= 3 {
		// JPEG
		if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
			return "image/jpeg"
		}
	}

	if len(data) >= 8 {
		// PNG
		if data[0] == 0x89 && string(data[1:4]) == "PNG" {
			return "image/png"
		}

		// GIF
		if string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a" {
			return "image/gif"
		}
	}

	// Excel files (basic detection)
	if len(data) >= 8 {
		// XLSX (ZIP-based)
		if data[0] == 0x50 && data[1] == 0x4B {
			return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		}

		// XLS
		if data[0] == 0xD0 && data[1] == 0xCF {
			return "application/vnd.ms-excel"
		}
	}

	// CSV (simple text check)
	if isTextFile(data) {
		return "text/csv"
	}

	return "application/octet-stream"
}

func isTextFile(data []byte) bool {
	for _, b := range data {
		if b > 127 || (b < 32 && b != 9 && b != 10 && b != 13) {
			return false
		}
	}
	return true
}
