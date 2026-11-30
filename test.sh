#!/bin/bash
set -e

# Asegurar limpieza de contenedores y volúmenes al finalizar (incluso si falla un test)
trap "echo '=== Tareas posteriores: Borrando contenedores y volúmenes ===' && docker compose down -v" EXIT

echo "=== 1. Limpiando entorno previo ==="
docker compose down -v

echo "=== 2. Generando código Go con sqlc y templ ==="
go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate
go run github.com/a-h/templ/cmd/templ@latest generate

echo "=== 3. Levantando PostgreSQL y esperando al healthcheck ==="
docker compose up -d --wait

echo "=== 4. Ejecutando tests del paquete testing ==="
go test -v ./...