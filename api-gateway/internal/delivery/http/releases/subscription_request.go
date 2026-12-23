package releases

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/mailru/easyjson"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"

	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

func decodeSubscriptionRequest(w http.ResponseWriter, r *http.Request) (*pb.ReleaseReminderOptions, error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httprequest.MaxBodyBytes))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request parameters or body")
	}

	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}

	var fields map[string]json.RawMessage

	err = json.Unmarshal(body, &fields)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request parameters or body")
	}

	if fields == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request parameters or body")
	}

	for name := range fields {
		if name != "remind_before_days" {
			return nil, status.Errorf(codes.InvalidArgument, "unexpected field: %s", name)
		}
	}

	rawDays, present := fields["remind_before_days"]
	if !present {
		return nil, nil
	}

	if bytes.Equal(bytes.TrimSpace(rawDays), []byte("null")) {
		return nil, status.Error(codes.InvalidArgument, "remind_before_days cannot be null")
	}

	var input subscriptionRequest

	err = easyjson.Unmarshal(body, &input)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request parameters or body")
	}

	result := &pb.ReleaseReminderOptions{
		RemindBeforeDays: input.RemindBeforeDays,
	}

	return result, nil
}
