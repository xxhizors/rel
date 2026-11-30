package notification

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	givahttp "github.com/xxhizors/rel/pkg/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func newTestNotification(authToken string, rt http.RoundTripper) *Notification {
	client := &http.Client{}
	if rt != nil {
		client.Transport = rt
	}
	return &Notification{
		baseURL:    "https://dev.giva-api.com",
		authToken:  authToken,
		httpClient: givahttp.NewHTTPAdapterWithClient(client),
	}
}

func TestNewNotificationClient_DefaultTimeoutAndTrimming(t *testing.T) {
	client, err := NewNotificationClient(&NotificationConfig{
		BaseURL:   "  https://dev.giva-api.com/  ",
		AuthToken: "  secret-token  ",
	})
	require.NoError(t, err)

	assert.Equal(t, "https://dev.giva-api.com", client.baseURL)
	assert.Equal(t, "secret-token", client.authToken)
	_, ok := client.httpClient.(*givahttp.HTTPAdapter)
	assert.True(t, ok)
}

func TestNewNotificationClient_CustomTimeout(t *testing.T) {
	client, err := NewNotificationClient(&NotificationConfig{
		BaseURL:   "https://dev.giva-api.com",
		AuthToken: "token",
		Timeout:   5 * time.Second,
	})
	require.NoError(t, err)
	_, ok := client.httpClient.(*givahttp.HTTPAdapter)
	assert.True(t, ok)
}

func TestNewNotificationClient_NilConfig(t *testing.T) {
	_, err := NewNotificationClient(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "config is required")
}

func TestNewNotificationClient_MissingBaseURL(t *testing.T) {
	_, err := NewNotificationClient(&NotificationConfig{AuthToken: "token"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "base URL is required")
}

func TestNewNotificationClient_MissingAuthToken(t *testing.T) {
	_, err := NewNotificationClient(&NotificationConfig{BaseURL: "https://dev.giva-api.com"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "auth token is required")
}

func TestNotification_SendWhatsAppMessage_Success(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, "https://dev.giva-api.com/communication/message/send", req.URL.String())
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "Bearer test-token", req.Header.Get("Authorization"))
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		var payload []messageWireFormat
		require.NoError(t, json.Unmarshal(body, &payload))
		require.Len(t, payload, 1)
		assert.Equal(t, "karix_waba", payload[0].Provider)
		assert.Equal(t, "9999999999", payload[0].Phone)
		assert.Equal(t, "order_shipped", payload[0].Template.ID)
		assert.Equal(t, "John", payload[0].TemplateData["name"])

		return newHTTPResponse(http.StatusOK, `{"success":true,"message":"SMS queued successfully"}`), nil
	})

	n := newTestNotification("test-token", rt)
	err := n.SendWhatsAppMessage(context.Background(), MessageParams{
		Phone: "9999999999",
		Template: MessageTemplate{
			ID: "order_shipped",
		},
		TemplateData: map[string]string{"name": "John"},
	})

	assert.True(t, err.IsEmpty())
}

func TestNotification_SendWhatsAppMessage_WithCTAButton(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		var payload []messageWireFormat
		require.NoError(t, json.Unmarshal(body, &payload))
		require.Len(t, payload, 1)
		assert.Equal(t, "karix_waba", payload[0].Provider)
		assert.Equal(t, "ghsriskrecoverydelay5", payload[0].Template.ID)
		assert.Equal(t, "MEDIA_TEMPLATE", payload[0].ContentType)
		assert.Equal(t, "ldks", payload[0].TemplateData["0"])

		require.Len(t, payload[0].Buttons, 1)
		assert.Equal(t, "url", payload[0].Buttons[0].Type)
		assert.Equal(t, "0", payload[0].Buttons[0].Index)
		assert.Equal(t, "https://web.dev.givadiva.co/gold-harvest", payload[0].Buttons[0].Payload)

		return newHTTPResponse(http.StatusOK, `{"success":true}`), nil
	})

	n := newTestNotification("test-token", rt)
	err := n.SendWhatsAppMessage(context.Background(), MessageParams{
		Phone:        "917351867690",
		Template:     MessageTemplate{ID: "ghsriskrecoverydelay5"},
		TemplateData: map[string]string{"0": "ldks"},
		ContentType:  WabaContentTypeMediaTemplate,
		Buttons: []MessageButton{
			{Type: ButtonActionTypeURL, Index: 0, Payload: "https://web.dev.givadiva.co/gold-harvest"},
		},
	})

	assert.True(t, err.IsEmpty())
}

func TestNotification_SendWhatsAppMessage_ButtonTypeDefaultsToURL(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		var payload []messageWireFormat
		require.NoError(t, json.Unmarshal(body, &payload))
		require.Len(t, payload[0].Buttons, 1)
		assert.Equal(t, "url", payload[0].Buttons[0].Type)

		return newHTTPResponse(http.StatusOK, `{"success":true}`), nil
	})

	n := newTestNotification("test-token", rt)
	err := n.SendWhatsAppMessage(context.Background(), MessageParams{
		Phone:        "917351867690",
		Template:     MessageTemplate{ID: "t1"},
		TemplateData: map[string]string{"0": "x"},
		Buttons:      []MessageButton{{Payload: "https://web.dev.givadiva.co/gold-harvest"}},
	})

	assert.True(t, err.IsEmpty())
}

func TestNotification_SendDirectMessage_RejectsButtons(t *testing.T) {
	n := newTestNotification("token", nil)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Phone:    "9999999999",
		Template: MessageTemplate{ID: "t1", Message: "hello"},
		Buttons:  []MessageButton{{Payload: "https://web.dev.givadiva.co"}},
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "only supported for WhatsApp")
}

func TestNotification_SendWhatsAppMessage_ButtonMissingPayload(t *testing.T) {
	n := newTestNotification("token", nil)
	err := n.SendWhatsAppMessage(context.Background(), MessageParams{
		Phone:        "917351867690",
		Template:     MessageTemplate{ID: "t1"},
		TemplateData: map[string]string{"0": "x"},
		Buttons:      []MessageButton{{Type: ButtonActionTypeURL}},
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "button 0 payload is required")
}

func TestNotification_SendDirectMessage_Success(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		var payload []messageWireFormat
		require.NoError(t, json.Unmarshal(body, &payload))
		require.Len(t, payload, 1)
		assert.Equal(t, "karix", payload[0].Provider)
		assert.Equal(t, "9999999999", payload[0].Phone)

		return newHTTPResponse(http.StatusOK, `{"success":true,"message":"SMS queued successfully"}`), nil
	})

	n := newTestNotification("test-token", rt)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Phone: "9999999999",
		Template: MessageTemplate{
			ID:      "1107175007502458896",
			Message: "Your OTP is 123456",
		},
	})

	assert.True(t, err.IsEmpty())
}

func TestNotification_SendMessages_Batch(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		var payload []messageWireFormat
		require.NoError(t, json.Unmarshal(body, &payload))
		require.Len(t, payload, 2)
		assert.Equal(t, "karix_waba", payload[0].Provider)
		assert.Equal(t, "karix_waba", payload[1].Provider)

		return newHTTPResponse(http.StatusOK, `{"success":true}`), nil
	})

	n := newTestNotification("test-token", rt)
	err := n.SendWhatsAppMessages(context.Background(), []MessageParams{
		{Phone: "1111111111", Template: MessageTemplate{ID: "t1"}, TemplateData: map[string]string{"0": "hello"}},
		{Phone: "2222222222", Template: MessageTemplate{ID: "t1"}, TemplateData: map[string]string{"0": "hello"}},
	})

	assert.True(t, err.IsEmpty())
}

func TestNotification_SendMessages_EmptyList(t *testing.T) {
	n := newTestNotification("token", nil)
	err := n.SendWhatsAppMessages(context.Background(), nil)

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "at least one message is required")
}

func TestNotification_SendMessages_MissingPhone(t *testing.T) {
	n := newTestNotification("token", nil)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Template: MessageTemplate{ID: "t1", Message: "hello"},
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "phone is required")
}

func TestNotification_SendMessages_MissingTemplate(t *testing.T) {
	n := newTestNotification("token", nil)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Phone: "9999999999",
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "template id is required")
}

func TestNotification_SendDirectMessage_MissingMessage(t *testing.T) {
	n := newTestNotification("token", nil)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Phone:    "9999999999",
		Template: MessageTemplate{ID: "t1"},
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "template message is required")
}

func TestNotification_SendMessages_APIError(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return newHTTPResponse(http.StatusInternalServerError, `{"error":"Failed to queue SMS request","message":"provider down"}`), nil
	})

	n := newTestNotification("token", rt)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Phone:    "9999999999",
		Template: MessageTemplate{ID: "t1", Message: "hello"},
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "status 500")
	assert.Contains(t, err.Error.Error(), "provider down")
}

func TestNotification_SendMessages_TransportError(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return nil, assert.AnError
	})

	n := newTestNotification("token", rt)
	err := n.SendDirectMessage(context.Background(), MessageParams{
		Phone:    "9999999999",
		Template: MessageTemplate{ID: "t1", Message: "hello"},
	})

	assert.True(t, err.IsNotEmpty())
	assert.Contains(t, err.Error.Error(), "build request")
}
