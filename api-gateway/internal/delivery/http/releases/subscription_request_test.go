package releases

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
)

func TestDecodeSubscriptionRequest(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantDefault bool
		wantDays    []int32
		wantError   bool
	}{
		{name: "empty body uses defaults", wantDefault: true},
		{name: "whitespace uses defaults", body: " \n\t", wantDefault: true},
		{name: "missing field uses defaults", body: "{}", wantDefault: true},
		{name: "valid days", body: `{"remind_before_days":[7,3,0,30]}`, wantDays: []int32{7, 3, 0, 30}},
		{name: "empty list retains presence", body: `{"remind_before_days":[]}`},
		{name: "null object", body: "null", wantError: true},
		{name: "null field", body: `{"remind_before_days":null}`, wantError: true},
		{name: "unknown field", body: `{"days":[7]}`, wantError: true},
		{name: "wrong value type", body: `{"remind_before_days":"7"}`, wantError: true},
		{name: "fraction", body: `{"remind_before_days":[1.5]}`, wantError: true},
		{name: "integer overflow", body: `{"remind_before_days":[2147483648]}`, wantError: true},
		{name: "multiple objects", body: "{} {}", wantError: true},
		{name: "array instead of object", body: "[]", wantError: true},
		{name: "malformed JSON", body: "{", wantError: true},
		{name: "oversized body", body: strings.Repeat(" ", httprequest.MaxBodyBytes+1), wantError: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(tt.body))

			result, err := decodeSubscriptionRequest(httptest.NewRecorder(), request)
			if tt.wantError {
				if status.Code(err) != codes.InvalidArgument {
					t.Fatalf("expected InvalidArgument, got %v", err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if tt.wantDefault {
				if result != nil {
					t.Fatal("expected absent options for defaults")
				}

				return
			}

			if result == nil {
				t.Fatal("expected present options")
			}

			if len(result.RemindBeforeDays) != 0 || len(tt.wantDays) != 0 {
				if !reflect.DeepEqual(tt.wantDays, result.RemindBeforeDays) {
					t.Fatalf("expected %v, got %v", tt.wantDays, result.RemindBeforeDays)
				}
			}
		})
	}
}
