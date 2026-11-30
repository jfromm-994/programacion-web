package main

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	db "programacion-web/db/sqlc"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// setupTestDB centraliza la conexión para todos los tests
func setupTestDB(t *testing.T) (*db.Queries, context.Context) {
	t.Helper()

	connStr := "postgres://postgres:postgres@localhost:5432/gamevault?sslmode=disable"
	conn, err := sql.Open("pgx", connStr)
	if err != nil {
		t.Fatalf("No se pudo configurar la conexión: %v", err)
	}

	if err := conn.Ping(); err != nil {
		t.Fatalf("No se pudo conectar a PostgreSQL: %v", err)
	}

	// t.Cleanup asegura que la conexión se cierre al finalizar cada test
	t.Cleanup(func() {
		conn.Close()
	})

	return db.New(conn), context.Background()
}

// crearJuegoDePrueba crea un juego y registra su borrado al terminar el test
// (las copias asociadas se eliminan por ON DELETE CASCADE).
func crearJuegoDePrueba(ctx context.Context, t *testing.T, q *db.Queries, titulo string, logros int32) db.Juego {
	t.Helper()

	juego, err := q.CreateJuego(ctx, db.CreateJuegoParams{
		Titulo:        titulo,
		Genero:        "Test",
		LogrosTotales: logros,
	})
	if err != nil {
		t.Fatalf("Error al crear juego de prueba %q: %v", titulo, err)
	}
	t.Cleanup(func() {
		_ = q.DeleteJuego(context.Background(), juego.ID)
	})
	return juego
}

// TestQueries_Juegos_CRUD verifica el ciclo completo: Crear → Leer → Actualizar → Listar → Eliminar
func TestQueries_Juegos_CRUD(t *testing.T) {
	queries, ctx := setupTestDB(t)

	// 1. Crear
	creado, err := queries.CreateJuego(ctx, db.CreateJuegoParams{
		Titulo:        "Test Juego CRUD",
		Genero:        "Plataformas",
		LogrosTotales: 30,
	})
	if err != nil {
		t.Fatalf("Error al crear juego: %v", err)
	}
	if creado.ID == 0 {
		t.Fatalf("Se esperaba un ID válido mayor a 0, se obtuvo %d", creado.ID)
	}
	// Red de seguridad: si algún paso falla antes de eliminar, no queda basura en la BD
	t.Cleanup(func() {
		_ = queries.DeleteJuego(context.Background(), creado.ID)
	})

	// 2. Leer
	t.Run("Leer", func(t *testing.T) {
		got, err := queries.GetJuegoByID(ctx, creado.ID)
		if err != nil {
			t.Fatalf("Error al leer juego: %v", err)
		}
		if got.Titulo != "Test Juego CRUD" || got.Genero != "Plataformas" || got.LogrosTotales != 30 {
			t.Errorf("Datos leídos incorrectos: %+v", got)
		}
	})

	// 3. Actualizar
	t.Run("Actualizar", func(t *testing.T) {
		err := queries.UpdateJuego(ctx, db.UpdateJuegoParams{
			ID:            creado.ID,
			Titulo:        "Test Juego CRUD Editado",
			Genero:        "Roguelike",
			LogrosTotales: 45,
		})
		if err != nil {
			t.Fatalf("Error al actualizar juego: %v", err)
		}

		got, err := queries.GetJuegoByID(ctx, creado.ID)
		if err != nil {
			t.Fatalf("Error al releer juego actualizado: %v", err)
		}
		if got.Titulo != "Test Juego CRUD Editado" || got.Genero != "Roguelike" || got.LogrosTotales != 45 {
			t.Errorf("El cambio no se aplicó: %+v", got)
		}
	})

	// 4. Listar
	t.Run("Listar", func(t *testing.T) {
		juegos, err := queries.ListJuegos(ctx)
		if err != nil {
			t.Fatalf("Error al listar juegos: %v", err)
		}
		encontrado := false
		for _, j := range juegos {
			if j.ID == creado.ID && j.Titulo == "Test Juego CRUD Editado" {
				encontrado = true
			}
		}
		if !encontrado {
			t.Errorf("El juego actualizado (ID %d) no aparece en la lista", creado.ID)
		}
	})

	// 5. Eliminar
	t.Run("Eliminar", func(t *testing.T) {
		if err := queries.DeleteJuego(ctx, creado.ID); err != nil {
			t.Fatalf("Error al eliminar juego: %v", err)
		}
		_, err := queries.GetJuegoByID(ctx, creado.ID)
		if !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("Se esperaba sql.ErrNoRows tras eliminar, se obtuvo: %v", err)
		}
	})
}

// TestQueries_Copias_CRUD verifica alta, restricción de unicidad, listado y baja de copias
func TestQueries_Copias_CRUD(t *testing.T) {
	queries, ctx := setupTestDB(t)
	juego := crearJuegoDePrueba(ctx, t, queries, "Test Juego Copias", 100)

	params := db.CreateCopiaParams{
		JuegoID:         juego.ID,
		Plataforma:      "Steam",
		HorasJugadas:    "15.50",
		LogrosObtenidos: 45,
	}

	copia, err := queries.CreateCopia(ctx, params)
	if err != nil {
		t.Fatalf("Error al crear copia: %v", err)
	}
	if copia.ID == 0 || copia.Plataforma != "Steam" || copia.LogrosObtenidos != 45 {
		t.Fatalf("Copia creada incorrecta: %+v", copia)
	}

	t.Run("Plataforma duplicada", func(t *testing.T) {
		if _, err := queries.CreateCopia(ctx, params); err == nil {
			t.Errorf("Se esperaba error por violación de UNIQUE (juego_id, plataforma)")
		}
	})

	t.Run("Listar", func(t *testing.T) {
		copias, err := queries.ListCopiasByJuego(ctx, juego.ID)
		if err != nil {
			t.Fatalf("Error al listar copias: %v", err)
		}
		if len(copias) != 1 || copias[0].ID != copia.ID {
			t.Errorf("Se esperaba exactamente la copia creada, se obtuvo: %+v", copias)
		}
	})

	t.Run("Eliminar", func(t *testing.T) {
		if err := queries.DeleteCopia(ctx, copia.ID); err != nil {
			t.Fatalf("Error al eliminar copia: %v", err)
		}
		copias, err := queries.ListCopiasByJuego(ctx, juego.ID)
		if err != nil {
			t.Fatalf("Error al listar copias: %v", err)
		}
		if len(copias) != 0 {
			t.Errorf("Se esperaban 0 copias tras eliminar, se obtuvo %d", len(copias))
		}
	})
}

// TestQueries_ListJuegosConMetricas verifica las métricas agregadas del catálogo
func TestQueries_ListJuegosConMetricas(t *testing.T) {
	queries, ctx := setupTestDB(t)
	juego := crearJuegoDePrueba(ctx, t, queries, "Test Juego Metricas", 100)

	copias := []db.CreateCopiaParams{
		{JuegoID: juego.ID, Plataforma: "Steam", HorasJugadas: "10.50", LogrosObtenidos: 20},
		{JuegoID: juego.ID, Plataforma: "Switch", HorasJugadas: "4.25", LogrosObtenidos: 35},
	}
	for _, p := range copias {
		if _, err := queries.CreateCopia(ctx, p); err != nil {
			t.Fatalf("Error al crear copia %q: %v", p.Plataforma, err)
		}
	}

	filas, err := queries.ListJuegosConMetricas(ctx)
	if err != nil {
		t.Fatalf("Error al listar con métricas: %v", err)
	}

	for _, f := range filas {
		if f.ID != juego.ID {
			continue
		}
		if f.HorasTotales != "14.75" {
			t.Errorf("Horas totales: se esperaba 14.75, se obtuvo %s", f.HorasTotales)
		}
		if f.MaxLogrosObtenidos != 35 {
			t.Errorf("Máximo de logros: se esperaba 35, se obtuvo %d", f.MaxLogrosObtenidos)
		}
		return
	}
	t.Fatalf("El juego de prueba (ID %d) no aparece en ListJuegosConMetricas", juego.ID)
}

// TestQueries_DeleteJuego_Cascade verifica que borrar un juego elimina sus copias (ON DELETE CASCADE)
func TestQueries_DeleteJuego_Cascade(t *testing.T) {
	queries, ctx := setupTestDB(t)
	juego := crearJuegoDePrueba(ctx, t, queries, "Test Juego Cascade", 50)

	if _, err := queries.CreateCopia(ctx, db.CreateCopiaParams{
		JuegoID:         juego.ID,
		Plataforma:      "Xbox",
		HorasJugadas:    "1.00",
		LogrosObtenidos: 1,
	}); err != nil {
		t.Fatalf("Error al crear copia: %v", err)
	}

	if err := queries.DeleteJuego(ctx, juego.ID); err != nil {
		t.Fatalf("Error al eliminar juego: %v", err)
	}

	copias, err := queries.ListCopiasByJuego(ctx, juego.ID)
	if err != nil {
		t.Fatalf("Error al listar copias: %v", err)
	}
	if len(copias) != 0 {
		t.Errorf("Se esperaba que el borrado en cascada eliminara las copias, quedan %d", len(copias))
	}
}
