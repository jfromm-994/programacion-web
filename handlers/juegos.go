package handlers

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"programacion-web/logic"
	"programacion-web/views"
)

type JuegosController struct {
	service *logic.Service
}

func NewJuegosController(s *logic.Service) *JuegosController {
	return &JuegosController{service: s}
}

// CatalogoHandler: GET / (o /juegos) lista juegos, POST /juegos crea uno nuevo
func (c *JuegosController) CatalogoHandler(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/juegos" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodGet:
		errorMsg := r.URL.Query().Get("error")
		c.renderCatalogo(w, r, errorMsg)
	case http.MethodPost:
		c.createJuego(w, r)
	default:
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
	}
}

// DetalleHandler: GET /juegos/detalle?id=X
func (c *JuegosController) DetalleHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.URL.Query().Get("id")
	parsedID, err := strconv.ParseInt(idStr, 10, 32)
	if err != nil || parsedID <= 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	juegoID := int32(parsedID)
	juego, err := c.service.GetJuegoByID(r.Context(), juegoID)
	if err != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	copias, err := c.service.ListCopiasByJuego(r.Context(), juegoID)
	if err != nil {
		http.Error(w, "Error al obtener copias: "+err.Error(), http.StatusInternalServerError)
		return
	}

	errorMsg := r.URL.Query().Get("error")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = views.CopiasPage(juego, copias, errorMsg).Render(r.Context(), w)
}

// DeleteHandler: Soporta tanto DELETE /juegos/{id} (HTMX) como POST /juegos/delete (fallback tradicional)
func (c *JuegosController) DeleteHandler(w http.ResponseWriter, r *http.Request) {
	isHTMX := r.Header.Get("HX-Request") == "true"

	var idStr string
	if r.Method == http.MethodDelete {
		idStr = r.PathValue("id")
	} else if r.Method == http.MethodPost {
		_ = r.ParseForm()
		idStr = r.FormValue("id")
	} else {
		http.Error(w, "Método no permitido", http.StatusMethodNotAllowed)
		return
	}

	parsedID, err := strconv.ParseInt(idStr, 10, 32)
	if err == nil && parsedID > 0 {
		// Borrar es idempotente (clase 07): si el juego ya no existe, el estado final es el esperado.
		// Cualquier otro error es de infraestructura: se registra y NO se muestra como éxito.
		if err := c.service.DeleteJuego(r.Context(), int32(parsedID)); err != nil && !errors.Is(err, logic.ErrNotFound) {
			log.Printf("error al borrar juego %d: %v", parsedID, err)
			if isHTMX {
				w.Header().Set("HX-Reswap", "none") // la fila NO debe desaparecer
				http.Error(w, "No se pudo borrar el juego", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/?error="+url.QueryEscape("No se pudo borrar el juego"), http.StatusSeeOther)
			return
		}
	}

	// Si es petición HTMX, responde 200 OK con cuerpo vacío para que HTMX remueva la fila
	if isHTMX {
		w.WriteHeader(http.StatusOK)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (c *JuegosController) renderCatalogo(w http.ResponseWriter, r *http.Request, errorMsg string) {
	juegos, err := c.service.ListJuegosConMetricas(r.Context())
	if err != nil {
		log.Printf("error al listar juegos: %v", err)
		http.Error(w, "Error al recuperar juegos", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = views.JuegosPage(juegos, errorMsg).Render(r.Context(), w)
}

func (c *JuegosController) createJuego(w http.ResponseWriter, r *http.Request) {
	isHTMX := r.Header.Get("HX-Request") == "true"

	if err := r.ParseForm(); err != nil {
		c.createError(w, r, isHTMX, http.StatusBadRequest, "Formulario inválido")
		return
	}

	titulo := strings.TrimSpace(r.FormValue("titulo"))
	genero := strings.TrimSpace(r.FormValue("genero"))
	logrosStr := strings.TrimSpace(r.FormValue("logros_totales"))

	var logros int32
	if logrosStr != "" {
		val, err := strconv.ParseInt(logrosStr, 10, 32)
		if err != nil {
			c.createError(w, r, isHTMX, http.StatusBadRequest, "Los logros deben ser un número válido")
			return
		}
		logros = int32(val)
	}

	_, err := c.service.CreateJuego(r.Context(), logic.JuegoInput{
		Titulo:        titulo,
		Genero:        genero,
		LogrosTotales: logros,
	})
	if err != nil {
		status, msg := httpError(err)
		c.createError(w, r, isHTMX, status, msg)
		return
	}

	// Éxito: tabla actualizada + formulario reseteado (doble swap OOB)
	if isHTMX {
		c.renderFragmentos(w, r, http.StatusOK, "")
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// createError responde a un alta fallida:
//   - HTMX: mismos fragmentos que en el éxito (tabla actual + formulario OOB con el mensaje),
//     para que el hx-target nunca desaparezca del DOM.
//   - Sin HTMX: patrón Post/Redirect/Get con el error en la query string.
func (c *JuegosController) createError(w http.ResponseWriter, r *http.Request, isHTMX bool, status int, msg string) {
	if !isHTMX {
		http.Redirect(w, r, "/?error="+url.QueryEscape(msg), http.StatusSeeOther)
		return
	}
	c.renderFragmentos(w, r, status, msg)
}

// renderFragmentos escribe SIEMPRE los dos fragmentos: la tabla (objetivo principal del
// hx-target) y el formulario como OOB (vacío si no hay error; con el mensaje si lo hay).
func (c *JuegosController) renderFragmentos(w http.ResponseWriter, r *http.Request, status int, errorMsg string) {
	juegos, err := c.service.ListJuegosConMetricas(r.Context())
	if err != nil {
		log.Printf("error al listar juegos: %v", err)
		w.Header().Set("HX-Reswap", "none") // no tocar la tabla que ya está en pantalla
		http.Error(w, "Error al recuperar juegos", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := views.JuegosTable(juegos).Render(r.Context(), w); err != nil {
		log.Printf("error al renderizar la tabla de juegos: %v", err)
		return
	}
	if err := views.JuegoFormOOB(errorMsg).Render(r.Context(), w); err != nil {
		log.Printf("error al renderizar el formulario de juegos: %v", err)
	}
}
