// Package assets uploads local files to Knowledge for the command-line tools,
// which stand in for the creator dashboard.
package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	kpb "rel/contracts/gen/go/rel/knowledge/v1"
)

// kinds maps a file extension to its MIME type and Knowledge media type.
var kinds = map[string]struct {
	mime string
	typ  kpb.MediaType
}{
	".png":  {"image/png", kpb.MediaType_MEDIA_TYPE_IMAGE},
	".jpg":  {"image/jpeg", kpb.MediaType_MEDIA_TYPE_IMAGE},
	".jpeg": {"image/jpeg", kpb.MediaType_MEDIA_TYPE_IMAGE},
	".webp": {"image/webp", kpb.MediaType_MEDIA_TYPE_IMAGE},
	".mp4":  {"video/mp4", kpb.MediaType_MEDIA_TYPE_VIDEO},
	".mp3":  {"audio/mpeg", kpb.MediaType_MEDIA_TYPE_AUDIO},
	".m4a":  {"audio/mp4", kpb.MediaType_MEDIA_TYPE_AUDIO},
}

// Upload records the file as an asset in Knowledge and PUTs it to the
// presigned URL, which only accepts exactly this type, size and SHA-256.
// Returns the asset id.
func Upload(ctx context.Context, k kpb.KnowledgeServiceClient, path string) (string, error) {
	kind, ok := kinds[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return "", fmt.Errorf("%s: unsupported file type (use png, jpg, webp, mp4, mp3 or m4a)", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	res, err := k.CreateAssetUpload(ctx, &kpb.CreateAssetUploadRequest{
		Type: kind.typ, MimeType: kind.mime, SizeBytes: int64(len(data)), Sha256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		return "", fmt.Errorf("create upload for %s: %w", path, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, res.GetUploadUrl(), bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	for name, value := range res.GetUploadHeaders() {
		req.Header.Set(name, value)
	}
	req.ContentLength = int64(len(data))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("upload %s: %w", path, err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("upload %s: storage answered %s", path, resp.Status)
	}
	return res.GetAsset().GetId(), nil
}
