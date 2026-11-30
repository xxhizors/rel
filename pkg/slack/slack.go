package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const (
	filesGetUploadURL  = "https://slack.com/api/files.getUploadURLExternal"
	filesCompleteURL   = "https://slack.com/api/files.completeUploadExternal"
	chatPostMessageURL = "https://slack.com/api/chat.postMessage"
)

var tracer = otel.Tracer("slack")

type Slack struct {
	botToken   string
	httpClient *http.Client
}

var _ BaseSlack = (*Slack)(nil)

func NewSlackClient(config *SlackConfig) (*Slack, error) {
	timeout := config.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}

	token := strings.TrimSpace(config.BotToken)
	if token == "" {
		return nil, fmt.Errorf("slack: bot token is required")
	}

	return &Slack{
		botToken: token,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}, nil
}

func (s *Slack) UploadFile(ctx context.Context, params FileUploadParams) lib.CustomError {
	ctx, span := tracer.Start(ctx, "Slack.UploadFile",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("slack.system", "slack"),
			attribute.String("slack.operation", "upload_file"),
			attribute.String("slack.channel", params.Channel),
			attribute.String("slack.filename", params.Filename),
		))
	defer span.End()
	Ctx := lib.NewCustomContext(ctx)
	channel := strings.TrimSpace(params.Channel)
	if channel == "" {
		span.RecordError(fmt.Errorf("slack: channel is required"))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, fmt.Errorf("slack: channel is required"))
	}

	data, filename, err := resolveFilePayload(&params)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, err)
	}
	if filename == "" {
		filename = "upload"
	}

	getForm := url.Values{}
	getForm.Set("filename", filename)
	getForm.Set("length", strconv.Itoa(len(data)))

	uploadMeta, err := doFormJSON[getUploadURLExternalResponse](s, Ctx.Ctx, filesGetUploadURL, getForm)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, err)
	}

	if strings.TrimSpace(uploadMeta.UploadURL) == "" {
		span.RecordError(fmt.Errorf("slack: files.getUploadURLExternal returned empty upload URL"))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: files.getUploadURLExternal returned empty upload URL"))
	}
	if strings.TrimSpace(uploadMeta.FileID) == "" {
		span.RecordError(fmt.Errorf("slack: files.getUploadURLExternal returned empty file ID"))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: files.getUploadURLExternal returned empty file ID"))
	}

	uploadURL, err := url.Parse(strings.TrimSpace(uploadMeta.UploadURL))
	if err != nil || (uploadURL.Scheme != "http" && uploadURL.Scheme != "https") || uploadURL.Host == "" {
		span.RecordError(fmt.Errorf("slack: invalid upload URL from files.getUploadURLExternal"))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: invalid upload URL from files.getUploadURLExternal"))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL.String(), bytes.NewReader(data))
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: build upload request: %w", err))
	}
	req.Header.Set("Content-Type", "application/octet-stream")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: external file upload request: %w", err))
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	uploadRespBody, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: read external upload response: %w", err))
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		span.RecordError(fmt.Errorf("slack: external upload returned %d: %s", resp.StatusCode, truncateForLog(uploadRespBody)))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, fmt.Errorf("slack: external upload returned %d: %s", resp.StatusCode, truncateForLog(uploadRespBody)))
	}

	filesJSON, err := json.Marshal([]map[string]string{{
		"id":    uploadMeta.FileID,
		"title": filename,
	}})

	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeMarshalError, fmt.Errorf("slack: marshal files payload: %w", err))
	}

	completeForm := url.Values{}
	completeForm.Set("files", string(filesJSON))
	completeForm.Set("channel_id", channel)
	if strings.TrimSpace(params.InitialComment) != "" {
		completeForm.Set("initial_comment", params.InitialComment)
	}
	_, err = doFormJSON[apiResponse](s, Ctx.Ctx, filesCompleteURL, completeForm)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, err)
	}
	return lib.EmptyCustomError()
}

func (s *Slack) SendMessage(ctx context.Context, params SendMessageParams) lib.CustomError {
	ctx, span := tracer.Start(ctx, "Slack.SendMessage",
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("slack.system", "slack"),
			attribute.String("slack.operation", "send_message"),
			attribute.String("slack.channel", params.Channel),
		))
	defer span.End()
	Ctx := lib.NewCustomContext(ctx)

	channel := strings.TrimSpace(params.Channel)
	if channel == "" {
		span.RecordError(fmt.Errorf("slack: channel is required"))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, fmt.Errorf("slack: channel is required"))
	}
	text := strings.TrimSpace(params.Text)
	if text == "" {
		span.RecordError(fmt.Errorf("slack: text is required"))
		return lib.NewCustomError(Ctx, lib.ErrorCodeInvalidRequest, fmt.Errorf("slack: text is required"))
	}

	form := url.Values{}
	form.Set("channel", channel)
	form.Set("text", text)
	if ts := strings.TrimSpace(params.ThreadTS); ts != "" {
		form.Set("thread_ts", ts)
	}

	_, err := doFormJSON[apiResponse](s, Ctx.Ctx, chatPostMessageURL, form)
	if err != nil {
		span.RecordError(err)
		return lib.NewCustomError(Ctx, lib.ErrorCodeInternalServerError, err)
	}
	return lib.EmptyCustomError()
}

func (s *Slack) bearer() (string, error) {
	if s == nil || s.botToken == "" {
		return "", fmt.Errorf("slack: bot token is required")
	}
	return s.botToken, nil
}

func doFormJSON[T slackAPIResult](s *Slack, ctx context.Context, apiURL string, values url.Values) (T, error) {
	var zero T
	token, err := s.bearer()
	if err != nil {
		return zero, err
	}
	encoded := values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(encoded))
	if err != nil {
		return zero, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return zero, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return zero, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return zero, fmt.Errorf("slack: API request returned %d: %s", resp.StatusCode, truncateForLog(respBody))
	}
	var out T
	if err := json.Unmarshal(respBody, &out); err != nil {
		return zero, fmt.Errorf("slack: parse response: %w (body: %s)", err, truncateForLog(respBody))
	}
	if !out.slackOK() {
		if msg := out.slackErrMsg(); msg != "" {
			return zero, fmt.Errorf("slack: %s", msg)
		}
		return zero, fmt.Errorf("slack: request failed (ok=false)")
	}
	return out, nil
}

func resolveFilePayload(p *FileUploadParams) ([]byte, string, error) {
	if p.FilePath != "" {
		b, err := os.ReadFile(p.FilePath)
		if err != nil {
			return nil, "", fmt.Errorf("slack: read file: %w", err)
		}
		name := strings.TrimSpace(p.Filename)
		if name == "" {
			name = filepath.Base(p.FilePath)
		}
		return b, name, nil
	}
	if p.Content != nil {
		name := strings.TrimSpace(p.Filename)
		if name == "" {
			name = "upload"
		}
		return p.Content, name, nil
	}
	if p.Reader != nil {
		b, err := io.ReadAll(p.Reader)
		if err != nil {
			return nil, "", fmt.Errorf("slack: read reader: %w", err)
		}
		name := strings.TrimSpace(p.Filename)
		if name == "" {
			name = "upload"
		}
		return b, name, nil
	}
	return nil, "", fmt.Errorf("slack: set FilePath, Content, or Reader on FileUploadParams")
}

func truncateForLog(b []byte) string {
	const max = 512
	s := string(b)
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
