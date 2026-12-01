package service

import (
	"time"

	"rel/knowledge/domain"
	"rel/knowledge/repository"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_asset_service.go --package=service --self_package=rel/knowledge/service BaseAssetService

// UploadTTL is how long an asset upload URL stays valid.
const UploadTTL = 15 * time.Minute

// CreateAssetUploadRequest describes the file about to be uploaded.
type CreateAssetUploadRequest struct {
	Type      domain.MediaType
	MimeType  string
	SizeBytes int64
	SHA256Hex string
}

// AssetUpload is a recorded asset plus where to upload its file.
type AssetUpload struct {
	Asset  *domain.MediaAsset
	Upload *repository.UploadTarget
}

// BaseAssetService records media assets and hands out upload URLs.
type BaseAssetService interface {
	// CreateAssetUpload records a new asset and returns a URL to upload its
	// file. The asset can be referenced from cards right away; its file is
	// checked when a card using it is validated or submitted.
	CreateAssetUpload(ctx lib.CustomContext, req *CreateAssetUploadRequest) (*AssetUpload, lib.CustomError)
	// GetMediaURLs returns a short-lived download URL for each asset id that
	// exists, by id; unknown ids are left out.
	GetMediaURLs(ctx lib.CustomContext, assetIDs []string) (*MediaURLs, lib.CustomError)
}

// MediaURLTTL is how long a download URL works. Published files never change,
// so a reader's browser may cache what it fetched.
const MediaURLTTL = time.Hour

// MediaURLs are download URLs by asset id, all valid until ExpiresAt (unix).
type MediaURLs struct {
	URLs      map[string]string
	ExpiresAt int64
}

type AssetService struct {
	d *Deps
}

func NewAssetService(d *Deps) *AssetService {
	return &AssetService{d: d}
}

func (s *AssetService) CreateAssetUpload(ctx lib.CustomContext, req *CreateAssetUploadRequest) (*AssetUpload, lib.CustomError) {
	actorID, cerr := actor(ctx)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if req == nil {
		return nil, invalid(ctx, "request is required")
	}
	id := s.d.NewID()
	asset := &domain.MediaAsset{
		ID:         id,
		Type:       req.Type,
		StorageKey: repository.AssetStorageKey(id),
		MimeType:   req.MimeType,
		SizeBytes:  req.SizeBytes,
		SHA256:     req.SHA256Hex,
		UploadedBy: actorID,
		CreatedAt:  s.d.Now().Unix(),
	}
	if err := asset.Validate(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	// Presigning is local (no call to storage), so do it before recording the
	// asset: a failure leaves nothing behind.
	target, cerr := s.d.Files.CreateUpload(ctx, asset.StorageKey, &repository.UploadSpec{
		ContentType: asset.MimeType,
		SizeBytes:   asset.SizeBytes,
		SHA256Hex:   asset.SHA256,
	}, UploadTTL)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	if cerr := s.d.Assets.Create(ctx, asset); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return &AssetUpload{Asset: asset, Upload: target}, lib.EmptyCustomError()
}

// GetMediaURLs signs a download URL per existing asset. Asset ids are random
// and only reach readers through published content, so no further check is
// made here; files are immutable, so a URL never shows changed content.
func (s *AssetService) GetMediaURLs(ctx lib.CustomContext, assetIDs []string) (*MediaURLs, lib.CustomError) {
	out := &MediaURLs{URLs: map[string]string{}, ExpiresAt: s.d.Now().Add(MediaURLTTL).Unix()}
	if len(assetIDs) == 0 {
		return out, lib.EmptyCustomError()
	}
	assets, cerr := s.d.Assets.GetMany(ctx, assetIDs)
	if cerr.IsNotEmpty() {
		return nil, cerr
	}
	for id, a := range assets {
		url, cerr := s.d.Files.DownloadURL(ctx, a.StorageKey, MediaURLTTL)
		if cerr.IsNotEmpty() {
			return nil, cerr
		}
		out.URLs[id] = url
	}
	return out, lib.EmptyCustomError()
}
