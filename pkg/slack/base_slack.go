package slack

import (
	"context"
	"io"
	"time"

	"github.com/xxhizors/rel/pkg/lib"
)

type BaseSlack interface {
	UploadFile(ctx context.Context, params FileUploadParams) lib.CustomError
	SendMessage(ctx context.Context, params SendMessageParams) lib.CustomError
}

type SendMessageParams struct {
	Channel  string
	Text     string
	ThreadTS string
}

type FileUploadParams struct {
	Channel        string
	Filename       string
	Content        []byte
	Reader         io.Reader
	FilePath       string
	InitialComment string
}

type SlackConfig struct {
	BotToken string
	Timeout  time.Duration
}

type apiResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

func (a apiResponse) slackOK() bool       { return a.OK }
func (a apiResponse) slackErrMsg() string { return a.Error }

type slackAPIResult interface {
	slackOK() bool
	slackErrMsg() string
}

type getUploadURLExternalResponse struct {
	apiResponse
	UploadURL string `json:"upload_url"`
	FileID    string `json:"file_id"`
}
