INTEGRATION_PACKAGES := ./shared/tests/redis/... ./services/auth/tests/redisrepo/... ./api-gateway/tests/integration/... ./services/catalog/tests/integration/... ./services/catalog/tests/releasecalendar/... ./services/user/tests/postgres/... ./services/persons/tests ./tests/migrations/...

.PHONY: lint fmt test test-integration test-integration-compile cover build run check test-api test-film-locations-api mocks api-gen easyjson

# Команды для проверки качества кода
lint:
	@go run ./scripts/check-newlines
	@test -z "$$(gofmt -l .)" || (echo "Неотформатированные файлы:"; gofmt -l .; exit 1)
	go vet ./...

# Автоформатирование
fmt:
	gofmt -w .

# Запуск тестов (с проверкой гонок данных)
test: test-integration-compile
	go test -race ./...

# Компиляция интеграционных тестов обязательна и не требует запущенных зависимостей.
test-integration-compile:
	go test -tags=integration -run '^$$' $(INTEGRATION_PACKAGES)

# Реальный прогон не должен молча пропускаться из-за отсутствующей конфигурации.
test-integration:
	@command -v psql >/dev/null || { echo "psql is required"; exit 1; }
	@for name in AUTH_REDIS_TEST_URL POSTERS_TEST_DATABASE_URL AVATAR_TEST_DATABASE_URL PERSONS_TEST_DATABASE_URL MIGRATIONS_TEST_DATABASE_URL RELEASE_CALENDAR_TEST_DSN PROFILE_PRIVACY_TEST_DSN INTEGRATION_S3_ENDPOINT INTEGRATION_S3_BUCKET RUSTFS_ACCESS_KEY RUSTFS_SECRET_KEY; do \
		test -n "$$(printenv $$name)" || { echo "Set $$name for integration tests"; exit 1; }; \
	done
	go test -race -count=1 -tags=integration $(INTEGRATION_PACKAGES)

cover:
	bash scripts/coverage.sh

mocks:
	go generate .

api-gen:
	go tool oapi-codegen -config oapi-codegen.yaml documentation.yaml

easyjson:
	go generate -run easyjson ./api-gateway/... ./services/...

# Сборка приложения
build: export GOOS := linux
build: export CGO_ENABLED := 0
build:
	mkdir -p bin
	go build -o bin/media-backfill ./cmd/media-backfill
	go build -o bin/auth ./services/auth/cmd
	go build -o bin/user ./services/user/cmd
	go build -o bin/persons ./services/persons/cmd
	go build -o bin/catalog ./services/catalog/cmd
	go build -o bin/reviews ./services/reviews/cmd
	go build -o bin/api-gateway ./api-gateway/cmd

# Запуск сервера
run:
	docker compose --profile local up --build

# Полная проверка (одной командой: make check)
check: lint test build

# Проверка API через curl (сервер должен быть запущен: make run)
test-api:
	@echo "== Регистрация =="
	curl -i -c cookies.txt -X POST http://localhost:8000/api/register \
		-H "Content-Type: application/json" \
		-d '{"email":"anna@example.com","username":"anna","password":"Password1"}'
	@echo "\n== Выход без сессии (ожидаем 401) =="
	curl -i -X POST http://localhost:8000/api/logout
	@echo "\n== Выход с сессией (ожидаем 204) =="
	curl -i -b cookies.txt -X POST http://localhost:8000/api/logout
	@echo "\n== Подборки (без входа, ожидаем 200) =="
	curl -i "http://localhost:8000/api/collections?limit=2"
	@rm -f cookies.txt

test-film-locations-api:
	sh scripts/test-film-locations-api.sh

.PHONY: proto-gen
proto-gen:
	PATH="$(shell go env GOPATH)/bin:$$PATH" protoc -I . --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. shared/proto/user/user.proto
	PATH="$(shell go env GOPATH)/bin:$$PATH" protoc -I . --go_out=paths=source_relative:. --go-grpc_out=paths=source_relative:. shared/proto/catalog/catalog.proto shared/proto/catalog/releases.proto shared/proto/catalog/film_locations.proto shared/proto/auth/auth.proto

.PHONY: update_similar
update_similar:
	docker compose exec -T db sh -c 'psql -X -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -f /schema/db/update_similar.sql'
