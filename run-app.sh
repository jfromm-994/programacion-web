#!/bin/bash
set -e

APP_BIN="./tmp_gamevault_server"

cleanup() {
    echo ""
    echo "====================================================="
    echo "=== Tareas posteriores: Limpieza general          ==="
    echo "====================================================="
    if [ -f "$APP_BIN" ]; then
        echo "--> Eliminando binario temporal..."
        rm -f "$APP_BIN"
    fi
    echo "--> Deteniendo y borrando contenedores y volúmenes de Docker..."
    docker compose down -v
    echo "=== Aplicación finalizada y entorno limpio ==="
}
trap cleanup EXIT INT TERM

echo "====================================================="
echo "=== 1. Tareas previas: Limpieza de entorno previo ==="
echo "====================================================="
docker compose down -v

echo ""
echo "====================================================="
echo "=== 2. Tareas previas: Generando código           ==="
echo "====================================================="
echo "--> Ejecutando sqlc generate..."
go run github.com/sqlc-dev/sqlc/cmd/sqlc@latest generate

echo "--> Ejecutando templ generate..."
go run github.com/a-h/templ/cmd/templ@latest generate

echo ""
echo "====================================================="
echo "=== 3. Tareas previas: Compilando la aplicación   ==="
echo "====================================================="
go build -o "$APP_BIN" main.go
echo "Binario compilado exitosamente."

echo ""
echo "====================================================="
echo "=== 4. Tareas previas: Levantando base de datos   ==="
echo "====================================================="
echo "--> Levantando PostgreSQL y esperando a que el healthcheck lo marque como saludable..."
docker compose up -d --wait
echo "PostgreSQL está listo."

echo ""
echo "====================================================="
echo "=== 5. Ejecutando GameVault (SSR con Templ + HTMX) ==="
echo "====================================================="
echo "Servidor disponible en: http://localhost:8080"
echo "Presione [Ctrl + C] para detener el servidor y limpiar el entorno."
echo "-----------------------------------------------------"

"$APP_BIN"