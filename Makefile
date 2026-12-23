.PHONY: generate restart restart-local restart-server build-server-images load-server-images swagger proto test test-all mocks migrate-up migrate-down

.PHONY: seed-sessions-clear
seed-sessions-clear:
	$(SEED_COMPOSE) exec -T redis sh -c 'redis-cli --no-auth-warning -a "$$REDIS_PASSWORD" --scan --pattern "kvmm:session:*" | while IFS= read -r key; do redis-cli --no-auth-warning -a "$$REDIS_PASSWORD" UNLINK "$$key" >/dev/null; done'

LOCAL_COMPOSE := docker compose -f compose.yaml -f compose.local.yaml
SERVER_IMAGE_ARCHIVE ?= deploy/images/nexly-images-linux-amd64.tar.gz
SERVER_IMAGES := \
	nexly/relationship:latest \
	nexly/auth:latest \
	nexly/user:latest \
	nexly/posts:latest \
	nexly/community:latest \
	nexly/onlineconf:latest \
	nexly/frontend:latest \
	prometheuscommunity/postgres-exporter:v0.16.0

restart-local:
	$(LOCAL_COMPOSE) down
	$(LOCAL_COMPOSE) up -d --build --force-recreate

# Destructive demo import, no dump. Use the same Compose project as the running app.
SEED_COMPOSE ?= docker compose -f compose.yaml -f compose.seed.yaml
SEED_RUN = $(SEED_COMPOSE) run --rm --no-deps --build -T $(if $(SEED_DB),-e POSTGRES_DB="$(SEED_DB)") seed
.PHONY: seed seed-info seed-local
seed-info:
	$(SEED_RUN)

seed:
	$(SEED_RUN) --reset-configured
	$(MAKE) seed-sessions-clear
	$(SEED_COMPOSE) restart user community

seed-local:
	pwsh.exe -NoProfile -File ./seed/winter.ps1 -Reset

# Server restart: removes old containers and starts only preloaded images, without build.
restart-server:
	docker compose down
	docker compose up -d --no-build --force-recreate

# Builds linux/amd64 application images and includes monitoring images in the archive.
build-server-images:
	DOCKER_DEFAULT_PLATFORM=linux/amd64 docker compose build relationship auth user posts community onlineconf frontend
	DOCKER_DEFAULT_PLATFORM=linux/amd64 docker compose pull postgres-exporter
	mkdir -p $$(dirname "$(SERVER_IMAGE_ARCHIVE)")
	docker save $(SERVER_IMAGES) | gzip > "$(SERVER_IMAGE_ARCHIVE)"
	@echo "Server archive created: $(SERVER_IMAGE_ARCHIVE)"

# Loads an archive produced by build-server-images. Run it on the server after copying the archive.
load-server-images:
	test -f "$(SERVER_IMAGE_ARCHIVE)"
	gzip -dc "$(SERVER_IMAGE_ARCHIVE)" | docker load

# Generate Swagger API documentation
swagger:
	swag init -g doc.go -d internal/handler,internal/domain -o internal/docs --parseInternal --parseDependency --v3.1

# Generate Go protobuf messages and gRPC clients/servers from API contracts.
proto:
	protoc -I . \
		--go_out=. --go_opt=module=kvmm \
		--go-grpc_out=. --go-grpc_opt=module=kvmm \
		api/proto/auth/v1/session.proto \
		api/proto/user/v1/user.proto \
		api/proto/community/v1/community.proto \
		api/proto/onlineconf/v1/onlineconf.proto

# Generate serializers for every Go file with //easyjson:json markers
easyjson:
	go run ./pkg/tools/easyjson

# Run tests and generate coverage report
test:
	go test -coverpkg=./internal/... -coverprofile=coverage.out ./internal/...
	grep -v -E '/internal/(mocks|docs)/|/doc\.go:|_easyjson\.go:' coverage.out > coverage-app.out
	go tool cover -func=coverage-app.out | tail -1

test-all:
	go test -coverpkg=./... -coverprofile=coverage.out $$(go list ./... | grep -vE '^kvmm/(db|perf_test|api/gen|internal/(mocks|docs))(/|$$)')
	grep -v -E '/(db|perf_test|api/gen|internal/(mocks|docs))/|/doc\.go:|_easyjson\.go:|\.pb\.go:' coverage.out > coverage-app.out
	go tool cover -func=coverage-app.out | tail -1

lint:
	golangci-lint run --default none --enable govet ./internal/... ./cmd/...

# Generate mocks
MOCKGEN := go run go.uber.org/mock/mockgen
mocks:
	$(MOCKGEN) -source=internal/usecase/auth/usecase.go \
		-destination=internal/mocks/auth/mock.go \
		-package=authmock

	$(MOCKGEN) -source=internal/usecase/chat/usecase.go \
		-destination=internal/mocks/chat/mock.go \
		-package=chatmock

	$(MOCKGEN) -source=internal/usecase/feed/usecase.go \
		-destination=internal/mocks/feed/mock.go \
		-package=feedmock

	$(MOCKGEN) -source=internal/usecase/post/usecase.go \
		-destination=internal/mocks/post/mock.go \
		-package=postmock

	$(MOCKGEN) -source=internal/usecase/profile/usecase.go \
		-destination=internal/mocks/profile/mock.go \
		-package=profilemock

	$(MOCKGEN) -source=internal/usecase/relationship/usecase.go \
		-destination=internal/mocks/relationship/mock.go \
		-package=relationshipmock

	$(MOCKGEN) -source=internal/usecase/session/usecase.go \
		-destination=internal/mocks/session/mock.go \
		-package=sessionmock

	$(MOCKGEN) -source=internal/usecase/community/usecase.go \
		-destination=internal/mocks/community/mock.go \
		-package=communitymock

	$(MOCKGEN) -source=internal/usecase/onlineconf/entries.go \
		-destination=internal/mocks/onlineconf/mock.go \
		-package=onlineconfmock

	$(MOCKGEN) -source=internal/usecase/onlineconf/bootstrap.go \
		-destination=internal/mocks/onlineconf/bootstrap_mock.go \
		-package=onlineconfmock

	gofmt -w internal/mocks

# Run database migrations
-include deploy/.env
-include deploy/.env.postgres
MIGRATIONS_PATH ?= ./db/migrations

DATABASE_LOCAL_HOST_URL ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable

migrate-up:
	migrate -path $(MIGRATIONS_PATH) -database "$(DATABASE_LOCAL_HOST_URL)" up

migrate-down:
	migrate -path $(MIGRATIONS_PATH) -database "$(DATABASE_LOCAL_HOST_URL)" down
