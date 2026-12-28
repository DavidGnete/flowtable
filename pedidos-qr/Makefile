# Comandos del proyecto (CLAUDE.md). Funcionan en Linux, macOS y Windows.
#   make dev      levanta base, migraciones, API y frontend con recarga en vivo
#   make test     pruebas del backend (contra pedidos_test) y del frontend
#   make lint     golangci-lint, sqlc diff, ESLint y tsc
#   make migrate  aplica las migraciones a la base de desarrollo
#   make sqlc     regenera el código de db/queries
#   make seed     locales de ejemplo con sus QR (ver la regla seed)

# Variables de .env para los comandos que corren en tu equipo.
-include .env
export

SQLC_VERSION := 1.32.0
SQLC := docker run --rm -v "$(CURDIR):/src" -w /src sqlc/sqlc:$(SQLC_VERSION)
# Evita que Git Bash convierta /src en C:/Program Files/Git/src.
export MSYS_NO_PATHCONV := 1

# -race necesita cgo y un compilador de C; en Windows no viene instalado.
ifeq ($(OS),Windows_NT)
RACE ?=
else
RACE ?= -race
endif

.PHONY: dev down db migrate migrate-test test test-go test-web lint lint-go lint-web sqlc sqlc-check seed web-install smoke load-abuse load-capacity load-plataforma check-env

# .env.dev guarda la URL base de los QR (IP de tu red si WEB_BIND=0.0.0.0).
dev: check-env
	cd backend && go run ./cmd/seed baseurl > ../.env.dev
	docker compose --env-file .env --env-file .env.dev up --build --watch

down:
	docker compose down

db: check-env
	docker compose up -d --wait db

migrate: db
	cd backend && go run ./cmd/migrate up

migrate-test: db
	cd backend && go run ./cmd/migrate -url-env TEST_MIGRATIONS_DATABASE_URL up

test: test-go test-web

test-go: migrate-test
	cd backend && go test $(RACE) -count=1 ./...

test-web:
	cd frontend && pnpm test

lint: lint-go sqlc-check lint-web

lint-go:
	cd backend && golangci-lint run ./...

lint-web:
	cd frontend && pnpm lint && pnpm typecheck

web-install:
	cd frontend && pnpm install --frozen-lockfile

sqlc:
	$(SQLC) generate

sqlc-check:
	$(SQLC) diff

# make seed                         crea la pizzería, el bar y la papelería
# make seed ARGS="close pizzeria"   cierra un local (open para abrirlo)
# make seed ARGS="empty"            crea un local sin productos
seed: migrate
	cd backend && go run ./cmd/seed $(ARGS)

# make smoke: recorre el flujo completo contra la app en marcha (make dev).
smoke:
	cd backend && go run ./cmd/smoke -base http://localhost:3000

# make load-abuse: un atacante desde una sola IP; los límites deben frenarlo
#   sin que la app se caiga (corre con la app normal de make dev).
# make load-capacity: sube usuarios por etapas hasta que algo falle. Necesita
#   la API con LOAD_TEST=true (ver docs/PRUEBAS-DE-CARGA.md).
# Opciones extra: make load-capacity ARGS="-stages 10,50,100 -stage 20s"
load-abuse:
	cd backend && go run ./cmd/load -mode abuse -base http://localhost:3000 $(ARGS)

load-capacity:
	cd backend && go run ./cmd/load -mode capacity -base http://localhost:3000 $(ARGS)

# make load-plataforma: visitantes, dueños y un admin de la plataforma (N1 y N2) por
# etapas hasta que algo falle; limpia al terminar. Con LOAD_TEST=true en make dev
# para medir capacidad. Opciones: ARGS="-base http://localhost:8080 -web off -keep-going"
load-plataforma:
	cd backend && go run ./cmd/load -mode plataforma -base http://localhost:3000 $(ARGS)

# Sin regla para el archivo .env: así -include .env no intenta crearlo y
# los comandos que no usan la base (lint, sqlc) funcionan sin él.
check-env:
	$(if $(wildcard .env),,$(error Falta .env. Copia .env.example a .env y cambia las contrasenas))
