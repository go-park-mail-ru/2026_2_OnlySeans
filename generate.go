//go:build generate

package main

//go:generate -command mockgen go run go.uber.org/mock/mockgen
//go:generate mockgen -source=services/user/internal/repository/privacy.go -destination=services/user/tests/mocks/privacy_repository.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/get_profile_identity.go -destination=services/user/tests/mocks/get_profile_identity.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/get_profile_section.go -destination=services/user/tests/mocks/get_profile_section.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/set_profile_privacy.go -destination=services/user/tests/mocks/set_profile_privacy.go -package=mocks
//go:generate mockgen -destination=api-gateway/tests/mocks/auth_client.go -package=mocks github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/authclient AuthClient
//go:generate mockgen -destination=api-gateway/tests/mocks/user_client.go -package=mocks github.com/go-park-mail-ru/2026_2_OnlySeans/api-gateway/internal/grpc_client/userclient UserClient
//go:generate mockgen -source=services/persons/internal/domain/person_repository.go -destination=services/persons/tests/mocks/repository.go -package=mocks
//go:generate mockgen -source=services/persons/internal/usecase/persons.go -destination=services/persons/tests/mocks/usecase.go -package=mocks
//go:generate mockgen -source=services/persons/internal/domain/person_catalog.go -destination=services/persons/tests/mocks/catalog_repository.go -package=mocks
//go:generate mockgen -source=services/persons/internal/usecase/catalog.go -destination=services/persons/tests/mocks/catalog_usecase.go -package=mocks
//go:generate mockgen -source=shared/pkg/logger/logger.go -destination=shared/tests/mocks/logger.go -package=mocks
//go:generate mockgen -source=services/user/internal/repository/profile.go -destination=services/user/tests/mocks/profile_reader.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/profile.go -destination=services/user/tests/mocks/profile.go -package=mocks
//go:generate mockgen -source=services/user/internal/usecase/ports.go -destination=services/user/tests/mocks/ports.go -package=mocks
//go:generate mockgen -source=services/auth/internal/usecase/auth.go -destination=services/auth/tests/mocks/auth.go -package=mocks
//go:generate mockgen -source=services/auth/internal/usecase/session.go -destination=services/auth/tests/mocks/session.go -package=mocks
//go:generate mockgen -source=services/auth/internal/domain/session.go -destination=services/auth/tests/mocks/password.go -package=mocks -exclude_interfaces=PasswordHasher
//go:generate mockgen -source=services/catalog/internal/repository/release_repository.go -destination=services/catalog/tests/mocks/release_repository.go -package=mocks
//go:generate mockgen -destination=services/catalog/tests/mocks/release_client.go -package=mocks github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog ReleaseServiceClient
//go:generate mockgen -source=services/catalog/internal/repository/film_location_repository.go -destination=services/catalog/tests/mocks/film_location_repository.go -package=mocks
//go:generate mockgen -destination=services/catalog/tests/mocks/film_location_client.go -package=mocks github.com/go-park-mail-ru/2026_2_OnlySeans/shared/proto/catalog FilmLocationServiceClient
