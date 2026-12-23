package discussions

//go:generate go run github.com/mailru/easyjson/easyjson -disallow_unknown_fields request.go

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httprequest"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/reviews"
)

const (
	unauthorizedMessage    = "unauthorized"
	requestTooLargeMessage = "request body too large"
	badRequestMessage      = "invalid request data"

	ThreadPathParam  = "thread"
	MessagePathParam = "message"
	filmIDQueryParam = "filmId"
	afterQueryParam  = "after"

	paginationField = "pagination"
	idField         = "id"
	textField       = "text"
	bodyField       = "body"

	decimalBase = 10
	idBitSize   = 64

	maxPostBytes     = 5 << 20
	maxReactionBytes = 512
	maxEditBytes     = 16 << 10
)

var errInvalidID = errors.New("expected a positive integer")

//easyjson:json
type postRequest struct {
	FilmID  int64    `json:"filmId"`
	Topic   string   `json:"topic"`
	Text    string   `json:"text"`
	QuoteID string   `json:"quoteId"`
	Images  [][]byte `json:"images"`
}

//easyjson:json
type reactionRequest struct {
	Emoji string `json:"emoji"`
}

//easyjson:json
type editRequest struct {
	Text *string `json:"text"`
}

func parseOptionalID(s string) int64 {
	if s == "" {
		return 0
	}

	id, err := strconv.ParseInt(s, decimalBase, idBitSize)
	if err != nil || id <= 0 {
		return -1
	}

	return id
}

func (h *Handler) requireUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID <= 0 {
		h.appLogger.WarnContext(r.Context(), "missing discussion user", map[string]any{
			logger.FieldMethod: r.Method,
			logger.FieldPath:   r.URL.Path,
		})
		h.writeFailure(w, r, http.StatusUnauthorized, unauthorizedMessage)

		return 0, false
	}

	return userID, true
}

func (h *Handler) requireDiscussionTarget(w http.ResponseWriter, r *http.Request, key string) *pb.DiscussionTarget {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return nil
	}

	id := parseOptionalID(mux.Vars(r)[key])
	if id <= 0 {
		h.rejectRequest(w, r, key, errInvalidID)
		return nil
	}

	return &pb.DiscussionTarget{
		Id:     id,
		UserId: userID,
	}
}

func (h *Handler) decodeRequestBody(w http.ResponseWriter, r *http.Request, body any, limit int64) bool {
	if err := httprequest.DecodeJSONWithLimit(w, r, body, limit); err != nil {
		h.rejectInvalidBody(w, r, err)
		return false
	}

	return true
}

func (h *Handler) rejectInvalidBody(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		httprequest.LogRejected(h.appLogger, r, bodyField, tooLarge)
		h.writeFailure(w, r, http.StatusRequestEntityTooLarge, requestTooLargeMessage)

		return
	}

	h.rejectRequest(w, r, bodyField, httprequest.ErrInvalidBody)
}

func (h *Handler) rejectRequest(w http.ResponseWriter, r *http.Request, field string, err error) {
	httprequest.LogRejected(h.appLogger, r, field, err)
	h.writeFailure(w, r, http.StatusBadRequest, badRequestMessage)
}

func (h *Handler) parseDiscussionPage(w http.ResponseWriter, r *http.Request) *pb.DiscussionPage {
	q := r.URL.Query()

	page := &pb.DiscussionPage{
		ThreadId: parseOptionalID(mux.Vars(r)[ThreadPathParam]),
		FilmId:   parseOptionalID(q.Get(filmIDQueryParam)),
		After:    parseOptionalID(q.Get(afterQueryParam)),
	}
	if page.ThreadId > 0 {
		page.Before = parseOptionalID(q.Get("before"))
		page.Limit = parseOptionalID(q.Get("limit"))
	}

	if page.Before < 0 || page.Limit < 0 || page.After < 0 || page.FilmId < 0 || page.ThreadId < 0 {
		h.rejectRequest(w, r, paginationField, errInvalidID)
		return nil
	}

	if userID, ok := middleware.UserIDFromContext(r.Context()); ok && userID > 0 {
		page.ViewerId = userID
	}

	return page
}

func (h *Handler) parseDiscussionPost(w http.ResponseWriter, r *http.Request) *pb.DiscussionPost {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return nil
	}

	var body postRequest
	if !h.decodeRequestBody(w, r, &body, maxPostBytes) {
		return nil
	}

	post := &pb.DiscussionPost{
		UserId:   userID,
		ThreadId: parseOptionalID(mux.Vars(r)[ThreadPathParam]),
		FilmId:   body.FilmID,
		Topic:    body.Topic,
		Text:     body.Text,
		QuoteId:  parseOptionalID(body.QuoteID),
		Images:   body.Images,
	}
	if post.ThreadId < 0 || post.QuoteId < 0 {
		h.rejectRequest(w, r, idField, errInvalidID)
		return nil
	}

	return post
}

//easyjson:json
type socketCommand struct {
	ThreadID  string   `json:"threadId"`
	QuoteID   string   `json:"quoteId"`
	Images    [][]byte `json:"images"`
	Type      string   `json:"type"`
	RequestID string   `json:"requestId"`
	MessageID string   `json:"messageId"`
	Text      *string  `json:"text"`
	Emoji     string   `json:"emoji"`
}
