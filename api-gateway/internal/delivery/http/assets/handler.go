package assets

import (
	"io"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/storage"
)

type Handler struct {
	client    *s3.Client
	bucket    string
	appLogger logger.Logger
}

func NewHandler(client *s3.Client, bucket string, appLogger logger.Logger) *Handler {
	return &Handler{
		client:    client,
		bucket:    bucket,
		appLogger: appLogger,
	}
}

func isAllowedAssetKey(key string) bool {
	if key == "" || strings.Contains(key, "..") {
		return false
	}

	return strings.HasPrefix(key, "posters/") ||
		strings.HasPrefix(key, "avatars/") ||
		strings.HasPrefix(key, "collections/") ||
		strings.HasPrefix(key, "person/") ||
		strings.HasPrefix(key, "people/") ||
		strings.HasPrefix(key, "catalog-drive/people/") ||
		strings.HasPrefix(key, "catalog-drive/posters/")
}

func (h *Handler) GetAsset(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["key"]
	if !isAllowedAssetKey(key) {
		http.NotFound(w, r)
		return
	}

	operation := storage.StartOperation(r.Context(), h.appLogger, "s3", "asset.get", map[string]any{
		"bucket":      h.bucket,
		"storage_key": key,
	})
	var operationErr error

	defer func() { operation.Finish(operationErr) }()

	object, err := h.client.GetObject(r.Context(), &s3.GetObjectInput{
		Bucket: aws.String(h.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		operationErr = err

		http.NotFound(w, r)

		return
	}

	defer func() {
		if err := object.Body.Close(); err != nil {
			h.appLogger.ErrorContext(r.Context(), "close asset body failed", map[string]any{
				"error": err,
			})
		}
	}()

	if object.ContentType != nil {
		w.Header().Set("Content-Type", *object.ContentType)
	}

	w.Header().Set("Cache-Control", "public, max-age=3600")

	if _, err := io.Copy(w, object.Body); err != nil {
		operationErr = err
		h.appLogger.ErrorContext(r.Context(), "write asset failed", map[string]any{
			"error": err,
		})
	}
}
