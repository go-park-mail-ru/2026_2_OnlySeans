//go:build generate

package main

//go:generate -command mockgen go run go.uber.org/mock/mockgen
//go:generate mockgen -source=services/persons/internal/domain/person_repository.go -destination=tests/persons/mocks/repository.go -package=mocks
//go:generate mockgen -source=services/persons/internal/usecase/persons.go -destination=tests/persons/mocks/usecase.go -package=mocks
//go:generate mockgen -source=services/persons/internal/domain/person_catalog.go -destination=tests/persons/mocks/catalog_repository.go -package=mocks
//go:generate mockgen -source=services/persons/internal/usecase/catalog.go -destination=tests/persons/mocks/catalog_usecase.go -package=mocks
//go:generate mockgen -source=shared/pkg/logger/logger.go -destination=tests/shared/mocks/logger.go -package=mocks
//go:generate mockgen -source=services/user/internal/repository/profile.go -destination=tests/user/mocks/profile_reader.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/profile.go -destination=tests/user/mocks/profile.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/ports.go -destination=tests/user/mocks/ports.go -package=mocks
//go:generate mockgen -source=services/auth/internal/usecase/auth.go -destination=tests/auth/mocks/auth.go -package=mocks
//go:generate mockgen -source=services/auth/internal/usecase/session.go -destination=tests/auth/mocks/session.go -package=mocks
//go:generate mockgen -source=services/auth/internal/domain/session.go -destination=tests/auth/mocks/password.go -package=mocks -exclude_interfaces=PasswordHasher
//go:generate mockgen -source=services/catalog/internal/repository/release_repository.go -destination=tests/catalog/mocks/release_repository.go -package=mocks
//go:generate mockgen -destination=tests/catalog/mocks/release_client.go -package=mocks github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog ReleaseServiceClient
//go:generate mockgen -source=services/catalog/internal/repository/film_location_repository.go -destination=tests/catalog/mocks/film_location_repository.go -package=mocks
//go:generate mockgen -destination=tests/catalog/mocks/film_location_client.go -package=mocks github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog FilmLocationServiceClient
