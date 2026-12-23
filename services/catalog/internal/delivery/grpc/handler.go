package grpc

import (
	"github.com/go-park-mail-ru/2026_2_OnlySeans/services/catalog/internal/usecase"
	pb "github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog"
)

type CatalogHandler struct {
	pb.UnimplementedCatalogServiceServer
	films       usecase.FilmUseCase
	collections usecase.CollectionUseCase
	ratings     usecase.RatingUseCase
	library     usecase.LibraryUseCase
	preferences usecase.PreferencesUseCase
	posters     usecase.PosterUseCase
	analytics   usecase.AnalyticsUseCase
	similar     usecase.ListSimilarFilmsUseCase
}

func NewCatalogHandler(films usecase.FilmUseCase, collections usecase.CollectionUseCase, ratings usecase.RatingUseCase, library usecase.LibraryUseCase, preferences usecase.PreferencesUseCase, posters usecase.PosterUseCase, analytics usecase.AnalyticsUseCase, similar ...usecase.ListSimilarFilmsUseCase) *CatalogHandler {
	handler := &CatalogHandler{
		films:       films,
		collections: collections,
		ratings:     ratings,
		library:     library,
		preferences: preferences,
		posters:     posters,
		analytics:   analytics,
	}
	if len(similar) > 0 {
		handler.similar = similar[0]
	}

	return handler
}
