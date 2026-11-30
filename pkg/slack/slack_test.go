package slack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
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

func TestNewSlackClient_DefaultTimeoutAndTrimToken(t *testing.T) {
	client, err := NewSlackClient(&SlackConfig{
		BotToken: "  xoxb-test  ",
	})
	require.NoError(t, err)

	assert.Equal(t, "xoxb-test", client.botToken)
	assert.NotNil(t, client.httpClient)
	assert.Equal(t, 60*time.Second, client.httpClient.Timeout)
}

func TestNewSlackClient_EmptyToken(t *testing.T) {
	_, err := NewSlackClient(&SlackConfig{BotToken: "   "})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "bot token is required")
}

func TestSlack_Bearer(t *testing.T) {
	var nilSlack *Slack
	_, err := nilSlack.bearer()
	assert.Error(t, err)

	emptyToken := &Slack{}
	_, err = emptyToken.bearer()
	assert.Error(t, err)

	ok := &Slack{botToken: "token"}
	token, err := ok.bearer()
	assert.NoError(t, err)
	assert.Equal(t, "token", token)
}

func TestResolveFilePayload(t *testing.T) {
	t.Run("file_path", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "payload.txt")
		require.NoError(t, os.WriteFile(path, []byte("payload"), 0o644))

		data, name, err := resolveFilePayload(&FileUploadParams{FilePath: path})
		require.NoError(t, err)
		assert.Equal(t, []byte("payload"), data)
		assert.Equal(t, "payload.txt", name)
	})

	t.Run("content", func(t *testing.T) {
		data, name, err := resolveFilePayload(&FileUploadParams{
			Content:  []byte("content"),
			Filename: "custom.txt",
		})
		require.NoError(t, err)
		assert.Equal(t, []byte("content"), data)
		assert.Equal(t, "custom.txt", name)
	})

	t.Run("reader", func(t *testing.T) {
		reader := strings.NewReader("reader")
		data, name, err := resolveFilePayload(&FileUploadParams{
			Reader: reader,
		})
		require.NoError(t, err)
		assert.Equal(t, []byte("reader"), data)
		assert.Equal(t, "upload", name)
	})

	t.Run("missing", func(t *testing.T) {
		_, _, err := resolveFilePayload(&FileUploadParams{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "set FilePath, Content, or Reader")
	})
}

func TestTruncateForLog(t *testing.T) {
	short := strings.Repeat("a", 10)
	assert.Equal(t, short, truncateForLog([]byte(short)))

	long := strings.Repeat("b", 513)
	truncated := truncateForLog([]byte(long))
	assert.Equal(t, 515, len(truncated))
	assert.True(t, strings.HasSuffix(truncated, "..."))
	assert.Equal(t, strings.Repeat("b", 512)+"...", truncated)
}

func TestDoFormJSON(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
			assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))

			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			values, err := url.ParseQuery(string(body))
			require.NoError(t, err)
			assert.Equal(t, "bar", values.Get("foo"))

			return newHTTPResponse(http.StatusOK, `{"ok":true}`), nil
		})

		s := &Slack{botToken: "test-token", httpClient: &http.Client{Transport: rt}}
		values := url.Values{}
		values.Set("foo", "bar")

		resp, err := doFormJSON[apiResponse](s, context.Background(), "https://slack.test/api", values)
		require.NoError(t, err)
		assert.True(t, resp.OK)
	})

	t.Run("status_error", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return newHTTPResponse(http.StatusInternalServerError, "boom"), nil
		})

		s := &Slack{botToken: "test-token", httpClient: &http.Client{Transport: rt}}
		_, err := doFormJSON[apiResponse](s, context.Background(), "https://slack.test/api", url.Values{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "API request returned 500: boom")
	})

	t.Run("invalid_json", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return newHTTPResponse(http.StatusOK, "not json"), nil
		})

		s := &Slack{botToken: "test-token", httpClient: &http.Client{Transport: rt}}
		_, err := doFormJSON[apiResponse](s, context.Background(), "https://slack.test/api", url.Values{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "parse response")
	})

	t.Run("slack_error", func(t *testing.T) {
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return newHTTPResponse(http.StatusOK, `{"ok":false,"error":"bad_auth"}`), nil
		})

		s := &Slack{botToken: "test-token", httpClient: &http.Client{Transport: rt}}
		_, err := doFormJSON[apiResponse](s, context.Background(), "https://slack.test/api", url.Values{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "slack: bad_auth")
	})
}

type uploadRoundTripper struct {
	t         *testing.T
	token     string
	uploadID  string
	uploadURL string
	filename  string
	channel   string
	comment   string
	data      []byte

	getCalled      bool
	uploadCalled   bool
	completeCalled bool
}

func (rt *uploadRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.URL.String() {
	case filesGetUploadURL:
		rt.getCalled = true
		assert.Equal(rt.t, http.MethodPost, req.Method)
		assert.Equal(rt.t, "Bearer "+rt.token, req.Header.Get("Authorization"))
		assert.Equal(rt.t, "application/x-www-form-urlencoded", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		require.NoError(rt.t, err)
		values, err := url.ParseQuery(string(body))
		require.NoError(rt.t, err)
		assert.Equal(rt.t, rt.filename, values.Get("filename"))
		assert.Equal(rt.t, strconv.Itoa(len(rt.data)), values.Get("length"))

		resp := map[string]string{
			"upload_url": rt.uploadURL,
			"file_id":    rt.uploadID,
		}
		payload, err := json.Marshal(map[string]interface{}{
			"ok":         true,
			"upload_url": resp["upload_url"],
			"file_id":    resp["file_id"],
		})
		require.NoError(rt.t, err)
		return newHTTPResponse(http.StatusOK, string(payload)), nil
	case rt.uploadURL:
		rt.uploadCalled = true
		assert.Equal(rt.t, http.MethodPost, req.Method)
		assert.Equal(rt.t, "application/octet-stream", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		require.NoError(rt.t, err)
		assert.Equal(rt.t, rt.data, body)

		return newHTTPResponse(http.StatusOK, "ok"), nil
	case filesCompleteURL:
		rt.completeCalled = true
		body, err := io.ReadAll(req.Body)
		require.NoError(rt.t, err)
		values, err := url.ParseQuery(string(body))
		require.NoError(rt.t, err)

		assert.Equal(rt.t, rt.channel, values.Get("channel_id"))
		assert.Equal(rt.t, rt.comment, values.Get("initial_comment"))

		var files []map[string]string
		err = json.Unmarshal([]byte(values.Get("files")), &files)
		require.NoError(rt.t, err)
		require.Len(rt.t, files, 1)
		assert.Equal(rt.t, rt.uploadID, files[0]["id"])
		assert.Equal(rt.t, rt.filename, files[0]["title"])

		return newHTTPResponse(http.StatusOK, `{"ok":true}`), nil
	default:
		require.Fail(rt.t, "unexpected request", req.URL.String())
		return nil, nil
	}
}

func TestSlack_UploadFile_Success(t *testing.T) {
	rt := &uploadRoundTripper{
		t:         t,
		token:     "token",
		uploadID:  "file123",
		uploadURL: "https://upload.test/upload",
		filename:  "test.txt",
		channel:   "C123",
		comment:   "hello",
		data:      []byte("payload"),
	}

	s := &Slack{botToken: "token", httpClient: &http.Client{Transport: rt}}
	err := s.UploadFile(context.Background(), FileUploadParams{
		Channel:        "C123",
		Filename:       "test.txt",
		Content:        []byte("payload"),
		InitialComment: "hello",
	})

	assert.True(t, err.IsEmpty())
	assert.True(t, rt.getCalled)
	assert.True(t, rt.uploadCalled)
	assert.True(t, rt.completeCalled)
}

func TestSlack_UploadFile_ChannelMissing(t *testing.T) {
	s := &Slack{botToken: "token", httpClient: &http.Client{}}
	err := s.UploadFile(context.Background(), FileUploadParams{
		Channel: "",
		Content: []byte("payload"),
	})

	assert.True(t, err.IsNotEmpty())
	assert.Error(t, err.Error)
	assert.Contains(t, err.Error.Error(), "channel is required")
	assert.Equal(t, lib.ErrorCodeInvalidRequest, err.Code)
}

func TestSlack_UploadFile_InvalidUploadURL(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != filesGetUploadURL {
			t.Fatalf("unexpected url: %s", req.URL.String())
		}
		return newHTTPResponse(http.StatusOK, `{"ok":true,"upload_url":"ftp://bad","file_id":"file123"}`), nil
	})

	s := &Slack{botToken: "token", httpClient: &http.Client{Transport: rt}}
	err := s.UploadFile(context.Background(), FileUploadParams{
		Channel:  "C123",
		Filename: "test.txt",
		Content:  []byte("payload"),
	})

	assert.True(t, err.IsNotEmpty())
	assert.Error(t, err.Error)
	assert.Contains(t, err.Error.Error(), "invalid upload URL")
	assert.Equal(t, lib.ErrorCodeInternalServerError, err.Code)
}

func TestSlack_UploadFile_UploadStatusError(t *testing.T) {
	uploadURL := "https://upload.test/upload"
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.String() {
		case filesGetUploadURL:
			return newHTTPResponse(http.StatusOK, `{"ok":true,"upload_url":"`+uploadURL+`","file_id":"file123"}`), nil
		case uploadURL:
			return newHTTPResponse(http.StatusInternalServerError, "upload failed"), nil
		default:
			t.Fatalf("unexpected url: %s", req.URL.String())
			return nil, nil
		}
	})

	s := &Slack{botToken: "token", httpClient: &http.Client{Transport: rt}}
	err := s.UploadFile(context.Background(), FileUploadParams{
		Channel:  "C123",
		Filename: "test.txt",
		Content:  []byte("payload"),
	})

	assert.True(t, err.IsNotEmpty())
	assert.Error(t, err.Error)
	assert.Contains(t, err.Error.Error(), "external upload returned 500")
	assert.Equal(t, lib.ErrorCodeInternalServerError, err.Code)
}

func TestSlack_SendMessage_Success(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, chatPostMessageURL, req.URL.String())
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "Bearer token", req.Header.Get("Authorization"))
		assert.Equal(t, "application/x-www-form-urlencoded", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		values, err := url.ParseQuery(string(body))
		require.NoError(t, err)
		assert.Equal(t, "C123", values.Get("channel"))
		assert.Equal(t, "hello", values.Get("text"))
		assert.Equal(t, "123.456", values.Get("thread_ts"))

		return newHTTPResponse(http.StatusOK, `{"ok":true}`), nil
	})

	s := &Slack{botToken: "token", httpClient: &http.Client{Transport: rt}}
	err := s.SendMessage(context.Background(), SendMessageParams{
		Channel:  "C123",
		Text:     "hello",
		ThreadTS: "123.456",
	})

	assert.True(t, err.IsEmpty())
}

func TestSlack_SendMessage_ChannelMissing(t *testing.T) {
	s := &Slack{botToken: "token", httpClient: &http.Client{}}
	err := s.SendMessage(context.Background(), SendMessageParams{
		Channel: "",
		Text:    "hello",
	})

	assert.True(t, err.IsNotEmpty())
	assert.Error(t, err.Error)
	assert.Contains(t, err.Error.Error(), "channel is required")
}

func TestSlack_SendMessage_TextMissing(t *testing.T) {
	s := &Slack{botToken: "token", httpClient: &http.Client{}}
	err := s.SendMessage(context.Background(), SendMessageParams{
		Channel: "C123",
		Text:    "   ",
	})

	assert.True(t, err.IsNotEmpty())
	assert.Error(t, err.Error)
	assert.Contains(t, err.Error.Error(), "text is required")
}

func TestSlack_SendMessage_APIError(t *testing.T) {
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		assert.Equal(t, chatPostMessageURL, req.URL.String())
		return newHTTPResponse(http.StatusOK, `{"ok":false,"error":"bad_auth"}`), nil
	})

	s := &Slack{botToken: "token", httpClient: &http.Client{Transport: rt}}
	err := s.SendMessage(context.Background(), SendMessageParams{
		Channel: "C123",
		Text:    "hello",
	})

	assert.True(t, err.IsNotEmpty())
	assert.Error(t, err.Error)
	assert.Contains(t, err.Error.Error(), "bad_auth")
	assert.Equal(t, lib.ErrorCodeInternalServerError, err.Code)
}
