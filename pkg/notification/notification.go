package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/xxhizors/rel/pkg/http"
	"github.com/xxhizors/rel/pkg/lib"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

var tracer = otel.Tracer("notification")

const messageSendPath = "/communication/message/send"

type Notification struct {
	baseURL    string
	authToken  string
	httpClient http.HTTPClient
}

type NotificationConfig struct {
	BaseURL   string
	AuthToken string
	Timeout   time.Duration
}

var _ BaseNotification = (*Notification)(nil)

func NewNotificationClient(config *NotificationConfig) (*Notification, error) {
	if config == nil {
		return nil, fmt.Errorf("notification: config is required")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("notification: base URL is required")
	}

	authToken := strings.TrimSpace(config.AuthToken)
	if authToken == "" {
		return nil, fmt.Errorf("notification: auth token is required")
	}

	timeout := config.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	return &Notification{
		baseURL:    baseURL,
		authToken:  authToken,
		httpClient: http.NewHTTPAdapter(timeout),
	}, nil
}

type templateWireFormat struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

type buttonWireFormat struct {
	Type    string `json:"type"`
	Index   string `json:"index"`
	Payload string `json:"payload"`
}

type messageWireFormat struct {
	Provider     string             `json:"provider"`
	Phone        string             `json:"phone"`
	Template     templateWireFormat `json:"template"`
	TemplateData map[string]string  `json:"template_data,omitempty"`
	ContentType  string             `json:"content_type,omitempty"`
	Buttons      []buttonWireFormat `json:"buttons,omitempty"`
	Media        *MessageMedia      `json:"media,omitempty"`
}

func buildButtonWireFormats(buttons []MessageButton) []buttonWireFormat {
	if len(buttons) == 0 {
		return nil
	}
	wire := make([]buttonWireFormat, 0, len(buttons))
	for _, b := range buttons {
		buttonType := b.Type
		if buttonType == "" {
			buttonType = ButtonActionTypeURL
		}
		wire = append(wire, buttonWireFormat{
			Type:    string(buttonType),
			Index:   strconv.Itoa(b.Index),
			Payload: b.Payload,
		})
	}
	return wire
}

type apiErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func parseAPIError(body []byte) string {
	var apiErr apiErrorResponse
	if err := json.Unmarshal(body, &apiErr); err == nil {
		if apiErr.Message != "" {
			return apiErr.Message
		}
		if apiErr.Error != "" {
			return apiErr.Error
		}
	}
	return truncateForLog(body)
}

func truncateForLog(b []byte) string {
	const max = 512
	s := string(b)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func (n *Notification) post(ctx context.Context, path string, body []byte) ([]byte, int, error) {
	url := n.baseURL + path
	req, err := n.httpClient.PostRaw(ctx, url, body, &http.RequestOptions{
		Headers: map[string]string{
			"Content-Type":  "application/json",
			"Authorization": "Bearer " + n.authToken,
		},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("notification: build request: %w", err)
	}

	return req.Body, req.StatusCode, nil
}

// SendWhatsAppMessage sends a single custom WhatsApp message to a user's phone number
// via the Karix WABA provider.
func (n *Notification) SendWhatsAppMessage(ctx context.Context, params MessageParams) lib.CustomError {
	return n.SendWhatsAppMessages(ctx, []MessageParams{params})
}

// SendWhatsAppMessages sends a batch of custom WhatsApp messages in a single request
// via the Karix WABA provider. Each message's TemplateData is sent as the WABA
// template's parameterValues rather than a pre-formatted message string.
func (n *Notification) SendWhatsAppMessages(ctx context.Context, messages []MessageParams) lib.CustomError {
	return n.sendMessages(ctx, "SendWhatsAppMessages", ProviderKarixWaba, messages)
}

// SendDirectMessage sends a single custom direct (SMS) message to a user's phone number.
func (n *Notification) SendDirectMessage(ctx context.Context, params MessageParams) lib.CustomError {
	return n.SendDirectMessages(ctx, []MessageParams{params})
}

// SendDirectMessages sends a batch of custom direct (SMS) messages in a single request.
func (n *Notification) SendDirectMessages(ctx context.Context, messages []MessageParams) lib.CustomError {
	return n.sendMessages(ctx, "SendDirectMessages", ProviderKarix, messages)
}

func (n *Notification) sendMessages(ctx context.Context, opName string, provider Provider, messages []MessageParams) lib.CustomError {
	ctx, span := tracer.Start(ctx, "Notification."+opName,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("notification.system", "giva-api"),
			attribute.String("notification.provider", string(provider)),
			attribute.Int("notification.message_count", len(messages)),
		))
	defer span.End()
	Ctx := lib.NewCustomContext(ctx)

	if n == nil {
		err := fmt.Errorf("notification: client is nil")
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
	}

	if len(messages) == 0 {
		err := fmt.Errorf("notification: at least one message is required")
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
	}

	payload := make([]messageWireFormat, 0, len(messages))
	for i, m := range messages {
		phone := strings.TrimSpace(m.Phone)
		if phone == "" {
			err := fmt.Errorf("notification: phone is required at index %d", i)
			span.RecordError(err)
			return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
		}
		if strings.TrimSpace(m.Template.ID) == "" {
			err := fmt.Errorf("notification: template id is required at index %d", i)
			span.RecordError(err)
			return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
		}

		if provider != ProviderKarixWaba && strings.TrimSpace(m.Template.Message) == "" {
			err := fmt.Errorf("notification: template message is required at index %d", i)
			span.RecordError(err)
			return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
		}
		if provider != ProviderKarixWaba && (len(m.Buttons) > 0 || m.Media != nil) {
			err := fmt.Errorf("notification: buttons/media are only supported for WhatsApp messages, got provider %s at index %d", provider, i)
			span.RecordError(err)
			return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
		}

		for b, button := range m.Buttons {
			if strings.TrimSpace(button.Payload) == "" {
				err := fmt.Errorf("notification: button %d payload is required at index %d", b, i)
				span.RecordError(err)
				return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
			}
		}

		payload = append(payload, messageWireFormat{
			Provider: string(provider),
			Phone:    phone,
			Template: templateWireFormat{
				ID:      m.Template.ID,
				Message: m.Template.Message,
			},
			TemplateData: m.TemplateData,
			ContentType:  string(m.ContentType),
			Buttons:      buildButtonWireFormats(m.Buttons),
			Media:        m.Media,
		})
	}

	body, err := json.Marshal(payload)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeMarshalError, fmt.Errorf("notification: marshal payload: %w", err))
	}

	respBody, statusCode, err := n.post(ctx, messageSendPath, body)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, err)
	}

	if statusCode != 200 {
		reqErr := fmt.Errorf("notification: giva-api request failed with status %d: %s", statusCode, parseAPIError(respBody))
		span.RecordError(reqErr)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, reqErr)
	}

	return lib.EmptyCustomError()
}
