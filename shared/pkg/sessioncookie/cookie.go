package sessioncookie

import (
	"net/http"
	"time"
)

const Name = "session_id"

// Get возвращает id сессии из куки или пустую строку.
func Get(r *http.Request) string {
	cookie, err := r.Cookie(Name)
	if err != nil {
		return ""
	}

	return cookie.Value
}

func Set(w http.ResponseWriter, id string, expires time.Time, secure bool) {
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

func Clear(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     Name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}
