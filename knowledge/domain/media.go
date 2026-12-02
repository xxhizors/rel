package domain

import (
	"errors"
	"fmt"
	"strings"
)

// MediaType is the kind of content a media item holds. Each type has its own
// template (TextContent, ImageContent, …). The list is closed: adding a type
// means adding its template, a pointer on MediaItem, and its proto case.
type MediaType string

const (
	MediaText        MediaType = "text"
	MediaImage       MediaType = "image"
	MediaVideo       MediaType = "video"
	MediaAudio       MediaType = "audio"
	MediaInteractive MediaType = "interactive"
	MediaDiagram     MediaType = "diagram"
)

func (t MediaType) IsValid() bool {
	switch t {
	case MediaText, MediaImage, MediaVideo, MediaAudio, MediaInteractive, MediaDiagram:
		return true
	default:
		return false
	}
}

// HasAsset reports whether content of this type lives in a stored file.
func (t MediaType) HasAsset() bool {
	switch t {
	case MediaImage, MediaVideo, MediaAudio, MediaInteractive:
		return true
	default:
		return false
	}
}

// MediaItem is one piece of content inside a card: a tagged union. ID and Type
// are common to every item; exactly one template is set, and it is the one
// Type names.
type MediaItem struct {
	// ID is stable within the card, so citations, edits and diffs can point
	// at one item.
	ID   string    `json:"id" bson:"id"`
	Type MediaType `json:"type" bson:"type"`

	Text        *TextContent        `json:"text,omitempty" bson:"text,omitempty"`
	Image       *ImageContent       `json:"image,omitempty" bson:"image,omitempty"`
	Video       *VideoContent       `json:"video,omitempty" bson:"video,omitempty"`
	Audio       *AudioContent       `json:"audio,omitempty" bson:"audio,omitempty"`
	Interactive *InteractiveContent `json:"interactive,omitempty" bson:"interactive,omitempty"`
	Diagram     *DiagramContent     `json:"diagram,omitempty" bson:"diagram,omitempty"`
}

// mediaTemplate is what every template provides.
type mediaTemplate interface {
	// validateDraft checks what must hold even while drafting (e.g. text is
	// allowed Markdown). Content may still be incomplete.
	validateDraft() error
	// validate checks the template is complete and ready for review.
	validate() error
	// plainText is the template's content as plain text: for search,
	// text-to-speech, AI drafting and accessibility.
	plainText() string
	// assets lists the stored files the template references, with the type
	// each must be.
	assets() []AssetUse
	// hashInput is the template's content for the content hash, with every
	// asset replaced by its SHA-256 (looked up in assetSHA).
	hashInput(assetSHA map[string]string) (any, error)
	// estimatedSeconds is how long a reader is expected to spend on it (see
	// time.go).
	estimatedSeconds() int
}

// AssetUse is one stored file a media item references, and the type of asset
// it must be.
type AssetUse struct {
	AssetID string
	Type    MediaType
}

// template returns the item's template, or an error unless exactly one is set
// and it matches Type.
func (m *MediaItem) template() (mediaTemplate, error) {
	set := map[MediaType]mediaTemplate{}
	if m.Text != nil {
		set[MediaText] = m.Text
	}
	if m.Image != nil {
		set[MediaImage] = m.Image
	}
	if m.Video != nil {
		set[MediaVideo] = m.Video
	}
	if m.Audio != nil {
		set[MediaAudio] = m.Audio
	}
	if m.Interactive != nil {
		set[MediaInteractive] = m.Interactive
	}
	if m.Diagram != nil {
		set[MediaDiagram] = m.Diagram
	}
	if len(set) != 1 {
		return nil, fmt.Errorf("media item %s: exactly one content template must be set, found %d", m.ID, len(set))
	}
	t, ok := set[m.Type]
	if !ok {
		return nil, fmt.Errorf("media item %s: type is %q but its content is a different type", m.ID, m.Type)
	}
	return t, nil
}

// ValidateDraft checks the item's structure (id, known type, exactly one
// matching template) and what its template requires even in a draft.
func (m *MediaItem) ValidateDraft() error {
	if strings.TrimSpace(m.ID) == "" {
		return errors.New("media item: id is required")
	}
	if !m.Type.IsValid() {
		return fmt.Errorf("media item %s: unknown type %q", m.ID, m.Type)
	}
	t, err := m.template()
	if err != nil {
		return err
	}
	if err := t.validateDraft(); err != nil {
		return fmt.Errorf("%s item %s: %w", m.Type, m.ID, err)
	}
	return nil
}

// Validate checks the item is complete and ready for review.
func (m *MediaItem) Validate() error {
	if err := m.ValidateDraft(); err != nil {
		return err
	}
	t, _ := m.template()
	if err := t.validate(); err != nil {
		return fmt.Errorf("%s item %s: %w", m.Type, m.ID, err)
	}
	return nil
}

// PlainText is the item's content as plain text (empty if malformed).
func (m *MediaItem) PlainText() string {
	t, err := m.template()
	if err != nil {
		return ""
	}
	return t.plainText()
}

// Assets lists the stored files the item references (none if malformed).
func (m *MediaItem) Assets() []AssetUse {
	t, err := m.template()
	if err != nil {
		return nil
	}
	return t.assets()
}

func (m *MediaItem) hashInput(assetSHA map[string]string) (any, error) {
	t, err := m.template()
	if err != nil {
		return nil, err
	}
	content, err := t.hashInput(assetSHA)
	if err != nil {
		return nil, fmt.Errorf("media item %s: %w", m.ID, err)
	}
	return struct {
		Type    MediaType `json:"type"`
		Content any       `json:"content"`
	}{m.Type, content}, nil
}

// ---------------------------------------------------------------------------
// Templates
// ---------------------------------------------------------------------------

func required(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", field)
	}
	return nil
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func nonNegative(field string, v int) error {
	if v < 0 {
		return fmt.Errorf("%s cannot be negative", field)
	}
	return nil
}

func sha(assetSHA map[string]string, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	s, ok := assetSHA[id]
	if !ok || s == "" {
		return "", fmt.Errorf("no sha256 for asset %q", id)
	}
	return s, nil
}

func joinText(parts ...string) string {
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	return strings.Join(out, "\n")
}

// TextContent is text written in restricted Markdown (see ValidateMarkdown).
type TextContent struct {
	Markdown string `json:"markdown" bson:"markdown"`
}

func (c *TextContent) validateDraft() error { return ValidateMarkdown(c.Markdown) }
func (c *TextContent) validate() error      { return required("markdown", c.Markdown) }
func (c *TextContent) plainText() string    { return MarkdownPlainText(c.Markdown) }
func (c *TextContent) assets() []AssetUse   { return nil }
func (c *TextContent) estimatedSeconds() int {
	return wordSeconds(c.plainText(), ReadingWordsPerMinute)
}
func (c *TextContent) hashInput(map[string]string) (any, error) {
	return struct {
		Markdown string `json:"markdown"`
	}{c.Markdown}, nil
}

// ImageContent is a stored image. Alt is its text equivalent.
type ImageContent struct {
	AssetID string `json:"assetId" bson:"assetId"`
	Alt     string `json:"alt" bson:"alt"`
	Caption string `json:"caption,omitempty" bson:"caption,omitempty"`
	// Credit names who made the file and its licence (e.g. "Wikimedia
	// Commons, public domain"), shown to readers with the caption. Optional:
	// a creator's own work needs none.
	Credit string `json:"credit,omitempty" bson:"credit,omitempty"`
}

func (c *ImageContent) validateDraft() error { return nil }
func (c *ImageContent) validate() error {
	return firstErr(required("asset id", c.AssetID), required("alt text", c.Alt))
}
func (c *ImageContent) plainText() string { return joinText(c.Alt, c.Caption) }

// Alt text is for screen readers, so only the caption adds reading time.
func (c *ImageContent) estimatedSeconds() int {
	return ImageLookSeconds + wordSeconds(c.Caption, ReadingWordsPerMinute)
}
func (c *ImageContent) assets() []AssetUse {
	return assetUses(AssetUse{c.AssetID, MediaImage})
}
func (c *ImageContent) hashInput(assetSHA map[string]string) (any, error) {
	s, err := sha(assetSHA, c.AssetID)
	if err != nil {
		return nil, err
	}
	return struct {
		AssetSHA256 string `json:"assetSha256"`
		Alt         string `json:"alt"`
		Caption     string `json:"caption,omitempty"`
		Credit      string `json:"credit,omitempty"`
	}{s, c.Alt, c.Caption, c.Credit}, nil
}

// VideoContent is a stored video. Transcript is its text equivalent.
type VideoContent struct {
	AssetID         string `json:"assetId" bson:"assetId"`
	Transcript      string `json:"transcript" bson:"transcript"`
	Caption         string `json:"caption,omitempty" bson:"caption,omitempty"`
	PosterAssetID   string `json:"posterAssetId,omitempty" bson:"posterAssetId,omitempty"`
	DurationSeconds int    `json:"durationSeconds,omitempty" bson:"durationSeconds,omitempty"`
	// Credit names who made the file and its licence (e.g. "Wikimedia
	// Commons, public domain"), shown to readers with the caption. Optional:
	// a creator's own work needs none.
	Credit string `json:"credit,omitempty" bson:"credit,omitempty"`
}

func (c *VideoContent) validateDraft() error { return nonNegative("duration", c.DurationSeconds) }
func (c *VideoContent) validate() error {
	return firstErr(required("asset id", c.AssetID), required("transcript", c.Transcript))
}
func (c *VideoContent) plainText() string { return joinText(c.Caption, c.Transcript) }
func (c *VideoContent) estimatedSeconds() int {
	return playingSeconds(c.DurationSeconds, c.Transcript) + wordSeconds(c.Caption, ReadingWordsPerMinute)
}
func (c *VideoContent) assets() []AssetUse {
	return assetUses(AssetUse{c.AssetID, MediaVideo}, AssetUse{c.PosterAssetID, MediaImage})
}
func (c *VideoContent) hashInput(assetSHA map[string]string) (any, error) {
	video, err := sha(assetSHA, c.AssetID)
	if err != nil {
		return nil, err
	}
	poster, err := sha(assetSHA, c.PosterAssetID)
	if err != nil {
		return nil, err
	}
	return struct {
		AssetSHA256       string `json:"assetSha256"`
		Transcript        string `json:"transcript"`
		Caption           string `json:"caption,omitempty"`
		PosterAssetSHA256 string `json:"posterAssetSha256,omitempty"`
		DurationSeconds   int    `json:"durationSeconds,omitempty"`
		Credit            string `json:"credit,omitempty"`
	}{video, c.Transcript, c.Caption, poster, c.DurationSeconds, c.Credit}, nil
}

// AudioContent is a stored audio clip. Transcript is its text equivalent.
type AudioContent struct {
	AssetID         string `json:"assetId" bson:"assetId"`
	Transcript      string `json:"transcript" bson:"transcript"`
	DurationSeconds int    `json:"durationSeconds,omitempty" bson:"durationSeconds,omitempty"`
	// Credit names who made the file and its licence (e.g. "Wikimedia
	// Commons, public domain"), shown to readers with the caption. Optional:
	// a creator's own work needs none.
	Credit string `json:"credit,omitempty" bson:"credit,omitempty"`
}

func (c *AudioContent) validateDraft() error { return nonNegative("duration", c.DurationSeconds) }
func (c *AudioContent) validate() error {
	return firstErr(required("asset id", c.AssetID), required("transcript", c.Transcript))
}
func (c *AudioContent) plainText() string { return joinText(c.Transcript) }
func (c *AudioContent) estimatedSeconds() int {
	return playingSeconds(c.DurationSeconds, c.Transcript)
}
func (c *AudioContent) assets() []AssetUse {
	return assetUses(AssetUse{c.AssetID, MediaAudio})
}
func (c *AudioContent) hashInput(assetSHA map[string]string) (any, error) {
	s, err := sha(assetSHA, c.AssetID)
	if err != nil {
		return nil, err
	}
	return struct {
		AssetSHA256     string `json:"assetSha256"`
		Transcript      string `json:"transcript"`
		DurationSeconds int    `json:"durationSeconds,omitempty"`
		Credit          string `json:"credit,omitempty"`
	}{s, c.Transcript, c.DurationSeconds, c.Credit}, nil
}

// InteractiveContent is a stored interactive bundle. Description is its text
// equivalent.
type InteractiveContent struct {
	AssetID     string `json:"assetId" bson:"assetId"`
	Description string `json:"description" bson:"description"`
}

func (c *InteractiveContent) validateDraft() error { return nil }
func (c *InteractiveContent) validate() error {
	return firstErr(required("asset id", c.AssetID), required("description", c.Description))
}
func (c *InteractiveContent) plainText() string     { return joinText(c.Description) }
func (c *InteractiveContent) estimatedSeconds() int { return InteractiveSeconds }
func (c *InteractiveContent) assets() []AssetUse {
	return assetUses(AssetUse{c.AssetID, MediaInteractive})
}
func (c *InteractiveContent) hashInput(assetSHA map[string]string) (any, error) {
	s, err := sha(assetSHA, c.AssetID)
	if err != nil {
		return nil, err
	}
	return struct {
		AssetSHA256 string `json:"assetSha256"`
		Description string `json:"description"`
	}{s, c.Description}, nil
}

// DiagramSyntax is the text language a diagram is written in.
type DiagramSyntax string

const DiagramMermaid DiagramSyntax = "mermaid"

func (s DiagramSyntax) IsValid() bool { return s == DiagramMermaid }

// DiagramContent is a diagram written as text and rendered by the client, so
// it can be generated, reviewed and diffed like text. Alt is its text
// equivalent.
type DiagramContent struct {
	Syntax  DiagramSyntax `json:"syntax" bson:"syntax"`
	Source  string        `json:"source" bson:"source"`
	Alt     string        `json:"alt" bson:"alt"`
	Caption string        `json:"caption,omitempty" bson:"caption,omitempty"`
}

func (c *DiagramContent) validateDraft() error {
	if c.Syntax != "" && !c.Syntax.IsValid() {
		return fmt.Errorf("unknown diagram syntax %q", c.Syntax)
	}
	return nil
}
func (c *DiagramContent) validate() error {
	if !c.Syntax.IsValid() {
		return fmt.Errorf("unknown diagram syntax %q", c.Syntax)
	}
	return firstErr(required("source", c.Source), required("alt text", c.Alt))
}
func (c *DiagramContent) plainText() string { return joinText(c.Alt, c.Caption) }
func (c *DiagramContent) estimatedSeconds() int {
	return DiagramStudySeconds + wordSeconds(c.Caption, ReadingWordsPerMinute)
}
func (c *DiagramContent) assets() []AssetUse { return nil }
func (c *DiagramContent) hashInput(map[string]string) (any, error) {
	return struct {
		Syntax  DiagramSyntax `json:"syntax"`
		Source  string        `json:"source"`
		Alt     string        `json:"alt"`
		Caption string        `json:"caption,omitempty"`
	}{c.Syntax, c.Source, c.Alt, c.Caption}, nil
}

// playingSeconds is a video's or audio's duration, or, when it is not known,
// the time to speak its transcript.
func playingSeconds(duration int, transcript string) int {
	if duration > 0 {
		return duration
	}
	return wordSeconds(transcript, SpeakingWordsPerMinute)
}

// assetUses drops empty asset ids.
func assetUses(uses ...AssetUse) []AssetUse {
	var out []AssetUse
	for _, u := range uses {
		if u.AssetID != "" {
			out = append(out, u)
		}
	}
	return out
}
