package httprequest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/mailru/easyjson"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const MaxBodyBytes = 1 << 20

var ErrInvalidBody = errors.New("invalid request body")

func DecodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	return DecodeJSONWithLimit(w, r, destination, MaxBodyBytes)
}

func DecodeJSONWithLimit(w http.ResponseWriter, r *http.Request, destination any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var raw json.RawMessage

	if err := decoder.Decode(&raw); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidBody, err)
	}

	if string(raw) == "null" {
		return ErrInvalidBody
	}

	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidBody, err)
		}

		return ErrInvalidBody
	}

	unmarshaler, ok := destination.(easyjson.Unmarshaler)
	if !ok {
		valueDecoder := json.NewDecoder(bytes.NewReader(raw))
		valueDecoder.DisallowUnknownFields()

		if err := valueDecoder.Decode(destination); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidBody, err)
		}

		return nil
	}

	if err := easyjson.Unmarshal(raw, unmarshaler); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidBody, err)
	}

	return nil
}

func LogRejected(appLogger logger.Logger, r *http.Request, field string, err error) {
	reason := err.Error()
	if errors.Is(err, ErrInvalidBody) {
		reason = ErrInvalidBody.Error()
	}

	appLogger.WarnContext(r.Context(), "request rejected", map[string]any{
		"method": r.Method,
		"path":   r.URL.Path,
		"field":  field,
		"reason": reason,
	})
}
