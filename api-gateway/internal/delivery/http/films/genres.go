package films

//go:generate go run github.com/mailru/easyjson/easyjson genres.go

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
)

//easyjson:json
type genreResponse struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Slug   string  `json:"slug"`
	Movies int32   `json:"movies"`
	Series int32   `json:"series"`
	Years  []int32 `json:"years"`
}

//easyjson:json
type genresResponse struct {
	Genres []genreResponse `json:"genres"`
}

func (h *Handler) ListGenres(w http.ResponseWriter, r *http.Request) {
	result, err := h.client.ListGenres(r.Context())
	if err != nil {
		writeError(r.Context(), w, err, h.appLogger)
		return
	}

	genres := make([]genreResponse, len(result.GetGenres()))
	for i, genre := range result.GetGenres() {
		genres[i] = genreResponse{ID: genre.GetId(), Name: genre.GetName(), Slug: genre.GetSlug(), Movies: genre.GetMovies(), Series: genre.GetSeries(), Years: genre.GetYears()}
	}

	httpresponse.WriteJSONContext(r.Context(), w, http.StatusOK, genresResponse{Genres: genres}, h.appLogger)
}
