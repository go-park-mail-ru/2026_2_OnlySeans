package sessioncookie

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	Name               = "session_id"
	prefix             = "session_id_"
	sessionUUIDVersion = 7
	maxScopedCookies   = 32
)

func ScopedName(id string) string { return prefix + id }

func Candidates(r *http.Request) []*http.Cookie {
	result := []*http.Cookie{}

	for _, cookie := range r.Cookies() {
		if cookie.Value != "" && strings.HasPrefix(cookie.Name, prefix) && cookie.Name == ScopedName(cookie.Value) {
			result = append(result, cookie)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		a, ea := uuid.Parse(result[i].Value)
		b, eb := uuid.Parse(result[j].Value)
		av := ea == nil && a.Version() == sessionUUIDVersion
		bv := eb == nil && b.Version() == sessionUUIDVersion

		if av != bv {
			return av
		}

		return result[i].Value > result[j].Value
	})

	if len(result) > maxScopedCookies {
		result = result[:maxScopedCookies]
	}

	if legacy, err := r.Cookie(Name); err == nil && legacy.Value != "" {
		result = append([]*http.Cookie{legacy}, result...)
	}

	return result
}

func Set(w http.ResponseWriter, id string, expires time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     ScopedName(id),
		Value:    id,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func SetLogin(w http.ResponseWriter, id string, expires time.Time, secure bool) {
	Set(w, id, expires, secure)
	http.SetCookie(w, &http.Cookie{
		Name:     Name,
		Value:    id,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func Clear(w http.ResponseWriter, r *http.Request, secure bool) {
	expire(w, Name, secure)
	ClearScoped(w, r, "", secure)
}

func ClearScoped(w http.ResponseWriter, r *http.Request, keep string, secure bool) {
	for _, cookie := range Candidates(r) {
		if cookie.Name != Name && cookie.Value != keep {
			expire(w, cookie.Name, secure)
		}
	}
}

func expire(w http.ResponseWriter, name string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
