package domain

import (
	"errors"
	"fmt"
	"strings"
)

// MediaAsset is a heavy media file (image, audio, video, interactive) stored
// once and referenced by media items. An asset never changes: replacing a file
// means creating a new asset, which is what makes reuse across card versions
// safe. Where the file lives is a storage detail behind StorageKey.
type MediaAsset struct {
	ID         string    `json:"id" bson:"id"`
	Type       MediaType `json:"type" bson:"type"`
	StorageKey string    `json:"storageKey" bson:"storageKey"`
	MimeType   string    `json:"mimeType" bson:"mimeType"`
	SizeBytes  int64     `json:"sizeBytes" bson:"sizeBytes"`
	SHA256     string    `json:"sha256" bson:"sha256"`
	UploadedBy string    `json:"uploadedBy" bson:"uploadedBy"`
	CreatedAt  int64     `json:"createdAt" bson:"createdAt"`
}

func (a *MediaAsset) Validate() error {
	if a.ID == "" {
		return errors.New("media asset: id is required")
	}
	if !a.Type.IsValid() || a.Type == MediaText {
		return fmt.Errorf("media asset %s: type must be image, video, audio or interactive, got %q", a.ID, a.Type)
	}
	if a.StorageKey == "" {
		return fmt.Errorf("media asset %s: storage key is required", a.ID)
	}
	if strings.TrimSpace(a.MimeType) == "" {
		return fmt.Errorf("media asset %s: mime type is required", a.ID)
	}
	if a.SizeBytes <= 0 {
		return fmt.Errorf("media asset %s: size must be > 0", a.ID)
	}
	if !isSHA256Hex(a.SHA256) {
		return fmt.Errorf("media asset %s: sha256 must be 64 lowercase hex characters", a.ID)
	}
	if a.UploadedBy == "" {
		return fmt.Errorf("media asset %s: uploader is required", a.ID)
	}
	return nil
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
