package service

import (
	"rel/knowledge/domain"
	"rel/pkg/lib"
)

//go:generate go run github.com/petergtz/pegomock/v4/pegomock generate --output=mock_base_tag_service.go --package=service --self_package=rel/knowledge/service BaseTagService

// BaseTagService manages the fixed, reviewed tag list.
type BaseTagService interface {
	ListTags(ctx lib.CustomContext) ([]*domain.Tag, lib.CustomError)
	// CreateTag adds a tag to the list; AlreadyExists if the slug is taken.
	CreateTag(ctx lib.CustomContext, tag *domain.Tag) (*domain.Tag, lib.CustomError)
}

type TagService struct {
	d *Deps
}

func NewTagService(d *Deps) *TagService {
	return &TagService{d: d}
}

func (s *TagService) ListTags(ctx lib.CustomContext) ([]*domain.Tag, lib.CustomError) {
	return s.d.Tags.List(ctx)
}

func (s *TagService) CreateTag(ctx lib.CustomContext, tag *domain.Tag) (*domain.Tag, lib.CustomError) {
	if _, cerr := actor(ctx); cerr.IsNotEmpty() {
		return nil, cerr
	}
	if tag == nil {
		return nil, invalid(ctx, "tag is required")
	}
	if err := tag.Validate(); err != nil {
		return nil, invalid(ctx, err.Error())
	}
	if cerr := s.d.Tags.Create(ctx, tag); cerr.IsNotEmpty() {
		return nil, cerr
	}
	return tag, lib.EmptyCustomError()
}
