package router

import (
	"net/http"

	"github.com/gorilla/mux"

	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/discussions"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/httpresponse"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/library"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/openapi"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/delivery/http/user"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/middleware"
	"github.com/go-park-mail-ru/2026_2_OnlySeans/shared/pkg/logger"
)

const (
	MyFilmsPath = "/me/search/films"

	threadsPath          = "/discussions"
	threadPath           = threadsPath + "/{" + discussions.ThreadPathParam + "}"
	messagesPath         = threadPath + "/messages"
	threadLikePath       = threadPath + "/like"
	reactionOptionsPath  = threadsPath + "/reactions"
	messagePath          = "/discussion-messages/{" + discussions.MessagePathParam + "}"
	photosPath           = messagePath + "/photos"
	messageReactionsPath = messagePath + "/reactions"
)

type Handlers struct {
	Auth            *auth.AuthHandler
	Search          searchHandler
	Films           filmsHandler
	FilmLocations   filmLocationsHandler
	Reviews         reviewsHandler
	Discussions     discussionsHandler
	Persons         personsHandler
	Files           filesHandler
	Posters         postersHandler
	Ratings         ratingsHandler
	Library         libraryHandler
	Profile         *user.ProfileHandler
	PersonalRating  personalRatingHandler
	PersonCatalog   personCatalogHandler
	Assets          assetsHandler
	Metrics         http.Handler
	MetricsObserver middleware.HTTPMetrics
	Releases        releasesHandler
	Analytics       analyticsHandler
}

func NewRouter(handlers Handlers, authMiddleware *middleware.AuthMiddleware, allowedOrigins []string, appLogger logger.Logger) (http.Handler, error) {
	authHandler := handlers.Auth
	r := mux.NewRouter()
	authenticatedMiddlewares := []middleware.Middleware{authMiddleware.Authenticate}
	adminMiddlewares := []middleware.Middleware{authMiddleware.Authenticate, authMiddleware.RequireAdmin}
	catalogEditorMiddlewares := []middleware.Middleware{authMiddleware.Authenticate, authMiddleware.RequireCatalogEditor}

	if handlers.Search != nil {
		wrapper := openapi.ServerInterfaceWrapper{
			Handler: &openAPIAdapter{
				next:   r,
				search: handlers.Search,
			},
			ErrorHandlerFunc: func(w http.ResponseWriter, req *http.Request, err error) {
				httpresponse.WriteErrorContext(req.Context(), w, http.StatusBadRequest, err.Error(), appLogger)
			},
		}
		r.HandleFunc(MyFilmsPath, middleware.WrapMiddlewares(wrapper.SearchFilms, authenticatedMiddlewares)).Methods(http.MethodGet)
	}

	if filesHandler := handlers.Files; filesHandler != nil {
		r.HandleFunc("/me/avatar", middleware.WrapMiddlewares(filesHandler.GetMyAvatarURL, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/avatar", middleware.WrapMiddlewares(filesHandler.UpdateMyAvatar, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/avatar", middleware.WrapMiddlewares(filesHandler.DeleteMyAvatar, authenticatedMiddlewares)).Methods(http.MethodDelete)
		r.HandleFunc("/avatars", middleware.WrapMiddlewares(filesHandler.UploadAvatar, authenticatedMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc("/avatars/{filename}", filesHandler.GetAvatarURL).Methods(http.MethodGet)
	}

	if postersHandler := handlers.Posters; postersHandler != nil {
		r.HandleFunc("/films/{id}/poster", middleware.WrapMiddlewares(postersHandler.UploadPoster, adminMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc("/films/{id}/poster", postersHandler.GetPoster).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/poster/image", postersHandler.GetPosterImage).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/poster", middleware.WrapMiddlewares(postersHandler.DeletePoster, adminMiddlewares)).Methods(http.MethodDelete)
	}

	if filmsHandler := handlers.Films; filmsHandler != nil {
		r.HandleFunc("/films", filmsHandler.ListFilms).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}", filmsHandler.GetFilm).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/similar", filmsHandler.ListSimilarFilms).Methods(http.MethodGet)
		r.HandleFunc("/genres", filmsHandler.ListGenres).Methods(http.MethodGet)
		r.HandleFunc("/films", middleware.WrapMiddlewares(filmsHandler.CreateFilm, adminMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc("/films/{id}", middleware.WrapMiddlewares(filmsHandler.UpdateFilm, adminMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/films/{id}", middleware.WrapMiddlewares(filmsHandler.DeleteFilm, adminMiddlewares)).Methods(http.MethodDelete)

		r.HandleFunc("/collections", filmsHandler.ListCollections).Methods(http.MethodGet)
		r.HandleFunc("/collections/{id}", filmsHandler.GetCollection).Methods(http.MethodGet)
	}

	if h := handlers.FilmLocations; h != nil {
		r.HandleFunc("/film-locations", h.ListMapAllLocations).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/locations", h.ListFilmLocations).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/locations", middleware.WrapMiddlewares(h.CreateFilmLocation, adminMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc("/films/{id}/locations/{locationId}", middleware.WrapMiddlewares(h.UpdateFilmLocation, adminMiddlewares)).Methods(http.MethodPatch)
		r.HandleFunc("/films/{id}/locations/{locationId}", middleware.WrapMiddlewares(h.DeleteFilmLocation, adminMiddlewares)).Methods(http.MethodDelete)
	}

	if h := handlers.Releases; h != nil {
		r.HandleFunc("/push/config", h.PushConfiguration).Methods(http.MethodGet)
		r.HandleFunc("/releases", h.List).Methods(http.MethodGet)
		r.HandleFunc("/releases/featured", h.Featured).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/releases", h.FilmReleases).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/releases", middleware.WrapMiddlewares(h.Update, catalogEditorMiddlewares)).Methods(http.MethodPatch)
		r.HandleFunc("/me/release-subscriptions", middleware.WrapMiddlewares(h.Subscriptions, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/release-subscriptions/{id}", middleware.WrapMiddlewares(h.Subscribe, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/release-subscriptions/{id}", middleware.WrapMiddlewares(h.Unsubscribe, authenticatedMiddlewares)).Methods(http.MethodDelete)
		r.HandleFunc("/me/notifications", middleware.WrapMiddlewares(h.Notifications, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/notifications/{id}/read", middleware.WrapMiddlewares(h.ReadNotification, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/notifications/active", middleware.WrapMiddlewares(h.ActiveNotifications, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/notifications/unread-count", middleware.WrapMiddlewares(h.UnreadNotifications, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/notifications/{id}/shown", middleware.WrapMiddlewares(h.ShowNotification, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/notifications/{id}/dismiss", middleware.WrapMiddlewares(h.DismissNotification, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/push-subscriptions", middleware.WrapMiddlewares(h.SavePushSubscription, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/push-subscriptions", middleware.WrapMiddlewares(h.DeletePushSubscription, authenticatedMiddlewares)).Methods(http.MethodDelete)
	}

	if analyticsHandler := handlers.Analytics; analyticsHandler != nil {
		r.HandleFunc("/admin/analytics/genres", middleware.WrapMiddlewares(analyticsHandler.TopGenres, adminMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/admin/analytics/genres/{slug}/age", middleware.WrapMiddlewares(analyticsHandler.GenreAge, adminMiddlewares)).Methods(http.MethodGet)
	}

	if h := handlers.Discussions; h != nil {
		r.HandleFunc(threadsPath, h.ListThreads).Methods(http.MethodGet)
		r.HandleFunc(reactionOptionsPath, h.GetReactionOptions).Methods(http.MethodGet)
		r.HandleFunc(messagesPath, h.ListMessages).Methods(http.MethodGet)
		r.HandleFunc(photosPath, h.GetMessagePhotos).Methods(http.MethodGet)
		r.HandleFunc(threadsPath, middleware.WrapMiddlewares(h.CreateThread, authenticatedMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc(messagesPath, middleware.WrapMiddlewares(h.ReplyToThread, authenticatedMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc(threadLikePath, middleware.WrapMiddlewares(h.ToggleThreadLike, authenticatedMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc(messageReactionsPath, middleware.WrapMiddlewares(h.ToggleMessageReaction, authenticatedMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc(messagePath, middleware.WrapMiddlewares(h.EditMessage, authenticatedMiddlewares)).Methods(http.MethodPatch)
		r.HandleFunc(messagePath, middleware.WrapMiddlewares(h.DeleteMessage, authenticatedMiddlewares)).Methods(http.MethodDelete)
	}

	if reviewsHandler := handlers.Reviews; reviewsHandler != nil {
		r.HandleFunc("/films/{id}/reviews", reviewsHandler.ListFilmReviews).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/reviews", middleware.WrapMiddlewares(reviewsHandler.CreateReview, authenticatedMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc("/reviews/{id}", middleware.WrapMiddlewares(reviewsHandler.UpdateReview, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/reviews/{id}", middleware.WrapMiddlewares(reviewsHandler.DeleteReview, authenticatedMiddlewares)).Methods(http.MethodDelete)
	}

	r.HandleFunc("/authorised", middleware.WrapMiddlewares(authHandler.Authorised, authenticatedMiddlewares)).Methods(http.MethodGet)

	if ratingsHandler := handlers.Ratings; ratingsHandler != nil {
		r.HandleFunc("/films/{id}/rating", ratingsHandler.GetFilmRating).Methods(http.MethodGet)
		r.HandleFunc("/films/{id}/rating", middleware.WrapMiddlewares(ratingsHandler.SetFilmRating, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/films/{id}/rating", middleware.WrapMiddlewares(ratingsHandler.DeleteFilmRating, authenticatedMiddlewares)).Methods(http.MethodDelete)
		r.HandleFunc("/collections/{id}/ratings", ratingsHandler.GetRatingsForCollection).Methods(http.MethodGet)
	}

	if personsHandler := handlers.Persons; personsHandler != nil {
		r.HandleFunc("/persons", personsHandler.ListPersons).Methods(http.MethodGet)
		r.HandleFunc("/persons/{id}", personsHandler.GetPerson).Methods(http.MethodGet)
		r.HandleFunc("/persons", middleware.WrapMiddlewares(personsHandler.CreatePerson, catalogEditorMiddlewares)).Methods(http.MethodPost)
		r.HandleFunc("/persons/{id}", middleware.WrapMiddlewares(personsHandler.UpdatePerson, catalogEditorMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/persons/{id}", middleware.WrapMiddlewares(personsHandler.DeletePerson, catalogEditorMiddlewares)).Methods(http.MethodDelete)
	}

	if h := handlers.Library; h != nil {
		r.HandleFunc(library.LibraryPath, middleware.WrapMiddlewares(h.GetLibrary, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc(library.LibraryFilmPath, middleware.WrapMiddlewares(h.SetLibraryFilmSaved, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc(library.PreferencesPath, middleware.WrapMiddlewares(h.GetPreferences, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc(library.PreferencesPath, middleware.WrapMiddlewares(h.SavePreference, authenticatedMiddlewares)).Methods(http.MethodPut)
	}

	if h := handlers.Profile; h != nil {
		r.HandleFunc("/users/{id}/profile", middleware.WrapMiddlewares(h.GetVisibleProfile, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/users/{id}/profile/{section}", middleware.WrapMiddlewares(h.GetProfileSection, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/profile/privacy", middleware.WrapMiddlewares(h.ProfilePrivacy, authenticatedMiddlewares)).Methods(http.MethodGet, http.MethodPut)
		r.HandleFunc("/me/password", middleware.WrapMiddlewares(h.ChangePassword, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me/profile", middleware.WrapMiddlewares(h.GetProfile, authenticatedMiddlewares)).Methods(http.MethodGet)
		r.HandleFunc("/me/profile", middleware.WrapMiddlewares(h.UpdateProfile, authenticatedMiddlewares)).Methods(http.MethodPut)
		r.HandleFunc("/me", middleware.WrapMiddlewares(h.UpdateProfile, authenticatedMiddlewares)).Methods(http.MethodPut)
	}

	if h := handlers.PersonalRating; h != nil {
		r.HandleFunc("/films/{id}/rating/me", middleware.WrapMiddlewares(h.GetPersonalRating, authenticatedMiddlewares)).Methods(http.MethodGet)
	}

	if h := handlers.PersonCatalog; h != nil {
		r.HandleFunc("/films/{id}/people", h.GetFilmPersons).Methods(http.MethodGet)
		r.HandleFunc("/people/{id}", h.GetPersonCatalog).Methods(http.MethodGet)
	}

	if h := handlers.Assets; h != nil {
		r.HandleFunc("/static/{key:.*}", h.GetAsset).Methods(http.MethodGet)
	}

	if handlers.Metrics != nil {
		r.Handle("/metrics", handlers.Metrics).Methods(http.MethodGet)
	}

	r.Use(middleware.CaptureMetricsRoute)

	authRoutes := mux.NewRouter()
	if h := handlers.Discussions; h != nil {
		authRoutes.HandleFunc(threadsPath+"/ws", h.Socket(authMiddleware.SocketUserID, allowedOrigins)).Methods(http.MethodGet)
	}

	authRoutes.HandleFunc("/register", authHandler.Register).Methods(http.MethodPost)
	authRoutes.HandleFunc("/login", authHandler.Login).Methods(http.MethodPost)
	authRoutes.HandleFunc("/logout", authMiddleware.AuthenticateWithoutRefresh(authHandler.Logout)).Methods(http.MethodPost)
	authRoutes.Use(middleware.CaptureMetricsRoute)
	authRoutes.NotFoundHandler = authMiddleware.OptionalAuthenticate(newOpenAPIHandler(r, handlers.Search, appLogger))

	handler, err := middleware.WithCORSAndCSRF(authRoutes, allowedOrigins)
	if err != nil {
		return nil, err
	}

	handler = middleware.WithSecurityHeaders(handler)
	handler = middleware.WithRecover(handler, appLogger)

	handler = middleware.WithLogging(handler, appLogger)
	if handlers.MetricsObserver != nil {
		handler = middleware.WithMetrics(handler, handlers.MetricsObserver)
	}

	return middleware.WithRequestID(handler), nil
}
