package notification

import (
	"context"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
)

type BaseNotification interface {
	SendWhatsAppMessage(ctx context.Context, params MessageParams) lib.CustomError
	SendWhatsAppMessages(ctx context.Context, messages []MessageParams) lib.CustomError
	SendDirectMessage(ctx context.Context, params MessageParams) lib.CustomError
	SendDirectMessages(ctx context.Context, messages []MessageParams) lib.CustomError
}

type Provider string

const (
	ProviderKarix     Provider = "karix"
	ProviderKarixWaba Provider = "karix_waba"
)

type WabaContentType string

const (
	WabaContentTypeTemplate      WabaContentType = "TEMPLATE"
	WabaContentTypeMediaTemplate WabaContentType = "MEDIA_TEMPLATE"
	WabaContentTypeText          WabaContentType = "TEXT"
	WabaContentTypeImage         WabaContentType = "IMAGE"
	WabaContentTypeVideo         WabaContentType = "VIDEO"
	WabaContentTypeDocument      WabaContentType = "DOCUMENT"
	WabaContentTypeAudio         WabaContentType = "AUDIO"
	WabaContentTypeLocation      WabaContentType = "LOCATION"
)

type ButtonActionType string

const (
	ButtonActionTypeURL        ButtonActionType = "url"
	ButtonActionTypeQuickReply ButtonActionType = "quick_reply"
	ButtonActionTypeCall       ButtonActionType = "call"
)

type MessageButton struct {
	Type    ButtonActionType
	Index   int
	Payload string
}

type MessageMedia struct {
	URL      string `json:"url,omitempty"`
	Caption  string `json:"caption,omitempty"`
	FileName string `json:"file_name,omitempty"`
}

type MessageTemplate struct {
	ID      string
	Message string
}

type MessageParams struct {
	Phone        string
	Template     MessageTemplate
	TemplateData map[string]string
	ContentType  WabaContentType
	Buttons      []MessageButton
	Media        *MessageMedia
}

type ANotificationConfig struct {
	BaseURL   string
	AuthToken string
	Timeout   time.Duration
}
