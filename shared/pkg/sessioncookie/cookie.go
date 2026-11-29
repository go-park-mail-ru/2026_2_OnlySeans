package sessioncookie

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const LegacyName = "session_id"
const prefix = "session_id_"

func Name(id string) string { return prefix + id }

func Candidates(r *http.Request) []*http.Cookie {
	result := []*http.Cookie{}

	for _, cookie := range r.Cookies() {
		if cookie.Value != "" && strings.HasPrefix(cookie.Name, prefix) && cookie.Name == Name(cookie.Value) {
			result = append(result, cookie)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		a, ea := uuid.Parse(result[i].Value)
		b, eb := uuid.Parse(result[j].Value)
		av := ea == nil && a.Version() == 7
		bv := eb == nil && b.Version() == 7

		if av != bv {
			return av
		}

		return result[i].Value > result[j].Value
	})

	if len(result) > 32 {
		result = result[:32]
	}

	if legacy, err := r.Cookie(LegacyName); err == nil && legacy.Value != "" {
		result = append(result, legacy)
	}

	return result
}

func Set(w http.ResponseWriter, id string, expires time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     Name(id),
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
		Name:     LegacyName,
		Value:    id,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func Clear(w http.ResponseWriter, r *http.Request, secure bool) {
	names := map[string]bool{}
	for _, cookie := range Candidates(r) {
		names[cookie.Name] = true
	}

	if len(names) == 0 {
		names[LegacyName] = true
	}

	for name := range names {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}
