// Package domain is the Research bounded context: turning sources into
// proposed knowledge (relifying). Research never writes Knowledge's storage;
// accepted proposal items become drafts through Knowledge's public API, and
// people verify them through the normal review flow.
package domain

import (
	"errors"
	"fmt"
	"strings"
)

// SourceKind is what kind of raw input a source is.
type SourceKind string

const (
	SourceText     SourceKind = "text"
	SourceMarkdown SourceKind = "markdown"
	SourceURL      SourceKind = "url"
)

func (k SourceKind) IsValid() bool {
	switch k {
	case SourceText, SourceMarkdown, SourceURL:
		return true
	}
	return false
}

// Source is raw input to relify, with its attribution. Cards cite it.
type Source struct {
	ID    string     `yaml:"id" json:"id" bson:"id"`
	Kind  SourceKind `yaml:"kind" json:"kind" bson:"kind"`
	Title string     `yaml:"title" json:"title" bson:"title"`
	// URI locates the source: a URL, or a path for repository content.
	URI         string `yaml:"uri,omitempty" json:"uri,omitempty" bson:"uri,omitempty"`
	Attribution string `yaml:"attribution,omitempty" json:"attribution,omitempty" bson:"attribution,omitempty"`
	Licence     string `yaml:"licence,omitempty" json:"licence,omitempty" bson:"licence,omitempty"`
}

func (s *Source) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return errors.New("source: id is required")
	}
	if !s.Kind.IsValid() {
		return fmt.Errorf("source %s: unknown kind %q", s.ID, s.Kind)
	}
	if strings.TrimSpace(s.Title) == "" {
		return fmt.Errorf("source %s: title is required", s.ID)
	}
	if s.Kind == SourceURL && !isHTTP(s.URI) {
		return fmt.Errorf("source %s: a url source needs an http(s) uri", s.ID)
	}
	return nil
}

func isHTTP(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}
